package proxy_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/tyemirov/llm-proxy/internal/proxy"
	"github.com/tyemirov/llm-proxy/internal/testfixtures"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

const (
	authorityConnectionsPath = "/platform-connections"
	authorityGrantsPath      = "/hosted-access-grants"
	authorityConnectionBody  = `{"name":"Authority provider","provider":"openai","fields":{"api_key":"sk-user-openai"}}`
	// Each provider has one platform connection, so new connections name another provider.
	authorityAdditionalConnectionBody = `{"name":"Additional provider","provider":"anthropic","fields":{"api_key":"sk-user-anthropic"}}`
	authorityRotationBody             = `{"name":"Rotated authority","provider":"openai","version":1,"fields":{"api_key":"sk-user-rotated"}}`
	authoritySuspensionBody           = `{"state":"suspended","revision":1,"reason":"Operator review"}`
	authorityHostedStoreFailure       = `{"error":{"code":"hosted_access_store_failed"}}`
	authorityConnectionStoreFailure   = `{"error":{"code":"managed_connection_store_failed"}}`
)

type authorityRecoveryFixture struct {
	server        *httptest.Server
	database      *gorm.DB
	databasePath  string
	configuration proxy.Configuration
	operator      *http.Cookie
	owner         *http.Cookie
	tenant        string
	account       string
	connection    string
	grant         string
}

func newAuthorityRecoveryFixture(t *testing.T) authorityRecoveryFixture {
	t.Helper()
	catalog := testfixtures.ProviderCatalog(t)
	configuration := withHostedTextOfferings(proxy.Configuration{ProviderCatalog: catalog}, proxy.ProviderNameOpenAI, "gpt-6-astra")
	databasePath := filepath.Join(t.TempDir(), "authority.db")
	router := newManagementRouterWithDatabasePath(t, configuration, databasePath)
	server := httptest.NewServer(router)
	t.Cleanup(server.Close)
	operator := managementSessionCookieWithEmail(t, "authority-operator", testManagementAdminEmail)
	owner := managementSessionCookie(t, "authority-owner")
	tenant := requestManagementAccount(t, router, owner).Tenants[0].ID
	account := hostedResourceID(t, requireHostedHTTP(t, server, owner, http.MethodPost, "/billing-accounts", `{"currency":"USD"}`, "billing", http.StatusCreated))
	connection := hostedResourceID(t, requireHostedHTTP(t, server, operator, http.MethodPost, authorityConnectionsPath, authorityConnectionBody, "platform", http.StatusCreated))
	grant := selectPrepaidAccess(t, server, owner, tenant, proxy.ProviderNameOpenAI)
	return authorityRecoveryFixture{server, openManagedFixtureDatabase(t, databasePath), databasePath, configuration, operator, owner, tenant, account, connection, grant}
}

func (fixture authorityRecoveryFixture) assignmentPath() string {
	return "/tenants/" + fixture.tenant + "/connections/openai"
}

func (fixture authorityRecoveryFixture) prepaidAccessPath() string {
	return "/billing-accounts/" + fixture.account + "/prepaid-access"
}

// restart replaces the fixture server with a new server on the same database.
func (fixture *authorityRecoveryFixture) restart(t *testing.T) {
	t.Helper()
	fixture.server.Close()
	fixture.server = httptest.NewServer(newManagementRouterWithDatabasePath(t, fixture.configuration, fixture.databasePath))
	t.Cleanup(fixture.server.Close)
}

func (fixture authorityRecoveryFixture) publicSnapshot(t *testing.T) map[string]string {
	t.Helper()
	result := make(map[string]string)
	for _, path := range []string{authorityConnectionsPath, authorityConnectionsPath + "/" + fixture.connection, authorityGrantsPath, authorityGrantsPath + "/" + fixture.grant, authorityGrantsPath + "/" + fixture.grant + "/revisions", fixture.prepaidAccessPath()} {
		result[path] = string(requireHostedHTTP(t, fixture.server, fixture.operator, http.MethodGet, path, "", "", http.StatusOK).body)
	}
	result["assignments"] = string(requireHostedHTTP(t, fixture.server, fixture.owner, http.MethodGet, "/tenants/"+fixture.tenant+"/connections", "", "", http.StatusOK).body)
	return result
}

func (fixture authorityRecoveryFixture) recordCounts(t *testing.T) map[string]int64 {
	t.Helper()
	counts := make(map[string]int64)
	for _, table := range []string{"managed_hosted_creation_records", "managed_platform_connection_records", "managed_platform_credential_records", "managed_hosted_grant_records", "managed_hosted_grant_revision_records", "managed_hosted_tenant_assignment_records", "managed_funds_account_records", "managed_prepaid_access_revision_records"} {
		var count int64
		if err := fixture.database.Table(table).Count(&count).Error; err != nil {
			t.Fatal(err)
		}
		counts[table] = count
	}
	return counts
}

// detach removes the fixture's prepaid assignment and revokes its grant.
func (fixture authorityRecoveryFixture) detach(t *testing.T) {
	t.Helper()
	requireHostedHTTP(t, fixture.server, fixture.owner, http.MethodDelete, fixture.assignmentPath()+"?clear_defaults=true", "", "", http.StatusNoContent)
}

func TestHostedAuthorityWritesRollbackAndRecover(t *testing.T) {
	for _, scenario := range []struct{ name, operation, statement string }{
		{"connection-receipt", "create-connection", "BEFORE INSERT ON managed_hosted_creation_records"},
		{"connection-resource", "create-connection", "BEFORE INSERT ON managed_platform_connection_records"},
		{"connection-credential", "create-connection", "BEFORE INSERT ON managed_platform_credential_records"},
		{"selection-grant", "select", "BEFORE INSERT ON managed_hosted_grant_records"},
		{"selection-audit", "select", "BEFORE INSERT ON managed_hosted_grant_revision_records"},
		{"selection-assignment", "select", "BEFORE INSERT ON managed_hosted_tenant_assignment_records"},
		{"rotation-resource", "rotate", "BEFORE UPDATE ON managed_platform_connection_records"},
		{"rotation-credential", "rotate", "BEFORE INSERT ON managed_platform_credential_records"},
		{"revocation-resource", "detach", "BEFORE UPDATE ON managed_hosted_grant_records"},
		{"revocation-audit", "detach", "BEFORE INSERT ON managed_hosted_grant_revision_records"},
		{"suspension-account", "suspend", "BEFORE UPDATE ON managed_funds_account_records"},
		{"suspension-audit", "suspend", "BEFORE INSERT ON managed_prepaid_access_revision_records"},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			fixture := newAuthorityRecoveryFixture(t)
			cookie, failure := fixture.operator, authorityHostedStoreFailure
			method, path, body, key, status, replayed := http.MethodPost, authorityConnectionsPath, authorityAdditionalConnectionBody, "recover-creation", http.StatusCreated, http.StatusCreated
			switch scenario.operation {
			case "select":
				fixture.detach(t)
				cookie, failure = fixture.owner, authorityConnectionStoreFailure
				method, path, body, key, status, replayed = http.MethodPut, fixture.assignmentPath(), prepaidAccessIntent, "", http.StatusOK, http.StatusOK
			case "detach":
				cookie, failure = fixture.owner, authorityConnectionStoreFailure
				method, path, body, key, status, replayed = http.MethodDelete, fixture.assignmentPath()+"?clear_defaults=true", "", "", http.StatusNoContent, http.StatusNoContent
			case "rotate":
				method, path, body, key, status, replayed = http.MethodPut, authorityConnectionsPath+"/"+fixture.connection, authorityRotationBody, "", http.StatusOK, http.StatusConflict
			case "suspend":
				method, path, body, key, status, replayed = http.MethodPatch, fixture.prepaidAccessPath(), authoritySuspensionBody, "", http.StatusOK, http.StatusConflict
			}
			before, counts := fixture.publicSnapshot(t), fixture.recordCounts(t)
			if err := fixture.database.Exec("CREATE TRIGGER reject_authority_write " + scenario.statement + " BEGIN SELECT RAISE(ABORT, 'controlled_private_authority_failure'); END").Error; err != nil {
				t.Fatal(err)
			}
			response := requireHostedHTTP(t, fixture.server, cookie, method, path, body, key, http.StatusInternalServerError)
			if strings.TrimSpace(string(response.body)) != failure {
				t.Fatalf("write failure exposed partial or private data: %s", response.body)
			}
			if !reflect.DeepEqual(before, fixture.publicSnapshot(t)) || !reflect.DeepEqual(counts, fixture.recordCounts(t)) {
				t.Fatal("failed authority write committed partial resources")
			}
			if err := fixture.database.Exec("DROP TRIGGER reject_authority_write").Error; err != nil {
				t.Fatal(err)
			}
			fixture.restart(t)
			accepted := requireHostedHTTP(t, fixture.server, cookie, method, path, body, key, status)
			if strings.Contains(string(accepted.body), "sk-user-") {
				t.Fatal("authority recovery exposed credentials")
			}
			after, recoveredCounts := fixture.publicSnapshot(t), fixture.recordCounts(t)
			if reflect.DeepEqual(before, after) {
				t.Fatal("authority recovery did not apply the requested change")
			}
			replay := requireHostedHTTP(t, fixture.server, cookie, method, path, body, key, replayed)
			if method == http.MethodPost && string(accepted.body) != string(replay.body) {
				t.Fatal("creation recovery changed the retained response")
			}
			if !reflect.DeepEqual(after, fixture.publicSnapshot(t)) || !reflect.DeepEqual(recoveredCounts, fixture.recordCounts(t)) {
				t.Fatal("authority replay created another effect")
			}
		})
	}
}

func TestHostedAuthorityUnavailableTablesNeverReturnPartialResources(t *testing.T) {
	fixture := newAuthorityRecoveryFixture(t)
	// Scenarios after the first detached one run without a prepaid assignment.
	for _, scenario := range []struct {
		name, method, path, body, key, table string
		owner, detached                      bool
	}{
		{"connection-list", http.MethodGet, authorityConnectionsPath, "", "", "managed_platform_connection_records", false, false},
		{"connection-read", http.MethodGet, authorityConnectionsPath + "/" + fixture.connection, "", "", "managed_platform_connection_records", false, false},
		{"connection-replay", http.MethodPost, authorityConnectionsPath, authorityConnectionBody, "platform", "managed_hosted_creation_records", false, false},
		{"connection-rotation", http.MethodPut, authorityConnectionsPath + "/" + fixture.connection, authorityRotationBody, "", "managed_platform_connection_records", false, false},
		{"grant-list", http.MethodGet, authorityGrantsPath, "", "", "managed_hosted_grant_records", false, false},
		{"grant-read", http.MethodGet, authorityGrantsPath + "/" + fixture.grant, "", "", "managed_hosted_grant_records", false, false},
		{"grant-revisions", http.MethodGet, authorityGrantsPath + "/" + fixture.grant + "/revisions", "", "", "managed_hosted_grant_revision_records", false, false},
		{"grant-revision-owner", http.MethodGet, authorityGrantsPath + "/" + fixture.grant + "/revisions", "", "", "managed_hosted_grant_records", false, false},
		{"prepaid-access-read", http.MethodGet, fixture.prepaidAccessPath(), "", "", "managed_prepaid_access_revision_records", false, false},
		{"prepaid-access-change", http.MethodPatch, fixture.prepaidAccessPath(), authoritySuspensionBody, "", "managed_prepaid_access_revision_records", false, false},
		{"revocation-grant", http.MethodDelete, fixture.assignmentPath() + "?clear_defaults=true", "", "", "managed_hosted_grant_records", true, false},
		{"selection-assignment", http.MethodPut, fixture.assignmentPath(), prepaidAccessIntent, "", "managed_hosted_tenant_assignment_records", true, true},
		{"selection-connection", http.MethodPut, fixture.assignmentPath(), prepaidAccessIntent, "", "managed_platform_connection_records", true, true},
		{"selection-owner", http.MethodPut, fixture.assignmentPath(), prepaidAccessIntent, "", "managed_billing_account_records", true, true},
		{"selection-grant", http.MethodPut, fixture.assignmentPath(), prepaidAccessIntent, "", "managed_hosted_grant_records", true, true},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			if scenario.detached {
				fixture.detach(t)
			}
			cookie, failure := fixture.operator, authorityHostedStoreFailure
			if scenario.owner {
				cookie, failure = fixture.owner, authorityConnectionStoreFailure
			}
			before, counts := fixture.publicSnapshot(t), fixture.recordCounts(t)
			if err := fixture.database.Exec("ALTER TABLE " + scenario.table + " RENAME TO unavailable_authority_table").Error; err != nil {
				t.Fatal(err)
			}
			response := requireHostedHTTP(t, fixture.server, cookie, scenario.method, scenario.path, scenario.body, scenario.key, http.StatusInternalServerError)
			if err := fixture.database.Exec("ALTER TABLE unavailable_authority_table RENAME TO " + scenario.table).Error; err != nil {
				t.Fatal(err)
			}
			if strings.TrimSpace(string(response.body)) != failure {
				t.Fatalf("unavailable authority read exposed private or partial data: %s", response.body)
			}
			if !reflect.DeepEqual(before, fixture.publicSnapshot(t)) || !reflect.DeepEqual(counts, fixture.recordCounts(t)) {
				t.Fatal("unavailable authority resource changed accepted state")
			}
		})
	}
}

func TestHostedAuthorityRejectsInvalidRequestsWithoutEffects(t *testing.T) {
	fixture := newAuthorityRecoveryFixture(t)
	for _, scenario := range []struct {
		name, method, path, body, key string
		owner                         bool
	}{
		{"connection-json", http.MethodPost, authorityConnectionsPath, `{`, "invalid", false},
		{"connection-name", http.MethodPost, authorityConnectionsPath, strings.Replace(authorityAdditionalConnectionBody, "Additional provider", " ", 1), "invalid", false},
		{"connection-provider", http.MethodPost, authorityConnectionsPath, strings.Replace(authorityAdditionalConnectionBody, `"anthropic"`, `"unknown"`, 1), "invalid", false},
		{"connection-fields", http.MethodPost, authorityConnectionsPath, strings.Replace(authorityAdditionalConnectionBody, `"api_key"`, `"unknown_field"`, 1), "invalid", false},
		{"connection-version", http.MethodPost, authorityConnectionsPath, authorityRotationBody, "invalid", false},
		{"connection-key", http.MethodPost, authorityConnectionsPath, authorityAdditionalConnectionBody, "", false},
		{"rotation-json", http.MethodPut, authorityConnectionsPath + "/" + fixture.connection, `{`, "", false},
		{"selection-json", http.MethodPut, fixture.assignmentPath(), `{`, "", true},
		{"selection-resource", http.MethodPut, fixture.assignmentPath(), `{"kind":"prepaid_access","resource_id":"` + fixture.grant + `"}`, "", true},
		{"selection-kind", http.MethodPut, fixture.assignmentPath(), `{"kind":"hosted_access_grant","resource_id":"` + fixture.grant + `"}`, "", true},
		{"prepaid-access-json", http.MethodPatch, fixture.prepaidAccessPath(), `{`, "", false},
		{"prepaid-access-state", http.MethodPatch, fixture.prepaidAccessPath(), strings.Replace(authoritySuspensionBody, "suspended", "revoked", 1), "", false},
		{"prepaid-access-revision", http.MethodPatch, fixture.prepaidAccessPath(), strings.Replace(authoritySuspensionBody, `"revision":1`, `"revision":0`, 1), "", false},
		{"prepaid-access-reason", http.MethodPatch, fixture.prepaidAccessPath(), strings.Replace(authoritySuspensionBody, "Operator review", " ", 1), "", false},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			cookie := fixture.operator
			if scenario.owner {
				cookie = fixture.owner
			}
			before, counts := fixture.publicSnapshot(t), fixture.recordCounts(t)
			requireHostedHTTP(t, fixture.server, cookie, scenario.method, scenario.path, scenario.body, scenario.key, http.StatusBadRequest)
			if !reflect.DeepEqual(before, fixture.publicSnapshot(t)) || !reflect.DeepEqual(counts, fixture.recordCounts(t)) {
				t.Fatal("invalid authority request changed accepted state")
			}
		})
	}
	for _, path := range []string{authorityConnectionsPath, authorityGrantsPath, authorityGrantsPath + "/" + fixture.grant + "/revisions"} {
		for _, query := range []string{"limit=%zz", "limit=0", "limit=1&limit=2", "cursor=invalid", "unknown=value"} {
			requireHostedHTTP(t, fixture.server, fixture.operator, http.MethodGet, path+"?"+query, "", "", http.StatusBadRequest)
		}
	}
	for _, request := range []struct{ method, path, body string }{
		{http.MethodGet, authorityConnectionsPath + "/missing", ""},
		{http.MethodPut, authorityConnectionsPath + "/missing", authorityRotationBody},
		{http.MethodGet, authorityGrantsPath + "/missing", ""},
		{http.MethodGet, authorityGrantsPath + "/missing/revisions", ""},
		{http.MethodGet, "/billing-accounts/missing/prepaid-access", ""},
		{http.MethodPatch, "/billing-accounts/missing/prepaid-access", authoritySuspensionBody},
	} {
		requireHostedHTTP(t, fixture.server, fixture.operator, request.method, request.path, request.body, "", http.StatusNotFound)
	}
}

func TestHostedAuthorityConnectionPaginationPreservesEveryResource(t *testing.T) {
	fixture := newAuthorityRecoveryFixture(t)
	for index, provider := range []string{"anthropic", "deepseek"} {
		body := fmt.Sprintf(`{"name":"Additional %s","provider":%q,"fields":{"api_key":"sk-user-%s"}}`, provider, provider, provider)
		requireHostedHTTP(t, fixture.server, fixture.operator, http.MethodPost, authorityConnectionsPath, body, fmt.Sprintf("additional-%d", index), http.StatusCreated)
	}
	seen := make(map[string]bool)
	cursor := ""
	for {
		path := authorityConnectionsPath + "?limit=1"
		if cursor != "" {
			path += "&cursor=" + cursor
		}
		response := requireHostedHTTP(t, fixture.server, fixture.operator, http.MethodGet, path, "", "", http.StatusOK)
		var page struct {
			Connections []struct{ ID string } `json:"platform_connections"`
			NextCursor  string                `json:"next_cursor"`
		}
		if err := json.Unmarshal(response.body, &page); err != nil {
			t.Fatal(err)
		}
		if len(page.Connections) != 1 || seen[page.Connections[0].ID] {
			t.Fatalf("invalid connection page: %s", response.body)
		}
		seen[page.Connections[0].ID] = true
		if page.NextCursor == "" {
			break
		}
		cursor = page.NextCursor
	}
	if len(seen) != 3 || !seen[fixture.connection] {
		t.Fatalf("pagination lost connections: %v", seen)
	}
}

func TestHostedAuthorityProviderRejectionPreservesQualifiedCredentials(t *testing.T) {
	var reject atomic.Bool
	var calls atomic.Int64
	reject.Store(true)
	upstream := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		calls.Add(1)
		if reject.Load() {
			writer.Header().Set("Content-Type", "application/json")
			writer.WriteHeader(http.StatusUnauthorized)
			if _, err := writer.Write([]byte(`{"private":"rejected credential detail"}`)); err != nil {
				t.Error(err)
			}
			return
		}
		writeProviderKeyVerificationSuccess(writer, verificationTransportOpenAI)
	}))
	defer upstream.Close()
	databasePath := filepath.Join(t.TempDir(), "qualification.db")
	router := newOperationalProviderKeyVerificationRouter(t, providerKeyVerificationConfiguration(upstream.URL), zap.NewNop().Sugar(), databasePath, TestTimeout)
	server := httptest.NewServer(router)
	defer server.Close()
	operator := managementSessionCookieWithEmail(t, "qualification-operator", testManagementAdminEmail)
	before := requireHostedHTTP(t, server, operator, http.MethodGet, authorityConnectionsPath, "", "", http.StatusOK)
	rejected := requireHostedHTTP(t, server, operator, http.MethodPost, authorityConnectionsPath, authorityConnectionBody, "qualification", http.StatusUnprocessableEntity)
	if strings.Contains(string(rejected.body), "private") || strings.Contains(string(rejected.body), "sk-user-") || calls.Load() != 1 {
		t.Fatalf("invalid qualification failure: calls=%d response=%s", calls.Load(), rejected.body)
	}
	after := requireHostedHTTP(t, server, operator, http.MethodGet, authorityConnectionsPath, "", "", http.StatusOK)
	if string(before.body) != string(after.body) {
		t.Fatal("rejected qualification created a platform connection")
	}
	reject.Store(false)
	created := requireHostedHTTP(t, server, operator, http.MethodPost, authorityConnectionsPath, authorityConnectionBody, "qualification", http.StatusCreated)
	connection := hostedResourceID(t, created)
	path := authorityConnectionsPath + "/" + connection
	reject.Store(true)
	rejected = requireHostedHTTP(t, server, operator, http.MethodPut, path, authorityRotationBody, "", http.StatusUnprocessableEntity)
	if strings.Contains(string(rejected.body), "private") || strings.Contains(string(rejected.body), "sk-user-") || calls.Load() != 3 {
		t.Fatalf("invalid rotation failure: calls=%d response=%s", calls.Load(), rejected.body)
	}
	unchanged := requireHostedHTTP(t, server, operator, http.MethodGet, path, "", "", http.StatusOK)
	if string(unchanged.body) != string(created.body) {
		t.Fatal("rejected rotation replaced qualified credentials")
	}
	database := openManagedFixtureDatabase(t, databasePath)
	var count int64
	if err := database.Table("managed_platform_credential_records").Count(&count).Error; err != nil || count != 1 {
		t.Fatalf("rejected rotation retained credentials: count=%d error=%v", count, err)
	}
	reject.Store(false)
	requireHostedHTTP(t, server, operator, http.MethodPut, path, authorityRotationBody, "", http.StatusOK)
	if err := database.Table("managed_platform_credential_records").Count(&count).Error; err != nil || count != 2 {
		t.Fatalf("verified rotation did not retain one new version: count=%d error=%v", count, err)
	}
	requireHostedHTTP(t, server, operator, http.MethodPut, path, authorityRotationBody, "", http.StatusConflict)
	if calls.Load() != 4 {
		t.Fatalf("stale rotation called the provider: calls=%d", calls.Load())
	}
}

func TestHostedAuthorityConcurrentQualificationCommitsOneIntent(t *testing.T) {
	for _, scenario := range []string{"creation-replay", "creation-conflict", "rotation-conflict"} {
		t.Run(scenario, func(t *testing.T) {
			var synchronize atomic.Bool
			var qualified atomic.Int64
			release := make(chan struct{})
			upstream := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				if synchronize.Load() {
					if qualified.Add(1) == 2 {
						close(release)
					}
					select {
					case <-release:
					case <-request.Context().Done():
						return
					}
				}
				writeProviderKeyVerificationSuccess(writer, verificationTransportOpenAI)
			}))
			defer upstream.Close()
			configuration := providerKeyVerificationConfiguration(upstream.URL)
			configuration.UpstreamCapacity = testfixtures.UpstreamCapacity(2, 2)
			databasePath := filepath.Join(t.TempDir(), "concurrent-authority.db") + "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)"
			first := httptest.NewServer(newOperationalProviderKeyVerificationRouter(t, configuration, zap.NewNop().Sugar(), databasePath, TestTimeout))
			defer first.Close()
			second := httptest.NewServer(newOperationalProviderKeyVerificationRouter(t, configuration, zap.NewNop().Sugar(), databasePath, TestTimeout))
			defer second.Close()
			operator := managementSessionCookieWithEmail(t, "concurrent-authority-operator", testManagementAdminEmail)
			method, path, key := http.MethodPost, authorityConnectionsPath, "concurrent-intent"
			bodies := []string{authorityConnectionBody, authorityConnectionBody}
			if scenario == "creation-conflict" {
				bodies[1] = strings.Replace(authorityConnectionBody, "Authority provider", "Other provider", 1)
			}
			if scenario == "rotation-conflict" {
				connection := hostedResourceID(t, requireHostedHTTP(t, first, operator, http.MethodPost, path, authorityConnectionBody, "original", http.StatusCreated))
				method, path, key = http.MethodPut, authorityConnectionsPath+"/"+connection, ""
				bodies = []string{authorityRotationBody, strings.Replace(authorityRotationBody, "Rotated authority", "Other rotation", 1)}
			}
			synchronize.Store(true)
			responses, failures := make([]hostedHTTPResponse, 2), make([]error, 2)
			var group sync.WaitGroup
			for index, server := range []*httptest.Server{first, second} {
				group.Go(func() {
					responses[index], failures[index] = hostedHTTPExchange(server.Client(), server.URL, operator, method, path, bodies[index], key)
				})
			}
			group.Wait()
			if qualified.Load() != 2 {
				t.Fatalf("requests did not reach concurrent qualification: %d", qualified.Load())
			}
			successes, conflicts := 0, 0
			for index, response := range responses {
				if failures[index] != nil {
					t.Fatal(failures[index])
				}
				switch response.status {
				case http.StatusCreated, http.StatusOK:
					successes++
				case http.StatusConflict:
					conflicts++
				default:
					t.Fatalf("concurrent authority status=%d body=%s", response.status, response.body)
				}
			}
			wantSuccess, wantConflict, wantVersions := 1, 1, int64(1)
			if scenario == "creation-replay" {
				wantSuccess, wantConflict = 2, 0
				if string(responses[0].body) != string(responses[1].body) {
					t.Fatal("concurrent replay returned different connections")
				}
			}
			if scenario == "rotation-conflict" {
				wantVersions = 2
			}
			if successes != wantSuccess || conflicts != wantConflict {
				t.Fatalf("concurrent outcomes: successes=%d conflicts=%d", successes, conflicts)
			}
			database := openManagedFixtureDatabase(t, databasePath)
			for table, want := range map[string]int64{"managed_hosted_creation_records": 1, "managed_platform_connection_records": 1, "managed_platform_credential_records": wantVersions} {
				var count int64
				if err := database.Table(table).Count(&count).Error; err != nil || count != want {
					t.Fatalf("concurrent authority records %s: count=%d want=%d error=%v", table, count, want, err)
				}
			}
			listed := requireHostedHTTP(t, first, operator, http.MethodGet, authorityConnectionsPath, "", "", http.StatusOK)
			if strings.Contains(string(listed.body), "sk-user-") {
				t.Fatal("concurrent qualification exposed credential values")
			}
		})
	}
}

// makeGrantUnreadable stores a grant timestamp that the store cannot decode and
// returns a function that restores the original value.
func (fixture authorityRecoveryFixture) makeGrantUnreadable(t *testing.T) func() {
	t.Helper()
	var original struct{ CreatedAt string }
	if err := fixture.database.Raw("SELECT CAST(created_at AS TEXT) AS created_at FROM managed_hosted_grant_records WHERE id = ?", fixture.grant).Scan(&original).Error; err != nil || original.CreatedAt == "" {
		t.Fatalf("read grant timestamp: %v", err)
	}
	if err := fixture.database.Exec("UPDATE managed_hosted_grant_records SET created_at = ? WHERE id = ?", "private unreadable stored grant", fixture.grant).Error; err != nil {
		t.Fatal(err)
	}
	return func() {
		if err := fixture.database.Exec("UPDATE managed_hosted_grant_records SET created_at = ? WHERE id = ?", original.CreatedAt, fixture.grant).Error; err != nil {
			t.Fatal(err)
		}
	}
}

func TestHostedAuthorityUnreadableGrantDoesNotExposePartialLists(t *testing.T) {
	fixture := newAuthorityRecoveryFixture(t)
	before := fixture.publicSnapshot(t)
	restore := fixture.makeGrantUnreadable(t)
	for _, path := range []string{authorityGrantsPath, authorityGrantsPath + "/" + fixture.grant} {
		response := requireHostedHTTP(t, fixture.server, fixture.operator, http.MethodGet, path, "", "", http.StatusInternalServerError)
		if strings.TrimSpace(string(response.body)) != authorityHostedStoreFailure {
			t.Fatalf("unreadable grant exposed partial or private data: %s", response.body)
		}
	}
	restore()
	if !reflect.DeepEqual(before, fixture.publicSnapshot(t)) {
		t.Fatal("grant read failure changed accepted authority")
	}
}

func TestHostedAuthorityUnreadableGrantPreservesRevocation(t *testing.T) {
	fixture := newAuthorityRecoveryFixture(t)
	before, counts := fixture.publicSnapshot(t), fixture.recordCounts(t)
	restore := fixture.makeGrantUnreadable(t)
	detach := fixture.assignmentPath() + "?clear_defaults=true"
	response := requireHostedHTTP(t, fixture.server, fixture.owner, http.MethodDelete, detach, "", "", http.StatusInternalServerError)
	if strings.TrimSpace(string(response.body)) != authorityConnectionStoreFailure {
		t.Fatalf("unreadable grant exposed partial or private data: %s", response.body)
	}
	restore()
	if !reflect.DeepEqual(before, fixture.publicSnapshot(t)) || !reflect.DeepEqual(counts, fixture.recordCounts(t)) {
		t.Fatal("failed revocation of an unreadable grant changed accepted authority or audit history")
	}
	fixture.restart(t)
	requireHostedHTTP(t, fixture.server, fixture.owner, http.MethodDelete, detach, "", "", http.StatusNoContent)
	after, recoveredCounts := fixture.publicSnapshot(t), fixture.recordCounts(t)
	if !strings.Contains(after[authorityGrantsPath+"/"+fixture.grant], `"state":"revoked","revision":2`) {
		t.Fatalf("recovered detach did not revoke the grant: %s", after[authorityGrantsPath+"/"+fixture.grant])
	}
	for range 2 {
		fixture.restart(t)
		requireHostedHTTP(t, fixture.server, fixture.owner, http.MethodDelete, detach, "", "", http.StatusNoContent)
		if !reflect.DeepEqual(after, fixture.publicSnapshot(t)) || !reflect.DeepEqual(recoveredCounts, fixture.recordCounts(t)) {
			t.Fatal("recovered revocation repeated authority or audit effects")
		}
	}
}

func TestHostedAuthorityIgnoredCreationReceiptPreservesInventory(t *testing.T) {
	fixture := newAuthorityRecoveryFixture(t)
	before, counts := fixture.publicSnapshot(t), fixture.recordCounts(t)
	if err := fixture.database.Exec(`CREATE TRIGGER ignore_creation_receipt
		BEFORE INSERT ON managed_hosted_creation_records BEGIN SELECT RAISE(IGNORE); END`).Error; err != nil {
		t.Fatal(err)
	}
	const key = "ignored-creation-receipt"
	for range 2 {
		response := requireHostedHTTP(t, fixture.server, fixture.operator, http.MethodPost, authorityConnectionsPath, authorityAdditionalConnectionBody, key, http.StatusInternalServerError)
		if strings.TrimSpace(string(response.body)) != authorityHostedStoreFailure || !reflect.DeepEqual(before, fixture.publicSnapshot(t)) || !reflect.DeepEqual(counts, fixture.recordCounts(t)) {
			t.Fatalf("ignored creation receipt changed inventory: body=%s", response.body)
		}
	}
	if err := fixture.database.Exec("DROP TRIGGER ignore_creation_receipt").Error; err != nil {
		t.Fatal(err)
	}
	var accepted string
	var recoveredCounts map[string]int64
	for iteration := range 3 {
		fixture.restart(t)
		response := requireHostedHTTP(t, fixture.server, fixture.operator, http.MethodPost, authorityConnectionsPath, authorityAdditionalConnectionBody, key, http.StatusCreated)
		if iteration == 0 {
			accepted, recoveredCounts = string(response.body), fixture.recordCounts(t)
		} else if string(response.body) != accepted || !reflect.DeepEqual(recoveredCounts, fixture.recordCounts(t)) {
			t.Fatal("creation receipt recovery repeated credentials or inventory")
		}
	}
	for _, table := range []string{"managed_hosted_creation_records", "managed_platform_connection_records", "managed_platform_credential_records"} {
		if recoveredCounts[table] != counts[table]+1 {
			t.Fatalf("restored creation count %s=%d want=%d", table, recoveredCounts[table], counts[table]+1)
		}
	}
}
