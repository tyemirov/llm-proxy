package proxy

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
)

const (
	anthropicEventMessageStart      = "message_start"
	anthropicEventContentBlockStart = "content_block_start"
	anthropicEventContentBlockDelta = "content_block_delta"
	anthropicEventContentBlockStop  = "content_block_stop"
	anthropicEventMessageDelta      = "message_delta"
	anthropicEventMessageStop       = "message_stop"
	anthropicEventError             = "error"
	anthropicAPIError               = "api_error"
)

type anthropicClientError struct {
	Type    string `json:"type"`
	Message string `json:"message"`
}

type anthropicClientErrorEnvelope struct {
	Type      string               `json:"type"`
	Error     anthropicClientError `json:"error"`
	RequestID string               `json:"request_id,omitempty"`
}

func writeAnthropicClientError(c *gin.Context, status int, _ string, message string) {
	setAnthropicClientHeaders(c)
	c.JSON(status, anthropicClientErrorEnvelope{
		Type: anthropicEventError, Error: anthropicClientError{Type: anthropicClientErrorType(status), Message: message},
		RequestID: requestIDFromContext(c),
	})
}

func anthropicClientErrorType(status int) string {
	switch status {
	case http.StatusUnauthorized:
		return "authentication_error"
	case http.StatusPaymentRequired:
		return "billing_error"
	case http.StatusForbidden:
		return "permission_error"
	case http.StatusNotFound:
		return "not_found_error"
	case http.StatusRequestEntityTooLarge:
		return "request_too_large"
	case http.StatusTooManyRequests:
		return "rate_limit_error"
	case http.StatusGatewayTimeout, statusClientClosedRequest:
		return "timeout_error"
	case http.StatusServiceUnavailable:
		return "overloaded_error"
	default:
		if status >= http.StatusInternalServerError {
			return anthropicAPIError
		}
		return "invalid_request_error"
	}
}

type anthropicClientResponseBlock struct {
	Type  string          `json:"type"`
	Text  *string         `json:"text,omitempty"`
	ID    string          `json:"id,omitempty"`
	Name  string          `json:"name,omitempty"`
	Input json.RawMessage `json:"input,omitempty"`
}

type anthropicClientUsage struct {
	InputTokens  int `json:"input_tokens"`
	OutputTokens int `json:"output_tokens"`
}

type anthropicClientStop struct {
	StopReason   *completionStopReason `json:"stop_reason"`
	StopSequence *string               `json:"stop_sequence"`
}

type anthropicClientMessage struct {
	anthropicClientStop
	ID      string                         `json:"id"`
	Type    string                         `json:"type"`
	Role    chatRole                       `json:"role"`
	Model   string                         `json:"model"`
	Content []anthropicClientResponseBlock `json:"content"`
	Usage   anthropicClientUsage           `json:"usage"`
}

func anthropicUsage(c *gin.Context, usage *tokenUsage) anthropicClientUsage {
	var result anthropicClientUsage
	evidence := measurementEvidence(usage)
	if evidence.state(tokenRequestShift) == tokenMeasurementComplete {
		result.InputTokens = usage.RequestTokens
		c.Header(headerLLMProxyRequestTokens, strconv.Itoa(usage.RequestTokens))
	}
	if evidence.state(tokenResponseShift) == tokenMeasurementComplete {
		result.OutputTokens = usage.ResponseTokens
		c.Header(headerLLMProxyResponseTokens, strconv.Itoa(usage.ResponseTokens))
	}
	return result
}

func writeAnthropicClientMessage(c *gin.Context, request chatRequestParameters, result completionResult, stream bool) {
	id := requestIDFromContext(c)
	if result.receipt != nil {
		id = result.receipt.executionID
	}
	blocks := result.orderedBlocks()
	content := make([]anthropicClientResponseBlock, 0, len(blocks))
	for _, block := range blocks {
		if block.ToolCall == nil {
			content = append(content, anthropicClientResponseBlock{Type: anthropicBlockText, Text: &block.Text})
			continue
		}
		call := block.ToolCall
		content = append(content, anthropicClientResponseBlock{Type: anthropicBlockToolUse, ID: call.ID, Name: call.Name, Input: json.RawMessage(call.Arguments)})
	}
	stop := anthropicClientStop{StopReason: &result.stopReason}
	if result.stopSequence != "" {
		stop.StopSequence = &result.stopSequence
	}
	message := anthropicClientMessage{
		anthropicClientStop: stop,
		ID:                  "msg_" + id, Type: "message", Role: chatRoleAssistant,
		Model: request.provider.identifier.string() + "/" + request.model.string(), Content: content,
		Usage: anthropicUsage(c, result.usage),
	}
	if !stream {
		c.JSON(http.StatusOK, message)
		return
	}
	c.Header(headerContentType, "text/event-stream")
	sendAnthropicEventFrames(c.Writer, anthropicEventFrames(message))
}

type anthropicMessageStart struct {
	Type    string                 `json:"type"`
	Message anthropicClientMessage `json:"message"`
}

type anthropicMessageDelta struct {
	Type  string               `json:"type"`
	Delta anthropicClientStop  `json:"delta"`
	Usage anthropicOutputUsage `json:"usage"`
}

type anthropicOutputUsage struct {
	OutputTokens int `json:"output_tokens"`
}

type anthropicBlockDelta struct {
	Type        string  `json:"type"`
	Text        *string `json:"text,omitempty"`
	PartialJSON *string `json:"partial_json,omitempty"`
}

type anthropicContentEvent struct {
	Type         string                        `json:"type"`
	Index        int                           `json:"index"`
	ContentBlock *anthropicClientResponseBlock `json:"content_block,omitempty"`
	Delta        *anthropicBlockDelta          `json:"delta,omitempty"`
}

type anthropicTerminalEvent struct {
	Type string `json:"type"`
}

type anthropicStreamEvent struct {
	name string
	data any
}

func anthropicEventFrames(message anthropicClientMessage) [][]byte {
	start := message
	start.Content = []anthropicClientResponseBlock{}
	start.anthropicClientStop = anthropicClientStop{}
	start.Usage.OutputTokens = 0
	events := []anthropicStreamEvent{{anthropicEventMessageStart, anthropicMessageStart{Type: anthropicEventMessageStart, Message: start}}}
	for index, block := range message.Content {
		initial := anthropicClientResponseBlock{Type: block.Type}
		var delta anthropicBlockDelta
		if block.Type == anthropicBlockText {
			empty := ""
			initial.Text = &empty
			delta = anthropicBlockDelta{Type: "text_delta", Text: block.Text}
		} else {
			initial.ID, initial.Name = block.ID, block.Name
			initial.Input = json.RawMessage(`{}`)
			partialJSON := string(block.Input)
			delta = anthropicBlockDelta{Type: "input_json_delta", PartialJSON: &partialJSON}
		}
		events = append(events,
			anthropicStreamEvent{anthropicEventContentBlockStart, anthropicContentEvent{Type: anthropicEventContentBlockStart, Index: index, ContentBlock: &initial}},
			anthropicStreamEvent{anthropicEventContentBlockDelta, anthropicContentEvent{Type: anthropicEventContentBlockDelta, Index: index, Delta: &delta}},
			anthropicStreamEvent{anthropicEventContentBlockStop, anthropicContentEvent{Type: anthropicEventContentBlockStop, Index: index}},
		)
	}
	events = append(events,
		anthropicStreamEvent{anthropicEventMessageDelta, anthropicMessageDelta{Type: anthropicEventMessageDelta, Delta: message.anthropicClientStop, Usage: anthropicOutputUsage{OutputTokens: message.Usage.OutputTokens}}},
		anthropicStreamEvent{anthropicEventMessageStop, anthropicTerminalEvent{Type: anthropicEventMessageStop}},
	)
	frames := make([][]byte, 0, len(events))
	for _, event := range events {
		// Events contain scalars and the validated empty tool-input object.
		data, _ := json.Marshal(event.data)
		frames = append(frames, anthropicEventFrame(event.name, data))
	}
	return frames
}

func anthropicEventFrame(name string, data []byte) []byte {
	frame := make([]byte, 0, len(name)+len(data)+16)
	frame = append(frame, "event: "...)
	frame = append(frame, name...)
	frame = append(frame, "\ndata: "...)
	frame = append(frame, data...)
	return append(frame, '\n', '\n')
}

func sendAnthropicEventFrames(writer io.Writer, frames [][]byte) {
	for _, frame := range frames {
		if _, err := writer.Write(frame); err != nil {
			// The transport may still accept an error event after a failed write.
			failure := anthropicClientErrorEnvelope{Type: anthropicEventError, Error: anthropicClientError{Type: anthropicAPIError, Message: "The event stream could not be delivered."}}
			data, _ := json.Marshal(failure)
			_, _ = writer.Write(append([]byte("\n\n"), anthropicEventFrame(anthropicEventError, data)...))
			return
		}
	}
}
