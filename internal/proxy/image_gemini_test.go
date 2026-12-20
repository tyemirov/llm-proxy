package proxy_test

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"sync/atomic"
	"testing"

	"github.com/tyemirov/llm-proxy/internal/proxy"
	"github.com/tyemirov/llm-proxy/internal/testfixtures"
	"github.com/tyemirov/llm-proxy/pkg/llmproxyclient"
	"go.uber.org/zap"
)

const nanoModel = "gemini-nano-banana-3"

func TestGeminiImageCatalog(t *testing.T) {
	public, err := proxy.NewPublicCapabilityCatalog(proxy.Configuration{ProviderCatalog: testfixtures.ShippedProviderCatalog(t)})
	if err != nil {
		t.Fatal(err)
	}
	for _, model := range []string{"gpt-image-2.6-sunburst", "gpt-image-2.5-sunburst"} {
		present := slices.ContainsFunc(public.Offerings, func(o proxy.PublicProviderOffering) bool {
			return o.Provider == proxy.ProviderNameOpenAI && o.Model == model && slices.Contains(o.Capabilities, proxy.ModelOperationImageGeneration) && slices.Contains(o.Capabilities, proxy.ModelOperationImageEditing)
		})
		if present != (model == "gpt-image-2.6-sunburst") {
			t.Fatalf("unexpected Sunburst selection %s present=%v", model, present)
		}
	}
	index := slices.IndexFunc(public.Offerings, func(entry proxy.PublicProviderOffering) bool {
		return entry.Provider == proxy.ProviderNameGemini && entry.Model == nanoModel
	})
	if index < 0 {
		t.Fatal("missing Nano Banana 3 offering")
	}
	entry := public.Offerings[index]
	for _, op := range []string{proxy.ModelOperationImageGeneration, proxy.ModelOperationImageEditing} {
		price := slices.IndexFunc(public.Prices, func(p proxy.CatalogPriceDescriptor) bool {
			return p.Provider == entry.Provider && p.Model == nanoModel && p.Operation == op
		})
		if !slices.Contains(entry.Capabilities, op) || price < 0 || !public.Prices[price].Available {
			t.Fatalf("missing capability or price %s", op)
		}
		rates := map[string]proxy.CatalogDecimal{}
		for _, rate := range public.Prices[price].Rates {
			rates[rate.Component] = rate.Rate
		}
		if !reflect.DeepEqual(rates, map[string]proxy.CatalogDecimal{"input_text": "1.5", "input_image": "1.5", "output_text": "7.5", "output_image": "30"}) {
			t.Fatalf("rates %v", rates)
		}
	}
	size := slices.IndexFunc(entry.Controls, func(c proxy.CatalogControl) bool { return c.ID == "size" })
	if size < 0 || !slices.Contains(entry.Controls[size].Values, "1344x756") || !slices.Contains(entry.Controls[size].Values, "2496x1664") {
		t.Fatalf("missing landscape controls %v", entry.Controls)
	}
}

func geminiImageClients(t *testing.T, catalog *proxy.ProviderCatalog, provider string, upstream *httptest.Server) (llmproxyclient.Client, llmproxyclient.Client) {
	t.Helper()
	endpoints := proxy.NewEndpoints()
	endpoints.SetProviderBaseURL(provider, upstream.URL)
	tenant := testfixtures.ManagedTenant{Secret: "gemini-image-tenant", Defaults: proxy.TenantDefaults{Provider: provider, Model: "gemini-3.6-flash"}, ProviderKeys: map[string]string{provider: "image-key"}}
	configuration, err := testfixtures.ProvisionManagedRouter(t, proxy.Configuration{ProviderCatalog: catalog, AssetStorePath: t.TempDir(), Endpoints: endpoints}, zap.NewNop().Sugar(), tenant)
	if err != nil {
		t.Fatal(err)
	}
	router, err := testfixtures.BuildRouter(t, configuration, zap.NewNop().Sugar())
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(router)
	t.Cleanup(server.Close)
	clientFor := func(secret string) llmproxyclient.Client {
		cfg, err := llmproxyclient.NewConfig(llmproxyclient.ConfigInput{BaseURL: server.URL, Secret: secret})
		if err != nil {
			t.Fatal(err)
		}
		client, err := llmproxyclient.NewClient(cfg, server.Client())
		if err != nil {
			t.Fatal(err)
		}
		return client
	}
	owner := imageGenerationOwnerCookie(t, configuration.Management, "foreign-nano-owner")
	account := requestManagementAccount(t, router, owner)
	return clientFor(tenant.Secret), clientFor(generateManagementTenantSecret(t, router, owner, account.Tenants[0].ID))
}

func geminiTestPNG(t *testing.T, canvas image.Image) []byte {
	t.Helper()
	var body bytes.Buffer
	if err := png.Encode(&body, canvas); err != nil {
		t.Fatal(err)
	}
	return body.Bytes()
}

func TestGeminiImageGenerationAndEdit(t *testing.T) {
	canvas := image.NewGray(image.Rect(0, 0, 1024, 1024))
	base := geminiTestPNG(t, canvas)
	canvas.SetGray(12, 19, color.Gray{Y: 255})
	result := geminiTestPNG(t, canvas)
	mask := image.NewNRGBA(canvas.Bounds())
	for index := 3; index < len(mask.Pix); index += 4 {
		mask.Pix[index] = 255
	}
	mask.SetNRGBA(12, 19, color.NRGBA{})
	var calls atomic.Int32
	intent := imageGenerationTestIntent()
	intent.Provider, intent.Model, intent.Quality = proxy.ProviderNameGemini, nanoModel, "auto"
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		call := calls.Add(1)
		if r.URL.Path != "/interactions" || r.Method != "POST" || r.Header.Get("Api-Revision") != "2026-05-20" || r.Header.Get("x-goog-api-key") != "image-key" {
			t.Errorf("provider route %v %v", r.Method, r.URL.Path)
		}
		var body struct {
			Store *bool
			Model string
			Input []struct {
				Type, Text, Data string
				MIME             string `json:"mime_type"`
				Annotations      []map[string]string
			}
			Format     map[string]string `json:"response_format"`
			Modalities []string          `json:"response_modalities"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
			return
		}
		if body.Store == nil || *body.Store || body.Model != nanoModel || body.Format["image_size"] != "1K" || body.Format["aspect_ratio"] != "1:1" || body.Format["mime_type"] != "image/png" || body.Format["background"] != "opaque" || !slices.Equal(body.Modalities, []string{"text", "image"}) || len(body.Input) == 0 || body.Input[len(body.Input)-1].Text != intent.Prompt {
			t.Error("wrong Gemini request")
		}
		switch call {
		case 1:
			if len(body.Input) != 1 {
				t.Error("unexpected reference in generation")
			}
		case 2:
			if len(body.Input) != 3 {
				t.Errorf("masked edit inputs=%d", len(body.Input))
				return
			}
			for index, role := range []string{"base_image", "mask"} {
				part := body.Input[index]
				if part.Type != "image" || part.MIME != "image/png" || !reflect.DeepEqual(part.Annotations, []map[string]string{{"type": "image_metadata", "reference_type": role}}) {
					t.Errorf("wrong annotation for %s", role)
				}
				raw, err := base64.StdEncoding.DecodeString(part.Data)
				if err != nil || index == 0 && !bytes.Equal(raw, base) || index == 1 && !bytes.Equal(raw, result) {
					t.Errorf("wrong %s bytes or mask polarity", role)
				}
			}
		case 3:
			if len(body.Input) != 3 || body.Input[0].Data != base64.StdEncoding.EncodeToString(base) || body.Input[1].Data != base64.StdEncoding.EncodeToString(result) || len(body.Input[0].Annotations)+len(body.Input[1].Annotations) != 0 {
				t.Error("lost ordered unmasked references")
			}
		default:
			t.Errorf("duplicate dispatch %d", call)
		}
		fmt.Fprintf(w, `{"status":"completed","steps":[{"type":"user_input","content":[{"type":"image","data":"ignore"}]},{"type":"model_output","content":[{"type":"text","text":"done"},{"type":"image","mime_type":"image/png","data":"%s"}]}]}`, base64.StdEncoding.EncodeToString(result))
	}))
	t.Cleanup(upstream.Close)
	client, foreign := geminiImageClients(t, testfixtures.ShippedProviderCatalog(t), intent.Provider, upstream)
	upload := func(payload []byte) string {
		asset, err := client.UploadAsset(t.Context(), llmproxyclient.AssetUploadInput{MIMEType: "image/png", Data: payload})
		if err != nil {
			t.Fatal(err)
		}
		return asset.AssetID
	}
	edit := llmproxyclient.ImageEditingInput{ImageGenerationInput: intent, ImageAssetIDs: []string{upload(base)}, MaskAssetID: upload(geminiTestPNG(t, mask))}
	other, err := foreign.UploadAsset(t.Context(), llmproxyclient.AssetUploadInput{MIMEType: "image/png", Data: base})
	if err != nil {
		t.Fatal(err)
	}
	unauthorized := edit
	unauthorized.ImageAssetIDs = []string{other.AssetID}
	if _, err := client.CreateImageEditing(t.Context(), "foreign", unauthorized); err == nil {
		t.Fatal("foreign edit accepted")
	}
	mask.SetNRGBA(12, 19, color.NRGBA{A: 100})
	for name, bad := range map[string]func(*llmproxyclient.ImageEditingInput){
		"soft":       func(e *llmproxyclient.ImageEditingInput) { e.MaskAssetID = upload(geminiTestPNG(t, mask)) },
		"alpha-base": func(e *llmproxyclient.ImageEditingInput) { e.ImageAssetIDs = []string{e.MaskAssetID} },
		"multiple": func(e *llmproxyclient.ImageEditingInput) {
			e.ImageAssetIDs = append(e.ImageAssetIDs, e.ImageAssetIDs[0])
		},
		"size":             func(e *llmproxyclient.ImageEditingInput) { e.Size = "1536x1024" },
		"mismatch":         func(e *llmproxyclient.ImageEditingInput) { e.Size = "2048x2048" },
		"quality":          func(e *llmproxyclient.ImageEditingInput) { e.Quality = "high" },
		"stream":           func(e *llmproxyclient.ImageEditingInput) { e.Stream = true },
		"multiple-outputs": func(e *llmproxyclient.ImageEditingInput) { e.OutputCount = 2 },
	} {
		invalid := edit
		bad(&invalid)
		if _, err := client.CreateImageEditing(t.Context(), name, invalid); httpFailureStatus(err) != 400 {
			t.Fatalf("%s invalid edit returned %v", name, err)
		}
	}
	generated, err := client.CreateImageGeneration(t.Context(), "nano-generation", intent)
	if err != nil {
		t.Fatal(err)
	}
	check := func(op llmproxyclient.MediaOperation) string {
		completed := waitForImageGeneration(t, client, op)
		if completed.State != proxy.MediaOperationStateSucceeded || len(completed.Outputs) != 1 || completed.Model != nanoModel {
			t.Fatalf("image operation %+v", completed)
		}
		asset, err := client.GetAsset(t.Context(), completed.Outputs[0].AssetID)
		if err != nil {
			t.Fatal(err)
		}
		data, err := client.DownloadAsset(t.Context(), asset)
		if err != nil || !bytes.Equal(data, result) {
			t.Fatalf("asset mismatch %v", err)
		}
		return asset.AssetID
	}
	reference := check(generated)
	edited, err := client.CreateImageEditing(t.Context(), "nano-edit", edit)
	if err != nil {
		t.Fatal(err)
	}
	check(edited)
	replay, err := client.CreateImageEditing(t.Context(), "nano-edit", edit)
	if err != nil || replay.OperationID != edited.OperationID {
		t.Fatalf("edit replay %+v %v", replay, err)
	}
	edit.MaskAssetID = ""
	edit.ImageAssetIDs = append(edit.ImageAssetIDs, reference)
	ordinary, err := client.CreateImageEditing(t.Context(), "nano-references", edit)
	if err != nil {
		t.Fatal(err)
	}
	check(ordinary)
	if calls.Load() != 3 {
		t.Fatalf("calls %d", calls.Load())
	}
}

// Exercise a second provider with the same wire contract and its own URL,
// credential header, provider ID and upstream model. A lost response must
// replay the original operation, including its uncertain outcome.
func TestGeminiImageAlternateTransportAndReplay(t *testing.T) {
	const providerID = "interactions-fixture"
	schema := testfixtures.ShippedProviderCatalog(t).Schema()
	for _, entry := range schema.Providers {
		if entry.ID != proxy.ProviderNameGemini {
			continue
		}
		entry.ID = providerID
		entry.Label = "Interactions fixture"
		entry.APIServiceLabel = "Interactions fixture API"
		entry.Fields = slices.Clone(entry.Fields)
		entry.Fields[0].Environment = ""
		entry.Transports = slices.Clone(entry.Transports)
		for index := range entry.Transports {
			transport := &entry.Transports[index]
			if transport.ID == "text_synchronous" {
				transport.Endpoint.Path = "/alternate"
				transport.Components.Authentication.Header = "X-Alternate-Key"
			}
		}
		entry.Offerings = slices.Clone(entry.Offerings)
		for index := range entry.Offerings {
			if entry.Offerings[index].Model == nanoModel {
				entry.Offerings[index].UpstreamModel = "alternate-raster"
			}
		}
		schema.Providers = append(schema.Providers, entry)
		break
	}
	catalog, err := proxy.NewProviderCatalog(schema)
	if err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		var body struct {
			Model  string
			Format map[string]string `json:"response_format"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		if r.URL.Path != "/alternate" || r.Header.Get("X-Alternate-Key") != "image-key" || r.Header.Get("x-goog-api-key") != "" || body.Model != "alternate-raster" || body.Format["aspect_ratio"] != "3:2" || body.Format["image_size"] != "2K" {
			t.Error("catalog transport or aspect ratio ignored")
		}
		w.WriteHeader(http.StatusGatewayTimeout)
	}))
	t.Cleanup(upstream.Close)
	client, _ := geminiImageClients(t, catalog, providerID, upstream)
	caps, err := client.GetMediaCapabilities(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, operation := range []string{"image.generate", "image.edit"} {
		found := false
		for _, route := range caps.Routes {
			if route.Provider == providerID && route.Model == nanoModel && route.Capability == operation && len(route.Controls) == 6 {
				found = true
			}
		}
		if !found {
			t.Fatalf("missing tenant operation %s", operation)
		}
	}
	intent := imageGenerationTestIntent()
	intent.Provider, intent.Model, intent.Quality, intent.Size = providerID, nanoModel, "auto", "2496x1664"
	accepted, err := client.CreateImageGeneration(t.Context(), "nano-uncertain", intent)
	if err != nil {
		t.Fatal(err)
	}
	result := waitForImageGeneration(t, client, accepted)
	if result.State != proxy.MediaOperationStateUncertain {
		t.Fatalf("uncertain outcome %+v", result)
	}
	replay, err := client.CreateImageGeneration(t.Context(), "nano-uncertain", intent)
	if err != nil || replay.OperationID != accepted.OperationID || calls.Load() != 1 {
		t.Fatalf("replay %+v calls=%d error=%v", replay, calls.Load(), err)
	}
}
