package proxy

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"io"
	"net/http"
	"testing"

	"github.com/tyemirov/llm-proxy/pkg/llmproxycontract"
)

func TestGeminiImageAdapterBoundaries(t *testing.T) {
	fixture, _, request := imageBoundaryFixture(t)
	catalog, err := NewCatalogService(internalShippedProviderCatalog(t).ModelCatalog())
	if err != nil {
		t.Fatal(err)
	}
	offering, err := catalog.ResolveOffering("gemini", "gemini-nano-banana-3")
	if err != nil {
		t.Fatal(err)
	}
	adapter := newImageGenerationAdapter(offering, providerDefinition{}, nil, nil, fixture.service.assets, catalog)
	controls := imageGenerationControls{Surface: "images", Size: "1024x1024", Background: "opaque", OutputCount: 1, OutputFormat: "png", Quality: "auto"}
	request.Controls, _ = json.Marshal(controls)
	request.HTTP.Submission = geminiEdgeDoer(func(*http.Request) (*http.Response, error) {
		t.Fatal("unexpected dispatch")
		return nil, io.ErrUnexpectedEOF
	})
	canvas := image.NewGray(image.Rect(0, 0, 1024, 1024))
	base := imageBoundaryPNG(t, canvas)
	asset, err := fixture.service.assets.upload(fixture.tenant, "image/png", bytes.NewReader(base))
	if err != nil {
		t.Fatal(err)
	}
	if err := writeGeminiHardMask(io.Discard, canvas); err == nil {
		t.Fatal("opaque mask has no editable pixels")
	}
	request.Capability = llmproxycontract.MediaCapabilityImageEdit
	request.Input, _ = json.Marshal(imageGenerationInput{Prompt: "Use both references", ImageAssetIDs: []string{asset.AssetID, asset.AssetID}})
	admission := MediaOperationAdapterRequest{TenantID: request.TenantID, Capability: request.Capability, Input: request.Input, Controls: request.Controls}
	// Each inline occurrence consumes bytes, even when the same asset is reused.
	adapter.limits[imageLimitInputBytes] = 2 * len(base)
	if accepted, err := adapter.Validate(t.Context(), admission); err != nil || len(accepted.InputAssetIDs) != 2 {
		t.Fatalf("references at the aggregate limit were not retained: %v", err)
	}
	adapter.limits[imageLimitInputBytes]--
	if _, err := adapter.Validate(t.Context(), admission); err != errMediaOperationInvalid {
		t.Fatalf("aggregate overflow at admission: %v", err)
	}
	if result := adapter.executeGeminiImage(t.Context(), request, providerDefinition{}, controls); result.State != MediaOperationStateFailed {
		t.Fatal("exceeded aggregate input limit")
	}
	request.Capability = llmproxycontract.MediaCapabilityImageGenerate
	request.Input = json.RawMessage(`{"prompt":"A small oak tree"}`)
	if result := adapter.executeGeminiImage(t.Context(), request, providerDefinition{textEndpointURL: ":invalid"}, controls); result.State != MediaOperationStateFailed {
		t.Fatal("invalid route dispatched")
	}
	if result := adapter.Recover(t.Context(), request); result.State != MediaOperationStateUncertain {
		t.Fatal("replayed synchronous request with unknown outcome")
	}

	for name, change := range map[string]func(*ProviderOffering){
		"pollable": func(o *ProviderOffering) { o.ExecutionLifecycle = string(textExecutionLifecyclePollableResource) },
		"protocol": func(o *ProviderOffering) { o.WireContract = "unknown" },
		"partial":  func(o *ProviderOffering) { o.Controls = o.Controls[1:] },
		"quality":  func(o *ProviderOffering) { o.Controls[0].Values = []string{"max"} },
		"size":     func(o *ProviderOffering) { o.Controls[1].Values = []string{"1536x1024"} },
		"limit":    func(o *ProviderOffering) { o.Limits[2].Value = new(15) },
	} {
		t.Run(name, func(t *testing.T) {
			item, err := catalog.ResolveOffering("gemini", "gemini-nano-banana-3")
			if err != nil {
				t.Fatal(err)
			}
			change(&item)
			if err := validateImageGenerationOffering(item, "gemini"); err == nil {
				t.Fatal("accepted unsupported image operation")
			}
		})
	}
}

func TestGeminiImageResponseBoundaries(t *testing.T) {
	adapter := imageGenerationAdapter{offering: ProviderOffering{WireContract: CatalogProtocolGeminiInteractions}, maximumOutputBytes: 1 << 20, controls: map[string]CatalogControl{imageControlSize: {Kind: CatalogControlEnum, Values: []string{"1024x1024"}}}}
	controls := imageGenerationControls{Size: "1024x1024", OutputFormat: "png", OutputCount: 1}
	opaque := imageBoundaryPNG(t, image.NewGray(image.Rect(0, 0, 1024, 1024)))
	transparent := imageBoundaryPNG(t, image.NewNRGBA(image.Rect(0, 0, 1024, 1024)))
	content := func(data []byte) string {
		return fmt.Sprintf(`{"type":"image","mime_type":"image/png","data":"%s"}`, base64.StdEncoding.EncodeToString(data))
	}
	modelOutput := func(parts string) string {
		return `{"status":"completed","steps":[{"type":"model_output","content":[` + parts + `]}]}`
	}
	for _, test := range []struct{ name, reply, state, reason string }{
		{"malformed", "{", MediaOperationStateFailed, "provider_result_invalid"},
		{"missing status", "{}", MediaOperationStateFailed, "provider_result_invalid"},
		{"unfinished", `{"status":"in_progress"}`, MediaOperationStateUncertain, "provider_outcome_unknown"},
		{"failed", `{"status":"failed"}`, MediaOperationStateFailed, "provider_error"},
		{"conflicting", `{"status":"completed","errors":[{"code":"blocked"}]}`, MediaOperationStateFailed, "provider_result_invalid"},
		{"text only", modelOutput(`{"type":"text","text":"no result"}`), MediaOperationStateFailed, "provider_result_invalid"},
		{"wrong mime", modelOutput(`{"type":"image","mime_type":"image/jpeg","data":"abc"}`), MediaOperationStateFailed, "provider_result_invalid"},
		{"duplicate", modelOutput(content(opaque) + "," + content(opaque)), MediaOperationStateFailed, "provider_result_invalid"},
		{"unexpected alpha", modelOutput(content(transparent)), MediaOperationStateFailed, "provider_result_invalid"},
		{"wrong size", modelOutput(content(imageBoundaryPNG(t, image.NewGray(image.Rect(0, 0, 12, 12))))), MediaOperationStateFailed, "provider_result_invalid"},
	} {
		t.Run(test.name, func(t *testing.T) {
			result := adapter.decodeGeminiImage([]byte(test.reply), controls)
			if result.State != test.state || result.ErrorCode != test.reason || len(result.Outputs) > 0 {
				t.Fatalf("state %s reason %s", result.State, result.ErrorCode)
			}
		})
	}
}
