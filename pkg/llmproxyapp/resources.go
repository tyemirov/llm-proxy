package llmproxyapp

import (
	"context"
	"encoding/json"
	"errors"
	"mime"
	"net/http"
	"net/url"
	"strings"

	"github.com/tyemirov/llm-proxy/pkg/llmproxycontract"
	"github.com/tyemirov/llm-proxy/pkg/llmproxysdk"
)

func hasResourceInput(operation llmproxysdk.Operation) bool {
	switch operation {
	case llmproxysdk.PostV2Messages, llmproxysdk.CreateChatCompletion, llmproxysdk.CreateResponse,
		llmproxysdk.CreateTenantMediaOperation, llmproxysdk.CreateFinancialQuote, llmproxysdk.CreateQuotedExecution:
		return true
	default:
		return false
	}
}

func inputReferences(operation llmproxysdk.Operation, request llmproxysdk.Request, decodedBody any) ([]Reference, error) {
	seen := make(map[Reference]struct{})
	for name, value := range request.Path {
		addReference(seen, name, value)
	}
	body, _ := decodedBody.(map[string]any)
	switch operation {
	case llmproxysdk.PostV2Messages, llmproxysdk.CreateChatCompletion:
		jsonReferences(seen, body["messages"])
	case llmproxysdk.CreateResponse:
		jsonReferences(seen, body["input"])
	case llmproxysdk.CreateTenantMediaOperation:
		if body["capability"] == llmproxycontract.MediaCapabilityVideoGenerate {
			input, _ := body["input"].(map[string]any)
			assetID, err := llmproxycontract.VideoGenerationAssetID(input)
			if err != nil {
				return nil, err
			}
			addReference(seen, llmproxycontract.VideoGenerationAssetField, assetID)
		} else {
			jsonReferences(seen, body)
		}
	case llmproxysdk.CreateFinancialQuote, llmproxysdk.CreateQuotedExecution:
		intent, _ := body["intent"].(map[string]any)
		if intent["kind"] == "media_operation" {
			jsonReferences(seen, intent["request"])
		} else if intent["kind"] == "native_v2" {
			request, _ := intent["request"].(map[string]any)
			jsonReferences(seen, request["messages"])
		}
	}
	references := make([]Reference, 0, len(seen))
	for reference := range seen {
		references = append(references, reference)
	}
	return references, nil
}

func jsonReferences(seen map[Reference]struct{}, value any) {
	switch node := value.(type) {
	case map[string]any:
		for name, child := range node {
			if name == "schema" || name == "tools" || name == "tool_calls" {
				continue
			}
			switch typed := child.(type) {
			case string:
				addReference(seen, name, typed)
			case []any:
				for _, item := range typed {
					if ref, ok := item.(string); ok {
						addReference(seen, strings.TrimSuffix(name, "s"), ref)
					}
				}
			}
			jsonReferences(seen, child)
		}
	case []any:
		for _, child := range node {
			jsonReferences(seen, child)
		}
	}
}

func addReference(seen map[Reference]struct{}, name string, value string) {
	if value == "" {
		return
	}
	var kind string
	switch {
	case name == "asset_id" || strings.HasSuffix(name, "_asset_id"):
		kind = "asset"
	case name == "operation_id" || strings.HasSuffix(name, "_operation_id"):
		kind = "operation"
	case name == "voice_id", name == "avatar_id", name == "quote_id", name == "request_id", name == "dictionary_id", name == "version_id":
		kind = strings.TrimSuffix(name, "_id")
	}
	if kind != "" {
		seen[Reference{Kind: kind, ID: value}] = struct{}{}
	}
}

type mediaOutput struct {
	AssetID   string `json:"asset_id"`
	MIMEType  string `json:"mime_type"`
	SizeBytes int64  `json:"size_bytes"`
}

func outputResources(ctx context.Context, client Caller, limit int64, operation llmproxysdk.Operation, quoteMode string, response llmproxysdk.Response) ([]resourceBinding, error) {
	if response.Status < http.StatusOK || response.Status >= http.StatusMultipleChoices {
		return nil, nil
	}
	var result struct {
		ID             string        `json:"id"`
		AssetID        string        `json:"asset_id"`
		OperationID    string        `json:"operation_id"`
		RequestID      string        `json:"request_id"`
		ExecutionMode  string        `json:"execution_kind"`
		Capability     string        `json:"capability"`
		State          string        `json:"state"`
		Outputs        []mediaOutput `json:"outputs"`
		PartialOutputs []mediaOutput `json:"partial_outputs"`
	}
	switch operation {
	case llmproxysdk.UploadTenantAsset, llmproxysdk.CreateTenantMediaOperation,
		llmproxysdk.GetTenantMediaOperation, llmproxysdk.CancelTenantMediaOperation,
		llmproxysdk.CreateFinancialQuote, llmproxysdk.GetFinancialQuoteByKey,
		llmproxysdk.GetFinancialQuote, llmproxysdk.ReleaseFinancialQuote,
		llmproxysdk.GetApplicationFinancialRequestByIdempotency, llmproxysdk.GetApplicationFinancialRequest:
	case llmproxysdk.CreateQuotedExecution, llmproxysdk.GetQuotedExecution:
		if quoteMode != "media_operation" {
			return nil, nil
		}
	default:
		return nil, nil
	}
	if err := response.DecodeJSON(&result); err != nil {
		return nil, err
	}
	var resources []resourceBinding
	add := func(kind, id string, mode string) {
		if id != "" {
			resources = append(resources, resourceBinding{Kind: kind, ID: id, Mode: mode})
		}
	}
	switch operation {
	case llmproxysdk.CreateFinancialQuote, llmproxysdk.GetFinancialQuoteByKey,
		llmproxysdk.GetFinancialQuote, llmproxysdk.ReleaseFinancialQuote:
		add("quote", result.ID, result.ExecutionMode)
		add("request", result.RequestID, "")
	case llmproxysdk.GetApplicationFinancialRequestByIdempotency, llmproxysdk.GetApplicationFinancialRequest:
		add("request", result.RequestID, "")
	case llmproxysdk.UploadTenantAsset:
		add("asset", result.AssetID, "")
	default:
		add("operation", result.OperationID, "")
		for _, output := range result.Outputs {
			add("asset", output.AssetID, "")
		}
		for _, output := range result.PartialOutputs {
			add("asset", output.AssetID, "")
		}
		if result.State == "succeeded" {
			derived, err := generatedResources(ctx, client, limit, result.Capability, result.Outputs)
			if err != nil {
				return nil, err
			}
			resources = append(resources, derived...)
		}
	}
	return resources, nil
}

func generatedResources(ctx context.Context, client Caller, limit int64, capability string, outputs []mediaOutput) ([]resourceBinding, error) {
	switch capability {
	case llmproxycontract.MediaCapabilityAvatarCreate, llmproxycontract.MediaCapabilityAudioDictionaryCreate, llmproxycontract.MediaCapabilityAudioVoiceExtract:
	default:
		return nil, nil
	}
	for _, output := range outputs {
		if output.MIMEType != "application/json" {
			continue
		}
		if output.AssetID == "" || output.SizeBytes < 1 || output.SizeBytes > limit {
			return nil, errors.New("invalid generated resource artifact")
		}
		response, err := client.Call(ctx, llmproxysdk.DownloadTenantAsset, llmproxysdk.Request{
			Path: map[string]string{"asset_id": output.AssetID},
		})
		mediaType, _, _ := mime.ParseMediaType(response.Headers.Get("Content-Type"))
		if err != nil || response.Status != http.StatusOK || mediaType != "application/json" || int64(len(response.Body)) != output.SizeBytes {
			return nil, errors.New("cannot confirm generated resource artifact")
		}
		return artifactReferences(capability, response)
	}
	return nil, errors.New("generated resource has no JSON artifact")
}

func artifactReferences(capability string, response llmproxysdk.Response) ([]resourceBinding, error) {
	var output struct {
		AvatarID     string `json:"avatar_id"`
		VoiceID      string `json:"voice_id"`
		DictionaryID string `json:"dictionary_id"`
		VersionID    string `json:"version_id"`
	}
	if err := response.DecodeJSON(&output); err != nil {
		return nil, err
	}
	switch capability {
	case llmproxycontract.MediaCapabilityAvatarCreate:
		if output.AvatarID != "" {
			return []resourceBinding{{Kind: "avatar", ID: output.AvatarID}}, nil
		}
	case llmproxycontract.MediaCapabilityAudioVoiceExtract:
		if output.VoiceID != "" {
			return []resourceBinding{{Kind: "voice", ID: output.VoiceID}}, nil
		}
	case llmproxycontract.MediaCapabilityAudioDictionaryCreate:
		if output.DictionaryID != "" && output.VersionID != "" {
			return []resourceBinding{{Kind: "dictionary", ID: output.DictionaryID}, {Kind: "version", ID: output.VersionID}}, nil
		}
	}
	return nil, errors.New("generated resource identifier is missing")
}

func restrictVoiceList(ctx context.Context, config Config, prefix string, scope Scope, scopeID string, response *llmproxysdk.Response) error {
	var page map[string]json.RawMessage
	if err := response.DecodeJSON(&page); err != nil {
		return err
	}
	var voices []json.RawMessage
	if err := json.Unmarshal(page["voices"], &voices); err != nil {
		return err
	}
	allowed := voices[:0]
	for _, voice := range voices {
		var resource struct {
			ID string `json:"voice_id"`
		}
		if err := json.Unmarshal(voice, &resource); err != nil {
			return err
		}
		_, permitted, err := authorizedResource(ctx, config, scope, scopeID, Reference{Kind: "voice", ID: resource.ID})
		if err != nil {
			return err
		}
		if permitted {
			projected, err := scopeVoicePreview(prefix, voice)
			if err != nil {
				return err
			}
			allowed = append(allowed, projected)
		}
	}
	page["voices"], _ = json.Marshal(allowed)
	response.Body, _ = json.Marshal(page)
	return nil
}

func scopeVoicePreview(prefix string, body []byte) ([]byte, error) {
	var voice map[string]json.RawMessage
	if err := json.Unmarshal(body, &voice); err != nil {
		return nil, err
	}
	var languages []map[string]json.RawMessage
	if data := voice["verified_languages"]; data != nil {
		if err := json.Unmarshal(data, &languages); err != nil {
			return nil, err
		}
	}
	for _, item := range append(languages, voice) {
		data := item["preview"]
		if data == nil || string(data) == "null" {
			continue
		}
		var link string
		if err := json.Unmarshal(data, &link); err != nil {
			return nil, err
		}
		parsed, err := url.Parse(link)
		if err != nil || parsed.Host != "" || parsed.Scheme != "" || parsed.RawQuery != "" ||
			parsed.Fragment != "" || !strings.HasPrefix(parsed.Path, "/model/v1/voices/") || !strings.Contains(parsed.Path, "/previews/") {
			return nil, errors.New("invalid gateway preview resource")
		}
		item["preview"], _ = json.Marshal(prefix + parsed.EscapedPath())
	}
	if voice["verified_languages"] != nil {
		voice["verified_languages"], _ = json.Marshal(languages)
	}
	return json.Marshal(voice)
}
