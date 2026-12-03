package llmproxyapp

import (
	"bytes"
	"compress/gzip"
	"context"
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
		decoded, err := jsonInput(input, 1024)
		if err != nil {
			t.Fatalf("decode %s: %v", encoding, err)
		}
		references := inputReferences(llmproxysdk.CreateTenantMediaOperation, input, decoded)
		if len(references) != 1 || references[0] != (Reference{Kind: "asset", ID: "fixture"}) {
			t.Fatalf("%s references=%v", encoding, references)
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

func TestTypeSafeCallerStateDoesNotNameGatewayResources(t *testing.T) {
	request := llmproxysdk.Request{ContentType: "application/json", Body: []byte(`{"model":"jev-latest","state":{"request_id":"business-record-7","asset_id":"business-asset"},"questions":{"billing":{"type":"noul","instructions":"Is this a billing request?"}}}`)}
	decoded, err := jsonInput(request, 1024)
	if err != nil {
		t.Fatal(err)
	}
	if references := inputReferences(llmproxysdk.PostSystemOne, request, decoded); len(references) != 0 {
		t.Fatalf("caller-owned TypeSafe state produced resource references: %v", references)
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
