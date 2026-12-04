package proxy_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/tyemirov/llm-proxy/internal/openapitest"
	"github.com/tyemirov/llm-proxy/internal/proxy"
	"github.com/tyemirov/llm-proxy/internal/testhttp"
)

func TestClientTextDiscoveryTenantEligibilityAndExecution(t *testing.T) {
	var capturedModel string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Model string `json:"model"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		capturedModel = body.Model
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"id":"private-discovery-result","status":"completed","output_text":"discovery works"}`)
	}))
	defer upstream.Close()
	router := newManagementRouter(t, proxy.Configuration{Endpoints: providerEndpoints(upstream.URL, proxy.ProviderNameOpenAI)})
	owner := managementSessionCookie(t, "text-discovery-owner")
	account := requestManagementAccount(t, router, owner)
	connectedTenant := account.Tenants[0].ID
	disconnectedTenant := createManagementTenant(t, router, owner, "Disconnected").Tenant.ID
	saveManagementProviderKey(t, router, owner, connectedTenant, "sk-discovery-owned", proxy.DefaultModel, "")
	connectedSecret := generateManagementTenantSecret(t, router, owner, connectedTenant)
	disconnectedSecret := generateManagementTenantSecret(t, router, owner, disconnectedTenant)
	server := httptest.NewServer(router)
	defer server.Close()
	contract, err := openapitest.Load("../../docs/openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var selected struct {
		ID       string                       `json:"id"`
		Offering proxy.PublicProviderOffering `json:"llm_proxy_text_offering"`
	}
	for _, scenario := range []struct {
		name, secret string
		connected    bool
	}{{"connected", connectedSecret, true}, {"disconnected", disconnectedSecret, false}} {
		request, err := testhttp.NewBearerRequest(http.MethodGet, server.URL+"/v1/models", nil, scenario.secret)
		if err != nil {
			t.Fatal(err)
		}
		response, err := server.Client().Do(request)
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(response.Body)
		response.Body.Close()
		if err != nil || response.StatusCode != 200 {
			t.Fatalf("%s discovery status=%d error=%v", scenario.name, response.StatusCode, err)
		}
		if err := contract.ValidateResponse("/v1/models", http.MethodGet, response.StatusCode, response.Header, data); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(data), "sk-discovery-owned") || strings.Contains(string(data), scenario.secret) {
			t.Fatal("discovery leaked credentials")
		}
		var result struct {
			Data []struct {
				ID       string                        `json:"id"`
				Offering *proxy.PublicProviderOffering `json:"llm_proxy_text_offering"`
			} `json:"data"`
		}
		if err := json.Unmarshal(data, &result); err != nil {
			t.Fatal(err)
		}
		if !scenario.connected {
			if len(result.Data) != 0 {
				t.Fatalf("unconnected tenant saw %d executable routes", len(result.Data))
			}
			continue
		}
		for _, model := range result.Data {
			if model.ID == "openai/"+proxy.DefaultModel {
				if model.Offering == nil {
					t.Fatal("text model omitted executable offering")
				}
				selected.ID, selected.Offering = model.ID, *model.Offering
			}
			if model.ID == "openai/"+proxy.DefaultTranscriptionModel && model.Offering != nil {
				t.Fatal("dictation model advertised text offering")
			}
		}
	}
	if selected.ID == "" || selected.Offering.Provider != "openai" || selected.Offering.Model != proxy.DefaultModel || selected.Offering.Identifier == "" || selected.Offering.OutputTokenLimit <= 0 || len(selected.Offering.ReasoningEfforts) == 0 || len(selected.Offering.Controls) == 0 || len(selected.Offering.Limits) == 0 {
		t.Fatalf("incomplete executable offering: %+v", selected)
	}
	publicResponse, err := server.Client().Get(server.URL + proxy.PublicCapabilitiesPath)
	if err != nil {
		t.Fatal(err)
	}
	var publicCatalog struct {
		Offerings []proxy.PublicProviderOffering `json:"offerings"`
	}
	decodeError := json.NewDecoder(publicResponse.Body).Decode(&publicCatalog)
	publicResponse.Body.Close()
	if decodeError != nil || publicResponse.StatusCode != 200 {
		t.Fatal("public catalog read failed")
	}
	matched := false
	for _, offering := range publicCatalog.Offerings {
		if offering.Identifier == selected.Offering.Identifier {
			matched = true
			if !reflect.DeepEqual(offering, selected.Offering) {
				t.Fatal("tenant text projection diverged from canonical catalog fields")
			}
		}
	}
	if !matched {
		t.Fatal("tenant text offering absent from canonical catalog")
	}
	payload, err := json.Marshal(map[string]any{"model": selected.ID, "messages": []map[string]string{{"role": "user", "content": "Use discovered route"}}, "max_tokens": 16, "reasoning_effort": selected.Offering.ReasoningEfforts[0]})
	if err != nil {
		t.Fatal(err)
	}
	request, err := testhttp.NewBearerRequest(http.MethodPost, server.URL+"/v1/chat/completions", strings.NewReader(string(payload)), connectedSecret)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := server.Client().Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, _ := io.ReadAll(response.Body)
	if response.StatusCode != 200 || capturedModel != selected.Offering.Model || !strings.Contains(string(body), "discovery works") {
		t.Fatalf("discovered route execution status=%d model=%s body=%s", response.StatusCode, capturedModel, body)
	}
}
