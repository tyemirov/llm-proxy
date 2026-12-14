package proxy_test

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/tyemirov/llm-proxy/internal/proxy"
	"github.com/tyemirov/llm-proxy/internal/testfixtures"
	"github.com/tyemirov/llm-proxy/pkg/llmproxyclient"
)

// All M4A layouts carry the same three 16 kHz AAC packets. The EOF
// fixture puts moov first and uses a zero size for the final mdat. The
// fragmented fixtures have two moof/mdat pairs. The extended recording
// uses 64-bit sizes on all top-level boxes and explicit fragment bases.
func TestGeminiAudioMP4Narration(t *testing.T) {
	for _, scenario := range []struct {
		name      string
		fixture   string
		mimeType  string
		stored    bool
		fileState string
	}{
		{"direct", "voice.m4a", "audio/mp4", false, ""},
		{"stored", "voice.m4a", "audio/mp4", true, ""},
		{"stored via Files", "voice.m4a", "audio/mp4", true, "ACTIVE"},
		{"stored after processing", "voice.m4a", "audio/mp4", true, "PROCESSING"},
		{"direct to EOF", "voice-eof.m4a", "audio/mp4", false, ""},
		{"stored to EOF via Files", "voice-eof.m4a", "audio/mp4", true, "ACTIVE"},
		{"fragmented", "voice-fragmented.m4a", "audio/mp4", true, ""},
		{"direct extended", "voice-extended.m4a", "audio/mp4", false, ""},
		{"stored extended via Files", "voice-extended.m4a", "audio/mp4", true, "ACTIVE"},
		{"M4A", "voice.m4a", "audio/m4a", false, ""},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			recording := audioMP4Fixture(t, scenario.fixture)
			receiptDigest := mediaSHA256Base64(recording)
			if scenario.fixture == "voice.m4a" {
				// Independent Gemini Files wire vector for this recording.
				receiptDigest = "YjVhZGQyNTU2ZDQwNmI5MjJhMDE0ZDlkZDI4OTkzZDEyOTY2ODdjNDJhNzk5M2FiOTU4MmIyZDY1NDc0YTcyZQ=="
			}
			var uploads, polls, interactions, deletes atomic.Int32
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				fileURI := "http://" + r.Host + "/files/voice"
				receipt := func(state string) string {
					return fmt.Sprintf(`{"name":"files/voice","mimeType":"audio/m4a","sizeBytes":"%d","sha256Hash":"%s","uri":"%s","state":"%s"}`, len(recording), receiptDigest, fileURI, state)
				}
				switch r.Method + " " + r.URL.Path {
				case "POST /upload/v1beta/files":
					if got := r.Header.Get("X-Goog-Upload-Header-Content-Type"); got != "audio/m4a" {
						t.Errorf("upload start MIME = %q", got)
					}
					w.Header().Set("X-Goog-Upload-URL", "http://"+r.Host+"/upload-session")
				case "POST /upload-session":
					uploads.Add(1)
					body, err := io.ReadAll(r.Body)
					if err != nil || !bytes.Equal(body, recording) || r.Header.Get("Content-Type") != "audio/m4a" {
						t.Errorf("upload bytes=%d type=%q error=%v", len(body), r.Header.Get("Content-Type"), err)
					}
					_, _ = fmt.Fprintf(w, `{"file":%s}`, receipt(scenario.fileState))
				case "GET /files/voice":
					polls.Add(1)
					_, _ = io.WriteString(w, receipt("ACTIVE"))
				case "POST /interactions":
					interactions.Add(1)
					var payload struct {
						Model string
						Input []struct {
							Content []struct {
								Type, Data, URI string
								MIMEType        string `json:"mime_type"`
							}
						}
					}
					if err := json.NewDecoder(r.Body).Decode(&payload); err != nil || payload.Model != proxy.ModelNameGemini38Flash || len(payload.Input) != 1 || len(payload.Input[0].Content) != 2 {
						t.Errorf("unexpected Gemini request: model=%q error=%v", payload.Model, err)
						http.Error(w, "invalid request", http.StatusBadRequest)
						return
					}
					audio := payload.Input[0].Content[1]
					wantData, wantURI := base64.StdEncoding.EncodeToString(recording), ""
					if scenario.fileState != "" {
						wantData, wantURI = "", fileURI
					}
					if audio.Type != "audio" || audio.MIMEType != "audio/m4a" || audio.Data != wantData || audio.URI != wantURI {
						t.Errorf("unexpected media type=%s MIME=%s data length=%d URI=%q", audio.Type, audio.MIMEType, len(audio.Data), audio.URI)
					}
					writeGeminiCompletedResponse(w)
				case "DELETE /files/voice":
					deletes.Add(1)
					w.WriteHeader(http.StatusNoContent)
				default:
					t.Errorf("unexpected provider request %s %s", r.Method, r.URL.Path)
					http.NotFound(w, r)
				}
			}))
			defer upstream.Close()
			catalog := testfixtures.ModelCatalog(t)
			var wantFiles, wantPolls int32
			if scenario.fileState == "PROCESSING" {
				wantPolls = 1
			}
			if scenario.fileState != "" {
				wantFiles = 1
				setGeminiMediaLimit(t, &catalog, proxy.ModelNameGemini38Flash, proxy.CatalogMediaLimitIDInlineRequestBytes, 256)
			}
			server := httptest.NewServer(mediaAssetRouter(t, upstream.URL, t.TempDir(), catalog, 60))
			defer server.Close()
			client := newAssetContractClient(t, server)
			var err error
			var attachment llmproxyclient.MessageAttachment
			var asset llmproxyclient.Asset
			if scenario.stored {
				asset, err = client.UploadAsset(t.Context(), llmproxyclient.AssetUploadInput{MIMEType: scenario.mimeType, Data: recording})
				if err != nil {
					t.Fatal(err)
				}
				attachment, err = llmproxyclient.NewAudioAssetAttachment(llmproxyclient.AudioAssetAttachmentInput{AssetID: asset.AssetID, MIMEType: asset.MIMEType})
			} else {
				attachment, err = llmproxyclient.NewAudioAttachment(llmproxyclient.AudioAttachmentInput{MIMEType: scenario.mimeType, Data: recording})
			}
			if err != nil {
				t.Fatal(err)
			}
			request, err := llmproxyclient.NewMessagesRequest(llmproxyclient.MessagesRequestInput{
				Model:    proxy.ModelNameGemini38Flash,
				Messages: []llmproxyclient.MessageInput{{Role: "user", Content: "Review narration.", Attachments: []llmproxyclient.MessageAttachment{attachment}}},
			})
			if err != nil {
				t.Fatal(err)
			}
			if result, err := client.PostMessages(t.Context(), request); err != nil || result != "accepted" {
				t.Fatalf("result=%q error=%v", result, err)
			}
			if uploads.Load() != wantFiles || polls.Load() != wantPolls || deletes.Load() != wantFiles || interactions.Load() != 1 {
				t.Fatalf("uploads=%d polls=%d deletes=%d interactions=%d", uploads.Load(), polls.Load(), deletes.Load(), interactions.Load())
			}
			if scenario.stored {
				metadata, err := client.GetAsset(t.Context(), asset.AssetID)
				if err != nil || metadata.AssetID != asset.AssetID || metadata.MIMEType != scenario.mimeType || metadata.SizeBytes != int64(len(recording)) {
					t.Fatalf("asset after dispatch=%+v error=%v", metadata, err)
				}
				data, err := client.DownloadAsset(t.Context(), metadata)
				if err != nil || !bytes.Equal(data, recording) {
					t.Fatalf("download after dispatch bytes=%d error=%v", len(data), err)
				}
			}
		})
	}
}

func TestGeminiAudioMP4RejectionsBeforeDispatch(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected provider request: %s %s", r.Method, r.URL.Path)
		http.Error(w, "unexpected", http.StatusBadRequest)
	}))
	defer upstream.Close()
	router := mediaAssetRouter(t, upstream.URL, t.TempDir(), testfixtures.ModelCatalog(t), 60)
	video := audioMP4Fixture(t, "voice-video.mp4")
	audio := audioMP4Fixture(t, "voice.m4a")
	eof := audioMP4Fixture(t, "voice-eof.m4a")
	fragmented := audioMP4Fixture(t, "voice-fragmented.m4a")
	zeroTimescale := func(recording []byte, name string) []byte {
		t.Helper()
		data := bytes.Clone(recording)
		box := bytes.Index(data, []byte(name))
		if box < 0 || data[box+4] != 0 {
			t.Fatalf("fixture requires a version 0 %s box", name)
		}
		// Skip the type, full-box fields, creation and modification times.
		clear(data[box+16 : box+20])
		return data
	}
	for _, scenario := range []struct {
		name     string
		data     []byte
		mimeType string
		want     string
	}{
		{"video", video, "video/mp4", "unsupported audio MIME type"},
		{"unsupported audio", audio, "audio/ogg", "unsupported audio MIME type"},
		{"malformed", audio[:48], "audio/mp4", "invalid audio/mp4"},
		{"missing movie header", bytes.Replace(audio, []byte("mvhd"), []byte("free"), 1), "audio/mp4", "invalid audio/mp4 movie timing"},
		{"zero movie timescale", zeroTimescale(audio, "mvhd"), "audio/mp4", "invalid audio/mp4 movie timing"},
		{"missing media header", bytes.Replace(audio, []byte("mdhd"), []byte("free"), 1), "audio/mp4", "invalid audio/mp4 media timing"},
		{"zero media timescale", zeroTimescale(audio, "mdhd"), "audio/mp4", "invalid audio/mp4 media timing"},
		{"fragmented zero media timescale", zeroTimescale(fragmented, "mdhd"), "audio/mp4", "invalid audio/mp4 media timing"},
		{"missing chunk offsets", bytes.Replace(audio, []byte("stco"), []byte("free"), 1), "audio/mp4", "invalid audio/mp4 sample"},
		{"missing sample sizes", bytes.Replace(audio, []byte("stsz"), []byte("free"), 1), "audio/mp4", "invalid audio/mp4 sample"},
		{"short final payload", eof[:len(eof)-1], "audio/mp4", "invalid audio/mp4 sample"},
		{"missing fragment runs", bytes.ReplaceAll(fragmented, []byte("trun"), []byte("free")), "audio/mp4", "invalid audio/mp4 sample"},
		{"video after audio", video, "audio/mp4", "video track"},
		{"unsupported codec", bytes.Replace(audio, []byte("mp4a"), []byte("test"), 1), "audio/mp4", "unsupported audio/mp4 codec"},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			attachment := messageMediaPayload("audio", scenario.mimeType, scenario.data)
			assertAudioRejected(t, router, attachment, scenario.want)
			asset := uploadTestAsset(t, router, "secret-a", scenario.mimeType, scenario.data)
			assertAudioRejected(t, router, map[string]any{"type": "audio", "mime_type": scenario.mimeType, "asset_id": asset.AssetID}, scenario.want)
		})
	}
	asset := uploadTestAsset(t, router, "secret-a", "audio/mp4", audio)
	assertAudioRejected(t, router, map[string]any{"type": "audio", "mime_type": "audio/m4a", "asset_id": asset.AssetID}, "asset_mime_mismatch")
}

func assertAudioRejected(t *testing.T, router http.Handler, attachment map[string]any, want string) {
	t.Helper()
	body := mediaV2RequestBody(t, proxy.ModelNameGemini38Flash, "Review narration.", []map[string]any{attachment})
	response := postV2MediaRequest(t, router, "secret-a", []byte(body))
	if response.Code != http.StatusBadRequest || !strings.Contains(response.Body.String(), want) {
		t.Errorf("status=%d body=%q want=%q", response.Code, response.Body.String(), want)
	}
}
