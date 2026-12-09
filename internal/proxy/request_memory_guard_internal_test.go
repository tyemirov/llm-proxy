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
			transferred = takeRequestMemoryLease(ginContext)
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
