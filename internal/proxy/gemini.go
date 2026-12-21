package proxy

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/tyemirov/llm-proxy/internal/constants"
	"github.com/tyemirov/llm-proxy/internal/utils"
	"go.uber.org/zap"
)

const (
	geminiAPIKeyHeader                    = "x-goog-api-key"
	geminiAPIRevisionHeader               = "Api-Revision"
	geminiAPIRevisionValue                = "2026-05-20"
	geminiInteractionStatusRequiresAction = "requires_action"
	geminiInteractionStepUserInput        = "user_input"
	geminiInteractionStepModelOutput      = "model_output"
	geminiInteractionContentText          = "text"
	geminiInteractionCleanupTimeout       = 5 * time.Second
	geminiFileStateActive                 = "ACTIVE"
	geminiFileStateProcessing             = "PROCESSING"
	geminiFilePollInterval                = 500 * time.Millisecond
)

var (
	geminiFileNamePattern           = regexp.MustCompile(`^files/[A-Za-z0-9_-]+$`)
	geminiProviderErrorClassPattern = regexp.MustCompile(`^[a-z][a-z0-9]*(?:_[a-z0-9]+)*$`)
)

const (
	geminiProviderErrorCodeMaximumLength  = 2048
	geminiProviderErrorClassMaximumLength = 64
)

const (
	geminiUploadProtocolHeader     = "X-Goog-Upload-Protocol"
	geminiUploadCommandHeader      = "X-Goog-Upload-Command"
	geminiUploadHeaderLengthHeader = "X-Goog-Upload-Header-Content-Length"
	geminiUploadHeaderTypeHeader   = "X-Goog-Upload-Header-Content-Type"
	geminiUploadOffsetHeader       = "X-Goog-Upload-Offset"
	geminiUploadURLHeader          = "X-Goog-Upload-URL"
	geminiUploadProtocolResumable  = "resumable"
	geminiUploadCommandStart       = "start"
	geminiUploadCommandFinalize    = "upload, finalize"
)

type geminiInteractionsClient struct {
	httpClient             HTTPDoer
	performInteractionHTTP geminiInteractionHTTPPerformer
	resourceVisibility     pollableResourceVisibilityPolicy
}

type geminiInteractionHTTPPerformer func(HTTPDoer, *http.Request, *zap.SugaredLogger) (int, []byte, http.Header, error)

type geminiInteractionCleanupMode uint8

const (
	geminiInteractionDeleteOnly geminiInteractionCleanupMode = iota
	geminiInteractionCancelAndDelete
)

type geminiInteractionRequest struct {
	Model             string                           `json:"model"`
	Input             []geminiInteractionStep          `json:"input"`
	SystemInstruction string                           `json:"system_instruction,omitempty"`
	GenerationConfig  *geminiInteractionGeneration     `json:"generation_config,omitempty"`
	Background        bool                             `json:"background"`
	Store             bool                             `json:"store"`
	ResponseFormat    []geminiStructuredResponseFormat `json:"response_format,omitempty"`
}

type geminiInteractionExecution struct {
	request   geminiInteractionRequest
	lifecycle textExecutionLifecycle
}

type geminiInteractionGeneration struct {
	MaxOutputTokens int    `json:"max_output_tokens,omitempty"`
	ThinkingLevel   string `json:"thinking_level,omitempty"`
}

type geminiInteractionStep struct {
	Type    string                     `json:"type"`
	Content []geminiInteractionContent `json:"content,omitempty"`
}

type geminiInteractionContent struct {
	Type     string `json:"type"`
	Text     string `json:"text,omitempty"`
	Data     string `json:"data,omitempty"`
	URI      string `json:"uri,omitempty"`
	MIMEType string `json:"mime_type,omitempty"`
}

type geminiFileResponse struct {
	File geminiFile `json:"file"`
}

type geminiFile struct {
	Name       string `json:"name"`
	MIMEType   string `json:"mimeType"`
	SizeBytes  string `json:"sizeBytes"`
	SHA256Hash string `json:"sha256Hash"`
	URI        string `json:"uri"`
	State      string `json:"state"`
}

// These fixed codes describe rejected provider metadata in private logs only.
type geminiFileFailure string

const (
	geminiFileResponseInvalid geminiFileFailure = "gemini_file.response"
	geminiFileIdentityInvalid geminiFileFailure = "gemini_file.identity"
	geminiFileSizeInvalid     geminiFileFailure = "gemini_file.size"
	geminiFileMIMEInvalid     geminiFileFailure = "gemini_file.mime_type"
	geminiFileDigestEncoding  geminiFileFailure = "gemini_file.digest_encoding"
	geminiFileDigestMismatch  geminiFileFailure = "gemini_file.digest_mismatch"
	geminiFileStateInvalid    geminiFileFailure = "gemini_file.state"
)

func (failure geminiFileFailure) Error() string                  { return ErrProviderAPI.Error() }
func (failure geminiFileFailure) Unwrap() error                  { return ErrProviderAPI }
func (failure geminiFileFailure) providerFailureRetryable() bool { return false }
func (failure geminiFileFailure) providerFailureCodes() []string { return []string{string(failure)} }

type geminiUploadedFile struct {
	name string
	uri  string
}

type geminiInteractionResponse struct {
	ID     string                       `json:"id"`
	Status string                       `json:"status"`
	Steps  []geminiInteractionStep      `json:"steps"`
	Usage  *geminiInteractionTokenUsage `json:"usage"`
	Errors []geminiInteractionError     `json:"errors"`
}

type geminiInteractionError struct {
	Code string `json:"code"`
}

type geminiProviderErrorCode struct {
	uri        string
	errorClass geminiProviderErrorClass
}

type geminiProviderErrorClass string

type geminiInteractionTerminalFailure struct {
	error
	status geminiTerminalStatus
	codes  []geminiProviderErrorCode
}

type geminiTerminalStatus string

const (
	geminiTerminalStatusFailed         geminiTerminalStatus = statusFailed
	geminiTerminalStatusCancelled      geminiTerminalStatus = statusCancelled
	geminiTerminalStatusRequiresAction geminiTerminalStatus = geminiInteractionStatusRequiresAction
)

type geminiInteractionTokenUsage struct {
	TotalInputTokens  *int `json:"total_input_tokens"`
	TotalOutputTokens *int `json:"total_output_tokens"`
	TotalTokens       *int `json:"total_tokens"`
}

type geminiInteractionSnapshot struct {
	identifier      string
	status          string
	text            string
	blocks          []completionBlock
	usage           *tokenUsage
	terminalFailure *geminiInteractionTerminalFailure
}

func newGeminiInteractionsClient(httpClient HTTPDoer) *geminiInteractionsClient {
	return &geminiInteractionsClient{
		httpClient:             httpClient,
		performInteractionHTTP: performRetryingGeminiInteractionHTTP,
	}
}

func newGeminiInteractionsClientWithHTTPPerformer(httpClient HTTPDoer, performer geminiInteractionHTTPPerformer, resourceVisibility pollableResourceVisibilityPolicy) *geminiInteractionsClient {
	return &geminiInteractionsClient{
		httpClient:             httpClient,
		performInteractionHTTP: performer,
		resourceVisibility:     resourceVisibility,
	}
}

func performRetryingGeminiInteractionHTTP(httpClient HTTPDoer, httpRequest *http.Request, structuredLogger *zap.SugaredLogger) (int, []byte, http.Header, error) {
	statusCode, responseBytes, responseHeader, _, requestError := utils.PerformHTTPRequest(httpClient.Do, httpRequest, structuredLogger, logEventProviderRequestError)
	return statusCode, responseBytes, responseHeader, requestError
}

func (client *geminiInteractionsClient) generateText(parentContext context.Context, apiKey string, baseURL string, modelIdentifier textModelDefinition, messages chatMessages, maxTokens *int, reasoningEffort string, structuredOutput *structuredOutputSchema, structuredLogger *zap.SugaredLogger) (generation textGenerationResult, generationError error) {
	execution, uploadedFiles, payloadError := client.prepareInteractionPayload(parentContext, apiKey, baseURL, modelIdentifier, messages, maxTokens, reasoningEffort, structuredOutput)
	if len(uploadedFiles) > 0 {
		defer func() {
			cleanupError := client.releaseGeminiFiles(parentContext, apiKey, baseURL, uploadedFiles)
			if cleanupError == nil {
				return
			}
			client.logFileCleanupError(cleanupError, structuredLogger)
			generation = textGenerationResult{usage: generation.usage}
			if errors.Is(generationError, errProviderOutputLimitReached) {
				generationError = cleanupError
				return
			}
			generationError = errors.Join(generationError, cleanupError)
		}()
	}
	if payloadError != nil {
		return textGenerationResult{}, payloadError
	}

	snapshot, createError := client.createInteraction(parentContext, apiKey, baseURL, execution.request, structuredLogger)
	if createError == nil && execution.lifecycle == textExecutionLifecyclePollableResource && utils.IsBlank(snapshot.identifier) {
		createError = fmt.Errorf("%w: Gemini Interactions create response missing id", ErrProviderAPI)
	}
	recordGeminiProgress(parentContext, structuredLogger, telemetryProgressKindGeminiCreate, snapshot, createError, pollableResourceDoNotRetry)
	if createError != nil {
		if execution.lifecycle == textExecutionLifecyclePollableResource && !utils.IsBlank(snapshot.identifier) {
			cleanupError := client.releaseInteraction(parentContext, apiKey, baseURL, snapshot.identifier, snapshot.cleanupMode(), structuredLogger)
			if cleanupError != nil {
				client.logInteractionCleanupError(cleanupError, structuredLogger)
			}
		}
		return textGenerationResult{usage: snapshot.usage}, createError
	}
	if execution.lifecycle == textExecutionLifecycleSynchronousCompletion {
		return snapshot.resolve()
	}

	interactionIdentifier := snapshot.identifier
	latestUsage := snapshot.usage
	cleanupMode := snapshot.cleanupMode()
	defer func() {
		cleanupError := client.releaseInteraction(parentContext, apiKey, baseURL, interactionIdentifier, cleanupMode, structuredLogger)
		if cleanupError == nil {
			return
		}
		client.logInteractionCleanupError(cleanupError, structuredLogger)
		if generationError == nil || errors.Is(generationError, errProviderOutputLimitReached) {
			generation = textGenerationResult{usage: generation.usage}
			generationError = cleanupError
		}
	}()

	if snapshot.isPending() {
		lifecycle := pollableResourceLifecycle[geminiInteractionSnapshot]{
			observe: func(observationContext context.Context) (geminiInteractionSnapshot, error) {
				return client.getInteraction(observationContext, apiKey, baseURL, interactionIdentifier, structuredLogger)
			},
			isPending:        geminiInteractionSnapshot.isPending,
			visibilityPolicy: client.resourceVisibility,
			recordObservation: func(polledSnapshot geminiInteractionSnapshot, pollError error, retryDecision pollableResourceRetryDecision) {
				recordGeminiProgress(parentContext, structuredLogger, telemetryProgressKindGeminiPoll, polledSnapshot, pollError, retryDecision)
				if pollError == nil {
					latestUsage = observeTokenUsage(latestUsage, polledSnapshot.usage)
				}
				if pollError == nil {
					cleanupMode = polledSnapshot.cleanupMode()
				}
			},
		}
		polledSnapshot, pollError := lifecycle.observeUntilTerminal(parentContext)
		if pollError != nil {
			if parentContext.Err() != nil {
				return textGenerationResult{usage: observeTokenUsage(latestUsage, nil)}, parentContext.Err()
			}
			return textGenerationResult{usage: observeTokenUsage(latestUsage, nil)}, pollError
		}
		snapshot = polledSnapshot
	}

	snapshot.usage = latestUsage
	return snapshot.resolve()
}

func (client *geminiInteractionsClient) createInteraction(parentContext context.Context, apiKey string, baseURL string, payload geminiInteractionRequest, structuredLogger *zap.SugaredLogger) (geminiInteractionSnapshot, error) {
	responseBytes, requestError := client.performInteractionRequest(
		parentContext,
		http.MethodPost,
		geminiInteractionsURL(baseURL),
		apiKey,
		payload,
		structuredLogger,
	)
	if requestError != nil {
		return geminiInteractionSnapshot{}, textSubmissionError(requestError)
	}
	return newGeminiInteractionSnapshot(responseBytes)
}

func (client *geminiInteractionsClient) getInteraction(parentContext context.Context, apiKey string, baseURL string, interactionIdentifier string, structuredLogger *zap.SugaredLogger) (geminiInteractionSnapshot, error) {
	parentContext = contextWithHostedProviderRole(parentContext, hostedProviderObservation)
	responseBytes, requestError := client.performInteractionRequest(
		parentContext,
		http.MethodGet,
		geminiInteractionResourceURL(baseURL, interactionIdentifier),
		apiKey,
		nil,
		structuredLogger,
	)
	if requestError != nil {
		return geminiInteractionSnapshot{}, requestError
	}
	return newGeminiInteractionSnapshot(responseBytes)
}

func (client *geminiInteractionsClient) releaseInteraction(parentContext context.Context, apiKey string, baseURL string, interactionIdentifier string, cleanupMode geminiInteractionCleanupMode, structuredLogger *zap.SugaredLogger) error {
	detachedContext := context.WithoutCancel(parentContext)
	repeatContext, cancelRepeat := context.WithTimeout(contextWithHostedProviderRole(detachedContext, hostedProviderAuxiliary), geminiInteractionCleanupTimeout)
	defer cancelRepeat()
	var cancelError error
	if cleanupMode == geminiInteractionCancelAndDelete {
		cancelError = client.performInteractionCleanupRequest(
			repeatContext,
			http.MethodPost,
			geminiInteractionResourceURL(baseURL, interactionIdentifier)+"/cancel",
			apiKey,
			structuredLogger,
		)
		cancelSnapshot := geminiInteractionSnapshot{status: statusCancelled}
		if cancelError != nil {
			cancelSnapshot.status = constants.EmptyString
		}
		recordGeminiProgress(detachedContext, structuredLogger, telemetryProgressKindGeminiCancel, cancelSnapshot, cancelError, pollableResourceDoNotRetry)
	}
	deleteError := client.performInteractionCleanupRequest(
		repeatContext,
		http.MethodDelete,
		geminiInteractionResourceURL(baseURL, interactionIdentifier),
		apiKey,
		structuredLogger,
	)
	deleteSnapshot := geminiInteractionSnapshot{status: telemetryProviderStateDeleted}
	if deleteError != nil {
		deleteSnapshot.status = constants.EmptyString
	}
	recordGeminiProgress(detachedContext, structuredLogger, telemetryProgressKindGeminiDelete, deleteSnapshot, deleteError, pollableResourceDoNotRetry)
	if cancelError != nil {
		return cancelError
	}
	return deleteError
}

func (client *geminiInteractionsClient) performInteractionCleanupRequest(repeatContext context.Context, method string, requestURL string, apiKey string, structuredLogger *zap.SugaredLogger) error {
	return performGeminiCleanup(repeatContext, func(requestContext context.Context) error {
		_, requestError := client.performInteractionRequest(requestContext, method, requestURL, apiKey, nil, structuredLogger)
		return requestError
	})
}

// performGeminiCleanup sends one cleanup request within its own time limit. It
// sends the request again while a full queue refuses it and repeatContext is
// active. All requests of one cleanup share repeatContext, so a full queue
// delays the caller by one limit. A refusal that outlasts the limit is the
// result, because the caller's request did not time out.
func performGeminiCleanup(repeatContext context.Context, send func(context.Context) error) error {
	requestContext, cancelRequest := context.WithTimeout(context.WithoutCancel(repeatContext), geminiInteractionCleanupTimeout)
	defer cancelRequest()
	var refusal error
	_, cleanupError := performFollowUp(repeatContext, func(context.Context) (struct{}, error) {
		requestError := send(requestContext)
		if errors.Is(requestError, errQueueFull) {
			refusal = requestError
		}
		return struct{}{}, requestError
	})
	if refusal != nil && errors.Is(cleanupError, context.DeadlineExceeded) {
		return refusal
	}
	return cleanupError
}

func (client *geminiInteractionsClient) performInteractionRequest(parentContext context.Context, method string, requestURL string, apiKey string, payload any, structuredLogger *zap.SugaredLogger) ([]byte, error) {
	var requestBody io.Reader
	if payload != nil {
		payloadBytes, _ := json.Marshal(payload)
		requestBody = bytes.NewReader(payloadBytes)
	}
	httpRequest, buildError := http.NewRequestWithContext(parentContext, method, requestURL, requestBody)
	if buildError != nil {
		structuredLogger.Errorw(logEventBuildHTTPRequest, constants.LogFieldError, buildError)
		return nil, buildError
	}
	httpRequest.Header.Set(geminiAPIKeyHeader, strings.TrimSpace(apiKey))
	httpRequest.Header.Set(geminiAPIRevisionHeader, geminiAPIRevisionValue)
	if payload != nil {
		httpRequest.Header.Set(headerContentType, mimeApplicationJSON)
	}

	statusCode, responseBytes, responseHeader, requestError := client.performInteractionHTTP(client.httpClient, httpRequest, structuredLogger)
	if statusCode == http.StatusRequestEntityTooLarge && geminiInteractionPayloadHasMedia(payload) {
		return nil, newProviderMediaLimitHTTPError(statusCode, responseHeader)
	}
	if responseError := providerResponseError(statusCode, responseHeader, requestError); responseError != nil {
		return nil, responseError
	}
	return responseBytes, nil
}

func geminiInteractionPayloadHasMedia(payload any) bool {
	if _, isTranscription := payload.(geminiTranscriptionRequest); isTranscription {
		return true
	}
	interaction, isInteraction := payload.(geminiInteractionRequest)
	if !isInteraction {
		return false
	}
	for _, step := range interaction.Input {
		for _, content := range step.Content {
			if content.Type == string(messageMediaTypeImage) || content.Type == string(messageMediaTypeAudio) {
				return true
			}
		}
	}
	return false
}

func (client *geminiInteractionsClient) logInteractionCleanupError(cleanupError error, structuredLogger *zap.SugaredLogger) {
	structuredLogger.Errorw(
		"Gemini interaction cleanup error",
		constants.LogFieldError, cleanupError,
	)
}

func (client *geminiInteractionsClient) logFileCleanupError(cleanupError error, structuredLogger *zap.SugaredLogger) {
	structuredLogger.Errorw(
		"Gemini file cleanup error",
		constants.LogFieldError, cleanupError,
	)
}

func (client *geminiInteractionsClient) prepareInteractionPayload(parentContext context.Context, apiKey string, baseURL string, model textModelDefinition, messages chatMessages, maxTokens *int, reasoningEffort string, structuredOutput *structuredOutputSchema) (geminiInteractionExecution, []geminiUploadedFile, error) {
	inlineLimit, hasInlineLimit := catalogMediaLimit(model.mediaLimits, CatalogMediaLimitIDInlineRequestBytes, messageMediaTypeImage)
	mediaCount := messages.mediaCount()
	if mediaCount == 0 {
		execution, payloadError := newGeminiInteractionExecution(model, messages, nil, maxTokens, reasoningEffort, structuredOutput)
		return execution, nil, payloadError
	}
	if !hasInlineLimit {
		return geminiInteractionExecution{}, nil, ErrProviderMediaLimit
	}
	if countError := validateGeminiMediaCounts(model, messages); countError != nil {
		return geminiInteractionExecution{}, nil, countError
	}
	inlinePossible := inlineLimit.Status != CatalogMediaLimitStatusBounded || messages.base64MediaBytes() < *inlineLimit.Value
	if inlinePossible {
		inlineExecution, payloadError := newGeminiInteractionExecution(model, messages, nil, maxTokens, reasoningEffort, structuredOutput)
		if payloadError != nil {
			return geminiInteractionExecution{}, nil, payloadError
		}
		payloadBytes, _ := json.Marshal(inlineExecution.request)
		if inlineLimit.Status != CatalogMediaLimitStatusBounded || int64(len(payloadBytes)) <= *inlineLimit.Value {
			return inlineExecution, nil, nil
		}
	}

	uploadedFiles := make([]geminiUploadedFile, 0, mediaCount)
	mediaURIs := make([]string, 0, mediaCount)
	for messageIndex := range messages {
		for attachmentIndex := range messages[messageIndex].attachments {
			attachment := &messages[messageIndex].attachments[attachmentIndex]
			if limitError := validateGeminiFileLimit(model, attachment); limitError != nil {
				return geminiInteractionExecution{}, uploadedFiles, limitError
			}
			uploadedFile, uploadError := client.uploadGeminiFile(parentContext, apiKey, baseURL, attachment)
			if uploadedFile.name != constants.EmptyString {
				uploadedFiles = append(uploadedFiles, uploadedFile)
			}
			if uploadError != nil {
				return geminiInteractionExecution{}, uploadedFiles, uploadError
			}
			mediaURIs = append(mediaURIs, uploadedFile.uri)
		}
	}
	execution, payloadError := newGeminiInteractionExecution(model, messages, mediaURIs, maxTokens, reasoningEffort, structuredOutput)
	return execution, uploadedFiles, payloadError
}

func newGeminiInteractionExecution(model textModelDefinition, messages chatMessages, mediaURIs []string, maxTokens *int, reasoningEffort string, structuredOutput *structuredOutputSchema) (geminiInteractionExecution, error) {
	input, systemInstruction, inputError := messages.geminiInteractionInput(mediaURIs)
	if inputError != nil {
		return geminiInteractionExecution{}, inputError
	}
	lifecycle := model.executionLifecycle
	if messages.mediaCount() > 0 {
		lifecycle = model.mediaExecutionLifecycle
	}
	payload := geminiInteractionRequest{
		Model:             model.providerString(),
		Input:             input,
		SystemInstruction: systemInstruction,
		ResponseFormat:    geminiStructuredResponseFormats(structuredOutput),
	}
	switch lifecycle {
	case textExecutionLifecyclePollableResource:
		payload.Background = true
		payload.Store = true
	case textExecutionLifecycleSynchronousCompletion:
		payload.Background = false
		payload.Store = false
	default:
		return geminiInteractionExecution{}, fmt.Errorf("%w: Gemini execution lifecycle is invalid", ErrProviderAPI)
	}
	if maxTokens != nil || reasoningEffort != constants.EmptyString {
		payload.GenerationConfig = &geminiInteractionGeneration{ThinkingLevel: reasoningEffort}
		if maxTokens != nil {
			payload.GenerationConfig.MaxOutputTokens = *maxTokens
		}
	}
	return geminiInteractionExecution{request: payload, lifecycle: lifecycle}, nil
}

func (messages chatMessages) mediaCount() int {
	count := 0
	for _, message := range messages {
		count += len(message.attachments)
	}
	return count
}

func (messages chatMessages) mediaTypeCount(mediaType messageMediaType) int64 {
	var count int64
	for _, message := range messages {
		for _, attachment := range message.attachments {
			if attachment.mediaType == mediaType {
				count++
			}
		}
	}
	return count
}

func (messages chatMessages) base64MediaBytes() int64 {
	var encodedBytes int64
	for _, message := range messages {
		for _, attachment := range message.attachments {
			encodedBytes += ((attachment.sizeBytes + 2) / 3) * 4
		}
	}
	return encodedBytes
}

func validateGeminiMediaCounts(model textModelDefinition, messages chatMessages) error {
	for _, mediaType := range []messageMediaType{messageMediaTypeImage, messageMediaTypeAudio} {
		limitID := CatalogMediaLimitIDImageCount
		if mediaType == messageMediaTypeAudio {
			limitID = CatalogMediaLimitIDAudioCount
		}
		limit, bounded := boundedCatalogMediaLimit(model.mediaLimits, limitID, mediaType)
		if bounded && messages.mediaTypeCount(mediaType) > limit {
			return ErrProviderMediaLimit
		}
	}
	return nil
}

func validateGeminiFileLimit(model textModelDefinition, attachment *messageMedia) error {
	limitID := CatalogMediaLimitIDImageFileBytes
	if attachment.mediaType == messageMediaTypeAudio {
		limitID = CatalogMediaLimitIDAudioFileBytes
	}
	limit, bounded := boundedCatalogMediaLimit(model.mediaLimits, limitID, attachment.mediaType)
	if bounded && attachment.sizeBytes > limit {
		return ErrProviderMediaLimit
	}
	return nil
}

// Gemini uses the same MIME spelling for inline content, staged files and URI references.
func geminiMediaMIME(mimeType string) string {
	if mimeType == messageAudioMIMEMP4 {
		return messageAudioMIMEM4A
	}
	return mimeType
}

func (client *geminiInteractionsClient) uploadGeminiFile(parentContext context.Context, apiKey string, baseURL string, attachment *messageMedia) (geminiUploadedFile, error) {
	mimeType := geminiMediaMIME(attachment.mimeType)
	startPayload := []byte(`{"file":{"display_name":"llm-proxy-media"}}`)
	startRequest, _ := http.NewRequestWithContext(parentContext, http.MethodPost, geminiFilesUploadURL(baseURL), bytes.NewReader(startPayload))
	startRequest.Header.Set(geminiAPIKeyHeader, strings.TrimSpace(apiKey))
	startRequest.Header.Set(headerContentType, mimeApplicationJSON)
	startRequest.Header.Set(geminiUploadProtocolHeader, geminiUploadProtocolResumable)
	startRequest.Header.Set(geminiUploadCommandHeader, geminiUploadCommandStart)
	startRequest.Header.Set(geminiUploadHeaderLengthHeader, strconv.FormatInt(attachment.sizeBytes, 10))
	startRequest.Header.Set(geminiUploadHeaderTypeHeader, mimeType)
	_, startHeader, startError := client.performGeminiFileRequest(startRequest)
	if startError != nil {
		return geminiUploadedFile{}, startError
	}
	uploadURL := strings.TrimSpace(startHeader.Get(geminiUploadURLHeader))
	if !providerOwnedURL(uploadURL, baseURL) {
		return geminiUploadedFile{}, ErrProviderAPI
	}
	mediaReader, readerError := attachment.reader()
	if readerError != nil {
		return geminiUploadedFile{}, readerError
	}
	uploadRequest, _ := http.NewRequestWithContext(parentContext, http.MethodPost, uploadURL, mediaReader)
	uploadRequest.ContentLength = attachment.sizeBytes
	uploadRequest.Header.Set(headerContentType, mimeType)
	uploadRequest.Header.Set(geminiUploadCommandHeader, geminiUploadCommandFinalize)
	uploadRequest.Header.Set(geminiUploadOffsetHeader, "0")
	responseBytes, _, uploadError := client.performGeminiFileRequest(uploadRequest)
	if uploadError != nil {
		return geminiUploadedFile{}, uploadError
	}
	file, parseError := validatedGeminiFile(responseBytes, attachment, baseURL)
	if parseError != nil {
		return geminiUploadedFile{}, parseError
	}
	uploadedFile := geminiUploadedFile{name: file.Name, uri: file.URI}
	for file.State == geminiFileStateProcessing {
		waitTimer := time.NewTimer(geminiFilePollInterval)
		select {
		case <-parentContext.Done():
			waitTimer.Stop()
			return uploadedFile, parentContext.Err()
		case <-waitTimer.C:
		}
		file, parseError = client.getGeminiFile(parentContext, apiKey, baseURL, uploadedFile.name, attachment)
		if parseError != nil {
			return uploadedFile, parseError
		}
		if file.Name != uploadedFile.name || file.URI != uploadedFile.uri {
			return uploadedFile, geminiFileIdentityInvalid
		}
	}
	if file.State != geminiFileStateActive {
		return uploadedFile, geminiFileStateInvalid
	}
	return uploadedFile, nil
}

func (client *geminiInteractionsClient) getGeminiFile(parentContext context.Context, apiKey string, baseURL string, fileName string, attachment *messageMedia) (geminiFile, error) {
	requestURL, urlError := geminiFileResourceURL(baseURL, fileName)
	if urlError != nil {
		return geminiFile{}, urlError
	}
	request, buildError := http.NewRequestWithContext(parentContext, http.MethodGet, requestURL, nil)
	if buildError != nil {
		return geminiFile{}, ErrProviderAPI
	}
	request.Header.Set(geminiAPIKeyHeader, strings.TrimSpace(apiKey))
	responseBytes, requestError := performFollowUp(parentContext, func(context.Context) ([]byte, error) {
		fileBytes, _, fileError := client.performGeminiFileRequest(request)
		return fileBytes, fileError
	})
	if requestError != nil {
		return geminiFile{}, requestError
	}
	var file geminiFile
	if decodeError := json.Unmarshal(responseBytes, &file); decodeError != nil {
		return geminiFile{}, geminiFileResponseInvalid
	}
	return validatedGeminiFileObject(file, attachment, baseURL)
}

func validatedGeminiFile(responseBytes []byte, attachment *messageMedia, baseURL string) (geminiFile, error) {
	var response geminiFileResponse
	if decodeError := json.Unmarshal(responseBytes, &response); decodeError != nil {
		return geminiFile{}, geminiFileResponseInvalid
	}
	return validatedGeminiFileObject(response.File, attachment, baseURL)
}

func validatedGeminiFileObject(file geminiFile, attachment *messageMedia, baseURL string) (geminiFile, error) {
	if !geminiFileNamePattern.MatchString(file.Name) || !providerOwnedFileURI(file.URI, baseURL, file.Name) {
		return geminiFile{}, geminiFileIdentityInvalid
	}
	if file.SizeBytes != strconv.FormatInt(attachment.sizeBytes, 10) {
		return geminiFile{}, geminiFileSizeInvalid
	}
	if file.MIMEType != geminiMediaMIME(attachment.mimeType) {
		return geminiFile{}, geminiFileMIMEInvalid
	}
	// The Files API base64-encodes the lowercase hexadecimal digest text.
	digest, err := base64.StdEncoding.DecodeString(file.SHA256Hash)
	if err != nil || !canonicalSHA256(string(digest)) || file.SHA256Hash != base64.StdEncoding.EncodeToString(digest) {
		return geminiFile{}, geminiFileDigestEncoding
	}
	if string(digest) != attachment.contentSHA256 {
		return geminiFile{}, geminiFileDigestMismatch
	}
	return file, nil
}

func (client *geminiInteractionsClient) performGeminiFileRequest(request *http.Request) ([]byte, http.Header, error) {
	role := hostedProviderAuxiliary
	if request.Method == http.MethodPost {
		role = hostedProviderStaging
	}
	request = request.Clone(contextWithHostedProviderRole(request.Context(), role))
	response, requestError := client.httpClient.Do(request)
	if requestError != nil {
		if contextError := request.Context().Err(); contextError != nil {
			return nil, nil, contextError
		}
		if errors.Is(requestError, errQueueFull) {
			return nil, nil, requestError
		}
		if _, hostedFailure := hostedRequestErrorCode(requestError); hostedFailure {
			return nil, nil, requestError
		}
		return nil, nil, ErrProviderAPI
	}
	defer response.Body.Close()
	responseBytes, readError := io.ReadAll(io.LimitReader(response.Body, 1024*1024+1))
	if readError != nil || len(responseBytes) > 1024*1024 {
		return nil, nil, ErrProviderAPI
	}
	if response.StatusCode == http.StatusRequestEntityTooLarge {
		return nil, response.Header, newProviderMediaLimitHTTPError(response.StatusCode, response.Header)
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return nil, response.Header, newProviderHTTPError(response.StatusCode, response.Header)
	}
	return responseBytes, response.Header, nil
}

func (client *geminiInteractionsClient) releaseGeminiFiles(parentContext context.Context, apiKey string, baseURL string, files []geminiUploadedFile) error {
	repeatContext, cancelRepeat := context.WithTimeout(context.WithoutCancel(parentContext), geminiInteractionCleanupTimeout)
	defer cancelRepeat()
	return client.deleteGeminiFiles(repeatContext, apiKey, baseURL, files)
}

func (client *geminiInteractionsClient) deleteGeminiFiles(repeatContext context.Context, apiKey string, baseURL string, files []geminiUploadedFile) error {
	cleanupErrors := make([]error, 0)
	for _, file := range files {
		requestURL, urlError := geminiFileResourceURL(baseURL, file.name)
		if urlError != nil {
			cleanupErrors = append(cleanupErrors, urlError)
			continue
		}
		cleanupError := performGeminiCleanup(repeatContext, func(requestContext context.Context) error {
			request, buildError := http.NewRequestWithContext(requestContext, http.MethodDelete, requestURL, nil)
			if buildError != nil {
				return buildError
			}
			request.Header.Set(geminiAPIKeyHeader, strings.TrimSpace(apiKey))
			_, _, requestError := client.performGeminiFileRequest(request)
			return requestError
		})
		if cleanupError != nil {
			cleanupErrors = append(cleanupErrors, cleanupError)
		}
	}
	return errors.Join(cleanupErrors...)
}

func geminiFilesUploadURL(baseURL string) string {
	parsedURL, parseError := url.Parse(strings.TrimRight(strings.TrimSpace(baseURL), "/"))
	if parseError != nil {
		return constants.EmptyString
	}
	parsedURL.Path = strings.TrimSuffix(parsedURL.Path, "/v1beta") + "/upload/v1beta/files"
	parsedURL.RawQuery = constants.EmptyString
	parsedURL.Fragment = constants.EmptyString
	return parsedURL.String()
}

func geminiFileResourceURL(baseURL string, fileName string) (string, error) {
	identifier := strings.TrimPrefix(fileName, "files/")
	if identifier == fileName || identifier == constants.EmptyString || strings.Contains(identifier, "/") {
		return constants.EmptyString, ErrProviderAPI
	}
	return strings.TrimRight(strings.TrimSpace(baseURL), "/") + "/files/" + url.PathEscape(identifier), nil
}

func providerOwnedURL(candidate string, baseURL string) bool {
	candidateURL, candidateError := url.Parse(candidate)
	providerURL, providerError := url.Parse(baseURL)
	return candidateError == nil && providerError == nil && candidateURL.IsAbs() && candidateURL.Scheme == providerURL.Scheme && candidateURL.Host == providerURL.Host && candidateURL.User == nil && candidateURL.Fragment == constants.EmptyString
}

func providerOwnedFileURI(candidate string, baseURL string, fileName string) bool {
	if !providerOwnedURL(candidate, baseURL) {
		return false
	}
	expected, err := geminiFileResourceURL(baseURL, fileName)
	return err == nil && candidate == expected
}

func (messages chatMessages) geminiInteractionInput(mediaURIs []string) ([]geminiInteractionStep, string, error) {
	input := make([]geminiInteractionStep, 0, len(messages))
	systemInstructions := []string{}
	mediaIndex := 0
	for _, message := range messages {
		if message.role == chatRoleSystem {
			systemInstructions = append(systemInstructions, message.content)
			continue
		}

		blocks := message.orderedContent()
		content := make([]geminiInteractionContent, 0, len(blocks)+1)
		if message.orderedBlocks == nil {
			content = append(content, geminiInteractionContent{Type: geminiInteractionContentText, Text: message.content})
			blocks = blocks[:len(message.attachments)]
		}
		for _, block := range blocks {
			if block.kind == chatMessageBlockText {
				content = append(content, geminiInteractionContent{Type: geminiInteractionContentText, Text: block.text})
				continue
			}
			attachment := &message.attachments[block.index]
			mediaContent := geminiInteractionContent{Type: string(attachment.mediaType), MIMEType: geminiMediaMIME(attachment.mimeType)}
			if len(mediaURIs) > 0 {
				if mediaIndex >= len(mediaURIs) {
					return nil, constants.EmptyString, ErrProviderAPI
				}
				mediaContent.URI = mediaURIs[mediaIndex]
			} else {
				attachmentBytes, attachmentError := attachment.bytes()
				if attachmentError != nil {
					return nil, constants.EmptyString, attachmentError
				}
				mediaContent.Data = base64.StdEncoding.EncodeToString(attachmentBytes)
			}
			mediaIndex++
			content = append(content, mediaContent)
		}
		input = append(input, geminiInteractionStep{Type: geminiInteractionStepUserInput, Content: content})
	}
	if len(mediaURIs) > 0 && mediaIndex != len(mediaURIs) {
		return nil, constants.EmptyString, ErrProviderAPI
	}
	return input, strings.Join(systemInstructions, "\n\n"), nil
}

func geminiInteractionsURL(baseURL string) string {
	return strings.TrimRight(strings.TrimSpace(baseURL), "/") + "/interactions"
}

func geminiInteractionResourceURL(baseURL string, interactionIdentifier string) string {
	return geminiInteractionsURL(baseURL) + "/" + url.PathEscape(interactionIdentifier)
}

func newGeminiInteractionSnapshot(responseBytes []byte) (geminiInteractionSnapshot, error) {
	var response geminiInteractionResponse
	if decodeError := json.Unmarshal(responseBytes, &response); decodeError != nil {
		return geminiInteractionSnapshot{}, decodeError
	}
	usage, usageError := parseGeminiInteractionTokenUsage(response.Usage)
	text, blocks := visibleGeminiInteractionOutput(response.Steps)
	snapshot := geminiInteractionSnapshot{
		identifier: strings.TrimSpace(response.ID),
		status:     strings.TrimSpace(response.Status),
		text:       text,
		blocks:     blocks,
		usage:      usage,
	}
	if usageError != nil {
		return snapshot, usageError
	}
	errorCodes, errorCodeError := newGeminiProviderErrorCodes(response.Errors)
	if errorCodeError != nil {
		return snapshot, errorCodeError
	}
	switch snapshot.status {
	case statusFailed:
		snapshot.terminalFailure = newGeminiInteractionTerminalFailure(geminiTerminalStatusFailed, errorCodes)
	case statusCancelled:
		snapshot.terminalFailure = newGeminiInteractionTerminalFailure(geminiTerminalStatusCancelled, errorCodes)
	case geminiInteractionStatusRequiresAction:
		snapshot.terminalFailure = newGeminiInteractionTerminalFailure(geminiTerminalStatusRequiresAction, errorCodes)
	}
	return snapshot, nil
}

func newGeminiProviderErrorCodes(providerErrors []geminiInteractionError) ([]geminiProviderErrorCode, error) {
	errorCodes := make([]geminiProviderErrorCode, 0, len(providerErrors))
	for _, providerError := range providerErrors {
		errorCode, codeError := newGeminiProviderErrorCode(providerError.Code)
		if codeError != nil {
			return nil, codeError
		}
		errorCodes = append(errorCodes, errorCode)
	}
	return errorCodes, nil
}

func newGeminiProviderErrorCode(rawCode string) (geminiProviderErrorCode, error) {
	parsedCode, parseError := url.ParseRequestURI(rawCode)
	errorClass := constants.EmptyString
	if parseError == nil {
		errorClass = path.Base(parsedCode.Path)
	}
	if parseError != nil ||
		len(rawCode) > geminiProviderErrorCodeMaximumLength ||
		parsedCode.Scheme != "https" ||
		parsedCode.Host == "" ||
		parsedCode.User != nil ||
		parsedCode.RawQuery != "" ||
		parsedCode.Fragment != "" ||
		parsedCode.Opaque != "" ||
		parsedCode.RawPath != "" ||
		parsedCode.String() != rawCode ||
		path.Clean(parsedCode.Path) != parsedCode.Path ||
		len(errorClass) > geminiProviderErrorClassMaximumLength ||
		!geminiProviderErrorClassPattern.MatchString(errorClass) {
		return geminiProviderErrorCode{}, fmt.Errorf("%w: Gemini Interactions response has an invalid error code URI", ErrProviderAPI)
	}
	return geminiProviderErrorCode{uri: rawCode, errorClass: geminiProviderErrorClass(errorClass)}, nil
}

func newGeminiInteractionTerminalFailure(status geminiTerminalStatus, codes []geminiProviderErrorCode) *geminiInteractionTerminalFailure {
	return &geminiInteractionTerminalFailure{error: ErrProviderAPI, status: status, codes: append([]geminiProviderErrorCode(nil), codes...)}
}

func (failure *geminiInteractionTerminalFailure) Unwrap() error {
	return ErrProviderAPI
}

func (failure *geminiInteractionTerminalFailure) providerFailureCodes() []string {
	errorCodes := make([]string, 0, len(failure.codes))
	for _, errorCode := range failure.codes {
		errorCodes = append(errorCodes, errorCode.uri)
	}
	return errorCodes
}

func (failure *geminiInteractionTerminalFailure) providerFailureRetryable() bool {
	if failure.status != geminiTerminalStatusFailed || len(failure.codes) == 0 {
		return false
	}
	for _, errorCode := range failure.codes {
		if !retryableGeminiTerminalErrorCode(errorCode) {
			return false
		}
	}
	return true
}

func retryableGeminiTerminalErrorCode(errorCode geminiProviderErrorCode) bool {
	switch errorCode.errorClass {
	case "aborted", "api_error", "deadline_exceeded", "rate_limit_exceeded", "service_unavailable", "too_many_requests":
		return true
	default:
		return false
	}
}

func (snapshot geminiInteractionSnapshot) providerFailureCodes() []string {
	if snapshot.terminalFailure == nil {
		return nil
	}
	return snapshot.terminalFailure.providerFailureCodes()
}

func (snapshot geminiInteractionSnapshot) isPending() bool {
	return snapshot.status == statusQueued || snapshot.status == statusInProgress
}

func (snapshot geminiInteractionSnapshot) cleanupMode() geminiInteractionCleanupMode {
	if snapshot.isPending() {
		return geminiInteractionCancelAndDelete
	}
	return geminiInteractionDeleteOnly
}

func (snapshot geminiInteractionSnapshot) resolve() (textGenerationResult, error) {
	generation := textGenerationResult{text: snapshot.text, blocks: snapshot.blocks, usage: snapshot.usage}
	switch snapshot.status {
	case statusCompleted:
		if utils.IsBlank(snapshot.text) {
			return textGenerationResult{usage: snapshot.usage}, fmt.Errorf("%w: Gemini Interactions completed without model text", ErrProviderAPI)
		}
		return generation, nil
	case statusIncomplete:
		return generation, errProviderOutputLimitReached
	case geminiInteractionStatusRequiresAction, statusFailed, statusCancelled:
		return textGenerationResult{usage: snapshot.usage}, snapshot.terminalFailure
	default:
		return textGenerationResult{usage: snapshot.usage}, fmt.Errorf("%w: Gemini Interactions unknown status=%s", ErrProviderAPI, snapshot.status)
	}
}

func visibleGeminiInteractionOutput(steps []geminiInteractionStep) (string, []completionBlock) {
	visibleText := constants.EmptyString
	var visibleBlocks []completionBlock
	for _, step := range steps {
		if step.Type != geminiInteractionStepModelOutput {
			continue
		}
		var textBuilder strings.Builder
		var blocks []completionBlock
		for _, content := range step.Content {
			if content.Type != geminiInteractionContentText {
				continue
			}
			blocks = append(blocks, completionBlock{Text: content.Text})
			if !utils.IsBlank(content.Text) {
				textBuilder.WriteString(content.Text)
			}
		}
		if textBuilder.Len() > 0 {
			visibleText = textBuilder.String()
			visibleBlocks = blocks
		}
	}
	return visibleText, visibleBlocks
}

func parseGeminiInteractionTokenUsage(usage *geminiInteractionTokenUsage) (*tokenUsage, error) {
	if usage == nil {
		return nil, nil
	}
	return normalizeTokenUsage(usage.TotalInputTokens, usage.TotalOutputTokens, usage.TotalTokens)
}
