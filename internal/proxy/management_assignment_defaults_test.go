package proxy_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/tyemirov/llm-proxy/internal/proxy"
	"github.com/tyemirov/llm-proxy/internal/testfixtures"
)

type assignmentTenantDefaults struct {
	Provider              string `json:"provider"`
	Model                 string `json:"model"`
	TranscriptionProvider string `json:"transcription_provider"`
	TranscriptionModel    string `json:"transcription_model"`
	SpeechProvider        string `json:"speech_provider"`
	SpeechModel           string `json:"speech_model"`
	SystemPrompt          string `json:"system_prompt"`
	ReasoningEffort       string `json:"reasoning_effort"`
}

func assignmentProfileDefaults(t *testing.T, body []byte) assignmentTenantDefaults {
	t.Helper()
	var profile struct {
		Tenant struct {
			Defaults assignmentTenantDefaults `json:"defaults"`
		} `json:"tenant"`
	}
	if err := json.Unmarshal(body, &profile); err != nil {
		t.Fatal(err)
	}
	return profile.Tenant.Defaults
}

func TestProviderAssignmentSetsUnsetTenantDefaults(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusBadGateway)
	}))
	defer upstream.Close()
	catalog := testfixtures.ProviderCatalog(t)
	configuration := proxy.Configuration{ProviderCatalog: catalog, Endpoints: providerEndpoints(upstream.URL, proxy.ProviderNameOpenAI, proxy.ProviderNameAnthropic)}
	databasePath := filepath.Join(t.TempDir(), "assignment-defaults.db")
	server := httptest.NewServer(newManagementRouterWithDatabasePath(t, configuration, databasePath))
	defer server.Close()
	operator := managementSessionCookieWithEmail(t, "assignment-defaults-operator", testManagementAdminEmail)
	owner := managementSessionCookie(t, "assignment-defaults-owner")
	createTenant := func(name string) string {
		response := requireHostedHTTP(t, server, owner, http.MethodPost, "/tenants", fmt.Sprintf(`{"name":%q}`, name), "", http.StatusCreated)
		var created struct {
			Tenant struct {
				ID string `json:"id"`
			} `json:"tenant"`
		}
		if err := json.Unmarshal(response.body, &created); err != nil || created.Tenant.ID == "" {
			t.Fatalf("tenant creation: %s", response.body)
		}
		return created.Tenant.ID
	}
	createConnection := func(name, provider string) string {
		body := fmt.Sprintf(`{"name":%q,"provider":%q,"version":0,"fields":{"api_key":"sk-assignment-%s"}}`, name, provider, provider)
		return hostedResourceID(t, requireHostedHTTP(t, server, owner, http.MethodPost, "/connections", body, name, http.StatusCreated))
	}
	assign := func(tenant, provider, kind, resource string) assignmentTenantDefaults {
		body := fmt.Sprintf(`{"kind":%q,"resource_id":%q}`, kind, resource)
		return assignmentProfileDefaults(t, requireHostedHTTP(t, server, owner, http.MethodPut, "/tenants/"+tenant+"/connections/"+provider, body, "", http.StatusOK).body)
	}
	persisted := func(tenant string) assignmentTenantDefaults {
		return assignmentProfileDefaults(t, requireHostedHTTP(t, server, owner, http.MethodGet, "/tenants/"+tenant, "", "", http.StatusOK).body)
	}
	openAIConnection := createConnection("OpenAI", proxy.ProviderNameOpenAI)
	anthropicConnection := createConnection("Anthropic", proxy.ProviderNameAnthropic)

	t.Run("account connection sets every unset default it supports", func(t *testing.T) {
		tenant := createTenant("Connection defaults")
		want := assignmentTenantDefaults{Provider: proxy.ProviderNameOpenAI, Model: proxy.DefaultModel, TranscriptionProvider: proxy.ProviderNameOpenAI, TranscriptionModel: proxy.DefaultTranscriptionModel}
		if got := assign(tenant, proxy.ProviderNameOpenAI, "account_connection", openAIConnection); got != want {
			t.Fatalf("assignment defaults=%+v want=%+v", got, want)
		}
		if got := persisted(tenant); got != want {
			t.Fatalf("persisted defaults=%+v want=%+v", got, want)
		}
	})

	t.Run("account connection preserves saved defaults", func(t *testing.T) {
		tenant := createTenant("Saved defaults")
		first := assign(tenant, proxy.ProviderNameAnthropic, "account_connection", anthropicConnection)
		if first.Provider != proxy.ProviderNameAnthropic || first.Model == "" || first.TranscriptionProvider != "" {
			t.Fatalf("first assignment defaults=%+v", first)
		}
		want := first
		want.TranscriptionProvider, want.TranscriptionModel = proxy.ProviderNameOpenAI, proxy.DefaultTranscriptionModel
		if got := assign(tenant, proxy.ProviderNameOpenAI, "account_connection", openAIConnection); got != want {
			t.Fatalf("second assignment defaults=%+v want=%+v", got, want)
		}
		if got := persisted(tenant); got != want {
			t.Fatalf("persisted defaults=%+v want=%+v", got, want)
		}
	})

	t.Run("repeated assignment leaves changed defaults alone", func(t *testing.T) {
		tenant := createTenant("Repeated assignment")
		assign(tenant, proxy.ProviderNameOpenAI, "account_connection", openAIConnection)
		changed := fmt.Sprintf(`{"provider":%q,"model":%q,"transcription_provider":"","transcription_model":"","speech_provider":"","speech_model":"","system_prompt":"","reasoning_effort":""}`, proxy.ProviderNameOpenAI, proxy.DefaultModel)
		requireHostedHTTP(t, server, owner, http.MethodPut, "/tenants/"+tenant+"/defaults", changed, "", http.StatusOK)
		want := assignmentTenantDefaults{Provider: proxy.ProviderNameOpenAI, Model: proxy.DefaultModel}
		if got := assign(tenant, proxy.ProviderNameOpenAI, "account_connection", openAIConnection); got != want {
			t.Fatalf("repeated assignment defaults=%+v want=%+v", got, want)
		}
		if got := persisted(tenant); got != want {
			t.Fatalf("persisted defaults=%+v want=%+v", got, want)
		}
	})

	t.Run("hosted grant sets only defaults within its scope", func(t *testing.T) {
		tenant := createTenant("Hosted defaults")
		account := hostedResourceID(t, requireHostedHTTP(t, server, owner, http.MethodPost, "/billing-accounts", `{"currency":"USD"}`, "assignment-defaults-billing", http.StatusCreated))
		platform := hostedResourceID(t, requireHostedHTTP(t, server, operator, http.MethodPost, "/platform-connections", `{"name":"Hosted","provider":"openai","fields":{"api_key":"sk-platform-openai"}}`, "assignment-defaults-platform", http.StatusCreated))
		grantIntent := fmt.Sprintf(`{"billing_account_id":%q,"tenant_id":%q,"platform_connection_id":%q,"catalog_revision":%q,"offerings":[{"model":%q,"operations":["text"]}],"reason":"Assignment defaults"}`, account, tenant, platform, catalog.ModelCatalog().Revision, proxy.DefaultModel)
		grant := hostedResourceID(t, requireHostedHTTP(t, server, operator, http.MethodPost, "/hosted-access-grants", grantIntent, "assignment-defaults-grant", http.StatusCreated))
		want := assignmentTenantDefaults{Provider: proxy.ProviderNameOpenAI, Model: proxy.DefaultModel}
		if got := assign(tenant, proxy.ProviderNameOpenAI, "hosted_access_grant", grant); got != want {
			t.Fatalf("hosted assignment defaults=%+v want=%+v", got, want)
		}
		if got := persisted(tenant); got != want {
			t.Fatalf("persisted defaults=%+v want=%+v", got, want)
		}
	})
}
