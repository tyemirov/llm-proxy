package proxy_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/tyemirov/llm-proxy/internal/proxy"
	"github.com/tyemirov/llm-proxy/internal/testfixtures"
	"github.com/tyemirov/llm-proxy/pkg/llmproxyclient"
	"go.uber.org/zap"
)

// grantHiggsEvaluation provisions the test owner before the operator supplies
// the resulting tenant ID at startup. An account connection alone never grants it.
func grantHiggsEvaluation(t *testing.T, config proxy.Configuration, databasePath, owner string) proxy.Configuration {
	t.Helper()
	bootstrap, err := configurationWithCatalogs(t, withManagementProviderKeyVerification(managementConfigurationWithDatabasePath(config, databasePath)))
	if err != nil {
		t.Fatal(err)
	}
	router, err := proxy.BuildRouter(bootstrap, zap.NewNop().Sugar())
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := router.Close(); err != nil {
			t.Error(err)
		}
	}()
	account := requestManagementAccount(t, router, managementSessionCookie(t, owner))
	config.HiggsEvaluationTenantIDs = []string{account.Tenants[0].ID}
	return config
}

func checkHiggsAvailability(t *testing.T, client llmproxyclient.Client, want bool) {
	t.Helper()
	capabilities, err := client.GetMediaCapabilities(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var speech, extract, pocket, transcribe bool
	for _, item := range capabilities.Routes {
		if item.Provider != proxy.ProviderNameDictator {
			continue
		}
		switch item.Capability {
		case "audio.speech.generate":
			switch item.Model {
			case proxy.ModelNameDictatorHiggsTTS3:
				speech = true
			case proxy.ModelNameDictatorPocketTTS:
				pocket = true
			}
		case "audio.voice.extract":
			extract = true
		case "audio.transcribe":
			transcribe = true
		}
	}
	if !transcribe || !pocket || speech != want || extract != want {
		t.Errorf("available speech=%t extraction=%t Pocket=%t transcription=%t, want owner access %t", speech, extract, pocket, transcribe, want)
	}
}

func referenceRequest(assetID string) llmproxyclient.MediaOperationInput {
	return llmproxyclient.MediaOperationInput{
		Provider: proxy.ProviderNameDictator, Model: proxy.ModelNameDictatorWhisperBase, Capability: "audio.voice.extract",
		Input: json.RawMessage(fmt.Sprintf(`{"audio_asset_id":%q,"transcript":"A clear transcript.","display_name":"My voice","language":"en"}`, assetID)), Controls: json.RawMessage("{}"),
	}
}

func TestHiggsEvaluationDefaultDeny(t *testing.T) {
	gateway, client := newPocketGateway(t)
	checkHiggsAvailability(t, client, false)
	asset, err := client.UploadAsset(t.Context(), llmproxyclient.AssetUploadInput{MIMEType: "audio/wav", Data: []byte("private sample")})
	if err != nil {
		t.Fatal(err)
	}
	const voice = "voi_0123456789abcdef0123456789abcdef"
	before := gateway.fixture.submissions.Load()
	for key, input := range map[string]llmproxyclient.MediaOperationInput{
		"extract":    referenceRequest(asset.AssetID),
		"plain":      higgsSpeech(voice, "Hello", "en"),
		"controlled": expressiveSpeech(voice, "<|emotion:awe|>Look.", "en"),
	} {
		if _, err := client.CreateMediaOperation(t.Context(), key, input); httpFailureStatus(err) != http.StatusUnprocessableEntity {
			t.Errorf("unlisted tenant %s refusal: %v", key, err)
		}
	}
	if gateway.fixture.submissions.Load() != before {
		t.Error("unlisted tenant reached provider")
	}
}

func TestHiggsEvaluationRevocationBlocksCachedSpeech(t *testing.T) {
	gateway, client, voice := newControlGateway(t)
	checkHiggsAvailability(t, client, true)
	ctx := t.Context()
	asset, err := client.UploadAsset(ctx, llmproxyclient.AssetUploadInput{MIMEType: "audio/wav", Data: []byte("original sample")})
	if err != nil {
		t.Fatal(err)
	}
	request := expressiveSpeech(voice, "<|emotion:awe|>Hello", "en")
	accepted, err := client.CreateMediaOperation(ctx, "controlled", request)
	if err != nil {
		t.Fatal(err)
	}
	result, err := waitForDictatorAcceptanceOperation(t, client, accepted.OperationID)
	if err != nil || result.State != "succeeded" || len(result.Outputs) != 2 {
		t.Fatalf("authorized control state %v: %v", result, err)
	}
	var stored []llmproxyclient.Asset
	for _, output := range result.Outputs {
		metadata, err := client.GetAsset(ctx, output.AssetID)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := client.DownloadAsset(ctx, metadata); err != nil {
			t.Fatal(err)
		}
		stored = append(stored, metadata)
	}
	owner := managementSessionCookie(t, "pocket-owner")
	path := "/tenants/" + gateway.tenantID
	defaults := map[string]string{"speech_provider": proxy.ProviderNameDictator, "speech_model": proxy.ModelNameDictatorHiggsTTS3, "reasoning_effort": ""}
	catalog := testfixtures.ShippedProviderCatalog(t)
	accountConnectionExchange(t, gateway.router(t, catalog), owner, http.MethodPut, path+"/defaults", defaults, http.StatusOK)
	before := gateway.fixture.submissions.Load()
	gateway.evaluation = nil
	router := gateway.router(t, catalog)
	denied := gateway.client(t, router)
	checkHiggsAvailability(t, denied, false)
	requestBody, err := json.Marshal(defaults)
	if err != nil {
		t.Fatal(err)
	}
	refused := httptest.NewRecorder()
	router.ServeHTTP(refused, authenticatedJSONRequest(http.MethodPut, "/api/management"+path+"/defaults", string(requestBody), owner))
	if refused.Code != http.StatusBadRequest || !strings.Contains(refused.Body.String(), "management_defaults_invalid") {
		t.Fatalf("default update=%d %s", refused.Code, refused.Body)
	}
	profile := accountConnectionExchange(t, router, owner, http.MethodGet, path, nil, http.StatusOK)
	saved := profile["tenant"].(map[string]any)["defaults"].(map[string]any)
	if saved["speech_provider"] != "" || saved["speech_model"] != "" {
		t.Fatal("revoked model remained selectable as a default")
	}
	for _, raw := range profile["providers"].([]any) {
		provider := raw.(map[string]any)
		if provider["id"] == proxy.ProviderNameDictator {
			for _, capability := range provider["capabilities"].([]any) {
				if capability == proxy.ModelOperationVoiceExtraction {
					t.Error("tenant profile still advertises extraction")
				}
			}
			models := provider["speech_models"].([]any)
			if len(models) != 1 || models[0] != proxy.ModelNameDictatorPocketTTS {
				t.Fatalf("model selector=%v", models)
			}
		}
	}
	detail, err := denied.GetMediaVoice(ctx, voice)
	if err != nil || detail.VoiceID != voice || detail.CompatibleModels == nil || len(detail.CompatibleModels) > 0 || detail.Preview != nil {
		t.Fatalf("owned voice metadata after revocation: %+v error=%v", detail, err)
	}
	pocket, voices := narrators(t, denied)
	if len(pocket) != 4 || len(voices) != 5 {
		t.Fatalf("lost voices: %d/%d", len(pocket), len(voices))
	}
	for _, item := range voices {
		if item.Mode == "extracted" && (item.CompatibleModels == nil || len(item.CompatibleModels) != 0 || item.Preview != nil) {
			t.Fatal("voice list exposed playback after revocation")
		}
	}
	for key, input := range map[string]llmproxyclient.MediaOperationInput{
		"controlled": request, "new-controlled": request, "plain": higgsSpeech(voice, "Hello", "en"), "enroll": referenceRequest(asset.AssetID),
	} {
		if _, err := denied.CreateMediaOperation(ctx, key, input); httpFailureStatus(err) != http.StatusUnprocessableEntity {
			t.Errorf("request %s after revocation: %v", key, err)
		}
	}
	if _, err := denied.GetMediaOperation(ctx, accepted.OperationID); httpFailureStatus(err) != http.StatusNotFound {
		t.Errorf("status after revocation: %v", err)
	}
	if _, err := denied.CancelMediaOperation(ctx, accepted.OperationID); httpFailureStatus(err) != http.StatusNotFound {
		t.Errorf("cancellation response after revocation: %v", err)
	}
	for _, output := range stored {
		if _, err := denied.GetAsset(ctx, output.AssetID); httpFailureStatus(err) != http.StatusNotFound {
			t.Errorf("metadata after revocation: %v", err)
		}
		if _, err := denied.DownloadAsset(ctx, output); httpFailureStatus(err) != http.StatusNotFound {
			t.Errorf("download after revocation: %v", err)
		}
		if output.MIMEType == "audio/wav" {
			reuse := llmproxyclient.MediaOperationInput{Provider: proxy.ProviderNameDictator, Model: proxy.ModelNameDictatorWhisperBase, Capability: "audio.transcribe", Input: json.RawMessage(fmt.Sprintf(`{"audio_asset_id":%q}`, output.AssetID)), Controls: json.RawMessage(`{"language":"en"}`)}
			if _, err := denied.CreateMediaOperation(ctx, "reuse", reuse); httpFailureStatus(err) != http.StatusBadRequest {
				t.Errorf("reuse after revocation: %v", err)
			}
		}
	}
	if data, err := denied.DownloadAsset(ctx, asset); err != nil || string(data) != "original sample" {
		t.Errorf("ordinary upload unavailable: %v", err)
	}
	if err := denied.DeleteAsset(ctx, asset.AssetID); err != nil {
		t.Fatal(err)
	}
	if gateway.fixture.submissions.Load() != before {
		t.Fatal("revoked tenant submitted provider work")
	}
	gateway.evaluation = []string{gateway.tenantID}
	restored := gateway.client(t, gateway.router(t, catalog))
	if replay, err := restored.CreateMediaOperation(ctx, "controlled", request); err != nil || replay.OperationID != accepted.OperationID || gateway.fixture.submissions.Load() != before {
		t.Fatalf("grant restoration changed the receipt or resubmitted: %v", err)
	}
}

// Each of these edits keeps the connection that made the recordings.
func TestHiggsEvaluationConnectionEditsKeepOperations(t *testing.T) {
	gateway, _ := newHiggsEvaluationGateway(t)
	router := gateway.router(t, testfixtures.ShippedProviderCatalog(t))
	client := gateway.client(t, router)
	voice := extractHiggsVoice(t, client)
	speech := higgsSpeech(voice.VoiceID, "Hello", "en")
	accepted, err := client.CreateMediaOperation(t.Context(), "speech", speech)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := waitForDictatorAcceptanceOperation(t, client, accepted.OperationID); err != nil {
		t.Fatal(err)
	}
	submissions := gateway.fixture.submissions.Load()
	owner := managementSessionCookie(t, "pocket-owner")
	connectionPath := "/connections/" + gateway.connectionID
	edit := func(name, token string) {
		t.Helper()
		connection := accountConnectionExchange(t, router, owner, http.MethodGet, connectionPath, nil, http.StatusOK)
		fields := map[string]string{"grpc_auth_token": token}
		for _, raw := range connection["fields"].([]any) {
			if field := raw.(map[string]any); field["id"] != "grpc_auth_token" {
				fields[field["id"].(string)] = field["value"].(string)
			}
		}
		accountConnectionExchange(t, router, owner, http.MethodPut, connectionPath, map[string]any{
			"name": name, "provider": proxy.ProviderNameDictator, "version": connection["version"], "fields": fields,
		}, http.StatusOK)
	}
	for _, change := range []struct {
		name  string
		apply func()
	}{
		{"rename", func() { edit("Renamed speech", "") }},
		{"new token", func() { edit("Renamed speech", gateway.fixture.token) }},
		{"second tenant", func() {
			second := createManagementTenant(t, router, owner, "Second")
			accountConnectionExchange(t, router, owner, http.MethodPut, "/tenants/"+second.Tenant.ID+"/connections/"+proxy.ProviderNameDictator, map[string]string{"kind": "account_connection", "resource_id": gateway.connectionID}, http.StatusOK)
		}},
	} {
		change.apply()
		result, err := client.GetMediaOperation(t.Context(), accepted.OperationID)
		if err != nil || result.State != "succeeded" || len(result.Outputs) == 0 {
			t.Fatalf("operation after %s: %+v error=%v", change.name, result, err)
		}
		if _, err := client.GetAsset(t.Context(), result.Outputs[0].AssetID); err != nil {
			t.Fatalf("recording after %s: %v", change.name, err)
		}
		replay, err := client.CreateMediaOperation(t.Context(), "speech", speech)
		if err != nil || replay.OperationID != accepted.OperationID || gateway.fixture.submissions.Load() != submissions {
			t.Fatalf("replay after %s: %+v error=%v", change.name, replay, err)
		}
	}
}

func TestHiggsEvaluationAuthenticatedMediaIsNotCached(t *testing.T) {
	gateway, client := newHiggsEvaluationGateway(t)
	result := runHiggsExtraction(t, client, "extract")
	if len(result.Outputs) == 0 {
		t.Fatal("no extraction output")
	}
	for _, allowed := range []bool{true, false} {
		if !allowed {
			gateway.evaluation = nil
		}
		router := gateway.router(t, testfixtures.ShippedProviderCatalog(t))
		for _, path := range []string{"/model/v1/capabilities", "/model/v1/operations/" + result.OperationID, "/model/v1/assets/" + result.Outputs[0].AssetID, "/model/v1/assets/" + result.Outputs[0].AssetID + "/content"} {
			response := httptest.NewRecorder()
			request := httptest.NewRequest(http.MethodGet, path, nil)
			request.Header.Set("Authorization", "Bearer "+gateway.secret)
			router.ServeHTTP(response, request)
			want := http.StatusOK
			if !allowed && path != "/model/v1/capabilities" {
				want = http.StatusNotFound
			}
			if response.Code != want || response.Header().Get("Cache-Control") != "no-store" {
				t.Errorf("path %s status=%d cache=%q", path, response.Code, response.Header().Get("Cache-Control"))
			}
		}
	}
}

func TestHiggsEvaluationOwnerAnalysis(t *testing.T) {
	gateway, client := newHiggsEvaluationGateway(t)
	voice := extractHiggsVoice(t, client)
	catalog := testfixtures.ShippedProviderCatalog(t)
	router := gateway.router(t, catalog)
	client = gateway.client(t, router)
	submit := func(key string, payload llmproxyclient.MediaOperationInput) llmproxyclient.MediaOperation {
		t.Helper()
		created, err := client.CreateMediaOperation(t.Context(), key, payload)
		if err != nil {
			t.Fatal(err)
		}
		result, err := waitForDictatorAcceptanceOperation(t, client, created.OperationID)
		if err != nil || result.State != "succeeded" {
			t.Fatalf("%s result: %+v err=%v", key, result, err)
		}
		return result
	}
	audio := submit("source", higgsSpeech(voice.VoiceID, "Hello", "en")).Outputs[0]
	if audio.MIMEType != "audio/wav" {
		t.Fatalf("missing audio: %+v", audio)
	}
	var protected []llmproxyclient.MediaOperation
	for _, test := range []struct{ capability, input, controls string }{
		{"audio.transcribe", `{"audio_asset_id":%q}`, `{"language":"en"}`},
		{"audio.align", `{"audio_asset_id":%q,"transcript":"A clear transcript."}`, `{"language":"en","remove_punctuation":true}`},
	} {
		request := llmproxyclient.MediaOperationInput{Provider: proxy.ProviderNameDictator, Model: proxy.ModelNameDictatorWhisperBase, Capability: test.capability, Input: json.RawMessage(fmt.Sprintf(test.input, audio.AssetID)), Controls: json.RawMessage(test.controls)}
		result := submit(test.capability, request)
		protected = append(protected, result)
		for _, output := range result.Outputs {
			if output.MIMEType != "application/json" && output.MIMEType != "application/x-subrip" {
				t.Fatalf("non-text analysis output %+v", output)
			}
			if _, err := client.GetAsset(t.Context(), output.AssetID); err != nil {
				t.Fatalf("owner analysis output unavailable: %v", err)
			}
		}
	}
	before := gateway.fixture.submissions.Load()
	if _, err := client.CreateMediaOperation(t.Context(), "enroll-from-synthesis", referenceRequest(audio.AssetID)); httpFailureStatus(err) != http.StatusBadRequest || gateway.fixture.submissions.Load() != before {
		t.Fatalf("re-enrolled generated voice: %v", err)
	}
	upload, err := client.UploadAsset(t.Context(), llmproxyclient.AssetUploadInput{MIMEType: "audio/wav", Data: []byte("ordinary recording")})
	if err != nil {
		t.Fatal(err)
	}
	ordinary := submit("ordinary", llmproxyclient.MediaOperationInput{
		Provider: proxy.ProviderNameDictator, Model: proxy.ModelNameDictatorWhisperBase, Capability: "audio.transcribe",
		Input: json.RawMessage(fmt.Sprintf(`{"audio_asset_id":%q}`, upload.AssetID)), Controls: json.RawMessage(`{"language":"en"}`),
	})
	// A detached connection must stop being sufficient before any startup scan.
	accountConnectionExchange(t, router, managementSessionCookie(t, "pocket-owner"), http.MethodDelete, "/tenants/"+gateway.tenantID+"/connections/dictator?clear_defaults=true", nil, http.StatusNoContent)
	for _, restart := range []bool{false, true} {
		if restart {
			gateway.evaluation = nil
			client = gateway.client(t, gateway.router(t, catalog))
		}
		for _, result := range protected {
			if _, err := client.GetMediaOperation(t.Context(), result.OperationID); httpFailureStatus(err) != http.StatusNotFound {
				t.Errorf("protected analysis visible after removal, restart=%t: %v", restart, err)
			}
			for _, output := range result.Outputs {
				if _, err := client.GetAsset(t.Context(), output.AssetID); httpFailureStatus(err) != http.StatusNotFound {
					t.Errorf("protected output visible after removal, restart=%t: %v", restart, err)
				}
			}
		}
		if _, err := client.GetMediaOperation(t.Context(), ordinary.OperationID); err != nil {
			t.Errorf("ordinary analysis hidden, restart=%t: %v", restart, err)
		}
		if _, err := client.GetAsset(t.Context(), ordinary.Outputs[0].AssetID); err != nil {
			t.Errorf("ordinary output hidden, restart=%t: %v", restart, err)
		}
	}
}

func TestHiggsEvaluationConfigurationRejectsDuplicateGrants(t *testing.T) {
	setup := proxy.Configuration{HiggsEvaluationTenantIDs: []string{"preserved-tenant", "preserved-tenant"}}
	if _, err := newConfigurationWithCatalogs(t, setup); err == nil || !strings.Contains(err.Error(), "higgs_evaluation_tenant_ids") {
		t.Fatalf("duplicate configured grants: %v", err)
	}
}
