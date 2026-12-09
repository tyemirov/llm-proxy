package proxy_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/tyemirov/llm-proxy/internal/testhttp"

	"github.com/tyemirov/llm-proxy/internal/proxy"
	"github.com/tyemirov/llm-proxy/internal/testfixtures"
)

func TestHostedAssignmentExplicitChoiceIsolationAndRestart(t *testing.T) {
	var dispatches atomic.Int64
	upstream := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		dispatches.Add(1)
		writer.WriteHeader(http.StatusBadGateway)
	}))
	defer upstream.Close()
	catalog := testfixtures.ProviderCatalog(t)
	configuration := withHostedTextOfferings(proxy.Configuration{ProviderCatalog: catalog, Endpoints: providerEndpoints(upstream.URL, proxy.ProviderNameOpenAI)}, proxy.ProviderNameOpenAI, "gpt-6-astra")
	databasePath := filepath.Join(t.TempDir(), "assignments.db")
	router := newManagementRouterWithDatabasePath(t, configuration, databasePath)
	server := httptest.NewServer(router)
	defer server.Close()
	operator := managementSessionCookieWithEmail(t, "assignment-operator", testManagementAdminEmail)
	owner := managementSessionCookie(t, "assignment-owner")
	other := managementSessionCookie(t, "assignment-other")
	tenant := requestManagementAccount(t, router, owner).Tenants[0].ID
	otherTenant := requestManagementAccount(t, router, other).Tenants[0].ID
	collection := "/tenants/" + tenant + "/connections"
	path := collection + "/openai"
	requireHostedHTTP(t, server, owner, http.MethodPut, path, prepaidAccessIntent, "", http.StatusConflict)
	requireHostedHTTP(t, server, owner, http.MethodPost, "/billing-accounts", `{"currency":"USD"}`, "billing", http.StatusCreated)
	requireHostedHTTP(t, server, owner, http.MethodPut, path, prepaidAccessIntent, "", http.StatusConflict)
	platform := hostedResourceID(t, requireHostedHTTP(t, server, operator, http.MethodPost, "/platform-connections", `{"name":"Hosted","provider":"openai","fields":{"api_key":"sk-user-openai"}}`, "platform", http.StatusCreated))
	connection := hostedResourceID(t, requireHostedHTTP(t, server, owner, http.MethodPost, "/connections", `{"name":"Customer","provider":"openai","version":0,"fields":{"api_key":"sk-user-customer"}}`, "connection", http.StatusCreated))
	before := requireHostedHTTP(t, server, owner, http.MethodGet, collection, "", "", http.StatusOK)
	if string(before.body) != `{"assignments":[]}` {
		t.Fatalf("unexpected initial assignments: %s", before.body)
	}
	for _, invalid := range []string{fmt.Sprintf(`{"connection_id":%q}`, connection), `{"kind":"automatic","resource_id":"unknown"}`, `{"kind":"prepaid_access","resource_id":"grant-chosen"}`, `{"kind":"hosted_access_grant","resource_id":"grant-chosen"}`, `{}`} {
		requireHostedHTTP(t, server, owner, http.MethodPut, path, invalid, "", http.StatusBadRequest)
	}
	owned := fmt.Sprintf(`{"kind":"account_connection","resource_id":%q}`, connection)
	requireHostedHTTP(t, server, other, http.MethodPut, path, prepaidAccessIntent, "", http.StatusNotFound)
	requireHostedHTTP(t, server, other, http.MethodGet, collection, "", "", http.StatusNotFound)
	// The other owner has no billing account; the selection never spends another owner's balance.
	requireHostedHTTP(t, server, other, http.MethodPut, "/tenants/"+otherTenant+"/connections/openai", prepaidAccessIntent, "", http.StatusConflict)
	requireHostedHTTP(t, server, owner, http.MethodPut, collection+"/gemini", prepaidAccessIntent, "", http.StatusConflict)
	assigned := requireHostedHTTP(t, server, owner, http.MethodPut, path, prepaidAccessIntent, "", http.StatusOK)
	if strings.Contains(string(assigned.body), platform) || strings.Contains(string(assigned.body), "sk-user-") {
		t.Fatalf("prepaid assignment exposed private fields: %s", assigned.body)
	}
	grant := prepaidGrantID(t, server, owner, tenant, "openai")
	if selected := selectPrepaidAccess(t, server, owner, tenant, "openai"); selected != grant {
		t.Fatalf("repeated selection issued grant %s instead of %s", selected, grant)
	}
	profilePath := "/tenants/" + tenant + "/provider-profiles/openai"
	profile := `{"text_model":"gpt-6-astra","system_prompt":"Customer instructions"}`
	requireHostedHTTP(t, server, other, http.MethodPut, profilePath, profile, "", http.StatusNotFound)
	requireHostedHTTP(t, server, owner, http.MethodPut, profilePath, profile, "", http.StatusOK)
	// The catalog resolves model names without case; the profile stores the canonical identifier.
	canonical := requireHostedHTTP(t, server, owner, http.MethodPut, profilePath, strings.Replace(profile, "gpt-6-astra", "GPT-6-ASTRA", 1), "", http.StatusOK)
	if strings.Contains(string(canonical.body), "GPT-6-ASTRA") {
		t.Fatalf("prepaid profile kept a noncanonical model: %s", canonical.body)
	}
	defaultsPath := "/tenants/" + tenant + "/defaults"
	defaults := `{"provider":"openai","model":"gpt-6-astra","transcription_provider":"","transcription_model":"","speech_provider":"","speech_model":"","system_prompt":"Hosted default","reasoning_effort":""}`
	requireHostedHTTP(t, server, other, http.MethodPut, defaultsPath, defaults, "", http.StatusNotFound)
	requireHostedHTTP(t, server, owner, http.MethodPut, defaultsPath, defaults, "", http.StatusOK)
	requireHostedHTTP(t, server, owner, http.MethodPut, defaultsPath, strings.Replace(defaults, "gpt-6-astra", "gpt-6.2-sol", 1), "", http.StatusBadRequest)
	outsideOperation := strings.Replace(defaults, `"transcription_provider":"","transcription_model":""`, `"transcription_provider":"openai","transcription_model":"gpt-transcribe"`, 1)
	requireHostedHTTP(t, server, owner, http.MethodPut, defaultsPath, outsideOperation, "", http.StatusBadRequest)
	requireHostedHTTP(t, server, owner, http.MethodPut, path, owned, "", http.StatusConflict)
	listing := requireHostedHTTP(t, server, owner, http.MethodGet, collection, "", "", http.StatusOK)
	database := openManagedFixtureDatabase(t, databasePath)
	if err := database.Exec("INSERT INTO managed_tenant_connection_records (tenant_id,provider_id,connection_id) VALUES (?,?,?)", tenant, "openai", connection).Error; err == nil {
		t.Fatal("database allowed account credentials beside a hosted assignment")
	}
	var assignments struct {
		Assignments []struct {
			Kind       string `json:"kind"`
			ResourceID string `json:"resource_id"`
			Provider   string `json:"provider"`
		} `json:"assignments"`
	}
	if err := json.Unmarshal(listing.body, &assignments); err != nil {
		t.Fatal(err)
	}
	if len(assignments.Assignments) != 1 || assignments.Assignments[0].Kind != "prepaid_access" || assignments.Assignments[0].ResourceID != grant || assignments.Assignments[0].Provider != "openai" {
		t.Fatalf("invalid assignment representation: %s", listing.body)
	}
	secret := generateManagementTenantSecret(t, router, owner, tenant)
	request, err := testhttp.NewBearerRequest(http.MethodGet, server.URL+"/?"+"provider=openai&model=gpt-6-astra&prompt=test", nil, secret)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Idempotency-Key", "unfunded-prepaid-execution")
	response, err := server.Client().Do(request)
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(response.Body)
	response.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusServiceUnavailable || !strings.Contains(string(body), `"code":"financial_admission_unavailable"`) || dispatches.Load() != 0 {
		t.Fatalf("unfunded prepaid execution bypassed admission: status=%d body=%s calls=%d", response.StatusCode, body, dispatches.Load())
	}
	server.Close()
	restarted := httptest.NewServer(newManagementRouterWithDatabasePath(t, configuration, databasePath))
	defer restarted.Close()
	after := requireHostedHTTP(t, restarted, owner, http.MethodGet, collection, "", "", http.StatusOK)
	if string(after.body) != string(listing.body) {
		t.Fatal("restart changed the assignment")
	}
	restored := requireHostedHTTP(t, restarted, owner, http.MethodGet, "/tenants/"+tenant, "", "", http.StatusOK)
	if !strings.Contains(string(restored.body), `"provider":"openai","model":"gpt-6-astra"`) {
		t.Fatalf("restart lost hosted default: %s", restored.body)
	}
	retained := requireHostedHTTP(t, restarted, owner, http.MethodGet, "/tenants/"+tenant, "", "", http.StatusOK)
	if !strings.Contains(string(retained.body), "Customer instructions") {
		t.Fatalf("restart lost the hosted provider profile: %s", retained.body)
	}
	requireHostedHTTP(t, restarted, owner, http.MethodDelete, path, "", "", http.StatusConflict)
	requireHostedHTTP(t, restarted, owner, http.MethodDelete, path+"?clear_defaults=true", "", "", http.StatusNoContent)
	requireHostedHTTP(t, restarted, owner, http.MethodPut, path, owned, "", http.StatusOK)
	if err := database.Exec("INSERT INTO managed_hosted_tenant_assignment_records (tenant_id,provider_id,grant_id) VALUES (?,?,?)", tenant, "openai", grant).Error; err == nil {
		t.Fatal("database allowed a hosted grant beside account credentials")
	}
	requireHostedHTTP(t, restarted, owner, http.MethodPut, path, prepaidAccessIntent, "", http.StatusConflict)
	ownedListing := requireHostedHTTP(t, restarted, owner, http.MethodGet, collection, "", "", http.StatusOK)
	if !strings.Contains(string(ownedListing.body), `"kind":"account_connection"`) || !strings.Contains(string(ownedListing.body), connection) {
		t.Fatalf("missing customer credential selection: %s", ownedListing.body)
	}
	requireHostedHTTP(t, restarted, owner, http.MethodDelete, path+"?clear_defaults=true", "", "", http.StatusNoContent)
	revoked := requireHostedHTTP(t, restarted, owner, http.MethodGet, "/hosted-access-grants/"+grant, "", "", http.StatusOK)
	if !strings.Contains(string(revoked.body), `"state":"revoked","revision":2`) {
		t.Fatalf("detach did not revoke the grant: %s", revoked.body)
	}
	if reselected := selectPrepaidAccess(t, restarted, owner, tenant, "openai"); reselected == grant {
		t.Fatal("reselection reused the revoked grant")
	}
}

func TestHostedAssignmentConcurrentCredentialChoices(t *testing.T) {
	catalog := testfixtures.ProviderCatalog(t)
	configuration := withHostedTextOfferings(proxy.Configuration{ProviderCatalog: catalog}, proxy.ProviderNameOpenAI, "gpt-6-astra")
	databasePath := filepath.Join(t.TempDir(), "assignments.db") + "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)"
	router := newManagementRouterWithDatabasePath(t, configuration, databasePath)
	first := httptest.NewServer(router)
	defer first.Close()
	operator := managementSessionCookieWithEmail(t, "choices-operator", testManagementAdminEmail)
	owner := managementSessionCookie(t, "choices-owner")
	tenant := requestManagementAccount(t, router, owner).Tenants[0].ID
	requireHostedHTTP(t, first, owner, http.MethodPost, "/billing-accounts", `{"currency":"USD"}`, "billing", http.StatusCreated)
	requireHostedHTTP(t, first, operator, http.MethodPost, "/platform-connections", `{"name":"Hosted","provider":"openai","fields":{"api_key":"sk-user-openai"}}`, "platform", http.StatusCreated)
	connection := hostedResourceID(t, requireHostedHTTP(t, first, owner, http.MethodPost, "/connections", `{"name":"Customer","provider":"openai","version":0,"fields":{"api_key":"sk-user-customer"}}`, "connection", http.StatusCreated))
	second := httptest.NewServer(newManagementRouterWithDatabasePath(t, configuration, databasePath))
	defer second.Close()
	servers := []*httptest.Server{first, second}
	choices := []string{fmt.Sprintf(`{"kind":"account_connection","resource_id":%q}`, connection), prepaidAccessIntent}
	path := "/tenants/" + tenant + "/connections/openai"
	for attempt := 0; attempt < 6; attempt++ {
		responses := make([]hostedHTTPResponse, 2)
		failures := make([]error, 2)
		var group sync.WaitGroup
		start := make(chan struct{})
		for index := range 2 {
			group.Add(1)
			go func() {
				defer group.Done()
				<-start
				server := servers[index]
				responses[index], failures[index] = hostedHTTPExchange(server.Client(), server.URL, owner, http.MethodPut, path, choices[index], "")
			}()
		}
		close(start)
		group.Wait()
		successes, conflicts := 0, 0
		for index, response := range responses {
			if failures[index] != nil {
				t.Fatal(failures[index])
			}
			switch response.status {
			case http.StatusOK:
				successes++
			case http.StatusConflict:
				conflicts++
			default:
				t.Fatalf("concurrent credential choice: status=%d body=%s", response.status, response.body)
			}
		}
		if successes != 1 || conflicts != 1 {
			t.Fatalf("choice arbitration: successes=%d conflicts=%d", successes, conflicts)
		}
		requireHostedHTTP(t, first, owner, http.MethodDelete, path+"?clear_defaults=true", "", "", http.StatusNoContent)
	}
}
