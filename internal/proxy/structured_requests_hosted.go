package proxy

import (
	"errors"
	"fmt"
	"os"
	"time"
)

// The current journal worker enters this transition under the database lock.
// Replays use the journal and never reset or recreate dispatched execution.
// stageAdmitted prepares the first response file of an accepted request. The
// caller holds the response identity.
func (store *structuredRequestStore) stageAdmitted(admission managedJournalRequestRecord) (*stagedStructuredRequest, error) {
	tenantDigest := sha256Hex(admission.TenantID)
	path, err := store.recordPath(tenantDigest, admission.KeyDigest, true)
	if err != nil {
		return nil, err
	}
	if record, err := store.currentRecord(path); err == nil {
		if record.ProxyRequestID != admission.ExecutionID || record.IntentSHA256 != admission.IntentDigest || admission.State != journalRequestAccepted {
			return nil, errUsageJournalConflict
		}
		if record.State != structuredRequestStateDispatched && record.State != structuredRequestStateNotDispatched && record.State != structuredRequestStateUncertain {
			return nil, errUsageJournalConflict
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	return store.stage(path, structuredRequestRecord{Schema: structuredRequestRecordSchema, TenantSHA256: tenantDigest, IdempotencySHA256: admission.KeyDigest,
		IntentSHA256: admission.IntentDigest, Provider: admission.Provider, Model: admission.Model, ProxyRequestID: admission.ExecutionID,
		State: structuredRequestStateDispatched, StartedAt: admission.CreatedAt.Format(time.RFC3339Nano), UpdatedAt: admission.UpdatedAt.Format(time.RFC3339Nano)})
}

// stageTransition prepares a terminal response file. The caller holds the
// response identity.
func (store *structuredRequestStore) stageTransition(admission managedJournalRequestRecord, update structuredRecordUpdate) (*stagedStructuredRequest, error) {
	// The journal holds only valid digests.
	path, _ := store.recordPath(sha256Hex(admission.TenantID), admission.KeyDigest, false)
	record, _, err := store.updatedRecord(path, admission.IntentDigest, update)
	if err != nil {
		return nil, err
	}
	return store.stage(path, record)
}

func (store *structuredRequestStore) lookupHosted(admission managedJournalRequestRecord) (structuredRequestRecord, error) {
	unlock := store.lockRecord(sha256Hex(admission.TenantID), admission.KeyDigest)
	defer unlock()
	path, err := store.recordPath(sha256Hex(admission.TenantID), admission.KeyDigest, false)
	if err != nil {
		return structuredRequestRecord{}, err
	}
	record, err := store.read(path)
	if os.IsNotExist(err) {
		return structuredRequestRecord{}, errStructuredRequestNotFound
	}
	if err != nil {
		return structuredRequestRecord{}, err
	}
	if err := matchHostedResult(admission, record); err != nil {
		return structuredRequestRecord{}, err
	}
	// A published file without its database receipt is still recovery evidence.
	if admission.ResultPublishedAt != nil {
		change, err := store.dueChange(path, record, store.now().UTC())
		if err != nil {
			return structuredRequestRecord{}, err
		}
		if change == structuredRecordExpired {
			if err := removeExpiredRecord(path); !errors.Is(err, os.ErrNotExist) {
				return structuredRequestRecord{}, err
			}
			return structuredRequestRecord{}, errStructuredRequestNotFound
		}
	}
	return record, nil
}

// journalPermits reports whether a record of the financial journal permits a
// change. The journal owns interrupted prepaid work. A prepaid result can expire
// only after its publication, or after its failed request lost its claim.
func (store *structuredRequestStore) journalPermits(record structuredRequestRecord, change structuredRecordChange, now time.Time) (bool, error) {
	var request managedJournalRequestRecord
	found := store.journal.database.Where(map[string]any{
		"execution_kind": []journalExecutionKind{journalExecutionText, journalExecutionDictation}, "execution_id": record.ProxyRequestID,
	}).Limit(1).Find(&request)
	if found.Error != nil {
		return false, fmt.Errorf("read hosted result authority: %w", found.Error)
	}
	if found.RowsAffected == 0 {
		return true, nil
	}
	if err := matchHostedResult(request, record); err != nil {
		return false, err
	}
	return change == structuredRecordExpired &&
		(request.ResultPublishedAt != nil || (request.State == journalRequestFailed && !request.ClaimExpiresAt.After(now))), nil
}
