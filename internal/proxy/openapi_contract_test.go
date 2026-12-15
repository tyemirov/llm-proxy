package proxy_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/tyemirov/llm-proxy/internal/testhttp"
	"gopkg.in/yaml.v3"

	"github.com/gin-gonic/gin"

	"github.com/tyemirov/llm-proxy/internal/openapitest"
	"github.com/tyemirov/llm-proxy/internal/proxy"
	"github.com/tyemirov/llm-proxy/internal/testfixtures"
	"github.com/tyemirov/llm-proxy/pkg/llmproxycontract"
	"github.com/tyemirov/utils/billing"
)

const openAPIPaddleEventsPath = "/api/payments/paddle/events"

func TestOpenAPIContractMatchesRegisteredOwnedRoutes(t *testing.T) {
	contract, loadError := openapitest.Load(filepath.Join("..", "..", openapitest.CanonicalDocumentPath))
	if loadError != nil {
		t.Fatalf("load canonical OpenAPI contract: %v", loadError)
	}
	serverURLs, serverURLError := contract.ServerURLs()
	if serverURLError != nil {
		t.Fatalf("OpenAPI server URLs: %v", serverURLError)
	}
	if !reflect.DeepEqual(serverURLs, []string{"https://llm-proxy-api.mprlab.com"}) {
		t.Fatalf("OpenAPI server URLs=%v", serverURLs)
	}
	documentedProtocolMethods, protocolMethodsError := contract.ProtocolMethods()
	if protocolMethodsError != nil {
		t.Fatalf("OpenAPI protocol methods: %v", protocolMethodsError)
	}

	processor := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		t.Errorf("route inventory contacted the processor: %s %s", request.Method, request.URL.Path)
		writer.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(processor.Close)
	handler := newManagementRouter(t, proxy.Configuration{Payments: &proxy.PaymentConfiguration{
		Environment: "sandbox", CheckoutURL: "https://checkout.example/app/", ClientToken: "test_openapi", ProcessorAccountID: "openapi-account", SupplierID: "openapi-supplier",
		APIKey: "openapi-fixture-key", APIBaseURL: processor.URL, WebhookSecret: "openapi-fixture-secret",
		Offers: []proxy.PaymentOfferConfiguration{{Code: "five", PriceID: "pri_01hv8x2axb33yr5y238zfwcn5p", FundingCents: 500}},
	}})
	router, ok := handler.(*gin.Engine)
	if !ok {
		t.Fatalf("management router type=%T want *gin.Engine", handler)
	}
	actualOperations := make([]openapitest.OperationKey, 0)
	for _, route := range router.Routes() {
		if _, protocolOnly := documentedProtocolMethods[route.Method]; protocolOnly {
			continue
		}
		actualOperations = append(actualOperations, openapitest.OperationKey{
			Method: route.Method,
			Path:   openAPIPath(route.Path),
		})
	}
	sort.Slice(actualOperations, func(leftIndex int, rightIndex int) bool {
		if actualOperations[leftIndex].Path == actualOperations[rightIndex].Path {
			return actualOperations[leftIndex].Method < actualOperations[rightIndex].Method
		}
		return actualOperations[leftIndex].Path < actualOperations[rightIndex].Path
	})
	documentedOperations, operationsError := contract.Operations()
	if operationsError != nil {
		t.Fatalf("OpenAPI operations: %v", operationsError)
	}
	if !reflect.DeepEqual(actualOperations, documentedOperations) {
		t.Fatalf("registered operations=%v documented operations=%v", actualOperations, documentedOperations)
	}

	if _, optionsDocumentedAsOperation := documentedProtocolMethods[http.MethodOptions]; !optionsDocumentedAsOperation {
		t.Fatalf("registered OPTIONS handlers are not documented as protocol handling")
	}
}

func TestOpenAPIContractDocumentsActualAuthenticationBoundaries(t *testing.T) {
	contract, loadError := openapitest.Load(filepath.Join("..", "..", openapitest.CanonicalDocumentPath))
	if loadError != nil {
		t.Fatalf("load canonical OpenAPI contract: %v", loadError)
	}

	tenantClientKey, tenantClientKeyError := contract.SecurityScheme("TenantBearerKey")
	if tenantClientKeyError != nil {
		t.Fatalf("TenantClientKey security scheme: %v", tenantClientKeyError)
	}
	if tenantClientKey != (openapitest.SecurityScheme{Type: "http", Scheme: "bearer"}) {
		t.Fatalf("TenantClientKey=%+v", tenantClientKey)
	}
	anthropicTenantKey, anthropicTenantKeyError := contract.SecurityScheme("AnthropicTenantKey")
	if anthropicTenantKeyError != nil {
		t.Fatalf("AnthropicTenantKey security scheme: %v", anthropicTenantKeyError)
	}
	if anthropicTenantKey != (openapitest.SecurityScheme{Type: "apiKey", In: "header", Name: "x-api-key"}) {
		t.Fatalf("AnthropicTenantKey=%+v", anthropicTenantKey)
	}

	tauthSession, tauthSessionError := contract.SecurityScheme("TAuthSession")
	if tauthSessionError != nil {
		t.Fatalf("TAuthSession security scheme: %v", tauthSessionError)
	}
	if tauthSession != (openapitest.SecurityScheme{Type: "apiKey", In: "cookie", Name: "app_session_llm_proxy"}) {
		t.Fatalf("TAuthSession=%+v", tauthSession)
	}
	paddleSignature, paddleSignatureError := contract.SecurityScheme("PaddleSignature")
	if paddleSignatureError != nil {
		t.Fatalf("PaddleSignature security scheme: %v", paddleSignatureError)
	}
	if paddleSignature != (openapitest.SecurityScheme{Type: "apiKey", In: "header", Name: billing.PaddleWebhookSignatureHeaderName}) {
		t.Fatalf("PaddleSignature=%+v", paddleSignature)
	}

	operations, operationsError := contract.Operations()
	if operationsError != nil {
		t.Fatalf("OpenAPI operations: %v", operationsError)
	}
	for _, operation := range operations {
		expectedSecurity := [][]string{{"TAuthSession"}}
		switch operation.Path {
		case openAPIPaddleEventsPath:
			expectedSecurity = [][]string{{"PaddleSignature"}}
		case "/mcp":
			expectedSecurity = [][]string{{"MCPAccessToken"}}
		case "/.well-known/oauth-protected-resource/mcp":
			expectedSecurity = [][]string{}
		case anthropicClientPath:
			expectedSecurity = [][]string{{"AnthropicTenantKey"}, {"TenantBearerKey"}}
		case "/", "/v2", llmproxycontract.TenantIdentityPath, "/v2/requests", "/dictate":
			expectedSecurity = [][]string{{"TenantBearerKey"}}
		case "/v1/chat/completions", "/v1/responses", "/v1/models", "/v1/audio/transcriptions", llmproxycontract.SystemOnePath, llmproxycontract.AssetPath, "/model/v1/assets/{asset_id}", "/model/v1/assets/{asset_id}/content", llmproxycontract.MediaCapabilitiesPath, llmproxycontract.FinancialRequestsPath, llmproxycontract.FinancialRequestsPath + "/{request_id}", llmproxycontract.FinancialQuotesPath, llmproxycontract.FinancialQuotesPath + "/{quote_id}", llmproxycontract.FinancialQuotesPath + "/{quote_id}/executions", llmproxycontract.MediaOperationsPath, "/model/v1/operations/{operation_id}", "/model/v1/operations/{operation_id}/cancellation", llmproxycontract.MediaVoicesPath, "/model/v1/voices/{voice_id}", "/model/v1/voices/{voice_id}/previews/{preview}", llmproxycontract.ProviderDiagnosticsPath + "/{provider}", llmproxycontract.ProviderResourcesPath + "/{provider}/{kind}":
			expectedSecurity = [][]string{{"TenantBearerKey"}}
		case "/healthz", proxy.ManagementConfigUIPath, proxy.PublicCapabilitiesPath:
			expectedSecurity = [][]string{}
		}
		actualSecurity, securityError := contract.SecurityRequirements(operation.Path, operation.Method)
		if securityError != nil {
			t.Fatalf("%s %s security: %v", operation.Method, operation.Path, securityError)
		}
		if !reflect.DeepEqual(actualSecurity, expectedSecurity) {
			t.Fatalf("%s %s security=%v want=%v", operation.Method, operation.Path, actualSecurity, expectedSecurity)
		}
	}
}

func TestOpenAPIContractValidatesAnthropicEventSequence(t *testing.T) {
	contract, err := openapitest.Load(filepath.Join("..", "..", openapitest.CanonicalDocumentPath))
	if err != nil {
		t.Fatalf("load canonical OpenAPI contract: %v", err)
	}
	headers := http.Header{}
	headers.Set("Content-Type", "text/event-stream")
	headers.Set("Cache-Control", "no-store")
	headers.Set("Vary", "X-Api-Key, Authorization")
	headers.Set("Request-Id", "proxy-current")
	headers.Set("X-Request-Id", "proxy-current")
	headers.Set(llmproxycontract.HeaderRequestID, "proxy-current")
	headers.Set(llmproxycontract.HeaderRequestTimeoutSeconds, "60")
	frame := func(event, fields string) string {
		return "event: " + event + "\ndata: " + `{"type":"` + event + `"` + fields + "}\n\n"
	}
	start := frame("message_start", `,"message":{"id":"msg_fixture","type":"message","role":"assistant","model":"provider/model","content":[],"stop_reason":null,"stop_sequence":null,"usage":{"input_tokens":2,"output_tokens":0}}`)
	blockStart := frame("content_block_start", `,"index":0,"content_block":{"type":"text","text":""}`)
	blockDelta := frame("content_block_delta", `,"index":0,"delta":{"type":"text_delta","text":"answer"}`)
	blockStop := frame("content_block_stop", `,"index":0`)
	block := blockStart + blockDelta + blockStop
	toolStart := frame("content_block_start", `,"index":1,"content_block":{"type":"tool_use","id":"call_fixture","name":"lookup","input":{}}`)
	toolDelta := frame("content_block_delta", `,"index":1,"delta":{"type":"input_json_delta","partial_json":"{}"}`)
	toolStop := frame("content_block_stop", `,"index":1`)
	toolBlock := toolStart + toolDelta + toolStop
	delta := frame("message_delta", `,"delta":{"stop_reason":"max_tokens","stop_sequence":null},"usage":{"output_tokens":3}`)
	stop := frame("message_stop", "")
	failed := frame("error", `,"error":{"type":"api_error","message":"Fixture failure"}`)
	for _, scenario := range []struct {
		name   string
		stream string
		valid  bool
	}{
		{"completed without content", start + delta + stop, true},
		{"completed with content", start + blockStart + blockDelta + blockDelta + blockStop + toolBlock + delta + stop, true},
		{"failed after start", start + "\n\n" + failed, true},
		{"failed before start event", failed, true},
		{"failed during content", start + blockStart + blockDelta + failed, true},
		{"event type mismatch", start + strings.Replace(failed, "event: error", "event: message_stop", 1), false},
		{"event after a failure", start + failed + stop, false},
		{"stop without a start", stop, false},
		{"stop before final usage", start + block + stop, false},
		{"orphan delta", start + blockDelta + delta + stop, false},
		{"orphan stop", start + blockStop + delta + stop, false},
		{"block starts out of order", start + toolBlock + delta + stop, false},
		{"second start inside a block", start + blockStart + block + delta + stop, false},
		{"wrong delta index", start + blockStart + strings.Replace(blockDelta, `"index":0`, `"index":1`, 1) + blockStop + delta + stop, false},
		{"wrong stop index", start + blockStart + blockDelta + strings.Replace(blockStop, `"index":0`, `"index":1`, 1) + delta + stop, false},
		{"tool delta in text block", start + blockStart + strings.Replace(toolDelta, `"index":1`, `"index":0`, 1) + blockStop + delta + stop, false},
		{"text delta in tool block", start + block + toolStart + strings.Replace(blockDelta, `"index":0`, `"index":1`, 1) + toolStop + delta + stop, false},
		{"block without a delta", start + blockStart + blockStop + delta + stop, false},
		{"final usage inside a block", start + blockStart + blockDelta + delta + stop, false},
		{"block after final usage", start + delta + block + stop, false},
		{"duplicate start", start + start + delta + stop, false},
		{"duplicate final usage", start + delta + delta + stop, false},
		{"event after completion", start + delta + stop + failed, false},
		{"stream without a terminal event", start, false},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			err := contract.ValidateResponse(anthropicClientPath, http.MethodPost, http.StatusOK, headers, []byte(scenario.stream))
			if scenario.valid != (err == nil) {
				t.Fatalf("Anthropic stream validation: %v", err)
			}
		})
	}
}

func TestOpenAPIContractDistinguishesStructuredStatusRateLimits(t *testing.T) {
	contract, err := openapitest.Load(filepath.Join("..", "..", openapitest.CanonicalDocumentPath))
	if err != nil {
		t.Fatalf("load canonical OpenAPI contract: %v", err)
	}
	ingress := http.Header{"Retry-After": {"120"}}
	ingressWithState := ingress.Clone()
	ingressWithState.Set(llmproxycontract.HeaderStructuredRequestState, "failed")
	terminal := http.Header{"Cache-Control": {"no-store"}, "Content-Type": {"application/json; charset=utf-8"}}
	terminal.Set(llmproxycontract.HeaderStructuredRequestState, "failed")
	terminalWithoutState := terminal.Clone()
	terminalWithoutState.Del(llmproxycontract.HeaderStructuredRequestState)
	terminalWithRetry := terminal.Clone()
	terminalWithRetry.Set("Retry-After", "120")
	const failureBody = `{"error":{"code":"` + llmproxycontract.ErrorCodeStructuredRequestFailed +
		`","state":"failed","cause":"` + llmproxycontract.ErrorCodeProviderRateLimited + `","proxy_request_id":"proxy-existing"}}`

	for _, example := range []struct {
		name    string
		status  int
		headers http.Header
		body    string
		valid   bool
	}{
		{"ingress delay", http.StatusTooManyRequests, ingress, "", true},
		{"ingress without a delay", http.StatusTooManyRequests, http.Header{}, "", false},
		{"empty failure claiming durable state", http.StatusTooManyRequests, ingressWithState, "", false},
		{"terminal provider rate limit", http.StatusTooManyRequests, terminal, failureBody, true},
		{"terminal body without state header", http.StatusTooManyRequests, terminalWithoutState, failureBody, false},
		{"malformed nonempty body with retry header", http.StatusTooManyRequests, terminalWithRetry, "{", false},
		{"empty ordinary response with retry header", http.StatusBadGateway, terminalWithRetry, "", false},
	} {
		t.Run(example.name, func(t *testing.T) {
			err := contract.ValidateResponse(llmproxycontract.StructuredRequestPath, http.MethodGet, example.status, example.headers, []byte(example.body))
			if example.valid != (err == nil) {
				t.Fatalf("HTTP %d validation: %v", example.status, err)
			}
		})
	}
}

func TestOpenAPIContractEnforcesCanonicalWebSearchQuery(t *testing.T) {
	contract, loadError := openapitest.Load(filepath.Join("..", "..", openapitest.CanonicalDocumentPath))
	if loadError != nil {
		t.Fatalf("load canonical OpenAPI contract: %v", loadError)
	}

	for _, rawValue := range []string{"true", "false"} {
		request := testhttp.BearerRequest(http.MethodGet, "/?prompt=contract&web_search="+url.QueryEscape(rawValue), nil, "contract-test-key")
		if validationError := contract.ValidateRequest("/", request.Method, request, nil); validationError != nil {
			t.Fatalf("web_search=%q rejected: %v", rawValue, validationError)
		}
	}

	for _, rawValue := range []string{"", "1", "0", "t", "f", "y", "n", "yes", "no", "TRUE", "FALSE"} {
		request := testhttp.BearerRequest(http.MethodGet, "/?prompt=contract&web_search="+url.QueryEscape(rawValue), nil, "contract-test-key")
		if validationError := contract.ValidateRequest("/", request.Method, request, nil); validationError == nil {
			t.Fatalf("web_search=%q accepted", rawValue)
		}
	}
}

func TestOpenAPIContractEnforcesV2MediaRelationships(t *testing.T) {
	contract, loadError := openapitest.Load(filepath.Join("..", "..", openapitest.CanonicalDocumentPath))
	if loadError != nil {
		t.Fatalf("load canonical OpenAPI contract: %v", loadError)
	}

	testCases := []struct {
		name      string
		body      string
		wantValid bool
	}{
		{
			name:      "user image attachment",
			body:      `{"messages":[{"role":"user","content":"Describe the image.","attachments":[{"type":"image","mime_type":"image/png","data":"YQ=="}]}]}`,
			wantValid: true,
		},
		{
			name:      "user audio attachment",
			body:      `{"messages":[{"role":"user","content":"Transcribe the audio.","attachments":[{"type":"audio","mime_type":"audio/wav","data":"YQ=="}]}]}`,
			wantValid: true,
		},
		{
			name:      "user image asset attachment",
			body:      `{"messages":[{"role":"user","content":"Describe the image.","attachments":[{"type":"image","mime_type":"image/png","asset_id":"ast_0123456789abcdef0123456789abcdef"}]}]}`,
			wantValid: true,
		},
		{
			name:      "user audio asset attachment",
			body:      `{"messages":[{"role":"user","content":"Transcribe the audio.","attachments":[{"type":"audio","mime_type":"audio/wav","asset_id":"ast_0123456789abcdef0123456789abcdef"}]}]}`,
			wantValid: true,
		},
		{
			name: "mixed-case image and audio inline and stored",
			body: `{"messages":[{"role":"user","content":"Inspect.","attachments":[
				{"type":"image","mime_type":"IMAGE/PNG","data":"YQ=="},
				{"type":"image","mime_type":"Image/JpEg","data":"YQ=="},
				{"type":"image","mime_type":"ImAgE/WeBp","asset_id":"ast_0123456789abcdef0123456789abcdef"},
				{"type":"audio","mime_type":"Audio/MP4","data":"YQ=="},
				{"type":"audio","mime_type":"AUDIO/MPEG","data":"YQ=="},
				{"type":"audio","mime_type":"Audio/Wav","data":"YQ=="},
				{"type":"audio","mime_type":"AUDIO/M4a","asset_id":"ast_fedcba9876543210fedcba9876543210"}
			]}]}`,
			wantValid: true,
		},
		{
			name: "unsupported mixed-case image type",
			body: `{"messages":[{"role":"user","content":"Inspect.","attachments":[{"type":"image","mime_type":"Image/GIF","data":"YQ=="}]}]}`,
		},
		{
			name: "audio attachment with a parameter",
			body: `{"messages":[{"role":"user","content":"Inspect.","attachments":[{"type":"audio","mime_type":"Audio/MP4; codecs=aac","data":"YQ=="}]}]}`,
		},
		{
			name: "audio asset with mixed-case image type",
			body: `{"messages":[{"role":"user","content":"Inspect.","attachments":[{"type":"audio","mime_type":"IMAGE/PNG","asset_id":"ast_0123456789abcdef0123456789abcdef"}]}]}`,
		},
		{
			name: "non-ASCII spelling is not a supported type",
			body: `{"messages":[{"role":"user","content":"Inspect.","attachments":[{"type":"image","mime_type":"\u0130mage/png","data":"YQ=="}]}]}`,
		},
		{
			name:      "assistant text",
			body:      `{"messages":[{"role":"assistant","content":"Text only."}]}`,
			wantValid: true,
		},
		{
			name: "image type with audio MIME",
			body: `{"messages":[{"role":"user","content":"Reject mismatched media.","attachments":[{"type":"image","mime_type":"audio/wav","data":"YQ=="}]}]}`,
		},
		{
			name: "obsolete hash field",
			body: `{"messages":[{"role":"user","content":"Reject obsolete media.","attachments":[{"type":"image","mime_type":"image/png","data":"YQ==","sha256":"ca978112ca1bbdcafac231b39a23dc4da786eff8147c4e72b9807785afee48bb"}]}]}`,
		},
		{
			name: "system attachment",
			body: `{"messages":[{"role":"system","content":"Reject attached system media.","attachments":[{"type":"image","mime_type":"image/png","data":"YQ=="}]}]}`,
		},
		{
			name: "attachment with data and asset id",
			body: `{"messages":[{"role":"user","content":"Reject conflicting media.","attachments":[{"type":"image","mime_type":"image/png","data":"YQ==","asset_id":"ast_0123456789abcdef0123456789abcdef"}]}]}`,
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			body := []byte(testCase.body)
			request := testhttp.BearerRequest(http.MethodPost, "/v2", bytes.NewReader(body), "contract-test-key")
			request.Header.Set("Content-Type", "application/json")
			validationError := contract.ValidateRequest("/v2", request.Method, request, body)
			if testCase.wantValid && validationError != nil {
				t.Fatalf("valid request rejected: %v", validationError)
			}
			if !testCase.wantValid && validationError == nil {
				t.Fatal("invalid request accepted")
			}
		})
	}
}

func TestImageGenerationOpenAPIMatchesPublicControls(t *testing.T) {
	contract, err := openapitest.Load(filepath.Join("..", "..", openapitest.CanonicalDocumentPath))
	if err != nil {
		t.Fatal(err)
	}
	for _, scenario := range []struct {
		name     string
		controls string
		valid    bool
	}{
		{"png", `{"surface":"images","quality":"low","size":"1024x1024","background":"opaque","output_format":"png","output_count":2}`, true},
		{"jpeg zero", `{"surface":"images","quality":"high","size":"auto","background":"auto","output_format":"jpeg","output_compression":0,"output_count":1}`, true},
		{"webp transparent", `{"surface":"images","quality":"medium","size":"1536x1024","background":"transparent","output_format":"webp","output_compression":100,"output_count":1}`, true},
		{"png compression", `{"surface":"images","quality":"low","size":"1024x1024","background":"opaque","output_format":"png","output_compression":0,"output_count":1}`, false},
		{"missing compression", `{"surface":"images","quality":"low","size":"1024x1024","background":"opaque","output_format":"jpeg","output_count":1}`, false},
		{"jpeg transparency", `{"surface":"images","quality":"low","size":"auto","background":"transparent","output_format":"jpeg","output_compression":80,"output_count":1}`, false},
		{"missing controls", `{}`, false},
		{"unknown control", `{"surface":"images","quality":"low","size":"auto","background":"opaque","output_format":"png","output_count":1,"seed":1}`, false},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			body := []byte(`{"capability":"image.generate","provider":"openai","model":"gpt-image-2","input":{"prompt":"A small lighthouse"},"controls":` + scenario.controls + `}`)
			request := httptest.NewRequest(http.MethodPost, llmproxycontract.MediaOperationsPath, bytes.NewReader(body))
			request.Header.Set("Content-Type", "application/json")
			request.Header.Set("Idempotency-Key", "openapi-image")
			err := contract.ValidateRequest(llmproxycontract.MediaOperationsPath, request.Method, request, body)
			if (err == nil) != scenario.valid {
				t.Fatalf("valid=%v error=%v", scenario.valid, err)
			}
		})
	}
}

func TestImageGenerationEditingOpenAPIAcceptsOnlyAssetReferences(t *testing.T) {
	contract, err := openapitest.Load(filepath.Join("..", "..", openapitest.CanonicalDocumentPath))
	if err != nil {
		t.Fatal(err)
	}
	const assetID = "ast_0123456789abcdef0123456789abcdef"
	for _, scenario := range []struct {
		name, input string
		valid       bool
	}{
		{"ordered images", `{"prompt":"Edit","image_asset_ids":["` + assetID + `","` + assetID + `"]}`, true},
		{"mask", `{"prompt":"Edit","image_asset_ids":["` + assetID + `"],"mask_asset_id":"` + assetID + `"}`, true},
		{"no images", `{"prompt":"Edit","image_asset_ids":[]}`, false},
		{"native file", `{"prompt":"Edit","image_asset_ids":["file_native"]}`, false},
		{"external URL", `{"prompt":"Edit","image_asset_ids":["https://example.com/image.png"]}`, false},
		{"provider field", `{"prompt":"Edit","image_asset_ids":["` + assetID + `"],"image_url":"https://example.com/image.png"}`, false},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			body := []byte(`{"capability":"image.edit","provider":"openai","model":"gpt-image-2","input":` + scenario.input + `,"controls":{"surface":"images","quality":"low","size":"auto","background":"opaque","output_format":"png","output_count":1}}`)
			request := httptest.NewRequest(http.MethodPost, llmproxycontract.MediaOperationsPath, bytes.NewReader(body))
			request.Header.Set("Content-Type", "application/json")
			request.Header.Set("Idempotency-Key", "openapi-image-edit")
			err := contract.ValidateRequest(llmproxycontract.MediaOperationsPath, request.Method, request, body)
			if (err == nil) != scenario.valid {
				t.Fatalf("valid=%v error=%v", scenario.valid, err)
			}
		})
	}
}

func TestImageGenerationStreamingOpenAPIControls(t *testing.T) {
	contract, err := openapitest.Load(filepath.Join("..", "..", openapitest.CanonicalDocumentPath))
	if err != nil {
		t.Fatal(err)
	}
	for _, scenario := range []struct {
		name, controls string
		valid          bool
	}{
		{"previews", `"output_count":1,"stream":true,"partial_images":3`, true},
		{"final event only", `"output_count":1,"stream":true,"partial_images":0`, true},
		{"non streaming", `"output_count":2,"stream":false,"partial_images":0`, true},
		{"too many previews", `"output_count":1,"stream":true,"partial_images":4`, false},
		{"negative previews", `"output_count":1,"stream":true,"partial_images":-1`, false},
		{"ambiguous outputs", `"output_count":2,"stream":true,"partial_images":3`, false},
		{"no stream", `"output_count":1,"partial_images":1`, false},
		{"disabled stream", `"output_count":1,"stream":false,"partial_images":1`, false},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			body := []byte(`{"capability":"image.generate","provider":"openai","model":"gpt-image-2","input":{"prompt":"Preview"},"controls":{"surface":"images","quality":"low","size":"auto","background":"opaque","output_format":"png",` + scenario.controls + `}}`)
			request := httptest.NewRequest(http.MethodPost, llmproxycontract.MediaOperationsPath, bytes.NewReader(body))
			request.Header.Set("Content-Type", "application/json")
			request.Header.Set("Idempotency-Key", "openapi-stream")
			err := contract.ValidateRequest(llmproxycontract.MediaOperationsPath, request.Method, request, body)
			if (err == nil) != scenario.valid {
				t.Fatalf("valid=%v error=%v", scenario.valid, err)
			}
		})
	}
}

func TestOpenAPIContractEnforcesExactDictatorMediaOperations(t *testing.T) {
	contract, loadError := openapitest.Load(filepath.Join("..", "..", openapitest.CanonicalDocumentPath))
	if loadError != nil {
		t.Fatalf("load canonical OpenAPI contract: %v", loadError)
	}
	const assetID = "ast_0123456789abcdef0123456789abcdef"
	const voiceID = "voi_0123456789abcdef0123456789abcdef"
	for _, operation := range []struct {
		capability                       string
		input, controls, invalidControls map[string]any
	}{
		{
			capability:      "audio.transcribe",
			input:           map[string]any{"audio_asset_id": assetID},
			controls:        map[string]any{"detect_language": true},
			invalidControls: map[string]any{},
		},
		{
			capability:      "audio.diarize",
			input:           map[string]any{"audio_asset_id": assetID},
			controls:        map[string]any{"language": "en-US", "model_size": "large-v3", "utterance_gap_seconds": 0.4},
			invalidControls: map[string]any{"language": "en-US", "detect_language": true},
		},
		{
			capability:      "audio.align",
			input:           map[string]any{"audio_asset_id": assetID, "transcript": "Aligned words."},
			controls:        map[string]any{"language": "en-US", "remove_punctuation": true},
			invalidControls: map[string]any{"detect_language": true},
		},
		{
			capability:      "subtitles.create",
			input:           map[string]any{"audio_asset_id": assetID, "transcript": "Subtitle words."},
			controls:        map[string]any{"language": "en-US", "granularity": "sentence", "group_size": 2},
			invalidControls: map[string]any{"language": "en-US", "granularity": "sentence", "group_size": 0},
		},
		{
			capability:      "audio.speech.generate",
			input:           map[string]any{"text": "Speak this.", "voice_id": voiceID},
			controls:        map[string]any{"language": "en-US", "text_format": "plain", "sample_rate_hz": 48000, "include_timeline": true, "max_duration_seconds": 30},
			invalidControls: map[string]any{"language": "en-US", "text_format": "plain", "sample_rate_hz": 48000, "model_size": "large"},
		},
		{
			capability:      "audio.voice.extract",
			input:           map[string]any{"audio_asset_id": assetID, "transcript": "Reference words.", "display_name": "Narrator", "language": "en-US"},
			controls:        map[string]any{"model_size": "large-v3"},
			invalidControls: map[string]any{"duration_seconds": 0},
		},
	} {
		t.Run(operation.capability, func(t *testing.T) {
			payload := map[string]any{
				"capability": operation.capability,
				"provider":   "dictator",
				"model":      "catalog-" + operation.capability,
				"input":      operation.input,
				"controls":   operation.controls,
			}
			check := func(name string, wantValid bool) {
				t.Helper()
				body, err := json.Marshal(payload)
				if err != nil {
					t.Fatal(err)
				}
				request := httptest.NewRequest(http.MethodPost, llmproxycontract.MediaOperationsPath, bytes.NewReader(body))
				request.Header.Set("Content-Type", "application/json")
				request.Header.Set("Idempotency-Key", "openapi-dictator-"+operation.capability)
				err = contract.ValidateRequest(llmproxycontract.MediaOperationsPath, request.Method, request, body)
				if (err == nil) != wantValid {
					t.Errorf("%s: want valid=%v, got %v", name, wantValid, err)
				}
			}
			check("catalog selector", true)
			payload["controls"] = operation.invalidControls
			check("invalid native controls", false)
			payload["controls"] = operation.controls
			payload["provider"] = "xai"
			check("non Dictator provider", false)
			payload["provider"] = "dictator"
			payload["model"] = ""
			check("empty selector", false)
			delete(payload, "model")
			check("omitted selector", false)
		})
	}
}

func TestOpenAPIContractModelDiscoveryIDs(t *testing.T) {
	contract, err := openapitest.Load(filepath.Join("..", "..", openapitest.CanonicalDocumentPath))
	if err != nil {
		t.Fatal(err)
	}
	headers := make(http.Header)
	headers.Set("Content-Type", "application/json")
	headers.Set("Cache-Control", "no-store")
	headers.Set("X-LLM-Proxy-Request-ID", "model-discovery")
	headers.Set("X-Request-ID", "model-discovery")
	for _, scenario := range []struct {
		name        string
		id          any
		text, valid bool
	}{
		{"text", "provider/model", true, true},
		{"dictation", "provider/transcriber", false, true},
		{"typed decision", "decision-v2", false, true},
		{"bare text", "model", true, false},
		{"empty", "", false, false},
		{"missing provider", "/model", false, false},
		{"missing model", "provider/", false, false},
		{"non-string", 4, false, false},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			record := map[string]any{"id": scenario.id, "object": "model", "owned_by": "publisher", "created": 1}
			if scenario.text {
				record["llm_proxy_text_offering"] = openAPIProviderOffering([]any{"text"}, "")
			}
			body, err := json.Marshal(map[string]any{"object": "list", "data": []any{record}})
			if err != nil {
				t.Fatal(err)
			}
			err = contract.ValidateResponse("/v1/models", http.MethodGet, http.StatusOK, headers, body)
			if (err == nil) != scenario.valid {
				t.Fatalf("want valid=%v, got %v", scenario.valid, err)
			}
		})
	}
}

func TestOpenAPIContractRequiresQualifiedOpenAIRequestModels(t *testing.T) {
	for _, scenario := range []struct {
		schema  string
		payload map[string]any
	}{
		{"OpenAIChatRequest", map[string]any{"messages": []any{map[string]any{"role": "user", "content": "Hello"}}}},
		{"OpenAIResponsesRequest", map[string]any{"input": "Hello"}},
		{"OpenAITranscriptionRequest", map[string]any{"file": "audio"}},
	} {
		t.Run(scenario.schema, func(t *testing.T) {
			schema := openAPIComponentSchema(t, scenario.schema)
			scenario.payload["model"] = "provider/model"
			if err := schema.Validate(scenario.payload); err != nil {
				t.Fatalf("qualified model rejected: %v", err)
			}
			scenario.payload["model"] = "model"
			if err := schema.Validate(scenario.payload); err == nil {
				t.Fatal("bare model accepted")
			}
		})
	}
}

func openAPIComponentSchema(t *testing.T, name string) *jsonschema.Schema {
	t.Helper()
	contractPath := filepath.Join("..", "..", openapitest.CanonicalDocumentPath)
	contractBytes, readError := os.ReadFile(contractPath)
	if readError != nil {
		t.Fatalf("read canonical OpenAPI contract: %v", readError)
	}
	var document map[string]any
	if decodeError := yaml.Unmarshal(contractBytes, &document); decodeError != nil {
		t.Fatalf("decode canonical OpenAPI contract: %v", decodeError)
	}
	document["$schema"] = "https://json-schema.org/draft/2020-12/schema"
	document["$ref"] = "#/components/schemas/" + name
	resource := "urn:llm-proxy:" + name
	compiler := jsonschema.NewCompiler()
	if resourceError := compiler.AddResource(resource, document); resourceError != nil {
		t.Fatalf("load %s schema: %v", name, resourceError)
	}
	schema, compileError := compiler.Compile(resource)
	if compileError != nil {
		t.Fatalf("compile %s schema: %v", name, compileError)
	}
	return schema
}

func TestOpenAPIContractEnforcesProviderOfferingMediaLifecycleRelationship(t *testing.T) {
	schema := openAPIComponentSchema(t, "PublicProviderOffering")
	testCases := []struct {
		name      string
		offering  map[string]any
		wantValid bool
	}{
		{
			name:      "text offering without media lifecycle",
			offering:  openAPIProviderOffering([]any{"text"}, ""),
			wantValid: true,
		},
		{
			name:      "media offering with media lifecycle",
			offering:  openAPIProviderOffering([]any{"image_input", "text"}, "synchronous_completion"),
			wantValid: true,
		},
		{
			name:     "text offering with media lifecycle",
			offering: openAPIProviderOffering([]any{"text"}, "pollable_resource"),
		},
		{
			name:     "media offering without media lifecycle",
			offering: openAPIProviderOffering([]any{"audio_input", "text"}, ""),
		},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			validationError := schema.Validate(testCase.offering)
			if testCase.wantValid && validationError != nil {
				t.Fatalf("valid offering rejected: %v", validationError)
			}
			if !testCase.wantValid && validationError == nil {
				t.Fatal("invalid offering accepted")
			}
		})
	}
}

func openAPIProviderOffering(capabilities []any, mediaExecutionLifecycle string) map[string]any {
	offering := map[string]any{
		"identifier":          "provider:model",
		"provider":            "provider",
		"model":               "model",
		"domains":             []any{"text"},
		"capabilities":        capabilities,
		"wire_contract":       "provider_contract",
		"execution_lifecycle": "pollable_resource",
		"output_token_limit":  1,
		"reasoning_efforts":   []any{},
		"controls":            []any{},
		"limits":              []any{},
		"media_limits":        []any{},
	}
	if mediaExecutionLifecycle != "" {
		offering["media_execution_lifecycle"] = mediaExecutionLifecycle
	}
	return offering
}

func TestOpenAPIContractValidatesTenantAssetUploadAndDeleteExchanges(t *testing.T) {
	contract, loadError := openapitest.Load(filepath.Join("..", "..", openapitest.CanonicalDocumentPath))
	if loadError != nil {
		t.Fatalf("load canonical OpenAPI contract: %v", loadError)
	}
	router, buildError := buildRouterWithCatalogs(t, proxy.Configuration{
		AssetStorePath: t.TempDir(),
	}, nil)
	if buildError != nil {
		t.Fatalf("BuildRouter error: %v", buildError)
	}
	assetBytes := []byte("openapi-asset")
	uploadRequest := httptest.NewRequest(http.MethodPost, "/model/v1/assets", bytes.NewReader(assetBytes))
	uploadRequest.Header.Set("Authorization", "Bearer "+TestSecret)
	uploadRequest.Header.Set("Content-Type", "image/png")
	assertOpenAPIRequest(t, contract, "/model/v1/assets", uploadRequest, assetBytes)
	uploadResponse := httptest.NewRecorder()
	router.ServeHTTP(uploadResponse, uploadRequest)
	assertOpenAPIResponse(t, contract, "/model/v1/assets", http.MethodPost, uploadResponse)
	var asset struct {
		AssetID string `json:"asset_id"`
	}
	if decodeError := json.Unmarshal(uploadResponse.Body.Bytes(), &asset); decodeError != nil || asset.AssetID == "" {
		t.Fatalf("asset response=%s error=%v", uploadResponse.Body.String(), decodeError)
	}
	deletePath := "/model/v1/assets/" + asset.AssetID
	deleteRequest := httptest.NewRequest(http.MethodDelete, deletePath, nil)
	deleteRequest.Header.Set("Authorization", "Bearer "+TestSecret)
	assertOpenAPIRequest(t, contract, "/model/v1/assets/{asset_id}", deleteRequest, nil)
	deleteResponse := httptest.NewRecorder()
	router.ServeHTTP(deleteResponse, deleteRequest)
	assertOpenAPIResponse(t, contract, "/model/v1/assets/{asset_id}", http.MethodDelete, deleteResponse)
}

func TestOpenAPIContractValidatesRepresentativeRealHTTPExchanges(t *testing.T) {
	contract, loadError := openapitest.Load(filepath.Join("..", "..", openapitest.CanonicalDocumentPath))
	if loadError != nil {
		t.Fatalf("load canonical OpenAPI contract: %v", loadError)
	}
	upstreamServer := httptest.NewServer(http.HandlerFunc(func(responseWriter http.ResponseWriter, request *http.Request) {
		if request.URL.Path != "/chat/completions" {
			t.Fatalf("upstream path=%s want=/chat/completions", request.URL.Path)
		}
		responseWriter.Header().Set("Content-Type", "application/json")
		_, _ = responseWriter.Write([]byte(`{"choices":[{"message":{"content":"contract response"},"finish_reason":"stop"}],"usage":{"prompt_tokens":3,"completion_tokens":2,"total_tokens":5}}`))
	}))
	t.Cleanup(upstreamServer.Close)
	router := newManagementRouter(t, proxy.Configuration{Endpoints: providerEndpoints(upstreamServer.URL, proxy.ProviderNameDeepSeek)})
	sessionCookie := managementSessionCookie(t, "openapi-contract-user")

	capabilitiesRequest := httptest.NewRequest(http.MethodGet, proxy.PublicCapabilitiesPath, nil)
	assertOpenAPIRequest(t, contract, proxy.PublicCapabilitiesPath, capabilitiesRequest, nil)
	capabilitiesResponse := httptest.NewRecorder()
	router.ServeHTTP(capabilitiesResponse, capabilitiesRequest)
	assertOpenAPIResponse(t, contract, proxy.PublicCapabilitiesPath, http.MethodGet, capabilitiesResponse)
	var capabilityCatalog proxy.PublicCapabilityCatalog
	if decodeError := json.Unmarshal(capabilitiesResponse.Body.Bytes(), &capabilityCatalog); decodeError != nil {
		t.Fatalf("decode public capability catalog: %v", decodeError)
	}
	expectedProviders := len(testfixtures.ProviderCatalog(t).Schema().Providers)
	if len(capabilityCatalog.Providers) != expectedProviders {
		t.Fatalf("public capability providers=%d want=%d", len(capabilityCatalog.Providers), expectedProviders)
	}

	configRequest := httptest.NewRequest(http.MethodGet, proxy.ManagementConfigUIPath, nil)
	configRequest.Header.Set("Origin", "http://localhost:8080")
	assertOpenAPIRequest(t, contract, proxy.ManagementConfigUIPath, configRequest, nil)
	configResponse := httptest.NewRecorder()
	router.ServeHTTP(configResponse, configRequest)
	assertOpenAPIResponse(t, contract, proxy.ManagementConfigUIPath, http.MethodGet, configResponse)

	unauthorizedRequest := httptest.NewRequest(http.MethodGet, "/api/management/account", nil)
	assertOpenAPIRequest(t, contract, "/api/management/account", unauthorizedRequest, nil)
	unauthorizedResponse := httptest.NewRecorder()
	router.ServeHTTP(unauthorizedResponse, unauthorizedRequest)
	assertOpenAPIResponse(t, contract, "/api/management/account", http.MethodGet, unauthorizedResponse)

	accountRequest := httptest.NewRequest(http.MethodGet, "/api/management/account", nil)
	accountRequest.AddCookie(sessionCookie)
	assertOpenAPIRequest(t, contract, "/api/management/account", accountRequest, nil)
	accountResponse := httptest.NewRecorder()
	router.ServeHTTP(accountResponse, accountRequest)
	assertOpenAPIResponse(t, contract, "/api/management/account", http.MethodGet, accountResponse)
	var account managementAccountTestResponse
	if decodeError := json.Unmarshal(accountResponse.Body.Bytes(), &account); decodeError != nil {
		t.Fatalf("decode management account: %v", decodeError)
	}
	if len(account.Tenants) != 1 {
		t.Fatalf("management account tenants=%d want=1", len(account.Tenants))
	}
	tenantID := account.Tenants[0].ID
	tenantPath := "/api/management/tenants/" + url.PathEscape(tenantID)

	providerKeyBody := []byte(`{"name":"DeepSeek","provider":"deepseek","fields":{"api_key":"` + testManagementDeepSeekKey + `"}}`)
	providerKeyRequest := authenticatedJSONRequest(http.MethodPost, "/api/management/connections", string(providerKeyBody), sessionCookie)
	assertOpenAPIRequest(t, contract, "/api/management/connections", providerKeyRequest, providerKeyBody)
	providerKeyResponse := httptest.NewRecorder()
	router.ServeHTTP(providerKeyResponse, providerKeyRequest)
	assertOpenAPIResponse(t, contract, "/api/management/connections", http.MethodPost, providerKeyResponse)
	var connection struct {
		ID      string `json:"id"`
		Version uint64 `json:"version"`
	}
	if err := json.Unmarshal(providerKeyResponse.Body.Bytes(), &connection); err != nil {
		t.Fatal(err)
	}
	assignmentBody := []byte(`{"kind":"account_connection","resource_id":"` + connection.ID + `"}`)
	assignmentRequest := authenticatedJSONRequest(http.MethodPut, tenantPath+"/connections/deepseek", string(assignmentBody), sessionCookie)
	assertOpenAPIRequest(t, contract, "/api/management/tenants/{tenant_id}/connections/{provider}", assignmentRequest, assignmentBody)
	assignmentResponse := httptest.NewRecorder()
	router.ServeHTTP(assignmentResponse, assignmentRequest)
	assertOpenAPIResponse(t, contract, "/api/management/tenants/{tenant_id}/connections/{provider}", http.MethodPut, assignmentResponse)
	retainedBody := []byte(`{"name":"DeepSeek renamed","provider":"deepseek","fields":{"api_key":""},"version":1}`)
	retainedRequest := authenticatedJSONRequest(http.MethodPut, "/api/management/connections/"+connection.ID, string(retainedBody), sessionCookie)
	assertOpenAPIRequest(t, contract, "/api/management/connections/{connection_id}", retainedRequest, retainedBody)
	retainedResponse := httptest.NewRecorder()
	router.ServeHTTP(retainedResponse, retainedRequest)
	assertOpenAPIResponse(t, contract, "/api/management/connections/{connection_id}", http.MethodPut, retainedResponse)

	secretBody := []byte(`{}`)
	secretRequest := authenticatedJSONRequest(http.MethodPost, tenantPath+"/secrets", string(secretBody), sessionCookie)
	assertOpenAPIRequest(t, contract, "/api/management/tenants/{tenant_id}/secrets", secretRequest, secretBody)
	secretResponse := httptest.NewRecorder()
	router.ServeHTTP(secretResponse, secretRequest)
	assertOpenAPIResponse(t, contract, "/api/management/tenants/{tenant_id}/secrets", http.MethodPost, secretResponse)
	var secret managementTenantSecretTestResponse
	if decodeError := json.Unmarshal(secretResponse.Body.Bytes(), &secret); decodeError != nil {
		t.Fatalf("decode tenant secret: %v", decodeError)
	}

	identityRequest := testhttp.BearerRequest(http.MethodGet, llmproxycontract.TenantIdentityPath, nil, secret.Secret)
	assertOpenAPIRequest(t, contract, llmproxycontract.TenantIdentityPath, identityRequest, nil)
	identityResponse := httptest.NewRecorder()
	router.ServeHTTP(identityResponse, identityRequest)
	assertOpenAPIResponse(t, contract, llmproxycontract.TenantIdentityPath, http.MethodGet, identityResponse)
	var identity tenantIdentityTestResponse
	if decodeError := json.Unmarshal(identityResponse.Body.Bytes(), &identity); decodeError != nil || identity.TenantID != tenantID {
		t.Fatalf("tenant identity=%+v want=%q error=%v", identity, tenantID, decodeError)
	}
	invalidIdentityRequests := []struct {
		request *http.Request
		body    []byte
	}{
		{
			request: testhttp.BearerRequest(http.MethodGet, llmproxycontract.TenantIdentityPath+"?"+"provider=openai", nil, secret.Secret),
		},
		{
			request: testhttp.BearerRequest(http.MethodGet, llmproxycontract.TenantIdentityPath, strings.NewReader(`{}`), secret.Secret),
			body:    []byte(`{}`),
		},
	}
	for _, invalidIdentity := range invalidIdentityRequests {
		if validationError := contract.ValidateRequest(llmproxycontract.TenantIdentityPath, invalidIdentity.request.Method, invalidIdentity.request, invalidIdentity.body); validationError == nil {
			t.Fatal("invalid tenant identity request accepted by OpenAPI contract")
		}
		invalidIdentityResponse := httptest.NewRecorder()
		router.ServeHTTP(invalidIdentityResponse, invalidIdentity.request)
		assertOpenAPIResponse(t, contract, llmproxycontract.TenantIdentityPath, http.MethodGet, invalidIdentityResponse)
		if invalidIdentityResponse.Code != http.StatusBadRequest {
			t.Fatalf("invalid tenant identity status=%d body=%q", invalidIdentityResponse.Code, invalidIdentityResponse.Body.String())
		}
	}

	v2Body := []byte(`{"messages":[{"role":"user","content":"Validate this exchange."}],"model":"deepseek-flash","web_search":false,"max_tokens":5}`)
	v2Request := testhttp.BearerRequest(http.MethodPost, "/v2?"+"provider=deepseek&format=application/json", bytes.NewReader(v2Body), secret.Secret)
	v2Request.Header.Set("Content-Type", "application/json")
	assertOpenAPIRequest(t, contract, "/v2", v2Request, v2Body)
	v2Response := httptest.NewRecorder()
	router.ServeHTTP(v2Response, v2Request)
	assertOpenAPIResponse(t, contract, "/v2", http.MethodPost, v2Response)

	unsupportedReasoningBody := []byte(`{"messages":[{"role":"user","content":"Validate the route error."}],"model":"deepseek-flash","reasoning_effort":"high"}`)
	unsupportedReasoningRequest := testhttp.BearerRequest(http.MethodPost, "/v2?"+"provider=deepseek", bytes.NewReader(unsupportedReasoningBody), secret.Secret)
	unsupportedReasoningRequest.Header.Set("Content-Type", "application/json")
	assertOpenAPIRequest(t, contract, "/v2", unsupportedReasoningRequest, unsupportedReasoningBody)
	unsupportedReasoningResponse := httptest.NewRecorder()
	router.ServeHTTP(unsupportedReasoningResponse, unsupportedReasoningRequest)
	assertOpenAPIResponse(t, contract, "/v2", http.MethodPost, unsupportedReasoningResponse)

	invalidTimeoutRequest := testhttp.BearerRequest(http.MethodPost, "/v2?"+"provider=deepseek", bytes.NewReader(v2Body), secret.Secret)
	invalidTimeoutRequest.Header.Set("Content-Type", "application/json")
	invalidTimeoutRequest.Header.Set("X-LLM-Proxy-Request-Timeout-Seconds", "0")
	invalidTimeoutResponse := httptest.NewRecorder()
	router.ServeHTTP(invalidTimeoutResponse, invalidTimeoutRequest)
	assertOpenAPIResponse(t, contract, "/v2", http.MethodPost, invalidTimeoutResponse)
	waitForManagementRequestCount(t, router, sessionCookie, 3)

	failuresRequest := httptest.NewRequest(http.MethodGet, tenantPath+"/usage/failures?interval=30d&limit=25", nil)
	failuresRequest.AddCookie(sessionCookie)
	assertOpenAPIRequest(t, contract, "/api/management/tenants/{tenant_id}/usage/failures", failuresRequest, nil)
	failuresResponse := httptest.NewRecorder()
	router.ServeHTTP(failuresResponse, failuresRequest)
	assertOpenAPIResponse(t, contract, "/api/management/tenants/{tenant_id}/usage/failures", http.MethodGet, failuresResponse)

	for _, detailPath := range []struct {
		requestPath  string
		contractPath string
	}{
		{requestPath: tenantPath + "/usage/rejections?interval=30d&limit=25", contractPath: "/api/management/tenants/{tenant_id}/usage/rejections"},
		{requestPath: "/api/management/usage/failures?interval=30d&limit=25", contractPath: "/api/management/usage/failures"},
		{requestPath: "/api/management/usage/rejections?interval=30d&limit=25", contractPath: "/api/management/usage/rejections"},
	} {
		request := httptest.NewRequest(http.MethodGet, detailPath.requestPath, nil)
		request.AddCookie(sessionCookie)
		assertOpenAPIRequest(t, contract, detailPath.contractPath, request, nil)
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		assertOpenAPIResponse(t, contract, detailPath.contractPath, http.MethodGet, response)
	}

	overLimitFailuresRequest := httptest.NewRequest(http.MethodGet, tenantPath+"/usage/failures?interval=30d&limit=101", nil)
	overLimitFailuresRequest.AddCookie(sessionCookie)
	validationError := contract.ValidateRequest(
		"/api/management/tenants/{tenant_id}/usage/failures",
		overLimitFailuresRequest.Method,
		overLimitFailuresRequest,
		nil,
	)
	if validationError == nil || !strings.Contains(validationError.Error(), "maximum: got 101, want 100") {
		t.Fatalf("over-limit OpenAPI validation error=%v", validationError)
	}
	overLimitFailuresResponse := httptest.NewRecorder()
	router.ServeHTTP(overLimitFailuresResponse, overLimitFailuresRequest)
	if overLimitFailuresResponse.Code != http.StatusBadRequest {
		t.Fatalf("over-limit status=%d body=%q", overLimitFailuresResponse.Code, overLimitFailuresResponse.Body.String())
	}
	assertOpenAPIResponse(
		t,
		contract,
		"/api/management/tenants/{tenant_id}/usage/failures",
		http.MethodGet,
		overLimitFailuresResponse,
	)
}

func assertOpenAPIRequest(t *testing.T, contract *openapitest.Contract, path string, request *http.Request, body []byte) {
	t.Helper()
	if validationError := contract.ValidateRequest(path, request.Method, request, body); validationError != nil {
		t.Fatalf("validate OpenAPI request %s %s: %v", request.Method, path, validationError)
	}
}

func assertOpenAPIResponse(t *testing.T, contract *openapitest.Contract, path string, method string, response *httptest.ResponseRecorder) {
	t.Helper()
	if validationError := contract.ValidateResponse(path, method, response.Code, response.Header(), response.Body.Bytes()); validationError != nil {
		t.Fatalf("validate OpenAPI response %s %s status=%d body=%q: %v", method, path, response.Code, response.Body.String(), validationError)
	}
}

func openAPIPath(ginPath string) string {
	pathSegments := strings.Split(ginPath, "/")
	for segmentIndex, segment := range pathSegments {
		if strings.HasPrefix(segment, ":") {
			pathSegments[segmentIndex] = "{" + strings.TrimPrefix(segment, ":") + "}"
		}
	}
	return strings.Join(pathSegments, "/")
}

func TestImageGenerationResponsesOpenAPIMatchesSurfaceAndChainContract(t *testing.T) {
	contract, err := openapitest.Load(filepath.Join("..", "..", openapitest.CanonicalDocumentPath))
	if err != nil {
		t.Fatal(err)
	}
	for _, scenario := range []struct {
		name       string
		surface    string
		model      string
		capability string
		input      string
		count      int
		valid      bool
	}{
		{"generation", "responses", "gpt-6.2-sol", "image.generate", `{"prompt":"Generate"}`, 1, true},
		{"ordered editing", "responses", "gpt-6.2-sol", "image.edit", `{"prompt":"Edit","image_asset_ids":["ast_0123456789abcdef0123456789abcdef"]}`, 1, true},
		{"chain edit", "responses", "gpt-6.2-sol", "image.edit", `{"prompt":"Edit","previous_operation_id":"mop_0123456789abcdef0123456789abcdef"}`, 1, true},
		{"missing text model", "responses", "", "image.generate", `{"prompt":"Generate"}`, 1, false},
		{"missing surface", "", "", "image.generate", `{"prompt":"Generate"}`, 1, false},
		{"Images text model", "images", "gpt-6.2-sol", "image.generate", `{"prompt":"Generate"}`, 1, false},
		{"Responses mask", "responses", "gpt-6.2-sol", "image.edit", `{"prompt":"Edit","image_asset_ids":["ast_0123456789abcdef0123456789abcdef"],"mask_asset_id":"ast_0123456789abcdef0123456789abcdef"}`, 1, false},
		{"native chain", "responses", "gpt-6.2-sol", "image.edit", `{"prompt":"Edit","previous_operation_id":"resp_native"}`, 1, false},
		{"Images chain", "images", "", "image.edit", `{"prompt":"Edit","previous_operation_id":"mop_0123456789abcdef0123456789abcdef"}`, 1, false},
		{"multiple Responses outputs", "responses", "gpt-6.2-sol", "image.generate", `{"prompt":"Generate"}`, 2, false},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			controls := map[string]any{"quality": "low", "size": "auto", "background": "opaque", "output_format": "png", "output_count": scenario.count}
			if scenario.surface != "" {
				controls["surface"] = scenario.surface
			}
			if scenario.model != "" {
				controls["responses_model"] = scenario.model
			}
			body, _ := json.Marshal(map[string]any{"capability": scenario.capability, "provider": "openai", "model": "gpt-image-2", "input": json.RawMessage(scenario.input), "controls": controls})
			request := httptest.NewRequest(http.MethodPost, llmproxycontract.MediaOperationsPath, bytes.NewReader(body))
			request.Header.Set("Content-Type", "application/json")
			request.Header.Set("Idempotency-Key", "responses-contract")
			err := contract.ValidateRequest(llmproxycontract.MediaOperationsPath, request.Method, request, body)
			if (err == nil) != scenario.valid {
				t.Fatalf("valid=%v error=%v", scenario.valid, err)
			}
		})
	}
}

func TestProviderServicesOpenAPI(t *testing.T) {
	contract, err := openapitest.Load(filepath.Join("..", "..", openapitest.CanonicalDocumentPath))
	if err != nil {
		t.Fatal(err)
	}
	for _, model := range []string{"", `,"model":null`, `,"model":""`, `,"model":"invented"`} {
		body := []byte(`{"capability":"audio.align","provider":"elevenlabs"` + model + `,"input":{"audio_asset_id":"ast_0123456789abcdef0123456789abcdef","transcript":"hello"},"controls":{}}`)
		request := httptest.NewRequest(http.MethodPost, llmproxycontract.MediaOperationsPath, bytes.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Idempotency-Key", "alignment")
		err := contract.ValidateRequest(llmproxycontract.MediaOperationsPath, request.Method, request, body)
		if (err == nil) != (model == "") {
			t.Fatalf("model=%q error=%v", model, err)
		}
	}
}

func TestOpenAPIContractEnforcesHeyGenOwnedReferences(t *testing.T) {
	contract, err := openapitest.Load(filepath.Join("..", "..", openapitest.CanonicalDocumentPath))
	if err != nil {
		t.Fatal(err)
	}
	asset := "ast_0123456789abcdef0123456789abcdef"
	avatar := "ava_0123456789abcdef0123456789abcdef"
	for _, scenario := range []struct {
		name, body string
		valid      bool
	}{
		{"lipsync", `{"capability":"video.lipsync","provider":"heygen","input":{"video_asset_id":"` + asset + `","audio_asset_id":"` + asset + `"},"controls":{"mode":"speed"}}`, true},
		{"translation", `{"capability":"video.translate","provider":"heygen","input":{"video_asset_id":"` + asset + `"},"controls":{"mode":"precision","output_languages":["French","German"],"speaker_num":0}}`, true},
		{"avatar", `{"capability":"avatar.create","provider":"heygen","input":{"name":"Narrator","image_asset_id":"` + asset + `"},"controls":{}}`, true},
		{"render", `{"capability":"avatar.video.generate","provider":"heygen","input":{"avatar_id":"` + avatar + `","audio_asset_id":"` + asset + `"},"controls":{"engine":"avatar_iv","aspect_ratio":"16:9","resolution":"720p"}}`, true},
		{"native avatar", `{"capability":"avatar.video.generate","provider":"heygen","input":{"avatar_id":"native-look","audio_asset_id":"` + asset + `"},"controls":{"engine":"avatar_iv","aspect_ratio":"16:9","resolution":"720p"}}`, false},
		{"empty languages", `{"capability":"video.translate","provider":"heygen","input":{"video_asset_id":"` + asset + `"},"controls":{"mode":"precision","output_languages":[]}}`, false},
		{"unknown field", `{"capability":"video.lipsync","provider":"heygen","input":{"video_asset_id":"` + asset + `","audio_asset_id":"` + asset + `"},"controls":{"mode":"speed","legacy":true}}`, false},
		{"speaker maximum", `{"capability":"video.translate","provider":"heygen","input":{"video_asset_id":"` + asset + `"},"controls":{"mode":"precision","output_languages":["French"],"speaker_num":101}}`, false},
		{"fps requires audio", `{"capability":"video.translate","provider":"heygen","input":{"video_asset_id":"` + asset + `"},"controls":{"mode":"precision","output_languages":["French"],"fps_mode":"cfr"}}`, false},
		{"unicode title", `{"capability":"video.lipsync","provider":"heygen","input":{"video_asset_id":"` + asset + `","audio_asset_id":"` + asset + `"},"controls":{"mode":"speed","title":"` + strings.Repeat("🎬", 300) + `"}}`, true},
		{"unicode language", `{"capability":"video.translate","provider":"heygen","input":{"video_asset_id":"` + asset + `"},"controls":{"mode":"precision","output_languages":["French"],"input_language":"` + strings.Repeat("日", 40) + `"}}`, true},
		{"too many unicode characters", `{"capability":"video.translate","provider":"heygen","input":{"video_asset_id":"` + asset + `"},"controls":{"mode":"precision","output_languages":["French"],"input_language":"` + strings.Repeat("日", 101) + `"}}`, false},
		{"missing mode", `{"capability":"video.lipsync","provider":"heygen","input":{"video_asset_id":"` + asset + `","audio_asset_id":"` + asset + `"},"controls":{}}`, false},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			body := []byte(scenario.body)
			request := httptest.NewRequest(http.MethodPost, llmproxycontract.MediaOperationsPath, bytes.NewReader(body))
			request.Header.Set("Content-Type", "application/json")
			request.Header.Set("Idempotency-Key", "openapi-heygen")
			err := contract.ValidateRequest(llmproxycontract.MediaOperationsPath, request.Method, request, body)
			if (err == nil) != scenario.valid {
				t.Fatalf("valid=%v error=%v", scenario.valid, err)
			}
		})
	}
}
