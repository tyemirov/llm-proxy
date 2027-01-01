package llmproxycontract_test

import (
	"github.com/tyemirov/llm-proxy/pkg/llmproxycontract"
	"testing"
)

func TestDictatorSpeechCodeVocabulary(t *testing.T) {
	for _, code := range []string{
		"dictator.synthesis.higgs_tts3.control_malformed", "dictator.synthesis.higgs_tts3.control_unknown",
		"dictator.synthesis.higgs_tts3.control_conflict", "dictator.synthesis.higgs_tts3.control_placement",
		"dictator.synthesis.higgs_tts3.control_span_too_long", "dictator.synthesis.higgs_tts3.control_token_unsupported",
		"dictator.synthesis.higgs_tts3.control_format_unsupported", "dictator.synthesis.higgs_tts3.ssml_unsupported",
		"dictator.synthesis.higgs_tts3.language_unsupported", "dictator.synthesis.higgs_tts3.reference_text_required",
		"dictator.grpc.voice.missing_text",
	} {
		if got := llmproxycontract.DictatorSpeechCode(code); got != code {
			t.Errorf("%q became %q", code, got)
		}
	}
	if got := llmproxycontract.DictatorSpeechCode("dictator.synthesis.higgs_tts3.private"); got != "" {
		t.Errorf("exposed %q", got)
	}
}
