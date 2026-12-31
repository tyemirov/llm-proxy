package integration_test

import (
	"github.com/tyemirov/llm-proxy/internal/testfixtures"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/tyemirov/llm-proxy/internal/proxy"
	"github.com/tyemirov/llm-proxy/internal/testfixtures/catalogdata"
	"github.com/tyemirov/llm-proxy/internal/testhttp"
)

// TestIntegrationModelSpecSuppression verifies that certain fields are suppressed for mini models.
func TestIntegrationModelSpecSuppression(testingInstance *testing.T) {
	gin.SetMode(gin.TestMode)
	testCases := []struct {
		name  string
		model string
	}{{name: "gpt_5_mini", model: "gpt-6-luna"}}
	for _, testCase := range testCases {
		testingInstance.Run(testCase.name, func(subTest *testing.T) {
			endpoints := proxy.NewEndpoints()
			client, captured := makeHTTPClient(subTest, true, endpoints)
			configureMockEndpoints(subTest, endpoints)
			router, buildRouterError := buildIntegrationRouter(subTest, proxy.Configuration{
				UpstreamHTTPClient: client,
				LogLevel:           logLevelDebug,
				UpstreamCapacity:   testfixtures.UpstreamCapacity(1, 8),
				Endpoints:          endpoints,
			}, newLogger(subTest))
			if buildRouterError != nil {
				subTest.Fatalf(buildRouterFailedFormat, buildRouterError)
			}
			server := httptest.NewServer(router)
			subTest.Cleanup(server.Close)
			requestURL, _ := url.Parse(server.URL)
			queryValues := requestURL.Query()
			queryValues.Set(promptQueryParameter, promptValue)

			queryValues.Set(adaptiveModelQueryParameter, testCase.model)
			requestURL.RawQuery = queryValues.Encode()
			httpResponse, requestError := testhttp.Get(http.DefaultClient,

				requestURL.String(), serviceSecretValue,
			)
			if requestError != nil {
				subTest.Fatalf(getFailedFormat, requestError)
			}
			defer httpResponse.Body.Close()
			_, _ = io.ReadAll(httpResponse.Body)
			if httpResponse.StatusCode != http.StatusOK {
				subTest.Fatalf("status=%d want=%d", httpResponse.StatusCode, http.StatusOK)
			}
			payload := *captured
			if _, ok := payload["temperature"]; ok {
				subTest.Fatalf(temperatureOmittedFormat, testCase.model, payload["temperature"])
			}
			if _, ok := payload["tools"]; ok {
				subTest.Fatalf(toolsOmittedFormat, testCase.model, payload["tools"])
			}
			if _, ok := payload[reasoningField]; ok {
				subTest.Fatalf("reasoning must be omitted without a saved effort for %s, got: %v", testCase.model, payload[reasoningField])
			}
			if _, hasInput := payload["input"]; !hasInput {
				subTest.Fatalf("input must be present for responses API")
			}
			if _, hasMessages := payload["messages"]; hasMessages {
				subTest.Fatalf("messages must not be present for responses API payload")
			}
			time.Sleep(10 * time.Millisecond)
		})
	}
}

// TestIntegrationModelCatalogRejectsUnsupportedWebSearch verifies configured model capability validation.
func TestIntegrationModelCatalogRejectsUnsupportedWebSearch(testingInstance *testing.T) {
	gin.SetMode(gin.TestMode)
	endpoints := proxy.NewEndpoints()
	client := &http.Client{Transport: roundTripperFunc(func(*http.Request) (*http.Response, error) {
		testingInstance.Error("unsupported web search dispatched upstream")
		return &http.Response{StatusCode: http.StatusTeapot, Body: io.NopCloser(strings.NewReader("unexpected upstream")), Header: make(http.Header)}, nil
	})}
	configureMockEndpoints(testingInstance, endpoints)
	schema := testfixtures.ProviderCatalog(testingInstance).Schema()
	for providerIndex := range schema.Providers {
		for index := range schema.Providers[providerIndex].Offerings {
			offering := &schema.Providers[providerIndex].Offerings[index]
			if schema.Providers[providerIndex].ID == "openai" && offering.Model == "gpt-6-luna" {
				// Exercise an explicitly unsupported capability independently of current supplier features.
				offering.WebSearch = false
			}
		}
	}
	catalog, err := proxy.NewProviderCatalog(schema)
	if err != nil {
		testingInstance.Fatal(err)
	}
	router, buildRouterError := buildIntegrationRouter(testingInstance, proxy.Configuration{
		UpstreamHTTPClient: client,
		LogLevel:           logLevelDebug,
		UpstreamCapacity:   testfixtures.UpstreamCapacity(1, 8),
		ProviderCatalog:    catalog,
		Endpoints:          endpoints,
	}, newLogger(testingInstance))
	if buildRouterError != nil {
		testingInstance.Fatalf(buildRouterFailedFormat, buildRouterError)
	}
	server := httptest.NewServer(router)
	testingInstance.Cleanup(server.Close)
	requestURL, _ := url.Parse(server.URL)
	queryValues := requestURL.Query()
	queryValues.Set(promptQueryParameter, promptValue)

	queryValues.Set(webSearchQueryParameter, "true")
	queryValues.Set(adaptiveModelQueryParameter, "gpt-6-luna")
	requestURL.RawQuery = queryValues.Encode()
	httpResponse, requestError := testhttp.Get(http.DefaultClient,

		requestURL.String(), serviceSecretValue,
	)
	if requestError != nil {
		testingInstance.Fatalf(getFailedFormat, requestError)
	}
	defer httpResponse.Body.Close()
	responseBody, _ := io.ReadAll(httpResponse.Body)
	if httpResponse.StatusCode != http.StatusBadRequest {
		testingInstance.Fatalf("status=%d body=%q", httpResponse.StatusCode, string(responseBody))
	}
	if !strings.Contains(string(responseBody), "unsupported provider capability") {
		testingInstance.Fatalf("body=%q want unsupported provider capability", string(responseBody))
	}
}

// TestIntegrationGPT56TemperatureSuppression verifies that temperature is omitted and tools retained for GPT-5.6.
func TestIntegrationGPT56TemperatureSuppression(testingInstance *testing.T) {
	const currentOpenAIModel = catalogdata.ModelNameGPT56

	gin.SetMode(gin.TestMode)
	endpoints := proxy.NewEndpoints()
	client, captured := makeHTTPClient(testingInstance, true, endpoints)
	configureMockEndpoints(testingInstance, endpoints)
	router, buildRouterError := buildIntegrationRouter(testingInstance, proxy.Configuration{
		UpstreamHTTPClient: client,
		LogLevel:           logLevelDebug,
		UpstreamCapacity:   testfixtures.UpstreamCapacity(1, 8),
		Endpoints:          endpoints,
	}, newLogger(testingInstance))
	if buildRouterError != nil {
		testingInstance.Fatalf(buildRouterFailedFormat, buildRouterError)
	}
	server := httptest.NewServer(router)
	testingInstance.Cleanup(server.Close)
	requestURL, _ := url.Parse(server.URL)
	queryValues := requestURL.Query()
	queryValues.Set(promptQueryParameter, promptValue)

	queryValues.Set(webSearchQueryParameter, "true")
	queryValues.Set(adaptiveModelQueryParameter, currentOpenAIModel)
	requestURL.RawQuery = queryValues.Encode()
	httpResponse, requestError := testhttp.Get(http.DefaultClient,

		requestURL.String(), serviceSecretValue,
	)
	if requestError != nil {
		testingInstance.Fatalf(getFailedFormat, requestError)
	}
	defer httpResponse.Body.Close()
	_, _ = io.ReadAll(httpResponse.Body)
	payload := *captured
	if _, ok := payload["temperature"]; ok {
		testingInstance.Fatalf(temperatureOmittedFormat, currentOpenAIModel, payload["temperature"])
	}
	if _, ok := payload["tools"]; !ok {
		testingInstance.Fatal(toolsMissingMessage)
	}
	time.Sleep(10 * time.Millisecond)
}
