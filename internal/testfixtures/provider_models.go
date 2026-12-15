package testfixtures

import (
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/tyemirov/llm-proxy/internal/proxy"
	"github.com/tyemirov/llm-proxy/internal/testfixtures/catalogdata"
)

// ProtocolFixture identifies one disposable provider route for an executable component composition.
type ProtocolFixture struct {
	RequestCodec         string
	RequestVariation     string
	ResponseCodec        string
	ResponseVariation    string
	Provider             string
	Model                string
	Operation            string
	Lifecycle            string
	RequestProfile       string
	EndpointPath         string
	AuthenticationHeader string
	AuthenticationPrefix string
	Controls             []string
	MediaInputs          []string
	CallerTools          bool
	WebSearch            bool
}

// ProviderCatalogWithProtocolFixtures adds one disposable provider route for each executable codec composition.
func ProviderCatalogWithProtocolFixtures(testingInstance testing.TB) (*proxy.ProviderCatalog, []ProtocolFixture) {
	testingInstance.Helper()
	schema := ProviderCatalog(testingInstance).Schema()
	modelForFixture := func(identifier string) string {
		for modelIndex := range schema.Models {
			if schema.Models[modelIndex].ID == identifier {
				if schema.Models[modelIndex].Enabled == proxy.ModelEnabled {
					return identifier
				}
				fixtureModel := schema.Models[modelIndex]
				fixtureModel.ID = fmt.Sprintf("fixture-model-%d", len(schema.Models)+1)
				fixtureModel.Enabled = proxy.ModelEnabled
				schema.Models = append(schema.Models, fixtureModel)
				return fixtureModel.ID
			}
		}
		testingInstance.Fatalf("protocol fixture model is absent: %s", identifier)
		return ""
	}
	selected := map[string]bool{}
	fixtures := []ProtocolFixture{}
	for _, provider := range schema.Providers {
		if provider.Enabled == proxy.ModelDisabled {
			continue
		}
		for _, transport := range provider.Transports {
			for _, offering := range provider.Offerings {
				if offering.Transport != transport.ID {
					continue
				}
				for _, operation := range offering.Operations {
					if operation != proxy.ModelOperationText && operation != proxy.ModelOperationDictation {
						continue
					}
					components := transport.Components
					fixtureKey := strings.Join([]string{components.RequestCodec.ID, components.RequestCodec.Variation, components.ResponseCodec.ID, components.ResponseCodec.Variation, components.Execution.ID, operation}, "-")
					if selected[fixtureKey] {
						continue
					}
					fixtureProvider := provider
					fixtureProvider.ID = "fixture-" + strings.ReplaceAll(fixtureKey, "_", "-")
					fixtureProvider.Label = "Fixture " + fixtureKey
					fixtureProvider.APIServiceLabel = fixtureProvider.Label + " API"
					fixtureProvider.KeyAcquisitionURL = "https://fixture.example/keys"
					fixtureProvider.Aliases = nil
					fixtureProvider.Fields = append([]proxy.ProviderCatalogField(nil), provider.Fields...)
					for fieldIndex := range fixtureProvider.Fields {
						fixtureProvider.Fields[fieldIndex].Environment = ""
					}
					fixtureProvider.Transports = []proxy.ProviderCatalogTransport{transport}
					fixtureOffering := offering
					fixtureOffering.Enabled = proxy.ModelEnabled
					fixtureOffering.Model = modelForFixture(fixtureOffering.Model)
					fixtureOffering.Operations = []string{operation}
					fixtureOffering.DefaultOperations = []string{operation}
					fixtureOffering.Prices = append([]proxy.ProviderCatalogPrice(nil), fixtureOffering.Prices...)
					fixtureOffering.Prices = slices.DeleteFunc(fixtureOffering.Prices, func(price proxy.ProviderCatalogPrice) bool {
						return price.Operation != operation
					})
					fixtureProvider.Offerings = []proxy.ProviderCatalogOffering{fixtureOffering}
					if operation == proxy.ModelOperationDictation {
						for _, textOffering := range provider.Offerings {
							if !slices.Contains(textOffering.Operations, proxy.ModelOperationText) {
								continue
							}
							textOffering.Enabled = proxy.ModelEnabled
							textOffering.Model = modelForFixture(textOffering.Model)
							textOffering.Operations = []string{proxy.ModelOperationText}
							textOffering.DefaultOperations = []string{proxy.ModelOperationText}
							textOffering.Prices = append([]proxy.ProviderCatalogPrice(nil), textOffering.Prices...)
							textOffering.Prices = slices.DeleteFunc(textOffering.Prices, func(price proxy.ProviderCatalogPrice) bool {
								return price.Operation != proxy.ModelOperationText
							})
							fixtureProvider.Offerings = append(fixtureProvider.Offerings, textOffering)
							if textOffering.Transport != transport.ID {
								for _, textTransport := range provider.Transports {
									if textTransport.ID == textOffering.Transport {
										fixtureProvider.Transports = append(fixtureProvider.Transports, textTransport)
										break
									}
								}
							}
							break
						}
					}
					for transportIndex := range fixtureProvider.Transports {
						authentication := &fixtureProvider.Transports[transportIndex].Components.Authentication
						if authentication.Kind == proxy.CatalogAuthenticationBearer {
							authentication.Kind = proxy.CatalogAuthenticationHeader
							authentication.Header = "X-API-Key"
							authentication.Prefix = ""
						} else {
							authentication.Kind = proxy.CatalogAuthenticationBearer
							authentication.Header = "Authorization"
							authentication.Prefix = "Bearer "
						}
					}
					testVerificationBinding(&fixtureProvider)
					schema.Providers = append(schema.Providers, fixtureProvider)
					components = fixtureProvider.Transports[0].Components
					controls := make([]string, 0, len(offering.Controls))
					for _, control := range offering.Controls {
						controls = append(controls, control.ID)
					}
					fixtures = append(fixtures, ProtocolFixture{
						RequestCodec: components.RequestCodec.ID, RequestVariation: components.RequestCodec.Variation,
						ResponseCodec: components.ResponseCodec.ID, ResponseVariation: components.ResponseCodec.Variation,
						Provider: fixtureProvider.ID, Model: fixtureOffering.Model, Operation: operation, Lifecycle: components.Execution.ID,
						RequestProfile: offering.RequestProfile, EndpointPath: transport.Endpoint.Path,
						AuthenticationHeader: components.Authentication.Header, AuthenticationPrefix: components.Authentication.Prefix,
						Controls: controls, MediaInputs: append([]string(nil), offering.MediaInputs...),
						CallerTools: offering.CallerTools, WebSearch: offering.WebSearch,
					})
					selected[fixtureKey] = true
				}
			}
		}
	}
	catalog, catalogError := proxy.NewProviderCatalog(schema)
	if catalogError != nil {
		testingInstance.Fatalf("compile protocol fixture catalog: %v", catalogError)
	}
	return catalog, fixtures
}

var protocolProviderCatalog = sync.OnceValues(func() (*proxy.ProviderCatalog, error) {
	document, err := catalogdata.Read(catalogdata.ProtocolProviders)
	if err != nil {
		return nil, fmt.Errorf("read provider catalog: %w", err)
	}
	return proxy.ParseProviderCatalog(document)
})

// ProviderCatalog returns the fixed catalog used by protocol examples.
func ProviderCatalog(testingInstance testing.TB) *proxy.ProviderCatalog {
	testingInstance.Helper()
	catalog, err := protocolProviderCatalog()
	if err != nil {
		testingInstance.Fatalf("load provider catalog: %v", err)
	}
	return catalog
}

// ShippedProviderCatalog loads the actual service catalog for configuration
// acceptance and explicitly selected live qualification.
func ShippedProviderCatalog(t testing.TB) *proxy.ProviderCatalog {
	t.Helper()
	catalog, err := proxy.ParseProviderCatalog(catalogdata.YAML(t, catalogdata.ShippedProviders))
	if err != nil {
		t.Fatalf("parse shipped provider catalog: %v", err)
	}
	return catalog
}

// ProviderCatalogWithResourceVisibilityInterval returns a catalog with one provider's pollable text interval changed for timing-independent lifecycle tests.
func ProviderCatalogWithResourceVisibilityInterval(testingInstance testing.TB, providerIdentifier string, retryIntervalMilliseconds int) *proxy.ProviderCatalog {
	testingInstance.Helper()
	schema := ProviderCatalog(testingInstance).Schema()
	matchCount := 0
	for providerIndex := range schema.Providers {
		provider := &schema.Providers[providerIndex]
		if provider.ID != providerIdentifier {
			continue
		}
		for transportIndex := range provider.Transports {
			transport := &provider.Transports[transportIndex]
			if transport.Components.Execution.ResourceVisibility.RetryLimit == 0 {
				continue
			}
			transport.Components.Execution.ResourceVisibility.RetryIntervalMilliseconds = retryIntervalMilliseconds
			matchCount++
		}
	}
	if matchCount != 1 {
		testingInstance.Fatalf("provider %s pollable text transports=%d want=1", providerIdentifier, matchCount)
	}
	catalog, catalogError := proxy.NewProviderCatalog(schema)
	if catalogError != nil {
		testingInstance.Fatalf("compile provider catalog with test visibility interval: %v", catalogError)
	}
	return catalog
}

// ModelCatalog returns the normalized projection used by catalog assertions.
func ModelCatalog(testingInstance testing.TB) proxy.ModelCatalog {
	testingInstance.Helper()
	return ProviderCatalog(testingInstance).ModelCatalog()
}

// WithModelCatalog returns a configuration with the explicit provider catalog.
func WithModelCatalog(testingInstance testing.TB, configuration proxy.Configuration) proxy.Configuration {
	testingInstance.Helper()
	if configuration.ProviderCatalog == nil {
		configuration.ProviderCatalog = ProviderCatalog(testingInstance)
	}
	return WithUpstreamCapacity(testingInstance, configuration)
}

// ProviderCatalogFromModelCatalog compiles a strict test catalog from a normalized projection.
func ProviderCatalogFromModelCatalog(testingInstance testing.TB, modelCatalog proxy.ModelCatalog) *proxy.ProviderCatalog {
	testingInstance.Helper()
	catalog, catalogError := NewProviderCatalogFromModelCatalog(modelCatalog)
	if catalogError != nil {
		testingInstance.Fatalf("compile test provider catalog: %v", catalogError)
	}
	return catalog
}

// NewProviderCatalogFromModelCatalog returns strict construction errors to rejection tests.
func NewProviderCatalogFromModelCatalog(modelCatalog proxy.ModelCatalog) (*proxy.ProviderCatalog, error) {
	providerLabels := map[string]string{}
	providerDefinitions := map[string]proxy.CatalogProvider{}
	for _, provider := range modelCatalog.Providers {
		providerLabels[provider.ID] = provider.Label
		providerDefinitions[provider.ID] = provider
	}
	prices := map[string][]proxy.ProviderCatalogPrice{}
	for _, price := range modelCatalog.Prices {
		key := price.Provider + "\x00" + price.Model
		prices[key] = append(prices[key], proxy.ProviderCatalogPrice{
			Operation: price.Operation, Available: price.Available, Rates: price.Rates,
			MinimumCharge: price.MinimumCharge, Source: price.Source,
			LastVerified: price.LastVerified, UnavailableReason: price.UnavailableReason,
		})
	}
	providerIndexes := map[string]int{}
	transportIDs := map[string]string{}
	schema := proxy.ProviderCatalogSchema{
		SchemaVersion: proxy.ProviderCatalogSchemaVersion,
		Operations:    modelCatalog.Operations, Publishers: modelCatalog.Publishers,
		Families: modelCatalog.Families,
	}
	for _, model := range modelCatalog.Models {
		schema.Models = append(schema.Models, proxy.ProviderCatalogModel{ExactModel: model, Enabled: proxy.ModelEnabled})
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
			provider := proxy.ProviderCatalogProvider{
				ID: offering.Provider, Label: providerLabels[offering.Provider], APIServiceLabel: providerLabels[offering.Provider] + " API", ConnectionOwnership: proxy.CatalogProviderConnectionTenant, KeyAcquisitionURL: "https://provider.example/keys",
				Fields: []proxy.ProviderCatalogField{{
					ID: proxy.CatalogCredentialAPIKey, Label: "Test API key", Kind: proxy.CatalogProviderFieldKindCredential,
					Type: proxy.CatalogProviderFieldTypeOpaque, Required: true, Default: &empty, Secret: true,
					Validation: proxy.ProviderCatalogFieldValidation{MinimumLength: 1},
				}},
			}
			if offering.WireContract == proxy.CatalogProtocolDictatorSpeechV1 {
				provider.Fields = []proxy.ProviderCatalogField{
					{ID: "grpc_address", Label: "Test gRPC address", Kind: proxy.CatalogProviderFieldKindSetting, Type: proxy.CatalogProviderFieldTypeGRPCTarget, Required: true, Default: &empty, Validation: proxy.ProviderCatalogFieldValidation{MinimumLength: 1}},
					{ID: "grpc_auth_token", Label: "Test gRPC token", Kind: proxy.CatalogProviderFieldKindCredential, Type: proxy.CatalogProviderFieldTypeOpaque, Required: true, Default: &empty, Secret: true, Validation: proxy.ProviderCatalogFieldValidation{MinimumLength: 1}},
					{ID: "grpc_tls", Label: "Test gRPC TLS", Kind: proxy.CatalogProviderFieldKindSetting, Type: proxy.CatalogProviderFieldTypeBoolean, Required: true, Default: &empty, Validation: proxy.ProviderCatalogFieldValidation{MinimumLength: 1}},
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
			provider.Transports = append(provider.Transports, testProviderTransport(transportID, offering))
		}
		imageRoutes := proxy.CatalogImageRoutes{Responses: offering.ImageRoutes.Responses}
		if offering.ImageRoutes.Editing != "" {
			editKey := transportKey + "\x00editing"
			editID, exists := transportIDs[editKey]
			if !exists {
				editID = transportID + "-editing"
				transportIDs[editKey] = editID
				editTransport := testProviderTransport(editID, offering)
				editTransport.Endpoint.Path = "/images/edits"
				provider.Transports = append(provider.Transports, editTransport)
			}
			imageRoutes.Editing = editID
		}
		provider.Offerings = append(provider.Offerings, proxy.ProviderCatalogOffering{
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
		testVerificationBinding(provider)
		for offeringIndex := range provider.Offerings {
			offering := &provider.Offerings[offeringIndex]
			if offering.ImageRoutes.Responses != "" {
				offering.ImageRoutes.Responses = transportIDs[provider.ID+"\x00"+proxy.CatalogProtocolOpenAIResponses+"\x00pollable_resource"]
			}
		}
	}
	return proxy.NewProviderCatalog(schema)
}

func testProviderTransport(identifier string, offering proxy.ProviderOffering) proxy.ProviderCatalogTransport {
	requestCodec := proxy.ProviderCatalogCodecReference{ID: offering.WireContract}
	switch offering.WireContract {
	case proxy.CatalogProtocolOpenAIChatCompletions:
		requestCodec.Variation = proxy.CatalogProtocolVariationMaxTokens
	case proxy.CatalogProtocolMultipartTranscription:
		requestCodec.Variation = proxy.CatalogProtocolVariationTranscriptionModel
	case proxy.CatalogProtocolElevenLabsSpeech:
		requestCodec.Variation = "native_speed"
	}
	transport := proxy.ProviderCatalogTransport{
		ID:       identifier,
		Endpoint: proxy.ProviderCatalogEndpoint{Protocol: proxy.CatalogEndpointProtocolHTTP, Method: proxy.CatalogEndpointMethodPost, DefaultBaseURL: "https://provider.example", Path: testProviderProtocolPath(offering.WireContract)},
		Components: proxy.ProviderCatalogTransportComponents{
			RequestCodec: requestCodec, ResponseCodec: proxy.ProviderCatalogCodecReference{ID: offering.WireContract},
			Authentication: proxy.ProviderCatalogAuthentication{Kind: proxy.CatalogAuthenticationBearer, Field: proxy.CatalogCredentialAPIKey, Header: "Authorization", Prefix: "Bearer "},
			Execution:      proxy.ProviderCatalogExecutionReference{ID: offering.ExecutionLifecycle},
		},
	}
	if offering.WireContract == proxy.CatalogProtocolFALQueueImages {
		transport.ArtifactOrigins = []string{"https://fal.media"}
	}
	if offering.WireContract == proxy.CatalogProtocolDictatorSpeechV1 {
		transport.Endpoint = proxy.ProviderCatalogEndpoint{Protocol: proxy.CatalogEndpointProtocolGRPC, SettingField: "grpc_address"}
		transport.Components.Authentication = proxy.ProviderCatalogAuthentication{Kind: proxy.CatalogAuthenticationGRPCBearer, Field: "grpc_auth_token"}
	}
	if offering.ExecutionLifecycle == "pollable_resource" {
		switch offering.Provider {
		case proxy.ProviderNameOpenAI:
			transport.Components.Execution.ResourceVisibility = proxy.ProviderCatalogResourceVisibility{
				RetryIntervalMilliseconds: 2000,
				RetryLimit:                1,
				RetryStatusCodes:          []int{403, 404},
			}
		case proxy.ProviderNameGemini:
			transport.Components.Execution.ResourceVisibility = proxy.ProviderCatalogResourceVisibility{
				RetryIntervalMilliseconds: 5000,
				RetryLimit:                6,
				RetryStatusCodes:          []int{400, 403, 404},
			}
		}
	}
	if offering.WireContract == proxy.CatalogProtocolVertexGenerateContent {
		transport.Components.Authentication = proxy.ProviderCatalogAuthentication{Kind: proxy.CatalogAuthenticationHeader, Field: proxy.CatalogCredentialAPIKey, Header: "x-goog-api-key"}
	}
	if offering.WireContract == proxy.CatalogProtocolGeminiInteractions {
		transport.Components.Authentication = proxy.ProviderCatalogAuthentication{Kind: proxy.CatalogAuthenticationHeader, Field: proxy.CatalogCredentialAPIKey, Header: "x-goog-api-key"}
		transport.Headers = []proxy.ProviderCatalogHeader{{Name: "Api-Revision", Value: "2026-05-20"}}
	}
	if offering.WireContract == proxy.CatalogProtocolAnthropicMessages {
		transport.Components.Authentication = proxy.ProviderCatalogAuthentication{Kind: proxy.CatalogAuthenticationHeader, Field: proxy.CatalogCredentialAPIKey, Header: "x-api-key"}
		transport.Headers = []proxy.ProviderCatalogHeader{{Name: "anthropic-version", Value: "2023-06-01"}}
	}
	return transport
}

func testProviderProtocolPath(protocol string) string {
	switch protocol {
	case proxy.CatalogProtocolVertexGenerateContent:
		return "/publishers/google/models"
	case proxy.CatalogProtocolOpenAIResponses, proxy.CatalogProtocolXAIResponses, proxy.CatalogProtocolDashScopeResponses:
		return "/responses"
	case proxy.CatalogProtocolOpenAIChatCompletions:
		return "/chat/completions"
	case proxy.CatalogProtocolAnthropicMessages:
		return "/v1/messages"
	case proxy.CatalogProtocolGeminiInteractions:
		return "/interactions"
	case proxy.CatalogProtocolMultipartTranscription:
		return "/audio/transcriptions"
	case proxy.CatalogProtocolXAIVideosGenerations:
		return "/videos/generations"
	case proxy.CatalogProtocolFALQueueImages:
		return "/{model}"
	case proxy.CatalogProtocolOpenAIImages:
		return "/images/generations"
	default:
		return "/unsupported"
	}
}

func testVerificationBinding(provider *proxy.ProviderCatalogProvider) {
	for _, offering := range provider.Offerings {
		if slices.Contains(offering.Operations, proxy.ModelOperationText) && (provider.Verification.Transport == "" || slices.Contains(offering.DefaultOperations, proxy.ModelOperationText)) {
			provider.Verification = proxy.ProviderCatalogVerification{Transport: offering.Transport, Model: offering.Model}
		}
	}
	if provider.Verification.Transport != "" {
		return
	}
	for _, transport := range provider.Transports {
		if transport.Components.RequestCodec.ID == proxy.CatalogProtocolDictatorSpeechV1 {
			provider.Verification = proxy.ProviderCatalogVerification{Transport: transport.ID}
			provider.Resources = []proxy.ProviderCatalogResource{{Kind: "voices", Transport: transport.ID}}
			return
		}
	}
	transport := provider.Transports[0]
	transport.ID = "verification"
	transport.Endpoint = proxy.ProviderCatalogEndpoint{Protocol: proxy.CatalogEndpointProtocolHTTP, Method: proxy.CatalogEndpointMethodGet, DefaultBaseURL: "https://provider.example", Path: "/account"}
	transport.Headers = nil
	transport.ArtifactOrigins = nil
	transport.Components.RequestCodec = proxy.ProviderCatalogCodecReference{ID: proxy.CatalogProtocolJSONResource}
	transport.Components.ResponseCodec = proxy.ProviderCatalogCodecReference{ID: proxy.CatalogProtocolJSONResource}
	transport.Components.Execution = proxy.ProviderCatalogExecutionReference{ID: proxy.CatalogExecutionReadOnly}
	provider.Transports = append(provider.Transports, transport)
	provider.Verification = proxy.ProviderCatalogVerification{Transport: transport.ID}
}
