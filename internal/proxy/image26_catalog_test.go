package proxy_test

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/tyemirov/llm-proxy/internal/openapitest"
	"github.com/tyemirov/llm-proxy/internal/proxy"
	"github.com/tyemirov/llm-proxy/internal/testfixtures"
	"github.com/tyemirov/llm-proxy/pkg/llmproxyclient"
	"github.com/tyemirov/llm-proxy/pkg/llmproxycontract"
	"go.uber.org/zap"
)

var image26Models = []string{"gpt-image-2.6-sunburst", "gpt-image-2.6-flare"}

func image26Catalog(t *testing.T, enabled bool) *proxy.ProviderCatalog {
	t.Helper()
	schema := testfixtures.ProviderCatalog(t).Schema()
	state := proxy.ModelDisabled
	if enabled {
		state = proxy.ModelEnabled
	}
	for _, model := range image26Models {
		index := slices.IndexFunc(schema.Models, func(candidate proxy.ProviderCatalogModel) bool { return candidate.ID == model })
		if index < 0 {
			t.Fatalf("exact image 2.6 model declaration is required: %s", model)
		}
		schema.Models[index].Enabled = state
		foundOffering := false
		for providerIndex := range schema.Providers {
			provider := &schema.Providers[providerIndex]
			if provider.ID != proxy.ProviderNameOpenAI {
				continue
			}
			for offeringIndex := range provider.Offerings {
				if provider.Offerings[offeringIndex].Model == model {
					provider.Offerings[offeringIndex].Enabled = state
					foundOffering = true
				}
			}
		}
		if !foundOffering {
			t.Fatalf("exact OpenAI image 2.6 offering is required: %s", model)
		}
	}
	catalog, err := proxy.NewProviderCatalog(schema)
	if err != nil {
		t.Fatal(err)
	}
	return catalog
}

func TestImage26QualityVocabulary(t *testing.T) {
	for _, quality := range []string{"xhigh", "max"} {
		t.Run(quality, func(t *testing.T) {
			schema := testfixtures.ProviderCatalog(t).Schema()
			for providerIndex := range schema.Providers {
				provider := &schema.Providers[providerIndex]
				if provider.ID != proxy.ProviderNameOpenAI {
					continue
				}
				for offeringIndex := range provider.Offerings {
					offering := &provider.Offerings[offeringIndex]
					if offering.Model != "gpt-image-2" {
						continue
					}
					for controlIndex := range offering.Controls {
						if offering.Controls[controlIndex].ID == "quality" {
							offering.Controls[controlIndex].Values = []string{quality}
						}
					}
				}
			}
			if _, err := proxy.NewProviderCatalog(schema); err != nil {
				t.Fatalf("declared supported image quality %s rejected: %v", quality, err)
			}
		})
	}
}

func TestImage26QualityOpenAPI(t *testing.T) {
	contract, err := openapitest.Load(filepath.Join("..", "..", openapitest.CanonicalDocumentPath))
	if err != nil {
		t.Fatal(err)
	}
	for _, quality := range []string{"xhigh", "max", "ultra"} {
		for _, capability := range []string{"image.generate", "image.edit"} {
			input := map[string]any{"prompt": "Synthetic image"}
			if capability == "image.edit" {
				input["image_asset_ids"] = []string{"ast_0123456789abcdef0123456789abcdef"}
			}
			body, err := json.Marshal(map[string]any{"capability": capability, "provider": "openai", "model": image26Models[0], "input": input, "controls": map[string]any{"surface": "images", "quality": quality, "size": "1024x1024", "background": "opaque", "output_format": "png", "output_count": 1}})
			if err != nil {
				t.Fatal(err)
			}
			request := httptest.NewRequest(http.MethodPost, llmproxycontract.MediaOperationsPath, bytes.NewReader(body))
			request.Header.Set("Content-Type", "application/json")
			request.Header.Set("Idempotency-Key", "image26-contract")
			err = contract.ValidateRequest(llmproxycontract.MediaOperationsPath, request.Method, request, body)
			if (err == nil) != (quality != "ultra") {
				t.Fatalf("capability=%s quality=%s validation=%v", capability, quality, err)
			}
		}
	}
}

func TestImage26DiscoveryAndPublishedPrices(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		public, err := proxy.NewPublicCapabilityCatalog(proxy.Configuration{ProviderCatalog: image26Catalog(t, enabled)})
		if err != nil {
			t.Fatal(err)
		}
		for _, model := range image26Models {
			index := slices.IndexFunc(public.Offerings, func(offering proxy.PublicProviderOffering) bool {
				return offering.Provider == proxy.ProviderNameOpenAI && offering.Model == model
			})
			if (index >= 0) != enabled {
				t.Fatalf("model=%s enabled=%t offering=%t", model, enabled, index >= 0)
			}
			if !enabled {
				continue
			}
			offering := public.Offerings[index]
			qualityIndex := slices.IndexFunc(offering.Controls, func(control proxy.CatalogControl) bool { return control.ID == "quality" })
			if qualityIndex < 0 || !reflect.DeepEqual(offering.Controls[qualityIndex].Values, []string{"low", "medium", "high", "xhigh", "max", "auto"}) || !slices.Contains(offering.Capabilities, proxy.ModelOperationImageGeneration) || !slices.Contains(offering.Capabilities, proxy.ModelOperationImageEditing) {
				t.Fatalf("exact image capabilities=%+v", offering)
			}
			for _, operation := range []string{proxy.ModelOperationImageGeneration, proxy.ModelOperationImageEditing} {
				priceIndex := slices.IndexFunc(public.Prices, func(price proxy.CatalogPriceDescriptor) bool {
					return price.Provider == proxy.ProviderNameOpenAI && price.Model == model && price.Operation == operation
				})
				if priceIndex < 0 {
					t.Fatalf("exact image price absent: %s/%s", model, operation)
				}
				price := public.Prices[priceIndex]
				if !price.Available || price.Source != "https://developers.openai.com/api/docs/models/"+model || price.LastVerified != "2026-11-28" || len(price.Rates) != 3 {
					t.Fatalf("published price=%+v", price)
				}
				observed := map[string]proxy.CatalogDecimal{}
				for _, rate := range price.Rates {
					if rate.Currency != "USD" || rate.Unit != "USD/1M_tokens" || rate.Conditions.BillingMode != "standard" || rate.Conditions.ServiceTier != "standard" {
						t.Fatalf("nonstandard image price=%+v", rate)
					}
					observed[rate.Component] = rate.Rate
				}
				want := map[string]proxy.CatalogDecimal{"input_text": "5", "input_image": "8", "output_image": "30"}
				if !reflect.DeepEqual(observed, want) {
					t.Fatalf("model=%s operation=%s rates=%v want=%v", model, operation, observed, want)
				}
			}
		}
	}
}

func image26UsageClient(t *testing.T, upstream *httptest.Server) (llmproxyclient.Client, func() managementUsageTestResponse) {
	t.Helper()
	endpoints := proxy.NewEndpoints()
	endpoints.SetProviderBaseURL(proxy.ProviderNameOpenAI, upstream.URL)
	configuration, err := testfixtures.ProvisionManagedRouter(t, proxy.Configuration{ProviderCatalog: image26Catalog(t, true), AssetStorePath: t.TempDir(), Endpoints: endpoints}, zap.NewNop().Sugar(), testfixtures.ManagedTenant{
		Secret: "image26-tenant", Defaults: proxy.TenantDefaults{Provider: proxy.ProviderNameOpenAI, Model: "gpt-6.2-sol"}, ProviderKeys: map[string]string{proxy.ProviderNameOpenAI: "image-provider-secret"},
	})
	if err != nil {
		t.Fatal(err)
	}
	router, err := testfixtures.BuildRouter(t, configuration, zap.NewNop().Sugar())
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(router)
	t.Cleanup(server.Close)
	clientConfiguration, err := llmproxyclient.NewConfig(llmproxyclient.ConfigInput{BaseURL: server.URL, Secret: "image26-tenant"})
	if err != nil {
		t.Fatal(err)
	}
	client, err := llmproxyclient.NewClient(clientConfiguration, server.Client())
	if err != nil {
		t.Fatal(err)
	}
	owner := imageGenerationOwnerCookie(t, configuration.Management, "managed-router-fixture-user")
	tenantID := requestManagementAccount(t, router, owner).Tenants[0].ID
	return client, func() managementUsageTestResponse {
		response := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodGet, managementTenantTestPath(tenantID, "/usage")+"?interval=30d", nil)
		request.AddCookie(owner)
		router.ServeHTTP(response, request)
		if response.Code != http.StatusOK {
			t.Fatalf("image usage status=%d body=%s", response.Code, response.Body.String())
		}
		var usage managementUsageTestResponse
		if err := json.Unmarshal(response.Body.Bytes(), &usage); err != nil {
			t.Fatal(err)
		}
		return usage
	}
}

func TestImage26QualityGenerationAndMultipartEdit(t *testing.T) {
	var pngBytes bytes.Buffer
	if err := png.Encode(&pngBytes, image.NewNRGBA(image.Rect(0, 0, 1024, 1024))); err != nil {
		t.Fatal(err)
	}
	for _, model := range image26Models {
		for _, quality := range []string{"xhigh", "max"} {
			t.Run(model+"/"+quality, func(t *testing.T) {
				var calls atomic.Int64
				upstream := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
					calls.Add(1)
					if request.Method != http.MethodPost || request.Header.Get("Authorization") != "Bearer image-provider-secret" {
						t.Errorf("image provider request=%s %s", request.Method, request.URL.Path)
					}
					switch request.URL.Path {
					case "/images/generations":
						var payload map[string]any
						if err := json.NewDecoder(request.Body).Decode(&payload); err != nil {
							t.Error(err)
							return
						}
						if payload["model"] != model || payload["quality"] != quality || payload["size"] != "1024x1024" || payload["complexity"] != nil || payload["output_format"] != "png" {
							t.Errorf("generation changed exact controls=%v", payload)
						}
					case "/images/edits":
						if err := request.ParseMultipartForm(1 << 20); err != nil {
							t.Error(err)
							return
						}
						defer request.MultipartForm.RemoveAll()
						if request.FormValue("model") != model || request.FormValue("quality") != quality || request.FormValue("complexity") != "" || len(request.MultipartForm.File["image[]"]) != 1 {
							t.Errorf("edit changed exact controls=%v", request.MultipartForm.Value)
						}
						file, _, err := request.FormFile("image[]")
						if err != nil {
							t.Error(err)
							return
						}
						data, readError := io.ReadAll(file)
						closeError := file.Close()
						if readError != nil || closeError != nil || !bytes.Equal(data, pngBytes.Bytes()) {
							t.Error("multipart edit changed uploaded image bytes")
						}
					default:
						t.Errorf("unexpected Images path=%s", request.URL.Path)
					}
					writer.Header().Set("Content-Type", "application/json")
					_ = json.NewEncoder(writer).Encode(map[string]any{"data": []map[string]string{{"b64_json": base64.StdEncoding.EncodeToString(pngBytes.Bytes())}}, "usage": map[string]int{"input_tokens": 3, "output_tokens": 7, "total_tokens": 10}})
				}))
				t.Cleanup(upstream.Close)
				client, readUsage := image26UsageClient(t, upstream)
				asset, err := client.UploadAsset(t.Context(), llmproxyclient.AssetUploadInput{MIMEType: "image/png", Data: pngBytes.Bytes()})
				if err != nil {
					t.Fatal(err)
				}
				intent := imageGenerationTestIntent()
				intent.Model, intent.Quality = model, quality
				created, err := client.CreateImageGeneration(t.Context(), "image26-generation", intent)
				if err != nil {
					t.Fatal(err)
				}
				generated := waitForImageGeneration(t, client, created)
				edit := llmproxyclient.ImageEditingInput{ImageGenerationInput: intent, ImageAssetIDs: []string{asset.AssetID}}
				acceptedEdit, err := client.CreateImageEditing(t.Context(), "image26-edit", edit)
				if err != nil {
					t.Fatal(err)
				}
				edited := waitForImageGeneration(t, client, acceptedEdit)
				for _, result := range []llmproxyclient.MediaOperation{generated, edited} {
					if result.State != proxy.MediaOperationStateSucceeded || result.Model != model || len(result.Outputs) != 1 {
						t.Fatalf("exact image operation=%+v", result)
					}
					output, err := client.GetAsset(t.Context(), result.Outputs[0].AssetID)
					if err != nil {
						t.Fatal(err)
					}
					data, err := client.DownloadAsset(t.Context(), output)
					if err != nil || !bytes.Equal(data, pngBytes.Bytes()) {
						t.Fatalf("image result retrieval=%v", err)
					}
				}
				duplicate, err := client.CreateImageGeneration(t.Context(), "image26-generation", intent)
				if err != nil || duplicate.OperationID != created.OperationID || calls.Load() != 2 {
					t.Fatalf("duplicate image work: error=%v calls=%d", err, calls.Load())
				}
				intent.Model = "gpt-image-2"
				if _, err := client.CreateImageGeneration(t.Context(), "image2-unsupported-quality", intent); httpFailureStatus(err) != http.StatusBadRequest {
					t.Fatalf("GPT Image 2 accepted quality=%s: %v", quality, err)
				}
				edit.ImageGenerationInput = intent
				if _, err := client.CreateImageEditing(t.Context(), "image2-unsupported-edit-quality", edit); httpFailureStatus(err) != http.StatusBadRequest || calls.Load() != 2 {
					t.Fatalf("GPT Image 2 edit accepted quality=%s: %v calls=%d", quality, err, calls.Load())
				}
				if strings.Contains(fmt.Sprint(generated), "image-provider-secret") {
					t.Fatal("image operation exposed the provider credential")
				}
				usage := waitForManagementValue(t, readUsage, func(value managementUsageTestResponse) bool { return value.Totals.SuccessfulRequests == 2 })
				if usage.Totals.Requests != 2 || len(usage.Models) != 1 || usage.Models[0].Provider != proxy.ProviderNameOpenAI || usage.Models[0].Model != model || usage.Models[0].Data.Requests != 2 {
					t.Fatalf("exact image model and completed request usage=%+v", usage)
				}
			})
		}
	}
}
