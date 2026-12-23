package proxy

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/tyemirov/utils/billing"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func identityOf(record string) string { return record }

func TestReconcileRecordsVisitsEachRecordOnceAcrossPages(t *testing.T) {
	var records []string
	for index := range 2*reconciliationBatchSize + 1 {
		records = append(records, fmt.Sprintf("record-%04d", index))
	}
	var visited []string
	failed := errors.New("controlled record failure")
	err := reconcileRecords(t.Context(), func(cursor string) ([]string, error) {
		start, found := slices.BinarySearch(records, cursor)
		if found {
			start++
		}
		return records[start:min(start+reconciliationBatchSize, len(records))], nil
	}, identityOf, func(record string) error {
		visited = append(visited, record)
		return failed
	})
	if !reflect.DeepEqual(records, visited) {
		t.Fatalf("visited %d of %d records", len(visited), len(records))
	}
	if !errors.Is(err, failed) || strings.Count(err.Error(), "controlled record failure") != reconciliationFailureLimit || !strings.Contains(err.Error(), "reconcile record-0000: controlled record failure") || !strings.HasSuffix(err.Error(), "191 more records failed") {
		t.Fatalf("bounded failures=%v", err)
	}
}

func TestReconcileRecordsStopsAfterReadFailureOrCancellation(t *testing.T) {
	failure := errors.New("controlled read failure")
	apply := func(string) error { t.Fatal("applied an unread record"); return nil }
	if err := reconcileRecords(t.Context(), func(string) ([]string, error) { return nil, failure }, identityOf, apply); !errors.Is(err, failure) {
		t.Fatalf("read failure=%v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	var visited []string
	err := reconcileRecords(ctx, func(string) ([]string, error) { return []string{"first", "second"}, nil }, identityOf, func(record string) error {
		visited = append(visited, record)
		cancel()
		return nil
	})
	if !errors.Is(err, context.Canceled) || !reflect.DeepEqual(visited, []string{"first"}) {
		t.Fatalf("cancelled pass visited=%v error=%v", visited, err)
	}
}

func TestReconciliationReporterLimitsRepeatedFailures(t *testing.T) {
	core, reports := observer.New(zap.ErrorLevel)
	reporter := reconciliationReporter{logger: zap.New(core).Sugar(), pass: reconciliationPassFunds}
	start := ratingTestAcceptanceTime()
	for _, report := range []struct {
		failure string
		after   time.Duration
		total   int
	}{
		{"first", 0, 1},
		{"first", time.Second, 1},
		{"second", reconciliationReportInterval - time.Second, 1},
		{"third", reconciliationReportInterval, 2},
		{"third", 2*reconciliationReportInterval - time.Second, 2},
		{"second", 2 * reconciliationReportInterval, 3},
	} {
		reporter.report(errors.New(report.failure), start.Add(report.after))
		if reports.Len() != report.total {
			t.Fatalf("report %+v count=%d", report, reports.Len())
		}
	}
	last := reports.All()[2]
	if last.Message != logEventReconciliationFailed || !reflect.DeepEqual(last.ContextMap(), map[string]any{"pass": reconciliationPassFunds, "error": "second"}) {
		t.Fatalf("report=%+v", last)
	}
}

func TestRepeatReconciliationContinuesAfterFailureUntilShutdown(t *testing.T) {
	core, reports := observer.New(zap.ErrorLevel)
	reporter := reconciliationReporter{logger: zap.New(core).Sugar(), pass: reconciliationPassFunds}
	ctx, cancel := context.WithCancel(t.Context())
	ticks := make(chan time.Time, 2)
	ticks <- time.Time{}
	ticks <- time.Time{}
	passes := 0
	repeatReconciliation(ctx, &reporter, ratingTestAcceptanceTime, ticks, func(ctx context.Context) error {
		passes++
		if passes == 3 {
			cancel()
			return ctx.Err()
		}
		return errors.New("controlled pass failure")
	})
	if passes != 3 || reports.Len() != 1 {
		t.Fatalf("passes=%d reports=%d", passes, reports.Len())
	}
}

// One invalid record must not hold the funds of other customers, and a later
// pass must settle it after the operator repairs the record.
func TestHostedFundsReconciliationIsolatesInvalidRecord(t *testing.T) {
	database, _, _, prices := newHostedRatingFixture(t)
	seedHostedFunds(t, database, 20)
	var calls atomic.Int64
	server := newHostedIdentityHTTPServer(t, database, fundsUpstream(t, &calls).URL, t.TempDir(), fundsDependencies(prices))
	for _, key := range []string{"isolated-one", "isolated-two", "isolated-three"} {
		hostedIdentityHTTP(t, server, key, "funded prompt", http.StatusOK)
	}
	var requests []managedJournalRequestRecord
	if err := database.database.Order("id").Find(&requests).Error; err != nil {
		t.Fatal(err)
	}
	blocked := requests[1].ID
	if err := database.database.Exec("CREATE TRIGGER reject_one_settlement BEFORE INSERT ON managed_funds_settlement_records WHEN NEW.request_id = '" + blocked + "' BEGIN SELECT RAISE(ABORT, 'controlled_record_failure'); END").Error; err != nil {
		t.Fatal(err)
	}
	states := func() []string {
		t.Helper()
		var result []string
		for _, request := range requests {
			var reservation managedFundsReservationRecord
			if err := database.database.First(&reservation, "request_id = ?", request.ID).Error; err != nil {
				t.Fatal(err)
			}
			result = append(result, reservation.State)
		}
		return result
	}
	for range 2 {
		err := database.reconcileHostedFunds(t.Context(), ratingTestAcceptanceTime())
		if err == nil || !strings.Contains(err.Error(), "controlled_record_failure") {
			t.Fatalf("invalid record error=%v", err)
		}
		if current := states(); !reflect.DeepEqual(current, []string{fundsReservationSettled, fundsReservationHeld, fundsReservationSettled}) {
			t.Fatalf("invalid record blocked other funds: %v", current)
		}
	}
	if err := database.database.Exec("DROP TRIGGER reject_one_settlement").Error; err != nil {
		t.Fatal(err)
	}
	if err := database.reconcileHostedFunds(t.Context(), ratingTestAcceptanceTime()); err != nil {
		t.Fatal(err)
	}
	if current := states(); current[1] != fundsReservationSettled || calls.Load() != 3 {
		t.Fatalf("repaired record state=%v calls=%d", current, calls.Load())
	}
}

// The production service starts and serves while one record stays invalid.
func TestHostedFundsServiceStartsWithInvalidRecord(t *testing.T) {
	fixture := newFundsStartupFixture(t, startupCompleteUsage)
	if err := fixture.database.database.Exec("CREATE TRIGGER reject_permanent_settlement BEFORE INSERT ON managed_funds_settlement_records BEGIN SELECT RAISE(ABORT, 'controlled_permanent_failure'); END").Error; err != nil {
		t.Fatal(err)
	}
	for range 2 {
		err := runFundsApplication(t, fixture.database, fixture.management, ratingTestAcceptanceTime)
		if err == nil || !strings.Contains(err.Error(), "controlled_permanent_failure") {
			t.Fatalf("permanent failure=%v", err)
		}
	}
	if err := fixture.database.database.Exec("DROP TRIGGER reject_permanent_settlement").Error; err != nil {
		t.Fatal(err)
	}
	if err := fixture.database.reconcileHostedFunds(t.Context(), ratingTestAcceptanceTime()); err != nil {
		t.Fatal(err)
	}
	assertHostedFundsBalance(t, fixture.database, 4, 4)
}

// A locked database delays reconciliation and does not stop it.
func TestHostedFundsReconciliationRetriesLockedDatabase(t *testing.T) {
	fixture := newFundsAdmissionFixture(t)
	hostedIdentityHTTP(t, fixture.generation, "locked-database", "funded prompt", http.StatusOK)
	reconciler := openJournalTransactionInstance(t, fixture.database)
	connection, err := reconciler.database.DB()
	if err != nil {
		t.Fatal(err)
	}
	connection.SetMaxOpenConns(1)
	if err := reconciler.database.Exec("PRAGMA busy_timeout = 1").Error; err != nil {
		t.Fatal(err)
	}
	if err := fixture.database.database.Transaction(func(writer *gorm.DB) error {
		if err := lockManagedBillingAccount(writer, "billing-journal").Error; err != nil {
			return err
		}
		if err := reconciler.reconcileHostedFunds(t.Context(), ratingTestAcceptanceTime()); err == nil || !strings.Contains(err.Error(), "database is locked") {
			return fmt.Errorf("locked database error=%w", err)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	assertHostedFundsBalance(t, fixture.database, 5, 2)
	if err := reconciler.reconcileHostedFunds(t.Context(), ratingTestAcceptanceTime()); err != nil {
		t.Fatal(err)
	}
	assertHostedFundsBalance(t, fixture.database, 5, 5)
}

// blockedReconciliation keeps the first financial pass open.
type blockedReconciliation struct {
	managedTenantDatabase
	started chan struct{}
}

func (database blockedReconciliation) reconcileHostedFunds(ctx context.Context, _ time.Time) error {
	close(database.started)
	<-ctx.Done()
	return ctx.Err()
}

func TestHostedFundsFirstPassDoesNotDelayHTTP(t *testing.T) {
	database, _, management, _ := newHostedRatingFixture(t)
	seedHostedFunds(t, database, 5)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	blocked := blockedReconciliation{database, make(chan struct{})}
	application := &proxyApplication{logger: zap.NewNop().Sugar(), closeStore: func() error { return nil }, router: management.Config.Handler.(*gin.Engine), database: blocked, now: time.Now}
	stopped := make(chan error, 1)
	go func() { stopped <- application.serve(ctx, listener) }()
	select {
	case <-blocked.started:
	case <-time.After(5 * time.Second):
		t.Fatal("financial reconciliation did not start")
	}
	response, err := (&http.Client{Timeout: 5 * time.Second}).Get("http://" + listener.Addr().String() + managementAPIPath + fundsBalanceTestPath)
	if err != nil {
		t.Fatalf("first financial pass blocked HTTP: %v", err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("status during the first pass=%d", response.StatusCode)
	}
	cancel()
	if err := <-stopped; err != nil {
		t.Fatal(err)
	}
}

// One unreadable value belongs to one record.
func TestHostedFundsReconciliationIsolatesUnreadableRecord(t *testing.T) {
	database, _, _, prices := newHostedRatingFixture(t)
	seedHostedFunds(t, database, 20)
	var calls atomic.Int64
	server := newHostedIdentityHTTPServer(t, database, fundsUpstream(t, &calls).URL, t.TempDir(), fundsDependencies(prices))
	for _, key := range []string{"readable-one", "unreadable", "readable-two"} {
		hostedIdentityHTTP(t, server, key, "funded prompt", http.StatusOK)
	}
	var observations []managedJournalObservationRecord
	if err := database.database.Order("id").Find(&observations).Error; err != nil {
		t.Fatal(err)
	}
	if err := database.database.Model(&managedJournalObservationRecord{}).Where("id = ?", observations[0].ID).UpdateColumn("created_at", "unreadable").Error; err != nil {
		t.Fatal(err)
	}
	if err := database.reconcileHostedFunds(t.Context(), ratingTestAcceptanceTime()); err == nil || !strings.Contains(err.Error(), "reconcile "+observations[0].ID) {
		t.Fatalf("unreadable record=%v", err)
	}
	var settled int64
	if err := database.database.Model(&managedFundsReservationRecord{}).Where("state = ?", fundsReservationSettled).Count(&settled).Error; err != nil || settled != 2 {
		t.Fatalf("settled=%d error=%v", settled, err)
	}
}

// A busy database rejects admission as unavailable before dispatch.
func TestHostedFundsAdmissionLockFailureReportsUnavailable(t *testing.T) {
	fixture := newFundsAdmissionFixture(t)
	if err := fixture.database.database.Exec("CREATE TRIGGER reject_admission_lock BEFORE UPDATE OF tenant_id ON managed_tenant_records BEGIN SELECT RAISE(ABORT, 'controlled_lock_failure'); END").Error; err != nil {
		t.Fatal(err)
	}
	body := hostedIdentityHTTP(t, fixture.generation, "locked-admission", "funded prompt", http.StatusServiceUnavailable)
	if !strings.Contains(body, errFinancialAdmissionUnavailable.Error()) || fixture.calls.Load() != 0 {
		t.Fatalf("locked admission=%s calls=%d", body, fixture.calls.Load())
	}
	assertHostedFundsBalance(t, fixture.database, 5, 5)
}

type recordedStatements struct {
	logger.Interface
	failures []error
}

func (statements *recordedStatements) Trace(_ context.Context, _ time.Time, _ func() (string, int64), err error) {
	statements.failures = append(statements.failures, err)
}

func TestReconciliationStatementLoggerOmitsBackgroundFailures(t *testing.T) {
	recorded := &recordedStatements{Interface: logger.Discard}
	statements := reconciliationStatementLogger{recorded}
	background := context.WithValue(t.Context(), reconciliationContextKey{}, reconciliationPassFunds)
	failure := errors.New("controlled statement failure")
	statements.Trace(background, time.Time{}, nil, failure)
	statements.Trace(background, time.Time{}, nil, nil)
	statements.Trace(t.Context(), time.Time{}, nil, failure)
	if !reflect.DeepEqual(recorded.failures, []error{nil, failure}) {
		t.Fatalf("statements=%v", recorded.failures)
	}
}

// priceInterceptor observes a price read before it continues.
type priceInterceptor func(context.Context) error

func (intercept priceInterceptor) RoundTrip(request *http.Request) (*http.Response, error) {
	if strings.HasPrefix(request.URL.Path, "/prices/") {
		if err := intercept(request.Context()); err != nil {
			return nil, err
		}
	}
	return http.DefaultTransport.RoundTrip(request)
}

func interceptedPaddleClient(t *testing.T, processor *checkoutProtocolFixture, intercept priceInterceptor) billing.PaddleCommerceClient {
	t.Helper()
	client, err := billing.NewPaddleCommerceClient("sandbox", "checkout-fixture-key", processor.server.URL, &http.Client{Transport: intercept})
	if err != nil {
		t.Fatal(err)
	}
	return client
}

// A checkout that waits for the processor must not delay the credit of another order.
func TestHostedPaymentsSlowCheckoutDoesNotDelayCredit(t *testing.T) {
	fixture := newPaymentCreditRecoveryFixture(t)
	paymentOrderHTTP(t, fixture.server, fixture.cookie, http.MethodPost, paymentOrdersTestPath, "slow-checkout", `{"offer_code":"five"}`, http.StatusCreated)
	application := fixture.application(t, fixture.database)
	waiting := make(chan struct{})
	application.payments.checkout.client = interceptedPaddleClient(t, fixture.processor, func(ctx context.Context) error {
		close(waiting)
		<-ctx.Done()
		return ctx.Err()
	})
	application.payments.processor.client = heldTransactionClient{application.payments.processor.client, waiting}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	stopped := make(chan error, 1)
	go func() { stopped <- application.serve(ctx, listener) }()
	waitPaymentRuntime(t, func() bool {
		return retainedPaymentInbox(t, fixture.database)[0].State == paymentInboxApplied
	})
	assertHostedFundsBalance(t, fixture.database, 500, 500)
	cancel()
	if err := <-stopped; err != nil {
		t.Fatal(err)
	}
}

// heldTransactionClient verifies the payment only while the checkout waits.
type heldTransactionClient struct {
	paddleTransactionReader
	waiting <-chan struct{}
}

func (client heldTransactionClient) GetTransaction(ctx context.Context, id string) (billing.PaddleTransactionCompletedWebhookData, error) {
	select {
	case <-client.waiting:
		return client.paddleTransactionReader.GetTransaction(ctx, id)
	case <-ctx.Done():
		return billing.PaddleTransactionCompletedWebhookData{}, ctx.Err()
	}
}

// A slow delivery must not consume the lease of the next checkout.
func TestHostedPaymentsCheckoutLeaseStartsAtItsClaim(t *testing.T) {
	database, _, _ := newJournalTransactionFixture(t)
	service, server, cookie := paymentOrdersFixture(t, database)
	for _, key := range []string{"slow-order", "next-order"} {
		paymentOrderHTTP(t, server, cookie("owner"), http.MethodPost, paymentOrdersTestPath, key, `{"offer_code":"five"}`, http.StatusCreated)
	}
	now := time.Now().UTC()
	processor := newCheckoutProtocolFixture(t)
	worker := checkoutWorkerFixture(t, database, service.funding, processor, now)
	worker.now = func() time.Time { return now }
	deliveries := 0
	worker.client = interceptedPaddleClient(t, processor, func(context.Context) error {
		deliveries++
		var claimed managedPaymentDeliveryRecord
		if err := database.database.First(&claimed, "state = ?", paymentDeliveryDispatching).Error; err != nil {
			t.Error(err)
		}
		if !claimed.LeaseExpiresAt.Equal(now.Add(paymentCheckoutLease)) {
			t.Errorf("delivery %d lease=%s now=%s", deliveries, claimed.LeaseExpiresAt, now)
		}
		now = now.Add(2 * paymentCheckoutLease)
		return nil
	})
	if err := worker.reconcile(t.Context()); err != nil {
		t.Fatal(err)
	}
	if deliveries != 2 {
		t.Fatalf("deliveries=%d", deliveries)
	}
}

// Payment work that needs an operator stays visible without a technical failure.
func TestHostedSignalsReportUnresolvedPaymentWork(t *testing.T) {
	fixture := newPaymentCreditRecoveryFixture(t)
	if report := readHostedSignalsFixture(t, fixture.database); report.UnresolvedPaymentEvents.Count != 0 || report.UnresolvedCheckouts.Count != 0 {
		t.Fatalf("ordinary payment work reported: %+v", report)
	}
	fixture.processor.mutex.Lock()
	fixture.processor.transactions[0]["items"].([]any)[0].(map[string]any)["quantity"] = 2
	fixture.processor.mutex.Unlock()
	if err := paymentProcessorFixture(t, fixture.worker, fixture.database).reconcile(t.Context()); err != nil {
		t.Fatal(err)
	}
	fixture.processor.priceStatus.Store(http.StatusForbidden)
	paymentOrderHTTP(t, fixture.server, fixture.cookie, http.MethodPost, paymentOrdersTestPath, "refused-checkout", `{"offer_code":"five"}`, http.StatusCreated)
	fixture.worker.now = time.Now
	if err := fixture.worker.reconcile(t.Context()); err != nil {
		t.Fatal(err)
	}
	report := readHostedSignalsFixture(t, fixture.database)
	if report.UnresolvedPaymentEvents.Count != 1 || report.UnresolvedPaymentEvents.OldestAt == nil || report.UnresolvedCheckouts.Count != 1 || report.UnresolvedCheckouts.OldestAt == nil {
		t.Fatalf("payment work hidden: %+v", report)
	}
}

// One failed payment event must not delay the credit of another payment.
func TestHostedPaymentsReconciliationIsolatesFailedEvent(t *testing.T) {
	database, _, _ := newJournalTransactionFixture(t)
	service, server, cookie := paymentOrdersFixture(t, database)
	processor := newCheckoutProtocolFixture(t)
	for _, key := range []string{"failed-event", "valid-event"} {
		paymentOrderHTTP(t, server, cookie("owner"), http.MethodPost, paymentOrdersTestPath, key, `{"offer_code":"five"}`, http.StatusCreated)
	}
	checkout := checkoutWorkerFixture(t, database, service.funding, processor, time.Now())
	if err := checkout.reconcile(t.Context()); err != nil {
		t.Fatal(err)
	}
	for index := range 2 {
		sendPaymentEventFixture(t, database, completedPaymentFixtureAt(t, processor, index), paymentTransactionCompleted, index+1)
	}
	var failed managedPaymentInboxRecord
	if err := database.database.First(&failed, "event_id = ?", "evt_00000000000000000000000001").Error; err != nil {
		t.Fatal(err)
	}
	if err := database.database.Exec("CREATE TRIGGER reject_one_event BEFORE UPDATE OF state ON managed_payment_inbox_records WHEN NEW.id = '" + failed.ID + "' BEGIN SELECT RAISE(ABORT, 'controlled_event_failure'); END").Error; err != nil {
		t.Fatal(err)
	}
	failing := paymentProcessorFixture(t, checkout, database)
	failedAt := failing.now().UTC()
	failing.now = func() time.Time { return failedAt }
	if err := failing.reconcile(t.Context()); err == nil || !strings.Contains(err.Error(), "reconcile "+failed.EventID+": process payment event: ") || !strings.Contains(err.Error(), "controlled_event_failure") {
		t.Fatalf("failed event=%v", err)
	}
	assertHostedFundsBalance(t, database, 500, 500)
	var retained managedPaymentInboxRecord
	if err := database.database.First(&retained, "id = ?", failed.ID).Error; err != nil || retained.State != paymentInboxPending || !retained.RetryAt.Equal(failedAt.Add(paymentCheckoutRetry)) {
		t.Fatalf("failed event was not delayed: %+v error=%v", retained, err)
	}
	if err := database.database.Exec("DROP TRIGGER reject_one_event").Error; err != nil {
		t.Fatal(err)
	}
	if err := resumedPaymentProcessorFixture(t, checkout, database).reconcile(t.Context()); err != nil {
		t.Fatal(err)
	}
	assertHostedFundsBalance(t, database, 1000, 1000)
}

// The original failure stays visible when the delay cannot be stored.
func TestHostedPaymentsReconciliationReportsDelayFailure(t *testing.T) {
	fixture := newPaymentCreditRecoveryFixture(t)
	if err := fixture.database.database.Exec("CREATE TRIGGER reject_event_update BEFORE UPDATE ON managed_payment_inbox_records BEGIN SELECT RAISE(ABORT, 'controlled_event_failure'); END").Error; err != nil {
		t.Fatal(err)
	}
	err := paymentProcessorFixture(t, fixture.worker, fixture.database).reconcile(t.Context())
	if err == nil || !strings.Contains(err.Error(), "process payment event: ") || !strings.Contains(err.Error(), "delay payment event: ") {
		t.Fatalf("delay failure=%v", err)
	}
	fixture.assertRolledBack(t)
}
