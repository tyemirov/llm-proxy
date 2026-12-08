package proxy

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/tyemirov/llm-proxy/internal/constants"
)

var errManagedRoutingDefaultsInvalid = errors.New("managed_routing_defaults_invalid")

type managedRoutingDefaults struct {
	tenantDefaults TenantDefaults
}

type managedRoutingProvider struct {
	definition providerDefinition
	textModel  textModelDefinition
	// hostedOfferings limits a prepaid provider to its enabled models and operations.
	hostedOfferings []prepaidOffering
	hosted          bool
}

// offers reports whether the provider makes model available for operation.
func (provider managedRoutingProvider) offers(operation string, model modelID) bool {
	return !provider.hosted || prepaidOffers(provider.hostedOfferings, model.string(), operation)
}

func newManagedRoutingDefaults(providers *providerRegistry, rawDefaults TenantDefaults) (managedRoutingDefaults, error) {
	textProvider, textModel, hasTextDefault, textError := resolveManagedTextRoutingDefaultPair(providers, rawDefaults.Provider, rawDefaults.Model)
	if textError != nil {
		return managedRoutingDefaults{}, textError
	}
	transcriptionProvider, transcriptionModel, hasTranscriptionDefault, transcriptionError := resolveManagedDictationRoutingDefaultPair(providers, rawDefaults.TranscriptionProvider, rawDefaults.TranscriptionModel)
	if transcriptionError != nil {
		return managedRoutingDefaults{}, transcriptionError
	}
	speechProvider, speechModel, hasSpeechDefault, speechError := resolveManagedSpeechRoutingDefaultPair(providers, rawDefaults.SpeechProvider, rawDefaults.SpeechModel)
	if speechError != nil {
		return managedRoutingDefaults{}, speechError
	}
	reasoningEffort := rawDefaults.ReasoningEffort
	if !hasTextDefault {
		if reasoningEffort != constants.EmptyString {
			return managedRoutingDefaults{}, fmt.Errorf("%w: field=reasoning_effort effort=%s reason=text_default_unset", errManagedRoutingDefaultsInvalid, reasoningEffort)
		}
	} else if reasoningEffortError := validateReasoningEffortForResolvedTextRoute(textProvider, textModel, reasoningEffort); reasoningEffortError != nil {
		return managedRoutingDefaults{}, fmt.Errorf("%w: field=reasoning_effort effort=%s: %w", errManagedRoutingDefaultsInvalid, reasoningEffort, reasoningEffortError)
	}
	textProviderIdentifier := constants.EmptyString
	textModelIdentifier := constants.EmptyString
	if hasTextDefault {
		textProviderIdentifier = textProvider.identifier.string()
		textModelIdentifier = textModel.string()
	}
	transcriptionProviderIdentifier := constants.EmptyString
	transcriptionModelIdentifier := constants.EmptyString
	if hasTranscriptionDefault {
		transcriptionProviderIdentifier = transcriptionProvider.string()
		transcriptionModelIdentifier = transcriptionModel.string()
	}
	speechProviderIdentifier := constants.EmptyString
	speechModelIdentifier := constants.EmptyString
	if hasSpeechDefault {
		speechProviderIdentifier = speechProvider.string()
		speechModelIdentifier = speechModel.string()
	}
	return managedRoutingDefaults{tenantDefaults: TenantDefaults{
		Provider:              textProviderIdentifier,
		Model:                 textModelIdentifier,
		TranscriptionProvider: transcriptionProviderIdentifier,
		TranscriptionModel:    transcriptionModelIdentifier,
		SpeechProvider:        speechProviderIdentifier,
		SpeechModel:           speechModelIdentifier,
		SystemPrompt:          rawDefaults.SystemPrompt,
		ReasoningEffort:       reasoningEffort,
	}}, nil
}

func defaultManagedRoutingDefaults() managedRoutingDefaults {
	return managedRoutingDefaults{tenantDefaults: TenantDefaults{}}
}

func (defaults managedRoutingDefaults) value() TenantDefaults {
	return defaults.tenantDefaults
}

func validateCanonicalManagedRoutingDefaults(providers *providerRegistry, rawDefaults TenantDefaults) (managedRoutingDefaults, error) {
	defaults, defaultsError := newManagedRoutingDefaults(providers, rawDefaults)
	if defaultsError != nil {
		return managedRoutingDefaults{}, defaultsError
	}
	if strings.TrimSpace(rawDefaults.Provider) != defaults.tenantDefaults.Provider || strings.TrimSpace(rawDefaults.Model) != defaults.tenantDefaults.Model {
		return managedRoutingDefaults{}, managedRoutingDefaultsCanonicalError(endpointKindText, rawDefaults.Provider, rawDefaults.Model)
	}
	if strings.TrimSpace(rawDefaults.TranscriptionProvider) != defaults.tenantDefaults.TranscriptionProvider || strings.TrimSpace(rawDefaults.TranscriptionModel) != defaults.tenantDefaults.TranscriptionModel {
		return managedRoutingDefaults{}, managedRoutingDefaultsCanonicalError(endpointKindDictation, rawDefaults.TranscriptionProvider, rawDefaults.TranscriptionModel)
	}
	if strings.TrimSpace(rawDefaults.SpeechProvider) != defaults.tenantDefaults.SpeechProvider || strings.TrimSpace(rawDefaults.SpeechModel) != defaults.tenantDefaults.SpeechModel {
		return managedRoutingDefaults{}, managedRoutingDefaultsCanonicalError(endpointKindDictation, rawDefaults.SpeechProvider, rawDefaults.SpeechModel)
	}
	return defaults, nil
}

type prepaidRoute struct {
	provider, model *string
	operation       string
}

func prepaidRoutes(defaults *TenantDefaults) []prepaidRoute {
	return []prepaidRoute{
		{&defaults.Provider, &defaults.Model, ModelOperationText},
		{&defaults.TranscriptionProvider, &defaults.TranscriptionModel, ModelOperationDictation},
		{&defaults.SpeechProvider, &defaults.SpeechModel, ModelOperationSpeechGeneration},
	}
}

// validatePrepaidRoutingScope requires each written default of a prepaid
// provider to name an enabled offering for its operation.
func validatePrepaidRoutingScope(providerSettings map[providerID]managedProviderSettings, defaults TenantDefaults) error {
	for _, route := range prepaidRoutes(&defaults) {
		settings := providerSettings[providerID(*route.provider)]
		if settings.hostedGrantID != "" && !prepaidOffers(settings.hostedOfferings, *route.model, route.operation) {
			return fmt.Errorf("%w: reason=hosted_scope_ineligible", errManagedRoutingDefaultsInvalid)
		}
	}
	return nil
}

func validatePersistedManagedRoutingDefaults(providers *providerRegistry, providerSettings map[providerID]managedProviderSettings, rawDefaults TenantDefaults) (managedRoutingDefaults, error) {
	defaults, defaultsError := validateCanonicalManagedRoutingDefaults(providers, rawDefaults)
	if defaultsError != nil {
		return managedRoutingDefaults{}, defaultsError
	}
	// A saved prepaid route is a preference. It does not supply a provider key
	// or authorize execution: hosted admission checks hosted.offerings for each
	// request, so a narrower configuration never invalidates the tenant.
	currentValue := defaults.value()
	for _, route := range prepaidRoutes(&currentValue) {
		settings := providerSettings[providerID(*route.provider)]
		if settings.hostedGrantID == "" {
			continue
		}
		*route.provider, *route.model = "", ""
		if route.operation == ModelOperationText {
			currentValue.ReasoningEffort = ""
		}
	}
	reconciled, reconciliationError := reconcileManagedRoutingDefaults(providers, providerSettings, managedRoutingDefaults{tenantDefaults: currentValue})
	if reconciliationError != nil {
		return managedRoutingDefaults{}, reconciliationError
	}
	reconciledValue := reconciled.value()
	// An unset text default stays valid. Provider assignment sets unset
	// defaults explicitly in its own write; see assignmentManagedRoutingDefaults.
	if currentValue.Provider == constants.EmptyString {
		reconciledValue.Provider = constants.EmptyString
		reconciledValue.Model = constants.EmptyString
		reconciledValue.ReasoningEffort = constants.EmptyString
	}
	// An unset transcription pair stays valid when the catalog adds a new capability.
	if currentValue.TranscriptionProvider == constants.EmptyString {
		reconciledValue.TranscriptionProvider = constants.EmptyString
		reconciledValue.TranscriptionModel = constants.EmptyString
	}
	// An unset speech pair stays valid when the catalog adds a new capability.
	if currentValue.SpeechProvider == constants.EmptyString {
		reconciledValue.SpeechProvider = constants.EmptyString
		reconciledValue.SpeechModel = constants.EmptyString
	}
	if currentValue != reconciledValue {
		return managedRoutingDefaults{}, fmt.Errorf("%w: reason=provider_key_ineligible", errManagedRoutingDefaultsInvalid)
	}
	return defaults, nil
}

func reconcileManagedRoutingDefaults(providers *providerRegistry, providerSettings map[providerID]managedProviderSettings, current managedRoutingDefaults) (managedRoutingDefaults, error) {
	routingProviders, routingProvidersError := newManagedRoutingProviders(providers, providerSettings)
	if routingProvidersError != nil {
		return managedRoutingDefaults{}, routingProvidersError
	}
	return reconcileManagedRoutingDefaultsWithProviders(current, routingProviders), nil
}

func newManagedRoutingProviders(providers *providerRegistry, providerSettings map[providerID]managedProviderSettings) ([]managedRoutingProvider, error) {
	keyedProviderIdentifiers := managedKeyedProviderIdentifiers(providers, providerSettings)
	routingProviders := make([]managedRoutingProvider, 0, len(keyedProviderIdentifiers))
	for _, providerIdentifier := range keyedProviderIdentifiers {
		routingProvider, routingProviderError := newManagedRoutingProvider(providers, providerIdentifier, providerSettings[providerIdentifier])
		if routingProviderError != nil {
			return nil, routingProviderError
		}
		routingProviders = append(routingProviders, routingProvider)
	}
	return routingProviders, nil
}

func newManagedRoutingProvider(providers *providerRegistry, providerIdentifier providerID, settings managedProviderSettings) (managedRoutingProvider, error) {
	hosted := settings.hostedGrantID != constants.EmptyString
	if definition, exists := providers.definitions[providerIdentifier]; exists && len(definition.textModels) == 0 && settings.textModel == constants.EmptyString {
		return managedRoutingProvider{definition: definition, hostedOfferings: settings.hostedOfferings, hosted: hosted}, nil
	}
	definition, model, resolutionError := providers.resolveTextModel(providerIdentifier.string(), settings.textModel, constants.EmptyString, constants.EmptyString, false)
	if resolutionError != nil {
		return managedRoutingProvider{}, managedRoutingDefaultsPairError(endpointKindText, providerIdentifier.string(), settings.textModel, resolutionError)
	}
	return managedRoutingProvider{definition: definition, textModel: model, hostedOfferings: settings.hostedOfferings, hosted: hosted}, nil
}

// assignmentManagedRoutingDefaults returns the tenant defaults after a provider
// assignment. Each unset text, transcription, and speech default becomes the
// provider's default model for that domain when the assignment makes the model
// available. Text uses the tenant's provider profile model. A saved default is
// never replaced, the system prompt is unchanged, and a new text default has no
// reasoning effort.
//
// An account connection makes models available only when every required
// connection field has a value. A hosted grant makes a model available only
// while the grant is active and its scope includes the model with the domain
// operation.
func assignmentManagedRoutingDefaults(providers *providerRegistry, providerIdentifier providerID, settings managedProviderSettings, current TenantDefaults) (managedRoutingDefaults, error) {
	definition, known := providers.definitions[providerIdentifier]
	if !known {
		return managedRoutingDefaults{}, fmt.Errorf("%w: provider=%s reason=unknown_provider", errManagedRoutingDefaultsInvalid, providerIdentifier.string())
	}
	hosted := settings.hostedGrantID != constants.EmptyString
	if !hosted && !settings.hasRequiredConnectionFields(definition) {
		return managedRoutingDefaults{tenantDefaults: current}, nil
	}
	routingProvider, routingProviderError := newManagedRoutingProvider(providers, providerIdentifier, settings)
	if routingProviderError != nil {
		return managedRoutingDefaults{}, routingProviderError
	}
	return managedRoutingDefaults{tenantDefaults: fillUnsetManagedRoutingDefaults(current, []managedRoutingProvider{routingProvider})}, nil
}

func reconcileManagedRoutingDefaultsWithProviders(current managedRoutingDefaults, routingProviders []managedRoutingProvider) managedRoutingDefaults {
	sort.Slice(routingProviders, func(first int, second int) bool {
		return routingProviders[first].definition.identifier.string() < routingProviders[second].definition.identifier.string()
	})
	reconciled := current.value()
	providerIsKeyed := func(rawProvider string) bool {
		providerIdentifier := newProviderID(rawProvider)
		for _, routingProvider := range routingProviders {
			if routingProvider.definition.identifier == providerIdentifier {
				return true
			}
		}
		return false
	}
	if !providerIsKeyed(reconciled.Provider) {
		reconciled.Provider = constants.EmptyString
		reconciled.Model = constants.EmptyString
		reconciled.ReasoningEffort = constants.EmptyString
	}
	if !providerIsKeyed(reconciled.TranscriptionProvider) {
		reconciled.TranscriptionProvider = constants.EmptyString
		reconciled.TranscriptionModel = constants.EmptyString
	}
	if !providerIsKeyed(reconciled.SpeechProvider) {
		reconciled.SpeechProvider = constants.EmptyString
		reconciled.SpeechModel = constants.EmptyString
	}
	return managedRoutingDefaults{tenantDefaults: fillUnsetManagedRoutingDefaults(reconciled, routingProviders)}
}

// fillUnsetManagedRoutingDefaults sets each unset domain default to the first
// routing provider that offers its default model for that domain.
func fillUnsetManagedRoutingDefaults(defaults TenantDefaults, routingProviders []managedRoutingProvider) TenantDefaults {
	filled := defaults
	if filled.Provider == constants.EmptyString {
		for _, routingProvider := range routingProviders {
			if len(routingProvider.definition.textModels) == 0 || !routingProvider.offers(ModelOperationText, routingProvider.textModel.identifier) {
				continue
			}
			filled.Provider = routingProvider.definition.identifier.string()
			filled.Model = routingProvider.textModel.string()
			filled.ReasoningEffort = constants.EmptyString
			break
		}
	}
	if filled.TranscriptionProvider == constants.EmptyString {
		for _, routingProvider := range routingProviders {
			model := routingProvider.definition.defaultTranscriptionModel
			if !routingProvider.definition.supportsDictation || model == constants.EmptyString || !routingProvider.offers(ModelOperationDictation, model) {
				continue
			}
			filled.TranscriptionProvider = routingProvider.definition.identifier.string()
			filled.TranscriptionModel = model.string()
			break
		}
	}
	if filled.SpeechProvider == constants.EmptyString {
		for _, routingProvider := range routingProviders {
			model := routingProvider.definition.defaultSpeechModel
			if !routingProvider.definition.supportsSpeech || model == constants.EmptyString || !routingProvider.offers(ModelOperationSpeechGeneration, model) {
				continue
			}
			filled.SpeechProvider = routingProvider.definition.identifier.string()
			filled.SpeechModel = model.string()
			break
		}
	}
	return filled
}

func managedKeyedProviderIdentifiers(providers *providerRegistry, providerSettings map[providerID]managedProviderSettings) []providerID {
	identifiers := make([]providerID, 0, len(providerSettings))
	for providerIdentifier, settings := range providerSettings {
		definition, found := providers.definitions[providerIdentifier]
		if !found || settings.hasRequiredConnectionFields(definition) {
			identifiers = append(identifiers, providerIdentifier)
		}
	}
	sort.Slice(identifiers, func(first int, second int) bool {
		return identifiers[first].string() < identifiers[second].string()
	})
	return identifiers
}

func resolveManagedTextRoutingDefaultPair(providers *providerRegistry, rawProvider string, rawModel string) (providerDefinition, textModelDefinition, bool, error) {
	provider := strings.TrimSpace(rawProvider)
	model := strings.TrimSpace(rawModel)
	if provider == constants.EmptyString && model == constants.EmptyString {
		return providerDefinition{}, textModelDefinition{}, false, nil
	}
	if provider == constants.EmptyString || model == constants.EmptyString {
		return providerDefinition{}, textModelDefinition{}, false, managedRoutingDefaultsPairError(endpointKindText, rawProvider, rawModel, errManagedRoutingDefaultsInvalid)
	}
	definition, resolvedModel, resolutionError := providers.resolveTextModel(provider, model, constants.EmptyString, constants.EmptyString, false)
	if resolutionError != nil {
		return providerDefinition{}, textModelDefinition{}, false, managedRoutingDefaultsPairError(endpointKindText, rawProvider, rawModel, resolutionError)
	}
	return definition, resolvedModel, true, nil
}

func resolveManagedSpeechRoutingDefaultPair(providers *providerRegistry, rawProvider string, rawModel string) (providerID, modelID, bool, error) {
	provider := strings.TrimSpace(rawProvider)
	model := strings.TrimSpace(rawModel)
	if provider == constants.EmptyString && model == constants.EmptyString {
		return providerID(""), modelID(""), false, nil
	}
	if provider == constants.EmptyString || model == constants.EmptyString {
		return providerID(""), modelID(""), false, managedRoutingDefaultsPairError(endpointKindDictation, rawProvider, rawModel, errManagedRoutingDefaultsInvalid)
	}
	definition, resolvedModel, resolutionError := providers.resolveSpeechModel(provider, model)
	if resolutionError != nil {
		return providerID(""), modelID(""), false, managedRoutingDefaultsPairError(endpointKindDictation, rawProvider, rawModel, resolutionError)
	}
	return definition.identifier, resolvedModel, true, nil
}

func resolveManagedDictationRoutingDefaultPair(providers *providerRegistry, rawProvider string, rawModel string) (providerID, modelID, bool, error) {
	provider := strings.TrimSpace(rawProvider)
	model := strings.TrimSpace(rawModel)
	if provider == constants.EmptyString && model == constants.EmptyString {
		return providerID(""), modelID(""), false, nil
	}
	if provider == constants.EmptyString || model == constants.EmptyString {
		return providerID(""), modelID(""), false, managedRoutingDefaultsPairError(endpointKindDictation, rawProvider, rawModel, errManagedRoutingDefaultsInvalid)
	}
	definition, resolvedModel, resolutionError := providers.resolveDictationModel(provider, model, constants.EmptyString, constants.EmptyString)
	if resolutionError != nil {
		return providerID(""), modelID(""), false, managedRoutingDefaultsPairError(endpointKindDictation, rawProvider, rawModel, resolutionError)
	}
	return definition.identifier, resolvedModel, true, nil
}

func managedRoutingDefaultsPairError(endpoint endpointKind, rawProvider string, rawModel string, cause error) error {
	return fmt.Errorf("%w: endpoint=%s provider=%s model=%s: %w", errManagedRoutingDefaultsInvalid, endpoint, strings.TrimSpace(rawProvider), strings.TrimSpace(rawModel), cause)
}

func managedRoutingDefaultsCanonicalError(endpoint endpointKind, rawProvider string, rawModel string) error {
	return fmt.Errorf("%w: endpoint=%s provider=%s model=%s reason=not_canonical", errManagedRoutingDefaultsInvalid, endpoint, strings.TrimSpace(rawProvider), strings.TrimSpace(rawModel))
}
