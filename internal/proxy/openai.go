package proxy

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/cenkalti/backoff/v4"
	"github.com/tyemirov/llm-proxy/internal/constants"
	"github.com/tyemirov/llm-proxy/internal/utils"
	"go.uber.org/zap"
)

// HTTPDoer executes HTTP requests, allowing the proxy to abstract the underlying HTTP client.
type HTTPDoer interface {
	Do(httpRequest *http.Request) (*http.Response, error)
}

// NewUpstreamHTTPClient constructs the production upstream client.
// It refuses redirects so upstream origin admission applies to every request.
func NewUpstreamHTTPClient() *http.Client {
	return &http.Client{CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }}
}

// OpenAIClient provides access to the OpenAI responses API with configurable
// endpoints and tunable parameters.
type OpenAIClient struct {
	httpClient         HTTPDoer
	endpoints          *Endpoints
	resourceVisibility pollableResourceVisibilityPolicy
	foreground         bool
	storeResponses     bool
	outputLimitPolicy  textOutputLimitPolicy
}

// NewOpenAIClient constructs an OpenAIClient initialized with the supplied components.
func NewOpenAIClient(httpClient HTTPDoer, endpoints *Endpoints) *OpenAIClient {
	return &OpenAIClient{
		httpClient:     httpClient,
		endpoints:      endpoints,
		storeResponses: defaultOpenAIResponseStorage,
	}
}

func newPollableOpenAIClient(httpClient HTTPDoer, endpoints *Endpoints, resourceVisibility pollableResourceVisibilityPolicy) *OpenAIClient {
	return &OpenAIClient{
		httpClient:         httpClient,
		endpoints:          endpoints,
		resourceVisibility: resourceVisibility,
		storeResponses:     defaultOpenAIResponseStorage,
	}
}

const (
	synthesisInstructionPrimary = "Now synthesize the final answer with concise citations."
)

// hasFinalMessage checks if the response payload contains the terminal assistant message.
func hasFinalMessage(rawPayload []byte) bool {
	var envelope struct {
		Output []json.RawMessage `json:"output"`
	}
	if json.Unmarshal(rawPayload, &envelope) != nil {
		return false // Can't parse, assume not final.
	}
	if len(envelope.Output) == 0 {
		return false // No output, can't be final.
	}

	for _, rawItem := range envelope.Output {
		var header struct {
			Type string `json:"type"`
			Role string `json:"role"`
		}
		if json.Unmarshal(rawItem, &header) == nil && header.Type == responseTypeMessage && header.Role == responseRoleAssistant {
			// Found the message, so this is a truly final response.
			return true
		}
	}

	// No assistant message found.
	return false
}

// openAIRequest sends messages to the OpenAI responses API and returns the resulting text.
func (client *OpenAIClient) openAIRequest(parentContext context.Context, openAIKey string, modelIdentifier textModelDefinition, messages chatMessages, webSearchEnabled bool, maxTokens *int, reasoningEffort string, structuredOutput *structuredOutputSchema, tools *callerTools, structuredLogger *zap.SugaredLogger) (textGenerationResult, error) {
	codec := responsesCodec{variation: responsesOpenAI, foreground: client.foreground, storeResponses: client.storeResponses, outputLimitPolicy: client.outputLimitPolicy}
	payloadBytes, inputError := codec.encodeRequest(modelIdentifier, messages, webSearchEnabled, maxTokens, reasoningEffort, structuredOutput, tools)
	if inputError != nil {
		return textGenerationResult{}, inputError
	}
	httpRequest, buildError := buildAuthorizedJSONRequest(parentContext, http.MethodPost, client.endpoints.GetResponsesURL(), openAIKey, bytes.NewReader(payloadBytes))
	if buildError != nil {
		structuredLogger.Errorw(logEventBuildHTTPRequest, constants.LogFieldError, buildError)
		recordOpenAIProgress(parentContext, structuredLogger, telemetryProgressKindOpenAICreate, openAIResponseSnapshot{}, buildError)
		return textGenerationResult{}, buildError
	}

	statusCode, responseBytes, _, latencyMillis, requestError := client.performResponsesRequest(httpRequest, structuredLogger, logEventOpenAIRequestError)
	if requestError != nil {
		recordOpenAIProgress(parentContext, structuredLogger, telemetryProgressKindOpenAICreate, openAIResponseSnapshot{}, requestError)
		return textGenerationResult{}, textSubmissionError(requestError)
	}

	responseSnapshot, snapshotError := codec.decodeOpenAI(responseBytes)
	recordOpenAIProgress(parentContext, structuredLogger, telemetryProgressKindOpenAICreate, responseSnapshot, snapshotError)

	structuredLogger.Infow(
		logEventOpenAIResponse,
		logFieldHTTPStatus, statusCode,
		logFieldAPIStatus, normalizedOpenAIState(responseSnapshot.status),
		constants.LogFieldLatencyMilliseconds, latencyMillis,
	)

	if snapshotError != nil {
		return textGenerationResult{}, errors.New(errorOpenAIAPI)
	}

	return client.resolveOpenAIResponse(parentContext, openAIKey, modelIdentifier, webSearchEnabled, maxTokens, reasoningEffort, responseSnapshot, structuredLogger)
}

type openAIResponseSnapshot struct {
	toolCalls             []functionCall
	blocks                []completionBlock
	identifier            string
	status                string
	incompleteReason      string
	text                  string
	usage                 *tokenUsage
	hasFinalMessage       bool
	hasTopLevelOutputText bool
}

func (responseSnapshot openAIResponseSnapshot) isTerminal() bool {
	switch responseSnapshot.status {
	case statusCompleted, statusCancelled, statusFailed, statusIncomplete:
		return true
	default:
		return false
	}
}

func (responseSnapshot openAIResponseSnapshot) isPending() bool {
	switch responseSnapshot.status {
	case statusQueued, statusInProgress:
		return true
	default:
		return false
	}
}

func (responseSnapshot openAIResponseSnapshot) needsSynthesis() bool {
	return responseSnapshot.status == statusCompleted && !responseSnapshot.hasFinalMessage && !responseSnapshot.hasTopLevelOutputText && len(responseSnapshot.toolCalls) == 0
}

func (responseSnapshot openAIResponseSnapshot) generation() textGenerationResult {
	return textGenerationResult{text: responseSnapshot.text, blocks: responseSnapshot.blocks, usage: responseSnapshot.usage, toolCalls: responseSnapshot.toolCalls}
}

func (client *OpenAIClient) resolveOpenAIResponse(parentContext context.Context, openAIKey string, modelIdentifier textModelDefinition, webSearchEnabled bool, maxTokens *int, reasoningEffort string, responseSnapshot openAIResponseSnapshot, structuredLogger *zap.SugaredLogger) (textGenerationResult, error) {
	if responseSnapshot.isTerminal() {
		return client.resolveTerminalOpenAIResponse(parentContext, openAIKey, modelIdentifier, webSearchEnabled, maxTokens, reasoningEffort, responseSnapshot, structuredLogger)
	}
	if !responseSnapshot.isPending() {
		return client.resolveTerminalOpenAIResponse(parentContext, openAIKey, modelIdentifier, webSearchEnabled, maxTokens, reasoningEffort, responseSnapshot, structuredLogger)
	}
	if client.foreground {
		// A pending reply can represent billable work. Preserve the original
		// attempt without polling or submitting another generation.
		return textGenerationResult{usage: responseSnapshot.usage}, errTextSubmissionUncertain
	}
	if utils.IsBlank(responseSnapshot.identifier) {
		return textGenerationResult{usage: responseSnapshot.usage}, errors.New(errorOpenAIAPI)
	}
	finalGeneration, pollError := client.pollResponseUntilDone(parentContext, openAIKey, responseSnapshot.identifier, responseSnapshot.usage, modelIdentifier, webSearchEnabled, maxTokens, reasoningEffort, structuredLogger)
	if pollError != nil {
		if !errors.Is(pollError, errProviderOutputLimitReached) {
			structuredLogger.Errorw(
				logEventOpenAIPollError,
				constants.LogFieldError, pollError,
			)
		}
		return finalGeneration, openAIStageError(pollError)
	}
	return finalGeneration, nil
}

func (client *OpenAIClient) resolveTerminalOpenAIResponse(parentContext context.Context, openAIKey string, modelIdentifier textModelDefinition, webSearchEnabled bool, maxTokens *int, reasoningEffort string, responseSnapshot openAIResponseSnapshot, structuredLogger *zap.SugaredLogger) (textGenerationResult, error) {
	switch responseSnapshot.status {
	case statusCompleted:
		return client.resolveCompleteOpenAIResponse(parentContext, openAIKey, modelIdentifier, webSearchEnabled, maxTokens, reasoningEffort, responseSnapshot, structuredLogger)
	case statusCancelled, statusFailed:
		return textGenerationResult{usage: responseSnapshot.usage}, errors.New(errorOpenAIFailedStatus)
	case statusIncomplete:
		if responseSnapshot.incompleteReason != providerIncompleteOutputLimitReason {
			return textGenerationResult{usage: responseSnapshot.usage}, fmt.Errorf("%w: Responses result is incomplete without an output-limit signal", ErrProviderAPI)
		}
		return responseSnapshot.generation(), errProviderOutputLimitReached
	}
	return textGenerationResult{usage: responseSnapshot.usage}, errors.New(errorOpenAIAPI)
}

func (client *OpenAIClient) resolveCompleteOpenAIResponse(parentContext context.Context, openAIKey string, modelIdentifier textModelDefinition, webSearchEnabled bool, maxTokens *int, reasoningEffort string, responseSnapshot openAIResponseSnapshot, structuredLogger *zap.SugaredLogger) (textGenerationResult, error) {
	if responseSnapshot.needsSynthesis() && !utils.IsBlank(responseSnapshot.identifier) {
		if client.outputLimitPolicy == textOutputLimitReturnPartial || isStructuredGeneration(parentContext) {
			return textGenerationResult{usage: responseSnapshot.usage}, errors.New(errorOpenAIAPI)
		}
		structuredLogger.Debugw(logEventMissingFinalMessage)
		continuedResponseID, synthErr := client.startSynthesisContinuation(parentContext, openAIKey, responseSnapshot.identifier, modelIdentifier.providerString(), maxTokens, reasoningEffort, structuredLogger)
		if synthErr != nil {
			structuredLogger.Errorw(
				logEventOpenAIContinueError,
				constants.LogFieldError, synthErr,
			)
			return textGenerationResult{}, openAIStageError(synthErr)
		}
		finalGeneration, pollError := client.pollResponseUntilDone(parentContext, openAIKey, continuedResponseID, nil, modelIdentifier, webSearchEnabled, maxTokens, reasoningEffort, structuredLogger)
		finalGeneration.usage = mergeTokenUsage(responseSnapshot.usage, finalGeneration.usage)
		if pollError != nil {
			if !errors.Is(pollError, errProviderOutputLimitReached) {
				structuredLogger.Errorw(
					logEventOpenAIPollError,
					constants.LogFieldError, pollError,
				)
			}
			return finalGeneration, openAIStageError(pollError)
		}
		return finalGeneration, nil
	}
	if utils.IsBlank(responseSnapshot.text) && len(responseSnapshot.toolCalls) == 0 {
		return textGenerationResult{}, errors.New(errorOpenAIAPI)
	}
	return responseSnapshot.generation(), nil
}

func openAIStageError(stageError error) error {
	if errors.Is(stageError, errHostedAuthorityDenied) || errors.Is(stageError, errUsageJournalConflict) || errors.Is(stageError, errJournalClaimLost) {
		return stageError
	}
	if errors.Is(stageError, context.Canceled) || errors.Is(stageError, context.DeadlineExceeded) || errors.Is(stageError, errProviderOutputLimitReached) {
		return stageError
	}
	if _, _, _, hasHTTPMetadata := providerHTTPMetadata(stageError); hasHTTPMetadata {
		return stageError
	}
	return errors.New(errorOpenAIAPI)
}

// startSynthesisContinuation begins a synthesis-only pass by POSTing /v1/responses with
// previous_response_id and tool_choice set to "none". It retains the tenant-selected
// reasoning effort when one is configured and includes a low-verbosity text format hint.
// It returns the identifier of the new response.
func (client *OpenAIClient) startSynthesisContinuation(parentContext context.Context, openAIKey string, previousResponseID string, modelIdentifier string, maxTokens *int, reasoningEffort string, structuredLogger *zap.SugaredLogger) (string, error) {
	payload := map[string]any{
		keyModel:              modelIdentifier,
		keyPreviousResponseID: previousResponseID,
		keyBackground:         true,
		keyStore:              client.storeResponses,
		keyToolChoice:         toolChoiceNone,
		keyInput:              synthesisInstructionPrimary,
		keyText: map[string]any{
			keyFormat:    map[string]any{keyType: textFormatType},
			keyVerbosity: verbosityLow,
		},
	}
	if strings.TrimSpace(reasoningEffort) != constants.EmptyString {
		payload[keyReasoning] = map[string]any{keyEffort: reasoningEffort}
	}
	if maxTokens != nil {
		payload[keyMaxOutputTokens] = *maxTokens
	}
	return client.startContinuationResponse(parentContext, openAIKey, payload, structuredLogger)
}

func (client *OpenAIClient) startContinuationResponse(parentContext context.Context, openAIKey string, payload map[string]any, structuredLogger *zap.SugaredLogger) (string, error) {
	payloadBytes, _ := json.Marshal(payload)

	request, _ := buildAuthorizedJSONRequest(parentContext, http.MethodPost, client.endpoints.GetResponsesURL(), openAIKey, bytes.NewReader(payloadBytes))

	_, responseBytes, _, _, requestError := client.performResponsesRequest(request, structuredLogger, logEventOpenAIRequestError)
	if requestError != nil {
		recordOpenAIProgress(parentContext, structuredLogger, telemetryProgressKindOpenAICreate, openAIResponseSnapshot{}, requestError)
		return constants.EmptyString, requestError
	}
	responseSnapshot, snapshotError := (responsesCodec{variation: responsesOpenAI}).decodeOpenAI(responseBytes)
	recordOpenAIProgress(parentContext, structuredLogger, telemetryProgressKindOpenAICreate, responseSnapshot, snapshotError)

	var decodedResponse map[string]any
	if json.Unmarshal(responseBytes, &decodedResponse) != nil {
		return constants.EmptyString, errors.New(errorOpenAIAPI)
	}
	newID := utils.GetString(decodedResponse, jsonFieldID)
	if utils.IsBlank(newID) {
		return constants.EmptyString, errors.New(errorOpenAIAPI)
	}
	return newID, nil
}

// pollResponseUntilDone observes a response until it is complete or the request context expires.
func (client *OpenAIClient) pollResponseUntilDone(parentContext context.Context, openAIKey string, responseIdentifier string, latestUsage *tokenUsage, modelIdentifier textModelDefinition, webSearchEnabled bool, maxTokens *int, reasoningEffort string, structuredLogger *zap.SugaredLogger) (textGenerationResult, error) {
	lifecycle := pollableResourceLifecycle[openAIResponseSnapshot]{
		observe: func(observationContext context.Context) (openAIResponseSnapshot, error) {
			return client.fetchResponseByID(observationContext, openAIKey, responseIdentifier, structuredLogger)
		},
		isPending:        openAIResponseSnapshot.isPending,
		visibilityPolicy: client.resourceVisibility,
		recordObservation: func(responseSnapshot openAIResponseSnapshot, fetchError error, retryDecision pollableResourceRetryDecision) {
			recordOpenAIProgressWithRetryDecision(parentContext, structuredLogger, telemetryProgressKindOpenAIPoll, responseSnapshot, fetchError, retryDecision)
			if fetchError == nil {
				latestUsage = observeTokenUsage(latestUsage, responseSnapshot.usage)
			}
		},
	}
	responseSnapshot, fetchError := lifecycle.observeUntilTerminal(parentContext)
	if fetchError != nil {
		if parentContext.Err() != nil {
			return textGenerationResult{usage: observeTokenUsage(latestUsage, nil)}, parentContext.Err()
		}
		return textGenerationResult{usage: observeTokenUsage(latestUsage, nil)}, fetchError
	}
	responseSnapshot.usage = latestUsage
	return client.resolveTerminalOpenAIResponse(parentContext, openAIKey, modelIdentifier, webSearchEnabled, maxTokens, reasoningEffort, responseSnapshot, structuredLogger)
}

// fetchResponseByID retrieves and validates a response by identifier.
func (client *OpenAIClient) fetchResponseByID(parentContext context.Context, openAIKey string, responseIdentifier string, structuredLogger *zap.SugaredLogger) (openAIResponseSnapshot, error) {
	parentContext = contextWithHostedProviderRole(parentContext, hostedProviderObservation)
	resourceURL := client.endpoints.GetResponsesURL() + "/" + responseIdentifier
	httpRequest, buildError := buildAuthorizedJSONRequest(parentContext, http.MethodGet, resourceURL, openAIKey, nil)
	if buildError != nil {
		return openAIResponseSnapshot{}, buildError
	}

	_, responseBytes, _, _, requestError := client.performResponsesRequest(httpRequest, structuredLogger, logEventOpenAIPollError)
	if requestError != nil {
		return openAIResponseSnapshot{}, requestError
	}

	responseSnapshot, snapshotError := (responsesCodec{variation: responsesOpenAI, outputLimitPolicy: client.outputLimitPolicy}).decodeOpenAI(responseBytes)
	if snapshotError != nil {
		return responseSnapshot, errors.New(errorOpenAIAPI)
	}
	if responseSnapshot.isTerminal() {
		return responseSnapshot, nil
	}
	if !responseSnapshot.isPending() {
		return responseSnapshot, errors.New(errorOpenAIAPI)
	}
	return responseSnapshot, nil
}

// --- Final, Corrected Response Parser ---
type outputItem struct {
	Type    string          `json:"type"`
	Role    string          `json:"role"`
	Content []contentPart   `json:"content"`
	Action  json.RawMessage `json:"action"`
}
type contentPart struct {
	Type string `json:"type"`
	Text string `json:"text"`
}
type searchAction struct {
	Query string `json:"query"`
}

// joinParts creates a single string from visible content while preserving each
// part's boundary whitespace for the completion coordinator.
func joinParts(parts []contentPart) string {
	var builder strings.Builder
	for _, part := range parts {
		if part.Type == outputPartType || part.Type == textPartType {
			if !utils.IsBlank(part.Text) {
				if builder.Len() > 0 {
					builder.WriteString(constants.LineBreak)
				}
				builder.WriteString(part.Text)
			}
		}
	}
	return builder.String()
}

// extractTextFromAny parses the final response from OpenAI.
func extractTextFromAny(rawPayload []byte) string {
	var envelope struct {
		OutputText string            `json:"output_text"`
		Output     []json.RawMessage `json:"output"` // Use json.RawMessage for resilience
	}

	if json.Unmarshal(rawPayload, &envelope) != nil {
		return constants.EmptyString
	}

	// 1. Prioritize `output_text` as the most reliable source.
	if !utils.IsBlank(envelope.OutputText) {
		return envelope.OutputText
	}

	// 2. If `output_text` is missing, parse the `output` array for the assistant's message.
	if len(envelope.Output) > 0 {
		for _, rawItem := range envelope.Output {
			var header struct {
				Type string `json:"type"`
				Role string `json:"role"`
			}
			if json.Unmarshal(rawItem, &header) == nil && header.Type == responseTypeMessage && header.Role == responseRoleAssistant {
				var msgItem outputItem
				if json.Unmarshal(rawItem, &msgItem) == nil {
					return joinParts(msgItem.Content)
				}
			}
		}
	}

	// 3. If no message was found, create a fallback from the last tool call.
	if len(envelope.Output) > 0 {
		lastQuery := constants.EmptyString
		for outputIndex := len(envelope.Output) - 1; outputIndex >= 0; outputIndex-- {
			rawItem := envelope.Output[outputIndex]
			var header struct {
				Type string `json:"type"`
			}
			if json.Unmarshal(rawItem, &header) == nil && header.Type == responseTypeWebSearchCall {
				var searchItem struct {
					Action searchAction `json:"action"`
				}
				if json.Unmarshal(rawItem, &searchItem) == nil && !utils.IsBlank(searchItem.Action.Query) {
					lastQuery = searchItem.Action.Query
					break
				}
			}
		}
		if !utils.IsBlank(lastQuery) {
			return fmt.Sprintf(fallbackFinalAnswerFormat, lastQuery)
		}
	}

	return constants.EmptyString
}

// --- HTTP and Helper Functions ---
func (client *OpenAIClient) performResponsesRequest(httpRequest *http.Request, structuredLogger *zap.SugaredLogger, logEvent string) (int, []byte, http.Header, int64, error) {
	var statusCode int
	var responseBytes []byte
	var responseHeader http.Header
	var latencyMillis int64
	operation := func() error {
		var transportError error
		statusCode, responseBytes, responseHeader, latencyMillis, transportError = utils.PerformHTTPRequest(client.httpClient.Do, httpRequest, structuredLogger, logEvent)
		responseError := providerResponseError(statusCode, responseHeader, transportError)
		if responseError != nil && httpRequest.Method == http.MethodPost && isStructuredGeneration(httpRequest.Context()) {
			return backoff.Permanent(responseError)
		}
		if responseError != nil && hostedTextExecutionFromContext(httpRequest.Context()) != nil && (httpRequest.Method == http.MethodPost || isHostedExecutionBoundaryFailure(responseError)) {
			return backoff.Permanent(responseError)
		}
		if _, _, _, hasHTTPMetadata := providerHTTPMetadata(responseError); !hasHTTPMetadata {
			if responseError == nil {
				return nil
			}
			if errors.Is(transportError, context.Canceled) || errors.Is(transportError, context.DeadlineExceeded) || errors.Is(transportError, errQueueFull) || errors.Is(transportError, errQualificationBudget) {
				return backoff.Permanent(responseError)
			}
			return responseError
		}
		if statusCode >= http.StatusInternalServerError || statusCode == http.StatusTooManyRequests {
			return responseError
		}
		return backoff.Permanent(responseError)
	}
	retryStrategy := utils.AcquireExponentialBackoff()
	defer utils.ReleaseExponentialBackoff(retryStrategy)
	retryError := backoff.Retry(operation, backoff.WithContext(retryStrategy, httpRequest.Context()))
	return statusCode, responseBytes, responseHeader, latencyMillis, retryError
}

func buildAuthorizedJSONRequest(contextToUse context.Context, method string, resourceURL string, openAIKey string, body io.Reader) (*http.Request, error) {
	httpReq, httpRequestError := http.NewRequestWithContext(contextToUse, method, resourceURL, body)
	if httpRequestError != nil {
		return nil, httpRequestError
	}
	httpReq.Header.Set(headerAuthorization, headerAuthorizationPrefix+openAIKey)
	if body != nil {
		httpReq.Header.Set(headerContentType, mimeApplicationJSON)
	}
	return httpReq, nil
}
