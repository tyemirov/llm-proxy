package integration_test

import (
	"github.com/tyemirov/llm-proxy/internal/testfixtures"
	"github.com/tyemirov/llm-proxy/internal/testhttp"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"testing"

	"github.com/tyemirov/llm-proxy/internal/proxy"
	"github.com/tyemirov/llm-proxy/internal/testfixtures/catalogdata"
	"go.uber.org/zap"
)

const (
	// toolsField identifies the tools request field.
	toolsField = "tools"
	// toolChoiceField identifies the tool_choice request field.
	toolChoiceField = "tool_choice"
	// reasoningField identifies the reasoning request field.
	reasoningField = "reasoning"
	// effortField identifies the effort field within the reasoning object.
	effortField = "effort"
	// typeField identifies the type field within a tool descriptor.
	typeField = "type"
	// toolChoiceAutoValue is the expected value of the tool_choice field when web search is enabled.
	toolChoiceAutoValue = "auto"
	// reasoningEffortHighValue is the saved tenant reasoning effort for the GPT-5 family.
	reasoningEffortHighValue = "high"
	// toolTypeWebSearchValue is the expected tool type when web search is requested.
	toolTypeWebSearchValue = "web_search"
	// toolChoiceMismatchFormat reports an unexpected tool_choice value.
	toolChoiceMismatchFormat = "tool_choice=%v want=%v"
	// reasoningMissingFormat reports a missing reasoning field in the payload.
	reasoningMissingFormat = "reasoning missing in payload: %v"
	// reasoningEffortMismatchFormat reports an unexpected reasoning effort value.
	reasoningEffortMismatchFormat = "reasoning effort=%v want=%v"
)

// newIntegrationServerWithTimeout builds the application server pointing at the stub OpenAI server with a configurable request timeout.
func newIntegrationServerWithTimeout(testingInstance *testing.T, openAIServer *httptest.Server, requestTimeoutSeconds int) *httptest.Server {
	testingInstance.Helper()
	endpoints := proxy.NewEndpoints()
	endpoints.SetModelsURL(openAIServer.URL + integrationModelsPath)
	endpoints.SetResponsesURL(openAIServer.URL + integrationResponsesPath)
	originalClient := proxy.HTTPClient
	proxy.HTTPClient = openAIServer.Client()
	testingInstance.Cleanup(func() { proxy.HTTPClient = originalClient })
	logger, _ := zap.NewDevelopment()
	testingInstance.Cleanup(func() { _ = logger.Sync() })
	router, buildRouterError := buildIntegrationRouter(testingInstance, proxy.Configuration{
		LogLevel:              logLevelDebug,
		UpstreamCapacity:      testfixtures.UpstreamCapacity(1, 4),
		RequestTimeoutSeconds: requestTimeoutSeconds,
		Endpoints:             endpoints,
	}, logger.Sugar())
	if buildRouterError != nil {
		testingInstance.Fatalf(buildRouterErrorFormat, buildRouterError)
	}
	server := httptest.NewServer(router)
	testingInstance.Cleanup(server.Close)
	return server
}

// TestProxyResponseDelivery verifies responses with and without web search.
func TestProxyResponseDelivery(testingInstance *testing.T) {
	testCases := []struct {
		name       string
		webSearch  bool
		body       string
		checkTools bool
	}{
		{name: "plain", webSearch: false, body: integrationOKBody},
		{name: "web_search", webSearch: true, body: integrationSearchBody, checkTools: true},
	}
	for _, testCase := range testCases {
		testingInstance.Run(testCase.name, func(subTest *testing.T) {
			var captured any
			var captureTarget *any
			if testCase.checkTools {
				captureTarget = &captured
			}
			openAIServer := newOpenAIServer(subTest, testCase.body, captureTarget)
			subTest.Cleanup(openAIServer.Close)
			applicationServer := newIntegrationServer(subTest, openAIServer)
			requestURL := applicationServer.URL + "?prompt=ping"
			if testCase.webSearch {
				requestURL += "&web_search=true"
			}
			httpResponse, requestError := testhttp.Get(http.DefaultClient, requestURL, integrationServiceSecret)
			if requestError != nil {
				subTest.Fatalf(requestErrorFormat, requestError)
			}
			defer httpResponse.Body.Close()
			if httpResponse.StatusCode != http.StatusOK {
				responseBody, _ := io.ReadAll(httpResponse.Body)
				subTest.Fatalf(unexpectedStatusFormat, httpResponse.StatusCode, string(responseBody))
			}
			responseBytes, _ := io.ReadAll(httpResponse.Body)
			if string(responseBytes) != testCase.body {
				subTest.Fatalf(bodyMismatchFormat, string(responseBytes), testCase.body)
			}
			if testCase.checkTools {
				capturedMap, _ := captured.(map[string]any)
				tools, ok := capturedMap["tools"].([]any)
				if !ok || len(tools) == 0 {
					subTest.Fatal(toolsMissingMessage)
				}
				first, _ := tools[0].(map[string]any)
				if first["type"] != "web_search" {
					subTest.Fatalf(toolTypeMismatchFormat, first["type"])
				}
			}
		})
	}
}

// TestProxyGPT5SavedReasoningEffortFollowsTheResolvedRoute verifies that a
// tenant default is forwarded to an explicitly selected supported model with
// and without web search.
func TestProxyGPT5SavedReasoningEffortFollowsTheResolvedRoute(testingInstance *testing.T) {
	for _, webSearchEnabled := range []bool{false, true} {
		testingInstance.Run("web_search="+strconv.FormatBool(webSearchEnabled), func(subTest *testing.T) {
			var capturedPayload any
			openAIServer := newOpenAIServer(subTest, integrationSearchBody, &capturedPayload)
			subTest.Cleanup(openAIServer.Close)
			applicationServer := newIntegrationServerWithDefaults(subTest, openAIServer, proxy.TenantDefaults{
				Provider:              proxy.ProviderNameOpenAI,
				Model:                 "gpt-6.2-sol",
				TranscriptionProvider: proxy.ProviderNameOpenAI,
				TranscriptionModel:    catalogdata.DefaultTranscriptionModel,
				ReasoningEffort:       reasoningEffortHighValue,
			})
			requestURL, _ := url.Parse(applicationServer.URL)
			queryValues := requestURL.Query()
			queryValues.Set(promptQueryParameter, promptValue)

			queryValues.Set(adaptiveModelQueryParameter, "gpt-6.2-sol")
			if webSearchEnabled {
				queryValues.Set(webSearchQueryParameter, "true")
			}
			requestURL.RawQuery = queryValues.Encode()
			httpResponse, requestError := testhttp.Get(http.DefaultClient,

				requestURL.String(), integrationServiceSecret,
			)
			if requestError != nil {
				subTest.Fatalf(requestErrorFormat, requestError)
			}
			defer httpResponse.Body.Close()
			if httpResponse.StatusCode != http.StatusOK {
				responseBody, _ := io.ReadAll(httpResponse.Body)
				subTest.Fatalf(unexpectedStatusFormat, httpResponse.StatusCode, string(responseBody))
			}
			_, _ = io.ReadAll(httpResponse.Body)
			payloadMap, _ := capturedPayload.(map[string]any)
			if webSearchEnabled {
				toolsValue, ok := payloadMap[toolsField].([]any)
				if !ok || len(toolsValue) == 0 {
					subTest.Fatalf(toolsMissingFormat, payloadMap)
				}
				firstTool, _ := toolsValue[0].(map[string]any)
				if firstTool[typeField] != toolTypeWebSearchValue {
					subTest.Fatalf(toolTypeMismatchFormat, firstTool[typeField])
				}
				toolChoiceValue, ok := payloadMap[toolChoiceField].(string)
				if !ok || toolChoiceValue != toolChoiceAutoValue {
					subTest.Fatalf(toolChoiceMismatchFormat, payloadMap[toolChoiceField], toolChoiceAutoValue)
				}
			} else if _, hasTools := payloadMap[toolsField]; hasTools {
				subTest.Fatalf("unexpected tools in non-search payload: %v", payloadMap)
			}
			reasoningValue, ok := payloadMap[reasoningField].(map[string]any)
			if !ok {
				subTest.Fatalf(reasoningMissingFormat, payloadMap)
			}
			effortValue, ok := reasoningValue[effortField].(string)
			if !ok || effortValue != reasoningEffortHighValue {
				subTest.Fatalf(reasoningEffortMismatchFormat, reasoningValue[effortField], reasoningEffortHighValue)
			}
		})
	}
}

func TestProxyGPT5MiniSavedReasoningEffortFollowsTheResolvedRoute(testingInstance *testing.T) {
	var capturedPayload any
	openAIServer := newOpenAIServer(testingInstance, integrationOKBody, &capturedPayload)
	testingInstance.Cleanup(openAIServer.Close)
	applicationServer := newIntegrationServerWithDefaults(testingInstance, openAIServer, proxy.TenantDefaults{
		Provider:              proxy.ProviderNameOpenAI,
		Model:                 "gpt-6-luna",
		TranscriptionProvider: proxy.ProviderNameOpenAI,
		TranscriptionModel:    catalogdata.DefaultTranscriptionModel,
		ReasoningEffort:       reasoningEffortHighValue,
	})

	httpResponse, requestError := testhttp.Get(http.DefaultClient, applicationServer.URL+"?prompt="+url.QueryEscape(promptValue), integrationServiceSecret)
	if requestError != nil {
		testingInstance.Fatalf(requestErrorFormat, requestError)
	}
	defer httpResponse.Body.Close()
	if httpResponse.StatusCode != http.StatusOK {
		responseBody, _ := io.ReadAll(httpResponse.Body)
		testingInstance.Fatalf(unexpectedStatusFormat, httpResponse.StatusCode, string(responseBody))
	}
	_, _ = io.ReadAll(httpResponse.Body)
	payloadMap, _ := capturedPayload.(map[string]any)
	if payloadMap["model"] != "gpt-6-luna" {
		testingInstance.Fatalf("model=%v want=%s", payloadMap["model"], "gpt-6-luna")
	}
	if _, hasTemperature := payloadMap["temperature"]; hasTemperature {
		testingInstance.Fatalf(temperatureOmittedFormat, "gpt-6-luna", payloadMap["temperature"])
	}
	if _, hasTools := payloadMap[toolsField]; hasTools {
		testingInstance.Fatalf("unexpected tools in GPT-5 mini payload: %v", payloadMap)
	}
	reasoningValue, ok := payloadMap[reasoningField].(map[string]any)
	if !ok {
		testingInstance.Fatalf(reasoningMissingFormat, payloadMap)
	}
	if reasoningValue[effortField] != reasoningEffortHighValue {
		testingInstance.Fatalf(reasoningEffortMismatchFormat, reasoningValue[effortField], reasoningEffortHighValue)
	}
}

func TestProxyGPT56SavedReasoningEffortFollowsTheResolvedRoute(testingInstance *testing.T) {
	var capturedPayload any
	openAIServer := newOpenAIServer(testingInstance, integrationOKBody, &capturedPayload)
	testingInstance.Cleanup(openAIServer.Close)
	applicationServer := newIntegrationServerWithDefaults(testingInstance, openAIServer, proxy.TenantDefaults{
		Provider:              proxy.ProviderNameOpenAI,
		Model:                 catalogdata.ModelNameGPT56,
		TranscriptionProvider: proxy.ProviderNameOpenAI,
		TranscriptionModel:    catalogdata.DefaultTranscriptionModel,
		ReasoningEffort:       "max",
	})

	httpResponse, requestError := testhttp.Get(http.DefaultClient, applicationServer.URL+"?prompt="+url.QueryEscape(promptValue), integrationServiceSecret)
	if requestError != nil {
		testingInstance.Fatalf(requestErrorFormat, requestError)
	}
	defer httpResponse.Body.Close()
	if httpResponse.StatusCode != http.StatusOK {
		responseBody, _ := io.ReadAll(httpResponse.Body)
		testingInstance.Fatalf(unexpectedStatusFormat, httpResponse.StatusCode, string(responseBody))
	}
	_, _ = io.ReadAll(httpResponse.Body)
	payloadMap, _ := capturedPayload.(map[string]any)
	if payloadMap["model"] != catalogdata.ModelNameGPT56 {
		testingInstance.Fatalf("model=%v want=%s", payloadMap["model"], catalogdata.ModelNameGPT56)
	}
	reasoningValue, ok := payloadMap[reasoningField].(map[string]any)
	if !ok || reasoningValue[effortField] != "max" {
		testingInstance.Fatalf("reasoning=%v want max", payloadMap[reasoningField])
	}
}

func TestProxyTenantReasoningEffortDoesNotLeakToUnsupportedResolvedRoute(testingInstance *testing.T) {
	const requestedModel = "gpt-6.2-sol"
	schema := testfixtures.ProviderCatalog(testingInstance).Schema()
	configured := false
	for _, provider := range schema.Providers {
		if provider.ID != proxy.ProviderNameOpenAI {
			continue
		}
		for index, offering := range provider.Offerings {
			if offering.Model == requestedModel {
				provider.Offerings[index].ReasoningEffort = nil
				configured = true
			}
		}
	}
	if !configured {
		testingInstance.Fatal("selected test offering is absent")
	}
	catalog, err := proxy.NewProviderCatalog(schema)
	if err != nil {
		testingInstance.Fatal(err)
	}
	var capturedPayload any
	openAIServer := newOpenAIServer(testingInstance, integrationOKBody, &capturedPayload)
	testingInstance.Cleanup(openAIServer.Close)
	applicationServer := newIntegrationServerWithDefaultsAndCatalog(testingInstance, openAIServer, proxy.TenantDefaults{
		Provider:              proxy.ProviderNameOpenAI,
		Model:                 "gpt-6-sol",
		TranscriptionProvider: proxy.ProviderNameOpenAI,
		TranscriptionModel:    catalogdata.DefaultTranscriptionModel,
		ReasoningEffort:       reasoningEffortHighValue,
	}, catalog)

	requestURL, _ := url.Parse(applicationServer.URL)
	queryValues := requestURL.Query()
	queryValues.Set(promptQueryParameter, promptValue)

	queryValues.Set(adaptiveModelQueryParameter, requestedModel)
	requestURL.RawQuery = queryValues.Encode()
	httpResponse, requestError := testhttp.Get(http.DefaultClient,

		requestURL.String(), integrationServiceSecret,
	)
	if requestError != nil {
		testingInstance.Fatalf(requestErrorFormat, requestError)
	}
	defer httpResponse.Body.Close()
	if httpResponse.StatusCode != http.StatusOK {
		responseBody, _ := io.ReadAll(httpResponse.Body)
		testingInstance.Fatalf(unexpectedStatusFormat, httpResponse.StatusCode, string(responseBody))
	}
	_, _ = io.ReadAll(httpResponse.Body)
	payloadMap, _ := capturedPayload.(map[string]any)
	if payloadMap["model"] != requestedModel {
		testingInstance.Fatalf("upstream model=%v want=%s", payloadMap["model"], requestedModel)
	}
	if _, hasReasoning := payloadMap[reasoningField]; hasReasoning {
		testingInstance.Fatalf("unsupported route received reasoning: %v", payloadMap)
	}
}
