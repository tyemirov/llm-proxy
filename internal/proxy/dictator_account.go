package proxy

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/tyemirov/llm-proxy/pkg/llmproxycontract"
	"google.golang.org/grpc"
)

// accountDictatorAdapter binds every provider interaction to the tenant's
// current account connection. The protocol-neutral adapter owns job handling.
type accountDictatorAdapter struct {
	provider      string
	model         string
	upstreamModel string
	transport     providerTransportDefinition
	tenants       *managedTenantStore
	store         *mediaOperationStore
	assets        *tenantAssetStore
}

func (adapter *accountDictatorAdapter) bind(ctx context.Context, tenantID, reference string) (*dictatorMediaOperationAdapter, func(), error) {
	protocol, closeConnection, err := adapter.bindProtocol(ctx, tenantID, reference)
	if err != nil {
		return nil, nil, err
	}
	bound := &dictatorMediaOperationAdapter{provider: adapter.provider, model: adapter.model, upstreamModel: adapter.upstreamModel, protocol: protocol, voiceAuthority: protocol.binding, assets: adapter.assets, store: adapter.store, pollInterval: 250 * time.Millisecond}
	return bound, closeConnection, nil
}

func (adapter *accountDictatorAdapter) bindProtocol(ctx context.Context, tenantID, reference string) (*dictatorGRPCProtocol, func(), error) {
	settings, connectionID, err := mediaConnectionSettings(ctx, tenantID, adapter.provider, reference, adapter.tenants, adapter.store)
	if err != nil {
		return nil, nil, fmt.Errorf("resolve Dictator connection: %w", err)
	}
	connection, _, err := openDictatorConnection(ctx, settings.connectionValues, adapter.transport)
	if err != nil {
		return nil, nil, err
	}
	binding := connectionID + ":" + mediaSHA256Hex([]byte(settings.connectionValues[adapter.transport.endpoint.SettingField]+"\x00"+settings.connectionValues[adapter.transport.authentication.Field]+"\x00"+settings.connectionValues[dictatorTLSField]))
	var transport grpc.ClientConnInterface = connection
	if _, hosted := ctx.Value(hostedMediaRequestContextKey{}).(managedJournalRequestRecord); hosted {
		authorize, _ := ctx.Value(hostedMediaAuthorizationContextKey{}).(hostedMediaAuthorize)
		recordUsage, _ := ctx.Value(hostedMediaUsageContextKey{}).(func(journalUsageEvidenceInput) error)
		transport = &hostedMediaGRPCConnection{next: connection, authorize: authorize, recordUsage: recordUsage}
	}
	protocol := &dictatorGRPCProtocol{provider: adapter.provider, model: adapter.model, upstreamModel: adapter.upstreamModel, connection: transport, token: settings.connectionValues[adapter.transport.authentication.Field], binding: binding, maxAssetBytes: adapter.assets.maxAssetBytes}
	return protocol, func() { _ = connection.Close() }, nil
}

func (adapter *accountDictatorAdapter) Validate(ctx context.Context, request MediaOperationAdapterRequest) (MediaOperationValidatedRequest, error) {
	validated, err := (&dictatorMediaOperationAdapter{provider: adapter.provider, model: adapter.model, upstreamModel: adapter.upstreamModel, assets: adapter.assets}).Validate(ctx, request)
	if err != nil || request.Capability != llmproxycontract.MediaCapabilityAudioSpeechGenerate {
		return validated, err
	}
	protocol, closeConnection, err := adapter.bindProtocol(ctx, request.TenantID, request.CredentialReference)
	if err != nil {
		return MediaOperationValidatedRequest{}, err
	}
	defer closeConnection()
	var input dictatorCanonicalInput
	var controls dictatorCanonicalControls
	_ = json.Unmarshal(validated.Input, &input)
	_ = json.Unmarshal(validated.Controls, &controls)
	voice, err := adapter.store.providerMediaVoice(ctx, request.TenantID, input.VoiceID)
	if err != nil || voice.Provider != request.Provider || voice.Authority != protocol.binding {
		return MediaOperationValidatedRequest{}, errMediaOperationInvalid
	}
	if _, err := protocol.speechReference(controls, &voice); err != nil {
		return MediaOperationValidatedRequest{}, err
	}
	return validated, nil
}

// Execute dispatches before it binds, because the Dictator transport has no
// upstream admission.
func (adapter *accountDictatorAdapter) Execute(ctx context.Context, request MediaOperationExecutionRequest) MediaOperationExecutionResult {
	if request.ExecutionBinding != dictatorExecutionBinding(adapter.upstreamModel) {
		return MediaOperationExecutionResult{State: MediaOperationStateFailed, ErrorCode: errMediaOperationUnavailable.Error()}
	}
	if err := request.Dispatch(ctx); err != nil {
		return MediaOperationExecutionResult{State: MediaOperationStateFailed, ErrorCode: errMediaOperationUnavailable.Error()}
	}
	bound, closeConnection, err := adapter.bind(ctx, request.TenantID, request.CredentialReference)
	if err != nil {
		return MediaOperationExecutionResult{State: MediaOperationStateFailed, ErrorCode: errMediaOperationUnavailable.Error()}
	}
	defer closeConnection()
	return bound.Execute(ctx, request)
}

// Retain a dispatched Higgs job only after its provider receipt is durable.
// Recovery binds the tenant again and Observe checks the receipt's connection
// before polling the job. Neither step submits another synthesis request.
func (adapter *accountDictatorAdapter) canRecoverAfterShutdown(binding, handle string) bool {
	if !exactHiggsRoute(adapter.provider, adapter.model) || adapter.upstreamModel != ModelNameDictatorHiggsTTS3 || binding != dictatorExecutionBinding(adapter.upstreamModel) {
		return false
	}
	receipt, err := decodeDictatorProviderHandle(handle)
	return err == nil && receipt.Binding != "" && receipt.Extraction == nil && len(receipt.SourceArtifactIDs) == 0
}

func (adapter *accountDictatorAdapter) Recover(ctx context.Context, request MediaOperationExecutionRequest) MediaOperationExecutionResult {
	if request.ExecutionBinding != dictatorExecutionBinding(adapter.upstreamModel) {
		return MediaOperationExecutionResult{State: MediaOperationStateUncertain, ProviderHandle: request.ProviderHandle, ErrorCode: errMediaOperationUnavailable.Error()}
	}
	bound, closeConnection, err := adapter.bind(ctx, request.TenantID, request.CredentialReference)
	if err != nil {
		return MediaOperationExecutionResult{State: MediaOperationStateUncertain, ProviderHandle: request.ProviderHandle, ErrorCode: errMediaOperationUnavailable.Error()}
	}
	defer closeConnection()
	return bound.Recover(ctx, request)
}

func (adapter *accountDictatorAdapter) Cancel(ctx context.Context, request MediaOperationExecutionRequest) MediaOperationCancellationResult {
	bound, closeConnection, err := adapter.bind(ctx, request.TenantID, request.CredentialReference)
	if err != nil {
		return MediaOperationCancellationResult{State: MediaCancellationUnsupported}
	}
	defer closeConnection()
	return bound.Cancel(ctx, request)
}

func (adapter *accountDictatorAdapter) DiscoverMediaVoices(ctx context.Context, tenantID string, query MediaVoiceQuery) (MediaVoiceDiscovery, error) {
	reference, err := adapter.store.credentialReference(ctx, tenantID, providerID(adapter.provider))
	if err != nil {
		return MediaVoiceDiscovery{}, err
	}
	bound, closeConnection, err := adapter.bind(ctx, tenantID, reference)
	if err != nil {
		return MediaVoiceDiscovery{}, err
	}
	defer closeConnection()
	return bound.DiscoverMediaVoices(ctx, tenantID, query)
}

// SpeaksMediaVoice reports whether an upstream model uses the engine of a voice.
func (adapter *accountDictatorAdapter) SpeaksMediaVoice(upstreamModel, providerVoiceReference string) bool {
	engine, offered := dictatorSynthesisEngineForModel(upstreamModel)
	var voice dictatorVoiceReference
	return offered && decodeExactDictatorJSON([]byte(providerVoiceReference), &voice) == nil && voice.Engine == engine
}

func (adapter *accountDictatorAdapter) MediaVoiceAuthority(ctx context.Context, tenant string) (string, error) {
	reference, err := adapter.store.credentialReference(ctx, tenant, providerID(adapter.provider))
	if err != nil {
		return "", err
	}
	protocol, closeConnection, err := adapter.bindProtocol(ctx, tenant, reference)
	if err != nil {
		return "", err
	}
	defer closeConnection()
	return protocol.binding, nil
}
