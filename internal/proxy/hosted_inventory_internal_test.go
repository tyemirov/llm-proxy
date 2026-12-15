package proxy

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func TestHostedInventoryAdmitsNewlyVerifiedOffering(t *testing.T) {
	catalog, conditions := hostedRatingTextCatalog()
	verified := hostedInventoryVerificationTime(t, catalog).AddDate(0, 0, 1)
	price := &catalog.Prices[0]
	price.LastVerified = verified.Format(time.DateOnly)
	for index := range price.Rates {
		price.Rates[index].Conditions.EffectiveFrom = verified.Format(time.RFC3339)
	}
	asOf := hostedInventoryVerificationTime(t, catalog)
	if !asOf.Equal(verified) {
		t.Fatalf("admission checkpoint=%s, want latest verification %s", asOf, verified)
	}
	scope := hostedTextPriceScopeForTest(t, catalog, categoricalPriceConditions(conditions), 1)
	if _, err := scope.admission(CatalogProtocolOpenAIResponses, asOf, false, hostedTextRequestLimits{}); err != nil {
		t.Fatalf("newly verified text offering should bound a reservation: %v", err)
	}
}

func TestHostedInventoryPriceTransitions(t *testing.T) {
	for _, test := range []struct {
		name        string
		successor   time.Duration
		terminal    bool
		verifyLater bool
		wantError   string
	}{
		{name: "seamless successor"},
		{name: "one second gap", successor: time.Second, wantError: "gap in hosted price coverage"},
		{name: "terminal expiry", terminal: true},
		{name: "expired before next verification", terminal: true, verifyLater: true, wantError: "price expired"},
	} {
		t.Run(test.name, func(t *testing.T) {
			catalog, conditions := hostedRatingTextCatalog()
			verified := hostedInventoryVerificationTime(t, catalog)
			transition := verified.AddDate(0, 0, 1)
			price := &catalog.Prices[0]
			successor := slices.Clone(price.Rates)
			for index := range price.Rates {
				price.Rates[index].Conditions.EffectiveUntil = transition.Format(time.RFC3339)
				successor[index].Conditions.EffectiveFrom = transition.Add(test.successor).Format(time.RFC3339)
				successor[index].Rate = "5"
			}
			if !test.terminal {
				price.Rates = append(price.Rates, successor...)
			}
			if test.verifyLater {
				verified = transition.AddDate(0, 0, 1)
			}
			scope := hostedTextPriceScopeForTest(t, catalog, categoricalPriceConditions(conditions), 1)
			reason, err := hostedInventoryExclusion(scope, CatalogProtocolOpenAIResponses, price.Rates, verified)
			if reason != "" {
				t.Fatalf("unexpected price exclusion: %s", reason)
			}
			if test.wantError == "" {
				if err != nil {
					t.Fatal(err)
				}
			} else if err == nil || !strings.Contains(err.Error(), test.wantError) {
				t.Fatalf("error=%v want %q", err, test.wantError)
			}
		})
	}
}

func TestHostedInventoryOffersOnlyBoundedServiceConditions(t *testing.T) {
	catalog, conditions := hostedRatingTextCatalog()
	price := &catalog.Prices[0]
	priority := slices.Clone(price.Rates)
	for index := range priority {
		priority[index].Conditions.ServiceTier = "priority"
		priority[index].Conditions.InputTokens.MaximumExclusive = 10
	}
	price.Rates = append(price.Rates, priority...)
	asOf := hostedInventoryVerificationTime(t, catalog)
	var eligible []CatalogPriceConditions
	for _, candidate := range hostedInventoryCandidates(*price) {
		scope := hostedTextPriceScopeForTest(t, catalog, candidate.Conditions, candidate.MaximumAttempts)
		reason, err := hostedInventoryExclusion(scope, CatalogProtocolOpenAIResponses, price.Rates, asOf)
		if err != nil {
			t.Fatal(err)
		}
		if reason == "" {
			eligible = append(eligible, candidate.Conditions)
		}
	}
	if !slices.Equal(eligible, []CatalogPriceConditions{categoricalPriceConditions(conditions)}) {
		t.Fatalf("eligible service conditions=%v, want only the complete token schedule", eligible)
	}
}
