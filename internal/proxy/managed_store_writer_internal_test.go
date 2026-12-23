package proxy

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/tyemirov/llm-proxy/pkg/llmproxycontract"
	"gorm.io/gorm"
)

const writerContentionRuntimeQuery = "?_pragma=busy_timeout(20)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)"

func managedDatabaseFile(t *testing.T, database *gormManagedTenantDatabase) string {
	t.Helper()
	var source struct{ File string }
	if err := database.database.Raw("SELECT file FROM pragma_database_list WHERE name = 'main'").Scan(&source).Error; err != nil {
		t.Fatal(err)
	}
	return source.File
}

// openImpatientInstance opens the database as another process with a short wait.
func openImpatientInstance(t *testing.T, database *gormManagedTenantDatabase) *gormManagedTenantDatabase {
	t.Helper()
	instance, err := newGORMManagedTenantDatabase(ManagementConfiguration{DatabaseDialector: sqlite.Open(managedDatabaseFile(t, database) + writerContentionRuntimeQuery)}, internalManagedProviderKeyCipher(), internalManagementProviderRegistry())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := instance.close(); err != nil {
			t.Error(err)
		}
	})
	return instance
}

func newWriterQueueFixture(t *testing.T) *gorm.DB {
	t.Helper()
	database, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "writer.db")), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := database.Use(&managedWriterQueue{}); err != nil {
		t.Fatal(err)
	}
	return database
}

func TestManagedWriterQueueServesTransactionsInArrivalOrder(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		database := newWriterQueueFixture(t)
		holder := database.Begin()
		if holder.Error != nil {
			t.Fatal(holder.Error)
		}
		var served, expected []int
		var group sync.WaitGroup
		for index := range 20 {
			expected = append(expected, index)
			group.Go(func() {
				if err := database.Transaction(func(*gorm.DB) error {
					served = append(served, index)
					return nil
				}); err != nil {
					t.Error(err)
				}
			})
			synctest.Wait()
		}
		if len(served) != 0 {
			t.Fatalf("transactions ran beside the current writer: %v", served)
		}
		if err := holder.Rollback().Error; err != nil {
			t.Fatal(err)
		}
		group.Wait()
		if !reflect.DeepEqual(served, expected) {
			t.Fatalf("served=%v want=%v", served, expected)
		}
		pool, err := database.DB()
		if err != nil {
			t.Fatal(err)
		}
		if err := pool.Close(); err != nil {
			t.Fatal(err)
		}
	})
}

func TestManagedWriterQueueWaitEndsWithTheContext(t *testing.T) {
	database := newWriterQueueFixture(t)
	holder := database.Begin()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := database.WithContext(ctx).Transaction(func(*gorm.DB) error { return nil }); !errors.Is(err, context.Canceled) {
		t.Fatalf("queued transaction error=%v", err)
	}
	if err := database.Transaction(func(*gorm.DB) error { return nil }, &sql.TxOptions{ReadOnly: true}); err != nil {
		t.Fatalf("read-only transaction waited for the writer: %v", err)
	}
	if err := holder.Commit().Error; err != nil {
		t.Fatal(err)
	}
	pool, err := database.DB()
	if err != nil {
		t.Fatal(err)
	}
	if err := pool.Close(); err != nil {
		t.Fatal(err)
	}
	limited, stop := context.WithTimeout(t.Context(), 5*time.Second)
	defer stop()
	for range 2 {
		if err := database.WithContext(limited).Transaction(func(*gorm.DB) error { return nil }); err == nil || errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("failed start kept the writer turn: %v", err)
		}
	}
}

func TestManagedDatabaseRejectsAnUnresolvedWriterPool(t *testing.T) {
	pool, err := sql.Open(sqlite.DriverName, filepath.Join(t.TempDir(), "pool.db")+managedSQLiteRuntimeQuery)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pool.Close() })
	var armed atomic.Bool
	armed.Store(true)
	var lookups atomic.Int64
	failure := errors.New("controlled_pool_lookup_failure")
	_, err = newGORMManagedTenantDatabase(ManagementConfiguration{DatabaseDialector: &sqlite.Dialector{Conn: hostedShutdownPool{pool, &armed, &lookups, failure}}}, internalManagedProviderKeyCipher(), internalManagementProviderRegistry())
	if !errors.Is(err, failure) || !errors.Is(err, errManagedTenantStoreOpen) {
		t.Fatalf("pool lookup error=%v", err)
	}
}

func TestHostedResponseSynchronizationLeavesTheWriterFree(t *testing.T) {
	fixture := newFundsAdmissionFixture(t)
	other := openImpatientInstance(t, fixture.database)
	synchronize := structuredRequestFileSync
	t.Cleanup(func() { structuredRequestFileSync = synchronize })
	var synchronized atomic.Int64
	structuredRequestFileSync = func(file *os.File) error {
		synchronized.Add(1)
		if err := lockManagedRows(other.database.Model(&managedTenantRecord{}).Where("tenant_id = ?", "managed-second"), "tenant_id").Error; err != nil {
			t.Errorf("disk synchronization held the database writer: %v", err)
		}
		var receipts int64
		if err := other.database.Model(&managedJournalRequestRecord{}).Where("result_published_at IS NOT NULL").Count(&receipts).Error; err != nil || receipts != 0 {
			t.Errorf("receipt preceded a durable response: count=%d error=%v", receipts, err)
		}
		return synchronize(file)
	}
	if body := hostedIdentityHTTP(t, fixture.generation, "free-writer", "funded prompt", http.StatusOK); body != "funded result" {
		t.Fatalf("result=%q", body)
	}
	if synchronized.Load() != 4 {
		t.Fatalf("response synchronizations=%d want=4", synchronized.Load())
	}
	var receipts int64
	if err := fixture.database.database.Model(&managedJournalRequestRecord{}).Where("result_published_at IS NOT NULL").Count(&receipts).Error; err != nil || receipts != 1 {
		t.Fatalf("receipts=%d error=%v", receipts, err)
	}
}

func TestHostedResponseReplacementDiscardsTheStagedResult(t *testing.T) {
	fixture := newFundsAdmissionFixture(t)
	fixture.generation.Close()
	var responses *structuredRequestStore
	server := newHostedIdentityHTTPServer(t, fixture.database, fixture.upstreamURL, fixture.responseRoot, fundsDependencies(fixture.prices), func(dependencies *hostedTextRequestDependencies) {
		responses = dependencies.responses
		stage := responses.stage
		responses.stage = func(path string, record structuredRequestRecord) (*stagedStructuredRequest, error) {
			staged, err := stage(path, record)
			if record.State == structuredRequestStateSucceeded {
				if replaceError := fixture.database.database.Model(&managedJournalRequestRecord{}).Where("execution_id = ?", record.ProxyRequestID).UpdateColumn("owner_token", "replacement-worker").Error; replaceError != nil {
					t.Error(replaceError)
				}
			}
			return staged, err
		}
	})
	body := hostedIdentityHTTP(t, server, "replaced-stage", "funded prompt", http.StatusConflict)
	if strings.Contains(body, "funded result") {
		t.Fatalf("obsolete worker returned its result: %s", body)
	}
	directory := filepath.Join(responses.root, sha256Hex("managed-first"))
	entries, err := os.ReadDir(directory)
	if err != nil || len(entries) != 1 {
		t.Fatalf("obsolete worker left staged files: %v error=%v", entries, err)
	}
	record, err := responses.read(filepath.Join(directory, entries[0].Name()))
	if err != nil || record.State != structuredRequestStateDispatched {
		t.Fatalf("obsolete worker replaced the response: %+v error=%v", record, err)
	}
}

func TestHostedResponseWithoutDurableNameKeepsNoReceipt(t *testing.T) {
	fixture := newFundsAdmissionFixture(t)
	synchronize := structuredRequestFileSync
	t.Cleanup(func() { structuredRequestFileSync = synchronize })
	var synchronized atomic.Int64
	structuredRequestFileSync = func(file *os.File) error {
		if synchronized.Add(1) == 4 {
			return errors.New("controlled_directory_sync_failure")
		}
		return synchronize(file)
	}
	body := hostedIdentityHTTP(t, fixture.generation, "unconfirmed", "funded prompt", http.StatusBadGateway)
	if strings.Contains(body, "controlled_") {
		t.Fatalf("response exposed private details: %s", body)
	}
	var request managedJournalRequestRecord
	if err := fixture.database.database.First(&request).Error; err != nil {
		t.Fatal(err)
	}
	if request.State != journalRequestCompleted || request.ResultPublishedAt != nil {
		t.Fatalf("unconfirmed response has state=%s receipt=%v", request.State, request.ResultPublishedAt)
	}
}

func TestHostedResponseWithoutItsAcceptedFileKeepsNoReceipt(t *testing.T) {
	fixture := newFundsAdmissionFixture(t)
	fixture.generation.Close()
	server := newHostedIdentityHTTPServer(t, fixture.database, fixture.upstreamURL, fixture.responseRoot, fundsDependencies(fixture.prices), func(dependencies *hostedTextRequestDependencies) {
		read := dependencies.responses.read
		var reads atomic.Int64
		dependencies.responses.read = func(path string) (structuredRequestRecord, error) {
			// The first read precedes the accepted file.
			if reads.Add(1) == 2 {
				return structuredRequestRecord{}, errors.New("controlled_accepted_response_read_failure")
			}
			return read(path)
		}
	})
	if body := hostedIdentityHTTP(t, server, "lost-accepted-file", "funded prompt", http.StatusBadGateway); strings.Contains(body, "controlled_") {
		t.Fatalf("response exposed private details: %s", body)
	}
	var request managedJournalRequestRecord
	if err := fixture.database.database.First(&request).Error; err != nil {
		t.Fatal(err)
	}
	if request.State != journalRequestCompleted || request.ResultPublishedAt != nil {
		t.Fatalf("lost response has state=%s receipt=%v", request.State, request.ResultPublishedAt)
	}
}

func TestStagedResponseCleanupReportsFailures(t *testing.T) {
	remove := structuredRequestRemove
	t.Cleanup(func() { structuredRequestRemove = remove })
	failure := errors.New("controlled_stage_removal_failure")
	structuredRequestRemove = func(string) error { return failure }
	staged := &stagedStructuredRequest{temporaryPath: filepath.Join(t.TempDir(), "staged")}
	if err := staged.discard(); !errors.Is(err, failure) {
		t.Fatalf("discard error=%v", err)
	}
	for _, scenario := range []struct{ information, want error }{{fs.ErrNotExist, nil}, {failure, failure}} {
		if err := removeInterruptedStage("staged", unreadableStageEntry{err: scenario.information}); !errors.Is(err, scenario.want) {
			t.Fatalf("inspection=%v error=%v", scenario.information, err)
		}
	}
}

type unreadableStageEntry struct {
	fs.DirEntry
	err error
}

func (entry unreadableStageEntry) Info() (fs.FileInfo, error) { return nil, entry.err }

func TestHostedRecoveryReportsAMissingRequest(t *testing.T) {
	fixture := newFundsAdmissionFixture(t)
	service := newHostedTextRequests(hostedTextRequestDependencies{database: fixture.database, responses: &structuredRequestStore{}, now: time.Now})
	if err := service.recoverResult(t.Context(), "request-missing", time.Now()); !errors.Is(err, gorm.ErrRecordNotFound) || !strings.Contains(err.Error(), "request-missing") {
		t.Fatalf("missing request error=%v", err)
	}
	if err := service.publishResponse(t.Context(), managedJournalRequestRecord{ID: "request-missing"}, nil); !errors.Is(err, errUsageJournalNotFound) {
		t.Fatalf("missing publication error=%v", err)
	}
}

func TestHostedUsageSurvivesAnotherWriter(t *testing.T) {
	fixture := newFundsAdmissionFixture(t)
	fixture.generation.Close()
	target, provider := fixture.upstreamURL, http.DefaultTransport
	released := make(chan error, 1)
	var held atomic.Bool
	upstream := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		forwarded, err := http.NewRequest(request.Method, target+request.URL.Path, request.Body)
		if err != nil {
			t.Error(err)
			return
		}
		response, err := provider.RoundTrip(forwarded)
		if err != nil {
			t.Error(err)
			return
		}
		defer response.Body.Close()
		if request.Method == http.MethodPost && held.CompareAndSwap(false, true) {
			other := openJournalTransactionInstance(t, fixture.database).database.Begin()
			if err := lockManagedRows(other.Model(&managedTenantRecord{}).Where("tenant_id = ?", "managed-second"), "tenant_id").Error; err != nil {
				t.Error(err)
			}
			time.AfterFunc(300*time.Millisecond, func() { released <- other.Rollback().Error })
		}
		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(response.StatusCode)
		_, _ = io.Copy(writer, response.Body)
	}))
	t.Cleanup(upstream.Close)
	server := newHostedIdentityHTTPServer(t, openImpatientInstance(t, fixture.database), upstream.URL, fixture.responseRoot, fundsDependencies(fixture.prices))
	if body := hostedIdentityHTTP(t, server, "contended", "funded prompt", http.StatusOK); body != "funded result" {
		t.Fatalf("result=%q", body)
	}
	if err := <-released; err != nil {
		t.Fatal(err)
	}
	if fixture.calls.Load() != 1 {
		t.Fatalf("contention repeated provider work: %d", fixture.calls.Load())
	}
}

// The tenant capacity admits 48 requests at once.
func TestHostedFundsStayCorrectAtTenantCapacity(t *testing.T) {
	const callers, requestsPerCaller = 48, 3
	database, _, _, prices := newHostedRatingFixture(t)
	seedHostedFunds(t, database, 10000)
	var calls atomic.Int64
	upstream := fundsUpstream(t, &calls)
	server := newHostedIdentityHTTPServer(t, database, upstream.URL, t.TempDir(), fundsDependencies(prices))
	statuses := make(chan string, callers*requestsPerCaller)
	var group sync.WaitGroup
	for caller := range callers {
		group.Go(func() {
			for index := range requestsPerCaller {
				request, err := http.NewRequest(http.MethodPost, server.URL+"/?provider=openai&model=gpt-6.2-sol", strings.NewReader(`{"prompt":"funded prompt"}`))
				if err != nil {
					t.Error(err)
					return
				}
				request.Header.Set("Content-Type", "application/json")
				request.Header.Set(llmproxycontract.HeaderIdempotencyKey, fmt.Sprintf("capacity-%d-%d", caller, index))
				response, err := server.Client().Do(request)
				if err != nil {
					t.Error(err)
					return
				}
				body, err := io.ReadAll(response.Body)
				if err := errors.Join(err, response.Body.Close()); err != nil {
					t.Error(err)
				}
				statuses <- fmt.Sprintf("%d %s", response.StatusCode, strings.TrimSpace(string(body)))
			}
		})
	}
	group.Wait()
	close(statuses)
	for status := range statuses {
		if status != "200 funded result" {
			t.Errorf("request at capacity: %s", status)
		}
	}
	if err := database.reconcileHostedFunds(t.Context(), time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	var held int64
	if err := database.database.Model(&managedFundsReservationRecord{}).Where("state <> ?", fundsReservationSettled).Count(&held).Error; err != nil || held != 0 {
		t.Fatalf("reservations held after the load=%d error=%v", held, err)
	}
	if calls.Load() != callers*requestsPerCaller {
		t.Fatalf("provider calls=%d", calls.Load())
	}
}
