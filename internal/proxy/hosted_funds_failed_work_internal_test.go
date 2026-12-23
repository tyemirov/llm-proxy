package proxy

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tyemirov/llm-proxy/pkg/llmproxycontract"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

const failedWorkCompleteUsage = `{"input_tokens":1000,"output_tokens":100,"input_tokens_details":{"cached_tokens":0},"output_tokens_details":{"reasoning_tokens":100}}`

// failedWorkRequest sends one prepaid prompt and returns the HTTP status.
// A disconnected caller receives status zero.
func failedWorkRequest(t *testing.T, ctx context.Context, server *httptest.Server, key string, headers map[string]string) int {
	t.Helper()
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, server.URL+"/?provider=openai&model=gpt-6.2-sol", strings.NewReader(`{"prompt":"funded prompt"}`))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set(llmproxycontract.HeaderIdempotencyKey, key)
	for name, value := range headers {
		request.Header.Set(name, value)
	}
	response, err := server.Client().Do(request)
	if err != nil {
		return 0
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	validateHostedIdentityResponse(t, request, response, body)
	return response.StatusCode
}

// waitEndedJournalRequest returns the only request after its execution ends.
func waitEndedJournalRequest(t *testing.T, database *gormManagedTenantDatabase) managedJournalRequestRecord {
	t.Helper()
	var request managedJournalRequestRecord
	waitPaymentRuntime(t, func() bool {
		if err := database.database.First(&request).Error; err != nil {
			t.Fatal(err)
		}
		return request.State != journalRequestAccepted && request.State != journalRequestExecuting
	})
	return request
}

func assertFailedWorkSettled(t *testing.T, database *gormManagedTenantDatabase, management *httptest.Server, request managedJournalRequestRecord, providerCost map[string]any) {
	t.Helper()
	zero := map[string]any{"numerator": "0", "denominator": "1"}
	for range 2 {
		if err := database.reconcileHostedFunds(t.Context(), ratingTestAcceptanceTime().Add(time.Minute)); err != nil {
			t.Fatal(err)
		}
		assertHostedFundsBalance(t, database, 5, 5)
		assertFundsCreditRemainder(t, database, "0", "1")
	}
	account := "/billing-accounts/billing-journal"
	reservation := ratingHTTPExchange(t, management, http.MethodGet, account+"/reservations/"+request.ID, "", http.StatusOK)
	if reservation["state"] != fundsReservationSettled || reservation["revision"] != float64(2) {
		t.Fatalf("failed work reservation=%v", reservation)
	}
	balance := ratingHTTPExchange(t, management, http.MethodGet, fundsBalanceTestPath, "", http.StatusOK)
	if balance["reserved_cents"] != "0" || balance["pending_cents"] != "0" || balance["spent_cents"] != "0" {
		t.Fatalf("failed work balance=%v", balance)
	}
	summary := ratingHTTPExchange(t, management, http.MethodGet, account+"/requests/"+request.ID+"/charge-summary", "", http.StatusOK)
	if summary["state"] != string(requestChargeRated) || !reflect.DeepEqual(summary["customer_charge"], zero) || !reflect.DeepEqual(summary["net_customer_charge"], zero) || !reflect.DeepEqual(summary["customer_credits"], zero) {
		t.Fatalf("failed work summary=%v", summary)
	}
	for _, value := range ratingHTTPExchange(t, management, http.MethodGet, account+"/charges", "", http.StatusOK)["charges"].([]any) {
		charge := value.(map[string]any)
		want := any(zero)
		if charge["state"] != chargeRated {
			want = nil
		}
		if !reflect.DeepEqual(charge["customer_charge"], want) || !reflect.DeepEqual(charge["net_customer_charge"], want) {
			t.Fatalf("failed work shows a customer charge=%v", charge)
		}
	}
	if providerCost != nil && (!reflect.DeepEqual(summary["provider_cost"], providerCost) || !reflect.DeepEqual(reservation["known_platform_exposure"], providerCost)) {
		t.Fatalf("absorbed cost was not retained: summary=%v reservation=%v", summary, reservation)
	}
	report, err := ReadHostedFinancialSignals(t.Context(), hostedSignalsDatabasePath(t, database))
	if err != nil {
		t.Fatal(err)
	}
	exposure := map[string]any{"numerator": report.KnownPlatformExposure.Numerator, "denominator": report.KnownPlatformExposure.Denominator}
	if providerCost == nil {
		providerCost = zero
	}
	if report.AbsorbedRequests.Count != 1 || report.AbsorbedRequests.OldestAt == nil || report.OpenReconciliationCases.Count != 0 || report.UnresolvedAttempts.Count != 0 || report.ActiveAttempts.Count != 0 || !reflect.DeepEqual(exposure, providerCost) || report.ReconciliationHeldCents != "0" {
		t.Fatalf("absorbed work signals=%+v", report)
	}
}

func TestHostedFundsFailedWorkReturnsFullBalance(t *testing.T) {
	knownCost := map[string]any{"numerator": "7", "denominator": "2500"}
	for _, scenario := range []struct {
		name         string
		status       int
		body         string
		want         int
		providerCost map[string]any
	}{
		{"rate limit", http.StatusTooManyRequests, `{"error":{"message":"rate limited"}}`, http.StatusTooManyRequests, nil},
		{"invalid request", http.StatusBadRequest, `{"error":{"message":"bad"}}`, http.StatusBadGateway, nil},
		{"rejected credential", http.StatusUnauthorized, `{"error":{"message":"bad key"}}`, http.StatusBadGateway, nil},
		{"provider error", http.StatusInternalServerError, `{"error":{"message":"oops"}}`, http.StatusBadGateway, nil},
		{"provider error with usage", http.StatusInternalServerError, `{"error":{"message":"oops"},"usage":` + failedWorkCompleteUsage + `}`, http.StatusBadGateway, knownCost},
		{"empty output", http.StatusOK, `{"id":"empty","status":"completed","output_text":"","output":[],"usage":` + failedWorkCompleteUsage + `}`, http.StatusBadGateway, knownCost},
		{"usage above the bound", http.StatusBadRequest, `{"error":{"message":"bad"},"usage":{"input_tokens":1001,"output_tokens":100,"input_tokens_details":{"cached_tokens":0},"output_tokens_details":{"reasoning_tokens":0}}}`, http.StatusBadGateway, map[string]any{"numerator": "1401", "denominator": "500000"}},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			database, _, management, _ := newHostedRatingFixture(t)
			seedHostedFunds(t, database, 5)
			upstream := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				if request.Method == http.MethodDelete {
					writer.WriteHeader(http.StatusNoContent)
					return
				}
				writer.Header().Set("Content-Type", "application/json")
				writer.WriteHeader(scenario.status)
				_, _ = io.WriteString(writer, scenario.body)
			}))
			t.Cleanup(upstream.Close)
			server := newHostedIdentityHTTPServer(t, database, upstream.URL, t.TempDir(), fundsDependencies(hostedRatingFixtureAdmission(t, 1)))
			status := failedWorkRequest(t, t.Context(), server, "failed-work", nil)
			if status < http.StatusBadRequest {
				t.Fatalf("failed work status=%d", status)
			}
			request := waitEndedJournalRequest(t, database)
			assertFailedWorkSettled(t, database, management, request, scenario.providerCost)
		})
	}
}

func TestHostedFundsInterruptedWorkReturnsFullBalance(t *testing.T) {
	for _, scenario := range []string{"dropped connection", "customer disconnect", "request deadline"} {
		t.Run(scenario, func(t *testing.T) {
			database, _, management, prices := newHostedRatingFixture(t)
			seedHostedFunds(t, database, 5)
			entered := make(chan struct{}, 1)
			upstream := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				if _, err := io.Copy(io.Discard, request.Body); err != nil {
					return
				}
				entered <- struct{}{}
				if scenario == "dropped connection" {
					connection, _, err := writer.(http.Hijacker).Hijack()
					if err != nil {
						t.Error(err)
						return
					}
					connection.Close()
					return
				}
				<-request.Context().Done()
			}))
			t.Cleanup(upstream.Close)
			server := newHostedIdentityHTTPServer(t, database, upstream.URL, t.TempDir(), fundsDependencies(prices))
			ctx, disconnect := context.WithCancel(t.Context())
			defer disconnect()
			headers := map[string]string{}
			switch scenario {
			case "customer disconnect":
				go func() {
					<-entered
					disconnect()
				}()
			case "request deadline":
				headers[llmproxycontract.HeaderRequestTimeoutSeconds] = "1"
			}
			if status := failedWorkRequest(t, ctx, server, "interrupted-work", headers); status == http.StatusOK {
				t.Fatal("interrupted work succeeded")
			}
			request := waitEndedJournalRequest(t, database)
			if request.State != journalRequestUncertain {
				t.Fatalf("interrupted request=%+v", request)
			}
			assertFailedWorkSettled(t, database, management, request, nil)
		})
	}
}

// The caller leaves after the provider reports usage and before the next attempt.
func TestHostedFundsCustomerCancellationPaysMeasuredUsage(t *testing.T) {
	for _, scenario := range []struct {
		name, usage, state string
		available          int64
		numerator          string
	}{
		{"measured", failedWorkCompleteUsage, fundsReservationSettled, 5, "91"},
		{"unmeasured", `{}`, fundsReservationSettled, 5, "0"},
		{"above the bound", `{"input_tokens":1001,"output_tokens":100,"input_tokens_details":{"cached_tokens":0},"output_tokens_details":{"reasoning_tokens":0}}`, fundsReservationReconciliation, 2, "0"},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			database, _, management, prices := newHostedRatingFixture(t)
			seedHostedFunds(t, database, 5)
			var calls atomic.Int64
			upstream := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				if request.Method == http.MethodDelete {
					writer.WriteHeader(http.StatusNoContent)
					return
				}
				calls.Add(1)
				writer.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(writer, `{"id":"partial","status":"incomplete","incomplete_details":{"reason":"max_output_tokens"},"output_text":"partial","usage":`+scenario.usage+`}`)
			}))
			t.Cleanup(upstream.Close)
			router, _, _ := newHostedIdentityHTTPHandler(t, database, upstream.URL, t.TempDir(), fundsDependencies(prices))
			callers := make(chan context.Context, 1)
			server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				callers <- request.Context()
				router.ServeHTTP(writer, request)
			}))
			server.Client().Transport = hostedIdentityTransport{next: server.Client().Transport}
			t.Cleanup(server.Close)
			ctx, disconnect := context.WithCancel(t.Context())
			defer disconnect()
			if err := database.database.Callback().Create().After("gorm:commit_or_rollback_transaction").Register("test:cancel_after_usage", func(transaction *gorm.DB) {
				if transaction.Statement.Table != "managed_journal_observation_records" {
					return
				}
				disconnect()
				select {
				case <-(<-callers).Done():
				case <-time.After(5 * time.Second):
					t.Error("server did not observe the disconnect")
				}
			}); err != nil {
				t.Fatal(err)
			}
			if status := failedWorkRequest(t, ctx, server, "cancelled-work", nil); status != 0 {
				t.Fatalf("cancelled request status=%d", status)
			}
			request := waitEndedJournalRequest(t, database)
			if request.State != journalRequestFailed || request.FailureCode != journalFailureCustomerCancelled || calls.Load() != 1 {
				t.Fatalf("cancelled request=%+v calls=%d", request, calls.Load())
			}
			for range 2 {
				if err := database.reconcileHostedFunds(t.Context(), ratingTestAcceptanceTime().Add(time.Minute)); err != nil {
					t.Fatal(err)
				}
			}
			assertHostedFundsBalance(t, database, 5, scenario.available)
			denominator := "25000"
			if scenario.numerator == "0" {
				denominator = "1"
			}
			assertFundsCreditRemainder(t, database, scenario.numerator, denominator)
			var reservation managedFundsReservationRecord
			if err := database.database.First(&reservation).Error; err != nil || reservation.State != scenario.state {
				t.Fatalf("cancelled reservation=%+v error=%v", reservation, err)
			}
			summary := ratingHTTPExchange(t, management, http.MethodGet, "/billing-accounts/billing-journal/requests/"+request.ID+"/charge-summary", "", http.StatusOK)
			if scenario.state == fundsReservationReconciliation {
				if summary["state"] != string(requestChargeUnresolved) || summary["customer_charge"] != nil {
					t.Fatalf("held cancellation summary=%v", summary)
				}
				return
			}
			if summary["state"] != string(requestChargeRated) || !reflect.DeepEqual(summary["net_customer_charge"], map[string]any{"numerator": scenario.numerator, "denominator": denominator}) {
				t.Fatalf("cancellation summary=%v", summary)
			}
		})
	}
}

// A server stop is not a customer cancellation, also when usage is known.
func TestHostedFundsServerStopIsNotCustomerCancellation(t *testing.T) {
	stopped, stop := context.WithCancelCause(t.Context())
	stop(errApplicationStopping)
	disconnected, disconnect := context.WithCancel(t.Context())
	disconnect()
	expired, expire := context.WithTimeoutCause(t.Context(), 0, errRequestTimeoutBudgetExpired)
	defer expire()
	<-expired.Done()
	for _, scenario := range []struct {
		name  string
		ctx   context.Context
		cause error
		want  string
	}{
		{"customer disconnect", disconnected, context.Canceled, journalFailureCustomerCancelled},
		{"provider error before disconnect", disconnected, io.ErrUnexpectedEOF, journalFailureProviderExecution},
		{"server stop", stopped, context.Canceled, journalFailureProviderExecution},
		{"deadline", expired, context.DeadlineExceeded, journalFailureProviderExecution},
		{"active caller", t.Context(), context.Canceled, journalFailureProviderExecution},
		{"never dispatched", t.Context(), errUpstreamNotDispatched, journalFailureNotDispatched},
		{"customer disconnect in the queue", disconnected, errors.Join(errUpstreamNotDispatched, context.Canceled), journalFailureCustomerCancelled},
		{"server stop in the queue", stopped, errors.Join(errUpstreamNotDispatched, context.Canceled), journalFailureNotDispatched},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			if got := hostedExecutionFailure(scenario.ctx, scenario.cause); got != scenario.want {
				t.Fatalf("failure=%s want=%s", got, scenario.want)
			}
		})
	}
}

// Both refused requests stay in the upstream queue boundary and never reach the provider.
func TestHostedFundsUndispatchedRequestReturnsFullBalance(t *testing.T) {
	for _, scenario := range []struct {
		name      string
		occupants int
		timeout   string
		want      int
	}{
		{"full queue", 2, "", http.StatusServiceUnavailable},
		{"deadline in the queue", 1, "1", http.StatusGatewayTimeout},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			database, _, _, prices := newHostedRatingFixture(t)
			seedHostedFunds(t, database, 5)
			var calls atomic.Int64
			release := make(chan struct{})
			var once sync.Once
			unblock := func() { once.Do(func() { close(release) }) }
			upstream := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				if request.Method == http.MethodDelete {
					writer.WriteHeader(http.StatusNoContent)
					return
				}
				if request.URL.Path == "/occupied" {
					<-release
					return
				}
				calls.Add(1)
				writer.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(writer, `{"id":"funded-provider-result","status":"completed","output_text":"funded result","usage":`+failedWorkCompleteUsage+`}`)
			}))
			t.Cleanup(upstream.Close)
			t.Cleanup(unblock)
			raw := testUpstreamCapacity(1, 1)
			raw.Global.Active, raw.InteractiveReserve = 2, 1
			raw.Origins = []UpstreamOriginCapacity{{Origin: upstream.URL, Active: 1, Queued: 1}}
			capacity, err := newUpstreamCapacity(raw, upstreamRateLimits{})
			if err != nil {
				t.Fatal(err)
			}
			client := newAdmissionHTTPDoer(dispatchGateHTTPDoer{next: http.DefaultClient}, capacity, upstreamRateLimits{}, zap.NewNop().Sugar(), systemUpstreamAdmissionClock{})
			finished := make(chan error, scenario.occupants)
			for range scenario.occupants {
				occupied, err := http.NewRequestWithContext(requestContextWithUpstreamScope(t.Context(), upstreamRequestScope{tenant: "other", account: "other", class: upstreamInteractive}), http.MethodGet, upstream.URL+"/occupied", nil)
				if err != nil {
					t.Fatal(err)
				}
				go func() {
					response, err := client.Do(occupied)
					if err == nil {
						err = response.Body.Close()
					}
					finished <- err
				}()
			}
			waitPaymentRuntime(t, func() bool {
				scheduler := client.(*admissionHTTPDoer).scheduler
				scheduler.mutex.Lock()
				defer scheduler.mutex.Unlock()
				usage := scheduler.origins[upstream.URL].usage
				return usage.active == 1 && usage.admitted == scenario.occupants
			})
			router, _, _ := newHostedIdentityHTTPHandlerWithClient(t, database, client, upstream.URL, t.TempDir(), fundsDependencies(prices))
			server := httptest.NewServer(router)
			server.Client().Transport = hostedIdentityTransport{next: server.Client().Transport}
			t.Cleanup(server.Close)
			headers := map[string]string{}
			if scenario.timeout != "" {
				headers[llmproxycontract.HeaderRequestTimeoutSeconds] = scenario.timeout
			}
			if status := failedWorkRequest(t, t.Context(), server, "refused-work", headers); status != scenario.want {
				t.Fatalf("refused status=%d want=%d", status, scenario.want)
			}
			request := waitEndedJournalRequest(t, database)
			var attempt managedJournalAttemptRecord
			if err := database.database.First(&attempt).Error; err != nil {
				t.Fatal(err)
			}
			if request.State != journalRequestFailed || request.FailureCode != journalFailureNotDispatched || attempt.State != journalAttemptPrepared || attempt.DispatchAt != nil {
				t.Fatalf("refused request=%+v attempt=%+v", request, attempt)
			}
			for range 2 {
				if err := database.reconcileHostedFunds(t.Context(), ratingTestAcceptanceTime().Add(time.Second)); err != nil {
					t.Fatal(err)
				}
				assertHostedFundsBalance(t, database, 5, 5)
			}
			var reservation managedFundsReservationRecord
			if err := database.database.First(&reservation).Error; err != nil || reservation.State != fundsReservationReleased {
				t.Fatalf("refused reservation=%+v error=%v", reservation, err)
			}
			unblock()
			for range scenario.occupants {
				if err := <-finished; err != nil {
					t.Fatal(err)
				}
			}
			if status := failedWorkRequest(t, t.Context(), server, "accepted-work", nil); status != http.StatusOK || calls.Load() != 1 {
				t.Fatalf("new request status=%d calls=%d", status, calls.Load())
			}
		})
	}
}

// failFinancialRead fails one read of a table until the test ends.
func failFinancialRead(t *testing.T, database *gormManagedTenantDatabase, table string, read int64) {
	t.Helper()
	const name = "test:failed_work_read"
	var reads atomic.Int64
	callback := database.database.Callback().Query()
	if err := callback.Before("gorm:query").Register(name, func(tx *gorm.DB) {
		if !tx.DryRun && tx.Statement.Table == table && reads.Add(1) == read {
			tx.AddError(errors.New("controlled_failed_work_read"))
		}
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = callback.Remove(name) })
}

// A failed read must not present failed work as charged or as settled.
func TestHostedFundsFailedWorkReadFailuresPublishNoCharge(t *testing.T) {
	const account = "/billing-accounts/billing-journal"
	for _, scenario := range []struct {
		name string
		path func(managedChargeRecord) string
	}{
		{"charge list", func(managedChargeRecord) string { return "/charges" }},
		{"charge", func(charge managedChargeRecord) string { return "/charges/" + charge.ID }},
		{"charge summary", func(charge managedChargeRecord) string { return "/requests/" + charge.RequestID + "/charge-summary" }},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			database, _, management, prices := newHostedRatingFixture(t)
			seedHostedFunds(t, database, 5)
			upstream := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
				writer.Header().Set("Content-Type", "application/json")
				writer.WriteHeader(http.StatusInternalServerError)
				_, _ = io.WriteString(writer, `{"error":{"message":"oops"},"usage":`+failedWorkCompleteUsage+`}`)
			}))
			t.Cleanup(upstream.Close)
			server := newHostedIdentityHTTPServer(t, database, upstream.URL, t.TempDir(), fundsDependencies(prices))
			failedWorkRequest(t, t.Context(), server, "failed-read", nil)
			waitEndedJournalRequest(t, database)
			if err := database.reconcileHostedFunds(t.Context(), ratingTestAcceptanceTime()); err != nil {
				t.Fatal(err)
			}
			var charge managedChargeRecord
			if err := database.database.First(&charge).Error; err != nil {
				t.Fatal(err)
			}
			failFinancialRead(t, database, "managed_funds_settlement_records", 1)
			body := ratingHTTPExchange(t, management, http.MethodGet, account+scenario.path(charge), "", http.StatusInternalServerError)
			if body["customer_charge"] != nil || body["charges"] != nil {
				t.Fatalf("failed read published a charge: %v", body)
			}
			ratingHTTPExchange(t, management, http.MethodGet, account+scenario.path(charge), "", http.StatusOK)
		})
	}
}

func TestHostedFundsSettlementRetriesFailedAttemptCount(t *testing.T) {
	fixture := newFundsAdmissionFixture(t)
	hostedIdentityHTTP(t, fixture.generation, "attempt-count", "funded prompt", http.StatusOK)
	var request managedJournalRequestRecord
	if err := fixture.database.database.First(&request).Error; err != nil {
		t.Fatal(err)
	}
	failFinancialRead(t, fixture.database, "managed_journal_attempt_records", 1)
	settle := func(transaction *gorm.DB) error {
		return settleHostedFunds(transaction, request.ID, ratingTestAcceptanceTime())
	}
	if err := fixture.database.database.Transaction(settle); err == nil || !strings.Contains(err.Error(), "count dispatched attempts") {
		t.Fatalf("attempt count failure=%v", err)
	}
	assertHostedFundsBalance(t, fixture.database, 5, 2)
	if err := deliverFundsFixture(t, fixture.database); err != nil {
		t.Fatal(err)
	}
	assertHostedFundsBalance(t, fixture.database, 5, 5)
}

// Recovery must leave a request that its worker finished after the first read.
func TestHostedFundsDispatchRecoveryRechecksEachRequest(t *testing.T) {
	fixture := newJournalInterruptionFixture(t, "dispatched")
	expired := fixture.request.ClaimExpiresAt.Add(time.Second)
	failFinancialRead(t, fixture.database, "managed_journal_request_records", 2)
	if err := fixture.database.recoverJournalDispatches(t.Context(), journalExecutionText, expired); err == nil || !strings.Contains(err.Error(), "read expired journal dispatch: ") {
		t.Fatalf("dispatch read failure=%v", err)
	}
	assertHostedFundsBalance(t, fixture.database, 5, 2)
	current, err := lockManagedExpiredDispatch(fixture.database.database, fixture.request.ID, journalExecutionText, fixture.request.ClaimExpiresAt.Add(-time.Second))
	if err != nil || current != nil {
		t.Fatalf("active request=%+v error=%v", current, err)
	}
	if err := fixture.database.recoverJournalDispatches(t.Context(), journalExecutionText, expired); err != nil {
		t.Fatal(err)
	}
	if request := waitEndedJournalRequest(t, fixture.database); request.State != journalRequestUncertain {
		t.Fatalf("recovered request=%s", request.State)
	}
}

// Usage can be rated after the hold returns. It adds platform exposure and no
// customer charge.
func TestHostedFundsLateUsageOfFailedWorkIsAbsorbed(t *testing.T) {
	database, _, management, prices := newHostedRatingFixture(t)
	seedHostedFunds(t, database, 5)
	upstream := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusInternalServerError)
		_, _ = io.WriteString(writer, `{"error":{"message":"oops"},"usage":`+failedWorkCompleteUsage+`}`)
	}))
	t.Cleanup(upstream.Close)
	server := newHostedIdentityHTTPServer(t, database, upstream.URL, t.TempDir(), fundsDependencies(prices))
	failedWorkRequest(t, t.Context(), server, "late-usage", nil)
	request := waitEndedJournalRequest(t, database)
	if err := database.database.Exec("CREATE TRIGGER reject_charge BEFORE INSERT ON managed_charge_records BEGIN SELECT RAISE(ABORT, 'controlled_charge_failure'); END").Error; err != nil {
		t.Fatal(err)
	}
	if err := database.reconcileHostedFunds(t.Context(), ratingTestAcceptanceTime()); err == nil || !strings.Contains(err.Error(), "controlled_charge_failure") {
		t.Fatalf("charge failure=%v", err)
	}
	assertHostedFundsBalance(t, database, 5, 5)
	if err := database.database.Exec("DROP TRIGGER reject_charge").Error; err != nil {
		t.Fatal(err)
	}
	assertFailedWorkSettled(t, database, management, request, map[string]any{"numerator": "7", "denominator": "2500"})
}
