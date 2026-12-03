package proxy

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"go.uber.org/zap"
)

func TestOpenAITransientContinuationLive(t *testing.T) {
	if os.Getenv("LLM_PROXY_LIVE_OPENAI_RESPONSE_STORAGE") != "true" {
		t.Skip("explicit paid OpenAI storage qualification required")
	}
	key := os.Getenv("OPENAI_API_KEY")
	if key == "" {
		t.Fatal("OPENAI_API_KEY is required")
	}
	provider := internalManagementProviderRegistry().definitions[ProviderNameOpenAI]
	model := provider.textModels["gpt-6-luna"]
	provider, ok := provider.resolvedTransport(model.transportIdentifier)
	if !ok || !model.supportsResponseStorage() {
		t.Fatal("expected the qualified OpenAI Responses route")
	}
	client := newPollableOpenAIClient(HTTPClient, NewEndpoints(), provider.activeTransport.resourceVisibility)
	client.storeResponses = false
	logger := zap.NewNop().Sugar()
	ctx, cancel := context.WithTimeout(t.Context(), 120*time.Second)
	defer cancel()
	ctx = requestContextWithTelemetry(ctx, newRequestTelemetry("live-continuation", "/v1/responses"))
	const effort = "none"
	limit := 128
	initialID, err := client.startContinuationResponse(ctx, key, map[string]any{
		keyModel: model.providerString(), keyBackground: true, keyStore: false, keyMaxOutputTokens: limit,
		keyReasoning: map[string]string{keyEffort: effort},
		keyInput:     "The codeword for the final answer is ORCHID. Reply now with exactly READY. When asked to synthesize the final answer, reply with exactly the codeword and no punctuation.",
	}, logger)
	if err != nil {
		t.Fatal("create transient OpenAI response failed")
	}
	initial, err := client.pollResponseUntilDone(ctx, key, initialID, nil, model, false, &limit, effort, logger)
	if err != nil || strings.TrimSpace(initial.text) == "" || initial.usage == nil || initial.usage.TotalTokens <= 0 {
		t.Fatalf("transient OpenAI response did not complete with measured usage: %v", err)
	}
	continuationID, err := client.startSynthesisContinuation(ctx, key, initialID, model.providerString(), &limit, effort, logger)
	if err != nil {
		t.Fatalf("OpenAI rejected synthesis with a transient previous_response_id: %v", err)
	}
	continuation, err := client.pollResponseUntilDone(ctx, key, continuationID, nil, model, false, &limit, effort, logger)
	if err != nil || strings.TrimSpace(continuation.text) == "" || continuation.usage == nil || continuation.usage.TotalTokens <= 0 {
		t.Fatalf("OpenAI did not synthesize from the transient previous response: %v", err)
	}
	t.Logf("OpenAI transient continuation completed: initial_tokens=%d continuation_tokens=%d", initial.usage.TotalTokens, continuation.usage.TotalTokens)
}
