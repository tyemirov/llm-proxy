package proxy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/tyemirov/llm-proxy/internal/constants"
	"github.com/tyemirov/llm-proxy/pkg/llmproxycontract"
	"go.uber.org/zap"
)

const (
	managementAPIPath                   = "/api/management"
	managementAccountPath               = "/account"
	managementTenantsPath               = "/tenants"
	managementTenantPath                = managementTenantsPath + "/:tenant_id"
	managementDefaultsPath              = "/defaults"
	managementSecretsPath               = "/secrets"
	managementUsagePath                 = "/usage"
	managementUsageFailuresPath         = managementUsagePath + "/failures"
	managementUsageRejectionsPath       = managementUsagePath + "/rejections"
	managementAdminUsersPath            = "/admin/users"
	contextKeyManagementPrincipal       = "management_principal"
	headerAccessControlAllowCredentials = "Access-Control-Allow-Credentials"
	headerAccessControlAllowHeaders     = "Access-Control-Allow-Headers"
	headerAccessControlAllowMethods     = "Access-Control-Allow-Methods"
	headerAccessControlAllowOrigin      = "Access-Control-Allow-Origin"
	headerCacheControl                  = "Cache-Control"
	headerOrigin                        = "Origin"
	headerVary                          = "Vary"
	cacheControlNoStore                 = "no-store"
	mimeApplicationYAML                 = "application/yaml; charset=utf-8"
)

var (
	errManagementBadRequest = errors.New("management_bad_request")
	errManagementDefaults   = errors.New("management_defaults_invalid")
)

type managementService struct {
	funding            *fundingCatalog
	paymentPortal      paddlePortalClient
	paymentClientToken string
	configuration      ManagementConfiguration
	sessionValidator   *managementSessionValidator
	store              *managedTenantStore
	providers          *providerRegistry
	keyVerifier        providerKeyVerifier
	structuredLogger   *zap.SugaredLogger
}

type managementAccountResponse struct {
	User    managementUserResponse            `json:"user"`
	Tenants []managementTenantSummaryResponse `json:"tenants"`
}

type managementTenantProfileResponse struct {
	Tenant    managementTenantResponse     `json:"tenant"`
	Providers []managementProviderResponse `json:"providers"`
	Proxy     managementProxyResponse      `json:"proxy"`
}

type managementUserResponse struct {
	ID          string `json:"id"`
	Email       string `json:"email,omitempty"`
	DisplayName string `json:"display_name,omitempty"`
	AvatarURL   string `json:"avatar_url,omitempty"`
	IsAdmin     bool   `json:"is_admin"`
}

type managementTenantResponse struct {
	ID        string                           `json:"id"`
	Name      string                           `json:"name"`
	HasSecret bool                             `json:"has_secret"`
	Defaults  managementTenantDefaultsResponse `json:"defaults"`
	CreatedAt string                           `json:"created_at"`
	UpdatedAt string                           `json:"updated_at"`
}

type managementTenantSummaryResponse struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	HasSecret bool   `json:"has_secret"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

type managementTenantDefaultsResponse struct {
	Provider              string `json:"provider"`
	Model                 string `json:"model"`
	TranscriptionProvider string `json:"transcription_provider"`
	TranscriptionModel    string `json:"transcription_model"`
	SpeechProvider        string `json:"speech_provider"`
	SpeechModel           string `json:"speech_model"`
	SystemPrompt          string `json:"system_prompt"`
	ReasoningEffort       string `json:"reasoning_effort"`
}

type managementProviderResponse struct {
	Services                  []ProviderCatalogService                `json:"services"`
	ID                        string                                  `json:"id"`
	Label                     string                                  `json:"label"`
	APIServiceLabel           string                                  `json:"api_service_label"`
	KeyAcquisitionURL         string                                  `json:"key_acquisition_url"`
	Aliases                   []string                                `json:"aliases"`
	Capabilities              []string                                `json:"capabilities"`
	Resources                 []llmproxycontract.ProviderResourceKind `json:"resources"`
	ModelFamilies             []managementCatalogIdentityResponse     `json:"model_families"`
	Configured                bool                                    `json:"configured"`
	Fields                    []managementProviderFieldResponse       `json:"fields"`
	TextModel                 string                                  `json:"text_model"`
	SystemPrompt              string                                  `json:"system_prompt"`
	TextDefaultModel          string                                  `json:"text_default_model"`
	TextModels                []managementTextModelResponse           `json:"text_models"`
	SupportsDictation         bool                                    `json:"supports_dictation"`
	TranscriptionDefaultModel string                                  `json:"transcription_default_model,omitempty"`
	TranscriptionModels       []string                                `json:"transcription_models"`
	SupportsSpeech            bool                                    `json:"supports_speech"`
	SpeechDefaultModel        string                                  `json:"speech_default_model,omitempty"`
	SpeechModels              []string                                `json:"speech_models"`
	// PrepaidOfferings lists the enabled offerings a tenant can use through
	// prepaid access. It is empty when the provider has no qualified platform
	// connection or no enabled offering.
	PrepaidOfferings []prepaidOffering `json:"prepaid_offerings"`
}

type managementCatalogIdentityResponse struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

type managementProviderFieldResponse struct {
	ID          string                                    `json:"id"`
	Label       string                                    `json:"label"`
	Kind        string                                    `json:"kind"`
	Type        string                                    `json:"type"`
	Required    bool                                      `json:"required"`
	Default     string                                    `json:"default"`
	Secret      bool                                      `json:"secret"`
	Validation  managementProviderFieldValidationResponse `json:"validation"`
	Configured  bool                                      `json:"configured"`
	Value       *string                                   `json:"value,omitempty"`
	MaskedValue string                                    `json:"masked_value,omitempty"`
}

type managementProviderFieldValidationResponse struct {
	MinimumLength  int      `json:"minimum_length,omitempty"`
	Pattern        string   `json:"pattern,omitempty"`
	AllowedSchemes []string `json:"allowed_schemes,omitempty"`
}

type managementTextModelResponse struct {
	ID              string                                       `json:"id"`
	ReasoningEffort *managementReasoningEffortCapabilityResponse `json:"reasoning_effort,omitempty"`
}

type managementReasoningEffortCapabilityResponse struct {
	Adapter string   `json:"adapter"`
	Efforts []string `json:"efforts"`
}

type managementProxyResponse struct {
	TextPath      string `json:"text_path"`
	V2Path        string `json:"v2_path"`
	DictationPath string `json:"dictation_path"`
}

type managementSecretResponse struct {
	Secret  string                          `json:"secret"`
	Profile managementTenantProfileResponse `json:"profile"`
}

type managementUsageSummaryResponse struct {
	Interval         string                            `json:"interval"`
	BucketUnit       string                            `json:"bucket_unit"`
	RejectedRequests int                               `json:"rejected_requests"`
	Totals           managementUsageAggregateResponse  `json:"totals"`
	Buckets          []managementUsageBucketResponse   `json:"buckets"`
	Providers        []managementUsageProviderResponse `json:"providers"`
	Models           []managementUsageModelResponse    `json:"models"`
	StatusCodes      []managementUsageStatusResponse   `json:"status_codes"`
}

type managementUsageFailuresResponse struct {
	Interval   string                          `json:"interval"`
	Failures   []managementUsageDetailResponse `json:"failures"`
	NextCursor string                          `json:"next_cursor,omitempty"`
}

type managementAccountUsageFailuresResponse struct {
	Interval   string                                 `json:"interval"`
	Failures   []managementAccountUsageDetailResponse `json:"failures"`
	NextCursor string                                 `json:"next_cursor,omitempty"`
}

type managementUsageRejectionsResponse struct {
	Interval   string                          `json:"interval"`
	Rejections []managementUsageDetailResponse `json:"rejections"`
	NextCursor string                          `json:"next_cursor,omitempty"`
}

type managementAccountUsageRejectionsResponse struct {
	Interval   string                                 `json:"interval"`
	Rejections []managementAccountUsageDetailResponse `json:"rejections"`
	NextCursor string                                 `json:"next_cursor,omitempty"`
}

type managementUsageDetailResponse struct {
	OccurredAt          string `json:"occurred_at"`
	Endpoint            string `json:"endpoint"`
	Provider            string `json:"provider"`
	Model               string `json:"model"`
	StatusCode          int    `json:"status_code"`
	OutcomeCode         string `json:"outcome_code"`
	LatencyMilliseconds int64  `json:"latency_ms"`
}

type managementAccountUsageDetailResponse struct {
	TenantID   string `json:"tenant_id"`
	TenantName string `json:"tenant_name"`
	managementUsageDetailResponse
}

type managementAdminUsageSummaryResponse struct {
	PeriodDays       int                               `json:"period_days"`
	RejectedRequests int                               `json:"rejected_requests"`
	Totals           managementUsageAggregateResponse  `json:"totals"`
	Daily            []managementUsageDailyResponse    `json:"daily"`
	Providers        []managementUsageProviderResponse `json:"providers"`
	Models           []managementUsageModelResponse    `json:"models"`
	StatusCodes      []managementUsageStatusResponse   `json:"status_codes"`
}

type managementTokenCoverageResponse struct {
	RequestTokens  managedTokenMeasurementCoverage `json:"request_tokens"`
	ResponseTokens managedTokenMeasurementCoverage `json:"response_tokens"`
	TotalTokens    managedTokenMeasurementCoverage `json:"total_tokens"`
}

type managementUsageAggregateResponse struct {
	TokenCoverage              managementTokenCoverageResponse `json:"token_coverage"`
	Requests                   int                             `json:"requests"`
	SuccessfulRequests         int                             `json:"successful_requests"`
	FailedRequests             int                             `json:"failed_requests"`
	TextRequests               int                             `json:"text_requests"`
	DictationRequests          int                             `json:"dictation_requests"`
	RequestTokens              int                             `json:"request_tokens"`
	ResponseTokens             int                             `json:"response_tokens"`
	TotalTokens                int                             `json:"total_tokens"`
	AverageLatencyMilliseconds int64                           `json:"average_latency_ms"`
}

type managementUsageDailyResponse struct {
	Date string                           `json:"date"`
	Data managementUsageAggregateResponse `json:"data"`
}

type managementUsageBucketResponse struct {
	Start string                           `json:"start"`
	Data  managementUsageAggregateResponse `json:"data"`
}

type managementUsageProviderResponse struct {
	Provider string                           `json:"provider"`
	Data     managementUsageAggregateResponse `json:"data"`
}

type managementUsageModelResponse struct {
	Provider string                           `json:"provider"`
	Model    string                           `json:"model"`
	Data     managementUsageAggregateResponse `json:"data"`
}

type managementUsageStatusResponse struct {
	StatusCode int `json:"status_code"`
	Requests   int `json:"requests"`
}

type managementAdminUsersResponse struct {
	PeriodDays int                           `json:"period_days"`
	Users      []managementAdminUserResponse `json:"users"`
}

type managementAdminUserResponse struct {
	User        managementUserResponse          `json:"user"`
	TenantCount int                             `json:"tenant_count"`
	Tenants     []managementAdminTenantResponse `json:"tenants"`
}

type managementAdminTenantResponse struct {
	ID        string                              `json:"id"`
	Name      string                              `json:"name"`
	HasSecret bool                                `json:"has_secret"`
	CreatedAt string                              `json:"created_at"`
	UpdatedAt string                              `json:"updated_at"`
	Usage     managementAdminUsageSummaryResponse `json:"usage"`
}

type managementTenantNameRequest struct {
	Name string `json:"name"`
}

type managementDefaultsRequest struct {
	Provider              string  `json:"provider"`
	Model                 string  `json:"model"`
	TranscriptionProvider string  `json:"transcription_provider"`
	TranscriptionModel    string  `json:"transcription_model"`
	SpeechProvider        string  `json:"speech_provider"`
	SpeechModel           string  `json:"speech_model"`
	SystemPrompt          string  `json:"system_prompt"`
	ReasoningEffort       *string `json:"reasoning_effort"`
}

func newManagementService(configuration ManagementConfiguration, sessionValidator *managementSessionValidator, store *managedTenantStore, providers *providerRegistry, keyVerifier providerKeyVerifier, structuredLogger *zap.SugaredLogger) *managementService {
	return &managementService{
		configuration:    configuration,
		sessionValidator: sessionValidator,
		store:            store,
		providers:        providers,
		keyVerifier:      keyVerifier,
		structuredLogger: structuredLogger,
	}
}

func (service *managementService) registerRoutes(router *gin.Engine) {
	router.GET(ManagementConfigUIPath, service.corsMiddleware(), service.configUIHandler())
	router.OPTIONS(ManagementConfigUIPath, service.corsMiddleware(), service.corsPreflightHandler())

	managementGroup := router.Group(managementAPIPath)
	managementGroup.Use(service.corsMiddleware())
	managementGroup.OPTIONS("/*path", service.corsPreflightHandler())
	managementGroup.Use(service.sessionMiddleware())
	managementGroup.Use(service.managementMutationMiddleware())
	managementGroup.GET(managementAccountPath, service.accountHandler())
	managementGroup.GET(managementBillingAccountsPath, service.listBillingAccountsHandler())
	managementGroup.POST(managementBillingAccountsPath, service.createBillingAccountHandler())
	managementGroup.GET(managementBillingAccountPath, service.getBillingAccountHandler())
	managementGroup.GET(managementPaymentCheckoutPath, service.paymentCheckoutHandler())
	managementGroup.GET(managementPaymentReceiptPath, service.paymentReceiptHandler())
	managementGroup.POST(managementPaymentPortalSessionsPath, service.createPaymentPortalSessionHandler())
	managementGroup.GET(managementFundingOffersPath, service.fundingOffersHandler())
	managementGroup.POST(managementFundingOrdersPath, service.createFundingOrderHandler())
	managementGroup.GET(managementFundingOrdersPath, service.listFundingOrdersHandler())
	managementGroup.GET(managementFundingOrderPath, service.getFundingOrderHandler())
	managementGroup.GET(managementFundsBalancePath, service.getFundsBalanceHandler())
	managementGroup.GET(managementFundsReservationsPath, service.listFundsReservationsHandler())
	managementGroup.GET(managementFundsReservationPath, service.getFundsReservationHandler())
	managementGroup.GET(managementFundsEntriesPath, service.listFundsEntriesHandler())
	managementGroup.GET(managementFundsTenantLimitPath, service.fundsTenantLimitHandler())
	managementGroup.PUT(managementFundsTenantLimitPath, service.fundsTenantLimitHandler())
	managementGroup.GET(managementChargesPath, service.listChargesHandler())
	managementGroup.GET(managementChargePath, service.getChargeHandler())
	managementGroup.GET(managementPriceSnapshotPath, service.getPriceSnapshotHandler())
	managementGroup.GET(managementJournalRequestsPath, service.listJournalRequestsHandler())
	managementGroup.GET(managementJournalRequestPath, service.getJournalRequestHandler())
	managementGroup.GET(managementRequestChargeSummaryPath, service.getRequestChargeSummaryHandler())
	managementGroup.GET(managementJournalAttemptsPath, service.listJournalAttemptsHandler())
	managementGroup.GET(managementJournalObservationsPath, service.listJournalObservationsHandler())
	managementGroup.GET(managementJournalCasesPath, service.listJournalCasesHandler())
	managementGroup.GET(managementFundsResolutionPath, service.fundsResolutionHandler())
	managementGroup.PUT(managementFundsResolutionPath, service.fundsResolutionHandler())
	managementGroup.GET(managementFundsCreditPath, service.fundsCorrectionHandler())
	managementGroup.PUT(managementFundsCreditPath, service.fundsCorrectionHandler())
	managementGroup.GET(managementPlatformConnectionsPath, service.listPlatformConnectionsHandler())
	managementGroup.POST(managementPlatformConnectionsPath, service.createPlatformConnectionHandler())
	managementGroup.GET(managementPlatformConnectionPath, service.getPlatformConnectionHandler())
	managementGroup.PUT(managementPlatformConnectionPath, service.rotatePlatformConnectionHandler())
	managementGroup.GET(managementHostedGrantsPath, service.listHostedGrantsHandler())
	managementGroup.GET(managementHostedGrantPath, service.getHostedGrantHandler())
	managementGroup.GET(managementPrepaidAccessPath, service.prepaidAccessHandler())
	managementGroup.PATCH(managementPrepaidAccessPath, service.prepaidAccessHandler())
	managementGroup.GET(managementHostedGrantRevisionsPath, service.listHostedGrantRevisionsHandler())
	managementGroup.GET(managementUsagePath, service.accountUsageHandler())
	managementGroup.GET(managementUsageFailuresPath, service.accountUsageDetailsHandler(managedUsageDispositionFailed))
	managementGroup.GET(managementUsageRejectionsPath, service.accountUsageDetailsHandler(managedUsageDispositionRejected))
	managementGroup.POST(managementTenantsPath, service.createTenantHandler())
	managementGroup.GET(managementConnectionsPath, service.listConnectionsHandler())
	managementGroup.POST(managementConnectionsPath, service.saveConnectionHandler(true))
	managementGroup.GET(managementConnectionPath, service.getConnectionHandler())
	managementGroup.PUT(managementConnectionPath, service.saveConnectionHandler(false))
	managementGroup.PATCH(managementConnectionPath, service.saveConnectionStorageHandler())
	managementGroup.DELETE(managementConnectionPath, service.deleteConnectionHandler())
	managementGroup.GET(managementAdminUsersPath, service.adminUsersHandler())

	tenantGroup := managementGroup.Group(managementTenantPath)
	tenantGroup.GET("", service.tenantProfileHandler())
	tenantGroup.PUT("", service.renameTenantHandler())
	tenantGroup.DELETE("", service.deleteTenantHandler())
	tenantGroup.GET(managementUsagePath, service.usageHandler())
	tenantGroup.GET(managementUsageFailuresPath, service.usageDetailsHandler(managedUsageDispositionFailed))
	tenantGroup.GET(managementUsageRejectionsPath, service.usageDetailsHandler(managedUsageDispositionRejected))
	tenantGroup.PUT("/provider-profiles/:provider", service.saveTenantProviderProfileHandler())
	tenantGroup.GET(managementConnectionsPath, service.listProviderAssignmentsHandler())
	tenantGroup.PUT(managementTenantConnectionPath, service.assignConnectionHandler())
	tenantGroup.DELETE(managementTenantConnectionPath, service.detachConnectionHandler())
	tenantGroup.PUT(managementDefaultsPath, service.updateDefaultsHandler())
	tenantGroup.POST(managementSecretsPath, service.generateSecretHandler())
}

func (service *managementService) sessionMiddleware() gin.HandlerFunc {
	return func(ginContext *gin.Context) {
		principal, validationError := service.sessionValidator.validateRequest(ginContext.Request)
		if validationError != nil {
			service.structuredLogger.Warnw("management session rejected", "reason", managementSessionRejectionReason(validationError))
			ginContext.AbortWithStatus(http.StatusUnauthorized)
			return
		}
		ginContext.Set(contextKeyManagementPrincipal, principal)
		ginContext.Next()
	}
}

func (service *managementService) configUIHandler() gin.HandlerFunc {
	return func(ginContext *gin.Context) {
		ginContext.Header(headerCacheControl, cacheControlNoStore)
		ginContext.Data(http.StatusOK, mimeApplicationYAML, []byte(RenderManagementConfigUI(service.configuration)))
	}
}

func (service *managementService) corsMiddleware() gin.HandlerFunc {
	return func(ginContext *gin.Context) {
		ginContext.Header(headerCacheControl, cacheControlNoStore)
		service.applyCORSHeaders(ginContext)
		ginContext.Next()
	}
}

func (service *managementService) managementMutationMiddleware() gin.HandlerFunc {
	return func(ginContext *gin.Context) {
		if !managementMethodUnsafe(ginContext.Request.Method) {
			ginContext.Next()
			return
		}
		requestOrigin := strings.TrimSpace(ginContext.GetHeader(headerOrigin))
		if requestOrigin != constants.EmptyString && requestOrigin != service.configuration.PublicOrigin {
			ginContext.AbortWithStatus(http.StatusForbidden)
			return
		}
		if !managementRequestJSON(ginContext.GetHeader(headerContentType)) {
			ginContext.AbortWithStatus(http.StatusUnsupportedMediaType)
			return
		}
		ginContext.Next()
	}
}

func (service *managementService) corsPreflightHandler() gin.HandlerFunc {
	return func(ginContext *gin.Context) {
		if strings.TrimSpace(ginContext.GetHeader(headerOrigin)) != service.configuration.PublicOrigin {
			ginContext.AbortWithStatus(http.StatusForbidden)
			return
		}
		ginContext.AbortWithStatus(http.StatusNoContent)
	}
}

func (service *managementService) applyCORSHeaders(ginContext *gin.Context) {
	requestOrigin := strings.TrimSpace(ginContext.GetHeader(headerOrigin))
	if requestOrigin == "" || requestOrigin != service.configuration.PublicOrigin {
		return
	}
	ginContext.Header(headerAccessControlAllowOrigin, requestOrigin)
	ginContext.Header(headerAccessControlAllowCredentials, "true")
	ginContext.Header(headerAccessControlAllowHeaders, headerContentType+", "+managementIdempotencyHeader)
	ginContext.Header(headerAccessControlAllowMethods, "GET, PUT, PATCH, POST, DELETE, OPTIONS")
	ginContext.Header(headerVary, headerOrigin)
}

func tenantSummaryResponses(summaries []managedTenantSummary) []managementTenantSummaryResponse {
	tenants := make([]managementTenantSummaryResponse, 0, len(summaries))
	for _, tenantSummary := range summaries {
		tenants = append(tenants, managementTenantSummaryResponse{
			ID:        tenantSummary.tenantID,
			Name:      tenantSummary.name,
			HasSecret: tenantSummary.hasSecret,
			CreatedAt: tenantSummary.createdAt.Format(time.RFC3339),
			UpdatedAt: tenantSummary.updatedAt.Format(time.RFC3339),
		})
	}
	return tenants
}

func (service *managementService) accountHandler() gin.HandlerFunc {
	return func(ginContext *gin.Context) {
		principal := managementPrincipalFromContext(ginContext)
		snapshot, snapshotError := service.store.account(principal)
		if snapshotError != nil {
			ginContext.String(http.StatusInternalServerError, snapshotError.Error())
			return
		}
		tenants := tenantSummaryResponses(snapshot.tenants)
		ginContext.Header(headerCacheControl, cacheControlNoStore)
		ginContext.JSON(http.StatusOK, managementAccountResponse{
			User: managementUserResponse{
				ID:          snapshot.userID,
				Email:       snapshot.userEmail,
				DisplayName: snapshot.userDisplayName,
				AvatarURL:   snapshot.userAvatarURL,
				IsAdmin:     principal.isAdmin,
			},
			Tenants: tenants,
		})
	}
}

func (service *managementService) createTenantHandler() gin.HandlerFunc {
	return func(ginContext *gin.Context) {
		var request managementTenantNameRequest
		if decodeError := decodeManagementJSON(ginContext, &request); decodeError != nil {
			ginContext.String(http.StatusBadRequest, decodeError.Error())
			return
		}
		name, nameError := newManagedTenantName(request.Name)
		if nameError != nil {
			ginContext.String(http.StatusBadRequest, nameError.Error())
			return
		}
		snapshot, createError := service.store.createTenant(managementPrincipalFromContext(ginContext), name)
		if createError != nil {
			writeManagementStoreError(ginContext, createError)
			return
		}
		service.writeTenantProfileResponse(ginContext, snapshot, http.StatusCreated)
	}
}

func (service *managementService) tenantProfileHandler() gin.HandlerFunc {
	return func(ginContext *gin.Context) {
		tenantIdentifier, identifierValid := managementTenantIdentifierFromContext(ginContext)
		if !identifierValid {
			return
		}
		snapshot, snapshotError := service.store.tenantProfile(managementPrincipalFromContext(ginContext), tenantIdentifier)
		if snapshotError != nil {
			writeManagementStoreError(ginContext, snapshotError)
			return
		}
		service.writeTenantProfileResponse(ginContext, snapshot, http.StatusOK)
	}
}

func (service *managementService) renameTenantHandler() gin.HandlerFunc {
	return func(ginContext *gin.Context) {
		tenantIdentifier, identifierValid := managementTenantIdentifierFromContext(ginContext)
		if !identifierValid {
			return
		}
		var request managementTenantNameRequest
		if decodeError := decodeManagementJSON(ginContext, &request); decodeError != nil {
			ginContext.String(http.StatusBadRequest, decodeError.Error())
			return
		}
		name, nameError := newManagedTenantName(request.Name)
		if nameError != nil {
			ginContext.String(http.StatusBadRequest, nameError.Error())
			return
		}
		snapshot, renameError := service.store.renameTenant(managementPrincipalFromContext(ginContext), tenantIdentifier, name)
		if renameError != nil {
			writeManagementStoreError(ginContext, renameError)
			return
		}
		service.writeTenantProfileResponse(ginContext, snapshot, http.StatusOK)
	}
}

func (service *managementService) deleteTenantHandler() gin.HandlerFunc {
	return func(ginContext *gin.Context) {
		tenantIdentifier, identifierValid := managementTenantIdentifierFromContext(ginContext)
		if !identifierValid {
			return
		}
		if deleteError := service.store.deleteTenant(managementPrincipalFromContext(ginContext), tenantIdentifier); deleteError != nil {
			writeManagementStoreError(ginContext, deleteError)
			return
		}
		ginContext.Status(http.StatusNoContent)
	}
}

func (service *managementService) usageHandler() gin.HandlerFunc {
	return func(ginContext *gin.Context) {
		tenantIdentifier, identifierValid := managementTenantIdentifierFromContext(ginContext)
		if !identifierValid {
			return
		}
		interval, intervalValid := managementUsageInterval(ginContext)
		if !intervalValid {
			return
		}
		principal := managementPrincipalFromContext(ginContext)
		summary, summaryError := service.store.usageSummary(principal, tenantIdentifier, interval)
		if summaryError != nil {
			writeManagementStoreError(ginContext, summaryError)
			return
		}
		ginContext.Header(headerCacheControl, cacheControlNoStore)
		ginContext.JSON(http.StatusOK, managementUsageSummary(summary))
	}
}

func (service *managementService) accountUsageHandler() gin.HandlerFunc {
	return func(ginContext *gin.Context) {
		interval, intervalValid := managementUsageInterval(ginContext)
		if !intervalValid {
			return
		}
		summary, summaryError := service.store.accountUsageSummary(managementPrincipalFromContext(ginContext), interval)
		if summaryError != nil {
			writeManagementStoreError(ginContext, summaryError)
			return
		}
		ginContext.Header(headerCacheControl, cacheControlNoStore)
		ginContext.JSON(http.StatusOK, managementUsageSummary(summary))
	}
}

func (service *managementService) usageDetailsHandler(disposition managedUsageDisposition) gin.HandlerFunc {
	return func(ginContext *gin.Context) {
		tenantIdentifier, identifierValid := managementTenantIdentifierFromContext(ginContext)
		if !identifierValid {
			return
		}
		query, queryError := newManagedUsageDetailQuery(ginContext.Request.URL.Query(), tenantIdentifier.string(), disposition)
		if queryError != nil {
			ginContext.String(http.StatusBadRequest, queryError.Error())
			return
		}
		page, pageError := service.store.usageDetails(managementPrincipalFromContext(ginContext), tenantIdentifier, query)
		if pageError != nil {
			writeManagementStoreError(ginContext, pageError)
			return
		}
		ginContext.Header(headerCacheControl, cacheControlNoStore)
		if disposition == managedUsageDispositionRejected {
			ginContext.JSON(http.StatusOK, managementUsageRejectionsResponseFor(page))
			return
		}
		ginContext.JSON(http.StatusOK, managementUsageFailuresResponseFor(page))
	}
}

func (service *managementService) accountUsageDetailsHandler(disposition managedUsageDisposition) gin.HandlerFunc {
	return func(ginContext *gin.Context) {
		query, queryError := newManagedUsageDetailQuery(ginContext.Request.URL.Query(), managedUsageAllTenantsScope, disposition)
		if queryError != nil {
			ginContext.String(http.StatusBadRequest, queryError.Error())
			return
		}
		page, pageError := service.store.accountUsageDetails(managementPrincipalFromContext(ginContext), query)
		if pageError != nil {
			writeManagementStoreError(ginContext, pageError)
			return
		}
		ginContext.Header(headerCacheControl, cacheControlNoStore)
		if disposition == managedUsageDispositionRejected {
			ginContext.JSON(http.StatusOK, managementAccountUsageRejectionsResponseFor(page))
			return
		}
		ginContext.JSON(http.StatusOK, managementAccountUsageFailuresResponseFor(page))
	}
}

func managementUsageInterval(ginContext *gin.Context) (usageInterval, bool) {
	query := ginContext.Request.URL.Query()
	intervalValues, intervalExists := query["interval"]
	if len(query) != 1 || !intervalExists || len(intervalValues) != 1 {
		ginContext.String(http.StatusBadRequest, errManagedUsageIntervalInvalid.Error())
		return "", false
	}
	interval, intervalError := newUsageInterval(intervalValues[0])
	if intervalError != nil {
		ginContext.String(http.StatusBadRequest, intervalError.Error())
		return "", false
	}
	return interval, true
}

func (service *managementService) adminUsersHandler() gin.HandlerFunc {
	return func(ginContext *gin.Context) {
		principal := managementPrincipalFromContext(ginContext)
		if !principal.isAdmin {
			ginContext.AbortWithStatus(http.StatusForbidden)
			return
		}
		summary, summaryError := service.store.adminUsersSummary()
		if summaryError != nil {
			ginContext.String(http.StatusInternalServerError, summaryError.Error())
			return
		}
		ginContext.JSON(http.StatusOK, service.adminUsersResponse(summary))
	}
}

func (service *managementService) updateDefaultsHandler() gin.HandlerFunc {
	return func(ginContext *gin.Context) {
		tenantIdentifier, identifierValid := managementTenantIdentifierFromContext(ginContext)
		if !identifierValid {
			return
		}
		principal := managementPrincipalFromContext(ginContext)
		var request managementDefaultsRequest
		if decodeError := decodeManagementJSON(ginContext, &request); decodeError != nil {
			ginContext.String(http.StatusBadRequest, decodeError.Error())
			return
		}
		rawDefaults, defaultsRequestError := request.tenantDefaults()
		if defaultsRequestError != nil {
			ginContext.String(http.StatusBadRequest, defaultsRequestError.Error())
			return
		}
		defaults, defaultsConstructionError := newManagedRoutingDefaults(service.providers, rawDefaults)
		if defaultsConstructionError != nil {
			ginContext.String(http.StatusBadRequest, defaultsConstructionError.Error())
			return
		}
		snapshot, storeError := service.store.updateDefaults(principal, tenantIdentifier, defaults)
		if storeError != nil {
			writeManagementStoreError(ginContext, storeError)
			return
		}
		service.writeTenantProfileResponse(ginContext, snapshot, http.StatusOK)
	}
}

func (service *managementService) generateSecretHandler() gin.HandlerFunc {
	return func(ginContext *gin.Context) {
		tenantIdentifier, identifierValid := managementTenantIdentifierFromContext(ginContext)
		if !identifierValid {
			return
		}
		principal := managementPrincipalFromContext(ginContext)
		rawSecret, snapshot, generationError := service.store.generateSecret(principal, tenantIdentifier)
		if generationError != nil {
			writeManagementStoreError(ginContext, generationError)
			return
		}
		profile, profileError := service.tenantProfileResponse(ginContext.Request.Context(), snapshot)
		if profileError != nil {
			writeTenantProfileError(ginContext, profileError)
			return
		}
		ginContext.Header(headerCacheControl, cacheControlNoStore)
		ginContext.JSON(http.StatusOK, managementSecretResponse{
			Secret:  rawSecret,
			Profile: profile,
		})
	}
}

func (service *managementService) writeTenantProfileResponse(ginContext *gin.Context, snapshot managedTenantSnapshot, statusCode int) {
	profile, profileError := service.tenantProfileResponse(ginContext.Request.Context(), snapshot)
	if profileError != nil {
		writeTenantProfileError(ginContext, profileError)
		return
	}
	ginContext.Header(headerCacheControl, cacheControlNoStore)
	ginContext.JSON(statusCode, profile)
}

// writeTenantProfileError reports invalid stored defaults by their reason and
// a storage failure by its code only.
func writeTenantProfileError(ginContext *gin.Context, err error) {
	if !errors.Is(err, errManagedRoutingDefaultsInvalid) {
		writeConnectionError(ginContext, err)
		return
	}
	ginContext.String(http.StatusInternalServerError, err.Error())
}

func (service *managementService) tenantProfileResponse(ctx context.Context, snapshot managedTenantSnapshot) (managementTenantProfileResponse, error) {
	defaults, defaultsError := validatePersistedManagedRoutingDefaults(service.providers, snapshot.providerSettings, snapshot.defaults)
	if defaultsError != nil {
		return managementTenantProfileResponse{}, fmt.Errorf("%w: tenant=%s: %w", errManagedRoutingDefaultsInvalid, snapshot.tenantID, defaultsError)
	}
	prepaid := map[providerID][]prepaidOffering{}
	if len(service.store.prepaid) != 0 {
		available, err := service.store.database.prepaidProviders(ctx)
		if err != nil {
			return managementTenantProfileResponse{}, err
		}
		for provider, offerings := range service.store.prepaid {
			if available[provider] {
				prepaid[provider] = offerings
			}
		}
	}
	profile := managementTenantProfileResponse{
		Tenant: managementTenantResponse{
			ID:        snapshot.tenantID,
			Name:      snapshot.tenantName,
			HasSecret: snapshot.hasSecret,
			Defaults:  managementDefaultsResponse(defaults),
			CreatedAt: snapshot.createdAt.Format(time.RFC3339),
			UpdatedAt: snapshot.updatedAt.Format(time.RFC3339),
		},
		Providers: service.providerResponses(snapshot.providerSettings, prepaid),
		Proxy: managementProxyResponse{
			TextPath:      rootPath,
			V2Path:        v2Path,
			DictationPath: dictatePath,
		},
	}
	service.store.higgs.scopeProfile(snapshot, &profile)
	return profile, nil
}

func managementTenantIdentifierFromContext(ginContext *gin.Context) (managedTenantIdentifier, bool) {
	tenantIdentifier, identifierError := newManagedTenantIdentifier(ginContext.Param("tenant_id"))
	if identifierError != nil {
		ginContext.AbortWithStatus(http.StatusNotFound)
		return "", false
	}
	return tenantIdentifier, true
}

func writeManagementStoreError(ginContext *gin.Context, storeError error) {
	switch {
	case errors.Is(storeError, errManagedTenantNotFound):
		ginContext.AbortWithStatus(http.StatusNotFound)
	case errors.Is(storeError, errManagedTenantNameConflict), errors.Is(storeError, errManagedFinalTenantDeletion), errors.Is(storeError, errManagedProviderKeyConflict), errors.Is(storeError, errManagedTenantHostedHistory):
		ginContext.String(http.StatusConflict, storeError.Error())
	case errors.Is(storeError, errManagedTenantNameInvalid), errors.Is(storeError, errManagedProviderKeyInvalid), errors.Is(storeError, errManagedProviderBaseURLInvalid), errors.Is(storeError, errManagementDefaults):
		ginContext.String(http.StatusBadRequest, storeError.Error())
	case errors.Is(storeError, errManagedUsageOutcomeInvalid):
		ginContext.String(http.StatusInternalServerError, errManagedUsageOutcomeInvalid.Error())
	case errors.Is(storeError, errManagedUsageDispositionInvalid):
		ginContext.String(http.StatusInternalServerError, errManagedUsageDispositionInvalid.Error())
	default:
		ginContext.String(http.StatusInternalServerError, errManagedTenantStorePersist.Error())
	}
}

func writeProviderKeyVerificationError(ginContext *gin.Context, verificationError error) {
	switch {
	case errors.Is(verificationError, errProviderKeyRejected):
		ginContext.String(http.StatusUnprocessableEntity, errProviderKeyRejected.Error())
	case errors.Is(verificationError, errProviderKeyVerificationRateLimited):
		ginContext.String(http.StatusTooManyRequests, errProviderKeyVerificationRateLimited.Error())
	case errors.Is(verificationError, errProviderKeyVerificationTimedOut):
		ginContext.String(http.StatusGatewayTimeout, errProviderKeyVerificationTimedOut.Error())
	default:
		ginContext.String(http.StatusServiceUnavailable, errProviderKeyVerificationUnavailable.Error())
	}
}

func (service *managementService) providerResponses(providerSettings map[providerID]managedProviderSettings, prepaid map[providerID][]prepaidOffering) []managementProviderResponse {
	summaries := service.providers.providerSummaries()
	responses := make([]managementProviderResponse, 0, len(summaries))
	for _, summary := range summaries {
		providerIdentifier := providerID(summary.identifier)
		definition := service.providers.definitions[providerIdentifier]
		if definition.connectionOwnership != CatalogProviderConnectionTenant {
			continue
		}
		settings, configured := providerSettings[providerIdentifier]
		textModels := make([]managementTextModelResponse, 0, len(summary.textModels))
		for _, model := range summary.textModels {
			textModels = append(textModels, managementTextModelResponse{
				ID:              model.identifier,
				ReasoningEffort: managementReasoningEffortCapabilityResponseFor(model.reasoningEffort),
			})
		}
		modelFamilies := make([]managementCatalogIdentityResponse, 0, len(summary.modelFamilies))
		for _, family := range summary.modelFamilies {
			modelFamilies = append(modelFamilies, managementCatalogIdentityResponse{ID: family.ID, Label: family.Label})
		}
		response := managementProviderResponse{
			ID:                        summary.identifier,
			Label:                     summary.label,
			APIServiceLabel:           summary.apiServiceLabel,
			KeyAcquisitionURL:         summary.keyAcquisitionURL,
			Aliases:                   append([]string{}, summary.aliases...),
			Capabilities:              append([]string{}, summary.capabilities...),
			Resources:                 providerResourceKinds(summary.resources),
			Services:                  cloneProviderServices(summary.services),
			ModelFamilies:             modelFamilies,
			Configured:                configured && (settings.hostedGrantID != "" || settings.hasRequiredConnectionFields(definition)),
			Fields:                    make([]managementProviderFieldResponse, 0, len(definition.fieldOrder)),
			TextModel:                 summary.textDefaultModel,
			SystemPrompt:              constants.EmptyString,
			TextDefaultModel:          summary.textDefaultModel,
			TextModels:                textModels,
			SupportsDictation:         summary.supportsDictation,
			TranscriptionDefaultModel: summary.transcriptionDefaultModel,
			TranscriptionModels:       summary.transcriptionModels,
			SupportsSpeech:            summary.supportsSpeech,
			SpeechDefaultModel:        summary.speechDefaultModel,
			SpeechModels:              summary.speechModels,
			PrepaidOfferings:          append([]prepaidOffering{}, prepaid[providerIdentifier]...),
		}
		for _, fieldIdentifier := range definition.fieldOrder {
			field := definition.fields[fieldIdentifier]
			fieldResponse := managementProviderFieldResponse{
				ID: field.ID, Label: field.Label, Kind: field.Kind, Type: field.Type,
				Required: field.Required, Default: *field.Default, Secret: field.Secret,
				Validation: managementProviderFieldValidationResponse{
					MinimumLength:  field.Validation.MinimumLength,
					Pattern:        field.Validation.Pattern,
					AllowedSchemes: append([]string(nil), field.Validation.AllowedSchemes...),
				},
				Configured: configured && settings.fieldConfigured(fieldIdentifier),
			}
			value := *field.Default
			if configured {
				value = settings.connectionValue(fieldIdentifier)
			}
			if field.Secret {
				if fieldResponse.Configured {
					fieldResponse.MaskedValue = maskedAPIKey(value)
				}
			} else {
				fieldResponse.Value = &value
			}
			response.Fields = append(response.Fields, fieldResponse)
		}
		if configured {
			response.TextModel = settings.textModel
			response.SystemPrompt = settings.systemPrompt
		}
		responses = append(responses, response)
	}
	return responses
}

func (request managementDefaultsRequest) tenantDefaults() (TenantDefaults, error) {
	if request.ReasoningEffort == nil {
		return TenantDefaults{}, fmt.Errorf("%w: field=reasoning_effort", errManagementBadRequest)
	}
	return TenantDefaults{
		Provider:              request.Provider,
		Model:                 request.Model,
		TranscriptionProvider: request.TranscriptionProvider,
		TranscriptionModel:    request.TranscriptionModel,
		SpeechProvider:        request.SpeechProvider,
		SpeechModel:           request.SpeechModel,
		SystemPrompt:          request.SystemPrompt,
		ReasoningEffort:       *request.ReasoningEffort,
	}, nil
}

func managementReasoningEffortCapabilityResponseFor(capability *reasoningEffortCapability) *managementReasoningEffortCapabilityResponse {
	if capability == nil {
		return nil
	}
	return &managementReasoningEffortCapabilityResponse{
		Adapter: string(capability.adapter),
		Efforts: append([]string(nil), capability.efforts...),
	}
}

func managementMethodUnsafe(method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return false
	default:
		return true
	}
}

func managementRequestJSON(rawContentType string) bool {
	contentType := strings.TrimSpace(strings.ToLower(rawContentType))
	if contentType == constants.EmptyString {
		return false
	}
	mediaType, _, _ := strings.Cut(contentType, ";")
	return strings.TrimSpace(mediaType) == mimeApplicationJSON
}

func decodeManagementJSON(ginContext *gin.Context, target any) error {
	jsonDecoder := json.NewDecoder(ginContext.Request.Body)
	jsonDecoder.DisallowUnknownFields()
	if decodeError := jsonDecoder.Decode(target); decodeError != nil {
		return fmt.Errorf("%w: %v", errManagementBadRequest, decodeError)
	}
	if decodeError := jsonDecoder.Decode(new(any)); decodeError != io.EOF {
		return fmt.Errorf("%w: request body requires one JSON value", errManagementBadRequest)
	}
	return nil
}

func managementPrincipalFromContext(ginContext *gin.Context) managementPrincipal {
	return ginContext.MustGet(contextKeyManagementPrincipal).(managementPrincipal)
}

func managementDefaultsResponse(defaults managedRoutingDefaults) managementTenantDefaultsResponse {
	return managementTenantDefaultsResponse(defaults.value())
}

func managementUsageSummary(summary managedUsageSummary) managementUsageSummaryResponse {
	return managementUsageSummaryResponse{
		Interval:         string(summary.interval),
		BucketUnit:       string(summary.bucketUnit),
		RejectedRequests: summary.rejectedRequests,
		Totals:           managementUsageAggregate(summary.totals),
		Buckets:          managementUsageBuckets(summary.buckets),
		Providers:        managementUsageProviders(summary.providers),
		Models:           managementUsageModels(summary.models),
		StatusCodes:      managementUsageStatuses(summary.statusCodes),
	}
}

func managementUsageFailuresResponseFor(page managedUsageDetailPage) managementUsageFailuresResponse {
	failures := make([]managementUsageDetailResponse, 0, len(page.details))
	for _, detail := range page.details {
		failures = append(failures, managementUsageDetailResponseFor(detail))
	}
	return managementUsageFailuresResponse{
		Interval:   string(page.interval),
		Failures:   failures,
		NextCursor: page.nextCursor,
	}
}

func managementAccountUsageFailuresResponseFor(page managedUsageDetailPage) managementAccountUsageFailuresResponse {
	failures := make([]managementAccountUsageDetailResponse, 0, len(page.details))
	for _, detail := range page.details {
		failures = append(failures, managementAccountUsageDetailResponse{
			TenantID:                      detail.tenantIdentifier,
			TenantName:                    detail.tenantName,
			managementUsageDetailResponse: managementUsageDetailResponseFor(detail),
		})
	}
	return managementAccountUsageFailuresResponse{
		Interval:   string(page.interval),
		Failures:   failures,
		NextCursor: page.nextCursor,
	}
}

func managementUsageRejectionsResponseFor(page managedUsageDetailPage) managementUsageRejectionsResponse {
	rejections := make([]managementUsageDetailResponse, 0, len(page.details))
	for _, detail := range page.details {
		rejections = append(rejections, managementUsageDetailResponseFor(detail))
	}
	return managementUsageRejectionsResponse{Interval: string(page.interval), Rejections: rejections, NextCursor: page.nextCursor}
}

func managementAccountUsageRejectionsResponseFor(page managedUsageDetailPage) managementAccountUsageRejectionsResponse {
	rejections := make([]managementAccountUsageDetailResponse, 0, len(page.details))
	for _, detail := range page.details {
		rejections = append(rejections, managementAccountUsageDetailResponse{
			TenantID: detail.tenantIdentifier, TenantName: detail.tenantName,
			managementUsageDetailResponse: managementUsageDetailResponseFor(detail),
		})
	}
	return managementAccountUsageRejectionsResponse{Interval: string(page.interval), Rejections: rejections, NextCursor: page.nextCursor}
}

func managementUsageDetailResponseFor(detail managedUsageDetail) managementUsageDetailResponse {
	return managementUsageDetailResponse{
		OccurredAt:          detail.occurredAt.UTC().Format(time.RFC3339Nano),
		Endpoint:            detail.endpoint,
		Provider:            detail.providerIdentifier,
		Model:               detail.modelIdentifier,
		StatusCode:          detail.statusCode,
		OutcomeCode:         string(detail.outcomeCode),
		LatencyMilliseconds: detail.latencyMilliseconds,
	}
}

func managementAdminUsageSummary(summary managedAdminUsageSummary) managementAdminUsageSummaryResponse {
	return managementAdminUsageSummaryResponse{
		PeriodDays:       summary.periodDays,
		RejectedRequests: summary.rejectedRequests,
		Totals:           managementUsageAggregate(summary.totals),
		Daily:            managementUsageDaily(summary.daily),
		Providers:        managementUsageProviders(summary.providers),
		Models:           managementUsageModels(summary.models),
		StatusCodes:      managementUsageStatuses(summary.statusCodes),
	}
}

func managementUsageAggregate(aggregate managedUsageAggregate) managementUsageAggregateResponse {
	return managementUsageAggregateResponse{
		TokenCoverage:              managementTokenCoverageResponse{RequestTokens: aggregate.tokenCoverage.requestTokens, ResponseTokens: aggregate.tokenCoverage.responseTokens, TotalTokens: aggregate.tokenCoverage.totalTokens},
		Requests:                   aggregate.requests,
		SuccessfulRequests:         aggregate.successfulRequests,
		FailedRequests:             aggregate.failedRequests,
		TextRequests:               aggregate.textRequests,
		DictationRequests:          aggregate.dictationRequests,
		RequestTokens:              aggregate.requestTokens,
		ResponseTokens:             aggregate.responseTokens,
		TotalTokens:                aggregate.totalTokens,
		AverageLatencyMilliseconds: aggregate.averageLatencyMillis,
	}
}

func managementUsageDaily(daily []managedUsageDailyBucket) []managementUsageDailyResponse {
	responses := make([]managementUsageDailyResponse, 0, len(daily))
	for _, bucket := range daily {
		responses = append(responses, managementUsageDailyResponse{
			Date: bucket.date,
			Data: managementUsageAggregate(bucket.aggregate),
		})
	}
	return responses
}

func managementUsageBuckets(buckets []managedUsageBucket) []managementUsageBucketResponse {
	responses := make([]managementUsageBucketResponse, 0, len(buckets))
	for _, bucket := range buckets {
		responses = append(responses, managementUsageBucketResponse{
			Start: bucket.start.UTC().Format(time.RFC3339Nano),
			Data:  managementUsageAggregate(bucket.aggregate),
		})
	}
	return responses
}

func managementUsageProviders(providers []managedUsageProviderBucket) []managementUsageProviderResponse {
	responses := make([]managementUsageProviderResponse, 0, len(providers))
	for _, bucket := range providers {
		responses = append(responses, managementUsageProviderResponse{
			Provider: bucket.providerIdentifier,
			Data:     managementUsageAggregate(bucket.aggregate),
		})
	}
	return responses
}

func managementUsageModels(models []managedUsageModelBucket) []managementUsageModelResponse {
	responses := make([]managementUsageModelResponse, 0, len(models))
	for _, bucket := range models {
		responses = append(responses, managementUsageModelResponse{
			Provider: bucket.providerIdentifier,
			Model:    bucket.modelIdentifier,
			Data:     managementUsageAggregate(bucket.aggregate),
		})
	}
	return responses
}

func managementUsageStatuses(statusCodes []managedUsageStatusBucket) []managementUsageStatusResponse {
	responses := make([]managementUsageStatusResponse, 0, len(statusCodes))
	for _, bucket := range statusCodes {
		responses = append(responses, managementUsageStatusResponse{
			StatusCode: bucket.statusCode,
			Requests:   bucket.requests,
		})
	}
	return responses
}

func (service *managementService) adminUsersResponse(snapshots []managedAdminUserSnapshot) managementAdminUsersResponse {
	users := make([]managementAdminUserResponse, 0, len(snapshots))
	for _, snapshot := range snapshots {
		_, userIsAdmin := service.sessionValidator.adminEmails[strings.ToLower(strings.TrimSpace(snapshot.userEmail))]
		tenants := make([]managementAdminTenantResponse, 0, len(snapshot.tenants))
		for _, tenantSnapshot := range snapshot.tenants {
			tenants = append(tenants, managementAdminTenantResponse{
				ID:        tenantSnapshot.tenantID,
				Name:      tenantSnapshot.name,
				HasSecret: tenantSnapshot.hasSecret,
				CreatedAt: tenantSnapshot.createdAt.Format(time.RFC3339),
				UpdatedAt: tenantSnapshot.updatedAt.Format(time.RFC3339),
				Usage:     managementAdminUsageSummary(tenantSnapshot.usage),
			})
		}
		users = append(users, managementAdminUserResponse{
			User: managementUserResponse{
				ID:          snapshot.userID,
				Email:       snapshot.userEmail,
				DisplayName: snapshot.userDisplayName,
				AvatarURL:   snapshot.userAvatarURL,
				IsAdmin:     userIsAdmin,
			},
			TenantCount: len(tenants),
			Tenants:     tenants,
		})
	}
	return managementAdminUsersResponse{
		PeriodDays: managedUsageSummaryDays,
		Users:      users,
	}
}
