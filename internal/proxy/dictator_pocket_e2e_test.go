package proxy_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	dictator "github.com/tyemirov/llm-proxy/internal/dictatorspeech"
	"github.com/tyemirov/llm-proxy/internal/proxy"
	"github.com/tyemirov/llm-proxy/internal/testfixtures"
	"github.com/tyemirov/llm-proxy/pkg/llmproxyclient"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"gopkg.in/yaml.v3"
)

const pocketModel = "pocket-tts"

// Each text keeps the characters that set the pauses and the stress in Dictator.
var pocketTexts = map[string]string{
	"en": "The blue door was open…\n\nShe waited... Then she went in.",
	"es": "La puerta azul estaba abierta…\n\nElla esperó... Luego entró.",
	"fr": "La porte bleue était ouverte…\n\nElle attendit... Puis elle entra.",
	"ru": "Синяя дверь была откры\u0301та…\n\nОна ждала... Потом вошла. Ещё шаг.",
}

// pocketNarratorFixture applies the Pocket TTS request rules of Dictator F005.
type pocketNarratorFixture struct {
	voices  atomic.Pointer[[]*dictator.SynthesisVoice]
	missing atomic.Value
	jobs    sync.Map
	count   atomic.Int32
}

func (narrator *pocketNarratorFixture) list(languages ...string) {
	voices := listedDictatorVoices(languages...)
	narrator.voices.Store(&voices)
}

func (narrator *pocketNarratorFixture) submit(request *dictator.SynthesizeSpeechRequest) (*dictator.SubmitSynthesizeSpeechJobResponse, error) {
	if request.SynthesisEngine != dictator.SynthesisEngine_SYNTHESIS_ENGINE_POCKET_TTS || request.PresetSpeaker != "narrator" || request.SpeakerArtifactId != "" || request.SpeakerTranscriptText != "" || request.TextFormat != dictator.SynthesisTextFormat_SYNTHESIS_TEXT_FORMAT_PLAIN_TEXT || request.AudioFormat.SampleRateHz != 24000 || request.GetText() != pocketTexts[request.LanguageCode] {
		return nil, status.Error(codes.InvalidArgument, "wrong narrator controls")
	}
	job := fmt.Sprintf("private-narrator-%d", narrator.count.Add(1))
	narrator.jobs.Store(job, request)
	return &dictator.SubmitSynthesizeSpeechJobResponse{JobId: job, State: dictator.SynthesisJobState_SYNTHESIS_JOB_STATE_QUEUED}, nil
}

func (narrator *pocketNarratorFixture) job(job string, state int32) *dictator.GetSynthesizeSpeechJobResponse {
	stored, found := narrator.jobs.Load(job)
	if !found {
		return nil
	}
	request := stored.(*dictator.SynthesizeSpeechRequest)
	response := &dictator.GetSynthesizeSpeechJobResponse{JobId: job, State: dictator.SynthesisJobState(state)}
	if missing, _ := narrator.missing.Load().(string); missing == request.LanguageCode {
		response.State = dictator.SynthesisJobState_SYNTHESIS_JOB_STATE_FAILED
		return response
	}
	response.AudioArtifact = &dictator.ArtifactRef{ArtifactId: job + "-audio"}
	if request.IncludeTimeline {
		response.TimelineArtifactId = "private-timeline"
	}
	return response
}

func (narrator *pocketNarratorFixture) audio(artifact string) string {
	job, isAudio := strings.CutSuffix(artifact, "-audio")
	stored, found := narrator.jobs.Load(job)
	if !isAudio || !found {
		return ""
	}
	return "narration in " + stored.(*dictator.SynthesizeSpeechRequest).LanguageCode
}

type pocketGateway struct {
	fixture  *dictatorGRPCFixture
	secret   string
	database string
	assets   string
}

func newPocketGateway(t *testing.T) (*pocketGateway, llmproxyclient.Client) {
	t.Helper()
	fixture, listener := newDictatorAcceptanceUpstream(t, proxy.ProviderNameDictator)
	gateway := &pocketGateway{fixture: fixture, database: filepath.Join(t.TempDir(), "pocket.sqlite"), assets: t.TempDir()}
	router := gateway.router(t, pocketCatalog(t, proxy.ModelEnabled))
	owner := managementSessionCookie(t, "pocket-owner")
	tenant := requestManagementAccount(t, router, owner).Tenants[0].ID
	connection := accountConnectionExchange(t, router, owner, http.MethodPost, "/connections", map[string]any{
		"name": "Speech", "provider": proxy.ProviderNameDictator,
		"fields": map[string]string{"grpc_address": listener.Addr().String(), "grpc_auth_token": fixture.token, "grpc_tls": "false"},
	}, http.StatusCreated)
	accountConnectionExchange(t, router, owner, http.MethodPut, "/tenants/"+tenant+"/connections/"+proxy.ProviderNameDictator, map[string]string{"kind": "account_connection", "resource_id": connection["id"].(string)}, http.StatusOK)
	gateway.secret = generateManagementTenantSecret(t, router, owner, tenant)
	return gateway, gateway.client(t, router)
}

func (gateway *pocketGateway) router(t *testing.T, catalog *proxy.ProviderCatalog) http.Handler {
	t.Helper()
	return newManagementRouterWithDatabasePath(t, proxy.Configuration{ProviderCatalog: catalog, AssetStorePath: gateway.assets, UpstreamCapacity: testfixtures.UpstreamCapacity(1, 32), DictatorMediaOperationWorkers: 4, MediaOperationClaimSeconds: 7200, MediaOperationClaimRenewalSeconds: 3600}, gateway.database)
}

func (gateway *pocketGateway) client(t *testing.T, router http.Handler) llmproxyclient.Client {
	t.Helper()
	server := httptest.NewServer(router)
	t.Cleanup(server.Close)
	server.Client().Timeout = dictatorAcceptanceTimeout
	config, err := llmproxyclient.NewConfig(llmproxyclient.ConfigInput{BaseURL: server.URL, Secret: gateway.secret})
	if err != nil {
		t.Fatal(err)
	}
	client, err := llmproxyclient.NewClient(config, server.Client())
	if err != nil {
		t.Fatal(err)
	}
	return client
}

// pocketCatalog returns the shipped catalog with the selected activation of Pocket TTS.
func pocketCatalog(t *testing.T, activation proxy.ModelActivation) *proxy.ProviderCatalog {
	t.Helper()
	schema := testfixtures.ShippedProviderCatalog(t).Schema()
	changed := 0
	for _, provider := range schema.Providers {
		for index := range provider.Offerings {
			if provider.Offerings[index].Model == pocketModel {
				provider.Offerings[index].Enabled = activation
				changed++
			}
		}
	}
	if changed != 1 {
		t.Fatalf("Pocket TTS offerings=%d", changed)
	}
	document, err := yaml.Marshal(schema)
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := proxy.ParseProviderCatalog(document)
	if err != nil {
		t.Fatal(err)
	}
	return catalog
}

// narrators reads every voice page with one voice per page.
func narrators(t *testing.T, client llmproxyclient.Client) (map[string]llmproxyclient.MediaVoice, []llmproxyclient.MediaVoice) {
	t.Helper()
	include := true
	query := llmproxyclient.MediaVoiceQuery{Provider: proxy.ProviderNameDictator, PageSize: 1, IncludeTotalCount: &include}
	byLanguage, all := map[string]llmproxyclient.MediaVoice{}, []llmproxyclient.MediaVoice{}
	for {
		page, err := client.GetMediaVoices(t.Context(), query)
		if err != nil || len(page.Voices) != 1 {
			t.Fatalf("voice page=%+v error=%v", page, err)
		}
		voice := page.Voices[0]
		detail, err := client.GetMediaVoice(t.Context(), voice.VoiceID)
		if err != nil || !reflect.DeepEqual(detail, voice) {
			t.Fatalf("detail=%+v list=%+v error=%v", detail, voice, err)
		}
		all = append(all, voice)
		if slices.Equal(voice.CompatibleModels, []string{pocketModel}) {
			byLanguage[*voice.Language] = voice
		}
		if page.NextCursor == nil {
			if page.TotalCount == nil || *page.TotalCount != len(all) {
				t.Fatalf("voices=%d final page=%+v", len(all), page)
			}
			return byLanguage, all
		}
		query = llmproxyclient.MediaVoiceQuery{Provider: proxy.ProviderNameDictator, Cursor: *page.NextCursor}
	}
}

func pocketSpeech(voice, text, language string) llmproxyclient.MediaOperationInput {
	input, _ := json.Marshal(map[string]string{"text": text, "voice_id": voice})
	controls, _ := json.Marshal(map[string]any{"language": language, "text_format": "plain", "sample_rate_hz": 24000})
	return llmproxyclient.MediaOperationInput{Provider: proxy.ProviderNameDictator, Model: pocketModel, Capability: "audio.speech.generate", Input: input, Controls: controls}
}

func TestDictatorPocketNarratorsAreDistinctAndStable(t *testing.T) {
	gateway, client := newPocketGateway(t)
	found, all := narrators(t, client)
	if len(found) != 4 || len(all) != 5 {
		t.Fatalf("narrators=%+v voices=%d", found, len(all))
	}
	identifiers := map[string]bool{}
	for _, language := range []string{"en", "es", "fr", "ru"} {
		voice := found[language]
		identifiers[voice.VoiceID] = true
		if voice.Mode != "preset" || voice.DisplayName != "Narrator" || !voice.Default || !slices.Equal(voice.SampleRates, []int{24000}) || voice.DefaultSampleRate == nil || *voice.DefaultSampleRate != 24000 {
			t.Fatalf("%s narrator=%+v", language, voice)
		}
	}
	if len(identifiers) != 4 {
		t.Fatalf("narrator identifiers=%v", identifiers)
	}
	silero := slices.IndexFunc(all, func(voice llmproxyclient.MediaVoice) bool { return voice.DisplayName == "Baya" })
	if silero < 0 || !slices.Equal(all[silero].CompatibleModels, []string{proxy.ModelNameDictatorSileroRU}) {
		t.Fatalf("Silero voice=%+v", all)
	}

	// A preset that Dictator stops listing cannot be read or used. It keeps its identifier.
	first, err := client.GetMediaVoices(t.Context(), llmproxyclient.MediaVoiceQuery{Provider: proxy.ProviderNameDictator, PageSize: 4})
	if err != nil || first.NextCursor == nil {
		t.Fatalf("first page=%+v error=%v", first, err)
	}
	kept, withdrawn := *first.Voices[1].Language, *first.Voices[2].Language
	gateway.fixture.narrator.list(slices.DeleteFunc([]string{"en", "es", "fr", "ru"}, func(language string) bool { return language == withdrawn })...)
	if page, err := client.GetMediaVoices(t.Context(), llmproxyclient.MediaVoiceQuery{Provider: proxy.ProviderNameDictator, Cursor: *first.NextCursor}); httpFailureStatus(err) != http.StatusBadRequest {
		t.Fatalf("continuation of a changed list=%+v error=%v", page, err)
	}
	if reduced, _ := narrators(t, client); len(reduced) != 3 || reduced[kept].VoiceID != found[kept].VoiceID {
		t.Fatalf("narrators without %s=%+v", withdrawn, reduced)
	}
	if _, err := client.GetMediaVoice(t.Context(), found[withdrawn].VoiceID); httpFailureStatus(err) != http.StatusNotFound {
		t.Fatalf("withdrawn narrator: %v", err)
	}
	if _, err := client.CreateMediaOperation(t.Context(), "withdrawn", pocketSpeech(found[withdrawn].VoiceID, pocketTexts[withdrawn], withdrawn)); httpFailureStatus(err) != http.StatusBadRequest {
		t.Fatalf("speech with a withdrawn narrator: %v", err)
	}
	gateway.fixture.narrator.list("en", "es", "fr", "ru")

	restarted := gateway.client(t, gateway.router(t, pocketCatalog(t, proxy.ModelEnabled)))
	if again, _ := narrators(t, restarted); !reflect.DeepEqual(again, found) {
		t.Fatalf("narrators after a restart=%+v, want %+v", again, found)
	}
	disabled := gateway.client(t, gateway.router(t, pocketCatalog(t, proxy.ModelDisabled)))
	if hidden, remaining := narrators(t, disabled); len(hidden) != 0 || len(remaining) != 1 || remaining[0].VoiceID != all[silero].VoiceID {
		t.Fatalf("voices without the offering=%+v", remaining)
	}
	if _, err := disabled.GetMediaVoice(t.Context(), found["en"].VoiceID); httpFailureStatus(err) != http.StatusNotFound {
		t.Fatalf("narrator without an offering: %v", err)
	}
	if _, err := disabled.CreateMediaOperation(t.Context(), "disabled", pocketSpeech(found["en"].VoiceID, pocketTexts["en"], "en")); httpFailureStatus(err) != http.StatusUnprocessableEntity {
		t.Fatalf("speech without an offering: %v", err)
	}
	if gateway.fixture.submissions.Load() != 0 {
		t.Fatalf("voice reads submitted %d jobs", gateway.fixture.submissions.Load())
	}
}

func TestDictatorPocketSpeechKeepsTextAndLanguage(t *testing.T) {
	gateway, client := newPocketGateway(t)
	capabilities, err := client.GetMediaCapabilities(t.Context())
	if err != nil || !slices.ContainsFunc(capabilities.Routes, func(route llmproxyclient.MediaCapabilityRoute) bool {
		return route.Provider == proxy.ProviderNameDictator && route.Model == pocketModel && route.Capability == "audio.speech.generate"
	}) {
		t.Fatalf("Pocket TTS capability missing: %v", err)
	}
	found, _ := narrators(t, client)
	gateway.fixture.narrator.missing.Store("fr")
	gateway.fixture.pending.Store(true)
	accepted := map[string]llmproxyclient.MediaOperation{}
	for language, text := range pocketTexts {
		request := pocketSpeech(found[language].VoiceID, text, language)
		if accepted[language], err = client.CreateMediaOperation(t.Context(), "narration-"+language, request); err != nil {
			t.Fatalf("%s: %v", language, err)
		}
		replayed, err := client.CreateMediaOperation(t.Context(), "narration-"+language, request)
		if err != nil || replayed.OperationID != accepted[language].OperationID {
			t.Fatalf("%s replay=%+v error=%v", language, replayed, err)
		}
		if _, err := client.CreateMediaOperation(t.Context(), "narration-"+language, pocketSpeech(found[language].VoiceID, text+"!", language)); httpFailureStatus(err) != http.StatusConflict {
			t.Fatalf("%s changed replay: %v", language, err)
		}
	}
	// One slow language does not delay the other languages.
	running := map[string]bool{}
	for overlap := time.After(dictatorAcceptanceTimeout); len(running) < len(pocketTexts); {
		select {
		case job := <-gateway.fixture.observed:
			running[job] = true
		case <-overlap:
			t.Fatalf("jobs at the same time=%v", running)
		}
	}
	gateway.fixture.pending.Store(false)
	for language := range pocketTexts {
		completed, err := waitForDictatorAcceptanceOperation(t, client, accepted[language].OperationID)
		if err != nil {
			t.Fatal(err)
		}
		if language == "fr" {
			if completed.State != "failed" || len(completed.Outputs) != 0 {
				t.Fatalf("speech without a language model=%+v", completed)
			}
			continue
		}
		if completed.State != "succeeded" || len(completed.Outputs) != 1 {
			t.Fatalf("%s speech=%+v", language, completed)
		}
		asset, err := client.GetAsset(t.Context(), completed.Outputs[0].AssetID)
		if err != nil {
			t.Fatal(err)
		}
		audio, err := client.DownloadAsset(t.Context(), asset)
		if err != nil || asset.MIMEType != "audio/wav" || string(audio) != "narration in "+language {
			t.Fatalf("%s audio=%q type=%s error=%v", language, audio, asset.MIMEType, err)
		}
	}
	if submitted := gateway.fixture.submissions.Load(); submitted != 4 {
		t.Fatalf("submitted jobs=%d", submitted)
	}

	limited := pocketSpeech(found["en"].VoiceID, pocketTexts["en"], "en")
	limited.Controls = json.RawMessage(`{"language":"en","text_format":"plain","sample_rate_hz":24000,"max_duration_seconds":30,"include_timeline":true}`)
	operation, err := client.CreateMediaOperation(t.Context(), "narration-timeline", limited)
	if err != nil {
		t.Fatal(err)
	}
	timed, err := waitForDictatorAcceptanceOperation(t, client, operation.OperationID)
	if err != nil || timed.State != "succeeded" || len(timed.Outputs) != 2 {
		t.Fatalf("speech with a timeline=%+v error=%v", timed, err)
	}
	for index, expected := range []string{"narration in en", `{"textSegments":[{"content":"Hello","start":0,"end":1}]}`} {
		asset, err := client.GetAsset(t.Context(), timed.Outputs[index].AssetID)
		if err != nil {
			t.Fatal(err)
		}
		if content, err := client.DownloadAsset(t.Context(), asset); err != nil || string(content) != expected {
			t.Fatalf("output %d=%s error=%v", index, content, err)
		}
	}
	native, _ := gateway.fixture.narrator.jobs.Load(fmt.Sprintf("private-narrator-%d", gateway.fixture.narrator.count.Load()))
	if request := native.(*dictator.SynthesizeSpeechRequest); request.MaxDurationSeconds != 30 || !request.IncludeTimeline {
		t.Fatalf("native request=%v", request)
	}

	gateway.fixture.pending.Store(true)
	cancelled, err := client.CreateMediaOperation(t.Context(), "narration-cancel", pocketSpeech(found["ru"].VoiceID, pocketTexts["ru"], "ru"))
	if err != nil {
		t.Fatal(err)
	}
	<-gateway.fixture.observed
	if stopped, err := client.CancelMediaOperation(t.Context(), cancelled.OperationID); err != nil || stopped.State != "cancelled" || stopped.CancellationState != "confirmed" {
		t.Fatalf("cancelled speech=%+v error=%v", stopped, err)
	}
}

func TestDictatorPocketRejectsUnsupportedSpeechBeforeDispatch(t *testing.T) {
	gateway, client := newPocketGateway(t)
	found, all := narrators(t, client)
	silero := all[slices.IndexFunc(all, func(voice llmproxyclient.MediaVoice) bool { return voice.DisplayName == "Baya" })].VoiceID
	english := found["en"].VoiceID
	for name, change := range map[string]func(*llmproxyclient.MediaOperationInput){
		"language of another narrator": func(request *llmproxyclient.MediaOperationInput) {
			*request = pocketSpeech(english, pocketTexts["fr"], "fr")
		},
		"unsupported language": func(request *llmproxyclient.MediaOperationInput) { *request = pocketSpeech(english, "Hallo", "de") },
		"regional language":    func(request *llmproxyclient.MediaOperationInput) { *request = pocketSpeech(english, "Hello", "en-US") },
		"voice of another model": func(request *llmproxyclient.MediaOperationInput) {
			*request = pocketSpeech(silero, "Привет", "ru")
		},
		"native voice identifier": func(request *llmproxyclient.MediaOperationInput) {
			*request = pocketSpeech("narrator", "Hello", "en")
		},
		"model of another voice": func(request *llmproxyclient.MediaOperationInput) { request.Model = proxy.ModelNameDictatorSileroRU },
		"SSML format": func(request *llmproxyclient.MediaOperationInput) {
			request.Controls = json.RawMessage(`{"language":"en","text_format":"ssml","sample_rate_hz":24000}`)
		},
		"48000 Hz": func(request *llmproxyclient.MediaOperationInput) {
			request.Controls = json.RawMessage(`{"language":"en","text_format":"plain","sample_rate_hz":48000}`)
		},
		"SSML text": func(request *llmproxyclient.MediaOperationInput) {
			*request = pocketSpeech(english, "<?xml version=\"1.0\"?>\n<SPEAK>Hello</SPEAK>", "en")
		},
		"SSML after a no-break space": func(request *llmproxyclient.MediaOperationInput) {
			*request = pocketSpeech(english, "\ufeff\u00a0<speak>Hello</speak>", "en")
		},
		"SSML after a line separator": func(request *llmproxyclient.MediaOperationInput) {
			*request = pocketSpeech(english, "<?xml version=\"1.0\"?>\u2028<speak>Hello</speak>", "en")
		},
		"text without speech": func(request *llmproxyclient.MediaOperationInput) { *request = pocketSpeech(english, "… — !", "en") },
		"reference transcript": func(request *llmproxyclient.MediaOperationInput) {
			request.Input = json.RawMessage(`{"text":"Hello","voice_id":"` + english + `","transcript":"Hello"}`)
		},
	} {
		t.Run(name, func(t *testing.T) {
			request := pocketSpeech(english, pocketTexts["en"], "en")
			change(&request)
			if _, err := client.CreateMediaOperation(t.Context(), strings.ReplaceAll(name, " ", "-"), request); err == nil || !strings.HasSuffix(err.Error(), "status=400 code=media_operation_invalid") {
				t.Fatalf("admission error=%v", err)
			}
		})
	}
	if gateway.fixture.submissions.Load() != 0 {
		t.Fatalf("submitted jobs=%d", gateway.fixture.submissions.Load())
	}
	// The same request without a change is valid.
	if _, err := client.CreateMediaOperation(t.Context(), "accepted-request", pocketSpeech(english, pocketTexts["en"], "en")); err != nil {
		t.Fatal(err)
	}
}
