package llmproxyclient

import (
	"context"

	"github.com/tyemirov/llm-proxy/pkg/llmproxysdk"
)

// Call executes a canonical application operation using the client's backend configuration.
func (client Client) Call(ctx context.Context, operation llmproxysdk.Operation, request llmproxysdk.Request) (llmproxysdk.Response, error) {
	return llmproxysdk.Exchange(ctx, client.httpClient, client.config.mediaResourceURL(""), client.config.secret, client.config.provider, operation, request)
}
