package proxy

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/tyemirov/llm-proxy/pkg/llmproxycontract"
	"github.com/tyemirov/tauth/pkg/sessionvalidator"
	"go.uber.org/zap"
	"gorm.io/gorm/clause"
)

const prepaidOperatorEmail = "prepaid-operator@example.com"

type prepaidSelfServiceFixture struct {
	runtime  hostedRuntimeTextFixture
	baseURL  string
	calls    *atomic.Int64
	customer *http.Cookie
	other    *http.Cookie
	operator *http.Cookie
}

func newPrepaidSelfServiceFixture(t *testing.T) prepaidSelfServiceFixture {
	t.Helper()
	calls := &atomic.Int64{}
	upstream := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Method == http.MethodDelete {
			writer.WriteHeader(http.StatusNoContent)
			return
		}
		calls.Add(1)
		writer.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(writer, `{"id":"prepaid-provider-result","status":"completed","output_text":"prepaid result","usage":{"input_tokens":1000,"output_tokens":100,"input_tokens_details":{"cached_tokens":0},"output_tokens_details":{"reasoning_tokens":0}}}`)
	}))
	t.Cleanup(upstream.Close)
	runtime := newHostedRuntimeTextFixtureForUpstream(t, upstream, calls, true)
	runtime.configuration.Management.AdminEmails = []string{prepaidOperatorEmail}
	fixture := prepaidSelfServiceFixture{runtime: runtime, calls: calls}
	fixture.baseURL = servePrepaidApplication(t, runtime.configuration, runtime.store)
	management := runtime.configuration.Management
	fixture.customer = prepaidSessionCookie(t, management, "prepaid-customer", "prepaid-customer@example.com")
	fixture.other = prepaidSessionCookie(t, management, "prepaid-other", "prepaid-other@example.com")
	fixture.operator = prepaidSessionCookie(t, management, "prepaid-operator", prepaidOperatorEmail)
	return fixture
}

func servePrepaidApplication(t *testing.T, configuration Configuration, store *managedTenantStore) string {
	t.Helper()
	application, err := buildProxyApplicationForTest(t, configuration, zap.NewNop().Sugar(), func(ManagementConfiguration, *providerRegistry) (*managedTenantStore, error) {
		return store, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- application.serve(ctx, listener) }()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			t.Errorf("prepaid runtime shutdown: %v", err)
		}
	})
	return "http://" + listener.Addr().String()
}

func prepaidSessionCookie(t *testing.T, configuration ManagementConfiguration, user, email string) *http.Cookie {
	t.Helper()
	claims := sessionvalidator.Claims{TenantID: configuration.TAuthTenantID, UserID: user, UserEmail: email,
		RegisteredClaims: jwt.RegisteredClaims{Issuer: configuration.JWTIssuer, ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour))}}
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, &claims).SignedString([]byte(configuration.JWTSigningKey))
	if err != nil {
		t.Fatal(err)
	}
	return &http.Cookie{Name: configuration.SessionCookieName, Value: token}
}

func prepaidManagementHTTP(t *testing.T, baseURL string, cookie *http.Cookie, method, path, body, key string, status int) []byte {
	t.Helper()
	request, err := http.NewRequest(method, baseURL+"/api/management"+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.AddCookie(cookie)
	if key != "" {
		request.Header.Set("Idempotency-Key", key)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	payload, err := io.ReadAll(response.Body)
	response.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != status {
		t.Fatalf("%s %s: status=%d want=%d body=%s", method, path, response.StatusCode, status, payload)
	}
	return payload
}

func prepaidJSON(t *testing.T, payload []byte, target any) {
	t.Helper()
	if err := json.Unmarshal(payload, target); err != nil {
		t.Fatalf("decode %s: %v", payload, err)
	}
}

// prepaidAccount signs in a new user, creates its billing account, and
// returns its default tenant and billing account.
func prepaidAccount(t *testing.T, fixture prepaidSelfServiceFixture, cookie *http.Cookie, name string) (string, string) {
	t.Helper()
	var account struct {
		Tenants []struct {
			ID string `json:"id"`
		} `json:"tenants"`
	}
	prepaidJSON(t, prepaidManagementHTTP(t, fixture.baseURL, cookie, http.MethodGet, "/account", "", "", http.StatusOK), &account)
	if len(account.Tenants) != 1 {
		t.Fatalf("new account tenants=%+v", account.Tenants)
	}
	tenant := account.Tenants[0].ID
	path := "/tenants/" + tenant + "/connections/openai"
	prepaidManagementHTTP(t, fixture.baseURL, cookie, http.MethodPut, path, `{"kind":"prepaid_access"}`, "", http.StatusConflict)
	var billing struct {
		ID string `json:"id"`
	}
	prepaidJSON(t, prepaidManagementHTTP(t, fixture.baseURL, cookie, http.MethodPost, "/billing-accounts", `{"currency":"USD"}`, name+"-billing", http.StatusCreated), &billing)
	return tenant, billing.ID
}

func prepaidTenantSecret(t *testing.T, fixture prepaidSelfServiceFixture, cookie *http.Cookie, tenant string) string {
	t.Helper()
	var secret struct {
		Secret string `json:"secret"`
	}
	prepaidJSON(t, prepaidManagementHTTP(t, fixture.baseURL, cookie, http.MethodPost, "/tenants/"+tenant+"/secrets", `{}`, "", http.StatusOK), &secret)
	return secret.Secret
}

func prepaidCompletion(t *testing.T, baseURL, secret, key string, status int) string {
	t.Helper()
	payload, err := json.Marshal(map[string]any{"prompt": "prepaid prompt"})
	if err != nil {
		t.Fatal(err)
	}
	request, err := http.NewRequest(http.MethodPost, baseURL+"/?provider=openai&model=gpt-6.2-sol", bytes.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Authorization", "Bearer "+secret)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set(llmproxycontract.HeaderIdempotencyKey, key)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(response.Body)
	response.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != status {
		t.Fatalf("prepaid completion %s: status=%d want=%d body=%s", key, response.StatusCode, status, body)
	}
	return string(body)
}

func prepaidSettlements(t *testing.T, fixture prepaidSelfServiceFixture, billing string, want int64) func() bool {
	return func() bool {
		var count int64
		if err := fixture.runtime.database.database.Model(&managedFundsReservationRecord{}).
			Where("billing_account_id = ? AND state = ?", billing, fundsReservationSettled).Count(&count).Error; err != nil {
			t.Fatal(err)
		}
		return count == want
	}
}

type prepaidProviderProfile struct {
	Providers []struct {
		ID               string `json:"id"`
		TextModel        string `json:"text_model"`
		TextDefaultModel string `json:"text_default_model"`
		PrepaidOfferings []struct {
			Model      string   `json:"model"`
			Operations []string `json:"operations"`
		} `json:"prepaid_offerings"`
	} `json:"providers"`
}

func TestPrepaidAccessNewAccountFundsAndCompletesRequest(t *testing.T) {
	fixture := newPrepaidSelfServiceFixture(t)
	tenant, billing := prepaidAccount(t, fixture, fixture.customer, "customer")
	seedHostedFundsFor(t, fixture.runtime.database, billing, 500)
	collection := "/tenants/" + tenant + "/connections"
	path := collection + "/openai"
	for _, invalid := range []string{`{"kind":"prepaid_access","resource_id":"grant-chosen"}`, `{"kind":"hosted_access_grant","resource_id":"grant-chosen"}`, `{}`} {
		prepaidManagementHTTP(t, fixture.baseURL, fixture.customer, http.MethodPut, path, invalid, "", http.StatusBadRequest)
	}
	// A provider without an enabled offering has no prepaid access.
	prepaidManagementHTTP(t, fixture.baseURL, fixture.customer, http.MethodPut, collection+"/gemini", `{"kind":"prepaid_access"}`, "", http.StatusConflict)
	var profile prepaidProviderProfile
	prepaidJSON(t, prepaidManagementHTTP(t, fixture.baseURL, fixture.customer, http.MethodPut, path, `{"kind":"prepaid_access"}`, "", http.StatusOK), &profile)
	for _, provider := range profile.Providers {
		if provider.ID != "openai" {
			if len(provider.PrepaidOfferings) != 0 {
				t.Fatalf("provider %s lists prepaid offerings without a scope: %+v", provider.ID, provider.PrepaidOfferings)
			}
			continue
		}
		if len(provider.PrepaidOfferings) != 1 || provider.PrepaidOfferings[0].Model != "gpt-6.2-sol" || strings.Join(provider.PrepaidOfferings[0].Operations, ",") != "text" {
			t.Fatalf("openai prepaid offerings=%+v", provider.PrepaidOfferings)
		}
		expected := ""
		if provider.TextDefaultModel == "gpt-6.2-sol" {
			expected = provider.TextDefaultModel
		}
		if provider.TextModel != expected {
			t.Fatalf("prepaid text model=%q want %q (catalog default %q)", provider.TextModel, expected, provider.TextDefaultModel)
		}
	}
	var assignments struct {
		Assignments []managedProviderAssignment `json:"assignments"`
	}
	prepaidJSON(t, prepaidManagementHTTP(t, fixture.baseURL, fixture.customer, http.MethodGet, collection, "", "", http.StatusOK), &assignments)
	if len(assignments.Assignments) != 1 || assignments.Assignments[0].Kind != "prepaid_access" || !strings.HasPrefix(assignments.Assignments[0].ResourceID, hostedGrantIDPrefix) {
		t.Fatalf("prepaid assignment=%+v", assignments.Assignments)
	}
	grant := assignments.Assignments[0].ResourceID
	prepaidManagementHTTP(t, fixture.baseURL, fixture.customer, http.MethodPut, path, `{"kind":"prepaid_access"}`, "", http.StatusOK)
	prepaidJSON(t, prepaidManagementHTTP(t, fixture.baseURL, fixture.customer, http.MethodGet, collection, "", "", http.StatusOK), &assignments)
	if len(assignments.Assignments) != 1 || assignments.Assignments[0].ResourceID != grant {
		t.Fatalf("repeated selection issued another grant: %+v", assignments.Assignments)
	}
	var issued map[string]any
	prepaidJSON(t, prepaidManagementHTTP(t, fixture.baseURL, fixture.customer, http.MethodGet, "/hosted-access-grants/"+grant, "", "", http.StatusOK), &issued)
	if issued["billing_account_id"] != billing || issued["tenant_id"] != tenant || issued["provider"] != "openai" || issued["state"] != "active" {
		t.Fatalf("issued grant=%v", issued)
	}
	for _, removed := range []string{"catalog_revision", "offerings", "platform_connection_id"} {
		if _, present := issued[removed]; present {
			t.Fatalf("issued grant exposes %s: %v", removed, issued)
		}
	}
	secret := prepaidTenantSecret(t, fixture, fixture.customer, tenant)
	if body := prepaidCompletion(t, fixture.baseURL, secret, "prepaid-first", http.StatusOK); !strings.Contains(body, "prepaid result") {
		t.Fatalf("prepaid completion body=%s", body)
	}
	awaitHostedRuntimeState(t, "prepaid settlement", prepaidSettlements(t, fixture, billing, 1))
	if fixture.calls.Load() != 1 {
		t.Fatalf("upstream calls=%d", fixture.calls.Load())
	}
	// No operator request was necessary for this account.
	var revisions int64
	if err := fixture.runtime.database.database.Model(&managedHostedGrantRevisionRecord{}).Where("grant_id = ? AND actor_user_id = ?", grant, "prepaid-customer").Count(&revisions).Error; err != nil || revisions != 1 {
		t.Fatalf("grant issuance audit count=%d error=%v", revisions, err)
	}
}

func TestPrepaidAccessIsolationSuspensionAndDetach(t *testing.T) {
	fixture := newPrepaidSelfServiceFixture(t)
	tenant, billing := prepaidAccount(t, fixture, fixture.customer, "customer")
	otherTenant, otherBilling := prepaidAccount(t, fixture, fixture.other, "other")
	seedHostedFundsFor(t, fixture.runtime.database, billing, 500)
	path := "/tenants/" + tenant + "/connections/openai"
	otherPath := "/tenants/" + otherTenant + "/connections/openai"
	prepaidManagementHTTP(t, fixture.baseURL, fixture.other, http.MethodPut, path, `{"kind":"prepaid_access"}`, "", http.StatusNotFound)
	prepaidManagementHTTP(t, fixture.baseURL, fixture.customer, http.MethodPut, path, `{"kind":"prepaid_access"}`, "", http.StatusOK)
	prepaidManagementHTTP(t, fixture.baseURL, fixture.other, http.MethodPut, otherPath, `{"kind":"prepaid_access"}`, "", http.StatusOK)
	secret := prepaidTenantSecret(t, fixture, fixture.customer, tenant)
	otherSecret := prepaidTenantSecret(t, fixture, fixture.other, otherTenant)

	// The other account spends only its own empty balance.
	prepaidCompletion(t, fixture.baseURL, otherSecret, "other-unfunded", http.StatusPaymentRequired)
	if fixture.calls.Load() != 0 {
		t.Fatalf("unfunded account reached the provider: calls=%d", fixture.calls.Load())
	}
	prepaidManagementHTTP(t, fixture.baseURL, fixture.other, http.MethodGet, "/billing-accounts/"+billing+"/prepaid-access", "", "", http.StatusNotFound)

	accessPath := "/billing-accounts/" + billing + "/prepaid-access"
	var access struct {
		BillingAccountID string `json:"billing_account_id"`
		State            string `json:"state"`
		Revision         uint64 `json:"revision"`
	}
	prepaidJSON(t, prepaidManagementHTTP(t, fixture.baseURL, fixture.customer, http.MethodGet, accessPath, "", "", http.StatusOK), &access)
	if access.BillingAccountID != billing || access.State != "active" || access.Revision != 1 {
		t.Fatalf("initial prepaid access=%+v", access)
	}
	suspend := `{"state":"suspended","revision":1,"reason":"Payment review"}`
	prepaidManagementHTTP(t, fixture.baseURL, fixture.customer, http.MethodPatch, accessPath, suspend, "", http.StatusForbidden)
	for _, invalid := range []string{`{"state":"suspended","revision":1,"reason":""}`, `{"state":"reconciliation_required","revision":1,"reason":"Invalid"}`, `{"state":"suspended","revision":0,"reason":"Invalid"}`} {
		prepaidManagementHTTP(t, fixture.baseURL, fixture.operator, http.MethodPatch, accessPath, invalid, "", http.StatusBadRequest)
	}
	prepaidManagementHTTP(t, fixture.baseURL, fixture.operator, http.MethodPatch, accessPath, `{"state":"active","revision":1,"reason":"No change"}`, "", http.StatusConflict)
	prepaidJSON(t, prepaidManagementHTTP(t, fixture.baseURL, fixture.operator, http.MethodPatch, accessPath, suspend, "", http.StatusOK), &access)
	if access.State != "suspended" || access.Revision != 2 {
		t.Fatalf("suspended prepaid access=%+v", access)
	}
	prepaidManagementHTTP(t, fixture.baseURL, fixture.operator, http.MethodPatch, accessPath, suspend, "", http.StatusConflict)
	prepaidCompletion(t, fixture.baseURL, secret, "suspended-request", http.StatusForbidden)
	if fixture.calls.Load() != 0 {
		t.Fatalf("suspended account reached the provider: calls=%d", fixture.calls.Load())
	}
	// A suspended account can still select prepaid access; admission stays closed.
	prepaidManagementHTTP(t, fixture.baseURL, fixture.customer, http.MethodPut, path, `{"kind":"prepaid_access"}`, "", http.StatusOK)
	prepaidJSON(t, prepaidManagementHTTP(t, fixture.baseURL, fixture.operator, http.MethodPatch, accessPath, `{"state":"active","revision":2,"reason":"Review complete"}`, "", http.StatusOK), &access)
	if access.State != "active" || access.Revision != 3 {
		t.Fatalf("resumed prepaid access=%+v", access)
	}
	var audits int64
	if err := fixture.runtime.database.database.Model(&managedPrepaidAccessRevisionRecord{}).Where("billing_account_id = ?", billing).Count(&audits).Error; err != nil || audits != 2 {
		t.Fatalf("prepaid access audit count=%d error=%v", audits, err)
	}
	prepaidCompletion(t, fixture.baseURL, secret, "resumed-request", http.StatusOK)
	awaitHostedRuntimeState(t, "resumed settlement", prepaidSettlements(t, fixture, billing, 1))

	// Detaching revokes the issued grant; the tenant can select again.
	var assignments struct {
		Assignments []managedProviderAssignment `json:"assignments"`
	}
	prepaidJSON(t, prepaidManagementHTTP(t, fixture.baseURL, fixture.customer, http.MethodGet, "/tenants/"+tenant+"/connections", "", "", http.StatusOK), &assignments)
	grant := assignments.Assignments[0].ResourceID
	prepaidManagementHTTP(t, fixture.baseURL, fixture.customer, http.MethodDelete, path+"?clear_defaults=true", "", "", http.StatusNoContent)
	var revoked struct {
		State    string `json:"state"`
		Revision uint64 `json:"revision"`
	}
	prepaidJSON(t, prepaidManagementHTTP(t, fixture.baseURL, fixture.customer, http.MethodGet, "/hosted-access-grants/"+grant, "", "", http.StatusOK), &revoked)
	if revoked.State != "revoked" || revoked.Revision != 2 {
		t.Fatalf("detached grant=%+v", revoked)
	}
	before := fixture.calls.Load()
	prepaidCompletion(t, fixture.baseURL, secret, "detached-request", http.StatusConflict)
	if fixture.calls.Load() != before {
		t.Fatal("detached prepaid access reached the provider")
	}
	prepaidManagementHTTP(t, fixture.baseURL, fixture.customer, http.MethodPut, path, `{"kind":"prepaid_access"}`, "", http.StatusOK)
	prepaidJSON(t, prepaidManagementHTTP(t, fixture.baseURL, fixture.customer, http.MethodGet, "/tenants/"+tenant+"/connections", "", "", http.StatusOK), &assignments)
	if len(assignments.Assignments) != 1 || assignments.Assignments[0].ResourceID == grant {
		t.Fatalf("reselection reused the revoked grant: %+v", assignments.Assignments)
	}
	// The removed operator grant routes stay closed.
	prepaidManagementHTTP(t, fixture.baseURL, fixture.operator, http.MethodPost, "/hosted-access-grants", `{}`, "operator-grant", http.StatusNotFound)
	prepaidManagementHTTP(t, fixture.baseURL, fixture.operator, http.MethodPatch, "/hosted-access-grants/"+grant, `{"state":"active","revision":2,"reason":"Restore"}`, "", http.StatusNotFound)
	_ = otherBilling
}

func TestPrepaidAccessContinuesAcrossCatalogRevisions(t *testing.T) {
	fixture := newPrepaidSelfServiceFixture(t)
	tenant, billing := prepaidAccount(t, fixture, fixture.customer, "customer")
	seedHostedFundsFor(t, fixture.runtime.database, billing, 500)
	prepaidManagementHTTP(t, fixture.baseURL, fixture.customer, http.MethodPut, "/tenants/"+tenant+"/connections/openai", `{"kind":"prepaid_access"}`, "", http.StatusOK)
	secret := prepaidTenantSecret(t, fixture, fixture.customer, tenant)
	revised := fixture.runtime.configuration
	catalog := revised.ProviderCatalog
	catalog.modelCatalog.Revision = "revised-" + catalog.modelCatalog.Revision
	revised.ProviderCatalog = catalog
	baseURL := servePrepaidApplication(t, revised, fixture.runtime.store)
	prepaidCompletion(t, baseURL, secret, "revised-catalog", http.StatusOK)
	awaitHostedRuntimeState(t, "revised catalog settlement", prepaidSettlements(t, fixture, billing, 1))
}

// setPrepaidAccountState sets the prepaid access state of a billing account
// as the operator endpoint does, without an audit revision.
func setPrepaidAccountState(t *testing.T, database *gormManagedTenantDatabase, billingAccountID, state string) {
	t.Helper()
	account := managedFundsAccountRecord{BillingAccountID: billingAccountID, State: fundsAccountActive, RemainderNumerator: "0", RemainderDenominator: "1", CreatedAt: time.Now().UTC()}
	if err := database.database.Omit(clause.Associations).Clauses(clause.OnConflict{DoNothing: true}).Create(&account).Error; err != nil {
		t.Fatal(err)
	}
	if err := database.database.Model(&managedFundsAccountRecord{}).Where("billing_account_id = ?", billingAccountID).Update("state", state).Error; err != nil {
		t.Fatal(err)
	}
}
