package llmproxyclient_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/tyemirov/llm-proxy/pkg/llmproxyclient"
	"github.com/tyemirov/llm-proxy/pkg/llmproxycontract"
)

// Use the exact voice ID returned by the tenant's voice extraction operation.
// Submit the request with client.CreateMediaOperation(ctx, savedKey, request).
func ExampleDictatorSpeechControls() {
	input, err := json.Marshal(llmproxyclient.DictatorSpeechInput{
		VoiceID: "voi_0123456789abcdef0123456789abcdef",
		Text:    "<|emotion:affection|>Come here. <|style:whispering|>“Wait <|prosody:pause|> for me.”",
	})
	if err != nil {
		return
	}
	controls, err := json.Marshal(llmproxyclient.DictatorSpeechControls{
		Language: "en", TextFormat: llmproxyclient.DictatorTextHiggsControlTokens,
		SampleRateHz: 24000, IncludeTimeline: true,
	})
	if err != nil {
		return
	}
	request := llmproxyclient.MediaOperationInput{
		Capability: llmproxycontract.MediaCapabilityAudioSpeechGenerate,
		Provider:   "dictator", Model: "higgs-tts-3", Input: input, Controls: controls,
	}
	fmt.Printf("%s/%s %s\n", request.Provider, request.Model, request.Controls)
	// Output:
	// dictator/higgs-tts-3 {"language":"en","text_format":"higgs_control_tokens","sample_rate_hz":24000,"include_timeline":true}
}

func TestDictatorSpeechCodeSanitization(t *testing.T) {
	const known = "dictator.synthesis.higgs_tts3.control_conflict"
	for _, tc := range []struct{ name, code, provider, want string }{
		{"validation", "media_operation_invalid", known, known},
		{"other error", "provider_error", known, ""},
		{"unknown", "media_operation_invalid", "dictator.synthesis.higgs_tts3.private", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusBadRequest)
				fmt.Fprintf(w, `{"error":{"code":%q,"provider_code":%q,"message":"private reference"}}`, tc.code, tc.provider)
			}))
			defer server.Close()
			config, err := llmproxyclient.NewConfig(llmproxyclient.ConfigInput{BaseURL: server.URL, Secret: "test-tenant"})
			if err != nil {
				t.Fatal(err)
			}
			client, err := llmproxyclient.NewClient(config, server.Client())
			if err != nil {
				t.Fatal(err)
			}
			_, err = client.CreateMediaOperation(t.Context(), "controlled", llmproxyclient.MediaOperationInput{Capability: "audio.speech.generate", Provider: "dictator", Model: "higgs-tts-3", Input: json.RawMessage("{}"), Controls: json.RawMessage("{}")})
			var failure *llmproxyclient.HTTPFailure
			if !errors.As(err, &failure) || failure.ProviderErrorCode() != tc.want || failure.ProxyErrorCode() != tc.code || strings.Contains(err.Error(), "private") {
				t.Fatalf("sanitized media refusal: %v", err)
			}
		})
	}
}
