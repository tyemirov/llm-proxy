package proxy

import (
	"fmt"
	"reflect"
	"testing"

	"gorm.io/gorm/clause"
)

var geminiExactRouteMappings = []textRetirementMapping{
	{source: "gemini-3.5-flash", target: "gemini-3.6-flash", effort: "low"},
	{source: "gemini-3.7-flash", target: "gemini-3.8-flash", effort: "high"},
}

func TestGeminiExactRouteMigrationStartup(t *testing.T) {
	for _, scenario := range []struct {
		provider string
		mappings []textRetirementMapping
	}{
		{provider: ProviderNameGemini, mappings: geminiExactRouteMappings},
		{provider: "vertex", mappings: []textRetirementMapping{{source: "gemini-3.5-flash", target: "gemini-3.5-flash"}}},
	} {
		for _, predecessor := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/predecessor-%t", scenario.provider, predecessor), func(t *testing.T) {
				database, tenants, profiles, usage := textRetirementDatabase(t, scenario.provider, scenario.mappings, managedOpenAIGPT56CutoverVersion, predecessor)
				for range 2 {
					if err := initializeManagedTenantSchema(database, internalManagedProviderKeyCipher(), internalManagementProviderRegistry()); err != nil {
						t.Fatal(err)
					}
					for index, mapping := range scenario.mappings {
						wantTenant, wantProfile := tenants[index], profiles[index]
						wantTenant.DefaultModel, wantProfile.TextModel = mapping.target, mapping.target
						var tenant managedTenantRecord
						var profile managedProviderProfileRecord
						if err := database.Where(&managedTenantRecord{TenantID: wantTenant.TenantID}).First(&tenant).Error; err != nil {
							t.Fatal(err)
						}
						if err := database.Where(&managedProviderProfileRecord{TenantID: wantProfile.TenantID, ProviderID: scenario.provider}).First(&profile).Error; err != nil {
							t.Fatal(err)
						}
						if !reflect.DeepEqual(tenant, wantTenant) || !reflect.DeepEqual(profile, wantProfile) {
							t.Fatalf("provider %s source %s changed values outside its selected model: tenant=%+v profile=%+v", scenario.provider, mapping.source, tenant, profile)
						}
					}
					var retainedUsage []managedUsageEventRecord
					if err := database.Order(clause.OrderByColumn{Column: clause.Column{Name: managedUsageIDColumn}}).Find(&retainedUsage).Error; err != nil {
						t.Fatal(err)
					}
					if !reflect.DeepEqual(retainedUsage, usage) {
						t.Fatalf("provider %s cutover changed historical usage identity or accounting", scenario.provider)
					}
					if scenario.provider == ProviderNameGemini {
						var marker managedSchemaMigrationRecord
						if err := database.Where(&managedSchemaMigrationRecord{Version: managedCatalogRefreshVersion}).First(&marker).Error; err != nil {
							t.Fatal(err)
						}
					}
				}
			})
		}
	}
}

func TestGeminiExactRouteMigrationAcceptedRequestReadback(t *testing.T) {
	for _, mapping := range geminiExactRouteMappings {
		t.Run(mapping.source, func(t *testing.T) {
			testRetiredTextSelectionReadback(t, ProviderNameGemini, mapping.source)
		})
	}
}
