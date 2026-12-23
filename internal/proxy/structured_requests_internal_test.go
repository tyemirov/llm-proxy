package proxy

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/tyemirov/llm-proxy/pkg/llmproxycontract"
	"go.uber.org/zap"
)

type structuredRouteAdapter func(context.Context, *providerRouter, chatRequestParameters, *zap.SugaredLogger) (textGenerationResult, error)

func (adapter structuredRouteAdapter) generateText(requestContext context.Context, router *providerRouter, request chatRequestParameters, logger *zap.SugaredLogger) (textGenerationResult, error) {
	return adapter(requestContext, router, request, logger)
}

func TestStructuredRequestStoreLifecycle(testingInstance *testing.T) {
	assetRoot := testingInstance.TempDir()
	store, storeError := newStructuredRequestStore(assetRoot, 3600, nil)
	if storeError != nil {
		testingInstance.Fatal(storeError)
	}
	requestTenant := structuredTestTenant(testingInstance, "tenant-one")
	otherTenant := structuredTestTenant(testingInstance, "tenant-two")
	intent := structuredRequestIntent("openai", "gpt-5.5", []byte(`{"messages":[{"content":"review","role":"user"}]}`))
	if intent != structuredRequestIntent("openai", "gpt-5.5", []byte(`{"messages":[{"content":"review","role":"user"}]}`)) || !digestPattern.MatchString(intent) {
		testingInstance.Fatalf("intent=%q", intent)
	}

	record, created, beginError := store.begin(requestTenant, "review:key-1", intent, "openai", "gpt-5.5", "proxy-1")
	if beginError != nil || !created || record.State != structuredRequestStateNotDispatched {
		testingInstance.Fatalf("record=%+v created=%t error=%v", record, created, beginError)
	}
	if duplicate, duplicateCreated, duplicateError := store.begin(requestTenant, "review:key-1", intent, "openai", "gpt-5.5", "proxy-2"); duplicateError != nil || duplicateCreated || duplicate.ProxyRequestID != "proxy-1" {
		testingInstance.Fatalf("duplicate=%+v created=%t error=%v", duplicate, duplicateCreated, duplicateError)
	}
	if _, _, conflictError := store.begin(requestTenant, "review:key-1", strings.Repeat("a", 64), "openai", "gpt-5.5", "proxy-3"); !errors.Is(conflictError, errStructuredRequestConflict) {
		testingInstance.Fatalf("conflict error=%v", conflictError)
	}
	if _, lookupError := store.lookup(otherTenant, "review:key-1"); !errors.Is(lookupError, errStructuredRequestNotFound) {
		testingInstance.Fatalf("other tenant lookup error=%v", lookupError)
	}
	claimed, claimError := store.claimDispatch(testingInstance.Context(), requestTenant, "review:key-1", intent)
	if claimError != nil || !claimed {
		testingInstance.Fatalf("claimed=%t error=%v", claimed, claimError)
	}
	claimed, claimError = store.claimDispatch(testingInstance.Context(), requestTenant, "review:key-1", intent)
	if claimError != nil || claimed {
		testingInstance.Fatalf("second claim=%t error=%v", claimed, claimError)
	}
	if succeedError := store.succeed(requestTenant, "review:key-1", intent, `not-json`); succeedError == nil {
		testingInstance.Fatal("invalid result must fail")
	}
	if succeedError := store.succeed(requestTenant, "review:key-1", intent, `{"decision":"pass"}`); succeedError != nil {
		testingInstance.Fatal(succeedError)
	}
	succeeded, lookupError := store.lookup(requestTenant, "review:key-1")
	if lookupError != nil || succeeded.State != structuredRequestStateSucceeded || !jsonEqual(succeeded.Result, []byte(`{"decision":"pass"}`)) || succeeded.StatusCode != http.StatusOK {
		testingInstance.Fatalf("succeeded=%+v error=%v", succeeded, lookupError)
	}

	failureIntent := structuredRequestIntent("anthropic", "claude", []byte(`{"messages":[]}`))
	_, _, _ = store.begin(requestTenant, "review:key-2", failureIntent, "anthropic", "claude", "proxy-2")
	if failError := store.fail(requestTenant, "review:key-2", failureIntent, structuredFailure{status: http.StatusTooManyRequests, submissionRejected: true}); failError != nil {
		testingInstance.Fatal(failError)
	}
	failed, _ := store.lookup(requestTenant, "review:key-2")
	if failed.State != structuredRequestStateFailed || failed.FailureCode != "provider_rate_limited" {
		testingInstance.Fatalf("failed=%+v", failed)
	}
	retried, retryCreated, retryError := store.begin(requestTenant, "review:key-2", failureIntent, "anthropic", "claude", "proxy-2-retry")
	if retryError != nil || !retryCreated || retried.State != structuredRequestStateNotDispatched || retried.ProxyRequestID != "proxy-2-retry" || retried.StatusCode != 0 || retried.CompletedAt != "" {
		testingInstance.Fatalf("retried=%+v created=%t error=%v", retried, retryCreated, retryError)
	}

	unknownIntent := structuredRequestIntent("gemini", "gemini-3", []byte(`{"messages":[]}`))
	_, _, _ = store.begin(requestTenant, "review:key-3", unknownIntent, "gemini", "gemini-3", "proxy-3")
	if unknownError := store.uncertain(requestTenant, "review:key-3", unknownIntent); unknownError != nil {
		testingInstance.Fatal(unknownError)
	}
	unknown, _ := store.lookup(requestTenant, "review:key-3")
	if unknown.State != structuredRequestStateUncertain || unknown.StatusCode != http.StatusConflict {
		testingInstance.Fatalf("unknown=%+v", unknown)
	}

	rootInfo, rootError := os.Stat(filepath.Join(assetRoot, structuredRequestDirectoryName))
	if rootError != nil || rootInfo.Mode().Perm() != 0o700 {
		testingInstance.Fatalf("root mode=%v error=%v", rootInfo.Mode(), rootError)
	}
	recordPath, _ := store.recordPath(sha256Hex(requestTenant.identifier.string()), sha256Hex("review:key-1"), false)
	recordInfo, recordError := os.Stat(recordPath)
	if recordError != nil || recordInfo.Mode().Perm() != 0o600 {
		testingInstance.Fatalf("record mode=%v error=%v", recordInfo.Mode(), recordError)
	}
}

func TestStructuredRequestStoreRuntimeRetention(testingInstance *testing.T) {
	currentTime := time.Date(2026, time.August, 18, 12, 0, 0, 0, time.UTC)
	store, storeError := newStructuredRequestStore(testingInstance.TempDir(), 10, nil)
	if storeError != nil {
		testingInstance.Fatal(storeError)
	}
	store.now = func() time.Time { return currentTime }
	requestTenant := structuredTestTenant(testingInstance, "runtime-retention")
	intent := structuredRequestIntent("openai", "gpt", []byte(`{"request":1}`))

	_, _, _ = store.begin(requestTenant, "lookup-expired", intent, "openai", "gpt", "proxy-lookup")
	_ = store.succeed(requestTenant, "lookup-expired", intent, `{"result":1}`)
	currentTime = currentTime.Add(10 * time.Second)
	if _, lookupError := store.lookup(requestTenant, "lookup-expired"); !errors.Is(lookupError, errStructuredRequestNotFound) {
		testingInstance.Fatalf("expired lookup error=%v", lookupError)
	}

	_, _, _ = store.begin(requestTenant, "submission-expired", intent, "openai", "gpt", "proxy-old")
	_ = store.succeed(requestTenant, "submission-expired", intent, `{"result":2}`)
	currentTime = currentTime.Add(10 * time.Second)
	replacementIntent := structuredRequestIntent("openai", "gpt", []byte(`{"request":2}`))
	replacement, created, beginError := store.begin(requestTenant, "submission-expired", replacementIntent, "openai", "gpt", "proxy-new")
	if beginError != nil || !created || replacement.IntentSHA256 != replacementIntent || replacement.ProxyRequestID != "proxy-new" {
		testingInstance.Fatalf("replacement=%+v created=%t error=%v", replacement, created, beginError)
	}

	_, _, _ = store.begin(requestTenant, "failed-expired", intent, "openai", "gpt", "proxy-failed")
	_ = store.fail(requestTenant, "failed-expired", intent, structuredFailure{status: http.StatusBadGateway})
	currentTime = currentTime.Add(10 * time.Second)
	if _, lookupError := store.lookup(requestTenant, "failed-expired"); !errors.Is(lookupError, errStructuredRequestNotFound) {
		testingInstance.Fatalf("expired failed lookup error=%v", lookupError)
	}

	_, _, _ = store.begin(requestTenant, "uncertain-retained", intent, "openai", "gpt", "proxy-uncertain")
	_ = store.uncertain(requestTenant, "uncertain-retained", intent)
	_, _, _ = store.begin(requestTenant, "active-retained", intent, "openai", "gpt", "proxy-active")
	_, _ = store.claimDispatch(testingInstance.Context(), requestTenant, "active-retained", intent)
	_, _, _ = store.begin(requestTenant, "abandoned-expired", intent, "openai", "gpt", "proxy-abandoned")
	currentTime = currentTime.Add(10 * time.Second)
	uncertain, uncertainError := store.lookup(requestTenant, "uncertain-retained")
	active, activeError := store.lookup(requestTenant, "active-retained")
	if uncertainError != nil || uncertain.State != structuredRequestStateUncertain || activeError != nil || active.State != structuredRequestStateDispatched {
		testingInstance.Fatalf("uncertain=%+v error=%v active=%+v error=%v", uncertain, uncertainError, active, activeError)
	}
	if _, lookupError := store.lookup(requestTenant, "abandoned-expired"); !errors.Is(lookupError, errStructuredRequestNotFound) {
		testingInstance.Fatalf("expired request without a dispatch error=%v", lookupError)
	}

	store.retention = 0
	_, _, _ = store.begin(requestTenant, "retention-disabled", intent, "openai", "gpt", "proxy-disabled")
	_ = store.succeed(requestTenant, "retention-disabled", intent, `{"result":3}`)
	currentTime = currentTime.Add(time.Hour)
	if record, lookupError := store.lookup(requestTenant, "retention-disabled"); lookupError != nil || record.State != structuredRequestStateSucceeded {
		testingInstance.Fatalf("retention-disabled record=%+v error=%v", record, lookupError)
	}
}

func TestStructuredRequestStoreRecoveryAndSafety(testingInstance *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	activeRoot := testingInstance.TempDir()
	active, activeError := newStructuredRequestStore(activeRoot, 3600, nil)
	if activeError != nil {
		testingInstance.Fatal(activeError)
	}
	active.now = func() time.Time { return now }
	requestTenant := structuredTestTenant(testingInstance, "recovery")
	intent := structuredRequestIntent("openai", "gpt", []byte(`{}`))
	_, _, _ = active.begin(requestTenant, "active", intent, "openai", "gpt", "proxy-active")
	_, _ = active.claimDispatch(testingInstance.Context(), requestTenant, "active", intent)
	_, _, _ = active.begin(requestTenant, "not-dispatched", intent, "openai", "gpt", "proxy-not-dispatched")
	_, _, _ = active.begin(requestTenant, "terminal", intent, "openai", "gpt", "proxy-terminal")
	_ = active.succeed(requestTenant, "terminal", intent, `{"ok":true}`)
	activePath, _ := active.recordPath(sha256Hex(requestTenant.identifier.string()), sha256Hex("active"), false)
	interruptedTempPath := filepath.Join(filepath.Dir(activePath), ".structured-request-123456789.tmp")
	if writeError := os.WriteFile(interruptedTempPath, []byte(`{"interrupted":true}`), 0o600); writeError != nil {
		testingInstance.Fatal(writeError)
	}
	abandonedAt := time.Now().Add(-2 * structuredRequestStageLifetime)
	if timeError := os.Chtimes(interruptedTempPath, abandonedAt, abandonedAt); timeError != nil {
		testingInstance.Fatal(timeError)
	}
	stagedPath := filepath.Join(filepath.Dir(activePath), ".structured-request-987654321.tmp")
	if writeError := os.WriteFile(stagedPath, []byte(`{"staged":true}`), 0o600); writeError != nil {
		testingInstance.Fatal(writeError)
	}
	recovered, recoveredError := newStructuredRequestStore(activeRoot, 3600, nil)
	if recoveredError != nil {
		testingInstance.Fatal(recoveredError)
	}
	if scanError := recovered.scan(testingInstance.Context()); scanError != nil {
		testingInstance.Fatal(scanError)
	}
	activeRecord, _ := recovered.lookup(requestTenant, "active")
	notDispatchedRecord, _ := recovered.lookup(requestTenant, "not-dispatched")
	terminalRecord, _ := recovered.lookup(requestTenant, "terminal")
	if activeRecord.State != structuredRequestStateUncertain || activeRecord.FailureCode != "structured_request_interrupted" || notDispatchedRecord.State != structuredRequestStateNotDispatched || terminalRecord.State != structuredRequestStateSucceeded {
		testingInstance.Fatalf("active=%+v not_dispatched=%+v terminal=%+v", activeRecord, notDispatchedRecord, terminalRecord)
	}
	if _, statError := os.Stat(interruptedTempPath); !os.IsNotExist(statError) {
		testingInstance.Fatalf("interrupted temporary file still exists: %v", statError)
	}
	if _, statError := os.Stat(stagedPath); statError != nil {
		testingInstance.Fatalf("the scan removed a file that a worker can publish: %v", statError)
	}

	expiredRoot := testingInstance.TempDir()
	expired, _ := newStructuredRequestStore(expiredRoot, 1, nil)
	expired.now = func() time.Time { return now.Add(-time.Hour) }
	_, _, _ = expired.begin(requestTenant, "expired", intent, "openai", "gpt", "proxy-expired")
	_, _, _ = expired.begin(requestTenant, "expired-dispatched", intent, "openai", "gpt", "proxy-dispatched")
	_, _ = expired.claimDispatch(testingInstance.Context(), requestTenant, "expired-dispatched", intent)
	_, _, _ = expired.begin(requestTenant, "expired-uncertain", intent, "openai", "gpt", "proxy-uncertain")
	_ = expired.uncertain(requestTenant, "expired-uncertain", intent)
	reloaded, reloadError := newStructuredRequestStore(expiredRoot, 1, nil)
	if reloadError != nil {
		testingInstance.Fatal(reloadError)
	}
	if scanError := reloaded.scan(testingInstance.Context()); scanError != nil {
		testingInstance.Fatal(scanError)
	}
	expiredPath, _ := reloaded.recordPath(sha256Hex(requestTenant.identifier.string()), sha256Hex("expired"), false)
	if _, statError := os.Stat(expiredPath); !os.IsNotExist(statError) {
		testingInstance.Fatalf("the scan kept an expired record: %v", statError)
	}
	if _, lookupError := reloaded.lookup(requestTenant, "expired"); !errors.Is(lookupError, errStructuredRequestNotFound) {
		testingInstance.Fatalf("expired lookup=%v", lookupError)
	}
	for _, key := range []string{"expired-dispatched", "expired-uncertain"} {
		record, lookupError := reloaded.lookup(requestTenant, key)
		if lookupError != nil || record.State != structuredRequestStateUncertain {
			testingInstance.Fatalf("retained uncertain key=%s record=%+v error=%v", key, record, lookupError)
		}
	}

	for _, unsafe := range []struct {
		name  string
		setup func(string) error
	}{
		{name: "file root", setup: func(root string) error {
			return os.WriteFile(filepath.Join(root, structuredRequestDirectoryName), []byte("file"), 0o600)
		}},
		{name: "symlink root", setup: func(root string) error { return os.Symlink(root, filepath.Join(root, structuredRequestDirectoryName)) }},
	} {
		testingInstance.Run(unsafe.name, func(subtest *testing.T) {
			root := subtest.TempDir()
			if setupError := unsafe.setup(root); setupError != nil {
				subtest.Fatal(setupError)
			}
			if _, storeError := newStructuredRequestStore(root, 1, nil); storeError == nil {
				subtest.Fatal("unsafe root must fail")
			}
		})
	}
}

func TestStructuredRequestRecordValidationAndIOFailures(testingInstance *testing.T) {
	valid := structuredRequestRecord{
		Schema: structuredRequestRecordSchema, TenantSHA256: strings.Repeat("a", 64), IdempotencySHA256: strings.Repeat("b", 64),
		IntentSHA256: strings.Repeat("c", 64), Provider: "openai", Model: "gpt", ProxyRequestID: "proxy",
		State: structuredRequestStateNotDispatched, StartedAt: time.Now().UTC().Format(time.RFC3339Nano), UpdatedAt: time.Now().UTC().Format(time.RFC3339Nano),
	}
	invalidRecords := []structuredRequestRecord{
		{},
		withStructuredRecord(valid, func(record *structuredRequestRecord) { record.RetryAt = time.Now() }),
		withStructuredRecord(valid, func(record *structuredRequestRecord) { record.SubmissionRejected = true }),
		withStructuredRecord(valid, func(record *structuredRequestRecord) {
			record.State = structuredRequestStateFailed
			record.StatusCode = http.StatusBadGateway
			record.CompletedAt = record.UpdatedAt
			record.FailureCode = llmproxycontract.ErrorCodeProviderError
			record.SubmissionRejected = true
		}),
		withStructuredRecord(valid, func(record *structuredRequestRecord) { record.CompletedAt = "now" }),
		withStructuredRecord(valid, func(record *structuredRequestRecord) {
			record.State = structuredRequestStateSucceeded
			record.StatusCode = 200
			record.CompletedAt = "now"
			record.Result = []byte(`bad`)
		}),
		withStructuredRecord(valid, func(record *structuredRequestRecord) {
			record.State = structuredRequestStateFailed
			record.StatusCode = 0
			record.CompletedAt = "now"
			record.FailureCode = "failed"
		}),
		withStructuredRecord(valid, func(record *structuredRequestRecord) { record.State = "new" }),
	}
	for index, record := range invalidRecords {
		if validationError := validateStructuredRequestRecord(record); validationError == nil {
			testingInstance.Fatalf("invalid record case=%d", index)
		}
	}

	directory := testingInstance.TempDir()
	path := filepath.Join(directory, "record.json")
	if publishError := publishStructuredRequestRecord(path, valid); publishError != nil {
		testingInstance.Fatal(publishError)
	}
	read, readError := readStructuredRequestRecord(path)
	if readError != nil || read.State != structuredRequestStateNotDispatched {
		testingInstance.Fatalf("read=%+v error=%v", read, readError)
	}
	if publishError := publishStructuredRequestRecord(filepath.Join(directory, "invalid.json"), structuredRequestRecord{}); publishError == nil {
		testingInstance.Fatal("invalid publish must fail")
	}
	if publishError := publishStructuredRequestRecord(filepath.Join(directory, "missing", "record.json"), valid); publishError == nil {
		testingInstance.Fatal("missing directory publish must fail")
	}

	badPaths := []struct {
		name  string
		setup func(string) error
	}{
		{name: "directory", setup: func(path string) error { return os.Mkdir(path, 0o700) }},
		{name: "trailing", setup: func(path string) error { return os.WriteFile(path, []byte(`{"schema":"x"} {}`), 0o600) }},
		{name: "invalid json", setup: func(path string) error { return os.WriteFile(path, []byte(`{`), 0o600) }},
		{name: "invalid record", setup: func(path string) error { return os.WriteFile(path, []byte(`{}`), 0o600) }},
	}
	for _, badPath := range badPaths {
		testingInstance.Run(badPath.name, func(subtest *testing.T) {
			bad := filepath.Join(subtest.TempDir(), "record.json")
			if setupError := badPath.setup(bad); setupError != nil {
				subtest.Fatal(setupError)
			}
			if _, readError := readStructuredRequestRecord(bad); readError == nil {
				subtest.Fatal("unsafe record must fail")
			}
		})
	}
	if _, readError := readStructuredRequestRecord(filepath.Join(directory, "missing.json")); !os.IsNotExist(readError) {
		testingInstance.Fatalf("missing read error=%v", readError)
	}
}

func TestStructuredRequestStoreInjectedFailures(testingInstance *testing.T) {
	requestTenant := structuredTestTenant(testingInstance, "failures")
	intent := structuredRequestIntent("openai", "gpt", []byte(`{}`))
	store, _ := newStructuredRequestStore(testingInstance.TempDir(), 10, nil)
	store.publish = func(string, structuredRequestRecord) error { return errors.New("publish failed") }
	if _, _, beginError := store.begin(requestTenant, "key", intent, "openai", "gpt", "proxy"); beginError == nil {
		testingInstance.Fatal("begin publish failure missing")
	}
	store, _ = newStructuredRequestStore(testingInstance.TempDir(), 10, nil)
	_, _, _ = store.begin(requestTenant, "key", intent, "openai", "gpt", "proxy")
	store.publish = func(string, structuredRequestRecord) error { return errors.New("publish failed") }
	if _, claimError := store.claimDispatch(testingInstance.Context(), requestTenant, "key", intent); claimError == nil {
		testingInstance.Fatal("transition publish failure missing")
	}
	store.read = func(string) (structuredRequestRecord, error) {
		return structuredRequestRecord{}, errors.New("read failed")
	}
	if _, lookupError := store.lookup(requestTenant, "key"); lookupError == nil {
		testingInstance.Fatal("lookup read failure missing")
	}
	if _, transitionError := store.transition(requestTenant, "key", intent, func(*structuredRequestRecord, time.Time) bool { return true }); transitionError == nil {
		testingInstance.Fatal("transition read failure missing")
	}
	if _, pathError := store.recordPath("bad", strings.Repeat("b", 64), false); pathError == nil {
		testingInstance.Fatal("invalid digest must fail")
	}
}

func TestStructuredRequestStatusHandler(testingInstance *testing.T) {
	gin.SetMode(gin.TestMode)
	store, _ := newStructuredRequestStore(testingInstance.TempDir(), 10, nil)
	requestTenant := structuredTestTenant(testingInstance, "handler")
	intent := structuredRequestIntent("openai", "gpt", []byte(`{}`))
	_, _, _ = store.begin(requestTenant, "pending", intent, "openai", "gpt", "proxy-pending")
	store.now = func() time.Time { return time.Now().UTC().Add(time.Second) }

	testCases := []struct {
		name       string
		key        string
		headerFunc func(http.Header)
		statusCode int
		contains   string
	}{
		{name: "invalid", headerFunc: func(http.Header) {}, statusCode: 400, contains: "invalid_idempotency_key"},
		{name: "duplicate header", headerFunc: func(header http.Header) {
			header.Add(llmproxycontract.HeaderIdempotencyKey, "one")
			header.Add(llmproxycontract.HeaderIdempotencyKey, "two")
		}, statusCode: 400, contains: "invalid_idempotency_key"},
		{name: "missing", key: "missing", statusCode: 404, contains: "structured_request_not_found"},
		{name: "pending", key: "pending", statusCode: 202, contains: `"state":"not_dispatched"`},
	}
	for _, testCase := range testCases {
		testingInstance.Run(testCase.name, func(subtest *testing.T) {
			request := httptest.NewRequest(http.MethodGet, "/v2/requests", nil)
			if testCase.key != "" {
				request.Header.Set(llmproxycontract.HeaderIdempotencyKey, testCase.key)
			}
			if testCase.headerFunc != nil {
				testCase.headerFunc(request.Header)
			}
			response := httptest.NewRecorder()
			contextValue, _ := gin.CreateTestContext(response)
			contextValue.Request = request
			contextValue.Set(contextKeyTenant, requestTenant)
			structuredRequestStatusHandler(store)(contextValue)
			if response.Code != testCase.statusCode || !strings.Contains(response.Body.String(), testCase.contains) || response.Header().Get(headerCacheControl) != cacheControlNoStore {
				subtest.Fatalf("status=%d body=%s cache_control=%q", response.Code, response.Body.String(), response.Header().Get(headerCacheControl))
			}
		})
	}

	store.read = func(string) (structuredRequestRecord, error) {
		return structuredRequestRecord{}, errors.New("store failed")
	}
	request := httptest.NewRequest(http.MethodGet, "/v2/requests", nil)
	request.Header.Set(llmproxycontract.HeaderIdempotencyKey, "pending")
	response := httptest.NewRecorder()
	contextValue, _ := gin.CreateTestContext(response)
	contextValue.Request = request
	contextValue.Set(contextKeyTenant, requestTenant)
	structuredRequestStatusHandler(store)(contextValue)
	if response.Code != 500 || !strings.Contains(response.Body.String(), "structured_request_store_error") || response.Header().Get(headerCacheControl) != cacheControlNoStore {
		testingInstance.Fatalf("status=%d body=%s cache_control=%q", response.Code, response.Body.String(), response.Header().Get(headerCacheControl))
	}
}

func TestStructuredRequestRetryAfter(t *testing.T) {
	start := time.Date(2030, time.June, 1, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name             string
		upstream, status int
		retryAfter       string
		retention        int
	}{
		{"unavailable", 503, 503, "120", 3600},
		{"rate limited until date", 429, 429, start.Add(2 * time.Minute).Format(http.TimeFormat), 3600},
		{"incomplete request outlives retention", 408, 504, "120", 30},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store, err := newStructuredRequestStore(t.TempDir(), tc.retention, nil)
			if err != nil {
				t.Fatal(err)
			}
			now := start
			store.now = func() time.Time { return now }
			owner := structuredTestTenant(t, "cooldown")
			managed := newManagedTenantStoreWithDatabase(newFakeManagedTenantDatabase())
			defer managed.close()
			calls := 0
			schema, err := newStructuredOutputSchema(json.RawMessage(`{"schema":{"type":"object","properties":{"decision":{"type":"string"}}}}`))
			if err != nil {
				t.Fatal(err)
			}
			request, providers := structuredSubmitRequest(schema, "retry-after", func(context.Context, *providerRouter, chatRequestParameters, *zap.SugaredLogger) (textGenerationResult, error) {
				calls++
				if calls == 1 {
					return textGenerationResult{}, textSubmissionError(newProviderHTTPError(tc.upstream, http.Header{headerRetryAfter: {tc.retryAfter}}))
				}
				return textGenerationResult{text: `{"decision":"pass"}`}, nil
			})
			submit := func() *httptest.ResponseRecorder {
				ctx, response := structuredSubmitContext(t, t.Context())
				submitStructuredChatRequest(ctx, providers, request, owner, []byte(`{"messages":[]}`), store, managed, zap.NewNop().Sugar(), now)
				return response
			}
			checkRead := func(want string) {
				t.Helper()
				response := httptest.NewRecorder()
				ctx, _ := gin.CreateTestContext(response)
				ctx.Request = httptest.NewRequest(http.MethodGet, llmproxycontract.StructuredRequestPath, nil)
				ctx.Request.Header.Set(llmproxycontract.HeaderIdempotencyKey, request.idempotencyKey)
				ctx.Set(contextKeyTenant, owner)
				structuredRequestStatusHandler(store)(ctx)
				if response.Code != tc.status || response.Header().Get(headerRetryAfter) != want ||
					response.Header().Get(llmproxycontract.HeaderRetryAllowed) != llmproxycontract.RetrySameIntent || calls != 1 {
					t.Fatalf("at %s status=%d headers=%v calls=%d, want Retry-After %q", now, response.Code, response.Header(), calls, want)
				}
			}
			if first := submit(); first.Header().Get(headerRetryAfter) != tc.retryAfter {
				t.Fatalf("initial response status=%d headers=%v", first.Code, first.Header())
			}
			checkRead("120")
			now = start.Add(40*time.Second + time.Millisecond)
			if err := store.scan(t.Context()); err != nil {
				t.Fatal(err)
			}
			checkRead("80")
			if early := submit(); early.Code != tc.status || early.Header().Get(headerRetryAfter) != "80" || calls != 1 {
				t.Fatalf("early replay status=%d headers=%v calls=%d", early.Code, early.Header(), calls)
			}
			now = start.Add(120*time.Second - time.Nanosecond)
			checkRead("1")
			now = start.Add(120 * time.Second)
			if tc.retention > 120 {
				checkRead("")
			}
			if next := submit(); next.Code != http.StatusOK || next.Header().Get(headerRetryAfter) != "" || calls != 2 {
				t.Fatalf("allowed replay status=%d headers=%v calls=%d", next.Code, next.Header(), calls)
			}
		})
	}
}

func TestStructuredRequestRetryAfterBounds(t *testing.T) {
	now := time.Date(2030, time.June, 1, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct{ value, want string }{
		{"garbage", ""},
		{"0", ""},
		{now.Add(-time.Minute).Format(http.TimeFormat), ""},
		{"9223372036854775807", "9223372037"},
	} {
		err := textSubmissionError(newProviderHTTPError(http.StatusServiceUnavailable, http.Header{headerRetryAfter: {tc.value}}))
		failure := structuredRecoveryFailure(http.StatusBadGateway, err, now)
		ctx, response := structuredSubmitContext(t, t.Context())
		writeStructuredRequestRecord(ctx, structuredRequestRecord{
			State: structuredRequestStateFailed, StatusCode: failure.status, RetryAt: failure.retryAt,
			SubmissionRejected: true, FailureCode: llmproxycontract.ErrorCodeServiceUnavailable,
		}, now)
		if got := response.Header().Get(headerRetryAfter); got != tc.want {
			t.Errorf("Retry-After %q returned %q, want %q", tc.value, got, tc.want)
		}
	}
}

func TestStructuredRequestRecordResponses(testingInstance *testing.T) {
	gin.SetMode(gin.TestMode)
	now := time.Now().UTC()
	base := structuredRequestRecord{ProxyRequestID: "proxy", StartedAt: now.Add(time.Second).Format(time.RFC3339Nano), UpdatedAt: now.Format(time.RFC3339Nano)}
	testCases := []struct {
		name       string
		record     structuredRequestRecord
		statusCode int
		contains   string
	}{
		{name: "succeeded", record: withStructuredRecord(base, func(record *structuredRequestRecord) {
			record.State = structuredRequestStateSucceeded
			record.Result = []byte(`{"ok":true}`)
		}), statusCode: 200, contains: `{"ok":true}`},
		{name: "not dispatched", record: withStructuredRecord(base, func(record *structuredRequestRecord) { record.State = structuredRequestStateNotDispatched }), statusCode: 202, contains: `"elapsed_seconds":0`},
		{name: "dispatched", record: withStructuredRecord(base, func(record *structuredRequestRecord) { record.State = structuredRequestStateDispatched }), statusCode: 202, contains: `"state":"dispatched"`},
		{name: "failed status", record: withStructuredRecord(base, func(record *structuredRequestRecord) {
			record.State = structuredRequestStateFailed
			record.StatusCode = 429
			record.FailureCode = "rate"
		}), statusCode: 429, contains: "structured_request_failed"},
		{name: "failed default status", record: withStructuredRecord(base, func(record *structuredRequestRecord) {
			record.State = structuredRequestStateFailed
			record.StatusCode = 200
			record.FailureCode = "provider"
		}), statusCode: 502, contains: "structured_request_failed"},
		{name: "uncertain", record: withStructuredRecord(base, func(record *structuredRequestRecord) {
			record.State = structuredRequestStateUncertain
			record.FailureCode = "unknown"
		}), statusCode: 409, contains: "structured_request_outcome_unknown"},
		{name: "invalid", record: withStructuredRecord(base, func(record *structuredRequestRecord) { record.State = "invalid" }), statusCode: 500, contains: "structured_request_store_error"},
	}
	for _, testCase := range testCases {
		testingInstance.Run(testCase.name, func(subtest *testing.T) {
			response := httptest.NewRecorder()
			contextValue, _ := gin.CreateTestContext(response)
			writeStructuredRequestRecord(contextValue, testCase.record, now)
			if response.Code != testCase.statusCode || !strings.Contains(response.Body.String(), testCase.contains) {
				subtest.Fatalf("status=%d body=%s", response.Code, response.Body.String())
			}
		})
	}
	for statusCode, expected := range map[int]string{429: llmproxycontract.ErrorCodeProviderRateLimited, 503: "service_unavailable", 504: llmproxycontract.ErrorCodeRequestTimeout, 502: llmproxycontract.ErrorCodeProviderError} {
		if actual := structuredRequestFailureCause(statusCode); actual != expected {
			testingInstance.Fatalf("status=%d cause=%s expected=%s", statusCode, actual, expected)
		}
	}
}

func structuredTestTenant(testingInstance *testing.T, identifier string) tenant {
	testingInstance.Helper()
	return managedTenantForInternalTest(identifier, "secret-"+identifier)
}

func withStructuredRecord(record structuredRequestRecord, update func(*structuredRequestRecord)) structuredRequestRecord {
	update(&record)
	return record
}

func jsonEqual(first []byte, second []byte) bool {
	var firstValue any
	var secondValue any
	return json.Unmarshal(first, &firstValue) == nil && json.Unmarshal(second, &secondValue) == nil && reflect.DeepEqual(firstValue, secondValue)
}

func TestCanonicalStructuredJSON(testingInstance *testing.T) {
	canonical, canonicalError := canonicalJSON([]byte(`{"b":2,"a":1}`))
	if canonicalError != nil || !bytes.Equal(canonical, []byte(`{"a":1,"b":2}`)) {
		testingInstance.Fatalf("canonical=%s error=%v", canonical, canonicalError)
	}
	for _, invalid := range [][]byte{[]byte(`{`), []byte(`{} {}`)} {
		if _, canonicalError := canonicalJSON(invalid); canonicalError == nil {
			testingInstance.Fatalf("invalid JSON=%s", invalid)
		}
	}
}

func TestSubmitStructuredChatRequestLifecycle(testingInstance *testing.T) {
	gin.SetMode(gin.TestMode)
	contract, contractErr := internalCanonicalOpenAPIContract()
	if contractErr != nil {
		testingInstance.Fatal(contractErr)
	}
	requestTenant := structuredTestTenant(testingInstance, "submit")
	managedTenants := newManagedTenantStoreWithDatabase(newFakeManagedTenantDatabase())
	schema, schemaError := newStructuredOutputSchema(json.RawMessage(`{"schema":{"type":"object","required":["decision"],"properties":{"decision":{"type":"string"}}}}`))
	if schemaError != nil {
		testingInstance.Fatal(schemaError)
	}
	body := []byte(`{"messages":[{"role":"user","content":"review"}]}`)
	logger := zap.NewNop().Sugar()

	testingInstance.Run("success", func(subtest *testing.T) {
		store, _ := newStructuredRequestStore(subtest.TempDir(), 10, nil)
		chatRequest, providers := structuredSubmitRequest(schema, "success", func(context.Context, *providerRouter, chatRequestParameters, *zap.SugaredLogger) (textGenerationResult, error) {
			return textGenerationResult{text: `{"decision":"pass"}`}, nil
		})
		contextValue, response := structuredSubmitContext(subtest, context.Background())
		submitStructuredChatRequest(contextValue, providers, chatRequest, requestTenant, body, store, managedTenants, logger, time.Now())
		if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"decision":"pass"`) {
			subtest.Fatalf("status=%d body=%s", response.Code, response.Body.String())
		}
	})

	testingInstance.Run("invalid canonical body", func(subtest *testing.T) {
		store, _ := newStructuredRequestStore(subtest.TempDir(), 10, nil)
		chatRequest, providers := structuredSubmitRequest(schema, "invalid-body", nil)
		contextValue, response := structuredSubmitContext(subtest, context.Background())
		submitStructuredChatRequest(contextValue, providers, chatRequest, requestTenant, []byte(`{`), store, managedTenants, logger, time.Now())
		if response.Code != http.StatusBadRequest || !strings.Contains(response.Body.String(), "structured_request_invalid") {
			subtest.Fatalf("status=%d body=%s", response.Code, response.Body.String())
		}
	})

	testingInstance.Run("intent conflict", func(subtest *testing.T) {
		store, _ := newStructuredRequestStore(subtest.TempDir(), 10, nil)
		chatRequest, providers := structuredSubmitRequest(schema, "conflict", nil)
		_, _, _ = store.begin(requestTenant, chatRequest.idempotencyKey, strings.Repeat("a", 64), "openai", "gpt", "old")
		contextValue, response := structuredSubmitContext(subtest, context.Background())
		submitStructuredChatRequest(contextValue, providers, chatRequest, requestTenant, body, store, managedTenants, logger, time.Now())
		if response.Code != http.StatusConflict {
			subtest.Fatalf("status=%d body=%s", response.Code, response.Body.String())
		}
	})

	testingInstance.Run("begin failure", func(subtest *testing.T) {
		store, _ := newStructuredRequestStore(subtest.TempDir(), 10, nil)
		store.read = func(string) (structuredRequestRecord, error) {
			return structuredRequestRecord{}, errors.New("read failed")
		}
		chatRequest, providers := structuredSubmitRequest(schema, "begin-failure", nil)
		contextValue, response := structuredSubmitContext(subtest, context.Background())
		submitStructuredChatRequest(contextValue, providers, chatRequest, requestTenant, body, store, managedTenants, logger, time.Now())
		if response.Code != http.StatusInternalServerError {
			subtest.Fatalf("status=%d body=%s", response.Code, response.Body.String())
		}
	})

	testingInstance.Run("claim failure", func(subtest *testing.T) {
		store, _ := newStructuredRequestStore(subtest.TempDir(), 10, nil)
		originalRead := store.read
		readCount := 0
		store.read = func(path string) (structuredRequestRecord, error) {
			readCount++
			if readCount == 2 {
				return structuredRequestRecord{}, errors.New("claim read failed")
			}
			return originalRead(path)
		}
		chatRequest, providers := structuredSubmitRequest(schema, "claim-failure", nil)
		contextValue, response := structuredSubmitContext(subtest, context.Background())
		submitStructuredChatRequest(contextValue, providers, chatRequest, requestTenant, body, store, managedTenants, logger, time.Now())
		if response.Code != http.StatusInternalServerError {
			subtest.Fatalf("status=%d body=%s", response.Code, response.Body.String())
		}
	})

	testingInstance.Run("replay lookup failure", func(subtest *testing.T) {
		store, _ := newStructuredRequestStore(subtest.TempDir(), 10, nil)
		chatRequest, providers := structuredSubmitRequest(schema, "lookup-failure", nil)
		canonicalBody, _ := canonicalJSON(body)
		intent := structuredRequestIntent("openai", "gpt", canonicalBody)
		_, _, _ = store.begin(requestTenant, chatRequest.idempotencyKey, intent, "openai", "gpt", "old")
		_, _ = store.claimDispatch(subtest.Context(), requestTenant, chatRequest.idempotencyKey, intent)
		originalRead := store.read
		readCount := 0
		store.read = func(path string) (structuredRequestRecord, error) {
			readCount++
			if readCount == 3 {
				return structuredRequestRecord{}, errors.New("lookup failed")
			}
			return originalRead(path)
		}
		contextValue, response := structuredSubmitContext(subtest, context.Background())
		submitStructuredChatRequest(contextValue, providers, chatRequest, requestTenant, body, store, managedTenants, logger, time.Now())
		if response.Code != http.StatusInternalServerError {
			subtest.Fatalf("status=%d body=%s", response.Code, response.Body.String())
		}
	})

	testingInstance.Run("provider failure", func(subtest *testing.T) {
		store, _ := newStructuredRequestStore(subtest.TempDir(), 10, nil)
		chatRequest, providers := structuredSubmitRequest(schema, "provider-failure", func(context.Context, *providerRouter, chatRequestParameters, *zap.SugaredLogger) (textGenerationResult, error) {
			return textGenerationResult{}, ErrProviderAPI
		})
		contextValue, response := structuredSubmitContext(subtest, context.Background())
		submitStructuredChatRequest(contextValue, providers, chatRequest, requestTenant, body, store, managedTenants, logger, time.Now())
		if response.Code != http.StatusBadGateway {
			subtest.Fatalf("status=%d body=%s", response.Code, response.Body.String())
		}
	})

	for _, tc := range []struct {
		name   string
		err    error
		status int
		cause  string
		retry  string
	}{
		{"upstream internal error", textSubmissionError(newProviderHTTPError(http.StatusInternalServerError, nil)), 409, "structured_request_outcome_unknown", ""},
		{"upstream bad gateway", textSubmissionError(newProviderHTTPError(http.StatusBadGateway, nil)), 409, "structured_request_outcome_unknown", ""},
		{"upstream gateway timeout", textSubmissionError(newProviderHTTPError(http.StatusGatewayTimeout, nil)), 409, "structured_request_outcome_unknown", ""},
		{"upstream unavailable", textSubmissionError(newProviderHTTPError(http.StatusServiceUnavailable, nil)), 503, "service_unavailable", "same-intent"},
		{"upstream incomplete request", textSubmissionError(newProviderHTTPError(http.StatusRequestTimeout, nil)), 504, "request_timeout", "same-intent"},
		{"upstream too early", textSubmissionError(newProviderHTTPError(http.StatusTooEarly, nil)), 503, "service_unavailable", "same-intent"},
		{"upstream rejection", textSubmissionError(newProviderHTTPError(http.StatusBadRequest, nil)), 502, "provider_error", ""},
		{"ambiguous transport", textSubmissionError(ErrProviderAPI), 409, "structured_request_outcome_unknown", ""},
		{"submission timeout", textSubmissionError(context.DeadlineExceeded), 409, "structured_request_outcome_unknown", ""},
		{"submission admission refused", textSubmissionError(errors.Join(errUpstreamNotDispatched, errQueueFull)), 503, "service_unavailable", "same-intent"},
		{"invalid submission scope", textSubmissionError(errors.Join(errUpstreamNotDispatched, errUpstreamRequestScope)), 502, "provider_error", ""},
		{"submission rate limited", textSubmissionError(newProviderHTTPError(http.StatusTooManyRequests, nil)), 429, "provider_rate_limited", "same-intent"},
		{"poll rate limited", newProviderHTTPError(http.StatusTooManyRequests, nil), 429, "provider_rate_limited", ""},
		{"poll admission refused", errors.Join(errUpstreamNotDispatched, errQueueFull), 503, "service_unavailable", ""},
		{"poll timeout", context.DeadlineExceeded, 504, "request_timeout", ""},
		{"invalid output", newStructuredOutputResponseFailure(structuredOutputNotJSON, nil), 502, "provider_error", ""},
		{"failed status read", newProviderHTTPError(http.StatusBadGateway, nil), 502, "provider_error", ""},
		{"unclassified error", ErrProviderAPI, 502, "provider_error", ""},
	} {
		testingInstance.Run(tc.name, func(subtest *testing.T) {
			store, err := newStructuredRequestStore(subtest.TempDir(), 10, nil)
			if err != nil {
				subtest.Fatal(err)
			}
			chatRequest, providers := structuredSubmitRequest(schema, "provider-status", func(context.Context, *providerRouter, chatRequestParameters, *zap.SugaredLogger) (textGenerationResult, error) {
				return textGenerationResult{}, tc.err
			})
			submit, original := structuredSubmitContext(subtest, context.Background())
			submit.Header(llmproxycontract.HeaderRequestTimeoutSeconds, "10")
			submit.Header(llmproxycontract.HeaderRequestID, requestIDFromContext(submit))
			submitStructuredChatRequest(submit, providers, chatRequest, requestTenant, body, store, managedTenants, logger, time.Now())
			if want := statusCodeForError(tc.err); original.Code != want {
				subtest.Fatalf("submission status = %d, want %d", original.Code, want)
			}
			if err := contract.ValidateResponse(v2Path, http.MethodPost, original.Code, original.Header(), original.Body.Bytes()); err != nil {
				subtest.Fatalf("submission status=%d body=%s: %v", original.Code, original.Body.String(), err)
			}
			response := httptest.NewRecorder()
			read, _ := gin.CreateTestContext(response)
			read.Request = httptest.NewRequest(http.MethodGet, "/v2/requests", nil)
			read.Request.Header.Set(llmproxycontract.HeaderIdempotencyKey, chatRequest.idempotencyKey)
			read.Set(contextKeyTenant, requestTenant)
			structuredRequestStatusHandler(store)(read)
			var result structuredRequestErrorEnvelope
			if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
				subtest.Fatal(err)
			}
			retry := response.Header().Get(llmproxycontract.HeaderRetryAllowed)
			state, code := structuredRequestStateFailed, llmproxycontract.ErrorCodeStructuredRequestFailed
			if tc.status == http.StatusConflict {
				state, code = structuredRequestStateUncertain, llmproxycontract.ErrorCodeStructuredRequestOutcomeUnknown
			}
			if response.Code != tc.status || result.Error.Cause != tc.cause || result.Error.State != state ||
				result.Error.ProxyRequestID == "" || result.Error.Code != code || retry != tc.retry {
				subtest.Fatalf("status=%d retry=%q body=%s", response.Code, retry, response.Body.String())
			}
		})
	}

	testingInstance.Run("provider failure persistence", func(subtest *testing.T) {
		store, _ := newStructuredRequestStore(subtest.TempDir(), 10, nil)
		chatRequest, providers := structuredSubmitRequest(schema, "failure-persist", func(context.Context, *providerRouter, chatRequestParameters, *zap.SugaredLogger) (textGenerationResult, error) {
			store.publish = func(string, structuredRequestRecord) error { return errors.New("publish failed") }
			return textGenerationResult{}, ErrProviderAPI
		})
		contextValue, response := structuredSubmitContext(subtest, context.Background())
		submitStructuredChatRequest(contextValue, providers, chatRequest, requestTenant, body, store, managedTenants, logger, time.Now())
		if response.Code != http.StatusInternalServerError {
			subtest.Fatalf("status=%d body=%s", response.Code, response.Body.String())
		}
	})

	testingInstance.Run("success persistence", func(subtest *testing.T) {
		store, _ := newStructuredRequestStore(subtest.TempDir(), 10, nil)
		chatRequest, providers := structuredSubmitRequest(schema, "success-persist", func(context.Context, *providerRouter, chatRequestParameters, *zap.SugaredLogger) (textGenerationResult, error) {
			store.publish = func(string, structuredRequestRecord) error { return errors.New("publish failed") }
			return textGenerationResult{text: `{"decision":"pass"}`}, nil
		})
		contextValue, response := structuredSubmitContext(subtest, context.Background())
		submitStructuredChatRequest(contextValue, providers, chatRequest, requestTenant, body, store, managedTenants, logger, time.Now())
		if response.Code != http.StatusInternalServerError {
			subtest.Fatalf("status=%d body=%s", response.Code, response.Body.String())
		}
	})

	for _, testCase := range []struct {
		name   string
		result textGenerationResult
		err    error
	}{
		{name: "canceled error", err: ErrProviderAPI},
		{name: "canceled success", result: textGenerationResult{text: `{"decision":"pass"}`}},
	} {
		testingInstance.Run(testCase.name, func(subtest *testing.T) {
			store, _ := newStructuredRequestStore(subtest.TempDir(), 10, nil)
			requestContext, cancel := context.WithCancel(context.Background())
			idempotencyKey := "cancel-" + testCase.name
			chatRequest, providers := structuredSubmitRequest(schema, idempotencyKey, func(context.Context, *providerRouter, chatRequestParameters, *zap.SugaredLogger) (textGenerationResult, error) {
				cancel()
				return testCase.result, testCase.err
			})
			contextValue, response := structuredSubmitContext(subtest, requestContext)
			submitStructuredChatRequest(contextValue, providers, chatRequest, requestTenant, body, store, managedTenants, logger, time.Now())
			if contextValue.Writer.Status() != statusClientClosedRequest {
				subtest.Fatalf("status=%d recorder=%d body=%s", contextValue.Writer.Status(), response.Code, response.Body.String())
			}
			record, lookupError := store.lookup(requestTenant, idempotencyKey)
			if lookupError != nil {
				subtest.Fatal(lookupError)
			}
			canonicalResult, _ := canonicalJSON(record.Result)
			if testCase.err == nil && (record.State != structuredRequestStateSucceeded || string(canonicalResult) != `{"decision":"pass"}`) {
				subtest.Fatalf("known success record=%+v", record)
			}
			if testCase.err != nil && record.State != structuredRequestStateUncertain {
				subtest.Fatalf("unknown outcome record=%+v", record)
			}
		})
	}

	testingInstance.Run("structured output limit", func(subtest *testing.T) {
		chatRequest, providers := structuredSubmitRequest(schema, "output-limit", func(context.Context, *providerRouter, chatRequestParameters, *zap.SugaredLogger) (textGenerationResult, error) {
			return textGenerationResult{text: `{"decision":`}, errProviderOutputLimitReached
		})
		telemetryContext := requestContextWithTelemetry(context.Background(), newRequestTelemetry("output-limit", "/v2"))
		generation, generationError := providers.generateText(telemetryContext, chatRequest, logger)
		if !errors.Is(generationError, ErrProviderAPI) || generation.content != nil {
			subtest.Fatalf("generation=%+v error=%v", generation, generationError)
		}
	})
}

func structuredSubmitRequest(schema *structuredOutputSchema, key string, adapter structuredRouteAdapter) (chatRequestParameters, *providerRouter) {
	if adapter == nil {
		adapter = func(context.Context, *providerRouter, chatRequestParameters, *zap.SugaredLogger) (textGenerationResult, error) {
			return textGenerationResult{text: `{"decision":"pass"}`}, nil
		}
	}
	model := textModelDefinition{
		identifier: newModelID("gpt"), providerIdentifier: newModelID("gpt"),
		wireContract: textWireContractOpenAIResponses, executionLifecycle: textExecutionLifecycleSynchronousCompletion,
		routeAdapter: adapter,
	}
	request := chatRequestParameters{
		messages: chatMessages{{role: chatRoleUser, content: "review"}},
		provider: providerDefinition{identifier: providerID(ProviderNameOpenAI)}, model: model,
		structuredOutput: schema, idempotencyKey: key,
	}
	return request, &providerRouter{}
}

func structuredSubmitContext(testingInstance testing.TB, requestContext context.Context) (*gin.Context, *httptest.ResponseRecorder) {
	testingInstance.Helper()
	response := httptest.NewRecorder()
	contextValue, _ := gin.CreateTestContext(response)
	request := httptest.NewRequest(http.MethodPost, "/v2", nil).WithContext(requestContextWithTelemetry(requestContext, newRequestTelemetry("proxy-submit", "/v2")))
	contextValue.Request = request
	contextValue.Request = contextValue.Request.WithContext(requestContextWithIdentifier(contextValue.Request.Context(), "proxy-submit"))
	contextValue.Set(contextKeyRequestTimeoutState, &requestTimeoutState{budget: newRequestTimeoutBudget(10)})
	contextValue.Set(contextKeyRequestMemoryLease, &requestMemoryLease{guard: newRequestMemoryGuard(DefaultRequestMemoryBudgetBytes, requestMemoryAdmissionWait)})
	return contextValue, response
}
