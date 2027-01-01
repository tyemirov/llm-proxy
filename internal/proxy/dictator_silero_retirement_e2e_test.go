package proxy_test

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/tyemirov/llm-proxy/internal/proxy"
	"github.com/tyemirov/llm-proxy/internal/testfixtures"
	"github.com/tyemirov/llm-proxy/pkg/llmproxyclient"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

const (
	retiredSileroModel = "silero-ru"
	retainedSileroID   = "voi_0123456789abcdef0123456789abcdef"
)

func openGatewayDatabase(t *testing.T, path string) *gorm.DB {
	t.Helper()
	database, err := gorm.Open(sqlite.Open(path), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	connection, err := database.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = connection.Close() })
	return database
}

type storedMediaVoice struct {
	VoiceID, TenantID, Provider, ProviderVoiceReference, Authority string
	Model, Mode, Language, DisplayName                             string
	Metadata, PreviewURLs, SampleRates                             []byte
	Default                                                        bool
	DefaultSampleRate                                              int
	CreatedAt, UpdatedAt                                           time.Time
}

// retainSileroVoice stores a Silero preset as the gateway before I392 did.
func retainSileroVoice(t *testing.T, database *gorm.DB, narrator string) {
	t.Helper()
	var voice storedMediaVoice
	if err := database.Table("media_voice_records").Where("voice_id = ?", narrator).Take(&voice).Error; err != nil {
		t.Fatal(err)
	}
	var reference struct {
		Binding string `json:"binding"`
	}
	if err := json.Unmarshal([]byte(voice.ProviderVoiceReference), &reference); err != nil {
		t.Fatal(err)
	}
	document, err := json.Marshal(map[string]any{"binding": reference.Binding, "engine": 2, "preset": "baya"})
	if err != nil {
		t.Fatal(err)
	}
	voice.VoiceID, voice.ProviderVoiceReference, voice.DisplayName = retainedSileroID, string(document), "Baya"
	if err := database.Table("media_voice_records").Create(&voice).Error; err != nil {
		t.Fatal(err)
	}
}

// The gateway before I392 could save silero-ru as the speech default.
func TestDictatorSileroRetirementReplacesSavedDefault(t *testing.T) {
	gateway, client := newPocketGateway(t)
	found, _ := narrators(t, client)
	database := openGatewayDatabase(t, gateway.database)
	accepted, err := client.CreateMediaOperation(t.Context(), "earlier-speech", pocketSpeech(found["ru"].VoiceID, pocketTexts["ru"], "ru"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := waitForDictatorAcceptanceOperation(t, client, accepted.OperationID); err != nil {
		t.Fatal(err)
	}
	change := func(table, where string, match any, values map[string]any) {
		t.Helper()
		if result := database.Table(table).Where(where, match).Updates(values); result.Error != nil || result.RowsAffected != 1 {
			t.Fatalf("%s rows=%d error=%v", table, result.RowsAffected, result.Error)
		}
	}
	savedDefault := func() string {
		t.Helper()
		var model string
		if err := database.Table("managed_tenant_records").Select("default_speech_model").Where("default_speech_provider = ?", proxy.ProviderNameDictator).Take(&model).Error; err != nil {
			t.Fatal(err)
		}
		return model
	}
	var tenant string
	if err := database.Table("media_voice_records").Select("tenant_id").Where("voice_id = ?", found["ru"].VoiceID).Take(&tenant).Error; err != nil {
		t.Fatal(err)
	}
	change("managed_tenant_records", "tenant_id = ?", tenant, map[string]any{"default_speech_provider": proxy.ProviderNameDictator, "default_speech_model": retiredSileroModel})
	receipts := database.Table("managed_model_replacement_records").Where("source_model = ?", retiredSileroModel).Delete(&struct{}{})
	if receipts.Error != nil || receipts.RowsAffected != 1 {
		t.Fatalf("replacement receipts=%d error=%v", receipts.RowsAffected, receipts.Error)
	}

	// An accepted operation of the retired model stops the start and the replacement.
	for _, state := range []string{"queued", "running"} {
		change("media_operation_records", "operation_id = ?", accepted.OperationID, map[string]any{"model": retiredSileroModel, "public_state": state})
		configuration := managementConfigurationWithDatabasePath(proxy.Configuration{ProviderCatalog: testfixtures.ShippedProviderCatalog(t), AssetStorePath: gateway.assets}, gateway.database)
		if _, err := buildRouterWithCatalogs(t, configuration, zap.NewNop().Sugar()); err == nil || !strings.Contains(err.Error(), "pending_media_operation") {
			t.Fatalf("start with %s Silero work: %v", state, err)
		}
		if model := savedDefault(); model != retiredSileroModel {
			t.Fatalf("a failed start changed the default to %s", model)
		}
	}
	change("media_operation_records", "operation_id = ?", accepted.OperationID, map[string]any{"public_state": "succeeded"})

	for _, start := range []string{"first", "second"} {
		restarted := gateway.client(t, gateway.router(t, testfixtures.ShippedProviderCatalog(t)))
		if model := savedDefault(); model != pocketModel {
			t.Fatalf("%s start default=%s", start, model)
		}
		if finished, err := restarted.GetMediaOperation(t.Context(), accepted.OperationID); err != nil || finished.Model != retiredSileroModel || finished.State != "succeeded" {
			t.Fatalf("%s start operation=%+v error=%v", start, finished, err)
		}
	}
}

// Dictator returns its Silero voices until Dictator I013.
func TestDictatorSileroRetirementRejectsSpeechBeforeDispatch(t *testing.T) {
	gateway, client := newHiggsEvaluationGateway(t)
	found, _ := narrators(t, client)
	retainSileroVoice(t, openGatewayDatabase(t, gateway.database), found["ru"].VoiceID)
	rejectRetired := func(stage string) {
		t.Helper()
		if voice, err := client.GetMediaVoice(t.Context(), retainedSileroID); httpFailureStatus(err) != http.StatusNotFound {
			t.Fatalf("%s: retained Silero voice=%+v error=%v", stage, voice, err)
		}
		retiredModel := pocketSpeech(retainedSileroID, "Привет", "ru")
		retiredModel.Model = retiredSileroModel
		markup := pocketSpeech(found["ru"].VoiceID, pocketTexts["ru"], "ru")
		markup.Controls = json.RawMessage(`{"language":"ru","text_format":"ssml","sample_rate_hz":24000}`)
		for name, scenario := range map[string]struct {
			request llmproxyclient.MediaOperationInput
			status  int
		}{
			"retired model":            {retiredModel, http.StatusUnprocessableEntity},
			"SSML format":              {markup, http.StatusBadRequest},
			"Pocket TTS voice":         {pocketSpeech(retainedSileroID, "Привет", "ru"), http.StatusBadRequest},
			"Higgs TTS 3 with a voice": {higgsSpeech(retainedSileroID, "Привет", "ru"), http.StatusBadRequest},
		} {
			if _, err := client.CreateMediaOperation(t.Context(), strings.ReplaceAll(stage+"-"+name, " ", "-"), scenario.request); httpFailureStatus(err) != scenario.status {
				t.Fatalf("%s: %s error=%v", stage, name, err)
			}
		}
	}
	rejectRetired("before discovery")
	_, all := narrators(t, client)
	if len(all) != 4 || slices.ContainsFunc(all, func(voice llmproxyclient.MediaVoice) bool {
		return voice.VoiceID == retainedSileroID || voice.DisplayName == "Baya"
	}) {
		t.Fatalf("voices=%+v", all)
	}
	rejectRetired("after discovery")
	if submitted := gateway.fixture.submissions.Load(); submitted != 0 {
		t.Fatalf("submitted jobs=%d", submitted)
	}
	capabilities, err := client.GetMediaCapabilities(t.Context())
	if err != nil || slices.ContainsFunc(capabilities.Routes, func(route llmproxyclient.MediaCapabilityRoute) bool { return route.Model == retiredSileroModel }) {
		t.Fatalf("routes=%+v error=%v", capabilities.Routes, err)
	}
}
