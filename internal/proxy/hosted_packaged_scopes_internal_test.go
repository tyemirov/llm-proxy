package proxy

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tyemirov/llm-proxy/internal/testfixtures/catalogdata"
	"gopkg.in/yaml.v3"
)

type packagedHostedConfiguration struct {
	Payments struct {
		CheckoutEnabled bool `yaml:"checkout_enabled"`
	} `yaml:"payments"`
	Hosted struct {
		Offerings []packagedHostedOffering `yaml:"offerings"`
	} `yaml:"hosted"`
}

type packagedHostedOffering struct {
	Provider        string                 `yaml:"provider"`
	Model           string                 `yaml:"model"`
	Operation       string                 `yaml:"operation"`
	MaximumAttempts uint32                 `yaml:"maximum_attempts"`
	Conditions      CatalogPriceConditions `yaml:"conditions"`
}

// F131 enables each text offering that can bound a reservation. The operator
// chooses one service condition set and authorizes one attempt per offering.
func TestPackagedHostedScopesCoverEveryBoundedTextOffering(t *testing.T) {
	packaged := readPackagedHostedConfiguration(t)
	if !packaged.Payments.CheckoutEnabled {
		t.Fatal("the packaged configuration closes funding checkout")
	}
	configured := map[hostedOfferingKey]packagedHostedOffering{}
	for _, scope := range packaged.Hosted.Offerings {
		key := hostedOfferingKey{scope.Provider, scope.Model, scope.Operation}
		if _, duplicate := configured[key]; duplicate {
			t.Fatalf("duplicate hosted.offerings entry for %v", key)
		}
		configured[key] = scope
	}

	catalog := internalShippedProviderCatalog(t)
	registry := newProviderRegistry(Configuration{ProviderCatalog: catalog})
	asOf := hostedInventoryVerificationTime(t, catalog.modelCatalog)
	bounded := 0
	for _, price := range catalog.modelCatalog.Prices {
		if price.Operation != ModelOperationText {
			continue
		}
		key := hostedOfferingKey{price.Provider, price.Model, price.Operation}
		selected, listed := configured[key]
		delete(configured, key)
		if !price.Available {
			if listed {
				t.Errorf("remove %v from hosted.offerings, price unavailable: %s", key, price.UnavailableReason)
			}
			continue
		}

		var choices []packagedHostedOffering
		var exclusions []string
		for _, candidate := range hostedInventoryCandidates(price) {
			settings, err := newHostedRuntimeSettings(&HostedConfiguration{Offerings: []HostedOfferingConfiguration{HostedOfferingConfiguration(candidate)}}, catalog.modelCatalog)
			if err != nil {
				t.Fatalf("configure hosted scope %v: %v", key, err)
			}
			resolved := settings.offerings[key]
			codec := registry.definitions[providerID(price.Provider)].transports[resolved.transport].responseCodec
			reason, err := hostedInventoryExclusion(resolved.text, codec, price.Rates, asOf)
			if err != nil {
				t.Errorf("check %v price schedule: %v", key, err)
				continue
			}
			if reason != "" {
				t.Logf("%v excluded from prepaid access: %s", key, reason)
				exclusions = append(exclusions, reason)
				continue
			}
			choices = append(choices, candidate)
		}
		if len(choices) == 0 {
			if listed && len(exclusions) != 0 {
				t.Errorf("remove %v from hosted.offerings or correct its reservation bounds: %s", key, strings.Join(exclusions, ", "))
			}
			continue
		}
		bounded++
		if !slices.Contains(choices, selected) {
			document, err := yaml.Marshal(choices)
			if err != nil {
				t.Fatal(err)
			}
			t.Errorf("set one %v entry under hosted.offerings in %s, eligible at %s:\n%s", key, catalogdata.ShippedConfig, asOf.Format(time.DateOnly), document)
		}
	}
	for key := range configured {
		t.Errorf("remove %v from hosted.offerings, no active catalog text route", key)
	}
	if bounded == 0 {
		t.Fatal("the catalog has no text offering with a bounded reservation")
	}
	t.Logf("checked %d bounded text offerings at %s and their price transitions", bounded, asOf.Format(time.DateOnly))
}

func readPackagedHostedConfiguration(t *testing.T) packagedHostedConfiguration {
	t.Helper()
	var packaged packagedHostedConfiguration
	if err := yaml.Unmarshal(catalogdata.YAML(t, catalogdata.ShippedConfig), &packaged); err != nil {
		t.Fatalf("decode packaged configuration: %v", err)
	}
	return packaged
}

// Take one common checkpoint from the active catalog. A later verification
// anywhere in the catalog must expose a stale price on an older route.
func hostedInventoryVerificationTime(t testing.TB, catalog ModelCatalog) time.Time {
	t.Helper()
	var latest string
	for _, price := range catalog.Prices {
		latest = max(latest, price.LastVerified)
	}
	at, err := time.Parse(time.DateOnly, latest)
	if err != nil {
		t.Fatalf("read catalog price verification date: %v", err)
	}
	return at
}

func hostedInventoryConditions(conditions CatalogPriceConditions) CatalogPriceConditions {
	conditions = categoricalPriceConditions(conditions)
	conditions.CacheClass = ""
	return conditions
}

func hostedInventoryCandidates(price CatalogPriceDescriptor) []packagedHostedOffering {
	var choices []packagedHostedOffering
	for _, rate := range price.Rates {
		candidate := packagedHostedOffering{price.Provider, price.Model, price.Operation, 1, hostedInventoryConditions(rate.Conditions)}
		if !slices.Contains(choices, candidate) {
			choices = append(choices, candidate)
		}
	}
	return choices
}

// I357 permits consistently unbounded offerings to stay outside prepaid access.
// Once a price bounds a reservation, every interval must do so. The first start
// and final expiry also exercise rejection outside the published schedule.
func hostedInventoryExclusion(scope *hostedTextPriceScope, codec string, rates []CatalogPriceRate, asOf time.Time) (string, error) {
	var boundaries []time.Time
	openEnded := false
	for _, rate := range rates {
		if hostedInventoryConditions(rate.Conditions) != scope.conditions {
			continue
		}
		if rate.Conditions.EffectiveFrom == "" {
			return "", fmt.Errorf("%s requires effective_from for hosted admission", rate.Component)
		}
		boundaries = append(boundaries, catalogPriceTime(rate.Conditions.EffectiveFrom))
		if rate.Conditions.EffectiveUntil == "" {
			openEnded = true
		} else {
			boundaries = append(boundaries, catalogPriceTime(rate.Conditions.EffectiveUntil))
		}
	}
	slices.SortFunc(boundaries, time.Time.Compare)
	boundaries = slices.Compact(boundaries)
	first, last := boundaries[0], boundaries[len(boundaries)-1]
	if !openEnded && !asOf.Before(last) {
		return "", fmt.Errorf("price expired at %s, catalog verification is %s", last, asOf)
	}
	checks := []time.Time{asOf}
	for _, boundary := range boundaries {
		checks = append(checks, boundary.Add(-time.Nanosecond), boundary)
	}
	var unbounded error
	bounded := false
	for _, at := range checks {
		err := hostedInventoryAdmission(scope, codec, rates, at)
		if at.Before(first) || (!openEnded && !at.Before(last)) {
			if !errors.Is(err, ErrCatalogRatingUnavailable) {
				return "", fmt.Errorf("want unavailable price outside schedule at %s, got %v", at, err)
			}
			continue
		}
		if err == nil {
			bounded = true
		} else if errors.Is(err, ErrCatalogRatingUnavailable) {
			if unbounded == nil {
				unbounded = fmt.Errorf("cannot reserve at %s: %w", at, err)
			}
		} else {
			return "", fmt.Errorf("check admission at %s: %w", at, err)
		}
	}
	if unbounded != nil {
		if bounded {
			return "", fmt.Errorf("gap in hosted price coverage: %w", unbounded)
		}
		return unbounded.Error(), nil
	}
	if asOf.Before(first) {
		return fmt.Sprintf("price starts at %s after catalog verification", first), nil
	}
	return "", nil
}

// A successful reservation alone cannot tell which side of a rate change
// supplied its prices. Compare the retained schedule with the YAML intervals.
func hostedInventoryAdmission(scope *hostedTextPriceScope, codec string, rates []CatalogPriceRate, at time.Time) error {
	snapshot, bounds, err := scope.pricing(codec, at, false, hostedTextRequestLimits{})
	if err != nil {
		return err
	}
	if _, err := newHostedPriceAdmission(snapshot, bounds, scope.maximumAttempts); err != nil {
		return err
	}
	for _, rate := range rates {
		if hostedInventoryConditions(rate.Conditions) != scope.conditions || slices.Contains(snapshot.excludedComponents, rate.Component) {
			continue
		}
		start, end := rate.Conditions.EffectiveFrom, rate.Conditions.EffectiveUntil
		want := !at.Before(catalogPriceTime(start)) && (end == "" || at.Before(catalogPriceTime(end)))
		selected := slices.ContainsFunc(snapshot.components, func(component catalogSnapshotComponent) bool {
			return slices.Contains(component.rates, rate)
		})
		if selected != want {
			return fmt.Errorf("%s rate %s from %s until %s selected=%t, want %t", rate.Component, rate.Rate, start, end, selected, want)
		}
	}
	return nil
}
