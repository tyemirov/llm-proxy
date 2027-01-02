package proxy

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/tyemirov/llm-proxy/internal/constants"
	"github.com/tyemirov/tauth/pkg/oauthvalidator"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

const (
	mcpPath             = "/mcp"
	mcpMetadataPath     = "/.well-known/oauth-protected-resource" + mcpPath
	mcpProtocolVersion  = "2026-07-28"
	mcpHandshakeVersion = "2025-11-25"
	mcpUseScope         = "llm-proxy:use"
	mcpListTenantsTool  = "llm_proxy.list_tenants"
	mcpGenerateTextTool = "llm_proxy.generate_text"
	mcpRoutesTemplate   = "llm-proxy://tenants/{tenant_id}/routes"
	mcpNotFound         = "not_found"

	logEventMCPKeySourceUnavailable = "MCP authorization keys unavailable"
)

// These revisions share one authenticated, stateless Streamable HTTP endpoint.
var mcpProtocolVersions = []string{mcpProtocolVersion, mcpHandshakeVersion, "2025-06-18", "2025-03-26"}

type mcpIdentityKey struct{}

type mcpIdentity struct {
	subject   string
	requestID string
}

type mcpAuthorizationKey struct{}

type mcpAuthorization struct {
	subject         string
	rejectionStatus int
	// keySourceError is the cause of a 503 rejection. The token was not checked.
	keySourceError error
}

type mcpTenantList struct {
	Tenants []managementTenantSummaryResponse `json:"tenants"`
}

type mcpResourceMetadata struct {
	Resource               string   `json:"resource"`
	AuthorizationServers   []string `json:"authorization_servers"`
	ScopesSupported        []string `json:"scopes_supported"`
	BearerMethodsSupported []string `json:"bearer_methods_supported"`
}

func registerMCPRoutes(router *gin.Engine, configuration Configuration, service *managementService, upstream *providerRouter, assets *tenantAssetStore, mediaOperations *mediaOperationService, structuredLogger *zap.SugaredLogger) (func(*http.Request) mcpAuthorization, error) {
	issuer := configuration.Management.TAuthURL
	proxyOrigin := configuration.Management.ProxyOrigin
	audience := proxyOrigin + mcpPath
	validator, err := oauthvalidator.New(oauthvalidator.Config{
		Issuer: issuer, Audience: audience, JWKSURL: issuer + "/oauth/jwks", RequiredScopes: []string{mcpUseScope},
	})
	if err != nil {
		return nil, fmt.Errorf("mcp.configure: %w", err)
	}
	authorize := func(request *http.Request) mcpAuthorization {
		claims, validationError := validator.ValidateRequest(request)
		if errors.Is(validationError, oauthvalidator.ErrInsufficientScope) {
			return mcpAuthorization{rejectionStatus: http.StatusForbidden}
		}
		if errors.Is(validationError, oauthvalidator.ErrKeySourceUnavailable) {
			return mcpAuthorization{rejectionStatus: http.StatusServiceUnavailable, keySourceError: validationError}
		}
		if validationError != nil || claims.TenantID != configuration.Management.TAuthTenantID || len(request.Header.Values("Authorization")) != 1 {
			return mcpAuthorization{rejectionStatus: http.StatusUnauthorized}
		}
		return mcpAuthorization{subject: claims.Subject}
	}
	server := mcp.NewServer(&mcp.Implementation{Name: "llm-proxy", Version: "1.0.0"}, &mcp.ServerOptions{
		Instructions: "Use llm_proxy.list_tenants, then select an owned tenant_id for generation and route discovery.",
		Capabilities: &mcp.ServerCapabilities{Tools: &mcp.ToolCapabilities{}, Resources: &mcp.ResourceCapabilities{}},
	})
	server.AddReceivingMiddleware(mcpCurrentProtocol)
	// This fixed DTO has no custom JSON marshaler or unsupported schema types.
	listSchema, _ := jsonschema.For[mcpTenantList](nil)
	mcp.AddTool[struct{}, any](server, &mcp.Tool{OutputSchema: listSchema, Name: mcpListTenantsTool, Description: "Read all tenants owned by this account.", Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, DestructiveHint: new(false), IdempotentHint: true, OpenWorldHint: new(false)}},
		func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
			identity := ctx.Value(mcpIdentityKey{}).(mcpIdentity)
			summaries, err := service.store.ownedTenantSummaries(identity.subject)
			if err != nil {
				return mcpToolFailure(string(managedUsageOutcomeProxyError)), nil, nil
			}
			return nil, mcpTenantList{Tenants: tenantSummaryResponses(summaries)}, nil
		})
	registerMCPGeneration(server, configuration, service, upstream, assets)
	registerMCPMedia(server, service, mediaOperations)
	server.AddResourceTemplate(&mcp.ResourceTemplate{URITemplate: mcpRoutesTemplate, Name: "Tenant text routes", MIMEType: mimeApplicationJSON},
		func(ctx context.Context, request *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
			// The SDK matched the complete URI against the registered template.
			identifier := strings.TrimSuffix(strings.TrimPrefix(request.Params.URI, "llm-proxy://tenants/"), "/routes")
			identity := ctx.Value(mcpIdentityKey{}).(mcpIdentity)
			requestTenant, err := service.store.mcpTenant(identity.subject, identifier)
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, mcpResourceNotFound()
			}
			if err != nil {
				return nil, &jsonrpc.Error{Code: jsonrpc.CodeInternalError, Message: "Tenant routes unavailable"}
			}
			// The route DTO contains only strings, booleans, and slices.
			body, _ := json.Marshal(mcpRoutesFor(requestTenant, service.providers))
			return &mcp.ReadResourceResult{Contents: []*mcp.ResourceContents{{URI: request.Params.URI, MIMEType: mimeApplicationJSON, Text: string(body)}}}, nil
		})
	transport := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server }, &mcp.StreamableHTTPOptions{
		Stateless: true, JSONResponse: true, PropagateRequestCancellation: true,
		MaxRequestBodyBytes: maximumV2RequestBytes(configuration.MaxPromptBytes, configuration.ModelCatalog),
	})
	router.GET(mcpMetadataPath, func(c *gin.Context) {
		c.Header(headerCacheControl, cacheControlNoStore)
		c.JSON(http.StatusOK, mcpResourceMetadata{Resource: audience, AuthorizationServers: []string{issuer}, ScopesSupported: []string{mcpUseScope}, BearerMethodsSupported: []string{"header"}})
	})
	challenge := fmt.Sprintf(`Bearer resource_metadata=%q, scope=%q`, proxyOrigin+mcpMetadataPath, mcpUseScope)
	maximumBodyBytes := maximumV2RequestBytes(configuration.MaxPromptBytes, configuration.ModelCatalog)
	serveMCPBody := configuration.requestMemoryGuard.guarded(maximumBodyBytes, writeRequestMemoryCapacityExceeded, func(c *gin.Context) {
		if status := readMCPBody(c.Writer, c.Request, configuration.requestTimeoutPolicy.defaultBudget.duration, maximumBodyBytes); status != 0 {
			c.Header("Connection", "close")
			c.Status(status)
			return
		}
		transport.ServeHTTP(mcpPrivateResponseWriter{c.Writer}, c.Request)
	})
	router.POST(mcpPath, func(c *gin.Context) {
		c.Header(headerCacheControl, cacheControlNoStore)
		authorization, classified := c.Request.Context().Value(mcpAuthorizationKey{}).(mcpAuthorization)
		if !classified {
			authorization = authorize(c.Request)
		}
		if authorization.keySourceError != nil {
			// A new sign-in does not restore the keys, so the response has no challenge.
			structuredLogger.Errorw(logEventMCPKeySourceUnavailable, logFieldRequestID, requestIDFromContext(c), constants.LogFieldError, authorization.keySourceError)
			c.Status(authorization.rejectionStatus)
			return
		}
		if authorization.rejectionStatus != 0 {
			authenticate := challenge
			if authorization.rejectionStatus == http.StatusForbidden {
				authenticate += `, error="insufficient_scope"`
			}
			c.Header("WWW-Authenticate", authenticate)
			c.Status(authorization.rejectionStatus)
			return
		}

		if version := c.GetHeader("MCP-Protocol-Version"); (version != "" && !slices.Contains(mcpProtocolVersions, version)) || len(c.Request.Header.Values("MCP-Protocol-Version")) > 1 || c.Request.URL.RawQuery != "" || c.GetHeader("Mcp-Session-Id") != "" {
			c.Status(http.StatusBadRequest)
			return
		}
		if origin := c.GetHeader("Origin"); origin != "" && origin != proxyOrigin {
			c.Status(http.StatusForbidden)
			return
		}
		identity := mcpIdentity{subject: authorization.subject, requestID: requestIDFromContext(c)}
		c.Request = c.Request.WithContext(context.WithValue(c.Request.Context(), mcpIdentityKey{}, identity))
		serveMCPBody(c)
	})
	return authorize, nil
}

// Preserve the account response cache policy across SDK protocol families.
type mcpPrivateResponseWriter struct{ http.ResponseWriter }

func (writer mcpPrivateResponseWriter) WriteHeader(status int) {
	writer.Header().Set(headerCacheControl, cacheControlNoStore)
	writer.ResponseWriter.WriteHeader(status)
}

func (writer mcpPrivateResponseWriter) Write(body []byte) (int, error) {
	writer.Header().Set(headerCacheControl, cacheControlNoStore)
	return writer.ResponseWriter.Write(body)
}

// Read the upload before SDK dispatch so its deadline cannot cancel generation.
func readMCPBody(writer http.ResponseWriter, request *http.Request, budget time.Duration, maximumBytes int64) int {
	controller := http.NewResponseController(writer)
	if err := controller.SetReadDeadline(time.Now().Add(budget)); err != nil {
		return http.StatusInternalServerError
	}
	canceled := make(chan error, 1)
	stop := context.AfterFunc(request.Context(), func() {
		// A context alone cannot interrupt a blocked socket read.
		canceled <- controller.SetReadDeadline(time.Now())
	})
	body, err := io.ReadAll(http.MaxBytesReader(writer, request.Body, maximumBytes))
	if !stop() {
		// Join the callback before a successful read clears the socket deadline.
		if cancellationError := <-canceled; cancellationError != nil {
			return http.StatusInternalServerError
		}
	}
	var timeout net.Error
	var oversized *http.MaxBytesError
	switch {
	case request.Context().Err() != nil || errors.As(err, &timeout) && timeout.Timeout():
		return http.StatusRequestTimeout
	case errors.As(err, &oversized):
		return http.StatusRequestEntityTooLarge
	case err != nil:
		return http.StatusBadRequest
	}
	if err := controller.SetReadDeadline(time.Time{}); err != nil {
		return http.StatusInternalServerError
	}
	request.Body = io.NopCloser(bytes.NewReader(body))
	return 0
}

func mcpCurrentProtocol(next mcp.MethodHandler) mcp.MethodHandler {
	return func(ctx context.Context, method string, request mcp.Request) (mcp.Result, error) {
		result, err := next(ctx, method, request)
		if err != nil {
			return result, err
		}
		if toolResult, ok := result.(*mcp.CallToolResult); ok && toolResult.IsError && toolResult.StructuredContent == nil {
			return mcpToolFailure(string(managedUsageOutcomeInvalidRequest)), nil
		}
		if discovery, ok := result.(*mcp.DiscoverResult); ok {
			discovery.SupportedVersions = slices.Clone(mcpProtocolVersions)
		}
		if initialized, ok := result.(*mcp.InitializeResult); ok && !slices.Contains(mcpProtocolVersions, initialized.ProtocolVersion) {
			initialized.ProtocolVersion = mcpHandshakeVersion
		}
		return result, err
	}
}

func mcpToolFailure(code string) *mcp.CallToolResult {
	return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: code}}, StructuredContent: struct {
		Code string `json:"code"`
	}{code}}
}

func mcpResourceNotFound() error {
	return &jsonrpc.Error{Code: jsonrpc.CodeInvalidParams, Message: "Tenant resource not found"}
}

func (store *managedTenantStore) ownedTenantSummaries(subject string) ([]managedTenantSummary, error) {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	record, err := store.database.userByID(subject)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return []managedTenantSummary{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("mcp.tenants.read: %w", err)
	}
	return managedAccountSnapshotFor(record).tenants, nil
}

func (store *managedTenantStore) mcpTenant(subject, identifier string) (tenant, error) {
	if identifier == "" || strings.TrimSpace(identifier) != identifier {
		return tenant{}, gorm.ErrRecordNotFound
	}
	store.mutex.Lock()
	defer store.mutex.Unlock()
	record, err := store.database.tenantByOwnerAndID(subject, identifier)
	if err != nil {
		return tenant{}, fmt.Errorf("mcp.tenant.read: %w", err)
	}
	return store.tenant(record, [sha256.Size]byte{})
}
