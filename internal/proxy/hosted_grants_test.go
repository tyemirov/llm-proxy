package proxy_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/tyemirov/llm-proxy/internal/openapitest"
	"github.com/tyemirov/llm-proxy/internal/proxy"
	"github.com/tyemirov/llm-proxy/internal/testfixtures"
)

type hostedGrantTestResponse struct {
	ID               string `json:"id"`
	BillingAccountID string `json:"billing_account_id"`
	TenantID         string `json:"tenant_id"`
	Provider         string `json:"provider"`
	State            string `json:"state"`
	Revision         uint64 `json:"revision"`
}

func TestHostedPrepaidAccessBrowserPreflight(t *testing.T) {
	server := httptest.NewServer(newManagementRouter(t, proxy.Configuration{}))
	defer server.Close()
	request, err := http.NewRequest(http.MethodOptions, server.URL+"/api/management/billing-accounts/billing-test/prepaid-access", nil)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Origin", "http://localhost:8080")
	request.Header.Set("Access-Control-Request-Method", http.MethodPatch)
	request.Header.Set("Access-Control-Request-Headers", "content-type")
	response, err := server.Client().Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusNoContent || !slices.Contains(strings.Split(response.Header.Get("Access-Control-Allow-Methods"), ", "), http.MethodPatch) {
		t.Fatalf("prepaid access browser preflight: status=%d allowed=%q", response.StatusCode, response.Header.Get("Access-Control-Allow-Methods"))
	}
}

func hostedResourceID(t *testing.T, response hostedHTTPResponse) string {
	t.Helper()
	var resource struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(response.body, &resource); err != nil {
		t.Fatal(err)
	}
	if resource.ID == "" {
		t.Fatalf("missing resource identity: %s", response.body)
	}
	return resource.ID
}

// requireRemovedHostedRoute asserts that the management API has no route for
// the method and path.
func requireRemovedHostedRoute(t *testing.T, server *httptest.Server, cookie *http.Cookie, method, path, body string) {
	t.Helper()
	response, err := hostedHTTPExchange(server.Client(), server.URL, cookie, method, path, body, "removed-route")
	if err != nil {
		t.Fatal(err)
	}
	if response.status != http.StatusNotFound {
		t.Fatalf("%s %s: status=%d want=%d body=%s", method, path, response.status, http.StatusNotFound, response.body)
	}
}

func decodeHostedGrant(t *testing.T, response hostedHTTPResponse) hostedGrantTestResponse {
	t.Helper()
	var grant hostedGrantTestResponse
	if err := json.Unmarshal(response.body, &grant); err != nil {
		t.Fatal(err)
	}
	return grant
}

func TestHostedGrantIssuanceRevocationAndRestart(t *testing.T) {
	catalog := testfixtures.ProviderCatalog(t)
	configuration := withHostedTextOfferings(proxy.Configuration{ProviderCatalog: catalog}, proxy.ProviderNameOpenAI, "gpt-6-astra")
	databasePath := filepath.Join(t.TempDir(), "grants.db")
	router := newManagementRouterWithDatabasePath(t, configuration, databasePath)
	server := httptest.NewServer(router)
	defer server.Close()
	operator := managementSessionCookieWithEmail(t, "grant-operator", testManagementAdminEmail)
	owner := managementSessionCookie(t, "grant-owner")
	other := managementSessionCookie(t, "grant-other")
	tenant := requestManagementAccount(t, router, owner).Tenants[0].ID
	requestManagementAccount(t, router, other)
	account := hostedResourceID(t, requireHostedHTTP(t, server, owner, http.MethodPost, "/billing-accounts", `{"currency":"USD"}`, "billing", http.StatusCreated))
	connection := hostedResourceID(t, requireHostedHTTP(t, server, operator, http.MethodPost, "/platform-connections", `{"name":"Grant provider","provider":"openai","fields":{"api_key":"sk-user-openai"}}`, "platform", http.StatusCreated))
	const collection = "/hosted-access-grants"
	// Operators no longer create or change grants.
	operatorIntent := `{"billing_account_id":"` + account + `","tenant_id":"` + tenant + `","reason":"Operator grant"}`
	requireRemovedHostedRoute(t, server, operator, http.MethodPost, collection, operatorIntent)
	empty := requireHostedHTTP(t, server, operator, http.MethodGet, collection, "", "", http.StatusOK)
	if string(empty.body) != `{"hosted_access_grants":[],"next_cursor":""}` {
		t.Fatalf("grants exist before selection: %s", empty.body)
	}
	database := openManagedFixtureDatabase(t, databasePath)
	if err := database.Exec("CREATE TRIGGER reject_grant_audit BEFORE INSERT ON managed_hosted_grant_revision_records BEGIN SELECT RAISE(ABORT, 'controlled audit failure'); END").Error; err != nil {
		t.Fatal(err)
	}
	connections := "/tenants/" + tenant + "/connections"
	requireHostedHTTP(t, server, owner, http.MethodPut, connections+"/openai", prepaidAccessIntent, "", http.StatusInternalServerError)
	if unchanged := requireHostedHTTP(t, server, operator, http.MethodGet, collection, "", "", http.StatusOK); string(unchanged.body) != string(empty.body) {
		t.Fatalf("failed audit committed a grant: %s", unchanged.body)
	}
	if assignments := requireHostedHTTP(t, server, owner, http.MethodGet, connections, "", "", http.StatusOK); string(assignments.body) != `{"assignments":[]}` {
		t.Fatalf("failed audit committed an assignment: %s", assignments.body)
	}
	if err := database.Exec("DROP TRIGGER reject_grant_audit").Error; err != nil {
		t.Fatal(err)
	}
	grantID := selectPrepaidAccess(t, server, owner, tenant, "openai")
	path := collection + "/" + grantID
	requireRemovedHostedRoute(t, server, operator, http.MethodPatch, path, `{"state":"revoked","revision":1,"reason":"Operator review"}`)
	requireHostedHTTP(t, server, nil, http.MethodGet, path, "", "", http.StatusUnauthorized)
	owned := requireHostedHTTP(t, server, owner, http.MethodGet, path, "", "", http.StatusOK)
	var fields map[string]any
	if err := json.Unmarshal(owned.body, &fields); err != nil {
		t.Fatal(err)
	}
	keys := make([]string, 0, len(fields))
	for key := range fields {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	if strings.Join(keys, ",") != "billing_account_id,created_at,id,provider,revision,state,tenant_id,updated_at" {
		t.Fatalf("grant fields=%v", keys)
	}
	grant := decodeHostedGrant(t, owned)
	if grant.ID != grantID || grant.State != "active" || grant.Revision != 1 || grant.BillingAccountID != account || grant.TenantID != tenant || grant.Provider != "openai" {
		t.Fatalf("invalid issued grant: %s", owned.body)
	}
	if strings.Contains(string(owned.body), connection) || strings.Contains(string(owned.body), "sk-user-") {
		t.Fatalf("customer read exposed operator data: %s", owned.body)
	}
	if operatorRead := requireHostedHTTP(t, server, operator, http.MethodGet, path, "", "", http.StatusOK); string(operatorRead.body) != string(owned.body) {
		t.Fatalf("operator read differs: %s", operatorRead.body)
	}
	requireHostedHTTP(t, server, other, http.MethodGet, path, "", "", http.StatusNotFound)
	foreignList := requireHostedHTTP(t, server, other, http.MethodGet, collection, "", "", http.StatusOK)
	if strings.Contains(string(foreignList.body), grantID) {
		t.Fatal("grant list crossed account ownership")
	}
	requireHostedHTTP(t, server, owner, http.MethodGet, path+"/revisions", "", "", http.StatusForbidden)
	requireHostedHTTP(t, server, owner, http.MethodDelete, connections+"/openai?clear_defaults=true", "", "", http.StatusNoContent)
	revoked := decodeHostedGrant(t, requireHostedHTTP(t, server, owner, http.MethodGet, path, "", "", http.StatusOK))
	if revoked.State != "revoked" || revoked.Revision != 2 {
		t.Fatalf("detach did not revoke the grant: %+v", revoked)
	}
	reselected := selectPrepaidAccess(t, server, owner, tenant, "openai")
	if reselected == grantID {
		t.Fatal("reselection reused the revoked grant")
	}
	audit := requireHostedHTTP(t, server, operator, http.MethodGet, path+"/revisions", "", "", http.StatusOK)
	var history struct {
		Revisions []struct {
			Revision uint64 `json:"revision"`
			State    string `json:"state"`
			Actor    string `json:"actor_user_id"`
			Reason   string `json:"reason"`
		} `json:"revisions"`
	}
	if err := json.Unmarshal(audit.body, &history); err != nil {
		t.Fatal(err)
	}
	if len(history.Revisions) != 2 {
		t.Fatalf("incomplete audit: %s", audit.body)
	}
	for index, entry := range history.Revisions {
		if entry.Revision != uint64(index+1) || entry.State != []string{"active", "revoked"}[index] || entry.Actor != "grant-owner" || entry.Reason == "" {
			t.Fatalf("invalid audit: %s", audit.body)
		}
	}
	first := requireHostedHTTP(t, server, operator, http.MethodGet, path+"/revisions?limit=1", "", "", http.StatusOK)
	var page struct {
		Revisions []json.RawMessage `json:"revisions"`
		Cursor    string            `json:"next_cursor"`
	}
	if err := json.Unmarshal(first.body, &page); err != nil {
		t.Fatal(err)
	}
	if len(page.Revisions) != 1 || page.Cursor != "1" {
		t.Fatalf("invalid first audit page: %s", first.body)
	}
	last := requireHostedHTTP(t, server, operator, http.MethodGet, path+"/revisions?limit=1&cursor="+page.Cursor, "", "", http.StatusOK)
	if err := json.Unmarshal(last.body, &page); err != nil {
		t.Fatal(err)
	}
	if len(page.Revisions) != 1 || page.Cursor != "" {
		t.Fatalf("invalid last audit page: %s", last.body)
	}
	for _, query := range []string{"limit=0", "limit=101", "limit=x", "cursor=0", "cursor=-1", "cursor=01", "cursor=x", "unknown=1", "limit=1&limit=2"} {
		requireHostedHTTP(t, server, operator, http.MethodGet, path+"/revisions?"+query, "", "", http.StatusBadRequest)
	}
	server.Close()
	changedSchema := catalog.Schema()
	changedSchema.Providers[0].Label += " catalog update"
	changedCatalog, err := proxy.NewProviderCatalog(changedSchema)
	if err != nil {
		t.Fatal(err)
	}
	restarted := httptest.NewServer(newManagementRouterWithDatabasePath(t, withHostedTextOfferings(proxy.Configuration{ProviderCatalog: changedCatalog}, proxy.ProviderNameOpenAI, "gpt-6-astra"), databasePath))
	defer restarted.Close()
	if after := requireHostedHTTP(t, restarted, operator, http.MethodGet, path+"/revisions", "", "", http.StatusOK); string(after.body) != string(audit.body) {
		t.Fatal("restart changed grant audit")
	}
	retained := decodeHostedGrant(t, requireHostedHTTP(t, restarted, owner, http.MethodGet, path, "", "", http.StatusOK))
	if retained.State != "revoked" || retained.Revision != 2 {
		t.Fatalf("restart lost revocation: %+v", retained)
	}
	if current := prepaidGrantID(t, restarted, owner, tenant, "openai"); current != reselected {
		t.Fatalf("restart changed the selected grant: %s", current)
	}
	ownedList := requireHostedHTTP(t, restarted, owner, http.MethodGet, collection, "", "", http.StatusOK)
	contract, err := openapitest.Load(filepath.Join("..", "..", openapitest.CanonicalDocumentPath))
	if err != nil {
		t.Fatal(err)
	}
	for _, scenario := range []struct {
		path, method string
		response     hostedHTTPResponse
	}{
		{collection, http.MethodGet, foreignList},
		{collection, http.MethodGet, ownedList},
		{collection + "/{grant_id}", http.MethodGet, owned},
		{collection + "/{grant_id}/revisions", http.MethodGet, audit},
	} {
		if err := contract.ValidateResponse("/api/management"+scenario.path, scenario.method, scenario.response.status, scenario.response.header, scenario.response.body); err != nil {
			t.Fatal(err)
		}
	}
	// Grants without journal history are deleted with their tenant.
	requireHostedHTTP(t, restarted, owner, http.MethodPost, "/tenants", `{"name":"Other tenant"}`, "", http.StatusCreated)
	requireHostedHTTP(t, restarted, owner, http.MethodDelete, "/tenants/"+tenant, `{}`, "", http.StatusNoContent)
	for _, deleted := range []string{grantID, reselected} {
		requireHostedHTTP(t, restarted, operator, http.MethodGet, collection+"/"+deleted, "", "", http.StatusNotFound)
	}
}

func TestHostedGrantConcurrentSelectionAndRevocation(t *testing.T) {
	catalog := testfixtures.ProviderCatalog(t)
	configuration := withHostedTextOfferings(proxy.Configuration{ProviderCatalog: catalog}, proxy.ProviderNameOpenAI, "gpt-6-astra")
	databasePath := filepath.Join(t.TempDir(), "concurrent.db") + "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)"
	router := newManagementRouterWithDatabasePath(t, configuration, databasePath)
	first := httptest.NewServer(router)
	defer first.Close()
	operator := managementSessionCookieWithEmail(t, "concurrent-grant-operator", testManagementAdminEmail)
	owner := managementSessionCookie(t, "concurrent-grant-owner")
	tenant := requestManagementAccount(t, router, owner).Tenants[0].ID
	requireHostedHTTP(t, first, owner, http.MethodPost, "/billing-accounts", `{"currency":"USD"}`, "billing", http.StatusCreated)
	requireHostedHTTP(t, first, operator, http.MethodPost, "/platform-connections", `{"name":"Grant provider","provider":"openai","fields":{"api_key":"sk-user-openai"}}`, "platform", http.StatusCreated)
	second := httptest.NewServer(newManagementRouterWithDatabasePath(t, configuration, databasePath))
	defer second.Close()
	servers := []*httptest.Server{first, second}
	const collection = "/hosted-access-grants"
	path := "/tenants/" + tenant + "/connections/openai"
	const requests = 6
	var group sync.WaitGroup
	responses := make([]hostedHTTPResponse, requests)
	failures := make([]error, requests)
	for index := range requests {
		group.Add(1)
		go func() {
			defer group.Done()
			server := servers[index%len(servers)]
			responses[index], failures[index] = hostedHTTPExchange(server.Client(), server.URL, owner, http.MethodPut, path, prepaidAccessIntent, "")
		}()
	}
	group.Wait()
	for index, response := range responses {
		if failures[index] != nil || response.status != http.StatusOK {
			t.Fatalf("concurrent selection: err=%v status=%d body=%s", failures[index], response.status, response.body)
		}
	}
	listing := requireHostedHTTP(t, first, operator, http.MethodGet, collection, "", "", http.StatusOK)
	var page struct {
		Grants []hostedGrantTestResponse `json:"hosted_access_grants"`
		Cursor string                    `json:"next_cursor"`
	}
	if err := json.Unmarshal(listing.body, &page); err != nil {
		t.Fatal(err)
	}
	grantID := prepaidGrantID(t, first, owner, tenant, "openai")
	if len(page.Grants) != 1 || page.Grants[0].ID != grantID || page.Grants[0].State != "active" {
		t.Fatalf("concurrent selection issued more than one grant: %s", listing.body)
	}
	for index := range 2 {
		group.Add(1)
		go func() {
			defer group.Done()
			server := servers[index]
			responses[index], failures[index] = hostedHTTPExchange(server.Client(), server.URL, owner, http.MethodDelete, path+"?clear_defaults=true", "", "")
		}()
	}
	group.Wait()
	for index, response := range responses[:2] {
		if failures[index] != nil || response.status != http.StatusNoContent {
			t.Fatalf("concurrent detach: err=%v status=%d body=%s", failures[index], response.status, response.body)
		}
	}
	audit := requireHostedHTTP(t, first, operator, http.MethodGet, collection+"/"+grantID+"/revisions", "", "", http.StatusOK)
	var history struct {
		Revisions []json.RawMessage `json:"revisions"`
	}
	if err := json.Unmarshal(audit.body, &history); err != nil {
		t.Fatal(err)
	}
	if len(history.Revisions) != 2 {
		t.Fatalf("concurrent detach has duplicate audit: %s", audit.body)
	}
	if reselected := selectPrepaidAccess(t, second, owner, tenant, "openai"); reselected == grantID {
		t.Fatal("reselection reused the revoked grant")
	}
	firstPage := requireHostedHTTP(t, first, owner, http.MethodGet, collection+"?limit=1", "", "", http.StatusOK)
	if err := json.Unmarshal(firstPage.body, &page); err != nil {
		t.Fatal(err)
	}
	if len(page.Grants) != 1 || page.Cursor != page.Grants[0].ID {
		t.Fatalf("invalid grant page: %s", firstPage.body)
	}
	prior := page.Grants[0].ID
	lastPage := requireHostedHTTP(t, second, owner, http.MethodGet, collection+"?limit=1&cursor="+page.Cursor, "", "", http.StatusOK)
	if err := json.Unmarshal(lastPage.body, &page); err != nil {
		t.Fatal(err)
	}
	if len(page.Grants) != 1 || page.Cursor != "" || page.Grants[0].ID <= prior {
		t.Fatalf("invalid final grant page: %s", lastPage.body)
	}
}
