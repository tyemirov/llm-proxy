package proxy

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tyemirov/llm-proxy/internal/testhttp"
	"github.com/tyemirov/llm-proxy/pkg/llmproxycontract"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
	"gorm.io/gorm"
)

const structuredScanTestWait = 10 * time.Second

// abandonedStructuredRequest saves a dispatched request of a process that stopped.
func abandonedStructuredRequest(t *testing.T, root string, requestTenant tenant, key string, asynchronous bool) string {
	t.Helper()
	previous, err := newStructuredRequestStore(root, 3600, nil)
	if err != nil {
		t.Fatal(err)
	}
	intent := structuredRequestIntent("openai", "gpt", []byte(`{}`))
	if _, _, err := previous.beginWithMode(requestTenant, key, intent, "openai", "gpt", "proxy-"+key, asynchronous); err != nil {
		t.Fatal(err)
	}
	if claimed, err := previous.claimDispatch(t.Context(), requestTenant, key, intent); err != nil || !claimed {
		t.Fatalf("claim=%t error=%v", claimed, err)
	}
	return intent
}

func TestStructuredRequestHTTPAnswersDuringSavedResponseCheck(t *testing.T) {
	fixture := newFundsAdmissionFixture(t)
	fixture.generation.Close()
	configuration, _ := hostedRecoveryApplicationConfiguration(t, fixture)
	abandonedStructuredRequest(t, fixture.responseRoot, managedTenantForInternalTest("managed-first", hostedIdentityFixtureKey), "interrupted", false)

	walk := structuredRequestWalkDir
	checking, release := make(chan struct{}), make(chan struct{})
	structuredRequestWalkDir = func(path string, visit fs.WalkDirFunc) error {
		close(checking)
		<-release
		return filepath.WalkDir(path, visit)
	}
	t.Cleanup(func() { structuredRequestWalkDir = walk })

	built := make(chan *proxyApplication, 1)
	go func() {
		application, err := buildProxyApplication(configuration, zap.NewNop().Sugar(), newManagedTenantStore)
		if err != nil {
			t.Error(err)
		}
		built <- application
	}()
	var application *proxyApplication
	select {
	case application = <-built:
	case <-time.After(structuredScanTestWait):
		close(release)
		_ = (<-built).close()
		t.Fatal("startup waited for the check of the saved responses")
	}
	if application == nil {
		return
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	stopped := make(chan error, 1)
	go func() { stopped <- application.serve(ctx, listener) }()
	<-checking
	read := func(path, key string) (int, string) {
		t.Helper()
		request, _ := testhttp.NewBearerRequest(http.MethodGet, "http://"+listener.Addr().String()+path, nil, hostedIdentityFixtureKey)
		request.Header.Set(llmproxycontract.HeaderIdempotencyKey, key)
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		body, err := io.ReadAll(response.Body)
		if err != nil {
			t.Fatal(err)
		}
		return response.StatusCode, string(body)
	}
	if status, body := read(healthPath, "health"); status != http.StatusOK {
		t.Errorf("health status=%d body=%s", status, body)
	}
	status, body := read(llmproxycontract.StructuredRequestPath, "interrupted")
	if status != http.StatusConflict || !strings.Contains(body, llmproxycontract.ErrorCodeStructuredRequestOutcomeUnknown) || !strings.Contains(body, "structured_request_interrupted") {
		t.Errorf("interrupted status=%d body=%s", status, body)
	}
	close(release)
	cancel()
	if err := <-stopped; err != nil {
		t.Fatal(err)
	}
}

func TestStructuredRequestScanReportsDamagedFilesAndContinues(t *testing.T) {
	root := t.TempDir()
	requestTenant := structuredTestTenant(t, "scan-damage")
	abandonedStructuredRequest(t, root, requestTenant, "interrupted", false)
	store, err := newStructuredRequestStore(root, 3600, nil)
	if err != nil {
		t.Fatal(err)
	}
	tenantDigest := sha256Hex(requestTenant.identifier.string())
	early, late := strings.Repeat("0", 64), strings.Repeat("f", 64)
	damaged := map[string]string{
		filepath.Join(store.root, "record.json"):                                    "x",
		filepath.Join(store.root, "not-a-tenant", early+".json"):                    "x",
		filepath.Join(store.root, tenantDigest, "deeper", early+".json"):            "x",
		filepath.Join(store.root, tenantDigest, "unexpected.txt"):                   "x",
		filepath.Join(store.root, tenantDigest, "short-digest.json"):                "x",
		filepath.Join(store.root, tenantDigest, ".structured-request-not-1.tmp"):    "x",
		filepath.Join(store.root, tenantDigest, early+".json"):                      "{",
		filepath.Join(store.root, tenantDigest, late+".json"):                       "{}",
		filepath.Join(store.root, strings.Repeat("e", 64), strings.Repeat("a", 64)): "x",
	}
	for path, content := range damaged {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	link := filepath.Join(store.root, tenantDigest, strings.Repeat("1", 64)+".json")
	if err := os.Symlink(root, link); err != nil {
		t.Fatal(err)
	}
	err = store.scan(t.Context())
	if err == nil {
		t.Fatal("the scan accepted damaged files")
	}
	for path := range damaged {
		if !strings.Contains(err.Error(), path+": ") {
			t.Errorf("the scan did not report %s: %v", path, err)
		}
		if _, statError := os.Stat(path); statError != nil {
			t.Errorf("the scan changed a damaged file: %v", statError)
		}
	}
	if !strings.Contains(err.Error(), link+": "+errStructuredRequestUnexpectedFile.Error()) {
		t.Errorf("the scan did not report a symbolic link: %v", err)
	}
	record, err := store.read(filepath.Join(store.root, tenantDigest, sha256Hex("interrupted")+".json"))
	if err != nil || record.State != structuredRequestStateUncertain || record.FailureCode != "structured_request_interrupted" {
		t.Fatalf("the scan stopped at a damaged file: record=%+v error=%v", record, err)
	}
}

func TestStructuredRequestScanIgnoresFilesThatDisappear(t *testing.T) {
	store, err := newStructuredRequestStore(t.TempDir(), 3600, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.scan(t.Context()); err != nil {
		t.Fatalf("missing store error=%v", err)
	}
	directory := filepath.Join(store.root, strings.Repeat("a", 64))
	if err := os.MkdirAll(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	names := []string{".structured-request-1.tmp", strings.Repeat("b", 64) + ".json"}
	for _, name := range names {
		if err := os.WriteFile(filepath.Join(directory, name), []byte("{}"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	walk := structuredRequestWalkDir
	t.Cleanup(func() { structuredRequestWalkDir = walk })
	structuredRequestWalkDir = func(root string, visit fs.WalkDirFunc) error {
		return walk(root, func(path string, entry fs.DirEntry, err error) error {
			if err == nil && !entry.IsDir() {
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
			}
			return visit(path, entry, err)
		})
	}
	if err := store.scan(t.Context()); err != nil {
		t.Fatalf("removed file error=%v", err)
	}
}

func TestStructuredRequestScanKeepsLivePrepaidRecords(t *testing.T) {
	for _, kind := range []journalExecutionKind{journalExecutionText, journalExecutionDictation} {
		t.Run(string(kind), func(t *testing.T) {
			fixture := newJournalInterruptionFixture(t, "dispatched")
			if err := fixture.database.database.Model(&managedJournalRequestRecord{}).Where("id = ?", fixture.request.ID).UpdateColumn("execution_kind", kind).Error; err != nil {
				t.Fatal(err)
			}
			store, err := newStructuredRequestStore(fixture.responseRoot, 1, fixture.database)
			if err != nil {
				t.Fatal(err)
			}
			path, err := store.recordPath(sha256Hex(fixture.request.TenantID), fixture.request.KeyDigest, false)
			if err != nil {
				t.Fatal(err)
			}
			before, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			// A scan must not wait for the database writer.
			if err := fixture.database.database.Transaction(func(*gorm.DB) error { return store.scan(t.Context()) }); err != nil {
				t.Fatal(err)
			}
			record, err := store.lookup(managedTenantForInternalTest(fixture.request.TenantID, "unused"), textExecutionRecoveryKey)
			if err != nil || record.State != structuredRequestStateDispatched {
				t.Fatalf("live prepaid record=%+v error=%v", record, err)
			}
			if after, err := os.ReadFile(path); err != nil || string(after) != string(before) {
				t.Fatalf("the scan changed live prepaid work: %s error=%v", after, err)
			}
		})
	}
}

func TestStructuredRequestScanRemovesOnlyPublishedPrepaidResults(t *testing.T) {
	fixture := newPublicationRecoveryFixture(t, "receipt")
	store, err := newStructuredRequestStore(fixture.responseRoot, 1, fixture.database)
	if err != nil {
		t.Fatal(err)
	}
	store.now = func() time.Time { return time.Now().Add(time.Hour) }
	if err := store.scan(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(fixture.resultPath); err != nil {
		t.Fatalf("the scan removed the evidence of an unpublished result: %v", err)
	}
	fixture.recover(t, "receipt")
	if err := store.scan(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(fixture.resultPath); !os.IsNotExist(err) {
		t.Fatalf("the scan kept an expired prepaid result: %v", err)
	}
}

func TestStructuredAsyncRecordLeavesTheStoreAfterTwoRetentionPeriods(t *testing.T) {
	store, err := newStructuredRequestStore(t.TempDir(), 3600, nil)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2030, time.June, 1, 12, 0, 0, 0, time.UTC)
	store.now = func() time.Time { return now }
	requestTenant := structuredTestTenant(t, "async-deletion")
	intent := structuredRequestIntent("openai", "gpt", []byte(`{}`))
	for key, finish := range map[string]func(string) error{
		"succeeded": func(key string) error { return store.succeed(requestTenant, key, intent, `{"decision":"pass"}`) },
		"failed": func(key string) error {
			return store.fail(requestTenant, key, intent, structuredFailure{status: http.StatusBadGateway})
		},
	} {
		if _, _, err := store.beginWithMode(requestTenant, key, intent, "openai", "gpt", "original", true); err != nil {
			t.Fatal(err)
		}
		if claimed, err := store.claimDispatch(t.Context(), requestTenant, key, intent); err != nil || !claimed {
			t.Fatalf("claim=%t error=%v", claimed, err)
		}
		if err := finish(key); err != nil {
			t.Fatal(err)
		}
	}
	readback := func(key string) int {
		ctx, response := structuredSubmitContext(t, t.Context())
		ctx.Request.Header.Set(llmproxycontract.HeaderIdempotencyKey, key)
		ctx.Set(contextKeyTenant, requestTenant)
		structuredRequestStatusHandler(store)(ctx)
		return response.Code
	}
	completed := now
	for _, step := range []struct {
		age               time.Duration
		succeeded, failed int
	}{
		{store.retention - time.Nanosecond, http.StatusOK, http.StatusBadGateway},
		{store.retention, http.StatusGone, http.StatusBadGateway},
		{2*store.retention - time.Nanosecond, http.StatusGone, http.StatusBadGateway},
		{2 * store.retention, http.StatusNotFound, http.StatusNotFound},
	} {
		now = completed.Add(step.age)
		if succeeded, failed := readback("succeeded"), readback("failed"); succeeded != step.succeeded || failed != step.failed {
			t.Fatalf("age=%s succeeded=%d want=%d failed=%d want=%d", step.age, succeeded, step.succeeded, failed, step.failed)
		}
	}
	replacement, created, err := store.beginWithMode(requestTenant, "succeeded", intent, "openai", "gpt", "replacement", true)
	if err != nil || !created || replacement.ProxyRequestID != "replacement" {
		t.Fatalf("replacement=%+v created=%t error=%v", replacement, created, err)
	}
}

func TestStructuredRequestInterruptionKeepsFailedPublication(t *testing.T) {
	root := t.TempDir()
	requestTenant := structuredTestTenant(t, "interruption-publication")
	intent := abandonedStructuredRequest(t, root, requestTenant, "interrupted", true)
	store, err := newStructuredRequestStore(root, 3600, nil)
	if err != nil {
		t.Fatal(err)
	}
	publish := store.publish
	store.publish = func(string, structuredRequestRecord) error { return errStructuredRequestTestIO }
	if _, err := store.lookup(requestTenant, "interrupted"); !errors.Is(err, errStructuredRequestTestIO) {
		t.Fatalf("lookup error=%v", err)
	}
	store.publish = publish
	replay, created, err := store.beginWithMode(requestTenant, "interrupted", intent, "openai", "gpt", "replacement", true)
	if err != nil || created || replay.State != structuredRequestStateUncertain || replay.ProxyRequestID != "proxy-interrupted" {
		t.Fatalf("replay=%+v created=%t error=%v", replay, created, err)
	}
}

func TestStructuredRequestMaintenanceRepeatsAndStops(t *testing.T) {
	store, err := newStructuredRequestStore(t.TempDir(), 3600, nil)
	if err != nil {
		t.Fatal(err)
	}
	walk := structuredRequestWalkDir
	t.Cleanup(func() { structuredRequestWalkDir = walk })
	visited := make(chan string)
	structuredRequestWalkDir = func(root string, visit fs.WalkDirFunc) error {
		for _, path := range []string{"first", "second"} {
			visited <- path
			if err := visit(path, nil, errStructuredRequestTestIO); err != nil {
				return nil
			}
		}
		return nil
	}
	core, reports := observer.New(zap.ErrorLevel)
	ctx, cancel := context.WithCancel(t.Context())
	ticks, stopped := make(chan time.Time), make(chan struct{})
	go func() { defer close(stopped); store.maintain(ctx, zap.New(core).Sugar(), ticks) }()
	<-visited
	<-visited
	ticks <- time.Time{}
	if entries := reports.FilterMessage(logEventStructuredScanFailed).All(); len(entries) != 1 || !strings.Contains(entries[0].ContextMap()["error"].(string), "second") {
		t.Fatalf("scan reports=%v", entries)
	}
	<-visited
	<-visited
	cancel()
	<-stopped
}

func TestStructuredRequestScanStopsBetweenFiles(t *testing.T) {
	root := t.TempDir()
	requestTenant := structuredTestTenant(t, "scan-stop")
	keys := []string{"first", "second"}
	for _, key := range keys {
		abandonedStructuredRequest(t, root, requestTenant, key, false)
	}
	store, err := newStructuredRequestStore(root, 3600, nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	read := store.read
	store.read = func(path string) (structuredRequestRecord, error) {
		cancel()
		return read(path)
	}
	if err := store.scan(ctx); err != nil {
		t.Fatal(err)
	}
	states := map[string]int{}
	for _, key := range keys {
		path, _ := store.recordPath(sha256Hex(requestTenant.identifier.string()), sha256Hex(key), false)
		record, err := read(path)
		if err != nil {
			t.Fatal(err)
		}
		states[record.State]++
	}
	if states[structuredRequestStateUncertain] != 1 || states[structuredRequestStateDispatched] != 1 {
		t.Fatalf("a stopped scan changed more than its current file: %v", states)
	}
}

func TestStructuredRequestScanWaitsForTheRequestThatUsesARecord(t *testing.T) {
	root := t.TempDir()
	requestTenant := structuredTestTenant(t, "scan-lock")
	abandonedStructuredRequest(t, root, requestTenant, "used", false)
	store, err := newStructuredRequestStore(root, 3600, nil)
	if err != nil {
		t.Fatal(err)
	}
	var reads atomic.Int64
	read := store.read
	store.read = func(path string) (structuredRequestRecord, error) {
		reads.Add(1)
		return read(path)
	}
	identity := structuredRequestIdentity{tenantDigest: sha256Hex(requestTenant.identifier.string()), keyDigest: sha256Hex("used")}
	unlock := store.lockRecord(identity.tenantDigest, identity.keyDigest)
	scanned := make(chan error, 1)
	go func() { scanned <- store.scan(t.Context()) }()
	waiting := func() bool {
		store.identities.mutex.Lock()
		defer store.identities.mutex.Unlock()
		return store.identities.entries[identity].references == 2
	}
	for deadline := time.Now().Add(structuredScanTestWait); !waiting(); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the scan did not wait for the record")
		}
	}
	if reads.Load() != 0 {
		t.Fatal("the scan read a record that a request uses")
	}
	unlock()
	if err := <-scanned; err != nil || reads.Load() != 1 {
		t.Fatalf("scan reads=%d error=%v", reads.Load(), err)
	}
}

func TestStructuredRequestScanKeepsFailedPrepaidEvidence(t *testing.T) {
	for _, scenario := range []struct {
		name, fileState string
		claimExpired    bool
		retained        bool
	}{
		{"worker can still publish", structuredRequestStateFailed, false, true},
		{"failure ended", structuredRequestStateFailed, true, false},
		{"interrupted file", structuredRequestStateDispatched, true, true},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			fixture := newJournalInterruptionFixture(t, "dispatched")
			store, err := newStructuredRequestStore(fixture.responseRoot, 1, fixture.database)
			if err != nil {
				t.Fatal(err)
			}
			now := time.Now().UTC().Add(time.Hour)
			store.now = func() time.Time { return now }
			claim := now.Add(time.Second)
			if scenario.claimExpired {
				claim = now
			}
			if err := fixture.database.database.Model(&managedJournalRequestRecord{}).Where("id = ?", fixture.request.ID).
				UpdateColumns(map[string]any{"state": journalRequestFailed, "claim_expires_at": claim}).Error; err != nil {
				t.Fatal(err)
			}
			path, err := store.recordPath(sha256Hex(fixture.request.TenantID), fixture.request.KeyDigest, false)
			if err != nil {
				t.Fatal(err)
			}
			record, err := store.read(path)
			if err != nil {
				t.Fatal(err)
			}
			if scenario.fileState == structuredRequestStateFailed {
				failStructuredRecord(structuredFailure{status: http.StatusBadGateway})(&record, fixture.request.CreatedAt)
				if err := store.publish(path, record); err != nil {
					t.Fatal(err)
				}
			}
			if err := store.scan(t.Context()); err != nil {
				t.Fatal(err)
			}
			current, err := store.read(path)
			if !scenario.retained {
				if !os.IsNotExist(err) {
					t.Fatalf("the scan kept an expired failure: record=%+v error=%v", current, err)
				}
				return
			}
			if err != nil || !reflect.DeepEqual(current, record) {
				t.Fatalf("the scan changed prepaid evidence: record=%+v error=%v", current, err)
			}
		})
	}
}

func TestStructuredRequestExpiryPrecedesPrepaidUseOfTheSameKey(t *testing.T) {
	fixture := newFundsAdmissionFixture(t)
	customer := managedTenantForInternalTest("managed-first", hostedIdentityFixtureKey)
	previous, err := newStructuredRequestStore(fixture.responseRoot, 60, nil)
	if err != nil {
		t.Fatal(err)
	}
	previous.now = func() time.Time { return time.Now().Add(-24 * time.Hour) }
	intent := structuredRequestIntent("openai", "gpt", []byte(`{}`))
	if _, _, err := previous.begin(customer, textExecutionRecoveryKey, intent, "openai", "gpt", "customer-owned"); err != nil {
		t.Fatal(err)
	}
	if err := previous.succeed(customer, textExecutionRecoveryKey, intent, `{"decision":"pass"}`); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if body := hostedIdentityHTTP(t, fixture.generation, textExecutionRecoveryKey, "funded prompt", http.StatusOK); body != "funded result" {
			t.Fatalf("prepaid result=%q", body)
		}
	}
	if fixture.calls.Load() != 1 {
		t.Fatalf("provider calls=%d", fixture.calls.Load())
	}
}

func TestStructuredRequestOwnershipEndsWithTheExecution(t *testing.T) {
	store, err := newStructuredRequestStore(t.TempDir(), 3600, nil)
	if err != nil {
		t.Fatal(err)
	}
	managed := newManagedTenantStoreWithDatabase(newFakeManagedTenantDatabase())
	defer managed.close()
	requestTenant := structuredTestTenant(t, "ownership")
	publish := store.publish
	request, providers := structuredSubmitRequest(nil, "unsaved", func(context.Context, *providerRouter, chatRequestParameters, *zap.SugaredLogger) (textGenerationResult, error) {
		if record, err := store.lookup(requestTenant, "unsaved"); err != nil || record.State != structuredRequestStateDispatched {
			t.Errorf("running record=%+v error=%v", record, err)
		}
		store.publish = func(string, structuredRequestRecord) error { return errStructuredRequestTestIO }
		return textGenerationResult{text: `{"decision":"pass"}`}, nil
	})
	ctx, response := structuredSubmitContext(t, t.Context())
	submitStructuredChatRequest(ctx, providers, request, requestTenant, []byte(`{"messages":[]}`), store, managed, zap.NewNop().Sugar(), time.Now())
	if response.Code != http.StatusInternalServerError {
		t.Fatalf("unsaved result status=%d body=%s", response.Code, response.Body.String())
	}
	store.publish = publish
	record, err := store.lookup(requestTenant, "unsaved")
	if err != nil || record.State != structuredRequestStateUncertain {
		t.Fatalf("ended execution record=%+v error=%v", record, err)
	}
	store.dispatched.Range(func(path, attempt any) bool {
		t.Errorf("retained ownership of %v by %v", path, attempt)
		return true
	})
}

func TestStructuredRequestOwnershipEndsForAnAttemptThatChangedBeforeTheClaim(t *testing.T) {
	store, err := newStructuredRequestStore(t.TempDir(), 3600, nil)
	if err != nil {
		t.Fatal(err)
	}
	managed := newManagedTenantStoreWithDatabase(newFakeManagedTenantDatabase())
	defer managed.close()
	requestTenant := structuredTestTenant(t, "ownership-change")
	publish, read := store.publish, store.read
	request, providers := structuredSubmitRequest(nil, "changed", func(context.Context, *providerRouter, chatRequestParameters, *zap.SugaredLogger) (textGenerationResult, error) {
		store.publish = func(string, structuredRequestRecord) error { return errStructuredRequestTestIO }
		return textGenerationResult{text: `{"decision":"pass"}`}, nil
	})
	// Another request fails and a third request resets the record before the claim.
	var reads atomic.Int64
	store.read = func(path string) (structuredRequestRecord, error) {
		record, err := read(path)
		if reads.Add(1) == 2 && err == nil {
			record.ProxyRequestID = "later-attempt"
			err = publish(path, record)
		}
		return record, err
	}
	ctx, response := structuredSubmitContext(t, t.Context())
	submitStructuredChatRequest(ctx, providers, request, requestTenant, []byte(`{"messages":[]}`), store, managed, zap.NewNop().Sugar(), time.Now())
	if response.Code != http.StatusInternalServerError {
		t.Fatalf("unsaved result status=%d body=%s", response.Code, response.Body.String())
	}
	store.publish = publish
	record, err := store.lookup(requestTenant, "changed")
	if err != nil || record.ProxyRequestID != "later-attempt" || record.State != structuredRequestStateUncertain {
		t.Fatalf("ended execution record=%+v error=%v", record, err)
	}
}
