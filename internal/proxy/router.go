package proxy

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/tyemirov/llm-proxy/internal/constants"
	"github.com/tyemirov/llm-proxy/pkg/llmproxycontract"
	"go.uber.org/zap"
)

// chatRequestPayload is the JSON contract for POST / LLM requests.
// Client authentication stays outside this body in the Authorization bearer header; provider credentials are loaded from tenant-managed settings.
type chatRequestPayload struct {
	Prompt          string                      `json:"prompt"`
	Messages        *[]chatMessagePayload       `json:"messages"`
	Model           string                      `json:"model"`
	WebSearch       bool                        `json:"web_search"`
	SystemPrompt    string                      `json:"system_prompt"`
	MaxTokens       *int                        `json:"max_tokens"`
	ReasoningEffort requestReasoningEffortInput `json:"reasoning_effort"`
}

type chatV2RequestPayload struct {
	Tools             []functionDeclaration       `json:"tools,omitempty"`
	ToolChoice        *toolSelection              `json:"tool_choice,omitempty"`
	ParallelToolCalls *bool                       `json:"parallel_tool_calls,omitempty"`
	Prompt            json.RawMessage             `json:"prompt"`
	Messages          *[]chatV2MessagePayload     `json:"messages"`
	Model             string                      `json:"model"`
	WebSearch         bool                        `json:"web_search"`
	SystemPrompt      json.RawMessage             `json:"system_prompt"`
	MaxTokens         *int                        `json:"max_tokens"`
	ReasoningEffort   requestReasoningEffortInput `json:"reasoning_effort"`
	StructuredOutput  json.RawMessage             `json:"structured_output"`
	storeResponses    *bool
}

type requestReasoningEffortInput struct {
	value    *string
	supplied bool
}

func (input *requestReasoningEffortInput) UnmarshalJSON(rawInput []byte) error {
	var value *string
	if unmarshalError := json.Unmarshal(rawInput, &value); unmarshalError != nil {
		return unmarshalError
	}
	input.value = value
	input.supplied = true
	return nil
}

// chatRequestParameters is the normalized request shape shared by GET and POST handlers after edge validation.
type chatRequestParameters struct {
	tools                      *callerTools
	controls                   *textGenerationControls
	outputLimitPolicy          textOutputLimitPolicy
	messages                   chatMessages
	requestDisplay             string
	provider                   providerDefinition
	model                      textModelDefinition
	webSearchEnabled           bool
	maxTokens                  *int
	reasoningEffort            string
	storeResponses             *bool
	chatCompletionContinuation *chatCompletionContinuation
	structuredOutput           *structuredOutputSchema
	idempotencyKey             string
	structuredAsync            bool
	openAIForeground           bool
}

type dictationRequestParameters struct {
	provider    providerDefinition
	model       modelID
	fileName    string
	audioReader io.Reader
}

// Router owns HTTP routes and their background media workers.
type Router struct {
	*gin.Engine
	stop func() error
}

// Close stops workers, drains accepted usage, and closes the owned database.
func (router *Router) Close() error { return router.stop() }

// BuildRouter constructs the proxy router. The caller must close it after HTTP shutdown.
func BuildRouter(configuration Configuration, structuredLogger *zap.SugaredLogger) (*Router, error) {
	return buildRouter(configuration, structuredLogger, newManagedTenantStore)
}

type managedTenantStoreOpener func(ManagementConfiguration, *providerRegistry) (*managedTenantStore, error)

func buildRouter(configuration Configuration, structuredLogger *zap.SugaredLogger, openManagedTenantStore managedTenantStoreOpener) (*Router, error) {
	application, err := buildProxyApplication(configuration, structuredLogger, openManagedTenantStore)
	if err != nil {
		return nil, err
	}
	if application.hosted != nil {
		// The caller owns HTTP, so this router recovers retained work only once.
		recovery, cancel := context.WithTimeout(context.Background(), journalPersistenceTimeout)
		defer cancel()
		if err := application.reconcileFunds(recovery); err != nil {
			application.logger.Errorw(logEventReconciliationFailed, "pass", reconciliationPassFunds, "error", err)
		}
	}
	application.startBackground()
	return &Router{Engine: application.router, stop: application.close}, nil
}

func buildProxyApplication(configuration Configuration, structuredLogger *zap.SugaredLogger, openManagedTenantStore managedTenantStoreOpener) (_ *proxyApplication, buildError error) {
	configuration, validationError := ensureValidatedConfiguration(configuration)
	if validationError != nil {
		return nil, validationError
	}
	messagesSchema, err := anthropicRequestSchema()
	if err != nil {
		return nil, fmt.Errorf("load Anthropic Messages contract: %w", err)
	}
	if structuredLogger == nil {
		structuredLogger = zap.NewNop().Sugar()
	}
	admissionClient := newAdmissionHTTPDoer(dispatchGateHTTPDoer{next: configuration.UpstreamHTTPClient}, configuration.upstreamCapacity, configuration.upstreamRateLimits, structuredLogger, configuration.UpstreamAdmissionClock)
	upstreamHTTPClient := &qualificationBudgetHTTPDoer{next: admissionClient}

	providers := newProviderRegistry(configuration)
	capabilityCatalog := newPublicCapabilityCatalog(configuration)

	if strings.ToLower(configuration.LogLevel) == LogLevelDebug {
		gin.SetMode(gin.DebugMode)
	} else {
		gin.SetMode(gin.ReleaseMode)
	}

	router := gin.New()
	router.Use(requestIdentifierHandler())
	if normalizedLogLevel := strings.ToLower(configuration.LogLevel); normalizedLogLevel == LogLevelInfo || normalizedLogLevel == LogLevelDebug {
		router.Use(requestResponseLogger(structuredLogger))
	}

	openAIClient := NewOpenAIClient(upstreamHTTPClient, configuration.Endpoints)
	chatClient := newOpenAICompatibleChatClient(upstreamHTTPClient)
	geminiClient := newGeminiInteractionsClient(upstreamHTTPClient)
	anthropicClient := newAnthropicMessagesClient(upstreamHTTPClient)
	upstreamProviders := newProviderRouter(openAIClient, chatClient, geminiClient, anthropicClient)
	keyVerifier := newOperationalProviderKeyVerifier(upstreamHTTPClient, configuration.Endpoints, time.Duration(configuration.RequestTimeoutSeconds)*time.Second, structuredLogger)
	managedTenants, storeError := openManagedTenantStore(configuration.Management, providers)
	if storeError != nil {
		return nil, storeError
	}
	managedTenants.prepaid = newPrepaidOfferings(configuration.hosted)
	managedTenants.higgs = configuration.higgs
	application := &proxyApplication{router: router, database: managedTenants.database, address: fmt.Sprintf(":%d", configuration.Port), now: time.Now, logger: structuredLogger, closeStore: managedTenants.close}
	budgetDatabase, _ := managedTenants.database.(*gormManagedTenantDatabase)
	budget, budgetError := newQualificationBudget(configuration.QualificationBudget, budgetDatabase, configuration.ModelCatalog)
	if budgetError != nil {
		return nil, errors.Join(budgetError, application.close())
	}
	if budget != nil {
		qualified, err := newQualificationSafeHTTPDoer(admissionClient)
		if err != nil {
			_ = budget.close()
			return nil, errors.Join(err, application.close())
		}
		upstreamHTTPClient.budget, upstreamHTTPClient.qualified = budget, qualified
		application.closeStore = func() error {
			return errors.Join(budget.close(), managedTenants.close())
		}
	}
	defer func() {
		if buildError != nil {
			buildError = errors.Join(buildError, application.close())
		}
	}()
	if err := validateSavedUpstreamCapacityOrigins(context.Background(), managedTenants, providers, configuration.upstreamCapacity); err != nil {
		return nil, err
	}
	tenantAuthenticator := newTenantAuthenticator(managedTenants)
	assetStore := newTenantAssetStore(configuration.AssetStorePath, configuration.MaxAssetBytes, configuration.AssetRetentionSeconds)
	mediaOperations, mediaOperationError := newMediaOperationService(configuration, managedTenants, assetStore, providers, upstreamHTTPClient, structuredLogger)
	application.media = mediaOperations
	if mediaOperationError != nil {
		return nil, mediaOperationError
	}
	journalDatabase, _ := managedTenants.database.(*gormManagedTenantDatabase)
	structuredRequests, structuredStoreError := newStructuredRequestStore(configuration.AssetStorePath, configuration.AssetRetentionSeconds, journalDatabase)
	if structuredStoreError != nil {
		return nil, structuredStoreError
	}
	structuredRequests.workers = newStructuredRequestWorkers()
	application.responses = structuredRequests
	if configuration.hosted != nil {
		if journalDatabase == nil {
			return nil, fmt.Errorf("configure hosted execution: managed financial database is required")
		}
		upstreamProviders.hostedText = newHostedTextRequests(hostedTextRequestDependencies{
			database: journalDatabase, responses: structuredRequests, cipher: managedTenants.providerKeyCipher,
			catalogRevision: configuration.ModelCatalog.Revision, authorize: configuration.hosted.authorizeCompletion, now: time.Now, entropy: rand.Reader,
		})
		application.hosted = upstreamProviders.hostedText
	}

	router.Use(gin.Recovery())
	router.GET(healthPath, healthHandler(managedTenants, structuredLogger))
	registerPublicCapabilityRoutes(router, capabilityCatalog)
	rootProxyHandler := tenantAuthenticatedHandler(
		tenantAuthenticator,
		structuredLogger,
		managedRequestTimeoutHandler(configuration.requestTimeoutPolicy, structuredLogger, managedTenants, usageEndpointText, chatHandler(upstreamProviders, providers, managedTenants, structuredLogger)),
	)
	managementService := newManagementService(configuration.Management, configuration.managementSessionValidator, managedTenants, providers, keyVerifier, structuredLogger)
	payments, err := newPaddlePaymentRuntime(configuration.payments, journalDatabase)
	if err != nil {
		return nil, err
	}
	if payments != nil {
		managementService.funding = payments.catalog
		managementService.paymentPortal = payments.client
		if payments.checkout != nil {
			managementService.paymentClientToken = configuration.payments.clientToken
		}
		registerPaddlePaymentRoutes(router, payments.inbox)
	}
	managementService.registerRoutes(router)
	authorizeMCP, err := registerMCPRoutes(router, configuration, managementService, upstreamProviders, assetStore, mediaOperations, structuredLogger)
	if err != nil {
		return nil, err
	}
	if configuration.mcpIngress != nil {
		application.mcpIngress = newMCPIngressHandler(*configuration.mcpIngress, router, authorizeMCP, configuration.Management.PublicOrigin, application.now, structuredLogger)
	}
	registerApplicationFinancialRoutes(router, tenantAuthenticator, structuredLogger, journalDatabase)
	registerApplicationQuoteRoutes(router, tenantAuthenticator, configuration.requestTimeoutPolicy, &applicationQuoteRuntime{database: journalDatabase, text: upstreamProviders.hostedText, providers: providers, coordinator: upstreamProviders, media: mediaOperations, assets: assetStore, store: managedTenants, logger: structuredLogger, now: time.Now, maxBytes: maximumV2RequestBytes(configuration.MaxPromptBytes, configuration.ModelCatalog), memory: configuration.requestMemoryGuard})
	router.GET(llmproxycontract.TenantIdentityPath, tenantAuthenticatedHandler(tenantAuthenticator, structuredLogger, tenantIdentityHandler()))
	router.GET(llmproxycontract.StructuredRequestPath, tenantAuthenticatedHandler(tenantAuthenticator, structuredLogger, structuredRequestStatusHandler(structuredRequests)))
	router.POST(llmproxycontract.AssetPath, mediaTenantAuthenticatedHandler(tenantAuthenticator, structuredLogger, requestTimeoutHandler(configuration.requestTimeoutPolicy, structuredLogger, tenantAssetUploadHandler(assetStore))))
	router.GET(llmproxycontract.AssetPath+"/:asset_id", mediaTenantAuthenticatedHandler(tenantAuthenticator, structuredLogger, tenantAssetMetadataHandler(assetStore)))
	router.GET(llmproxycontract.AssetPath+"/:asset_id/content", mediaTenantAuthenticatedHandler(tenantAuthenticator, structuredLogger, tenantAssetContentHandler(assetStore)))
	router.DELETE(llmproxycontract.AssetPath+"/:asset_id", mediaTenantAuthenticatedHandler(tenantAuthenticator, structuredLogger, tenantAssetDeleteHandler(assetStore)))
	if mediaOperations != nil {
		registerMediaOperationRoutes(router, tenantAuthenticator, structuredLogger, mediaOperations)
		for _, method := range []string{http.MethodGet, http.MethodHead} {
			router.Handle(method, llmproxycontract.ProviderDiagnosticsPath+"/:provider", func(ctx *gin.Context) { ctx.Header("Cache-Control", "no-store") }, mediaTenantAuthenticatedHandler(tenantAuthenticator, structuredLogger, requestTimeoutHandler(configuration.requestTimeoutPolicy, structuredLogger, mediaOperations.diagnosticsHandler())))
		}
	}
	adapters := []ClientProtocolAdapter{{
		Name: "native",
		Routes: []ClientProtocolRoute{
			{http.MethodGet, rootPath, rootProxyHandler},
			{http.MethodPost, rootPath, tenantAuthenticatedHandler(tenantAuthenticator, structuredLogger,
				managedRequestTimeoutHandler(configuration.requestTimeoutPolicy, structuredLogger, managedTenants, usageEndpointText,
					chatJSONHandler(upstreamProviders, providers, configuration.MaxPromptBytes, managedTenants, structuredLogger)))},
			{http.MethodPost, v2Path, tenantAuthenticatedHandler(tenantAuthenticator, structuredLogger,
				managedRequestTimeoutHandler(configuration.requestTimeoutPolicy, structuredLogger, managedTenants, usageEndpointV2,
					configuration.requestMemoryGuard.guarded(maximumV2RequestBytes(configuration.MaxPromptBytes, configuration.ModelCatalog), managedRequestMemoryRejection(managedTenants, structuredLogger, usageEndpointV2),
						chatV2JSONHandler(upstreamProviders, providers, maximumV2RequestBytes(configuration.MaxPromptBytes, configuration.ModelCatalog), assetStore, structuredRequests, managedTenants, structuredLogger))))},
			{http.MethodPost, dictatePath, tenantAuthenticatedHandler(tenantAuthenticator, structuredLogger,
				managedRequestTimeoutHandler(configuration.requestTimeoutPolicy, structuredLogger, managedTenants, usageEndpointDictation,
					dictateHandler(upstreamProviders, providers, configuration.MaxInputAudioBytes, managedTenants, structuredLogger)))},
		},
	}}
	adapters = append(adapters, openAIClientAdapters(configuration, tenantAuthenticator, providers, upstreamProviders, managedTenants, structuredLogger)...)
	adapters = append(adapters, anthropicClientAdapter(configuration, messagesSchema, tenantAuthenticator, providers, upstreamProviders, managedTenants, structuredLogger))
	systemOneAdapter, systemOneError := systemOneClientAdapter(configuration, tenantAuthenticator, providers, upstreamHTTPClient, managedTenants, structuredLogger)
	if systemOneError != nil {
		return nil, systemOneError
	}
	adapters = append(adapters, systemOneAdapter)
	registerClientMethodErrors(router)
	// Built-in adapters declare fixed, disjoint routes. The public registry
	// validates external route declarations before using this same core.
	registerClientProtocolRoutes(router, adapters)
	application.payments = payments
	return application, nil
}

// chatHandler returns a handler that forwards query-string requests to upstream providers.
func chatHandler(upstreamProviders *providerRouter, providers *providerRegistry, managedTenants *managedTenantStore, structuredLogger *zap.SugaredLogger) gin.HandlerFunc {
	return func(ginContext *gin.Context) {
		requestStart := time.Now()
		requestTenant := authenticatedTenantFromContext(ginContext)
		textDefaults := textRequestDefaultsForProvider(ginContext.Query(queryParameterProvider), requestTenant, providers)
		if rejectClientProviderCredentialsFromQuery(ginContext) {
			recordManagedUsageValidationFailure(managedTenants, structuredLogger, ginContext, requestTenant, usageEndpointText, requestStart)
			return
		}
		validator := newModelValidator(providers.forTenant(requestTenant))
		chatRequest, ok := chatRequestFromQuery(ginContext, textDefaults, validator, structuredLogger)
		if !ok {
			recordManagedUsageValidationFailure(managedTenants, structuredLogger, ginContext, requestTenant, usageEndpointText, requestStart)
			return
		}
		submitChatRequest(ginContext, upstreamProviders, chatRequest, requestTenant, usageEndpointText, managedTenants, structuredLogger, nativeChatEncoders)
	}
}

// chatJSONHandler accepts large prompt bodies while preserving the same model validation and response formatting used by GET /.
func chatJSONHandler(upstreamProviders *providerRouter, providers *providerRegistry, maxPromptBytes int64, managedTenants *managedTenantStore, structuredLogger *zap.SugaredLogger) gin.HandlerFunc {
	return func(ginContext *gin.Context) {
		requestStart := time.Now()
		requestTenant := authenticatedTenantFromContext(ginContext)
		textDefaults := textRequestDefaultsForProvider(ginContext.Query(queryParameterProvider), requestTenant, providers)
		if rejectClientProviderCredentialsFromQuery(ginContext) {
			recordManagedUsageValidationFailure(managedTenants, structuredLogger, ginContext, requestTenant, usageEndpointText, requestStart)
			return
		}
		ginContext.Request.Body = http.MaxBytesReader(ginContext.Writer, ginContext.Request.Body, maxPromptBytes)
		bodyBytes, readBodyOK := readJSONProxyBody(ginContext)
		if !readBodyOK {
			recordManagedUsageValidationFailure(managedTenants, structuredLogger, ginContext, requestTenant, usageEndpointText, requestStart)
			return
		}
		if rejectClientProviderCredentialsFromJSONBody(ginContext, bodyBytes) {
			recordManagedUsageValidationFailure(managedTenants, structuredLogger, ginContext, requestTenant, usageEndpointText, requestStart)
			return
		}
		var payload chatRequestPayload
		jsonDecoder := json.NewDecoder(bytes.NewReader(bodyBytes))
		jsonDecoder.DisallowUnknownFields()
		if decodeError := jsonDecoder.Decode(&payload); decodeError != nil {
			ginContext.String(http.StatusBadRequest, errorInvalidJSONRequest)
			recordManagedUsageValidationFailure(managedTenants, structuredLogger, ginContext, requestTenant, usageEndpointText, requestStart)
			return
		}

		validator := newModelValidator(providers.forTenant(requestTenant))
		chatRequest, ok := chatRequestFromPayload(ginContext, payload, textDefaults, validator)
		if !ok {
			recordManagedUsageValidationFailure(managedTenants, structuredLogger, ginContext, requestTenant, usageEndpointText, requestStart)
			return
		}
		submitChatRequest(ginContext, upstreamProviders, chatRequest, requestTenant, usageEndpointText, managedTenants, structuredLogger, nativeChatEncoders)
	}
}

func chatV2JSONHandler(upstreamProviders *providerRouter, providers *providerRegistry, maxRequestBytes int64, assetStore *tenantAssetStore, structuredRequests *structuredRequestStore, managedTenants *managedTenantStore, structuredLogger *zap.SugaredLogger) gin.HandlerFunc {
	return func(ginContext *gin.Context) {
		requestStart := time.Now()
		requestTenant := authenticatedTenantFromContext(ginContext)
		textDefaults := textRequestDefaultsForProvider(ginContext.Query(queryParameterProvider), requestTenant, providers)
		if rejectClientProviderCredentialsFromQuery(ginContext) {
			recordManagedUsageValidationFailure(managedTenants, structuredLogger, ginContext, requestTenant, usageEndpointV2, requestStart)
			return
		}
		ginContext.Request.Body = http.MaxBytesReader(ginContext.Writer, ginContext.Request.Body, maxRequestBytes)
		bodyBytes, readBodyOK := readJSONProxyBody(ginContext)
		if !readBodyOK {
			recordManagedUsageValidationFailure(managedTenants, structuredLogger, ginContext, requestTenant, usageEndpointV2, requestStart)
			return
		}
		if rejectClientProviderCredentialsFromJSONBody(ginContext, bodyBytes) {
			recordManagedUsageValidationFailure(managedTenants, structuredLogger, ginContext, requestTenant, usageEndpointV2, requestStart)
			return
		}
		var payload chatV2RequestPayload
		jsonDecoder := json.NewDecoder(bytes.NewReader(bodyBytes))
		jsonDecoder.DisallowUnknownFields()
		if decodeError := jsonDecoder.Decode(&payload); decodeError != nil {
			ginContext.String(http.StatusBadRequest, errorInvalidJSONRequest)
			recordManagedUsageValidationFailure(managedTenants, structuredLogger, ginContext, requestTenant, usageEndpointV2, requestStart)
			return
		}

		validator := newModelValidator(providers.forTenant(requestTenant))
		chatRequest, ok := chatRequestFromV2Payload(ginContext, payload, textDefaults, validator, requestTenant, assetStore)
		if !ok {
			recordManagedUsageValidationFailure(managedTenants, structuredLogger, ginContext, requestTenant, usageEndpointV2, requestStart)
			return
		}
		transferred := false
		defer func() {
			if !transferred {
				chatRequest.messages.closeMedia()
			}
		}()
		chatRequest.structuredAsync = ginContext.GetHeader(llmproxycontract.HeaderPrefer) == llmproxycontract.PreferenceRespondAsync
		modes := ginContext.Request.Header.Values(llmproxycontract.HeaderExecutionMode)
		nativeStructured := chatRequest.structuredOutput != nil && chatRequest.provider.hostedGrantID == ""
		invalidAdmission := chatRequest.structuredAsync && (!nativeStructured || ginContext.GetHeader(llmproxycontract.HeaderRequestTimeoutSeconds) != "")
		invalidMode := len(modes) != 0 && (len(modes) != 1 || !llmproxycontract.ExecutionMode(modes[0]).Valid() ||
			!nativeStructured || chatRequest.model.wireContract != textWireContractOpenAIResponses)
		if invalidAdmission || invalidMode {
			writeStructuredRequestError(ginContext, http.StatusBadRequest, llmproxycontract.ErrorCodeStructuredRequestInvalid, "", "", "")
			recordManagedUsageValidationFailure(managedTenants, structuredLogger, ginContext, requestTenant, usageEndpointV2, requestStart)
			return
		}
		if !nativeStructured {
			submitChatRequest(ginContext, upstreamProviders, chatRequest, requestTenant, usageEndpointV2, managedTenants, structuredLogger, nativeChatEncoders)
			return
		}
		chatRequest.openAIForeground = len(modes) == 1 && llmproxycontract.ExecutionMode(modes[0]) == llmproxycontract.ExecutionModeForeground
		transferred = submitStructuredChatRequest(ginContext, upstreamProviders, chatRequest, requestTenant, bodyBytes, structuredRequests, managedTenants, structuredLogger, requestStart)
	}
}

type textRequestDefaults struct {
	provider        string
	model           string
	systemPrompt    string
	reasoningEffort string
}

func textRequestDefaultsForProvider(rawProvider string, requestTenant tenant, providers *providerRegistry) textRequestDefaults {
	providerExplicit := strings.TrimSpace(rawProvider) != constants.EmptyString
	defaults := textRequestDefaults{
		provider:        requestTenant.defaults.provider,
		model:           requestTenant.defaults.model,
		systemPrompt:    requestTenant.defaults.systemPrompt,
		reasoningEffort: requestTenant.defaults.reasoningEffort,
	}
	if providerExplicit {
		defaults.model = constants.EmptyString
	}
	if !providerExplicit {
		return defaults
	}
	providerCandidate := strings.TrimSpace(rawProvider)
	providerDefinition, catalogDefaultModel, resolutionError := providers.resolveTextModel(
		providerCandidate,
		constants.EmptyString,
		constants.EmptyString,
		constants.EmptyString,
		false,
	)
	if resolutionError != nil {
		return defaults
	}
	defaults.model = catalogDefaultModel.string()
	settings, hasSettings := requestTenant.providerSettings[providerDefinition.identifier]
	if !hasSettings {
		return defaults
	}
	defaults.model = settings.textModel
	defaults.systemPrompt = settings.systemPrompt
	return defaults
}

func chatRequestFromQuery(ginContext *gin.Context, defaults textRequestDefaults, validator *modelValidator, structuredLogger *zap.SugaredLogger) (chatRequestParameters, bool) {
	userPrompt := ginContext.Query(queryParameterPrompt)
	systemPrompt := ginContext.Query(queryParameterSystemPrompt)
	systemPromptVisibleInResponse := systemPrompt != constants.EmptyString
	if systemPrompt == constants.EmptyString {
		systemPrompt = defaults.systemPrompt
	}
	messages, messageError := newPromptChatMessages(userPrompt, systemPrompt, systemPromptVisibleInResponse)
	if messageError != nil {
		ginContext.String(http.StatusBadRequest, errorMissingPrompt)
		return chatRequestParameters{}, false
	}

	webSearchEnabled := false
	webSearchQuery, hasWebSearchQuery := ginContext.GetQuery(queryParameterWebSearch)
	if hasWebSearchQuery {
		var webSearchParseError error
		webSearchEnabled, webSearchParseError = parseWebSearchParameter(webSearchQuery)
		if webSearchParseError != nil {
			structuredLogger.Warnw(logEventParseWebSearchParameterFailed)
			ginContext.String(http.StatusBadRequest, errorInvalidWebSearch)
			return chatRequestParameters{}, false
		}
	}
	maxTokens, maxTokensError := parseMaxTokensParameter(ginContext.Query(queryParameterMaxTokens))
	if maxTokensError != nil {
		ginContext.String(http.StatusBadRequest, errorInvalidMaxTokens)
		return chatRequestParameters{}, false
	}
	requestReasoningEffort := requestReasoningEffortFromQuery(ginContext)

	providerDefinition, modelIdentifier, verificationError := validator.ResolveText(
		ginContext.Query(queryParameterProvider),
		ginContext.Query(queryParameterModel),
		defaults.provider,
		defaults.model,
		webSearchEnabled,
	)
	if verificationError != nil {
		bindRejectedTextRequestRoute(ginContext, providerDefinition, modelIdentifier, verificationError)
		ginContext.String(statusCodeForError(verificationError), responseMessageForError(verificationError))
		return chatRequestParameters{}, false
	}
	bindRequestTelemetryRoute(ginContext, providerDefinition, modelIdentifier.identifier)
	if maxTokensError := validateTextMaxTokens(providerDefinition, modelIdentifier, maxTokens); maxTokensError != nil {
		ginContext.String(http.StatusBadRequest, errorInvalidMaxTokens)
		return chatRequestParameters{}, false
	}
	reasoningEffort, reasoningEffortError := requestReasoningEffortForResolvedTextRoute(providerDefinition, modelIdentifier, defaults.reasoningEffort, requestReasoningEffort)
	if reasoningEffortError != nil {
		ginContext.String(http.StatusBadRequest, errorInvalidReasoningEffort)
		return chatRequestParameters{}, false
	}
	return chatRequestParameters{
		messages:         messages,
		requestDisplay:   userPrompt,
		provider:         providerDefinition,
		model:            modelIdentifier,
		webSearchEnabled: webSearchEnabled,
		maxTokens:        maxTokens,
		reasoningEffort:  reasoningEffort,
	}, true
}

func chatRequestFromPayload(ginContext *gin.Context, payload chatRequestPayload, defaults textRequestDefaults, validator *modelValidator) (chatRequestParameters, bool) {
	hasPrompt := payload.Prompt != constants.EmptyString
	hasMessages := payload.Messages != nil
	if hasPrompt && hasMessages {
		ginContext.String(http.StatusBadRequest, errorConflictingPromptMessages)
		return chatRequestParameters{}, false
	}
	if !hasPrompt && !hasMessages {
		ginContext.String(http.StatusBadRequest, errorMissingPrompt)
		return chatRequestParameters{}, false
	}

	modelIdentifier, modelParameterError := resolveJSONModelParameter(ginContext.Query(queryParameterModel), payload.Model)
	if modelParameterError != nil {
		ginContext.String(statusCodeForError(modelParameterError), responseMessageForError(modelParameterError))
		return chatRequestParameters{}, false
	}
	if payload.MaxTokens != nil && *payload.MaxTokens <= 0 {
		ginContext.String(http.StatusBadRequest, errorInvalidMaxTokens)
		return chatRequestParameters{}, false
	}

	providerDefinition, resolvedModel, verificationError := validator.ResolveText(
		ginContext.Query(queryParameterProvider),
		modelIdentifier,
		defaults.provider,
		defaults.model,
		payload.WebSearch,
	)
	if verificationError != nil {
		bindRejectedTextRequestRoute(ginContext, providerDefinition, resolvedModel, verificationError)
		ginContext.String(statusCodeForError(verificationError), responseMessageForError(verificationError))
		return chatRequestParameters{}, false
	}
	bindRequestTelemetryRoute(ginContext, providerDefinition, resolvedModel.identifier)
	if maxTokensError := validateTextMaxTokens(providerDefinition, resolvedModel, payload.MaxTokens); maxTokensError != nil {
		ginContext.String(http.StatusBadRequest, errorInvalidMaxTokens)
		return chatRequestParameters{}, false
	}
	reasoningEffort, reasoningEffortError := requestReasoningEffortForResolvedTextRoute(providerDefinition, resolvedModel, defaults.reasoningEffort, payload.ReasoningEffort)
	if reasoningEffortError != nil {
		ginContext.String(http.StatusBadRequest, errorInvalidReasoningEffort)
		return chatRequestParameters{}, false
	}
	var messages chatMessages
	var messageError error
	var requestDisplay string
	if hasPrompt {
		systemPrompt := payload.SystemPrompt
		systemPromptVisibleInResponse := systemPrompt != constants.EmptyString
		if systemPrompt == constants.EmptyString {
			systemPrompt = defaults.systemPrompt
		}
		messages, messageError = newPromptChatMessages(payload.Prompt, systemPrompt, systemPromptVisibleInResponse)
		requestDisplay = payload.Prompt
	} else {
		messages, messageError = newPayloadChatMessages(*payload.Messages, defaults.systemPrompt, payload.SystemPrompt)
		requestDisplay = messages.requestDisplayText()
	}
	if messageError != nil {
		ginContext.String(statusCodeForError(messageError), responseMessageForError(messageError))
		return chatRequestParameters{}, false
	}
	if routeMessageError := validateMessagesForResolvedTextRoute(resolvedModel, messages); routeMessageError != nil {
		ginContext.String(statusCodeForError(routeMessageError), responseMessageForError(routeMessageError))
		return chatRequestParameters{}, false
	}

	return chatRequestParameters{
		messages:         messages,
		requestDisplay:   requestDisplay,
		provider:         providerDefinition,
		model:            resolvedModel,
		webSearchEnabled: payload.WebSearch,
		maxTokens:        payload.MaxTokens,
		reasoningEffort:  reasoningEffort,
	}, true
}

func chatRequestFromV2Payload(ginContext *gin.Context, payload chatV2RequestPayload, defaults textRequestDefaults, validator *modelValidator, requestTenant tenant, assetStore *tenantAssetStore) (chatRequestParameters, bool) {
	storeResponses, err := parseResponseStorage(ginContext.QueryArray(keyStore))
	if err != nil {
		ginContext.String(http.StatusBadRequest, err.Error())
		return chatRequestParameters{}, false
	}
	payload.storeResponses = storeResponses
	request, err := prepareV2TextRequest(ginContext.Request.Context(), payload, ginContext.Query(queryParameterProvider), ginContext.Query(queryParameterModel), ginContext.Request.Header.Values(llmproxycontract.HeaderIdempotencyKey), requestTimeoutStateFromContext(ginContext).budget, defaults, validator, requestTenant, assetStore)
	if err == nil {
		return request, true
	}
	if requestContextEnded(ginContext) {
		return chatRequestParameters{}, false
	}
	if errors.Is(err, ErrProviderNotConfigured) {
		markManagedUsageOutcome(ginContext, managedUsageOutcomeProviderNotConfigured)
	}
	if isTenantAssetError(err) {
		if errors.Is(err, errAssetStore) {
			markManagedUsageOutcome(ginContext, managedUsageOutcomeProxyError)
		}
		writeTenantAssetError(ginContext, err)
	} else {
		status, message := textValidationResponse(err)
		ginContext.String(status, message)
	}
	return chatRequestParameters{}, false
}

func structuredRequestKeyValues(values []string, structuredOutput *structuredOutputSchema) (string, error) {
	if structuredOutput == nil {
		if len(values) == 0 {
			return "", nil
		}
		return "", errStructuredOutputInvalid
	}
	if len(values) != 1 || !validIdempotencyKey(values[0]) {
		return "", errStructuredOutputInvalid
	}
	return values[0], nil
}

func reasoningEffortForResolvedTextRoute(model textModelDefinition, rawEffort string) string {
	if rawEffort == constants.EmptyString || !model.reasoningEffort.supports(rawEffort) {
		return constants.EmptyString
	}
	return rawEffort
}

func requestReasoningEffortFromQuery(ginContext *gin.Context) requestReasoningEffortInput {
	value, supplied := ginContext.GetQuery(queryParameterReasoningEffort)
	if !supplied {
		return requestReasoningEffortInput{}
	}
	return requestReasoningEffortInput{value: &value, supplied: true}
}

func requestReasoningEffortForResolvedTextRoute(provider providerDefinition, model textModelDefinition, defaultEffort string, requestedEffort requestReasoningEffortInput) (string, error) {
	if !requestedEffort.supplied {
		return reasoningEffortForResolvedTextRoute(model, defaultEffort), nil
	}
	if requestedEffort.value == nil || *requestedEffort.value == constants.EmptyString {
		return constants.EmptyString, unsupportedReasoningEffortError(provider, model, constants.EmptyString)
	}
	if validationError := validateReasoningEffortForResolvedTextRoute(provider, model, *requestedEffort.value); validationError != nil {
		return constants.EmptyString, validationError
	}
	return *requestedEffort.value, nil
}

func submitChatRequest(ginContext *gin.Context, upstreamProviders *providerRouter, chatRequest chatRequestParameters, requestTenant tenant, usageEndpoint string, managedTenants *managedTenantStore, structuredLogger *zap.SugaredLogger, encoders chatResponseEncoders) {
	requestStart := time.Now()
	if chatRequest.provider.hostedGrantID != "" {
		ginContext.Header(headerCacheControl, cacheControlNoStore)
		key, err := hostedTextKeyValues(ginContext.Request.Header.Values(llmproxycontract.HeaderIdempotencyKey))
		if err != nil {
			writeStructuredRequestError(ginContext, http.StatusBadRequest, llmproxycontract.ErrorCodeInvalidIdempotencyKey, "", "", "")
			recordManagedUsageValidationFailure(managedTenants, structuredLogger, ginContext, requestTenant, usageEndpoint, requestStart)
			return
		}
		identity := hostedTextIdentity{tenant: requestTenant, key: key, executionID: requestIDFromContext(ginContext)}
		ginContext.Request = ginContext.Request.WithContext(context.WithValue(ginContext.Request.Context(), hostedTextIdentityContextKey{}, identity))
	}
	generation, requestError := executeText(ginContext.Request.Context(), upstreamProviders, chatRequest, structuredLogger)
	var replay *hostedRequestReplay
	if errors.As(requestError, &replay) {
		encoders.replay(ginContext, replay.record, time.Now().UTC())
		return
	}
	if requestError != nil {
		if requestContextEnded(ginContext) {
			recordManagedUsage(managedTenants, structuredLogger, ginContext, requestTenant, usageEndpoint, ginContext.Writer.Status(), generation.usage, requestStart)
			return
		}
		statusCode, usageOutcome := textExecutionOutcome(ginContext.Request.Context(), requestError)
		markRequestOutcome(ginContext, requestFailureOutcome(requestError), usageOutcome)
		formattingStartedAt := time.Now()
		writeProviderRequestErrorResponse(ginContext, chatRequest.provider.identifier.string(), requestError, structuredLogger)
		addRequestTelemetryPhase(ginContext.Request.Context(), requestTelemetryPhaseResponseFormatting, formattingStartedAt)
		recordManagedUsage(managedTenants, structuredLogger, ginContext, requestTenant, usageEndpoint, statusCode, generation.usage, requestStart)
		return
	}
	if requestContextEnded(ginContext) {
		recordManagedUsage(managedTenants, structuredLogger, ginContext, requestTenant, usageEndpoint, ginContext.Writer.Status(), generation.usage, requestStart)
		return
	}
	completeChatRequest(ginContext, chatRequest, generation, requestTenant, usageEndpoint, managedTenants, structuredLogger, requestStart, encoders.completion)
}

func completeChatRequest(ginContext *gin.Context, chatRequest chatRequestParameters, generation completionResult, requestTenant tenant, usageEndpoint string, managedTenants *managedTenantStore, structuredLogger *zap.SugaredLogger, requestStart time.Time, encoder completionEncoder) {
	formattingStartedAt := time.Now()
	addRequestTelemetryPhase(ginContext.Request.Context(), requestTelemetryPhaseResponseFormatting, formattingStartedAt)
	if requestContextEnded(ginContext) {
		recordManagedUsage(managedTenants, structuredLogger, ginContext, requestTenant, usageEndpoint, ginContext.Writer.Status(), generation.usage, requestStart)
		return
	}
	markRequestOutcome(ginContext, requestOutcomeSuccess, managedUsageOutcomeSuccess)
	formattingStartedAt = time.Now()
	writeTokenUsageHeaders(ginContext.Writer.Header(), generation.usage)
	if usageEndpoint == usageEndpointV2 {
		writeNativeCompletionHeaders(ginContext.Writer.Header(), chatRequest.provider.identifier.string(), chatRequest.model.string(), requestIDFromContext(ginContext))
	}
	if generation.receipt != nil {
		ginContext.Header(llmproxycontract.HeaderStructuredRequestState, structuredRequestStateSucceeded)
	}
	encoder(ginContext, chatRequest, generation)
	addRequestTelemetryPhase(ginContext.Request.Context(), requestTelemetryPhaseResponseFormatting, formattingStartedAt)
	recordManagedUsage(managedTenants, structuredLogger, ginContext, requestTenant, usageEndpoint, http.StatusOK, generation.usage, requestStart)
}

func dictateHandler(upstreamProviders *providerRouter, providers *providerRegistry, maxInputAudioBytes int64, managedTenants *managedTenantStore, structuredLogger *zap.SugaredLogger) gin.HandlerFunc {
	return func(ginContext *gin.Context) {
		requestStart := time.Now()
		requestTenant := authenticatedTenantFromContext(ginContext)
		if rejectClientProviderCredentialsFromQuery(ginContext) {
			recordManagedUsageValidationFailure(managedTenants, structuredLogger, ginContext, requestTenant, usageEndpointDictation, requestStart)
			return
		}
		ginContext.Request.Body = http.MaxBytesReader(ginContext.Writer, ginContext.Request.Body, maxInputAudioBytes+dictationMultipartOverheadBytes)
		if parseError := ginContext.Request.ParseMultipartForm(maxInputAudioBytes); parseError != nil {
			if requestContextEnded(ginContext) {
				recordManagedUsageValidationFailure(managedTenants, structuredLogger, ginContext, requestTenant, usageEndpointDictation, requestStart)
				return
			}
			statusCode := http.StatusBadRequest
			responseMessage := errorInvalidAudioForm
			var maxBytesError *http.MaxBytesError
			if errors.As(parseError, &maxBytesError) {
				statusCode = http.StatusRequestEntityTooLarge
				responseMessage = errorAudioPayloadTooLarge
			}
			ginContext.String(statusCode, responseMessage)
			recordManagedUsageValidationFailure(managedTenants, structuredLogger, ginContext, requestTenant, usageEndpointDictation, requestStart)
			return
		}
		defer ginContext.Request.MultipartForm.RemoveAll()
		if rejectClientProviderCredentialsFromForm(ginContext) {
			recordManagedUsageValidationFailure(managedTenants, structuredLogger, ginContext, requestTenant, usageEndpointDictation, requestStart)
			return
		}

		audioFile, header, fileError := ginContext.Request.FormFile(formFieldAudio)
		if fileError != nil {
			ginContext.String(http.StatusBadRequest, errorMissingAudioFile)
			recordManagedUsageValidationFailure(managedTenants, structuredLogger, ginContext, requestTenant, usageEndpointDictation, requestStart)
			return
		}
		defer audioFile.Close()
		if header.Size > maxInputAudioBytes {
			ginContext.String(http.StatusRequestEntityTooLarge, errorAudioPayloadTooLarge)
			recordManagedUsageValidationFailure(managedTenants, structuredLogger, ginContext, requestTenant, usageEndpointDictation, requestStart)
			return
		}

		fileName := "audio.webm"
		if header != nil {
			trimmedFileName := strings.TrimSpace(header.Filename)
			if trimmedFileName != constants.EmptyString {
				fileName = trimmedFileName
			}
		}

		validator := newModelValidator(providers.forTenant(requestTenant))
		providerDefinition, modelIdentifier, verificationError := validator.ResolveDictation(
			ginContext.Query(queryParameterProvider),
			ginContext.Query(queryParameterModel),
			requestTenant.defaults.transcriptionProvider,
			requestTenant.defaults.transcriptionModel,
		)
		if verificationError != nil {
			if errors.Is(verificationError, ErrProviderNotConfigured) {
				bindRequestTelemetryRoute(ginContext, providerDefinition, modelIdentifier)
				markManagedUsageOutcome(ginContext, managedUsageOutcomeProviderNotConfigured)
			}
			ginContext.String(statusCodeForError(verificationError), responseMessageForError(verificationError))
			recordManagedUsageValidationFailure(managedTenants, structuredLogger, ginContext, requestTenant, usageEndpointDictation, requestStart)
			return
		}
		bindRequestTelemetryRoute(ginContext, providerDefinition, modelIdentifier)

		dictationRequest := dictationRequestParameters{
			provider:    providerDefinition,
			model:       modelIdentifier,
			fileName:    fileName,
			audioReader: contextReader{contextValue: ginContext.Request.Context(), reader: audioFile},
		}
		submitDictationRequest(ginContext, upstreamProviders, dictationRequest, requestTenant, managedTenants, structuredLogger, requestStart)
	}
}

func submitDictationRequest(ginContext *gin.Context, upstreamProviders *providerRouter, dictationRequest dictationRequestParameters, requestTenant tenant, managedTenants *managedTenantStore, structuredLogger *zap.SugaredLogger, requestStart time.Time) {
	var transcribedText string
	var requestError error
	if dictationRequest.provider.hostedGrantID != "" {
		ginContext.Header(headerCacheControl, cacheControlNoStore)
		key, err := hostedTextKeyValues(ginContext.Request.Header.Values(llmproxycontract.HeaderIdempotencyKey))
		if err != nil {
			writeStructuredRequestError(ginContext, http.StatusBadRequest, llmproxycontract.ErrorCodeInvalidIdempotencyKey, "", "", "")
			recordManagedUsageValidationFailure(managedTenants, structuredLogger, ginContext, requestTenant, usageEndpointDictation, requestStart)
			return
		}
		if upstreamProviders.hostedText == nil {
			requestError = errHostedAuthorityDenied
		} else {
			identity := hostedTextIdentity{tenant: requestTenant, key: key, executionID: requestIDFromContext(ginContext)}
			var completion completionResult
			completion, requestError = upstreamProviders.hostedText.executeDictation(ginContext.Request.Context(), upstreamProviders, dictationRequest, identity, structuredLogger)
			if requestError == nil {
				transcribedText = completion.content.text()
				ginContext.Header(llmproxycontract.HeaderStructuredRequestState, structuredRequestStateSucceeded)
			}
		}
	} else {
		transcribedText, requestError = upstreamProviders.transcribeAudio(ginContext.Request.Context(), dictationRequest, structuredLogger)
	}
	var replay *hostedRequestReplay
	if errors.As(requestError, &replay) {
		writeStructuredRequestRecord(ginContext, replay.record, time.Now().UTC())
		return
	}
	if requestError != nil {
		if requestContextEnded(ginContext) {
			recordManagedUsage(managedTenants, structuredLogger, ginContext, requestTenant, usageEndpointDictation, ginContext.Writer.Status(), nil, requestStart)
			return
		}
		markRequestOutcome(ginContext, requestFailureOutcome(requestError), managedRequestFailureOutcome(requestError))
		statusCode := statusCodeForError(requestError)
		formattingStartedAt := time.Now()
		writeProviderRequestErrorResponse(ginContext, dictationRequest.provider.identifier.string(), requestError, structuredLogger)
		addRequestTelemetryPhase(ginContext.Request.Context(), requestTelemetryPhaseResponseFormatting, formattingStartedAt)
		recordManagedUsage(managedTenants, structuredLogger, ginContext, requestTenant, usageEndpointDictation, statusCode, nil, requestStart)
		return
	}
	if requestContextEnded(ginContext) {
		recordManagedUsage(managedTenants, structuredLogger, ginContext, requestTenant, usageEndpointDictation, ginContext.Writer.Status(), nil, requestStart)
		return
	}

	completeDictationRequest(ginContext, transcribedText, requestTenant, dictationRequest.provider, dictationRequest.model, managedTenants, structuredLogger, requestStart)
}

func completeDictationRequest(ginContext *gin.Context, transcribedText string, requestTenant tenant, providerDefinition providerDefinition, modelIdentifier modelID, managedTenants *managedTenantStore, structuredLogger *zap.SugaredLogger, requestStart time.Time) {
	formattingStartedAt := time.Now()
	responseBody, _ := json.Marshal(gin.H{keyText: transcribedText})
	addRequestTelemetryPhase(ginContext.Request.Context(), requestTelemetryPhaseResponseFormatting, formattingStartedAt)
	if requestContextEnded(ginContext) {
		recordManagedUsage(managedTenants, structuredLogger, ginContext, requestTenant, usageEndpointDictation, ginContext.Writer.Status(), nil, requestStart)
		return
	}
	markRequestOutcome(ginContext, requestOutcomeSuccess, managedUsageOutcomeSuccess)
	formattingStartedAt = time.Now()
	ginContext.Data(http.StatusOK, mimeApplicationJSON, responseBody)
	addRequestTelemetryPhase(ginContext.Request.Context(), requestTelemetryPhaseResponseFormatting, formattingStartedAt)
	recordManagedUsage(managedTenants, structuredLogger, ginContext, requestTenant, usageEndpointDictation, http.StatusOK, nil, requestStart)
}

func bindRequestTelemetryRoute(ginContext *gin.Context, provider providerDefinition, model modelID) {
	requestTelemetryFromContext(ginContext.Request.Context()).bindRoute(
		managedUsageRoute{providerIdentifier: provider.identifier, modelIdentifier: model},
		requestTimeoutStateFromContext(ginContext).budget.seconds,
	)
}

func bindRejectedTextRequestRoute(ginContext *gin.Context, provider providerDefinition, model textModelDefinition, requestError error) {
	if !errors.Is(requestError, ErrProviderNotConfigured) {
		return
	}
	bindRequestTelemetryRoute(ginContext, provider, model.identifier)
	markManagedUsageOutcome(ginContext, managedUsageOutcomeProviderNotConfigured)
}

func recordManagedUsage(managedTenants *managedTenantStore, structuredLogger *zap.SugaredLogger, ginContext *gin.Context, requestTenant tenant, endpoint string, statusCode int, usage *tokenUsage, requestStart time.Time) {
	formattingStartedAt := time.Now()
	ginContext.Writer.Flush()
	addRequestTelemetryPhase(ginContext.Request.Context(), requestTelemetryPhaseResponseFormatting, formattingStartedAt)
	enqueueManagedUsage(managedTenants, structuredLogger, ginContext.Request.Context(), requestTenant, endpoint, statusCode, requestTimeoutStateFromContext(ginContext).managedUsageOutcome, usage, requestStart)
}

func recordManagedUsageValidationFailure(managedTenants *managedTenantStore, structuredLogger *zap.SugaredLogger, ginContext *gin.Context, requestTenant tenant, endpoint string, requestStart time.Time) {
	statusCode := ginContext.Writer.Status()
	if outcomeCode, _, outcomeError := historicalManagedUsageOutcome(false, statusCode); outcomeError == nil {
		markManagedUsageOutcome(ginContext, outcomeCode)
	}
	recordManagedUsage(managedTenants, structuredLogger, ginContext, requestTenant, endpoint, statusCode, nil, requestStart)
}

func parseWebSearchParameter(rawValue string) (bool, error) {
	switch rawValue {
	case "true":
		return true, nil
	case "false":
		return false, nil
	default:
		return false, fmt.Errorf("invalid web_search value: %s", rawValue)
	}
}

func parseMaxTokensParameter(rawValue string) (*int, error) {
	trimmedValue := strings.TrimSpace(rawValue)
	if trimmedValue == constants.EmptyString {
		return nil, nil
	}
	maxTokens, parseError := strconv.Atoi(trimmedValue)
	if parseError != nil || maxTokens <= 0 {
		return nil, fmt.Errorf("invalid max_tokens value: %s", rawValue)
	}
	return &maxTokens, nil
}

func resolveJSONModelParameter(queryModel string, bodyModel string) (string, error) {
	trimmedQueryModel := strings.TrimSpace(queryModel)
	trimmedBodyModel := strings.TrimSpace(bodyModel)
	if trimmedQueryModel != constants.EmptyString && trimmedBodyModel != constants.EmptyString && trimmedQueryModel != trimmedBodyModel {
		return constants.EmptyString, fmt.Errorf("%w: query=%s body=%s", ErrConflictingModelParameters, trimmedQueryModel, trimmedBodyModel)
	}
	if trimmedQueryModel != constants.EmptyString {
		return trimmedQueryModel, nil
	}
	return trimmedBodyModel, nil
}

func validateTextMaxTokens(providerDefinition providerDefinition, modelIdentifier textModelDefinition, maxTokens *int) error {
	if maxTokens == nil {
		return nil
	}
	if modelIdentifier.wireContract == textWireContractDashScopeResponses && *maxTokens < 16 {
		return fmt.Errorf("invalid max_tokens value: provider=%s model=%s max_tokens=%d minimum=16", providerDefinition.identifier.string(), modelIdentifier.string(), *maxTokens)
	}
	if !modelIdentifier.hasOutputTokenLimit || *maxTokens <= modelIdentifier.outputTokenLimit {
		return nil
	}
	return fmt.Errorf(
		"invalid max_tokens value: provider=%s model=%s max_tokens=%d output_token_limit=%d",
		providerDefinition.identifier.string(),
		modelIdentifier.string(),
		*maxTokens,
		modelIdentifier.outputTokenLimit,
	)
}

func statusCodeForError(requestError error) int {
	switch {
	case errors.Is(requestError, ErrInvalidAudioInput), errors.Is(requestError, errQuoteInvalid):
		return http.StatusBadRequest
	case errors.Is(requestError, ErrUnknownProvider), errors.Is(requestError, ErrUnknownModel), errors.Is(requestError, ErrUnsupportedCapability), errors.Is(requestError, ErrUnsupportedEndpoint), errors.Is(requestError, ErrConflictingModelParameters), errors.Is(requestError, ErrInvalidChatMessages), errors.Is(requestError, errAssetInvalid), errors.Is(requestError, errAssetMIMEMismatch):
		return http.StatusBadRequest
	case errors.Is(requestError, errAssetNotFound), errors.Is(requestError, errQuoteNotFound):
		return http.StatusNotFound
	case errors.Is(requestError, errAssetExpired), errors.Is(requestError, errAssetDeleted):
		return http.StatusGone
	case errors.Is(requestError, errAssetTooLarge), errors.Is(requestError, ErrProviderMediaLimit):
		return http.StatusRequestEntityTooLarge
	case errors.Is(requestError, ErrProviderNotConfigured):
		return http.StatusConflict
	case errors.Is(requestError, errUsageJournalConflict), errors.Is(requestError, errJournalClaimLost), errors.Is(requestError, errQuoteConflict), errors.Is(requestError, errQuoteExpired):
		return http.StatusConflict
	case errors.Is(requestError, errHostedAuthorityDenied):
		return http.StatusForbidden
	case errors.Is(requestError, errInsufficientFunds):
		return http.StatusPaymentRequired
	case errors.Is(requestError, errFinancialAdmissionUnavailable), errors.Is(requestError, errQuoteUnavailable):
		return http.StatusServiceUnavailable
	case errors.Is(requestError, errHostedResultExpired):
		return http.StatusGone
	case errors.Is(requestError, errQueueFull):
		return http.StatusServiceUnavailable
	case errors.Is(requestError, ErrProviderRateLimited):
		return http.StatusTooManyRequests
	case errors.Is(requestError, context.DeadlineExceeded), errors.Is(requestError, context.Canceled):
		return http.StatusGatewayTimeout
	default:
		return http.StatusBadGateway
	}
}

func responseMessageForError(requestError error) string {
	if errors.Is(requestError, ErrProviderNotConfigured) {
		return string(managedUsageOutcomeProviderNotConfigured)
	}
	return requestError.Error()
}
