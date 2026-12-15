package proxy

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/tyemirov/llm-proxy/internal/constants"
)

type providerRegistry struct {
	replacements    catalogReplacements
	catalog         *ProviderCatalog
	definitions     map[providerID]providerDefinition
	order           []providerID
	aliases         map[string]providerID
	modelMigrations map[int][]managedModelMigration
}

type managedModelMigration struct {
	targetReasoningEffort string
	preserveSourceUsage   bool
	provider              string
	operation             string
	source                string
	target                string
}

type providerSummary struct {
	identifier                string
	label                     string
	apiServiceLabel           string
	keyAcquisitionURL         string
	aliases                   []string
	capabilities              []string
	resources                 []ProviderCatalogResource
	services                  []ProviderCatalogService
	modelFamilies             []ModelFamily
	textDefaultModel          string
	textModels                []textModelSummary
	supportsDictation         bool
	transcriptionDefaultModel string
	transcriptionModels       []string
	supportsSpeech            bool
	speechDefaultModel        string
	speechModels              []string
}

type textModelSummary struct {
	identifier      string
	reasoningEffort *reasoningEffortCapability
}

func offeringHasTranscriptionOperation(offering ProviderCatalogOffering) bool {
	for _, operation := range offering.Operations {
		switch operation {
		case ModelOperationDictation, ModelOperationAudioTranscription, ModelOperationAudioDiarization, ModelOperationAudioAlignment, ModelOperationSubtitleCreation:
			return true
		}
	}
	return false
}

func offeringHasTranscriptionDefault(offering ProviderCatalogOffering) bool {
	for _, operation := range offering.DefaultOperations {
		switch operation {
		case ModelOperationDictation, ModelOperationAudioTranscription, ModelOperationAudioDiarization, ModelOperationAudioAlignment, ModelOperationSubtitleCreation:
			return true
		}
	}
	return false
}

func offeringHasSpeechOperation(offering ProviderCatalogOffering) bool {
	return slices.Contains(offering.Operations, ModelOperationSpeechGeneration)
}

func offeringHasSpeechDefault(offering ProviderCatalogOffering) bool {
	return slices.Contains(offering.DefaultOperations, ModelOperationSpeechGeneration)
}

func newProviderRegistry(configuration Configuration) *providerRegistry {
	families := make(map[string]ModelFamily, len(configuration.ProviderCatalog.runtimeSchema.Families))
	for _, family := range configuration.ProviderCatalog.runtimeSchema.Families {
		families[family.ID] = family
	}
	models := make(map[string]ExactModel, len(configuration.ProviderCatalog.runtimeSchema.Models))
	for _, model := range configuration.ProviderCatalog.runtimeSchema.Models {
		models[model.ID] = model.ExactModel
	}
	definitions := make(map[providerID]providerDefinition, len(configuration.ProviderCatalog.runtimeSchema.Providers))
	order := make([]providerID, 0, len(configuration.ProviderCatalog.runtimeSchema.Providers))
	for _, provider := range configuration.ProviderCatalog.runtimeSchema.Providers {
		identifier := providerID(provider.ID)
		order = append(order, identifier)
		definition := providerDefinition{
			upstreamScope:       upstreamRequestScope{tenant: upstreamManagementTenant, account: upstreamDeploymentAccountPrefix + provider.ID, class: upstreamInteractive},
			identifier:          identifier,
			connectionOwnership: provider.ConnectionOwnership,
			label:               provider.Label,
			apiServiceLabel:     provider.APIServiceLabel,
			keyAcquisitionURL:   provider.KeyAcquisitionURL,
			aliases:             append([]string(nil), provider.Aliases...),
			fields:              make(map[string]ProviderCatalogField, len(provider.Fields)),
			fieldOrder:          make([]string, 0, len(provider.Fields)),
			connectionValues:    make(map[string]string, len(provider.Fields)),
			transports:          make(map[string]providerTransportDefinition, len(provider.Transports)),
			verification:        provider.Verification,
			resources:           append([]ProviderCatalogResource(nil), provider.Resources...),
			services:            cloneProviderServices(provider.Services),
			typedDecisionModels: map[string]typedDecisionModelDefinition{},
			textModels:          map[string]textModelDefinition{},
			transcriptionModels: map[string]dictationModelDefinition{},
			speechModels:        map[string]dictationModelDefinition{},
			mediaModels:         map[string]struct{}{},
		}
		familyIDs := map[string]struct{}{}
		for _, field := range provider.Fields {
			definition.fields[field.ID] = field
			definition.fieldOrder = append(definition.fieldOrder, field.ID)
			definition.connectionValues[field.ID] = *field.Default
		}
		for fieldIdentifier, value := range configuration.ProviderConnectionValues[provider.ID] {
			definition.connectionValues[fieldIdentifier] = value
		}
		for _, transport := range provider.Transports {
			composition, _ := composeProviderTransport(transport, "")
			definition.transports[transport.ID] = providerTransportDefinition{
				identifier:         transport.ID,
				artifactOrigins:    append([]string(nil), transport.ArtifactOrigins...),
				endpoint:           transport.Endpoint,
				authentication:     composition.authentication,
				headers:            append([]ProviderCatalogHeader(nil), transport.Headers...),
				requestCodec:       composition.requestCodec,
				responseCodec:      composition.responseCodec,
				lifecycle:          composition.lifecycle,
				resourceVisibility: composition.resourceVisibility,
				protocolParameters: composition.parameters,
			}
		}
		for _, offering := range provider.Offerings {
			model := models[offering.Model]
			if _, exists := familyIDs[model.Family]; !exists {
				definition.modelFamilies = append(definition.modelFamilies, families[model.Family])
				familyIDs[model.Family] = struct{}{}
			}
			for _, operation := range offering.Operations {
				if !slices.Contains(definition.capabilities, operation) {
					definition.capabilities = append(definition.capabilities, operation)
				}
			}
			if slices.Contains(offering.Operations, ModelOperationVideoGeneration) || slices.Contains(offering.Operations, ModelOperationImageGeneration) {
				definition.mediaModels[offering.Model] = struct{}{}
			}
			for _, mediaInput := range offering.MediaInputs {
				capability := mediaInputCapability(mediaInput)
				if !slices.Contains(definition.capabilities, capability) {
					definition.capabilities = append(definition.capabilities, capability)
				}
			}
			transport := definition.transports[offering.Transport]
			if slices.Contains(offering.Operations, ModelOperationTypedDecision) {
				definition.typedDecisionModels[offering.Model] = typedDecisionModelDefinition{identifier: modelID(offering.Model), providerIdentifier: modelID(offering.UpstreamModel), transportIdentifier: offering.Transport}
				if slices.Contains(offering.DefaultOperations, ModelOperationTypedDecision) {
					definition.defaultTypedDecisionModel = modelID(offering.Model)
				}
			}
			if slices.Contains(offering.Operations, ModelOperationText) {
				routeCapabilities := textRouteCapabilities{
					wireContract:       textWireContract(transport.requestCodec),
					executionLifecycle: transport.lifecycle,
				}
				definition.textModels[strings.ToLower(offering.Model)] = textModelDefinition{
					identifier:              modelID(offering.Model),
					providerIdentifier:      modelID(offering.UpstreamModel),
					transportIdentifier:     offering.Transport,
					wireContract:            routeCapabilities.wireContract,
					executionLifecycle:      routeCapabilities.executionLifecycle,
					mediaExecutionLifecycle: textExecutionLifecycle(transport.protocolParameters.MediaExecutionLifecycle),
					routeAdapter:            textRouteAdapters[routeCapabilities],
					requestProfile:          modelRequestProfile(offering.RequestProfile),
					supportsWebSearch:       offering.WebSearch, callerTools: offering.CallerTools,
					structuredOutput:    offering.StructuredOutput,
					outputTokenLimit:    offering.OutputTokenLimit,
					hasOutputTokenLimit: offering.OutputTokenLimit > 0,
					reasoningEffort:     configuredReasoningEffortCapability(offering.ReasoningEffort),
					mediaInputs:         configuredMediaInputSet(offering.MediaInputs),
					chatResponsePolicy:  chatCompletionResponsePolicy(transport.protocolParameters.ResponsePolicy),
					generationControls:  configuredTextControls(offering.Controls),
					imageMIMETypes:      append([]string(nil), offering.ImageMIMETypes...),
					mediaLimits:         cloneCatalogMediaLimits(offering.MediaLimits),
				}
				if slices.Contains(offering.DefaultOperations, ModelOperationText) {
					definition.defaultTextModel = modelID(offering.Model)
				}
			}
			if offeringHasTranscriptionOperation(offering) {
				definition.transcriptionModels[strings.ToLower(offering.Model)] = dictationModelDefinition{
					identifier:          modelID(offering.Model),
					providerIdentifier:  modelID(offering.UpstreamModel),
					transportIdentifier: offering.Transport,
					operations:          slices.Clone(offering.Operations),
				}
				definition.supportsDictation = true
				if offeringHasTranscriptionDefault(offering) {
					definition.defaultTranscriptionModel = modelID(offering.Model)
				}
			}
			if offeringHasSpeechOperation(offering) {
				definition.speechModels[strings.ToLower(offering.Model)] = dictationModelDefinition{
					identifier:          modelID(offering.Model),
					providerIdentifier:  modelID(offering.UpstreamModel),
					transportIdentifier: offering.Transport,
				}
				definition.supportsSpeech = true
				if offeringHasSpeechDefault(offering) {
					definition.defaultSpeechModel = modelID(offering.Model)
				}
			}
		}
		definitions[identifier] = definition
	}
	applyDefaultEndpointOverrides(configuration.ProviderCatalog.runtimeSchema, definitions, configuration.Endpoints)

	registry := &providerRegistry{
		replacements:    configuration.ProviderCatalog.replacements,
		catalog:         configuration.ProviderCatalog,
		definitions:     definitions,
		order:           order,
		aliases:         map[string]providerID{},
		modelMigrations: make(map[int][]managedModelMigration),
	}
	for _, migration := range configuration.ProviderCatalog.runtimeSchema.ModelMigrations {
		registry.modelMigrations[migration.ManagedSchemaVersion] = append(registry.modelMigrations[migration.ManagedSchemaVersion], managedModelMigration{
			provider: migration.Provider, operation: migration.Operation,
			source: migration.SourceModel, target: migration.TargetModel,
			targetReasoningEffort: migration.TargetReasoningEffort, preserveSourceUsage: migration.PreserveSourceUsage,
		})
	}
	for identifier, definition := range definitions {
		registry.aliases[identifier.string()] = identifier
		for _, alias := range definition.aliases {
			normalizedAlias := strings.ToLower(strings.TrimSpace(alias))
			if normalizedAlias != constants.EmptyString {
				registry.aliases[normalizedAlias] = identifier
			}
		}
	}
	return registry
}

func applyDefaultEndpointOverrides(schema ProviderCatalogSchema, definitions map[providerID]providerDefinition, endpoints *Endpoints) {
	if endpoints == nil {
		return
	}
	operationEndpoints := map[string]string{
		ModelOperationText:      endpoints.GetResponsesURL(),
		ModelOperationDictation: endpoints.GetTranscriptionsURL(),
	}
	overriddenOperations := map[string]struct{}{}
	for _, provider := range schema.Providers {
		definition := definitions[providerID(provider.ID)]
		for transportIdentifier, transport := range definition.transports {
			if endpointURL := endpoints.providerTransportEndpoint(provider.ID, transportIdentifier, transport.endpoint); endpointURL != constants.EmptyString {
				transport.endpointURLOverride = endpointURL
				definition.transports[transportIdentifier] = transport
			}
		}
		for _, offering := range provider.Offerings {
			for _, operation := range offering.DefaultOperations {
				if _, overridden := overriddenOperations[operation]; overridden {
					continue
				}
				endpointURL := operationEndpoints[operation]
				if strings.TrimSpace(endpointURL) == constants.EmptyString {
					continue
				}
				transport := definition.transports[offering.Transport]
				if transport.endpoint.SettingField != constants.EmptyString {
					continue
				}
				if transport.endpointURLOverride == constants.EmptyString {
					transport.endpointURLOverride = endpointURL
					definition.transports[offering.Transport] = transport
				}
				overriddenOperations[operation] = struct{}{}
			}
		}
		definitions[definition.identifier] = definition
	}
}

func (registry *providerRegistry) forTenant(requestTenant tenant) *providerRegistry {
	definitions := make(map[providerID]providerDefinition, len(registry.definitions))
	for identifier, definition := range registry.definitions {
		definition.connectionValues = cloneStringMap(definition.connectionValues)
		definition.upstreamScope.tenant = requestTenant.identifier.string()
		definition.hostedGrantID = requestTenant.providerSettings[identifier].hostedGrantID
		if providerSettings, configured := requestTenant.providerSettings[identifier]; configured && definition.connectionOwnership == CatalogProviderConnectionTenant {
			definition.upstreamScope.account = providerSettings.connectionID
			definition.storeResponses = providerSettings.storeResponses
			for fieldIdentifier, value := range providerSettings.connectionValues {
				definition.connectionValues[fieldIdentifier] = value
			}
		}
		definitions[identifier] = definition
	}
	return &providerRegistry{
		catalog:         registry.catalog,
		replacements:    registry.replacements,
		definitions:     definitions,
		order:           registry.order,
		aliases:         registry.aliases,
		modelMigrations: registry.modelMigrations,
	}
}

func (registry *providerRegistry) modelMigrationsFor(schemaVersion int, provider string, operation string) []managedModelMigration {
	var matches []managedModelMigration
	for _, migration := range registry.modelMigrations[schemaVersion] {
		if migration.provider == provider && migration.operation == operation {
			matches = append(matches, migration)
		}
	}
	return matches
}

func (registry *providerRegistry) modelMigrationTarget(schemaVersion int, provider string, operation string, source string) (string, bool) {
	for _, migration := range registry.modelMigrationsFor(schemaVersion, provider, operation) {
		if migration.source == source {
			return migration.target, true
		}
	}
	return source, false
}

func cloneStringMap(values map[string]string) map[string]string {
	cloned := make(map[string]string, len(values))
	for key, value := range values {
		cloned[key] = value
	}
	return cloned
}

func (registry *providerRegistry) canonicalProviderID(rawProvider string) (providerID, error) {
	definition, providerError := registry.resolveProvider(rawProvider, constants.EmptyString)
	if providerError != nil {
		return providerID(""), providerError
	}
	return definition.identifier, nil
}

func (registry *providerRegistry) providerSummaries() []providerSummary {
	summaries := make([]providerSummary, 0, len(registry.order))
	for _, identifier := range registry.order {
		definition := registry.definitions[identifier]
		aliases := append([]string(nil), definition.aliases...)
		summaries = append(summaries, providerSummary{
			identifier:                definition.identifier.string(),
			label:                     definition.label,
			apiServiceLabel:           definition.apiServiceLabel,
			keyAcquisitionURL:         definition.keyAcquisitionURL,
			aliases:                   aliases,
			capabilities:              append([]string(nil), definition.capabilities...),
			resources:                 append([]ProviderCatalogResource(nil), definition.resources...),
			services:                  cloneProviderServices(definition.services),
			modelFamilies:             append([]ModelFamily(nil), definition.modelFamilies...),
			textDefaultModel:          definition.defaultTextModel.string(),
			textModels:                sortedTextModelSummaries(definition.textModels),
			supportsDictation:         definition.supportsDictation,
			transcriptionDefaultModel: definition.defaultTranscriptionModel.string(),
			transcriptionModels:       sortedDictationModels(definition.transcriptionModels),
			supportsSpeech:            definition.supportsSpeech,
			speechDefaultModel:        definition.defaultSpeechModel.string(),
			speechModels:              sortedDictationModels(definition.speechModels),
		})
	}
	return summaries
}

func (registry *providerRegistry) resolveProvider(rawProvider string, defaultProvider string) (providerDefinition, error) {
	providerCandidate := strings.TrimSpace(rawProvider)
	if providerCandidate == constants.EmptyString {
		providerCandidate = defaultProvider
	}
	normalizedProvider := newProviderID(providerCandidate)
	canonicalIdentifier, foundAlias := registry.aliases[normalizedProvider.string()]
	if !foundAlias {
		return providerDefinition{}, fmt.Errorf("%w: %s", ErrUnknownProvider, normalizedProvider.string())
	}
	return registry.definitions[canonicalIdentifier], nil
}

func validateReasoningEffortForResolvedTextRoute(provider providerDefinition, model textModelDefinition, effort string) error {
	if effort == constants.EmptyString {
		return nil
	}
	if !model.reasoningEffort.supports(effort) {
		return unsupportedReasoningEffortError(provider, model, effort)
	}
	return nil
}

func unsupportedReasoningEffortError(provider providerDefinition, model textModelDefinition, effort string) error {
	return fmt.Errorf("%w: provider=%s model=%s capability=reasoning_effort effort=%s", ErrUnsupportedCapability, provider.identifier.string(), model.string(), effort)
}

func (registry *providerRegistry) resolveTextRequest(rawProvider string, rawModel string, defaultProvider string, defaultModel string, webSearchEnabled bool) (providerDefinition, textModelDefinition, error) {
	definition, resolvedModel, resolutionError := registry.resolveTextModel(rawProvider, rawModel, defaultProvider, defaultModel, webSearchEnabled)
	if resolutionError != nil {
		return providerDefinition{}, textModelDefinition{}, resolutionError
	}
	if definition.hostedGrantID == "" && (definition.credentialFor(endpointKindText) == constants.EmptyString || definition.textEndpointURL == constants.EmptyString) {
		return definition, resolvedModel, fmt.Errorf("%w: provider=%s endpoint=%s", ErrProviderNotConfigured, definition.identifier.string(), endpointKindText)
	}
	return definition, resolvedModel, nil
}

func (registry *providerRegistry) resolveTextModel(rawProvider string, rawModel string, defaultProvider string, defaultModel string, webSearchEnabled bool) (providerDefinition, textModelDefinition, error) {
	definition, providerError := registry.resolveProvider(rawProvider, defaultProvider)
	if providerError != nil {
		return providerDefinition{}, textModelDefinition{}, providerError
	}
	modelIdentifier := strings.TrimSpace(rawModel)
	if modelIdentifier == constants.EmptyString {
		if strings.TrimSpace(defaultModel) != constants.EmptyString {
			modelIdentifier = defaultModel
		} else {
			modelIdentifier = definition.defaultTextModel.string()
		}
	}
	resolvedModel, modelError := resolveTextModelFromSet(definition.textModels, modelIdentifier)
	if modelError != nil {
		return providerDefinition{}, textModelDefinition{}, modelError
	}
	if webSearchEnabled && !resolvedModel.supportsWebSearch {
		return providerDefinition{}, textModelDefinition{}, fmt.Errorf("%w: provider=%s model=%s capability=web_search", ErrUnsupportedCapability, definition.identifier.string(), resolvedModel.string())
	}
	definition, _ = definition.resolvedTransport(resolvedModel.transportIdentifier)
	return definition, resolvedModel, nil
}

func (registry *providerRegistry) resolveDictationRequest(rawProvider string, rawModel string, defaultProvider string, defaultModel string) (providerDefinition, modelID, error) {
	definition, resolvedModel, resolutionError := registry.resolveDictationModel(rawProvider, rawModel, defaultProvider, defaultModel)
	if resolutionError != nil {
		return providerDefinition{}, modelID(""), resolutionError
	}
	model := definition.transcriptionModels[strings.ToLower(resolvedModel.string())]
	if !slices.Contains(model.operations, ModelOperationDictation) {
		return definition, resolvedModel, fmt.Errorf("%w: provider=%s model=%s endpoint=%s", ErrUnsupportedEndpoint, definition.identifier.string(), resolvedModel.string(), endpointKindDictation)
	}
	if definition.hostedGrantID == "" && (definition.credentialFor(endpointKindDictation) == constants.EmptyString || definition.transcriptionsURL == constants.EmptyString) {
		return definition, resolvedModel, fmt.Errorf("%w: provider=%s endpoint=%s", ErrProviderNotConfigured, definition.identifier.string(), endpointKindDictation)
	}
	return definition, resolvedModel, nil
}

func (registry *providerRegistry) resolveSpeechModel(rawProvider string, rawModel string) (providerDefinition, modelID, error) {
	definition, providerError := registry.resolveProvider(rawProvider, constants.EmptyString)
	if providerError != nil {
		return providerDefinition{}, modelID(""), providerError
	}
	if !definition.supportsSpeech {
		return providerDefinition{}, modelID(""), fmt.Errorf("%w: provider=%s endpoint=%s", ErrUnsupportedEndpoint, definition.identifier.string(), endpointKindDictation)
	}
	resolvedModel, modelError := resolveModelFromSet(definition.speechModels, strings.TrimSpace(rawModel))
	if modelError != nil {
		return providerDefinition{}, modelID(""), modelError
	}
	definition, _ = definition.resolvedTransport(definition.speechModels[strings.ToLower(resolvedModel.string())].transportIdentifier)
	return definition, resolvedModel, nil
}

func (registry *providerRegistry) resolveDictationModel(rawProvider string, rawModel string, defaultProvider string, defaultModel string) (providerDefinition, modelID, error) {
	definition, providerError := registry.resolveProvider(rawProvider, defaultProvider)
	if providerError != nil {
		return providerDefinition{}, modelID(""), providerError
	}
	if !definition.supportsDictation {
		return providerDefinition{}, modelID(""), fmt.Errorf("%w: provider=%s endpoint=%s", ErrUnsupportedEndpoint, definition.identifier.string(), endpointKindDictation)
	}
	modelIdentifier := strings.TrimSpace(rawModel)
	if modelIdentifier == constants.EmptyString {
		if strings.TrimSpace(rawProvider) == constants.EmptyString && strings.TrimSpace(defaultModel) != constants.EmptyString {
			modelIdentifier = defaultModel
		} else {
			modelIdentifier = definition.defaultTranscriptionModel.string()
		}
	}
	resolvedModel, modelError := resolveModelFromSet(definition.transcriptionModels, modelIdentifier)
	if modelError != nil {
		return providerDefinition{}, modelID(""), modelError
	}
	definition, _ = definition.resolvedTransport(definition.transcriptionModels[strings.ToLower(resolvedModel.string())].transportIdentifier)
	return definition, resolvedModel, nil
}

func resolveModelFromSet(modelIdentifiers map[string]dictationModelDefinition, rawModel string) (modelID, error) {
	resolvedModel := newModelID(rawModel)
	if modelDefinition, known := modelIdentifiers[strings.ToLower(resolvedModel.string())]; known {
		return modelDefinition.identifier, nil
	}
	return modelID(""), fmt.Errorf("%w: %s", ErrUnknownModel, resolvedModel.string())
}

func resolveTextModelFromSet(modelIdentifiers map[string]textModelDefinition, rawModel string) (textModelDefinition, error) {
	resolvedModel := newModelID(rawModel)
	if modelIdentifier, known := modelIdentifiers[strings.ToLower(resolvedModel.string())]; known {
		return modelIdentifier, nil
	}
	return textModelDefinition{}, fmt.Errorf("%w: %s", ErrUnknownModel, resolvedModel.string())
}

func sortedTextModelSummaries(modelIdentifiers map[string]textModelDefinition) []textModelSummary {
	modelsByIdentifier := map[string]textModelSummary{}
	modelIdentifiersByName := make([]string, 0, len(modelIdentifiers))
	for _, modelDefinition := range modelIdentifiers {
		modelIdentifier := modelDefinition.string()
		if _, seen := modelsByIdentifier[modelIdentifier]; seen {
			continue
		}
		modelsByIdentifier[modelIdentifier] = textModelSummary{
			identifier:      modelIdentifier,
			reasoningEffort: modelDefinition.reasoningEffort,
		}
		modelIdentifiersByName = append(modelIdentifiersByName, modelIdentifier)
	}
	sort.Strings(modelIdentifiersByName)
	models := make([]textModelSummary, 0, len(modelIdentifiersByName))
	for _, modelIdentifier := range modelIdentifiersByName {
		models = append(models, modelsByIdentifier[modelIdentifier])
	}
	return models
}

func sortedDictationModels(modelIdentifiers map[string]dictationModelDefinition) []string {
	models := make([]string, 0, len(modelIdentifiers))
	seenModels := map[string]struct{}{}
	for _, modelDefinition := range modelIdentifiers {
		modelIdentifierString := modelDefinition.identifier.string()
		if _, seen := seenModels[modelIdentifierString]; seen {
			continue
		}
		seenModels[modelIdentifierString] = struct{}{}
		models = append(models, modelIdentifierString)
	}
	sort.Strings(models)
	return models
}
