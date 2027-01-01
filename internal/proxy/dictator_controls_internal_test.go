package proxy

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	dictator "github.com/tyemirov/llm-proxy/internal/dictatorspeech"
)

type dictatorGrammarCase struct {
	Name, Text, Format, Engine, Field, Code string
}

// Exercise the pinned Dictator P003 examples at the final native request
// boundary. This path must also validate values loaded from retained records.
func TestDictatorHiggsControlGrammarAtDispatch(t *testing.T) {
	data, err := os.ReadFile("testdata/higgs-controls-v1.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixtures struct {
		Format, Model, Revision string
		WireValue               int32 `json:"wire_value"`
		Valid, Invalid          []dictatorGrammarCase
	}
	if err := json.Unmarshal(data, &fixtures); err != nil {
		t.Fatal(err)
	}
	if fixtures.Model != "bosonai/higgs-tts-3-4b" || fixtures.Revision != "239f63fb7b02b1aa085f98d9efae5e35cc5523e8" || fixtures.Format != "higgs_control_tokens" || fixtures.WireValue != 3 || len(fixtures.Valid) < 52 || len(fixtures.Invalid) < 84 {
		t.Fatal("unexpected grammar fixture")
	}
	test := func(t *testing.T, tc dictatorGrammarCase) {
		t.Helper()
		protocol := dictatorGRPCProtocol{provider: ProviderNameDictator, model: ModelNameDictatorHiggsTTS3, upstreamModel: ModelNameDictatorHiggsTTS3, binding: "controlled"}
		reference := dictatorVoiceReference{Engine: dictator.SynthesisEngine_SYNTHESIS_ENGINE_HIGGS_TTS3, Binding: protocol.binding, Artifact: "private", Transcript: "A clear transcript."}
		mode := MediaVoiceModeExtracted
		input := dictatorCanonicalInput{Text: tc.Text}
		controls := dictatorCanonicalControls{Language: "en", SampleRateHz: 24000, TextFormat: fixtures.Format}
		switch tc.Format {
		case "plain_text", "auto":
			controls.TextFormat = "plain"
		case "ssml":
			controls.TextFormat = "ssml"
		}
		switch tc.Engine {
		case "pocket_tts":
			protocol.model, protocol.upstreamModel = ModelNameDictatorPocketTTS, ModelNameDictatorPocketTTS
			reference = dictatorVoiceReference{Engine: dictator.SynthesisEngine_SYNTHESIS_ENGINE_POCKET_TTS, Binding: protocol.binding, Preset: "narrator", Language: "en"}
			mode = MediaVoiceModePreset
		case "silero_ru":
			// Silero is absent from this gateway, even as a plain text model.
			protocol.model, protocol.upstreamModel = "silero-ru", "silero-ru"
		}
		if tc.Field == "speaker_transcript_text" {
			reference.Transcript = tc.Text
			input.Text = "Good."
		}
		body, err := json.Marshal(reference)
		if err != nil {
			t.Fatal(err)
		}
		request, err := protocol.synthesisRequest(input, controls, &mediaVoiceRecord{Mode: mode, ProviderVoiceReference: string(body)})
		if tc.Code != "" {
			if err == nil || err.Error() != tc.Code {
				t.Fatalf("got error %v, want %s", err, tc.Code)
			}
			return
		}
		if err != nil {
			t.Fatal(err)
		}
		if int32(request.TextFormat) != fixtures.WireValue || request.GetText() != tc.Text || request.SpeakerTranscriptText != reference.Transcript {
			t.Fatalf("native request %v", request)
		}
	}
	for _, tc := range fixtures.Valid {
		t.Run("valid/"+tc.Name, func(t *testing.T) { test(t, tc) })
	}
	for _, tc := range fixtures.Invalid {
		t.Run("invalid/"+tc.Name, func(t *testing.T) { test(t, tc) })
	}
}

func TestDictatorHiggsControlAdmission(t *testing.T) {
	for _, scenario := range []struct {
		name, model, format, text string
		accepted                  bool
	}{
		{"expressive", ModelNameDictatorHiggsTTS3, "higgs_control_tokens", "  <|emotion:relief|>“Thank you.”  ", true},
		{"neutral", ModelNameDictatorHiggsTTS3, "higgs_control_tokens", "No change.", true},
		{"unknown", ModelNameDictatorHiggsTTS3, "higgs_control_tokens", "<|emotion:joy|>Now.", false},
		{"mid-sentence", ModelNameDictatorHiggsTTS3, "higgs_control_tokens", "One <|emotion:awe|>star.", false},
		{"Pocket", ModelNameDictatorPocketTTS, "higgs_control_tokens", "<|emotion:awe|>One.", false},
		{"plain", ModelNameDictatorHiggsTTS3, "plain", "One <|prosody:pause|> two.", false},
		{"plain Pocket", ModelNameDictatorPocketTTS, "plain", "One <|prosody:pause|> two.", false},
		{"long word", ModelNameDictatorHiggsTTS3, "higgs_control_tokens", strings.Repeat("a", 500), true},
		{"long pause unit", ModelNameDictatorHiggsTTS3, "higgs_control_tokens", strings.Repeat("a", 199) + " <|prosody:pause|> " + strings.Repeat("z", 201), false},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			input, _ := json.Marshal(dictatorCanonicalInput{Text: scenario.text, VoiceID: "voi_0123456789abcdef0123456789abcdef"})
			controls, _ := json.Marshal(dictatorCanonicalControls{Language: "en", SampleRateHz: 24000, TextFormat: scenario.format})
			admitted, formats, err := validateDictatorOperation(scenario.model, "audio.speech.generate", input, controls)
			if (err == nil) != scenario.accepted {
				t.Fatalf("accepted=%v, err=%v", scenario.accepted, err)
			}
			if scenario.accepted && (admitted.Text != scenario.text || formats.TextFormat != scenario.format) {
				t.Fatal("changed recording intent")
			}
		})
	}
}

func TestDictatorHiggsControlCatalog(t *testing.T) {
	exact := func() ProviderOffering {
		normal, dense, reference := 400, 130, 30
		return ProviderOffering{
			Provider: ProviderNameDictator, Model: ModelNameDictatorHiggsTTS3, ProviderModel: ModelNameDictatorHiggsTTS3, Operations: []string{ModelOperationSpeechGeneration},
			Controls: []CatalogControl{{ID: "text_format", Kind: CatalogControlEnum, Values: []string{"plain", "higgs_control_tokens"}}},
			Limits:   []CatalogLimit{{ID: "control_span_characters", Unit: "characters", Value: &normal}, {ID: "control_span_characters_ja_ko_zh", Unit: "characters", Value: &dense}, {ID: "reference_seconds", Unit: "seconds", Value: &reference}},
		}
	}
	if err := validateDictatorOffering(exact(), "speech"); err != nil {
		t.Fatal(err)
	}
	withNumber := exact()
	minimum, maximum := 0.7, 1.2
	withNumber.Controls = append([]CatalogControl{{ID: "pacing", Kind: CatalogControlNumber, Minimum: &minimum, Maximum: &maximum}}, withNumber.Controls...)
	if err := validateDictatorOffering(withNumber, "speech"); err != nil {
		t.Fatalf("unrelated numeric capability changed format validation: %v", err)
	}
	for name, edit := range map[string]func(*ProviderOffering){
		"duplicate format": func(o *ProviderOffering) { o.Controls = append(o.Controls, o.Controls[0]) },
		"renamed format": func(o *ProviderOffering) {
			o.Controls = append(o.Controls, CatalogControl{ID: "another", Kind: CatalogControlEnum, Values: []string{"higgs_control_tokens"}})
		},
		"recognition": func(o *ProviderOffering) {
			o.Operations = []string{ModelOperationAudioTranscription}
			o.ProviderModel = ModelNameDictatorWhisperBase
		},
		"provider":          func(o *ProviderOffering) { o.Provider = "other" },
		"model":             func(o *ProviderOffering) { o.Model = "other" },
		"upstream":          func(o *ProviderOffering) { o.ProviderModel = ModelNameDictatorPocketTTS },
		"undeclared":        func(o *ProviderOffering) { o.Controls = nil },
		"unsupported":       func(o *ProviderOffering) { o.Controls[0].Values = []string{"plain", "emoji"} },
		"missing bound":     func(o *ProviderOffering) { o.Limits = o.Limits[0:2] },
		"wrong bound":       func(o *ProviderOffering) { *o.Limits[1].Value = 400 },
		"wrong unit":        func(o *ProviderOffering) { o.Limits[1].Unit = "bytes" },
		"account dependent": func(o *ProviderOffering) { o.Limits[1].Value = nil; o.Limits[1].AccountDependent = true },
	} {
		t.Run(name, func(t *testing.T) {
			offering := exact()
			edit(&offering)
			if err := validateDictatorOffering(offering, "speech"); err == nil {
				t.Fatal("accepted mismatched control grammar or limits")
			}
		})
	}
}

func TestDictatorHiggsControlChunkBoundaries(t *testing.T) {
	for _, tc := range []struct{ name, language, text, want string }{
		{"dense at limit", "zh", "<|sfx:humming|>" + strings.Repeat("嗯", 130), ""},
		{"dense above limit", "ja", "<|sfx:humming|>" + strings.Repeat("あ", 131), "dictator.synthesis.higgs_tts3.control_span_too_long"},
		{"nondense at limit", "en", "<|emotion:awe|><|sfx:humming|>" + strings.Repeat("é", 400), ""},
		{"punctuation held", "en", "<|sfx:cough|>Ahem — " + strings.Repeat("x", 395), "dictator.synthesis.higgs_tts3.control_span_too_long"},
		{"balanced long unmarked phrase", "en", "]\u00a0" + strings.Repeat("a", 400), ""},
		{"punctuation chunk", "ko", strings.Repeat("—", 135) + " a", "dictator.grpc.voice.missing_text"},
		{"syntax first", "en", "…. <|emotion:suspense|>Go.", "dictator.synthesis.higgs_tts3.control_unknown"},
		{"unit separator does not end sentence", "en", "!\x1fGo", ""},
		{"unit separator is no delivery boundary", "en", "Go.\x1f<|emotion:awe|>Go", "dictator.synthesis.higgs_tts3.control_placement"},
		{"only a separator", "en", "\x1f", "dictator.grpc.voice.missing_text"},
		{"separator", "en", "\x1f<|sfx:cough|>Ahem!", ""},
		{"same sentence only", "bg", "Добре.<|prosody:pause|> Виж.", "dictator.synthesis.higgs_tts3.control_placement"},
		{"sound follows pause", "en", "Wait, <|prosody:pause|><|sfx:cough|>Ahem, go.", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := validateHiggsControls(tc.language, tc.text)
			if (err != nil && err.Error() != tc.want) || (err == nil && tc.want != "") {
				t.Fatalf("error=%v, expected %q", err, tc.want)
			}
		})
	}
}

func TestDictatorHiggsControlRejectsUnboundRoutesAndSavedMarkup(t *testing.T) {
	input := json.RawMessage(`{"voice_id":"voi_0123456789abcdef0123456789abcdef","text":"<|emotion:awe|>Look."}`)
	controls := json.RawMessage(`{"language":"en","text_format":"higgs_control_tokens","sample_rate_hz":24000}`)
	adapter := dictatorMediaOperationAdapter{provider: "other", model: ModelNameDictatorHiggsTTS3, upstreamModel: ModelNameDictatorHiggsTTS3}
	if _, err := adapter.Validate(t.Context(), MediaOperationAdapterRequest{Provider: adapter.provider, Model: adapter.model, Capability: "audio.speech.generate", Input: input, Controls: controls}); err != higgsFormatUnsupported {
		t.Fatalf("alias submission: %v", err)
	}
	protocol := dictatorGRPCProtocol{provider: ProviderNameDictator, model: ModelNameDictatorHiggsTTS3, upstreamModel: ModelNameDictatorHiggsTTS3, binding: "sample"}
	saved := dictatorProtocolRequest{Capability: "audio.voice.extract", Input: json.RawMessage(`{"transcript":"<|emotion:awe|>private"}`), Controls: json.RawMessage("{}"), Assets: []dictatorProtocolAsset{{AssetID: "must not upload"}}}
	if _, err := protocol.Submit(t.Context(), saved); err != higgsTokenUnsupported {
		t.Errorf("saved extraction: %v", err)
	}
	text := dictatorCanonicalInput{Text: "<|emotion:awe|>Look."}
	format := dictatorCanonicalControls{Language: "en", TextFormat: "higgs_control_tokens", SampleRateHz: 24000}
	for _, tc := range []struct {
		name, mode, body string
		want             error
	}{
		{"preset", MediaVoiceModePreset, `{"binding":"sample","engine":3,"artifact":"x","transcript":"Private"}`, errMediaOperationInvalid},
		{"blank", MediaVoiceModeExtracted, `{"binding":"sample","engine":3,"artifact":"x","transcript":"  "}`, higgsReference},
		{"hidden", MediaVoiceModeExtracted, `{"binding":"sample","engine":3,"artifact":"x","transcript":"＜｜style:whispering｜＞Private"}`, higgsTokenUnsupported},
		{"markup", MediaVoiceModeExtracted, `{"binding":"sample","engine":3,"artifact":"x","transcript":"A <phoneme>sound</phoneme>."}`, higgsSSML},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := protocol.synthesisRequest(text, format, &mediaVoiceRecord{Mode: tc.mode, ProviderVoiceReference: tc.body}); err != tc.want {
				t.Errorf("retained voice %v expected %v", err, tc.want)
			}
		})
	}
	if _, err := publicDictatorTimeline(MediaOperationOutput{MIMEType: "application/json", Data: []byte(`{"textSegments":[{"start":0,"end":1,"content":"<|emotion:awe|>Private"}]}`)}); err == nil {
		t.Fatal("published control markup in a timeline")
	}
}

func TestDictatorHiggsControlRecoveryReceipt(t *testing.T) {
	const model = ModelNameDictatorHiggsTTS3
	gateway := accountDictatorAdapter{provider: ProviderNameDictator, model: model, upstreamModel: model}
	binding := dictatorExecutionBinding(model)
	native := dictatorProviderHandle{Version: dictatorProviderHandleVersion, Binding: "voice-account", JobID: "synthesis-job"}
	receipt := encodedDictatorProviderHandle(native)
	if !gateway.canRecoverAfterShutdown(binding, receipt) {
		t.Fatal("valid native receipt was lost")
	}
	for _, bad := range []string{"", "malformed", `{"version":1,"job_id":"synthesis-job"}`} {
		if gateway.canRecoverAfterShutdown(binding, bad) {
			t.Errorf("accepted invalid receipt %q", bad)
		}
	}
	wrong := dictatorExecutionBinding(ModelNameDictatorPocketTTS)
	if gateway.canRecoverAfterShutdown(wrong, receipt) {
		t.Error("accepted a receipt from another model")
	}
	result := gateway.Recover(t.Context(), MediaOperationExecutionRequest{ExecutionBinding: wrong, ProviderHandle: receipt})
	if result.State != MediaOperationStateUncertain || result.ProviderHandle != receipt || result.ErrorCode != errMediaOperationUnavailable.Error() {
		t.Errorf("changed route on recovery: %+v", result)
	}
	native.Extraction = &dictatorExtractionContext{}
	if gateway.canRecoverAfterShutdown(binding, encodedDictatorProviderHandle(native)) {
		t.Error("accepted an extraction receipt")
	}
	native.Extraction = nil
	native.SourceArtifactIDs = []string{"upload"}
	if gateway.canRecoverAfterShutdown(binding, encodedDictatorProviderHandle(native)) {
		t.Error("accepted a source upload")
	}
	gateway.model = "another-route"
	if gateway.canRecoverAfterShutdown(binding, receipt) {
		t.Error("accepted a remapped selector")
	}
}

func TestDictatorHiggsControlJobError(t *testing.T) {
	handle := dictatorProviderHandle{Version: dictatorProviderHandleVersion, Binding: "tenant", JobID: "synthesis-job"}
	for code, want := range map[string]string{
		"dictator.synthesis.higgs_tts3.control_conflict": "dictator.synthesis.higgs_tts3.control_conflict",
		"private provider details":                       "provider_error",
	} {
		result, terminal := dictatorExecutionResult(dictatorProtocolObservation{Handle: handle, State: dictatorProtocolStateFailed, SpeechError: code})
		if !terminal || result.State != MediaOperationStateFailed || result.ErrorCode != want {
			t.Errorf("terminal=%v result=%+v want %q", terminal, result, want)
		}
	}
}

func TestDictatorHiggsControlFrenchSentenceBoundary(t *testing.T) {
	for _, space := range []string{" ", "\u00a0", "\u202f", "\t", " \u00a0\u202f"} {
		first := "« Léo ?" + space + "»"
		for _, join := range []string{" ", ""} {
			text := first + join + "<|prosody:expressive_high|>« Léo ? »"
			if end := higgsSentenceEnd(text); end != len(first) {
				t.Errorf("first sentence %q, want %q", text[:end], first)
			}
			if err := validateHiggsControls("fr", text); err != nil {
				t.Errorf("rejected %q: %v", text, err)
			}
		}
	}
	for _, text := range []string{
		"« Léo » <|prosody:expressive_high|>« Léo ? »",
		"« Léo ? » <|prosody:pause|> Ensuite.",
		"« Léo ? » Puis <|prosody:expressive_high|>une autre question.",
	} {
		if err := validateHiggsControls("fr", text); err != higgsPlacement {
			t.Errorf("misplaced control in %q gave %v", text, err)
		}
	}
}
