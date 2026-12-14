package proxy

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/tyemirov/llm-proxy/pkg/llmproxycontract"
	"go.uber.org/zap"
)

var errAssetEdge = errors.New("asset edge failure")

type gatedAssetReader struct {
	reader  *bytes.Reader
	started chan struct{}
	release chan struct{}
	once    sync.Once
}

func (reader *gatedAssetReader) Read(data []byte) (int, error) {
	reader.once.Do(func() { close(reader.started) })
	<-reader.release
	return reader.reader.Read(data)
}

func TestTenantAssetUploadDoesNotBlockExistingAssetResolution(t *testing.T) {
	requestTenant := managedTenantForInternalTest("asset-concurrency", "secret")
	store := newTenantAssetStore(t.TempDir(), 1024, 60)
	existingData := []byte("existing")
	existing, uploadError := store.upload(requestTenant, "image/png", bytes.NewReader(existingData))
	if uploadError != nil {
		t.Fatalf("existing upload: %v", uploadError)
	}

	slowData := []byte("slow upload")
	started := make(chan struct{})
	release := make(chan struct{})
	uploadComplete := make(chan error, 1)
	go func() {
		_, slowUploadError := store.upload(requestTenant, "image/png", &gatedAssetReader{reader: bytes.NewReader(slowData), started: started, release: release})
		uploadComplete <- slowUploadError
	}()
	<-started
	resolveComplete := make(chan error, 1)
	go func() {
		reader, resolveError := store.resolve(t.Context(), requestTenant, existing.AssetID, existing.MIMEType)
		if resolveError == nil {
			resolveError = reader.Close()
		}
		resolveComplete <- resolveError
	}()
	select {
	case resolveError := <-resolveComplete:
		if resolveError != nil {
			close(release)
			t.Fatalf("resolve during upload: %v", resolveError)
		}
	case <-time.After(2 * time.Second):
		close(release)
		t.Fatal("existing asset resolution blocked behind upload stream")
	}
	close(release)
	if slowUploadError := <-uploadComplete; slowUploadError != nil {
		t.Fatalf("slow upload: %v", slowUploadError)
	}
}

func TestTenantAssetStoreRecoversPersistedExpiryState(t *testing.T) {
	requestTenant := managedTenantForInternalTest("asset-recovery", "secret")
	root := t.TempDir()
	now := time.Date(2026, 8, 11, 12, 0, 0, 0, time.UTC)
	store := newTenantAssetStore(root, 1024, 60)
	store.now = func() time.Time { return now }
	data := []byte("recovered")
	upload := func() tenantAssetMetadata {
		t.Helper()
		metadata, uploadError := store.upload(requestTenant, "image/png", bytes.NewReader(data))
		if uploadError != nil {
			t.Fatalf("upload: %v", uploadError)
		}
		return metadata
	}
	available := upload()
	available.ExpiresAt = now.Add(10 * time.Minute)
	if metadataError := store.writeMetadata(available); metadataError != nil {
		t.Fatalf("available metadata: %v", metadataError)
	}
	expired := upload()
	expired.ExpiresAt = now.Add(time.Minute)
	if metadataError := store.writeMetadata(expired); metadataError != nil {
		t.Fatalf("expired metadata: %v", metadataError)
	}
	deleted := upload()
	if deleteError := store.delete(requestTenant, deleted.AssetID); deleteError != nil {
		t.Fatalf("delete: %v", deleteError)
	}
	if directoryError := os.Mkdir(filepath.Join(root, "ignored-directory"), assetDirectoryMode); directoryError != nil {
		t.Fatalf("directory: %v", directoryError)
	}
	if writeError := os.WriteFile(filepath.Join(root, "ignored.txt"), []byte("ignored"), assetFileMode); writeError != nil {
		t.Fatalf("nonmetadata: %v", writeError)
	}
	if writeError := os.WriteFile(filepath.Join(root, "not-an-asset.json"), []byte("ignored"), assetFileMode); writeError != nil {
		t.Fatalf("invalid metadata name: %v", writeError)
	}

	recoveredStore := newTenantAssetStore(root, 1024, 60)
	recoveredStore.now = func() time.Time { return now.Add(2 * time.Minute) }
	reader, resolveError := recoveredStore.resolve(t.Context(), requestTenant, available.AssetID, available.MIMEType)
	if resolveError != nil {
		t.Fatalf("resolve available: %v", resolveError)
	}
	_ = reader.Close()
	if _, statError := os.Stat(recoveredStore.dataPath(expired.AssetID)); !errors.Is(statError, os.ErrNotExist) {
		t.Fatalf("expired data error=%v", statError)
	}
	if _, resolveError := recoveredStore.resolve(t.Context(), requestTenant, expired.AssetID, expired.MIMEType); !errors.Is(resolveError, errAssetExpired) {
		t.Fatalf("expired resolve error=%v", resolveError)
	}
	if _, resolveError := recoveredStore.resolve(t.Context(), requestTenant, deleted.AssetID, deleted.MIMEType); !errors.Is(resolveError, errAssetDeleted) {
		t.Fatalf("deleted resolve error=%v", resolveError)
	}
}

func TestTenantAssetExpirationMaintenanceFailureContracts(t *testing.T) {
	originalCreateTemp := assetCreateTemp
	originalCopy := assetCopy
	originalOpen := assetOpen
	originalRemove := assetRemove
	originalAfterFunc := assetAfterFunc
	timers := make([]*time.Timer, 0)
	reset := func() {
		assetCreateTemp = originalCreateTemp
		assetCopy = originalCopy
		assetOpen = originalOpen
		assetRemove = originalRemove
		assetAfterFunc = originalAfterFunc
	}
	t.Cleanup(func() {
		reset()
		for _, timer := range timers {
			timer.Stop()
		}
	})

	requestTenant := managedTenantForInternalTest("asset-maintenance", "secret")
	now := time.Date(2026, 8, 11, 12, 0, 0, 0, time.UTC)
	assetBytes := []byte("asset-maintenance")
	newStore := func(root string) *tenantAssetStore {
		store := newTenantAssetStore(root, 1024, 3600)
		store.now = func() time.Time { return now }
		return store
	}

	store := newStore(t.TempDir())
	metadata, uploadError := store.upload(requestTenant, "image/png", bytes.NewReader(assetBytes))
	if uploadError != nil {
		t.Fatalf("upload: %v", uploadError)
	}
	assetAfterFunc = func(delay time.Duration, callback func()) *time.Timer {
		if delay != 0 || callback == nil {
			t.Fatalf("past expiration schedule delay=%s callback_nil=%t", delay, callback == nil)
		}
		timer := time.NewTimer(time.Hour)
		timers = append(timers, timer)
		return timer
	}
	pastMetadata := metadata
	pastMetadata.ExpiresAt = now.Add(-time.Second)
	store.scheduleExpirationLocked(pastMetadata)
	assetAfterFunc = originalAfterFunc

	failedStore := newStore(t.TempDir())
	failedStore.cleanupError = errAssetEdge
	failedStore.expireAsset(metadata.AssetID, metadata.ExpiresAt)
	if _, resolveError := failedStore.resolve(t.Context(), requestTenant, metadata.AssetID, "image/png"); !errors.Is(resolveError, errAssetEdge) {
		t.Fatalf("cleanup resolve error=%v", resolveError)
	}
	if deleteError := failedStore.delete(requestTenant, metadata.AssetID); !errors.Is(deleteError, errAssetEdge) {
		t.Fatalf("cleanup delete error=%v", deleteError)
	}

	missingStore := newStore(t.TempDir())
	missingStore.expireAsset("ast_00000000000000000000000000000000", now)

	assetOpen = func(string) (*os.File, error) { return nil, errAssetEdge }
	metadataFailureStore := newStore(t.TempDir())
	metadataFailureStore.expireAsset(metadata.AssetID, metadata.ExpiresAt)
	if !errors.Is(metadataFailureStore.cleanupError, errAssetStore) {
		t.Fatalf("expiration metadata error=%v", metadataFailureStore.cleanupError)
	}
	assetOpen = originalOpen

	store.expireAsset(metadata.AssetID, metadata.ExpiresAt.Add(time.Second))
	store.now = func() time.Time { return metadata.ExpiresAt.Add(time.Second) }
	assetRemove = func(string) error { return errAssetEdge }
	store.expireAsset(metadata.AssetID, metadata.ExpiresAt)
	if !errors.Is(store.cleanupError, errAssetStore) {
		t.Fatalf("expiration remove error=%v", store.cleanupError)
	}
	reset()

	uploadStore := newStore(t.TempDir())
	assetCreateTemp = func(directory string, pattern string) (*os.File, error) {
		uploadStore.cleanupError = errAssetEdge
		return originalCreateTemp(directory, pattern)
	}
	if _, uploadError := uploadStore.upload(requestTenant, "image/png", bytes.NewReader(assetBytes)); !errors.Is(uploadError, errAssetEdge) {
		t.Fatalf("concurrent cleanup upload error=%v", uploadError)
	}
	reset()

	malformedRoot := t.TempDir()
	malformedID := "ast_11111111111111111111111111111111"
	if writeError := os.WriteFile(filepath.Join(malformedRoot, malformedID+".json"), []byte("{"), assetFileMode); writeError != nil {
		t.Fatalf("malformed metadata: %v", writeError)
	}
	malformedStore := newStore(malformedRoot)
	if initializationError := malformedStore.initializeLocked(); !errors.Is(initializationError, errAssetStore) {
		t.Fatalf("malformed initialization error=%v", initializationError)
	}

	reclaimRoot := t.TempDir()
	reclaimStore := newStore(reclaimRoot)
	reclaimMetadata, reclaimUploadError := reclaimStore.upload(requestTenant, "image/png", bytes.NewReader(assetBytes))
	if reclaimUploadError != nil {
		t.Fatalf("reclaim upload: %v", reclaimUploadError)
	}
	recoveredStore := newStore(reclaimRoot)
	recoveredStore.now = func() time.Time { return reclaimMetadata.ExpiresAt.Add(time.Second) }
	assetRemove = func(string) error { return errAssetEdge }
	if initializationError := recoveredStore.initializeLocked(); !errors.Is(initializationError, errAssetStore) {
		t.Fatalf("reclaim initialization error=%v", initializationError)
	}
	reset()

	handlerStore := newStore(t.TempDir())
	request := httptest.NewRequest(http.MethodPost, "/assets", strings.NewReader("x"))
	request.Header.Set("Content-Type", "image/png")
	requestContext, cancelRequest := context.WithCancel(request.Context())
	cancelRequest()
	request = request.WithContext(requestContext)
	response := httptest.NewRecorder()
	ginContext, _ := gin.CreateTestContext(response)
	ginContext.Request = request
	ginContext.Set(contextKeyTenant, requestTenant)
	ginContext.Set(contextKeyRequestTimeoutState, &requestTimeoutState{})
	assetCopy = func(io.Writer, io.Reader) (int64, error) { return 0, errAssetEdge }
	tenantAssetUploadHandler(handlerStore)(ginContext)
	if ginContext.Writer.Status() != statusClientClosedRequest {
		t.Fatalf("cancelled upload status=%d", ginContext.Writer.Status())
	}
}

func TestTenantAssetStoreFailureContracts(t *testing.T) {
	originalMkdirAll := assetMkdirAll
	originalChmod := assetChmod
	originalCreateTemp := assetCreateTemp
	originalCopy := assetCopy
	originalClose := assetClose
	originalRename := assetRename
	originalRemove := assetRemove
	originalOpen := assetOpen
	originalReadDir := assetReadDir
	originalStat := assetStat
	originalWrite := assetWrite
	reset := func() {
		assetMkdirAll = originalMkdirAll
		assetChmod = originalChmod
		assetCreateTemp = originalCreateTemp
		assetCopy = originalCopy
		assetClose = originalClose
		assetRename = originalRename
		assetRemove = originalRemove
		assetOpen = originalOpen
		assetReadDir = originalReadDir
		assetStat = originalStat
		assetWrite = originalWrite
	}
	t.Cleanup(reset)

	requestTenant := managedTenantForInternalTest("asset-edge", "secret")
	assetBytes := []byte("asset-edge-bytes")
	newStore := func() *tenantAssetStore {
		store := newTenantAssetStore(t.TempDir(), int64(len(assetBytes)), 60)
		store.now = func() time.Time { return time.Date(2026, 8, 11, 12, 0, 0, 0, time.UTC) }
		return store
	}
	requireUploadError := func(store *tenantAssetStore, source io.Reader, mimeType string, expected error) {
		t.Helper()
		_, uploadError := store.upload(requestTenant, mimeType, source)
		if !errors.Is(uploadError, expected) {
			t.Fatalf("upload error=%v want=%v", uploadError, expected)
		}
	}

	requireUploadError(newStore(), bytes.NewReader(assetBytes), "text/plain", errAssetInvalid)

	store := newStore()
	assetMkdirAll = func(string, os.FileMode) error { return errAssetEdge }
	requireUploadError(store, bytes.NewReader(assetBytes), "image/png", errAssetStore)
	reset()

	store = newStore()
	assetChmod = func(string, os.FileMode) error { return errAssetEdge }
	requireUploadError(store, bytes.NewReader(assetBytes), "image/png", errAssetStore)
	reset()

	store = newStore()
	assetReadDir = func(string) ([]os.DirEntry, error) { return nil, errAssetEdge }
	requireUploadError(store, bytes.NewReader(assetBytes), "image/png", errAssetStore)
	reset()

	store = newStore()
	assetCreateTemp = func(string, string) (*os.File, error) { return nil, errAssetEdge }
	requireUploadError(store, bytes.NewReader(assetBytes), "image/png", errAssetStore)
	reset()

	store = newStore()
	chmodCalls := 0
	assetChmod = func(path string, mode os.FileMode) error {
		chmodCalls++
		if chmodCalls == 2 {
			return errAssetEdge
		}
		return originalChmod(path, mode)
	}
	requireUploadError(store, bytes.NewReader(assetBytes), "image/png", errAssetStore)
	reset()

	store = newStore()
	assetCopy = func(io.Writer, io.Reader) (int64, error) { return 0, errAssetEdge }
	requireUploadError(store, bytes.NewReader(assetBytes), "image/png", errAssetStore)
	reset()

	store = newStore()
	closeCalls := 0
	assetClose = func(file *os.File) error {
		closeCalls++
		closeError := originalClose(file)
		if closeCalls == 1 {
			return errAssetEdge
		}
		return closeError
	}
	requireUploadError(store, bytes.NewReader(assetBytes), "image/png", errAssetStore)
	reset()

	requireUploadError(newStore(), bytes.NewReader(nil), "image/png", errAssetInvalid)
	tooLargeStore := newStore()
	tooLargeStore.maxAssetBytes--
	requireUploadError(tooLargeStore, bytes.NewReader(assetBytes), "image/png", errAssetTooLarge)

	store = newStore()
	assetRename = func(string, string) error { return errAssetEdge }
	requireUploadError(store, bytes.NewReader(assetBytes), "image/png", errAssetStore)
	reset()

	store = newStore()
	renameCalls := 0
	assetRename = func(oldPath string, newPath string) error {
		renameCalls++
		if renameCalls == 2 {
			return errAssetEdge
		}
		return originalRename(oldPath, newPath)
	}
	requireUploadError(store, bytes.NewReader(assetBytes), "image/png", errAssetStore)
	reset()
}

func TestTenantAssetMetadataAndResolutionFailureContracts(t *testing.T) {
	originalChmod := assetChmod
	originalCreateTemp := assetCreateTemp
	originalCopy := assetCopy
	originalClose := assetClose
	originalRename := assetRename
	originalRemove := assetRemove
	originalOpen := assetOpen
	originalStat := assetStat
	originalSeek := assetSeek
	originalWrite := assetWrite
	reset := func() {
		assetChmod = originalChmod
		assetCreateTemp = originalCreateTemp
		assetCopy = originalCopy
		assetClose = originalClose
		assetRename = originalRename
		assetRemove = originalRemove
		assetOpen = originalOpen
		assetStat = originalStat
		assetSeek = originalSeek
		assetWrite = originalWrite
	}
	t.Cleanup(reset)

	requestTenant := managedTenantForInternalTest("asset-owner", "secret")
	foreignTenant := managedTenantForInternalTest("asset-foreign", "other")
	now := time.Date(2026, 8, 11, 12, 0, 0, 0, time.UTC)
	store := newTenantAssetStore(t.TempDir(), 1024, 60)
	store.now = func() time.Time { return now }
	assetBytes := []byte("resolved-asset")
	metadata, uploadError := store.upload(requestTenant, "image/png", bytes.NewReader(assetBytes))
	if uploadError != nil {
		t.Fatalf("upload: %v", uploadError)
	}
	digest := sha256.Sum256(assetBytes)
	if metadata.ContentSHA256 != hex.EncodeToString(digest[:]) {
		t.Fatalf("content checksum=%q", metadata.ContentSHA256)
	}

	if _, resolveError := store.resolve(t.Context(), requestTenant, "bad", "image/png"); !errors.Is(resolveError, errAssetInvalid) {
		t.Fatalf("invalid resolve error=%v", resolveError)
	}
	if _, resolveError := store.resolve(t.Context(), requestTenant, "ast_00000000000000000000000000000000", "image/png"); !errors.Is(resolveError, errAssetNotFound) {
		t.Fatalf("missing resolve error=%v", resolveError)
	}
	if _, resolveError := store.resolve(t.Context(), foreignTenant, metadata.AssetID, "image/png"); !errors.Is(resolveError, errAssetNotFound) {
		t.Fatalf("foreign resolve error=%v", resolveError)
	}

	metadataPath := store.metadataPath(metadata.AssetID)
	validMetadataBytes, readError := os.ReadFile(metadataPath)
	if readError != nil {
		t.Fatalf("read metadata: %v", readError)
	}
	if writeError := os.WriteFile(metadataPath, []byte("{"), assetFileMode); writeError != nil {
		t.Fatalf("write malformed metadata: %v", writeError)
	}
	if _, resolveError := store.resolve(t.Context(), requestTenant, metadata.AssetID, "image/png"); !errors.Is(resolveError, errAssetStore) {
		t.Fatalf("malformed metadata error=%v", resolveError)
	}
	if writeError := os.WriteFile(metadataPath, append(validMetadataBytes, []byte("{}")...), assetFileMode); writeError != nil {
		t.Fatalf("write trailing metadata: %v", writeError)
	}
	if _, resolveError := store.resolve(t.Context(), requestTenant, metadata.AssetID, "image/png"); !errors.Is(resolveError, errAssetStore) {
		t.Fatalf("trailing metadata error=%v", resolveError)
	}
	invalidMetadata := bytes.Replace(validMetadataBytes, []byte(`"version":2`), []byte(`"version":1`), 1)
	if writeError := os.WriteFile(metadataPath, invalidMetadata, assetFileMode); writeError != nil {
		t.Fatalf("write invalid metadata: %v", writeError)
	}
	if _, resolveError := store.resolve(t.Context(), requestTenant, metadata.AssetID, "image/png"); !errors.Is(resolveError, errAssetStore) {
		t.Fatalf("invalid metadata error=%v", resolveError)
	}
	obsoleteMetadata := bytes.Replace(validMetadataBytes, []byte(`"state":`), []byte(`"sha256":"`+strings.Repeat("0", 64)+`","state":`), 1)
	if writeError := os.WriteFile(metadataPath, obsoleteMetadata, assetFileMode); writeError != nil {
		t.Fatalf("write obsolete metadata: %v", writeError)
	}
	if _, resolveError := store.resolve(t.Context(), requestTenant, metadata.AssetID, "image/png"); !errors.Is(resolveError, errAssetStore) {
		t.Fatalf("obsolete metadata error=%v", resolveError)
	}
	if writeError := os.WriteFile(metadataPath, validMetadataBytes, assetFileMode); writeError != nil {
		t.Fatalf("restore metadata: %v", writeError)
	}

	assetOpen = func(path string) (*os.File, error) {
		if path == metadataPath {
			return nil, errAssetEdge
		}
		return originalOpen(path)
	}
	if _, resolveError := store.resolve(t.Context(), requestTenant, metadata.AssetID, "image/png"); !errors.Is(resolveError, errAssetStore) {
		t.Fatalf("metadata open error=%v", resolveError)
	}
	reset()

	changed := metadata
	changed.State = "processing"
	if metadataError := store.writeMetadata(changed); metadataError != nil {
		t.Fatalf("write state metadata: %v", metadataError)
	}
	if _, resolveError := store.resolve(t.Context(), requestTenant, metadata.AssetID, "image/png"); !errors.Is(resolveError, errAssetStore) {
		t.Fatalf("state error=%v", resolveError)
	}
	if writeError := os.WriteFile(metadataPath, validMetadataBytes, assetFileMode); writeError != nil {
		t.Fatalf("restore metadata: %v", writeError)
	}

	if _, resolveError := store.resolve(t.Context(), requestTenant, metadata.AssetID, "image/jpeg"); !errors.Is(resolveError, errAssetMIMEMismatch) {
		t.Fatalf("MIME error=%v", resolveError)
	}

	dataPath := store.dataPath(metadata.AssetID)
	assetOpen = func(path string) (*os.File, error) {
		if path == dataPath {
			return nil, errAssetEdge
		}
		return originalOpen(path)
	}
	if _, resolveError := store.resolve(t.Context(), requestTenant, metadata.AssetID, "image/png"); !errors.Is(resolveError, errAssetStore) {
		t.Fatalf("data open error=%v", resolveError)
	}
	reset()

	assetStat = func(*os.File) (os.FileInfo, error) { return nil, errAssetEdge }
	if _, resolveError := store.resolve(t.Context(), requestTenant, metadata.AssetID, "image/png"); !errors.Is(resolveError, errAssetStore) {
		t.Fatalf("stat error=%v", resolveError)
	}
	reset()

	assetCopy = func(io.Writer, io.Reader) (int64, error) { return 0, errAssetEdge }
	if _, resolveError := store.resolve(t.Context(), requestTenant, metadata.AssetID, "image/png"); !errors.Is(resolveError, errAssetStore) {
		t.Fatalf("checksum error=%v", resolveError)
	}
	reset()

	if writeError := os.WriteFile(dataPath, []byte("short"), assetFileMode); writeError != nil {
		t.Fatalf("write short data: %v", writeError)
	}
	if _, resolveError := store.resolve(t.Context(), requestTenant, metadata.AssetID, "image/png"); !errors.Is(resolveError, errAssetStore) {
		t.Fatalf("size mismatch error=%v", resolveError)
	}
	alteredBytes := bytes.Repeat([]byte("x"), len(assetBytes))
	if writeError := os.WriteFile(dataPath, alteredBytes, assetFileMode); writeError != nil {
		t.Fatalf("write altered data: %v", writeError)
	}
	if _, resolveError := store.resolve(t.Context(), requestTenant, metadata.AssetID, "image/png"); !errors.Is(resolveError, errAssetStore) {
		t.Fatalf("checksum mismatch error=%v", resolveError)
	}
	if writeError := os.WriteFile(dataPath, assetBytes, assetFileMode); writeError != nil {
		t.Fatalf("restore data: %v", writeError)
	}

	assetSeek = func(*os.File, int64, int) (int64, error) { return 0, errAssetEdge }
	if _, resolveError := store.resolve(t.Context(), requestTenant, metadata.AssetID, "image/png"); !errors.Is(resolveError, errAssetStore) {
		t.Fatalf("seek error=%v", resolveError)
	}
	reset()

	reader, resolveError := store.resolve(t.Context(), requestTenant, metadata.AssetID, "image/png")
	if resolveError != nil {
		t.Fatalf("valid resolve: %v", resolveError)
	}
	if closeError := reader.Close(); closeError != nil {
		t.Fatalf("close resolved asset: %v", closeError)
	}
	expiringMetadata, uploadError := store.upload(requestTenant, "image/png", bytes.NewReader(assetBytes))
	if uploadError != nil {
		t.Fatalf("upload expiring asset: %v", uploadError)
	}
	store.now = func() time.Time { return now.Add(2 * time.Minute) }
	assetRemove = func(string) error { return errAssetEdge }
	if _, resolveError := store.resolve(t.Context(), requestTenant, expiringMetadata.AssetID, "image/png"); !errors.Is(resolveError, errAssetStore) {
		t.Fatalf("expired resolve remove error=%v", resolveError)
	}
	reset()
	store.now = func() time.Time { return now }

	writeMetadata := func(configure func()) {
		t.Helper()
		configure()
		if metadataError := store.writeMetadata(metadata); !errors.Is(metadataError, errAssetStore) {
			t.Fatalf("metadata error=%v", metadataError)
		}
		reset()
	}
	writeMetadata(func() { assetCreateTemp = func(string, string) (*os.File, error) { return nil, errAssetEdge } })
	writeMetadata(func() { assetChmod = func(string, os.FileMode) error { return errAssetEdge } })
	writeMetadata(func() { assetWrite = func(*os.File, []byte) (int, error) { return 0, errAssetEdge } })
	writeMetadata(func() {
		assetClose = func(file *os.File) error {
			_ = originalClose(file)
			return errAssetEdge
		}
	})
	writeMetadata(func() { assetRename = func(string, string) error { return errAssetEdge } })
}

func TestTenantAssetDeletionAndHTTPErrorContracts(t *testing.T) {
	requestTenant := managedTenantForInternalTest("asset-delete", "secret")
	foreignTenant := managedTenantForInternalTest("asset-foreign", "other")
	store := newTenantAssetStore(t.TempDir(), 128, 60)
	now := time.Date(2026, 8, 11, 12, 0, 0, 0, time.UTC)
	store.now = func() time.Time { return now }
	data := []byte("delete-asset")
	upload := func() tenantAssetMetadata {
		metadata, uploadError := store.upload(requestTenant, "image/png", bytes.NewReader(data))
		if uploadError != nil {
			t.Fatalf("upload: %v", uploadError)
		}
		return metadata
	}

	if deleteError := store.delete(requestTenant, "bad"); !errors.Is(deleteError, errAssetNotFound) {
		t.Fatalf("invalid delete error=%v", deleteError)
	}
	if deleteError := store.delete(requestTenant, "ast_00000000000000000000000000000000"); !errors.Is(deleteError, errAssetNotFound) {
		t.Fatalf("missing delete error=%v", deleteError)
	}
	metadata := upload()
	if deleteError := store.delete(foreignTenant, metadata.AssetID); !errors.Is(deleteError, errAssetNotFound) {
		t.Fatalf("foreign delete error=%v", deleteError)
	}
	if deleteError := store.delete(requestTenant, metadata.AssetID); deleteError != nil {
		t.Fatalf("delete: %v", deleteError)
	}
	if deleteError := store.delete(requestTenant, metadata.AssetID); !errors.Is(deleteError, errAssetDeleted) {
		t.Fatalf("second delete error=%v", deleteError)
	}

	originalRemove := assetRemove
	originalWrite := assetWrite
	t.Cleanup(func() {
		assetRemove = originalRemove
		assetWrite = originalWrite
	})
	metadata = upload()
	assetRemove = func(string) error { return errAssetEdge }
	if deleteError := store.delete(requestTenant, metadata.AssetID); !errors.Is(deleteError, errAssetStore) {
		t.Fatalf("remove delete error=%v", deleteError)
	}
	assetRemove = originalRemove

	metadata = upload()
	if deleteError := store.delete(requestTenant, metadata.AssetID); deleteError != nil {
		t.Fatalf("delete before repeated failure: %v", deleteError)
	}
	assetRemove = func(string) error { return errAssetEdge }
	if deleteError := store.delete(requestTenant, metadata.AssetID); !errors.Is(deleteError, errAssetStore) {
		t.Fatalf("repeated delete remove error=%v", deleteError)
	}
	assetRemove = originalRemove

	metadata = upload()
	assetWrite = func(*os.File, []byte) (int, error) { return 0, errAssetEdge }
	if deleteError := store.delete(requestTenant, metadata.AssetID); !errors.Is(deleteError, errAssetStore) {
		t.Fatalf("metadata delete error=%v", deleteError)
	}
	assetWrite = originalWrite

	metadata = upload()
	store.now = func() time.Time { return now.Add(2 * time.Minute) }
	assetRemove = func(string) error { return errAssetEdge }
	if deleteError := store.delete(requestTenant, metadata.AssetID); !errors.Is(deleteError, errAssetStore) {
		t.Fatalf("expired remove error=%v", deleteError)
	}
	assetRemove = originalRemove
	if deleteError := store.delete(requestTenant, metadata.AssetID); !errors.Is(deleteError, errAssetExpired) {
		t.Fatalf("expired delete error=%v", deleteError)
	}

	for _, assetError := range []error{errAssetInvalid, errAssetNotFound, errAssetExpired, errAssetDeleted, errAssetMIMEMismatch, errAssetTooLarge, errAssetStore} {
		response := httptest.NewRecorder()
		ginContext, _ := gin.CreateTestContext(response)
		writeTenantAssetError(ginContext, assetError)
		if response.Code == 0 || !isTenantAssetError(assetError) {
			t.Fatalf("asset error=%v status=%d", assetError, response.Code)
		}
	}
	if isTenantAssetError(errAssetEdge) {
		t.Fatal("unexpected asset error classification")
	}
	if statusCodeForError(errAssetNotFound) != http.StatusNotFound || statusCodeForError(errAssetDeleted) != http.StatusGone {
		t.Fatal("asset status mapping mismatch")
	}

	handlerStore := newTenantAssetStore(t.TempDir(), 4, 60)
	router := gin.New()
	router.Use(func(ginContext *gin.Context) {
		ginContext.Set(contextKeyTenant, requestTenant)
		ginContext.Next()
	})
	timeoutPolicy, timeoutPolicyError := newRequestTimeoutPolicy(5, 5)
	if timeoutPolicyError != nil {
		t.Fatalf("timeout policy: %v", timeoutPolicyError)
	}
	router.POST("/assets", requestTimeoutHandler(timeoutPolicy, nil, tenantAssetUploadHandler(handlerStore)))
	router.DELETE("/assets/:asset_id", tenantAssetDeleteHandler(handlerStore))
	router.GET("/assets/:asset_id/content", tenantAssetContentHandler(handlerStore))
	download, err := handlerStore.upload(requestTenant, messageAudioMIMEMP4, strings.NewReader("aac"))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	cancelled := httptest.NewRecorder()
	router.ServeHTTP(cancelled, httptest.NewRequestWithContext(ctx, http.MethodGet, "/assets/"+download.AssetID+"/content", nil))
	if cancelled.Code != statusClientClosedRequest || cancelled.Body.Len() != 0 {
		t.Fatalf("cancelled download status=%d body=%s", cancelled.Code, cancelled.Body.String())
	}
	contract, err := internalCanonicalOpenAPIContract()
	if err != nil {
		t.Fatal(err)
	}
	if err := contract.ValidateResponse(llmproxycontract.AssetPath+"/{asset_id}/content", http.MethodGet, cancelled.Code, cancelled.Header(), cancelled.Body.Bytes()); err != nil {
		t.Fatal(err)
	}
	tooLargeRequest := httptest.NewRequest(http.MethodPost, "/assets", strings.NewReader("12345"))
	tooLargeRequest.Header.Set("Content-Type", "image/png")
	tooLargeResponse := httptest.NewRecorder()
	router.ServeHTTP(tooLargeResponse, tooLargeRequest)
	if tooLargeResponse.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("upload status=%d", tooLargeResponse.Code)
	}
	invalidRequest := httptest.NewRequest(http.MethodPost, "/assets", strings.NewReader("x"))
	invalidResponse := httptest.NewRecorder()
	router.ServeHTTP(invalidResponse, invalidRequest)
	if invalidResponse.Code != http.StatusBadRequest {
		t.Fatalf("invalid upload status=%d", invalidResponse.Code)
	}
	deleteResponse := httptest.NewRecorder()
	router.ServeHTTP(deleteResponse, httptest.NewRequest(http.MethodDelete, "/assets/bad", nil))
	if deleteResponse.Code != http.StatusNotFound {
		t.Fatalf("invalid delete status=%d", deleteResponse.Code)
	}
}

func TestMediaLimitAndMessageMediaEdgeContracts(t *testing.T) {
	maximumValue := int64(math.MaxInt64)
	overflowCatalog := ModelCatalog{Offerings: []ProviderOffering{{MediaLimits: []CatalogMediaLimit{{ID: CatalogMediaLimitIDInlineRequestBytes, Status: CatalogMediaLimitStatusBounded, Value: &maximumValue}}}}}
	if maximumV2RequestBytes(1, overflowCatalog) != MaxV2RequestBytes || maximumV2RequestBytes(7, ModelCatalog{}) != 7 {
		t.Fatal("v2 request bound mismatch")
	}
	openAIInlineBytes, geminiInlineBytes := int64(512_000_000), int64(20_000_000)
	openAICatalog := ModelCatalog{Offerings: []ProviderOffering{{MediaLimits: []CatalogMediaLimit{{ID: CatalogMediaLimitIDInlineRequestBytes, Status: CatalogMediaLimitStatusBounded, Value: &openAIInlineBytes}}}}}
	geminiCatalog := ModelCatalog{Offerings: []ProviderOffering{{MediaLimits: []CatalogMediaLimit{{ID: CatalogMediaLimitIDInlineRequestBytes, Status: CatalogMediaLimitStatusBounded, Value: &geminiInlineBytes}}}}}
	if maximumV2RequestBytes(DefaultMaxPromptBytes, openAICatalog) != 32*1024*1024 || maximumV2RequestBytes(DefaultMaxPromptBytes, geminiCatalog) != DefaultMaxPromptBytes+geminiInlineBytes {
		t.Fatal("v2 request bound does not cap catalog-derived limits at 32 MiB")
	}
	if configError := validateConfig(Configuration{AssetStorePath: "relative"}); configError == nil {
		t.Fatal("relative asset store path accepted")
	}
	validConfiguration, configError := NewConfiguration(withInternalUpstreamCapacity(t, Configuration{ProviderCatalog: internalCanonicalProviderCatalog(), AssetStorePath: t.TempDir(), Management: ManagedRouterTestManagementConfiguration()}))
	if configError != nil {
		t.Fatal(configError)
	}
	invalidCapacity := validConfiguration
	invalidCapacity.DictatorMediaOperationWorkers = 0
	if configError := validateConfig(invalidCapacity); configError == nil {
		t.Fatal("invalid media operation capacity accepted")
	}
	invalidTiming := validConfiguration
	invalidTiming.MediaOperationClaimRenewalSeconds = invalidTiming.MediaOperationClaimSeconds
	if configError := validateConfig(invalidTiming); configError == nil {
		t.Fatal("invalid media operation timing accepted")
	}
	invalidAdapter := validConfiguration
	invalidAdapter.MediaOperationAdapters = map[string]MediaOperationAdapter{"invalid": nil}
	if configError := validateConfig(invalidAdapter); configError == nil {
		t.Fatal("invalid media operation adapter accepted")
	}
	invalidDeploymentCredential := validConfiguration
	invalidDeploymentCredential.MediaOperationAdapters = map[string]MediaOperationAdapter{
		"video.generate|xai|model": &deploymentMediaOperationAdapter{mediaOperationInternalAdapter: &mediaOperationInternalAdapter{}, credentialReference: " deployment-reference "},
	}
	if configError := validateConfig(invalidDeploymentCredential); configError == nil {
		t.Fatal("invalid deployment credential reference accepted")
	}
	invalidVoiceProvider := validConfiguration
	invalidVoiceProvider.MediaVoiceProviders = map[string]MediaVoiceProvider{" XAI ": nil}
	if configError := validateConfig(invalidVoiceProvider); configError == nil {
		t.Fatal("invalid media voice provider accepted")
	}
	value := int64(1)
	validSource := "https://example.com/limits"
	validDate := "2026-08-11"
	base := CatalogMediaLimit{ID: CatalogMediaLimitIDInlineRequestBytes, MediaType: CatalogMediaLimitTypeAll, Transport: CatalogMediaTransportInline, Status: CatalogMediaLimitStatusBounded, Value: &value, Unit: CatalogMediaLimitUnitBytes, Scope: CatalogMediaLimitScopeRequestEncodedBytes, Source: validSource, LastVerified: validDate}
	if validationError := validateCatalogMediaLimits([]CatalogMediaLimit{base}, nil, openAIResponsesPollableRouteCapabilities, "limits"); validationError == nil {
		t.Fatal("expected limits without inputs rejection")
	}
	invalidLimits := []CatalogMediaLimit{
		{ID: "INVALID", MediaType: "all", Transport: "inline", Status: "bounded", Value: &value, Unit: "bytes", Scope: "request_encoded_bytes", Source: validSource, LastVerified: validDate},
		base,
		{ID: "other", MediaType: "video", Transport: "inline", Status: "bounded", Value: &value, Unit: "bytes", Scope: "request", Source: validSource, LastVerified: validDate},
		{ID: "other", MediaType: "image", Transport: "wire", Status: "bounded", Value: &value, Unit: "bytes", Scope: "request", Source: validSource, LastVerified: validDate},
		{ID: "other", MediaType: "image", Transport: "inline", Status: "bounded", Value: &value, Unit: "items", Scope: "request", Source: validSource, LastVerified: validDate},
		{ID: "other", MediaType: "image", Transport: "inline", Status: "bounded", Value: &value, Unit: "bytes", Scope: "turn", Source: validSource, LastVerified: validDate},
		{ID: "other", MediaType: "image", Transport: "inline", Status: "unbounded", Value: &value, Unit: "bytes", Scope: "request", Source: validSource, LastVerified: validDate},
		{ID: "other", MediaType: "image", Transport: "inline", Status: "invalid", Unit: "bytes", Scope: "request", Source: validSource, LastVerified: validDate},
		{ID: "other", MediaType: "image", Transport: "inline", Status: "bounded", Value: &value, Unit: "bytes", Scope: "request", Source: "http://example.com", LastVerified: validDate},
		{ID: "other", MediaType: "image", Transport: "inline", Status: "bounded", Value: &value, Unit: "bytes", Scope: "request", Source: validSource, LastVerified: "bad"},
	}
	for limitIndex, invalidLimit := range invalidLimits {
		limits := []CatalogMediaLimit{invalidLimit}
		if limitIndex == 1 {
			limits = []CatalogMediaLimit{base, base}
		}
		if validationError := validateCatalogMediaLimits(limits, []string{"image"}, openAIResponsesPollableRouteCapabilities, "limits"); validationError == nil {
			t.Fatalf("invalid limit index=%d accepted", limitIndex)
		}
	}
	if validationError := validateCatalogMediaLimits([]CatalogMediaLimit{base}, []string{"image"}, openAIResponsesPollableRouteCapabilities, "limits"); validationError == nil {
		t.Fatal("expected missing required limit rejection")
	}
	inlineLimit := CatalogMediaLimit{ID: CatalogMediaLimitIDImageInlineBytes, MediaType: "image", Transport: CatalogMediaTransportInline, Status: CatalogMediaLimitStatusUnknown, Unit: CatalogMediaLimitUnitBytes, Scope: CatalogMediaLimitScopeAttachment, Source: validSource, LastVerified: validDate}
	wrongCountScope := CatalogMediaLimit{ID: CatalogMediaLimitIDImageCount, MediaType: "image", Transport: CatalogMediaTransportAny, Status: CatalogMediaLimitStatusUnbounded, Unit: CatalogMediaLimitUnitFiles, Scope: CatalogMediaLimitScopeAttachment, Source: validSource, LastVerified: validDate}
	if validationError := validateCatalogMediaLimits([]CatalogMediaLimit{base, inlineLimit, wrongCountScope}, []string{"image"}, openAIResponsesPollableRouteCapabilities, "limits"); validationError == nil {
		t.Fatal("expected mismatched required limit rejection")
	}
	wrongInlineScope := inlineLimit
	wrongInlineScope.Scope = CatalogMediaLimitScopeRequest
	validCount := wrongCountScope
	validCount.Scope = CatalogMediaLimitScopeRequest
	if validationError := validateCatalogMediaLimits([]CatalogMediaLimit{base, wrongInlineScope, validCount}, []string{"image"}, openAIResponsesPollableRouteCapabilities, "limits"); validationError == nil {
		t.Fatal("expected request-scoped inline attachment limit rejection")
	}
	fileLimit := CatalogMediaLimit{ID: CatalogMediaLimitIDImageFileBytes, MediaType: "image", Transport: CatalogMediaTransportFile, Status: CatalogMediaLimitStatusBounded, Value: &value, Unit: CatalogMediaLimitUnitBytes, Scope: CatalogMediaLimitScopeAttachment, Source: validSource, LastVerified: validDate}
	if validationError := validateCatalogMediaLimits([]CatalogMediaLimit{base, fileLimit, validCount}, []string{"image"}, openAIResponsesPollableRouteCapabilities, "limits"); validationError == nil {
		t.Fatal("expected inline adapter file-only limit rejection")
	}
	if validationError := validateCatalogMediaLimits([]CatalogMediaLimit{base, inlineLimit, validCount}, []string{"image"}, geminiInteractionsPollableRouteCapabilities, "limits"); validationError == nil {
		t.Fatal("expected Gemini missing file limit rejection")
	}

	assetID := " ast_0123456789abcdef0123456789abcdef"
	if _, mediaError := newMessageMedia(t.Context(), chatMessageAttachmentPayload{Type: "image", MIMEType: "image/png", AssetID: &assetID}, tenant{}, newTenantAssetStore(t.TempDir(), 10, 60)); mediaError == nil {
		t.Fatal("expected noncanonical asset id rejection")
	}
	dataFile, fileError := os.CreateTemp(t.TempDir(), "closed-asset")
	if fileError != nil {
		t.Fatalf("create asset file: %v", fileError)
	}
	_ = dataFile.Close()
	media := messageMedia{asset: &tenantAssetReader{file: dataFile}, sizeBytes: 1}
	if _, readerError := media.reader(); readerError == nil {
		t.Fatal("expected closed asset reader rejection")
	}
	if _, bytesError := media.bytes(); bytesError == nil {
		t.Fatal("expected closed asset byte rejection")
	}
	shortFile, shortError := os.CreateTemp(t.TempDir(), "short-asset")
	if shortError != nil {
		t.Fatalf("create short asset: %v", shortError)
	}
	defer shortFile.Close()
	media = messageMedia{asset: &tenantAssetReader{file: shortFile}, sizeBytes: 1}
	if _, bytesError := media.bytes(); bytesError == nil {
		t.Fatal("expected short asset byte rejection")
	}
}

func TestTenantAssetMetadataAndReferenceFailureContracts(t *testing.T) {
	requestTenant := managedTenantForInternalTest("asset-metadata-edge", "secret")
	store := newTenantAssetStore(t.TempDir(), 1024, 60)
	store.activeReference = func(string, string) (bool, error) { return false, errAssetEdge }
	if deleteError := store.delete(requestTenant, "ast_00000000000000000000000000000000"); !errors.Is(deleteError, errAssetStore) {
		t.Fatalf("reference error=%v", deleteError)
	}
	store.activeReference = nil
	if _, metadataError := store.metadata(requestTenant, "invalid"); !errors.Is(metadataError, errAssetNotFound) {
		t.Fatalf("invalid metadata error=%v", metadataError)
	}
	if _, metadataError := store.metadataLocked(requestTenant, "invalid"); !errors.Is(metadataError, errAssetNotFound) {
		t.Fatalf("invalid locked metadata error=%v", metadataError)
	}
	failedStore := newTenantAssetStore(t.TempDir(), 1024, 60)
	failedStore.cleanupError = errAssetEdge
	if _, metadataError := failedStore.metadata(requestTenant, "ast_00000000000000000000000000000000"); !errors.Is(metadataError, errAssetEdge) {
		t.Fatalf("initialization metadata error=%v", metadataError)
	}
	metadata, uploadError := store.upload(requestTenant, "image/png", bytes.NewReader([]byte("asset")))
	if uploadError != nil {
		t.Fatal(uploadError)
	}
	foreignTenant := managedTenantForInternalTest("asset-metadata-foreign", "secret")
	if _, metadataError := store.metadata(foreignTenant, metadata.AssetID); !errors.Is(metadataError, errAssetNotFound) {
		t.Fatalf("foreign metadata error=%v", metadataError)
	}
	deleted := metadata
	deletedAt := metadata.CreatedAt
	deleted.State = assetStateDeleted
	deleted.DeletedAt = &deletedAt
	if metadataError := store.writeMetadata(deleted); metadataError != nil {
		t.Fatal(metadataError)
	}
	if _, metadataError := store.metadata(requestTenant, metadata.AssetID); !errors.Is(metadataError, errAssetDeleted) {
		t.Fatalf("deleted metadata error=%v", metadataError)
	}
	if metadataError := store.writeMetadata(metadata); metadataError != nil {
		t.Fatal(metadataError)
	}
	store.now = func() time.Time { return metadata.ExpiresAt.Add(time.Second) }
	if _, metadataError := store.metadata(requestTenant, metadata.AssetID); !errors.Is(metadataError, errAssetExpired) {
		t.Fatalf("expired metadata error=%v", metadataError)
	}

	for _, handler := range []gin.HandlerFunc{tenantAssetMetadataHandler(store), tenantAssetContentHandler(store)} {
		response := httptest.NewRecorder()
		ginContext, _ := gin.CreateTestContext(response)
		ginContext.Request = httptest.NewRequest(http.MethodGet, "/", nil)
		ginContext.Set(contextKeyTenant, requestTenant)
		ginContext.Params = gin.Params{{Key: "asset_id", Value: "invalid"}}
		handler(ginContext)
		if response.Code != http.StatusNotFound {
			t.Fatalf("metadata handler status=%d", response.Code)
		}
	}
	contentStore := newTenantAssetStore(t.TempDir(), 1024, 60)
	content, uploadError := contentStore.upload(requestTenant, "image/png", bytes.NewReader([]byte("asset")))
	if uploadError != nil {
		t.Fatal(uploadError)
	}
	if removeError := os.Remove(contentStore.dataPath(content.AssetID)); removeError != nil {
		t.Fatal(removeError)
	}
	response := httptest.NewRecorder()
	ginContext, _ := gin.CreateTestContext(response)
	ginContext.Request = httptest.NewRequest(http.MethodGet, "/", nil)
	ginContext.Set(contextKeyTenant, requestTenant)
	ginContext.Params = gin.Params{{Key: "asset_id", Value: content.AssetID}}
	tenantAssetContentHandler(contentStore)(ginContext)
	if response.Code != http.StatusInternalServerError {
		t.Fatalf("content handler status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestMediaTenantAuthenticationReportsCancelledLookup(t *testing.T) {
	database := newFakeManagedTenantDatabase()
	database.tenantBySecretDigestErrors = []error{context.Canceled}
	managedTenants := newManagedTenantStoreWithDatabase(database)
	authenticator := newTenantAuthenticator(managedTenants)
	request := httptest.NewRequest(http.MethodGet, "/model/v1/assets", nil)
	request.Header.Set("Authorization", "Bearer missing")
	requestContext, cancelRequest := context.WithCancel(request.Context())
	cancelRequest()
	request = request.WithContext(requestContext)
	response := httptest.NewRecorder()
	ginContext, _ := gin.CreateTestContext(response)
	ginContext.Request = request
	ginContext.Request = ginContext.Request.WithContext(requestContextWithIdentifier(ginContext.Request.Context(), "cancelled-authentication"))
	mediaTenantAuthenticatedHandler(authenticator, zap.NewNop().Sugar(), func(ginContext *gin.Context) { ginContext.Status(http.StatusOK) })(ginContext)
	if ginContext.Writer.Status() != statusClientClosedRequest {
		t.Fatalf("status=%d", ginContext.Writer.Status())
	}
}

func TestV2RouteMIMERejectionClosesTheResolvedAsset(t *testing.T) {
	requestTenant := tenant{
		identifier: tenantID("media-owner"),
		providerSettings: map[providerID]managedProviderSettings{
			providerID(ProviderNameXAI): internalManagedProviderSettings("xai-test-key", "", ModelNameGrok43, ""),
		},
	}
	assetStore := newTenantAssetStore(t.TempDir(), 1024, 60)
	mediaBytes := []byte("webp-asset")
	assetMetadata, uploadError := assetStore.upload(requestTenant, messageImageMIMEWebP, bytes.NewReader(mediaBytes))
	if uploadError != nil {
		t.Fatalf("upload asset: %v", uploadError)
	}

	previousAssetOpen := assetOpen
	var openedAsset *os.File
	assetOpen = func(path string) (*os.File, error) {
		file, openError := previousAssetOpen(path)
		openedAsset = file
		return file, openError
	}
	t.Cleanup(func() { assetOpen = previousAssetOpen })

	providers := newProviderRegistry(Configuration{ProviderCatalog: internalCanonicalProviderCatalog()})
	validator := newModelValidator(providers.forTenant(requestTenant))
	attachmentBytes, _ := json.Marshal([]chatMessageAttachmentPayload{{
		Type: string(messageMediaTypeImage), MIMEType: messageImageMIMEWebP,
		AssetID: &assetMetadata.AssetID,
	}})
	messages := []chatV2MessagePayload{{Role: string(chatRoleUser), Content: "inspect", Attachments: attachmentBytes}}
	payload := chatV2RequestPayload{Messages: &messages, Model: ModelNameGrok45}
	response := httptest.NewRecorder()
	ginContext, _ := gin.CreateTestContext(response)
	ginContext.Set(contextKeyRequestTimeoutState, &requestTimeoutState{budget: newRequestTimeoutBudget(10)})
	request := httptest.NewRequest(http.MethodPost, "/v2?provider="+ProviderNameXAI, nil)
	ginContext.Request = request.WithContext(requestContextWithTelemetry(request.Context(), newRequestTelemetry("route-mime", "/v2")))
	_, accepted := chatRequestFromV2Payload(
		ginContext,
		payload,
		textRequestDefaults{provider: ProviderNameXAI, model: ModelNameGrok45},
		validator,
		requestTenant,
		assetStore,
	)
	if accepted || response.Code != http.StatusBadRequest || openedAsset == nil {
		t.Fatalf("accepted=%v status=%d opened=%v body=%q", accepted, response.Code, openedAsset != nil, response.Body.String())
	}
	if _, statError := openedAsset.Stat(); statError == nil {
		t.Fatal("route MIME rejection left the asset reader open")
	}
}
