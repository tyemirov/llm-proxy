// Package llmproxycontract exposes canonical llm-proxy wire-contract literals.
package llmproxycontract

import "net/http"

// ExecutionMode selects how the proxy submits a structured request to OpenAI.
type ExecutionMode string

const (
	// ExecutionModeBackground selects the default creation and polling lifecycle.
	ExecutionModeBackground ExecutionMode = "background"
	// ExecutionModeForeground waits for the result of the original provider POST.
	ExecutionModeForeground ExecutionMode = "foreground"
)

// Valid reports whether the mode is a supported explicit header value.
func (mode ExecutionMode) Valid() bool {
	return mode == ExecutionModeBackground || mode == ExecutionModeForeground
}

// RetryableStructuredFailure reports whether a recorded synchronous failure permits an SDK resubmission.
func RetryableStructuredFailure(status int, cause string) bool {
	switch status {
	case http.StatusTooManyRequests:
		return cause == ErrorCodeProviderRateLimited
	case http.StatusServiceUnavailable:
		return cause == ErrorCodeServiceUnavailable
	case http.StatusGatewayTimeout:
		return cause == ErrorCodeRequestTimeout
	default:
		return false
	}
}

const (
	// FinancialRequestsPath exposes tenant-owned hosted financial evidence.
	FinancialRequestsPath = "/model/v1/financial-requests"
	// FinancialQuotesPath owns mandatory quoted hosted execution.
	FinancialQuotesPath = "/model/v1/financial-quotes"
	// ErrorCodeFinancialQuoteInvalid identifies invalid quote input.
	ErrorCodeFinancialQuoteInvalid = "quote_invalid"
	// ErrorCodeFinancialQuoteNotFound identifies absent tenant-owned quotes.
	ErrorCodeFinancialQuoteNotFound = "quote_not_found"
	// ErrorCodeFinancialQuoteConflict identifies an incompatible quote transition.
	ErrorCodeFinancialQuoteConflict = "quote_conflict"
	// ErrorCodeFinancialQuoteExpired identifies an expired unconsumed quote.
	ErrorCodeFinancialQuoteExpired = "quote_expired"
	// ErrorCodeFinancialQuoteUnavailable identifies unavailable hosted quoting.
	ErrorCodeFinancialQuoteUnavailable = "quote_unavailable"
	// HeaderFinancialQuoteID binds execution replies to the addressed quote.
	HeaderFinancialQuoteID = "X-LLM-Proxy-Quote-ID"
	// HeaderFinancialProcessingDigest pins the caller processing identity.
	HeaderFinancialProcessingDigest = "X-LLM-Proxy-Processing-Digest"
	// HeaderFinancialRequestDigest pins the exact prepared intent.
	HeaderFinancialRequestDigest = "X-LLM-Proxy-Request-Digest"
	// ErrorCodeFinancialRequestInvalid identifies an invalid financial read identity.
	ErrorCodeFinancialRequestInvalid = "financial_request_invalid"
	// ErrorCodeFinancialRequestNotFound identifies absent tenant-owned financial evidence.
	ErrorCodeFinancialRequestNotFound = "financial_request_not_found"
	// ErrorCodeFinancialStatusUnavailable identifies unavailable retained financial evidence.
	ErrorCodeFinancialStatusUnavailable = "financial_status_unavailable"
	// AssetPath is the authenticated tenant asset upload endpoint.
	AssetPath = "/model/v1/assets"
	// MediaCapabilitiesPath is the authenticated tenant media capability resource.
	MediaCapabilitiesPath = "/model/v1/capabilities"
	// MediaOperationsPath is the authenticated tenant media operation collection.
	MediaOperationsPath = "/model/v1/operations"
	// MediaVoicesPath is the authenticated tenant voice collection.
	MediaVoicesPath = "/model/v1/voices"
	// ProviderDiagnosticsPath contains retained tenant operation counts for assigned providers.
	ProviderDiagnosticsPath = "/model/v1/provider-diagnostics"
	// ProviderDiagnosticsScopeTenant identifies operation counts owned by the authenticated tenant.
	ProviderDiagnosticsScopeTenant = "tenant"
	// ErrorCodeProviderDiagnosticsNotFound identifies absent provider diagnostic authority.
	ErrorCodeProviderDiagnosticsNotFound = "provider_diagnostics_not_found"
	// MediaCapabilityVideoGenerate identifies durable video generation.
	MediaCapabilityVideoGenerate = "video.generate"
	// MediaCapabilityImageGenerate identifies durable image generation.
	MediaCapabilityImageGenerate = "image.generate"
	// MediaCapabilityImageEdit identifies durable image editing.
	MediaCapabilityImageEdit = "image.edit"
	// MediaCapabilityAudioTranscribe identifies durable speech transcription.
	MediaCapabilityAudioTranscribe = "audio.transcribe"
	// MediaCapabilityAudioDiarize identifies durable speaker diarization.
	MediaCapabilityAudioDiarize = "audio.diarize"
	// MediaCapabilityAudioDictionaryCreate identifies pronunciation dictionary creation.
	MediaCapabilityAudioDictionaryCreate = "audio.dictionary.create"
	// MediaCapabilityAudioAlign identifies durable transcript alignment.
	MediaCapabilityAudioAlign = "audio.align"
	// MediaCapabilitySubtitlesCreate identifies durable subtitle creation.
	MediaCapabilitySubtitlesCreate = "subtitles.create"
	// MediaCapabilityAudioSpeechGenerate identifies durable speech synthesis.
	MediaCapabilityAudioSpeechGenerate = "audio.speech.generate"
	// MediaCapabilityAudioSpeechConvert identifies durable voice conversion.
	MediaCapabilityAudioSpeechConvert = "audio.speech.convert"
	// MediaCapabilityAudioVoiceExtract identifies durable voice extraction.
	MediaCapabilityAudioVoiceExtract = "audio.voice.extract"
	// MediaOperationStateQueued identifies accepted work awaiting a worker.
	MediaOperationStateQueued = "queued"
	// MediaOperationStateRunning identifies claimed work with current execution authority.
	MediaOperationStateRunning = "running"
	// MediaOperationStateSucceeded identifies a terminal operation with published outputs.
	MediaOperationStateSucceeded = "succeeded"
	// MediaOperationStateFailed identifies a terminal operation with caller-safe error evidence.
	MediaOperationStateFailed = "failed"
	// MediaOperationStateCancelled identifies provider-confirmed or pre-dispatch cancellation.
	MediaOperationStateCancelled = "cancelled"
	// MediaOperationStateUncertain identifies a provider outcome that cannot be proved.
	MediaOperationStateUncertain = "uncertain"
	// MediaCancellationNotRequested identifies an operation without a cancellation request.
	MediaCancellationNotRequested = "not_requested"
	// MediaCancellationRequested identifies a persisted cancellation request awaiting observation.
	MediaCancellationRequested = "requested"
	// MediaCancellationConfirmed identifies proved cancellation.
	MediaCancellationConfirmed = "confirmed"
	// MediaCancellationUnsupported identifies a provider that cannot confirm cancellation.
	MediaCancellationUnsupported = "unsupported"
	// HeaderRequestID carries the proxy-owned identifier used to correlate one public request with structured logs.
	HeaderRequestID = "X-LLM-Proxy-Request-ID"
	// HeaderApplicationErrorCode and HeaderApplicationErrorMessage report an application adapter error on HEAD.
	HeaderApplicationErrorCode    = "X-LLM-Proxy-Application-Error-Code"
	HeaderApplicationErrorMessage = "X-LLM-Proxy-Application-Error-Message"
	// HeaderIdempotencyKey binds one hosted or structured request intent to one execution.
	HeaderIdempotencyKey = "Idempotency-Key"
	// HeaderExecutionMode selects upstream execution independently of HTTP admission.
	HeaderExecutionMode = "X-LLM-Proxy-Execution-Mode"
	// HeaderPrefer carries the caller's execution preference.
	HeaderPrefer = "Prefer"
	// HeaderPreferenceApplied acknowledges the selected execution preference.
	HeaderPreferenceApplied = "Preference-Applied"
	// PreferenceRespondAsync selects asynchronous native structured execution.
	PreferenceRespondAsync = "respond-async"
	// HeaderStructuredRequestState reports the durable state of a structured request.
	HeaderStructuredRequestState = "X-LLM-Proxy-Structured-Request-State"
	// HeaderRetryAllowed reports a recorded synchronous request eligible for an explicit same-intent retry.
	HeaderRetryAllowed = "X-LLM-Proxy-Retry-Allowed"
	// RetrySameIntent identifies an explicit retry with exactly the same key and validated intent.
	RetrySameIntent = "same-intent"
	// HeaderResolvedProvider and HeaderResolvedModel identify the route the proxy selected.
	HeaderResolvedProvider = "X-LLM-Proxy-Resolved-Provider"
	HeaderResolvedModel    = "X-LLM-Proxy-Resolved-Model"
	// HeaderCompletionState reports the completed disposition of a successful native result.
	HeaderCompletionState = "X-LLM-Proxy-Completion-State"
	CompletionCompleted   = "completed"
	// StructuredRequestPath reads retained hosted or structured text requests.
	StructuredRequestPath = "/v2/requests"
	// TenantIdentityPath is the authenticated tenant identity endpoint.
	TenantIdentityPath = "/v2/identity"
	// HeaderRequestTimeoutSeconds carries the accepted proxy work budget for one upstream request.
	HeaderRequestTimeoutSeconds = "X-LLM-Proxy-Request-Timeout-Seconds"
	// ErrorCodeInvalidRequestTimeout identifies a rejected request-timeout header.
	ErrorCodeInvalidRequestTimeout = "invalid_request_timeout"
	// ErrorCodeProviderError identifies a sanitized upstream provider failure.
	ErrorCodeProviderError = "provider_error"
	// ErrorCodeProviderRateLimited identifies a sanitized upstream provider rate-limit response.
	ErrorCodeProviderRateLimited = "provider_rate_limited"
	// ErrorCodeImageModerationInput identifies an explicit block of the prompt or input images.
	ErrorCodeImageModerationInput = "image_moderation_input"
	// ErrorCodeImageModerationOutput identifies an explicit block of a generated image.
	ErrorCodeImageModerationOutput = "image_moderation_output"
	// ErrorCodeImageModerationBlocked identifies an explicit block without a known stage.
	ErrorCodeImageModerationBlocked = "image_moderation_blocked"
	// ErrorCodeImageRequestInvalid identifies a provider-confirmed invalid image request.
	ErrorCodeImageRequestInvalid = "image_request_invalid"
	// ErrorCodeProviderMediaLimitExceeded identifies media that exceeds the selected provider offering limit.
	ErrorCodeProviderMediaLimitExceeded = "provider_media_limit_exceeded"
	// ErrorCodeRequestTimeout identifies expiration of the accepted proxy work budget.
	ErrorCodeRequestTimeout = "request_timeout"
	// ErrorCodeRequestMemoryCapacityExceeded identifies a request that the buffered request memory budget cannot admit.
	ErrorCodeRequestMemoryCapacityExceeded = "request_memory_capacity_exceeded"
	// ErrorCodeServiceUnavailable identifies a failure to admit structured work.
	ErrorCodeServiceUnavailable = "service_unavailable"
	// ErrorCodeInvalidIdempotencyKey identifies a missing or malformed idempotency key.
	ErrorCodeInvalidIdempotencyKey = "invalid_idempotency_key"
	// ErrorCodeHostedAuthorityDenied identifies unavailable hosted execution authority.
	ErrorCodeHostedAuthorityDenied = "hosted_authority_denied"
	// ErrorCodeHostedResultExpired identifies an expired result with retained request identity.
	ErrorCodeHostedResultExpired = "hosted_result_expired"
	// ErrorCodeUsageJournalConflict identifies conflicting hosted request intent or state.
	ErrorCodeUsageJournalConflict = "usage_journal_conflict"
	// ErrorCodeUsageJournalClaimLost identifies an obsolete execution worker.
	ErrorCodeUsageJournalClaimLost = "usage_journal_claim_lost"
	// ErrorCodeUsageJournalUnavailable identifies a failed durable usage write.
	ErrorCodeUsageJournalUnavailable = "usage_journal_unavailable"
	// ErrorCodeMediaWorkerShutdown identifies interrupted media during service shutdown.
	ErrorCodeMediaWorkerShutdown = "worker_shutdown"
	// ErrorCodeMediaOperationNotStarted identifies a failed operation whose deadline passed before any provider request.
	ErrorCodeMediaOperationNotStarted = "operation_not_started"
	// ErrorCodeInsufficientFunds identifies a request rejected before paid dispatch.
	ErrorCodeInsufficientFunds = "insufficient_funds"
	// ErrorCodeFinancialAdmissionUnavailable identifies an unavailable financial transaction.
	ErrorCodeFinancialAdmissionUnavailable = "financial_admission_unavailable"
	// ErrorCodeStructuredRequestNotFound identifies a missing tenant-bound durable request.
	ErrorCodeStructuredRequestNotFound = "structured_request_not_found"
	// ErrorCodeStructuredRequestIntentConflict identifies reuse of one key for a different request intent.
	ErrorCodeStructuredRequestIntentConflict = "structured_request_intent_conflict"
	// ErrorCodeStructuredRequestOutcomeUnknown identifies a dispatched request whose provider outcome cannot be proved.
	ErrorCodeStructuredRequestOutcomeUnknown = "structured_request_outcome_unknown"
	// ErrorCodeStructuredRequestFailed identifies a terminal provider failure recorded for a structured request.
	ErrorCodeStructuredRequestFailed = "structured_request_failed"
	// ErrorCodeStructuredRequestInvalid identifies invalid structured-request state at submission.
	ErrorCodeStructuredRequestInvalid = "structured_request_invalid"
	// ErrorCodeStructuredRequestStore identifies a durable request-store failure.
	ErrorCodeStructuredRequestStore = "structured_request_store_error"
	// ErrorCodeMediaOperationInvalid identifies an invalid media operation request.
	ErrorCodeMediaOperationInvalid = "media_operation_invalid"
	// ErrorCodeMediaOperationUnavailable identifies a route without an available execution adapter or credential.
	ErrorCodeMediaOperationUnavailable = "media_operation_unavailable"
	// ErrorCodeMediaOperationNotFound identifies a missing tenant-owned operation.
	ErrorCodeMediaOperationNotFound = "media_operation_not_found"
	// ErrorCodeMediaOperationIntentConflict identifies changed intent under an accepted key.
	ErrorCodeMediaOperationIntentConflict = "media_operation_intent_conflict"
	// ErrorCodeMediaOperationCapacity identifies exhausted accepted-operation capacity.
	ErrorCodeMediaOperationCapacity = "media_operation_capacity_exceeded"
	// ErrorCodeMediaOperationStore identifies a durable media store failure.
	ErrorCodeMediaOperationStore = "media_operation_store_error"
	// ErrorCodeMediaOperationExpired identifies a retained idempotency tombstone after operation detail expiry.
	ErrorCodeMediaOperationExpired = "media_operation_expired"
	// ErrorCodeMediaVoiceInvalid identifies an invalid voice-resource request.
	ErrorCodeMediaVoiceInvalid = "media_voice_invalid"
	// ErrorCodeMediaVoiceNotFound identifies a missing tenant-owned voice.
	ErrorCodeMediaVoiceNotFound = "media_voice_not_found"
	// ErrorCodeMediaVoiceProvider identifies a sanitized voice-provider failure.
	ErrorCodeMediaVoiceProvider = "media_voice_provider_error"
	// ErrorCodeMediaVoiceProviderRefused identifies a voice list that the provider refuses until its connection changes.
	ErrorCodeMediaVoiceProviderRefused = "media_voice_provider_refused"
	// ErrorCodeMediaVoiceStore identifies a durable voice-store failure.
	ErrorCodeMediaVoiceStore = "media_voice_store_error"
	// ErrorCodeAssetInvalid identifies an invalid asset upload.
	ErrorCodeAssetInvalid = "asset_invalid"
	// ErrorCodeAssetMIMEMismatch identifies an attachment that declares a different type from its stored asset.
	ErrorCodeAssetMIMEMismatch = "asset_mime_mismatch"
	// ErrorCodeAssetInUse identifies an asset protected by an active durable operation reference.
	ErrorCodeAssetInUse = "asset_in_use"
)
