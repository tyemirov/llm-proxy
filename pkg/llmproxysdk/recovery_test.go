package llmproxysdk_test

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"testing"
	"time"

	"github.com/tyemirov/llm-proxy/pkg/llmproxysdk"
)

type recoveryCaller func(context.Context, llmproxysdk.Operation, llmproxysdk.Request) (llmproxysdk.Response, error)

func (call recoveryCaller) Call(ctx context.Context, operation llmproxysdk.Operation, request llmproxysdk.Request) (llmproxysdk.Response, error) {
	return call(ctx, operation, request)
}

func TestRecoveryDoesNotRepeatAnUnconfirmedSubmission(t *testing.T) {
	var operations []llmproxysdk.Operation
	client := recoveryCaller(func(_ context.Context, operation llmproxysdk.Operation, request llmproxysdk.Request) (llmproxysdk.Response, error) {
		operations = append(operations, operation)
		if request.Headers.Get("Idempotency-Key") != "original" {
			t.Fatal("recovery changed the request identity")
		}
		if operation == llmproxysdk.PostV2Messages {
			return llmproxysdk.Response{}, llmproxysdk.ErrTransport
		}
		return llmproxysdk.Response{Status: http.StatusNotFound}, &llmproxysdk.HTTPError{Operation: operation, Status: http.StatusNotFound, Code: "structured_request_not_found"}
	})
	result, err := llmproxysdk.SubmitAndRecoverNative(t.Context(), client, llmproxysdk.Request{
		Headers: http.Header{"Idempotency-Key": {"original"}},
	}, llmproxysdk.RecoveryPolicy{MaxReads: 2, Timeout: time.Second}, true)
	var failure *llmproxysdk.RecoveryError
	if !errors.As(err, &failure) || failure.Outcome != llmproxysdk.RecoveryUncertain || result.Identity != "original" {
		t.Fatalf("result=%+v error=%v", result, err)
	}
	expected := []llmproxysdk.Operation{llmproxysdk.PostV2Messages, llmproxysdk.GetV2StructuredRequest, llmproxysdk.GetV2StructuredRequest}
	if !reflect.DeepEqual(operations, expected) {
		t.Fatalf("operations=%v, want %v", operations, expected)
	}
}
