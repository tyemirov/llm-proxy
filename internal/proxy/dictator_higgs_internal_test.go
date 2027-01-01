package proxy

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	dictator "github.com/tyemirov/llm-proxy/internal/dictatorspeech"
	"github.com/tyemirov/llm-proxy/pkg/llmproxycontract"
	"gorm.io/gorm"
)

func TestDictatorHiggsSpeechRules(t *testing.T) {
	type request struct {
		input    dictatorCanonicalInput
		controls dictatorCanonicalControls
		voice    dictatorVoiceReference
	}
	for _, scenario := range []struct {
		name   string
		change func(*request)
		valid  bool
	}{
		{"English", func(*request) {}, true},
		{"regional language", func(request *request) { request.controls.Language = "pt-BR" }, true},
		{"regional language with an underscore", func(request *request) { request.controls.Language = "ZH_cn" }, true},
		{"language of another voice recording", func(request *request) { request.controls.Language = "ru" }, true},
		{"48000 Hz", func(request *request) { request.controls.SampleRateHz = 48000 }, true},
		{"unsupported language", func(request *request) { request.controls.Language = "tlh" }, false},
		{"SSML format", func(request *request) { request.controls.TextFormat = "ssml" }, false},
		{"SSML text", func(request *request) { request.input.Text = "<speak>Hello</speak>" }, false},
		{"no letters or digits", func(request *request) { request.input.Text = "…!" }, false},
		{"less-than sign and bar apart", func(request *request) { request.input.Text = "1 < 2 | 3" }, true},
		{"control token", func(request *request) { request.input.Text = "Hello <|laugh|>" }, false},
		{"full-width control token", func(request *request) { request.input.Text = "Hello \uff1c\uff5claugh\uff5c\uff1e" }, false},
		{"control token with a hidden character", func(request *request) { request.input.Text = "Hello <\x01|laugh|>" }, false},
		{"control token with a delete character", func(request *request) { request.input.Text = "Hello <\x7f|laugh|>" }, false},
		{"line break in a control token", func(request *request) { request.input.Text = "Hello <\n|laugh" }, true},
		{"no reference recording", func(request *request) { request.voice.Artifact = "" }, false},
		{"no transcript", func(request *request) { request.voice.Transcript = "" }, false},
		{"control token in the transcript", func(request *request) { request.voice.Transcript = "<|laugh|>" }, false},
		{"preset", func(request *request) { request.voice.Preset = "baya" }, false},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			candidate := request{dictatorCanonicalInput{Text: "Hello"}, dictatorCanonicalControls{Language: "en", TextFormat: "plain", SampleRateHz: 24000}, dictatorVoiceReference{Artifact: "sample", Transcript: "Sample words."}}
			scenario.change(&candidate)
			protocol := dictatorGRPCProtocol{provider: ProviderNameDictator, model: ModelNameDictatorHiggsTTS3, upstreamModel: ModelNameDictatorHiggsTTS3, binding: "controlled"}
			candidate.voice.Engine = dictator.SynthesisEngine_SYNTHESIS_ENGINE_HIGGS_TTS3
			candidate.voice.Binding = protocol.binding
			reference, err := json.Marshal(candidate.voice)
			if err != nil {
				t.Fatal(err)
			}
			_, err = protocol.synthesisRequest(candidate.input, candidate.controls, &mediaVoiceRecord{Mode: MediaVoiceModeExtracted, ProviderVoiceReference: string(reference)})
			if valid := err == nil; valid != scenario.valid {
				t.Fatalf("valid=%t want=%t", valid, scenario.valid)
			}
		})
	}
}

func TestDictatorQwen3RetirementMatchesOneReplacement(t *testing.T) {
	retired := managedModelReplacementRecord{Provider: ProviderNameDictator, Operation: ModelOperationSpeechGeneration, SourceModel: retiredDictatorQwen3Model}
	otherProvider, otherOperation, otherModel := retired, retired, retired
	otherProvider.Provider, otherOperation.Operation, otherModel.SourceModel = ProviderNameOpenAI, ModelOperationDictation, ModelNameDictatorPocketTTS
	if !retiresDictatorQwen3(retired) || retiresDictatorQwen3(otherProvider) || retiresDictatorQwen3(otherOperation) || retiresDictatorQwen3(otherModel) {
		t.Fatal("the voice migration follows the wrong replacement")
	}
}

func TestDictatorExtractionLimitsHiggsReference(t *testing.T) {
	for _, scenario := range []struct {
		duration, transcript string
		valid                bool
	}{
		{"0.5", "Sample words.", true}, {"28", "Sample words.", true}, {"28.1", "Sample words.", false}, {"20", "<|laugh|> Sample words.", false},
	} {
		input := `{"audio_asset_id":"ast_0123456789abcdef0123456789abcdef","transcript":"` + scenario.transcript + `","display_name":"Narrator","language":"en"}`
		_, _, err := validateDictatorOperation(ModelNameDictatorWhisperBase, llmproxycontract.MediaCapabilityAudioVoiceExtract, json.RawMessage(input), json.RawMessage(`{"duration_seconds":`+scenario.duration+`}`))
		if (err == nil) != scenario.valid {
			t.Fatalf("duration=%s transcript=%q error=%v", scenario.duration, scenario.transcript, err)
		}
	}
}

func TestDictatorHiggsMigrationFailureKeepsStoredVoices(t *testing.T) {
	const qwen3 = `{"binding":"connection:digest","engine":1,"artifact":"sample","transcript":"Words \u0026 more"}`
	registry := newProviderRegistry(Configuration{ProviderCatalog: internalShippedProviderCatalog(t)})
	for _, scenario := range []struct{ name, second, failure string }{
		{"success", strings.Replace(qwen3, "sample", "other", 1), ""},
		{"malformed reference", `{`, "decode extracted Dictator voice"},
		{"unknown engine", `{"binding":"b","engine":9}`, "unexpected_voice_engine"},
		{"read failure", strings.Replace(qwen3, "sample", "other", 1), "read extracted Dictator voices"},
		{"write failure", strings.Replace(qwen3, "sample", "other", 1), "replace engine of extracted Dictator voice"},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			db, tenants, _, _ := textRetirementDatabase(t, ProviderNameOpenAI, []textRetirementMapping{{"gpt-6.2-astra", "gpt-6.2-astra", "high"}}, managedCatalogRefreshVersion, false)
			if err := db.AutoMigrate(&mediaVoiceRecord{}); err != nil {
				t.Fatal(err)
			}
			stored := []mediaVoiceRecord{
				{VoiceID: "voi_first", Provider: ProviderNameDictator, Mode: MediaVoiceModeExtracted, ProviderVoiceReference: qwen3},
				{VoiceID: "voi_second", Provider: ProviderNameDictator, Mode: MediaVoiceModeExtracted, ProviderVoiceReference: scenario.second},
				{VoiceID: "voi_preset", Provider: ProviderNameDictator, Mode: MediaVoiceModePreset, ProviderVoiceReference: `{"binding":"b","engine":2,"preset":"baya"}`},
				{VoiceID: "voi_foreign", Provider: "elevenlabs", Mode: MediaVoiceModeExtracted, ProviderVoiceReference: `{"voice_id":"native"}`},
			}
			for index := range stored {
				voice := &stored[index]
				voice.TenantID, voice.Model, voice.Language, voice.DisplayName, voice.SampleRates = tenants[0].TenantID, ModelNameDictatorWhisperBase, "en", voice.VoiceID, []byte("[24000]")
				if err := db.Create(voice).Error; err != nil {
					t.Fatal(err)
				}
			}
			inject := func(tx *gorm.DB) {
				if tx.Statement.Table == "media_voice_records" {
					tx.AddError(errInternalTestDatabase)
				}
			}
			var err error
			switch scenario.name {
			case "read failure":
				err = db.Callback().Query().Before("gorm:query").Register("reject_voice_read", inject)
			case "write failure":
				err = db.Callback().Update().Before("gorm:update").Register("reject_voice_write", inject)
			}
			if err != nil {
				t.Fatal(err)
			}
			err = initializeManagedTenantSchema(db, internalManagedProviderKeyCipher(), registry)
			if scenario.failure == "" && err != nil || scenario.failure != "" && (!errors.Is(err, errManagedTenantSchemaMigration) || !strings.Contains(err.Error(), scenario.failure)) {
				t.Fatalf("migration error=%v", err)
			}
			_ = db.Callback().Query().Remove("reject_voice_read")
			for _, voice := range stored {
				want := voice.ProviderVoiceReference
				if scenario.failure == "" && strings.Contains(want, `"engine":1,`) {
					want = strings.Replace(want, `"engine":1,`, fmt.Sprintf(`"engine":%d,`, dictator.SynthesisEngine_SYNTHESIS_ENGINE_HIGGS_TTS3), 1)
				}
				var after mediaVoiceRecord
				if err := db.Where(&mediaVoiceRecord{VoiceID: voice.VoiceID}).First(&after).Error; err != nil {
					t.Fatal(err)
				}
				if after.ProviderVoiceReference != want || after.TenantID != voice.TenantID || !after.UpdatedAt.Equal(voice.UpdatedAt) {
					t.Fatalf("voice=%+v want reference=%s", after, want)
				}
			}
			if db.Migrator().HasTable(&managedModelReplacementRecord{}) != (scenario.failure == "") {
				t.Fatal("a failed migration recorded its receipt")
			}
		})
	}
}

// The license of Higgs TTS 3 does not permit service operation for other
// persons. Prepaid access uses only the offerings of the hosted scope.
func TestPackagedHostedScopesExcludeHiggs(t *testing.T) {
	if slices.ContainsFunc(readPackagedHostedConfiguration(t).Hosted.Offerings, func(offering packagedHostedOffering) bool {
		return offering.Model == ModelNameDictatorHiggsTTS3
	}) {
		t.Fatalf("remove %s from hosted.offerings: its license permits only the use of the owner", ModelNameDictatorHiggsTTS3)
	}
}
