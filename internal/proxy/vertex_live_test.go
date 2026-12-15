package proxy_test

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/tyemirov/llm-proxy/internal/testhttp"

	"github.com/tyemirov/llm-proxy/internal/proxy"
	"github.com/tyemirov/llm-proxy/internal/testfixtures"
	"go.uber.org/zap"
)

const (
	vertexProjectProvider = "vertex-project"
	vertexProjectURLField = "project_base_url"
)

func createVertexProjectConnection(t *testing.T, router http.Handler, owner *http.Cookie, apiKey, projectURL string) *httptest.ResponseRecorder {
	t.Helper()
	payload, err := json.Marshal(map[string]any{
		"name":     "Vertex project qualification",
		"provider": vertexProjectProvider,
		"fields":   map[string]string{"api_key": apiKey, vertexProjectURLField: projectURL},
	})
	if err != nil {
		t.Fatal(err)
	}
	request := authenticatedJSONRequest(http.MethodPost, "/api/management/connections", string(payload), owner)
	request.Header.Set("Idempotency-Key", rand.Text())
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	return response
}

func assignVertexProjectConnection(t *testing.T, router http.Handler, owner *http.Cookie, apiKey, projectURL string) string {
	t.Helper()
	tenantID := managementDefaultTenantTestID(t, router, owner)
	created := createVertexProjectConnection(t, router, owner, apiKey, projectURL)
	if strings.Contains(created.Body.String(), apiKey) {
		t.Fatal("project connection returned a plaintext API key")
	}
	if created.Code != http.StatusCreated {
		t.Fatalf("project-scoped Vertex connection creation status=%d, response=%s", created.Code, created.Body)
	}
	var connection struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &connection); err != nil || connection.ID == "" {
		t.Fatalf("decode project connection identifier: %v", err)
	}
	assignment := httptest.NewRecorder()
	router.ServeHTTP(assignment, authenticatedJSONRequest(http.MethodPut, managementTenantTestPath(tenantID, "/connections/"+vertexProjectProvider), `{"kind":"account_connection","resource_id":"`+connection.ID+`"}`, owner))
	if assignment.Code != http.StatusOK {
		t.Fatalf("assign project-scoped Vertex connection status=%d", assignment.Code)
	}
	return generateManagementTenantSecret(t, router, owner, tenantID)
}

func vertexQualificationOfferings(offerings []proxy.ProviderOffering, provider, selector string) []proxy.ProviderOffering {
	var selected []proxy.ProviderOffering
	for _, offering := range offerings {
		if offering.Provider == provider && slices.Contains(offering.Operations, proxy.ModelOperationText) &&
			(selector == "" || offering.Model == selector) {
			selected = append(selected, offering)
		}
	}
	return selected
}

func vertexQualificationCases(offering proxy.ProviderOffering) []string {
	cases := []string{"default"}
	if offering.ReasoningEffort != nil {
		cases = append(cases, offering.ReasoningEffort.Efforts...)
	}
	if offering.StructuredOutput != nil {
		cases = append(cases, "schema")
	}
	return append(cases, offering.MediaInputs...)
}

// TestGeminiCurrentModelsVertexLive qualifies the public proxy with a real customer API key.
// The normal suite skips paid requests unless the operator selects this lane.
func TestGeminiCurrentModelsVertexLive(t *testing.T) {
	project := os.Getenv("LLM_PROXY_LIVE_VERTEX_PROJECT") == "true"
	if !project && os.Getenv("LLM_PROXY_LIVE_VERTEX") != "true" {
		t.Skip("explicit Vertex acceptance required")
	}
	credentialEnvironment := "VERTEX_API_KEY"
	provider, secret := "vertex", TestSecret
	var selector string
	if project {
		provider = vertexProjectProvider
		credentialEnvironment = "VERTEX_PROJECT_API_KEY"
		var supplied bool
		selector, supplied = os.LookupEnv("LLM_PROXY_LIVE_VERTEX_PROJECT_MODEL")
		if supplied && selector == "" {
			t.Fatal("LLM_PROXY_LIVE_VERTEX_PROJECT_MODEL must be a nonempty configured model ID")
		}
	}
	catalog := testfixtures.ShippedProviderCatalog(t)
	offerings := vertexQualificationOfferings(catalog.ModelCatalog().Offerings, provider, selector)
	if len(offerings) == 0 {
		t.Fatalf("no enabled %s text offering matches the selected qualification", provider)
	}
	apiKey := os.Getenv(credentialEnvironment)
	audioFile := os.Getenv("LLM_PROXY_LIVE_VERTEX_AUDIO")
	if apiKey == "" || audioFile == "" {
		t.Fatalf("%s and LLM_PROXY_LIVE_VERTEX_AUDIO are required", credentialEnvironment)
	}
	audio, err := os.ReadFile(audioFile)
	if err != nil {
		t.Fatal("read Vertex acceptance audio failed")
	}
	var dictationModel string
	var router http.Handler
	if project {
		projectURL := os.Getenv("VERTEX_PROJECT_BASE_URL")
		if projectURL == "" {
			t.Fatal("VERTEX_PROJECT_BASE_URL is required")
		}
		config := proxy.Configuration{ProviderCatalog: catalog, AssetStorePath: t.TempDir()}
		router = newOperationalProviderKeyVerificationRouter(t, config, zap.NewNop().Sugar(), t.TempDir()+"/managed.db", 45)
		secret = assignVertexProjectConnection(t, router, managementSessionCookie(t, "vertex-project-live"), apiKey, projectURL)
	} else {
		text := qualificationDefaultOffering(t, catalog, provider, proxy.ModelOperationText)
		dictationModel = qualificationDefaultOffering(t, catalog, provider, proxy.ModelOperationDictation).Model
		tenant := proxy.ManagedTenantTestConfiguration{
			Secret:       secret,
			Defaults:     proxy.TenantDefaults{Provider: provider, Model: text.Model, TranscriptionProvider: provider, TranscriptionModel: dictationModel},
			ProviderKeys: map[string]string{provider: apiKey},
		}
		router, err = proxy.BuildRouterWithManagedTenantForTest(t, proxy.Configuration{
			ProviderCatalog: catalog, AssetStorePath: t.TempDir(), RequestTimeoutSeconds: 45,
		}, zap.NewNop().Sugar(), tenant)
		if err != nil {
			t.Fatal("build Vertex acceptance proxy failed")
		}
	}
	server := httptest.NewServer(router)
	defer server.Close()
	client := &http.Client{Timeout: 50 * time.Second}
	picture := image.NewRGBA(image.Rect(0, 0, 32, 32))
	for y := range 32 {
		for x := range 32 {
			picture.Set(x, y, color.RGBA{R: 255, A: 255})
		}
	}
	var imageBytes bytes.Buffer
	if err := png.Encode(&imageBytes, picture); err != nil {
		t.Fatal(err)
	}
	for _, offering := range offerings {
		model := offering.Model
		maxTokens := 4096
		if offering.OutputTokenLimit > 0 {
			maxTokens = min(maxTokens, offering.OutputTokenLimit)
		}
		for _, scenario := range vertexQualificationCases(offering) {
			t.Run(model+"/"+scenario, func(t *testing.T) {
				message := map[string]any{"role": "user", "content": "Return only the word OK."}
				payload := map[string]any{"model": model, "max_tokens": maxTokens, "messages": []any{message}}
				expected := "ok"
				switch scenario {
				case "schema":
					payload["structured_output"] = map[string]any{"schema": map[string]any{"type": "object", "properties": map[string]any{"answer": map[string]any{"type": "string", "enum": []string{"OK"}}}, "required": []string{"answer"}, "additionalProperties": false}}
				case "image":
					message["content"] = "Name the dominant color in this image. Return only the color."
					message["attachments"] = []any{map[string]string{"type": "image", "mime_type": "image/png", "data": base64.StdEncoding.EncodeToString(imageBytes.Bytes())}}
					expected = "red"
				case "audio":
					message["content"] = "Transcribe this audio. Return only the transcript."
					message["attachments"] = []any{map[string]string{"type": "audio", "mime_type": "audio/wav", "data": base64.StdEncoding.EncodeToString(audio)}}
					expected = "quick brown fox"
				}
				if offering.StructuredOutput != nil && (scenario == "image" || scenario == "audio") {
					payload["structured_output"] = map[string]any{"schema": map[string]any{"type": "object", "properties": map[string]any{"answer": map[string]string{"type": "string"}}, "required": []string{"answer"}, "additionalProperties": false}}
				}
				body, _ := json.Marshal(payload)
				request, err := testhttp.NewBearerRequest(http.MethodPost, server.URL+"/v2?"+"provider="+provider, bytes.NewReader(body), secret)
				if err != nil {
					t.Fatal(err)
				}
				if scenario != "schema" && scenario != "image" && scenario != "audio" {
					query := url.Values{"provider": {provider}, "model": {model}, "prompt": {"Return only the word OK."}, "max_tokens": {strconv.Itoa(maxTokens)}}
					if scenario != "default" {
						query.Set("reasoning_effort", scenario)
					}
					request, err = testhttp.NewBearerRequest(http.MethodGet, server.URL+"/?"+query.Encode(), nil, secret)
					if err != nil {
						t.Fatal(err)
					}
				}
				request.Header.Set("Content-Type", "application/json")
				request.Header.Set("Idempotency-Key", "vertex-live-"+model+"-"+scenario)
				started := time.Now()
				response, err := client.Do(request)
				if err != nil {
					t.Fatal("Vertex public request failed")
				}
				result, readErr := io.ReadAll(response.Body)
				response.Body.Close()
				accepted := readErr == nil && response.StatusCode == http.StatusOK && strings.Contains(strings.ToLower(string(result)), expected)
				if scenario == "schema" || (project && offering.StructuredOutput != nil && (scenario == "image" || scenario == "audio")) {
					var answer struct{ Answer string }
					accepted = accepted && json.Unmarshal(result, &answer) == nil
					if scenario == "schema" {
						accepted = accepted && answer.Answer == "OK"
					} else {
						accepted = accepted && strings.Contains(strings.ToLower(answer.Answer), expected)
					}
				}
				evidenceValues := map[string]any{"provider": provider, "model": model, "case": scenario, "http_status": response.StatusCode, "total_tokens": response.Header.Get("X-LLM-Proxy-Total-Tokens"), "elapsed_ms": time.Since(started).Milliseconds()}
				if project {
					input, _ := strconv.Atoi(response.Header.Get("X-LLM-Proxy-Request-Tokens"))
					output, _ := strconv.Atoi(response.Header.Get("X-LLM-Proxy-Response-Tokens"))
					total, _ := strconv.Atoi(response.Header.Get("X-LLM-Proxy-Total-Tokens"))
					requestID := response.Header.Get("X-LLM-Proxy-Request-ID")
					accepted = accepted && input > 0 && output > 0 && total == input+output && requestID != ""
					evidenceValues["request_tokens"] = input
					evidenceValues["response_tokens"] = output
					evidenceValues["request_id"] = requestID
				}
				evidenceValues["accepted"] = accepted
				evidence, _ := json.Marshal(evidenceValues)
				t.Logf("VERTEX_EVIDENCE %s", evidence)
				if !accepted {
					t.Errorf("public response=%s", result)
				}
			})
		}
	}
	if project {
		return
	}
	for _, path := range []string{"/dictate?provider=vertex&model=" + url.QueryEscape(dictationModel), "/v1/audio/transcriptions"} {
		t.Run(path[:strings.Index(path+"?", "?")], func(t *testing.T) {
			var body bytes.Buffer
			writer := multipart.NewWriter(&body)
			field := "audio"
			if strings.HasPrefix(path, "/v1/") {
				field = "file"
				if err := writer.WriteField("model", "vertex/"+dictationModel); err != nil {
					t.Fatal(err)
				}
			}
			part, err := writer.CreateFormFile(field, "speech.wav")
			if err != nil {
				t.Fatal(err)
			}
			if _, err = part.Write(audio); err != nil {
				t.Fatal(err)
			}
			if err = writer.Close(); err != nil {
				t.Fatal(err)
			}
			request, err := testhttp.NewBearerRequest(http.MethodPost, server.URL+path, &body, TestSecret)
			if err != nil {
				t.Fatal(err)
			}
			request.Header.Set("Content-Type", writer.FormDataContentType())
			request.Header.Set("Authorization", "Bearer "+TestSecret)
			started := time.Now()
			response, err := client.Do(request)
			if err != nil {
				t.Fatal("Vertex dictation request failed")
			}
			result, readErr := io.ReadAll(response.Body)
			response.Body.Close()
			accepted := response.StatusCode == 200 && readErr == nil && strings.Contains(strings.ToLower(string(result)), "quick brown fox")
			evidence, _ := json.Marshal(map[string]any{"model": dictationModel, "case": strings.Split(path, "?")[0], "http_status": response.StatusCode, "accepted": accepted, "elapsed_ms": time.Since(started).Milliseconds()})
			t.Logf("VERTEX_EVIDENCE %s", evidence)
			if !accepted {
				t.Errorf("public dictation response=%s", result)
			}
		})
	}

}
