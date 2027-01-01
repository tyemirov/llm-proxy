package proxy_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	dictator "github.com/tyemirov/llm-proxy/internal/dictatorspeech"
	"github.com/tyemirov/llm-proxy/internal/openapitest"
	"github.com/tyemirov/llm-proxy/internal/proxy"
	"github.com/tyemirov/llm-proxy/internal/testfixtures"
	"github.com/tyemirov/llm-proxy/pkg/llmproxyclient"
	"github.com/tyemirov/llm-proxy/pkg/llmproxycontract"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

func expressiveSpeech(voice, text, language string) llmproxyclient.MediaOperationInput {
	request := llmproxyclient.MediaOperationInput{Provider: proxy.ProviderNameDictator, Model: proxy.ModelNameDictatorHiggsTTS3, Capability: llmproxycontract.MediaCapabilityAudioSpeechGenerate}
	request.Input, _ = json.Marshal(llmproxyclient.DictatorSpeechInput{VoiceID: voice, Text: text})
	request.Controls, _ = json.Marshal(llmproxyclient.DictatorSpeechControls{Language: language, TextFormat: llmproxyclient.DictatorTextHiggsControlTokens, SampleRateHz: 24000, IncludeTimeline: true})
	return request
}

func newControlGateway(t *testing.T) (*pocketGateway, llmproxyclient.Client, string) {
	t.Helper()
	gateway, client := newHiggsEvaluationGateway(t)
	voice := extractHiggsVoice(t, client)
	handle := func(_ context.Context, request *dictator.SynthesizeSpeechRequest) (*dictator.SubmitSynthesizeSpeechJobResponse, error) {
		if request.SpeakerArtifactId != "private-extracted-sample" || request.SpeakerTranscriptText != "A clear transcript." || request.PresetSpeaker != "" || int32(request.TextFormat) != 3 || request.AudioFormat.SampleRateHz != 24000 || !request.IncludeTimeline {
			return nil, status.Error(codes.InvalidArgument, "unexpected native controls or reference")
		}
		gateway.fixture.referenceSpeech.Store(request)
		return &dictator.SubmitSynthesizeSpeechJobResponse{JobId: "private-synthesis", State: dictator.SynthesisJobState_SYNTHESIS_JOB_STATE_QUEUED}, nil
	}
	gateway.fixture.controlSpeech.Store(&handle)
	return gateway, client, voice.VoiceID
}

func TestDictatorHiggsControlRecovery(t *testing.T) {
	gateway, _, voice := newControlGateway(t)
	ctx := t.Context()
	const key = "story-delivery-a"
	const text = "<|emotion:awe|>“A star!” <|style:whispering|>“Wait <|prosody:pause|> for me.”"
	request := expressiveSpeech(voice, text, "en")
	setup := gateway.router(t, testfixtures.ShippedProviderCatalog(t))
	owner := managementSessionCookie(t, "pocket-owner")
	second := createManagementTenant(t, setup, owner, "New reader").Tenant.ID
	accountConnectionExchange(t, setup, owner, http.MethodPut, "/tenants/"+second+"/connections/dictator", map[string]string{"kind": "account_connection", "resource_id": gateway.connectionID}, http.StatusOK)
	secondGateway := &pocketGateway{secret: generateManagementTenantSecret(t, setup, owner, second)}
	unlisted := secondGateway.client(t, setup)
	checkHiggsAvailability(t, unlisted, false)
	if _, err := unlisted.CreateMediaOperation(ctx, key, request); httpFailureStatus(err) != http.StatusUnprocessableEntity {
		t.Fatalf("shared connection granted access to unlisted tenant: %v", err)
	}
	gateway.evaluation = append(gateway.evaluation, second)
	gateway.fixture.pending.Store(true)
	defer gateway.fixture.pending.Store(false)
	before := gateway.fixture.submissions.Load()
	var accepted llmproxyclient.MediaOperation
	if !t.Run("before_shutdown", func(t *testing.T) {
		client := gateway.client(t, gateway.router(t, testfixtures.ShippedProviderCatalog(t)))
		var err error
		accepted, err = client.CreateMediaOperation(t.Context(), key, request)
		if err != nil {
			t.Fatal(err)
		}
		select {
		case id := <-gateway.fixture.observed:
			if id != "private-synthesis" {
				t.Fatalf("job %s", id)
			}
		case <-time.After(dictatorAcceptanceTimeout):
			t.Fatal("controlled job was never observed")
		}
		// The client disconnects with a persisted receipt. Subtest cleanup then
		// closes the HTTP server and stops its gateway workers during the job.
		interrupted, cancel := context.WithCancel(t.Context())
		cancel()
		if _, err := client.WaitMediaOperation(interrupted, accepted.OperationID, time.Millisecond); err == nil {
			t.Fatal("cancelled client wait succeeded")
		}
	}) {
		return
	}
	router := gateway.router(t, testfixtures.ShippedProviderCatalog(t))
	resumed := gateway.client(t, router)
	detail, err := resumed.GetMediaVoice(ctx, voice)
	if err != nil || detail.VoiceID != voice || detail.Provider != request.Provider || detail.Mode != "extracted" ||
		!slices.Equal(detail.CompatibleModels, []string{request.Model}) || !slices.Equal(detail.SampleRates, []int{24000}) {
		t.Fatalf("reference lookup after restart: %+v, err=%v", detail, err)
	}
	replay, err := resumed.CreateMediaOperation(ctx, key, request)
	if err != nil || replay.OperationID != accepted.OperationID {
		t.Fatalf("replay=%+v err=%v", replay, err)
	}
	plain, pocket := request, request
	plain.Controls = bytes.Replace(request.Controls, []byte("higgs_control_tokens"), []byte("plain"), 1)
	pocket.Model = proxy.ModelNameDictatorPocketTTS
	for name, changed := range map[string]llmproxyclient.MediaOperationInput{
		"emotion":  expressiveSpeech(voice, strings.Replace(text, "emotion:awe", "emotion:relief", 1), "en"),
		"text":     expressiveSpeech(voice, text+" Again.", "en"),
		"language": expressiveSpeech(voice, text, "ru"),
		"voice":    expressiveSpeech("voi_00000000000000000000000000000000", text, "en"),
		"format":   plain,
		"model":    pocket,
	} {
		if _, err := resumed.CreateMediaOperation(ctx, key, changed); httpFailureStatus(err) != http.StatusConflict {
			t.Errorf("changed %s accepted: %v", name, err)
		}
	}
	other := secondGateway.client(t, router)
	checkHiggsAvailability(t, other, true)
	if _, err := other.GetMediaVoice(ctx, voice); httpFailureStatus(err) != http.StatusNotFound {
		t.Fatalf("cross-tenant reference: %v", err)
	}
	if _, err := other.CreateMediaOperation(ctx, key, request); httpFailureStatus(err) != http.StatusBadRequest {
		t.Fatalf("cross-tenant request: %v", err)
	}
	if _, err := other.GetMediaOperation(ctx, accepted.OperationID); httpFailureStatus(err) != http.StatusNotFound {
		t.Fatalf("cross-tenant result: %v", err)
	}
	gateway.fixture.pending.Store(false)
	result, err := waitForDictatorAcceptanceOperation(t, resumed, accepted.OperationID)
	if err != nil || result.State != "succeeded" || gateway.fixture.submissions.Load() != before+1 {
		t.Fatalf("result=%+v submissions=%d err=%v", result, gateway.fixture.submissions.Load()-before, err)
	}
	if native := gateway.fixture.referenceSpeech.Load(); native.GetText() != text || native.GetLanguageCode() != "en" {
		t.Fatal("native intent changed")
	}
}

func TestDictatorHiggsControlExamplesThroughClient(t *testing.T) {
	gateway, client, voice := newControlGateway(t)
	data, err := os.ReadFile("testdata/higgs-controls-v1.json")
	if err != nil {
		t.Fatal(err)
	}
	var corpus struct {
		Valid []struct {
			Name, Text string
			Timeline   []string
		}
	}
	if err := json.Unmarshal(data, &corpus); err != nil {
		t.Fatal(err)
	}
	for index, example := range corpus.Valid {
		t.Run(example.Name, func(t *testing.T) {
			var segments []map[string]any
			for ordinal, content := range example.Timeline {
				segments = append(segments, map[string]any{"content": content, "start": ordinal, "end": ordinal + 1})
			}
			timeline, _ := json.Marshal(map[string]any{"textSegments": segments, "voices": []string{"private-reference"}})
			gateway.fixture.timelineOverride.Store(string(timeline))
			language := []string{"en", "bg", "ru", "es", "fr"}[index%5]
			accepted, err := client.CreateMediaOperation(t.Context(), fmt.Sprintf("control-%d", index), expressiveSpeech(voice, example.Text, language))
			if err != nil {
				t.Fatal(err)
			}
			completed, err := waitForDictatorAcceptanceOperation(t, client, accepted.OperationID)
			if err != nil || completed.State != "succeeded" || len(completed.Outputs) != 2 {
				t.Fatalf("speech=%+v err=%v", completed, err)
			}
			if native := gateway.fixture.referenceSpeech.Load(); native.GetText() != example.Text || native.GetLanguageCode() != language {
				t.Fatalf("native target %q", native.GetText())
			}
			asset, err := client.GetAsset(t.Context(), completed.Outputs[1].AssetID)
			if err != nil {
				t.Fatal(err)
			}
			body, err := client.DownloadAsset(t.Context(), asset)
			if err != nil {
				t.Fatal(err)
			}
			var spoken struct{ TextSegments []struct{ Content string } }
			if err := json.Unmarshal(body, &spoken); err != nil {
				t.Fatal(err)
			}
			var words []string
			for _, segment := range spoken.TextSegments {
				words = append(words, segment.Content)
			}
			if !slices.Equal(words, example.Timeline) || bytes.Contains(body, []byte("private-")) {
				t.Fatalf("timeline %s", body)
			}
		})
	}
}

func TestOpenAPIContractHiggsControlFormat(t *testing.T) {
	contract, err := openapitest.Load(filepath.Join("..", "..", openapitest.CanonicalDocumentPath))
	if err != nil {
		t.Fatal(err)
	}
	for _, model := range []string{proxy.ModelNameDictatorHiggsTTS3, proxy.ModelNameDictatorPocketTTS, "another-engine"} {
		input := expressiveSpeech("voi_0123456789abcdef0123456789abcdef", "<|emotion:relief|>Here.", "en")
		input.Model = model
		body, _ := json.Marshal(input)
		request := httptest.NewRequest(http.MethodPost, llmproxycontract.MediaOperationsPath, bytes.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Idempotency-Key", "higgs-control-contract")
		err := contract.ValidateRequest(llmproxycontract.MediaOperationsPath, request.Method, request, body)
		if (err == nil) != (model == proxy.ModelNameDictatorHiggsTTS3) {
			t.Errorf("wrong support for %s: %v", model, err)
		}
	}
}

func TestDictatorHiggsControlCapabilities(t *testing.T) {
	_, client := newHiggsEvaluationGateway(t)
	capabilities, err := client.GetMediaCapabilities(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, route := range capabilities.Routes {
		if route.Provider != proxy.ProviderNameDictator || route.Capability != "audio.speech.generate" {
			continue
		}
		var formats []string
		for _, raw := range route.Controls {
			var item proxy.CatalogControl
			if err := json.Unmarshal(raw, &item); err != nil {
				t.Fatal(err)
			}
			if item.ID == "text_format" && item.Kind == "enum" {
				formats = item.Values
			}
		}
		expected := []string{"plain"}
		if route.Model == proxy.ModelNameDictatorHiggsTTS3 {
			expected = append(expected, "higgs_control_tokens")
			bounds := map[string]int{"control_span_characters": 400, "control_span_characters_ja_ko_zh": 130, "reference_seconds": 30}
			for _, raw := range route.Limits {
				var limit proxy.CatalogLimit
				if err := json.Unmarshal(raw, &limit); err != nil {
					t.Fatal(err)
				}
				if want, found := bounds[limit.ID]; found && limit.Value != nil && *limit.Value == want {
					delete(bounds, limit.ID)
				}
			}
			if len(bounds) != 0 {
				t.Errorf("missing bounds: %v", bounds)
			}
		}
		if !slices.Equal(formats, expected) {
			t.Errorf("formats of %s = %v, want %v", route.Model, formats, expected)
		}
		seen++
	}
	if seen != 2 {
		t.Fatalf("advertised %d speech routes", seen)
	}
}

func TestDictatorHiggsControlRejections(t *testing.T) {
	gateway, client, voice := newControlGateway(t)
	found, _ := narrators(t, client)
	asset, err := client.UploadAsset(t.Context(), llmproxyclient.AssetUploadInput{MIMEType: "audio/wav", Data: []byte("spoken words")})
	if err != nil {
		t.Fatal(err)
	}
	submitted := gateway.fixture.submissions.Load()
	reject := func(key string, request llmproxyclient.MediaOperationInput, want string) {
		t.Helper()
		_, err := client.CreateMediaOperation(t.Context(), key, request)
		var failure *llmproxyclient.HTTPFailure
		if !errors.As(err, &failure) || failure.StatusCode() != http.StatusBadRequest || failure.ProxyErrorCode() != "media_operation_invalid" {
			t.Fatalf("refusal %s: %v", key, err)
		}
		if failure.ProviderErrorCode() != want {
			t.Errorf("refusal %s lost provider code %q", key, want)
		}
	}
	for _, sample := range []struct{ name, text, code string }{
		{"malformed", "＜｜emotion:awe｜＞Look.", "control_malformed"},
		{"placement", "Look <|style:whispering|>out.", "control_placement"},
		{"unknown", "<|emotion:joy|>Look.", "control_unknown"},
		{"conflict", "<|emotion:awe|><|emotion:relief|>Look.", "control_conflict"},
	} {
		reject(sample.name, expressiveSpeech(voice, sample.text, "en"), "dictator.synthesis.higgs_tts3."+sample.code)
	}
	reject("plain", higgsSpeech(voice, "<|emotion:awe|>Look.", "en"), "dictator.synthesis.higgs_tts3.control_token_unsupported")
	reject("preset", expressiveSpeech(found["en"].VoiceID, "<|emotion:awe|>Look.", "en"), "")
	wrong := expressiveSpeech(found["en"].VoiceID, "<|emotion:awe|>Look.", "en")
	wrong.Model = pocketModel
	reject("wrong-model", wrong, "dictator.synthesis.higgs_tts3.control_format_unsupported")
	for _, sample := range []struct{ transcript, code string }{
		{"A <break/> sentence.", "ssml_unsupported"},
		{"A <\x01|emotion:awe|>sentence.", "control_token_unsupported"},
	} {
		input, _ := json.Marshal(map[string]string{"audio_asset_id": asset.AssetID, "language": "en", "display_name": "Narrator", "transcript": sample.transcript})
		reject("transcript-"+sample.code, llmproxyclient.MediaOperationInput{Capability: "audio.voice.extract", Provider: "dictator", Model: "whisper-base", Input: input, Controls: json.RawMessage("{}")}, "dictator.synthesis.higgs_tts3."+sample.code)
	}
	if gateway.fixture.submissions.Load() != submitted {
		t.Fatal("refused request submitted a job")
	}
}

func TestDictatorHiggsControlProviderCodes(t *testing.T) {
	gateway, client, voice := newControlGateway(t)
	const known = "dictator.synthesis.higgs_tts3.control_malformed"
	for _, test := range []struct{ name, code, state, public string }{
		{"approved", known, "failed", known},
		{"unrecognized", "private-input-123", "uncertain", "provider_outcome_unknown"},
	} {
		t.Run(test.name, func(t *testing.T) {
			handle := func(ctx context.Context, _ *dictator.SynthesizeSpeechRequest) (*dictator.SubmitSynthesizeSpeechJobResponse, error) {
				if err := grpc.SetTrailer(ctx, metadata.Pairs("x-dictator-error-code", test.code)); err != nil {
					return nil, err
				}
				return nil, status.Error(codes.InvalidArgument, "private reference detail")
			}
			gateway.fixture.controlSpeech.Store(&handle)
			accepted, err := client.CreateMediaOperation(t.Context(), "refusal-"+test.name, expressiveSpeech(voice, "<|emotion:awe|>Look.", "en"))
			if err != nil {
				t.Fatal(err)
			}
			result, err := waitForDictatorAcceptanceOperation(t, client, accepted.OperationID)
			if err != nil || result.State != test.state || result.Error == nil || result.Error.Code != test.public {
				t.Fatalf("state=%s code=%+v err=%v", result.State, result.Error, err)
			}
		})
	}
}

func TestOpenAPIContractHiggsReservedDelimiters(t *testing.T) {
	contract, err := openapitest.Load(filepath.Join("..", "..", openapitest.CanonicalDocumentPath))
	if err != nil {
		t.Fatal(err)
	}
	check := func(input llmproxyclient.MediaOperationInput, valid bool) {
		t.Helper()
		body, err := json.Marshal(input)
		if err != nil {
			t.Fatal(err)
		}
		request := httptest.NewRequest(http.MethodPost, llmproxycontract.MediaOperationsPath, bytes.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Idempotency-Key", "reserved-syntax")
		err = contract.ValidateRequest(llmproxycontract.MediaOperationsPath, request.Method, request, body)
		if (err == nil) != valid {
			t.Errorf("expected valid=%v for %s, got %v", valid, body, err)
		}
	}
	const voice = "voi_0123456789abcdef0123456789abcdef"
	const controlled = "<|emotion:relief|>Here."
	check(higgsSpeech(voice, controlled, "en"), false)
	check(pocketSpeech(voice, controlled, "en"), false)
	for _, altered := range []string{"", "text", "previous_text", "next_text"} {
		fields := map[string]any{"voice_id": voice, "text": "[excited] Welcome.", "previous_text": nil, "next_text": nil}
		if altered != "" {
			fields[altered] = controlled
		}
		input, _ := json.Marshal(fields)
		check(llmproxyclient.MediaOperationInput{
			Provider: "elevenlabs", Model: "eleven_v3", Capability: "audio.speech.generate",
			Input: input, Controls: json.RawMessage(`{"output_format":"mp3_44100_128","timestamps":false}`),
		}, altered == "")
	}
}

func TestDictatorHiggsControlFrenchGuillemets(t *testing.T) {
	gateway, client, voice := newControlGateway(t)
	for _, tc := range []struct{ name, text string }{
		{"ordinary", "« Léo ? » <|prosody:expressive_high|>« Léo ? »"},
		{"nonbreaking", "«\u00a0Léo\u00a0?\u00a0» <|prosody:expressive_high|>«\u00a0Léo\u00a0?\u00a0»"},
		{"narrow", "«\u202fLéo\u202f?\u202f» <|prosody:expressive_high|>«\u202fLéo\u202f?\u202f»"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			gateway.fixture.timelineOverride.Store(`{"textSegments":[{"content":"« Léo ? »","start":0,"end":1},{"content":"« Léo ? »","start":1,"end":2}]}`)
			accepted, err := client.CreateMediaOperation(t.Context(), "french-"+tc.name, expressiveSpeech(voice, tc.text, "fr"))
			if err != nil {
				t.Fatal(err)
			}
			result, err := waitForDictatorAcceptanceOperation(t, client, accepted.OperationID)
			if err != nil || result.State != "succeeded" || len(result.Outputs) != 2 {
				t.Fatalf("French question: result=%+v err=%v", result, err)
			}
			if got := gateway.fixture.referenceSpeech.Load(); got.GetText() != tc.text || got.GetLanguageCode() != "fr" {
				t.Fatalf("modified question %q", got.GetText())
			}
		})
	}
}
