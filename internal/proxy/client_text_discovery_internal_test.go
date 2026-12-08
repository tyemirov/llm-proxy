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

func TestClientModelDiscoveryOperationFilter(t *testing.T) {
	catalog := internalCanonicalProviderCatalog()
	registry := newProviderRegistry(Configuration{ProviderCatalog: catalog})
	requestTenant := managedTenantForInternalTest("tenant-operation-filter", "tenant-key")
	requestTenant.providerSettings = map[providerID]managedProviderSettings{
		providerID(ProviderNameOpenAI): {hostedGrantID: "grant-filter", hostedGrantState: hostedGrantActive, hostedOfferings: []hostedGrantOffering{
			{Model: DefaultModel, Operations: []string{ModelOperationText}},
			{Model: DefaultTranscriptionModel, Operations: []string{ModelOperationDictation}},
		}},
		providerID(ProviderNameTypeSafe): {connectionValues: map[string]string{"api_key": "typesafe-filter-secret"}},
	}
	textID := ProviderNameOpenAI + "/" + DefaultModel
	dictationID := ProviderNameOpenAI + "/" + DefaultTranscriptionModel
	typedID := ModelNameJev1140
	type discoveredRecord struct {
		ID       string                  `json:"id"`
		Offering *PublicProviderOffering `json:"llm_proxy_text_offering"`
	}
	discover := func(t *testing.T, rawQuery string) (int, []discoveredRecord, map[string]any) {
		t.Helper()
		response := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(response)
		target := "/v1/models"
		if rawQuery != "" {
			target += "?" + rawQuery
		}
		ctx.Request = httptest.NewRequest(http.MethodGet, target, nil)
		ctx.Request = ctx.Request.WithContext(requestContextWithIdentifier(ctx.Request.Context(), "discovery-request"))
		ctx.Set(contextKeyTenant, requestTenant)
		openAIModelsHandler(catalog, registry)(ctx)
		var result struct {
			Data  []discoveredRecord `json:"data"`
			Error map[string]any     `json:"error"`
		}
		if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		return response.Code, result.Data, result.Error
	}
	identifiers := func(records []discoveredRecord) []string {
		values := make([]string, 0, len(records))
		for _, record := range records {
			values = append(values, record.ID)
		}
		return values
	}
	for _, scenario := range []struct {
		name, query string
		want        []string
		textRecords int
	}{
		{"no query keeps every operation", "", sortedStrings(typedID, dictationID, textID), 1},
		{"text", "operation=text", []string{textID}, 1},
		{"dictation", "operation=dictation", []string{dictationID}, 0},
		{"typed decision", "operation=typed_decision", []string{typedID}, 0},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			status, records, _ := discover(t, scenario.query)
			if status != http.StatusOK {
				t.Fatalf("status=%d", status)
			}
			got := identifiers(records)
			if !slices.Equal(got, scenario.want) {
				t.Fatalf("records=%v want=%v", got, scenario.want)
			}
			textRecords := 0
			for _, record := range records {
				if record.Offering != nil {
					textRecords++
					if record.ID != textID {
						t.Fatalf("text offering on %s", record.ID)
					}
				}
			}
			if textRecords != scenario.textRecords {
				t.Fatalf("text offerings=%d want=%d", textRecords, scenario.textRecords)
			}
		})
	}
	for _, scenario := range []struct {
		name, query, code string
		param             any
	}{
		{"unknown parameter", "kind=text", "unsupported_parameter", nil},
		{"unknown parameter beside operation", "operation=text&kind=text", "unsupported_parameter", nil},
		{"empty operation", "operation=", "invalid_value", "operation"},
		{"unknown operation", "operation=speech_generation", "invalid_value", "operation"},
		{"repeated operation", "operation=text&operation=text", "invalid_value", "operation"},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			status, records, failure := discover(t, scenario.query)
			if status != http.StatusBadRequest || records != nil {
				t.Fatalf("status=%d records=%v", status, records)
			}
			if failure["code"] != scenario.code || failure["param"] != scenario.param || failure["type"] != "invalid_request_error" {
				t.Fatalf("error=%v", failure)
			}
		})
	}
}

func TestProviderCatalogTypedDecisionOfferingsExcludeText(t *testing.T) {
	// Typed-decision records use a bare model identifier, so a shared offering
	// would publish a bare identifier in text discovery.
	typedDecisionOfferings := 0
	for _, offering := range internalCanonicalProviderCatalog().ModelCatalog().Offerings {
		if !slices.Contains(offering.Operations, ModelOperationTypedDecision) {
			continue
		}
		typedDecisionOfferings++
		if slices.Contains(offering.Operations, ModelOperationText) {
			t.Fatalf("offering %s/%s shares typed_decision and text", offering.Provider, offering.Model)
		}
	}
	if typedDecisionOfferings == 0 {
		t.Fatal("catalog has no typed_decision offering")
	}
}

func sortedStrings(values ...string) []string {
	slices.Sort(values)
	return values
}
