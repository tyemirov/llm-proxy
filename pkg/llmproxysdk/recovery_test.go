package llmproxysdk_test

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/tyemirov/llm-proxy/pkg/llmproxycontract"
	"github.com/tyemirov/llm-proxy/pkg/llmproxysdk"
)

func TestRecoveryContractDeclaresRetryAfter(t *testing.T) {
	operations, err := llmproxysdk.Operations()
	if err != nil {
		t.Fatal(err)
	}
	for _, operation := range []llmproxysdk.Operation{llmproxysdk.GetV2StructuredRequest, llmproxysdk.PostV2Messages} {
		for _, status := range []int{http.StatusTooManyRequests, http.StatusServiceUnavailable, http.StatusGatewayTimeout} {
			response, ok := operations[operation].ResponseFor(status)
			if !ok || !slices.Contains(response.Headers, "Retry-After") {
				t.Errorf("%s %d missing Retry-After in %v", operation, status, response.Headers)
			}
		}
	}
	for _, status := range []int{http.StatusRequestEntityTooLarge, http.StatusBadGateway} {
		response, ok := operations[llmproxysdk.GetV2StructuredRequest].ResponseFor(status)
		if !ok || slices.Contains(response.Headers, "Retry-After") || slices.Contains(response.Headers, llmproxycontract.HeaderRetryAllowed) {
			t.Errorf("unexpected terminal response contract for %d: %v", status, response.Headers)
		}
	}
}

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
