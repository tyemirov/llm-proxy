package proxy

import (
	"strings"

	"github.com/tyemirov/llm-proxy/internal/constants"
)

const (
	// ProviderNameOpenAI identifies the OpenAI provider.
	ProviderNameOpenAI = "openai"
	// ProviderNameTypeSafe identifies the TypeSafe System One provider.
	ProviderNameTypeSafe = "typesafe"
	// ProviderNameBaidu identifies international Baidu Qianfan routing.
	ProviderNameBaidu = "baidu"
	// ProviderNameDeepSeek identifies the DeepSeek provider.
	ProviderNameDeepSeek = "deepseek"
	// ProviderNameDashScope identifies Alibaba Cloud Model Studio DashScope-compatible routing.
	ProviderNameDashScope = "dashscope"
	// ProviderNameMoonshot identifies Moonshot/Kimi routing.
	ProviderNameMoonshot = "moonshot"
	// ProviderNameMiniMax identifies MiniMax routing.
	ProviderNameMiniMax = "minimax"
	// ProviderNameSiliconFlow identifies SiliconFlow routing.
	ProviderNameSiliconFlow = "siliconflow"
	// ProviderNameZAI identifies international Z.AI routing.
	ProviderNameZAI = "zai"
	// ProviderNameGemini identifies Google Gemini routing.
	ProviderNameGemini = "gemini"
	// ProviderNameAnthropic identifies Anthropic Claude routing.
	ProviderNameAnthropic = "anthropic"
	// ProviderNameMeta identifies Meta Model API routing.
	ProviderNameMeta = "meta"
	// ProviderNameXAI identifies the xAI credential and routing boundary.
	ProviderNameXAI = "xai"
	// ProviderNameDictator identifies the deployment-owned Dictator speech runtime.
	ProviderNameDictator = "dictator"
)

const (
	// ModelNameDictatorHiggsTTS3 selects the Higgs TTS 3 native gRPC engine.
	ModelNameDictatorHiggsTTS3 = "higgs-tts-3"
	// ModelNameDictatorSileroRU selects the Silero native gRPC engine.
	ModelNameDictatorSileroRU = "silero-ru"
	// ModelNameDictatorPocketTTS selects the Pocket TTS native gRPC engine.
	ModelNameDictatorPocketTTS = "pocket-tts"
)

const (
	providerAliasQwen   = "qwen"
	providerAliasKimi   = "kimi"
	providerAliasClaude = "claude"
)

type endpointKind string

const (
	endpointKindText      endpointKind = "text"
	endpointKindDictation endpointKind = "dictation"
)

type textWireContract string

const (
	textWireContractOpenAIResponses       textWireContract = "openai_responses"
	textWireContractDashScopeResponses    textWireContract = "dashscope_responses"
	textWireContractXAIResponses          textWireContract = "xai_responses"
	textWireContractOpenAIChatCompletions textWireContract = "openai_chat_completions"
	textWireContractVertexGenerateContent textWireContract = "vertex_generate_content"
	textWireContractGeminiInteractions    textWireContract = "gemini_interactions"
	textWireContractAnthropicMessages     textWireContract = "anthropic_messages"
)

type textExecutionLifecycle string

const (
	textExecutionLifecycleSynchronousCompletion textExecutionLifecycle = "synchronous_completion"
	textExecutionLifecyclePollableResource      textExecutionLifecycle = "pollable_resource"
)

type textRouteCapabilities struct {
	wireContract       textWireContract
	executionLifecycle textExecutionLifecycle
}

var (
	vertexGenerateContentRouteCapabilities   = textRouteCapabilities{wireContract: textWireContractVertexGenerateContent, executionLifecycle: textExecutionLifecycleSynchronousCompletion}
	openAIResponsesPollableRouteCapabilities = textRouteCapabilities{
		wireContract:       textWireContractOpenAIResponses,
		executionLifecycle: textExecutionLifecyclePollableResource,
	}
	dashScopeResponsesSynchronousRouteCapabilities = textRouteCapabilities{
		wireContract:       textWireContractDashScopeResponses,
		executionLifecycle: textExecutionLifecycleSynchronousCompletion,
	}
	xaiResponsesSynchronousRouteCapabilities = textRouteCapabilities{
		wireContract:       textWireContractXAIResponses,
		executionLifecycle: textExecutionLifecycleSynchronousCompletion,
	}
	openAIChatCompletionsSynchronousRouteCapabilities = textRouteCapabilities{
		wireContract:       textWireContractOpenAIChatCompletions,
		executionLifecycle: textExecutionLifecycleSynchronousCompletion,
	}
	geminiInteractionsPollableRouteCapabilities = textRouteCapabilities{
		wireContract:       textWireContractGeminiInteractions,
		executionLifecycle: textExecutionLifecyclePollableResource,
	}
	geminiInteractionsSynchronousRouteCapabilities = textRouteCapabilities{
		wireContract:       textWireContractGeminiInteractions,
		executionLifecycle: textExecutionLifecycleSynchronousCompletion,
	}
	anthropicMessagesSynchronousRouteCapabilities = textRouteCapabilities{
		wireContract:       textWireContractAnthropicMessages,
		executionLifecycle: textExecutionLifecycleSynchronousCompletion,
	}
)

type chatCompletionTokenLimitParameter string

const (
	chatCompletionTokenLimitMaxTokens           chatCompletionTokenLimitParameter = "max_tokens"
	chatCompletionTokenLimitMaxCompletionTokens chatCompletionTokenLimitParameter = "max_completion_tokens"
)

type providerID string

func newProviderID(rawIdentifier string) providerID {
	normalizedIdentifier := strings.ToLower(strings.TrimSpace(rawIdentifier))
	return providerID(normalizedIdentifier)
}

func (identifier providerID) string() string {
	return string(identifier)
}

type modelID string

func newModelID(rawIdentifier string) modelID {
	normalizedIdentifier := strings.TrimSpace(rawIdentifier)
	return modelID(normalizedIdentifier)
}

func (identifier modelID) string() string {
	return string(identifier)
}

type modelRequestProfile string

const (
	requestProfileMiniMaxChatCompletions          modelRequestProfile = "minimax_chat_completions"
	requestProfileOpenAIResponsesTemperature      modelRequestProfile = "openai_responses_temperature"
	requestProfileOpenAIResponsesTemperatureTools modelRequestProfile = "openai_responses_temperature_tools"
	requestProfileOpenAIResponsesReasoningTools   modelRequestProfile = "openai_responses_reasoning_tools"
)

type reasoningEffortAdapter string

const (
	reasoningEffortAdapterVertexGenerateContent   reasoningEffortAdapter = "vertex_generate_content"
	reasoningEffortAdapterNone                    reasoningEffortAdapter = ""
	reasoningEffortAdapterDashScopeResponses      reasoningEffortAdapter = "dashscope_responses"
	reasoningEffortAdapterXAIResponses            reasoningEffortAdapter = "xai_responses"
	reasoningEffortAdapterOpenAIResponses         reasoningEffortAdapter = "openai_responses"
	reasoningEffortAdapterOpenAIChatCompletions   reasoningEffortAdapter = "openai_chat_completions"
	reasoningEffortAdapterChatCompletionsThinking reasoningEffortAdapter = "chat_completions_thinking"
	reasoningEffortAdapterGeminiInteractions      reasoningEffortAdapter = "gemini_interactions"
	reasoningEffortAdapterAnthropicMessages       reasoningEffortAdapter = "anthropic_messages"
)

type reasoningEffortCapability struct {
	adapter reasoningEffortAdapter
	efforts []string
}

// reasoningEffortAdapterSupportedValues is the adapter's accepted vocabulary;
// each configured text route owns the ordered subset it exposes.
var reasoningEffortAdapterSupportedValues = map[reasoningEffortAdapter]map[string]struct{}{
	reasoningEffortAdapterVertexGenerateContent: {"minimal": {}, "low": {}, "medium": {}, "high": {}, "xhigh": {}},
	reasoningEffortAdapterDashScopeResponses:    {"none": {}, "low": {}, "medium": {}, "high": {}, "xhigh": {}},
	reasoningEffortAdapterXAIResponses:          {"none": {}, "low": {}, "medium": {}, "high": {}, "xhigh": {}},
	reasoningEffortAdapterOpenAIResponses: {
		"none":    {},
		"minimal": {},
		"low":     {},
		"medium":  {},
		"high":    {},
		"xhigh":   {},
		"max":     {},
	},
	reasoningEffortAdapterOpenAIChatCompletions: {
		"none":    {},
		"minimal": {},
		"low":     {},
		"medium":  {},
		"high":    {},
		"xhigh":   {},
		"max":     {},
	},
	reasoningEffortAdapterChatCompletionsThinking: {
		"none": {}, "low": {}, "high": {}, "max": {},
	},
	reasoningEffortAdapterGeminiInteractions: {
		"minimal": {},
		"low":     {},
		"medium":  {},
		"high":    {},
	},
	reasoningEffortAdapterAnthropicMessages: {
		"low": {}, "medium": {}, "high": {}, "xhigh": {}, "max": {},
	},
}

func knownReasoningEffortAdapter(adapter reasoningEffortAdapter) bool {
	_, known := reasoningEffortAdapterSupportedValues[adapter]
	return known
}

func reasoningEffortAdapterSupports(adapter reasoningEffortAdapter, effort string) bool {
	_, supported := reasoningEffortAdapterSupportedValues[adapter][effort]
	return supported
}

func (capability *reasoningEffortCapability) supports(effort string) bool {
	if capability == nil {
		return false
	}
	for _, configuredEffort := range capability.efforts {
		if configuredEffort == effort {
			return true
		}
	}
	return false
}

type textModelDefinition struct {
	callerTools      bool
	structuredOutput *StructuredOutputPolicy

	identifier              modelID
	providerIdentifier      modelID
	transportIdentifier     string
	wireContract            textWireContract
	executionLifecycle      textExecutionLifecycle
	mediaExecutionLifecycle textExecutionLifecycle
	routeAdapter            textRouteAdapter
	requestProfile          modelRequestProfile
	supportsWebSearch       bool
	outputTokenLimit        int
	hasOutputTokenLimit     bool
	reasoningEffort         *reasoningEffortCapability
	chatResponsePolicy      chatCompletionResponsePolicy
	generationControls      map[string]CatalogControl
	imageMIMETypes          []string
	mediaInputs             map[messageMediaType]struct{}
	mediaLimits             []CatalogMediaLimit
}

func (definition textModelDefinition) string() string {
	return definition.identifier.string()
}

func (definition textModelDefinition) providerString() string {
	return definition.providerIdentifier.string()
}

func (definition textModelDefinition) supportsMediaInput(mediaInput messageMediaType) bool {
	_, supported := definition.mediaInputs[mediaInput]
	return supported
}

type typedDecisionModelDefinition struct {
	identifier          modelID
	providerIdentifier  modelID
	transportIdentifier string
}

type providerDefinition struct {
	typedDecisionModels       map[string]typedDecisionModelDefinition
	defaultTypedDecisionModel modelID
	hostedGrantID             string
	upstreamScope             upstreamRequestScope
	identifier                providerID
	connectionOwnership       string
	label                     string
	apiServiceLabel           string
	keyAcquisitionURL         string
	aliases                   []string
	capabilities              []string
	modelFamilies             []ModelFamily
	fields                    map[string]ProviderCatalogField
	fieldOrder                []string
	connectionValues          map[string]string
	storeResponses            *bool
	transports                map[string]providerTransportDefinition
	verification              ProviderCatalogVerification
	resources                 []ProviderCatalogResource
	services                  []ProviderCatalogService
	activeTransport           providerTransportDefinition
	textAPIKey                string
	textBaseURL               string
	textEndpointURL           string
	transcriptionAPIKey       string
	transcriptionsURL         string
	defaultTextModel          modelID
	defaultTranscriptionModel modelID
	defaultSpeechModel        modelID
	transcriptionModelField   string
	textModels                map[string]textModelDefinition
	transcriptionModels       map[string]dictationModelDefinition
	speechModels              map[string]dictationModelDefinition
	mediaModels               map[string]struct{}
	supportsDictation         bool
	supportsSpeech            bool
	chatTokenLimitParameter   chatCompletionTokenLimitParameter
}

type dictationModelDefinition struct {
	identifier          modelID
	providerIdentifier  modelID
	transportIdentifier string
	operations          []string
}

type providerTransportDefinition struct {
	artifactOrigins     []string
	identifier          string
	endpoint            ProviderCatalogEndpoint
	authentication      ProviderCatalogAuthentication
	headers             []ProviderCatalogHeader
	requestCodec        string
	responseCodec       string
	lifecycle           textExecutionLifecycle
	resourceVisibility  pollableResourceVisibilityPolicy
	protocolParameters  providerProtocolParameters
	endpointURLOverride string
}

func (definition providerDefinition) resolvedTransport(transportIdentifier string) (providerDefinition, bool) {
	transport, found := definition.transports[transportIdentifier]
	if !found {
		return providerDefinition{}, false
	}
	baseURL := transport.endpoint.DefaultBaseURL
	if transport.endpoint.SettingField != constants.EmptyString {
		baseURL = definition.connectionValues[transport.endpoint.SettingField]
	}
	definition.activeTransport = transport
	definition.textBaseURL = strings.TrimRight(baseURL, "/")
	definition.textEndpointURL = definition.textBaseURL + transport.endpoint.Path
	if transport.endpointURLOverride != constants.EmptyString {
		definition.textEndpointURL = transport.endpointURLOverride
		definition.textBaseURL = strings.TrimSuffix(transport.endpointURLOverride, transport.endpoint.Path)
	}
	definition.textAPIKey = definition.connectionValues[transport.authentication.Field]
	definition.transcriptionAPIKey = definition.textAPIKey
	definition.transcriptionsURL = definition.textEndpointURL
	definition.transcriptionModelField = transport.protocolParameters.ModelField
	definition.chatTokenLimitParameter = chatCompletionTokenLimitParameter(transport.protocolParameters.TokenField)
	return definition, true
}

func (definition providerDefinition) credentialFor(endpoint endpointKind) string {
	if definition.hostedGrantID != "" {
		return ""
	}
	if endpoint == endpointKindDictation {
		return strings.TrimSpace(definition.transcriptionAPIKey)
	}
	return strings.TrimSpace(definition.textAPIKey)
}
