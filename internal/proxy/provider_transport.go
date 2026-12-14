package proxy

import (
	"context"
	"net/http"
	"strings"

	"github.com/cenkalti/backoff/v4"
)

type providerTransportHTTPDoer struct {
	next            HTTPDoer
	transport       providerTransportDefinition
	credentialValue string
	scope           upstreamRequestScope
	provider        string
}

func newProviderTransportHTTPDoer(next HTTPDoer, provider providerDefinition, credentialValue string) HTTPDoer {
	return providerTransportHTTPDoer{
		next:            next,
		transport:       provider.activeTransport,
		credentialValue: strings.TrimSpace(credentialValue),
		scope:           provider.upstreamScope,
		provider:        provider.identifier.string(),
	}
}

func (doer providerTransportHTTPDoer) Do(request *http.Request) (*http.Response, error) {
	authorizedRequest := request.Clone(requestContextWithUpstreamScope(request.Context(), doer.scope))
	authorizedRequest = authorizedRequest.WithContext(context.WithValue(authorizedRequest.Context(), qualificationTransportKey{}, qualificationTransportIdentity{provider: doer.provider, scope: doer.scope, transport: doer.transport}))
	authentication := doer.transport.authentication
	authorizedRequest.Header.Set(authentication.Header, authentication.Prefix+doer.credentialValue)
	for _, header := range doer.transport.headers {
		authorizedRequest.Header.Set(header.Name, header.Value)
	}
	if execution := hostedTextExecutionFromContext(request.Context()); execution != nil {
		response, err := execution.do(doer.next, authorizedRequest, doer.transport)
		if err != nil && (request.Method == http.MethodPost || isHostedExecutionBoundaryFailure(err)) {
			return response, backoff.Permanent(err)
		}
		return response, err
	}
	response, err := doer.next.Do(authorizedRequest)
	// The proxy key cannot deduplicate a provider POST. Stop the transport
	// retry loop before a later response can obscure a lost submission.
	if err != nil && request.Method == http.MethodPost && isStructuredGeneration(request.Context()) {
		return response, backoff.Permanent(err)
	}
	return response, err
}
