package proxy

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"io"
	"net/http"
	"slices"
	"strconv"

	"github.com/tyemirov/llm-proxy/pkg/llmproxycontract"
)

const (
	// Keep inline images below the encoded request limit after base64 expansion.
	geminiImageInlineBytes  = 14_000_000
	geminiImageRequestBytes = 20_000_000
	geminiImageSetBytes     = 64 << 20
)

// Gemini Interactions selects an aspect ratio and resolution tier. Only
// advertise sizes that map exactly to its documented raster dimensions.
type geminiImageSize struct {
	Ratio string `json:"aspect_ratio"`
	Tier  string `json:"image_size"`
}

var geminiImageSizes = map[string]geminiImageSize{
	"1024x1024": {"1:1", "1K"}, "2048x2048": {"1:1", "2K"},
	"832x1248": {"2:3", "1K"}, "1664x2496": {"2:3", "2K"},
	"1248x832": {"3:2", "1K"}, "2496x1664": {"3:2", "2K"},
	"864x1152": {"3:4", "1K"}, "1752x2336": {"3:4", "2K"},
	"1152x864": {"4:3", "1K"}, "2336x1752": {"4:3", "2K"},
	"756x1344": {"9:16", "1K"}, "1530x2720": {"9:16", "2K"},
	"1344x756": {"16:9", "1K"}, "2720x1530": {"16:9", "2K"},
}

func validateGeminiImageOffering(offering ProviderOffering, field string) error {
	limits := map[string]struct {
		unit    string
		maximum int
	}{
		imageLimitPrompt: {"characters", 32000}, imageLimitOutput: {"bytes", imageMaximumOutputBytes},
		imageLimitInputs: {"images", 14}, imageLimitInputBytes: {"bytes", geminiImageSetBytes}, imageLimitInputPixels: {"pixels", 16 << 20},
	}
	required := map[string]string{imageControlQuality: "auto", imageControlBackground: "opaque", imageControlFormat: "png", imageControlSurface: "images"}
	if len(offering.Controls) != len(required)+2 || len(offering.Limits) != len(limits) || !slices.Contains(offering.Operations, ModelOperationImageEditing) || offering.ImageRoutes.Editing != offering.Transport || offering.ImageRoutes.Responses != "" {
		return fmt.Errorf("%w: field=%s reason=invalid_gemini_image_route", ErrInvalidModelCatalog, field)
	}
	for _, control := range offering.Controls {
		valid := false
		switch control.ID {
		case imageControlSize:
			valid = control.Kind == CatalogControlEnum
			for _, size := range control.Values {
				_, supported := geminiImageSizes[size]
				valid = valid && supported
			}
		case imageControlCount:
			valid = control.Kind == CatalogControlInteger && *control.Minimum == 1 && *control.Maximum == 1
		default:
			value, ok := required[control.ID]
			valid = ok && control.Kind == CatalogControlEnum && slices.Equal(control.Values, []string{value})
		}
		if control.AccountDependent || !valid {
			return fmt.Errorf("%w: field=%s.controls control=%s reason=unsupported_image_control", ErrInvalidModelCatalog, field, control.ID)
		}
	}
	for _, limit := range offering.Limits {
		bound, ok := limits[limit.ID]
		if !ok || limit.AccountDependent || limit.Unit != bound.unit || *limit.Value > bound.maximum {
			return fmt.Errorf("%w: field=%s.limits limit=%s reason=unsupported_image_limit", ErrInvalidModelCatalog, field, limit.ID)
		}
	}
	return nil
}

// The public edit contract selects transparent pixels. Interactions selects
// white pixels in an opaque binary mask. Never silently threshold soft edges.
func writeGeminiHardMask(writer io.Writer, source image.Image) error {
	bounds := source.Bounds()
	mask := image.NewGray(bounds)
	selected := false
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			_, _, _, alpha := source.At(x, y).RGBA()
			switch alpha {
			case 0:
				mask.Pix[mask.PixOffset(x, y)] = 255
				selected = true
			case 0xffff:
			default:
				return errMediaOperationInvalid
			}
		}
	}
	if !selected {
		return errMediaOperationInvalid
	}
	return png.Encode(writer, mask)
}

type geminiImagePart struct {
	Type        string                  `json:"type"`
	Text        string                  `json:"text,omitempty"`
	MIMEType    string                  `json:"mime_type,omitempty"`
	Data        []byte                  `json:"data,omitempty"`
	URI         string                  `json:"uri,omitempty"`
	Annotations []geminiImageAnnotation `json:"annotations,omitempty"`
}

type geminiImageAnnotation struct {
	Type      string `json:"type"`
	Reference string `json:"reference_type"`
}

type geminiImageFormat struct {
	geminiImageSize
	Type       string `json:"type"`
	MIMEType   string `json:"mime_type"`
	Background string `json:"background"`
}

func geminiOpaque(img image.Image) bool {
	opaque, ok := img.(interface{ Opaque() bool })
	return ok && opaque.Opaque()
}

// Check the identical provider-specific constraints at admission and when
// materializing the retained tenant assets for an accepted operation.
func (adapter *imageGenerationAdapter) geminiEditInputs(ctx context.Context, owner string, input imageGenerationInput, size string) ([]string, []geminiImagePart, error) {
	masked := input.MaskAssetID != ""
	if masked && len(input.ImageAssetIDs) != 1 {
		return nil, nil, errMediaOperationInvalid
	}
	remaining := adapter.limits[imageLimitInputBytes]
	if masked {
		remaining = min(remaining, geminiImageInlineBytes)
	}
	var parts []geminiImagePart
	ids, err := adapter.readEditingInputs(ctx, owner, input, func(index int, data []byte, mime string, decoded image.Image) error {
		if masked && len(data) > geminiImageInlineBytes {
			return errMediaOperationInvalid
		}
		part := geminiImagePart{Type: "image", MIMEType: mime, Data: data}
		switch {
		case masked && index == 0:
			bounds := decoded.Bounds()
			if mime != "image/png" || !geminiOpaque(decoded) || size != strconv.Itoa(bounds.Dx())+"x"+strconv.Itoa(bounds.Dy()) {
				return errMediaOperationInvalid
			}
			part.Annotations = []geminiImageAnnotation{{"image_metadata", "base_image"}}
		case masked:
			var mask bytes.Buffer
			if err := writeGeminiHardMask(&mask, decoded); err != nil {
				return err
			}
			part.Data = mask.Bytes()
			part.Annotations = []geminiImageAnnotation{{"image_metadata", "mask"}}
		}
		remaining -= len(part.Data)
		if remaining < 0 {
			return errMediaOperationInvalid
		}
		parts = append(parts, part)
		return nil
	})
	return ids, parts, err
}

func (adapter *imageGenerationAdapter) executeGeminiImage(ctx context.Context, request MediaOperationExecutionRequest, provider providerDefinition, controls imageGenerationControls) MediaOperationExecutionResult {
	var input imageGenerationInput
	_ = json.Unmarshal(request.Input, &input)
	var parts []geminiImagePart
	failure := MediaOperationExecutionResult{State: MediaOperationStateFailed, ErrorCode: errMediaOperationInvalid.Error()}
	if request.Capability == llmproxycontract.MediaCapabilityImageEdit {
		var err error
		_, parts, err = adapter.geminiEditInputs(ctx, request.TenantID, input, controls.Size)
		if err != nil {
			return failure
		}
	}
	var total int
	for _, part := range parts {
		total += len(part.Data)
	}
	if total > geminiImageInlineBytes {
		if err := request.HTTP.filePreparation.stage(ctx, provider, parts); err != nil {
			return MediaOperationExecutionResult{State: MediaOperationStateFailed, ErrorCode: llmproxycontract.ErrorCodeMediaOperationUnavailable}
		}
	}
	parts = append(parts, geminiImagePart{Type: geminiInteractionContentText, Text: input.Prompt})
	payload, _ := json.Marshal(struct {
		Model      string            `json:"model"`
		Store      bool              `json:"store"`
		Input      []geminiImagePart `json:"input"`
		Modalities []string          `json:"response_modalities"`
		Format     geminiImageFormat `json:"response_format"`
	}{
		Model: adapter.offering.ProviderModel, Store: false, Input: parts, Modalities: []string{"text", "image"},
		Format: geminiImageFormat{geminiImageSizes[controls.Size], "image", "image/png", controls.Background},
	})
	providerRequest, err := http.NewRequestWithContext(ctx, provider.activeTransport.endpoint.Method, provider.textEndpointURL, bytes.NewReader(payload))
	if err != nil || len(payload) > geminiImageRequestBytes {
		return failure
	}
	providerRequest.Header.Set("Content-Type", "application/json")
	return adapter.submitImage(request, provider, controls, providerRequest)
}

// Stage the entire ordered set before the single Interactions submission.
// Only a validated receipt can supply a URI or a cleanup target.
func (client *geminiInteractionsClient) stageGeminiImageParts(ctx context.Context, baseURL string, parts []geminiImagePart) ([]geminiUploadedFile, error) {
	files := make([]geminiUploadedFile, 0, len(parts))
	for index, part := range parts {
		attachment := inlineMessageMedia(messageMediaTypeImage, part.MIMEType, part.Data)
		file, err := client.uploadGeminiFile(ctx, "", baseURL, &attachment)
		if file.name != "" {
			files = append(files, file)
		}
		if err != nil {
			return files, err
		}
		parts[index].URI = file.uri
		parts[index].Data = nil
	}
	return files, nil
}

func (adapter *imageGenerationAdapter) decodeGeminiImage(encoded []byte, controls imageGenerationControls) MediaOperationExecutionResult {
	invalid := MediaOperationExecutionResult{State: MediaOperationStateFailed, ErrorCode: "provider_result_invalid"}
	var result geminiInteractionResponse
	if json.Unmarshal(encoded, &result) != nil || result.Status == "" {
		return invalid
	}
	switch result.Status {
	case statusCompleted:
		if len(result.Errors) > 0 {
			return invalid
		}
	case statusFailed, statusCancelled, statusIncomplete, geminiInteractionStatusRequiresAction:
		return MediaOperationExecutionResult{State: MediaOperationStateFailed, ErrorCode: "provider_error"}
	default:
		return imageGenerationUncertain()
	}
	var imageData string
	for _, step := range result.Steps {
		if step.Type != geminiInteractionStepModelOutput {
			continue
		}
		for _, part := range step.Content {
			if part.Type != "image" {
				continue
			}
			if imageData != "" || part.Data == "" || part.MIMEType != "image/png" {
				return invalid
			}
			imageData = part.Data
		}
	}
	output, err := adapter.decodeImage(imageData, controls)
	if err != nil {
		return invalid
	}
	return MediaOperationExecutionResult{State: MediaOperationStateSucceeded, Outputs: []MediaOperationOutput{output}}
}
