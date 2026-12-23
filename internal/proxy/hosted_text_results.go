package proxy

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// hostedResponseProjection stages the response file for the journal state. It
// returns nil when that state permits no response change.
type hostedResponseProjection func(managedJournalRequestRecord) (*stagedStructuredRequest, error)

// publishResponse holds the response identity, then takes the database writer
// only for short steps. The writer fences the rename and the receipt against
// claim replacement and startup recovery. Disk synchronization runs between
// them, so a receipt always names a durable file. Recovery repairs a missing
// receipt.
func (service *hostedTextRequests) publishResponse(ctx context.Context, accepted managedJournalRequestRecord, project hostedResponseProjection) error {
	persistContext, cancel := context.WithTimeout(context.WithoutCancel(ctx), journalPersistenceTimeout)
	defer cancel()
	unlock := service.responses.lockRecord(sha256Hex(accepted.TenantID), accepted.KeyDigest)
	defer unlock()
	current, err := service.database.journalRequest(persistContext, accepted.BillingAccountID, accepted.ID)
	if err != nil {
		return fmt.Errorf("read result publication for request %s: %w", accepted.ID, err)
	}
	// A replaced worker must not read the response of the current owner.
	if current.OwnerToken != accepted.OwnerToken || !current.ClaimExpiresAt.After(service.now().UTC()) {
		return errJournalClaimLost
	}
	accepted.State = current.State
	staged, err := project(current)
	if err != nil {
		return fmt.Errorf("stage response for request %s: %w", accepted.ID, err)
	}
	if staged != nil {
		if err := service.fencePublication(persistContext, accepted, func(*gorm.DB) error { return staged.commit() }); err != nil {
			return errors.Join(err, staged.discard())
		}
		if err := staged.confirm(); err != nil {
			return fmt.Errorf("confirm response for request %s: %w", accepted.ID, err)
		}
	}
	if current.State != journalRequestCompleted {
		return nil
	}
	return service.fencePublication(persistContext, accepted, func(transaction *gorm.DB) error {
		return transaction.Model(&managedJournalRequestRecord{}).Where("id = ?", accepted.ID).UpdateColumn("result_published_at", service.now().UTC()).Error
	})
}

// fencePublication applies one publication step while the worker owns the claim
// and the journal keeps the state that the response describes.
func (service *hostedTextRequests) fencePublication(ctx context.Context, accepted managedJournalRequestRecord, apply func(*gorm.DB) error) error {
	return service.database.database.WithContext(ctx).Transaction(func(transaction *gorm.DB) error {
		result := lockManagedPublicationRequest(transaction, accepted, service.now().UTC())
		if result.Error != nil {
			return fmt.Errorf("lock result publication for request %s: %w", accepted.ID, result.Error)
		}
		if result.RowsAffected != 1 {
			return errJournalClaimLost
		}
		if err := apply(transaction); err != nil {
			return fmt.Errorf("publish response for request %s: %w", accepted.ID, err)
		}
		return nil
	})
}

// recoverExecutions closes text and dictation work that lost its worker.
func (service *hostedTextRequests) recoverExecutions(ctx context.Context) error {
	now := service.now().UTC()
	return errors.Join(
		service.database.recoverJournalDispatches(ctx, journalExecutionText, now),
		service.database.recoverJournalDispatches(ctx, journalExecutionDictation, now),
		service.recoverResults(ctx, now),
	)
}

func (service *hostedTextRequests) recoverResults(ctx context.Context, now time.Time) error {
	return reconcileRecords(ctx, func(cursor string) ([]managedJournalRequestRecord, error) {
		var candidates []managedJournalRequestRecord
		if err := service.database.database.WithContext(ctx).Select("id").
			Where("execution_kind IN ? AND state = ? AND result_published_at IS NULL AND claim_expires_at <= ? AND id > ?", []journalExecutionKind{journalExecutionText, journalExecutionDictation}, journalRequestCompleted, now, cursor).
			Order("id").Limit(reconciliationBatchSize).Find(&candidates).Error; err != nil {
			return nil, fmt.Errorf("read unpublished text results: %w", err)
		}
		return candidates, nil
	}, func(request managedJournalRequestRecord) string { return request.ID }, func(request managedJournalRequestRecord) error {
		return service.recoverResult(ctx, request.ID, now)
	})
}

func (service *hostedTextRequests) recoverResult(ctx context.Context, requestID string, now time.Time) error {
	var request managedJournalRequestRecord
	if err := service.database.database.WithContext(ctx).Where("id = ?", requestID).First(&request).Error; err != nil {
		return fmt.Errorf("read unpublished request %s: %w", requestID, err)
	}
	// Publication and recovery take the response identity before the writer.
	unlock := service.responses.lockRecord(sha256Hex(request.TenantID), request.KeyDigest)
	defer unlock()
	return service.database.database.WithContext(ctx).Transaction(func(transaction *gorm.DB) error {
		result := lockManagedUnpublishedRequest(transaction, requestID, now)
		if result.Error != nil {
			return fmt.Errorf("lock unpublished request %s: %w", requestID, result.Error)
		}
		if result.RowsAffected == 0 {
			return nil
		}
		path, err := service.responses.recordPath(sha256Hex(request.TenantID), request.KeyDigest, false)
		if err != nil {
			return err
		}
		record, err := service.responses.read(path)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("read unpublished result %s: %w", requestID, err)
		}
		if err == nil {
			if err := matchHostedResult(request, record); err != nil {
				return err
			}
			if record.State == structuredRequestStateSucceeded {
				if _, err := decodeHostedStoredCompletion(record.Result); err != nil {
					return fmt.Errorf("validate unpublished result %s: %w", requestID, err)
				}
				if err := transaction.Model(&managedJournalRequestRecord{}).Where("id = ?", requestID).UpdateColumn("result_published_at", now).Error; err != nil {
					return fmt.Errorf("recover result receipt %s: %w", requestID, err)
				}
				return nil
			}
		}
		if err := transaction.Model(&managedJournalRequestRecord{}).Where("id = ?", requestID).
			Updates(map[string]any{"state": journalRequestUncertain, "updated_at": now}).Error; err != nil {
			return fmt.Errorf("retain unpublished result %s: %w", requestID, err)
		}
		reconciliation := managedJournalCaseRecord{ID: journalCaseIDPrefix + sha256Hex(requestID + ":" + journalCaseResultUnknown)[:32], RequestID: requestID, Reason: journalCaseResultUnknown, CreatedAt: now}
		if err := transaction.Omit(clause.Associations).Clauses(clause.OnConflict{DoNothing: true}).Create(&reconciliation).Error; err != nil {
			return fmt.Errorf("create result reconciliation %s: %w", requestID, err)
		}
		return nil
	})
}

func matchHostedResult(request managedJournalRequestRecord, record structuredRequestRecord) error {
	if record.ProxyRequestID != request.ExecutionID || record.IntentSHA256 != request.IntentDigest || record.TenantSHA256 != sha256Hex(request.TenantID) || record.IdempotencySHA256 != request.KeyDigest || record.Provider != request.Provider || record.Model != request.Model {
		return errUsageJournalConflict
	}
	return nil
}
