package proxy

import (
	"context"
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
		{"missing port", MCPIngressConfiguration{TrustedProxyNetwork: "127.0.0.0/8"}},
		{"invalid port", MCPIngressConfiguration{Port: 65536, TrustedProxyNetwork: "127.0.0.0/8"}},
		{"duplicate listener", MCPIngressConfiguration{Port: 8080, TrustedProxyNetwork: "127.0.0.0/8"}},
		{"missing forwarding network", MCPIngressConfiguration{Port: 8081}},
		{"noncanonical network", MCPIngressConfiguration{Port: 8081, TrustedProxyNetwork: "192.168.96.1/20"}},
		{"unrestricted network", MCPIngressConfiguration{Port: 8081, TrustedProxyNetwork: "0.0.0.0/0"}},
		{"mapped network", MCPIngressConfiguration{Port: 8081, TrustedProxyNetwork: "::ffff:192.168.0.0/112"}},
		{"public forwarding network", MCPIngressConfiguration{Port: 8081, TrustedProxyNetwork: "8.8.8.0/24"}},
		{"mixed public and private network", MCPIngressConfiguration{Port: 8081, TrustedProxyNetwork: "10.0.0.0/7"}},
		{"invalid exemption", MCPIngressConfiguration{Port: 8081, TrustedProxyNetwork: "127.0.0.0/8", ExemptNetworks: []string{"broken"}}},
	} {
		t.Run(test.name, func(t *testing.T) {
			if _, err := newMCPIngressPolicy(&test.configuration, 8080); err == nil {
				t.Fatal("invalid configuration accepted")
			}
		})
	}
	policy, err = newMCPIngressPolicy(&MCPIngressConfiguration{Port: 8081, TrustedProxyNetwork: "127.0.0.0/8", ExemptNetworks: []string{"192.168.1.158/32"}}, 8080)
	if err != nil || policy.address != ":8081" || !policy.trustedProxyNetwork.Contains(netip.MustParseAddr("127.0.0.1")) || len(policy.exemptNetworks) != 1 {
		t.Fatalf("MCP ingress policy=%+v err=%v", policy, err)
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
	policy, err := newMCPIngressPolicy(&MCPIngressConfiguration{
		Port: 8081, TrustedProxyNetwork: "192.168.96.0/20", ExemptNetworks: []string{"192.168.1.158/32"},
	}, 8080)
	if err != nil {
		t.Fatal(err)
	}
	wrap := newMCPIngressHandler(*policy, http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		response.Header().Set("X-Fixture-Backend", request.Method+" "+request.URL.Path)
		response.WriteHeader(http.StatusOK)
	}), browserOrigin, func() time.Time { return time.Unix(1000, 0) }, zap.NewNop().Sugar())
	request := func(method, path string, addresses ...string) *httptest.ResponseRecorder {
		incoming := httptest.NewRequest(method, path, nil)
		incoming.RemoteAddr = "192.168.96.12:1234"
		incoming.Header.Set("Origin", browserOrigin)
		incoming.Header.Set("X-Real-IP", "192.168.1.158")
		incoming.Header.Set("Forwarded", "for=192.168.1.158")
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

func TestMCPIngressListenerLifecycle(t *testing.T) {
	for _, bindFails := range []bool{false, true} {
		name := "start and stop both listeners"
		if bindFails {
			name = "private bind failure closes the main listener"
		}
		t.Run(name, func(t *testing.T) {
			listener, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer listener.Close()
			configuration := withInternalUpstreamCapacity(t, Configuration{
				ProviderCatalog: internalCanonicalProviderCatalog(),
				Management:      managedRouterTestManagementConfiguration(),
				MCPIngress:      &MCPIngressConfiguration{Port: 8081, TrustedProxyNetwork: "127.0.0.0/8"},
			})
			configuration.Management.DatabasePath = filepath.Join(t.TempDir(), "mcp-ingress.db")
			configuration.AssetStorePath = t.TempDir()
			application, err := buildProxyApplicationForTest(t, configuration, zap.NewNop().Sugar(), newManagedTenantStore)
			if err != nil {
				t.Fatal(err)
			}
			if bindFails {
				application.mcpIngress.policy.address = listener.Addr().String()
				if err := application.serve(t.Context(), listener); err == nil || !strings.Contains(err.Error(), "listen for private MCP ingress") {
					t.Fatalf("private listener error=%v", err)
				}
				if connection, err := net.Dial("tcp", listener.Addr().String()); err == nil {
					connection.Close()
					t.Fatal("main listener was retained after startup failed")
				}
				return
			}

			application.mcpIngress.policy.address = "127.0.0.1:0"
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
