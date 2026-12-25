package proxy_test

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/tyemirov/llm-proxy/internal/proxy"
	"github.com/tyemirov/llm-proxy/internal/testfixtures"
	"github.com/tyemirov/llm-proxy/pkg/llmproxyclient"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

const retiredQwen3Model = "qwen3-tts"

func higgsSpeech(voice, text, language string) llmproxyclient.MediaOperationInput {
	request := pocketSpeech(voice, text, language)
	request.Model = proxy.ModelNameDictatorHiggsTTS3
	return request
}

func runHiggsExtraction(t *testing.T, client llmproxyclient.Client, key string) llmproxyclient.MediaOperation {
	t.Helper()
	asset, err := client.UploadAsset(t.Context(), llmproxyclient.AssetUploadInput{MIMEType: "audio/wav", Data: []byte("fixture audio")})
	if err != nil {
		t.Fatal(err)
	}
	accepted, err := client.CreateMediaOperation(t.Context(), key, llmproxyclient.MediaOperationInput{
		Provider: proxy.ProviderNameDictator, Model: proxy.ModelNameDictatorWhisperBase, Capability: "audio.voice.extract",
		Input: json.RawMessage(`{"audio_asset_id":"` + asset.AssetID + `","transcript":"A clear transcript.","display_name":"My voice","language":"en"}`), Controls: json.RawMessage(`{}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	completed, err := waitForDictatorAcceptanceOperation(t, client, accepted.OperationID)
	if err != nil {
		t.Fatal(err)
	}
	return completed
}

func extractHiggsVoice(t *testing.T, client llmproxyclient.Client) llmproxyclient.MediaVoice {
	t.Helper()
	if completed := runHiggsExtraction(t, client, "extract-voice"); completed.State != "succeeded" {
		t.Fatalf("extraction=%+v", completed)
	}
	_, all := narrators(t, client)
	index := slices.IndexFunc(all, func(voice llmproxyclient.MediaVoice) bool { return voice.Mode == "extracted" })
	if index < 0 || !slices.Equal(all[index].CompatibleModels, []string{proxy.ModelNameDictatorHiggsTTS3}) {
		t.Fatalf("extracted voice=%+v", all)
	}
	return all[index]
}

func speakHiggs(t *testing.T, client llmproxyclient.Client, key, voice string) {
	t.Helper()
	accepted, err := client.CreateMediaOperation(t.Context(), key, higgsSpeech(voice, "Hello", "en"))
	if err != nil {
		t.Fatal(err)
	}
	if completed, err := waitForDictatorAcceptanceOperation(t, client, accepted.OperationID); err != nil || completed.State != "succeeded" {
		t.Fatalf("speech=%+v error=%v", completed, err)
	}
}

// The gateway before Higgs TTS 3 stored engine 1 in each extracted voice and
// could save qwen3-tts as the speech default.
func TestDictatorHiggsReplacesStoredQwen3Selections(t *testing.T) {
	gateway, client := newPocketGateway(t)
	voice := extractHiggsVoice(t, client)
	asset, err := client.UploadAsset(t.Context(), llmproxyclient.AssetUploadInput{MIMEType: "audio/wav", Data: []byte("fixture audio")})
	if err != nil {
		t.Fatal(err)
	}
	accepted, err := client.CreateMediaOperation(t.Context(), "earlier-work", llmproxyclient.MediaOperationInput{Provider: proxy.ProviderNameDictator, Model: proxy.ModelNameDictatorWhisperBase, Capability: "audio.transcribe", Input: json.RawMessage(`{"audio_asset_id":"` + asset.AssetID + `"}`), Controls: json.RawMessage(`{"language":"en"}`)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := waitForDictatorAcceptanceOperation(t, client, accepted.OperationID); err != nil {
		t.Fatal(err)
	}
	database, err := gorm.Open(sqlite.Open(gateway.database), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	connection, err := database.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = connection.Close() })
	read := func(table, column, where string, value any) string {
		t.Helper()
		var result string
		if err := database.Table(table).Select(column).Where(where, value).Take(&result).Error; err != nil {
			t.Fatal(err)
		}
		return result
	}
	write := func(table, column, where string, match, value any) {
		t.Helper()
		if result := database.Table(table).Where(where, match).Update(column, value); result.Error != nil || result.RowsAffected != 1 {
			t.Fatalf("%s.%s rows=%d error=%v", table, column, result.RowsAffected, result.Error)
		}
	}
	current := read("media_voice_records", "provider_voice_reference", "voice_id = ?", voice.VoiceID)
	previous := strings.Replace(current, `"engine":3`, `"engine":1`, 1)
	if previous == current || !strings.Contains(current, `"artifact":"private-extracted-sample","transcript":"A clear transcript."`) {
		t.Fatalf("reference=%s", current)
	}
	tenant := read("media_voice_records", "tenant_id", "voice_id = ?", voice.VoiceID)
	write("media_voice_records", "provider_voice_reference", "voice_id = ?", voice.VoiceID, previous)
	write("managed_tenant_records", "default_speech_provider", "tenant_id = ?", tenant, proxy.ProviderNameDictator)
	write("managed_tenant_records", "default_speech_model", "tenant_id = ?", tenant, retiredQwen3Model)
	if err := database.Table("managed_model_replacement_records").Where("source_model = ?", retiredQwen3Model).Delete(&struct{}{}).Error; err != nil {
		t.Fatal(err)
	}

	// An accepted operation of the retired model stops the start and the migration.
	setOperation := func(model, operation, state string) {
		t.Helper()
		result := database.Table("media_operation_records").Where("operation_id = ?", accepted.OperationID).Updates(map[string]any{"model": model, "catalog_operation": operation, "public_state": state})
		if result.Error != nil || result.RowsAffected != 1 {
			t.Fatalf("operation rows=%d error=%v", result.RowsAffected, result.Error)
		}
	}
	setOperation(retiredQwen3Model, proxy.ModelOperationSpeechGeneration, "running")
	configuration := managementConfigurationWithDatabasePath(proxy.Configuration{ProviderCatalog: testfixtures.ShippedProviderCatalog(t), AssetStorePath: gateway.assets}, gateway.database)
	if _, err := buildRouterWithCatalogs(t, configuration, zap.NewNop().Sugar()); err == nil || !strings.Contains(err.Error(), "pending_media_operation") {
		t.Fatalf("start with accepted Qwen3 work: %v", err)
	}
	if unchanged := read("media_voice_records", "provider_voice_reference", "voice_id = ?", voice.VoiceID); unchanged != previous {
		t.Fatalf("a failed start changed the voice: %s", unchanged)
	}
	setOperation(retiredQwen3Model, proxy.ModelOperationSpeechGeneration, "succeeded")

	for _, start := range []string{"first", "second"} {
		restarted := gateway.client(t, gateway.router(t, testfixtures.ShippedProviderCatalog(t)))
		if migrated := read("media_voice_records", "provider_voice_reference", "voice_id = ?", voice.VoiceID); migrated != current {
			t.Fatalf("%s start reference=%s, want %s", start, migrated, current)
		}
		if model := read("managed_tenant_records", "default_speech_model", "tenant_id = ?", tenant); model != proxy.ModelNameDictatorHiggsTTS3 {
			t.Fatalf("%s start default=%s", start, model)
		}
		detail, err := restarted.GetMediaVoice(t.Context(), voice.VoiceID)
		if err != nil || !slices.Equal(detail.CompatibleModels, []string{proxy.ModelNameDictatorHiggsTTS3}) {
			t.Fatalf("%s start voice=%+v error=%v", start, detail, err)
		}
		speakHiggs(t, restarted, "speech-after-"+start, voice.VoiceID)
		submitted := gateway.fixture.submissions.Load()
		retired := higgsSpeech(voice.VoiceID, "Hello", "en")
		retired.Model = retiredQwen3Model
		if _, err := restarted.CreateMediaOperation(t.Context(), "retired-"+start, retired); httpFailureStatus(err) != http.StatusUnprocessableEntity || gateway.fixture.submissions.Load() != submitted {
			t.Fatalf("%s start accepted the retired model: %v", start, err)
		}
	}
}

// Dictator completes the last word, so a sample can exceed the Higgs limit.
func TestDictatorHiggsExtractionRejectsLongSample(t *testing.T) {
	gateway, client := newPocketGateway(t)
	gateway.fixture.sampleSeconds.Store(31)
	if completed := runHiggsExtraction(t, client, "long-sample"); completed.State != "failed" || completed.Error == nil || completed.Error.Code != "provider_error" || len(completed.Outputs) != 0 {
		t.Fatalf("extraction=%+v", completed)
	}
	if _, all := narrators(t, client); slices.ContainsFunc(all, func(voice llmproxyclient.MediaVoice) bool { return voice.Mode == "extracted" }) {
		t.Fatalf("a long sample became a voice: %+v", all)
	}
	gateway.fixture.sampleSeconds.Store(30)
	extractHiggsVoice(t, client)
}

func TestDictatorHiggsRejectsUnsupportedSpeechBeforeDispatch(t *testing.T) {
	gateway, client := newPocketGateway(t)
	voice := extractHiggsVoice(t, client).VoiceID
	_, all := narrators(t, client)
	silero := all[slices.IndexFunc(all, func(voice llmproxyclient.MediaVoice) bool { return voice.DisplayName == "Baya" })].VoiceID
	submitted := gateway.fixture.submissions.Load()
	for name, request := range map[string]llmproxyclient.MediaOperationInput{
		"unsupported language": higgsSpeech(voice, "Hello", "tlh"),
		"SSML text":            higgsSpeech(voice, "<speak>Hello</speak>", "en"),
		"control token":        higgsSpeech(voice, "<|emotion:anger|>Hello", "en"),
		"text without speech":  higgsSpeech(voice, "… — !", "en"),
		"preset voice":         higgsSpeech(silero, "Привет", "ru"),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := client.CreateMediaOperation(t.Context(), strings.ReplaceAll(name, " ", "-"), request); err == nil || !strings.HasSuffix(err.Error(), "status=400 code=media_operation_invalid") {
				t.Fatalf("admission error=%v", err)
			}
		})
	}
	if gateway.fixture.submissions.Load() != submitted {
		t.Fatalf("submitted jobs=%d want=%d", gateway.fixture.submissions.Load(), submitted)
	}
	speakHiggs(t, client, "accepted-request", voice)
}
