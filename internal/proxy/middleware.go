package proxy

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/tyemirov/llm-proxy/internal/constants"
	"github.com/tyemirov/llm-proxy/pkg/llmproxycontract"
	"go.uber.org/zap"
)

func requestLogPath(requestURL *url.URL) string {
	return requestURL.EscapedPath()
}

type requestIdentifierContextKey struct{}

func requestContextWithIdentifier(ctx context.Context, identifier string) context.Context {
	return context.WithValue(ctx, requestIdentifierContextKey{}, identifier)
}

func requestIdentifierHandler() gin.HandlerFunc {
	return func(ginContext *gin.Context) {
		requestID := rand.Text()
		ginContext.Request = ginContext.Request.WithContext(requestContextWithIdentifier(ginContext.Request.Context(), requestID))
		ginContext.Header(llmproxycontract.HeaderRequestID, requestID)
		ginContext.Next()
	}
}

func requestIDFromContext(ginContext *gin.Context) string {
	return ginContext.Request.Context().Value(requestIdentifierContextKey{}).(string)
}

// requestResponseLogger emits structured request and response metadata for traceability.
func requestResponseLogger(structuredLogger *zap.SugaredLogger) gin.HandlerFunc {
	return func(ginContext *gin.Context) {
		requestStart := time.Now()
		requestMethod := ginContext.Request.Method
		requestPath := requestLogPath(ginContext.Request.URL)
		requestClientIP := ginContext.ClientIP()

		if requestPath == healthPath {
			ginContext.Next()
			if ginContext.Writer.Status() != http.StatusOK {
				structuredLogger.Errorw("health request failed", logFieldStatus, ginContext.Writer.Status(), logFieldRequestID, requestIDFromContext(ginContext))
			}
			return
		}

		structuredLogger.Infow(
			logEventRequestReceived,
			logFieldMethod, requestMethod,
			constants.LogFieldPath, requestPath,
			logFieldClientIP, requestClientIP,
			logFieldRequestID, requestIDFromContext(ginContext),
		)

		ginContext.Next()

		responseStatus := ginContext.Writer.Status()
		responseLatencyMillis := time.Since(requestStart).Milliseconds()
		responseFields := []any{
			logFieldStatus, responseStatus,
			constants.LogFieldLatencyMilliseconds, responseLatencyMillis,
			logFieldRequestID, requestIDFromContext(ginContext),
		}
		if requestTenant, authenticated := tenantIfPresentFromContext(ginContext); authenticated {
			responseFields = append(responseFields, logFieldTenantID, requestTenant.identifier.string())
		}
		structuredLogger.Infow(logEventResponseSent, responseFields...)
	}
}

func tenantAuthenticatedHandler(authenticator tenantAuthenticator, structuredLogger *zap.SugaredLogger, handler gin.HandlerFunc) gin.HandlerFunc {
	return func(ginContext *gin.Context) {
		telemetry := newRequestTelemetry(requestIDFromContext(ginContext), requestLogPath(ginContext.Request.URL))
		ginContext.Request = ginContext.Request.WithContext(requestContextWithTelemetry(ginContext.Request.Context(), telemetry))
		authenticationStartedAt := time.Now()
		if !authenticateTenantRequest(ginContext, authenticator, structuredLogger) {
			telemetry.addPhase(requestTelemetryPhaseAuthentication, time.Since(authenticationStartedAt))
			return
		}
		telemetry.addPhase(requestTelemetryPhaseAuthentication, time.Since(authenticationStartedAt))
		handler(ginContext)
	}
}

func mediaTenantAuthenticatedHandler(authenticator tenantAuthenticator, structuredLogger *zap.SugaredLogger, handler gin.HandlerFunc) gin.HandlerFunc {
	authenticated := tenantAuthenticatedHandler(authenticator, structuredLogger, handler)
	return func(ctx *gin.Context) {
		ctx.Header("Cache-Control", "no-store")
		authenticated(ctx)
	}
}

func tenantBearerCredential(request *http.Request) (string, bool) {
	values := request.Header.Values("Authorization")
	query, queryError := url.ParseQuery(request.URL.RawQuery)
	if queryError != nil || query.Has(queryParameterKey) || len(values) != 1 {
		return "", false
	}
	const bearerPrefix = "Bearer "
	authorization := values[0]
	if len(authorization) <= len(bearerPrefix) || !strings.EqualFold(authorization[:len(bearerPrefix)], bearerPrefix) {
		return "", false
	}
	credential := authorization[len(bearerPrefix):]
	if strings.ContainsAny(credential, " \t\r\n,") {
		return "", false
	}
	return credential, true
}

func authenticateTenantRequest(ginContext *gin.Context, authenticator tenantAuthenticator, structuredLogger *zap.SugaredLogger) bool {
	credential, valid := tenantBearerCredential(ginContext.Request)
	var requestTenant tenant
	authenticated := false
	if valid {
		requestTenant, authenticated = authenticator.authenticate(ginContext.Request.Context(), credential)
	}
	if !authenticated {
		if ginContext.Request.Context().Err() != nil {
			ginContext.Status(statusClientClosedRequest)
			ginContext.Abort()
			return false
		}
		structuredLogger.Warnw(logEventForbiddenRequest, logFieldRequestID, requestIDFromContext(ginContext))
		ginContext.String(http.StatusForbidden, errorUnknownAPIKey)
		ginContext.Abort()
		return false
	}
	ginContext.Set(contextKeyTenant, requestTenant)
	return true
}

type tenantAuthenticator struct {
	managedTenants *managedTenantStore
}

func newTenantAuthenticator(managedTenants *managedTenantStore) tenantAuthenticator {
	return tenantAuthenticator{managedTenants: managedTenants}
}

func (authenticator tenantAuthenticator) authenticate(requestContext context.Context, rawSecret string) (tenant, bool) {
	return authenticator.managedTenants.authenticate(requestContext, rawSecret)
}

func tenantIfPresentFromContext(ginContext *gin.Context) (tenant, bool) {
	contextValue, exists := ginContext.Get(contextKeyTenant)
	if !exists {
		return tenant{}, false
	}
	requestTenant, ok := contextValue.(tenant)
	return requestTenant, ok
}

func authenticatedTenantFromContext(ginContext *gin.Context) tenant {
	return ginContext.MustGet(contextKeyTenant).(tenant)
}

func constantTimeDigestEquals(firstDigest [sha256.Size]byte, secondDigest [sha256.Size]byte) bool {
	return hmac.Equal(firstDigest[:], secondDigest[:])
}
