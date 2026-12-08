package proxy_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/tyemirov/llm-proxy/internal/proxy"
	"github.com/tyemirov/llm-proxy/internal/testfixtures"
	"github.com/tyemirov/llm-proxy/pkg/llmproxyclient"
	"go.uber.org/zap"
)

const protocolFixtureProviderSecret = "provider-fixture-secret"

func TestClientProtocolsSharedAdapterCatalog(t *testing.T) {
	catalog, fixtures := testfixtures.ProviderCatalogWithProtocolFixtures(t)
	expected := map[string]bool{
		protocolFixtureKey(proxy.CatalogProtocolOpenAIResponses, "", "", "pollable_resource", proxy.ModelOperationText):                                                                                    true,
		protocolFixtureKey(proxy.CatalogProtocolDashScopeResponses, "", "", "synchronous_completion", proxy.ModelOperationText):                                                                            true,
		protocolFixtureKey(proxy.CatalogProtocolXAIResponses, "", "", "synchronous_completion", proxy.ModelOperationText):                                                                                  true,
		protocolFixtureKey(proxy.CatalogProtocolOpenAIChatCompletions, proxy.CatalogProtocolVariationMaxTokens, "", "synchronous_completion", proxy.ModelOperationText):                                    true,
		protocolFixtureKey(proxy.CatalogProtocolOpenAIChatCompletions, proxy.CatalogProtocolVariationMaxCompletionTokens, "", "synchronous_completion", proxy.ModelOperationText):                          true,
		protocolFixtureKey(proxy.CatalogProtocolOpenAIChatCompletions, proxy.CatalogProtocolVariationMaxTokens, proxy.CatalogProtocolVariationQianfan, "synchronous_completion", proxy.ModelOperationText): true,
		protocolFixtureKey(proxy.CatalogProtocolGeminiInteractions, "", "", "pollable_resource", proxy.ModelOperationText):                                                                                 true,
		protocolFixtureKey(proxy.CatalogProtocolGeminiInteractions, "", "", "synchronous_completion", proxy.ModelOperationText):                                                                            true,
		protocolFixtureKey(proxy.CatalogProtocolAnthropicMessages, "", "", "synchronous_completion", proxy.ModelOperationText):                                                                             true,
		protocolFixtureKey(proxy.CatalogProtocolVertexGenerateContent, "", "", "synchronous_completion", proxy.ModelOperationText):                                                                         true,
		protocolFixtureKey(proxy.CatalogProtocolMultipartTranscription, proxy.CatalogProtocolVariationTranscriptionModel, "", "synchronous_completion", proxy.ModelOperationDictation):                     true,
		protocolFixtureKey(proxy.CatalogProtocolMultipartTranscription, proxy.CatalogProtocolVariationTranscriptionModelOmitted, "", "synchronous_completion", proxy.ModelOperationDictation):              true,
		protocolFixtureKey(proxy.CatalogProtocolMetaTranscription, "", "", "synchronous_completion", proxy.ModelOperationDictation):                                                                        true,
		protocolFixtureKey(proxy.CatalogProtocolGeminiInteractions, "", "", "synchronous_completion", proxy.ModelOperationDictation):                                                                       true,
		protocolFixtureKey(proxy.CatalogProtocolVertexGenerateContent, "", "", "synchronous_completion", proxy.ModelOperationDictation):                                                                    true,
	}
	providersByProtocol := map[string]map[string]bool{}
	authenticationKindsByProtocol := map[string]map[string]bool{}
	for _, provider := range catalog.Schema().Providers {
		for _, transport := range provider.Transports {
			if providersByProtocol[transport.Components.RequestCodec.ID] == nil {
				providersByProtocol[transport.Components.RequestCodec.ID] = map[string]bool{}
				authenticationKindsByProtocol[transport.Components.RequestCodec.ID] = map[string]bool{}
			}
			providersByProtocol[transport.Components.RequestCodec.ID][provider.ID] = true
			authenticationKindsByProtocol[transport.Components.RequestCodec.ID][transport.Components.Authentication.Kind] = true
		}
	}
	for _, fixture := range fixtures {
		if fixture.RequestCodec == "" || fixture.Provider == "" || fixture.Model == "" || fixture.Operation == "" ||
			fixture.Lifecycle == "" || fixture.EndpointPath == "" || fixture.AuthenticationHeader == "" {
			t.Fatalf("incomplete protocol fixture: %+v", fixture)
		}
		providers := providersByProtocol[fixture.RequestCodec]
		if len(providers) < 2 || !providers[fixture.Provider] {
			t.Fatalf("protocol=%s providers=%v fixture=%s", fixture.RequestCodec, providers, fixture.Provider)
		}
		if len(authenticationKindsByProtocol[fixture.RequestCodec]) < 2 {
			t.Fatalf("request codec=%s authentication kinds=%v", fixture.RequestCodec, authenticationKindsByProtocol[fixture.RequestCodec])
		}
		key := protocolFixtureKey(fixture.RequestCodec, fixture.RequestVariation, fixture.ResponseVariation, fixture.Lifecycle, fixture.Operation)
		if !expected[key] {
			t.Fatalf("unexpected executable adapter fixture: %+v", fixture)
		}
		delete(expected, key)
	}
	if len(expected) != 0 {
		t.Fatalf("missing executable adapter fixtures: %v", expected)
	}
}

func protocolFixtureKey(requestCodec string, requestVariation string, responseVariation string, lifecycle string, operation string) string {
	return strings.Join([]string{requestCodec, requestVariation, responseVariation, lifecycle, operation}, "/")
}

func TestClientProtocolsSharedAdapterExecution(t *testing.T) {
	catalog, fixtures := testfixtures.ProviderCatalogWithProtocolFixtures(t)
	for _, fixture := range fixtures {
		fixture := fixture
		t.Run(protocolFixtureKey(fixture.RequestCodec, fixture.RequestVariation, fixture.ResponseVariation, fixture.Lifecycle, fixture.Operation), func(t *testing.T) {
			var calls atomic.Int32
			upstream := httptest.NewServer(http.HandlerFunc(func(responseWriter http.ResponseWriter, request *http.Request) {
				calls.Add(1)
				body, readError := io.ReadAll(request.Body)
				if readError != nil {
					t.Fatal(readError)
				}
				if !strings.HasPrefix(request.URL.Path, fixture.EndpointPath) {
					t.Errorf("path=%s want_prefix=%s", request.URL.Path, fixture.EndpointPath)
				}
				if request.Header.Get(fixture.AuthenticationHeader) != fixture.AuthenticationPrefix+protocolFixtureProviderSecret {
					t.Errorf("provider authentication header=%s", fixture.AuthenticationHeader)
				}
				if bytes.Contains(body, []byte(protocolFixtureTenantSecret(fixture))) {
					t.Error("tenant credential reached provider")
				}
				switch fixture.RequestCodec {
				case proxy.CatalogProtocolOpenAIResponses, proxy.CatalogProtocolXAIResponses, proxy.CatalogProtocolDashScopeResponses:
					var payload map[string]any
					if err := json.Unmarshal(body, &payload); err != nil {
						t.Fatal(err)
					}
					if fixture.RequestCodec == proxy.CatalogProtocolOpenAIResponses {
						if payload["background"] != true || payload["store"] != true {
							t.Errorf("OpenAI lifecycle payload=%v", payload)
						}
					} else {
						if payload["store"] != false {
							t.Errorf("synchronous storage=%v", payload)
						}
						if _, present := payload["background"]; present {
							t.Error("synchronous request contains background")
						}
						if _, present := payload["previous_response_id"]; present {
							t.Error("synchronous request contains stored response state")
						}
					}
				}
				writeProtocolFixtureResponse(t, responseWriter, fixture)
			}))
			defer upstream.Close()

			endpoints := proxy.NewEndpoints()
			endpoints.SetProviderBaseURL(fixture.Provider, upstream.URL)
			tenantSecret := protocolFixtureTenantSecret(fixture)
			defaults := proxy.TenantDefaults{}
			textModels := map[string]string{}
			if fixture.Operation == proxy.ModelOperationText {
				defaults.Provider = fixture.Provider
				defaults.Model = fixture.Model
				textModels[fixture.Provider] = fixture.Model
			} else {
				defaults.TranscriptionProvider = fixture.Provider
				defaults.TranscriptionModel = fixture.Model
			}
			tenant := proxy.ManagedTenantTestConfiguration{
				ID: fixture.Provider, Secret: tenantSecret, Defaults: defaults,
				ProviderKeys:       map[string]string{fixture.Provider: protocolFixtureProviderSecret},
				ProviderTextModels: textModels,
			}
			router, routerError := buildRouterWithManagedTenant(t, proxy.Configuration{
				ProviderCatalog: catalog, Endpoints: endpoints, AssetStorePath: t.TempDir(),
			}, zap.NewNop().Sugar(), tenant)
			if routerError != nil {
				t.Fatal(routerError)
			}
			server := httptest.NewServer(router)
			defer server.Close()

			clientConfiguration, configurationError := llmproxyclient.NewConfig(llmproxyclient.ConfigInput{
				Protocol: llmproxyclient.ProtocolOpenAIResponses, BaseURL: server.URL,
				Secret: tenantSecret, Provider: fixture.Provider,
			})
			if configurationError != nil {
				t.Fatal(configurationError)
			}
			client, clientError := llmproxyclient.NewClient(clientConfiguration, server.Client())
			if clientError != nil {
				t.Fatal(clientError)
			}
			capabilities, capabilitiesError := client.GetPublicCapabilities(context.Background())
			if capabilitiesError != nil {
				t.Fatal(capabilitiesError)
			}
			assertProtocolFixtureDiscovered(t, capabilities, fixture)
			if fixture.Operation == proxy.ModelOperationText {
				exerciseProtocolFixtureText(t, client, fixture)
			} else {
				exerciseProtocolFixtureDictation(t, server, tenantSecret, fixture)
			}
			expectedCalls := int32(1)
			if fixture.RequestCodec == proxy.CatalogProtocolGeminiInteractions && fixture.Lifecycle == "pollable_resource" {
				expectedCalls = 2
			}
			if calls.Load() != expectedCalls {
				t.Fatalf("provider calls=%d want=%d", calls.Load(), expectedCalls)
			}
		})
	}
}

func TestClientProtocolsResponsesIncompleteVariations(t *testing.T) {
	catalog, fixtures := testfixtures.ProviderCatalogWithProtocolFixtures(t)
	for _, scenario := range []struct {
		codec  string
		reason string
		calls  int32
	}{
		{proxy.CatalogProtocolXAIResponses, "max_output_tokens", 2},
		{proxy.CatalogProtocolXAIResponses, "provider_limit", 1},
		{proxy.CatalogProtocolXAIResponses, "", 1},
		{proxy.CatalogProtocolDashScopeResponses, "max_output_tokens", 2},
		{proxy.CatalogProtocolDashScopeResponses, "provider_limit", 1},
		{proxy.CatalogProtocolDashScopeResponses, "", 1},
	} {
		t.Run(scenario.codec+"/"+scenario.reason, func(t *testing.T) {
			fixture := findProtocolFixture(t, fixtures, scenario.codec, proxy.ModelOperationText)
			var calls atomic.Int32
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if calls.Add(1) == 1 {
					_, _ = io.WriteString(w, `{"status":"incomplete","incomplete_details":{"reason":"`+scenario.reason+`"},"output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"partial "}]}],"usage":{"input_tokens":2,"output_tokens":3,"total_tokens":5}}`)
					return
				}
				writeProtocolFixtureResponse(t, w, fixture)
			}))
			defer upstream.Close()
			server, client := newProtocolFixtureTextClient(t, catalog, fixture, upstream.URL)
			defer server.Close()
			request, err := llmproxyclient.NewMessagesRequest(llmproxyclient.MessagesRequestInput{
				Model: fixture.Model, Messages: []llmproxyclient.MessageInput{{Role: "user", Content: "fixture request"}},
			})
			if err != nil {
				t.Fatal(err)
			}
			result, completionError := client.PostMessagesCompletion(context.Background(), request)
			if scenario.calls == 1 {
				if completionError == nil {
					t.Fatal("accepted incomplete result without max_output_tokens reason")
				}
			} else {
				if completionError != nil {
					t.Fatal(completionError)
				}
				if result.Text() != "partial fixture result" {
					t.Fatalf("continued text=%q", result.Text())
				}
				if result.Usage() == nil || result.Usage().TotalTokens() != 10 {
					t.Fatalf("continuation usage=%v", result.Usage())
				}
			}
			if calls.Load() != scenario.calls {
				t.Fatalf("calls=%d want=%d", calls.Load(), scenario.calls)
			}
		})
	}
}

func TestClientProtocolsQualificationFaults(t *testing.T) {
	catalog, fixtures := testfixtures.ProviderCatalogWithProtocolFixtures(t)
	fixture := findProtocolFixture(t, fixtures, proxy.CatalogProtocolOpenAIChatCompletions, proxy.ModelOperationText)
	for _, scenario := range []struct {
		name       string
		baseSuffix string
		response   string
	}{
		{name: "wrong endpoint", baseSuffix: "/wrong", response: `{"choices":[{"message":{"content":"fixture result"},"finish_reason":"stop"}],"usage":{"prompt_tokens":2,"completion_tokens":3,"total_tokens":5}}`},
		{name: "malformed result", response: `{}`},
		{name: "incorrect usage total", response: `{"choices":[{"message":{"content":"fixture result"},"finish_reason":"stop"}],"usage":{"prompt_tokens":2,"completion_tokens":3,"total_tokens":6}}`},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			var calls atomic.Int32
			upstream := httptest.NewServer(http.HandlerFunc(func(responseWriter http.ResponseWriter, request *http.Request) {
				calls.Add(1)
				responseWriter.Header().Set("Content-Type", "application/json")
				if request.URL.Path != fixture.EndpointPath {
					http.NotFound(responseWriter, request)
					return
				}
				_, _ = io.WriteString(responseWriter, scenario.response)
			}))
			defer upstream.Close()
			server, client := newProtocolFixtureTextClient(t, catalog, fixture, upstream.URL+scenario.baseSuffix)
			defer server.Close()
			request, requestError := llmproxyclient.NewMessagesRequest(llmproxyclient.MessagesRequestInput{
				Model: fixture.Model, Messages: []llmproxyclient.MessageInput{{Role: "user", Content: "fixture request"}},
			})
			if requestError != nil {
				t.Fatal(requestError)
			}
			result, completionError := client.PostMessagesCompletion(context.Background(), request)
			if completionError == nil {
				completionError = validateProtocolFixtureCompletion(result, fixture)
			}
			if completionError == nil {
				t.Fatal("qualification fault was accepted")
			}
			if calls.Load() != 1 {
				t.Fatalf("provider calls=%d want=1", calls.Load())
			}
		})
	}

	var calls atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(responseWriter http.ResponseWriter, request *http.Request) {
		calls.Add(1)
		responseWriter.WriteHeader(http.StatusInternalServerError)
	}))
	defer upstream.Close()
	server, _ := newProtocolFixtureTextClient(t, catalog, fixture, upstream.URL)
	defer server.Close()
	for _, scenario := range []struct {
		name, credential, body, message string
		status                          int
	}{
		{name: "unsupported field", credential: protocolFixtureTenantSecret(fixture), body: `{"model":"` + fixture.Provider + `/` + fixture.Model + `","input":"fixture request","temperature":0.5}`, status: http.StatusBadRequest},
		{name: "invalid credential", credential: "invalid", body: `{"model":"` + fixture.Provider + `/` + fixture.Model + `","input":"fixture request"}`, message: "The API key is invalid.", status: http.StatusUnauthorized},
		{name: "missing credential", body: `{"model":"` + fixture.Provider + `/` + fixture.Model + `","input":"fixture request"}`, message: "An API key is required.", status: http.StatusUnauthorized},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			request, requestError := http.NewRequest(http.MethodPost, server.URL+"/v1/responses", strings.NewReader(scenario.body))
			if requestError != nil {
				t.Fatal(requestError)
			}
			if scenario.credential != "" {
				request.Header.Set("Authorization", "Bearer "+scenario.credential)
			}
			request.Header.Set("Content-Type", "application/json")
			response, responseError := server.Client().Do(request)
			if responseError != nil {
				t.Fatal(responseError)
			}
			var envelope struct {
				Error struct {
					Message string `json:"message"`
				} `json:"error"`
			}
			decodeError := json.NewDecoder(response.Body).Decode(&envelope)
			response.Body.Close()
			if response.StatusCode != scenario.status {
				t.Fatalf("status=%d want=%d", response.StatusCode, scenario.status)
			}
			if scenario.message != "" && (decodeError != nil || envelope.Error.Message != scenario.message) {
				t.Fatalf("message=%q decode=%v want=%q", envelope.Error.Message, decodeError, scenario.message)
			}
		})
	}
	if calls.Load() != 0 {
		t.Fatalf("rejected requests dispatched %d provider calls", calls.Load())
	}
}

func findProtocolFixture(t *testing.T, fixtures []testfixtures.ProtocolFixture, protocol string, operation string) testfixtures.ProtocolFixture {
	t.Helper()
	for _, fixture := range fixtures {
		if fixture.RequestCodec == protocol && fixture.Operation == operation {
			return fixture
		}
	}
	t.Fatalf("missing fixture protocol=%s operation=%s", protocol, operation)
	return testfixtures.ProtocolFixture{}
}

func newProtocolFixtureTextClient(t *testing.T, catalog *proxy.ProviderCatalog, fixture testfixtures.ProtocolFixture, upstreamBaseURL string) (*httptest.Server, llmproxyclient.Client) {
	t.Helper()
	endpoints := proxy.NewEndpoints()
	endpoints.SetProviderBaseURL(fixture.Provider, upstreamBaseURL)
	tenantSecret := protocolFixtureTenantSecret(fixture)
	tenant := proxy.ManagedTenantTestConfiguration{
		ID: fixture.Provider, Secret: tenantSecret,
		Defaults:           proxy.TenantDefaults{Provider: fixture.Provider, Model: fixture.Model},
		ProviderKeys:       map[string]string{fixture.Provider: protocolFixtureProviderSecret},
		ProviderTextModels: map[string]string{fixture.Provider: fixture.Model},
	}
	router, routerError := buildRouterWithManagedTenant(t, proxy.Configuration{ProviderCatalog: catalog, Endpoints: endpoints}, zap.NewNop().Sugar(), tenant)
	if routerError != nil {
		t.Fatal(routerError)
	}
	server := httptest.NewServer(router)
	configuration, configurationError := llmproxyclient.NewConfig(llmproxyclient.ConfigInput{
		Protocol: llmproxyclient.ProtocolOpenAIResponses, BaseURL: server.URL,
		Secret: tenantSecret, Provider: fixture.Provider,
	})
	if configurationError != nil {
		server.Close()
		t.Fatal(configurationError)
	}
	client, clientError := llmproxyclient.NewClient(configuration, server.Client())
	if clientError != nil {
		server.Close()
		t.Fatal(clientError)
	}
	return server, client
}

func protocolFixtureTenantSecret(fixture testfixtures.ProtocolFixture) string {
	return "tenant-" + fixture.Provider
}

func writeProtocolFixtureResponse(t *testing.T, responseWriter http.ResponseWriter, fixture testfixtures.ProtocolFixture) {
	t.Helper()
	responseWriter.Header().Set("Content-Type", "application/json")
	switch fixture.RequestCodec {
	case proxy.CatalogProtocolOpenAIResponses, proxy.CatalogProtocolDashScopeResponses, proxy.CatalogProtocolXAIResponses:
		_, _ = io.WriteString(responseWriter, `{"id":"private-response","status":"completed","output":[{"type":"reasoning","encrypted_content":"private-reasoning"},{"type":"message","role":"assistant","content":[{"type":"output_text","text":"fixture result"}]}],"usage":{"input_tokens":2,"output_tokens":3,"total_tokens":5,"output_tokens_details":{"reasoning_tokens":2}}}`)
	case proxy.CatalogProtocolOpenAIChatCompletions:
		_, _ = io.WriteString(responseWriter, `{"id":"private-chat","choices":[{"message":{"content":"fixture result"},"finish_reason":"stop"}],"usage":{"prompt_tokens":2,"completion_tokens":3,"total_tokens":5}}`)
	case proxy.CatalogProtocolAnthropicMessages:
		_, _ = io.WriteString(responseWriter, `{"id":"private-message","content":[{"type":"text","text":"fixture result"}],"stop_reason":"end_turn","usage":{"input_tokens":2,"output_tokens":3}}`)
	case proxy.CatalogProtocolVertexGenerateContent:
		_, _ = io.WriteString(responseWriter, `{"candidates":[{"content":{"parts":[{"text":"fixture result"}]},"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":2,"candidatesTokenCount":3,"thoughtsTokenCount":0,"totalTokenCount":5}}`)
	case proxy.CatalogProtocolGeminiInteractions:
		writeGeminiInteractionSnapshot(t, responseWriter, "private-interaction", "completed", "fixture result", &testGeminiInteractionUsage{Input: 2, Output: 3, Total: 5})
	case proxy.CatalogProtocolMultipartTranscription:
		_, _ = io.WriteString(responseWriter, `{"text":"fixture result","id":"private-transcription"}`)
	case proxy.CatalogProtocolMetaTranscription:
		_, _ = io.WriteString(responseWriter, `{"transcript":"fixture result","sessionId":"private-transcription"}`)
	default:
		t.Fatalf("missing protocol response fixture: %s", fixture.RequestCodec)
	}
}

func assertProtocolFixtureDiscovered(t *testing.T, catalog llmproxyclient.PublicCapabilityCatalog, fixture testfixtures.ProtocolFixture) {
	t.Helper()
	for _, offering := range catalog.Offerings {
		if offering.Provider == fixture.Provider && offering.Model == fixture.Model &&
			offering.WireContract == fixture.RequestCodec && offering.ExecutionLifecycle == fixture.Lifecycle {
			return
		}
	}
	t.Fatalf("fixture route is absent from public capabilities: %+v", fixture)
}

func exerciseProtocolFixtureText(t *testing.T, client llmproxyclient.Client, fixture testfixtures.ProtocolFixture) {
	t.Helper()
	request, requestError := llmproxyclient.NewMessagesRequest(llmproxyclient.MessagesRequestInput{
		Model: fixture.Model, Messages: []llmproxyclient.MessageInput{{Role: "user", Content: "fixture request"}},
	})
	if requestError != nil {
		t.Fatal(requestError)
	}
	result, completionError := client.PostMessagesCompletion(context.Background(), request)
	if completionError != nil {
		t.Fatal(completionError)
	}
	if validationError := validateProtocolFixtureCompletion(result, fixture); validationError != nil {
		t.Fatal(validationError)
	}
}

func validateProtocolFixtureCompletion(result llmproxyclient.CompletionResult, fixture testfixtures.ProtocolFixture) error {
	usage := result.Usage()
	if result.Text() != "fixture result" || result.ResolvedModel() != fixture.Provider+"/"+fixture.Model ||
		usage == nil || usage.InputTokens() != 2 || usage.OutputTokens() != 3 || usage.TotalTokens() != 5 {
		return fmt.Errorf("completion text=%q model=%q usage=%+v", result.Text(), result.ResolvedModel(), usage)
	}
	return nil
}

func exerciseProtocolFixtureDictation(t *testing.T, server *httptest.Server, tenantSecret string, fixture testfixtures.ProtocolFixture) {
	t.Helper()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	if fieldError := form.WriteField("model", fixture.Provider+"/"+fixture.Model); fieldError != nil {
		t.Fatal(fieldError)
	}
	file, fileError := form.CreateFormFile("file", "fixture.wav")
	if fileError != nil {
		t.Fatal(fileError)
	}
	if _, writeError := file.Write(metaTranscriptionWAV(16000, 1)); writeError != nil {
		t.Fatal(writeError)
	}
	if closeError := form.Close(); closeError != nil {
		t.Fatal(closeError)
	}
	request, requestError := http.NewRequest(http.MethodPost, server.URL+"/v1/audio/transcriptions", &body)
	if requestError != nil {
		t.Fatal(requestError)
	}
	request.Header.Set("Authorization", "Bearer "+tenantSecret)
	request.Header.Set("Content-Type", form.FormDataContentType())
	response, responseError := server.Client().Do(request)
	if responseError != nil {
		t.Fatal(responseError)
	}
	defer response.Body.Close()
	responseBody, readError := io.ReadAll(response.Body)
	if readError != nil {
		t.Fatal(readError)
	}
	var result struct {
		Text string `json:"text"`
	}
	if decodeError := json.Unmarshal(responseBody, &result); decodeError != nil || response.StatusCode != http.StatusOK || result.Text != "fixture result" || bytes.Contains(responseBody, []byte("private")) {
		t.Fatalf("dictation status=%d body=%s error=%v", response.StatusCode, responseBody, decodeError)
	}
}
