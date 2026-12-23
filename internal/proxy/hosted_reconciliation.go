package proxy

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.uber.org/zap"
	"gorm.io/gorm/logger"
)

const (
	reconciliationBatchSize      = 100
	reconciliationFailureLimit   = 10
	reconciliationReportInterval = time.Minute
	logEventReconciliationFailed = "financial reconciliation failed"
)

// reconciliationFailures keeps the failures of one pass within a bounded size.
type reconciliationFailures struct {
	retained []error
	omitted  int
}

func (failures *reconciliationFailures) add(err error) {
	if err == nil {
		return
	}
	if len(failures.retained) < reconciliationFailureLimit {
		failures.retained = append(failures.retained, err)
		return
	}
	failures.omitted++
}

func (failures *reconciliationFailures) join() error {
	if failures.omitted == 0 {
		return errors.Join(failures.retained...)
	}
	return errors.Join(append(failures.retained, fmt.Errorf("%d more records failed", failures.omitted))...)
}

// reconcileBatch applies one effect to each record. A failed record keeps its
// state for a later pass and does not stop the other records.
func reconcileBatch[T any](ctx context.Context, failures *reconciliationFailures, records []T, identify func(T) string, apply func(T) error) {
	for _, record := range records {
		if ctx.Err() != nil {
			return
		}
		if err := apply(record); err != nil {
			failures.add(fmt.Errorf("reconcile %s: %w", identify(record), err))
		}
	}
}

// reconcileRecords visits each eligible record once in identity order.
func reconcileRecords[T any](ctx context.Context, read func(cursor string) ([]T, error), identify func(T) string, apply func(T) error) error {
	var failures reconciliationFailures
	cursor := ""
	for {
		records, err := read(cursor)
		failures.add(err)
		reconcileBatch(ctx, &failures, records, identify, apply)
		if len(records) < reconciliationBatchSize || ctx.Err() != nil {
			failures.add(ctx.Err())
			return failures.join()
		}
		cursor = identify(records[len(records)-1])
	}
}

// reconciliationReporter logs at most one failed pass per interval. A failed
// record stays in later passes, so a later entry includes it.
type reconciliationReporter struct {
	logger     *zap.SugaredLogger
	pass       string
	reportedAt time.Time
}

func (reporter *reconciliationReporter) report(err error, now time.Time) {
	if now.Sub(reporter.reportedAt) < reconciliationReportInterval {
		return
	}
	reporter.reportedAt = now
	reporter.logger.Errorw(logEventReconciliationFailed, "pass", reporter.pass, "error", err)
}

type reconciliationContextKey struct{}

// reconciliationStatementLogger omits the failed statements of a repeated pass.
// The reporter owns these failures and limits their number.
type reconciliationStatementLogger struct{ logger.Interface }

func (statements reconciliationStatementLogger) Trace(ctx context.Context, begin time.Time, statement func() (string, int64), err error) {
	if err != nil && ctx.Value(reconciliationContextKey{}) != nil {
		return
	}
	statements.Interface.Trace(ctx, begin, statement, err)
}

// repeatReconciliation runs one pass immediately and one pass per tick until
// shutdown. Retained records own the retry, so a failure stops no other work.
func repeatReconciliation(ctx context.Context, reporter *reconciliationReporter, now func() time.Time, ticks <-chan time.Time, pass func(context.Context) error) {
	background := context.WithValue(ctx, reconciliationContextKey{}, reporter.pass)
	for {
		err := pass(background)
		if err != nil && ctx.Err() == nil {
			reporter.report(err, now())
		}
		select {
		case <-ctx.Done():
			return
		case <-ticks:
		}
	}
}
