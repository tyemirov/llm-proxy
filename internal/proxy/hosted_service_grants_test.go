package proxy_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tyemirov/llm-proxy/internal/proxy"
	"go.uber.org/zap"
)

func TestHostedPrepaidServicesUseExplicitOperationsWithoutModels(t *testing.T) {
	for _, provider := range []string{"elevenlabs", "alignment-fixture"} {
		t.Run(provider, func(t *testing.T) {
			upstream := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				if request.Method != http.MethodGet || request.URL.Path != "/v1/user/subscription" {
					t.Errorf("unexpected verification: %s %s", request.Method, request.URL.Path)
				}
				writer.Header().Set("Content-Type", "application/json")
				fmt.Fprint(writer, elevenQuotaFixture)
			}))
			t.Cleanup(upstream.Close)
			catalog := elevenResourceCatalog(t, provider, upstream.URL)
			service := func(operation string) proxy.HostedOfferingConfiguration {
				return proxy.HostedOfferingConfiguration{Provider: provider, Operation: operation, MaximumAttempts: 1}
			}
			configuration := proxy.Configuration{ProviderCatalog: catalog, Hosted: &proxy.HostedConfiguration{Offerings: []proxy.HostedOfferingConfiguration{
				service("pronunciation_dictionary_creation"), service("audio_alignment"),
			}}}
			router := newManagementRouter(t, configuration)
			server := httptest.NewServer(router)
			t.Cleanup(server.Close)
			operator := managementSessionCookieWithEmail(t, "service-operator", testManagementAdminEmail)
			owner := managementSessionCookie(t, "service-owner")
			tenant := requestManagementAccount(t, router, owner).Tenants[0].ID
			requireHostedHTTP(t, server, owner, http.MethodPost, "/billing-accounts", `{"currency":"USD"}`, "billing", http.StatusCreated)
			platformIntent := fmt.Sprintf(`{"name":"Service account","provider":%q,"fields":{"resource_token":"service-fixture-secret"}}`, provider)
			requireHostedHTTP(t, server, operator, http.MethodPost, "/platform-connections", platformIntent, "platform", http.StatusCreated)
			selected := requireHostedHTTP(t, server, owner, http.MethodPut, "/tenants/"+tenant+"/connections/"+provider, prepaidAccessIntent, "", http.StatusOK)
			var profile struct {
				Providers []struct {
					ID               string            `json:"id"`
					PrepaidOfferings []json.RawMessage `json:"prepaid_offerings"`
				} `json:"providers"`
			}
			if err := json.Unmarshal(selected.body, &profile); err != nil {
				t.Fatal(err)
			}
			found := false
			for _, entry := range profile.Providers {
				if entry.ID != provider {
					continue
				}
				found = true
				if len(entry.PrepaidOfferings) != 1 || string(entry.PrepaidOfferings[0]) != `{"operations":["audio_alignment","pronunciation_dictionary_creation"]}` {
					t.Fatalf("service offerings invented a model or lost an operation: %s", selected.body)
				}
			}
			if !found {
				t.Fatalf("profile omits the service provider: %s", selected.body)
			}
			grant := prepaidGrantID(t, server, owner, tenant, provider)
			read := requireHostedHTTP(t, server, owner, http.MethodGet, "/hosted-access-grants/"+grant, "", "", http.StatusOK)
			if strings.Contains(string(read.body), "offerings") || !strings.Contains(string(read.body), fmt.Sprintf(`"provider":%q`, provider)) {
				t.Fatalf("service grant carries offerings or lost its provider: %s", read.body)
			}
			for name, invalid := range map[string][]proxy.HostedOfferingConfiguration{
				"model with service": {{Provider: provider, Model: "eleven_multilingual_v2", Operation: "audio_alignment", MaximumAttempts: 1}},
				"blank model":        {{Provider: provider, Model: " ", Operation: "audio_alignment", MaximumAttempts: 1}},
				"text without model": {service(proxy.ModelOperationText)},
				"unknown service":    {service("not-a-service")},
				"duplicate service":  {service("audio_alignment"), service("audio_alignment")},
				"no attempts":        {{Provider: provider, Operation: "audio_alignment"}},
				"no offering":        {},
			} {
				t.Run(name, func(t *testing.T) {
					rejected := configuration
					rejected.Hosted = &proxy.HostedConfiguration{Offerings: invalid}
					path := filepath.Join(t.TempDir(), "rejected.db")
					if _, err := buildRouterWithCatalogs(t, managementConfigurationWithDatabasePath(rejected, path), zap.NewNop().Sugar()); err == nil || !strings.Contains(err.Error(), "configure hosted") {
						t.Fatalf("hosted configuration accepted an invalid service scope: %v", err)
					}
				})
			}
		})
	}
}
