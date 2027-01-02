package proxy

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	dictator "github.com/tyemirov/llm-proxy/internal/dictatorspeech"
	"github.com/tyemirov/llm-proxy/pkg/llmproxycontract"
	"google.golang.org/grpc"
)

func TestHostedVoicesLimitPresetsToGrantedModels(t *testing.T) {
	for _, scenario := range []struct {
		granted string
		models  map[string][]any
	}{
		{ModelNameDictatorPocketTTS, map[string][]any{"Narrator": {ModelNameDictatorPocketTTS}, "My voice": {}}},
		{ModelNameDictatorHiggsTTS3, map[string][]any{"My voice": {ModelNameDictatorHiggsTTS3}}},
	} {
		t.Run(scenario.granted, func(t *testing.T) {
			database, _, _ := newJournalTransactionFixture(t)
			listener, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			upstream := &hostedVoiceGRPCFixture{voices: []*dictator.SynthesisVoice{
				{VoiceId: "narrator", DisplayName: "Narrator", LanguageCode: "en", IsDefault: true, SynthesisEngine: dictator.SynthesisEngine_SYNTHESIS_ENGINE_POCKET_TTS, NativeSampleRateHz: []int32{24000}, DefaultSampleRateHz: 24000},
			}}
			grpcServer := grpc.NewServer()
			dictator.RegisterVoiceServiceServer(grpcServer, upstream)
			go func() {
				if err := grpcServer.Serve(listener); err != nil {
					t.Error(err)
				}
			}()
			t.Cleanup(grpcServer.Stop)
			server, service := newHostedVoiceHTTPFixture(t, database, ProviderNameDictator, scenario.granted, map[string]string{dictatorAddressField: listener.Addr().String(), dictatorTokenField: "hosted-voice-secret", dictatorTLSField: "false"})
			allowSyntheticHostedHiggs(t, service)
			tenants := service.adapters[mediaOperationAdapterKey(llmproxycontract.MediaCapabilityImageGenerate, "openai", "gpt-image-2")].(*imageGenerationAdapter).tenants
			service.voiceProviders = map[string]MediaVoiceProvider{ProviderNameDictator: &accountDictatorAdapter{provider: ProviderNameDictator, transport: service.providers.definitions[ProviderNameDictator].transports["speech"], tenants: tenants, store: service.store, assets: service.assets}}
			authority := "platform-voices:" + mediaSHA256Hex([]byte(listener.Addr().String()+"\x00hosted-voice-secret\x00false"))
			reference, _ := json.Marshal(dictatorVoiceReference{Binding: authority, Engine: dictator.SynthesisEngine_SYNTHESIS_ENGINE_HIGGS_TTS3, Artifact: "private-native-sample", Transcript: "private transcript"})
			extracted, err := persistMediaVoice(database.database, "managed-first", ProviderNameDictator, MediaVoiceProviderRecord{Authority: authority, Provider: ProviderNameDictator, Model: ModelNameDictatorWhisperBase, Mode: MediaVoiceModeExtracted, Language: "en", DisplayName: "My voice", SampleRates: []int{24000}, DefaultSampleRate: 24000, ProviderVoiceReference: string(reference)}, time.Now())
			if err != nil {
				t.Fatal(err)
			}

			page := hostedVoiceHTTP(t, server, "/model/v1/voices?provider=dictator&include_total_count=true", http.StatusOK)
			models := map[string][]any{}
			for _, item := range page["voices"].([]any) {
				voice := item.(map[string]any)
				models[voice["display_name"].(string)] = voice["compatible_models"].([]any)
			}
			if page["total_count"] != float64(len(scenario.models)) || !reflect.DeepEqual(models, scenario.models) {
				t.Fatalf("hosted voices=%v", page)
			}
			if detail := hostedVoiceHTTP(t, server, "/model/v1/voices/"+extracted.VoiceID, http.StatusOK); !reflect.DeepEqual(detail["compatible_models"], scenario.models["My voice"]) {
				t.Fatalf("extracted voice=%v", detail)
			}
			if upstream.submissions.Load() != 0 {
				t.Fatal("voice reads submitted provider work")
			}
		})
	}
}

func TestMediaCapabilitiesLimitHostedRoutesToGrantedModels(t *testing.T) {
	fixture := newMediaOperationInternalFixture(t)
	fixture.service.hostedAdmission = fixedHostedMediaAdmission(nil)
	for name, granted := range map[string]bool{"another-model": false, "grok-imagine-video-1.5": true} {
		settings := fixture.tenant.providerSettings[ProviderNameXAI]
		settings.hostedGrantID = "grant"
		settings.hostedOfferings = []prepaidOffering{{Model: name, Operations: []string{ModelOperationVideoGeneration}}}
		fixture.tenant.providerSettings[ProviderNameXAI] = settings
		response := httptest.NewRecorder()
		ginContext, _ := gin.CreateTestContext(response)
		ginContext.Request = httptest.NewRequest(http.MethodGet, "/", nil)
		ginContext.Set(contextKeyTenant, fixture.tenant)
		fixture.service.capabilitiesHandler()(ginContext)
		var capabilities struct {
			Routes []struct {
				Model string `json:"model"`
			} `json:"routes"`
		}
		if err := json.Unmarshal(response.Body.Bytes(), &capabilities); err != nil || (len(capabilities.Routes) == 1) != granted {
			t.Fatalf("granted model=%s capabilities=%s error=%v", name, response.Body, err)
		}
	}
}
