package proxy

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tyemirov/llm-proxy/pkg/llmproxycontract"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

func TestAnthropicCompletionStopsAtOutputLimit(t *testing.T) {
	usage, err := newTokenUsage(2, 4, 6)
	if err != nil {
		t.Fatal(err)
	}
	attempts := 0
	request := chatRequestParameters{
		outputLimitPolicy: textOutputLimitReturnPartial,
		model: textModelDefinition{routeAdapter: structuredRouteAdapter(func(context.Context, *providerRouter, chatRequestParameters, *zap.SugaredLogger) (textGenerationResult, error) {
			attempts++
			return textGenerationResult{
				text: "One part next ", usage: usage,
				blocks: []completionBlock{{Text: "One part"}, {Text: " next "}},
			}, errProviderOutputLimitReached
		})},
	}
	var router providerRouter
	ctx := requestContextWithTelemetry(t.Context(), newRequestTelemetry("fixture-output-cap", "/v1/messages"))
	result, err := router.generateText(ctx, request, zap.NewNop().Sugar())
	if err != nil || attempts != 1 || result.stopReason != completionStopMaxTokens || result.usage != usage || result.content.text() != "One part next " || len(result.content.toolCalls()) != 0 {
		t.Fatalf("result=%+v attempts=%d error=%v", result, attempts, err)
	}
	blocks := result.orderedBlocks()
	if len(blocks) != 2 || blocks[0].Text != "One part" || blocks[1].Text != " next " {
		t.Fatalf("blocks=%+v", blocks)
	}
}

const anthropicPartialResponsesWithCertifiedCall = `{"id":"private-hosted-provider","status":"incomplete","incomplete_details":{"reason":"max_output_tokens"},"output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"before "}]},{"type":"function_call","call_id":"call_1","name":"read","arguments":"{}","status":"completed"},{"type":"message","role":"assistant","content":[{"type":"output_text","text":"after"}]},{"type":"function_call","call_id":"call_2","name":"read","arguments":"{","status":"incomplete"},{"type":"function_call","call_id":"call_without_evidence","name":"read","arguments":"{}"}],"usage":{"input_tokens":10,"output_tokens":3,"input_tokens_details":{"cached_tokens":0},"output_tokens_details":{"reasoning_tokens":0}}}`

func TestAnthropicCompletionCanonicalBlockOrder(t *testing.T) {
	tool := functionCall{ID: "call_1", Name: "read", Arguments: `{"path":"example"}`}
	for _, scenario := range []struct {
		name       string
		generation textGenerationResult
		tools      *callerTools
		stop       completionStopReason
		sequence   string
		blockCount int
	}{
		{name: "model reports exact stop sequence", generation: textGenerationResult{text: "affirmative", stopReason: completionStopSequence, stopSequence: "<end>"}, stop: completionStopSequence, sequence: "<end>", blockCount: 1},
		{name: "codec reports ordered blocks", generation: textGenerationResult{text: "before after", toolCalls: []functionCall{tool}, blocks: []completionBlock{{Text: "before "}, {ToolCall: &tool}, {Text: "after"}}}, tools: &callerTools{declarations: []functionDeclaration{{Name: tool.Name}}}, stop: completionStopToolUse, blockCount: 3},
		{name: "codec exposes text and tools separately", generation: textGenerationResult{text: "before", toolCalls: []functionCall{tool}}, tools: &callerTools{declarations: []functionDeclaration{{Name: tool.Name}}}, stop: completionStopToolUse, blockCount: 2},
		{name: "natural terminal response", generation: textGenerationResult{text: "answer"}, stop: completionStopEndTurn, blockCount: 1},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			request := chatRequestParameters{
				outputLimitPolicy: textOutputLimitReturnPartial,
				tools:             scenario.tools,
				model: textModelDefinition{routeAdapter: structuredRouteAdapter(func(context.Context, *providerRouter, chatRequestParameters, *zap.SugaredLogger) (textGenerationResult, error) {
					return scenario.generation, nil
				})},
			}
			var router providerRouter
			ctx := requestContextWithTelemetry(t.Context(), newRequestTelemetry("fixture-order", "/v1/messages"))
			result, err := router.generateText(ctx, request, zap.NewNop().Sugar())
			if err != nil || result.stopReason != scenario.stop || result.stopSequence != scenario.sequence || result.content.text() != scenario.generation.text {
				t.Fatalf("result=%+v error=%v", result, err)
			}
			blocks := result.orderedBlocks()
			if len(blocks) != scenario.blockCount {
				t.Fatalf("blocks=%+v", blocks)
			}
			if scenario.tools != nil && (blocks[1].ToolCall == nil || *blocks[1].ToolCall != tool) {
				t.Fatalf("tool block=%+v", blocks[1])
			}
		})
	}
}

func TestAnthropicCompletionResponsesCodecOutputOrderAndTruncation(t *testing.T) {
	const orderedResponse = `{"id":"private","status":"completed","output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"Before "}]},{"type":"function_call","call_id":"call_1","name":"read","arguments":"{}"},{"type":"message","role":"assistant","content":[{"type":"output_text","text":"after"}]}]}`
	const truncatedResponse = `{"id":"private","status":"incomplete","incomplete_details":{"reason":"max_output_tokens"},"output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"partial "}]},{"type":"function_call","call_id":"call_1","name":"read","arguments":"{"}]}`
	const unfinishedCall = `{"id":"private","status":"completed","output":[{"type":"function_call","call_id":"call_1","name":"read","arguments":"{}","status":"incomplete"}]}`
	for _, scenario := range []struct {
		name  string
		parse func([]byte) (textGenerationResult, error)
	}{
		{"OpenAI", func(body []byte) (textGenerationResult, error) {
			codec := responsesCodec{variation: responsesOpenAI, outputLimitPolicy: textOutputLimitReturnPartial}
			snapshot, err := codec.decodeOpenAI(body)
			if err == nil && snapshot.status == statusIncomplete {
				err = errProviderOutputLimitReached
			}
			return snapshot.generation(), err
		}},
		{"xAI", (responsesCodec{variation: responsesXAI, outputLimitPolicy: textOutputLimitReturnPartial}).parse},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			result, err := scenario.parse([]byte(orderedResponse))
			if err != nil || len(result.blocks) != 3 || result.text != "Before after" || result.blocks[0].Text != "Before " || result.blocks[1].ToolCall == nil || result.blocks[1].ToolCall.ID != "call_1" || result.blocks[2].Text != "after" {
				t.Fatalf("ordered result=%+v error=%v", result, err)
			}
			result, err = scenario.parse([]byte(truncatedResponse))
			if !errors.Is(err, errProviderOutputLimitReached) || result.text != "partial " || len(result.toolCalls) != 0 || len(result.blocks) != 1 {
				t.Fatalf("truncated result=%+v error=%v", result, err)
			}
			result, err = scenario.parse([]byte(anthropicPartialResponsesWithCertifiedCall))
			if !errors.Is(err, errProviderOutputLimitReached) || result.text != "before after" || len(result.toolCalls) != 1 || result.toolCalls[0].ID != "call_1" || len(result.blocks) != 3 {
				t.Fatalf("mixed output limit result=%+v error=%v", result, err)
			}
			invalidCertifiedCall := strings.Replace(anthropicPartialResponsesWithCertifiedCall, `"arguments":"{}","status":"completed"`, `"arguments":"{","status":"completed"`, 1)
			if _, err := scenario.parse([]byte(invalidCertifiedCall)); err == nil || errors.Is(err, errProviderOutputLimitReached) {
				t.Fatalf("malformed completed function call error=%v", err)
			}
			request := chatRequestParameters{
				outputLimitPolicy: textOutputLimitReturnPartial,
				tools:             &callerTools{declarations: []functionDeclaration{{Name: "read"}}},
				model: textModelDefinition{routeAdapter: structuredRouteAdapter(func(context.Context, *providerRouter, chatRequestParameters, *zap.SugaredLogger) (textGenerationResult, error) {
					return result, errProviderOutputLimitReached
				})},
			}
			var router providerRouter
			ctx := requestContextWithTelemetry(t.Context(), newRequestTelemetry("certified-tool-at-cap", "/v1/messages"))
			completion, err := router.generateText(ctx, request, zap.NewNop().Sugar())
			if err != nil || completion.stopReason != completionStopMaxTokens || len(completion.content.toolCalls()) != 1 || completion.content.toolCalls()[0].ID != "call_1" {
				t.Fatalf("max-token completion=%+v error=%v", completion, err)
			}
			blocks := completion.orderedBlocks()
			if len(blocks) != 3 || blocks[0].Text != "before " || blocks[1].ToolCall == nil || blocks[1].ToolCall.ID != "call_1" || blocks[2].Text != "after" {
				t.Fatalf("ordered completion blocks=%+v", blocks)
			}
			request.tools = nil
			if _, err := router.generateText(ctx, request, zap.NewNop().Sugar()); !errors.Is(err, ErrProviderAPI) {
				t.Fatalf("unrequested function call error=%v", err)
			}
			if _, err := scenario.parse([]byte(unfinishedCall)); !errors.Is(err, ErrProviderAPI) {
				t.Fatalf("unfinished function call error=%v", err)
			}
		})
	}
	codec := responsesCodec{variation: responsesOpenAI, outputLimitPolicy: textOutputLimitReturnPartial}
	snapshot, err := codec.decodeOpenAI([]byte(`{"status":"completed","output_text":"literal aggregate","output":[{"type":"function_call","name":"read","call_id":"call_1","arguments":"{}"}]}`))
	if err != nil || snapshot.text != "literal aggregate" || len(snapshot.blocks) != 2 || snapshot.blocks[0].Text != "literal aggregate" || snapshot.blocks[1].ToolCall == nil {
		t.Fatalf("aggregate snapshot=%+v error=%v", snapshot, err)
	}
	_, err = codec.decodeOpenAI([]byte(`{"status":"completed","output":[{"type":"message","role":"assistant","content":{}}]}`))
	if err == nil {
		t.Fatal("malformed assistant content was accepted")
	}
}

func TestAnthropicCompletionOpenAIPollsWithoutSynthesis(t *testing.T) {
	for _, scenario := range []struct {
		name      string
		terminal  string
		stopOnCap bool
		wantText  string
	}{
		{"reported output limit", `{"id":"private","status":"incomplete","incomplete_details":{"reason":"max_output_tokens"},"output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"partial "}]}]}`, true, "partial "},
		{"no final result for synthesis", `{"id":"private","status":"completed","output":[{"type":"reasoning","summary":[]}],"usage":{"input_tokens":0,"output_tokens":1,"total_tokens":1}}`, false, ""},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			var calls []string
			client := NewOpenAIClient(geminiEdgeDoer(func(request *http.Request) (*http.Response, error) {
				calls = append(calls, request.Method)
				if len(calls) > 2 {
					return nil, context.Canceled
				}
				body := scenario.terminal
				if len(calls) == 1 {
					body = `{"id":"private","status":"queued"}`
				}
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
			}), NewEndpoints())
			client.outputLimitPolicy = textOutputLimitReturnPartial
			model := textModelDefinition{providerIdentifier: newModelID("test-model")}
			limit := 16
			ctx := requestContextWithTelemetry(t.Context(), newRequestTelemetry("fixture-openai-poll", "/v1/messages"))
			result, err := client.openAIRequest(ctx, "fixture-key", model, chatMessages{{role: chatRoleUser, content: "requested answer"}}, false, &limit, "", nil, nil, zap.NewNop().Sugar())
			if err == nil || errors.Is(err, errProviderOutputLimitReached) != scenario.stopOnCap || result.text != scenario.wantText || strings.Join(calls, ",") != "POST,GET" {
				t.Fatalf("result=%+v error=%v calls=%v", result, err, calls)
			}
		})
	}
}

func TestAnthropicCompletionOpenAIProviderDetailsStayPrivate(t *testing.T) {
	const privateMarker = "private-provider-value"
	for _, responses := range [][]string{
		{`{"status":"` + privateMarker + `"}`},
		{`{"id":"request","status":"queued"}`, `{"status":"incomplete","incomplete_details":{"reason":"` + privateMarker + `"}}`},
	} {
		calls := 0
		client := NewOpenAIClient(geminiEdgeDoer(func(_ *http.Request) (*http.Response, error) {
			if calls >= len(responses) {
				return nil, context.Canceled
			}
			response := responses[calls]
			calls++
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(response))}, nil
		}), NewEndpoints())
		client.outputLimitPolicy = textOutputLimitReturnPartial
		model := textModelDefinition{providerIdentifier: newModelID("test-model")}
		ctx := requestContextWithTelemetry(t.Context(), newRequestTelemetry("fixture-provider-error", "/v1/messages"))
		core, observed := observer.New(zap.DebugLevel)
		_, err := client.openAIRequest(ctx, "fixture-key", model, chatMessages{{role: chatRoleUser, content: "answer"}}, false, nil, "", nil, nil, zap.New(core).Sugar())
		if err == nil || strings.Contains(err.Error(), privateMarker) {
			t.Fatalf("error=%v", err)
		}
		for _, entry := range observed.All() {
			fields, err := json.Marshal(entry.ContextMap())
			if err != nil || bytes.Contains(fields, []byte(privateMarker)) {
				t.Fatalf("provider error log fields=%s error=%v", fields, err)
			}
		}
	}
}

func TestAnthropicCompletionVertexOrderedRequestAndPartialResponse(t *testing.T) {
	messages := chatMessages{{
		role: chatRoleUser, content: "Before after",
		attachments:   []messageMedia{{mediaType: messageMediaTypeImage, mimeType: "image/png", data: []byte("fixture"), sizeBytes: 7}},
		orderedBlocks: []chatMessageBlock{{kind: chatMessageBlockText, text: "Before "}, {kind: chatMessageBlockAttachment, index: 0}, {kind: chatMessageBlockText, text: "after"}},
	}}
	payload, err := buildVertexPayload(messages, nil, "", nil)
	if err != nil || len(payload.Contents) != 1 {
		t.Fatalf("payload=%+v error=%v", payload, err)
	}
	parts := payload.Contents[0].Parts
	if len(parts) != 3 || parts[0].Text != "Before " || parts[1].InlineData == nil || parts[2].Text != "after" {
		t.Fatalf("parts=%+v", parts)
	}
	result, err := parseVertexResponse([]byte(`{"candidates":[{"finishReason":"MAX_TOKENS","content":{"parts":[{"text":"before "},{"text":"private","thought":true},{"text":"after "}]}}],"usageMetadata":{"promptTokenCount":5,"candidatesTokenCount":4}}`))
	if !errors.Is(err, errProviderOutputLimitReached) || result.text != "before after " || len(result.blocks) != 2 || result.usage.ResponseTokens != 4 {
		t.Fatalf("result=%+v error=%v", result, err)
	}
}

func TestAnthropicCompletionChatLengthOmitsTruncatedCalls(t *testing.T) {
	body := []byte(`{"choices":[{"message":{"content":"partial ","tool_calls":[{"id":"call_1","type":"function","function":{"name":"read","arguments":"{"}}]},"finish_reason":"length"}]}`)
	result, err := parseChatCompletionResponse(body, chatCompletionResponsePolicyDefault, textOutputLimitReturnPartial)
	if !errors.Is(err, errProviderOutputLimitReached) || result.text != "partial " || len(result.toolCalls) != 0 {
		t.Fatalf("result=%+v error=%v", result, err)
	}
	if _, err := parseChatCompletionResponse(body, chatCompletionResponsePolicyDefault, textOutputLimitContinue); !errors.Is(err, ErrProviderAPI) {
		t.Fatalf("default Chat Completions parser error=%v", err)
	}
}

func TestAnthropicCompletionGeminiRetainsVisibleBlockBoundaries(t *testing.T) {
	snapshot, err := newGeminiInteractionSnapshot([]byte(`{"id":"private","status":"incomplete","steps":[{"type":"model_output","content":[{"type":"text","text":"before"},{"type":"text","text":" "},{"type":"text","text":"after"}]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	result, err := snapshot.resolve()
	if !errors.Is(err, errProviderOutputLimitReached) || result.orderedText() != "before after" || len(result.blocks) != 3 || result.blocks[1].Text != " " {
		t.Fatalf("result=%+v error=%v", result, err)
	}
}

func TestAnthropicCompletionHostedStorageAndIntent(t *testing.T) {
	call := functionCall{ID: "call_1", Name: "read", Arguments: `{}`}
	stored := hostedStoredCompletion{
		Text: "visible", ToolCalls: []functionCall{call},
		hostedCompletionDetails: hostedCompletionDetails{Blocks: []completionBlock{{ToolCall: &call}, {Text: "visible"}}, StopReason: completionStopToolUse},
	}
	encoded, err := json.Marshal(stored)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := decodeHostedStoredCompletion(encoded)
	if err != nil || decoded.StopReason != completionStopToolUse || len(decoded.Blocks) != 2 || decoded.Blocks[0].ToolCall == nil || *decoded.Blocks[0].ToolCall != call || decoded.Blocks[1].Text != "visible" {
		t.Fatalf("decoded=%+v error=%v JSON=%s", decoded, err, encoded)
	}
	for _, invalid := range []string{
		`{"text":"visible","stop_reason":"unrecognized"}`,
		`{"text":"visible","stop_reason":"stop_sequence"}`,
		`{"text":"visible","stop_reason":"end_turn","stop_sequence":"<end>"}`,
		`{"text":"visible","blocks":[{"text":"different"}]}`,
		`{"text":"visible","blocks":[{"text":"also a tool","tool_call":{"id":"call_1","name":"read","arguments":"{}"}}]}`,
	} {
		if _, err := decodeHostedStoredCompletion([]byte(invalid)); err == nil {
			t.Fatalf("invalid hosted completion accepted: %s", invalid)
		}
	}
	request := chatRequestParameters{messages: chatMessages{{role: chatRoleUser, content: "ordered"}}}
	base := hostedTextIntent(request)
	request.outputLimitPolicy = textOutputLimitReturnPartial
	withCap := hostedTextIntent(request)
	temperature := 0.0
	request.controls = &textGenerationControls{Temperature: &temperature}
	withControls := hostedTextIntent(request)
	request.messages[0].orderedBlocks = []chatMessageBlock{{kind: chatMessageBlockText, text: "or"}, {kind: chatMessageBlockText, text: "dered"}}
	withOrder := hostedTextIntent(request)
	if bytes.Equal(base, withCap) || bytes.Equal(withCap, withControls) || bytes.Equal(withControls, withOrder) || !bytes.Contains(withControls, []byte(`"temperature":0`)) {
		t.Fatalf("distinct content semantics share a request intent: %s %s %s %s", base, withCap, withControls, withOrder)
	}
}

func TestAnthropicCompletionHostedJSONAndStreamReplay(t *testing.T) {
	database, _, read := newJournalTransactionFixture(t)
	started := make(chan struct{})
	release := make(chan struct{})
	unblock := sync.OnceFunc(func() { close(release) })
	var calls atomic.Int64
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			close(started)
		}
		if r.Header.Get("Authorization") != "Bearer sk-platform-pinned" || r.Header.Get(anthropicClientKeyHeader) != "" {
			t.Error("hosted request used an unexpected provider credential")
		}
		<-release
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, anthropicPartialResponsesWithCertifiedCall)
	}))
	t.Cleanup(upstream.Close)
	server := newHostedAnthropicCompletionServer(t, database, upstream.URL)
	t.Cleanup(unblock)

	const toolInput = `{"nested":{"z":9007199254740992,"a":[1,2]}}`
	const requestBody = `{"model":"openai/gpt-6.2-sol","max_tokens":64,"messages":[{"role":"user","content":[{"type":"text","text":"first "},{"type":"text","text":"second"}]},{"role":"assistant","content":[{"type":"tool_use","id":"call_previous","name":"read","input":` + toolInput + `}]},{"role":"user","content":[{"type":"tool_result","tool_use_id":"call_previous","content":"already read"}]}],"tools":[{"name":"read","input_schema":{"type":"object","properties":{"nested":{"type":"object"}},"additionalProperties":false}}]}`
	exchange := func(t *testing.T, key, body string) hostedAnthropicCompletionReply {
		t.Helper()
		reply, err := exchangeHostedAnthropicCompletion(t.Context(), server, key, body)
		if err != nil {
			t.Fatal(err)
		}
		return reply
	}
	missingKey := exchange(t, "", requestBody)
	assertHostedAnthropicCompletionError(t, missingKey, http.StatusBadRequest, "invalid_request_error")
	if calls.Load() != 0 || len(read("")["requests"].([]any)) != 0 {
		t.Fatal("missing key admitted hosted work")
	}

	type initialExchange struct {
		reply hostedAnthropicCompletionReply
		err   error
	}
	initial := make(chan initialExchange, 1)
	go func() {
		reply, err := exchangeHostedAnthropicCompletion(t.Context(), server, "hosted-order", requestBody)
		initial <- initialExchange{reply: reply, err: err}
	}()
	select {
	case <-started:
	case first := <-initial:
		t.Fatalf("hosted request ended before dispatch: status=%d body=%s error=%v", first.reply.status, first.reply.body, first.err)
	case <-time.After(5 * time.Second):
		t.Fatal("hosted upstream dispatch did not start")
	}

	pending := exchange(t, "hosted-order", requestBody)
	assertHostedAnthropicCompletionError(t, pending, http.StatusConflict, "invalid_request_error")
	if pending.headers.Get(llmproxycontract.HeaderStructuredRequestState) != structuredRequestStateDispatched || pending.headers.Get(llmproxycontract.HeaderRequestID) == "" || pending.headers.Get(llmproxycontract.HeaderRequestID) == pending.headers.Get(anthropicClientRequestIDHeader) {
		t.Fatalf("pending identity headers=%v", pending.headers)
	}
	unblock()
	first := <-initial
	if first.err != nil || first.reply.status != http.StatusOK {
		t.Fatalf("first status=%d body=%s error=%v", first.reply.status, first.reply.body, first.err)
	}
	var message anthropicClientMessage
	if err := json.Unmarshal(first.reply.body, &message); err != nil {
		t.Fatal(err)
	}
	if message.ID != "msg_"+pending.headers.Get(llmproxycontract.HeaderRequestID) || message.StopReason == nil || *message.StopReason != completionStopMaxTokens || len(message.Content) != 3 || message.Content[1].ID != "call_1" {
		t.Fatalf("first completion identity/content=%s", first.reply.body)
	}

	equivalent := strings.Replace(requestBody, toolInput, `{ "nested": { "a": [1, 2], "z": 9007199254740992 } }`, 1)
	stream := exchange(t, "hosted-order", `{"stream":true,`+equivalent[1:])
	if stream.status != http.StatusOK || !strings.HasPrefix(stream.headers.Get("Content-Type"), "text/event-stream") || stream.headers.Get(anthropicClientRequestIDHeader) == first.reply.headers.Get(anthropicClientRequestIDHeader) {
		t.Fatalf("stream response status=%d headers=%v body=%s", stream.status, stream.headers, stream.body)
	}
	frames := string(stream.body)
	before := strings.Index(frames, `"text":"before "`)
	tool := strings.Index(frames, `"id":"call_1"`)
	after := strings.Index(frames, `"text":"after"`)
	if !strings.Contains(frames, `"id":"`+message.ID+`"`) || before < 0 || tool <= before || after <= tool || !strings.Contains(frames, `"stop_reason":"max_tokens"`) || !strings.Contains(frames, "event: message_stop") || strings.Contains(frames, "private-hosted-provider") || strings.Contains(frames, "call_2") || strings.Contains(frames, "call_without_evidence") {
		t.Fatalf("replayed stream changed the saved Messages result: %s", frames)
	}
	for _, change := range []struct {
		name, original, replacement string
	}{
		{"text block boundaries", `{"type":"text","text":"first "},{"type":"text","text":"second"}`, `{"type":"text","text":"first second"}`},
		{"array order", "[1,2]", "[2,1]"},
		{"exact numeric value", "9007199254740992", "9007199254740993"},
	} {
		t.Run(change.name, func(t *testing.T) {
			conflict := exchange(t, "hosted-order", strings.Replace(requestBody, change.original, change.replacement, 1))
			assertHostedAnthropicCompletionError(t, conflict, http.StatusConflict, "invalid_request_error")
		})
	}
	entries := read("")["requests"].([]any)
	if calls.Load() != 1 || len(entries) != 1 || entries[0].(map[string]any)["state"] != "completed" || entries[0].(map[string]any)["execution_id"] != pending.headers.Get(llmproxycontract.HeaderRequestID) {
		t.Fatalf("dispatches=%d journal=%v", calls.Load(), entries)
	}
}

func TestAnthropicCompletionHostedTerminalReplays(t *testing.T) {
	const privateMarker = "private-provider-error-payload"
	for _, scenario := range []struct {
		name         string
		disposition  string
		replayStatus int
		errorType    string
		respond      func(*testing.T, http.ResponseWriter)
	}{
		{"uncertain dispatch", structuredRequestStateUncertain, http.StatusConflict, "invalid_request_error", func(t *testing.T, w http.ResponseWriter) {
			connection, _, err := w.(http.Hijacker).Hijack()
			if err != nil {
				t.Error(err)
				return
			}
			if err := connection.Close(); err != nil {
				t.Error(err)
			}
		}},
		{"definite provider failure", structuredRequestStateFailed, http.StatusBadGateway, "api_error", func(_ *testing.T, w http.ResponseWriter) {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"error":{"message":"`+privateMarker+`"}}`)
		}},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			database, _, read := newJournalTransactionFixture(t)
			var calls atomic.Int64
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				calls.Add(1)
				scenario.respond(t, w)
			}))
			t.Cleanup(upstream.Close)
			server := newHostedAnthropicCompletionServer(t, database, upstream.URL)
			const body = `{"model":"openai/gpt-6.2-sol","max_tokens":64,"messages":[{"role":"user","content":"request"}]}`
			first, err := exchangeHostedAnthropicCompletion(t.Context(), server, "terminal", body)
			if err != nil {
				t.Fatal(err)
			}
			assertHostedAnthropicCompletionError(t, first, http.StatusBadGateway, "api_error")
			replay, err := exchangeHostedAnthropicCompletion(t.Context(), server, "terminal", body)
			if err != nil {
				t.Fatal(err)
			}
			assertHostedAnthropicCompletionError(t, replay, scenario.replayStatus, scenario.errorType)
			entries := read("")["requests"].([]any)
			if calls.Load() != 1 || len(entries) != 1 || entries[0].(map[string]any)["state"] != scenario.disposition || replay.headers.Get(llmproxycontract.HeaderStructuredRequestState) != scenario.disposition || replay.headers.Get(llmproxycontract.HeaderRequestID) != first.headers.Get(llmproxycontract.HeaderRequestID) {
				t.Fatalf("dispatches=%d journal=%v response=%+v", calls.Load(), entries, replay)
			}
			for _, reply := range []hostedAnthropicCompletionReply{first, replay} {
				if bytes.Contains(reply.body, []byte(privateMarker)) || bytes.Contains(reply.body, []byte(upstream.URL)) {
					t.Fatalf("raw upstream details in hosted failure: %s", reply.body)
				}
			}
		})
	}
}

func newHostedAnthropicCompletionServer(t *testing.T, database *gormManagedTenantDatabase, upstreamURL string) *httptest.Server {
	t.Helper()
	router, service, upstream := newHostedIdentityHTTPHandler(t, database, upstreamURL, t.TempDir())
	policy, err := newRequestTimeoutPolicy(30, 30)
	if err != nil {
		t.Fatal(err)
	}
	schema, err := anthropicRequestSchema()
	if err != nil {
		t.Fatal(err)
	}
	adapter := anthropicClientAdapter(Configuration{MaxPromptBytes: 4096, requestTimeoutPolicy: policy, requestMemoryGuard: newRequestMemoryGuard(DefaultRequestMemoryBudgetBytes, requestMemoryAdmissionWait)}, schema, newTenantAuthenticator(service.store), service.providers, upstream, service.store, zap.NewNop().Sugar())
	if err := RegisterClientProtocols(router, []ClientProtocolAdapter{adapter}); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(router)
	t.Cleanup(server.Close)
	return server
}

type hostedAnthropicCompletionReply struct {
	status  int
	headers http.Header
	body    []byte
}

func exchangeHostedAnthropicCompletion(ctx context.Context, server *httptest.Server, key, body string) (hostedAnthropicCompletionReply, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, server.URL+anthropicClientMessagesPath, strings.NewReader(body))
	if err != nil {
		return hostedAnthropicCompletionReply{}, err
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set(anthropicClientKeyHeader, hostedIdentityFixtureKey)
	request.Header.Set(anthropicClientVersionHeader, anthropicClientAPIVersion)
	if key != "" {
		request.Header.Set(llmproxycontract.HeaderIdempotencyKey, key)
	}
	response, err := server.Client().Do(request)
	if err != nil {
		return hostedAnthropicCompletionReply{}, err
	}
	defer response.Body.Close()
	payload, err := io.ReadAll(response.Body)
	return hostedAnthropicCompletionReply{status: response.StatusCode, headers: response.Header, body: payload}, err
}

func assertHostedAnthropicCompletionError(t *testing.T, reply hostedAnthropicCompletionReply, status int, errorType string) {
	t.Helper()
	var envelope anthropicClientErrorEnvelope
	err := json.Unmarshal(reply.body, &envelope)
	if err != nil || reply.status != status || envelope.Type != "error" || envelope.Error.Type != errorType || envelope.RequestID == "" || envelope.RequestID != reply.headers.Get(anthropicClientRequestIDHeader) {
		t.Fatalf("status=%d body=%s headers=%v error=%v", reply.status, reply.body, reply.headers, err)
	}
}
