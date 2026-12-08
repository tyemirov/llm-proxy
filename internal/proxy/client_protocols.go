package proxy

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/tyemirov/llm-proxy/pkg/llmproxycontract"
	"go.uber.org/zap"
)

const (
	chatCompletionsPath          = "/v1/chat/completions"
	responsesPath                = "/v1/responses"
	modelsPath                   = "/v1/models"
	transcriptionsPath           = "/v1/audio/transcriptions"
	contextKeyClientErrorEncoder = "client_error_encoder"
)

// ClientProtocolRoute defines one public method, path, and edge handler.
type ClientProtocolRoute struct {
	Method, Path string
	Handler      gin.HandlerFunc
}

// ClientProtocolAdapter owns a named set of client protocol routes.
type ClientProtocolAdapter struct {
	Name   string
	Routes []ClientProtocolRoute
}

// RegisterClientProtocols validates the full registry before it registers any route.
func RegisterClientProtocols(router *gin.Engine, adapters []ClientProtocolAdapter) error {
	seen := map[string]string{}
	for _, route := range router.Routes() {
		seen[route.Method+" "+route.Path] = "resource"
	}
	for _, adapter := range adapters {
		for _, route := range adapter.Routes {
			if adapter.Name == "" || route.Handler == nil || (route.Method != http.MethodGet && route.Method != http.MethodPost) || !strings.HasPrefix(route.Path, "/") {
				return fmt.Errorf("invalid client protocol route: %s", adapter.Name)
			}
			key := route.Method + " " + route.Path
			if owner, exists := seen[key]; exists {
				return fmt.Errorf("client protocol route %s conflicts: %s and %s", key, owner, adapter.Name)
			}
			seen[key] = adapter.Name
		}
	}
	registerClientProtocolRoutes(router, adapters)
	return nil
}

func registerClientProtocolRoutes(router *gin.Engine, adapters []ClientProtocolAdapter) {
	for _, adapter := range adapters {
		for _, route := range adapter.Routes {
			router.Handle(route.Method, route.Path, route.Handler)
		}
	}
}

type clientErrorEncoder func(*gin.Context, int, string, string)

func writeClientError(c *gin.Context, status int, code, message string) {
	if encoder, ok := c.Get(contextKeyClientErrorEncoder); ok {
		encoder.(clientErrorEncoder)(c, status, code, message)
		return
	}
	c.String(status, message)
}
func writeOpenAIError(c *gin.Context, status int, code, message string) {
	writeOpenAIErrorBody(c, status, code, nil, message)
}

// writeOpenAIParameterError writes an OpenAI error that names the rejected request parameter.
func writeOpenAIParameterError(c *gin.Context, status int, code, param, message string) {
	writeOpenAIErrorBody(c, status, code, &param, message)
}

func writeOpenAIErrorBody(c *gin.Context, status int, code string, param *string, message string) {
	kind := "invalid_request_error"
	switch {
	case status == http.StatusUnauthorized:
		kind = "authentication_error"
	case status == http.StatusTooManyRequests:
		kind = "rate_limit_error"
	case status >= 500:
		kind = "server_error"
	}
	c.JSON(status, gin.H{"error": gin.H{"message": message, "type": kind, "param": param, "code": code, "request_id": requestIDFromContext(c)}})
}

type clientCredentialReader func(*http.Request) (string, bool)

func bearerTenantHandler(authenticator tenantAuthenticator, handler gin.HandlerFunc) gin.HandlerFunc {
	return clientTenantHandler(authenticator, tenantBearerCredential, writeOpenAIError, handler)
}

func clientTenantHandler(authenticator tenantAuthenticator, readCredential clientCredentialReader, encodeError clientErrorEncoder, handler gin.HandlerFunc) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Set(contextKeyClientErrorEncoder, encodeError)
		c.Header("X-Request-ID", requestIDFromContext(c))
		c.Header("Cache-Control", "no-store")
		telemetry := newRequestTelemetry(requestIDFromContext(c), requestLogPath(c.Request.URL))
		c.Request = c.Request.WithContext(requestContextWithTelemetry(c.Request.Context(), telemetry))
		start := time.Now()
		credential, valid := readCredential(c.Request)
		if !valid {
			encodeError(c, http.StatusUnauthorized, "invalid_api_key", errorAPIKeyRequired)
			return
		}
		tenant, ok := authenticator.authenticate(c.Request.Context(), credential)
		telemetry.addPhase(requestTelemetryPhaseAuthentication, time.Since(start))
		if !ok {
			encodeError(c, http.StatusUnauthorized, "invalid_api_key", errorAPIKeyInvalid)
			return
		}
		c.Set(contextKeyTenant, tenant)
		handler(c)
	}
}

type completionEncoder func(*gin.Context, chatRequestParameters, completionResult)

type chatResponseEncoders struct {
	completion completionEncoder
	replay     func(*gin.Context, structuredRequestRecord, time.Time)
}

var nativeChatEncoders = chatResponseEncoders{completion: nativeCompletionEncoder, replay: writeStructuredRequestRecord}

func nativeCompletionEncoder(c *gin.Context, request chatRequestParameters, result completionResult) {
	if _, structured := result.content.(completedStructuredData); structured {
		c.Data(http.StatusOK, structuredJSONContentType, []byte(result.content.text()))
		return
	}
	if len(result.content.toolCalls()) > 0 {
		c.JSON(http.StatusOK, gin.H{"type": "tool_calls", "tool_calls": result.content.toolCalls(), "text": result.content.text(), "usage": publicTokenUsage(result.usage)})
		return
	}
	body, mime := formatResponse(result.content.text(), preferredMime(c), request, result.usage)
	c.Data(http.StatusOK, mime, []byte(body))
}

func openAIClientAdapters(configuration Configuration, auth tenantAuthenticator, providers *providerRegistry, coordinator *providerRouter, store *managedTenantStore, logger *zap.SugaredLogger) []ClientProtocolAdapter {
	wrap := func(endpoint string, handler gin.HandlerFunc) gin.HandlerFunc {
		return bearerTenantHandler(auth, managedRequestTimeoutHandler(configuration.requestTimeoutPolicy, logger, store, endpoint, handler))
	}
	return []ClientProtocolAdapter{
		{Name: "openai-chat", Routes: []ClientProtocolRoute{{http.MethodPost, chatCompletionsPath, wrap(usageEndpointV2, openAITextHandler(clientChatProtocol, configuration.MaxPromptBytes, providers, coordinator, store, logger))}}},
		{Name: "openai-responses", Routes: []ClientProtocolRoute{{http.MethodPost, responsesPath, wrap(usageEndpointV2, openAITextHandler(clientResponsesProtocol, configuration.MaxPromptBytes, providers, coordinator, store, logger))}}},
		{Name: "openai-models", Routes: []ClientProtocolRoute{{http.MethodGet, modelsPath, bearerTenantHandler(auth, openAIModelsHandler(configuration.ProviderCatalog, providers))}}},
		{Name: "openai-transcription", Routes: []ClientProtocolRoute{{http.MethodPost, transcriptionsPath, wrap(usageEndpointDictation, openAITranscriptionHandler(configuration.MaxInputAudioBytes, providers, coordinator, store, logger))}}},
	}
}

func registerClientMethodErrors(router *gin.Engine) {
	methods := map[string]string{mcpPath: http.MethodPost, chatCompletionsPath: http.MethodPost, responsesPath: http.MethodPost, modelsPath: http.MethodGet, transcriptionsPath: http.MethodPost}
	router.NoRoute(func(c *gin.Context) {
		quotePath := strings.TrimPrefix(c.Request.URL.Path, llmproxycontract.FinancialQuotesPath)
		quoteAllow := ""
		if c.Request.URL.Path == llmproxycontract.FinancialQuotesPath {
			quoteAllow = "GET, POST"
		} else if strings.HasPrefix(c.Request.URL.Path, llmproxycontract.FinancialQuotesPath+"/") {
			parts := strings.Split(strings.TrimPrefix(quotePath, "/"), "/")
			if len(parts) == 1 && parts[0] != "" {
				quoteAllow = "GET, PATCH"
			}
			if len(parts) == 2 && parts[0] != "" && parts[1] == "executions" {
				quoteAllow = "GET, POST"
			}
		}
		if quoteAllow != "" {
			c.Header(headerCacheControl, cacheControlNoStore)
			c.Header("Vary", "Authorization")
			c.Header("Allow", quoteAllow)
			c.JSON(http.StatusMethodNotAllowed, mediaOperationErrorEnvelope{Error: mediaOperationErrorResponse{Code: "method_not_allowed"}})
			return
		}

		financialID, financialChild := strings.CutPrefix(c.Request.URL.Path, llmproxycontract.FinancialRequestsPath+"/")
		if c.Request.URL.Path == llmproxycontract.FinancialRequestsPath || financialChild && financialID != "" && !strings.Contains(financialID, "/") {
			c.Header(headerCacheControl, cacheControlNoStore)
			c.Header("Vary", "Authorization")
			c.Header("Allow", http.MethodGet)
			c.JSON(http.StatusMethodNotAllowed, mediaOperationErrorEnvelope{Error: mediaOperationErrorResponse{Code: "method_not_allowed"}})
			return
		}

		if provider, diagnostic := strings.CutPrefix(c.Request.URL.Path, llmproxycontract.ProviderDiagnosticsPath+"/"); diagnostic && provider != "" && !strings.Contains(provider, "/") && c.Request.Method != http.MethodGet && c.Request.Method != http.MethodHead {
			c.Header("Cache-Control", "no-store")
			c.Header("Allow", "GET, HEAD")
			c.JSON(http.StatusMethodNotAllowed, mediaOperationErrorEnvelope{Error: mediaOperationErrorResponse{Code: "method_not_allowed"}})
			return
		}
		if c.Request.URL.Path == llmproxycontract.SystemOnePath {
			c.Header("Cache-Control", "no-store")
			c.Header("Vary", "Authorization")
			c.Header("Allow", http.MethodPost)
			writeSystemOneError(c, http.StatusMethodNotAllowed, "method_not_allowed", "Unsupported HTTP method.")
			return
		}
		if c.Request.URL.Path == anthropicClientMessagesPath {
			c.Header("Allow", http.MethodPost)
			writeAnthropicClientError(c, http.StatusMethodNotAllowed, "method_not_allowed", "Unsupported HTTP method.")
			return
		}
		if method, found := methods[c.Request.URL.Path]; found {
			c.Header("Allow", method)
			writeOpenAIError(c, http.StatusMethodNotAllowed, "method_not_allowed", "Unsupported HTTP method.")
			return
		}
		c.String(http.StatusNotFound, "404 page not found")
	})
}
