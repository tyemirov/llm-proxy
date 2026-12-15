package tests_test

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/tyemirov/llm-proxy/internal/proxy"
	"github.com/tyemirov/llm-proxy/internal/testfixtures"
	"github.com/tyemirov/llm-proxy/internal/testfixtures/catalogdata"
	"github.com/tyemirov/llm-proxy/internal/testhttp"
	"go.uber.org/zap"
	"gopkg.in/yaml.v3"
)

func providerEndpoints(rawBaseURL string, providers ...string) *proxy.Endpoints {
	endpoints := proxy.NewEndpoints()
	for _, provider := range providers {
		endpoints.SetProviderBaseURL(provider, rawBaseURL)
	}
	return endpoints
}

// Constants used in tests.
const (
	modelIDGPT6Luna                = "gpt-6-luna"
	modelIDGPT62Sol                = "gpt-6.2-sol"
	serviceSecret                  = "sekret"
	openAIKey                      = "sk-test"
	logLevel                       = "debug"
	openAIResponsesPath            = "/v1/responses"
	openAIResponseTemplate         = `{"status":"completed","output_text":"%s"}`
	responseTextWithoutTools       = "NO_TOOLS_OK"
	responseTextWithoutTemperature = "TEMPLESS_OK"
)

// TestIntegration_OmitsDisallowedParameters confirms that metadata disallowed fields are removed from requests.
func TestIntegration_OmitsDisallowedParameters(testingInstance *testing.T) {
	testCases := []struct {
		testName         string
		modelIdentifier  string
		additionalQuery  string
		expectedResponse string
		disallowedFields []string
	}{
		{
			testName:         "temperature omitted",
			modelIdentifier:  modelIDGPT62Sol,
			additionalQuery:  "",
			expectedResponse: responseTextWithoutTemperature,
			disallowedFields: []string{"temperature"},
		},
		{
			testName:         "tools omitted",
			modelIdentifier:  modelIDGPT6Luna,
			additionalQuery:  "",
			expectedResponse: responseTextWithoutTools,
			disallowedFields: []string{"tools", "tool_choice"},
		},
	}

	for _, testCase := range testCases {
		currentTestCase := testCase
		testingInstance.Run(currentTestCase.testName, func(subTestInstance *testing.T) {
			var observed any

			openAIServer := httptest.NewServer(http.HandlerFunc(func(responseWriter http.ResponseWriter, httpRequest *http.Request) {
				switch {
				case strings.HasSuffix(httpRequest.URL.Path, openAIResponsesPath):
					body, _ := io.ReadAll(httpRequest.Body)
					_ = json.Unmarshal(body, &observed)
					io.WriteString(responseWriter, fmt.Sprintf(openAIResponseTemplate, currentTestCase.expectedResponse))
				default:
					http.NotFound(responseWriter, httpRequest)
				}
			}))
			defer openAIServer.Close()

			endpoints := proxy.NewEndpoints()
			endpoints.SetResponsesURL(openAIServer.URL + openAIResponsesPath)
			originalClient := proxy.HTTPClient
			proxy.HTTPClient = openAIServer.Client()
			subTestInstance.Cleanup(func() { proxy.HTTPClient = originalClient })

			logger, _ := zap.NewDevelopment()
			defer logger.Sync()

			router, buildRouterError := testfixtures.BuildManagedRouter(subTestInstance, proxy.Configuration{
				LogLevel:         logLevel,
				UpstreamCapacity: testfixtures.UpstreamCapacity(1, 4),
				Endpoints:        endpoints,
			}, logger.Sugar(), testfixtures.StandardManagedTenant(serviceSecret))
			if buildRouterError != nil {
				subTestInstance.Fatalf("BuildRouter error: %v", buildRouterError)
			}

			applicationServer := httptest.NewServer(router)
			defer applicationServer.Close()

			httpResponse, requestError := testhttp.Get(http.DefaultClient, applicationServer.URL+"/?prompt=hello&"+"model="+currentTestCase.modelIdentifier+currentTestCase.additionalQuery, serviceSecret)
			if requestError != nil {
				subTestInstance.Fatalf("request failed: %v", requestError)
			}
			defer httpResponse.Body.Close()

			if httpResponse.StatusCode != http.StatusOK {
				responseBody, _ := io.ReadAll(httpResponse.Body)
				subTestInstance.Fatalf("status=%d body=%s", httpResponse.StatusCode, string(responseBody))
			}
			if payload, ok := observed.(map[string]any); ok {
				for _, fieldName := range currentTestCase.disallowedFields {
					if _, found := payload[fieldName]; found {
						subTestInstance.Fatalf("%s present in payload: %v", fieldName, payload)
					}
				}
			}
			responseBytes, _ := io.ReadAll(httpResponse.Body)
			if strings.TrimSpace(string(responseBytes)) != currentTestCase.expectedResponse {
				subTestInstance.Fatalf("body=%q want %q", string(responseBytes), currentTestCase.expectedResponse)
			}
		})
	}
}

// Decode the shipped input independently. Using the compiled catalog as the
// expectation would let a dropped offering disappear from both sides.
func shippedPublicDiscovery(t *testing.T) (proxy.ProviderCatalogSchema, proxy.PublicCapabilityCatalog) {
	t.Helper()
	document := catalogdata.YAML(t, catalogdata.ShippedProviders)
	var source proxy.ProviderCatalogSchema
	if err := yaml.Unmarshal(document, &source); err != nil {
		t.Fatal(err)
	}
	published, err := proxy.NewPublicCapabilityCatalog(proxy.Configuration{ProviderCatalog: testfixtures.ShippedProviderCatalog(t)})
	if err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	proxy.BuildPublicCapabilityRouter(published, "").ServeHTTP(response, httptest.NewRequest(http.MethodGet, proxy.PublicCapabilitiesPath, nil))
	if response.Code != http.StatusOK {
		t.Fatalf("public discovery status %d", response.Code)
	}
	for _, private := range []string{"model_replacements", "model_migrations", "source_model", "target_model", "upstream_model", "default_operations"} {
		if strings.Contains(response.Body.String(), fmt.Sprintf("%q:", private)) {
			t.Fatalf("public catalog exposed %s", private)
		}
	}
	var catalog proxy.PublicCapabilityCatalog
	if err := json.Unmarshal(response.Body.Bytes(), &catalog); err != nil {
		t.Fatal(err)
	}
	slices.SortFunc(source.Operations, func(left, right proxy.ModelOperationKind) int { return strings.Compare(left.ID, right.ID) })
	if !slices.EqualFunc(catalog.Operations, source.Operations, func(left, right proxy.ModelOperationKind) bool {
		return left.ID == right.ID && slices.Equal(left.InputArtifacts, right.InputArtifacts) && slices.Equal(left.OutputArtifacts, right.OutputArtifacts)
	}) {
		t.Fatalf("public operations=%+v want=%+v", catalog.Operations, source.Operations)
	}
	if catalog.Revision != fmt.Sprintf("sha256-%x", sha256.Sum256(document)) || catalog.MaxPromptBytes != proxy.DefaultMaxPromptBytes || catalog.MaxInputAudioBytes != proxy.DefaultMaxInputAudioBytes {
		t.Fatalf("shipped revision=%s, prompt bytes=%d, audio bytes=%d", catalog.Revision, catalog.MaxPromptBytes, catalog.MaxInputAudioBytes)
	}
	return source, catalog
}

func publicCapabilitiesForRoute(route proxy.ProviderCatalogOffering) []string {
	capabilities := slices.Clone(route.Operations)
	for _, kind := range route.MediaInputs {
		capabilities = append(capabilities, kind+"_input")
	}
	if route.CallerTools {
		capabilities = append(capabilities, "caller_tools")
	}
	if route.WebSearch {
		capabilities = append(capabilities, "web_search")
	}
	if route.StructuredOutput != nil {
		capabilities = append(capabilities, "structured_output")
	}
	if route.ReasoningEffort != nil && len(route.ReasoningEffort.Efforts) > 0 {
		capabilities = append(capabilities, "reasoning")
	}
	slices.Sort(capabilities)
	return capabilities
}

func TestPublicCapabilityCatalogProjectsValidatedRuntimeRegistry(t *testing.T) {
	source, catalog := shippedPublicDiscovery(t)
	enabled := map[string]proxy.ExactModel{}
	for _, model := range source.Models {
		if model.Enabled == proxy.ModelEnabled {
			enabled[model.ID] = model.ExactModel
		}
	}
	providers := map[string]string{}
	modelRoutes := map[string][]string{}
	modelCapabilities := map[string][]string{}
	offerings := map[string]proxy.PublicProviderOffering{}
	prices := map[string]proxy.CatalogPriceDescriptor{}
	publishers := map[string]int{}
	families := map[string]bool{}
	for _, provider := range source.Providers {
		if provider.Enabled == proxy.ModelDisabled {
			continue
		}
		providers[provider.ID] = provider.Label
		transports := map[string]proxy.ProviderCatalogTransportComponents{}
		for _, transport := range provider.Transports {
			transports[transport.ID] = transport.Components
		}
		for _, route := range provider.Offerings {
			model, active := enabled[route.Model]
			if !active || route.Enabled == proxy.ModelDisabled {
				continue
			}
			identifier := provider.ID + ":" + route.Model
			transport := transports[route.Transport]
			controls := slices.Clone(route.Controls)
			for index := range controls {
				controls[index].Values = append([]string{}, controls[index].Values...)
			}
			efforts := []string{}
			if route.ReasoningEffort != nil {
				efforts = route.ReasoningEffort.Efforts
			}
			mediaLifecycle := ""
			if len(route.MediaInputs) > 0 {
				mediaLifecycle = "synchronous_completion"
				if transport.RequestCodec.ID == proxy.CatalogProtocolOpenAIResponses {
					mediaLifecycle = "pollable_resource"
				}
				if transport.Execution.ID == proxy.CatalogExecutionAsynchronousJob {
					mediaLifecycle = transport.Execution.ID
				}
			}
			capabilities := publicCapabilitiesForRoute(route)
			offerings[identifier] = proxy.PublicProviderOffering{
				Identifier: identifier, Provider: provider.ID, Model: route.Model, Capabilities: capabilities,
				Domains:      proxy.PublicCapabilityDomainsForOperations(capabilities),
				WireContract: transport.RequestCodec.ID, ExecutionLifecycle: transport.Execution.ID, MediaExecutionLifecycle: mediaLifecycle,
				OutputTokenLimit: route.OutputTokenLimit, ReasoningEfforts: efforts,
				Controls: append([]proxy.CatalogControl{}, controls...), Limits: append([]proxy.CatalogLimit{}, route.Limits...),
				ImageMIMETypes: append([]string(nil), route.ImageMIMETypes...), MediaLimits: append([]proxy.CatalogMediaLimit{}, route.MediaLimits...),
			}
			if len(modelRoutes[model.ID]) == 0 {
				publishers[model.Publisher]++
				families[model.Family] = true
			}
			modelRoutes[model.ID] = append(modelRoutes[model.ID], identifier)
			modelCapabilities[model.ID] = append(modelCapabilities[model.ID], capabilities...)
			for _, price := range route.Prices {
				prices[identifier+":"+price.Operation] = proxy.CatalogPriceDescriptor{
					Provider: provider.ID, Model: route.Model, Operation: price.Operation,
					Available: price.Available, Source: price.Source, LastVerified: price.LastVerified, UnavailableReason: price.UnavailableReason,
					Rates: append([]proxy.CatalogPriceRate{}, price.Rates...), MinimumCharge: price.MinimumCharge,
				}
			}
		}
	}
	wantCounts := proxy.PublicCapabilityCounts{Providers: len(providers), ModelPublishers: len(publishers), ModelFamilies: len(families), ExactModels: len(modelRoutes), ProviderOfferings: len(offerings)}
	if catalog.Counts != wantCounts || len(catalog.Prices) != len(prices) {
		t.Fatalf("summary=%+v prices=%d, want %+v prices=%d", catalog.Counts, len(catalog.Prices), wantCounts, len(prices))
	}
	for _, provider := range catalog.Providers {
		if providers[provider.Identifier] != provider.Label || provider.Label == "" {
			t.Fatalf("unexpected provider %+v", provider)
		}
		delete(providers, provider.Identifier)
	}
	for _, publisher := range catalog.Publishers {
		if publishers[publisher.Identifier] != publisher.ModelCount || publisher.ModelCount == 0 {
			t.Fatalf("unexpected publisher %+v", publisher)
		}
		delete(publishers, publisher.Identifier)
	}
	for _, family := range catalog.Families {
		if !families[family.Identifier] || (family.WeightAccess != proxy.ModelWeightAccessProprietary && family.WeightAccess != proxy.ModelWeightAccessOpenWeights) {
			t.Fatalf("unexpected family %+v", family)
		}
		delete(families, family.Identifier)
	}
	for _, model := range catalog.Models {
		id := model.Identifier
		raw := enabled[id]
		slices.Sort(modelRoutes[id])
		slices.Sort(modelCapabilities[id])
		if len(modelRoutes[id]) == 0 || !slices.Equal(model.ProviderOfferings, modelRoutes[id]) || !slices.Equal(model.Capabilities, slices.Compact(modelCapabilities[id])) ||
			!slices.Equal(model.Operations, raw.Operations) || !slices.Equal(model.MediaInputs, raw.MediaInputs) || model.Publisher != raw.Publisher || model.Family != raw.Family || model.Version != raw.Version {
			t.Fatalf("model %s projected incorrectly: %+v", id, model)
		}
		delete(modelRoutes, id)
	}
	for _, route := range catalog.Offerings {
		if expected, ok := offerings[route.Identifier]; !ok || !reflect.DeepEqual(expected, route) {
			t.Fatalf("offering %s = %+v, want %+v", route.Identifier, route, expected)
		}
		delete(offerings, route.Identifier)
	}
	for _, price := range catalog.Prices {
		key := price.Provider + ":" + price.Model + ":" + price.Operation
		if expected, ok := prices[key]; !ok || !reflect.DeepEqual(expected, price) {
			t.Fatalf("price %s = %+v, want %+v", key, price, expected)
		}
		delete(prices, key)
	}
	if len(providers)+len(publishers)+len(families)+len(modelRoutes)+len(offerings)+len(prices) != 0 {
		t.Fatalf("missing providers=%v publishers=%v families=%v models=%v offerings=%v prices=%v", providers, publishers, families, modelRoutes, slices.Sorted(maps.Keys(offerings)), slices.Sorted(maps.Keys(prices)))
	}
}

// Protocol examples exercise bounds, unknown and unbounded limits independently
// of any future changes to the installed provider inventory.
func TestPublicCapabilityCatalogPublishesExactProviderMediaLimits(t *testing.T) {
	catalog, err := proxy.NewPublicCapabilityCatalog(proxy.Configuration{ProviderCatalog: testfixtures.ProviderCatalog(t)})
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		provider, model, limit, status string
		value                          int64
	}{
		{proxy.ProviderNameMoonshot, catalogdata.ModelNameMoonshotKimiK3, proxy.CatalogMediaLimitIDImageCount, proxy.CatalogMediaLimitStatusUnbounded, 0},
		{proxy.ProviderNameMoonshot, catalogdata.ModelNameMoonshotKimiK3, proxy.CatalogMediaLimitIDImageInlineBytes, proxy.CatalogMediaLimitStatusUnknown, 0},
		{proxy.ProviderNameMoonshot, catalogdata.ModelNameMoonshotKimiK3, proxy.CatalogMediaLimitIDInlineRequestBytes, proxy.CatalogMediaLimitStatusBounded, 100000000},
		{proxy.ProviderNameDashScope, catalogdata.ModelNameDashScopeQwen37Plus, proxy.CatalogMediaLimitIDImageCount, proxy.CatalogMediaLimitStatusBounded, 250},
		{proxy.ProviderNameDashScope, catalogdata.ModelNameDashScopeQwen37Plus, proxy.CatalogMediaLimitIDImageInlineBytes, proxy.CatalogMediaLimitStatusBounded, 20000000},
	} {
		t.Run(test.provider+"/"+test.model+"/"+test.limit, func(t *testing.T) {
			for _, route := range catalog.Offerings {
				if route.Provider != test.provider || route.Model != test.model {
					continue
				}
				for _, limit := range route.MediaLimits {
					if limit.ID != test.limit {
						continue
					}
					if limit.Status != test.status || limit.Value == nil && test.value != 0 || limit.Value != nil && *limit.Value != test.value {
						t.Fatalf("limit=%+v", limit)
					}
					return
				}
			}
			t.Fatal("missing protocol limit")
		})
	}
}

func TestPublicCapabilityRESTResourceProjectsChangedCatalogWithoutPrivateConfig(testingInstance *testing.T) {
	const (
		changedModelID = "kimi-rest-contract"
		privateAPIKey  = "private-provider-key-sentinel"
		privateBaseURL = "https://private-provider-origin.invalid/v1"
		privateSecret  = "private-tenant-secret-sentinel"
	)
	catalogs := testfixtures.ModelCatalog(testingInstance)
	var changedModel proxy.ExactModel
	var changedOffering proxy.ProviderOffering
	for _, offering := range catalogs.Offerings {
		if offering.Provider == proxy.ProviderNameMoonshot {
			changedOffering = offering
			break
		}
	}
	for _, model := range catalogs.Models {
		if model.ID == changedOffering.Model {
			changedModel = model
			break
		}
	}
	changedModel.ID = changedModelID
	changedModel.Version = "rest-contract"
	changedOffering.Model = changedModelID
	changedOffering.ProviderModel = "private-native-model-sentinel"
	changedOffering.DefaultOperations = nil
	catalogs.Models = append(catalogs.Models, changedModel)
	catalogs.Offerings = append(catalogs.Offerings, changedOffering)
	catalogs.Prices = append(catalogs.Prices, proxy.CatalogPriceDescriptor{
		Provider: changedOffering.Provider, Model: changedModelID, Operation: proxy.ModelOperationText,
		Source: "https://platform.moonshot.ai/docs/pricing/chat", LastVerified: "2026-08-10",
		UnavailableReason: "Exact published pricing has not been imported for this provider offering.",
	})
	tenant := testfixtures.StandardManagedTenant(privateSecret)
	tenant.ProviderKeys[proxy.ProviderNameOpenAI] = privateAPIKey
	router, buildError := testfixtures.BuildManagedRouter(testingInstance, proxy.Configuration{
		Endpoints:       providerEndpoints(privateBaseURL, proxy.ProviderNameOpenAI),
		ProviderCatalog: testfixtures.ProviderCatalogFromModelCatalog(testingInstance, catalogs),
	}, zap.NewNop().Sugar(), tenant)
	if buildError != nil {
		testingInstance.Fatalf("BuildRouter error: %v", buildError)
	}

	request := httptest.NewRequest(http.MethodGet, proxy.PublicCapabilitiesPath, nil)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		testingInstance.Fatalf("status=%d body=%q", response.Code, response.Body.String())
	}
	if response.Header().Get("Cache-Control") != "public, max-age=300" {
		testingInstance.Fatalf("cache control=%q", response.Header().Get("Cache-Control"))
	}
	responseBody := response.Body.String()
	for _, privateValue := range []string{privateAPIKey, privateBaseURL, privateSecret, changedOffering.ProviderModel, "base_url", "provider_model", "default_operations"} {
		if strings.Contains(responseBody, privateValue) {
			testingInstance.Fatalf("public capability response exposed %q: %s", privateValue, responseBody)
		}
	}
	var catalog proxy.PublicCapabilityCatalog
	if decodeError := json.Unmarshal(response.Body.Bytes(), &catalog); decodeError != nil {
		testingInstance.Fatalf("decode public capability response: %v", decodeError)
	}
	if !slices.Equal(catalog.Providers[0].CredentialKinds, []string{proxy.CatalogCredentialAPIKey}) {
		testingInstance.Fatalf("public provider credential kinds=%v", catalog.Providers[0].CredentialKinds)
	}
	changedModelFound := false
	for _, model := range catalog.Models {
		if model.Identifier == changedModelID && slices.Contains(model.ProviderOfferings, proxy.ProviderNameMoonshot+":"+changedModelID) {
			changedModelFound = true
		}
	}
	if !changedModelFound {
		testingInstance.Fatalf("public capability response omitted changed model %q", changedModelID)
	}
}

func TestPublicCapabilityCatalogRejectsNoncanonicalRuntimeRegistries(testingInstance *testing.T) {
	testCases := []struct {
		name          string
		mutate        func(*proxy.ModelCatalog)
		expectedError string
	}{
		{
			name: "noncanonical provider identifier",
			mutate: func(catalogs *proxy.ModelCatalog) {
				catalogs.Providers[0].ID = "OpenAI"
			},
			expectedError: "field=providers[0].label",
		},
		{
			name: "unknown provider identifier",
			mutate: func(catalogs *proxy.ModelCatalog) {
				catalogs.Providers[0].ID = "future"
			},
			expectedError: "field=providers[0].label",
		},
		{
			name: "incomplete provider registry",
			mutate: func(catalogs *proxy.ModelCatalog) {
				catalogs.Providers = slices.Delete(catalogs.Providers, 9, 10)
			},
			expectedError: "field=providers[9].label",
		},
		{
			name: "invalid model catalog",
			mutate: func(catalogs *proxy.ModelCatalog) {
				catalogs.Offerings[0].Model = "missing-model"
			},
			expectedError: "field=providers[0].offerings[0].prices",
		},
		{
			name: "missing media limits",
			mutate: func(catalogs *proxy.ModelCatalog) {
				for offeringIndex := range catalogs.Offerings {
					if catalogs.Offerings[offeringIndex].Provider == proxy.ProviderNameGemini && catalogs.Offerings[offeringIndex].Model == catalogdata.ModelNameGemini36Flash {
						catalogs.Offerings[offeringIndex].MediaLimits = nil
						return
					}
				}
			},
			expectedError: "reason=media_limits_missing",
		},
		{
			name: "bounded media limit without value",
			mutate: func(catalogs *proxy.ModelCatalog) {
				for offeringIndex := range catalogs.Offerings {
					if catalogs.Offerings[offeringIndex].Provider == proxy.ProviderNameGemini && catalogs.Offerings[offeringIndex].Model == catalogdata.ModelNameGemini36Flash {
						catalogs.Offerings[offeringIndex].MediaLimits[0].Value = nil
						return
					}
				}
			},
			expectedError: ".media_limits[0].value",
		},
	}

	for _, testCase := range testCases {
		testingInstance.Run(testCase.name, func(subTestInstance *testing.T) {
			catalogs := testfixtures.ModelCatalog(subTestInstance)
			testCase.mutate(&catalogs)
			providerCatalog, catalogError := testfixtures.NewProviderCatalogFromModelCatalog(catalogs)
			if catalogError == nil {
				_, catalogError = proxy.NewPublicCapabilityCatalog(proxy.Configuration{ProviderCatalog: providerCatalog})
			}
			if catalogError == nil || !strings.Contains(catalogError.Error(), testCase.expectedError) {
				subTestInstance.Fatalf("error=%v want contains %q", catalogError, testCase.expectedError)
			}
		})
	}
}
