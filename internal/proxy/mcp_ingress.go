package proxy

import (
	"container/list"
	"context"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"regexp"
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
}

var mcpGatewayAliasPattern = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)

// MCPIngressConfiguration enables the private listener that accepts traffic from the public proxy.
type MCPIngressConfiguration struct {
	Port                int      `mapstructure:"port"`
	GatewayNetworkAlias string   `mapstructure:"gateway_network_alias"`
	ExemptNetworks      []string `mapstructure:"exempt_networks"`
}

type mcpIngressPolicy struct {
	port                uint16
	gatewayNetworkAlias string
	exemptNetworks      []netip.Prefix
}

type mcpIngressBinding struct {
	address             netip.AddrPort
	trustedProxyNetwork netip.Prefix
}

func newMCPIngressPolicy(configuration *MCPIngressConfiguration, mainPort int) (*mcpIngressPolicy, error) {
	if configuration == nil {
		return nil, nil
	}
	if configuration.Port <= 0 || configuration.Port > 65535 || configuration.Port == mainPort {
		return nil, fmt.Errorf("invalid server.mcp_ingress.port: requires a separate TCP port")
	}
	if !mcpGatewayAliasPattern.MatchString(configuration.GatewayNetworkAlias) {
		return nil, fmt.Errorf("invalid server.mcp_ingress.gateway_network_alias: requires a lowercase DNS label")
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
		port:                uint16(configuration.Port),
		gatewayNetworkAlias: configuration.GatewayNetworkAlias,
		exemptNetworks:      exemptNetworks,
	}, nil
}

func (policy mcpIngressPolicy) resolveBinding(ctx context.Context, lookup func(context.Context, string, string) ([]netip.Addr, error), interfaceAddrs func() ([]net.Addr, error)) (mcpIngressBinding, error) {
	addresses, err := lookup(ctx, "ip4", policy.gatewayNetworkAlias)
	if err != nil {
		return mcpIngressBinding{}, fmt.Errorf("resolve MCP gateway alias %q: %w", policy.gatewayNetworkAlias, err)
	}
	if len(addresses) != 1 {
		return mcpIngressBinding{}, fmt.Errorf("resolve MCP gateway alias %q: expected one IPv4 address, got %d", policy.gatewayNetworkAlias, len(addresses))
	}
	address := addresses[0].Unmap()
	localAddresses, err := interfaceAddrs()
	if err != nil {
		return mcpIngressBinding{}, fmt.Errorf("read local addresses for MCP gateway alias %q: %w", policy.gatewayNetworkAlias, err)
	}
	for _, local := range localAddresses {
		interfacePrefix, err := netip.ParsePrefix(local.String())
		if err != nil || interfacePrefix.Addr() != address {
			continue
		}
		if slices.ContainsFunc(mcpPrivateProxyNetworks, func(private netip.Prefix) bool {
			return interfacePrefix.Bits() >= private.Bits() && private.Contains(interfacePrefix.Addr())
		}) {
			return mcpIngressBinding{
				address:             netip.AddrPortFrom(address, policy.port),
				trustedProxyNetwork: interfacePrefix.Masked(),
			}, nil
		}
	}
	return mcpIngressBinding{}, fmt.Errorf("resolve MCP gateway alias %q: %s does not identify a local private IPv4 interface", policy.gatewayNetworkAlias, address)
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
	resolveBinding      func(context.Context) (mcpIngressBinding, error)
	trustedProxyNetwork netip.Prefix
	exemptNetworks      []netip.Prefix
	router              http.Handler
	authorize           func(*http.Request) mcpAuthorization
	browserOrigin       string
	discovery           *mcpIngressQuota
	unauthorized        *mcpIngressQuota
	keyOutage           *mcpIngressQuota
	calls               *mcpIngressQuota
	logger              *zap.SugaredLogger
}

func newMCPIngressHandler(policy mcpIngressPolicy, router http.Handler, authorize func(*http.Request) mcpAuthorization, browserOrigin string, now func() time.Time, logger *zap.SugaredLogger) *mcpIngressHandler {
	return &mcpIngressHandler{
		resolveBinding: func(ctx context.Context) (mcpIngressBinding, error) {
			return policy.resolveBinding(ctx, net.DefaultResolver.LookupNetIP, net.InterfaceAddrs)
		},
		exemptNetworks: policy.exemptNetworks, router: router, authorize: authorize, browserOrigin: browserOrigin,
		discovery:    newMCPIngressQuota(mcpIngressMaxClients, now),
		unauthorized: newMCPIngressQuota(mcpIngressMaxClients, now),
		keyOutage:    newMCPIngressQuota(mcpIngressMaxClients, now),
		calls:        newMCPIngressQuota(mcpIngressMaxClients, now),
		logger:       logger,
	}
}

func (handler *mcpIngressHandler) ServeHTTP(response http.ResponseWriter, request *http.Request) {
	peer, err := netip.ParseAddrPort(request.RemoteAddr)
	if err != nil || !handler.trustedProxyNetwork.Contains(peer.Addr().Unmap()) {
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
	if slices.ContainsFunc(handler.exemptNetworks, func(network netip.Prefix) bool { return network.Contains(client) }) {
		handler.router.ServeHTTP(response, request)
		return
	}
	quota := handler.discovery
	class := "discovery"
	if request.Method == http.MethodPost && (path == mcpPath || path == mcpPath+"/") {
		authorization := handler.authorize(request)
		request = request.WithContext(context.WithValue(request.Context(), mcpAuthorizationKey{}, authorization))
		switch authorization.rejectionStatus {
		case 0:
			quota, class = handler.calls, "calls"
		case http.StatusServiceUnavailable:
			// The token can be valid, so its retries must not use the calls or unauthorized quota.
			// A separate quota still limits this traffic, because no token is verified during the outage.
			quota, class = handler.keyOutage, "key_outage"
		default:
			quota, class = handler.unauthorized, "unauthorized"
		}
	}
	if retry := quota.reserve(client); retry > 0 {
		seconds := int64((retry + time.Second - 1) / time.Second)
		handler.logger.Infow("mcp ingress rate limit exceeded", "mcp_ingress_class", class, logFieldClientIP, client.String(), logFieldRetryAfter, seconds)
		header := response.Header()
		if request.ContentLength != 0 {
			// HTTP/1.1 can drain an unread body before it flushes the response.
			header.Set("Connection", "close")
			if err := http.NewResponseController(response).SetReadDeadline(time.Now()); err != nil {
				handler.logger.Warnw("stop reading rate-limited MCP upload", zap.Error(err))
			}
		}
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
