package proxy

import "time"

// completionContent is the closed set of successful canonical results.
// Provider attempts stay separate from this client-facing domain result.
type completionContent interface {
	text() string
	toolCalls() []functionCall
}
type completedText string

func (value completedText) text() string        { return string(value) }
func (completedText) toolCalls() []functionCall { return nil }

type completedStructuredData string

func (value completedStructuredData) text() string        { return string(value) }
func (completedStructuredData) toolCalls() []functionCall { return nil }

type completedFunctionCalls struct {
	visibleText string
	calls       []functionCall
}

func (value completedFunctionCalls) text() string              { return value.visibleText }
func (value completedFunctionCalls) toolCalls() []functionCall { return value.calls }

type textOutputLimitPolicy uint8

const (
	textOutputLimitContinue textOutputLimitPolicy = iota
	textOutputLimitReturnPartial
)

type completionStopReason string

const (
	completionStopEndTurn   completionStopReason = "end_turn"
	completionStopMaxTokens completionStopReason = "max_tokens"
	completionStopSequence  completionStopReason = "stop_sequence"
	completionStopToolUse   completionStopReason = "tool_use"
)

// A block without a tool call contains visible text in its original order.
type completionBlock struct {
	Text     string        `json:"text,omitempty"`
	ToolCall *functionCall `json:"tool_call,omitempty"`
}

type completionResult struct {
	receipt      *completionReceipt
	content      completionContent
	usage        *tokenUsage
	blocks       []completionBlock
	stopReason   completionStopReason
	stopSequence string
}

func (result completionResult) orderedBlocks() []completionBlock {
	if result.blocks != nil {
		return result.blocks
	}
	var blocks []completionBlock
	if text := result.content.text(); text != "" {
		blocks = append(blocks, completionBlock{Text: text})
	}
	for _, call := range result.content.toolCalls() {
		blocks = append(blocks, completionBlock{ToolCall: &call})
	}
	return blocks
}

type completionReceipt struct {
	executionID string
	createdAt   time.Time
}
