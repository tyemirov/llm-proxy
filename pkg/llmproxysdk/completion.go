package llmproxysdk

import (
	"net/http"
	"strconv"

	"github.com/tyemirov/llm-proxy/pkg/llmproxycontract"
)

// CompletionMetadata describes the resolved request and independently measured token counts.
// A nil token count represents an unavailable measurement.
type CompletionMetadata struct {
	RequestID    string
	Provider     string
	Model        string
	State        string
	InputTokens  *int64
	OutputTokens *int64
	TotalTokens  *int64
}

// Completion reads the native message completion metadata carried in response headers.
func (response Response) Completion() *CompletionMetadata {
	return CompletionFromHeaders(response.Headers)
}

// CompletionFromHeaders decodes measured metadata without deriving missing counts.
func CompletionFromHeaders(headers http.Header) *CompletionMetadata {
	state := headers.Get(llmproxycontract.HeaderCompletionState)
	if state != llmproxycontract.CompletionCompleted {
		return nil
	}
	return &CompletionMetadata{
		RequestID: headers.Get(llmproxycontract.HeaderRequestID), Provider: headers.Get(llmproxycontract.HeaderResolvedProvider),
		Model: headers.Get(llmproxycontract.HeaderResolvedModel), State: state,
		InputTokens:  measuredCount(headers.Get("X-LLM-Proxy-Request-Tokens")),
		OutputTokens: measuredCount(headers.Get("X-LLM-Proxy-Response-Tokens")),
		TotalTokens:  measuredCount(headers.Get("X-LLM-Proxy-Total-Tokens")),
	}
}

func measuredCount(value string) *int64 {
	count, err := strconv.ParseInt(value, 10, 64)
	if err != nil || count < 0 {
		return nil
	}
	return &count
}
