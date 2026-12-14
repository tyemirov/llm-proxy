package proxy

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/tyemirov/llm-proxy/internal/constants"
	"github.com/tyemirov/llm-proxy/internal/utils"
	"go.uber.org/zap"
)

const (
	anthropicAPIKeyHeader            = "x-api-key"
	anthropicVersionHeader           = "anthropic-version"
	anthropicVersionValue            = "2023-06-01"
	anthropicUpstreamBlockToolUse    = "tool_use"
	anthropicUpstreamBlockToolResult = "tool_result"
)

type anthropicMessagesClient struct {
	httpClient HTTPDoer
}

type anthropicMessagesRequest struct {
	*textGenerationControls
	Model        string                       `json:"model"`
	MaxTokens    int                          `json:"max_tokens"`
	System       string                       `json:"system,omitempty"`
	Messages     []anthropicMessage           `json:"messages"`
	OutputConfig *anthropicOutputConfig       `json:"output_config,omitempty"`
	Tools        []anthropicUpstreamTool      `json:"tools,omitempty"`
	ToolChoice   *anthropicUpstreamToolChoice `json:"tool_choice,omitempty"`
}

type anthropicMessage struct {
	Role    string `json:"role"`
	Content any    `json:"content"`
}

type anthropicInputContentBlock struct {
	Type      string                `json:"type"`
	Text      *string               `json:"text,omitempty"`
	Source    *anthropicImageSource `json:"source,omitempty"`
	ID        string                `json:"id,omitempty"`
	Name      string                `json:"name,omitempty"`
	Input     json.RawMessage       `json:"input,omitempty"`
	ToolUseID string                `json:"tool_use_id,omitempty"`
	Content   *string               `json:"content,omitempty"`
}

type anthropicImageSource struct {
	Type      string `json:"type"`
	MediaType string `json:"media_type"`
	Data      string `json:"data"`
}

type anthropicMessagesResponse struct {
	Content      []anthropicContentBlock `json:"content"`
	StopReason   string                  `json:"stop_reason"`
	StopSequence string                  `json:"stop_sequence"`
	Usage        *upstreamTokenUsage     `json:"usage"`
}

type anthropicContentBlock struct {
	Type  string          `json:"type"`
	Text  string          `json:"text"`
	ID    string          `json:"id"`
	Name  string          `json:"name"`
	Input json.RawMessage `json:"input"`
}

type anthropicUpstreamTool struct {
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	InputSchema json.RawMessage `json:"input_schema"`
	Strict      *bool           `json:"strict,omitempty"`
}

type anthropicUpstreamToolChoice struct {
	Type                   string `json:"type"`
	Name                   string `json:"name,omitempty"`
	DisableParallelToolUse *bool  `json:"disable_parallel_tool_use,omitempty"`
}

func newAnthropicMessagesClient(httpClient HTTPDoer) *anthropicMessagesClient {
	return &anthropicMessagesClient{
		httpClient: httpClient,
	}
}

func (client *anthropicMessagesClient) generateText(parentContext context.Context, apiKey string, endpointURL string, modelIdentifier textModelDefinition, messages chatMessages, maxTokens *int, reasoningEffort string, structuredOutput *structuredOutputSchema, controls *textGenerationControls, tools *callerTools, structuredLogger *zap.SugaredLogger) (textGenerationResult, error) {
	if mediaLimitError := validateInlineMessageMediaBeforeSerialization(modelIdentifier, messages); mediaLimitError != nil {
		return textGenerationResult{}, mediaLimitError
	}
	providerMessages, systemPrompt, messagesError := messages.anthropicMessages()
	if messagesError != nil {
		return textGenerationResult{}, messagesError
	}
	declarations, choice := tools.anthropicToolConfig()
	payload := anthropicMessagesRequest{
		textGenerationControls: controls,
		Model:                  modelIdentifier.providerString(),
		MaxTokens:              anthropicMaxTokens(modelIdentifier, maxTokens),
		System:                 systemPrompt,
		Messages:               providerMessages,
		OutputConfig:           anthropicOutputConfigFor(structuredOutput, reasoningEffort),
		Tools:                  declarations,
		ToolChoice:             choice,
	}
	payloadBytes, encodeError := json.Marshal(payload)
	if encodeError != nil {
		return textGenerationResult{}, fmt.Errorf("encode Anthropic Messages request: %w", encodeError)
	}
	if mediaLimitError := validateInlineMessageMediaRequestLimit(modelIdentifier, messages, payloadBytes); mediaLimitError != nil {
		return textGenerationResult{}, mediaLimitError
	}

	httpRequest, buildError := http.NewRequestWithContext(parentContext, http.MethodPost, endpointURL, bytes.NewReader(payloadBytes))
	if buildError != nil {
		structuredLogger.Errorw(logEventBuildHTTPRequest, constants.LogFieldError, buildError)
		return textGenerationResult{}, buildError
	}
	httpRequest.Header.Set(headerContentType, mimeApplicationJSON)
	httpRequest.Header.Set(anthropicAPIKeyHeader, strings.TrimSpace(apiKey))
	httpRequest.Header.Set(anthropicVersionHeader, anthropicVersionValue)

	statusCode, responseBytes, responseHeader, _, requestError := utils.PerformHTTPRequest(client.httpClient.Do, httpRequest, structuredLogger, logEventProviderRequestError)
	if responseError := providerResponseError(statusCode, responseHeader, requestError); responseError != nil {
		return textGenerationResult{}, textSubmissionError(responseError)
	}
	generation, parseError := parseAnthropicMessagesResponse(responseBytes)
	if parseError != nil {
		return generation, parseError
	}
	if generation.stopReason == completionStopSequence && (controls == nil || !slices.Contains(controls.StopSequences, generation.stopSequence)) {
		return generation, fmt.Errorf("%w: Anthropic Messages did not report a matching stop sequence", ErrProviderAPI)
	}
	return generation, nil
}

func (tools *callerTools) anthropicToolConfig() ([]anthropicUpstreamTool, *anthropicUpstreamToolChoice) {
	if tools == nil || len(tools.declarations) == 0 {
		return nil, nil
	}
	declarations := make([]anthropicUpstreamTool, 0, len(tools.declarations))
	for _, declaration := range tools.declarations {
		declarations = append(declarations, anthropicUpstreamTool{
			Name: declaration.Name, Description: declaration.Description, InputSchema: declaration.Parameters, Strict: declaration.Strict,
		})
	}
	choice := &anthropicUpstreamToolChoice{Type: tools.selection.Mode, Name: tools.selection.Name}
	switch tools.selection.Mode {
	case "required":
		choice.Type = "any"
	case "function":
		choice.Type = "tool"
	}
	if tools.parallel != nil && choice.Type != "none" {
		disable := !*tools.parallel
		choice.DisableParallelToolUse = &disable
	}
	return declarations, choice
}

func (messages chatMessages) anthropicMessages() ([]anthropicMessage, string, error) {
	providerMessages := make([]anthropicMessage, 0, len(messages))
	systemPrompts := []string{}
	var toolResults []anthropicInputContentBlock
	for messageIndex := range messages {
		message := &messages[messageIndex]
		switch message.role {
		case chatRoleSystem:
			systemPrompts = append(systemPrompts, message.content)
			continue
		case chatRoleTool:
			toolResults = append(toolResults, anthropicInputContentBlock{
				Type: anthropicUpstreamBlockToolResult, ToolUseID: message.toolCallID, Content: &message.content,
			})
			continue
		}
		if len(toolResults) > 0 && message.role != chatRoleUser {
			providerMessages = append(providerMessages, anthropicMessage{Role: string(chatRoleUser), Content: toolResults})
			toolResults = nil
		}
		if len(toolResults) == 0 && len(message.orderedBlocks) == 0 && len(message.attachments) == 0 && len(message.toolCalls) == 0 {
			providerMessages = append(providerMessages, anthropicMessage{Role: string(message.role), Content: message.content})
			continue
		}
		content, contentError := message.anthropicContent()
		if contentError != nil {
			return nil, constants.EmptyString, contentError
		}
		providerMessages = append(providerMessages, anthropicMessage{Role: string(message.role), Content: append(toolResults, content...)})
		toolResults = nil
	}
	if len(toolResults) > 0 {
		providerMessages = append(providerMessages, anthropicMessage{Role: string(chatRoleUser), Content: toolResults})
	}
	return providerMessages, strings.Join(systemPrompts, "\n\n"), nil
}

func (message *chatMessage) anthropicContent() ([]anthropicInputContentBlock, error) {
	blocks := message.orderedContent()
	content := make([]anthropicInputContentBlock, 0, len(blocks))
	for _, block := range blocks {
		switch block.kind {
		case chatMessageBlockText:
			content = append(content, anthropicInputContentBlock{Type: textPartType, Text: &block.text})
		case chatMessageBlockAttachment:
			attachment := &message.attachments[block.index]
			data, dataError := attachment.bytes()
			if dataError != nil {
				return nil, fmt.Errorf("read Anthropic Messages image: %w", dataError)
			}
			content = append(content, anthropicInputContentBlock{
				Type: "image",
				Source: &anthropicImageSource{
					Type:      "base64",
					MediaType: attachment.mimeType,
					Data:      base64.StdEncoding.EncodeToString(data),
				},
			})
		case chatMessageBlockToolCall:
			call := message.toolCalls[block.index]
			content = append(content, anthropicInputContentBlock{
				Type: anthropicUpstreamBlockToolUse, ID: call.ID, Name: call.Name, Input: json.RawMessage(call.Arguments),
			})
		}
	}
	return content, nil
}

func anthropicMaxTokens(modelIdentifier textModelDefinition, maxTokens *int) int {
	if maxTokens != nil {
		return *maxTokens
	}
	return modelIdentifier.outputTokenLimit
}

func parseAnthropicMessagesResponse(responseBytes []byte) (textGenerationResult, error) {
	var response anthropicMessagesResponse
	if decodeError := json.Unmarshal(responseBytes, &response); decodeError != nil {
		return textGenerationResult{}, decodeError
	}
	usage, usageError := parseAnthropicTokenUsage(response.Usage)
	if usageError != nil {
		return textGenerationResult{}, usageError
	}
	generation := textGenerationResult{usage: usage, stopReason: completionStopReason(strings.TrimSpace(response.StopReason))}
	switch generation.stopReason {
	case completionStopEndTurn, completionStopMaxTokens, completionStopToolUse:
	case completionStopSequence:
		if response.StopSequence == "" {
			return generation, fmt.Errorf("%w: Anthropic Messages missing matched stop sequence", ErrProviderAPI)
		}
		generation.stopSequence = response.StopSequence
	case "":
		return generation, fmt.Errorf("%w: Anthropic Messages missing stop_reason", ErrProviderAPI)
	default:
		return generation, fmt.Errorf("%w: unsupported Anthropic Messages stop reason", ErrProviderAPI)
	}
	var textBuilder strings.Builder
	for _, contentBlock := range response.Content {
		switch contentBlock.Type {
		case textPartType:
			textBuilder.WriteString(contentBlock.Text)
			generation.blocks = append(generation.blocks, completionBlock{Text: contentBlock.Text})
		case anthropicUpstreamBlockToolUse:
			if generation.stopReason == completionStopMaxTokens {
				continue
			}
			call := functionCall{ID: contentBlock.ID, Name: contentBlock.Name, Arguments: string(contentBlock.Input)}
			generation.toolCalls = append(generation.toolCalls, call)
			generation.blocks = append(generation.blocks, completionBlock{ToolCall: &call})
		}
	}
	generation.text = textBuilder.String()
	if generation.stopReason == completionStopMaxTokens {
		return generation, errProviderOutputLimitReached
	}
	if generation.stopReason == completionStopToolUse {
		if len(generation.toolCalls) == 0 || validateFunctionCalls(generation.toolCalls) != nil {
			return generation, fmt.Errorf("%w: invalid Anthropic Messages tool calls", ErrProviderAPI)
		}
		return generation, nil
	}
	if len(generation.toolCalls) != 0 || (utils.IsBlank(generation.text) && generation.stopSequence == "") {
		return generation, fmt.Errorf("%w: Anthropic Messages returned no valid text completion", ErrProviderAPI)
	}
	return generation, nil
}

func parseAnthropicTokenUsage(usage *upstreamTokenUsage) (*tokenUsage, error) {
	if usage == nil {
		return nil, nil
	}
	return normalizeTokenUsage(usage.InputTokens, usage.OutputTokens, usage.TotalTokens)
}
