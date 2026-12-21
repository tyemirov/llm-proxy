package proxy_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tyemirov/llm-proxy/internal/proxy"
	"github.com/tyemirov/llm-proxy/internal/testfixtures"
	"github.com/tyemirov/llm-proxy/pkg/llmproxyclient"
)

// Give each test PNG a different visible pixel and a valid ancillary chunk.
// This exercises precise transport boundaries without large raster fixtures.
func geminiSizedPNG(t *testing.T, data []byte, size int) []byte {
	t.Helper()
	const endChunkBytes = 12
	chunk := make([]byte, size-len(data))
	binary.BigEndian.PutUint32(chunk, uint32(len(chunk)-12))
	copy(chunk[4:], "tEXtComment\x00")
	for index := 16; index < len(chunk)-4; index++ {
		chunk[index] = 'x'
	}
	binary.BigEndian.PutUint32(chunk[len(chunk)-4:], crc32.ChecksumIEEE(chunk[4:len(chunk)-4]))
	output := make([]byte, 0, size)
	output = append(output, data[:len(data)-endChunkBytes]...)
	output = append(output, chunk...)
	return append(output, data[len(data)-endChunkBytes:]...)
}

func TestGeminiImageFiles(t *testing.T) {
	intent := imageGenerationTestIntent()
	intent.Provider, intent.Model, intent.Quality = proxy.ProviderNameGemini, nanoModel, "auto"
	var originals [][]byte
	// Four ordered inputs with the same combined size as the failed edit.
	for index, size := range []int{3_126_382, 4_699_612, 2_550_162, 5_460_038} {
		canvas := image.NewGray(image.Rect(0, 0, 32, 32))
		canvas.SetGray(6, 7, color.Gray{Y: byte(index + 1)})
		originals = append(originals, geminiSizedPNG(t, geminiTestPNG(t, canvas), size))
	}
	result := geminiTestPNG(t, image.NewGray(image.Rect(0, 0, 1024, 1024)))
	var starts, uploads, submissions, deletes atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		baseURL := "http://" + r.Host
		if r.Header.Get("x-goog-api-key") != "image-key" {
			t.Errorf("missing tenant authentication for %s", r.URL.Path)
		}
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/upload/v1beta/files":
			n := int(starts.Add(1) - 1)
			if n >= len(originals) || r.Header.Get("X-Goog-Upload-Header-Content-Length") != strconv.Itoa(len(originals[n])) || r.Header.Get("X-Goog-Upload-Header-Content-Type") != "image/png" || r.Header.Get("X-Goog-Upload-Command") != "start" {
				t.Errorf("invalid start %d", n)
			}
			w.Header().Set("X-Goog-Upload-URL", fmt.Sprintf("%s/upload/%d", baseURL, n))
		case r.Method == http.MethodPost && r.URL.Path != "/interactions":
			n := int(uploads.Add(1) - 1)
			payload, err := io.ReadAll(r.Body)
			if err != nil || n >= len(originals) || r.URL.Path != fmt.Sprintf("/upload/%d", n) || !bytes.Equal(payload, originals[n]) || r.Header.Get("X-Goog-Upload-Command") != "upload, finalize" {
				t.Errorf("changed image %d: %v", n, err)
				http.Error(w, "invalid upload", 400)
				return
			}
			fmt.Fprintf(w, `{"file":{"name":"files/image-%d","mimeType":"image/png","sizeBytes":"%d","sha256Hash":"%s","uri":"%s/files/image-%d","state":"ACTIVE"}}`, n, len(payload), mediaSHA256Base64(payload), baseURL, n)
		case r.Method == http.MethodPost && r.URL.Path == "/interactions":
			submissions.Add(1)
			var body struct {
				Store *bool
				Model string
				Input []map[string]any
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Store == nil || *body.Store || body.Model != nanoModel || len(body.Input) != len(originals)+1 || body.Input[len(originals)]["text"] != intent.Prompt {
				t.Errorf("bad generation payload: %v", err)
				http.Error(w, "invalid", 400)
				return
			}
			for n := range originals {
				part := body.Input[n]
				if len(part) != 3 || part["type"] != "image" || part["mime_type"] != "image/png" || part["uri"] != fmt.Sprintf("%s/files/image-%d", baseURL, n) {
					t.Errorf("wrong image part %d", n)
				}
			}
			fmt.Fprintf(w, `{"status":"completed","steps":[{"type":"model_output","content":[{"type":"image","mime_type":"image/png","data":"%s"}]}]}`, base64.StdEncoding.EncodeToString(result))
		case r.Method == http.MethodDelete:
			n := int(deletes.Add(1) - 1)
			if r.URL.Path != fmt.Sprintf("/files/image-%d", n) || submissions.Load() != 1 {
				t.Errorf("unexpected deletion %d", n)
			}
			if n == 1 {
				http.Error(w, "cleanup failure", http.StatusBadRequest)
				return
			}
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("unexpected upstream method and path: %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(upstream.Close)
	client, other := geminiImageClients(t, testfixtures.ShippedProviderCatalog(t), intent.Provider, upstream)
	edit := llmproxyclient.ImageEditingInput{ImageGenerationInput: intent}
	for _, input := range originals {
		edit.ImageAssetIDs = append(edit.ImageAssetIDs, geminiImageUpload(t, client, input))
	}
	invalid := edit
	invalid.ImageAssetIDs = append(slices.Clone(edit.ImageAssetIDs), geminiImageUpload(t, other, result))
	if _, err := client.CreateImageEditing(t.Context(), "foreign-last", invalid); httpFailureStatus(err) != 400 || starts.Load() != 0 {
		t.Fatalf("unauthorized set reached staging: %v", err)
	}
	const key = "large-edit"
	accepted, err := client.CreateImageEditing(t.Context(), key, edit)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	completed, err := client.WaitMediaOperation(ctx, accepted.OperationID, 10*time.Millisecond)
	if err != nil || completed.State != proxy.MediaOperationStateSucceeded || len(completed.Outputs) != 1 {
		t.Fatalf("edit state %s %v", completed.State, err)
	}
	replay, err := client.CreateImageEditing(t.Context(), key, edit)
	if err != nil || replay.OperationID != accepted.OperationID || starts.Load() != 4 || uploads.Load() != 4 || submissions.Load() != 1 || deletes.Load() != 4 {
		t.Fatalf("replay %v, starts %d, uploads %d, generations %d, deletes %d", err, starts.Load(), uploads.Load(), submissions.Load(), deletes.Load())
	}
	caps, err := client.GetMediaCapabilities(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, route := range caps.Routes {
		if route.Provider == intent.Provider && route.Model == nanoModel && route.Capability == "image.edit" {
			for _, raw := range route.Limits {
				var limit proxy.CatalogLimit
				if json.Unmarshal(raw, &limit) == nil && limit.ID == "input_image_bytes" && limit.Value != nil && *limit.Value == 64<<20 && limit.Unit == "bytes" {
					return
				}
			}
		}
	}
	t.Fatal("missing 64 MiB Gemini edit input limit")
}

func geminiImageUpload(t *testing.T, client llmproxyclient.Client, image []byte) string {
	t.Helper()
	asset, err := client.UploadAsset(t.Context(), llmproxyclient.AssetUploadInput{MIMEType: "image/png", Data: image})
	if err != nil {
		t.Fatal(err)
	}
	return asset.AssetID
}

// Larger unmasked sets must never relax the mask contract or bypass admission.
func TestGeminiImageFileLimits(t *testing.T) {
	intent := imageGenerationTestIntent()
	intent.Provider, intent.Model, intent.Quality = proxy.ProviderNameGemini, nanoModel, "auto"
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("rejected input reached upstream: %s", r.URL.Path)
		http.Error(w, "unexpected", http.StatusBadRequest)
	}))
	t.Cleanup(upstream.Close)
	client, _ := geminiImageClients(t, testfixtures.ShippedProviderCatalog(t), intent.Provider, upstream)
	bounds := image.Rect(0, 0, 1024, 1024)
	base := geminiTestPNG(t, image.NewGray(bounds))
	mask := geminiTestPNG(t, image.NewNRGBA(bounds))
	opaque := geminiImageUpload(t, client, base)
	large := geminiImageUpload(t, client, geminiSizedPNG(t, base, 16<<20))
	for _, test := range []struct {
		key    string
		images []string
		mask   string
	}{
		{"over-aggregate", []string{large, large, large, large, opaque}, ""},
		{"over-raw-mask", []string{opaque}, geminiImageUpload(t, client, geminiSizedPNG(t, mask, 14_000_001))},
		{"over-converted-mask", []string{geminiImageUpload(t, client, geminiSizedPNG(t, base, 14_000_000))}, geminiImageUpload(t, client, mask)},
	} {
		edit := llmproxyclient.ImageEditingInput{ImageGenerationInput: intent, ImageAssetIDs: test.images, MaskAssetID: test.mask}
		if _, err := client.CreateImageEditing(t.Context(), test.key, edit); httpFailureStatus(err) != http.StatusBadRequest {
			t.Fatalf("%s passed admission: %v", test.key, err)
		}
	}
}

func TestGeminiImageFileFailureAndReplay(t *testing.T) {
	intent := imageGenerationTestIntent()
	intent.Provider, intent.Model, intent.Quality = proxy.ProviderNameGemini, nanoModel, "auto"
	image := geminiTestPNG(t, image.NewGray(image.Rect(0, 0, 8, 8)))
	large := geminiSizedPNG(t, image, 14_000_001)
	for _, test := range []struct {
		name                        string
		generations, polls, deletes int32
		state                       string
	}{
		{"untrusted-uri", 0, 0, 1, proxy.MediaOperationStateFailed},
		{"replaced-during-poll", 0, 1, 2, proxy.MediaOperationStateFailed},
		{"lost-response", 1, 0, 2, proxy.MediaOperationStateUncertain},
	} {
		t.Run(test.name, func(t *testing.T) {
			var uploads, submissions, polls, deletes atomic.Int32
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				baseURL := "http://" + r.Host
				switch {
				case r.Method == http.MethodPost && r.URL.Path == "/upload/v1beta/files":
					w.Header().Set("X-Goog-Upload-URL", baseURL+"/upload")
				case r.Method == http.MethodPost && r.URL.Path == "/upload":
					n := uploads.Add(1)
					if _, err := io.Copy(io.Discard, r.Body); err != nil {
						t.Error(err)
					}
					data, state := large, "ACTIVE"
					if n == 2 {
						data = image
						switch test.name {
						case "untrusted-uri":
							baseURL = "https://foreign.invalid"
						case "replaced-during-poll":
							state = "PROCESSING"
						}
					}
					fmt.Fprintf(w, `{"file":{"name":"files/image-%d","mimeType":"image/png","sizeBytes":"%d","sha256Hash":"%s","uri":"%s/files/image-%d","state":"%s"}}`, n, len(data), mediaSHA256Base64(data), baseURL, n, state)
				case r.Method == http.MethodGet && r.URL.Path == "/files/image-2":
					polls.Add(1)
					fmt.Fprintf(w, `{"name":"files/swapped","mimeType":"image/png","sizeBytes":"%d","sha256Hash":"%s","uri":"%s/files/swapped","state":"ACTIVE"}`, len(image), mediaSHA256Base64(image), baseURL)
				case r.Method == http.MethodPost && r.URL.Path == "/interactions":
					submissions.Add(1)
					w.WriteHeader(http.StatusGatewayTimeout)
				case r.Method == http.MethodDelete:
					if r.URL.Path != fmt.Sprintf("/files/image-%d", deletes.Add(1)) {
						t.Errorf("unexpected cleanup target %s", r.URL.Path)
					}
					http.Error(w, "cleanup failed", http.StatusBadRequest)
				default:
					t.Errorf("unexpected upstream request %s %s", r.Method, r.URL.Path)
					http.NotFound(w, r)
				}
			}))
			t.Cleanup(upstream.Close)
			client, _ := geminiImageClients(t, testfixtures.ShippedProviderCatalog(t), intent.Provider, upstream)
			edit := llmproxyclient.ImageEditingInput{ImageGenerationInput: intent, ImageAssetIDs: []string{geminiImageUpload(t, client, large), geminiImageUpload(t, client, image)}}
			accepted, err := client.CreateImageEditing(t.Context(), test.name, edit)
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
			defer cancel()
			completed, err := client.WaitMediaOperation(ctx, accepted.OperationID, 10*time.Millisecond)
			if err != nil || completed.State != test.state || (test.generations == 0 && (completed.Error == nil || completed.Error.Code != "media_operation_unavailable")) {
				t.Fatalf("outcome %s error %+v: %v", completed.State, completed.Error, err)
			}
			replay, err := client.CreateImageEditing(t.Context(), test.name, edit)
			if err != nil || replay.OperationID != accepted.OperationID || uploads.Load() != 2 || submissions.Load() != test.generations || polls.Load() != test.polls || deletes.Load() != test.deletes {
				t.Fatalf("replay %v, uploads %d, generations %d, polls %d, cleanup %d", err, uploads.Load(), submissions.Load(), polls.Load(), deletes.Load())
			}
		})
	}
}
