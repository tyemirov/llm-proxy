package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/tyemirov/llm-proxy/internal/openapitest"
	"github.com/tyemirov/llm-proxy/pkg/llmproxyclient"
	"github.com/tyemirov/llm-proxy/pkg/llmproxycontract"
)

type capturedProxyRequest struct {
	method         string
	path           string
	contentType    string
	accept         string
	authorization  string
	requestTimeout string
	body           string
}

type failingHTTPDoer struct {
	err error
}

func (httpDoer failingHTTPDoer) Do(request *http.Request) (*http.Response, error) {
	return nil, httpDoer.err
}

type readFailHTTPDoer struct{}

func (httpDoer readFailHTTPDoer) Do(request *http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: http.StatusOK, Body: failingReadCloser{}}, nil
}

type failingReadCloser struct{}

func (failingReadCloser) Read(buffer []byte) (int, error) {
	return 0, errors.New("read failed")
}

func (failingReadCloser) Close() error {
	return nil
}

type failingReader struct{}

func (failingReader) Read(buffer []byte) (int, error) {
	return 0, errors.New("stdin failed")
}

type failingWriter struct{}

func (failingWriter) Write(buffer []byte) (int, error) {
	return 0, errors.New("stdout failed")
}

func TestCommandPostsPromptAsV2UserMessage(t *testing.T) {
	capturedRequest := capturedProxyRequest{}
	server := httptest.NewServer(http.HandlerFunc(func(responseWriter http.ResponseWriter, httpRequest *http.Request) {
		bodyBytes, readError := io.ReadAll(httpRequest.Body)
		if readError != nil {
			t.Fatalf("read body: %v", readError)
		}
		capturedRequest = capturedProxyRequest{
			method:         httpRequest.Method,
			path:           httpRequest.URL.RequestURI(),
			contentType:    httpRequest.Header.Get("Content-Type"),
			accept:         httpRequest.Header.Get("Accept"),
			authorization:  httpRequest.Header.Get("Authorization"),
			requestTimeout: httpRequest.Header.Get(llmproxycontract.HeaderRequestTimeoutSeconds),
			body:           string(bodyBytes),
		}
		responseWriter.WriteHeader(http.StatusOK)
		_, _ = responseWriter.Write([]byte("reviewed"))
	}))
	t.Cleanup(server.Close)

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := run(
		[]string{
			"--base-url", server.URL + "/review?prompt=old&model=old&max_tokens=9&reasoning_effort=old&web_search=true&provider=gemini&keep=1",
			"--api-key", "test-secret",
			"--model", " 5.5 ",
			"--prompt", "Проверить текст",
		},
		strings.NewReader(""),
		&stdout,
		&stderr,
		defaultHTTPClientFactory,
	)

	if exitCode != 0 {
		t.Fatalf("exit=%d stderr=%s", exitCode, stderr.String())
	}
	if stdout.String() != "reviewed" {
		t.Fatalf("stdout=%q", stdout.String())
	}
	if capturedRequest.method != http.MethodPost {
		t.Fatalf("method=%q", capturedRequest.method)
	}
	if capturedRequest.contentType != "application/json; charset=utf-8" {
		t.Fatalf("contentType=%q", capturedRequest.contentType)
	}
	if capturedRequest.accept != "text/plain" {
		t.Fatalf("accept=%q", capturedRequest.accept)
	}
	if capturedRequest.requestTimeout != "" {
		t.Fatalf("request timeout header should be omitted: %q", capturedRequest.requestTimeout)
	}
	parsedRequestURL, parseError := url.Parse(capturedRequest.path)
	if parseError != nil {
		t.Fatalf("parse request path: %v", parseError)
	}
	if parsedRequestURL.Path != "/review/v2" {
		t.Fatalf("path=%q", parsedRequestURL.Path)
	}
	queryValues := parsedRequestURL.Query()
	if queryValues.Has("key") || capturedRequest.authorization != "Bearer test-secret" {
		t.Fatalf("key=%q", queryValues.Get("key"))
	}
	if queryValues.Get("format") != "text/plain" {
		t.Fatalf("format=%q", queryValues.Get("format"))
	}
	if queryValues.Get("provider") != "gemini" {
		t.Fatalf("provider=%q", queryValues.Get("provider"))
	}
	if queryValues.Get("keep") != "1" {
		t.Fatalf("keep=%q", queryValues.Get("keep"))
	}
	for _, removedQueryKey := range []string{"prompt", "model", "max_tokens", "reasoning_effort", "web_search"} {
		if queryValues.Has(removedQueryKey) {
			t.Fatalf("query key %s should have been removed", removedQueryKey)
		}
	}
	for _, expectedBodyFragment := range []string{
		`"messages":[{"content":"Проверить текст","role":"user"}]`,
		`"model":"5.5"`,
		`"web_search":false`,
	} {
		if !strings.Contains(capturedRequest.body, expectedBodyFragment) {
			t.Fatalf("body=%s missing %s", capturedRequest.body, expectedBodyFragment)
		}
	}
}

func TestCommandV2ExchangeConformsToCanonicalOpenAPI(t *testing.T) {
	contract, loadError := openapitest.Load(filepath.Join("..", openapitest.CanonicalDocumentPath))
	if loadError != nil {
		t.Fatalf("load canonical OpenAPI contract: %v", loadError)
	}
	server := httptest.NewServer(http.HandlerFunc(func(responseWriter http.ResponseWriter, httpRequest *http.Request) {
		bodyBytes, readError := io.ReadAll(httpRequest.Body)
		if readError != nil {
			t.Fatalf("read body: %v", readError)
		}
		if validationError := contract.ValidateRequest("/v2", httpRequest.Method, httpRequest, bodyBytes); validationError != nil {
			t.Fatalf("CLI request violates OpenAPI: %v", validationError)
		}
		var requestBody map[string]any
		if decodeError := json.Unmarshal(bodyBytes, &requestBody); decodeError != nil {
			t.Fatalf("decode CLI request: %v", decodeError)
		}
		webSearch, webSearchOK := requestBody["web_search"].(bool)
		if !webSearchOK || !webSearch {
			t.Fatalf("CLI web_search=%v must be the JSON boolean true", requestBody["web_search"])
		}
		actualFields := make([]string, 0, len(requestBody))
		for fieldName := range requestBody {
			actualFields = append(actualFields, fieldName)
		}
		sort.Strings(actualFields)
		contractFields, fieldsError := contract.RequestPropertyNames("/v2", http.MethodPost)
		if fieldsError != nil {
			t.Fatalf("OpenAPI v2 fields: %v", fieldsError)
		}
		for _, actualField := range actualFields {
			if !slices.Contains(contractFields, actualField) {
				t.Fatalf("CLI v2 field=%s absent from OpenAPI fields=%v", actualField, contractFields)
			}
		}
		responseBody := []byte("contract-reviewed")
		responseHeader := http.Header{}
		responseHeader.Set(llmproxycontract.HeaderRequestID, "AAAAAAAAAAAAAAAAAAAAAAAAAA")
		responseHeader.Set("Content-Type", "text/plain; charset=utf-8")
		responseHeader.Set(llmproxycontract.HeaderRequestTimeoutSeconds, "9")
		if validationError := contract.ValidateResponse("/v2", http.MethodPost, http.StatusOK, responseHeader, responseBody); validationError != nil {
			t.Fatalf("CLI success fixture violates OpenAPI: %v", validationError)
		}
		for headerName, headerValues := range responseHeader {
			responseWriter.Header()[headerName] = headerValues
		}
		_, _ = responseWriter.Write(responseBody)
	}))
	t.Cleanup(server.Close)

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := run(
		[]string{
			"--base-url", server.URL,
			"--api-key", "test-secret",
			"--provider", "openai",
			"--model", "gpt-5.5",
			"--prompt", "Check the canonical contract.",
			"--web-search",
			"--max-tokens", "42",
			"--reasoning-effort", "high",
			"--request-timeout-seconds", "9",
		},
		strings.NewReader(""),
		&stdout,
		&stderr,
		defaultHTTPClientFactory,
	)

	if exitCode != 0 {
		t.Fatalf("exit=%d stderr=%s", exitCode, stderr.String())
	}
	if stdout.String() != "contract-reviewed" {
		t.Fatalf("stdout=%q", stdout.String())
	}
}

func TestCommandReadsEnvironmentAndStdin(t *testing.T) {
	capturedRequest := capturedProxyRequest{}
	server := httptest.NewServer(http.HandlerFunc(func(responseWriter http.ResponseWriter, httpRequest *http.Request) {
		bodyBytes, readError := io.ReadAll(httpRequest.Body)
		if readError != nil {
			t.Fatalf("read body: %v", readError)
		}
		capturedRequest = capturedProxyRequest{
			path:           httpRequest.URL.RequestURI(),
			authorization:  httpRequest.Header.Get("Authorization"),
			requestTimeout: httpRequest.Header.Get(llmproxycontract.HeaderRequestTimeoutSeconds),
			body:           string(bodyBytes),
		}
		responseWriter.WriteHeader(http.StatusOK)
		_, _ = responseWriter.Write([]byte("stdin-ok"))
	}))
	t.Cleanup(server.Close)
	t.Setenv(envNameBaseURL, server.URL)
	t.Setenv("LLM_PROXY_API_KEY", "env-secret")

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := run([]string{}, strings.NewReader("stdin prompt"), &stdout, &stderr, defaultHTTPClientFactory)

	if exitCode != 0 {
		t.Fatalf("exit=%d stderr=%s", exitCode, stderr.String())
	}
	if stdout.String() != "stdin-ok" {
		t.Fatalf("stdout=%q", stdout.String())
	}
	if strings.Contains(capturedRequest.path, "env-secret") || capturedRequest.authorization != "Bearer env-secret" {
		t.Fatalf("path=%q", capturedRequest.path)
	}
	parsedRequestURL, parseError := url.Parse(capturedRequest.path)
	if parseError != nil {
		t.Fatalf("parse request path: %v", parseError)
	}
	if parsedRequestURL.Path != "/v2" {
		t.Fatalf("path=%q", parsedRequestURL.Path)
	}
	if !strings.Contains(capturedRequest.body, `"messages":[{"content":"stdin prompt","role":"user"}]`) {
		t.Fatalf("body=%s", capturedRequest.body)
	}
}

func TestCommandReadsPromptFileAndOptionalBodyFields(t *testing.T) {
	tempDir := t.TempDir()
	promptPath := filepath.Join(tempDir, "prompt.txt")
	if writeError := os.WriteFile(promptPath, []byte("file prompt"), 0600); writeError != nil {
		t.Fatalf("write prompt: %v", writeError)
	}
	capturedRequest := capturedProxyRequest{}
	server := httptest.NewServer(http.HandlerFunc(func(responseWriter http.ResponseWriter, httpRequest *http.Request) {
		bodyBytes, readError := io.ReadAll(httpRequest.Body)
		if readError != nil {
			t.Fatalf("read body: %v", readError)
		}
		capturedRequest = capturedProxyRequest{
			path:           httpRequest.URL.RequestURI(),
			authorization:  httpRequest.Header.Get("Authorization"),
			requestTimeout: httpRequest.Header.Get(llmproxycontract.HeaderRequestTimeoutSeconds),
			body:           string(bodyBytes),
		}
		responseWriter.WriteHeader(http.StatusOK)
		_, _ = responseWriter.Write([]byte("file-ok"))
	}))
	t.Cleanup(server.Close)

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := run(
		[]string{
			"--base-url", server.URL + "?provider=openai",
			"--api-key", "test-secret",
			"--provider", "deepseek",
			"--prompt-file", promptPath,
			"--web-search",
			"--system-prompt", "Be terse.",
			"--max-tokens", "42",
			"--reasoning-effort", "high",
			"--request-timeout-seconds", "2",
		},
		strings.NewReader(""),
		&stdout,
		&stderr,
		defaultHTTPClientFactory,
	)

	if exitCode != 0 {
		t.Fatalf("exit=%d stderr=%s", exitCode, stderr.String())
	}
	if stdout.String() != "file-ok" {
		t.Fatalf("stdout=%q", stdout.String())
	}
	if !strings.Contains(capturedRequest.path, "provider=deepseek") {
		t.Fatalf("path=%q", capturedRequest.path)
	}
	if strings.Contains(capturedRequest.path, "model=") {
		t.Fatalf("path must omit model query: %q", capturedRequest.path)
	}
	if capturedRequest.requestTimeout != "2" {
		t.Fatalf("request timeout header=%q", capturedRequest.requestTimeout)
	}
	parsedRequestURL, parseError := url.Parse(capturedRequest.path)
	if parseError != nil {
		t.Fatalf("parse request path: %v", parseError)
	}
	if parsedRequestURL.Path != "/v2" {
		t.Fatalf("path=%q", parsedRequestURL.Path)
	}
	for _, expectedBodyFragment := range []string{
		`"messages":[{"content":"Be terse.","role":"system"},{"content":"file prompt","role":"user"}]`,
		`"web_search":true`,
		`"max_tokens":42`,
		`"reasoning_effort":"high"`,
	} {
		if !strings.Contains(capturedRequest.body, expectedBodyFragment) {
			t.Fatalf("body=%s missing %s", capturedRequest.body, expectedBodyFragment)
		}
	}
	if strings.Contains(capturedRequest.body, `"model"`) {
		t.Fatalf("body must omit model when --model is omitted: %s", capturedRequest.body)
	}
}

func TestCommandReadsCurrentModelProfile(t *testing.T) {
	profilePath := filepath.Join(t.TempDir(), "current-model.json")
	replaceCommandModelProfile(t, profilePath, `{"provider":"gemini","model":"gemini-3.5-flash"}`)
	capturedRequests := []capturedProxyRequest{}
	server := httptest.NewServer(http.HandlerFunc(func(responseWriter http.ResponseWriter, httpRequest *http.Request) {
		bodyBytes, readError := io.ReadAll(httpRequest.Body)
		if readError != nil {
			t.Fatalf("read body: %v", readError)
		}
		capturedRequests = append(capturedRequests, capturedProxyRequest{
			path: httpRequest.URL.RequestURI(),
			body: string(bodyBytes),
		})
		_, _ = responseWriter.Write([]byte("profile-ok"))
	}))
	t.Cleanup(server.Close)

	arguments := []string{
		"--base-url", server.URL,
		"--api-key", "test-secret",
		"--model-profile", profilePath,
		"--prompt", "Use the selected model",
	}
	for _, expected := range []struct {
		provider string
		model    string
	}{
		{provider: "gemini", model: "gemini-3.5-flash"},
		{provider: "openai", model: "gpt-5-mini"},
	} {
		var stdout bytes.Buffer
		var stderr bytes.Buffer
		exitCode := run(arguments, strings.NewReader(""), &stdout, &stderr, defaultHTTPClientFactory)
		if exitCode != 0 {
			t.Fatalf("exit=%d stderr=%s", exitCode, stderr.String())
		}
		if stdout.String() != "profile-ok" {
			t.Fatalf("stdout=%q", stdout.String())
		}
		if expected.provider == "gemini" {
			replaceCommandModelProfile(t, profilePath, `{"provider":"openai","model":"gpt-5-mini"}`)
		}
	}

	if len(capturedRequests) != 2 {
		t.Fatalf("requests=%v", capturedRequests)
	}
	for requestIndex, expected := range []struct {
		provider string
		model    string
	}{
		{provider: "gemini", model: "gemini-3.5-flash"},
		{provider: "openai", model: "gpt-5-mini"},
	} {
		parsedURL, parseError := url.Parse(capturedRequests[requestIndex].path)
		if parseError != nil {
			t.Fatalf("parse request %d: %v", requestIndex, parseError)
		}
		if parsedURL.Query().Get("provider") != expected.provider {
			t.Fatalf("request %d provider=%q", requestIndex, parsedURL.Query().Get("provider"))
		}
		if !strings.Contains(capturedRequests[requestIndex].body, `"model":"`+expected.model+`"`) {
			t.Fatalf("request %d body=%s", requestIndex, capturedRequests[requestIndex].body)
		}
	}
}

func TestCommandRejectsCompetingModelProfileSourcesBeforeHTTP(t *testing.T) {
	profilePath := filepath.Join(t.TempDir(), "current-model.json")
	replaceCommandModelProfile(t, profilePath, `{"provider":"gemini","model":"gemini-3.5-flash"}`)
	requestCount := 0
	server := httptest.NewServer(http.HandlerFunc(func(responseWriter http.ResponseWriter, httpRequest *http.Request) {
		requestCount++
		_, _ = responseWriter.Write([]byte("unexpected"))
	}))
	t.Cleanup(server.Close)

	testCases := []struct {
		name        string
		arguments   []string
		errorString string
	}{
		{
			name: "request model",
			arguments: []string{
				"--base-url", server.URL,
				"--api-key", "test-secret",
				"--model-profile", profilePath,
				"--model", "gpt-5-mini",
				"--prompt", "Do not compete",
			},
			errorString: "request model conflicts with model_profile",
		},
		{
			name: "configured provider",
			arguments: []string{
				"--base-url", server.URL,
				"--api-key", "test-secret",
				"--model-profile", profilePath,
				"--provider", "openai",
				"--prompt", "Do not compete",
			},
			errorString: "model_profile_path conflicts with provider",
		},
		{
			name: "base URL provider",
			arguments: []string{
				"--base-url", server.URL + "?provider=openai",
				"--api-key", "test-secret",
				"--model-profile", profilePath,
				"--prompt", "Do not compete",
			},
			errorString: "base_url provider query",
		},
		{
			name: "base URL model",
			arguments: []string{
				"--base-url", server.URL + "?model=gpt-5-mini",
				"--api-key", "test-secret",
				"--model-profile", profilePath,
				"--prompt", "Do not compete",
			},
			errorString: "base_url model query",
		},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			var stdout bytes.Buffer
			var stderr bytes.Buffer
			exitCode := run(testCase.arguments, strings.NewReader(""), &stdout, &stderr, defaultHTTPClientFactory)
			if exitCode != 1 {
				t.Fatalf("exit=%d stdout=%s stderr=%s", exitCode, stdout.String(), stderr.String())
			}
			if !strings.Contains(stderr.String(), testCase.errorString) {
				t.Fatalf("stderr=%q missing %q", stderr.String(), testCase.errorString)
			}
			if requestCount != 0 {
				t.Fatalf("competing input reached HTTP; request count=%d", requestCount)
			}
		})
	}
}

func TestCommandRejectsInvalidInputs(t *testing.T) {
	t.Setenv(envNameBaseURL, "")
	t.Setenv("LLM_PROXY_API_KEY", "")

	testCases := []struct {
		name        string
		arguments   []string
		stdin       io.Reader
		errorString string
	}{
		{
			name:        "conflicting prompt sources",
			arguments:   []string{"--base-url", "http://example.test", "--api-key", "sekret", "--prompt", "a", "--prompt-file", "b"},
			stdin:       strings.NewReader(""),
			errorString: "llm_proxy_client_prompt_source_conflict",
		},
		{
			name:        "missing base url",
			arguments:   []string{"--api-key", "sekret", "--prompt", "prompt"},
			stdin:       strings.NewReader(""),
			errorString: "missing base_url",
		},
		{
			name:        "invalid base scheme",
			arguments:   []string{"--base-url", "ftp://example.test", "--api-key", "sekret", "--prompt", "prompt"},
			stdin:       strings.NewReader(""),
			errorString: "base_url must use http or https",
		},
		{
			name:        "malformed base url",
			arguments:   []string{"--base-url", "http://[::1", "--api-key", "sekret", "--prompt", "prompt"},
			stdin:       strings.NewReader(""),
			errorString: "parse base_url",
		},
		{
			name:        "missing base host",
			arguments:   []string{"--base-url", "http:///proxy", "--api-key", "sekret", "--prompt", "prompt"},
			stdin:       strings.NewReader(""),
			errorString: "base_url must include host",
		},
		{
			name:        "missing secret",
			arguments:   []string{"--base-url", "http://example.test", "--prompt", "prompt"},
			stdin:       strings.NewReader(""),
			errorString: "missing secret",
		},
		{
			name:        "invalid request timeout",
			arguments:   []string{"--base-url", "http://example.test", "--api-key", "sekret", "--prompt", "prompt", "--request-timeout-seconds", "0"},
			stdin:       strings.NewReader(""),
			errorString: "request_timeout_seconds must be positive",
		},
		{
			name:        "obsolete timeout flag",
			arguments:   []string{"--base-url", "http://example.test", "--api-key", "sekret", "--prompt", "prompt", "--timeout", "1s"},
			stdin:       strings.NewReader(""),
			errorString: "unknown flag: --timeout",
		},
		{
			name:        "missing prompt",
			arguments:   []string{"--base-url", "http://example.test", "--api-key", "sekret"},
			stdin:       strings.NewReader(""),
			errorString: "missing prompt",
		},
		{
			name:        "negative max tokens",
			arguments:   []string{"--base-url", "http://example.test", "--api-key", "sekret", "--prompt", "prompt", "--max-tokens", "-1"},
			stdin:       strings.NewReader(""),
			errorString: "max_tokens must be positive",
		},
		{
			name:        "blank reasoning effort",
			arguments:   []string{"--base-url", "http://example.test", "--api-key", "sekret", "--prompt", "prompt", "--reasoning-effort", ""},
			stdin:       strings.NewReader(""),
			errorString: "reasoning_effort must be nonblank",
		},
		{
			name:        "missing prompt file",
			arguments:   []string{"--base-url", "http://example.test", "--api-key", "sekret", "--prompt-file", "/missing/prompt.txt"},
			stdin:       strings.NewReader(""),
			errorString: "llm_proxy_client_prompt_file_read_failed",
		},
		{
			name:        "stdin read failure",
			arguments:   []string{"--base-url", "http://example.test", "--api-key", "sekret"},
			stdin:       failingReader{},
			errorString: "llm_proxy_client_stdin_read_failed",
		},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			var stdout bytes.Buffer
			var stderr bytes.Buffer
			exitCode := run(testCase.arguments, testCase.stdin, &stdout, &stderr, defaultHTTPClientFactory)
			if exitCode != 1 {
				t.Fatalf("exit=%d stdout=%s stderr=%s", exitCode, stdout.String(), stderr.String())
			}
			if !strings.Contains(stderr.String(), testCase.errorString) {
				t.Fatalf("stderr=%q missing %q", stderr.String(), testCase.errorString)
			}
		})
	}
}

func TestCommandReportsProxyAndIOErrors(t *testing.T) {
	t.Run("proxy status", func(t *testing.T) {
		contract, loadError := openapitest.Load(filepath.Join("..", openapitest.CanonicalDocumentPath))
		if loadError != nil {
			t.Fatalf("load canonical OpenAPI contract: %v", loadError)
		}
		server := httptest.NewServer(http.HandlerFunc(func(responseWriter http.ResponseWriter, httpRequest *http.Request) {
			bodyBytes, readError := io.ReadAll(httpRequest.Body)
			if readError != nil {
				t.Fatalf("read body: %v", readError)
			}
			if validationError := contract.ValidateRequest("/v2", httpRequest.Method, httpRequest, bodyBytes); validationError != nil {
				t.Fatalf("CLI error request violates OpenAPI: %v", validationError)
			}
			responseBody := []byte(`{"error":{"code":"provider_error","provider":"openai","upstream_status":503,"retryable":true,"request_id":"fixture-request-id","retry_after":null}}`)
			responseHeader := http.Header{}
			responseHeader.Set(llmproxycontract.HeaderRequestID, "AAAAAAAAAAAAAAAAAAAAAAAAAA")
			responseHeader.Set("Content-Type", "application/json; charset=utf-8")
			responseHeader.Set(llmproxycontract.HeaderRequestID, "fixture-request-id")
			responseHeader.Set(llmproxycontract.HeaderRequestTimeoutSeconds, "360")
			if validationError := contract.ValidateResponse("/v2", http.MethodPost, http.StatusBadGateway, responseHeader, responseBody); validationError != nil {
				t.Fatalf("CLI error fixture violates OpenAPI: %v", validationError)
			}
			for headerName, headerValues := range responseHeader {
				responseWriter.Header()[headerName] = headerValues
			}
			responseWriter.WriteHeader(http.StatusBadGateway)
			_, _ = responseWriter.Write(responseBody)
		}))
		t.Cleanup(server.Close)

		var stdout bytes.Buffer
		var stderr bytes.Buffer
		exitCode := run(
			[]string{"--base-url", server.URL, "--api-key", "sekret", "--prompt", "prompt"},
			strings.NewReader(""),
			&stdout,
			&stderr,
			defaultHTTPClientFactory,
		)
		if exitCode != 1 {
			t.Fatalf("exit=%d", exitCode)
		}
		if !strings.Contains(stderr.String(), "status=502") {
			t.Fatalf("stderr=%q", stderr.String())
		}
	})
	t.Run("transport", func(t *testing.T) {
		var stdout bytes.Buffer
		var stderr bytes.Buffer
		exitCode := run(
			[]string{"--base-url", "http://example.test", "--api-key", "sekret", "--prompt", "prompt"},
			strings.NewReader(""),
			&stdout,
			&stderr,
			func() llmproxyclient.HTTPDoer {
				return failingHTTPDoer{err: errors.New("transport failed")}
			},
		)
		if exitCode != 1 {
			t.Fatalf("exit=%d", exitCode)
		}
		if !strings.Contains(stderr.String(), "transport failed") {
			t.Fatalf("stderr=%q", stderr.String())
		}
	})
	t.Run("read response", func(t *testing.T) {
		var stdout bytes.Buffer
		var stderr bytes.Buffer
		exitCode := run(
			[]string{"--base-url", "http://example.test", "--api-key", "sekret", "--prompt", "prompt"},
			strings.NewReader(""),
			&stdout,
			&stderr,
			func() llmproxyclient.HTTPDoer {
				return readFailHTTPDoer{}
			},
		)
		if exitCode != 1 {
			t.Fatalf("exit=%d", exitCode)
		}
		if !strings.Contains(stderr.String(), "read response body") {
			t.Fatalf("stderr=%q", stderr.String())
		}
	})
	t.Run("missing http client", func(t *testing.T) {
		var stdout bytes.Buffer
		var stderr bytes.Buffer
		exitCode := run(
			[]string{"--base-url", "http://example.test", "--api-key", "sekret", "--prompt", "prompt"},
			strings.NewReader(""),
			&stdout,
			&stderr,
			func() llmproxyclient.HTTPDoer {
				return nil
			},
		)
		if exitCode != 1 {
			t.Fatalf("exit=%d", exitCode)
		}
		if !strings.Contains(stderr.String(), "missing http client") {
			t.Fatalf("stderr=%q", stderr.String())
		}
	})
	t.Run("stdout", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(responseWriter http.ResponseWriter, httpRequest *http.Request) {
			responseWriter.WriteHeader(http.StatusOK)
			_, _ = responseWriter.Write([]byte("ok"))
		}))
		t.Cleanup(server.Close)

		var stderr bytes.Buffer
		exitCode := run(
			[]string{"--base-url", server.URL, "--api-key", "sekret", "--prompt", "prompt"},
			strings.NewReader(""),
			failingWriter{},
			&stderr,
			defaultHTTPClientFactory,
		)
		if exitCode != 1 {
			t.Fatalf("exit=%d", exitCode)
		}
		if !strings.Contains(stderr.String(), "llm_proxy_client_stdout_write_failed") {
			t.Fatalf("stderr=%q", stderr.String())
		}
	})
}

func replaceCommandModelProfile(t *testing.T, profilePath string, profileDocument string) {
	t.Helper()
	replacementPath := filepath.Join(filepath.Dir(profilePath), "next-model.json")
	if writeError := os.WriteFile(replacementPath, []byte(profileDocument), 0600); writeError != nil {
		t.Fatalf("write replacement model profile: %v", writeError)
	}
	if renameError := os.Rename(replacementPath, profilePath); renameError != nil {
		t.Fatalf("replace model profile: %v", renameError)
	}
}
