package integration_test

import (
	"github.com/tyemirov/llm-proxy/internal/testhttp"
	"io"
	"net/http"
	"net/url"
	"testing"
)

const (
	// missingKeyErrorBody is the expected response when the tenant bearer header is absent.
	missingKeyErrorBody = "unknown client key"
	// testCaseWithoutKeyName identifies the scenario lacking the tenant bearer header.
	testCaseWithoutKeyName = "without_bearer_header"
	// testCaseWithKeyName identifies the scenario including the tenant bearer header.
	testCaseWithKeyName = "with_bearer_header"
)

// missingKeyTestCase defines the inputs and expectations for key parameter handling scenarios.
type missingKeyTestCase struct {
	name           string
	includeKey     bool
	expectedStatus int
	expectedBody   string
}

// TestClientKeyHandling verifies responses for requests with and without the tenant bearer header.
func TestClientKeyHandling(testingInstance *testing.T) {
	testCases := []missingKeyTestCase{
		{
			name:           testCaseWithoutKeyName,
			includeKey:     false,
			expectedStatus: http.StatusForbidden,
			expectedBody:   missingKeyErrorBody,
		},
		{
			name:           testCaseWithKeyName,
			includeKey:     true,
			expectedStatus: http.StatusOK,
			expectedBody:   integrationOKBody,
		},
	}
	for _, testCase := range testCases {
		testingInstance.Run(testCase.name, func(subTest *testing.T) {
			openAIServer := newOpenAIServer(subTest, integrationOKBody, nil)
			subTest.Cleanup(openAIServer.Close)
			applicationServer := newIntegrationServer(subTest, openAIServer)
			requestURL, _ := url.Parse(applicationServer.URL)
			queryValues := requestURL.Query()
			queryValues.Set(promptQueryParameter, promptValue)
			credential := ""
			if testCase.includeKey {
				credential = integrationServiceSecret
			}
			requestURL.RawQuery = queryValues.Encode()
			httpResponse, requestError := testhttp.Get(http.DefaultClient, requestURL.String(), credential)
			if requestError != nil {
				subTest.Fatalf(requestErrorFormat, requestError)
			}
			defer httpResponse.Body.Close()
			if httpResponse.StatusCode != testCase.expectedStatus {
				responseBody, _ := io.ReadAll(httpResponse.Body)
				subTest.Fatalf(unexpectedStatusFormat, httpResponse.StatusCode, string(responseBody))
			}
			responseBytes, _ := io.ReadAll(httpResponse.Body)
			if string(responseBytes) != testCase.expectedBody {
				subTest.Fatalf(bodyMismatchFormat, string(responseBytes), testCase.expectedBody)
			}
		})
	}
}
