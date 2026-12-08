package proxy

import (
	"bytes"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"go.uber.org/zap"
)

// newPrepaidFailureFixture serves the management API over the journal
// fixture: managed-first holds prepaid openai access from billing-journal.
func newPrepaidFailureFixture(t *testing.T) (*gormManagedTenantDatabase, func(user, method, path, body string, status int) []byte) {
	t.Helper()
	database, _, _ := newJournalTransactionFixture(t)
	service := newInternalManagementService(t, newFakeManagedTenantDatabase(), internalManagementProviderRegistry())
	service.store.database = database
	service.store.prepaid = prepaidOfferings{"openai": {{Model: "gpt-6.2-sol", Operations: []string{ModelOperationText}}}}
	server, cookie := fundsManagementServiceHTTPFixture(t, service)
	exchange := func(user, method, path, body string, status int) []byte {
		t.Helper()
		request, err := http.NewRequest(method, server.URL+managementAPIPath+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		request.AddCookie(cookie(user))
		request.Header.Set("Origin", service.configuration.PublicOrigin)
		request.Header.Set("Content-Type", "application/json")
		if method == http.MethodPost {
			request.Header.Set(managementIdempotencyHeader, "prepaid-failure")
		}
		response, err := server.Client().Do(request)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		payload, err := io.ReadAll(response.Body)
		if err != nil || response.StatusCode != status {
			t.Fatalf("%s %s status=%d want=%d body=%s error=%v", method, path, response.StatusCode, status, payload, err)
		}
		if strings.Contains(string(payload), errInternalTestDatabase.Error()) || strings.Contains(string(payload), "sk-private") {
			t.Fatalf("management response exposed storage details or credentials: %s %s %s", method, path, payload)
		}
		return payload
	}
	return database, exchange
}

const prepaidFailureAccessPath = "/billing-accounts/billing-journal/prepaid-access"

func TestPrepaidAccessStorageFailuresLeaveAccessUnchanged(t *testing.T) {
	for _, scenario := range []struct{ action, operation, table string }{
		{"read", "query", "managed_billing_account_records"},
		{"read", "query", "managed_funds_account_records"},
		{"suspend", "update", "managed_billing_account_records"},
		{"suspend", "create", "managed_funds_account_records"},
	} {
		t.Run(scenario.action+"/"+scenario.operation+"/"+scenario.table, func(t *testing.T) {
			database, exchange := newPrepaidFailureFixture(t)
			before := exchange("owner", http.MethodGet, prepaidFailureAccessPath, "", http.StatusOK)
			registerManagedGORMError(t, database.database, "connection-failure", scenario.operation, scenario.table, errInternalTestDatabase)
			if scenario.action == "read" {
				exchange("owner", http.MethodGet, prepaidFailureAccessPath, "", http.StatusInternalServerError)
			} else {
				exchange("operator", http.MethodPatch, prepaidFailureAccessPath, `{"state":"suspended","revision":1,"reason":"Payment review"}`, http.StatusInternalServerError)
			}
			removeAccountConnectionFailure(t, database.database, scenario.operation)
			if after := exchange("owner", http.MethodGet, prepaidFailureAccessPath, "", http.StatusOK); string(after) != string(before) {
				t.Fatalf("failed request changed prepaid access: %s want %s", after, before)
			}
		})
	}
}

func TestPrepaidAccessSelectionProfileFailuresLeaveTenantUnchanged(t *testing.T) {
	for _, scenario := range []struct{ name, operation, profile string }{
		{"missing profile", "create", ""},
		{"unoffered profile model", "update", "gpt-6-astra"},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			database, exchange := newPrepaidFailureFixture(t)
			exchange("owner", http.MethodDelete, "/tenants/managed-first/connections/openai?clear_defaults=true", "", http.StatusNoContent)
			profile := database.database.Where("tenant_id = ? AND provider_id = ?", "managed-first", "openai")
			var err error
			if scenario.profile == "" {
				err = profile.Delete(&managedProviderProfileRecord{}).Error
			} else {
				err = profile.Model(&managedProviderProfileRecord{}).Update("text_model", scenario.profile).Error
			}
			if err != nil {
				t.Fatal(err)
			}
			before := exchange("owner", http.MethodGet, "/tenants/managed-first", "", http.StatusOK)
			registerManagedGORMError(t, database.database, "connection-failure", scenario.operation, managedProviderProfileTable, errInternalTestDatabase)
			exchange("owner", http.MethodPut, "/tenants/managed-first/connections/openai", `{"kind":"prepaid_access"}`, http.StatusInternalServerError)
			removeAccountConnectionFailure(t, database.database, scenario.operation)
			if after := exchange("owner", http.MethodGet, "/tenants/managed-first", "", http.StatusOK); string(after) != string(before) {
				t.Fatal("failed prepaid selection changed the tenant")
			}
			var grants int64
			if err := database.database.Model(&managedHostedGrantRecord{}).Where("state = ?", hostedGrantActive).Count(&grants).Error; err != nil || grants != 0 {
				t.Fatalf("failed prepaid selection issued grants=%d error=%v", grants, err)
			}
		})
	}
}

func TestPrepaidProviderProfileRejectsUnofferedTextModel(t *testing.T) {
	database, exchange := newPrepaidFailureFixture(t)
	exchange("owner", http.MethodPut, "/tenants/managed-first/provider-profiles/openai", `{"text_model":"gpt-6-astra","system_prompt":"Changed"}`, http.StatusBadRequest)
	var profile managedProviderProfileRecord
	if err := database.database.Where("tenant_id = ? AND provider_id = ?", "managed-first", "openai").First(&profile).Error; err != nil || profile.TextModel != "gpt-6.2-sol" || profile.SystemPrompt != "" {
		t.Fatalf("rejected profile changed the prepaid profile: %+v error=%v", profile, err)
	}
}

func TestPrepaidPlatformConnectionReadFailures(t *testing.T) {
	database, exchange := newPrepaidFailureFixture(t)
	registerManagedGORMError(t, database.database, "connection-failure", "query", "managed_platform_connection_records", errInternalTestDatabase)
	exchange("owner", http.MethodGet, "/tenants/managed-first", "", http.StatusInternalServerError)
	exchange("operator", http.MethodPost, managementPlatformConnectionsPath, `{"name":"Failure test","provider":"anthropic","fields":{"api_key":"sk-private"}}`, http.StatusInternalServerError)
	removeAccountConnectionFailure(t, database.database, "query")
	var connections int64
	if err := database.database.Model(&managedPlatformConnectionRecord{}).Where("provider = ?", "anthropic").Count(&connections).Error; err != nil || connections != 0 {
		t.Fatalf("failed creation stored platform connections=%d error=%v", connections, err)
	}
	exchange("owner", http.MethodGet, "/tenants/managed-first", "", http.StatusOK)
}

// Startup reads each assigned connection with the configured key. Another
// key cannot read the stored credential, so startup stops.
func TestStartupRejectsAssignedConnectionUnderAnotherKey(t *testing.T) {
	_, database, server := newAccountConnectionHTTPFixture(t)
	connection := accountConnectionHTTPExchange(t, server, http.MethodPost, "/connections", `{"name":"Production","provider":"openai","fields":{"api_key":"sk-original"}}`, http.StatusCreated)
	accountConnectionHTTPExchange(t, server, http.MethodPut, "/tenants/managed-first/connections/openai", `{"kind":"account_connection","resource_id":"`+connection["id"].(string)+`"}`, http.StatusOK)
	if err := initializeManagedTenantSchema(database.database, internalManagedProviderKeyCipher(), internalManagementProviderRegistry()); err != nil {
		t.Fatalf("startup with the stored key: %v", err)
	}
	other, err := newManagedProviderKeyCipher(base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{9}, 32)))
	if err != nil {
		t.Fatal(err)
	}
	if err := initializeManagedTenantSchema(database.database, other, internalManagementProviderRegistry()); err == nil || strings.Contains(err.Error(), "sk-original") {
		t.Fatalf("startup under another key error=%v", err)
	}
}

func TestPrepaidAccessSchemaCreationFailureStopsStartup(t *testing.T) {
	database, _, _ := newJournalTransactionFixture(t)
	db := database.database
	if err := db.Migrator().DropTable(&managedPrepaidAccessRevisionRecord{}); err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("CREATE VIEW managed_prepaid_access_revision_records AS SELECT 1 AS billing_account_id").Error; err != nil {
		t.Fatal(err)
	}
	err := initializeReleasedGrantDatabase(database)
	if !errors.Is(err, errManagedTenantSchemaMigration) || !strings.Contains(err.Error(), "operation=create_prepaid_access_schema") {
		t.Fatalf("startup error=%v", err)
	}
}

func TestPrepaidAccessMigrationStorageFailuresStopStartup(t *testing.T) {
	for _, scenario := range []struct{ operation, table, message string }{
		{"query", "managed_journal_request_records", "operation=migrate_prepaid_access read journal"},
		{"query", "managed_platform_connection_records", "operation=migrate_prepaid_access read platform connections"},
		{"query", "managed_hosted_tenant_assignment_records", "operation=migrate_prepaid_access read assignments"},
		{"update", managedTenantTable, "operation=migrate_prepaid_access tenant=managed-first"},
		{"delete", "managed_hosted_creation_records", "operation=migrate_prepaid_access step=0"},
	} {
		t.Run(scenario.operation+"/"+scenario.table, func(t *testing.T) {
			database, _ := newReleasedGrantDatabase(t)
			registerManagedGORMError(t, database.database, "connection-failure", scenario.operation, scenario.table, errInternalTestDatabase)
			err := initializeReleasedGrantDatabase(database)
			removeAccountConnectionFailure(t, database.database, scenario.operation)
			if !errors.Is(err, errManagedTenantSchemaMigration) || !errors.Is(err, errInternalTestDatabase) || !strings.Contains(err.Error(), scenario.message) {
				t.Fatalf("migration error=%v", err)
			}
			var grants []releasedHostedGrantRecord
			if err := database.database.Find(&grants).Error; err != nil || len(grants) != 1 || grants[0].CatalogRevision != "journal-catalog" {
				t.Fatalf("failed migration changed released grants=%+v error=%v", grants, err)
			}
			if err := initializeReleasedGrantDatabase(database); err != nil {
				t.Fatalf("migration after failure: %v", err)
			}
		})
	}
}

func TestHostedDictationWithoutHostedRuntimeIsDenied(t *testing.T) {
	database, _, read := newJournalTransactionFixture(t)
	var calls atomic.Int64
	upstream := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { calls.Add(1) }))
	t.Cleanup(upstream.Close)
	router, service, providers := newHostedIdentityHTTPHandler(t, database, upstream.URL, t.TempDir())
	providers.hostedText = nil
	policy, err := newRequestTimeoutPolicy(30, 30)
	if err != nil {
		t.Fatal(err)
	}
	logger := zap.NewNop().Sugar()
	router.POST(dictatePath, tenantAuthenticatedHandler(newTenantAuthenticator(service.store), logger, requestTimeoutHandler(policy, logger, dictateHandler(providers, service.store.routingDefaults, 32_000_000, service.store, logger))))
	server := httptest.NewServer(router)
	server.Client().Transport = hostedIdentityTransport{next: server.Client().Transport}
	t.Cleanup(server.Close)
	hostedDictationHTTP(t, server, dictatePath, "no-hosted-runtime", "private audio", http.StatusForbidden)
	if requests := read("")["requests"].([]any); len(requests) != 0 || calls.Load() != 0 {
		t.Fatalf("dictation without a hosted runtime admitted requests=%d calls=%d", len(requests), calls.Load())
	}
}
