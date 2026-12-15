package proxy

import (
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestHostedInventorySpeechFinancialAcceptance(t *testing.T) {
	for _, route := range hostedInventorySpeechRoutes(t) {
		offering := route.offering
		t.Run(offering.Provider+"/"+offering.Model, func(t *testing.T) {
			database, _, management, _ := newHostedRatingFixture(t)
			upstream, calls := route.upstream(t)
			pricing := controlledSpeechFundsConfiguration(t, route.catalog.ModelCatalog(), offering, route.operation)
			server, worker, intent := route.serve(t, database, upstream.URL, pricing)
			hostedSpeechHTTP(t, server, "unfunded", intent, http.StatusPaymentRequired)
			if calls.Load() != 0 {
				t.Fatal("unfunded speech reached the provider")
			}
			seedHostedFunds(t, database, 500)
			for index, mode := range route.modes {
				body := intent
				if mode == "timed" {
					body = strings.Replace(body, `"timestamps":false`, `"timestamps":true`, 1)
				}
				accepted := hostedSpeechHTTP(t, server, mode, body, http.StatusAccepted)
				id := accepted["operation_id"].(string)
				// The fixture ceiling is 100 provider units at USD 0.004 per unit.
				before := int64(500 - index*6)
				assertHostedFundsBalance(t, database, before, before-52)
				if replay := hostedSpeechHTTP(t, server, mode, body, http.StatusOK); replay["operation_id"] != id {
					t.Fatal("queued replay changed identity")
				}
				worker.runOperation("funded-speech", id)
				if result := hostedMediaWorkerStatus(t, server, id); result["state"] != MediaOperationStateSucceeded {
					t.Fatalf("funded speech result=%v", result)
				}
				for range 2 {
					if err := database.reconcileHostedFunds(t.Context(), time.Now().UTC()); err != nil {
						t.Fatal(err)
					}
				}
				worker.runOperation("duplicate-speech", id)
				hostedSpeechHTTP(t, server, mode, body, http.StatusOK)
				// Each response costs USD 0.05 and charges USD 0.065. The second
				// settlement consumes the retained half-cent without double rounding.
				total := int64(494)
				numerator, denominator := "1", "200"
				if index == 1 {
					total = 487
					numerator, denominator = "0", "1"
				}
				assertHostedFundsBalance(t, database, total, total)
				assertFundsCreditRemainder(t, database, numerator, denominator)
			}
			charges := ratingHTTPExchange(t, management, http.MethodGet, "/billing-accounts/billing-journal/charges", "", http.StatusOK)["charges"].([]any)
			if len(charges) != len(route.modes) || calls.Load() != int64(len(route.modes)) {
				t.Fatalf("charges=%d provider calls=%d expected=%d", len(charges), calls.Load(), len(route.modes))
			}
			for _, value := range charges {
				charge := value.(map[string]any)
				if charge["state"] != chargeRated || !reflect.DeepEqual(charge["customer_charge"], map[string]any{"numerator": "13", "denominator": "200"}) || !reflect.DeepEqual(charge["rating"].(map[string]any)["provider_cost"], map[string]any{"numerator": "1", "denominator": "20"}) {
					t.Fatalf("speech charge=%v", charge)
				}
			}
		})
	}
}

func hostedSpeechFundsConfiguration(t *testing.T, offering ProviderOffering, operation string) func(*mediaOperationService) {
	t.Helper()
	return controlledSpeechFundsConfiguration(t, internalCanonicalProviderCatalog().ModelCatalog(), offering, operation)
}

// The synthetic price and ceiling belong only to the detached admission catalog.
// Keep service dispatch and its registered adapters on the unmodified offering.
func controlledSpeechFundsConfiguration(t *testing.T, catalog ModelCatalog, offering ProviderOffering, operation string) func(*mediaOperationService) {
	t.Helper()
	for index := range catalog.Offerings {
		route := &catalog.Offerings[index]
		if route.Provider == offering.Provider && route.Model == offering.Model {
			maximum := 100
			route.Limits = append(route.Limits, CatalogLimit{ID: "character_cost", Unit: "provider_units", Value: &maximum})
		}
	}
	for index := range catalog.Prices {
		price := &catalog.Prices[index]
		if price.Provider == offering.Provider && price.Model == offering.Model && price.Operation == operation {
			*price = CatalogPriceDescriptor{Provider: price.Provider, Model: price.Model, Operation: operation, Available: true, Source: "https://example.com/controlled-speech-rates", LastVerified: "2026-09-23", Rates: []CatalogPriceRate{{Component: "character_cost", Currency: "USD", Rate: "0.004", Unit: "USD/provider_unit", Conditions: CatalogPriceConditions{EffectiveFrom: "2026-09-01T00:00:00Z"}}}}
		}
	}
	settings, err := newHostedRuntimeSettings(&HostedConfiguration{Offerings: []HostedOfferingConfiguration{{Provider: offering.Provider, Model: offering.Model, Operation: operation, MaximumAttempts: 1}}}, catalog)
	if err != nil {
		t.Fatal(err)
	}
	return func(service *mediaOperationService) {
		service.hostedAdmission = settings.mediaAdmission(service.providers)
	}
}
