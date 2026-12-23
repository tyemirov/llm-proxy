package proxy

import (
	"context"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"
)

const fundsUndispatchedExpired = "undispatched_request_expired"

// Each effect has one database transaction. A later run resumes retained
// deliveries and reservations without a process-local recovery checkpoint.
// Quotes, usage deliveries, and reservations fail independently.
func (database *gormManagedTenantDatabase) reconcileHostedFunds(ctx context.Context, now time.Time) error {
	quotes := database.expireFinancialQuotes(ctx, now)
	deliveries := reconcileRecords(ctx, func(cursor string) ([]managedJournalObservationRecord, error) {
		var observations []managedJournalObservationRecord
		fundedAttempts := database.database.Model(&managedJournalAttemptRecord{}).Select("id").
			Where("request_id IN (?)", database.database.Model(&managedFundsReservationRecord{}).Select("request_id"))
		pending := database.database.Model(&managedJournalDeliveryRecord{}).Select("observation_id").Where("delivered_at IS NULL")
		if err := database.database.WithContext(ctx).Select("id").Where("attempt_id IN (?) AND id IN (?) AND id > ?", fundedAttempts, pending, cursor).
			Order("id").Limit(reconciliationBatchSize).Find(&observations).Error; err != nil {
			return nil, fmt.Errorf("read funded usage deliveries: %w", err)
		}
		return observations, nil
	}, func(observation managedJournalObservationRecord) string { return observation.ID }, func(observation managedJournalObservationRecord) error {
		return database.deliverJournalObservation(ctx, observation.ID, now, deliverHostedFunds)
	})
	reservations := reconcileRecords(ctx, func(cursor string) ([]managedFundsReservationRecord, error) {
		var held []managedFundsReservationRecord
		if err := database.database.WithContext(ctx).Select("request_id").Where("state = ? AND request_id > ?", fundsReservationHeld, cursor).
			Order("request_id").Limit(reconciliationBatchSize).Find(&held).Error; err != nil {
			return nil, fmt.Errorf("read held funds for recovery: %w", err)
		}
		return held, nil
	}, func(reservation managedFundsReservationRecord) string { return reservation.RequestID }, func(reservation managedFundsReservationRecord) error {
		return database.reconcileHostedReservation(ctx, reservation.RequestID, now)
	})
	return errors.Join(quotes, deliveries, reservations)
}

func (database *gormManagedTenantDatabase) reconcileHostedReservation(ctx context.Context, requestID string, now time.Time) error {
	return database.database.WithContext(ctx).Transaction(func(transaction *gorm.DB) error {
		// Fence dispatch and claim renewal before examining retained evidence.
		lock := lockManagedReservationRequest(transaction, requestID)
		if lock.Error != nil {
			return fmt.Errorf("lock funds recovery request %s: %w", requestID, lock.Error)
		}
		var request managedJournalRequestRecord
		if err := transaction.Where("id = ?", requestID).First(&request).Error; err != nil {
			return fmt.Errorf("read funds recovery request %s: %w", requestID, err)
		}
		var reservation managedFundsReservationRecord
		if err := transaction.Where("request_id = ? AND billing_account_id = ?", request.ID, request.BillingAccountID).First(&reservation).Error; err != nil {
			return fmt.Errorf("read recovery reservation %s: %w", requestID, err)
		}
		if request.State == journalRequestQuoteReserved {
			return nil
		}
		if reservation.State != fundsReservationHeld {
			return nil
		}
		if (request.State == journalRequestAccepted || request.State == journalRequestExecuting) && request.ClaimExpiresAt.After(now) {
			return nil
		}
		dispatched, err := countDispatchedAttempts(transaction, request.ID)
		if err != nil {
			return err
		}
		if dispatched == 0 {
			// Close expired admission before releasing its hold. A stale worker
			// cannot reacquire this request or dispatch with released funds.
			if request.State == journalRequestAccepted || request.State == journalRequestExecuting {
				if err := transaction.Model(&managedJournalRequestRecord{}).Where("id = ?", request.ID).
					Updates(map[string]any{"state": journalRequestFailed, "failure_code": fundsUndispatchedExpired, "updated_at": now}).Error; err != nil {
					return fmt.Errorf("close undispatched request %s: %w", requestID, err)
				}
			}
			if err := postHostedFundsSettlement(transaction, reservation, 0, now); err != nil {
				return err
			}
			return updateHostedFundsReservation(transaction, reservation, fundsReservationReleased, now)
		}
		switch request.State {
		case journalRequestAccepted, journalRequestExecuting:
			if request.ExecutionKind == journalExecutionMedia {
				// The media worker owns dispatched recovery and records its outcome
				// with the journal. Keep its hold and claimable state until then.
				return nil
			}
			if err := retainInterruptedJournalExecution(transaction, &request, now); err != nil {
				return err
			}
		case journalRequestUncertain:
			if request.ExecutionKind == journalExecutionMedia {
				reason := journalCaseExecutionUnknown
				if request.UsageState == journalUsageUnknown {
					reason = journalCaseDispatchUnknown
				}
				return retainHostedFundsForReconciliation(transaction, reservation, reason, now)
			}
		case journalRequestCompleted, journalRequestFailed:
		default:
			return fmt.Errorf("invalid request state for funds recovery %s", requestID)
		}
		return settleHostedFunds(transaction, request.ID, now)
	})
}
