package proxy

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/tyemirov/llm-proxy/internal/utils"
	"go.uber.org/zap"
)

const (
	completionContinuationInstruction = "Continue exactly where the previous response stopped. Return only the missing suffix without repeating any completed text."
	completionContinuationInterval    = 500 * time.Millisecond
)

type providerRouter struct {
	hostedText      *hostedTextRequests
	openAIClient    *OpenAIClient
	chatClient      *openAICompatibleChatClient
	geminiClient    *geminiInteractionsClient
	anthropicClient *anthropicMessagesClient
}

type textRouteAdapter interface {
	generateText(context.Context, *providerRouter, chatRequestParameters, *zap.SugaredLogger) (textGenerationResult, error)
}

type openAIResponsesTextRouteAdapter struct{}
type synchronousResponsesTextRouteAdapter struct{ variation responsesVariation }
type openAIChatCompletionsTextRouteAdapter struct{}
type geminiInteractionsTextRouteAdapter struct{}
type anthropicMessagesTextRouteAdapter struct{}

var textRouteAdapters = map[textRouteCapabilities]textRouteAdapter{
	vertexGenerateContentRouteCapabilities:            vertexTextRouteAdapter{},
	openAIResponsesPollableRouteCapabilities:          openAIResponsesTextRouteAdapter{},
	dashScopeResponsesSynchronousRouteCapabilities:    synchronousResponsesTextRouteAdapter{variation: responsesDashScope},
	xaiResponsesSynchronousRouteCapabilities:          synchronousResponsesTextRouteAdapter{variation: responsesXAI},
	openAIChatCompletionsSynchronousRouteCapabilities: openAIChatCompletionsTextRouteAdapter{},
	geminiInteractionsPollableRouteCapabilities:       geminiInteractionsTextRouteAdapter{},
	geminiInteractionsSynchronousRouteCapabilities:    geminiInteractionsTextRouteAdapter{},
	anthropicMessagesSynchronousRouteCapabilities:     anthropicMessagesTextRouteAdapter{},
}

func newProviderRouter(openAIClient *OpenAIClient, chatClient *openAICompatibleChatClient, geminiClient *geminiInteractionsClient, anthropicClient *anthropicMessagesClient) *providerRouter {
	return &providerRouter{
		openAIClient:    openAIClient,
		chatClient:      chatClient,
		geminiClient:    geminiClient,
		anthropicClient: anthropicClient,
	}
}

func (router *providerRouter) generateText(requestContext context.Context, request chatRequestParameters, structuredLogger *zap.SugaredLogger) (completion completionResult, executionError error) {
	if request.provider.hostedGrantID != "" {
		return completionResult{}, errHostedAuthorityDenied
	}
	if execution := hostedTextExecutionFromContext(requestContext); execution != nil {
		if execution.request.Provider != request.provider.identifier.string() || execution.request.Model != request.model.string() || execution.request.Operation != ModelOperationText {
			return completionResult{}, errHostedAuthorityDenied
		}
		defer func() { executionError = errors.Join(executionError, execution.finish(requestContext, executionError)) }()
	}
	requestContext = qualificationLogicalContext(requestContext)
	defer func() { executionError = errors.Join(executionError, finishQualificationExecution(requestContext)) }()
	// Omission delegates output sizing to the selected catalog offering. Explicit
	// caller limits remain the initial allowance; unknown ceilings stay provider-owned.
	if request.maxTokens == nil && request.model.hasOutputTokenLimit {
		maximum := request.model.outputTokenLimit
		request.maxTokens = &maximum
	}
	originalMessages := request.messages
	accumulatedText := strings.Builder{}
	var accumulatedUsage *tokenUsage
	firstGeneration := true
	for {
		generation, generationError := router.generateTextAttempt(requestContext, request, structuredLogger)
		accumulatedText.WriteString(generation.text)
		if firstGeneration {
			accumulatedUsage = generation.usage
			firstGeneration = false
		} else {
			accumulatedUsage = mergeTokenUsage(accumulatedUsage, generation.usage)
		}
		recordContinuationProgress(requestContext, structuredLogger, generation, len([]byte(accumulatedText.String())), generationError)
		if !errors.Is(generationError, errProviderOutputLimitReached) {
			if generationError != nil {
				return completionResult{usage: accumulatedUsage}, generationError
			}
			text := strings.TrimSpace(accumulatedText.String())
			result := completionResult{usage: accumulatedUsage}
			if request.outputLimitPolicy == textOutputLimitReturnPartial {
				text = generation.orderedText()
				result.blocks = generation.blocks
				result.stopReason = generation.completionStopReason()
				result.stopSequence = generation.stopSequence
			}
			if err := request.tools.validateResult(generation.toolCalls); err != nil {
				return completionResult{usage: accumulatedUsage}, err
			}
			if len(generation.toolCalls) > 0 {
				result.content = completedFunctionCalls{visibleText: text, calls: generation.toolCalls}
				return result, nil
			}
			if err := request.structuredOutput.validateResponse(text); err != nil {
				return completionResult{usage: accumulatedUsage}, err
			}
			if request.structuredOutput != nil {
				result.content = completedStructuredData(text)
				return result, nil
			}
			result.content = completedText(text)
			return result, nil
		}
		if request.structuredOutput != nil {
			return completionResult{usage: accumulatedUsage}, fmt.Errorf("%w: structured output reached provider output limit", ErrProviderAPI)
		}
		if request.outputLimitPolicy == textOutputLimitReturnPartial {
			text := generation.orderedText()
			result := completionResult{content: completedText(text), blocks: generation.blocks, usage: accumulatedUsage, stopReason: completionStopMaxTokens}
			if len(generation.toolCalls) != 0 {
				if err := request.tools.validateResult(generation.toolCalls); err != nil {
					return completionResult{usage: accumulatedUsage}, err
				}
				result.content = completedFunctionCalls{visibleText: text, calls: generation.toolCalls}
			}
			return result, nil
		}
		if len(request.provider.activeTransport.protocolParameters.ContinuationRules) == 0 {
			return completionResult{usage: accumulatedUsage}, fmt.Errorf("%w: selected provider transport does not support output-limit continuation", ErrProviderAPI)
		}

		request.messages = completionContinuationMessages(originalMessages, accumulatedText.String())
		request.maxTokens = continuationMaxTokens(request.maxTokens, request.model, generation.text)
		request.chatCompletionContinuation = generation.chatCompletionContinuation
		if waitError := waitForRequestTelemetryPhase(requestContext, completionContinuationInterval, requestTelemetryPhaseContinuationWait); waitError != nil {
			return completionResult{usage: accumulatedUsage}, waitError
		}
	}
}

type structuredGenerationKey struct{}

func isStructuredGeneration(ctx context.Context) bool {
	return ctx.Value(structuredGenerationKey{}) != nil
}

func (router *providerRouter) generateTextAttempt(requestContext context.Context, request chatRequestParameters, structuredLogger *zap.SugaredLogger) (textGenerationResult, error) {
	if request.structuredOutput != nil {
		requestContext = context.WithValue(requestContext, structuredGenerationKey{}, struct{}{})
	}
	requestContext = contextWithHostedProviderRole(requestContext, hostedProviderGeneration)
	return request.model.routeAdapter.generateText(requestContext, router, request, structuredLogger)
}

func (openAIResponsesTextRouteAdapter) generateText(requestContext context.Context, router *providerRouter, request chatRequestParameters, structuredLogger *zap.SugaredLogger) (textGenerationResult, error) {
	httpClient := newProviderTransportHTTPDoer(router.openAIClient.httpClient, request.provider, request.provider.credentialFor(endpointKindText))
	client := newPollableOpenAIClient(
		httpClient,
		newEndpointsForResponsesURL(request.provider.textEndpointURL),
		request.provider.activeTransport.resourceVisibility,
	)
	// The asynchronous structured worker already owns the wait after admission.
	client.foreground = request.structuredAsync
	client.storeResponses = request.openAIResponseStorage()
	client.outputLimitPolicy = request.outputLimitPolicy
	return client.openAIRequest(
		requestContext,
		"",
		request.model,
		request.messages,
		request.webSearchEnabled,
		request.maxTokens,
		request.reasoningEffort,
		request.structuredOutput,
		request.tools,
		structuredLogger,
	)
}

func (adapter synchronousResponsesTextRouteAdapter) generateText(requestContext context.Context, router *providerRouter, request chatRequestParameters, structuredLogger *zap.SugaredLogger) (textGenerationResult, error) {
	httpClient := newProviderTransportHTTPDoer(router.openAIClient.httpClient, request.provider, request.provider.credentialFor(endpointKindText))
	client := responsesCodec{httpClient: httpClient, variation: adapter.variation, outputLimitPolicy: request.outputLimitPolicy}
	return client.generateText(
		requestContext,
		"",
		request.provider.textEndpointURL,
		request.model,
		request.messages,
		request.maxTokens,
		request.reasoningEffort,
		request.structuredOutput,
		request.tools,
		structuredLogger,
	)
}

func (openAIChatCompletionsTextRouteAdapter) generateText(requestContext context.Context, router *providerRouter, request chatRequestParameters, structuredLogger *zap.SugaredLogger) (textGenerationResult, error) {
	httpClient := newProviderTransportHTTPDoer(router.chatClient.httpClient, request.provider, request.provider.credentialFor(endpointKindText))
	client := newOpenAICompatibleChatClient(httpClient)
	client.outputLimitPolicy = request.outputLimitPolicy
	return client.generateText(
		requestContext,
		"",
		request.provider.textEndpointURL,
		request.model,
		request.messages,
		request.maxTokens,
		request.provider.chatTokenLimitParameter,
		request.reasoningEffort,
		request.chatCompletionContinuation,
		request.tools,
		request.structuredOutput,
		structuredLogger,
	)
}

func (geminiInteractionsTextRouteAdapter) generateText(requestContext context.Context, router *providerRouter, request chatRequestParameters, structuredLogger *zap.SugaredLogger) (textGenerationResult, error) {
	httpClient := newProviderTransportHTTPDoer(router.geminiClient.httpClient, request.provider, request.provider.credentialFor(endpointKindText))
	client := newGeminiInteractionsClientWithHTTPPerformer(
		httpClient,
		performRetryingGeminiInteractionHTTP,
		request.provider.activeTransport.resourceVisibility,
	)
	return client.generateText(
		requestContext,
		"",
		request.provider.textBaseURL,
		request.model,
		request.messages,
		request.maxTokens,
		request.reasoningEffort,
		request.structuredOutput,
		structuredLogger,
	)
}

func (anthropicMessagesTextRouteAdapter) generateText(requestContext context.Context, router *providerRouter, request chatRequestParameters, structuredLogger *zap.SugaredLogger) (textGenerationResult, error) {
	httpClient := newProviderTransportHTTPDoer(router.anthropicClient.httpClient, request.provider, request.provider.credentialFor(endpointKindText))
	client := newAnthropicMessagesClient(httpClient)
	return client.generateText(
		requestContext,
		"",
		request.provider.textEndpointURL,
		request.model,
		request.messages,
		request.maxTokens,
		request.reasoningEffort,
		request.structuredOutput,
		request.controls,
		request.tools,
		structuredLogger,
	)
}

func completionContinuationMessages(originalMessages chatMessages, accumulatedText string) chatMessages {
	continuationMessages := append(chatMessages(nil), originalMessages...)
	if !utils.IsBlank(accumulatedText) {
		continuationMessages = append(continuationMessages, chatMessage{role: chatRoleAssistant, content: accumulatedText})
	}
	return append(continuationMessages, chatMessage{role: chatRoleUser, content: completionContinuationInstruction})
}

func continuationMaxTokens(currentMaxTokens *int, model textModelDefinition, latestText string) *int {
	if !utils.IsBlank(latestText) {
		return currentMaxTokens
	}
	if currentMaxTokens == nil {
		return nil
	}

	maximumMaxTokens := math.MaxInt
	if model.hasOutputTokenLimit {
		maximumMaxTokens = model.outputTokenLimit
	}
	if *currentMaxTokens >= maximumMaxTokens {
		return currentMaxTokens
	}

	nextMaxTokens := maximumMaxTokens
	if *currentMaxTokens <= maximumMaxTokens/2 {
		nextMaxTokens = *currentMaxTokens * 2
	}
	return &nextMaxTokens
}

func (router *providerRouter) transcribeAudio(requestContext context.Context, request dictationRequestParameters, structuredLogger *zap.SugaredLogger) (text string, executionError error) {
	if request.provider.hostedGrantID != "" {
		return "", errHostedAuthorityDenied
	}
	if execution := hostedTextExecutionFromContext(requestContext); execution != nil {
		if execution.request.Provider != request.provider.identifier.string() || execution.request.Model != request.model.string() || execution.request.Operation != ModelOperationDictation {
			return "", errHostedAuthorityDenied
		}
		defer func() { executionError = errors.Join(executionError, execution.finish(requestContext, executionError)) }()
		requestContext = contextWithHostedProviderRole(requestContext, hostedProviderGeneration)
	}
	if request.provider.activeTransport.requestCodec == CatalogProtocolVertexGenerateContent {
		return transcribeVertexAudio(requestContext, router.openAIClient.httpClient, request)
	}
	providerModel := request.provider.transcriptionModels[strings.ToLower(request.model.string())].providerIdentifier
	httpClient := newProviderTransportHTTPDoer(router.openAIClient.httpClient, request.provider, request.provider.credentialFor(endpointKindDictation))
	if request.provider.activeTransport.requestCodec == CatalogProtocolGeminiInteractions {
		return newGeminiInteractionsClient(httpClient).transcribeAudio(requestContext, "", request.provider.textBaseURL, providerModel.string(), request.fileName, request.audioReader, structuredLogger)
	}
	client := NewOpenAIClient(httpClient, router.openAIClient.endpoints)
	if request.provider.activeTransport.requestCodec == CatalogProtocolMetaTranscription {
		return client.transcribeMetaAudio(requestContext, request.provider.transcriptionsURL, providerModel.string(), request.audioReader, structuredLogger)
	}
	return client.transcribeAudioWithURL(
		requestContext,
		"",
		request.provider.transcriptionsURL,
		request.provider.transcriptionModelField,
		providerModel.string(),
		request.fileName,
		request.audioReader,
		structuredLogger,
	)
}
