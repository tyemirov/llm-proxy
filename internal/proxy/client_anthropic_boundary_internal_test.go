package proxy

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/tyemirov/llm-proxy/pkg/llmproxycontract"
	"go.uber.org/zap"
)

func TestClientProtocolsAnthropicRejectsUnavailableRequestSchema(t *testing.T) {
	original := anthropicRequestSchema
	t.Cleanup(func() { anthropicRequestSchema = original })
	for _, source := range []string{
		`{"components":{"schemas":{}}}`,
		`{"components":{"schemas":{"AnthropicMessagesRequest":{"$ref":"urn:fixture:external"}}}}`,
	} {
		anthropicRequestSchema = sync.OnceValues(func() (*jsonschema.Schema, error) {
			return compileAnthropicRequestSchema([]byte(source))
		})
		_, err := BuildRouterWithManagedTenantForTest(t, Configuration{}, zap.NewNop().Sugar(), StandardManagedTenantTestConfiguration("tenant"))
		if err == nil || !strings.Contains(err.Error(), "load Anthropic Messages contract") {
			t.Fatalf("wrong startup result for bad contract: %v", err)
		}
	}
}

func TestClientProtocolsAnthropicBodyBoundary(t *testing.T) {
	store := newManagedTenantStoreWithDatabase(newFakeManagedTenantDatabase())
	t.Cleanup(func() { _ = store.close() })
	logger := zap.NewNop().Sugar()
	policy, err := newRequestTimeoutPolicy(3, 3)
	if err != nil {
		t.Fatal(err)
	}
	schema, err := anthropicRequestSchema()
	if err != nil {
		t.Fatal(err)
	}
	const maxBytes = 8
	readBody := managedRequestTimeoutHandler(policy, logger, store, usageEndpointV2, anthropicMessagesHandler(maxBytes, schema, nil, nil, store, logger))
	router := gin.New()
	router.Use(requestIdentifierHandler())
	router.POST(anthropicClientMessagesPath, func(c *gin.Context) {
		c.Set(contextKeyTenant, tenant{identifier: "fixture"})
		c.Set(contextKeyClientErrorEncoder, clientErrorEncoder(writeAnthropicClientError))
		telemetry := newRequestTelemetry(requestIDFromContext(c), requestLogPath(c.Request.URL))
		c.Request = c.Request.WithContext(requestContextWithTelemetry(c.Request.Context(), telemetry))
		readBody(c)
	})
	for _, scenario := range []struct {
		name      string
		body      io.Reader
		cancel    bool
		status    int
		errorType string
	}{
		{"over limit", strings.NewReader(strings.Repeat("a", maxBytes+1)), false, http.StatusRequestEntityTooLarge, "request_too_large"},
		{"read error", anthropicClientUnreadableBody{}, false, http.StatusBadRequest, "invalid_request_error"},
		{"caller cancelled", anthropicClientUnreadableBody{}, true, statusClientClosedRequest, "timeout_error"},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			requestContext, cancel := context.WithCancel(t.Context())
			defer cancel()
			request := httptest.NewRequestWithContext(requestContext, http.MethodPost, anthropicClientMessagesPath, scenario.body)
			request.Header.Set(anthropicClientVersionHeader, anthropicClientAPIVersion)
			request.Header.Set(headerContentType, mimeApplicationJSON)
			if scenario.cancel {
				cancel()
			}
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			var failure anthropicClientErrorEnvelope
			if err := json.Unmarshal(response.Body.Bytes(), &failure); err != nil || response.Code != scenario.status || failure.Type != "error" || failure.Error.Type != scenario.errorType {
				t.Fatalf("http=%d body=%s", response.Code, response.Body)
			}
		})
	}
}

type anthropicClientUnreadableBody struct{}

func (anthropicClientUnreadableBody) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }

func TestClientProtocolsAnthropicStreamWriteFailure(t *testing.T) {
	text := "visible text"
	stopReason := completionStopEndTurn
	message := anthropicClientMessage{
		anthropicClientStop: anthropicClientStop{StopReason: &stopReason},
		ID:                  "msg_fixture", Type: "message", Role: chatRoleAssistant, Model: "provider/model",
		Content: []anthropicClientResponseBlock{{Type: anthropicBlockText, Text: &text}},
	}
	writer := &anthropicStreamSingleWriteFailure{}
	sendAnthropicEventFrames(writer, anthropicEventFrames(message))
	stream := writer.String()
	if !strings.Contains(stream, "event: message_start\n") || !strings.Contains(stream, "event: error\n") || !strings.Contains(stream, `"type":"api_error"`) || strings.Contains(stream, "event: message_stop\n") {
		t.Fatalf("failure must terminate the committed stream: %s", stream)
	}
}

type anthropicStreamSingleWriteFailure struct {
	bytes.Buffer
	writes int
}

func (writer *anthropicStreamSingleWriteFailure) Write(data []byte) (int, error) {
	writer.writes++
	if writer.writes == 2 {
		return 0, io.ErrClosedPipe
	}
	return writer.Buffer.Write(data)
}

func TestClientProtocolsAnthropicUsagePresence(t *testing.T) {
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	inputPartialOutputKnown := tokenMeasurementEvidence(tokenMeasurementPartial)<<tokenRequestShift | tokenMeasurementEvidence(tokenMeasurementComplete)<<tokenResponseShift
	partial := &tokenUsage{RequestTokens: 43, ResponseTokens: 0, MeasurementEvidence: &inputPartialOutputKnown}
	result := anthropicUsage(ctx, partial)
	if result != (anthropicClientUsage{InputTokens: 0, OutputTokens: 0}) || recorder.Header().Get(headerLLMProxyRequestTokens) != "" || recorder.Header().Get(headerLLMProxyResponseTokens) != "0" || partial.RequestTokens != 43 {
		t.Fatalf("partial evidence or measured zero changed: result=%+v headers=%+v", result, recorder.Header())
	}
}

func TestClientProtocolsAnthropicGatewayFailureTypes(t *testing.T) {
	for status, want := range map[int]string{
		http.StatusPaymentRequired:    "billing_error",
		http.StatusServiceUnavailable: "overloaded_error",
	} {
		if got := anthropicClientErrorType(status); got != want {
			t.Errorf("status %d: got %q want %q", status, got, want)
		}
	}
	if status, _ := anthropicRequestRejection(ErrProviderMediaLimit); status != http.StatusRequestEntityTooLarge {
		t.Fatalf("media limit status=%d", status)
	}
}

func TestClientProtocolsAnthropicHostedReplayInvalidRecords(t *testing.T) {
	for _, scenario := range []struct {
		state  string
		stored int
		want   int
	}{
		{structuredRequestStateFailed, http.StatusOK, http.StatusBadGateway},
		{"unexpected", http.StatusBadGateway, http.StatusInternalServerError},
	} {
		recorder := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(recorder)
		ctx.Request = httptest.NewRequest(http.MethodPost, anthropicClientMessagesPath, nil)
		ctx.Request = ctx.Request.WithContext(requestContextWithIdentifier(ctx.Request.Context(), "request-fixture"))
		writeAnthropicHostedReplay(ctx, structuredRequestRecord{State: scenario.state, StatusCode: scenario.stored, ProxyRequestID: "original-execution"}, time.Now())
		if recorder.Code != scenario.want || recorder.Header().Get(anthropicClientRequestIDHeader) != "request-fixture" || recorder.Header().Get(llmproxycontract.HeaderRequestID) != "original-execution" {
			t.Fatalf("status=%d body=%s headers=%v", recorder.Code, recorder.Body, recorder.Header())
		}
	}
}

func TestClientProtocolsAnthropicOrdersImagePartsAcrossCodecs(t *testing.T) {
	data := "aW1hZ2U="
	media, err := newMessageMedia(t.Context(), chatMessageAttachmentPayload{Type: "image", MIMEType: "image/png", Data: &data}, tenant{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	messages := chatMessages{{
		role: chatRoleUser, content: "beforeafter", attachments: []messageMedia{media},
		orderedBlocks: []chatMessageBlock{{kind: chatMessageBlockText, text: "before"}, {kind: chatMessageBlockAttachment, index: 0}, {kind: chatMessageBlockText, text: "after"}},
	}}
	responses, err := messages.openAIResponsesInput("auto", true)
	if err != nil {
		t.Fatal(err)
	}
	chat, err := messages.chatCompletionMessages()
	if err != nil {
		t.Fatal(err)
	}
	gemini, _, err := messages.geminiInteractionInput(nil)
	if err != nil {
		t.Fatal(err)
	}
	for name, wire := range map[string]any{"responses": responses, "chat": chat, "gemini": gemini} {
		encoded, err := json.Marshal(wire)
		if err != nil {
			t.Fatal(err)
		}
		first := bytes.Index(encoded, []byte("before"))
		picture := bytes.Index(encoded, []byte(data))
		last := bytes.Index(encoded, []byte("after"))
		if first < 0 || picture <= first || last <= picture {
			t.Errorf("%s changed content order: %s", name, encoded)
		}
	}
}

func TestClientProtocolsNativeProviderBlockSerialization(t *testing.T) {
	media := messageMedia{mediaType: messageMediaTypeImage, mimeType: messageImageMIMEPNG, data: []byte("fixture"), sizeBytes: 7}
	messages := chatMessages{{role: chatRoleUser, content: "inspect", attachments: []messageMedia{media}}}
	payload, err := buildVertexPayload(messages, nil, "", nil)
	if err != nil || len(payload.Contents) != 1 || len(payload.Contents[0].Parts) != 2 || payload.Contents[0].Parts[0].Text != "inspect" || payload.Contents[0].Parts[1].InlineData == nil {
		t.Fatalf("native Vertex lost its text and image ordering: %+v error=%v", payload, err)
	}
	closed, err := os.CreateTemp(t.TempDir(), "vertex-image")
	if err != nil {
		t.Fatal(err)
	}
	if err := closed.Close(); err != nil {
		t.Fatal(err)
	}
	messages[0].attachments[0].data = nil
	messages[0].attachments[0].asset = &tenantAssetReader{file: closed}
	if _, err := buildVertexPayload(messages, nil, "", nil); !errors.Is(err, errAssetStore) {
		t.Fatalf("closed Vertex attachment error=%v", err)
	}
	legacyToolTurn := chatMessages{{role: chatRoleAssistant, content: "Looking up.", toolCalls: []functionCall{{ID: "call_native", Name: "lookup", Arguments: `{"query":"weather"}`}}}}
	native, _, err := legacyToolTurn.anthropicMessages()
	if err != nil || len(native) != 1 {
		t.Fatalf("native Anthropic assistant error=%v result=%+v", err, native)
	}
	blocks := native[0].Content.([]anthropicInputContentBlock)
	if len(blocks) != 2 || blocks[0].Text == nil || *blocks[0].Text != "Looking up." || blocks[1].Type != "tool_use" || blocks[1].ID != "call_native" {
		t.Fatalf("native Anthropic tool blocks=%+v", blocks)
	}
}
