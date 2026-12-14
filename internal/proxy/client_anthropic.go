package proxy

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/tyemirov/llm-proxy/pkg/llmproxycontract"
	"go.uber.org/zap"
)

const (
	anthropicClientMessagesPath    = "/v1/messages"
	anthropicClientKeyHeader       = "X-Api-Key"
	anthropicClientVersionHeader   = "Anthropic-Version"
	anthropicClientAPIVersion      = "2023-06-01"
	anthropicClientBetaHeader      = "Anthropic-Beta"
	anthropicClientRequestIDHeader = "Request-Id"
)

func anthropicClientAdapter(configuration Configuration, schema *jsonschema.Schema, auth tenantAuthenticator, providers *providerRegistry, coordinator *providerRouter, store *managedTenantStore, logger *zap.SugaredLogger) ClientProtocolAdapter {
	maxBytes := maximumV2RequestBytes(configuration.MaxPromptBytes, configuration.ModelCatalog)
	messages := managedRequestTimeoutHandler(configuration.requestTimeoutPolicy, logger, store, usageEndpointV2,
		configuration.requestMemoryGuard.guarded(maxBytes, managedRequestMemoryRejection(store, logger, usageEndpointV2), anthropicMessagesHandler(maxBytes, schema, providers, coordinator, store, logger)))
	authenticatedMessages := clientTenantHandler(auth, anthropicTenantCredential, writeAnthropicClientError, messages)
	return ClientProtocolAdapter{
		Name: "anthropic-messages",
		Routes: []ClientProtocolRoute{{Method: http.MethodPost, Path: anthropicClientMessagesPath, Handler: func(c *gin.Context) {
			setAnthropicClientHeaders(c)
			authenticatedMessages(c)
		}}},
	}
}

func anthropicTenantCredential(request *http.Request) (string, bool) {
	keys := request.Header.Values(anthropicClientKeyHeader)
	if len(keys) == 0 {
		return tenantBearerCredential(request)
	}
	if len(keys) != 1 || len(request.Header.Values("Authorization")) != 0 {
		return "", false
	}
	key := keys[0]
	if key == "" || strings.ContainsAny(key, " \t\r\n,") {
		return "", false
	}
	return key, true
}

func setAnthropicClientHeaders(c *gin.Context) {
	requestID := requestIDFromContext(c)
	c.Header(anthropicClientRequestIDHeader, requestID)
	c.Header("X-Request-ID", requestID)
	c.Header(headerCacheControl, cacheControlNoStore)
	c.Header("Vary", anthropicClientKeyHeader+", Authorization")
}

func anthropicMessagesHandler(maxBytes int64, schema *jsonschema.Schema, providers *providerRegistry, coordinator *providerRouter, store *managedTenantStore, logger *zap.SugaredLogger) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		requestTenant := authenticatedTenantFromContext(c)
		reject := func(status int, message string) {
			writeAnthropicClientError(c, status, "", message)
			recordManagedUsageValidationFailure(store, logger, c, requestTenant, usageEndpointV2, start)
		}

		version := c.Request.Header.Values(anthropicClientVersionHeader)
		if len(version) != 1 || version[0] != anthropicClientAPIVersion {
			reject(http.StatusBadRequest, "Set anthropic-version to "+anthropicClientAPIVersion+".")
			return
		}
		if len(c.Request.Header.Values(anthropicClientBetaHeader)) != 0 || c.Request.URL.RawQuery != "" || c.Request.URL.ForceQuery {
			reject(http.StatusBadRequest, "Beta headers and query parameters are unsupported.")
			return
		}
		if c.ContentType() != mimeApplicationJSON {
			reject(http.StatusUnsupportedMediaType, "Use application/json.")
			return
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBytes)
		body, err := io.ReadAll(c.Request.Body)
		if err != nil {
			if requestContextEnded(c) {
				recordManagedUsageValidationFailure(store, logger, c, requestTenant, usageEndpointV2, start)
				return
			}
			var tooLarge *http.MaxBytesError
			if errors.As(err, &tooLarge) {
				reject(http.StatusRequestEntityTooLarge, "The request body exceeds its limit.")
				return
			}
			reject(http.StatusBadRequest, "The request body could not be read.")
			return
		}

		input, err := decodeAnthropicClientRequest(body, schema)
		if err != nil {
			reject(http.StatusBadRequest, "Invalid or unsupported Messages request fields.")
			return
		}
		request, err := resolveAnthropicClientRequest(c.Request.Context(), input, requestTenant, providers)
		if err != nil {
			bindRejectedTextRequestRoute(c, request.provider, request.model, err)
			status, message := anthropicRequestRejection(err)
			reject(status, message)
			return
		}
		bindRequestTelemetryRoute(c, request.provider, request.model.identifier)
		if request.provider.hostedGrantID == "" && len(c.Request.Header.Values(llmproxycontract.HeaderIdempotencyKey)) != 0 {
			reject(http.StatusBadRequest, "Idempotency-Key requires a hosted offering.")
			return
		}
		encoders := chatResponseEncoders{
			completion: func(c *gin.Context, request chatRequestParameters, result completionResult) {
				writeAnthropicClientMessage(c, request, result, input.Stream)
			},
			replay: writeAnthropicHostedReplay,
		}
		submitChatRequest(c, coordinator, request, requestTenant, usageEndpointV2, store, logger, encoders)
	}
}

func anthropicRequestRejection(err error) (int, string) {
	switch {
	case errors.Is(err, ErrUnknownProvider), errors.Is(err, ErrUnknownModel):
		return http.StatusNotFound, "The requested model is unavailable."
	case errors.Is(err, ErrProviderNotConfigured), errors.Is(err, errHostedAuthorityDenied):
		return http.StatusForbidden, "The tenant cannot use the requested offering."
	case errors.Is(err, ErrProviderMediaLimit):
		return http.StatusRequestEntityTooLarge, "The image exceeds the offering's limit."
	default:
		return http.StatusBadRequest, "Invalid or unsupported model, messages, or controls."
	}
}

func writeAnthropicHostedReplay(c *gin.Context, record structuredRequestRecord, _ time.Time) {
	c.Header(llmproxycontract.HeaderRequestID, record.ProxyRequestID)
	c.Header(llmproxycontract.HeaderStructuredRequestState, record.State)
	switch record.State {
	case structuredRequestStateDispatched, structuredRequestStateNotDispatched, structuredRequestStateUncertain:
		writeAnthropicClientError(c, http.StatusConflict, "", "Reconcile the original request before submitting again.")
	case structuredRequestStateFailed:
		status := record.StatusCode
		if status < http.StatusBadRequest || status >= 600 {
			status = http.StatusBadGateway
		}
		writeAnthropicClientError(c, status, "", "The original request failed.")
	default:
		writeAnthropicClientError(c, http.StatusInternalServerError, "", "The original request could not be read.")
	}
}
