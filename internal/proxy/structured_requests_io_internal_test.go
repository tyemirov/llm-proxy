package proxy

import (
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var errStructuredRequestTestIO = errors.New("structured request test I/O failure")

func TestStructuredRequestDirectoryAndRecoveryFailures(testingInstance *testing.T) {
	reset := captureStructuredRequestFileOperations()
	testingInstance.Cleanup(reset)

	structuredRequestLstat = func(string) (os.FileInfo, error) { return nil, errStructuredRequestTestIO }
	if _, storeError := newStructuredRequestStore(testingInstance.TempDir(), 10, nil); !errors.Is(storeError, errStructuredRequestTestIO) {
		testingInstance.Fatalf("store lstat error=%v", storeError)
	}
	if directoryError := ensurePrivateDirectory("ignored"); !errors.Is(directoryError, errStructuredRequestTestIO) {
		testingInstance.Fatalf("directory lstat error=%v", directoryError)
	}
	reset()

	structuredRequestLstat = func(string) (os.FileInfo, error) { return nil, os.ErrNotExist }
	structuredRequestMkdirAll = func(string, fs.FileMode) error { return errStructuredRequestTestIO }
	if directoryError := ensurePrivateDirectory("ignored"); !errors.Is(directoryError, errStructuredRequestTestIO) {
		testingInstance.Fatalf("mkdir error=%v", directoryError)
	}
	reset()

	existingDirectory := testingInstance.TempDir()
	structuredRequestChmod = func(string, fs.FileMode) error { return errStructuredRequestTestIO }
	if directoryError := ensurePrivateDirectory(existingDirectory); !errors.Is(directoryError, errStructuredRequestTestIO) {
		testingInstance.Fatalf("chmod error=%v", directoryError)
	}
	reset()

	structuredRequestWalkDir = func(root string, visit fs.WalkDirFunc) error { return visit(root, nil, errStructuredRequestTestIO) }
	store := &structuredRequestStore{root: testingInstance.TempDir(), now: time.Now}
	if scanError := store.scan(testingInstance.Context()); !errors.Is(scanError, errStructuredRequestTestIO) {
		testingInstance.Fatalf("walk error=%v", scanError)
	}
}

func TestStructuredRequestPathAndReadFailures(testingInstance *testing.T) {
	reset := captureStructuredRequestFileOperations()
	testingInstance.Cleanup(reset)
	requestTenant := structuredTestTenant(testingInstance, "path-failure")
	intent := structuredRequestIntent("openai", "gpt", []byte(`{}`))

	root := testingInstance.TempDir()
	store := &structuredRequestStore{
		root: root, now: time.Now, read: readStructuredRequestRecord, publish: publishStructuredRequestRecord,
	}
	structuredRequestChmod = func(string, fs.FileMode) error { return errStructuredRequestTestIO }
	if _, _, beginError := store.begin(requestTenant, "key", intent, "openai", "gpt", "proxy"); !errors.Is(beginError, errStructuredRequestTestIO) {
		testingInstance.Fatalf("begin path error=%v", beginError)
	}
	reset()

	chmodCount := 0
	structuredRequestChmod = func(path string, mode fs.FileMode) error {
		chmodCount++
		if chmodCount == 2 {
			return errStructuredRequestTestIO
		}
		return os.Chmod(path, mode)
	}
	if _, pathError := store.recordPath(strings.Repeat("a", 64), strings.Repeat("b", 64), true); !errors.Is(pathError, errStructuredRequestTestIO) {
		testingInstance.Fatalf("tenant path error=%v", pathError)
	}
	reset()

	regularPath := filepath.Join(testingInstance.TempDir(), "record.json")
	if writeError := os.WriteFile(regularPath, []byte(`{}`), 0o600); writeError != nil {
		testingInstance.Fatal(writeError)
	}
	structuredRequestReadFile = func(string) ([]byte, error) { return nil, errStructuredRequestTestIO }
	if _, readError := readStructuredRequestRecord(regularPath); !errors.Is(readError, errStructuredRequestTestIO) {
		testingInstance.Fatalf("read file error=%v", readError)
	}
	reset()

	store, _ = newStructuredRequestStore(testingInstance.TempDir(), 10, nil)
	_, _, _ = store.begin(requestTenant, "conflict", intent, "openai", "gpt", "proxy")
	if _, transitionError := store.transition(requestTenant, "conflict", strings.Repeat("f", 64), func(*structuredRequestRecord, time.Time) bool { return true }); !errors.Is(transitionError, errStructuredRequestConflict) {
		testingInstance.Fatalf("transition conflict=%v", transitionError)
	}

	_, _, _ = store.begin(requestTenant, "retry-publish", intent, "openai", "gpt", "proxy")
	if failError := store.fail(requestTenant, "retry-publish", intent, structuredFailure{status: http.StatusBadGateway}); failError != nil {
		testingInstance.Fatal(failError)
	}
	store.publish = func(string, structuredRequestRecord) error { return errStructuredRequestTestIO }
	if _, _, retryError := store.begin(requestTenant, "retry-publish", intent, "openai", "gpt", "proxy-retry"); !errors.Is(retryError, errStructuredRequestTestIO) {
		testingInstance.Fatalf("retry publish error=%v", retryError)
	}
}

func TestStructuredRequestRuntimeExpirationFailures(testingInstance *testing.T) {
	reset := captureStructuredRequestFileOperations()
	testingInstance.Cleanup(reset)
	now := time.Date(2026, time.August, 18, 12, 0, 10, 0, time.UTC)
	record := validStructuredRequestTestRecord()
	record.State = structuredRequestStateSucceeded
	record.UpdatedAt = now.Add(-10 * time.Second).Format(time.RFC3339Nano)
	record.CompletedAt = record.UpdatedAt
	record.StatusCode = 200
	record.Result = json.RawMessage(`{"ok":true}`)
	store := &structuredRequestStore{
		root: testingInstance.TempDir(), retention: time.Second, now: func() time.Time { return now },
		read: func(string) (structuredRequestRecord, error) { return record, nil },
	}
	structuredRequestRemove = func(string) error { return errStructuredRequestTestIO }
	requestTenant := structuredTestTenant(testingInstance, "expiration-failure")
	if _, lookupError := store.lookup(requestTenant, "lookup"); !errors.Is(lookupError, errStructuredRequestTestIO) {
		testingInstance.Fatalf("lookup expiration error=%v", lookupError)
	}
	store.publish = publishStructuredRequestRecord
	if _, _, beginError := store.begin(requestTenant, "begin", record.IntentSHA256, record.Provider, record.Model, "proxy-new"); !errors.Is(beginError, errStructuredRequestTestIO) {
		testingInstance.Fatalf("begin expiration error=%v", beginError)
	}

	record.UpdatedAt = "not-a-time"
	if _, lookupError := store.lookup(requestTenant, "lookup"); lookupError == nil || !strings.Contains(lookupError.Error(), "updated_at") {
		testingInstance.Fatalf("invalid expiration time error=%v", lookupError)
	}
	admission := managedJournalRequestRecord{
		TenantID: requestTenant.identifier.string(), KeyDigest: strings.Repeat("b", 64), IntentDigest: record.IntentSHA256,
		ExecutionID: record.ProxyRequestID, Provider: record.Provider, Model: record.Model, ResultPublishedAt: &now,
	}
	record.TenantSHA256 = sha256Hex(admission.TenantID)
	if _, lookupError := store.lookupHosted(admission); lookupError == nil || !strings.Contains(lookupError.Error(), "updated_at") {
		testingInstance.Fatalf("invalid hosted expiration time error=%v", lookupError)
	}
}

func TestStructuredRequestAtomicPublishFailures(testingInstance *testing.T) {
	reset := captureStructuredRequestFileOperations()
	testingInstance.Cleanup(reset)
	record := validStructuredRequestTestRecord()

	runFailure := func(name string, mutate func(), expected error) {
		testingInstance.Run(name, func(subtest *testing.T) {
			reset()
			mutate()
			path := filepath.Join(subtest.TempDir(), "record.json")
			if publishError := publishStructuredRequestRecord(path, record); !errors.Is(publishError, expected) {
				subtest.Fatalf("publish error=%v", publishError)
			}
		})
	}
	runFailure("marshal", func() {
		structuredRequestMarshal = func(any, string, string) ([]byte, error) { return nil, errStructuredRequestTestIO }
	}, errStructuredRequestTestIO)
	runFailure("create", func() {
		structuredRequestCreateTemp = func(string, string) (*os.File, error) { return nil, errStructuredRequestTestIO }
	}, errStructuredRequestTestIO)
	runFailure("chmod", func() {
		structuredRequestFileChmod = func(*os.File, fs.FileMode) error { return errStructuredRequestTestIO }
	}, errStructuredRequestTestIO)
	runFailure("write", func() {
		structuredRequestFileWrite = func(*os.File, []byte) (int, error) { return 0, errStructuredRequestTestIO }
	}, errStructuredRequestTestIO)
	runFailure("sync", func() {
		structuredRequestFileSync = func(*os.File) error { return errStructuredRequestTestIO }
	}, errStructuredRequestTestIO)
	runFailure("close", func() {
		closeCount := 0
		structuredRequestFileClose = func(file *os.File) error {
			closeCount++
			if closeCount == 1 {
				return errStructuredRequestTestIO
			}
			return file.Close()
		}
	}, errStructuredRequestTestIO)
	runFailure("rename", func() {
		structuredRequestRename = func(string, string) error { return errStructuredRequestTestIO }
	}, errStructuredRequestTestIO)
	runFailure("directory open", func() {
		structuredRequestOpen = func(string) (*os.File, error) { return nil, errStructuredRequestTestIO }
	}, errStructuredRequestTestIO)
	reset()
}

func validStructuredRequestTestRecord() structuredRequestRecord {
	now := time.Now().UTC().Format(time.RFC3339Nano)
	return structuredRequestRecord{
		Schema: structuredRequestRecordSchema, TenantSHA256: strings.Repeat("a", 64), IdempotencySHA256: strings.Repeat("b", 64),
		IntentSHA256: strings.Repeat("c", 64), Provider: "openai", Model: "gpt", ProxyRequestID: "proxy",
		State: structuredRequestStateNotDispatched, StartedAt: now, UpdatedAt: now,
	}
}

func captureStructuredRequestFileOperations() func() {
	originalLstat := structuredRequestLstat
	originalChmod := structuredRequestChmod
	originalMkdirAll := structuredRequestMkdirAll
	originalWalkDir := structuredRequestWalkDir
	originalRemove := structuredRequestRemove
	originalReadFile := structuredRequestReadFile
	originalMarshal := structuredRequestMarshal
	originalCreateTemp := structuredRequestCreateTemp
	originalFileChmod := structuredRequestFileChmod
	originalFileWrite := structuredRequestFileWrite
	originalFileSync := structuredRequestFileSync
	originalFileClose := structuredRequestFileClose
	originalRename := structuredRequestRename
	originalOpen := structuredRequestOpen
	return func() {
		structuredRequestLstat = originalLstat
		structuredRequestChmod = originalChmod
		structuredRequestMkdirAll = originalMkdirAll
		structuredRequestWalkDir = originalWalkDir
		structuredRequestRemove = originalRemove
		structuredRequestReadFile = originalReadFile
		structuredRequestMarshal = originalMarshal
		structuredRequestCreateTemp = originalCreateTemp
		structuredRequestFileChmod = originalFileChmod
		structuredRequestFileWrite = originalFileWrite
		structuredRequestFileSync = originalFileSync
		structuredRequestFileClose = originalFileClose
		structuredRequestRename = originalRename
		structuredRequestOpen = originalOpen
	}
}
