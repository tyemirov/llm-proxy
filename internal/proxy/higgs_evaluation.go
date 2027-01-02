package proxy

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/tyemirov/llm-proxy/pkg/llmproxycontract"
)

// higgsEvaluation is assembled from operator configuration and the validated
// native catalog. Neither tenant settings nor request payloads can grant access.
type higgsEvaluation struct {
	protected map[higgsRoute]bool
	retained  map[string]higgsAssetOrigin
	permits   func(tenantID string, hosted bool) bool
}

type higgsRoute struct{ provider, model, capability string }

func newHiggsEvaluation(ids []string, catalog ModelCatalog, hosted *hostedRuntimeSettings) (higgsEvaluation, error) {
	tenants := make(map[string]bool, len(ids))
	for index, id := range ids {
		identifier, err := newManagedTenantIdentifier(id)
		if err != nil || identifier.string() != id || strings.ContainsAny(id, "*?[],") || tenants[id] {
			return higgsEvaluation{}, fmt.Errorf("server.higgs_evaluation_tenant_ids[%d] requires a unique exact tenant ID", index)
		}
		tenants[id] = true
	}
	access := higgsEvaluation{
		protected: make(map[higgsRoute]bool),
		permits:   func(id string, hosted bool) bool { return !hosted && tenants[id] },
	}
	for _, offering := range catalog.Offerings {
		if offering.WireContract != CatalogProtocolDictatorSpeechV1 {
			continue
		}
		for _, op := range offering.Operations {
			if op != ModelOperationVoiceExtraction && (op != ModelOperationSpeechGeneration || offering.ProviderModel != ModelNameDictatorHiggsTTS3) {
				continue
			}
			if hosted != nil {
				if _, active := hosted.offerings[hostedOfferingKey{offering.Provider, offering.Model, op}]; active {
					return higgsEvaluation{}, fmt.Errorf("hosted.offerings excludes owner-only Dictator operation %s/%s/%s", offering.Provider, offering.Model, op)
				}
			}
			access.protected[higgsRoute{offering.Provider, offering.Model, mediaCapabilityForCatalogOperation(op)}] = true
		}
	}
	return access, nil
}

func (access higgsEvaluation) allowed(id string, hosted bool) bool {
	return access.permits != nil && access.permits(id, hosted)
}

func (access higgsEvaluation) offers(identity tenant, provider, model, capability string) bool {
	return !access.protected[higgsRoute{provider, model, capability}] ||
		access.allowed(identity.identifier.string(), identity.providerSettings[providerID(provider)].hostedGrantID != "")
}

// The native binding survives a rename or retirement of a public offering.
// Dictator's Whisper extraction produces a reference for the Higgs engine.
func (access higgsEvaluation) protects(record mediaOperationRecord) bool {
	_, retained := access.retained[record.OperationID]
	return record.HiggsAnalysis || retained || record.ExecutionBinding == dictatorExecutionBinding(ModelNameDictatorHiggsTTS3) ||
		(record.Capability == llmproxycontract.MediaCapabilityAudioVoiceExtract && strings.HasPrefix(record.ExecutionBinding, CatalogProtocolDictatorSpeechV1+":")) ||
		access.protected[higgsRoute{record.Provider, record.Model, record.Capability}]
}

func (access higgsEvaluation) canExecute(record mediaOperationRecord, hosted bool) bool {
	return !access.retained[record.OperationID].Withheld && (!access.protects(record) || access.allowed(record.TenantID, hosted))
}

// canReadOperation returns an error only when the store cannot read the current
// assignment. A rename, a new key or another tenant changes the connection
// version, so the connection ID alone identifies the owner's connection.
func (store *mediaOperationStore) canReadOperation(ctx context.Context, record mediaOperationRecord) (bool, error) {
	if !store.higgs.protects(record) {
		return true, nil
	}
	if !store.higgs.canExecute(record, false) {
		return false, nil
	}
	// Look up the current account assignment independently of any hosted
	// authorization carried by a quote or provider request.
	credential, err := store.credentialReference(ctx, record.TenantID, providerID(record.Provider))
	if errors.Is(err, errMediaOperationStore) {
		return false, err
	}
	connectionID, _, _ := strings.Cut(credential, ":v")
	_, hosted := ctx.Value(hostedMediaRequestContextKey{}).(managedJournalRequestRecord)
	return store.higgs.allowed(record.TenantID, hosted || err != nil || !strings.HasPrefix(record.CredentialReference, connectionID+":v")), nil
}

func (access higgsEvaluation) scopeProfile(snapshot managedTenantSnapshot, profile *managementTenantProfileResponse) {
	identity := tenant{identifier: tenantID(snapshot.tenantID), providerSettings: snapshot.providerSettings}
	defaults := &profile.Tenant.Defaults
	denied := func(provider, model string) bool {
		return !access.offers(identity, provider, model, llmproxycontract.MediaCapabilityAudioSpeechGenerate)
	}
	if denied(defaults.SpeechProvider, defaults.SpeechModel) {
		defaults.SpeechProvider, defaults.SpeechModel = "", ""
	}
	for index := range profile.Providers {
		provider := &profile.Providers[index]
		provider.SpeechModels = slices.DeleteFunc(slices.Clone(provider.SpeechModels), func(model string) bool { return denied(provider.ID, model) })
		if denied(provider.ID, provider.SpeechDefaultModel) {
			provider.SpeechDefaultModel = ""
		}
		if provider.SupportsSpeech && len(provider.SpeechModels) == 0 {
			provider.SupportsSpeech = false
			provider.Capabilities = slices.DeleteFunc(provider.Capabilities, func(operation string) bool { return operation == ModelOperationSpeechGeneration })
		}
		for route := range access.protected {
			if route.provider == provider.ID && route.capability == llmproxycontract.MediaCapabilityAudioVoiceExtract && !access.offers(identity, route.provider, route.model, route.capability) {
				provider.Capabilities = slices.DeleteFunc(provider.Capabilities, func(operation string) bool { return operation == ModelOperationVoiceExtraction })
				break
			}
		}
	}
}

// Dictator extraction always produces a Higgs reference. A withdrawn grant
// leaves the tenant's metadata intact while removing model and preview access.
func (service *mediaOperationService) voicePlaybackAllowed(identity tenant, record mediaVoiceRecord) bool {
	_, dictator := service.voiceProviders[record.Provider].(mediaVoiceModelProvider)
	if !dictator || record.Mode != MediaVoiceModeExtracted {
		return true
	}
	return service.store.higgs.allowed(identity.identifier.string(), identity.providerSettings[providerID(record.Provider)].hostedGrantID != "")
}
