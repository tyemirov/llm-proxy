package llmproxyclient_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"github.com/tyemirov/llm-proxy/pkg/llmproxyclient"
	"github.com/tyemirov/llm-proxy/pkg/llmproxycontract"
)

const pollPendingBody = `{"state":"dispatched","proxy_request_id":"proxy-pending","started_at":"2026-11-22T00:00:00Z","updated_at":"2026-11-22T00:00:01Z","elapsed_seconds":1}`

const (
	pollOriginalKey = "original-key"
	pollRetryHeader = "Retry-After"
	pollRetryValue  = "120"
	pollTestBaseURL = "https://proxy.example.invalid"
)

type pollTestDoer func(*http.Request) *http.Response

func (doer pollTestDoer) Do(request *http.Request) (*http.Response, error) {
	return doer(request), nil
}

func pollTestResponse(status int, retryAfter string, body string) *http.Response {
	response := &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}
	if retryAfter != "" {
		response.Header.Set(pollRetryHeader, retryAfter)
	}
	return response
}

func pollTruncatedBody(body string) io.ReadCloser {
	return io.NopCloser(io.MultiReader(strings.NewReader(body), iotest.ErrReader(io.ErrUnexpectedEOF)))
}

func TestQuotedExecutionRetryAfterOnInvalidResponse(testingInstance *testing.T) {
	now := time.Date(2026, time.November, 22, 0, 0, 0, 0, time.UTC)
	ctx := context.Background()
	quotePayload := quotedPayload()
	executionPath := llmproxycontract.FinancialQuotesPath + "/" + quotePayload["id"].(string) + "/executions"
	quoteJSON, err := json.Marshal(quotePayload)
	if err != nil {
		testingInstance.Fatal(err)
	}
	input := quotedNativeInput(testingInstance)
	for _, example := range []struct {
		name     string
		response func() *http.Response
	}{
		{"truncated response", func() *http.Response {
			response := pollTestResponse(http.StatusAccepted, pollRetryValue, "")
			response.Body = pollTruncatedBody(pollPendingBody)
			return response
		}},
		{"invalid pending snapshot", func() *http.Response {
			return pollTestResponse(http.StatusAccepted, pollRetryValue, `{"state":"dispatched"}`)
		}},
	} {
		for _, method := range []string{http.MethodPost, http.MethodGet} {
			testingInstance.Run(method+"/"+example.name, func(subTest *testing.T) {
				calls := 0
				client := newPollTestClient(subTest, pollTestBaseURL, pollTestDoer(func(request *http.Request) *http.Response {
					if request.URL.Path == llmproxycontract.FinancialQuotesPath && request.Method == http.MethodPost {
						return pollTestResponse(http.StatusCreated, "", string(quoteJSON))
					}
					calls++
					if request.Method != method || request.URL.Path != executionPath || request.Header.Get(llmproxycontract.HeaderIdempotencyKey) != "" {
						subTest.Fatalf("execution sent an unexpected %s request to %s", request.Method, request.URL.Path)
					}
					response := example.response()
					response.Header.Set(llmproxycontract.HeaderFinancialQuoteID, quotePayload["id"].(string))
					response.Header.Set(llmproxycontract.HeaderFinancialProcessingDigest, quotePayload["processing_digest"].(string))
					response.Header.Set(llmproxycontract.HeaderFinancialRequestDigest, quotePayload["request_digest"].(string))
					return response
				}))
				quote, err := client.CreateFinancialQuote(ctx, "quote-key", input)
				if err != nil {
					subTest.Fatal(err)
				}
				var execution llmproxyclient.QuotedExecution
				if method == http.MethodPost {
					execution, err = client.CreateQuotedExecution(ctx, quote, input)
				} else {
					execution, err = client.GetQuotedExecution(ctx, quote)
				}
				var completedFailure *llmproxyclient.HTTPFailure
				if !errors.Is(err, llmproxyclient.ErrClientHTTPFailure) || errors.As(err, &completedFailure) {
					subTest.Fatalf("invalid execution response was misclassified: %v", err)
				}
				_, native := execution.NativeResult()
				_, media := execution.MediaResult()
				if native || media || execution.QuoteID() != "" || execution.PendingError() != nil || calls != 1 {
					subTest.Fatalf("invalid response exposed execution state: quote=%q native=%t media=%t calls=%d", execution.QuoteID(), native, media, calls)
				}
				wrapped := fmt.Errorf("read original execution: %w", err)
				expected := now.Add(2 * time.Minute)
				if deadline := llmproxyclient.ResponseRetryAfter(now, wrapped); !deadline.Equal(expected) {
					subTest.Errorf("response retry deadline=%v want=%v", deadline, expected)
				}
				if deadline := llmproxyclient.StructuredRequestPollAt(now, 1, llmproxyclient.StructuredRequestResult{}, wrapped); !deadline.Equal(expected) {
					subTest.Errorf("execution poll deadline=%v want=%v", deadline, expected)
				}
			})
		}
	}
}

func TestStructuredRequestPollAtSchedule(testingInstance *testing.T) {
	now := time.Date(2026, time.November, 22, 0, 0, 0, 0, time.UTC)
	for _, example := range []struct {
		attempt uint64
		delay   time.Duration
	}{{0, 10 * time.Second}, {1, 10 * time.Second}, {2, 20 * time.Second}, {3, 40 * time.Second}, {4, time.Minute}, {5, time.Minute}, {math.MaxUint64, time.Minute}} {
		if got := llmproxyclient.StructuredRequestPollAt(now, example.attempt, llmproxyclient.StructuredRequestResult{}, nil); !got.Equal(now.Add(example.delay)) {
			testingInstance.Fatalf("attempt=%d deadline=%v want=%v", example.attempt, got, now.Add(example.delay))
		}
	}
}

func TestStructuredRequestRetryAfterResponses(testingInstance *testing.T) {
	now := time.Date(2026, time.November, 22, 0, 0, 0, 0, time.UTC)
	for _, example := range []struct {
		name   string
		header string
		delay  time.Duration
	}{
		{"missing", "", 0},
		{"short", "2", 2 * time.Second},
		{"above cap", pollRetryValue, 120 * time.Second},
		{"HTTP date", now.Add(3 * time.Minute).Format(http.TimeFormat), 3 * time.Minute},
		{"past date", now.Add(-time.Minute).Format(http.TimeFormat), 0},
		{"current date", now.Format(http.TimeFormat), 0},
		{"zero seconds", "0", 0},
		{"malformed", "private-invalid-header", 0},
		{"negative", "-1", 0},
		{"signed", "+10", 0},
		{"fractional", "1.5", 0},
		{"duration overflow", "9223372037", time.Duration(math.MaxInt64)},
		{"integer overflow", "18446744073709551616", time.Duration(math.MaxInt64)},
		{"huge invalid", strings.Repeat("9", 100) + "x", 0},
	} {
		testingInstance.Run(example.name, func(subTest *testing.T) {
			for _, status := range []int{http.StatusAccepted, http.StatusTooManyRequests} {
				calls := 0
				client := newPollTestClient(subTest, pollTestBaseURL, pollTestDoer(func(request *http.Request) *http.Response {
					calls++
					if request.Method != http.MethodGet || request.URL.Path != llmproxycontract.StructuredRequestPath || request.Header.Get(llmproxycontract.HeaderIdempotencyKey) != pollOriginalKey {
						subTest.Fatal("the reader changed the original GET identity")
					}
					if status == http.StatusAccepted {
						return pollTestResponse(status, example.header, pollPendingBody)
					}
					return pollTestResponse(status, example.header, "")
				}))
				result, err := client.GetStructuredRequest(context.Background(), pollOriginalKey)
				want := time.Time{}
				if example.delay != 0 {
					want = now.Add(example.delay)
				}
				if status == http.StatusAccepted {
					if err != nil || result.State != "dispatched" || !result.RetryAfter(now).Equal(want) {
						subTest.Fatalf("pending retry=%v want=%v err=%v", result.RetryAfter(now), want, err)
					}
				} else {
					var failure *llmproxyclient.HTTPFailure
					if !errors.As(err, &failure) || !errors.Is(err, llmproxyclient.ErrClientHTTPFailure) || failure.StatusCode() != status || failure.ProxyErrorCode() != "" || !failure.RetryAfter(now).Equal(want) {
						subTest.Fatalf("empty edge failure retry=%v want=%v error=%v", failure, want, err)
					}
					if strings.Contains(err.Error(), example.header) && example.header != "" && example.header != "2" && example.header != "0" {
						subTest.Fatal("HTTP error exposed untrusted response metadata")
					}
					err = fmt.Errorf("read original request: %w", err)
				}
				deadline := llmproxyclient.StructuredRequestPollAt(now, 4, result, err)
				minimum := now.Add(time.Minute)
				if want.After(minimum) {
					minimum = want
				}
				if !deadline.Equal(minimum) || calls != 1 {
					subTest.Fatalf("poll=%v want=%v HTTP calls=%d", deadline, minimum, calls)
				}
			}
		})
	}
}

func TestStructuredRequestPostRetryAfterAndPendingError(testingInstance *testing.T) {
	now := time.Date(2026, time.November, 22, 0, 0, 0, 0, time.UTC)
	for _, status := range []int{http.StatusAccepted, http.StatusTooManyRequests} {
		calls := 0
		client := newPollTestClient(testingInstance, pollTestBaseURL, pollTestDoer(func(request *http.Request) *http.Response {
			calls++
			if request.Method != http.MethodPost || request.Header.Get(llmproxycontract.HeaderIdempotencyKey) != pollOriginalKey {
				testingInstance.Fatal("the caller's POST identity changed")
			}
			if status == http.StatusAccepted {
				return pollTestResponse(status, pollRetryValue, pollPendingBody)
			}
			return pollTestResponse(status, pollRetryValue, "")
		}))
		request, err := llmproxyclient.NewMessagesRequest(llmproxyclient.MessagesRequestInput{Messages: []llmproxyclient.MessageInput{{Role: "user", Content: "controlled prompt"}}, IdempotencyKey: pollOriginalKey})
		if err != nil {
			testingInstance.Fatal(err)
		}
		_, err = client.PostMessages(context.Background(), request)
		if status == http.StatusAccepted {
			var pending *llmproxyclient.StructuredRequestPendingError
			if !errors.As(err, &pending) || !errors.Is(err, llmproxyclient.ErrStructuredRequestPending) || !pending.Snapshot().RetryAfter(now).Equal(now.Add(2*time.Minute)) {
				testingInstance.Fatalf("POST pending metadata unavailable: %v", err)
			}
		} else {
			var failure *llmproxyclient.HTTPFailure
			if !errors.As(err, &failure) || !failure.RetryAfter(now).Equal(now.Add(2*time.Minute)) {
				testingInstance.Fatalf("POST completed failure metadata unavailable: %v", err)
			}
		}
		if deadline := llmproxyclient.StructuredRequestPollAt(now, 1, llmproxyclient.StructuredRequestResult{}, fmt.Errorf("wrapped: %w", err)); !deadline.Equal(now.Add(2*time.Minute)) || calls != 1 {
			testingInstance.Fatalf("wrapped POST deadline=%v calls=%d", deadline, calls)
		}
	}
}

func TestStructuredRequestPostRetryAfterOnInvalidResponse(testingInstance *testing.T) {
	now := time.Date(2026, time.November, 22, 0, 0, 0, 0, time.UTC)
	for _, example := range []struct {
		name      string
		status    int
		truncated bool
	}{
		{"truncated body", http.StatusTooManyRequests, true},
		{"malformed pending status", http.StatusAccepted, false},
	} {
		testingInstance.Run(example.name, func(subTest *testing.T) {
			client := newPollTestClient(subTest, pollTestBaseURL, pollTestDoer(func(request *http.Request) *http.Response {
				if request.Method != http.MethodPost || request.Header.Get(llmproxycontract.HeaderIdempotencyKey) != pollOriginalKey {
					subTest.Fatal("the caller's POST identity changed")
				}
				const body = `{"private_detail":"private-output"}`
				response := pollTestResponse(example.status, pollRetryValue, body)
				if example.truncated {
					response.Body = pollTruncatedBody(body)
				}
				return response
			}))
			request, err := llmproxyclient.NewMessagesRequest(llmproxyclient.MessagesRequestInput{
				Messages:       []llmproxyclient.MessageInput{{Role: "user", Content: "controlled prompt"}},
				IdempotencyKey: pollOriginalKey,
			})
			if err != nil {
				subTest.Fatal(err)
			}
			output, err := client.PostMessages(context.Background(), request)
			var failure *llmproxyclient.HTTPFailure
			if !errors.Is(err, llmproxyclient.ErrClientHTTPFailure) || errors.As(err, &failure) ||
				errors.Is(err, llmproxyclient.ErrStructuredRequestPending) || output != "" || strings.Contains(err.Error(), "private-output") {
				subTest.Fatalf("invalid POST response was misclassified: output=%q err=%v", output, err)
			}
			wrapped := fmt.Errorf("submit original request: %w", err)
			if deadline := llmproxyclient.StructuredRequestPollAt(now, 1, llmproxyclient.StructuredRequestResult{}, wrapped); !deadline.Equal(now.Add(2 * time.Minute)) {
				subTest.Fatalf("invalid POST response lost its retry deadline: %v", deadline)
			}
		})
	}
}

func newPollTestClient(testingInstance *testing.T, baseURL string, transport llmproxyclient.HTTPDoer) llmproxyclient.Client {
	testingInstance.Helper()
	return newPollTestClientWithConfig(testingInstance, llmproxyclient.ConfigInput{BaseURL: baseURL}, transport)
}

func newPollTestClientWithConfig(testingInstance *testing.T, input llmproxyclient.ConfigInput, transport llmproxyclient.HTTPDoer) llmproxyclient.Client {
	testingInstance.Helper()
	input.Secret = "controlled-tenant-key"
	configuration, err := llmproxyclient.NewConfig(input)
	if err != nil {
		testingInstance.Fatal(err)
	}
	client, err := llmproxyclient.NewClient(configuration, transport)
	if err != nil {
		testingInstance.Fatal(err)
	}
	return client
}

func TestClientRetryAfterCompletedFailureRoutes(testingInstance *testing.T) {
	now := time.Date(2026, time.November, 22, 0, 0, 0, 0, time.UTC)
	for _, example := range []struct {
		name string
		call func(llmproxyclient.Client) error
	}{
		{"capabilities", func(client llmproxyclient.Client) error {
			_, err := client.GetPublicCapabilities(context.Background())
			return err
		}},
		{"asset upload", func(client llmproxyclient.Client) error {
			_, err := client.UploadAsset(context.Background(), llmproxyclient.AssetUploadInput{MIMEType: "image/png", Data: []byte("controlled image bytes")})
			return err
		}},
		{"media resource", func(client llmproxyclient.Client) error {
			_, err := client.GetAsset(context.Background(), "ast_0123456789abcdef0123456789abcdef")
			return err
		}},
		{"asset download", func(client llmproxyclient.Client) error {
			_, err := client.DownloadAsset(context.Background(), llmproxyclient.Asset{AssetID: "ast_0123456789abcdef0123456789abcdef", MIMEType: "image/png", SizeBytes: 4, State: "available", CreatedAt: now, ExpiresAt: now.Add(time.Hour)})
			return err
		}},
		{"System One", func(client llmproxyclient.Client) error {
			_, err := client.PostSystemOne(context.Background(), []byte(`{}`), llmproxyclient.SystemOneRequestOptions{})
			return err
		}},
	} {
		testingInstance.Run(example.name, func(subTest *testing.T) {
			calls := 0
			client := newPollTestClient(subTest, pollTestBaseURL, pollTestDoer(func(_ *http.Request) *http.Response {
				calls++
				return pollTestResponse(http.StatusTooManyRequests, pollRetryValue, "")
			}))
			err := example.call(client)
			var failure *llmproxyclient.HTTPFailure
			if !errors.As(err, &failure) || !failure.RetryAfter(now).Equal(now.Add(2*time.Minute)) || calls != 1 {
				subTest.Fatalf("completed HTTP failure retry metadata lost: calls=%d err=%v", calls, err)
			}
		})
	}
}

func TestStructuredRequestRetryAfterErrorSnapshotAndReadFault(testingInstance *testing.T) {
	now := time.Date(2026, time.November, 22, 0, 0, 0, 0, time.UTC)
	const uncertainState = "uncertain"
	const uncertainCode = llmproxycontract.ErrorCodeStructuredRequestOutcomeUnknown
	const requestID = "proxy-existing"
	const body = `{"error":{"code":"` + uncertainCode + `","state":"` + uncertainState +
		`","proxy_request_id":"` + requestID + `","cause":"` + uncertainCode + `"}}`
	for _, readFault := range []bool{false, true} {
		testingInstance.Run(fmt.Sprintf("read fault=%t", readFault), func(subTest *testing.T) {
			calls := 0
			client := newPollTestClient(subTest, pollTestBaseURL, pollTestDoer(func(_ *http.Request) *http.Response {
				calls++
				response := pollTestResponse(http.StatusConflict, pollRetryValue, body)
				response.Header.Set(llmproxycontract.HeaderStructuredRequestState, uncertainState)
				if readFault {
					response.Body = pollTruncatedBody(body)
				}
				return response
			}))
			result, err := client.GetStructuredRequest(context.Background(), pollOriginalKey)
			if !errors.Is(err, llmproxyclient.ErrClientHTTPFailure) || !result.RetryAfter(now).Equal(now.Add(2*time.Minute)) || calls != 1 {
				subTest.Fatalf("error snapshot lost safe timing: retry=%v calls=%d err=%v", result.RetryAfter(now), calls, err)
			}
			var failure *llmproxyclient.HTTPFailure
			if readFault {
				if errors.As(err, &failure) || result.State != "" || result.Output != "" {
					subTest.Fatal("a failed body read fabricated completed state or exposed output")
				}
			} else if !errors.As(err, &failure) || result.State != uncertainState || result.ProxyRequestID != requestID || failure.ProxyErrorCode() != uncertainCode {
				subTest.Fatal("completed uncertain response lost its typed classification")
			}
			if strings.Contains(err.Error(), requestID) || !llmproxyclient.StructuredRequestPollAt(now, 1, result, nil).Equal(now.Add(2*time.Minute)) {
				subTest.Fatal("consuming the classified error lost timing or exposed the response")
			}
		})
	}
}
