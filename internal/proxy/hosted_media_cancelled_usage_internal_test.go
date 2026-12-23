package proxy

import (
	"encoding/base64"
	"fmt"
	"image"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tyemirov/llm-proxy/pkg/llmproxycontract"
)

// A caller that keeps preview images pays reported usage. Unknown usage of
// delivered previews needs an operator decision.
func TestHostedMediaCancellationSettlesPreviewUsage(t *testing.T) {
	const measured = `"usage":{"total_tokens":1100,"input_tokens":1000,"output_tokens":100,"input_tokens_details":{"cached_tokens":200,"cache_write_tokens":0},"output_tokens_details":{"reasoning_tokens":20}},"tool_usage":{"image_gen":{"total_tokens":214,"input_tokens":18,"output_tokens":196,"input_tokens_details":{"text_tokens":18,"image_tokens":0},"output_tokens_details":{"text_tokens":0,"image_tokens":196}}}`
	for _, scenario := range []struct {
		name, usage, reservation string
		previews                 int
		charged                  bool
	}{
		{"measured previews", measured, fundsReservationSettled, 3, true},
		{"unmeasured previews", `"usage":null`, fundsReservationReconciliation, 3, false},
		{"unmeasured without previews", `"usage":null`, fundsReservationSettled, 0, false},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			database, _, _, _ := newHostedRatingFixture(t)
			preview := base64.StdEncoding.EncodeToString(imageBoundaryPNG(t, image.NewNRGBA(image.Rect(0, 0, 1024, 1024))))
			cancelled := make(chan struct{})
			release := sync.OnceFunc(func() { close(cancelled) })
			upstream := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				if strings.HasSuffix(request.URL.Path, "/cancel") || request.Method == http.MethodGet {
					writer.Header().Set("Content-Type", "application/json")
					fmt.Fprintf(writer, `{"id":"resp_preview","status":"cancelled","output":[],%s}`, scenario.usage)
					return
				}
				writer.Header().Set("Content-Type", "text/event-stream")
				fmt.Fprint(writer, "event: response.created\ndata: {\"type\":\"response.created\",\"sequence_number\":0,\"response\":{\"id\":\"resp_preview\",\"status\":\"queued\"}}\n\n")
				for index := range scenario.previews {
					fmt.Fprintf(writer, "event: response.image_generation_call.partial_image\ndata: {\"type\":\"response.image_generation_call.partial_image\",\"sequence_number\":%d,\"item_id\":\"image_item\",\"output_index\":0,\"partial_image_index\":%d,\"output_format\":\"png\",\"partial_image_b64\":%q}\n\n", index+1, index, preview)
				}
				writer.(http.Flusher).Flush()
				<-cancelled
			}))
			t.Cleanup(upstream.Close)
			t.Cleanup(release)
			settings := hostedResponsesAdvertisedSettings(t, ModelOperationImageGeneration)
			server, worker := newHostedMediaAdmissionHTTPServer(t, database, hostedMediaWorkerProvider(upstream.URL))
			worker.catalog = settings.catalog
			worker.hostedAdmission = settings.mediaAdmission(worker.providers)
			offering, err := settings.catalog.ResolveOffering("openai", "gpt-image-2")
			if err != nil {
				t.Fatal(err)
			}
			key := mediaOperationAdapterKey(llmproxycontract.MediaCapabilityImageGenerate, "openai", "gpt-image-2")
			worker.adapters[key] = newImageGenerationAdapter(offering, worker.providers.definitions[providerID("openai")], worker.adapters[key].(*imageGenerationAdapter).tenants, worker.store, worker.assets, settings.catalog)
			seedHostedFunds(t, database, 500)
			intent := `{"capability":"` + llmproxycontract.MediaCapabilityImageGenerate + `","provider":"openai","model":"gpt-image-2","input":{"prompt":"preview image"},"controls":{"surface":"responses","responses_model":"gpt-6.2-sol","quality":"low","size":"1024x1024","background":"opaque","output_format":"png","output_count":1,"stream":true,"partial_images":3}}`
			id := hostedSpeechHTTP(t, server, "preview-image", intent, http.StatusAccepted)["operation_id"].(string)
			done := make(chan struct{})
			go func() {
				defer close(done)
				worker.runOperation("preview-worker", id)
			}()
			waitPaymentRuntime(t, func() bool {
				var operation mediaOperationRecord
				if err := worker.store.database.First(&operation, "operation_id = ?", id).Error; err != nil {
					t.Fatal(err)
				}
				previews, _ := hostedMediaWorkerStatus(t, server, id)["partial_outputs"].([]any)
				return operation.ProviderHandle != "" && len(previews) == scenario.previews
			})
			request, err := http.NewRequestWithContext(t.Context(), http.MethodPut, server.URL+llmproxycontract.MediaOperationsPath+"/"+id+"/cancellation", nil)
			if err != nil {
				t.Fatal(err)
			}
			response, err := server.Client().Do(request)
			if err != nil {
				t.Fatal(err)
			}
			response.Body.Close()
			release()
			waitHostedMediaWorker(t, done)
			if !scenario.charged {
				failFinancialRead(t, database, "media_operation_partial_reference_records", 1)
				if err := database.reconcileHostedFunds(t.Context(), time.Now()); err == nil || !strings.Contains(err.Error(), "read partial outputs") {
					t.Fatalf("partial output read failure=%v", err)
				}
			}
			for range 2 {
				if err := database.reconcileHostedFunds(t.Context(), time.Now()); err != nil {
					t.Fatal(err)
				}
			}
			var journal managedJournalRequestRecord
			var reservation managedFundsReservationRecord
			if err := database.database.First(&journal).Error; err != nil {
				t.Fatal(err)
			}
			if err := database.database.First(&reservation).Error; err != nil {
				t.Fatal(err)
			}
			if response.StatusCode != http.StatusOK || journal.State != journalRequestFailed || journal.FailureCode != journalFailureOperationCancelled || reservation.State != scenario.reservation {
				t.Fatalf("cancellation status=%d journal=%s/%s reservation=%s", response.StatusCode, journal.State, journal.FailureCode, reservation.State)
			}
			var settlements []managedFundsSettlementRecord
			if err := database.database.Find(&settlements).Error; err != nil {
				t.Fatal(err)
			}
			if scenario.reservation == fundsReservationReconciliation {
				if len(settlements) != 0 {
					t.Fatalf("held preview settlement=%+v", settlements)
				}
				return
			}
			if len(settlements) != 1 || (settlements[0].ChargeNumerator != "0") != scenario.charged {
				t.Fatalf("preview settlement=%+v", settlements)
			}
		})
	}
}
