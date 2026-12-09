package proxy

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

type qualificationResponseDoer struct{ body string }

func (doer qualificationResponseDoer) Do(*http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(doer.body))}, nil
}

func TestQualificationBudgetBuffersProviderResponsesUpToEightMiB(t *testing.T) {
	const eightMiB = 8 * 1024 * 1024
	usage := `{"id":"chatcmpl-limit","usage":{"prompt_tokens":2,"completion_tokens":3,"total_tokens":5}}`
	for _, testCase := range []struct {
		name     string
		body     string
		accepted bool
	}{
		{name: "at limit", body: usage + strings.Repeat(" ", eightMiB-len(usage)), accepted: true},
		{name: "one byte above", body: usage + strings.Repeat(" ", eightMiB-len(usage)+1), accepted: false},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			fixture := newQualificationFaultFixture(t)
			fixture.initialize(t)
			offering := fixture.budget.frozen[0]
			logical := &qualificationExecution{id: "response-limit", requestID: "origin-fixture"}
			attempt, err := fixture.budget.reserve(logical, offering, "fixture-connection")
			if err != nil {
				t.Fatal(err)
			}
			doer := &qualificationBudgetHTTPDoer{qualified: qualificationResponseDoer{body: testCase.body}, budget: fixture.budget}
			request, _ := http.NewRequest(http.MethodPost, "https://api.cerebras.ai/v1/chat/completions", http.NoBody)
			response, err := doer.observe(request, logical, attempt, offering)
			if testCase.accepted {
				if err != nil || response == nil {
					t.Fatalf("at-limit response error=%v", err)
				}
				body, _ := io.ReadAll(response.Body)
				if len(body) != eightMiB {
					t.Fatalf("buffered body=%d", len(body))
				}
				return
			}
			if response != nil || !errors.Is(err, errQualificationBudget) {
				t.Fatalf("oversized response=%v error=%v", response, err)
			}
		})
	}
}
