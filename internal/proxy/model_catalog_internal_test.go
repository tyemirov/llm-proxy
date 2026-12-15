package proxy

import (
	"fmt"
	"slices"
	"sync"
	"testing"

	"github.com/tyemirov/llm-proxy/internal/testfixtures/catalogdata"
)

func internalShippedProviderCatalog(t testing.TB) *ProviderCatalog {
	t.Helper()
	catalog, err := ParseProviderCatalog(catalogdata.YAML(t, catalogdata.ShippedProviders))
	if err != nil {
		t.Fatalf("parse shipped provider catalog: %v", err)
	}
	return catalog
}

var internalProtocolProviderCatalogSnapshot = sync.OnceValue(func() *ProviderCatalog {
	document, readError := catalogdata.Read(catalogdata.ProtocolProviders)
	if readError != nil {
		panic(readError)
	}
	catalog, catalogError := ParseProviderCatalog(document)
	if catalogError != nil {
		panic(catalogError)
	}
	return catalog
})

// internalCanonicalProviderCatalog provides a detached copy of the fixed
// protocol examples. Use internalShippedProviderCatalog for service acceptance.
func internalCanonicalProviderCatalog() *ProviderCatalog {
	catalog := internalProtocolProviderCatalogSnapshot()
	return &ProviderCatalog{
		schema:        cloneProviderCatalogSchema(catalog.schema),
		runtimeSchema: cloneProviderCatalogSchema(catalog.runtimeSchema),
		modelCatalog:  cloneModelCatalog(catalog.modelCatalog),
	}
}

func internalTestModelCatalog(offerings ...ProviderOffering) ModelCatalog {
	providers := []CatalogProvider{
		{ID: ProviderNameOpenAI, Label: "OpenAI", CredentialKinds: []string{CatalogCredentialAPIKey}},
		{ID: ProviderNameDeepSeek, Label: "DeepSeek", CredentialKinds: []string{CatalogCredentialAPIKey}},
		{ID: ProviderNameDashScope, Label: "DashScope", CredentialKinds: []string{CatalogCredentialAPIKey}},
		{ID: ProviderNameMoonshot, Label: "Moonshot", CredentialKinds: []string{CatalogCredentialAPIKey}},
		{ID: ProviderNameMiniMax, Label: "MiniMax", CredentialKinds: []string{CatalogCredentialAPIKey}},
		{ID: ProviderNameSiliconFlow, Label: "SiliconFlow", CredentialKinds: []string{CatalogCredentialAPIKey}},
		{ID: ProviderNameZAI, Label: "Z.AI", CredentialKinds: []string{CatalogCredentialAPIKey}},
		{ID: ProviderNameGemini, Label: "Gemini", CredentialKinds: []string{CatalogCredentialAPIKey}},
		{ID: ProviderNameAnthropic, Label: "Anthropic", CredentialKinds: []string{CatalogCredentialAPIKey}},
		{ID: ProviderNameMeta, Label: "Meta", CredentialKinds: []string{CatalogCredentialAPIKey}},
		{ID: ProviderNameXAI, Label: "xAI", CredentialKinds: []string{CatalogCredentialAPIKey}},
	}
	models := []ExactModel{}
	modelIndexes := map[string]int{}
	for offeringIndex := range offerings {
		offering := &offerings[offeringIndex]
		if offering.ProviderModel == "" {
			offering.ProviderModel = offering.Model
		}
		if slices.Contains(offering.Operations, ModelOperationText) {
			internalConfigureTextOffering(offering)
		} else if slices.Contains(offering.Operations, ModelOperationDictation) {
			offering.WireContract = CatalogWireContractMultipartTranscription
			offering.ExecutionLifecycle = string(textExecutionLifecycleSynchronousCompletion)
		}
		modelIndex, found := modelIndexes[offering.Model]
		if !found {
			modelIndex = len(models)
			modelIndexes[offering.Model] = modelIndex
			models = append(models, ExactModel{
				ID: offering.Model, Publisher: "test", Family: "test", Version: offering.Model,
			})
		}
		for _, operation := range offering.Operations {
			if !slices.Contains(models[modelIndex].Operations, operation) {
				models[modelIndex].Operations = append(models[modelIndex].Operations, operation)
			}
		}
		for _, mediaInput := range offering.MediaInputs {
			if !slices.Contains(models[modelIndex].MediaInputs, mediaInput) {
				models[modelIndex].MediaInputs = append(models[modelIndex].MediaInputs, mediaInput)
			}
		}
	}
	prices := make([]CatalogPriceDescriptor, 0)
	for _, offering := range offerings {
		for _, operation := range offering.Operations {
			prices = append(prices, CatalogPriceDescriptor{
				Provider: offering.Provider, Model: offering.Model, Operation: operation,
				Source: "https://example.com/pricing", LastVerified: "2026-08-10", UnavailableReason: "Test price is unavailable.",
			})
		}
	}
	return ModelCatalog{
		Revision: "2026-08-10.test.1",
		Operations: []ModelOperationKind{
			{ID: ModelOperationText, InputArtifacts: []string{CatalogArtifactText, CatalogArtifactImage, CatalogArtifactAudio}, OutputArtifacts: []string{CatalogArtifactText}},
			{ID: ModelOperationDictation, InputArtifacts: []string{CatalogArtifactAudio}, OutputArtifacts: []string{CatalogArtifactText}},
			{ID: ModelOperationVideoGeneration, InputArtifacts: []string{CatalogArtifactText, CatalogArtifactImage}, OutputArtifacts: []string{CatalogArtifactVideo}},
		},
		Providers:  providers,
		Publishers: []ModelPublisher{{ID: "test", Label: "Test"}},
		Families: []ModelFamily{{
			ID: "test", Publisher: "test", Label: "Test", WeightAccess: ModelWeightAccessProprietary,
		}},
		Models:    models,
		Offerings: offerings,
		Prices:    prices,
	}
}

func internalTestProviderCatalog(modelCatalog ModelCatalog) *ProviderCatalog {
	providerLabels := map[string]string{}
	providerDefinitions := map[string]CatalogProvider{}
	for _, provider := range modelCatalog.Providers {
		providerLabels[provider.ID] = provider.Label
		providerDefinitions[provider.ID] = provider
	}
	prices := map[string][]ProviderCatalogPrice{}
	for _, price := range modelCatalog.Prices {
		key := price.Provider + "\x00" + price.Model
		prices[key] = append(prices[key], ProviderCatalogPrice{
			Operation: price.Operation, Available: price.Available, Rates: price.Rates,
			MinimumCharge: price.MinimumCharge, Source: price.Source,
			LastVerified: price.LastVerified, UnavailableReason: price.UnavailableReason,
		})
	}
	providerIndexes := map[string]int{}
	transportIDs := map[string]string{}
	schema := ProviderCatalogSchema{
		SchemaVersion: ProviderCatalogSchemaVersion,
		Operations:    modelCatalog.Operations,
		Publishers:    modelCatalog.Publishers,
		Families:      modelCatalog.Families,
	}
	for _, model := range modelCatalog.Models {
		schema.Models = append(schema.Models, ProviderCatalogModel{ExactModel: model, Enabled: ModelEnabled})
	}
	empty := ""
	for _, offering := range modelCatalog.Offerings {
		if offering.Created == 0 {
			offering.Created = 1700000000
		}
		providerIndex, found := providerIndexes[offering.Provider]
		if !found {
			providerIndex = len(schema.Providers)
			providerIndexes[offering.Provider] = providerIndex
			provider := ProviderCatalogProvider{
				ID: offering.Provider, Label: providerLabels[offering.Provider], APIServiceLabel: providerLabels[offering.Provider] + " API", ConnectionOwnership: CatalogProviderConnectionTenant, KeyAcquisitionURL: "https://provider.example/keys",
				Fields: []ProviderCatalogField{{
					ID: CatalogCredentialAPIKey, Label: "Test API key", Kind: CatalogProviderFieldKindCredential,
					Type: CatalogProviderFieldTypeOpaque, Required: true, Default: &empty, Secret: true,
					Validation: ProviderCatalogFieldValidation{MinimumLength: 1},
				}},
			}
			if offering.WireContract == CatalogProtocolDictatorSpeechV1 {
				provider.Fields = []ProviderCatalogField{
					{ID: "grpc_address", Label: "Test gRPC address", Kind: CatalogProviderFieldKindSetting, Type: CatalogProviderFieldTypeGRPCTarget, Required: true, Default: &empty, Validation: ProviderCatalogFieldValidation{MinimumLength: 1}},
					{ID: "grpc_auth_token", Label: "Test gRPC token", Kind: CatalogProviderFieldKindCredential, Type: CatalogProviderFieldTypeOpaque, Required: true, Default: &empty, Secret: true, Validation: ProviderCatalogFieldValidation{MinimumLength: 1}},
					{ID: "grpc_tls", Label: "Test gRPC TLS", Kind: CatalogProviderFieldKindSetting, Type: CatalogProviderFieldTypeBoolean, Required: true, Default: &empty, Validation: ProviderCatalogFieldValidation{MinimumLength: 1}},
				}
			}
			schema.Providers = append(schema.Providers, provider)
		}
		provider := &schema.Providers[providerIndex]
		transportKey := offering.Provider + "\x00" + offering.WireContract + "\x00" + offering.ExecutionLifecycle
		transportID, transportFound := transportIDs[transportKey]
		if !transportFound {
			transportID = fmt.Sprintf("transport-%d", len(provider.Transports)+1)
			transportIDs[transportKey] = transportID
			transport := internalTestProviderTransport(transportID, offering)
			provider.Transports = append(provider.Transports, transport)
		}
		imageRoutes := CatalogImageRoutes{Responses: offering.ImageRoutes.Responses}
		if offering.ImageRoutes.Editing != "" {
			editKey := transportKey + "\x00editing"
			editID, exists := transportIDs[editKey]
			if !exists {
				editID = transportID + "-editing"
				transportIDs[editKey] = editID
				editTransport := internalTestProviderTransport(editID, offering)
				editTransport.Endpoint.Path = "/images/edits"
				provider.Transports = append(provider.Transports, editTransport)
			}
			imageRoutes.Editing = editID
		}
		provider.Offerings = append(provider.Offerings, ProviderCatalogOffering{
			Model: offering.Model, UpstreamModel: offering.ProviderModel, Transport: transportID,
			ImageRoutes: imageRoutes,
			Operations:  offering.Operations, DefaultOperations: offering.DefaultOperations,
			RequestProfile: offering.RequestProfile, WebSearch: offering.WebSearch, CallerTools: offering.CallerTools, Created: offering.Created,
			OutputTokenLimit: offering.OutputTokenLimit, ReasoningEffort: offering.ReasoningEffort,
			MediaInputs: offering.MediaInputs, MediaLimits: offering.MediaLimits,
			Controls: offering.Controls, Limits: offering.Limits,
			Prices: prices[offering.Provider+"\x00"+offering.Model],
		})
	}
	for providerIndex := range schema.Providers {
		provider := &schema.Providers[providerIndex]
		internalTestVerificationBinding(provider)
		for offeringIndex := range provider.Offerings {
			offering := &provider.Offerings[offeringIndex]
			if offering.ImageRoutes.Responses != "" {
				offering.ImageRoutes.Responses = transportIDs[provider.ID+"\x00"+CatalogProtocolOpenAIResponses+"\x00pollable_resource"]
			}
		}
	}
	catalog, catalogError := NewProviderCatalog(schema)
	if catalogError != nil {
		panic(catalogError)
	}
	return catalog
}

func newInternalTestProviderRegistry(configuration Configuration) *providerRegistry {
	configuration.ProviderCatalog = internalTestProviderCatalog(configuration.ModelCatalog)
	return newProviderRegistry(configuration)
}

func internalTestProviderTransport(identifier string, offering ProviderOffering) ProviderCatalogTransport {
	protocol := offering.WireContract
	for _, provider := range internalCanonicalProviderCatalog().schema.Providers {
		for _, template := range provider.Transports {
			if template.Components.RequestCodec.ID != protocol || template.Components.Execution.ID != offering.ExecutionLifecycle {
				continue
			}
			template.ID = identifier
			if protocol == CatalogProtocolDictatorSpeechV1 {
				return template
			}
			template.Components.Authentication.Field = CatalogCredentialAPIKey
			template.Endpoint = ProviderCatalogEndpoint{
				Protocol: CatalogEndpointProtocolHTTP, Method: CatalogEndpointMethodPost, DefaultBaseURL: "https://provider.example", Path: internalTestProviderProtocolPath(protocol),
			}
			return template
		}
	}
	return ProviderCatalogTransport{ID: identifier, Components: ProviderCatalogTransportComponents{
		RequestCodec: ProviderCatalogCodecReference{ID: protocol}, ResponseCodec: ProviderCatalogCodecReference{ID: protocol},
		Authentication: ProviderCatalogAuthentication{Field: CatalogCredentialAPIKey},
		Execution:      ProviderCatalogExecutionReference{ID: offering.ExecutionLifecycle},
	}}
}

func internalTestProviderProtocolPath(protocol string) string {
	switch protocol {
	case CatalogProtocolFALQueueImages:
		return "/{model}"
	case CatalogProtocolOpenAIResponses:
		return "/responses"
	case CatalogProtocolOpenAIChatCompletions:
		return "/chat/completions"
	case CatalogProtocolAnthropicMessages:
		return "/v1/messages"
	case CatalogProtocolVertexGenerateContent:
		return "/publishers/google/models"
	case CatalogProtocolGeminiInteractions:
		return "/interactions"
	case CatalogProtocolMultipartTranscription:
		return "/audio/transcriptions"
	case CatalogProtocolXAIVideosGenerations:
		return "/videos/generations"
	default:
		return "/unsupported"
	}
}

func internalTestOffering(provider string, model string, operations []string, defaults []string) ProviderOffering {
	offering := ProviderOffering{
		Provider: provider, Model: model, ProviderModel: model,
		Operations: append([]string(nil), operations...), DefaultOperations: append([]string(nil), defaults...),
	}
	if slices.Contains(operations, ModelOperationText) {
		internalConfigureTextOffering(&offering)
	} else if slices.Contains(operations, ModelOperationDictation) {
		offering.WireContract = CatalogWireContractMultipartTranscription
		offering.ExecutionLifecycle = string(textExecutionLifecycleSynchronousCompletion)
	}
	return offering
}

func internalConfigureTextOffering(offering *ProviderOffering) {
	if offering.WireContract == "" {
		switch offering.Provider {
		case ProviderNameOpenAI:
			offering.WireContract = string(textWireContractOpenAIResponses)
			offering.ExecutionLifecycle = string(textExecutionLifecyclePollableResource)
			offering.RequestProfile = string(requestProfileOpenAIResponsesTemperatureTools)
		case ProviderNameGemini:
			offering.WireContract = string(textWireContractGeminiInteractions)
			offering.ExecutionLifecycle = string(textExecutionLifecycleSynchronousCompletion)
		case ProviderNameAnthropic:
			offering.WireContract = string(textWireContractAnthropicMessages)
			offering.ExecutionLifecycle = string(textExecutionLifecycleSynchronousCompletion)
			if offering.OutputTokenLimit == 0 {
				offering.OutputTokenLimit = 1024
			}
		default:
			offering.WireContract = string(textWireContractOpenAIChatCompletions)
			offering.ExecutionLifecycle = string(textExecutionLifecycleSynchronousCompletion)
		}
	}
	if offering.MediaExecutionLifecycle == "" && len(offering.MediaInputs) > 0 {
		offering.MediaExecutionLifecycle = offering.ExecutionLifecycle
		if offering.WireContract == string(textWireContractGeminiInteractions) {
			offering.MediaExecutionLifecycle = string(textExecutionLifecycleSynchronousCompletion)
		}
	}
}

func internalTestVerificationBinding(provider *ProviderCatalogProvider) {
	for _, offering := range provider.Offerings {
		if slices.Contains(offering.Operations, ModelOperationText) && (provider.Verification.Transport == "" || slices.Contains(offering.DefaultOperations, ModelOperationText)) {
			provider.Verification = ProviderCatalogVerification{Transport: offering.Transport, Model: offering.Model}
		}
	}
	if provider.Verification.Transport != "" {
		return
	}
	for _, transport := range provider.Transports {
		if transport.Components.RequestCodec.ID == CatalogProtocolDictatorSpeechV1 {
			provider.Verification = ProviderCatalogVerification{Transport: transport.ID}
			provider.Resources = []ProviderCatalogResource{{Kind: "voices", Transport: transport.ID}}
			return
		}
	}
	transport := provider.Transports[0]
	transport.ID = "verification"
	transport.Endpoint = ProviderCatalogEndpoint{Protocol: CatalogEndpointProtocolHTTP, Method: CatalogEndpointMethodGet, DefaultBaseURL: "https://provider.example", Path: "/account"}
	transport.Headers = nil
	transport.ArtifactOrigins = nil
	transport.Components.RequestCodec = ProviderCatalogCodecReference{ID: CatalogProtocolJSONResource}
	transport.Components.ResponseCodec = ProviderCatalogCodecReference{ID: CatalogProtocolJSONResource}
	transport.Components.Execution = ProviderCatalogExecutionReference{ID: CatalogExecutionReadOnly}
	provider.Transports = append(provider.Transports, transport)
	provider.Verification = ProviderCatalogVerification{Transport: transport.ID}
}
