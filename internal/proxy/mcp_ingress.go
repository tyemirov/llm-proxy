package proxy

import (
	"container/list"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"go.uber.org/zap"
)

const (
	mcpIngressEvents     = 90
	mcpIngressWindow     = time.Minute
	mcpIngressMaxClients = 4096
	mcpIngressRetryAfter = "Retry-After"
)

var mcpPrivateProxyNetworks = []netip.Prefix{
	netip.MustParsePrefix("10.0.0.0/8"), netip.MustParsePrefix("172.16.0.0/12"),
	netip.MustParsePrefix("192.168.0.0/16"), netip.MustParsePrefix("127.0.0.0/8"),
	netip.MustParsePrefix("fc00::/7"), netip.MustParsePrefix("::1/128"),
}

// MCPIngressConfiguration enables the private listener that accepts traffic from the public proxy.
type MCPIngressConfiguration struct {
	Port                int      `mapstructure:"port"`
	TrustedProxyNetwork string   `mapstructure:"trusted_proxy_network"`
	ExemptNetworks      []string `mapstructure:"exempt_networks"`
}

type mcpIngressPolicy struct {
	address             string
	trustedProxyNetwork netip.Prefix
	exemptNetworks      []netip.Prefix
}

func newMCPIngressPolicy(configuration *MCPIngressConfiguration, mainPort int) (*mcpIngressPolicy, error) {
	if configuration == nil {
		return nil, nil
	}
	if configuration.Port <= 0 || configuration.Port > 65535 || configuration.Port == mainPort {
		return nil, fmt.Errorf("invalid server.mcp_ingress.port: requires a separate TCP port")
	}
	trustedProxy, err := mcpIngressNetwork(configuration.TrustedProxyNetwork)
	if err != nil || !slices.ContainsFunc(mcpPrivateProxyNetworks, func(network netip.Prefix) bool {
		return trustedProxy.Bits() >= network.Bits() && network.Contains(trustedProxy.Addr())
	}) {
		return nil, fmt.Errorf("invalid server.mcp_ingress.trusted_proxy_network: requires a canonical private or loopback subnet")
	}
	exemptNetworks := make([]netip.Prefix, 0, len(configuration.ExemptNetworks))
	for index, value := range configuration.ExemptNetworks {
		network, err := mcpIngressNetwork(value)
		if err != nil {
			return nil, fmt.Errorf("invalid server.mcp_ingress.exempt_networks[%d]: %w", index, err)
		}
		exemptNetworks = append(exemptNetworks, network)
	}
	return &mcpIngressPolicy{
		address:             net.JoinHostPort("", strconv.Itoa(configuration.Port)),
		trustedProxyNetwork: trustedProxy,
		exemptNetworks:      exemptNetworks,
	}, nil
}

func mcpIngressNetwork(value string) (netip.Prefix, error) {
	network, err := netip.ParsePrefix(value)
	if err != nil || network.Bits() == 0 || network != network.Masked() || network.Addr().Is4In6() {
		return netip.Prefix{}, fmt.Errorf("requires a canonical IP subnet with a positive prefix length")
	}
	return network, nil
}

type mcpIngressQuota struct {
	lock       sync.Mutex
	now        func() time.Time
	maxClients int
	clients    map[netip.Addr]*list.Element
	// The least recently admitted client is the first whose entire window can expire.
	lastAdmission list.List
}

type mcpIngressClientWindow struct {
	address     netip.Addr
	expiresAt   time.Time
	slotExpires [mcpIngressEvents]time.Time
	nextSlot    int
}

func newMCPIngressQuota(maxClients int, now func() time.Time) *mcpIngressQuota {
	return &mcpIngressQuota{now: now, maxClients: maxClients, clients: make(map[netip.Addr]*list.Element)}
}

func (quota *mcpIngressQuota) reserve(address netip.Addr) time.Duration {
	quota.lock.Lock()
	defer quota.lock.Unlock()

	now := quota.now()
	entry := quota.clients[address]
	if entry == nil {
		if len(quota.clients) == quota.maxClients {
			oldest := quota.lastAdmission.Front()
			oldestWindow := oldest.Value.(*mcpIngressClientWindow)
			if retry := oldestWindow.expiresAt.Sub(now); retry > 0 {
				// Preserve the live clients' reservations until space opens.
				return retry
			}
			delete(quota.clients, oldestWindow.address)
			quota.lastAdmission.Remove(oldest)
		}
		entry = quota.lastAdmission.PushBack(&mcpIngressClientWindow{address: address})
		quota.clients[address] = entry
	}
	window := entry.Value.(*mcpIngressClientWindow)
	if retry := window.slotExpires[window.nextSlot].Sub(now); retry > 0 {
		return retry
	}
	window.expiresAt = now.Add(mcpIngressWindow)
	window.slotExpires[window.nextSlot] = window.expiresAt
	window.nextSlot = (window.nextSlot + 1) % len(window.slotExpires)
	quota.lastAdmission.MoveToBack(entry)
	return 0
}

type mcpIngressHandler struct {
	policy        mcpIngressPolicy
	router        http.Handler
	browserOrigin string
	discovery     *mcpIngressQuota
	calls         *mcpIngressQuota
	logger        *zap.SugaredLogger
}

func newMCPIngressHandler(policy mcpIngressPolicy, router http.Handler, browserOrigin string, now func() time.Time, logger *zap.SugaredLogger) *mcpIngressHandler {
	return &mcpIngressHandler{
		policy: policy, router: router, browserOrigin: browserOrigin,
		discovery: newMCPIngressQuota(mcpIngressMaxClients, now),
		calls:     newMCPIngressQuota(mcpIngressMaxClients, now),
		logger:    logger,
	}
}

func (handler *mcpIngressHandler) ServeHTTP(response http.ResponseWriter, request *http.Request) {
	peer, err := netip.ParseAddrPort(request.RemoteAddr)
	if err != nil || !handler.policy.trustedProxyNetwork.Contains(peer.Addr().Unmap()) {
		response.WriteHeader(http.StatusForbidden)
		return
	}
	path := request.URL.Path
	if path == healthPath && request.Method == http.MethodGet {
		handler.router.ServeHTTP(response, request)
		return
	}
	if path != mcpPath && !strings.HasPrefix(path, mcpPath+"/") && path != mcpMetadataPath && !strings.HasPrefix(path, mcpMetadataPath+"/") {
		http.NotFound(response, request)
		return
	}
	forwarded := request.Header.Values("X-Forwarded-For")
	if len(forwarded) != 1 {
		response.WriteHeader(http.StatusBadRequest)
		return
	}
	client, err := netip.ParseAddr(forwarded[0])
	if err != nil || client.Zone() != "" {
		response.WriteHeader(http.StatusBadRequest)
		return
	}
	client = client.Unmap()
	if slices.ContainsFunc(handler.policy.exemptNetworks, func(network netip.Prefix) bool { return network.Contains(client) }) {
		handler.router.ServeHTTP(response, request)
		return
	}
	quota := handler.discovery
	class := "discovery"
	if request.Method == http.MethodPost && (path == mcpPath || path == mcpPath+"/") {
		quota = handler.calls
		class = "calls"
	}
	if retry := quota.reserve(client); retry > 0 {
		seconds := int64((retry + time.Second - 1) / time.Second)
		handler.logger.Infow("mcp ingress rate limit exceeded", "mcp_ingress_class", class, logFieldClientIP, client.String(), logFieldRetryAfter, seconds)
		header := response.Header()
		header.Set(headerCacheControl, cacheControlNoStore)
		header.Set(mcpIngressRetryAfter, strconv.FormatInt(seconds, 10))
		if request.Header.Get(headerOrigin) == handler.browserOrigin {
			header.Set(headerAccessControlAllowOrigin, handler.browserOrigin)
			header.Set(headerAccessControlAllowCredentials, "true")
			header.Set("Access-Control-Expose-Headers", mcpIngressRetryAfter)
			header.Add(headerVary, headerOrigin)
		}
		response.WriteHeader(http.StatusTooManyRequests)
		return
	}
	handler.router.ServeHTTP(response, request)
}
