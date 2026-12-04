package proxy_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/tyemirov/llm-proxy/internal/openapitest"
	"github.com/tyemirov/llm-proxy/internal/proxy"
	"github.com/tyemirov/llm-proxy/internal/testfixtures"
)

func TestClientProtocolsAnthropicProviderMatrix(t *testing.T) {
	contract, err := openapitest.Load("../../docs/openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	catalog, fixtures := testfixtures.ProviderCatalogWithProtocolFixtures(t)
	for _, fixture := range fixtures {
		if fixture.Operation != proxy.ModelOperationText {
			continue
		}
		t.Run(protocolFixtureKey(fixture.RequestCodec, fixture.RequestVariation, fixture.ResponseVariation, fixture.Lifecycle, fixture.Operation), func(t *testing.T) {
			const prompt, system = "matrix request", "matrix system instruction"
			tenantKey := protocolFixtureTenantSecret(fixture)
			var upstreamCalls atomic.Int32
			upstream := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				upstreamCalls.Add(1)
				body, readError := io.ReadAll(request.Body)
				if readError != nil {
					t.Error(readError)
				}
				if !strings.HasPrefix(request.URL.Path, fixture.EndpointPath) {
					t.Errorf("upstream path=%s want_prefix=%s", request.URL.Path, fixture.EndpointPath)
				}
				if request.Header.Get(fixture.AuthenticationHeader) != fixture.AuthenticationPrefix+protocolFixtureProviderSecret {
					t.Error("missing provider credential")
				}
				for _, values := range request.Header {
					for _, value := range values {
						if strings.Contains(value, tenantKey) {
							t.Error("tenant credential reached an upstream header")
						}
					}
				}
				if bytes.Contains(body, []byte(tenantKey)) {
					t.Error("tenant credential reached the upstream body")
				}
				if request.Method == http.MethodPost && (!bytes.Contains(body, []byte(prompt)) || !bytes.Contains(body, []byte(system))) {
					t.Error("upstream request lost the user or system instruction")
				}
				writeProtocolFixtureResponse(t, writer, fixture)
			}))
			t.Cleanup(upstream.Close)
			server, _ := newProtocolFixtureTextClient(t, catalog, fixture, upstream.URL)
			t.Cleanup(server.Close)
			model := fixture.Provider + "/" + fixture.Model
			for _, representation := range []struct {
				name   string
				stream bool
			}{
				{name: "json"},
				{name: "sse", stream: true},
			} {
				t.Run(representation.name, func(t *testing.T) {
					body, marshalError := json.Marshal(map[string]any{
						"model": model, "max_tokens": 64, "stream": representation.stream, "system": system,
						"messages": []map[string]string{{"role": "user", "content": prompt}},
					})
					if marshalError != nil {
						t.Fatal(marshalError)
					}
					request := newAnthropicClientRequest(t, server, http.MethodPost, string(body))
					request.Header.Set("X-Api-Key", tenantKey)
					if err := contract.ValidateRequest(anthropicClientPath, http.MethodPost, request, body); err != nil {
						t.Fatalf("Messages request contract: %v", err)
					}
					response, responseBody := executeAnthropicClientRequest(t, server, request)
					if response.StatusCode != http.StatusOK {
						t.Fatalf("status=%d body=%s", response.StatusCode, responseBody)
					}
					if err := contract.ValidateResponse(anthropicClientPath, http.MethodPost, response.StatusCode, response.Header, responseBody); err != nil {
						t.Fatalf("Messages response contract: %v\n%s", err, responseBody)
					}
					for _, privateValue := range []string{tenantKey, protocolFixtureProviderSecret, "private-"} {
						if bytes.Contains(responseBody, []byte(privateValue)) {
							t.Fatal("Messages response exposes upstream or credential data")
						}
					}
					if representation.stream {
						assertAnthropicFixtureStream(t, responseBody, model)
						return
					}
					var message anthropicFixtureMessage
					if err := json.Unmarshal(responseBody, &message); err != nil {
						t.Fatal(err)
					}
					assertAnthropicFixtureResult(t, message, model)
				})
			}
			expectedCalls := int32(2)
			if fixture.RequestCodec == proxy.CatalogProtocolGeminiInteractions && fixture.Lifecycle == "pollable_resource" {
				expectedCalls = 4
			}
			if upstreamCalls.Load() != expectedCalls {
				t.Fatalf("provider calls=%d want=%d", upstreamCalls.Load(), expectedCalls)
			}
		})
	}
}

type anthropicFixtureMessage struct {
	ID         string `json:"id"`
	Model      string `json:"model"`
	StopReason string `json:"stop_reason"`
	Content    []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"content"`
	Usage struct {
		InputTokens  int `json:"input_tokens"`
		OutputTokens int `json:"output_tokens"`
	} `json:"usage"`
}

func assertAnthropicFixtureResult(t *testing.T, message anthropicFixtureMessage, model string) {
	t.Helper()
	if !strings.HasPrefix(message.ID, "msg_") || message.Model != model || message.StopReason != "end_turn" {
		t.Fatalf("message identity or terminal state: %+v", message)
	}
	if len(message.Content) != 1 || message.Content[0].Type != "text" || message.Content[0].Text != "fixture result" {
		t.Fatalf("message content: %+v", message.Content)
	}
	if message.Usage.InputTokens != 2 || message.Usage.OutputTokens != 3 {
		t.Fatalf("message usage: %+v", message.Usage)
	}
}

func assertAnthropicFixtureStream(t *testing.T, body []byte, model string) {
	t.Helper()
	frames := strings.Split(strings.TrimSpace(string(body)), "\n\n")
	expectedEvents := []string{"message_start", "content_block_start", "content_block_delta", "content_block_stop", "message_delta", "message_stop"}
	if len(frames) != len(expectedEvents) {
		t.Fatalf("event count=%d want=%d", len(frames), len(expectedEvents))
	}
	var message anthropicFixtureMessage
	for index, expectedEvent := range expectedEvents {
		data, ok := strings.CutPrefix(frames[index], "event: "+expectedEvent+"\ndata: ")
		if !ok {
			t.Fatalf("event[%d] does not start with %s", index, expectedEvent)
		}
		var payload struct {
			Message anthropicFixtureMessage `json:"message"`
			Delta   struct {
				Text       string `json:"text"`
				StopReason string `json:"stop_reason"`
			} `json:"delta"`
			ContentBlock struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content_block"`
			Usage struct {
				OutputTokens int `json:"output_tokens"`
			} `json:"usage"`
		}
		if err := json.Unmarshal([]byte(data), &payload); err != nil {
			t.Fatalf("parse %s event: %v", expectedEvent, err)
		}
		switch expectedEvent {
		case "message_start":
			message = payload.Message
			if message.Usage.OutputTokens != 0 {
				t.Fatalf("stream starts with %d output tokens", message.Usage.OutputTokens)
			}
		case "content_block_start":
			message.Content = append(message.Content, payload.ContentBlock)
		case "content_block_delta":
			message.Content[0].Text += payload.Delta.Text
		case "message_delta":
			message.StopReason = payload.Delta.StopReason
			message.Usage.OutputTokens = payload.Usage.OutputTokens
		}
	}
	assertAnthropicFixtureResult(t, message, model)
}
