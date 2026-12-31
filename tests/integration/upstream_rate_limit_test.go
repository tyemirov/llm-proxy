package integration_test

import (
	"bytes"
	"context"
	"fmt"
	"github.com/tyemirov/llm-proxy/internal/testfixtures"
	"github.com/tyemirov/llm-proxy/internal/testhttp"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/tyemirov/llm-proxy/internal/constants"
	"github.com/tyemirov/llm-proxy/internal/proxy"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

const (
	rateLimitChatPath                 = "/chat/completions"
	rateLimitDictationPath            = "/audio/transcriptions"
	rateLimitResponsesPath            = "/v1/responses"
	rateLimitTextResponse             = `{"choices":[{"message":{"content":"rate limit text ok"},"finish_reason":"stop"}]}`
	rateLimitDictationResponse        = `{"text":"rate limit dictation ok"}`
	rateLimitOpenAIResponse           = `{"id":"rate-limit-complete","status":"completed","output_text":"rate limit retry ok"}`
	rateLimitShortInterval            = 120 * time.Millisecond
	rateLimitTimingTolerance          = 20 * time.Millisecond
	rateLimitRequestTimeoutSeconds    = 3
	rateLimitConcurrentRequestCount   = 4
	rateLimitConcurrentWindowCapacity = 2
	rateLimitCancellationTimeout      = 40 * time.Millisecond
	rateLimitAssertionTimeout         = time.Second
)

type rateLimitRequestResult struct {
	statusCode   int
	requestError error
}

func TestIntegrationSharedUpstreamRateLimitAppliesToTextAndDictationAndLogsDelay(testingInstance *testing.T) {
	gin.SetMode(gin.TestMode)
	clock := newRateLimitControlledClock()
	var callMutex sync.Mutex
	callTimes := make([]time.Time, 0, 2)
	callPaths := make([]string, 0, 2)
	upstreamServer := httptest.NewServer(http.HandlerFunc(func(responseWriter http.ResponseWriter, httpRequest *http.Request) {
		callMutex.Lock()
		callTimes = append(callTimes, clock.Now())
		callPaths = append(callPaths, httpRequest.URL.Path)
		callMutex.Unlock()
		writeRateLimitUpstreamResponse(responseWriter, httpRequest.URL.Path)
	}))
	testingInstance.Cleanup(upstreamServer.Close)

	observedCore, observedLogs := observer.New(zapcore.DebugLevel)
	loggerInstance := zap.New(observedCore)
	testingInstance.Cleanup(func() { _ = loggerInstance.Sync() })
	configuration := rateLimitIntegrationConfiguration(upstreamServer.URL)
	configuration.UpstreamAdmissionClock = clock
	configuration.UpstreamRateLimits = []proxy.UpstreamRateLimitConfiguration{{
		Origin:      upstreamServer.URL,
		MaxRequests: 1,
		Interval:    rateLimitShortInterval.String(),
	}}
	router := buildRateLimitIntegrationRouter(testingInstance, configuration, loggerInstance.Sugar())
	applicationServer := httptest.NewServer(router)
	testingInstance.Cleanup(applicationServer.Close)

	textStatus, textError := performRateLimitTextRequest(applicationServer.Client(), applicationServer.URL, proxy.ProviderNameDeepSeek)
	if textError != nil || textStatus != http.StatusOK {
		testingInstance.Fatalf("text status=%d error=%v", textStatus, textError)
	}
	// Freeze admission time while the second request traverses HTTP and SQLite.
	// The rate-window advance follows the scheduler's observed wait, not wall time.
	dictationDone := make(chan rateLimitRequestResult, 1)
	go func() {
		status, err := performRateLimitDictationRequest(applicationServer.Client(), applicationServer.URL)
		dictationDone <- rateLimitRequestResult{statusCode: status, requestError: err}
	}()
	select {
	case duration := <-clock.waiting:
		if duration != rateLimitShortInterval {
			testingInstance.Fatalf("rate wait=%s want=%s", duration, rateLimitShortInterval)
		}
	case result := <-dictationDone:
		testingInstance.Fatalf("dictation completed before rate-window advance: status=%d error=%v", result.statusCode, result.requestError)
	}
	callMutex.Lock()
	beforeAdvance := append([]string(nil), callPaths...)
	callMutex.Unlock()
	if len(beforeAdvance) != 1 || beforeAdvance[0] != rateLimitChatPath {
		testingInstance.Fatalf("upstream before rate-window advance=%v", beforeAdvance)
	}
	clock.advance(rateLimitShortInterval)
	result := <-dictationDone
	if result.requestError != nil || result.statusCode != http.StatusOK {
		testingInstance.Fatalf("dictation status=%d error=%v", result.statusCode, result.requestError)
	}

	callMutex.Lock()
	recordedTimes := append([]time.Time(nil), callTimes...)
	recordedPaths := append([]string(nil), callPaths...)
	callMutex.Unlock()
	if len(recordedTimes) != 2 || recordedPaths[0] != rateLimitChatPath || recordedPaths[1] != rateLimitDictationPath {
		testingInstance.Fatalf("paths=%v times=%v", recordedPaths, recordedTimes)
	}
	if actualGap := recordedTimes[1].Sub(recordedTimes[0]); actualGap != rateLimitShortInterval {
		testingInstance.Fatalf("shared text/dictation admission gap=%s want=%s", actualGap, rateLimitShortInterval)
	}

	delayLogs := observedLogs.FilterMessage(constants.LogEventUpstreamRateLimitDelayed).All()
	if len(delayLogs) != 1 {
		testingInstance.Fatalf("delay log count=%d want=1", len(delayLogs))
	}
	logFields := delayLogs[0].ContextMap()
	if logFields[constants.LogFieldUpstreamOrigin] != upstreamServer.URL || fmt.Sprint(logFields[constants.LogFieldRateLimitMaxRequests]) != "1" || logFields[constants.LogFieldRateLimitInterval] != rateLimitShortInterval.String() {
		testingInstance.Fatalf("delay log fields=%v", logFields)
	}
}

func TestIntegrationRateLimitLogExcludesWorkerAcquisitionWait(testingInstance *testing.T) {
	gin.SetMode(gin.TestMode)
	const (
		rateWindow = 300 * time.Millisecond
		workerHold = 200 * time.Millisecond
	)
	firstUpstreamStarted := make(chan struct{})
	releaseFirstUpstream := make(chan struct{})
	var callMutex sync.Mutex
	callCount := 0
	upstreamServer := httptest.NewServer(http.HandlerFunc(func(responseWriter http.ResponseWriter, httpRequest *http.Request) {
		callMutex.Lock()
		callCount++
		currentCall := callCount
		callMutex.Unlock()
		if currentCall == 1 {
			close(firstUpstreamStarted)
			<-releaseFirstUpstream
		}
		writeRateLimitUpstreamResponse(responseWriter, httpRequest.URL.Path)
	}))
	testingInstance.Cleanup(upstreamServer.Close)

	observedCore, observedLogs := observer.New(zapcore.DebugLevel)
	loggerInstance := zap.New(observedCore)
	testingInstance.Cleanup(func() { _ = loggerInstance.Sync() })
	configuration := rateLimitIntegrationConfiguration(upstreamServer.URL)
	configuration.UpstreamCapacity = testfixtures.UpstreamCapacity(1, 2)
	configuration.UpstreamRateLimits = []proxy.UpstreamRateLimitConfiguration{{
		Origin:      upstreamServer.URL,
		MaxRequests: 1,
		Interval:    rateWindow.String(),
	}}
	router := buildRateLimitIntegrationRouter(testingInstance, configuration, loggerInstance.Sugar())
	applicationServer := httptest.NewServer(router)
	testingInstance.Cleanup(applicationServer.Close)

	results := make(chan rateLimitRequestResult, 2)
	go func() {
		statusCode, requestError := performRateLimitTextRequest(applicationServer.Client(), applicationServer.URL, proxy.ProviderNameDeepSeek)
		results <- rateLimitRequestResult{statusCode: statusCode, requestError: requestError}
	}()
	select {
	case <-firstUpstreamStarted:
	case <-time.After(rateLimitAssertionTimeout):
		testingInstance.Fatal("first upstream request did not acquire the worker")
	}
	go func() {
		statusCode, requestError := performRateLimitTextRequest(applicationServer.Client(), applicationServer.URL, proxy.ProviderNameDeepSeek)
		results <- rateLimitRequestResult{statusCode: statusCode, requestError: requestError}
	}()
	time.Sleep(workerHold)
	close(releaseFirstUpstream)
	for resultIndex := 0; resultIndex < 2; resultIndex++ {
		select {
		case result := <-results:
			if result.requestError != nil || result.statusCode != http.StatusOK {
				testingInstance.Fatalf("request status=%d error=%v", result.statusCode, result.requestError)
			}
		case <-time.After(rateLimitAssertionTimeout):
			testingInstance.Fatal("rate-limited request did not finish")
		}
	}

	delayLogs := observedLogs.FilterMessage(constants.LogEventUpstreamRateLimitDelayed).All()
	if len(delayLogs) != 1 {
		testingInstance.Fatalf("delay log count=%d want=1", len(delayLogs))
	}
	totalWaitMilliseconds, typeOK := delayLogs[0].ContextMap()[constants.LogFieldRateLimitTotalWaitMilliseconds].(int64)
	if !typeOK {
		testingInstance.Fatalf("rate-limit total wait field has unexpected type: %v", delayLogs[0].ContextMap())
	}
	if totalWaitMilliseconds >= workerHold.Milliseconds() {
		testingInstance.Fatalf("rate-limit total wait=%dms includes worker hold=%dms", totalWaitMilliseconds, workerHold.Milliseconds())
	}
}

func TestIntegrationSharedUpstreamRateLimitIsConcurrencySafe(testingInstance *testing.T) {
	gin.SetMode(gin.TestMode)
	var callMutex sync.Mutex
	callTimes := make([]time.Time, 0, rateLimitConcurrentRequestCount)
	upstreamServer := httptest.NewServer(http.HandlerFunc(func(responseWriter http.ResponseWriter, httpRequest *http.Request) {
		callMutex.Lock()
		callTimes = append(callTimes, time.Now())
		callMutex.Unlock()
		writeRateLimitUpstreamResponse(responseWriter, httpRequest.URL.Path)
	}))
	testingInstance.Cleanup(upstreamServer.Close)

	configuration := rateLimitIntegrationConfiguration(upstreamServer.URL)
	configuration.UpstreamRateLimits = []proxy.UpstreamRateLimitConfiguration{{
		Origin:      upstreamServer.URL,
		MaxRequests: rateLimitConcurrentWindowCapacity,
		Interval:    rateLimitShortInterval.String(),
	}}
	router := buildRateLimitIntegrationRouter(testingInstance, configuration, newLogger(testingInstance))
	applicationServer := httptest.NewServer(router)
	testingInstance.Cleanup(applicationServer.Close)

	startRequests := make(chan struct{})
	results := make(chan rateLimitRequestResult, rateLimitConcurrentRequestCount)
	var requestWaitGroup sync.WaitGroup
	requestWaitGroup.Add(rateLimitConcurrentRequestCount)
	for requestIndex := 0; requestIndex < rateLimitConcurrentRequestCount; requestIndex++ {
		go func() {
			defer requestWaitGroup.Done()
			<-startRequests
			statusCode, requestError := performRateLimitTextRequest(applicationServer.Client(), applicationServer.URL, proxy.ProviderNameDeepSeek)
			results <- rateLimitRequestResult{statusCode: statusCode, requestError: requestError}
		}()
	}
	close(startRequests)
	requestWaitGroup.Wait()
	close(results)
	for result := range results {
		if result.requestError != nil || result.statusCode != http.StatusOK {
			testingInstance.Fatalf("concurrent status=%d error=%v", result.statusCode, result.requestError)
		}
	}

	callMutex.Lock()
	recordedTimes := append([]time.Time(nil), callTimes...)
	callMutex.Unlock()
	if len(recordedTimes) != rateLimitConcurrentRequestCount {
		testingInstance.Fatalf("call count=%d want=%d", len(recordedTimes), rateLimitConcurrentRequestCount)
	}
	sort.Slice(recordedTimes, func(firstIndex int, secondIndex int) bool {
		return recordedTimes[firstIndex].Before(recordedTimes[secondIndex])
	})
	minimumGap := rateLimitShortInterval - rateLimitTimingTolerance
	if firstWindowGap := recordedTimes[rateLimitConcurrentWindowCapacity].Sub(recordedTimes[0]); firstWindowGap < minimumGap {
		testingInstance.Fatalf("first rolling window gap=%s want>=%s", firstWindowGap, minimumGap)
	}
	if secondWindowGap := recordedTimes[rateLimitConcurrentWindowCapacity+1].Sub(recordedTimes[1]); secondWindowGap < minimumGap {
		testingInstance.Fatalf("second rolling window gap=%s want>=%s", secondWindowGap, minimumGap)
	}
}

func TestIntegrationUpstreamRateLimitReservesAtCallAdmissionAfterWorkerWait(testingInstance *testing.T) {
	gin.SetMode(gin.TestMode)
	var callMutex sync.Mutex
	callTimes := make([]time.Time, 0, rateLimitConcurrentRequestCount)
	firstCallStarted := make(chan struct{})
	releaseFirstCall := make(chan struct{})
	var releaseOnce sync.Once
	upstreamServer := httptest.NewServer(http.HandlerFunc(func(responseWriter http.ResponseWriter, httpRequest *http.Request) {
		callMutex.Lock()
		callTimes = append(callTimes, time.Now())
		callIndex := len(callTimes)
		callMutex.Unlock()
		if callIndex == 1 {
			close(firstCallStarted)
			<-releaseFirstCall
		}
		writeRateLimitUpstreamResponse(responseWriter, httpRequest.URL.Path)
	}))
	testingInstance.Cleanup(upstreamServer.Close)
	testingInstance.Cleanup(func() {
		releaseOnce.Do(func() { close(releaseFirstCall) })
	})

	configuration := rateLimitIntegrationConfiguration(upstreamServer.URL)
	configuration.UpstreamCapacity = testfixtures.UpstreamCapacity(1, rateLimitConcurrentRequestCount-1)
	configuration.UpstreamRateLimits = []proxy.UpstreamRateLimitConfiguration{{
		Origin:      upstreamServer.URL,
		MaxRequests: rateLimitConcurrentWindowCapacity,
		Interval:    rateLimitShortInterval.String(),
	}}
	router := buildRateLimitIntegrationRouter(testingInstance, configuration, newLogger(testingInstance))
	applicationServer := httptest.NewServer(router)
	testingInstance.Cleanup(applicationServer.Close)

	results := make(chan rateLimitRequestResult, rateLimitConcurrentRequestCount)
	go func() {
		statusCode, requestError := performRateLimitTextRequest(applicationServer.Client(), applicationServer.URL, proxy.ProviderNameDeepSeek)
		results <- rateLimitRequestResult{statusCode: statusCode, requestError: requestError}
	}()
	select {
	case <-firstCallStarted:
	case <-time.After(rateLimitAssertionTimeout):
		testingInstance.Fatal("first rate-limited upstream request did not start")
	}

	for requestIndex := 1; requestIndex < rateLimitConcurrentRequestCount; requestIndex++ {
		go func() {
			statusCode, requestError := performRateLimitTextRequest(applicationServer.Client(), applicationServer.URL, proxy.ProviderNameDeepSeek)
			results <- rateLimitRequestResult{statusCode: statusCode, requestError: requestError}
		}()
	}
	time.Sleep(rateLimitShortInterval + rateLimitTimingTolerance)
	releaseOnce.Do(func() { close(releaseFirstCall) })

	for resultIndex := 0; resultIndex < rateLimitConcurrentRequestCount; resultIndex++ {
		select {
		case result := <-results:
			if result.requestError != nil || result.statusCode != http.StatusOK {
				testingInstance.Fatalf("worker-saturated status=%d error=%v", result.statusCode, result.requestError)
			}
		case <-time.After(rateLimitAssertionTimeout):
			testingInstance.Fatal("worker-saturated request did not complete")
		}
	}

	callMutex.Lock()
	recordedTimes := append([]time.Time(nil), callTimes...)
	callMutex.Unlock()
	if len(recordedTimes) != rateLimitConcurrentRequestCount {
		testingInstance.Fatalf("call count=%d want=%d", len(recordedTimes), rateLimitConcurrentRequestCount)
	}
	sort.Slice(recordedTimes, func(firstIndex int, secondIndex int) bool {
		return recordedTimes[firstIndex].Before(recordedTimes[secondIndex])
	})
	minimumGap := rateLimitShortInterval - rateLimitTimingTolerance
	if rollingWindowGap := recordedTimes[rateLimitConcurrentWindowCapacity+1].Sub(recordedTimes[1]); rollingWindowGap < minimumGap {
		testingInstance.Fatalf("worker-saturated rolling window gap=%s want>=%s times=%v", rollingWindowGap, minimumGap, recordedTimes)
	}
}

func TestIntegrationCanceledWorkerAcquisitionsDoNotReserveRateSlots(testingInstance *testing.T) {
	gin.SetMode(gin.TestMode)
	clock := newRateLimitControlledClock()
	firstUpstreamStarted := make(chan struct{})
	releaseFirstUpstream := make(chan struct{})
	var releaseFirstUpstreamOnce sync.Once
	testingInstance.Cleanup(func() {
		releaseFirstUpstreamOnce.Do(func() { close(releaseFirstUpstream) })
	})
	var upstreamCallMutex sync.Mutex
	upstreamCallCount := 0
	upstreamServer := httptest.NewServer(http.HandlerFunc(func(responseWriter http.ResponseWriter, httpRequest *http.Request) {
		upstreamCallMutex.Lock()
		upstreamCallCount++
		callIndex := upstreamCallCount
		upstreamCallMutex.Unlock()
		if callIndex == 1 {
			close(firstUpstreamStarted)
			select {
			case <-releaseFirstUpstream:
			case <-httpRequest.Context().Done():
				return
			}
		}
		writeRateLimitUpstreamResponse(responseWriter, httpRequest.URL.Path)
	}))
	testingInstance.Cleanup(upstreamServer.Close)

	configuration := rateLimitIntegrationConfiguration(upstreamServer.URL)
	configuration.UpstreamCapacity = testfixtures.UpstreamCapacity(1, 1)
	configuration.UpstreamAdmissionClock = clock
	// The frozen window has slots for the first and the valid request only.
	configuration.UpstreamRateLimits = []proxy.UpstreamRateLimitConfiguration{{
		Origin:      upstreamServer.URL,
		MaxRequests: 2,
		Interval:    "2s",
	}}
	router := buildRateLimitIntegrationRouter(testingInstance, configuration, zap.NewNop().Sugar())
	applicationServer := httptest.NewServer(router)
	testingInstance.Cleanup(applicationServer.Close)
	results := make(chan rateLimitRequestResult, 1)
	go func() {
		statusCode, requestError := performRateLimitTextRequest(applicationServer.Client(), applicationServer.URL, proxy.ProviderNameDeepSeek)
		results <- rateLimitRequestResult{statusCode: statusCode, requestError: requestError}
	}()
	select {
	case <-firstUpstreamStarted:
	case <-time.After(rateLimitAssertionTimeout):
		testingInstance.Fatal("first upstream request did not start")
	}

	requestPath := "/?prompt=" + url.QueryEscape(promptValue) + "&provider=" + proxy.ProviderNameDeepSeek
	requestContext, cancelRequest := context.WithCancel(context.Background())
	httpRequest := testhttp.BearerRequest(http.MethodGet, requestPath, nil, serviceSecretValue).WithContext(requestContext)
	responseRecorder := httptest.NewRecorder()
	canceledRequestDone := make(chan struct{})
	go func() {
		router.ServeHTTP(responseRecorder, httpRequest)
		close(canceledRequestDone)
	}()
	select {
	case duration := <-clock.waiting:
		if duration != 0 {
			testingInstance.Fatalf("worker acquisition waited %s for a rate slot", duration)
		}
	case <-canceledRequestDone:
		testingInstance.Fatalf("request completed before worker acquisition: status=%d", responseRecorder.Code)
	}
	cancelRequest()
	select {
	case <-canceledRequestDone:
	case <-time.After(rateLimitAssertionTimeout):
		testingInstance.Fatal("canceled worker acquisition did not complete")
	}
	if responseRecorder.Code != 499 {
		testingInstance.Fatalf("canceled status=%d want=%d", responseRecorder.Code, 499)
	}

	releaseFirstUpstreamOnce.Do(func() { close(releaseFirstUpstream) })
	select {
	case result := <-results:
		if result.requestError != nil || result.statusCode != http.StatusOK {
			testingInstance.Fatalf("first request status=%d error=%v", result.statusCode, result.requestError)
		}
	case <-time.After(rateLimitAssertionTimeout):
		testingInstance.Fatal("first request did not complete")
	}
	go func() {
		statusCode, requestError := performRateLimitTextRequest(applicationServer.Client(), applicationServer.URL, proxy.ProviderNameDeepSeek)
		results <- rateLimitRequestResult{statusCode: statusCode, requestError: requestError}
	}()
	for validRequestDone := false; !validRequestDone; {
		select {
		case duration := <-clock.waiting:
			if duration > 0 {
				testingInstance.Fatalf("canceled worker acquisition reserved a rate slot: valid request waits %s", duration)
			}
		case result := <-results:
			if result.requestError != nil || result.statusCode != http.StatusOK {
				testingInstance.Fatalf("valid request after canceled worker acquisitions status=%d error=%v", result.statusCode, result.requestError)
			}
			validRequestDone = true
		}
	}
	upstreamCallMutex.Lock()
	actualUpstreamCallCount := upstreamCallCount
	upstreamCallMutex.Unlock()
	if actualUpstreamCallCount != 2 {
		testingInstance.Fatalf("upstream call count=%d want=2", actualUpstreamCallCount)
	}
}

func TestIntegrationUpstreamRateLimitsAreIndependentByOrigin(testingInstance *testing.T) {
	gin.SetMode(gin.TestMode)
	firstUpstreamServer := httptest.NewServer(http.HandlerFunc(func(responseWriter http.ResponseWriter, httpRequest *http.Request) {
		writeRateLimitUpstreamResponse(responseWriter, httpRequest.URL.Path)
	}))
	testingInstance.Cleanup(firstUpstreamServer.Close)
	secondUpstreamServer := httptest.NewServer(http.HandlerFunc(func(responseWriter http.ResponseWriter, httpRequest *http.Request) {
		writeRateLimitUpstreamResponse(responseWriter, httpRequest.URL.Path)
	}))
	testingInstance.Cleanup(secondUpstreamServer.Close)

	configuration := rateLimitIntegrationConfiguration(firstUpstreamServer.URL)
	configuration.Endpoints.SetProviderBaseURL(proxy.ProviderNameDashScope, secondUpstreamServer.URL)
	configuration.UpstreamRateLimits = []proxy.UpstreamRateLimitConfiguration{
		{Origin: firstUpstreamServer.URL, MaxRequests: 1, Interval: "2s"},
		{Origin: secondUpstreamServer.URL, MaxRequests: 1, Interval: "2s"},
	}
	router := buildRateLimitIntegrationRouter(testingInstance, configuration, newLogger(testingInstance))
	applicationServer := httptest.NewServer(router)
	testingInstance.Cleanup(applicationServer.Close)

	firstStatus, firstError := performRateLimitTextRequest(applicationServer.Client(), applicationServer.URL, proxy.ProviderNameDeepSeek)
	if firstError != nil || firstStatus != http.StatusOK {
		testingInstance.Fatalf("first origin status=%d error=%v", firstStatus, firstError)
	}
	independentClient := &http.Client{Timeout: 500 * time.Millisecond}
	secondStatus, secondError := performRateLimitTextRequest(independentClient, applicationServer.URL, proxy.ProviderNameDashScope)
	if secondError != nil || secondStatus != http.StatusOK {
		testingInstance.Fatalf("second origin status=%d error=%v", secondStatus, secondError)
	}
}

func TestIntegrationUpstreamRateLimitCountsOpenAIRetries(testingInstance *testing.T) {
	gin.SetMode(gin.TestMode)
	var callMutex sync.Mutex
	callTimes := make([]time.Time, 0, 2)
	upstreamServer := httptest.NewServer(http.HandlerFunc(func(responseWriter http.ResponseWriter, httpRequest *http.Request) {
		if httpRequest.URL.Path != rateLimitResponsesPath {
			http.NotFound(responseWriter, httpRequest)
			return
		}
		callMutex.Lock()
		callTimes = append(callTimes, time.Now())
		callCount := len(callTimes)
		callMutex.Unlock()
		if callCount == 1 {
			responseWriter.WriteHeader(http.StatusInternalServerError)
			return
		}
		responseWriter.Header().Set("Content-Type", contentTypeJSON)
		_, _ = io.WriteString(responseWriter, rateLimitOpenAIResponse)
	}))
	testingInstance.Cleanup(upstreamServer.Close)

	configuration := rateLimitIntegrationConfiguration(upstreamServer.URL)
	configuration.UpstreamRateLimits = []proxy.UpstreamRateLimitConfiguration{{
		Origin:      upstreamServer.URL,
		MaxRequests: 1,
		Interval:    "900ms",
	}}
	router := buildRateLimitIntegrationRouter(testingInstance, configuration, newLogger(testingInstance))
	applicationServer := httptest.NewServer(router)
	testingInstance.Cleanup(applicationServer.Close)

	statusCode, requestError := performRateLimitTextRequest(applicationServer.Client(), applicationServer.URL, proxy.ProviderNameOpenAI)
	if requestError != nil || statusCode != http.StatusOK {
		testingInstance.Fatalf("retry status=%d error=%v", statusCode, requestError)
	}
	callMutex.Lock()
	recordedTimes := append([]time.Time(nil), callTimes...)
	callMutex.Unlock()
	if len(recordedTimes) != 2 {
		testingInstance.Fatalf("retry call count=%d want=2", len(recordedTimes))
	}
	if retryGap := recordedTimes[1].Sub(recordedTimes[0]); retryGap < 800*time.Millisecond {
		testingInstance.Fatalf("retry gap=%s want>=800ms", retryGap)
	}
}

func TestIntegrationUpstreamRateLimitDisabledPreservesConcurrentTextAndDictation(testingInstance *testing.T) {
	gin.SetMode(gin.TestMode)
	arrivals := make(chan struct{}, 2)
	releaseUpstream := make(chan struct{})
	var releaseOnce sync.Once
	upstreamServer := httptest.NewServer(http.HandlerFunc(func(responseWriter http.ResponseWriter, httpRequest *http.Request) {
		arrivals <- struct{}{}
		<-releaseUpstream
		writeRateLimitUpstreamResponse(responseWriter, httpRequest.URL.Path)
	}))
	testingInstance.Cleanup(upstreamServer.Close)
	testingInstance.Cleanup(func() {
		releaseOnce.Do(func() { close(releaseUpstream) })
	})

	configuration := rateLimitIntegrationConfiguration(upstreamServer.URL)
	configuration.UpstreamCapacity = testfixtures.UpstreamCapacity(2, 2)
	configuration.LogLevel = ""
	router := buildRateLimitIntegrationRouter(testingInstance, configuration, nil)
	applicationServer := httptest.NewServer(router)
	testingInstance.Cleanup(applicationServer.Close)

	results := make(chan rateLimitRequestResult, 2)
	go func() {
		statusCode, requestError := performRateLimitTextRequest(applicationServer.Client(), applicationServer.URL, proxy.ProviderNameDeepSeek)
		results <- rateLimitRequestResult{statusCode: statusCode, requestError: requestError}
	}()
	go func() {
		statusCode, requestError := performRateLimitDictationRequest(applicationServer.Client(), applicationServer.URL)
		results <- rateLimitRequestResult{statusCode: statusCode, requestError: requestError}
	}()

	for arrivalIndex := 0; arrivalIndex < 2; arrivalIndex++ {
		select {
		case <-arrivals:
		case <-time.After(rateLimitAssertionTimeout):
			testingInstance.Fatal("text and dictation did not reach the unrestricted shared HTTP client concurrently")
		}
	}
	releaseOnce.Do(func() { close(releaseUpstream) })
	for resultIndex := 0; resultIndex < 2; resultIndex++ {
		select {
		case result := <-results:
			if result.requestError != nil || result.statusCode != http.StatusOK {
				testingInstance.Fatalf("unrestricted status=%d error=%v", result.statusCode, result.requestError)
			}
		case <-time.After(rateLimitAssertionTimeout):
			testingInstance.Fatal("unrestricted request did not complete after upstream release")
		}
	}
}

func TestIntegrationUpstreamRateLimitCancellationReturnsGatewayTimeoutAndLogs(testingInstance *testing.T) {
	gin.SetMode(gin.TestMode)
	var callMutex sync.Mutex
	upstreamCallCount := 0
	upstreamServer := httptest.NewServer(http.HandlerFunc(func(responseWriter http.ResponseWriter, httpRequest *http.Request) {
		callMutex.Lock()
		upstreamCallCount++
		callMutex.Unlock()
		writeRateLimitUpstreamResponse(responseWriter, httpRequest.URL.Path)
	}))
	testingInstance.Cleanup(upstreamServer.Close)

	rateWaitStarted := make(chan struct{})
	var rateWaitOnce sync.Once
	observedCore, observedLogs := observer.New(zapcore.DebugLevel)
	loggerInstance := zap.New(observedCore, zap.Hooks(func(entry zapcore.Entry) error {
		if entry.Message == "upstream HTTP admission" && observedLogs.FilterMessage(entry.Message).FilterField(zap.String("decision", "rate_wait")).Len() > 0 {
			rateWaitOnce.Do(func() { close(rateWaitStarted) })
		}
		return nil
	}))
	testingInstance.Cleanup(func() { _ = loggerInstance.Sync() })
	configuration := rateLimitIntegrationConfiguration(upstreamServer.URL)
	configuration.UpstreamRateLimits = []proxy.UpstreamRateLimitConfiguration{{
		Origin:      upstreamServer.URL,
		MaxRequests: 1,
		Interval:    "2s",
	}}
	router := buildRateLimitIntegrationRouter(testingInstance, configuration, loggerInstance.Sugar())
	applicationServer := httptest.NewServer(router)
	testingInstance.Cleanup(applicationServer.Close)
	firstStatus, firstError := performRateLimitTextRequest(applicationServer.Client(), applicationServer.URL, proxy.ProviderNameDeepSeek)
	if firstError != nil || firstStatus != http.StatusOK {
		testingInstance.Fatalf("first status=%d error=%v", firstStatus, firstError)
	}

	cancelingGateway := httptest.NewServer(http.HandlerFunc(func(responseWriter http.ResponseWriter, httpRequest *http.Request) {
		requestContext, cancelRequest := context.WithCancel(httpRequest.Context())
		defer cancelRequest()
		go func() {
			select {
			case <-rateWaitStarted:
				timer := time.NewTimer(rateLimitCancellationTimeout)
				defer timer.Stop()
				select {
				case <-timer.C:
					cancelRequest()
				case <-requestContext.Done():
				}
			case <-requestContext.Done():
			}
		}()
		// Request preparation can exceed the cancellation interval under the race detector.
		time.Sleep(2 * rateLimitCancellationTimeout)
		router.ServeHTTP(responseWriter, httpRequest.WithContext(requestContext))
	}))
	testingInstance.Cleanup(cancelingGateway.Close)
	secondStatus, secondError := performRateLimitTextRequest(cancelingGateway.Client(), cancelingGateway.URL, proxy.ProviderNameDeepSeek)
	if secondError != nil || secondStatus != 499 {
		testingInstance.Fatalf("canceled status=%d error=%v", secondStatus, secondError)
	}

	callMutex.Lock()
	actualUpstreamCallCount := upstreamCallCount
	callMutex.Unlock()
	if actualUpstreamCallCount != 1 {
		testingInstance.Fatalf("upstream call count=%d want=1", actualUpstreamCallCount)
	}
	if len(observedLogs.FilterMessage(constants.LogEventUpstreamRateLimitDelayed).All()) != 1 {
		testingInstance.Fatal("expected one delayed rate-limit log")
	}
	if len(observedLogs.FilterMessage(constants.LogEventUpstreamRateLimitCanceled).All()) != 1 {
		testingInstance.Fatal("expected one canceled rate-limit log")
	}
}

func rateLimitIntegrationConfiguration(upstreamURL string) proxy.Configuration {
	endpoints := proxy.NewEndpoints()
	endpoints.SetProviderBaseURL(proxy.ProviderNameOpenAI, upstreamURL+"/v1")
	endpoints.SetProviderTransportURL(proxy.ProviderNameOpenAI, "dictation", upstreamURL+rateLimitDictationPath)
	endpoints.SetProviderBaseURL(proxy.ProviderNameDeepSeek, upstreamURL)
	endpoints.SetProviderBaseURL(proxy.ProviderNameDashScope, upstreamURL)
	return proxy.Configuration{
		Endpoints:             endpoints,
		LogLevel:              logLevelDebug,
		UpstreamCapacity:      testfixtures.UpstreamCapacity(rateLimitConcurrentRequestCount, rateLimitConcurrentRequestCount),
		RequestTimeoutSeconds: rateLimitRequestTimeoutSeconds,
	}
}

func buildRateLimitIntegrationRouter(testingInstance *testing.T, configuration proxy.Configuration, structuredLogger *zap.SugaredLogger) http.Handler {
	testingInstance.Helper()
	previousHTTPClient := proxy.HTTPClient
	proxy.HTTPClient = &http.Client{Timeout: time.Duration(rateLimitRequestTimeoutSeconds) * time.Second}
	testingInstance.Cleanup(func() { proxy.HTTPClient = previousHTTPClient })
	router, buildError := buildIntegrationRouter(testingInstance, configuration, structuredLogger)
	if buildError != nil {
		testingInstance.Fatalf(buildRouterFailedFormat, buildError)
	}
	return router
}

func performRateLimitTextRequest(httpClient *http.Client, applicationURL string, providerName string) (int, error) {
	requestURL, parseError := url.Parse(applicationURL)
	if parseError != nil {
		return 0, parseError
	}
	queryValues := requestURL.Query()
	queryValues.Set(promptQueryParameter, promptValue)

	queryValues.Set("provider", providerName)
	requestURL.RawQuery = queryValues.Encode()
	httpResponse, requestError := testhttp.Get(httpClient, requestURL.String(), serviceSecretValue)
	if requestError != nil {
		return 0, requestError
	}
	defer httpResponse.Body.Close()
	_, _ = io.Copy(io.Discard, httpResponse.Body)
	return httpResponse.StatusCode, nil
}

func performRateLimitDictationRequest(httpClient *http.Client, applicationURL string) (int, error) {
	requestBody := &bytes.Buffer{}
	multipartWriter := multipart.NewWriter(requestBody)
	audioPart, createError := multipartWriter.CreateFormFile("audio", "recording.webm")
	if createError != nil {
		return 0, createError
	}
	if _, writeError := audioPart.Write([]byte("audio")); writeError != nil {
		return 0, writeError
	}
	if closeError := multipartWriter.Close(); closeError != nil {
		return 0, closeError
	}
	requestURL := applicationURL + "/dictate?provider=" + proxy.ProviderNameOpenAI
	httpRequest, requestError := testhttp.NewBearerRequest(http.MethodPost, requestURL, requestBody, serviceSecretValue)
	if requestError != nil {
		return 0, requestError
	}
	httpRequest.Header.Set("Content-Type", multipartWriter.FormDataContentType())
	httpResponse, responseError := httpClient.Do(httpRequest)
	if responseError != nil {
		return 0, responseError
	}
	defer httpResponse.Body.Close()
	_, _ = io.Copy(io.Discard, httpResponse.Body)
	return httpResponse.StatusCode, nil
}

func writeRateLimitUpstreamResponse(responseWriter http.ResponseWriter, requestPath string) {
	responseWriter.Header().Set("Content-Type", contentTypeJSON)
	switch requestPath {
	case "/responses":
		_, _ = io.WriteString(responseWriter, `{"status":"completed","output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"ok"}]}]}`)
	case rateLimitChatPath:
		_, _ = io.WriteString(responseWriter, rateLimitTextResponse)
	case rateLimitDictationPath:
		_, _ = io.WriteString(responseWriter, rateLimitDictationResponse)
	default:
		http.Error(responseWriter, "unexpected upstream path", http.StatusNotFound)
	}
}

// rateLimitControlledClock advances only after the integration test observes a wait.
type rateLimitControlledClock struct {
	mutex    sync.Mutex
	now      time.Time
	advanced chan struct{}
	waiting  chan time.Duration
}

func newRateLimitControlledClock() *rateLimitControlledClock {
	return &rateLimitControlledClock{now: time.Date(2026, time.November, 17, 0, 0, 0, 0, time.UTC), advanced: make(chan struct{}), waiting: make(chan time.Duration, 1)}
}
func (clock *rateLimitControlledClock) Now() time.Time {
	clock.mutex.Lock()
	defer clock.mutex.Unlock()
	return clock.now
}
func (clock *rateLimitControlledClock) Wait(ctx context.Context, changed <-chan struct{}, duration time.Duration) error {
	clock.mutex.Lock()
	started := clock.now
	advanced := clock.advanced
	clock.mutex.Unlock()
	select {
	case clock.waiting <- duration:
	case <-ctx.Done():
		return ctx.Err()
	}
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-changed:
			return nil
		case <-advanced:
			clock.mutex.Lock()
			elapsed := clock.now.Sub(started)
			advanced = clock.advanced
			clock.mutex.Unlock()
			if duration > 0 && elapsed >= duration {
				return nil
			}
		}
	}
}
func (clock *rateLimitControlledClock) advance(duration time.Duration) {
	clock.mutex.Lock()
	defer clock.mutex.Unlock()
	clock.now = clock.now.Add(duration)
	close(clock.advanced)
	clock.advanced = make(chan struct{})
}
