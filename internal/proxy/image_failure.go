package proxy

import (
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strings"

	"github.com/tyemirov/llm-proxy/pkg/llmproxycontract"
)

// Keep the operation's error code stable across polling and replay. Only
// allowlisted diagnostic fields reach the private operation log.
type imageFailureEvidence struct {
	status                 int
	requestID, code, stage string
	categories             []string
}

const imageErrorLimit = 64 << 10

var imageRequestID = regexp.MustCompile(`^req_[0-9a-f]{32}$`)

func imageHTTPFailure(response *http.Response) MediaOperationExecutionResult {
	status := response.StatusCode
	evidence := &imageFailureEvidence{status: status}
	if id := response.Header.Get("X-Request-Id"); imageRequestID.MatchString(id) {
		evidence.requestID = id
	}
	// A timeout or upstream outage is not evidence that rendering never ran.
	if status == http.StatusRequestTimeout || status < 400 || status >= 500 {
		result := imageGenerationUncertain()
		result.imageFailure = evidence
		return result
	}
	var envelope struct {
		Error json.RawMessage `json:"error"`
	}
	if data, err := io.ReadAll(io.LimitReader(response.Body, imageErrorLimit+1)); err == nil && len(data) <= imageErrorLimit {
		if json.Unmarshal(data, &envelope) != nil {
			envelope.Error = nil
		}
	}
	return evidence.failure(envelope.Error)
}

func imageStreamFailure(data []byte) MediaOperationExecutionResult {
	var envelope struct {
		Error json.RawMessage `json:"error"`
	}
	if len(data) <= imageErrorLimit && json.Unmarshal(data, &envelope) == nil && len(envelope.Error) > 0 {
		data = envelope.Error
	}
	return (&imageFailureEvidence{status: http.StatusOK}).failure(data)
}

func (evidence *imageFailureEvidence) failure(raw []byte) MediaOperationExecutionResult {
	code := llmproxycontract.ErrorCodeProviderError
	var detail struct {
		Code       json.RawMessage `json:"code"`
		Status     string          `json:"status"`
		Type       string          `json:"type"`
		Moderation json.RawMessage `json:"moderation_details"`
	}
	if len(raw) <= imageErrorLimit && json.Unmarshal(raw, &detail) == nil {
		var reason string
		// Some Google endpoints use a numeric code and a symbolic status.
		if json.Unmarshal(detail.Code, &reason) != nil || reason == "" {
			reason = detail.Status
		}
		if reason == "" && detail.Type == "invalid_request_error" {
			reason = detail.Type
		}
		code = evidence.classify(reason, detail.Moderation)
	}
	if evidence.status == http.StatusTooManyRequests {
		code = llmproxycontract.ErrorCodeProviderRateLimited
	}
	return MediaOperationExecutionResult{State: MediaOperationStateFailed, ErrorCode: code, imageFailure: evidence}
}

// Never infer a block from prose, an HTTP status, or the absence of an image.
func (evidence *imageFailureEvidence) classify(reason string, details json.RawMessage) string {
	switch reason {
	case "jailbreak", "prohibited_content", "blocklist":
		evidence.code, evidence.stage = reason, "input"
		return llmproxycontract.ErrorCodeImageModerationInput
	case "moderation_blocked", "content_policy_violation", "safety", "image_safety", "IMAGE_SAFETY":
		evidence.code = reason
		return evidence.moderation(details)
	case "invalid_request_error", "invalid_argument", "INVALID_ARGUMENT", "invalid_image", "invalid_image_format", "image_too_large", "invalid_value":
		evidence.code = reason
		return llmproxycontract.ErrorCodeImageRequestInvalid
	case "invalid_api_key", "permission_denied", "insufficient_quota", "billing_hard_limit_reached", "model_not_found",
		"PERMISSION_DENIED", "UNAUTHENTICATED", "RESOURCE_EXHAUSTED", "api_error", "service_unavailable", "rate_limit_exceeded", "deadline_exceeded":
		evidence.code = reason
	}
	return llmproxycontract.ErrorCodeProviderError
}

func (evidence *imageFailureEvidence) moderation(raw []byte) string {
	var details struct {
		Stage      string   `json:"moderation_stage"`
		Categories []string `json:"categories"`
	}
	if json.Unmarshal(raw, &details) == nil {
		for _, category := range details.Categories {
			switch category {
			case "violence", "self-harm", "sexual", "harassment", "hate", "illicit":
				if !slices.Contains(evidence.categories, category) {
					evidence.categories = append(evidence.categories, category)
				}
			}
		}
		switch details.Stage {
		case "input":
			evidence.stage = details.Stage
			return llmproxycontract.ErrorCodeImageModerationInput
		case "output":
			evidence.stage = details.Stage
			return llmproxycontract.ErrorCodeImageModerationOutput
		}
	}
	evidence.stage = "unknown"
	return llmproxycontract.ErrorCodeImageModerationBlocked
}

// publicCategories returns the reported categories of a confirmed content block.
func (evidence *imageFailureEvidence) publicCategories(publicError string) []string {
	if evidence == nil {
		return nil
	}
	switch publicError {
	case llmproxycontract.ErrorCodeImageModerationInput, llmproxycontract.ErrorCodeImageModerationOutput, llmproxycontract.ErrorCodeImageModerationBlocked:
		return evidence.categories
	}
	return nil
}

func geminiImageFailure(errors []geminiInteractionError) MediaOperationExecutionResult {
	result := MediaOperationExecutionResult{State: MediaOperationStateFailed, ErrorCode: llmproxycontract.ErrorCodeProviderError}
	for _, item := range errors {
		reason := item.Code
		if code, err := newGeminiProviderErrorCode(reason); err == nil {
			reason = string(code.errorClass)
		}
		evidence := &imageFailureEvidence{status: http.StatusOK}
		code := evidence.classify(reason, nil)
		if evidence.stage != "" || code == llmproxycontract.ErrorCodeImageRequestInvalid || result.imageFailure == nil || result.imageFailure.code == "" {
			result.ErrorCode, result.imageFailure = code, evidence
		}
		if evidence.stage != "" {
			break
		}
	}
	return result
}

func (service *mediaOperationService) logImageFailure(record mediaOperationRecord, result MediaOperationExecutionResult) {
	e := result.imageFailure
	if e == nil || service.logger == nil {
		return
	}
	service.logger.Warnw("image provider failure", "operation_id", record.OperationID,
		logFieldProvider, record.Provider, "model", record.Model, logFieldUpstreamCode, e.status,
		"provider_request_id", e.requestID, "provider_code", e.code, "moderation_stage", e.stage,
		"moderation_categories", strings.Join(e.categories, ","), "error_code", result.ErrorCode)
}
