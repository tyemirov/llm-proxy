package proxy

import (
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go.uber.org/zap"
)

func TestAnthropicUpstreamReturnsCallerTool(t *testing.T) {
	result, err := parseAnthropicMessagesResponse([]byte(`{
		"content":[
			{"type":"text","text":"Before. "},
			{"type":"tool_use","id":"toolu_local","name":"read_file","input":{"path":"notes.txt"}},
			{"type":"text","text":"After."}
		],
		"stop_reason":"tool_use",
		"usage":{"input_tokens":9,"output_tokens":7}
	}`))
	if err != nil {
		t.Fatal(err)
	}
	if result.text != "Before. After." || len(result.toolCalls) != 1 {
		t.Fatalf("unexpected completion: %#v", result)
	}
	call := result.toolCalls[0]
	if call.ID != "toolu_local" || call.Name != "read_file" || call.Arguments != `{"path":"notes.txt"}` {
		t.Fatalf("unexpected tool call: %#v", call)
	}
	if result.stopReason != completionStopToolUse || len(result.blocks) != 3 || result.blocks[0].Text != "Before. " || result.blocks[1].ToolCall == nil || *result.blocks[1].ToolCall != call || result.blocks[2].Text != "After." {
		t.Fatalf("lost ordered completion: %#v", result)
	}
}

func TestAnthropicUpstreamPreservesToolsMediaAndControls(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodPost || request.URL.Path != "/v1/messages" || request.Header.Get(anthropicAPIKeyHeader) != "provider-key" || request.Header.Get(anthropicVersionHeader) != anthropicVersionValue {
			t.Errorf("unexpected upstream request: %s %s", request.Method, request.URL.Path)
		}
		var body struct {
			System        string                      `json:"system"`
			Temperature   *float64                    `json:"temperature"`
			TopK          *int                        `json:"top_k"`
			TopP          *float64                    `json:"top_p"`
			StopSequences []string                    `json:"stop_sequences"`
			Tools         []anthropicUpstreamTool     `json:"tools"`
			ToolChoice    anthropicUpstreamToolChoice `json:"tool_choice"`
			Messages      []struct {
				Role    string                       `json:"role"`
				Content []anthropicInputContentBlock `json:"content"`
			} `json:"messages"`
		}
		if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
			t.Errorf("decode upstream request: %v", err)
			writer.WriteHeader(http.StatusBadRequest)
			return
		}
		if body.System != "Keep tool results." || body.Temperature == nil || *body.Temperature != 0 || body.TopK == nil || *body.TopK != 0 || body.TopP != nil || len(body.StopSequences) != 1 || body.StopSequences[0] != " END" {
			t.Errorf("unexpected Anthropic controls: %#v", body)
		}
		if len(body.Tools) != 1 || body.Tools[0].Name != "read_file" || body.Tools[0].Description != "Read a file" || string(body.Tools[0].InputSchema) != `{"type":"object"}` || body.ToolChoice.Type != "tool" || body.ToolChoice.Name != "read_file" || body.ToolChoice.DisableParallelToolUse == nil || !*body.ToolChoice.DisableParallelToolUse {
			t.Errorf("unexpected Anthropic tools: %#v %#v", body.Tools, body.ToolChoice)
		}
		if len(body.Messages) != 3 {
			t.Errorf("messages: %#v", body.Messages)
			writer.WriteHeader(http.StatusBadRequest)
			return
		}
		first := body.Messages[0]
		if first.Role != "user" || len(first.Content) != 3 || first.Content[0].Text == nil || *first.Content[0].Text != "Before image" || first.Content[1].Source == nil || first.Content[1].Source.MediaType != "image/png" || first.Content[1].Source.Data != "AQI=" || first.Content[2].Text == nil || *first.Content[2].Text != "After image" {
			t.Errorf("reordered image: %#v", first)
		}
		assistant := body.Messages[1]
		if assistant.Role != "assistant" || len(assistant.Content) != 3 || assistant.Content[0].Text == nil || *assistant.Content[0].Text != "Check " || assistant.Content[1].ID != "toolu_local" || string(assistant.Content[1].Input) != `{"path":"notes.txt"}` || assistant.Content[2].Text == nil || *assistant.Content[2].Text != " done." {
			t.Errorf("reordered assistant message: %#v", assistant)
		}
		followup := body.Messages[2]
		if followup.Role != "user" || len(followup.Content) != 2 || followup.Content[0].Type != "tool_result" || followup.Content[0].ToolUseID != "toolu_local" || followup.Content[0].Content == nil || *followup.Content[0].Content != "The note" || followup.Content[1].Text == nil || *followup.Content[1].Text != "Summarize it" {
			t.Errorf("unexpected tool result: %#v", followup)
		}
		_, _ = io.WriteString(writer, `{"stop_reason":"stop_sequence","stop_sequence":" END","content":[{"type":"text","text":"summary"}],"usage":{"input_tokens":19,"output_tokens":6}}`)
	}))
	defer upstream.Close()

	messages := chatMessages{
		{role: chatRoleSystem, content: "Keep tool results."},
		{role: chatRoleUser, content: "Before imageAfter image", attachments: []messageMedia{{mediaType: messageMediaTypeImage, mimeType: messageImageMIMEPNG, data: []byte{1, 2}, sizeBytes: 2}}, orderedBlocks: []chatMessageBlock{
			{kind: chatMessageBlockText, text: "Before image"}, {kind: chatMessageBlockAttachment, index: 0}, {kind: chatMessageBlockText, text: "After image"},
		}},
		{role: chatRoleAssistant, content: "Check  done.", toolCalls: []functionCall{{ID: "toolu_local", Name: "read_file", Arguments: `{"path":"notes.txt"}`}}, orderedBlocks: []chatMessageBlock{
			{kind: chatMessageBlockText, text: "Check "}, {kind: chatMessageBlockToolCall, index: 0}, {kind: chatMessageBlockText, text: " done."},
		}},
		{role: chatRoleTool, toolCallID: "toolu_local", content: "The note"},
		{role: chatRoleUser, content: "Summarize it"},
	}
	model := textModelDefinition{providerIdentifier: "claude-sonnet-4-6", outputTokenLimit: 64000, callerTools: true}
	tools, err := newCallerTools([]functionDeclaration{{Name: "read_file", Description: "Read a file", Parameters: json.RawMessage(`{"type":"object"}`)}}, &toolSelection{Mode: "function", Name: "read_file"}, new(false), model, messages)
	if err != nil {
		t.Fatal(err)
	}
	controls := &textGenerationControls{Temperature: new(0.0), TopK: new(0), StopSequences: []string{" END"}}
	client := newAnthropicMessagesClient(upstream.Client())
	result, err := client.generateText(t.Context(), "provider-key", upstream.URL+"/v1/messages", model, messages, nil, "", nil, controls, tools, zap.NewNop().Sugar())
	if err != nil || result.text != "summary" || result.stopReason != completionStopSequence || result.stopSequence != " END" || result.usage == nil || result.usage.RequestTokens != 19 || result.usage.ResponseTokens != 6 {
		t.Fatalf("sequence completion = %#v, %v", result, err)
	}
}

func TestAnthropicUpstreamToolResultGroupingAndSelection(t *testing.T) {
	for _, nextRole := range []chatRole{"", chatRoleAssistant} {
		messages := chatMessages{
			{role: chatRoleTool, toolCallID: "toolu_one", content: "first"},
			{role: chatRoleTool, toolCallID: "toolu_two", content: "second"},
		}
		if nextRole != "" {
			messages = append(messages, chatMessage{role: nextRole, content: "Continue"})
		}
		mapped, _, err := messages.anthropicMessages()
		if err != nil || len(mapped) != len(messages)-1 || mapped[0].Role != "user" {
			t.Fatalf("unexpected tool results %#v: %v", mapped, err)
		}
		blocks := mapped[0].Content.([]anthropicInputContentBlock)
		if len(blocks) != 2 || blocks[0].ToolUseID != "toolu_one" || blocks[1].ToolUseID != "toolu_two" {
			t.Fatalf("tool results out of order: %#v", blocks)
		}
	}
	for _, test := range []struct {
		mode, wireMode  string
		disableParallel bool
		omitParallel    bool
	}{
		{mode: "auto", wireMode: "auto"},
		{mode: "required", wireMode: "any"},
		{mode: "none", wireMode: "none", omitParallel: true},
	} {
		tools := &callerTools{declarations: []functionDeclaration{{Name: "lookup"}}, selection: toolSelection{Mode: test.mode}, parallel: new(true)}
		_, choice := tools.anthropicToolConfig()
		if choice.Type != test.wireMode || (choice.DisableParallelToolUse == nil) != test.omitParallel || (!test.omitParallel && *choice.DisableParallelToolUse != test.disableParallel) {
			t.Fatalf("choice for %s: %#v", test.mode, choice)
		}
	}
}

func TestAnthropicUpstreamStopAndToolErrors(t *testing.T) {
	for _, test := range []struct {
		name     string
		response string
		want     error
	}{
		{name: "budget partial", response: `{"stop_reason":"max_tokens","content":[{"type":"text","text":"partial"},{"type":"tool_use","id":"unusable","name":"lookup","input":{}}]}`, want: errProviderOutputLimitReached},
		{name: "tool status without call", response: `{"stop_reason":"tool_use","content":[{"type":"text","text":"partial"}]}`, want: ErrProviderAPI},
		{name: "invalid tool input", response: `{"stop_reason":"tool_use","content":[{"type":"tool_use","id":"toolu_bad","name":"lookup","input":null}]}`, want: ErrProviderAPI},
		{name: "end turn with tool call", response: `{"stop_reason":"end_turn","content":[{"type":"tool_use","id":"toolu_bad","name":"lookup","input":{}}]}`, want: ErrProviderAPI},
		{name: "stop cause without matched sequence", response: `{"stop_reason":"stop_sequence","content":[{"type":"text","text":"partial"}]}`, want: ErrProviderAPI},
	} {
		t.Run(test.name, func(t *testing.T) {
			result, err := parseAnthropicMessagesResponse([]byte(test.response))
			if !errors.Is(err, test.want) {
				t.Fatalf("error=%v want=%v", err, test.want)
			}
			if test.want == errProviderOutputLimitReached && (result.text != "partial" || len(result.toolCalls) != 0 || len(result.blocks) != 1 || result.stopReason != completionStopMaxTokens) {
				t.Fatalf("invalid partial output: %#v", result)
			}
		})
	}
	messages := chatMessages{{role: chatRoleUser, content: "Stop"}}
	log := zap.NewNop().Sugar()
	client := newAnthropicMessagesClient(geminiEdgeDoer(func(*http.Request) (*http.Response, error) {
		return geminiEdgeResponse(http.StatusOK, strings.NewReader(`{"stop_reason":"stop_sequence","stop_sequence":"unknown","content":[{"type":"text","text":"partial"}]}`), nil), nil
	}))
	for _, controls := range []*textGenerationControls{nil, {TopK: new(1)}, {StopSequences: []string{"known"}}} {
		_, err := client.generateText(t.Context(), "provider-key", "https://provider.test/v1/messages", textModelDefinition{}, messages, nil, "", nil, controls, nil, log)
		if !errors.Is(err, ErrProviderAPI) || strings.Contains(err.Error(), "unknown") {
			t.Fatalf("invalid stop evidence error: %v", err)
		}
	}
	_, err := client.generateText(t.Context(), "provider-key", "https://provider.test/v1/messages", textModelDefinition{}, messages, nil, "", nil, &textGenerationControls{Temperature: new(math.NaN())}, nil, log)
	if err == nil || !strings.Contains(err.Error(), "encode Anthropic Messages request") {
		t.Fatalf("invalid encoded request error: %v", err)
	}
}
