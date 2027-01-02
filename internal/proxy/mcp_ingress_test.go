package proxy

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

func TestMCPIngressPolicy(t *testing.T) {
	policy, err := newMCPIngressPolicy(nil, 8080)
	if err != nil || policy != nil {
		t.Fatalf("absent MCP ingress policy=%v err=%v", policy, err)
	}
	for _, test := range []struct {
		name          string
		configuration MCPIngressConfiguration
	}{
		{"missing port", MCPIngressConfiguration{GatewayNetworkAlias: "llm-proxy-mcp"}},
		{"invalid port", MCPIngressConfiguration{Port: 65536, GatewayNetworkAlias: "llm-proxy-mcp"}},
		{"duplicate listener", MCPIngressConfiguration{Port: 8080, GatewayNetworkAlias: "llm-proxy-mcp"}},
		{"missing gateway alias", MCPIngressConfiguration{Port: 8081}},
		{"qualified gateway alias", MCPIngressConfiguration{Port: 8081, GatewayNetworkAlias: "llm-proxy-mcp.example"}},
		{"invalid gateway alias", MCPIngressConfiguration{Port: 8081, GatewayNetworkAlias: "-llm-proxy-mcp"}},
		{"invalid exemption", MCPIngressConfiguration{Port: 8081, GatewayNetworkAlias: "llm-proxy-mcp", ExemptNetworks: []string{"broken"}}},
	} {
		t.Run(test.name, func(t *testing.T) {
			if _, err := newMCPIngressPolicy(&test.configuration, 8080); err == nil {
				t.Fatal("invalid configuration accepted")
			}
		})
	}
	policy, err = newMCPIngressPolicy(&MCPIngressConfiguration{Port: 8081, GatewayNetworkAlias: "llm-proxy-mcp", ExemptNetworks: []string{"192.168.1.158/32"}}, 8080)
	if err != nil || policy.port != 8081 || policy.gatewayNetworkAlias != "llm-proxy-mcp" || len(policy.exemptNetworks) != 1 {
		t.Fatalf("MCP ingress policy=%+v err=%v", policy, err)
	}
}

func TestMCPIngressBindingSelectsOnlyTheAliasedPrivateInterface(t *testing.T) {
	const alias = "llm-proxy-mcp"
	policy := mcpIngressPolicy{port: 8081, gatewayNetworkAlias: alias}
	failure := errors.New("network fixture failed")
	for _, scenario := range []struct {
		name, addr, local, wantAddress, wantNetwork, errorText string
		lookupError, interfaceError                            error
	}{
		{name: "replacement Docker bridge", addr: "172.29.14.9", local: "172.29.14.9/24", wantAddress: "172.29.14.9:8081", wantNetwork: "172.29.14.0/24"},
		{name: "current Docker bridge", addr: "192.168.100.9", local: "192.168.100.9/20", wantAddress: "192.168.100.9:8081", wantNetwork: "192.168.96.0/20"},
		{name: "IPv4-mapped resolver address", addr: "::ffff:127.0.0.1", local: "127.0.0.1/8", wantAddress: "127.0.0.1:8081", wantNetwork: "127.0.0.0/8"},
		{name: "missing DNS record", errorText: "network fixture failed", lookupError: failure},
		{name: "multiple DNS records", addr: "172.29.14.9,172.29.14.10", errorText: "expected one IPv4 address"},
		{name: "interface lookup failed", addr: "172.29.14.9", errorText: "network fixture failed", interfaceError: failure},
		{name: "other host", addr: "172.29.14.10", local: "172.29.14.9/24", errorText: "does not identify a local private IPv4 interface"},
		{name: "public interface", addr: "203.0.113.9", local: "203.0.113.9/24", errorText: "does not identify a local private IPv4 interface"},
		{name: "subnet extends outside private address space", addr: "10.0.0.9", local: "10.0.0.9/7", errorText: "does not identify a local private IPv4 interface"},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			lookup := func(_ context.Context, network, host string) ([]netip.Addr, error) {
				if network != "ip4" || host != alias {
					t.Fatalf("looked up %q on %q", host, network)
				}
				if scenario.lookupError != nil {
					return nil, scenario.lookupError
				}
				var addresses []netip.Addr
				for address := range strings.SplitSeq(scenario.addr, ",") {
					addresses = append(addresses, netip.MustParseAddr(address))
				}
				return addresses, nil
			}
			interfaceAddrs := func() ([]net.Addr, error) {
				if scenario.interfaceError != nil {
					return nil, scenario.interfaceError
				}
				address, network, err := net.ParseCIDR(scenario.local)
				if err != nil {
					t.Fatal(err)
				}
				network.IP = address
				return []net.Addr{&net.IPAddr{IP: net.IPv6loopback}, network}, nil
			}
			binding, err := policy.resolveBinding(t.Context(), lookup, interfaceAddrs)
			if scenario.errorText != "" {
				if err == nil || !strings.Contains(err.Error(), scenario.errorText) {
					t.Fatalf("bind error=%v want=%q", err, scenario.errorText)
				}
				return
			}
			if err != nil || binding.address.String() != scenario.wantAddress || binding.trustedProxyNetwork.String() != scenario.wantNetwork {
				t.Fatalf("binding=%+v err=%v", binding, err)
			}
		})
	}
}

func TestMCPIngressResolvesLocalAliasAtStartup(t *testing.T) {
	ingress := newMCPIngressHandler(mcpIngressPolicy{port: 8081, gatewayNetworkAlias: "localhost"}, nil, nil, "", time.Now, zap.NewNop().Sugar())
	binding, err := ingress.resolveBinding(t.Context())
	if err != nil || !binding.address.Addr().IsLoopback() || binding.address.Port() != 8081 || !binding.trustedProxyNetwork.Contains(binding.address.Addr()) {
		t.Fatalf("loopback binding=%+v err=%v", binding, err)
	}
}

func TestMCPIngressQuotaUsesAdmittedTimes(t *testing.T) {
	first := time.Unix(1000, 0)
	now := first
	quota := newMCPIngressQuota(2, func() time.Time { return now })
	address := netip.MustParseAddr("198.51.100.1")
	for request := range mcpIngressEvents {
		if request == mcpIngressEvents/2 {
			now = first.Add(2 * time.Second)
		}
		if retry := quota.reserve(address); retry != 0 {
			t.Fatalf("request %d rejected for %s", request, retry)
		}
	}
	now = first.Add(59 * time.Second)
	if retry := quota.reserve(address); retry != time.Second {
		t.Fatalf("retry=%s want=1s", retry)
	}
	now = first.Add(time.Minute)
	for range mcpIngressEvents / 2 {
		if retry := quota.reserve(address); retry != 0 {
			t.Fatalf("first set of slots still occupied for %s", retry)
		}
	}
	if retry := quota.reserve(address); retry != 2*time.Second {
		t.Fatalf("second set of slots retry=%s want=2s", retry)
	}
	now = first.Add(62 * time.Second)
	if retry := quota.reserve(address); retry != 0 {
		t.Fatalf("second set of slots still occupied for %s", retry)
	}
}

func TestMCPIngressQuotaPreservesLiveClientsAtCapacity(t *testing.T) {
	start := time.Unix(1000, 0)
	now := start
	quota := newMCPIngressQuota(1, func() time.Time { return now })
	first := netip.MustParseAddr("198.51.100.1")
	second := netip.MustParseAddr("198.51.100.2")
	for range mcpIngressEvents {
		if retry := quota.reserve(first); retry != 0 {
			t.Fatalf("existing client rejected for %s", retry)
		}
	}
	now = start.Add(30 * time.Second)
	if retry := quota.reserve(second); retry != 30*time.Second {
		t.Fatalf("new client retry=%s want=30s", retry)
	}
	if retry := quota.reserve(first); retry != 30*time.Second {
		t.Fatalf("live client quota was reset, retry=%s", retry)
	}
	now = start.Add(time.Minute)
	if retry := quota.reserve(second); retry != 0 {
		t.Fatalf("expired client was retained for %s", retry)
	}
	if retry := quota.reserve(first); retry != time.Minute {
		t.Fatalf("quota retained or admitted an extra client, retry=%s", retry)
	}
}

func TestMCPIngressQuotaSerializesConcurrentAdmissions(t *testing.T) {
	quota := newMCPIngressQuota(2, func() time.Time { return time.Unix(1000, 0) })
	address := netip.MustParseAddr("198.51.100.1")
	results := make(chan time.Duration, 2*mcpIngressEvents)
	var requests sync.WaitGroup
	for range cap(results) {
		requests.Go(func() { results <- quota.reserve(address) })
	}
	requests.Wait()
	close(results)
	admitted := 0
	for retry := range results {
		switch retry {
		case 0:
			admitted++
		case time.Minute:
		default:
			t.Fatalf("unexpected wait %s", retry)
		}
	}
	if admitted != mcpIngressEvents {
		t.Fatalf("admitted %d concurrent requests, want %d", admitted, mcpIngressEvents)
	}
}

func TestMCPIngressSeparatesDiscoveryAndPost(t *testing.T) {
	const browserOrigin = "https://llm-proxy.example"
	const sourceIP = "198.51.100.1"
	wrap := newTestMCPIngress("192.168.96.0/20", browserOrigin, http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		response.Header().Set("X-Fixture-Backend", request.Method+" "+request.URL.Path)
		response.WriteHeader(http.StatusOK)
	}))
	wrap.exemptNetworks = []netip.Prefix{netip.MustParsePrefix("192.168.1.158/32")}
	request := func(method, path string, addresses ...string) *httptest.ResponseRecorder {
		incoming := httptest.NewRequest(method, path, nil)
		incoming.RemoteAddr = "192.168.96.12:1234"
		incoming.Header.Set("Origin", browserOrigin)
		incoming.Header.Set("X-Real-IP", "192.168.1.158")
		incoming.Header.Set("Forwarded", "for=192.168.1.158")
		if method == http.MethodPost {
			incoming.Header.Set("Authorization", "Bearer fixture")
		}
		for _, address := range addresses {
			incoming.Header.Add("X-Forwarded-For", address)
		}
		response := httptest.NewRecorder()
		wrap.ServeHTTP(response, incoming)
		return response
	}
	if response := request(http.MethodGet, healthPath); response.Code != http.StatusOK {
		t.Fatalf("private health status=%d", response.Code)
	}
	if response := request(http.MethodPost, "/v2", sourceIP); response.Code != http.StatusNotFound {
		t.Fatalf("non-MCP path status=%d", response.Code)
	}
	for _, forwarded := range [][]string{nil, {sourceIP, sourceIP}, {sourceIP + ", 192.168.1.158"}, {"bad"}, {"fe80::1%segment"}} {
		if response := request(http.MethodGet, mcpMetadataPath, forwarded...); response.Code != http.StatusBadRequest {
			t.Fatalf("forwarded=%v status=%d", forwarded, response.Code)
		}
	}
	for _, peer := range []string{"invalid", "203.0.113.10:1234"} {
		incoming := httptest.NewRequest(http.MethodGet, mcpMetadataPath, nil)
		incoming.RemoteAddr = peer
		incoming.Header.Set("X-Forwarded-For", sourceIP)
		response := httptest.NewRecorder()
		wrap.ServeHTTP(response, incoming)
		if response.Code != http.StatusForbidden {
			t.Fatalf("untrusted peer=%q status=%d", peer, response.Code)
		}
	}
	for range mcpIngressEvents / 2 {
		if response := request(http.MethodGet, mcpPath, sourceIP); response.Code != http.StatusOK {
			t.Fatalf("MCP GET status=%d", response.Code)
		}
		if response := request(http.MethodGet, mcpMetadataPath, sourceIP); response.Code != http.StatusOK {
			t.Fatalf("MCP metadata status=%d", response.Code)
		}
	}
	for _, test := range []struct{ method, path, ip string }{
		{http.MethodGet, mcpMetadataPath, sourceIP},
		{http.MethodHead, mcpPath, sourceIP},
		{http.MethodOptions, mcpPath, sourceIP},
		{http.MethodPost, mcpPath + "/child", sourceIP},
		{http.MethodPost, mcpMetadataPath + "/child", sourceIP},
		{http.MethodGet, mcpPath + "/", "::ffff:" + sourceIP},
	} {
		response := request(test.method, test.path, test.ip)
		if response.Code != http.StatusTooManyRequests || response.Body.Len() != 0 || response.Header().Get("Retry-After") != "60" || response.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%s %s status=%d headers=%v body=%s", test.method, test.path, response.Code, response.Header(), response.Body)
		}
		if response.Header().Get("Access-Control-Allow-Origin") != browserOrigin || response.Header().Get("Access-Control-Allow-Credentials") != "true" || response.Header().Get("Access-Control-Expose-Headers") != "Retry-After" || response.Header().Get("Vary") != "Origin" {
			t.Fatalf("unexpected browser retry headers: %v", response.Header())
		}
	}
	for range mcpIngressEvents {
		if response := request(http.MethodPost, mcpPath+"/", sourceIP); response.Code != http.StatusOK {
			t.Fatalf("MCP POST status=%d", response.Code)
		}
	}
	if response := request(http.MethodPost, mcpPath, sourceIP); response.Code != http.StatusTooManyRequests {
		t.Fatalf("MCP POST limit status=%d", response.Code)
	}
	for range mcpIngressEvents + 1 {
		if response := request(http.MethodGet, mcpMetadataPath, "192.168.1.158"); response.Code != http.StatusOK {
			t.Fatalf("trusted forwarded client status=%d", response.Code)
		}
	}
	const otherIP = "198.51.100.2"
	for range mcpIngressEvents {
		if response := request(http.MethodPost, mcpPath, otherIP); response.Code != http.StatusOK {
			t.Fatalf("other client MCP POST status=%d", response.Code)
		}
	}
	if response := request(http.MethodPost, mcpPath, otherIP); response.Code != http.StatusTooManyRequests {
		t.Fatalf("other client MCP POST limit status=%d", response.Code)
	}
	if response := request(http.MethodGet, mcpMetadataPath, otherIP); response.Code != http.StatusOK {
		t.Fatalf("other client discovery after MCP POST limit status=%d", response.Code)
	}
	incoming := httptest.NewRequest(http.MethodGet, mcpPath, nil)
	incoming.RemoteAddr = "[::ffff:192.168.96.12]:1234"
	incoming.Header.Set("X-Forwarded-For", sourceIP)
	incoming.Header.Set("Origin", "https://foreign.example")
	response := httptest.NewRecorder()
	wrap.ServeHTTP(response, incoming)
	if response.Code != http.StatusTooManyRequests || response.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("foreign origin throttle status=%d headers=%v", response.Code, response.Header())
	}
}

func newTestMCPIngress(network, browserOrigin string, router http.Handler) *mcpIngressHandler {
	authorize := func(request *http.Request) mcpAuthorization {
		if request.Header.Get("Authorization") == "Bearer fixture" {
			return mcpAuthorization{subject: "fixture-owner"}
		}
		return mcpAuthorization{rejectionStatus: http.StatusUnauthorized}
	}
	ingress := newMCPIngressHandler(mcpIngressPolicy{}, router, authorize, browserOrigin, func() time.Time { return time.Unix(1000, 0) }, zap.NewNop().Sugar())
	ingress.trustedProxyNetwork = netip.MustParsePrefix(network)
	return ingress
}

func TestMCPIngressRejectsAnUnfinishedThrottledUpload(t *testing.T) {
	ingress := newTestMCPIngress("127.0.0.0/8", "https://llm-proxy.example", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	const source = "198.51.100.1"
	for range mcpIngressEvents {
		request := httptest.NewRequest(http.MethodPost, mcpPath, nil)
		request.RemoteAddr = "127.0.0.1:1234"
		request.Header.Set("X-Forwarded-For", source)
		response := httptest.NewRecorder()
		ingress.ServeHTTP(response, request)
		if response.Code != http.StatusUnauthorized {
			t.Fatalf("admitted POST status=%d", response.Code)
		}
	}
	// A writer without deadline support must still return the throttle response.
	buffered := httptest.NewRequest(http.MethodPost, mcpPath, strings.NewReader("{}"))
	buffered.RemoteAddr = "127.0.0.1:1234"
	buffered.Header.Set("X-Forwarded-For", source)
	recorder := httptest.NewRecorder()
	ingress.ServeHTTP(recorder, buffered)
	if recorder.Code != http.StatusTooManyRequests || recorder.Header().Get("Connection") != "close" {
		t.Fatalf("unsupported read deadline status=%d headers=%v", recorder.Code, recorder.Header())
	}
	server := httptest.NewServer(ingress)
	t.Cleanup(server.Close)
	connection, err := net.Dial("tcp", server.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer connection.Close()
	if err := connection.SetDeadline(time.Now().Add(3 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, err := fmt.Fprintf(connection, "POST /mcp HTTP/1.1\r\nHost: %s\r\nX-Forwarded-For: %s\r\nContent-Length: 4096\r\n\r\n{", server.Listener.Addr(), source); err != nil {
		t.Fatal(err)
	}
	response, err := http.ReadResponse(bufio.NewReader(connection), nil)
	if err != nil {
		t.Fatalf("failed to receive a rejection before completing the upload: %v", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusTooManyRequests || response.Header.Get("Retry-After") == "" {
		t.Fatalf("unfinished upload status=%d headers=%v", response.StatusCode, response.Header)
	}
}

func TestMCPIngressUnauthorizedCapacityLeavesAuthenticatedCallsAvailable(t *testing.T) {
	ingress := newTestMCPIngress("127.0.0.0/8", "https://llm-proxy.example", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authorization, ok := r.Context().Value(mcpAuthorizationKey{}).(mcpAuthorization)
		if !ok {
			t.Fatal("ingress did not retain the authorization decision")
		}
		if authorization.subject == "fixture-owner" {
			w.WriteHeader(http.StatusOK)
			return
		}
		w.WriteHeader(authorization.rejectionStatus)
	}))
	ingress.unauthorized.maxClients = 1
	post := func(address, token string) int {
		request := httptest.NewRequest(http.MethodPost, mcpPath, nil)
		request.RemoteAddr = "127.0.0.1:1234"
		request.Header.Set("X-Forwarded-For", address)
		if token != "" {
			request.Header.Set("Authorization", "Bearer "+token)
		}
		response := httptest.NewRecorder()
		ingress.ServeHTTP(response, request)
		return response.Code
	}
	if status := post("198.51.100.1", ""); status != http.StatusUnauthorized {
		t.Fatalf("unauthenticated POST status=%d", status)
	}
	if status := post("198.51.100.2", "invalid"); status != http.StatusTooManyRequests {
		t.Fatalf("unauthenticated capacity status=%d", status)
	}
	if status := post("198.51.100.2", "fixture"); status != http.StatusOK {
		t.Fatalf("authenticated POST status=%d after the unauthorized pool filled", status)
	}
}

func TestMCPIngressKeyOutageLeavesOtherLimitsAvailable(t *testing.T) {
	ingress := newTestMCPIngress("127.0.0.0/8", "https://llm-proxy.example", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authorization, _ := r.Context().Value(mcpAuthorizationKey{}).(mcpAuthorization)
		if authorization.rejectionStatus != 0 {
			w.WriteHeader(authorization.rejectionStatus)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	keysAvailable := false
	authorize := ingress.authorize
	ingress.authorize = func(request *http.Request) mcpAuthorization {
		if !keysAvailable {
			return mcpAuthorization{rejectionStatus: http.StatusServiceUnavailable}
		}
		return authorize(request)
	}
	logCore, logs := observer.New(zap.InfoLevel)
	ingress.logger = zap.New(logCore).Sugar()
	send := func(method, token string) int {
		request := httptest.NewRequest(method, mcpPath, nil)
		request.RemoteAddr = "127.0.0.1:1234"
		request.Header.Set("X-Forwarded-For", "198.51.100.1")
		request.Header.Set("Authorization", "Bearer "+token)
		response := httptest.NewRecorder()
		ingress.ServeHTTP(response, request)
		return response.Code
	}
	for range mcpIngressEvents {
		if status := send(http.MethodPost, "fixture"); status != http.StatusServiceUnavailable {
			t.Fatalf("key outage POST status=%d", status)
		}
	}
	if status := send(http.MethodPost, "fixture"); status != http.StatusTooManyRequests {
		t.Fatalf("key outage POST limit status=%d", status)
	}
	if entries := logs.All(); len(entries) != 1 || entries[0].ContextMap()["mcp_ingress_class"] != "key_outage" {
		t.Fatalf("key outage limit entries=%+v", entries)
	}
	keysAvailable = true
	for range mcpIngressEvents {
		if status := send(http.MethodPost, "fixture"); status != http.StatusOK {
			t.Fatalf("authorized POST status=%d after the key outage", status)
		}
	}
	if status := send(http.MethodPost, "expired"); status != http.StatusUnauthorized {
		t.Fatalf("unauthorized POST status=%d after the key outage", status)
	}
	if status := send(http.MethodGet, ""); status != http.StatusOK {
		t.Fatalf("connection read status=%d after the key outage", status)
	}
}

func TestMCPIngressListenerLifecycle(t *testing.T) {
	for _, condition := range []struct{ name, errorText string }{
		{"start and stop both listeners", ""},
		{"private bind failure closes the main listener", "listen for private MCP ingress"},
		{"gateway alias lookup failure closes the main listener", "resolve MCP gateway alias"},
	} {
		t.Run(condition.name, func(t *testing.T) {
			listener, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer listener.Close()
			configuration := withInternalUpstreamCapacity(t, Configuration{
				ProviderCatalog: internalCanonicalProviderCatalog(),
				Management:      managedRouterTestManagementConfiguration(),
				MCPIngress:      &MCPIngressConfiguration{Port: 8081, GatewayNetworkAlias: "llm-proxy-mcp"},
			})
			configuration.Management.DatabasePath = filepath.Join(t.TempDir(), "mcp-ingress.db")
			configuration.AssetStorePath = t.TempDir()
			application, err := buildProxyApplicationForTest(t, configuration, zap.NewNop().Sugar(), newManagedTenantStore)
			if err != nil {
				t.Fatal(err)
			}
			application.mcpIngress.resolveBinding = func(context.Context) (mcpIngressBinding, error) {
				if condition.errorText == "resolve MCP gateway alias" {
					return mcpIngressBinding{}, errors.New(condition.errorText)
				}
				address := netip.MustParseAddrPort("127.0.0.1:0")
				if condition.errorText != "" {
					address = netip.MustParseAddrPort(listener.Addr().String())
				}
				return mcpIngressBinding{address: address, trustedProxyNetwork: netip.MustParsePrefix("127.0.0.0/8")}, nil
			}
			if condition.errorText != "" {
				if err := application.serve(t.Context(), listener); err == nil || !strings.Contains(err.Error(), condition.errorText) {
					t.Fatalf("private listener error=%v", err)
				}
				if connection, err := net.Dial("tcp", listener.Addr().String()); err == nil {
					connection.Close()
					t.Fatal("main listener was retained after startup failed")
				}
				return
			}

			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			stopped := make(chan error, 1)
			go func() { stopped <- application.serve(ctx, listener) }()
			client := &http.Client{Timeout: 3 * time.Second}
			response, err := client.Get("http://" + listener.Addr().String() + healthPath)
			if err != nil {
				t.Fatal(err)
			}
			response.Body.Close()
			if response.StatusCode != http.StatusOK {
				t.Fatalf("startup health=%d", response.StatusCode)
			}
			cancel()
			select {
			case err := <-stopped:
				if err != nil {
					t.Fatal(err)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("listeners did not stop")
			}
		})
	}
}
