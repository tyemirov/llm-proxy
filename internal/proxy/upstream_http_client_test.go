package proxy_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"testing"

	"github.com/tyemirov/llm-proxy/internal/proxy"
)

func TestUpstreamHTTPClientRefusesRedirectsByDefault(t *testing.T) {
	for _, status := range []int{http.StatusFound, http.StatusTemporaryRedirect, http.StatusPermanentRedirect} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			var submissions, redirected atomic.Int64
			target := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
				redirected.Add(1)
				writer.Header().Set("Content-Type", "application/json")
				_, _ = writer.Write([]byte(`{"choices":[{"message":{"content":"redirected"},"finish_reason":"stop"}]}`))
			}))
			t.Cleanup(target.Close)
			upstream := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				submissions.Add(1)
				http.Redirect(writer, request, target.URL, status)
			}))
			t.Cleanup(upstream.Close)
			router := coverageRouter(t, proxy.Configuration{
				Endpoints:             providerEndpoints(upstream.URL, proxy.ProviderNameDeepSeek),
				RequestTimeoutSeconds: TestTimeout,
			})
			statusCode, body, _ := performCoverageTextRequest(t, router, url.Values{"provider": {proxy.ProviderNameDeepSeek}}, "")
			if statusCode != http.StatusBadGateway || submissions.Load() != 1 || redirected.Load() != 0 {
				t.Fatalf("status=%d submissions=%d redirected=%d body=%s", statusCode, submissions.Load(), redirected.Load(), body)
			}
		})
	}
}

func TestUpstreamHTTPClientBelongsToOneRouter(t *testing.T) {
	answers := []string{"first router", "second router"}
	routers := make([]http.Handler, len(answers))
	for index, answer := range answers {
		routers[index] = coverageRouter(t, proxy.Configuration{
			UpstreamHTTPClient: coverageHTTPDoer(func(*http.Request) (*http.Response, error) {
				return coverageHTTPResponse(http.StatusOK, `{"choices":[{"message":{"content":"`+answer+`"},"finish_reason":"stop"}]}`), nil
			}),
			Endpoints:             providerEndpoints("https://deepseek.invalid", proxy.ProviderNameDeepSeek),
			RequestTimeoutSeconds: TestTimeout,
		})
	}
	for index, answer := range answers {
		statusCode, body, _ := performCoverageTextRequest(t, routers[index], url.Values{"provider": {proxy.ProviderNameDeepSeek}}, "")
		if statusCode != http.StatusOK || body != answer {
			t.Fatalf("router %d: status=%d body=%q want=%q", index, statusCode, body, answer)
		}
	}
}
