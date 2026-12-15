package proxy_test

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/tyemirov/llm-proxy/internal/proxy"
	"github.com/tyemirov/llm-proxy/internal/testfixtures"
	"go.uber.org/zap"
)

// Test constants used across the entire test suite for this package.
const (
	TestJobID               = "resp_test_12345"
	messageBuildRouterError = "BuildRouter error: %v"
)

// NewSessionMockServer creates a reusable httptest.Server that correctly
// simulates the multi-step session flow for the Responses API.
func NewSessionMockServer(finalResponseJSON string) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(responseWriter http.ResponseWriter, httpRequest *http.Request) {
		// 1. Handle the initial POST to create the session.
		if httpRequest.Method == http.MethodPost && httpRequest.URL.Path == "/" {
			responseWriter.Header().Set("Content-Type", "application/json")
			_, _ = responseWriter.Write([]byte(fmt.Sprintf(`{"id": "%s", "status": "queued"}`, TestJobID)))
			return
		}
		// 2. Handle the subsequent GET to poll the session.
		if httpRequest.Method == http.MethodGet && strings.HasSuffix(httpRequest.URL.Path, TestJobID) {
			responseWriter.Header().Set("Content-Type", "application/json")
			_, _ = responseWriter.Write([]byte(finalResponseJSON))
			return
		}
		// 3. Handle a "continue" POST if a test requires it.
		if httpRequest.Method == http.MethodPost && strings.HasSuffix(httpRequest.URL.Path, "/continue") {
			responseWriter.Header().Set("Content-Type", "application/json")
			_, _ = responseWriter.Write([]byte(`{"status": "in_progress"}`)) // Acknowledge the continue request
			return
		}
		http.NotFound(responseWriter, httpRequest)
	}))
}

// NewTestRouter creates a pre-configured router for integration tests.
func NewTestRouter(t *testing.T, serverURL string) *gin.Engine {
	t.Helper()
	endpoints := proxy.NewEndpoints()
	endpoints.SetResponsesURL(serverURL)

	logger, _ := zap.NewDevelopment()
	t.Cleanup(func() { _ = logger.Sync() })

	router, err := buildRouterWithCatalogs(t, proxy.Configuration{
		LogLevel:              proxy.LogLevelDebug,
		UpstreamCapacity:      testfixtures.UpstreamCapacity(1, 1),
		RequestTimeoutSeconds: TestTimeout,
		Endpoints:             endpoints,
	}, logger.Sugar())
	if err != nil {
		t.Fatalf("BuildRouter error: %v", err)
	}
	return router
}

func qualificationDefaultOffering(t testing.TB, catalog *proxy.ProviderCatalog, provider, operation string) proxy.ProviderOffering {
	t.Helper()
	for _, offering := range catalog.ModelCatalog().Offerings {
		if offering.Provider == provider && slices.Contains(offering.DefaultOperations, operation) {
			return offering
		}
	}
	t.Fatalf("no enabled %s default for %s", operation, provider)
	return proxy.ProviderOffering{}
}

func catalogWithOpenAIDefaultFixture(t *testing.T, configure func(*proxy.ProviderCatalogOffering)) *proxy.ProviderCatalog {
	t.Helper()
	schema := testfixtures.ProviderCatalog(t).Schema()
	for _, provider := range schema.Providers {
		if provider.ID != proxy.ProviderNameOpenAI {
			continue
		}
		for index, offering := range provider.Offerings {
			if offering.Model == proxy.DefaultModel {
				configure(&provider.Offerings[index])
				catalog, err := proxy.NewProviderCatalog(schema)
				if err != nil {
					t.Fatalf("compile controlled OpenAI test catalog: %v", err)
				}
				return catalog
			}
		}
	}
	t.Fatalf("OpenAI default offering %s is absent", proxy.DefaultModel)
	return nil
}

func buildRouterWithCatalogs(testingInstance testing.TB, configuration proxy.Configuration, structuredLogger *zap.SugaredLogger) (*gin.Engine, error) {
	testingInstance.Helper()
	configuration, catalogError := configurationWithCatalogs(testingInstance, configuration)
	if catalogError != nil {
		return nil, catalogError
	}
	management := configuration.Management
	if management.PublicOrigin != "" || management.UIDescription != "" || management.TAuthURL != "" || management.DatabasePath != "" || management.ProviderKeyEncryptionKey != "" || management.DatabaseDialector != nil {
		return testfixtures.BuildRouter(testingInstance, configuration, structuredLogger)
	}
	return proxy.BuildRouterWithManagedTenantForTest(testingInstance, configuration, structuredLogger, proxy.StandardManagedTenantTestConfiguration(TestSecret))
}

func buildRouterWithManagedTenant(testingInstance testing.TB, configuration proxy.Configuration, structuredLogger *zap.SugaredLogger, tenantConfiguration proxy.ManagedTenantTestConfiguration) (*gin.Engine, error) {
	testingInstance.Helper()
	configuration, catalogError := configurationWithCatalogs(testingInstance, configuration)
	if catalogError != nil {
		return nil, catalogError
	}
	return proxy.BuildRouterWithManagedTenantForTest(testingInstance, configuration, structuredLogger, tenantConfiguration)
}

func newConfigurationWithCatalogs(testingInstance testing.TB, configuration proxy.Configuration) (proxy.Configuration, error) {
	testingInstance.Helper()
	configuration.Management = proxy.ManagedRouterTestManagementConfiguration()
	if configuration.ProviderCatalog == nil {
		if len(configuration.ModelCatalog.Offerings) == 0 {
			configuration.ProviderCatalog = testfixtures.ProviderCatalog(testingInstance)
		} else {
			catalog, catalogError := testfixtures.NewProviderCatalogFromModelCatalog(configuration.ModelCatalog)
			if catalogError != nil {
				return proxy.Configuration{}, catalogError
			}
			configuration.ProviderCatalog = catalog
		}
	}
	configuration.Endpoints = withProviderEndpointOverrides(configuration)
	return proxy.NewConfiguration(testfixtures.WithUpstreamCapacity(testingInstance, configuration))
}

func withModelCatalog(testingInstance testing.TB, configuration proxy.Configuration) proxy.Configuration {
	testingInstance.Helper()
	configuration, catalogError := configurationWithCatalogs(testingInstance, configuration)
	if catalogError != nil {
		testingInstance.Fatalf("compile test provider catalog: %v", catalogError)
	}
	return configuration
}

func configurationWithCatalogs(testingInstance testing.TB, configuration proxy.Configuration) (proxy.Configuration, error) {
	testingInstance.Helper()
	if configuration.ProviderCatalog == nil {
		if len(configuration.ModelCatalog.Offerings) == 0 {
			configuration.ProviderCatalog = testfixtures.ProviderCatalog(testingInstance)
		} else {
			catalog, catalogError := testfixtures.NewProviderCatalogFromModelCatalog(configuration.ModelCatalog)
			if catalogError != nil {
				return proxy.Configuration{}, catalogError
			}
			configuration.ProviderCatalog = catalog
		}
	}
	configuration.Endpoints = withProviderEndpointOverrides(configuration)
	return testfixtures.WithUpstreamCapacity(testingInstance, configuration), nil
}

func withProviderEndpointOverrides(configuration proxy.Configuration) *proxy.Endpoints {
	endpoints := configuration.Endpoints
	if endpoints == nil {
		endpoints = proxy.NewEndpoints()
	}
	return endpoints
}

func providerEndpoints(rawBaseURL string, providers ...string) *proxy.Endpoints {
	endpoints := proxy.NewEndpoints()
	for _, provider := range providers {
		endpoints.SetProviderBaseURL(provider, rawBaseURL)
	}
	return endpoints
}

func providerEndpointOverrides(baseURLs map[string]string, transportURLs map[string]map[string]string) *proxy.Endpoints {
	endpoints := proxy.NewEndpoints()
	for provider, rawBaseURL := range baseURLs {
		endpoints.SetProviderBaseURL(provider, rawBaseURL)
	}
	for provider, providerTransports := range transportURLs {
		for transport, rawURL := range providerTransports {
			endpoints.SetProviderTransportURL(provider, transport, rawURL)
		}
	}
	return endpoints
}

func catalogOfferingsForProvider(catalog proxy.ModelCatalog, provider string, operation string) []proxy.ProviderOffering {
	offerings := []proxy.ProviderOffering{}
	for _, offering := range catalog.Offerings {
		if offering.Provider == provider && slices.Contains(offering.Operations, operation) {
			offerings = append(offerings, offering)
		}
	}
	return offerings
}

func catalogOfferingIndex(catalog proxy.ModelCatalog, provider string, model string) int {
	for index, offering := range catalog.Offerings {
		if offering.Provider == provider && offering.Model == model {
			return index
		}
	}
	return -1
}

func catalogExactModelIndex(catalog proxy.ModelCatalog, model string) int {
	for index, exactModel := range catalog.Models {
		if exactModel.ID == model {
			return index
		}
	}
	return -1
}

func assertInvalidUpstreamEndpointStartup(t *testing.T, endpoints *proxy.Endpoints) {
	t.Helper()
	configuration, err := configurationWithCatalogs(t, managementConfigurationWithDatabasePath(proxy.Configuration{}, filepath.Join(t.TempDir(), "management.sqlite")))
	if err != nil {
		t.Fatal(err)
	}
	configuration.Endpoints = endpoints
	if _, err := testfixtures.BuildRouter(t, configuration, zap.NewNop().Sugar()); !errors.Is(err, proxy.ErrInvalidUpstreamCapacity) {
		t.Fatalf("invalid endpoint startup error=%v", err)
	}
}
