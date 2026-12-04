package llmproxyapp

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/klauspost/compress/zstd"
	"github.com/tyemirov/llm-proxy/pkg/llmproxysdk"
)

func TestTypeSafeRequestEncodingsPreserveInspectableJSON(t *testing.T) {
	raw := []byte(`{"input":{"asset_id":"fixture"}}`)
	var gzipBytes bytes.Buffer
	writer := gzip.NewWriter(&gzipBytes)
	if _, err := writer.Write(raw); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	encoder, err := zstd.NewWriter(nil)
	if err != nil {
		t.Fatal(err)
	}
	defer encoder.Close()
	for encoding, encoded := range map[string][]byte{
		"identity": raw, "gzip": gzipBytes.Bytes(), "x-gzip": gzipBytes.Bytes(), "zstd": encoder.EncodeAll(raw, nil),
	} {
		input := llmproxysdk.Request{
			ContentType: "application/json", Headers: http.Header{"Content-Encoding": {encoding}}, Body: encoded,
		}
		decoded, err := jsonInput(input, 1024, true)
		if err != nil {
			t.Fatalf("decode %s: %v", encoding, err)
		}
		references, err := inputReferences(llmproxysdk.CreateTenantMediaOperation, input, decoded)
		if err != nil || len(references) != 1 || references[0] != (Reference{Kind: "asset", ID: "fixture"}) {
			t.Fatalf("%s references=%v error=%v", encoding, references, err)
		}
	}
}

func TestApplicationIdempotencyUsesOperationSchemaLimits(t *testing.T) {
	bindings, err := llmproxysdk.Operations()
	if err != nil {
		t.Fatal(err)
	}
	media := bindings[llmproxysdk.CreateTenantMediaOperation]
	native := bindings[llmproxysdk.PostV2Messages]
	if !validIdempotencyKey(media, strings.Repeat("a", 200)) ||
		validIdempotencyKey(media, strings.Repeat("a", 201)) ||
		!validIdempotencyKey(native, strings.Repeat("a", 128)) ||
		validIdempotencyKey(native, strings.Repeat("a", 129)) ||
		validIdempotencyKey(native, "bad key") {
		t.Fatal("application idempotency limits differ from the operation schema")
	}
}

func TestResourceInputSchemasPreserveCanonicalRequests(t *testing.T) {
	const messages = `"messages":[{"role":"user","content":"Test request"}]`
	const structured = `"structured_output":{"schema":{"properties":{"Label":{"const":9007199254740993},"label":{"type":"string"}}}}`
	native := `{` + messages + `,"model":"model",` + structured + `}`
	quote := `{"processing_digest":"` + strings.Repeat("a", 64) + `","intent":{"kind":"native_v2","provider":"openai","request":` + native + `}}`
	bindings, err := llmproxysdk.Operations()
	if err != nil {
		t.Fatal(err)
	}
	for operation, body := range map[llmproxysdk.Operation]string{
		llmproxysdk.PostV2Messages:             native,
		llmproxysdk.CreateChatCompletion:       `{"model":"openai/model",` + messages + `}`,
		llmproxysdk.CreateResponse:             `{"model":"openai/model","input":"Test request"}`,
		llmproxysdk.CreateTenantMediaOperation: `{"capability":"audio.dictionary.create","provider":"elevenlabs","input":{"name":"Names","rules":[{"type":"alias","string_to_replace":"MPR","alias":"Marco Polo Research"}]},"controls":{}}`,
		llmproxysdk.CreateFinancialQuote:       quote,
		llmproxysdk.CreateQuotedExecution:      quote,
	} {
		t.Run(string(operation), func(t *testing.T) {
			request := llmproxysdk.Request{ContentType: "application/json", Body: []byte(body)}
			decoded, err := jsonInput(request, 1024, hasResourceInput(operation))
			if err != nil {
				t.Fatal(err)
			}
			if err := bindings[operation].Request.ValidateJSON(decoded); err != nil {
				t.Fatal(err)
			}
			encoded, err := json.Marshal(decoded)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(body, "9007199254740993") &&
				!bytes.Contains(encoded, []byte(`"Label":{"const":9007199254740993},"label":{"type":"string"}`)) {
				t.Fatalf("caller schema was changed: %s", encoded)
			}
		})
	}
}

func TestVideoGenerationScopesOnlyTheDeclaredGatewayAsset(t *testing.T) {
	const assetID = "ast_00000000000000000000000000000001"
	const mediaBody = `{"capability":"video.generate","provider":"xai","model":"model","input":{"prompt":"Test video","asset_id":"` + assetID + `","metadata":{"asset_id":"business-record"}},"controls":{"previous_operation_id":"provider-job"}}`
	request := llmproxysdk.Request{ContentType: "application/json", Body: []byte(mediaBody)}
	decoded, err := jsonInput(request, 1024, true)
	if err != nil {
		t.Fatal(err)
	}
	references, err := inputReferences(llmproxysdk.CreateTenantMediaOperation, request, decoded)
	if err != nil || len(references) != 1 || references[0] != (Reference{Kind: "asset", ID: assetID}) {
		t.Fatalf("video references=%v error=%v", references, err)
	}
}

func TestTypeSafeCallerStateDoesNotNameGatewayResources(t *testing.T) {
	request := llmproxysdk.Request{ContentType: "application/json", Body: []byte(`{"model":"jev-latest","state":{"request_id":"business-record-7","asset_id":"business-asset"},"questions":{"billing":{"type":"noul","instructions":"Is this a billing request?"}}}`)}
	decoded, err := jsonInput(request, 1024, false)
	if err != nil {
		t.Fatal(err)
	}
	if references, err := inputReferences(llmproxysdk.PostSystemOne, request, decoded); err != nil || len(references) != 0 {
		t.Fatalf("caller-owned TypeSafe state produced resource references: %v error=%v", references, err)
	}
}

func TestGeneratedResourceBindingsUseTrustedOutputProvenance(t *testing.T) {
	body := []byte(`{"avatar_id":"generated-avatar"}`)
	client := testCaller(func(_ context.Context, operation llmproxysdk.Operation, request llmproxysdk.Request) (llmproxysdk.Response, error) {
		if operation != llmproxysdk.DownloadTenantAsset || request.Path["asset_id"] != "output-asset" {
			t.Error("unexpected artifact lookup")
		}
		return llmproxysdk.Response{Status: http.StatusOK, Headers: http.Header{"Content-Type": {"application/json"}}, Body: body}, nil
	})
	resources, err := generatedResources(context.Background(), client, 1024, "avatar.create", []mediaOutput{
		{AssetID: "output-asset", MIMEType: "application/json", SizeBytes: int64(len(body))},
	})
	if err != nil || len(resources) != 1 || resources[0] != (resourceBinding{Kind: "avatar", ID: "generated-avatar"}) {
		t.Fatalf("generated bindings=%v err=%v", resources, err)
	}
	untrusted := llmproxysdk.Response{Status: http.StatusOK, Body: body}
	resources, err = outputResources(context.Background(), client, 1024, llmproxysdk.PostV2Messages, "", untrusted)
	if err != nil || len(resources) > 0 {
		t.Fatalf("native output established resource ownership: bindings=%v err=%v", resources, err)
	}
}

func TestVoicePreviewUsesApplicationRoute(t *testing.T) {
	value, err := scopeVoicePreview("/api/llm", []byte(`{
	   "preview":"/model/v1/voices/voi_fixture/previews/0",
	   "verified_languages":[{"preview":"/model/v1/voices/voi_fixture/previews/1"}]}
	`))
	if err != nil || !strings.Contains(string(value), "/api/llm/model/v1/voices/voi_fixture/previews/0") ||
		!strings.Contains(string(value), "/api/llm/model/v1/voices/voi_fixture/previews/1") {
		t.Fatalf("scoped preview=%s err=%v", value, err)
	}
}

type testCaller func(context.Context, llmproxysdk.Operation, llmproxysdk.Request) (llmproxysdk.Response, error)

func (call testCaller) Call(ctx context.Context, operation llmproxysdk.Operation, input llmproxysdk.Request) (llmproxysdk.Response, error) {
	return call(ctx, operation, input)
}
