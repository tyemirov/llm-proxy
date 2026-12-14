package proxy

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"
	"sync"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

const (
	anthropicBlockText             = "text"
	anthropicBlockImage            = "image"
	anthropicBlockToolUse          = "tool_use"
	anthropicBlockToolResult       = "tool_result"
	anthropicRequestSchemaResource = "urn:llm-proxy:anthropic-messages"
)

//go:embed anthropic_messages_schema.json
var anthropicRequestSchemaDocument []byte

var anthropicRequestSchema = sync.OnceValues(func() (*jsonschema.Schema, error) {
	return compileAnthropicRequestSchema(anthropicRequestSchemaDocument)
})

type anthropicRequestSchemaSource []byte

func (source anthropicRequestSchemaSource) Load(resource string) (any, error) {
	if resource != anthropicRequestSchemaResource {
		return nil, fmt.Errorf("unexpected Anthropic Messages schema resource %q", resource)
	}
	return jsonschema.UnmarshalJSON(bytes.NewReader(source))
}

func compileAnthropicRequestSchema(source []byte) (*jsonschema.Schema, error) {
	compiler := jsonschema.NewCompiler()
	compiler.UseLoader(anthropicRequestSchemaSource(source))
	return compiler.Compile(anthropicRequestSchemaResource + "#/components/schemas/AnthropicMessagesRequest")
}

type anthropicClientRequest struct {
	textGenerationControls
	Model        string                       `json:"model"`
	MaxTokens    int                          `json:"max_tokens"`
	Messages     []anthropicClientTurn        `json:"messages"`
	System       json.RawMessage              `json:"system"`
	Tools        []anthropicClientTool        `json:"tools"`
	ToolChoice   *anthropicClientToolChoice   `json:"tool_choice"`
	OutputConfig *anthropicClientOutputConfig `json:"output_config"`
	Stream       bool                         `json:"stream"`
}

type anthropicClientTurn struct {
	Role    chatRole        `json:"role"`
	Content json.RawMessage `json:"content"`
}

type anthropicClientTextBlock struct {
	Text string `json:"text"`
}

type anthropicClientImageBlock struct {
	Source anthropicClientImageSource `json:"source"`
}

type anthropicClientImageSource struct {
	MediaType string `json:"media_type"`
	Data      string `json:"data"`
}

type anthropicClientToolUseBlock struct {
	ID    string          `json:"id"`
	Name  string          `json:"name"`
	Input json.RawMessage `json:"input"`
}

type anthropicClientToolResultBlock struct {
	ToolUseID string          `json:"tool_use_id"`
	Content   json.RawMessage `json:"content"`
}

type anthropicClientTool struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	InputSchema json.RawMessage `json:"input_schema"`
	Strict      *bool           `json:"strict"`
}

type anthropicClientToolChoice struct {
	Type                   string `json:"type"`
	Name                   string `json:"name"`
	DisableParallelToolUse *bool  `json:"disable_parallel_tool_use"`
}

type anthropicClientOutputConfig struct {
	Effort *string                    `json:"effort"`
	Format *anthropicClientJSONFormat `json:"format"`
}

type anthropicClientJSONFormat struct {
	Schema json.RawMessage `json:"schema"`
}

func decodeAnthropicClientRequest(body []byte, schema *jsonschema.Schema) (anthropicClientRequest, error) {
	var input anthropicClientRequest
	wire, err := jsonschema.UnmarshalJSON(bytes.NewReader(body))
	if err != nil {
		return input, err
	}
	if err := schema.Validate(wire); err != nil {
		return input, err
	}
	err = json.Unmarshal(body, &input)
	return input, err
}

func resolveAnthropicClientRequest(ctx context.Context, input anthropicClientRequest, requestTenant tenant, providers *providerRegistry) (chatRequestParameters, error) {
	request := chatRequestParameters{maxTokens: &input.MaxTokens, outputLimitPolicy: textOutputLimitReturnPartial}
	provider, model, _ := strings.Cut(input.Model, "/")
	var err error
	request.provider, request.model, err = newModelValidator(providers.forTenant(requestTenant)).ResolveText(provider, model, "", "", false)
	if err != nil {
		return request, err
	}
	if request.provider.identifier.string() != provider || request.model.string() != model {
		return request, fmt.Errorf("model aliases are unsupported")
	}
	if err := validateTextMaxTokens(request.provider, request.model, request.maxTokens); err != nil {
		return request, err
	}
	controls := &input.textGenerationControls
	if controls.Temperature != nil || controls.TopP != nil || controls.TopK != nil || controls.StopSequences != nil {
		if err := validateTextGenerationControls(request.model, controls); err != nil {
			return request, err
		}
		request.controls = controls
	}

	var system string
	if input.System != nil {
		system = anthropicText(input.System)
		if strings.TrimSpace(system) == "" {
			return request, fmt.Errorf("invalid system instructions")
		}
	}
	candidates := make([]chatMessageCandidate, 0, len(input.Messages))
	for index, turn := range input.Messages {
		candidates, err = appendAnthropicTurn(ctx, candidates, turn, requestTenant)
		if err != nil {
			return request, fmt.Errorf("messages[%d]: %w", index, err)
		}
	}
	defaults := textRequestDefaultsForProvider(provider, requestTenant, providers)
	request.messages, err = newCandidateChatMessages(candidates, defaults.systemPrompt, system)
	if err != nil {
		return request, err
	}
	if err := validateMessagesForResolvedTextRoute(request.model, request.messages); err != nil {
		return request, err
	}
	if err := validateMessageMediaForResolvedTextRoute(ctx, request.provider, request.model, request.messages); err != nil {
		return request, err
	}

	var effort requestReasoningEffortInput
	if input.OutputConfig != nil {
		effort, request.structuredOutput, err = input.OutputConfig.canonical()
		if err != nil {
			return request, err
		}
		if err := validateStructuredOutputRoute(request.model, request.structuredOutput); err != nil {
			return request, err
		}
		if err := validateStructuredOutputMessages(request.model, request.structuredOutput, request.messages); err != nil {
			return request, err
		}
	}
	request.reasoningEffort, err = requestReasoningEffortForResolvedTextRoute(request.provider, request.model, defaults.reasoningEffort, effort)
	if err != nil {
		return request, err
	}
	request.tools, err = anthropicCallerTools(input, request)
	if err != nil {
		return request, err
	}
	if request.tools != nil && request.structuredOutput != nil {
		return request, fmt.Errorf("caller tools and structured output cannot be combined")
	}
	request.requestDisplay = request.messages.requestDisplayText()
	return request, nil
}

func anthropicContentIsString(raw json.RawMessage) bool {
	return bytes.HasPrefix(bytes.TrimSpace(raw), []byte{'"'})
}

func anthropicText(raw json.RawMessage) string {
	if anthropicContentIsString(raw) {
		return anthropicValidatedContent[string](raw)
	}
	blocks := anthropicValidatedContent[[]anthropicClientTextBlock](raw)
	var text strings.Builder
	for _, block := range blocks {
		text.WriteString(block.Text)
	}
	return text.String()
}

func anthropicValidatedContent[Block any](raw json.RawMessage) Block {
	// The wire schema validated the selected branch before conversion to the canonical model.
	var content Block
	_ = json.Unmarshal(raw, &content)
	return content
}

func appendAnthropicTurn(ctx context.Context, candidates []chatMessageCandidate, turn anthropicClientTurn, requestTenant tenant) ([]chatMessageCandidate, error) {
	message := chatMessageCandidate{role: string(turn.Role)}
	if anthropicContentIsString(turn.Content) {
		text := anthropicValidatedContent[string](turn.Content)
		message.content = text
		message.orderedBlocks = []chatMessageBlock{{kind: chatMessageBlockText, text: text}}
		return append(candidates, message), nil
	}
	blocks := anthropicValidatedContent[[]json.RawMessage](turn.Content)
	var text strings.Builder
	for _, raw := range blocks {
		discriminator := anthropicValidatedContent[struct {
			Type string `json:"type"`
		}](raw)
		if discriminator.Type == anthropicBlockToolResult {
			if len(message.orderedBlocks) != 0 {
				return nil, fmt.Errorf("tool results must precede other user content")
			}
			block := anthropicValidatedContent[anthropicClientToolResultBlock](raw)
			result := chatMessageCandidate{role: string(chatRoleTool), toolCallID: block.ToolUseID}
			if block.Content != nil {
				result.content = anthropicText(block.Content)
			}
			candidates = append(candidates, result)
			continue
		}
		if err := appendAnthropicContent(ctx, &message, &text, raw, discriminator.Type, requestTenant); err != nil {
			return nil, err
		}
	}
	if len(message.orderedBlocks) != 0 {
		message.content = text.String()
		candidates = append(candidates, message)
	}
	return candidates, nil
}

func appendAnthropicContent(ctx context.Context, message *chatMessageCandidate, text *strings.Builder, raw json.RawMessage, kind string, requestTenant tenant) error {
	switch kind {
	case anthropicBlockText:
		block := anthropicValidatedContent[anthropicClientTextBlock](raw)
		text.WriteString(block.Text)
		message.orderedBlocks = append(message.orderedBlocks, chatMessageBlock{kind: chatMessageBlockText, text: block.Text})
	case anthropicBlockImage:
		block := anthropicValidatedContent[anthropicClientImageBlock](raw)
		media, err := newMessageMedia(ctx, chatMessageAttachmentPayload{Type: string(messageMediaTypeImage), MIMEType: block.Source.MediaType, Data: &block.Source.Data}, requestTenant, nil)
		if err != nil {
			return err
		}
		message.orderedBlocks = append(message.orderedBlocks, chatMessageBlock{kind: chatMessageBlockAttachment, index: len(message.attachments)})
		message.attachments = append(message.attachments, media)
	case anthropicBlockToolUse:
		block := anthropicValidatedContent[anthropicClientToolUseBlock](raw)
		// The Messages schema guarantees a single JSON object.
		arguments, _ := canonicalJSON(block.Input)
		message.orderedBlocks = append(message.orderedBlocks, chatMessageBlock{kind: chatMessageBlockToolCall, index: len(message.toolCalls)})
		message.toolCalls = append(message.toolCalls, functionCall{ID: block.ID, Name: block.Name, Arguments: string(arguments)})
	}
	return nil
}

func (config anthropicClientOutputConfig) canonical() (requestReasoningEffortInput, *structuredOutputSchema, error) {
	effort := requestReasoningEffortInput{}
	if config.Effort != nil {
		effort = requestReasoningEffortInput{supplied: true, value: config.Effort}
	}
	if config.Format == nil {
		return effort, nil, nil
	}
	schema, err := newStructuredOutputSchema([]byte(`{"schema":` + string(config.Format.Schema) + `}`))
	return effort, schema, err
}

func anthropicCallerTools(input anthropicClientRequest, request chatRequestParameters) (*callerTools, error) {
	declarations := make([]functionDeclaration, 0, len(input.Tools))
	for _, tool := range input.Tools {
		declarations = append(declarations, functionDeclaration{Name: tool.Name, Description: tool.Description, Parameters: tool.InputSchema, Strict: tool.Strict})
	}
	selected, parallel := input.ToolChoice.canonical()
	return newCallerTools(declarations, selected, parallel, request.model, request.messages)
}

func (choice *anthropicClientToolChoice) canonical() (*toolSelection, *bool) {
	if choice == nil {
		return nil, nil
	}
	selected := toolSelection{Name: choice.Name, Mode: choice.Type}
	switch choice.Type {
	case "any":
		selected.Mode = "required"
	case "tool":
		selected.Mode = "function"
	}
	var parallel *bool
	if choice.DisableParallelToolUse != nil {
		value := !*choice.DisableParallelToolUse
		parallel = &value
	}
	return &selected, parallel
}
