package proxy

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

// healthLogCore returns the current state of a log destination from Sync.
type healthLogCore struct {
	zapcore.Core
	failure *atomic.Pointer[error]
}

func (core healthLogCore) With(fields []zap.Field) zapcore.Core {
	return healthLogCore{core.Core.With(fields), core.failure}
}

func (core healthLogCore) Sync() error {
	if failure := core.failure.Load(); failure != nil {
		return *failure
	}
	return nil
}

func TestPublicHealthChecksDatastoreAndLogOutputWithoutUsage(t *testing.T) {
	management := ManagementConfiguration{
		TAuthURL: "http://localhost", ProxyOrigin: "http://localhost",
		PublicOrigin: "http://localhost", UIOrigins: []string{"http://localhost"},
		TAuthTenantID: "health-test", JWTSigningKey: "health-signing-key",
		JWTIssuer: DefaultManagementJWTIssuer, SessionCookieName: "health-session",
		DatabasePath:             filepath.Join(t.TempDir(), "management.sqlite"),
		ProviderKeyEncryptionKey: testManagedProviderKeyEncryptionKey, UsageQueueSize: 1,
	}
	validator, err := newManagementSessionValidator(management)
	if err != nil {
		t.Fatal(err)
	}
	policy, err := newRequestTimeoutPolicy(5, 5)
	if err != nil {
		t.Fatal(err)
	}
	models := internalManagedUsageWriterProviderModels()
	config := Configuration{
		Management: management, UpstreamCapacity: testUpstreamCapacity(1, 1), MaxPromptBytes: 1024,
		Endpoints: NewEndpoints(), ProviderCatalog: internalTestProviderCatalog(models),
		ModelCatalog: models, LogLevel: LogLevelInfo, AssetStorePath: t.TempDir(),
		upstreamRateLimits:         upstreamRateLimits{rules: map[string]upstreamRateLimitRule{}},
		managementSessionValidator: validator, requestTimeoutPolicy: policy,
	}
	config.ApplyTunables()
	config.validated = true
	config.requestMemoryGuard = newRequestMemoryGuard(DefaultRequestMemoryBudgetBytes, requestMemoryAdmissionWait)
	invalidConfig := config
	invalidConfig.Management.TAuthURL = ""
	if _, err := buildRouterWithStoreForTest(t, invalidConfig, zap.NewNop().Sugar(), newManagedTenantStore); err == nil || !strings.Contains(err.Error(), "mcp.configure") {
		t.Fatalf("invalid OAuth startup error=%v", err)
	}
	core, logs := observer.New(zap.InfoLevel)
	var logFailure atomic.Pointer[error]
	var store *managedTenantStore
	router, err := buildRouterWithStoreForTest(t, config, zap.New(healthLogCore{core, &logFailure}).Sugar(), func(configuration ManagementConfiguration, providers *providerRegistry) (*managedTenantStore, error) {
		var openError error
		store, openError = newManagedTenantStore(configuration, providers)
		return store, openError
	})
	if err != nil {
		t.Fatal(err)
	}
	listener := httptest.NewServer(router)
	defer listener.Close()
	logs.TakeAll()
	check := func(status int, body string) {
		response, requestError := listener.Client().Get(listener.URL + healthPath)
		if requestError != nil {
			t.Fatal(requestError)
		}
		defer response.Body.Close()
		payload, readError := io.ReadAll(response.Body)
		if readError != nil {
			t.Fatal(readError)
		}
		if response.StatusCode != status || response.Header.Get("Cache-Control") != "no-store" || strings.TrimSpace(string(payload)) != body {
			t.Fatalf("health response=%d headers=%v body=%s", response.StatusCode, response.Header, payload)
		}
	}
	check(http.StatusOK, `{"status":"ok"}`)
	if logs.Len() != 0 {
		t.Fatalf("successful probe logs: %+v", logs.All())
	}
	blocked := errors.New("log destination is blocked")
	logFailure.Store(&blocked)
	check(http.StatusServiceUnavailable, `{"reason":"log_output","status":"unavailable"}`)
	if failed := logs.FilterMessage("health probe failed").FilterField(zap.String("reason", healthReasonLogOutput)); failed.Len() != 1 {
		t.Fatalf("missing log output evidence: %+v", logs.All())
	}
	logFailure.Store(nil)
	check(http.StatusOK, `{"status":"ok"}`)
	database := store.database.(*gormManagedTenantDatabase).database
	var count int64
	if err := database.Model(&managedUsageEventRecord{}).Count(&count).Error; err != nil || count != 0 {
		t.Fatalf("probe created usage: count=%d error=%v", count, err)
	}
	connection, err := database.DB()
	if err != nil {
		t.Fatal(err)
	}
	if err := connection.Close(); err != nil {
		t.Fatal(err)
	}
	check(http.StatusServiceUnavailable, `{"reason":"database","status":"unavailable"}`)
	if logs.FilterMessage("health probe failed").FilterField(zap.String("reason", healthReasonDatabase)).Len() != 1 {
		t.Fatal("missing failed probe evidence")
	}
}
