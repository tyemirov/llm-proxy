package proxy

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/tyemirov/llm-proxy/pkg/llmproxycontract"
	"gorm.io/gorm"
)

const (
	structuredRequestRecordSchema       = "llm-proxy.structured-request.v1"
	structuredRequestStateNotDispatched = "not_dispatched"
	structuredRequestStateDispatched    = "dispatched"
	structuredRequestStateSucceeded     = "succeeded"
	structuredRequestStateFailed        = "failed"
	structuredRequestStateUncertain     = "uncertain"
	structuredRequestDirectoryName      = "structured-requests"
)

var errStructuredRequestDirectorySync = errors.New("synchronize structured request directory")

var (
	errStructuredRequestConflict = errors.New("structured request idempotency conflict")
	errStructuredRequestNotFound = errors.New("structured request not found")
	idempotencyKeyPattern        = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$`)
	digestPattern                = regexp.MustCompile(`^[0-9a-f]{64}$`)
	structuredRequestTempPattern = regexp.MustCompile(`^\.structured-request-[0-9]+\.tmp$`)
	structuredRequestLstat       = os.Lstat
	structuredRequestChmod       = os.Chmod
	structuredRequestMkdirAll    = os.MkdirAll
	structuredRequestWalkDir     = filepath.WalkDir
	structuredRequestRemove      = os.Remove
	structuredRequestReadFile    = os.ReadFile
	structuredRequestMarshal     = json.MarshalIndent
	structuredRequestCreateTemp  = os.CreateTemp
	structuredRequestFileChmod   = func(file *os.File, mode fs.FileMode) error { return file.Chmod(mode) }
	structuredRequestFileWrite   = func(file *os.File, data []byte) (int, error) { return file.Write(data) }
	structuredRequestFileSync    = func(file *os.File) error { return file.Sync() }
	structuredRequestFileClose   = func(file *os.File) error { return file.Close() }
	structuredRequestRename      = os.Rename
	structuredRequestOpen        = os.Open
)

type structuredRequestRecord struct {
	Schema             string          `json:"schema"`
	TenantSHA256       string          `json:"tenant_sha256"`
	IdempotencySHA256  string          `json:"idempotency_sha256"`
	IntentSHA256       string          `json:"intent_sha256"`
	Provider           string          `json:"provider"`
	Model              string          `json:"model"`
	ProxyRequestID     string          `json:"proxy_request_id"`
	Asynchronous       bool            `json:"asynchronous,omitempty"`
	State              string          `json:"state"`
	StartedAt          string          `json:"started_at"`
	UpdatedAt          string          `json:"updated_at"`
	CompletedAt        string          `json:"completed_at,omitempty"`
	StatusCode         int             `json:"status_code,omitempty"`
	FailureCode        string          `json:"failure_code,omitempty"`
	SubmissionRejected bool            `json:"submission_rejected,omitempty"`
	RetryAt            time.Time       `json:"retry_at,omitzero"`
	Result             json.RawMessage `json:"result,omitempty"`
}

type structuredRequestStore struct {
	hosted     *hostedTextRequests
	workers    *structuredRequestWorkers
	journal    *gormManagedTenantDatabase
	mu         sync.RWMutex
	identities structuredIdentityLocks
	root       string
	retention  time.Duration
	now        func() time.Time
	publish    func(string, structuredRequestRecord) error
	stage      func(string, structuredRequestRecord) (*stagedStructuredRequest, error)
	read       func(string) (structuredRequestRecord, error)
	// A terminal rename can be visible before its directory sync is confirmed.
	pendingTerminalSync sync.Map
}

func newStructuredRequestStore(assetStorePath string, retentionSeconds int, journal *gormManagedTenantDatabase) (*structuredRequestStore, error) {
	root := filepath.Join(assetStorePath, structuredRequestDirectoryName)
	store := &structuredRequestStore{
		journal: journal,
		root:    root, retention: time.Duration(retentionSeconds) * time.Second,
		now:     func() time.Time { return time.Now().UTC() },
		publish: publishStructuredRequestRecord,
		stage:   stageStructuredRequestRecord,
		read:    readStructuredRequestRecord,
	}
	if _, statError := structuredRequestLstat(root); os.IsNotExist(statError) {
		return store, nil
	} else if statError != nil {
		return nil, fmt.Errorf("inspect structured request store: %w", statError)
	}
	if directoryError := ensurePrivateDirectory(root); directoryError != nil {
		return nil, fmt.Errorf("initialize structured request store: %w", directoryError)
	}
	if recoveryError := store.recoverInterrupted(); recoveryError != nil {
		return nil, recoveryError
	}
	return store, nil
}

func ensurePrivateDirectory(path string) error {
	if info, statError := structuredRequestLstat(path); statError == nil {
		if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
			return fmt.Errorf("path is not a direct directory: %s", path)
		}
		return structuredRequestChmod(path, 0o700)
	} else if !os.IsNotExist(statError) {
		return statError
	}
	if makeError := structuredRequestMkdirAll(path, 0o700); makeError != nil {
		return makeError
	}
	return structuredRequestChmod(path, 0o700)
}

func (store *structuredRequestStore) recoverInterrupted() error {
	if store.journal == nil {
		return store.recoverInterruptedRecords(nil)
	}
	return store.journal.database.Transaction(func(transaction *gorm.DB) error {
		// Response publication takes this writer lock before it replaces a file.
		// Startup must not overwrite its result.
		if err := lockManagedResponseRecovery(transaction).Error; err != nil {
			return fmt.Errorf("lock hosted response recovery: %w", err)
		}
		return store.recoverInterruptedRecords(transaction)
	})
}

func (store *structuredRequestStore) recoverInterruptedRecords(transaction *gorm.DB) error {
	store.mu.Lock()
	defer store.mu.Unlock()
	now := store.now().UTC()
	syncedAsyncDirectories := make(map[string]struct{})
	return structuredRequestWalkDir(store.root, func(path string, entry fs.DirEntry, walkError error) error {
		if walkError != nil {
			return walkError
		}
		if path == store.root {
			return nil
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("structured request store contains symlink: %s", path)
		}
		if entry.IsDir() {
			return nil
		}
		if structuredRequestTemporaryFile(store.root, path, entry) {
			return removeInterruptedStage(path, entry)
		}
		if filepath.Ext(path) != ".json" {
			return fmt.Errorf("structured request store contains unexpected file: %s", path)
		}
		record, readError := store.read(path)
		if readError != nil {
			return readError
		}
		if record.Asynchronous {
			directory := filepath.Dir(path)
			if _, synced := syncedAsyncDirectories[directory]; !synced {
				if err := syncStructuredRequestDirectory(directory); err != nil {
					return fmt.Errorf("recover asynchronous structured requests: %w", err)
				}
				syncedAsyncDirectories[directory] = struct{}{}
			}
		}
		if transaction != nil {
			var request managedJournalRequestRecord
			err := transaction.Where(map[string]any{
				"execution_kind": journalExecutionText, "execution_id": record.ProxyRequestID,
			}).First(&request).Error
			if err == nil {
				if err := matchHostedResult(request, record); err != nil {
					return err
				}
				if request.ResultPublishedAt != nil || (request.State == journalRequestFailed && !request.ClaimExpiresAt.After(now)) {
					_, err := store.expireTerminal(path, &record)
					return err
				}
				return nil
			}
			if !errors.Is(err, gorm.ErrRecordNotFound) {
				return fmt.Errorf("read hosted result authority: %w", err)
			}
		}
		updatedAt, timeError := time.Parse(time.RFC3339Nano, record.UpdatedAt)
		if timeError != nil {
			return fmt.Errorf("decode structured request updated_at: %w", timeError)
		}
		if record.State == structuredRequestStateUncertain {
			return nil
		}
		if record.State == structuredRequestStateDispatched {
			record.State = structuredRequestStateUncertain
			record.UpdatedAt = now.Format(time.RFC3339Nano)
			record.CompletedAt = record.UpdatedAt
			record.StatusCode = http.StatusConflict
			record.FailureCode = "structured_request_interrupted"
			return store.publish(path, record)
		}
		if record.Asynchronous {
			_, err := store.expireTerminal(path, &record)
			return err
		}
		if store.retention > 0 && now.Sub(updatedAt) >= store.retention && !record.RetryAt.After(now) {
			return structuredRequestRemove(path)
		}
		return nil
	})
}

// removeInterruptedStage keeps a file that another process can still publish.
// A publication ends within the journal persistence limit.
func removeInterruptedStage(path string, entry fs.DirEntry) error {
	information, err := entry.Info()
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("inspect staged structured request: %w", err)
	}
	if time.Since(information.ModTime()) < journalPersistenceTimeout {
		return nil
	}
	return structuredRequestRemove(path)
}

func structuredRequestTemporaryFile(root string, path string, entry fs.DirEntry) bool {
	tenantDirectory := filepath.Dir(path)
	return entry.Type().IsRegular() &&
		structuredRequestTempPattern.MatchString(entry.Name()) &&
		filepath.Dir(tenantDirectory) == root &&
		digestPattern.MatchString(filepath.Base(tenantDirectory))
}

func validIdempotencyKey(rawKey string) bool {
	return idempotencyKeyPattern.MatchString(rawKey)
}

func structuredRequestIntent(provider string, model string, canonicalBody []byte) string {
	hash := sha256.New()
	_, _ = io.WriteString(hash, provider)
	_, _ = io.WriteString(hash, "\n")
	_, _ = io.WriteString(hash, model)
	_, _ = io.WriteString(hash, "\n")
	_, _ = hash.Write(canonicalBody)
	return hex.EncodeToString(hash.Sum(nil))
}

func canonicalJSON(raw []byte) ([]byte, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var value any
	if decodeError := decoder.Decode(&value); decodeError != nil {
		return nil, decodeError
	}
	if decodeError := decoder.Decode(&struct{}{}); decodeError != io.EOF {
		return nil, errors.New("JSON body must contain one value")
	}
	return json.Marshal(value)
}

func (store *structuredRequestStore) begin(requestTenant tenant, idempotencyKey string, intentSHA256 string, provider string, model string, proxyRequestID string) (structuredRequestRecord, bool, error) {
	return store.beginWithMode(requestTenant, idempotencyKey, intentSHA256, provider, model, proxyRequestID, false)
}

func (store *structuredRequestStore) beginWithMode(requestTenant tenant, idempotencyKey string, intentSHA256 string, provider string, model string, proxyRequestID string, asynchronous bool) (structuredRequestRecord, bool, error) {
	tenantDigest := sha256Hex(requestTenant.identifier.string())
	unlock := store.lockRecord(tenantDigest, sha256Hex(idempotencyKey))
	defer unlock()
	keyDigest := sha256Hex(idempotencyKey)
	path, pathError := store.recordPath(tenantDigest, keyDigest, true)
	if pathError != nil {
		return structuredRequestRecord{}, false, pathError
	}
	record, readError := store.readPublishedRecord(path)
	if readError == nil {
		expired, expirationError := store.expireTerminal(path, &record)
		if expirationError != nil {
			return structuredRequestRecord{}, false, expirationError
		}
		if expired {
			readError = os.ErrNotExist
		} else {
			if record.IntentSHA256 != intentSHA256 || record.Asynchronous != asynchronous {
				return structuredRequestRecord{}, false, errStructuredRequestConflict
			}
			if record.State == structuredRequestStateFailed && !record.Asynchronous {
				current := store.now().UTC()
				if record.RetryAt.After(current) {
					return record, false, nil
				}
				now := current.Format(time.RFC3339Nano)
				record.ProxyRequestID = proxyRequestID
				record.State = structuredRequestStateNotDispatched
				record.StartedAt = now
				record.UpdatedAt = now
				record.CompletedAt = ""
				record.StatusCode = 0
				record.FailureCode = ""
				record.SubmissionRejected = false
				record.RetryAt = time.Time{}
				record.Result = nil
				if publishError := store.publish(path, record); publishError != nil {
					return structuredRequestRecord{}, false, publishError
				}
				return record, true, nil
			}
			return record, false, nil
		}
	}
	if !os.IsNotExist(readError) {
		return structuredRequestRecord{}, false, readError
	}
	now := store.now().UTC().Format(time.RFC3339Nano)
	record = structuredRequestRecord{
		Schema: structuredRequestRecordSchema, TenantSHA256: tenantDigest,
		IdempotencySHA256: keyDigest, IntentSHA256: intentSHA256,
		Provider: provider, Model: model, ProxyRequestID: proxyRequestID,
		Asynchronous: asynchronous,
		State:        structuredRequestStateNotDispatched, StartedAt: now, UpdatedAt: now,
	}
	if publishError := store.publish(path, record); publishError != nil {
		return structuredRequestRecord{}, false, publishError
	}
	return record, true, nil
}

func (store *structuredRequestStore) lookup(requestTenant tenant, idempotencyKey string) (structuredRequestRecord, error) {
	tenantDigest := sha256Hex(requestTenant.identifier.string())
	unlock := store.lockRecord(tenantDigest, sha256Hex(idempotencyKey))
	defer unlock()
	path, _ := store.recordPath(tenantDigest, sha256Hex(idempotencyKey), false)
	record, readError := store.readPublishedRecord(path)
	if os.IsNotExist(readError) {
		return structuredRequestRecord{}, errStructuredRequestNotFound
	}
	if readError == nil {
		expired, expirationError := store.expireTerminal(path, &record)
		if expirationError != nil {
			return structuredRequestRecord{}, expirationError
		}
		if expired {
			return structuredRequestRecord{}, errStructuredRequestNotFound
		}
	}
	return record, readError
}

func (store *structuredRequestStore) expireTerminal(path string, record *structuredRequestRecord) (bool, error) {
	if store.retention <= 0 || record.State == structuredRequestStateUncertain ||
		(record.State != structuredRequestStateSucceeded && record.State != structuredRequestStateFailed) {
		return false, nil
	}
	updatedAt, timeError := time.Parse(time.RFC3339Nano, record.UpdatedAt)
	if timeError != nil {
		return false, fmt.Errorf("decode structured request updated_at: %w", timeError)
	}
	if now := store.now().UTC(); now.Sub(updatedAt) < store.retention || record.RetryAt.After(now) {
		return false, nil
	}
	if record.Asynchronous {
		if record.State == structuredRequestStateSucceeded {
			record.State = structuredRequestStateFailed
			record.StatusCode = http.StatusGone
			record.FailureCode = "structured_request_result_expired"
			record.Result = nil
			return false, store.publishTransition(path, *record)
		}
		return false, nil
	}
	if removeError := structuredRequestRemove(path); removeError != nil {
		return false, fmt.Errorf("expire structured request record: %w", removeError)
	}
	return true, nil
}

func (store *structuredRequestStore) readPublishedRecord(path string) (structuredRequestRecord, error) {
	// Callers hold this record's identity lock through confirmation and read.
	if _, pending := store.pendingTerminalSync.Load(path); pending {
		if err := syncStructuredRequestDirectory(filepath.Dir(path)); err != nil {
			return structuredRequestRecord{}, err
		}
		store.pendingTerminalSync.Delete(path)
	}
	return store.read(path)
}

func (store *structuredRequestStore) publishTransition(path string, record structuredRequestRecord) error {
	err := store.publish(path, record)
	if record.Asynchronous && record.CompletedAt != "" && errors.Is(err, errStructuredRequestDirectorySync) {
		store.pendingTerminalSync.Store(path, struct{}{})
	}
	return err
}

// structuredRecordUpdate changes a record in place and reports a change.
type structuredRecordUpdate func(*structuredRequestRecord, time.Time) bool

// updatedRecord applies an update to the saved record without a write. The
// caller holds the record identity.
func (store *structuredRequestStore) updatedRecord(path, intentSHA256 string, update structuredRecordUpdate) (structuredRequestRecord, bool, error) {
	record, readError := store.readPublishedRecord(path)
	if readError != nil {
		return structuredRequestRecord{}, false, readError
	}
	if record.IntentSHA256 != intentSHA256 {
		return structuredRequestRecord{}, false, errStructuredRequestConflict
	}
	now := store.now().UTC()
	if !update(&record, now) {
		return record, false, nil
	}
	record.UpdatedAt = now.Format(time.RFC3339Nano)
	return record, true, nil
}

func (store *structuredRequestStore) transition(requestTenant tenant, idempotencyKey string, intentSHA256 string, update structuredRecordUpdate) (structuredRequestRecord, error) {
	tenantDigest := sha256Hex(requestTenant.identifier.string())
	unlock := store.lockRecord(tenantDigest, sha256Hex(idempotencyKey))
	defer unlock()
	path, _ := store.recordPath(tenantDigest, sha256Hex(idempotencyKey), false)
	record, changed, err := store.updatedRecord(path, intentSHA256, update)
	if err != nil || !changed {
		return record, err
	}
	if publishError := store.publishTransition(path, record); publishError != nil {
		return structuredRequestRecord{}, publishError
	}
	return record, nil
}

func (store *structuredRequestStore) claimDispatch(ctx context.Context, requestTenant tenant, idempotencyKey string, intentSHA256 string) (bool, error) {
	claimed := false
	var admissionError error
	_, transitionError := store.transition(requestTenant, idempotencyKey, intentSHA256, func(record *structuredRequestRecord, _ time.Time) bool {
		if record.State != structuredRequestStateNotDispatched {
			return false
		}
		if record.Asynchronous {
			admissionError = ctx.Err()
			if admissionError != nil {
				return false
			}
		}
		record.State = structuredRequestStateDispatched
		claimed = true
		return true
	})
	return claimed, errors.Join(transitionError, admissionError)
}

func (store *structuredRequestStore) succeed(requestTenant tenant, idempotencyKey string, intentSHA256 string, result string) error {
	canonicalResult, canonicalError := canonicalJSON([]byte(result))
	if canonicalError != nil {
		return canonicalError
	}
	_, transitionError := store.transition(requestTenant, idempotencyKey, intentSHA256, succeedStructuredRecord(canonicalResult))
	return transitionError
}

func succeedStructuredRecord(canonicalResult []byte) structuredRecordUpdate {
	return func(record *structuredRequestRecord, now time.Time) bool {
		if record.Asynchronous && record.State != structuredRequestStateDispatched {
			return false
		}
		record.State = structuredRequestStateSucceeded
		record.CompletedAt = now.Format(time.RFC3339Nano)
		record.StatusCode = 200
		record.Result = append(json.RawMessage(nil), canonicalResult...)
		record.FailureCode = ""
		return true
	}
}

type structuredFailure struct {
	status             int
	submissionRejected bool
	retryAt            time.Time
}

func (store *structuredRequestStore) fail(requestTenant tenant, idempotencyKey string, intentSHA256 string, failure structuredFailure) error {
	_, transitionError := store.transition(requestTenant, idempotencyKey, intentSHA256, failStructuredRecord(failure))
	return transitionError
}

func failStructuredRecord(failure structuredFailure) structuredRecordUpdate {
	return func(record *structuredRequestRecord, now time.Time) bool {
		if record.Asynchronous && record.State != structuredRequestStateDispatched {
			return false
		}
		record.State = structuredRequestStateFailed
		record.CompletedAt = now.Format(time.RFC3339Nano)
		record.StatusCode = failure.status
		record.FailureCode = structuredRequestFailureCause(failure.status)
		record.SubmissionRejected = failure.submissionRejected
		record.RetryAt = failure.retryAt
		record.Result = nil
		return true
	}
}

func (store *structuredRequestStore) uncertain(requestTenant tenant, idempotencyKey string, intentSHA256 string) error {
	_, transitionError := store.transition(requestTenant, idempotencyKey, intentSHA256, retainUncertainRecord)
	return transitionError
}

func retainUncertainRecord(record *structuredRequestRecord, now time.Time) bool {
	if record.Asynchronous && record.State != structuredRequestStateDispatched {
		return false
	}
	record.State = structuredRequestStateUncertain
	record.CompletedAt = now.Format(time.RFC3339Nano)
	record.StatusCode = 409
	record.FailureCode = "structured_request_outcome_unknown"
	record.Result = nil
	return true
}

func (store *structuredRequestStore) recordPath(tenantDigest string, keyDigest string, createTenantDirectory bool) (string, error) {
	if !digestPattern.MatchString(tenantDigest) || !digestPattern.MatchString(keyDigest) {
		return "", errors.New("invalid structured request digest")
	}
	tenantPath := filepath.Join(store.root, tenantDigest)
	if createTenantDirectory {
		if directoryError := ensurePrivateDirectory(store.root); directoryError != nil {
			return "", directoryError
		}
		if directoryError := ensurePrivateDirectory(tenantPath); directoryError != nil {
			return "", directoryError
		}
	}
	return filepath.Join(tenantPath, keyDigest+".json"), nil
}

func sha256Hex(value string) string {
	digest := sha256.Sum256([]byte(value))
	return hex.EncodeToString(digest[:])
}

func readStructuredRequestRecord(path string) (structuredRequestRecord, error) {
	info, statError := structuredRequestLstat(path)
	if statError != nil {
		return structuredRequestRecord{}, statError
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return structuredRequestRecord{}, fmt.Errorf("structured request record is not a direct regular file: %s", path)
	}
	data, readError := structuredRequestReadFile(path)
	if readError != nil {
		return structuredRequestRecord{}, readError
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var record structuredRequestRecord
	if decodeError := decoder.Decode(&record); decodeError != nil {
		return structuredRequestRecord{}, decodeError
	}
	if decodeError := decoder.Decode(&struct{}{}); decodeError != io.EOF {
		return structuredRequestRecord{}, errors.New("structured request record must contain one JSON value")
	}
	if validationError := validateStructuredRequestRecord(record); validationError != nil {
		return structuredRequestRecord{}, validationError
	}
	return record, nil
}

func validateStructuredRequestRecord(record structuredRequestRecord) error {
	if record.Schema != structuredRequestRecordSchema || !digestPattern.MatchString(record.TenantSHA256) ||
		!digestPattern.MatchString(record.IdempotencySHA256) || !digestPattern.MatchString(record.IntentSHA256) ||
		strings.TrimSpace(record.Provider) == "" || strings.TrimSpace(record.Model) == "" ||
		strings.TrimSpace(record.ProxyRequestID) == "" || strings.TrimSpace(record.StartedAt) == "" ||
		strings.TrimSpace(record.UpdatedAt) == "" {
		return errors.New("invalid structured request record")
	}
	if record.SubmissionRejected {
		if record.Asynchronous || record.State != structuredRequestStateFailed || !llmproxycontract.RetryableStructuredFailure(record.StatusCode, record.FailureCode) {
			return errors.New("invalid structured request rejection")
		}
	} else if !record.RetryAt.IsZero() {
		return errors.New("structured request retry deadline without a rejection")
	}
	switch record.State {
	case structuredRequestStateNotDispatched, structuredRequestStateDispatched:
		if record.CompletedAt != "" || record.StatusCode != 0 || record.FailureCode != "" || len(record.Result) != 0 {
			return errors.New("invalid nonterminal structured request record")
		}
	case structuredRequestStateSucceeded:
		if record.StatusCode != 200 || record.CompletedAt == "" || record.FailureCode != "" || !json.Valid(record.Result) {
			return errors.New("invalid succeeded structured request record")
		}
	case structuredRequestStateFailed, structuredRequestStateUncertain:
		if record.StatusCode < 400 || record.CompletedAt == "" || record.FailureCode == "" || len(record.Result) != 0 {
			return errors.New("invalid failed structured request record")
		}
	default:
		return errors.New("invalid structured request state")
	}
	return nil
}

// stagedStructuredRequest is a synchronized temporary file that can replace
// one response record.
type stagedStructuredRequest struct {
	temporaryPath string
	path          string
}

// commit makes the staged record visible.
func (staged *stagedStructuredRequest) commit() error {
	return structuredRequestRename(staged.temporaryPath, staged.path)
}

// confirm makes the committed name durable.
func (staged *stagedStructuredRequest) confirm() error {
	return syncStructuredRequestDirectory(filepath.Dir(staged.path))
}

// discard removes a staged record that was not committed.
func (staged *stagedStructuredRequest) discard() error {
	if err := structuredRequestRemove(staged.temporaryPath); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("discard staged structured request: %w", err)
	}
	return nil
}

func stageStructuredRequestRecord(path string, record structuredRequestRecord) (*stagedStructuredRequest, error) {
	if validationError := validateStructuredRequestRecord(record); validationError != nil {
		return nil, validationError
	}
	data, marshalError := structuredRequestMarshal(record, "", "  ")
	if marshalError != nil {
		return nil, marshalError
	}
	temporary, createError := structuredRequestCreateTemp(filepath.Dir(path), ".structured-request-*.tmp")
	if createError != nil {
		return nil, createError
	}
	staged := &stagedStructuredRequest{temporaryPath: temporary.Name(), path: path}
	if err := writeStagedStructuredRequest(temporary, append(data, '\n')); err != nil {
		_ = structuredRequestFileClose(temporary)
		return nil, errors.Join(err, staged.discard())
	}
	return staged, nil
}

func writeStagedStructuredRequest(temporary *os.File, data []byte) error {
	if chmodError := structuredRequestFileChmod(temporary, 0o600); chmodError != nil {
		return chmodError
	}
	if _, writeError := structuredRequestFileWrite(temporary, data); writeError != nil {
		return writeError
	}
	if syncError := structuredRequestFileSync(temporary); syncError != nil {
		return syncError
	}
	return structuredRequestFileClose(temporary)
}

func publishStructuredRequestRecord(path string, record structuredRequestRecord) error {
	staged, err := stageStructuredRequestRecord(path, record)
	if err != nil {
		return err
	}
	if err := staged.commit(); err != nil {
		return errors.Join(err, staged.discard())
	}
	return staged.confirm()
}

func syncStructuredRequestDirectory(directory string) error {
	directoryHandle, openError := structuredRequestOpen(directory)
	if openError != nil {
		return fmt.Errorf("%w: %w", errStructuredRequestDirectorySync, openError)
	}
	syncError := structuredRequestFileSync(directoryHandle)
	closeError := structuredRequestFileClose(directoryHandle)
	if err := errors.Join(syncError, closeError); err != nil {
		return fmt.Errorf("%w: %w", errStructuredRequestDirectorySync, err)
	}
	return nil
}
