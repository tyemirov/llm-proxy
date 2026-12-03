package proxy

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestClientTextDiscoveryHostedModelAndOperationScope(t *testing.T) {
	catalog := internalCanonicalProviderCatalog()
	registry := newProviderRegistry(Configuration{ProviderCatalog: catalog})
	var models []string
	for _, offering := range catalog.ModelCatalog().Offerings {
		if offering.Provider == ProviderNameOpenAI && slices.Contains(offering.Operations, ModelOperationText) {
			models = append(models, offering.Model)
		}
	}
	if len(models) < 2 {
		t.Fatal("fixture requires two enabled OpenAI text offerings")
	}
	for _, selected := range models[:2] {
		t.Run(selected, func(t *testing.T) {
			requestTenant := managedTenantForInternalTest("tenant-"+selected, "tenant-key")
			requestTenant.providerSettings = map[providerID]managedProviderSettings{providerID(ProviderNameOpenAI): {hostedGrantID: "grant-" + selected, hostedGrantState: hostedGrantActive, hostedOfferings: []hostedGrantOffering{{Model: selected, Operations: []string{ModelOperationText}}, {Model: DefaultTranscriptionModel, Operations: []string{ModelOperationDictation}}}}}
			response := httptest.NewRecorder()
			ctx, _ := gin.CreateTestContext(response)
			ctx.Request = httptest.NewRequest(http.MethodGet, "/v1/models", nil)
			ctx.Set(contextKeyTenant, requestTenant)
			openAIModelsHandler(catalog, registry)(ctx)
			var result struct {
				Data []struct {
					ID       string                  `json:"id"`
					Offering *PublicProviderOffering `json:"llm_proxy_text_offering"`
				} `json:"data"`
			}
			if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			texts := 0
			for _, record := range result.Data {
				if record.ID != "openai/"+selected && record.ID != "openai/"+DefaultTranscriptionModel {
					t.Fatalf("model outside hosted grant: %s", record.ID)
				}
				if record.Offering != nil {
					texts++
					if record.Offering.Model != selected || !slices.Contains(record.Offering.Capabilities, ModelOperationText) {
						t.Fatalf("wrong hosted offering: %+v", record.Offering)
					}
				}
				if record.ID == "openai/"+DefaultTranscriptionModel && record.Offering != nil {
					t.Fatal("dictation-only grant exposed text eligibility")
				}
			}
			if texts != 1 {
				t.Fatalf("executable text offerings=%d want=1", texts)
			}
		})
	}
	for _, state := range []hostedGrantState{hostedGrantSuspended, hostedGrantRevoked} {
		requestTenant := managedTenantForInternalTest("tenant-inactive", "tenant-key")
		requestTenant.providerSettings = map[providerID]managedProviderSettings{providerID(ProviderNameOpenAI): {
			hostedGrantID: "grant-inactive", hostedGrantState: state,
			hostedOfferings: []hostedGrantOffering{{Model: models[0], Operations: []string{ModelOperationText}}},
		}}
		response := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(response)
		ctx.Request = httptest.NewRequest(http.MethodGet, "/v1/models", nil)
		ctx.Set(contextKeyTenant, requestTenant)
		openAIModelsHandler(catalog, registry)(ctx)
		var result struct {
			Data []json.RawMessage `json:"data"`
		}
		if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil || len(result.Data) != 0 {
			t.Fatalf("inactive grant %s returned executable models: %s", state, response.Body.String())
		}
	}
}
