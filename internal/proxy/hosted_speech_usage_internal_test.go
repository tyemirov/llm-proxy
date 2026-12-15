package proxy

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/tyemirov/llm-proxy/pkg/llmproxycontract"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
	"gorm.io/gorm"
)

func TestHostedInventorySpeechUsage(t *testing.T) {
	for _, route := range hostedInventorySpeechRoutes(t) {
		offering := route.offering
		t.Run(offering.Provider+"/"+offering.Model, func(t *testing.T) {
			database, _, read := newJournalTransactionFixture(t)
			upstream, calls := route.upstream(t)
			server, service, intent := route.serve(t, database, upstream.URL)
			for _, mode := range route.modes {
				body := intent
				if mode == "timed" {
					body = strings.Replace(body, `"timestamps":false`, `"timestamps":true`, 1)
				}
				accepted := hostedSpeechHTTP(t, server, mode, body, http.StatusAccepted)
				id := accepted["operation_id"].(string)
				service.runOperation("catalog-speech-worker", id)
				if state := hostedMediaWorkerStatus(t, server, id); state["state"] != MediaOperationStateSucceeded {
					t.Fatalf("speech output=%v", state)
				}
				if replay := hostedSpeechHTTP(t, server, mode, body, http.StatusOK); replay["operation_id"] != id {
					t.Fatal("speech replay changed operation identity")
				}
			}
			pending, err := database.pendingJournalDeliveries(t.Context(), 100)
			if err != nil || len(pending) != len(route.modes) || calls.Load() != int64(len(route.modes)) {
				t.Fatalf("speech evidence=%v calls=%d error=%v", pending, calls.Load(), err)
			}
			for _, observation := range pending {
				var quantities []journalQuantity
				if err := json.Unmarshal(observation.Quantities, &quantities); err != nil {
					t.Fatal(err)
				}
				want := journalQuantity{Dimension: "character_cost", Unit: "provider_unit", Value: "12.5"}
				if len(quantities) != 1 || quantities[0] != want || observation.Completeness != journalUsageComplete || observation.AdapterRevision != offering.WireContract+":1" {
					t.Fatalf("speech evidence=%+v", observation)
				}
			}
			requests := read("")["requests"].([]any)
			if len(requests) != len(route.modes) {
				t.Fatalf("speech requests=%d want=%d", len(requests), len(route.modes))
			}
			for _, value := range requests {
				entry := value.(map[string]any)
				if entry["provider"] != offering.Provider || entry["model"] != offering.Model || entry["operation"] != route.operation || entry["catalog_revision"] != route.catalog.modelCatalog.Revision || entry["usage_state"] != string(journalUsageComplete) {
					t.Fatalf("speech journal=%v", entry)
				}
			}
		})
	}
}

func TestHostedSpeechUsagePreservesReportedCost(t *testing.T) {
	for _, route := range []struct{ model, codec string }{{"eleven_v3", CatalogProtocolElevenLabsSpeech}, {"eleven_english_sts_v2", CatalogProtocolElevenLabsConversion}, {"eleven_multilingual_sts_v2", CatalogProtocolElevenLabsConversion}} {
		for _, scenario := range []struct {
			name        string
			values      []string
			status      int
			contentType string
			value       string
			reason      journalUnknownReason
			state       string
		}{
			{"exact", []string{"9007199254740993.125"}, 200, "audio/mpeg", "9007199254740993.125", "", MediaOperationStateSucceeded},
			{"zero", []string{"0"}, 200, "audio/mpeg", "0", "", MediaOperationStateSucceeded},
			{"missing", nil, 200, "audio/mpeg", "", journalQuantityNotReported, MediaOperationStateSucceeded},
			{"negative", []string{"-1"}, 200, "audio/mpeg", "", journalQuantityInvalid, MediaOperationStateSucceeded},
			{"invalid", []string{"private header"}, 200, "audio/mpeg", "", journalQuantityInvalid, MediaOperationStateSucceeded},
			{"duplicate", []string{"1", "2"}, 200, "audio/mpeg", "", journalQuantityInvalid, MediaOperationStateSucceeded},
			{"provider_failure", []string{"2.5"}, 400, "application/json", "2.5", "", MediaOperationStateFailed},
			{"provider_unavailable", []string{"2.5"}, 503, "application/json", "2.5", "", MediaOperationStateUncertain},
			{"lost_result", []string{"3"}, 200, "application/json", "3", "", MediaOperationStateUncertain},
		} {
			t.Run(route.model+"/"+scenario.name, func(t *testing.T) {
				database, _, read := newJournalTransactionFixture(t)
				var posts atomic.Int64
				upstream := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
					posts.Add(1)
					if request.Method != http.MethodPost || request.Header.Get("xi-api-key") != "hosted-voice-secret" {
						t.Error("speech lost pinned authority")
					}
					for _, value := range scenario.values {
						writer.Header().Add("character-cost", value)
					}
					writer.Header().Set("request-id", "private-speech-request")
					writer.Header().Set("Content-Type", scenario.contentType)
					writer.WriteHeader(scenario.status)
					fmt.Fprint(writer, "controlled audio")
				}))
				t.Cleanup(upstream.Close)
				server, service, intent := newHostedSpeechUsageFixture(t, database, "elevenlabs", route.model, upstream.URL)
				accepted := hostedSpeechHTTP(t, server, "speech-cost", intent, http.StatusAccepted)
				id := accepted["operation_id"].(string)
				service.runOperation("speech-cost-worker", id)
				if current := hostedMediaWorkerStatus(t, server, id); current["state"] != scenario.state {
					t.Fatalf("speech result=%v", current)
				}
				entry := read("")["requests"].([]any)[0].(map[string]any)
				usage := journalUsageComplete
				if scenario.reason != "" {
					usage = journalUsageUnknown
				}
				if entry["usage_state"] != string(usage) {
					t.Fatalf("speech completeness=%v", entry)
				}
				var attempt managedJournalAttemptRecord
				if err := database.database.Where(map[string]any{"request_id": entry["id"]}).First(&attempt).Error; err != nil {
					t.Fatal(err)
				}
				var observation managedJournalObservationRecord
				if err := database.database.Where(&managedJournalObservationRecord{AttemptID: attempt.ID}).First(&observation).Error; err != nil {
					t.Fatal(err)
				}
				var quantities []journalQuantity
				if err := json.Unmarshal(observation.Quantities, &quantities); err != nil {
					t.Fatal(err)
				}
				if len(quantities) != 1 || quantities[0].Dimension != "character_cost" || quantities[0].Unit != "provider_unit" || quantities[0].Value != scenario.value || quantities[0].UnknownReason != scenario.reason {
					t.Fatalf("speech usage=%s", observation.Quantities)
				}
				if observation.AdapterRevision != route.codec+":1" || attempt.ProviderRequestID != "private-speech-request" {
					t.Fatalf("speech evidence=%+v", observation)
				}
				var sources []journalSourceField
				if err := json.Unmarshal(observation.SourceFields, &sources); err != nil {
					t.Fatal(err)
				}
				if scenario.value != "" {
					if len(sources) != 1 || sources[0].Path != "headers.character_cost" || sources[0].Value != scenario.value {
						t.Fatalf("speech sources=%v", sources)
					}
				} else if len(sources) != 0 {
					t.Fatalf("invalid header retained: %v", sources)
				}
				if strings.Contains(string(observation.SourceFields), "controlled audio") || strings.Contains(string(observation.SourceFields), "private") {
					t.Fatal("private content in financial evidence")
				}
				replayed := hostedSpeechHTTP(t, server, "speech-cost", intent, http.StatusOK)
				if replayed["operation_id"] != id || posts.Load() != 1 {
					t.Fatal("speech replay repeated paid work")
				}
				service.runOperation("duplicate-worker", id)
				pending, err := database.pendingJournalDeliveries(t.Context(), 100)
				if err != nil || len(pending) != 1 || posts.Load() != 1 {
					t.Fatalf("speech accounting deliveries=%v posts=%d error=%v", pending, posts.Load(), err)
				}
			})
		}
	}
}

func TestHostedSpeechUsageWriteFailurePreventsPublication(t *testing.T) {
	for _, model := range []string{"eleven_v3", "eleven_multilingual_sts_v2"} {
		for _, table := range []string{"managed_journal_observation_records", "managed_journal_delivery_records"} {
			t.Run(model+"/"+table, func(t *testing.T) {
				database, _, read := newJournalTransactionFixture(t)
				var posts atomic.Int64
				upstream := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
					posts.Add(1)
					writer.Header().Set("request-id", "speech-write-failure")
					writer.Header().Set("character-cost", "4")
					writer.Header().Set("Content-Type", "audio/mpeg")
					fmt.Fprint(writer, "controlled audio")
				}))
				t.Cleanup(upstream.Close)
				server, service, intent := newHostedSpeechUsageFixture(t, database, "elevenlabs", model, upstream.URL)
				core, logs := observer.New(zap.InfoLevel)
				service.logger = zap.New(core).Sugar()
				accepted := hostedSpeechHTTP(t, server, "speech-write-failure", intent, http.StatusAccepted)
				id := accepted["operation_id"].(string)
				callback := database.database.Callback().Create()
				const rejection = "test:reject_speech_usage"
				if err := callback.Before("gorm:create").Register(rejection, func(tx *gorm.DB) {
					if tx.Statement.Table == table {
						tx.AddError(errors.New("controlled speech evidence failure"))
					}
				}); err != nil {
					t.Fatal(err)
				}
				service.runOperation("speech-worker", id)
				result := hostedMediaWorkerStatus(t, server, id)
				if result["state"] != MediaOperationStateUncertain || len(result["outputs"].([]any)) != 0 || result["error"].(map[string]any)["code"] != llmproxycontract.ErrorCodeUsageJournalUnavailable {
					t.Fatalf("failed speech observation result=%v", result)
				}
				reports := logs.FilterMessage("media operation persistence failed").All()
				if len(reports) != 1 || reports[0].ContextMap()["phase"] != "observe_usage" || reports[0].ContextMap()["operation_id"] != id {
					t.Fatalf("speech reports=%v", reports)
				}
				var count int64
				if err := database.database.Model(&managedJournalObservationRecord{}).Count(&count).Error; err != nil || count != 0 {
					t.Fatalf("partial speech evidence=%d error=%v", count, err)
				}
				if err := callback.Remove(rejection); err != nil {
					t.Fatal(err)
				}
				service.runOperation("replacement-worker", id)
				hostedSpeechHTTP(t, server, "speech-write-failure", intent, http.StatusOK)
				entry := read("")["requests"].([]any)[0].(map[string]any)
				if posts.Load() != 1 || entry["usage_state"] != string(journalUsageUnknown) || entry["state"] != string(journalRequestUncertain) {
					t.Fatalf("speech retry changed financial outcome: %v posts=%d", entry, posts.Load())
				}
			})
		}
	}
}

// Fixed protocol cases exercise header failures and journal rollback independently
// of the currently shipped routes and their declared formats.
func newHostedSpeechUsageFixture(t *testing.T, database *gormManagedTenantDatabase, provider, model, endpoint string, configure ...func(*mediaOperationService)) (*httptest.Server, *mediaOperationService, string) {
	t.Helper()
	catalog := internalCanonicalProviderCatalog()
	for _, offering := range catalog.modelCatalog.Offerings {
		if offering.Provider == provider && offering.Model == model {
			route := hostedSpeechRoute{catalog: catalog, offering: offering, operation: offering.Operations[0], inputFormat: speechRawInputFormat, outputFormat: "mp3_44100_128"}
			return route.serve(t, database, endpoint, configure...)
		}
	}
	t.Fatalf("missing speech protocol fixture for %s/%s", provider, model)
	return nil, nil, ""
}
