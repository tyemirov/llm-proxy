package llmproxyclient

import "github.com/tyemirov/llm-proxy/pkg/llmproxycontract"

// Dictator speech values for audio.speech.generate. The explicit control format
// is restricted to dictator/higgs-tts-3 and an extracted tenant voice.
const (
	DictatorTextPlain              = llmproxycontract.DictatorTextPlain
	DictatorTextHiggsControlTokens = llmproxycontract.DictatorTextHiggsControlTokens
	HiggsChunkCharacters           = llmproxycontract.HiggsChunkCharacters
	HiggsDenseChunkCharacters      = llmproxycontract.HiggsDenseChunkCharacters
	HiggsReferenceSeconds          = llmproxycontract.HiggsReferenceSeconds
)

// DictatorSpeechInput identifies a tenant voice and its exact target text.
type DictatorSpeechInput struct {
	VoiceID string `json:"voice_id"`
	Text    string `json:"text"`
}

// DictatorSpeechControls is the controls object of a Dictator speech request.
type DictatorSpeechControls struct {
	Language           string  `json:"language"`
	TextFormat         string  `json:"text_format"`
	SampleRateHz       int     `json:"sample_rate_hz"`
	MaxDurationSeconds float64 `json:"max_duration_seconds,omitempty"`
	IncludeTimeline    bool    `json:"include_timeline,omitempty"`
}
