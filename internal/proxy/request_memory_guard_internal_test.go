package proxy

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/tyemirov/llm-proxy/internal/testhttp"
	"github.com/tyemirov/llm-proxy/pkg/llmproxycontract"
	"go.uber.org/zap"
)

const requestMemoryTestWait = 20 * time.Millisecond

func assertRequestMemoryAvailable(t *testing.T, guard *requestMemoryGuard, weight int64) {
	t.Helper()
	lease, err := guard.acquire(t.Context(), weight)
	if err != nil {
		t.Fatalf("request memory weight=%d unavailable: %v", weight, err)
	}
	lease.release()
}

func TestRequestMemoryWeightChargesDeclaredLengthOrRouteLimit(t *testing.T) {
	for _, testCase := range []struct {
		name          string
		contentLength int64
		expected      int64
	}{
		{name: "empty body", contentLength: 0, expected: 0},
		{name: "declared length", contentLength: 1000, expected: 1000 * requestMemoryBodyMultiplier},
		{name: "declared length above limit", contentLength: MaxV2RequestBytes + 1, expected: MaxV2RequestBytes * requestMemoryBodyMultiplier},
		{name: "chunked or unknown length", contentLength: -1, expected: MaxV2RequestBytes * requestMemoryBodyMultiplier},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			if weight := requestMemoryWeight(testCase.contentLength, MaxV2RequestBytes); weight != testCase.expected {
				t.Fatalf("weight=%d expected=%d", weight, testCase.expected)
			}
		})
	}
}

func TestRequestMemoryBudgetAdmitsOneMaximumRequest(t *testing.T) {
	minimum := MaxV2RequestBytes * requestMemoryBodyMultiplier
	if err := validateRequestMemoryBudget(minimum); err != nil {
		t.Fatalf("minimum budget rejected: %v", err)
	}
	for _, budget := range []int64{minimum - 1, -1} {
		if err := validateRequestMemoryBudget(budget); err == nil || !strings.Contains(err.Error(), "request_memory_budget_bytes") {
			t.Fatalf("budget=%d error=%v", budget, err)
		}
	}
	if DefaultRequestMemoryBudgetBytes < minimum {
		t.Fatalf("default budget=%d below minimum=%d", DefaultRequestMemoryBudgetBytes, minimum)
	}
	configuration := Configuration{}
	configuration.ApplyTunables()
	if configuration.RequestMemoryBudgetBytes != DefaultRequestMemoryBudgetBytes {
		t.Fatalf("default budget=%d", configuration.RequestMemoryBudgetBytes)
	}
}

func requestMemoryTestEngine(guard *requestMemoryGuard, handler gin.HandlerFunc) *gin.Engine {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.POST("/guarded", guard.guarded(10, writeRequestMemoryCapacityExceeded, handler))
	return engine
}

func serveRequestMemoryTest(engine http.Handler, body io.Reader, contentLength int64) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodPost, "/guarded", body)
	request.ContentLength = contentLength
	response := httptest.NewRecorder()
	engine.ServeHTTP(response, request)
	return response
}

func assertRequestMemoryRejection(t *testing.T, response *httptest.ResponseRecorder) {
	t.Helper()
	var envelope struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if response.Code != http.StatusServiceUnavailable || response.Header().Get("Retry-After") != requestMemoryRetryAfterSeconds ||
		json.Unmarshal(response.Body.Bytes(), &envelope) != nil || envelope.Error.Code != llmproxycontract.ErrorCodeRequestMemoryCapacityExceeded {
		t.Fatalf("status=%d retry_after=%q body=%s", response.Code, response.Header().Get("Retry-After"), response.Body.String())
	}
}

func TestRequestMemoryGuardRejectsExhaustedBudgetAndReleasesFinishedRequests(t *testing.T) {
	guard := newRequestMemoryGuard(10*requestMemoryBodyMultiplier, requestMemoryTestWait)
	entered, finish := make(chan struct{}), make(chan struct{})
	engine := requestMemoryTestEngine(guard, func(ginContext *gin.Context) {
		if _, err := io.ReadAll(ginContext.Request.Body); err != nil {
			t.Error(err)
		}
		if ginContext.GetHeader("X-Hold") != "" {
			close(entered)
			<-finish
		}
		ginContext.Status(http.StatusNoContent)
	})
	held := make(chan *httptest.ResponseRecorder)
	go func() {
		request := httptest.NewRequest(http.MethodPost, "/guarded", bytes.NewReader(make([]byte, 10)))
		request.Header.Set("X-Hold", "1")
		response := httptest.NewRecorder()
		engine.ServeHTTP(response, request)
		held <- response
	}()
	<-entered
	assertRequestMemoryRejection(t, serveRequestMemoryTest(engine, bytes.NewReader(make([]byte, 1)), 1))
	close(finish)
	if response := <-held; response.Code != http.StatusNoContent {
		t.Fatalf("held status=%d", response.Code)
	}
	if response := serveRequestMemoryTest(engine, bytes.NewReader(make([]byte, 10)), 10); response.Code != http.StatusNoContent {
		t.Fatalf("released budget status=%d body=%s", response.Code, response.Body.String())
	}
	assertRequestMemoryAvailable(t, guard, 10*requestMemoryBodyMultiplier)
}

func TestRequestMemoryGuardChargesChunkedBodiesAtTheRouteLimit(t *testing.T) {
	guard := newRequestMemoryGuard(10*requestMemoryBodyMultiplier, requestMemoryTestWait)
	bodyReader, bodyWriter := io.Pipe()
	entered := make(chan struct{})
	engine := requestMemoryTestEngine(guard, func(ginContext *gin.Context) {
		if ginContext.Request.ContentLength < 0 {
			close(entered)
		}
		_, _ = io.ReadAll(ginContext.Request.Body)
		ginContext.Status(http.StatusNoContent)
	})
	done := make(chan *httptest.ResponseRecorder)
	go func() { done <- serveRequestMemoryTest(engine, bodyReader, -1) }()
	<-entered
	assertRequestMemoryRejection(t, serveRequestMemoryTest(engine, bytes.NewReader(make([]byte, 1)), 1))
	if response := serveRequestMemoryTest(engine, http.NoBody, 0); response.Code != http.StatusNoContent {
		t.Fatalf("empty body status=%d", response.Code)
	}
	_ = bodyWriter.Close()
	if response := <-done; response.Code != http.StatusNoContent {
		t.Fatalf("chunked status=%d", response.Code)
	}
	assertRequestMemoryAvailable(t, guard, 10*requestMemoryBodyMultiplier)
}

func TestRequestMemoryGuardKeepsTransferredLeaseUntilItsOwnerReleases(t *testing.T) {
	guard := newRequestMemoryGuard(10*requestMemoryBodyMultiplier, requestMemoryTestWait)
	var transferred *requestMemoryLease
	engine := requestMemoryTestEngine(guard, func(ginContext *gin.Context) {
		if transferred == nil {
			lease, err := takeRequestMemoryLease(ginContext)
			if err != nil {
				t.Error(err)
			}
			transferred = lease
		}
		ginContext.Status(http.StatusAccepted)
	})
	if response := serveRequestMemoryTest(engine, bytes.NewReader(make([]byte, 10)), 10); response.Code != http.StatusAccepted {
		t.Fatalf("transfer status=%d", response.Code)
	}
	assertRequestMemoryRejection(t, serveRequestMemoryTest(engine, bytes.NewReader(make([]byte, 1)), 1))
	transferred.release()
	transferred.release()
	assertRequestMemoryAvailable(t, guard, 10*requestMemoryBodyMultiplier)
}

func TestRequestMemoryGuardRejectsCanceledWaiters(t *testing.T) {
	guard := newRequestMemoryGuard(1, time.Hour)
	held, err := guard.acquire(t.Context(), 1)
	if err != nil {
		t.Fatal(err)
	}
	defer held.release()
	canceled, cancelWaiter := context.WithCancel(t.Context())
	cancelWaiter()
	if _, err := guard.acquire(canceled, 1); !errors.Is(err, errRequestMemoryCapacityExceeded) {
		t.Fatalf("canceled waiter error=%v", err)
	}
}

func TestV2RouteRejectsRequestsAboveTheMemoryBudgetWithTypedError(t *testing.T) {
	configuration := Configuration{RequestMemoryBudgetBytes: minimumRequestMemoryBudgetBytes(), RequestTimeoutSeconds: 10}
	router, err := BuildRouterWithManagedTenantsForTest(t, configuration, zap.NewNop().Sugar(), []ManagedTenantTestConfiguration{StandardManagedTenantTestConfiguration("secret-a")})
	if err != nil {
		t.Fatal(err)
	}
	bodyReader, bodyWriter := io.Pipe()
	chunked := testhttp.BearerRequest(http.MethodPost, "/v2", bodyReader, "secret-a")
	chunked.Header.Set("Content-Type", "application/json")
	chunked.ContentLength = -1
	done := make(chan *httptest.ResponseRecorder)
	go func() {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, chunked)
		done <- response
	}()
	if _, err := bodyWriter.Write([]byte(`{"messages":`)); err != nil {
		t.Fatal(err)
	}
	small := testhttp.BearerRequest(http.MethodPost, "/v2", strings.NewReader(`{"messages":[]}`), "secret-a")
	small.Header.Set("Content-Type", "application/json")
	rejected := httptest.NewRecorder()
	router.ServeHTTP(rejected, small)
	assertRequestMemoryRejection(t, rejected)
	if _, err := bodyWriter.Write([]byte(`[]}`)); err != nil {
		t.Fatal(err)
	}
	_ = bodyWriter.Close()
	if response := <-done; response.Code != http.StatusBadRequest {
		t.Fatalf("chunked status=%d body=%s", response.Code, response.Body.String())
	}
	admitted := testhttp.BearerRequest(http.MethodPost, "/v2", strings.NewReader(`{"messages":[]}`), "secret-a")
	admitted.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, admitted)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("released budget status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestAnthropicMessagesRouteRejectsRequestsAboveTheMemoryBudgetWithProtocolError(t *testing.T) {
	configuration := Configuration{RequestMemoryBudgetBytes: minimumRequestMemoryBudgetBytes(), RequestTimeoutSeconds: 10}
	router, err := BuildRouterWithManagedTenantsForTest(t, configuration, zap.NewNop().Sugar(), []ManagedTenantTestConfiguration{StandardManagedTenantTestConfiguration("secret-a")})
	if err != nil {
		t.Fatal(err)
	}
	newRequest := func(body io.Reader, contentLength int64) *http.Request {
		request := httptest.NewRequest(http.MethodPost, anthropicClientMessagesPath, body)
		request.ContentLength = contentLength
		request.Header.Set(anthropicClientKeyHeader, "secret-a")
		request.Header.Set(anthropicClientVersionHeader, anthropicClientAPIVersion)
		request.Header.Set("Content-Type", mimeApplicationJSON)
		return request
	}
	bodyReader, bodyWriter := io.Pipe()
	done := make(chan struct{})
	go func() {
		router.ServeHTTP(httptest.NewRecorder(), newRequest(bodyReader, -1))
		close(done)
	}()
	if _, err := bodyWriter.Write([]byte(`{`)); err != nil {
		t.Fatal(err)
	}
	rejected := httptest.NewRecorder()
	router.ServeHTTP(rejected, newRequest(strings.NewReader(`{}`), 2))
	var envelope struct {
		Type  string `json:"type"`
		Error struct {
			Type string `json:"type"`
		} `json:"error"`
	}
	if rejected.Code != http.StatusServiceUnavailable || rejected.Header().Get("Retry-After") != requestMemoryRetryAfterSeconds ||
		json.Unmarshal(rejected.Body.Bytes(), &envelope) != nil || envelope.Type != "error" || envelope.Error.Type != "overloaded_error" {
		t.Fatalf("status=%d retry_after=%q body=%s", rejected.Code, rejected.Header().Get("Retry-After"), rejected.Body.String())
	}
	_ = bodyWriter.Close()
	<-done
}

func TestRouterRejectsARequestMemoryBudgetBelowOneMaximumRequest(t *testing.T) {
	configuration := Configuration{RequestMemoryBudgetBytes: minimumRequestMemoryBudgetBytes() - 1}
	if _, err := BuildRouterWithManagedTenantsForTest(t, configuration, zap.NewNop().Sugar(), nil); err == nil || !strings.Contains(err.Error(), "request_memory_budget_bytes") {
		t.Fatalf("router error=%v", err)
	}
}

func TestRequestMemoryGuardRejectsDeclaredOversizedBodiesWithoutWaiting(t *testing.T) {
	guard := newRequestMemoryGuard(10*requestMemoryBodyMultiplier, time.Hour)
	held, err := guard.acquire(t.Context(), 10*requestMemoryBodyMultiplier)
	if err != nil {
		t.Fatal(err)
	}
	defer held.release()
	engine := requestMemoryTestEngine(guard, func(ginContext *gin.Context) {
		_, readError := io.ReadAll(http.MaxBytesReader(ginContext.Writer, ginContext.Request.Body, 10))
		var tooLarge *http.MaxBytesError
		if !errors.As(readError, &tooLarge) || tooLarge.Limit != 10 {
			t.Errorf("read error=%v", readError)
		}
		// The replacement body closes without reading the unread request body.
		if closeError := ginContext.Request.Body.Close(); closeError != nil {
			t.Errorf("close error=%v", closeError)
		}
		ginContext.Status(http.StatusRequestEntityTooLarge)
	})
	started := time.Now()
	if response := serveRequestMemoryTest(engine, bytes.NewReader(make([]byte, 11)), 11); response.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status=%d", response.Code)
	}
	if elapsed := time.Since(started); elapsed > time.Second {
		t.Fatalf("declared oversized body waited %s for memory", elapsed)
	}
}

func TestRequestMemoryGuardReleasesTheLeaseWhenTheHandlerPanics(t *testing.T) {
	guard := newRequestMemoryGuard(10*requestMemoryBodyMultiplier, requestMemoryTestWait)
	handler := guard.guarded(10, writeRequestMemoryCapacityExceeded, func(*gin.Context) { panic("handler failure") })
	ginContext, _ := gin.CreateTestContext(httptest.NewRecorder())
	ginContext.Request = httptest.NewRequest(http.MethodPost, "/guarded", bytes.NewReader(make([]byte, 10)))
	func() {
		defer func() {
			if recovered := recover(); recovered != "handler failure" {
				t.Fatalf("recovered=%v", recovered)
			}
		}()
		handler(ginContext)
	}()
	assertRequestMemoryAvailable(t, guard, 10*requestMemoryBodyMultiplier)
}

func TestTakeRequestMemoryLeaseReportsAMissingGuard(t *testing.T) {
	ginContext, _ := gin.CreateTestContext(httptest.NewRecorder())
	if lease, err := takeRequestMemoryLease(ginContext); lease != nil || !errors.Is(err, errRequestMemoryLeaseMissing) {
		t.Fatalf("lease=%v error=%v", lease, err)
	}
}

func structuredAsyncMemoryFixture(t *testing.T, key string, adapter structuredRouteAdapter) (*structuredRequestStore, *managedTenantStore, chatRequestParameters, *providerRouter) {
	t.Helper()
	store, err := newStructuredRequestStore(t.TempDir(), 3600, nil)
	if err != nil {
		t.Fatal(err)
	}
	store.workers = newStructuredRequestWorkers()
	managed := newManagedTenantStoreWithDatabase(newFakeManagedTenantDatabase())
	t.Cleanup(func() { _ = managed.close() })
	request, providers := structuredSubmitRequest(nil, key, adapter)
	request.structuredAsync = true
	return store, managed, request, providers
}

func TestAsyncStructuredRequestHoldsItsMemoryLeaseUntilTheWorkerEnds(t *testing.T) {
	release := make(chan struct{})
	store, managed, request, providers := structuredAsyncMemoryFixture(t, "async-memory-held", func(context.Context, *providerRouter, chatRequestParameters, *zap.SugaredLogger) (textGenerationResult, error) {
		<-release
		return textGenerationResult{text: `{"decision":"pass"}`}, nil
	})
	defer store.workers.stop()
	guard := newRequestMemoryGuard(100, requestMemoryTestWait)
	lease, err := guard.acquire(t.Context(), 100)
	if err != nil {
		t.Fatal(err)
	}
	ginContext, response := structuredSubmitContext(t, t.Context())
	ginContext.Set(contextKeyRequestMemoryLease, lease)
	body := []byte(`{"messages":[{"role":"user","content":"review"}]}`)
	if !submitStructuredChatRequest(ginContext, providers, request, structuredTestTenant(t, "async-memory-held"), body, store, managed, zap.NewNop().Sugar(), time.Now()) || response.Code != http.StatusAccepted {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
	if _, err := guard.acquire(t.Context(), 1); !errors.Is(err, errRequestMemoryCapacityExceeded) {
		t.Fatalf("running async request released its memory: %v", err)
	}
	close(release)
	store.workers.active.Wait()
	assertRequestMemoryAvailable(t, guard, 100)
}

func TestAsyncStructuredRequestReleasesItsMemoryLeaseWhenItsWorkerCannotStart(t *testing.T) {
	for _, testCase := range []struct {
		name      string
		withLease bool
	}{
		{name: "service shutdown", withLease: true},
		{name: "route without memory guard", withLease: false},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			store, managed, request, providers := structuredAsyncMemoryFixture(t, "async-memory-"+strings.ReplaceAll(testCase.name, " ", "-"), nil)
			store.workers.stop()
			guard := newRequestMemoryGuard(100, requestMemoryTestWait)
			ginContext, response := structuredSubmitContext(t, t.Context())
			delete(ginContext.Keys, contextKeyRequestMemoryLease)
			if testCase.withLease {
				lease, err := guard.acquire(t.Context(), 100)
				if err != nil {
					t.Fatal(err)
				}
				ginContext.Set(contextKeyRequestMemoryLease, lease)
			}
			body := []byte(`{"messages":[{"role":"user","content":"review"}]}`)
			if submitStructuredChatRequest(ginContext, providers, request, structuredTestTenant(t, "async-memory-stopped"), body, store, managed, zap.NewNop().Sugar(), time.Now()) || response.Code != http.StatusServiceUnavailable {
				t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
			}
			assertRequestMemoryAvailable(t, guard, 100)
		})
	}
}

func TestFinancialQuoteRoutesRejectRequestsAboveTheMemoryBudgetWithTypedError(t *testing.T) {
	fixture := newQuotedFixture(t)
	held, err := fixture.runtime.memory.acquire(t.Context(), DefaultRequestMemoryBudgetBytes)
	if err != nil {
		t.Fatal(err)
	}
	defer held.release()
	rejected := fixture.exchange(t, http.MethodPost, "", "quote-memory-budget", quoteNativeInput(), http.StatusServiceUnavailable)
	if rejected["error"].(map[string]any)["code"] != llmproxycontract.ErrorCodeRequestMemoryCapacityExceeded {
		t.Fatalf("quote rejection=%v", rejected)
	}
}

func TestV2RouteRejectsADeclaredOversizedBodyWithoutWaitingForMemory(t *testing.T) {
	configuration := Configuration{RequestMemoryBudgetBytes: minimumRequestMemoryBudgetBytes(), RequestTimeoutSeconds: 10}
	router, err := BuildRouterWithManagedTenantsForTest(t, configuration, zap.NewNop().Sugar(), []ManagedTenantTestConfiguration{StandardManagedTenantTestConfiguration("secret-a")})
	if err != nil {
		t.Fatal(err)
	}
	bodyReader, bodyWriter := io.Pipe()
	chunked := testhttp.BearerRequest(http.MethodPost, "/v2", bodyReader, "secret-a")
	chunked.Header.Set("Content-Type", "application/json")
	chunked.ContentLength = -1
	done := make(chan struct{})
	go func() {
		router.ServeHTTP(httptest.NewRecorder(), chunked)
		close(done)
	}()
	if _, err := bodyWriter.Write([]byte(`{`)); err != nil {
		t.Fatal(err)
	}
	oversized := testhttp.BearerRequest(http.MethodPost, "/v2", strings.NewReader(`{"messages":[]}`), "secret-a")
	oversized.Header.Set("Content-Type", "application/json")
	oversized.ContentLength = MaxV2RequestBytes + 1
	response := httptest.NewRecorder()
	started := time.Now()
	router.ServeHTTP(response, oversized)
	if response.Code != http.StatusRequestEntityTooLarge || response.Body.String() != errorPromptPayloadTooLarge || time.Since(started) >= requestMemoryAdmissionWait {
		t.Fatalf("status=%d body=%s elapsed=%s", response.Code, response.Body.String(), time.Since(started))
	}
	_ = bodyWriter.Close()
	<-done
}
