package proxy

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/tyemirov/llm-proxy/pkg/llmproxycontract"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	MediaOperationStateQueued    = llmproxycontract.MediaOperationStateQueued
	MediaOperationStateRunning   = llmproxycontract.MediaOperationStateRunning
	MediaOperationStateSucceeded = llmproxycontract.MediaOperationStateSucceeded
	MediaOperationStateFailed    = llmproxycontract.MediaOperationStateFailed
	MediaOperationStateCancelled = llmproxycontract.MediaOperationStateCancelled
	MediaOperationStateUncertain = llmproxycontract.MediaOperationStateUncertain

	MediaProviderExecutionNotDispatched = "not_dispatched"
	MediaProviderExecutionDispatched    = "dispatched"
	MediaProviderExecutionSucceeded     = "succeeded"
	MediaProviderExecutionFailed        = "failed"
	MediaProviderExecutionCancelled     = "cancelled"
	MediaProviderExecutionUncertain     = "uncertain"

	MediaCancellationNotRequested = llmproxycontract.MediaCancellationNotRequested
	MediaCancellationRequested    = llmproxycontract.MediaCancellationRequested
	MediaCancellationConfirmed    = llmproxycontract.MediaCancellationConfirmed
	MediaCancellationUnsupported  = llmproxycontract.MediaCancellationUnsupported
)

var (
	mediaOperationIdentifierPattern = regexp.MustCompile(`^mop_[0-9a-f]{32}$`)
	mediaIdempotencyKeyPattern      = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:-]{0,199}$`)

	errMediaOperationInvalid        = errors.New(llmproxycontract.ErrorCodeMediaOperationInvalid)
	errMediaOperationUnavailable    = errors.New(llmproxycontract.ErrorCodeMediaOperationUnavailable)
	errMediaOperationNotFound       = errors.New(llmproxycontract.ErrorCodeMediaOperationNotFound)
	errMediaOperationIntentConflict = errors.New(llmproxycontract.ErrorCodeMediaOperationIntentConflict)
	errMediaOperationCapacity       = errors.New(llmproxycontract.ErrorCodeMediaOperationCapacity)
	// errMediaOperationCancelledBeforeDispatch ends an operation that the caller
	// cancelled before any provider request.
	errMediaOperationCancelledBeforeDispatch = errors.New("media_operation_cancelled_before_dispatch")
	errMediaOperationStore                   = errors.New(llmproxycontract.ErrorCodeMediaOperationStore)
	errMediaOperationExpired                 = errors.New(llmproxycontract.ErrorCodeMediaOperationExpired)
)

type mediaOperationExpiredError struct {
	operationID string
	state       string
}

func (failure mediaOperationExpiredError) Error() string { return errMediaOperationExpired.Error() }

// MediaOperationAdapter is one provider-capability execution component. It validates
// provider-specific input before acceptance and owns submission, recovery, and cancellation.
type MediaOperationAdapter interface {
	Validate(context.Context, MediaOperationAdapterRequest) (MediaOperationValidatedRequest, error)
	Execute(context.Context, MediaOperationExecutionRequest) MediaOperationExecutionResult
	Recover(context.Context, MediaOperationExecutionRequest) MediaOperationExecutionResult
	Cancel(context.Context, MediaOperationExecutionRequest) MediaOperationCancellationResult
}

// MediaOperationDeploymentCredential marks an adapter whose credential is owned by
// deployment configuration instead of a tenant-managed provider connection. The
// reference is private version evidence and must not contain the credential value.
type MediaOperationDeploymentCredential interface {
	MediaOperationCredentialReference() string
}

// MediaOperationAdapterRequest is the caller request after catalog route resolution.
type MediaOperationAdapterRequest struct {
	TenantID            string
	CredentialReference string
	Capability          string
	Provider            string
	Model               string
	Input               json.RawMessage
	Controls            json.RawMessage
}

// MediaOperationValidatedRequest is the canonical provider-specific request retained at acceptance.
type MediaOperationValidatedRequest struct {
	ExecutionBinding  string
	InputAssetIDs     []string
	ParentOperationID string
	Input             json.RawMessage
	Controls          json.RawMessage
}

// MediaOperationExecutionRequest is the private durable execution contract supplied to an adapter.
type MediaOperationExecutionRequest struct {
	ExecutionBinding    string
	HTTP                MediaOperationHTTPClients
	CredentialReference string
	OperationID         string
	TenantID            string
	DispatchToken       string
	Capability          string
	Provider            string
	Model               string
	Input               json.RawMessage
	Controls            json.RawMessage
	ProviderHandle      string
	// PersistProviderReceipt records recovery data and the provider request
	// identifier atomically after acceptance and before status polling.
	PersistProviderReceipt func(MediaOperationProviderReceipt) error
	// PublishPartial durably publishes a verified preview before completion.
	PublishPartial func(MediaOperationPartialOutput) error
	// recordUsage commits provider measurements before output publication.
	// Customer-owned execution does not write to the financial journal.
	recordUsage func(journalUsageEvidenceInput) error
	// dispatch records billable work before the first generation request.
	// The upstream HTTP chain opens it after admission. A transport without
	// upstream admission opens it before its first provider call.
	dispatch *upstreamDispatchGate
}

// Dispatch records provider dispatch before a provider request that does not
// pass through the scoped HTTP clients. The scoped clients record it after
// upstream admission. Only Execute requests carry a dispatch transition.
func (request MediaOperationExecutionRequest) Dispatch(ctx context.Context) error {
	return request.dispatch.open(ctx)
}

// MediaOperationProviderReceipt separates private adapter recovery data from
// the provider request identifier. RequestID is empty when none was supplied.
type MediaOperationProviderReceipt struct {
	Handle    string
	RequestID string
}

// An adapter can retain running work across shutdown only when its saved
// receipt proves that recovery cannot repeat paid submission.
type mediaOperationShutdownRecovery interface {
	canRecoverAfterShutdown(binding, handle string) bool
}

// MediaOperationHTTPClients supplies tenant-bound network admission for each
// execution phase. Adapters must close each response body before the next poll.
type MediaOperationHTTPClients struct {
	Submission HTTPDoer
	Status     HTTPDoer
	Transfer   HTTPDoer
	// filePreparation is for temporary provider files. It shares admission
	// capacity with transfers but must never dispatch the generation.
	filePreparation *mediaImageFileTransport
}

// MediaOperationOutput is one ordered provider output to publish as a tenant asset.
type MediaOperationOutput struct {
	MIMEType string
	Data     []byte
}

// MediaOperationPartialOutput identifies one progressive result position.
type MediaOperationPartialOutput struct {
	MediaOperationOutput
	OutputOrdinal  int
	PartialOrdinal int
}

// MediaOperationExecutionResult is the adapter's terminal or recoverable observation.
type MediaOperationExecutionResult struct {
	imageFailure   *imageFailureEvidence
	avatar         *mediaAvatarRecord
	dictionary     *mediaDictionaryRecord
	State          string
	ProviderHandle string
	ErrorCode      string
	Outputs        []MediaOperationOutput
	Voice          *MediaVoiceProviderRecord
}

// MediaOperationCancellationResult records only what the provider proves about cancellation.
type MediaOperationCancellationResult struct {
	State string
	// usage holds the measurements of a confirmed provider cancellation.
	usage *journalUsageEvidenceInput
}

type mediaOperationCreatePayload struct {
	Capability string          `json:"capability"`
	Provider   string          `json:"provider"`
	Model      string          `json:"model,omitempty"`
	Input      json.RawMessage `json:"input"`
	Controls   json.RawMessage `json:"controls"`
}

type mediaOperationRecord struct {
	ExecutionBinding       string
	HiggsAnalysis          bool   `gorm:"not null;default:false" json:"-"`
	OperationID            string `gorm:"primaryKey"`
	ParentOperationID      string `gorm:"index"`
	TenantID               string `gorm:"not null;uniqueIndex:idx_media_operation_tenant_key,priority:1;index:idx_media_operation_active,priority:1"`
	IdempotencyKeyDigest   string `gorm:"not null;uniqueIndex:idx_media_operation_tenant_key,priority:2"`
	IntentDigest           string `gorm:"not null"`
	Capability             string `gorm:"not null"`
	CatalogOperation       string `gorm:"not null"`
	Provider               string `gorm:"not null"`
	Model                  string `gorm:"not null"`
	CatalogRevision        string `gorm:"not null"`
	CredentialReference    string `gorm:"not null"`
	NormalizedInput        []byte `gorm:"not null"`
	NormalizedControls     []byte `gorm:"not null"`
	PublicState            string `gorm:"not null;index:idx_media_operation_active,priority:2"`
	ProviderExecutionState string `gorm:"not null"`
	ProviderHandle         string
	DispatchToken          string
	PublicErrorCode        string
	ModerationCategories   []string  `gorm:"serializer:json"`
	CancellationState      string    `gorm:"not null"`
	AcceptedAt             time.Time `gorm:"not null"`
	UpdatedAt              time.Time `gorm:"not null"`
	DeadlineAt             time.Time `gorm:"not null"`
	TerminalAt             *time.Time
}

type mediaOperationClaimRecord struct {
	OperationID string    `gorm:"primaryKey"`
	WorkerID    string    `gorm:"not null"`
	Generation  uint64    `gorm:"not null"`
	ExpiresAt   time.Time `gorm:"not null"`
}

type mediaOperationAssetReferenceRecord struct {
	OperationID string    `gorm:"primaryKey"`
	Role        string    `gorm:"primaryKey"`
	Ordinal     int       `gorm:"primaryKey"`
	TenantID    string    `gorm:"not null;index:idx_media_asset_active,priority:1"`
	AssetID     string    `gorm:"not null;index:idx_media_asset_active,priority:2"`
	MIMEType    string    `gorm:"not null"`
	SizeBytes   int64     `gorm:"not null"`
	Active      bool      `gorm:"not null;index:idx_media_asset_active,priority:3"`
	CreatedAt   time.Time `gorm:"not null"`
}

type mediaOperationUsageDeliveryRecord struct {
	OperationID string `gorm:"primaryKey"`
	TenantID    string `gorm:"not null"`
	DeliveredAt *time.Time
	CreatedAt   time.Time `gorm:"not null"`
}

type mediaOperationTombstoneRecord struct {
	TenantID             string    `gorm:"primaryKey"`
	IdempotencyKeyDigest string    `gorm:"primaryKey"`
	IntentDigest         string    `gorm:"not null"`
	OperationID          string    `gorm:"not null"`
	TerminalState        string    `gorm:"not null"`
	CreatedAt            time.Time `gorm:"not null"`
}

type mediaOperationOutputResponse struct {
	AssetID   string `json:"asset_id"`
	MIMEType  string `json:"mime_type"`
	SizeBytes int64  `json:"size_bytes"`
	Ordinal   int    `json:"ordinal"`
}

type mediaOperationCostEvidence struct {
	Available bool   `json:"available"`
	Reason    string `json:"reason,omitempty"`
}

type mediaOperationResponse struct {
	OperationID         string                          `json:"operation_id"`
	PreviousOperationID string                          `json:"previous_operation_id,omitempty"`
	Capability          string                          `json:"capability"`
	Provider            string                          `json:"provider"`
	Model               string                          `json:"model,omitempty"`
	CatalogRevision     string                          `json:"catalog_revision"`
	State               string                          `json:"state"`
	CancellationState   string                          `json:"cancellation_state"`
	Outputs             []mediaOperationOutputResponse  `json:"outputs"`
	PartialOutputs      []mediaOperationPartialResponse `json:"partial_outputs,omitempty"`
	Error               *mediaOperationErrorResponse    `json:"error,omitempty"`
	Cost                mediaOperationCostEvidence      `json:"cost"`
	AcceptedAt          time.Time                       `json:"accepted_at"`
	UpdatedAt           time.Time                       `json:"updated_at"`
	DeadlineAt          time.Time                       `json:"deadline_at"`
}

type mediaOperationErrorResponse struct {
	ProviderCode         string   `json:"provider_code,omitempty"`
	Code                 string   `json:"code"`
	ModerationCategories []string `json:"moderation_categories,omitempty"`
}

type mediaOperationErrorEnvelope struct {
	Error mediaOperationErrorResponse `json:"error"`
}

type mediaOperationExpiredEnvelope struct {
	OperationID string                      `json:"operation_id"`
	State       string                      `json:"state"`
	Error       mediaOperationErrorResponse `json:"error"`
}

type mediaOperationStore struct {
	higgs           higgsEvaluation
	acceptanceMutex sync.Mutex
	database        *gorm.DB
	journal         *gormManagedTenantDatabase
	now             func() time.Time
}

type mediaOperationService struct {
	workerContext     context.Context
	stopWorkers       context.CancelFunc
	workers           sync.WaitGroup
	logger            *zap.SugaredLogger
	hostedAdmission   hostedMediaReservation
	voiceCursorCipher managedProviderKeyCipher
	voiceCursorRandom io.Reader
	httpClient        HTTPDoer
	store             *mediaOperationStore
	assets            *tenantAssetStore
	adapters          map[string]MediaOperationAdapter
	voiceProviders    map[string]MediaVoiceProvider
	catalog           CatalogService
	providers         *providerRegistry
	queue             chan string
	dictatorQueue     chan string
	dictatorRoutes    map[string]bool
	queued            sync.Map
	interrupts        sync.Map
	dictatorWorkers   int
	claimLifetime     time.Duration
	claimRenewal      time.Duration
	lifetime          time.Duration
	globalCapacity    int
	tenantCapacity    int
	terminalRetention time.Duration
}

func mediaOperationAdapterKey(capability string, provider string, model string) string {
	return capability + "|" + provider + "|" + model
}

func newMediaOperationStore(managedTenants *managedTenantStore) (*mediaOperationStore, error) {
	database, ok := managedTenants.database.(*gormManagedTenantDatabase)
	if !ok {
		return nil, nil
	}
	if migrationError := database.database.AutoMigrate(
		&mediaOperationRecord{},
		&mediaOperationClaimRecord{},
		&mediaOperationAssetReferenceRecord{},
		&mediaOperationPartialReferenceRecord{},
		&mediaOperationUsageDeliveryRecord{},
		&mediaOperationTombstoneRecord{},
		&mediaVoiceRecord{},
		&mediaDictionaryRecord{},
		&mediaAvatarRecord{},
	); migrationError != nil {
		return nil, fmt.Errorf("%w: migrate", errMediaOperationStore)
	}
	return &mediaOperationStore{higgs: managedTenants.higgs, database: database.database, journal: database, now: func() time.Time { return time.Now().UTC() }}, nil
}

func newMediaOperationService(configuration Configuration, managedTenants *managedTenantStore, assets *tenantAssetStore, providers *providerRegistry, httpClient HTTPDoer, logger *zap.SugaredLogger) (*mediaOperationService, error) {
	store, storeError := newMediaOperationStore(managedTenants)
	if storeError != nil || store == nil {
		return nil, storeError
	}
	assets.higgs = store.higgs
	if err := store.protectRetainedHiggsOutputs(assets); err != nil {
		return nil, fmt.Errorf("%w: classify retained Dictator outputs: %w", errMediaOperationStore, err)
	}
	catalog := CatalogService{catalog: validatedModelCatalog{revision: configuration.ModelCatalog.Revision}}
	var dictatorOfferings []ProviderOffering
	var imageOfferings []ProviderOffering
	var conversionOfferings []ProviderOffering
	var speechOfferings []ProviderOffering
	for _, offering := range configuration.ModelCatalog.Offerings {
		transport := providers.definitions[providerID(offering.Provider)].transports[offering.Transport]
		if transport.requestCodec == CatalogProtocolElevenLabsSpeech {
			speechOfferings = append(speechOfferings, offering)
		}
		if transport.requestCodec == CatalogProtocolElevenLabsConversion {
			conversionOfferings = append(conversionOfferings, offering)
		}
		if transport.requestCodec == CatalogProtocolDictatorSpeechV1 {
			dictatorOfferings = append(dictatorOfferings, offering)
		}
		if slices.Contains(offering.Operations, ModelOperationImageGeneration) {
			imageOfferings = append(imageOfferings, offering)
		}
	}
	hasServices := false
	for _, provider := range configuration.ModelCatalog.Providers {
		hasServices = hasServices || len(provider.Services) > 0
	}
	if len(configuration.MediaOperationAdapters) != 0 || len(dictatorOfferings) != 0 || len(imageOfferings) != 0 || len(conversionOfferings) != 0 || len(speechOfferings) != 0 || hasServices {
		var catalogError error
		catalog, catalogError = NewCatalogService(configuration.ModelCatalog)
		if catalogError != nil {
			return nil, catalogError
		}
	}
	workerContext, stopWorkers := context.WithCancel(context.Background())
	service := &mediaOperationService{
		workerContext:     workerContext,
		stopWorkers:       stopWorkers,
		logger:            logger,
		voiceCursorCipher: managedTenants.providerKeyCipher,
		voiceCursorRandom: managedTenants.randomReader,
		httpClient:        httpClient,
		store:             store, assets: assets, adapters: maps.Clone(configuration.MediaOperationAdapters), voiceProviders: maps.Clone(configuration.MediaVoiceProviders),
		catalog: catalog, providers: providers,
		queue:             make(chan string, configuration.upstreamCapacity.classes[upstreamMedia].Admitted),
		dictatorQueue:     make(chan string, configuration.upstreamCapacity.classes[upstreamMedia].Admitted),
		dictatorWorkers:   configuration.DictatorMediaOperationWorkers,
		claimLifetime:     time.Duration(configuration.MediaOperationClaimSeconds) * time.Second,
		claimRenewal:      time.Duration(configuration.MediaOperationClaimRenewalSeconds) * time.Second,
		lifetime:          time.Duration(configuration.MediaOperationLifetimeSeconds) * time.Second,
		globalCapacity:    configuration.upstreamCapacity.classes[upstreamMedia].Admitted,
		tenantCapacity:    configuration.upstreamCapacity.tenant.Admitted,
		terminalRetention: time.Duration(configuration.AssetRetentionSeconds) * time.Second,
	}
	service.dictatorRoutes = map[string]bool{}
	if service.adapters == nil {
		service.adapters = map[string]MediaOperationAdapter{}
	}
	for _, offering := range imageOfferings {
		var adapter MediaOperationAdapter
		if offering.WireContract == CatalogProtocolFALQueueImages {
			adapter = newQueueImageAdapter(offering, providers.definitions[providerID(offering.Provider)], managedTenants, store, assets)
		} else {
			adapter = newImageGenerationAdapter(offering, providers.definitions[providerID(offering.Provider)], managedTenants, store, assets, catalog)
		}
		for _, operation := range offering.Operations {
			key := mediaOperationAdapterKey(mediaCapabilityForCatalogOperation(operation), offering.Provider, offering.Model)
			service.adapters[key] = adapter
		}
	}
	for _, offering := range speechOfferings {
		service.adapters[mediaOperationAdapterKey(llmproxycontract.MediaCapabilityAudioSpeechGenerate, offering.Provider, offering.Model)] = newProviderGenerationAdapter(offering, providers.definitions[providerID(offering.Provider)], managedTenants, store, assets, catalog.Revision())
	}
	for _, offering := range conversionOfferings {
		service.adapters[mediaOperationAdapterKey(llmproxycontract.MediaCapabilityAudioSpeechConvert, offering.Provider, offering.Model)] = newProviderConversionAdapter(offering, providers.definitions[providerID(offering.Provider)], managedTenants, store, assets, catalog.Revision())
	}
	for _, offering := range dictatorOfferings {
		adapter := &accountDictatorAdapter{tenants: managedTenants, store: store, assets: assets, provider: offering.Provider, model: offering.Model, upstreamModel: offering.ProviderModel, transport: providers.definitions[providerID(offering.Provider)].transports[offering.Transport]}
		for _, operation := range offering.Operations {
			key := mediaOperationAdapterKey(mediaCapabilityForCatalogOperation(operation), offering.Provider, offering.Model)
			service.adapters[key] = adapter
			service.dictatorRoutes[key] = true
		}
	}

	for _, provider := range providers.definitions {
		for _, route := range provider.services {
			key := mediaOperationAdapterKey(mediaCapabilityForCatalogOperation(route.Operation), provider.identifier.string(), "")
			switch provider.transports[route.Transport].requestCodec {
			case CatalogProtocolHeyGenAvatarV3, CatalogProtocolHeyGenAvatarVideoV3:
				service.adapters[key] = newProviderHeyGenAvatarAdapter(route, provider, managedTenants, store, assets)
			case CatalogProtocolHeyGenLipSync, CatalogProtocolHeyGenTranslation:
				service.adapters[key] = newHeyGenAdapter(route, provider, managedTenants, store, assets)
			case CatalogProtocolElevenLabsDictionary:
				service.adapters[key] = newProviderDictionaryAdapter(route, provider, managedTenants, store)
			case CatalogProtocolElevenLabsAlignment:
				service.adapters[key] = newProviderAlignmentAdapter(route, provider, managedTenants, store, assets)
			}
		}
		for _, resource := range provider.resources {
			if resource.Kind != llmproxycontract.ProviderResourceVoices {
				continue
			}
			if service.voiceProviders == nil {
				service.voiceProviders = map[string]MediaVoiceProvider{}
			}
			if provider.transports[resource.Transport].requestCodec == CatalogProtocolElevenLabsVoices {
				service.voiceProviders[provider.identifier.string()] = &elevenLabsVoiceProvider{provider: provider, transport: resource.Transport, tenants: managedTenants, store: store, client: httpClient, revision: catalog.Revision()}
				continue
			}
			service.voiceProviders[provider.identifier.string()] = &accountDictatorAdapter{
				tenants: managedTenants, store: store, assets: assets, provider: provider.identifier.string(), transport: provider.transports[resource.Transport],
			}
		}
	}

	assets.activeReference = func(tenantID string, assetID string) (bool, error) {
		var count int64
		errorValue := store.database.Model(&mediaOperationAssetReferenceRecord{}).Where("tenant_id = ? AND asset_id = ? AND active = ?", tenantID, assetID, true).Count(&count).Error
		if errorValue != nil || count != 0 {
			return count != 0, errorValue
		}
		errorValue = store.database.Model(&mediaOperationPartialReferenceRecord{}).Where("tenant_id = ? AND asset_id = ?", tenantID, assetID).Count(&count).Error
		return count != 0, errorValue
	}
	if configuration.hosted != nil {
		service.hostedAdmission = configuration.hosted.mediaAdmission(providers)
	}
	return service, nil
}

// start runs each accepted cloud operation in its own goroutine. Upstream
// admission bounds its provider requests. Dictator operations keep a fixed
// worker set because their transport has no upstream admission.
func (service *mediaOperationService) start() {
	service.workers.Go(service.launchOperations)
	for workerIndex := 0; workerIndex < service.dictatorWorkers; workerIndex++ {
		service.workers.Go(func() { service.runWorker(newMediaOperationIdentifier(), service.dictatorQueue) })
	}
	service.workers.Go(service.runMaintenance)
	service.deliverPendingUsage()
	service.expireTerminalData()
	service.resumeOutstanding()
}

func (service *mediaOperationService) stop() {
	service.stopWorkers()
	service.workers.Wait()
}

func registerMediaOperationRoutes(router *gin.Engine, authenticator tenantAuthenticator, structuredLogger *zap.SugaredLogger, service *mediaOperationService) {
	router.GET(llmproxycontract.MediaCapabilitiesPath, mediaTenantAuthenticatedHandler(authenticator, structuredLogger, service.capabilitiesHandler()))
	router.POST(llmproxycontract.MediaOperationsPath, mediaTenantAuthenticatedHandler(authenticator, structuredLogger, service.createHandler()))
	router.GET(llmproxycontract.MediaOperationsPath+"/:operation_id", mediaTenantAuthenticatedHandler(authenticator, structuredLogger, service.statusHandler()))
	router.PUT(llmproxycontract.MediaOperationsPath+"/:operation_id/cancellation", mediaTenantAuthenticatedHandler(authenticator, structuredLogger, service.cancellationHandler()))
	router.GET(llmproxycontract.ProviderResourcesPath+"/:provider/:kind", mediaTenantAuthenticatedHandler(authenticator, structuredLogger, service.providerMetadataHandler()))
	router.GET(llmproxycontract.MediaVoicesPath, mediaTenantAuthenticatedHandler(authenticator, structuredLogger, service.mediaVoiceCollectionHandler()))
	router.GET(llmproxycontract.MediaVoicesPath+"/:voice_id/previews/:preview", mediaTenantAuthenticatedHandler(authenticator, structuredLogger, service.mediaVoicePreviewHandler()))
	router.GET(llmproxycontract.MediaVoicesPath+"/:voice_id", mediaTenantAuthenticatedHandler(authenticator, structuredLogger, service.mediaVoiceHandler()))
}

func (service *mediaOperationService) capabilitiesHandler() gin.HandlerFunc {
	return func(ginContext *gin.Context) {
		requestTenant := authenticatedTenantFromContext(ginContext)
		type capabilityRoute struct {
			Capability string           `json:"capability"`
			Provider   string           `json:"provider"`
			Model      string           `json:"model"`
			Controls   []CatalogControl `json:"controls"`
			Limits     []CatalogLimit   `json:"limits"`
		}
		routes := make([]capabilityRoute, 0)
		for _, offering := range service.catalog.catalog.offerings {
			for _, operation := range offering.Operations {
				capability := mediaCapabilityForCatalogOperation(operation)
				adapter := service.adapters[mediaOperationAdapterKey(capability, offering.Provider, offering.Model)]
				if capability == "" || adapter == nil || !service.store.higgs.offers(requestTenant, offering.Provider, offering.Model, capability) {
					continue
				}
				settings := requestTenant.providerSettings[providerID(offering.Provider)]
				if settings.hostedGrantID != "" && !prepaidOffers(settings.hostedOfferings, offering.Model, operation) {
					continue
				}
				provider, providerError := service.providers.forTenant(requestTenant).resolveProvider(offering.Provider, "")
				if providerError != nil || !service.mediaOperationCredentialAvailable(requestTenant, provider, adapter) {
					continue
				}
				routes = append(routes, capabilityRoute{Capability: capability, Provider: offering.Provider, Model: offering.Model, Controls: offering.Controls, Limits: offering.Limits})
			}
		}
		sort.Slice(routes, func(first, second int) bool {
			return mediaOperationAdapterKey(routes[first].Capability, routes[first].Provider, routes[first].Model) < mediaOperationAdapterKey(routes[second].Capability, routes[second].Provider, routes[second].Model)
		})
		type capabilityService struct {
			Capability string           `json:"capability"`
			Provider   string           `json:"provider"`
			Controls   []CatalogControl `json:"controls"`
			Limits     []CatalogLimit   `json:"limits"`
		}
		services := make([]capabilityService, 0)
		resources := make([]llmproxycontract.ProviderResource, 0)
		for _, identifier := range service.providers.order {
			provider := service.providers.definitions[identifier]
			settings, configured := requestTenant.providerSettings[identifier]
			if !configured || !settings.hasRequiredConnectionFields(provider) {
				continue
			}
			for _, route := range provider.services {
				services = append(services, capabilityService{Capability: mediaCapabilityForCatalogOperation(route.Operation), Provider: identifier.string(), Controls: route.Controls, Limits: route.Limits})
			}
			for _, resource := range provider.resources {
				resources = append(resources, llmproxycontract.ProviderResource{Provider: identifier.string(), Kind: resource.Kind})
			}
		}
		ginContext.JSON(http.StatusOK, gin.H{"catalog_revision": service.catalog.Revision(), "routes": routes, "resources": resources, "services": services})
	}
}

func (service *mediaOperationService) createHandler() gin.HandlerFunc {
	return func(ginContext *gin.Context) {
		idempotencyKey := ginContext.GetHeader(llmproxycontract.HeaderIdempotencyKey)
		if !mediaIdempotencyKeyPattern.MatchString(idempotencyKey) {
			writeMediaOperationError(ginContext, errMediaOperationInvalid)
			return
		}
		var wire struct {
			mediaOperationCreatePayload
			Model json.RawMessage `json:"model"`
		}
		decoder := json.NewDecoder(io.LimitReader(ginContext.Request.Body, DefaultMaxPromptBytes+1))
		decoder.DisallowUnknownFields()
		if decodeError := decoder.Decode(&wire); decodeError != nil || decoder.Decode(&struct{}{}) != io.EOF {
			writeMediaOperationError(ginContext, errMediaOperationInvalid)
			return
		}
		payload := wire.mediaOperationCreatePayload
		if len(wire.Model) != 0 && (json.Unmarshal(wire.Model, &payload.Model) != nil || strings.TrimSpace(payload.Model) == "") {
			writeMediaOperationError(ginContext, errMediaOperationInvalid)
			return
		}
		requestTenant := authenticatedTenantFromContext(ginContext)
		operation, created, createError := service.create(ginContext.Request.Context(), requestTenant, idempotencyKey, payload)
		if createError != nil {
			writeMediaOperationError(ginContext, createError)
			return
		}
		response, responseError := service.store.publicResponse(ginContext.Request.Context(), requestTenant.identifier.string(), operation.OperationID)
		if responseError != nil {
			writeMediaOperationError(ginContext, responseError)
			return
		}
		ginContext.Header("Location", llmproxycontract.MediaOperationsPath+"/"+operation.OperationID)
		if !created {
			ginContext.JSON(http.StatusOK, response)
			return
		}
		ginContext.JSON(http.StatusAccepted, response)
		ginContext.Writer.Flush()
		service.enqueue(operation.OperationID)
	}
}

func (service *mediaOperationService) create(requestContext context.Context, requestTenant tenant, idempotencyKey string, payload mediaOperationCreatePayload) (mediaOperationRecord, bool, error) {
	payload.Capability = strings.TrimSpace(payload.Capability)
	payload.Provider = strings.ToLower(strings.TrimSpace(payload.Provider))
	payload.Model = strings.TrimSpace(payload.Model)
	catalogOperation := catalogOperationForMediaCapability(payload.Capability)
	if catalogOperation == "" || payload.Provider == "" {
		return mediaOperationRecord{}, false, errMediaOperationInvalid
	}
	if !service.store.higgs.offers(requestTenant, payload.Provider, payload.Model, payload.Capability) {
		return mediaOperationRecord{}, false, errMediaOperationUnavailable
	}
	canonicalInput, inputError := canonicalJSONObject(payload.Input)
	canonicalControls, controlsError := canonicalJSONObject(payload.Controls)
	if inputError != nil || controlsError != nil {
		return mediaOperationRecord{}, false, errMediaOperationInvalid
	}
	intentBytes, _ := json.Marshal(mediaOperationCreatePayload{Capability: payload.Capability, Provider: payload.Provider, Model: payload.Model, Input: canonicalInput, Controls: canonicalControls})
	intentDigest := mediaSHA256Hex(intentBytes)
	keyDigest := mediaSHA256Hex([]byte(idempotencyKey))
	var accepted mediaOperationRecord
	lookupError := service.store.database.WithContext(requestContext).Where(map[string]any{"tenant_id": requestTenant.identifier.string(), "idempotency_key_digest": keyDigest}).First(&accepted).Error
	if lookupError == nil {
		readable, readError := service.store.canReadOperation(requestContext, accepted)
		if readError != nil {
			return mediaOperationRecord{}, false, readError
		}
		if !readable {
			return mediaOperationRecord{}, false, errMediaOperationUnavailable
		}
		if accepted.IntentDigest != intentDigest {
			return mediaOperationRecord{}, false, errMediaOperationIntentConflict
		}
		return accepted, false, nil
	}
	if !errors.Is(lookupError, gorm.ErrRecordNotFound) {
		return mediaOperationRecord{}, false, errMediaOperationStore
	}
	var tombstone mediaOperationTombstoneRecord
	tombstoneError := service.store.database.WithContext(requestContext).Where(map[string]any{"tenant_id": requestTenant.identifier.string(), "idempotency_key_digest": keyDigest}).First(&tombstone).Error
	if tombstoneError == nil {
		if tombstone.IntentDigest != intentDigest {
			return mediaOperationRecord{}, false, errMediaOperationIntentConflict
		}
		return mediaOperationRecord{}, false, mediaOperationExpiredError{operationID: tombstone.OperationID, state: tombstone.TerminalState}
	}
	if !errors.Is(tombstoneError, gorm.ErrRecordNotFound) {
		return mediaOperationRecord{}, false, errMediaOperationStore
	}
	record, validated, hosted, prepareError := service.prepareNewMediaOperation(requestContext, requestTenant, payload, canonicalInput, canonicalControls, intentDigest, keyDigest, catalogOperation)
	if prepareError != nil {
		return mediaOperationRecord{}, false, prepareError
	}
	now := record.AcceptedAt

	created := false
	service.store.acceptanceMutex.Lock()
	defer service.store.acceptanceMutex.Unlock()
	if len(validated.InputAssetIDs) != 0 {
		service.assets.referenceMutex.Lock()
		defer service.assets.referenceMutex.Unlock()
	}
	transactionError := service.store.database.WithContext(requestContext).Transaction(func(transaction *gorm.DB) error {
		if err := lockManagedMediaAcceptance(transaction, record.TenantID, keyDigest).Error; err != nil {
			return fmt.Errorf("%w: lock media acceptance for tenant %s: %w", errMediaOperationStore, record.TenantID, err)
		}
		if hosted {
			if _, err := lockProviderAssignmentTenant(transaction, requestTenant.userID, record.TenantID); err != nil {
				return errMediaOperationUnavailable
			}
		}
		var existing mediaOperationRecord
		lookupError := transaction.Where(map[string]any{"tenant_id": record.TenantID, "idempotency_key_digest": keyDigest}).First(&existing).Error
		if lookupError == nil {
			if !service.store.higgs.canExecute(existing, hosted) {
				return errMediaOperationUnavailable
			}
			if existing.IntentDigest != intentDigest {
				return errMediaOperationIntentConflict
			}
			record = existing
			return nil
		}
		if !errors.Is(lookupError, gorm.ErrRecordNotFound) {
			return errMediaOperationStore
		}
		var globalActive int64
		if countError := transaction.Model(&mediaOperationRecord{}).Where("public_state IN ?", []string{MediaOperationStateQueued, MediaOperationStateRunning}).Count(&globalActive).Error; countError != nil {
			return errMediaOperationStore
		}
		var tenantActive int64
		if countError := transaction.Model(&mediaOperationRecord{}).Where("tenant_id = ? AND public_state IN ?", record.TenantID, []string{MediaOperationStateQueued, MediaOperationStateRunning}).Count(&tenantActive).Error; countError != nil {
			return errMediaOperationStore
		}
		if globalActive >= int64(service.globalCapacity) || tenantActive >= int64(service.tenantCapacity) {
			return errMediaOperationCapacity
		}
		if hosted {
			if err := service.admitHostedMedia(transaction, requestTenant, idempotencyKey, intentBytes, record); err != nil {
				return err
			}
		}
		if record.ParentOperationID != "" {
			var parent mediaOperationRecord
			if err := readManagedMediaParent(transaction, record, &parent); err != nil {
				return errMediaOperationInvalid
			}
		}
		if createError := transaction.Create(&record).Error; createError != nil {
			return errMediaOperationStore
		}
		for index, assetID := range validated.InputAssetIDs {
			metadata, metadataError := service.assets.metadata(requestTenant, assetID)
			if metadataError != nil || metadata.State != assetStateAvailable || (metadata.HiggsOrigin != nil && !record.HiggsAnalysis) || !service.store.higgs.acceptsInput(record, metadata.HiggsOrigin, hosted) {
				return errMediaOperationInvalid
			}
			reference := mediaOperationAssetReferenceRecord{OperationID: record.OperationID, Role: "input", Ordinal: index, TenantID: record.TenantID, AssetID: assetID, MIMEType: metadata.MIMEType, SizeBytes: metadata.SizeBytes, Active: true, CreatedAt: now}
			if referenceError := transaction.Create(&reference).Error; referenceError != nil {
				return errMediaOperationStore
			}
		}
		created = true
		return nil
	})
	return record, created, transactionError
}

func (service *mediaOperationService) mediaOperationCredentialAvailable(requestTenant tenant, provider providerDefinition, adapter MediaOperationAdapter) bool {
	if requestTenant.providerSettings[provider.identifier].hostedGrantID != "" {
		return service.hostedAdmission != nil
	}
	if credential, deploymentOwned := adapter.(MediaOperationDeploymentCredential); deploymentOwned {
		return strings.TrimSpace(credential.MediaOperationCredentialReference()) != ""
	}
	settings, configured := requestTenant.providerSettings[provider.identifier]
	return configured && settings.hasRequiredConnectionFields(provider)
}

func (service *mediaOperationService) mediaOperationCredentialReference(requestContext context.Context, requestTenant tenant, provider providerDefinition, adapter MediaOperationAdapter) (string, error) {
	if requestTenant.providerSettings[provider.identifier].hostedGrantID != "" {
		return "", errMediaOperationUnavailable
	}
	if credential, deploymentOwned := adapter.(MediaOperationDeploymentCredential); deploymentOwned {
		reference := strings.TrimSpace(credential.MediaOperationCredentialReference())
		if reference == "" {
			return "", errMediaOperationUnavailable
		}
		return reference, nil
	}
	return service.store.credentialReference(requestContext, requestTenant.identifier.string(), provider.identifier)
}

func (service *mediaOperationService) statusHandler() gin.HandlerFunc {
	return func(ginContext *gin.Context) {
		requestTenant := authenticatedTenantFromContext(ginContext)
		response, responseError := service.store.publicResponse(ginContext.Request.Context(), requestTenant.identifier.string(), ginContext.Param("operation_id"))
		if responseError != nil {
			writeMediaOperationError(ginContext, responseError)
			return
		}
		ginContext.JSON(http.StatusOK, response)
	}
}

func (service *mediaOperationService) cancellationHandler() gin.HandlerFunc {
	return func(ginContext *gin.Context) {
		requestTenant := authenticatedTenantFromContext(ginContext)
		operation, cancellationError := service.cancel(ginContext.Request.Context(), requestTenant, ginContext.Param("operation_id"))
		if cancellationError != nil {
			writeMediaOperationError(ginContext, cancellationError)
			return
		}
		ginContext.JSON(http.StatusOK, operation)
	}
}

func (service *mediaOperationService) cancel(requestContext context.Context, requestTenant tenant, operationID string) (mediaOperationResponse, error) {
	if !mediaOperationIdentifierPattern.MatchString(operationID) {
		return mediaOperationResponse{}, errMediaOperationNotFound
	}
	var adapterRequest MediaOperationExecutionRequest
	needsProviderCancel, interruptExecution := false, false
	service.assets.referenceMutex.Lock()
	transactionError := service.store.database.WithContext(requestContext).Transaction(func(transaction *gorm.DB) error {
		lock := lockManagedTenantMediaOperation(transaction, operationID, requestTenant.identifier.string())
		if lock.Error != nil {
			return lock.Error
		}
		var record mediaOperationRecord
		if lookupError := transaction.Where("operation_id = ? AND tenant_id = ?", operationID, requestTenant.identifier.string()).First(&record).Error; lookupError != nil {
			return errMediaOperationNotFound
		}
		now := service.store.now()
		switch record.PublicState {
		case MediaOperationStateQueued:
			record.PublicState = MediaOperationStateCancelled
			record.CancellationState = MediaCancellationConfirmed
			record.TerminalAt = &now
			record.UpdatedAt = now
			return service.store.finalizeMediaOperationCancellation(transaction, record, unsupportedMediaUsage(), now)
		case MediaOperationStateRunning:
			if record.CancellationState == MediaCancellationNotRequested || record.CancellationState == MediaCancellationUnsupported {
				record.CancellationState = MediaCancellationRequested
				record.UpdatedAt = now
				if saveError := transaction.Save(&record).Error; saveError != nil {
					return saveError
				}
			}
			// Dispatch reads the requested cancellation in its own transaction.
			if record.ProviderExecutionState == MediaProviderExecutionNotDispatched {
				interruptExecution = true
				return nil
			}
			needsProviderCancel = true
			adapterRequest = service.executionRequestFromRecord(record, nil)
			hosted, err := service.store.hostedMediaRequest(transaction, operationID)
			if err != nil {
				return err
			}
			if hosted != nil {
				requestContext = context.WithValue(requestContext, hostedMediaRequestContextKey{}, *hosted)
				authorize := service.hostedMediaCancellationAuthority(operationID)
				requestContext = context.WithValue(requestContext, hostedMediaAuthorizationContextKey{}, authorize)
				adapterRequest.HTTP.Submission = &hostedMediaHTTPDoer{}
				adapterRequest.HTTP.Status = &hostedMediaHTTPDoer{next: adapterRequest.HTTP.Status, authorize: authorize, role: hostedProviderCancellation}
			}
		}
		return nil
	})
	service.assets.referenceMutex.Unlock()
	if transactionError != nil {
		if errors.Is(transactionError, errMediaOperationNotFound) {
			return mediaOperationResponse{}, errMediaOperationNotFound
		}
		return mediaOperationResponse{}, errMediaOperationStore
	}
	if interrupt, running := service.interrupts.Load(operationID); interruptExecution && running {
		(*interrupt.(*context.CancelCauseFunc))(errMediaOperationCancelledBeforeDispatch)
	}
	if needsProviderCancel {
		var record mediaOperationRecord
		if lookupError := service.store.database.WithContext(requestContext).Where("operation_id = ? AND tenant_id = ?", operationID, requestTenant.identifier.string()).First(&record).Error; lookupError != nil {
			return mediaOperationResponse{}, errMediaOperationStore
		}
		adapter := service.adapters[mediaOperationAdapterKey(record.Capability, record.Provider, record.Model)]
		if adapter == nil {
			return mediaOperationResponse{}, errMediaOperationUnavailable
		}
		result := adapter.Cancel(requestContext, adapterRequest)
		if result.State == MediaCancellationConfirmed {
			service.assets.referenceMutex.Lock()
			confirmationError := service.store.database.WithContext(requestContext).Transaction(func(transaction *gorm.DB) error {
				if err := lockManagedTenantMediaOperation(transaction, operationID, requestTenant.identifier.string()).Error; err != nil {
					return err
				}
				var current mediaOperationRecord
				if lookupError := transaction.Where("operation_id = ? AND tenant_id = ?", operationID, requestTenant.identifier.string()).First(&current).Error; lookupError != nil {
					return lookupError
				}
				if current.PublicState != MediaOperationStateRunning {
					return nil
				}
				now := service.store.now()
				current.CancellationState = MediaCancellationConfirmed
				current.PublicState = MediaOperationStateCancelled
				current.TerminalAt = &now
				current.UpdatedAt = now
				usage := unsupportedMediaUsage()
				if result.usage != nil {
					usage = *result.usage
				}
				return service.store.finalizeMediaOperationCancellation(transaction, current, usage, now)
			})
			service.assets.referenceMutex.Unlock()
			if confirmationError != nil {
				return mediaOperationResponse{}, errMediaOperationStore
			}
		} else if result.State != MediaCancellationRequested {
			now := service.store.now()
			if updateError := service.store.database.WithContext(requestContext).Model(&mediaOperationRecord{}).Where("operation_id = ? AND tenant_id = ? AND public_state = ?", operationID, requestTenant.identifier.string(), MediaOperationStateRunning).Updates(map[string]any{"cancellation_state": MediaCancellationUnsupported, "updated_at": now}).Error; updateError != nil {
				return mediaOperationResponse{}, errMediaOperationStore
			}
		}
	}
	return service.store.publicResponse(requestContext, requestTenant.identifier.string(), operationID)
}

func (store *mediaOperationStore) finalizeMediaOperationCancellation(transaction *gorm.DB, record mediaOperationRecord, usage journalUsageEvidenceInput, now time.Time) error {
	if saveError := transaction.Save(&record).Error; saveError != nil {
		return saveError
	}
	if referenceError := transaction.Model(&mediaOperationAssetReferenceRecord{}).Where("operation_id = ? AND role = ?", record.OperationID, "input").Update("active", false).Error; referenceError != nil {
		return referenceError
	}
	if usageError := deliverMediaOperationUsage(transaction, record, now); usageError != nil {
		return usageError
	}
	if err := store.finishHostedMedia(transaction, record, usage, now); err != nil {
		return err
	}
	return transaction.Where("operation_id = ?", record.OperationID).Delete(&mediaOperationClaimRecord{}).Error
}

func (store *mediaOperationStore) publicResponse(requestContext context.Context, tenantID string, operationID string) (mediaOperationResponse, error) {
	if !mediaOperationIdentifierPattern.MatchString(operationID) {
		return mediaOperationResponse{}, errMediaOperationNotFound
	}
	var record mediaOperationRecord
	if lookupError := store.database.WithContext(requestContext).Where(map[string]any{"operation_id": operationID, "tenant_id": tenantID}).First(&record).Error; lookupError != nil {
		var tombstone mediaOperationTombstoneRecord
		if tombstoneError := store.database.WithContext(requestContext).Where(map[string]any{"operation_id": operationID, "tenant_id": tenantID}).First(&tombstone).Error; tombstoneError == nil {
			return mediaOperationResponse{}, mediaOperationExpiredError{operationID: tombstone.OperationID, state: tombstone.TerminalState}
		}
		return mediaOperationResponse{}, errMediaOperationNotFound
	}
	readable, readError := store.canReadOperation(requestContext, record)
	if readError != nil {
		return mediaOperationResponse{}, readError
	}
	if !readable {
		return mediaOperationResponse{}, errMediaOperationNotFound
	}
	var references []mediaOperationAssetReferenceRecord
	if referenceError := store.database.WithContext(requestContext).Where(map[string]any{"operation_id": operationID, "role": "output"}).Order(clause.OrderByColumn{Column: clause.Column{Name: "ordinal"}}).Find(&references).Error; referenceError != nil {
		return mediaOperationResponse{}, errMediaOperationStore
	}
	outputs := make([]mediaOperationOutputResponse, 0, len(references))
	for _, reference := range references {
		outputs = append(outputs, mediaOperationOutputResponse{AssetID: reference.AssetID, MIMEType: reference.MIMEType, SizeBytes: reference.SizeBytes, Ordinal: reference.Ordinal})
	}
	response := mediaOperationResponse{
		OperationID: record.OperationID, Capability: record.Capability, Provider: record.Provider, Model: record.Model,
		PreviousOperationID: record.ParentOperationID,
		CatalogRevision:     record.CatalogRevision, State: record.PublicState, CancellationState: record.CancellationState,
		Outputs: outputs, Cost: mediaOperationCostEvidence{Available: false, Reason: "exact_price_unavailable"},
		AcceptedAt: record.AcceptedAt, UpdatedAt: record.UpdatedAt, DeadlineAt: record.DeadlineAt,
	}
	partials, partialError := store.partialResponses(requestContext, operationID)
	if partialError != nil {
		return mediaOperationResponse{}, errMediaOperationStore
	}
	response.PartialOutputs = partials
	if record.PublicErrorCode != "" {
		response.Error = &mediaOperationErrorResponse{Code: record.PublicErrorCode, ModerationCategories: record.ModerationCategories}
	}
	return response, nil
}

func (service *mediaOperationService) enqueue(operationID string) {
	if _, loaded := service.queued.LoadOrStore(operationID, struct{}{}); loaded {
		return
	}
	queue := service.queue
	if service.dictatorQueue != nil {
		var record mediaOperationRecord
		if queryError := service.store.database.Select("provider", "model", "capability").First(&record, "operation_id = ?", operationID).Error; queryError != nil {
			service.queued.Delete(operationID)
			service.reportMaintenanceError(mediaMaintenanceSelectQueue, operationID, queryError)
			return
		}
		if service.dictatorRoutes[mediaOperationAdapterKey(record.Capability, record.Provider, record.Model)] {
			queue = service.dictatorQueue
		}
	}
	select {
	case queue <- operationID:
	default:
		service.queued.Delete(operationID)
	}
}

func (service *mediaOperationService) resumeOutstanding() {
	var records []mediaOperationRecord
	if queryError := service.store.database.Where("public_state IN ? AND NOT EXISTS (SELECT 1 FROM media_operation_claim_records WHERE media_operation_claim_records.operation_id = media_operation_records.operation_id AND expires_at > ?)", []string{MediaOperationStateQueued, MediaOperationStateRunning}, service.store.now()).Find(&records).Error; queryError != nil {
		service.reportMaintenanceError(mediaMaintenanceResume, "", queryError)
		return
	}
	for _, record := range records {
		service.enqueue(record.OperationID)
	}
}

func (service *mediaOperationService) runMaintenance() {
	ticker := time.NewTicker(service.claimRenewal)
	defer ticker.Stop()
	for {
		select {
		case <-service.workerContext.Done():
			return
		case <-ticker.C:
			service.deliverPendingUsage()
			service.expireTerminalData()
			service.resumeOutstanding()
		}
	}
}

type mediaMaintenancePhase string

const (
	mediaMaintenanceSelectQueue   mediaMaintenancePhase = "select_queue"
	mediaMaintenanceResume        mediaMaintenancePhase = "resume_outstanding"
	mediaMaintenanceScanUsage     mediaMaintenancePhase = "scan_usage"
	mediaMaintenanceScanRetention mediaMaintenancePhase = "scan_retention"
	mediaMaintenanceDeliverUsage  mediaMaintenancePhase = "deliver_usage"
	mediaMaintenanceExpire        mediaMaintenancePhase = "expire_terminal_data"
)

func (service *mediaOperationService) reportMaintenanceError(phase mediaMaintenancePhase, operationID string, err error) {
	service.logger.Errorw("media operation maintenance failed", "phase", string(phase), "operation_id", operationID, "error", fmt.Errorf("%s: %w", phase, err))
}

// launchOperations holds the queued entry until the operation goroutine ends, so
// one process runs at most one goroutine for each operation.
func (service *mediaOperationService) launchOperations() {
	for {
		select {
		case <-service.workerContext.Done():
			return
		case operationID := <-service.queue:
			if service.workerContext.Err() != nil {
				return
			}
			service.workers.Go(func() {
				defer service.queued.Delete(operationID)
				service.runOperation(newMediaOperationIdentifier(), operationID)
			})
		}
	}
}

func (service *mediaOperationService) runWorker(workerID string, queue <-chan string) {
	for {
		select {
		case <-service.workerContext.Done():
			return
		case operationID, open := <-queue:
			if !open || service.workerContext.Err() != nil {
				return
			}
			service.queued.Delete(operationID)
			service.runOperation(workerID, operationID)
		}
	}
}

func (service *mediaOperationService) runOperation(workerID string, operationID string) {
	if err := service.executeOperation(workerID, operationID); err != nil {
		service.logger.Errorw("media operation worker failed", "worker_id", workerID, "operation_id", operationID, "error", err)
	}
}

func (service *mediaOperationService) executeOperation(workerID string, operationID string) error {
	// The interrupt is registered before the claim, so a cancellation that sees
	// the claimed operation also reaches its execution.
	operationContext, interrupt := context.WithCancelCause(service.workerContext)
	defer interrupt(nil)
	registration := &interrupt
	service.interrupts.Store(operationID, registration)
	defer service.interrupts.CompareAndDelete(operationID, registration)
	record, generation, recoverOperation, claimError := service.claim(workerID, operationID)
	if errors.Is(claimError, gorm.ErrRecordNotFound) {
		return nil
	}
	if claimError != nil {
		return fmt.Errorf("claim media operation %s: %w", operationID, claimError)
	}
	adapter := service.adapters[mediaOperationAdapterKey(record.Capability, record.Provider, record.Model)]
	if adapter == nil || !service.store.higgs.canExecute(record, false) {
		state := MediaOperationStateFailed
		if recoverOperation {
			state = MediaOperationStateUncertain
		}
		return errors.Join(errMediaOperationUnavailable, service.finish(operationID, generation, MediaOperationExecutionResult{State: state, ErrorCode: errMediaOperationUnavailable.Error()}))
	}
	requestContext, cancel := context.WithDeadline(operationContext, record.DeadlineAt)
	defer cancel()
	hosted, authorityError := service.store.hostedMediaRequest(service.store.database.WithContext(requestContext), record.OperationID)
	if authorityError == nil && hosted != nil {
		requestContext = context.WithValue(requestContext, hostedMediaRequestContextKey{}, *hosted)
	}
	var currentReference string
	credential, deploymentOwned := adapter.(MediaOperationDeploymentCredential)
	tenantAuthority := hosted == nil && !deploymentOwned
	if hosted != nil {
		currentReference = mediaJournalCredentialReference(*hosted)
	} else if authorityError != nil {
		currentReference = ""
	} else if deploymentOwned {
		currentReference = credential.MediaOperationCredentialReference()
	} else {
		currentReference, authorityError = service.store.credentialReference(requestContext, record.TenantID, providerID(record.Provider))
	}
	if authorityError != nil && !recoverOperation && requestContext.Err() != nil {
		// Shutdown, cancellation, or the deadline interrupted the authority read.
		return service.finishUndispatched(requestContext, record, generation, MediaOperationExecutionResult{State: MediaOperationStateFailed, ErrorCode: errMediaOperationUnavailable.Error()}, nil)
	}
	if authorityError != nil || currentReference == "" || currentReference != record.CredentialReference || !service.store.higgs.canExecute(record, !tenantAuthority) {
		state := MediaOperationStateFailed
		if recoverOperation {
			state = MediaOperationStateUncertain
		}
		return fmt.Errorf("resolve media authority for operation %s: %w", operationID, errors.Join(authorityError, errMediaOperationUnavailable, service.finish(operationID, generation, MediaOperationExecutionResult{State: state, ErrorCode: errMediaOperationUnavailable.Error()})))
	}
	if !recoverOperation && record.CancellationState == MediaCancellationRequested {
		return service.finish(operationID, generation, MediaOperationExecutionResult{State: MediaOperationStateCancelled})
	}
	gate := &upstreamDispatchGate{dispatched: recoverOperation, transition: func() error {
		return service.markDispatched(operationID, generation, record, tenantAuthority)
	}}
	request := service.executionRequestFromRecord(record, gate)
	var fileAuthority hostedMediaAuthorize
	if hosted != nil {
		var submissionRole hostedProviderRole
		if !recoverOperation {
			submissionRole = hostedProviderGeneration
		}
		authority := &hostedMediaDispatchAuthority{service: service, operationID: operationID, generation: generation, submissionRole: submissionRole}
		authorize := hostedMediaAuthorize(authority.authorize)
		requestContext = context.WithValue(requestContext, hostedMediaAuthorizationContextKey{}, authorize)
		request.HTTP.Submission = &hostedMediaHTTPDoer{next: request.HTTP.Submission, authorize: authorize, role: hostedProviderGeneration}
		request.HTTP.Status = &hostedMediaHTTPDoer{next: request.HTTP.Status, authorize: authorize, role: hostedProviderObservation}
		request.HTTP.Transfer = &hostedMediaHTTPDoer{next: request.HTTP.Transfer, authorize: authorize, role: hostedProviderAuxiliary}
		fileAuthority = authorize
		request.recordUsage = func(input journalUsageEvidenceInput) error {
			return service.reportPersistenceFailure(operationID, "observe_usage", service.observeHostedMediaUsage(requestContext, operationID, generation, input))
		}
		requestContext = context.WithValue(requestContext, hostedMediaUsageContextKey{}, request.recordUsage)
	}
	if record.Capability == llmproxycontract.MediaCapabilityImageEdit && !recoverOperation {
		request.HTTP.filePreparation = &mediaImageFileTransport{service: service, record: record, generation: generation, hosted: fileAuthority}
	}
	request.PersistProviderReceipt = func(receipt MediaOperationProviderReceipt) error {
		return service.reportPersistenceFailure(operationID, "persist_provider_handle", service.persistProviderReceipt(operationID, generation, receipt))
	}
	request.PublishPartial = func(output MediaOperationPartialOutput) error {
		return service.reportPersistenceFailure(operationID, "publish_preview", service.publishPartial(operationID, generation, output))
	}
	var result MediaOperationExecutionResult
	if recoverOperation {
		result = service.runWithClaimRenewal(requestContext, operationID, generation, func() MediaOperationExecutionResult {
			return adapter.Recover(requestContext, request)
		})
	} else {
		result = service.runWithClaimRenewal(requestContext, operationID, generation, func() MediaOperationExecutionResult {
			return adapter.Execute(requestContext, request)
		})
		undispatched, failure := gate.seal()
		if request.HTTP.filePreparation != nil {
			request.HTTP.filePreparation.release(requestContext)
		}
		if undispatched {
			return service.finishUndispatched(requestContext, record, generation, result, failure)
		}
	}
	if service.workerContext.Err() != nil {
		if recovery, supported := adapter.(mediaOperationShutdownRecovery); supported {
			retained, err := service.retainShutdownRecovery(operationID, generation, recovery)
			if err != nil || retained {
				return err
			}
		}
	}
	service.logImageFailure(record, result)
	return service.finish(operationID, generation, result)
}

// finishUndispatched settles an operation whose provider received no request.
// Shutdown returns it to the queue. Its deadline fails it with a dedicated code.
func (service *mediaOperationService) finishUndispatched(requestContext context.Context, record mediaOperationRecord, generation uint64, result MediaOperationExecutionResult, failure error) error {
	operationID := record.OperationID
	switch {
	case errors.Is(failure, errMediaOperationCancelledBeforeDispatch) || errors.Is(context.Cause(requestContext), errMediaOperationCancelledBeforeDispatch):
		result = MediaOperationExecutionResult{State: MediaOperationStateCancelled}
	case failure != nil:
		return fmt.Errorf("dispatch media operation %s: %w", operationID, errors.Join(failure, service.finish(operationID, generation, MediaOperationExecutionResult{State: MediaOperationStateFailed, ErrorCode: errMediaOperationUnavailable.Error()})))
	case service.workerContext.Err() != nil:
		return service.requeueUndispatched(record, generation)
	case errors.Is(requestContext.Err(), context.DeadlineExceeded):
		result = MediaOperationExecutionResult{State: MediaOperationStateFailed, ErrorCode: llmproxycontract.ErrorCodeMediaOperationNotStarted}
	case result.State == MediaOperationStateUncertain:
		result = MediaOperationExecutionResult{State: MediaOperationStateFailed, ErrorCode: errMediaOperationUnavailable.Error()}
	}
	return service.finish(operationID, generation, result)
}

// requeueUndispatched expires the claim and keeps its generation, so the next
// claim fences this worker.
func (service *mediaOperationService) requeueUndispatched(record mediaOperationRecord, generation uint64) error {
	operationID := record.OperationID
	now := service.store.now()
	return service.store.database.Transaction(func(transaction *gorm.DB) error {
		if err := lockMediaOperationClaim(transaction, operationID, generation, now); err != nil {
			return err
		}
		result := transaction.Model(&mediaOperationRecord{}).
			Where("operation_id = ? AND public_state = ? AND provider_execution_state = ?", operationID, MediaOperationStateRunning, MediaProviderExecutionNotDispatched).
			Updates(map[string]any{"public_state": MediaOperationStateQueued, "updated_at": now})
		if result.Error != nil {
			return fmt.Errorf("requeue media operation %s: %w", operationID, result.Error)
		}
		if result.RowsAffected != 1 {
			return errMediaOperationStore
		}
		if err := transaction.Model(&mediaOperationClaimRecord{}).Where("operation_id = ? AND generation = ?", operationID, generation).Update("expires_at", now).Error; err != nil {
			return fmt.Errorf("release requeued claim for operation %s: %w", operationID, err)
		}
		return service.store.releaseMediaJournalClaim(transaction, record, now)
	})
}

func (service *mediaOperationService) retainShutdownRecovery(operationID string, generation uint64, recovery mediaOperationShutdownRecovery) (bool, error) {
	now := service.store.now()
	retained := false
	err := service.store.database.Transaction(func(transaction *gorm.DB) error {
		if err := lockMediaOperationClaim(transaction, operationID, generation, now); err != nil {
			return err
		}
		var record mediaOperationRecord
		if err := transaction.Where("operation_id = ?", operationID).First(&record).Error; err != nil {
			return fmt.Errorf("read shutdown receipt for operation %s: %w", operationID, err)
		}
		if !recovery.canRecoverAfterShutdown(record.ExecutionBinding, record.ProviderHandle) {
			return nil
		}
		if err := transaction.Model(&mediaOperationClaimRecord{}).Where("operation_id = ? AND generation = ?", operationID, generation).Update("expires_at", now).Error; err != nil {
			return fmt.Errorf("release shutdown claim for operation %s: %w", operationID, err)
		}
		if err := service.store.bindMediaJournalClaim(transaction, mediaOperationClaimRecord{OperationID: operationID, Generation: generation, ExpiresAt: now}, now); err != nil {
			return err
		}
		retained = true
		return nil
	})
	return retained, err
}

func (service *mediaOperationService) reportPersistenceFailure(operationID, phase string, err error) error {
	if err != nil {
		service.logger.Errorw("media operation persistence failed", "operation_id", operationID, "phase", phase, "error", err)
	}
	return err
}

func (service *mediaOperationService) persistProviderReceipt(operationID string, generation uint64, receipt MediaOperationProviderReceipt) error {
	receipt.Handle = strings.TrimSpace(receipt.Handle)
	if receipt.Handle == "" {
		return errMediaOperationStore
	}
	now := service.store.now()
	return service.store.database.Transaction(func(transaction *gorm.DB) error {
		if err := lockMediaOperationClaim(transaction, operationID, generation, now); err != nil {
			return err
		}
		result := transaction.Model(&mediaOperationRecord{}).
			Where("operation_id = ? AND public_state = ? AND provider_execution_state = ?", operationID, MediaOperationStateRunning, MediaProviderExecutionDispatched).
			Updates(map[string]any{"provider_handle": receipt.Handle, "updated_at": now})
		if result.Error != nil {
			return fmt.Errorf("persist provider handle for operation %s: %w", operationID, result.Error)
		}
		if result.RowsAffected != 1 {
			return errMediaOperationStore
		}
		request, err := service.store.hostedMediaRequest(transaction, operationID)
		if err != nil || request == nil || receipt.RequestID == "" {
			return err
		}
		var attempt managedJournalAttemptRecord
		if err := transaction.Where("request_id = ? AND state = ?", request.ID, journalAttemptDispatched).First(&attempt).Error; err != nil {
			return fmt.Errorf("read media attempt for request %s: %w", request.ID, err)
		}
		journal := &gormManagedTenantDatabase{database: transaction}
		claim := journalWorkerClaim{requestID: request.ID, owner: mediaJournalWorkerToken(operationID, generation), now: now}
		return journal.bindJournalProviderRequest(transaction.Statement.Context, claim, attempt.ID, receipt.RequestID)
	})
}

func (service *mediaOperationService) runWithClaimRenewal(requestContext context.Context, operationID string, generation uint64, execute func() MediaOperationExecutionResult) MediaOperationExecutionResult {
	resultChannel := make(chan MediaOperationExecutionResult, 1)
	service.workers.Go(func() { resultChannel <- execute() })
	ticker := time.NewTicker(service.claimRenewal)
	defer ticker.Stop()
	var result MediaOperationExecutionResult
waiting:
	for {
		select {
		case result = <-resultChannel:
			break waiting
		case <-requestContext.Done():
			break waiting
		case <-ticker.C:
			if err := service.reportPersistenceFailure(operationID, "renew_claim", service.renewMediaClaim(operationID, generation)); err != nil {
				return MediaOperationExecutionResult{State: MediaOperationStateUncertain, ErrorCode: "worker_claim_lost"}
			}
		}
	}
	if err := requestContext.Err(); err != nil {
		return interruptedMediaExecution(err)
	}
	return result
}

func interruptedMediaExecution(err error) MediaOperationExecutionResult {
	code := "operation_deadline_exceeded"
	if errors.Is(err, context.Canceled) {
		code = llmproxycontract.ErrorCodeMediaWorkerShutdown
	}
	return MediaOperationExecutionResult{State: MediaOperationStateUncertain, ErrorCode: code}
}

func (service *mediaOperationService) claim(workerID string, operationID string) (mediaOperationRecord, uint64, bool, error) {
	var record mediaOperationRecord
	var generation uint64
	recoverOperation := false
	now := service.store.now()
	transactionError := service.store.database.Transaction(func(transaction *gorm.DB) error {
		lock := lockManagedActiveMediaOperation(transaction, operationID)
		if lock.Error != nil {
			return lock.Error
		}
		if lock.RowsAffected != 1 {
			return gorm.ErrRecordNotFound
		}
		if lookupError := readManagedMediaOperationForUpdate(transaction, operationID, &record); lookupError != nil {
			return lookupError
		}
		var claim mediaOperationClaimRecord
		claimError := transaction.First(&claim, "operation_id = ?", operationID).Error
		if claimError == nil && claim.ExpiresAt.After(now) {
			return gorm.ErrRecordNotFound
		}
		if claimError != nil && !errors.Is(claimError, gorm.ErrRecordNotFound) {
			return claimError
		}
		generation = claim.Generation + 1
		claim = mediaOperationClaimRecord{OperationID: operationID, WorkerID: workerID, Generation: generation, ExpiresAt: now.Add(service.claimLifetime)}
		if saveError := transaction.Save(&claim).Error; saveError != nil {
			return saveError
		}
		if err := service.store.bindMediaJournalClaim(transaction, claim, now); err != nil {
			return err
		}
		recoverOperation = record.ProviderExecutionState == MediaProviderExecutionDispatched
		if record.PublicState == MediaOperationStateQueued {
			record.PublicState = MediaOperationStateRunning
			record.DispatchToken = operationID
			record.UpdatedAt = now
			if saveError := transaction.Save(&record).Error; saveError != nil {
				return saveError
			}
		}
		return nil
	})
	return record, generation, recoverOperation, transactionError
}

// Temporary file uploads and paid dispatch check the same claim, cancellation,
// execution binding and current tenant connection after upstream admission.
func checkMediaDispatchState(transaction *gorm.DB, operationID string, generation uint64, claimed mediaOperationRecord, now time.Time) error {
	if err := lockMediaOperationClaim(transaction, operationID, generation, now); err != nil {
		return err
	}
	var current mediaOperationRecord
	if err := transaction.Select("cancellation_state", "execution_binding", "higgs_analysis").First(&current, &mediaOperationRecord{OperationID: operationID}).Error; err != nil {
		return fmt.Errorf("read dispatch state for operation %s: %w", operationID, err)
	}
	if current.CancellationState == MediaCancellationRequested {
		return errMediaOperationCancelledBeforeDispatch
	}
	if current.ExecutionBinding != claimed.ExecutionBinding || current.HiggsAnalysis != claimed.HiggsAnalysis {
		return fmt.Errorf("dispatch media operation %s: execution binding changed: %w", operationID, errMediaOperationUnavailable)
	}
	return nil
}

func checkMediaDispatchCredential(transaction *gorm.DB, claimed mediaOperationRecord) error {
	operationID := claimed.OperationID
	reference, err := (&mediaOperationStore{database: transaction}).credentialReference(transaction.Statement.Context, claimed.TenantID, providerID(claimed.Provider))
	if err != nil {
		return fmt.Errorf("resolve dispatch authority for operation %s: %w", operationID, err)
	}
	if reference != claimed.CredentialReference {
		return fmt.Errorf("dispatch media operation %s: credential changed: %w", operationID, errMediaOperationUnavailable)
	}
	return nil
}

// markDispatched records provider dispatch intent and any hosted funds
// reservation. An operation can wait for upstream admission after its claim,
// so dispatch rechecks cancellation, the claimed execution binding, and a
// tenant connection's current version. Hosted requests authorize each
// provider request separately.
func (service *mediaOperationService) markDispatched(operationID string, generation uint64, claimed mediaOperationRecord, tenantAuthority bool) error {
	now := service.store.now()
	return service.store.database.Transaction(func(transaction *gorm.DB) error {
		if err := checkMediaDispatchState(transaction, operationID, generation, claimed, now); err != nil {
			return err
		}
		if !service.store.higgs.canExecute(claimed, !tenantAuthority) {
			return errMediaOperationUnavailable
		}
		if err := service.dispatchHostedMedia(transaction, claimed, generation, now); err != nil {
			return err
		}
		result := transaction.Model(&mediaOperationRecord{}).
			Where(&mediaOperationRecord{OperationID: operationID, PublicState: MediaOperationStateRunning, ProviderExecutionState: MediaProviderExecutionNotDispatched}).
			Updates(map[string]any{"provider_execution_state": MediaProviderExecutionDispatched, "dispatch_token": claimed.DispatchToken, "updated_at": now})
		if result.Error != nil {
			return fmt.Errorf("persist dispatch for operation %s: %w", operationID, result.Error)
		}
		if result.RowsAffected != 1 {
			return errMediaOperationStore
		}
		// The connection check follows the dispatch write, so it reads the
		// connection version that this dispatch commits with.
		if tenantAuthority {
			return checkMediaDispatchCredential(transaction, claimed)
		}
		return nil
	})
}

func (service *mediaOperationService) finish(operationID string, generation uint64, result MediaOperationExecutionResult) error {
	publicState := result.State
	providerState := MediaProviderExecutionUncertain
	publicError := callerSafeMediaOperationError(result.ErrorCode)
	switch publicState {
	case MediaOperationStateSucceeded:
		providerState = MediaProviderExecutionSucceeded
		publicError = ""
	case MediaOperationStateFailed:
		providerState = MediaProviderExecutionFailed
		if publicError == "" {
			publicError = "provider_error"
		}
	case MediaOperationStateCancelled:
		providerState = MediaProviderExecutionCancelled
		publicError = ""
	default:
		publicState = MediaOperationStateUncertain
		providerState = MediaProviderExecutionUncertain
		if publicError == "" {
			publicError = "provider_outcome_unknown"
		}
	}
	if publicState == MediaOperationStateSucceeded && !service.validOutputs(result.Outputs, result.Voice) {
		publicState = MediaOperationStateFailed
		providerState = MediaProviderExecutionSucceeded
		publicError = "provider_result_invalid"
	}
	now := service.store.now()
	service.assets.referenceMutex.Lock()
	defer service.assets.referenceMutex.Unlock()
	err := service.store.database.Transaction(func(transaction *gorm.DB) error {
		if err := lockMediaOperationClaim(transaction, operationID, generation, now); err != nil {
			return err
		}
		var claim mediaOperationClaimRecord
		if claimError := transaction.First(&claim, "operation_id = ? AND generation = ?", operationID, generation).Error; claimError != nil {
			return claimError
		}
		var record mediaOperationRecord
		if recordError := transaction.First(&record, "operation_id = ? AND public_state = ?", operationID, MediaOperationStateRunning).Error; recordError != nil {
			return recordError
		}
		if publicState == MediaOperationStateSucceeded {
			requestTenant := tenant{identifier: tenantID(record.TenantID)}
			outputs := append([]MediaOperationOutput(nil), result.Outputs...)
			if result.avatar != nil {
				if err := service.reportPersistenceFailure(operationID, "persist_avatar", transaction.Create(result.avatar).Error); err != nil {
					publicState = MediaOperationStateUncertain
					providerState = MediaProviderExecutionSucceeded
					publicError = "provider_result_invalid"
				}
			}
			if result.dictionary != nil {
				if err := service.reportPersistenceFailure(operationID, "persist_dictionary", transaction.Create(result.dictionary).Error); err != nil {
					publicState = MediaOperationStateUncertain
					providerState = MediaProviderExecutionSucceeded
					publicError = "provider_result_invalid"
				}
			}
			if result.Voice != nil {
				if record.Capability != llmproxycontract.MediaCapabilityAudioVoiceExtract {
					publicState = MediaOperationStateFailed
					providerState = MediaProviderExecutionSucceeded
					publicError = "provider_result_invalid"
				} else {
					voice, voiceError := persistMediaVoice(transaction, record.TenantID, record.Provider, *result.Voice, now)
					if service.reportPersistenceFailure(operationID, "persist_voice", voiceError) != nil {
						publicState = MediaOperationStateFailed
						providerState = MediaProviderExecutionSucceeded
						publicError = "provider_result_invalid"
					} else {
						voiceJSON, _ := json.Marshal(voice)
						outputs = append(outputs, MediaOperationOutput{MIMEType: "application/json", Data: voiceJSON})
					}
				}
			}
			for outputIndex, output := range outputs {
				if publicState != MediaOperationStateSucceeded {
					break
				}
				metadata, outputError := service.assets.publish(requestTenant, strings.ToLower(strings.TrimSpace(output.MIMEType)), bytes.NewReader(output.Data), service.store.higgs.assetOrigin(record))
				if service.reportPersistenceFailure(operationID, "publish_output", outputError) != nil {
					publicState = MediaOperationStateFailed
					providerState = MediaProviderExecutionSucceeded
					publicError = "asset_publication_failed"
					break
				}
				reference := mediaOperationAssetReferenceRecord{OperationID: operationID, Role: "output", Ordinal: outputIndex, TenantID: record.TenantID, AssetID: metadata.AssetID, MIMEType: metadata.MIMEType, SizeBytes: metadata.SizeBytes, Active: true, CreatedAt: now}
				if referenceError := transaction.Create(&reference).Error; referenceError != nil {
					return referenceError
				}
			}
		}
		record.PublicState = publicState
		record.ProviderExecutionState = providerState
		if publicState == MediaOperationStateCancelled {
			record.CancellationState = MediaCancellationConfirmed
		}
		if providerHandle := strings.TrimSpace(result.ProviderHandle); providerHandle != "" {
			record.ProviderHandle = providerHandle
		}
		record.PublicErrorCode = publicError
		record.ModerationCategories = result.imageFailure.publicCategories(publicError)
		record.TerminalAt = &now
		record.UpdatedAt = now
		if saveError := transaction.Save(&record).Error; saveError != nil {
			return saveError
		}
		if publicState != MediaOperationStateUncertain {
			if referenceError := transaction.Model(&mediaOperationAssetReferenceRecord{}).Where("operation_id = ? AND role = ?", operationID, "input").Update("active", false).Error; referenceError != nil {
				return referenceError
			}
		}
		if usageError := deliverMediaOperationUsage(transaction, record, now); usageError != nil {
			return usageError
		}
		if err := service.store.finishHostedMedia(transaction, record, unsupportedMediaUsage(), now); err != nil {
			return err
		}
		return transaction.Delete(&claim).Error
	})
	if err != nil {
		return fmt.Errorf("finish media operation %s: %w", operationID, err)
	}
	return nil
}

func (service *mediaOperationService) validOutputs(outputs []MediaOperationOutput, voice *MediaVoiceProviderRecord) bool {
	if len(outputs) == 0 && voice == nil {
		return false
	}
	for _, output := range outputs {
		if !supportedTenantAssetMIME(strings.ToLower(strings.TrimSpace(output.MIMEType))) || len(output.Data) == 0 || int64(len(output.Data)) > service.assets.maxAssetBytes {
			return false
		}
	}
	return true
}

func (service *mediaOperationService) deliverPendingUsage() {
	var records []mediaOperationRecord
	if queryError := service.store.database.Where("public_state IN ? AND operation_id NOT IN (SELECT operation_id FROM media_operation_usage_delivery_records)", []string{MediaOperationStateSucceeded, MediaOperationStateFailed, MediaOperationStateCancelled, MediaOperationStateUncertain}).Find(&records).Error; queryError != nil {
		service.reportMaintenanceError(mediaMaintenanceScanUsage, "", queryError)
		return
	}
	for _, record := range records {
		now := service.store.now()
		if err := service.store.database.Transaction(func(transaction *gorm.DB) error {
			return deliverMediaOperationUsage(transaction, record, now)
		}); err != nil {
			service.reportMaintenanceError(mediaMaintenanceDeliverUsage, record.OperationID, err)
		}
	}
}

func (service *mediaOperationService) expireTerminalData() {
	cutoff := service.store.now().Add(-service.terminalRetention)
	var records []mediaOperationRecord
	if queryError := service.store.database.Where("terminal_at IS NOT NULL AND terminal_at <= ? AND public_state != ?", cutoff, MediaOperationStateUncertain).Find(&records).Error; queryError != nil {
		service.reportMaintenanceError(mediaMaintenanceScanRetention, "", queryError)
		return
	}
	for _, record := range records {
		if err := service.store.database.Transaction(func(transaction *gorm.DB) error {
			var retained mediaOperationRecord
			lookupError := readManagedMediaOperationForUpdate(transaction, record.OperationID, &retained)
			if errors.Is(lookupError, gorm.ErrRecordNotFound) {
				return nil
			}
			if lookupError != nil {
				return lookupError
			}
			var activeChildren int64
			if err := transaction.Model(&mediaOperationRecord{}).Where("parent_operation_id = ? AND public_state IN ?", record.OperationID, []string{MediaOperationStateQueued, MediaOperationStateRunning, MediaOperationStateUncertain}).Count(&activeChildren).Error; err != nil {
				return err
			}
			if activeChildren != 0 {
				return nil
			}
			tombstone := mediaOperationTombstoneRecord{
				TenantID: record.TenantID, IdempotencyKeyDigest: record.IdempotencyKeyDigest, IntentDigest: record.IntentDigest,
				OperationID: record.OperationID, TerminalState: record.PublicState, CreatedAt: service.store.now(),
			}
			if createError := transaction.Clauses(clause.OnConflict{DoNothing: true}).Create(&tombstone).Error; createError != nil {
				return createError
			}
			if deleteError := transaction.Where("operation_id = ?", record.OperationID).Delete(&mediaOperationAssetReferenceRecord{}).Error; deleteError != nil {
				return deleteError
			}
			if deleteError := transaction.Where("operation_id = ?", record.OperationID).Delete(&mediaOperationPartialReferenceRecord{}).Error; deleteError != nil {
				return deleteError
			}
			if deleteError := transaction.Where("operation_id = ?", record.OperationID).Delete(&mediaOperationClaimRecord{}).Error; deleteError != nil {
				return deleteError
			}
			return transaction.Delete(&record).Error
		}); err != nil {
			service.reportMaintenanceError(mediaMaintenanceExpire, record.OperationID, err)
		}
	}
}

func deliverMediaOperationUsage(transaction *gorm.DB, record mediaOperationRecord, now time.Time) error {
	var existing int64
	if countError := transaction.Model(&mediaOperationUsageDeliveryRecord{}).Where("operation_id = ?", record.OperationID).Count(&existing).Error; countError != nil {
		return countError
	}
	if existing != 0 {
		return nil
	}
	statusCode := http.StatusBadGateway
	disposition := managedUsageDispositionFailed
	outcomeCode := managedUsageOutcomeUpstreamError
	if record.PublicState == MediaOperationStateSucceeded {
		statusCode = http.StatusOK
		disposition = managedUsageDispositionSucceeded
		outcomeCode = managedUsageOutcomeSuccess
	} else if record.PublicState == MediaOperationStateCancelled {
		statusCode = statusClientClosedRequest
		outcomeCode = managedUsageOutcomeRequestTimeout
	}
	unknownEvidence := measurementEvidence(nil)
	usageEvent := managedUsageEventRecord{
		MeasurementEvidence: &unknownEvidence,
		TenantID:            record.TenantID, Endpoint: usageEndpointMedia, ProviderID: record.Provider, ModelID: record.Model,
		StatusCode: statusCode, Disposition: disposition, OutcomeCode: outcomeCode,
		LatencyMilliseconds: now.Sub(record.AcceptedAt).Milliseconds(), CreatedAt: now,
	}
	if createError := transaction.Create(&usageEvent).Error; createError != nil {
		return createError
	}
	usage := mediaOperationUsageDeliveryRecord{OperationID: record.OperationID, TenantID: record.TenantID, DeliveredAt: &now, CreatedAt: now}
	return transaction.Create(&usage).Error
}

func callerSafeMediaOperationError(errorCode string) string {
	if code := llmproxycontract.DictatorSpeechCode(errorCode); code != "" {
		return code
	}
	switch strings.TrimSpace(errorCode) {
	case llmproxycontract.ErrorCodeImageModerationInput, llmproxycontract.ErrorCodeImageModerationOutput, llmproxycontract.ErrorCodeImageModerationBlocked, llmproxycontract.ErrorCodeImageRequestInvalid,
		"provider_error", "provider_rate_limited", "operation_deadline_exceeded", llmproxycontract.ErrorCodeMediaOperationNotStarted, "provider_outcome_unknown", "worker_claim_lost", llmproxycontract.ErrorCodeMediaWorkerShutdown, "asset_publication_failed", "provider_result_invalid", llmproxycontract.ErrorCodeUsageJournalUnavailable, errMediaOperationUnavailable.Error():
		return strings.TrimSpace(errorCode)
	default:
		return ""
	}
}

func (service *mediaOperationService) executionRequestFromRecord(record mediaOperationRecord, gate *upstreamDispatchGate) MediaOperationExecutionRequest {
	account, _, _ := strings.Cut(record.CredentialReference, ":v")
	if _, deploymentOwned := service.adapters[mediaOperationAdapterKey(record.Capability, record.Provider, record.Model)].(MediaOperationDeploymentCredential); deploymentOwned {
		account = upstreamDeploymentAccountPrefix + record.Provider
	}
	client := func(class upstreamWorkClass) HTTPDoer {
		return scopedUpstreamHTTPDoer{next: service.httpClient, scope: upstreamRequestScope{tenant: record.TenantID, account: account, operationID: record.OperationID, class: class, dispatch: gate}}
	}
	return MediaOperationExecutionRequest{
		dispatch:            gate,
		HTTP:                MediaOperationHTTPClients{Submission: client(upstreamMedia), Status: client(upstreamStatus), Transfer: client(upstreamTransfer)},
		CredentialReference: record.CredentialReference, OperationID: record.OperationID, TenantID: record.TenantID, DispatchToken: record.DispatchToken, Capability: record.Capability,
		Provider: record.Provider, Model: record.Model, Input: append(json.RawMessage(nil), record.NormalizedInput...),
		Controls: append(json.RawMessage(nil), record.NormalizedControls...), ProviderHandle: record.ProviderHandle, ExecutionBinding: record.ExecutionBinding,
	}
}

func catalogOperationForMediaCapability(capability string) string {
	switch capability {
	case llmproxycontract.MediaCapabilityAvatarCreate:
		return ModelOperationAvatarCreation
	case llmproxycontract.MediaCapabilityAvatarVideoGenerate:
		return ModelOperationAvatarVideoGeneration
	case llmproxycontract.MediaCapabilityVideoLipSync:
		return ModelOperationVideoLipSync
	case llmproxycontract.MediaCapabilityVideoTranslate:
		return ModelOperationVideoTranslation
	case llmproxycontract.MediaCapabilityImageGenerate:
		return ModelOperationImageGeneration
	case llmproxycontract.MediaCapabilityImageEdit:
		return ModelOperationImageEditing
	case llmproxycontract.MediaCapabilityVideoGenerate:
		return ModelOperationVideoGeneration
	case llmproxycontract.MediaCapabilityAudioTranscribe:
		return ModelOperationAudioTranscription
	case llmproxycontract.MediaCapabilityAudioDiarize:
		return ModelOperationAudioDiarization
	case llmproxycontract.MediaCapabilityAudioDictionaryCreate:
		return ModelOperationPronunciationDictionaryCreation
	case llmproxycontract.MediaCapabilityAudioAlign:
		return ModelOperationAudioAlignment
	case llmproxycontract.MediaCapabilitySubtitlesCreate:
		return ModelOperationSubtitleCreation
	case llmproxycontract.MediaCapabilityAudioSpeechGenerate:
		return ModelOperationSpeechGeneration
	case llmproxycontract.MediaCapabilityAudioSpeechConvert:
		return ModelOperationSpeechConversion
	case llmproxycontract.MediaCapabilityAudioVoiceExtract:
		return ModelOperationVoiceExtraction
	default:
		return ""
	}
}

func mediaCapabilityForCatalogOperation(operation string) string {
	switch operation {
	case ModelOperationAvatarCreation:
		return llmproxycontract.MediaCapabilityAvatarCreate
	case ModelOperationAvatarVideoGeneration:
		return llmproxycontract.MediaCapabilityAvatarVideoGenerate
	case ModelOperationVideoLipSync:
		return llmproxycontract.MediaCapabilityVideoLipSync
	case ModelOperationVideoTranslation:
		return llmproxycontract.MediaCapabilityVideoTranslate
	case ModelOperationImageGeneration:
		return llmproxycontract.MediaCapabilityImageGenerate
	case ModelOperationImageEditing:
		return llmproxycontract.MediaCapabilityImageEdit
	case ModelOperationVideoGeneration:
		return llmproxycontract.MediaCapabilityVideoGenerate
	case ModelOperationAudioTranscription:
		return llmproxycontract.MediaCapabilityAudioTranscribe
	case ModelOperationAudioDiarization:
		return llmproxycontract.MediaCapabilityAudioDiarize
	case ModelOperationPronunciationDictionaryCreation:
		return llmproxycontract.MediaCapabilityAudioDictionaryCreate
	case ModelOperationAudioAlignment:
		return llmproxycontract.MediaCapabilityAudioAlign
	case ModelOperationSubtitleCreation:
		return llmproxycontract.MediaCapabilitySubtitlesCreate
	case ModelOperationSpeechGeneration:
		return llmproxycontract.MediaCapabilityAudioSpeechGenerate
	case ModelOperationSpeechConversion:
		return llmproxycontract.MediaCapabilityAudioSpeechConvert
	case ModelOperationVoiceExtraction:
		return llmproxycontract.MediaCapabilityAudioVoiceExtract
	default:
		return ""
	}
}

func (store *mediaOperationStore) credentialReference(requestContext context.Context, tenantID string, provider providerID) (string, error) {
	if request, hosted := requestContext.Value(hostedMediaRequestContextKey{}).(managedJournalRequestRecord); hosted {
		if request.TenantID != tenantID || request.Provider != provider.string() {
			return "", errHostedAuthorityDenied
		}
		return mediaJournalCredentialReference(request), nil
	}
	var assignment managedTenantConnectionRecord
	lookupError := store.database.WithContext(requestContext).Preload("Connection").Where(map[string]any{"tenant_id": tenantID, "provider_id": provider.string()}).First(&assignment).Error
	if errors.Is(lookupError, gorm.ErrRecordNotFound) {
		return "", errMediaOperationUnavailable
	}
	if lookupError != nil || assignment.ConnectionID == "" || assignment.Connection.Version == 0 {
		return "", errMediaOperationStore
	}
	return assignment.ConnectionID + ":v" + strconv.FormatUint(assignment.Connection.Version, 10), nil
}

func canonicalJSONObject(rawValue json.RawMessage) (json.RawMessage, error) {
	value, err := decodeMediaJSONObject(rawValue)
	if err != nil {
		return nil, err
	}
	canonical, _ := json.Marshal(value)
	return canonical, nil
}

func decodeMediaJSONObject(rawValue json.RawMessage) (map[string]any, error) {
	if len(rawValue) == 0 {
		rawValue = json.RawMessage(`{}`)
	}
	decoder := json.NewDecoder(bytes.NewReader(rawValue))
	decoder.UseNumber()
	var value map[string]any
	if decodeError := decoder.Decode(&value); decodeError != nil || decoder.Decode(&struct{}{}) != io.EOF || value == nil {
		return nil, errMediaOperationInvalid
	}
	return value, nil
}

func videoGenerationAsset(canonicalInput json.RawMessage) (string, error) {
	input, _ := decodeMediaJSONObject(canonicalInput)
	return llmproxycontract.VideoGenerationAssetID(input)
}

func videoGenerationReferencesMatch(expected string, normalizedInput json.RawMessage, validated MediaOperationValidatedRequest) bool {
	assetID, err := videoGenerationAsset(normalizedInput)
	return err == nil && assetID == expected && validated.ParentOperationID == "" &&
		((expected == "" && len(validated.InputAssetIDs) == 0) ||
			(expected != "" && len(validated.InputAssetIDs) == 1 && validated.InputAssetIDs[0] == expected))
}

func mediaSHA256Hex(value []byte) string {
	digest := sha256.Sum256(value)
	return hex.EncodeToString(digest[:])
}

func newMediaOperationIdentifier() string {
	randomBytes := make([]byte, 16)
	_, _ = rand.Read(randomBytes)
	return "mop_" + hex.EncodeToString(randomBytes)
}

func writeMediaOperationError(ginContext *gin.Context, operationError error) {
	statusCode := http.StatusBadRequest
	code := errMediaOperationInvalid.Error()
	var expired mediaOperationExpiredError
	if errors.As(operationError, &expired) {
		ginContext.JSON(http.StatusGone, mediaOperationExpiredEnvelope{OperationID: expired.operationID, State: expired.state, Error: mediaOperationErrorResponse{Code: errMediaOperationExpired.Error()}})
		return
	}
	switch {
	case errors.Is(operationError, errInsufficientFunds):
		statusCode, code = http.StatusPaymentRequired, errInsufficientFunds.Error()
	case errors.Is(operationError, errFinancialAdmissionUnavailable):
		statusCode, code = http.StatusServiceUnavailable, errFinancialAdmissionUnavailable.Error()
	case errors.Is(operationError, errFinancialAccountSuspended):
		statusCode, code = http.StatusForbidden, errHostedAuthorityDenied.Error()
	case errors.Is(operationError, errMediaOperationUnavailable):
		statusCode, code = http.StatusUnprocessableEntity, errMediaOperationUnavailable.Error()
	case errors.Is(operationError, errMediaOperationNotFound):
		statusCode, code = http.StatusNotFound, errMediaOperationNotFound.Error()
	case errors.Is(operationError, errMediaOperationIntentConflict):
		statusCode, code = http.StatusConflict, errMediaOperationIntentConflict.Error()
	case errors.Is(operationError, errMediaOperationCapacity):
		statusCode, code = http.StatusTooManyRequests, errMediaOperationCapacity.Error()
	case errors.Is(operationError, errMediaOperationStore):
		statusCode, code = http.StatusInternalServerError, errMediaOperationStore.Error()
	}
	response := mediaOperationErrorResponse{Code: code}
	var refusal dictatorSpeechError
	if errors.As(operationError, &refusal) {
		response.ProviderCode = llmproxycontract.DictatorSpeechCode(refusal.Error())
	}
	ginContext.JSON(statusCode, mediaOperationErrorEnvelope{Error: response})
}

// Preparation resolves local catalog, credential, asset and adapter data without
// inserting an operation or admitting a journal request.
func (service *mediaOperationService) prepareNewMediaOperation(requestContext context.Context, requestTenant tenant, payload mediaOperationCreatePayload, canonicalInput, canonicalControls []byte, intentDigest, keyDigest, catalogOperation string) (mediaOperationRecord, MediaOperationValidatedRequest, bool, error) {
	var inputError, controlsError error

	if !service.store.higgs.offers(requestTenant, payload.Provider, payload.Model, payload.Capability) {
		return mediaOperationRecord{}, MediaOperationValidatedRequest{}, false, errMediaOperationUnavailable
	}
	if payload.Model == "" {
		if _, err := service.catalog.ResolveService(payload.Provider, catalogOperation); err != nil {
			return mediaOperationRecord{}, MediaOperationValidatedRequest{}, false, errMediaOperationUnavailable
		}
	} else {
		offering, offeringError := service.catalog.ResolveOffering(payload.Provider, payload.Model)
		if offeringError != nil || !offeringSupportsOperation(offering, catalogOperation) {
			return mediaOperationRecord{}, MediaOperationValidatedRequest{}, false, errMediaOperationUnavailable
		}
	}
	provider, providerError := service.providers.forTenant(requestTenant).resolveProvider(payload.Provider, "")
	if providerError != nil {
		return mediaOperationRecord{}, MediaOperationValidatedRequest{}, false, errMediaOperationUnavailable
	}
	adapter := service.adapters[mediaOperationAdapterKey(payload.Capability, payload.Provider, payload.Model)]
	if adapter == nil || !service.mediaOperationCredentialAvailable(requestTenant, provider, adapter) {
		return mediaOperationRecord{}, MediaOperationValidatedRequest{}, false, errMediaOperationUnavailable
	}
	var credentialVersionReference string
	var credentialError error
	validationContext := requestContext
	hosted := requestTenant.providerSettings[provider.identifier].hostedGrantID != ""
	if hosted {
		validationContext, credentialVersionReference, credentialError = service.hostedMediaValidationContext(requestContext, requestTenant, payload)
	} else {
		credentialVersionReference, credentialError = service.mediaOperationCredentialReference(requestContext, requestTenant, provider, adapter)
	}
	if credentialError != nil {
		return mediaOperationRecord{}, MediaOperationValidatedRequest{}, false, credentialError
	}
	var videoAssetID string
	if payload.Capability == llmproxycontract.MediaCapabilityVideoGenerate {
		var err error
		videoAssetID, err = videoGenerationAsset(canonicalInput)
		if err != nil {
			return mediaOperationRecord{}, MediaOperationValidatedRequest{}, false, errMediaOperationInvalid
		}
	}
	validated, validationError := adapter.Validate(validationContext, MediaOperationAdapterRequest{TenantID: requestTenant.identifier.string(), CredentialReference: credentialVersionReference, Capability: payload.Capability, Provider: payload.Provider, Model: payload.Model, Input: canonicalInput, Controls: canonicalControls})
	if validationError != nil {
		var refusal dictatorSpeechError
		if errors.As(validationError, &refusal) {
			return mediaOperationRecord{}, MediaOperationValidatedRequest{}, false, refusal
		}
		return mediaOperationRecord{}, MediaOperationValidatedRequest{}, false, errMediaOperationInvalid
	}
	canonicalInput, inputError = canonicalJSONObject(validated.Input)
	canonicalControls, controlsError = canonicalJSONObject(validated.Controls)
	if inputError != nil || controlsError != nil {
		return mediaOperationRecord{}, MediaOperationValidatedRequest{}, false, errMediaOperationInvalid
	}
	if payload.Capability == llmproxycontract.MediaCapabilityVideoGenerate && !videoGenerationReferencesMatch(videoAssetID, canonicalInput, validated) {
		return mediaOperationRecord{}, MediaOperationValidatedRequest{}, false, errMediaOperationInvalid
	}
	now := service.store.now()
	record := mediaOperationRecord{
		OperationID: newMediaOperationIdentifier(), TenantID: requestTenant.identifier.string(), IdempotencyKeyDigest: keyDigest,
		IntentDigest: intentDigest, Capability: payload.Capability, CatalogOperation: catalogOperation,
		Provider: payload.Provider, Model: payload.Model, CatalogRevision: service.catalog.Revision(),
		CredentialReference: credentialVersionReference, NormalizedInput: canonicalInput, NormalizedControls: canonicalControls,
		ParentOperationID: validated.ParentOperationID, ExecutionBinding: validated.ExecutionBinding,
		PublicState: MediaOperationStateQueued, ProviderExecutionState: MediaProviderExecutionNotDispatched,
		CancellationState: MediaCancellationNotRequested, AcceptedAt: now, UpdatedAt: now, DeadlineAt: now.Add(service.lifetime),
	}
	// This preparation path also serves quotes. Refuse disallowed reuse before
	// any journal admission, worker dispatch or provider upload.
	if _, restricted := service.store.higgs.retained[record.ParentOperationID]; restricted {
		return mediaOperationRecord{}, MediaOperationValidatedRequest{}, false, errMediaOperationInvalid
	}
	for _, id := range validated.InputAssetIDs {
		metadata, err := service.assets.metadata(requestTenant, id)
		if err != nil || !service.store.higgs.acceptsInput(record, metadata.HiggsOrigin, hosted) {
			return mediaOperationRecord{}, MediaOperationValidatedRequest{}, false, errMediaOperationInvalid
		}
		// Only a server-marked input can restrict the derived analysis. Persist
		// that fact with the receipt so it outlives the input's retention period.
		record.HiggsAnalysis = record.HiggsAnalysis || metadata.HiggsOrigin != nil
	}
	return record, validated, hosted, nil
}
