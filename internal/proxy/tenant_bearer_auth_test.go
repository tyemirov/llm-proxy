package proxy_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/tyemirov/llm-proxy/pkg/llmproxycontract"
)

func TestTenantBearerAuthentication(t *testing.T) {
	router := NewTestRouter(t, "https://unused.example")
	for _, scenario := range []struct {
		name, query   string
		authorization []string
		status        int
	}{
		{name: "valid", authorization: []string{"Bearer " + TestSecret}, status: http.StatusOK},
		{name: "missing", status: http.StatusForbidden},
		{name: "invalid", authorization: []string{"Bearer invalid"}, status: http.StatusForbidden},
		{name: "query only", query: "?key=" + TestSecret, status: http.StatusForbidden},
		{name: "query and bearer", query: "?key=" + TestSecret, authorization: []string{"Bearer " + TestSecret}, status: http.StatusForbidden},
		{name: "empty obsolete query", query: "?key=", authorization: []string{"Bearer " + TestSecret}, status: http.StatusForbidden},
		{name: "malformed obsolete query", query: "?key=%zz", authorization: []string{"Bearer " + TestSecret}, status: http.StatusForbidden},
		{name: "semicolon obsolete query", query: "?key=obsolete;value", authorization: []string{"Bearer " + TestSecret}, status: http.StatusForbidden},
		{name: "encoded obsolete query", query: "?k%65y=obsolete", authorization: []string{"Bearer " + TestSecret}, status: http.StatusForbidden},
		{name: "duplicate authorization", authorization: []string{"Bearer " + TestSecret, "Bearer " + TestSecret}, status: http.StatusForbidden},
		{name: "surrounding whitespace", authorization: []string{"Bearer " + TestSecret + " "}, status: http.StatusForbidden},
		{name: "empty bearer", authorization: []string{"Bearer "}, status: http.StatusForbidden},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, llmproxycontract.TenantIdentityPath+scenario.query, nil)
			for _, value := range scenario.authorization {
				request.Header.Add("Authorization", value)
			}
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != scenario.status {
				t.Fatalf("status=%d want=%d body=%s", response.Code, scenario.status, response.Body.String())
			}
		})
	}
}
