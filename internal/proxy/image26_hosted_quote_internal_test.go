package proxy

import (
	"bytes"
	"encoding/json"
	"image"
	"net/http"
	"testing"
	"time"

	"github.com/tyemirov/llm-proxy/pkg/llmproxycontract"
)

var image26HostedModels = []string{"gpt-image-2.6-sunburst", "gpt-image-2.6-flare"}

func TestImage26HostedDirectPricing(t *testing.T) {
	service, err := NewCatalogService(internalCanonicalProviderCatalog().ModelCatalog())
	if err != nil {
		t.Fatal(err)
	}
	for _, model := range image26HostedModels {
		for _, operation := range []string{ModelOperationImageGeneration, ModelOperationImageEditing} {
			t.Run(model+"/"+operation, func(t *testing.T) {
				snapshot, err := newHostedMediaRatingSnapshot(service, ProviderNameOpenAI, model, operation, CatalogProtocolOpenAIImages, time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC), CatalogPriceConditions{BillingMode: "standard", ServiceTier: "standard"})
				if err != nil {
					t.Fatalf("exact direct Images hosted price rejected: %v", err)
				}
				rated, err := snapshot.Rate([]CatalogUsageQuantity{{Dimension: "input_text_tokens", Unit: "token", Value: "10"}, {Dimension: "input_image_tokens", Unit: "token", Value: "3"}, {Dimension: "output_image_tokens", Unit: "token", Value: "7"}})
				if err != nil || rated.State != CatalogRatingResolved || rated.ProviderCost != (ExactMoney{Numerator: "71", Denominator: "250000"}) {
					t.Fatalf("exact direct Images rating=%+v error=%v", rated, err)
				}
			})
		}
	}
}

func TestImage26HostedQuoteAndAdmission(t *testing.T) {
	for _, model := range image26HostedModels {
		for _, operation := range []string{ModelOperationImageGeneration, ModelOperationImageEditing} {
			t.Run(model+"/"+operation, func(t *testing.T) {
				fixture, input, worker := newQuotedImageFixture(t)
				catalog := internalCanonicalProviderCatalog().ModelCatalog()
				for index := range catalog.Offerings {
					offering := &catalog.Offerings[index]
					if offering.Provider != ProviderNameOpenAI || offering.Model != model {
						continue
					}
					// Controlled native usage ceilings qualify the reservation path;
					// they are not provider-published model limits. Prices stay exact.
					for _, dimension := range []string{"input_text_tokens", "input_image_tokens", "output_image_tokens"} {
						maximum := 100
						offering.Limits = append(offering.Limits, CatalogLimit{ID: dimension, Unit: "tokens", Value: &maximum})
					}
				}
				settings, err := newHostedRuntimeSettings(&HostedConfiguration{Offerings: []HostedOfferingConfiguration{{Provider: ProviderNameOpenAI, Model: model, Operation: operation, MaximumAttempts: 1, Conditions: CatalogPriceConditions{BillingMode: "standard", ServiceTier: "standard"}}}}, catalog)
				if err != nil {
					t.Fatal(err)
				}
				worker.catalog = settings.catalog
				worker.hostedAdmission = settings.mediaAdmission(worker.providers)
				capability := llmproxycontract.MediaCapabilityImageGenerate
				if operation == ModelOperationImageEditing {
					capability = llmproxycontract.MediaCapabilityImageEdit
				}
				offering, err := settings.catalog.ResolveOffering(ProviderNameOpenAI, model)
				if err != nil {
					t.Fatal(err)
				}
				base := worker.adapters[mediaOperationAdapterKey(llmproxycontract.MediaCapabilityImageGenerate, ProviderNameOpenAI, "gpt-image-2")].(*imageGenerationAdapter)
				worker.adapters[mediaOperationAdapterKey(capability, ProviderNameOpenAI, model)] = newImageGenerationAdapter(offering, worker.providers.definitions[providerID(ProviderNameOpenAI)], base.tenants, worker.store, worker.assets, settings.catalog)
				scope, err := json.Marshal([]hostedGrantOffering{{Model: model, Operations: []string{operation}}})
				if err != nil {
					t.Fatal(err)
				}
				if err := fixture.database.database.Model(&managedHostedGrantRecord{}).Where(&managedHostedGrantRecord{ID: hostedJournalFixtureGrantID}).Updates(map[string]any{"catalog_revision": settings.catalog.Revision(), "offerings": scope}).Error; err != nil {
					t.Fatal(err)
				}
				request := input["intent"].(map[string]any)["request"].(map[string]any)
				request["model"], request["capability"] = model, capability
				request["controls"].(map[string]any)["quality"] = "max"
				if operation == ModelOperationImageEditing {
					png := imageBoundaryPNG(t, image.NewNRGBA(image.Rect(0, 0, 1024, 1024)))
					asset, err := worker.assets.upload(tenant{identifier: tenantID("managed-first")}, "image/png", bytes.NewReader(png))
					if err != nil {
						t.Fatal(err)
					}
					request["input"].(map[string]any)["image_asset_ids"] = []string{asset.AssetID}
				}
				quote := fixture.exchange(t, http.MethodPost, "", "image26-hosted", input, http.StatusCreated)
				if quote["maximum_cents"] != "1" || quote["state"] != quoteReserved || fixture.calls.Load() != 0 {
					t.Fatalf("exact image quote=%v provider calls=%d", quote, fixture.calls.Load())
				}
				var retained managedPriceSnapshotRecord
				if err := fixture.database.database.Where(&managedPriceSnapshotRecord{RequestID: quote["request_id"].(string)}).First(&retained).Error; err != nil {
					t.Fatal(err)
				}
				var document hostedPriceSnapshotDocument
				if err := decodeRatingJSON(retained.Document, &document); err != nil {
					t.Fatal(err)
				}
				if document.Provider != ProviderNameOpenAI || document.Model != model || document.Operation != operation || document.Source != "https://developers.openai.com/api/docs/models/"+model || len(document.Components) != 3 {
					t.Fatalf("exact image retained price=%+v", document)
				}
				path := "/" + quote["id"].(string)
				accepted := fixture.exchange(t, http.MethodPost, path+"/executions", "", input, http.StatusAccepted)
				worker.runOperation("image26-hosted-worker", accepted["operation_id"].(string))
				result := fixture.exchange(t, http.MethodGet, path+"/executions", "", nil, http.StatusOK)
				if result["state"] != MediaOperationStateSucceeded || result["model"] != model || fixture.calls.Load() != 1 {
					t.Fatalf("exact hosted image admission result=%v calls=%d", result, fixture.calls.Load())
				}
				fixture.exchange(t, http.MethodPost, path+"/executions", "", input, http.StatusOK)
				if fixture.calls.Load() != 1 {
					t.Fatal("hosted image execution replay repeated provider work")
				}
			})
		}
	}
}
