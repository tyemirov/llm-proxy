package proxy_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/tyemirov/llm-proxy/internal/openapitest"
	"github.com/tyemirov/llm-proxy/internal/proxy"
	"github.com/tyemirov/llm-proxy/internal/testfixtures"
	"go.uber.org/zap"
)

const anthropicSweepVertexProjectPath = "/v1/projects/test-project/locations/global"

func TestClientProtocolsAnthropicEnabledRoutes(t *testing.T) {
	contract, err := openapitest.Load("../../docs/openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	catalog := testfixtures.ProviderCatalog(t)
	routes, verifier := anthropicSweepRoutes(t, catalog)
	var active atomic.Pointer[anthropicRouteSweepProbe]
	upstream := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		probe := active.Load()
		if probe == nil {
			t.Errorf("unexpected upstream request to %s", request.URL.Path)
			http.Error(writer, "unexpected upstream request", http.StatusBadRequest)
			return
		}
		probe.respond(writer, request)
	}))
	t.Cleanup(upstream.Close)
	previousClient := proxy.HTTPClient
	proxy.HTTPClient = anthropicSweepHTTPClient{client: upstream.Client(), origin: strings.TrimPrefix(upstream.URL, "http://")}
	t.Cleanup(func() { proxy.HTTPClient = previousClient })

	endpoints := proxy.NewEndpoints()
	credentials := make(map[string]string)
	for _, route := range routes {
		provider := route.offering.Provider
		endpoints.SetProviderBaseURL(provider, upstream.URL+route.basePath)
		if provider != vertexProjectProvider {
			credentials[provider] = route.credential
		}
	}
	configuration := proxy.Configuration{ProviderCatalog: catalog, Endpoints: endpoints, RequestTimeoutSeconds: TestTimeout, AssetStorePath: t.TempDir()}
	tenant := proxy.ManagedTenantTestConfiguration{ID: "anthropic-route-sweep", Secret: TestSecret, ProviderKeys: credentials}
	router, err := buildRouterWithManagedTenant(t, configuration, zap.NewNop().Sugar(), tenant)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(router)
	t.Cleanup(server.Close)

	var projectServer *httptest.Server
	var projectKey string
	if verifier != nil {
		configuration.AssetStorePath = t.TempDir()
		projectRouter := newOperationalProviderKeyVerificationRouter(t, configuration, zap.NewNop().Sugar(), t.TempDir()+"/managed.db", TestTimeout)
		probe := &anthropicRouteSweepProbe{t: t, route: *verifier}
		active.Store(probe)
		projectKey = assignVertexProjectConnection(t, projectRouter, managementSessionCookie(t, "anthropic-route-sweep"), verifier.credential, "https://aiplatform.googleapis.com"+anthropicSweepVertexProjectPath)
		active.Store(nil)
		if probe.generationCalls.Load() != 1 {
			t.Fatalf("project connection verification sent %d generation requests", probe.generationCalls.Load())
		}
		projectServer = httptest.NewServer(projectRouter)
		t.Cleanup(projectServer.Close)
	}

	passed := 0
	for _, route := range routes {
		model := route.offering.Provider + "/" + route.offering.Model
		if t.Run(model, func(t *testing.T) {
			probe := &anthropicRouteSweepProbe{t: t, route: route}
			active.Store(probe)
			defer active.Store(nil)
			listener, tenantKey := server, tenant.Secret
			if route.offering.Provider == vertexProjectProvider {
				listener, tenantKey = projectServer, projectKey
			}
			body := fmt.Sprintf(`{"model":%q,"max_tokens":64,"stream":true,"messages":[{"role":"user","content":"Reply with one sentence."}]}`, model)
			request := newAnthropicClientRequest(t, listener, http.MethodPost, body)
			request.Header.Set("X-Api-Key", tenantKey)
			response, data := executeAnthropicClientRequest(t, listener, request)
			if response.StatusCode != http.StatusOK {
				t.Fatalf("status=%d body=%s", response.StatusCode, data)
			}
			if err := contract.ValidateResponse(anthropicClientPath, http.MethodPost, response.StatusCode, response.Header, data); err != nil {
				t.Fatalf("stream response contract: %v", err)
			}
			assertAnthropicFixtureStream(t, data, model)
			if calls := probe.generationCalls.Load(); calls != 1 {
				t.Fatalf("generation dispatches=%d want=1", calls)
			}
		}) {
			passed++
		}
	}
	t.Logf("Verified %d of %d enabled text offerings through Anthropic Messages SSE.", passed, len(routes))
}

type anthropicRouteSweepTarget struct {
	offering   proxy.ProviderOffering
	transport  proxy.ProviderCatalogTransport
	basePath   string
	credential string
}

func anthropicSweepRoutes(t *testing.T, catalog *proxy.ProviderCatalog) ([]anthropicRouteSweepTarget, *anthropicRouteSweepTarget) {
	t.Helper()
	providers := make(map[string]proxy.ProviderCatalogProvider)
	for _, provider := range catalog.Schema().Providers {
		providers[provider.ID] = provider
	}
	var routes []anthropicRouteSweepTarget
	var verifier *anthropicRouteSweepTarget
	for _, offering := range catalog.ModelCatalog().Offerings {
		if !slices.Contains(offering.Operations, proxy.ModelOperationText) {
			continue
		}
		provider := providers[offering.Provider]
		index := slices.IndexFunc(provider.Transports, func(transport proxy.ProviderCatalogTransport) bool { return transport.ID == offering.Transport })
		if index < 0 {
			t.Fatalf("active text route %s/%s missing transport %s", offering.Provider, offering.Model, offering.Transport)
		}
		target := anthropicRouteSweepTarget{
			offering: offering, transport: provider.Transports[index],
			basePath: "/" + offering.Provider, credential: protocolFixtureProviderSecret + "-" + offering.Provider,
		}
		if offering.Provider == vertexProjectProvider {
			target.basePath += anthropicSweepVertexProjectPath
			if offering.Model == provider.Verification.Model {
				verifier = &target
			}
		}
		routes = append(routes, target)
	}
	if len(routes) == 0 {
		t.Fatal("provider catalog has no enabled text offerings")
	}
	if verifier == nil && slices.ContainsFunc(routes, func(target anthropicRouteSweepTarget) bool { return target.offering.Provider == vertexProjectProvider }) {
		t.Fatal("project-scoped Vertex text offerings need their catalog verification route")
	}
	return routes, verifier
}

type anthropicRouteSweepProbe struct {
	t               *testing.T
	route           anthropicRouteSweepTarget
	generationCalls atomic.Int32
}

func (probe *anthropicRouteSweepProbe) respond(writer http.ResponseWriter, request *http.Request) {
	path := probe.route.basePath + probe.route.transport.Endpoint.Path
	if request.Method == http.MethodPost && probe.route.offering.WireContract == proxy.CatalogProtocolVertexGenerateContent {
		path += "/" + probe.route.offering.ProviderModel + ":generateContent"
	}
	if request.URL.Path != path && (request.Method == http.MethodPost || !strings.HasPrefix(request.URL.Path, path+"/")) {
		probe.t.Errorf("upstream %s path=%s want %s", request.Method, request.URL.Path, path)
	}
	auth := probe.route.transport.Components.Authentication
	if request.Header.Get(auth.Header) != auth.Prefix+probe.route.credential {
		probe.t.Errorf("upstream request lacks the selected provider credential in %s", auth.Header)
	}
	if request.Method == http.MethodPost {
		probe.generationCalls.Add(1)
		if probe.route.offering.WireContract != proxy.CatalogProtocolVertexGenerateContent {
			var payload struct {
				Model string `json:"model"`
			}
			if err := json.NewDecoder(request.Body).Decode(&payload); err != nil || payload.Model != probe.route.offering.ProviderModel {
				probe.t.Errorf("upstream model=%q want %q, decode error=%v", payload.Model, probe.route.offering.ProviderModel, err)
			}
		}
		_, _ = io.Copy(io.Discard, request.Body)
	}
	writeProtocolFixtureResponse(probe.t, writer, testfixtures.ProtocolFixture{RequestCodec: probe.route.offering.WireContract})
}

type anthropicSweepHTTPClient struct {
	client *http.Client
	origin string
}

func (client anthropicSweepHTTPClient) Do(request *http.Request) (*http.Response, error) {
	if request.URL.Scheme != "http" || request.URL.Host != client.origin {
		return nil, fmt.Errorf("route sweep rejected an upstream request outside the controlled listener")
	}
	return client.client.Do(request)
}
