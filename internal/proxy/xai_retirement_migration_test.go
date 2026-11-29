package proxy

import (
	"fmt"
	"reflect"
	"testing"

	"gorm.io/gorm/clause"
)

var xaiRetirementMappings = []textRetirementMapping{
	{source: "grok-build-0.1", target: "grok-4.5"},
	{source: "grok-code-fast", target: "grok-4.5"},
	{source: "grok-code-fast-1", target: "grok-4.5"},
	{source: "grok-code-fast-1-0825", target: "grok-4.5"},
	{source: "grok-latest", target: ModelNameGrok43, effort: "none"},
}

func TestXAIRetirementStartupPreservesSelectedState(t *testing.T) {
	for _, predecessor := range []bool{false, true} {
		t.Run(fmt.Sprintf("predecessor-%t", predecessor), func(t *testing.T) {
			database, tenants, profiles, usage := textRetirementDatabase(t, ProviderNameXAI, xaiRetirementMappings, managedOpenAIGPT56CutoverVersion, predecessor)
			for range 2 {
				if err := initializeManagedTenantSchema(database, internalManagedProviderKeyCipher(), internalManagementProviderRegistry()); err != nil {
					t.Fatal(err)
				}
				for index, mapping := range xaiRetirementMappings {
					wantTenant, wantProfile := tenants[index], profiles[index]
					wantTenant.DefaultModel, wantProfile.TextModel = mapping.target, mapping.target
					var tenant managedTenantRecord
					var profile managedProviderProfileRecord
					if err := database.Where(&managedTenantRecord{TenantID: wantTenant.TenantID}).First(&tenant).Error; err != nil {
						t.Fatal(err)
					}
					if err := database.Where(&managedProviderProfileRecord{TenantID: wantProfile.TenantID, ProviderID: ProviderNameXAI}).First(&profile).Error; err != nil {
						t.Fatal(err)
					}
					if !reflect.DeepEqual(tenant, wantTenant) || !reflect.DeepEqual(profile, wantProfile) {
						t.Fatalf("source %s changed values outside its selected model", mapping.source)
					}
				}
				var retainedUsage []managedUsageEventRecord
				if err := database.Order(clause.OrderByColumn{Column: clause.Column{Name: managedUsageIDColumn}}).Find(&retainedUsage).Error; err != nil {
					t.Fatal(err)
				}
				if !reflect.DeepEqual(retainedUsage, usage) {
					t.Fatal("xAI model cutover changed historical usage identity or accounting")
				}
				var marker managedSchemaMigrationRecord
				if err := database.Where(&managedSchemaMigrationRecord{Version: managedCatalogRefreshVersion}).First(&marker).Error; err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}

func TestXAIRetirementBeforeProviderRename(t *testing.T) {
	for _, mapping := range xaiRetirementMappings {
		t.Run(mapping.source, func(t *testing.T) {
			fixture := newManagedXAIProviderMigrationFixture(t)
			if err := fixture.database.Model(&managedTenantRecord{}).Where(&managedTenantRecord{TenantID: fixture.tenant.TenantID}).UpdateColumns(map[string]any{
				"default_model": mapping.source, "default_reasoning_effort": mapping.effort,
			}).Error; err != nil {
				t.Fatal(err)
			}
			if err := fixture.database.Model(&managedProviderAPIKeyRecord{}).Where(&managedProviderAPIKeyRecord{TenantID: fixture.tenant.TenantID, ProviderID: retiredGrokProviderIdentifier}).UpdateColumn("text_model", mapping.source).Error; err != nil {
				t.Fatal(err)
			}
			if err := fixture.database.Create(&managedSchemaMigrationRecord{Version: managedModelIdentitySchemaVersion, AppliedAt: fixture.tenant.CreatedAt}).Error; err != nil {
				t.Fatal(err)
			}
			for range 2 {
				if err := initializeManagedTenantSchema(fixture.database, fixture.providerKeyCipher, fixture.providers); err != nil {
					t.Fatal(err)
				}
				var tenant managedTenantRecord
				var profile managedProviderProfileRecord
				if err := fixture.database.Where(&managedTenantRecord{TenantID: fixture.tenant.TenantID}).First(&tenant).Error; err != nil {
					t.Fatal(err)
				}
				if err := fixture.database.Where(&managedProviderProfileRecord{TenantID: tenant.TenantID, ProviderID: ProviderNameXAI}).First(&profile).Error; err != nil {
					t.Fatal(err)
				}
				wantTenant := fixture.tenant
				wantTenant.DefaultProvider, wantTenant.DefaultModel = ProviderNameXAI, mapping.target
				wantTenant.DefaultReasoningEffort = mapping.effort
				wantTenant.DefaultTranscriptionProvider = ProviderNameXAI
				if !reflect.DeepEqual(tenant, wantTenant) {
					t.Fatalf("provider rename and model cutover changed retained tenant state: got defaults=%+v want=%+v", tenant.defaults(), wantTenant.defaults())
				}
				if profile.TextModel != mapping.target || profile.SystemPrompt != fixture.providerKey.SystemPrompt || profile.CreatedAt != fixture.providerKey.CreatedAt || profile.UpdatedAt != fixture.providerKey.UpdatedAt {
					t.Fatal("provider rename and model cutover changed retained profile state")
				}
				field := assignedConnectionFieldForTest(t, fixture.database, tenant.TenantID, ProviderNameXAI, CatalogCredentialAPIKey)
				credential, err := fixture.providerKeyCipher.decryptConnectionValue(field.ConnectionID, ProviderNameXAI, CatalogCredentialAPIKey, field.Value)
				if err != nil || credential != "sk-grok" || field.CreatedAt != fixture.providerKey.CreatedAt || field.UpdatedAt != fixture.providerKey.UpdatedAt {
					t.Fatalf("provider rename changed retained credential: %v", err)
				}
				var historicalUsage managedUsageEventRecord
				if err := fixture.database.Where(&managedUsageEventRecord{ID: fixture.usage.ID}).First(&historicalUsage).Error; err != nil {
					t.Fatal(err)
				}
				if historicalUsage != managedUsageRecordWithoutRoute(fixture.usage) {
					t.Fatal("provider rename changed historical accounting")
				}
			}
		})
	}
}

func TestXAIRetirementAcceptedRequestReadback(t *testing.T) {
	for _, mapping := range xaiRetirementMappings {
		t.Run(mapping.source, func(t *testing.T) {
			testRetiredTextSelectionReadback(t, ProviderNameXAI, mapping.source)
		})
	}
}
