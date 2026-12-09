package proxy

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"gopkg.in/yaml.v3"
)

// packagedHostedScopesDecisionTime fixes the catalog evaluation instant at the
// F131 operator decision. Catalog refresh owns later price intervals.
var packagedHostedScopesDecisionTime = time.Date(2026, time.December, 7, 0, 0, 0, 0, time.UTC)

type packagedHostedConfiguration struct {
	Payments struct {
		CheckoutEnabled bool `yaml:"checkout_enabled"`
	} `yaml:"payments"`
	Hosted struct {
		Offerings []struct {
			Provider        string                 `yaml:"provider"`
			Model           string                 `yaml:"model"`
			Operation       string                 `yaml:"operation"`
			MaximumAttempts uint32                 `yaml:"maximum_attempts"`
			Conditions      CatalogPriceConditions `yaml:"conditions"`
		} `yaml:"offerings"`
	} `yaml:"hosted"`
}

// F131: the operator enabled prepaid provider access for every catalog text
// offering whose price bounds a funds reservation. A catalog change that adds
// or removes such an offering updates the packaged scopes in the same change.
func TestPackagedHostedScopesCoverEveryBoundedTextOffering(t *testing.T) {
	packaged := readPackagedHostedConfiguration(t)
	if !packaged.Payments.CheckoutEnabled {
		t.Fatal("the packaged configuration closes funding checkout")
	}
	catalog := internalCanonicalProviderCatalog()
	registry := newProviderRegistry(Configuration{ProviderCatalog: catalog})
	boundedReservation := func(scope HostedOfferingConfiguration) error {
		settings, err := newHostedRuntimeSettings(&HostedConfiguration{Offerings: []HostedOfferingConfiguration{scope}}, catalog.modelCatalog)
		if err != nil {
			return err
		}
		resolved := settings.offerings[hostedOfferingKey{scope.Provider, scope.Model, scope.Operation}]
		codec := registry.definitions[providerID(scope.Provider)].transports[resolved.transport].responseCodec
		snapshot, bounds, err := resolved.text.pricing(codec, packagedHostedScopesDecisionTime, false, hostedTextRequestLimits{})
		if err != nil {
			return err
		}
		_, err = snapshot.MaximumCharge(bounds, scope.MaximumAttempts)
		return err
	}

	expected := map[string]HostedOfferingConfiguration{}
	for _, price := range catalog.modelCatalog.Prices {
		if price.Operation != ModelOperationText || !price.Available {
			continue
		}
		conditions := categoricalPriceConditions(price.Rates[0].Conditions)
		conditions.CacheClass = ""
		for _, rate := range price.Rates {
			rateConditions := categoricalPriceConditions(rate.Conditions)
			rateConditions.CacheClass = ""
			if rateConditions != conditions {
				t.Fatalf("%s/%s has several service conditions; select one scope explicitly", price.Provider, price.Model)
			}
		}
		scope := HostedOfferingConfiguration{Provider: price.Provider, Model: price.Model, Operation: ModelOperationText, MaximumAttempts: 1, Conditions: conditions}
		if boundedReservation(scope) == nil {
			expected[price.Provider+"/"+price.Model] = scope
		}
	}
	if len(expected) == 0 {
		t.Fatal("the catalog has no text offering with a bounded reservation")
	}

	configured := map[string]HostedOfferingConfiguration{}
	for _, offering := range packaged.Hosted.Offerings {
		scope := HostedOfferingConfiguration{Provider: offering.Provider, Model: offering.Model, Operation: offering.Operation, MaximumAttempts: offering.MaximumAttempts, Conditions: offering.Conditions}
		key := offering.Provider + "/" + offering.Model
		if _, duplicate := configured[key]; duplicate {
			t.Fatalf("duplicate packaged scope %s", key)
		}
		configured[key] = scope
		if err := boundedReservation(scope); err != nil {
			t.Errorf("packaged scope %s cannot bound a funds reservation: %v", key, err)
		}
	}
	for key, scope := range expected {
		if configured[key] != scope {
			t.Errorf("packaged scope %s=%+v, want %s", key, configured[key], packagedHostedScopeYAML(scope))
		}
	}
	for key := range configured {
		if _, wanted := expected[key]; !wanted {
			t.Errorf("packaged scope %s is not a bounded catalog text offering", key)
		}
	}
}

func readPackagedHostedConfiguration(t *testing.T) packagedHostedConfiguration {
	t.Helper()
	_, sourceFile, _, _ := runtime.Caller(0)
	document, err := os.ReadFile(filepath.Join(filepath.Dir(sourceFile), "..", "..", "configs", "config.yml"))
	if err != nil {
		t.Fatalf("read packaged configuration: %v", err)
	}
	var packaged packagedHostedConfiguration
	if err := yaml.Unmarshal(document, &packaged); err != nil {
		t.Fatalf("decode packaged configuration: %v", err)
	}
	return packaged
}

func packagedHostedScopeYAML(scope HostedOfferingConfiguration) string {
	encoded, _ := yaml.Marshal(scope.Conditions)
	return fmt.Sprintf("provider: %s, model: %s, operation: %s, maximum_attempts: %d, conditions: %s", scope.Provider, scope.Model, scope.Operation, scope.MaximumAttempts, encoded)
}
