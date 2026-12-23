package proxy

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestImageGenerationFailureEvidenceBoundary(t *testing.T) {
	for _, tc := range []struct{ name, body, public, private string }{
		{"Google input block", `{"error":{"code":"prohibited_content","message":"private"}}`, "image_moderation_input", "prohibited_content"},
		{"Google unlocated block", `{"error":{"code":"safety"}}`, "image_moderation_blocked", "safety"},
		{"google request", `{"error":{"code":400,"status":"INVALID_ARGUMENT"}}`, "image_request_invalid", "INVALID_ARGUMENT"},
		{"credentials", `{"error":{"code":"invalid_api_key","type":"invalid_request_error"}}`, "provider_error", "invalid_api_key"},
		{"malformed", `{"error":{"code":"moderation_blocked"}`, "provider_error", ""},
		{"unknown", `{"error":{"code":"secret_route","message":"moderation_blocked","moderation_details":{"moderation_stage":"input"}}}`, "provider_error", ""},
		{"large", `{"error":{"code":"moderation_blocked","message":"` + strings.Repeat("a", imageErrorLimit) + `"}}`, "provider_error", ""},
		{"unrecognized stage", `{"error":{"code":"moderation_blocked","moderation_details":{"moderation_stage":"private_detail"}}}`, "image_moderation_blocked", "moderation_blocked"},
		{"no detail", `{"error":null}`, "provider_error", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := strings.NewReader(tc.body)
			got := imageHTTPFailure(&http.Response{StatusCode: http.StatusBadRequest, Body: io.NopCloser(body), Header: http.Header{"X-Request-Id": {"req_invalid_private_value"}}})
			evidence := got.imageFailure
			if got.State != MediaOperationStateFailed || got.ErrorCode != tc.public || evidence == nil || evidence.code != tc.private || evidence.requestID != "" || len(evidence.categories) > 0 || (evidence.stage != "" && evidence.stage != "unknown" && !(evidence.stage == "input" && tc.public == "image_moderation_input")) || len(tc.body)-body.Len() > imageErrorLimit+1 {
				t.Fatalf("unsafe or misclassified error: %s %+v", got.ErrorCode, evidence)
			}
		})
	}
	nested := imageStreamFailure([]byte(`{"type":"error","error":{"code":"content_policy_violation"}}`))
	if nested.ErrorCode != "image_moderation_blocked" {
		t.Fatal(nested)
	}
}

func TestGeminiImageTerminalEvidence(t *testing.T) {
	adapter := &imageGenerationAdapter{}
	for _, tc := range []struct{ name, body, want, reason string }{
		{"short code", `{"status":"failed","errors":[{"code":"prohibited_content"}]}`, "image_moderation_input", "prohibited_content"},
		{"redact", `{"status":"failed","errors":[{"code":"private"},{"code":"https://example.org/unknown_private_value"}]}`, "provider_error", ""},
		{"input", `{"status":"failed","errors":[{"code":"https://example.org/api_error"},{"code":"https://example.org/invalid_argument"}]}`, "image_request_invalid", "invalid_argument"},
		{"terminal", `{"status":"failed","errors":[{"code":"https://example.org/service_unavailable"}]}`, "provider_error", "service_unavailable"},
		{"moderated", `{"status":"failed","errors":[{"code":"https://example.org/invalid_argument"},{"code":"https://example.org/image_safety"}]}`, "image_moderation_blocked", "image_safety"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := adapter.decodeGeminiImage([]byte(tc.body), imageGenerationControls{})
			var reason string
			if got.imageFailure != nil {
				reason = got.imageFailure.code
			}
			if got.ErrorCode != tc.want || got.State != MediaOperationStateFailed || reason != tc.reason {
				t.Fatalf("terminal failure %s reason=%s", got.ErrorCode, reason)
			}
		})
	}
}
