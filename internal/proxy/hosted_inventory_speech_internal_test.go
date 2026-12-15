package proxy

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/tyemirov/llm-proxy/pkg/llmproxycontract"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type hostedSpeechRoute struct {
	catalog      *ProviderCatalog
	offering     ProviderOffering
	operation    string
	inputFormat  string
	outputFormat string
	modes        []string
}

func hostedInventorySpeechRoutes(t *testing.T) []hostedSpeechRoute {
	t.Helper()
	catalog := internalShippedProviderCatalog(t)
	var routes []hostedSpeechRoute
	for _, offering := range catalog.modelCatalog.Offerings {
		route := hostedSpeechRoute{catalog: catalog, offering: offering, modes: []string{"plain"}}
		switch offering.WireContract {
		case CatalogProtocolElevenLabsSpeech:
			route.operation = ModelOperationSpeechGeneration
			route.modes = append(route.modes, "timed")
		case CatalogProtocolElevenLabsConversion:
			route.operation = ModelOperationSpeechConversion
			route.inputFormat = hostedSpeechFormat(t, offering, speechControlInputFormat)
		default:
			continue
		}
		route.outputFormat = hostedSpeechFormat(t, offering, speechControlOutputFormat)
		routes = append(routes, route)
	}
	if len(routes) == 0 {
		t.Fatal("shipped catalog has no enabled ElevenLabs speech or conversion route")
	}
	return routes
}

func hostedSpeechFormat(t *testing.T, offering ProviderOffering, id string) string {
	t.Helper()
	for _, control := range offering.Controls {
		if control.ID == id && len(control.Values) > 0 {
			return control.Values[0]
		}
	}
	t.Fatalf("%s/%s has no %s choices", offering.Provider, offering.Model, id)
	return ""
}

func (route hostedSpeechRoute) inputMIME() string {
	if route.inputFormat == speechRawInputFormat {
		return "application/octet-stream"
	}
	return "audio/mpeg"
}

func (route hostedSpeechRoute) upstream(t *testing.T) (*httptest.Server, *atomic.Int64) {
	t.Helper()
	var calls atomic.Int64
	upstream := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		call := calls.Add(1)
		timed := call == 2 && route.operation == ModelOperationSpeechGeneration
		suffix := "/native-voice"
		if timed {
			suffix += "/with-timestamps"
		}
		if request.Method != http.MethodPost || !strings.HasSuffix(request.URL.Path, suffix) || request.Header.Get("xi-api-key") != "hosted-voice-secret" {
			t.Errorf("speech authority or route changed: %s %s", request.Method, request.URL.Path)
		}
		if format := request.URL.Query().Get(speechControlOutputFormat); format != route.outputFormat {
			t.Errorf("output format=%q want=%q", format, route.outputFormat)
		}
		if route.operation == ModelOperationSpeechConversion {
			if err := request.ParseMultipartForm(1 << 20); err != nil {
				t.Error(err)
				writer.WriteHeader(http.StatusBadRequest)
				return
			}
			defer request.MultipartForm.RemoveAll()
			if len(request.MultipartForm.Value) != 2 || request.FormValue("file_format") != route.inputFormat || request.FormValue("model_id") != route.offering.ProviderModel {
				t.Errorf("conversion fields=%v", request.MultipartForm.Value)
			}
			file, header, err := request.FormFile("audio")
			if err != nil {
				t.Error(err)
				writer.WriteHeader(http.StatusBadRequest)
				return
			}
			defer file.Close()
			data, err := io.ReadAll(file)
			if err != nil || string(data) != "1234" || header.Header.Get("Content-Type") != route.inputMIME() {
				t.Errorf("conversion audio=%q headers=%v error=%v", data, header.Header, err)
			}
		} else {
			var fields map[string]string
			if err := json.NewDecoder(request.Body).Decode(&fields); err != nil || len(fields) != 2 || fields["model_id"] != route.offering.ProviderModel || fields["text"] != "x" {
				t.Errorf("generation fields=%v error=%v", fields, err)
			}
		}
		writer.Header().Set("request-id", "catalog-speech")
		writer.Header().Set(speechCharacterCostHeader, "12.5")
		const audio = "controlled audio"
		if timed {
			writer.Header().Set("Content-Type", "application/json")
			fmt.Fprintf(writer, `{"audio_base64":%q}`, base64.StdEncoding.EncodeToString([]byte(audio)))
			return
		}
		writer.Header().Set("Content-Type", providerSpeechFormats[route.outputFormat].MIMEType)
		fmt.Fprint(writer, audio)
	}))
	t.Cleanup(upstream.Close)
	return upstream, &calls
}

// Use normal adapter registration for the selected catalog. The journal fixture
// supplies the account only. Its example provider and profile must not select a route.
func (route hostedSpeechRoute) serve(t *testing.T, database *gormManagedTenantDatabase, endpoint string, configure ...func(*mediaOperationService)) (*httptest.Server, *mediaOperationService, string) {
	t.Helper()
	offering := route.offering
	provider := offering.Provider
	endpoints := &Endpoints{}
	endpoints.SetProviderTransportBaseURL(provider, offering.Transport, endpoint)
	configuration := Configuration{
		ProviderCatalog: route.catalog, ModelCatalog: route.catalog.ModelCatalog(), Endpoints: endpoints,
		MediaOperationLifetimeSeconds: 3600, MediaOperationClaimSeconds: 60, MediaOperationClaimRenewalSeconds: 20, AssetRetentionSeconds: 3600,
	}
	configuration.upstreamCapacity.classes[upstreamMedia] = UpstreamCapacityLimit{Active: 1, Admitted: 4}
	configuration.upstreamCapacity.tenant = configuration.upstreamCapacity.classes[upstreamMedia]
	registry := newProviderRegistry(configuration)
	tenants := newInternalManagementService(t, newFakeManagedTenantDatabase(), registry).store
	tenants.database = database
	tenants.prepaid = prepaidOfferings{providerID(provider): {{Model: offering.Model, Operations: []string{route.operation}}}}
	if err := database.database.Model(&managedTenantRecord{TenantID: "managed-first"}).Update("secret_digest", sha256Hex(hostedIdentityFixtureKey)).Error; err != nil {
		t.Fatal(err)
	}
	for _, record := range []any{&managedHostedTenantAssignmentRecord{}, &managedProviderProfileRecord{}} {
		if err := database.database.Where(map[string]any{"tenant_id": "managed-first"}).Delete(record).Error; err != nil {
			t.Fatal(err)
		}
	}
	connection := hostedTestPlatformConnection(t, database, tenants.providerKeyCipher, registry.definitions[providerID(provider)], provider, "platform-voices", "hosted-voice-secret")
	logger := zap.NewNop().Sugar()
	service, err := newMediaOperationService(configuration, tenants, newTenantAssetStore(t.TempDir(), 4096, 60), registry, dispatchGateHTTPDoer{next: http.DefaultClient}, logger)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(service.stop)
	service.hostedAdmission = func(*gorm.DB, managedJournalRequestRecord, mediaOperationRecord) error { return nil }
	for _, apply := range configure {
		apply(service)
	}
	now := service.store.now()
	for _, record := range []any{
		&managedHostedGrantRecord{ID: "grant-voices", BillingAccountID: "billing-journal", TenantID: "managed-first", PlatformConnectionID: connection, Provider: provider, State: hostedGrantActive, Revision: 1, CreatedAt: now, UpdatedAt: now},
		&managedHostedGrantRevisionRecord{GrantID: "grant-voices", Revision: 1, State: hostedGrantActive, ActorUserID: "operator", Reason: "Speech acceptance", CreatedAt: now},
		&managedHostedTenantAssignmentRecord{TenantID: "managed-first", ProviderID: provider, GrantID: "grant-voices", CreatedAt: now},
		&managedProviderProfileRecord{TenantID: "managed-first", ProviderID: provider, CreatedAt: now, UpdatedAt: now},
	} {
		if err := database.database.Omit(clause.Associations).Create(record).Error; err != nil {
			t.Fatal(err)
		}
	}
	authority := platformCredentialReference(connection, 1) + ":" + service.catalog.Revision()
	reference, err := json.Marshal(elevenLabsVoiceReference{Authority: authority, VoiceID: "native-voice"})
	if err != nil {
		t.Fatal(err)
	}
	voice, err := persistMediaVoice(database.database, "managed-first", provider, MediaVoiceProviderRecord{Authority: authority, Provider: provider, Mode: MediaVoiceModePreset, DisplayName: "Speech", ProviderVoiceReference: string(reference)}, now)
	if err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	router.Use(requestIdentifierHandler())
	registerMediaOperationRoutes(router, newTenantAuthenticator(tenants), logger, service)
	server := httptest.NewServer(router)
	server.Client().Transport = hostedIdentityTransport{next: server.Client().Transport}
	t.Cleanup(server.Close)
	if route.operation == ModelOperationSpeechConversion {
		asset, err := service.assets.upload(tenant{identifier: tenantID("managed-first")}, route.inputMIME(), strings.NewReader("1234"))
		if err != nil {
			t.Fatal(err)
		}
		return server, service, fmt.Sprintf(`{"capability":%q,"provider":%q,"model":%q,"input":{"audio_asset_id":%q,"voice_id":%q},"controls":{"output_format":%q,"input_format":%q}}`, llmproxycontract.MediaCapabilityAudioSpeechConvert, provider, offering.Model, asset.AssetID, voice.VoiceID, route.outputFormat, route.inputFormat)
	}
	return server, service, fmt.Sprintf(`{"capability":%q,"provider":%q,"model":%q,"input":{"text":"x","voice_id":%q},"controls":{"output_format":%q,"timestamps":false}}`, llmproxycontract.MediaCapabilityAudioSpeechGenerate, provider, offering.Model, voice.VoiceID, route.outputFormat)
}
