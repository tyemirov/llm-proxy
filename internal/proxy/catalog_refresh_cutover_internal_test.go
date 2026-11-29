package proxy

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func catalogRefreshHostedFixture(t *testing.T, source string, scope []byte) (*gorm.DB, managedTenantRecord) {
	t.Helper()
	database, tenants, _, _ := textRetirementDatabase(t, ProviderNameAnthropic, []textRetirementMapping{{source: source, target: "claude-sonnet-5"}}, managedOpenAIGPT56CutoverVersion, false)
	tenant := tenants[0]
	assignment := managedTenantConnectionRecord{TenantID: tenant.TenantID, ProviderID: ProviderNameAnthropic}
	if err := database.Where(&assignment).Delete(&managedTenantConnectionRecord{}).Error; err != nil {
		t.Fatal(err)
	}
	seedCatalogRefreshHostedGrant(t, database, tenant, ProviderNameAnthropic, scope)
	return database, tenant
}

func seedCatalogRefreshHostedGrant(t *testing.T, database *gorm.DB, tenant managedTenantRecord, provider string, scope []byte) {
	t.Helper()
	now := tenant.CreatedAt
	for _, record := range []any{
		&managedBillingAccountRecord{ID: "billing-sonnet", OwnerUserID: tenant.OwnerUserID, Currency: "USD", CreationKeyDigest: strings.Repeat("b", 64), CreatedAt: now},
		&managedPlatformConnectionRecord{ID: "platform-sonnet", Provider: provider, Name: "Cutover fixture", Version: 1, CreatedAt: now, UpdatedAt: now},
		&managedPlatformCredentialRecord{ConnectionID: "platform-sonnet", Version: 1, Fields: []byte(`{}`), QualifiedAt: now, CreatedAt: now},
		&managedHostedGrantRecord{ID: "grant-sonnet", BillingAccountID: "billing-sonnet", TenantID: tenant.TenantID, PlatformConnectionID: "platform-sonnet", Provider: provider, CatalogRevision: "retained-sonnet-catalog", Offerings: scope, State: hostedGrantActive, Revision: 1, CreatedAt: now, UpdatedAt: now},
		&managedHostedGrantRevisionRecord{GrantID: "grant-sonnet", Revision: 1, State: hostedGrantActive, ActorUserID: "operator", Reason: "Retained model authorization", CreatedAt: now},
		&managedHostedTenantAssignmentRecord{TenantID: tenant.TenantID, ProviderID: provider, GrantID: "grant-sonnet", CreatedAt: now},
	} {
		if err := database.Omit(clause.Associations).Create(record).Error; err != nil {
			t.Fatal(err)
		}
	}
}

func catalogRefreshHostedState(t *testing.T, database *gorm.DB) string {
	t.Helper()
	state := struct {
		Selections  string
		Grants      []managedHostedGrantRecord
		Revisions   []managedHostedGrantRevisionRecord
		Assignments []managedHostedTenantAssignmentRecord
	}{Selections: openAIRetirementState(t, database)}
	for _, rows := range []any{&state.Grants, &state.Revisions, &state.Assignments} {
		if err := database.Find(rows).Error; err != nil {
			t.Fatal(err)
		}
	}
	encoded, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	return string(encoded)
}

func TestClaudeRetirementCatalogHostedAuthorization(t *testing.T) {
	for _, source := range []string{"claude-sonnet-4-5", "claude-sonnet-4-5-20250929"} {
		for _, scenario := range []struct {
			name, scope, failure string
		}{
			{name: "authorized target", scope: `[{"model":"claude-sonnet-5","operations":["text"]}]`},
			{name: "source only", scope: fmt.Sprintf(`[{"model":%q,"operations":["text"]}]`, source), failure: "reason=hosted_scope_ineligible"},
			{name: "different operation", scope: `[{"model":"claude-sonnet-5","operations":["dictation"]}]`, failure: "reason=hosted_scope_ineligible"},
			{name: "malformed scope", scope: `{"invalid":`, failure: "read grant grant-sonnet offerings"},
			{name: "assignment read failure", scope: `[{"model":"claude-sonnet-5","operations":["text"]}]`, failure: "controlled_sonnet_assignment_read"},
		} {
			t.Run(source+"/"+scenario.name, func(t *testing.T) {
				database, tenant := catalogRefreshHostedFixture(t, source, []byte(scenario.scope))
				before := catalogRefreshHostedState(t, database)
				writes := openAIRetirementObserveWrites(t, database)
				if scenario.name == "assignment read failure" {
					if err := database.Callback().Query().Before("gorm:query").Register("sonnet-assignment-read", func(tx *gorm.DB) {
						if tx.Statement.Schema != nil && tx.Statement.Schema.ModelType == reflect.TypeFor[managedHostedTenantAssignmentRecord]() && len(tx.Statement.Preloads) != 0 {
							tx.AddError(errors.New(scenario.failure))
						}
					}); err != nil {
						t.Fatal(err)
					}
				}
				err := initializeManagedTenantSchema(database, internalManagedProviderKeyCipher(), internalManagementProviderRegistry())
				if scenario.name == "assignment read failure" {
					if removeError := database.Callback().Query().Remove("sonnet-assignment-read"); removeError != nil {
						t.Fatal(removeError)
					}
				}
				if scenario.failure != "" {
					if !errors.Is(err, errManagedTenantSchemaMigration) || !strings.Contains(err.Error(), scenario.failure) || *writes != 0 {
						t.Fatalf("preflight error=%v writes=%d", err, *writes)
					}
					if strings.Contains(scenario.failure, "hosted_scope_ineligible") {
						for _, context := range []string{tenant.TenantID, "grant-sonnet", source, "claude-sonnet-5"} {
							if !strings.Contains(err.Error(), context) {
								t.Fatalf("preflight diagnostic lacks %q: %v", context, err)
							}
						}
					}
					if after := catalogRefreshHostedState(t, database); after != before {
						t.Fatal("failed hosted cutover changed retained state")
					}
					return
				}
				if err != nil {
					t.Fatal(err)
				}
				var current managedTenantRecord
				if err := database.Where(&managedTenantRecord{TenantID: tenant.TenantID}).First(&current).Error; err != nil {
					t.Fatal(err)
				}
				want := tenant
				want.DefaultModel = "claude-sonnet-5"
				if !reflect.DeepEqual(current, want) {
					t.Fatal("hosted cutover changed values outside the selected model")
				}
				var grant managedHostedGrantRecord
				if err := database.Where(&managedHostedGrantRecord{ID: "grant-sonnet"}).First(&grant).Error; err != nil {
					t.Fatal(err)
				}
				if string(grant.Offerings) != scenario.scope || grant.CatalogRevision != "retained-sonnet-catalog" || grant.Revision != 1 {
					t.Fatal("model cutover changed hosted authorization")
				}
				if err := initializeManagedTenantSchema(database, internalManagedProviderKeyCipher(), internalManagementProviderRegistry()); err != nil {
					t.Fatalf("repeated hosted startup: %v", err)
				}
			})
		}
	}
}

func TestGeminiExactRouteMigrationHostedProfileAuthorization(t *testing.T) {
	const source, target = "gemini-3.7-flash", "gemini-3.8-flash"
	for _, scenario := range []struct {
		name, selector, scope string
		blocked               bool
	}{
		{"source only", source, `[{"model":"gemini-3.7-flash","operations":["text"]}]`, true},
		{"normalized source only", " Gemini-3.7-FLASH\t", `[{"model":"gemini-3.7-flash","operations":["text"]}]`, true},
		{"replacement text scope", source, `[{"model":"gemini-3.7-flash","operations":["text"]},{"model":"gemini-3.8-flash","operations":["text"]}]`, false},
		{"replacement different operation", source, `[{"model":"gemini-3.7-flash","operations":["text"]},{"model":"gemini-3.8-flash","operations":["dictation"]}]`, true},
		{"source different operation", source, `[{"model":"gemini-3.7-flash","operations":["dictation"]}]`, false},
		{"unrelated scope", source, `[{"model":"gemini-3.6-flash","operations":["text"]}]`, false},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			database, tenants, _, _ := textRetirementDatabase(t, ProviderNameDeepSeek, []textRetirementMapping{{source: "deepseek-v4-pro", effort: "high"}}, managedOpenAIGPT56CutoverVersion, false)
			tenant := tenants[0]
			profile := managedProviderProfileRecord{TenantID: tenant.TenantID, ProviderID: ProviderNameGemini, TextModel: scenario.selector, SystemPrompt: "Retain Gemini prompt", CreatedAt: tenant.CreatedAt, UpdatedAt: tenant.UpdatedAt}
			if err := database.Create(&profile).Error; err != nil {
				t.Fatal(err)
			}
			seedCatalogRefreshHostedGrant(t, database, tenant, ProviderNameGemini, []byte(scenario.scope))
			before := catalogRefreshHostedState(t, database)
			writes := openAIRetirementObserveWrites(t, database)
			err := initializeManagedTenantSchema(database, internalManagedProviderKeyCipher(), internalManagementProviderRegistry())
			if scenario.blocked {
				if !errors.Is(err, errManagedTenantSchemaMigration) || !strings.Contains(err.Error(), "reason=hosted_scope_ineligible") || *writes != 0 {
					t.Fatalf("hosted profile preflight: error=%v writes=%d", err, *writes)
				}
				if after := catalogRefreshHostedState(t, database); after != before {
					t.Fatal("failed hosted cutover changed retained state")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			var gotProfile managedProviderProfileRecord
			if err := database.Where(&managedProviderProfileRecord{TenantID: tenant.TenantID, ProviderID: ProviderNameGemini}).First(&gotProfile).Error; err != nil {
				t.Fatal(err)
			}
			profile.TextModel = target
			if gotProfile != profile {
				t.Fatalf("hosted profile = %+v, want %+v", gotProfile, profile)
			}
			var grant managedHostedGrantRecord
			if err := database.Where(&managedHostedGrantRecord{ID: "grant-sonnet"}).First(&grant).Error; err != nil {
				t.Fatal(err)
			}
			if string(grant.Offerings) != scenario.scope || grant.Revision != 1 {
				t.Fatal("model cutover changed hosted authorization")
			}
		})
	}
}

func TestClaudeRetirementCatalogConflictingProfileEffort(t *testing.T) {
	database, tenants, _, _ := textRetirementDatabase(t, ProviderNameAnthropic, []textRetirementMapping{{source: "claude-sonnet-4-5", target: "claude-sonnet-5"}}, managedOpenAIGPT56CutoverVersion, false)
	if err := database.Model(&managedTenantRecord{}).Where(&managedTenantRecord{TenantID: tenants[0].TenantID}).UpdateColumns(map[string]any{
		"default_provider":         ProviderNameOpenAI,
		"default_model":            "gpt-6.2-sol",
		"default_reasoning_effort": "none",
	}).Error; err != nil {
		t.Fatal(err)
	}
	before := openAIRetirementState(t, database)
	writes := openAIRetirementObserveWrites(t, database)
	err := initializeManagedTenantSchema(database, internalManagedProviderKeyCipher(), internalManagementProviderRegistry())
	if !errors.Is(err, errManagedTenantSchemaMigration) || !strings.Contains(err.Error(), "scope=provider_profile") || !strings.Contains(err.Error(), "provider_reasoning_decision_required") || *writes != 0 {
		t.Fatalf("conflicting inherited profile effort: error=%v writes=%d", err, *writes)
	}
	if after := openAIRetirementState(t, database); after != before {
		t.Fatal("conflicting inherited effort changed retained selections")
	}
}

func TestClaudeRetirementCatalogMigratesDetachedProfile(t *testing.T) {
	const deepSeekPro = "deepseek-v4-pro"
	database, tenants, _, _ := textRetirementDatabase(t, ProviderNameDeepSeek, []textRetirementMapping{{source: deepSeekPro, effort: "none"}}, managedOpenAIGPT56CutoverVersion, false)
	tenant := tenants[0]
	profile := managedProviderProfileRecord{TenantID: tenant.TenantID, ProviderID: ProviderNameAnthropic, TextModel: "claude-sonnet-4-5", SystemPrompt: "Retain detached prompt", CreatedAt: tenant.CreatedAt, UpdatedAt: tenant.UpdatedAt}
	if err := database.Create(&profile).Error; err != nil {
		t.Fatal(err)
	}
	if err := initializeManagedTenantSchema(database, internalManagedProviderKeyCipher(), internalManagementProviderRegistry()); err != nil {
		t.Fatal(err)
	}
	var gotTenant managedTenantRecord
	if err := database.Preload("ConnectionAssignments").Where(&managedTenantRecord{TenantID: tenant.TenantID}).First(&gotTenant).Error; err != nil {
		t.Fatal(err)
	}
	if gotTenant.defaults() != tenant.defaults() || len(gotTenant.ConnectionAssignments) != 1 || gotTenant.ConnectionAssignments[0].ProviderID != ProviderNameDeepSeek {
		t.Fatalf("cutover changed the tenant default or assignments: %+v", gotTenant)
	}
	var gotProfile managedProviderProfileRecord
	if err := database.Where(&managedProviderProfileRecord{TenantID: tenant.TenantID, ProviderID: ProviderNameAnthropic}).First(&gotProfile).Error; err != nil {
		t.Fatal(err)
	}
	profile.TextModel = "claude-sonnet-5"
	if gotProfile != profile {
		t.Fatalf("detached profile = %+v, want %+v", gotProfile, profile)
	}
}

func TestClaudeRetirementCatalogConflictingHostedProfileEffort(t *testing.T) {
	const deepSeekPro = "deepseek-v4-pro"
	database, tenants, _, _ := textRetirementDatabase(t, ProviderNameDeepSeek, []textRetirementMapping{{source: deepSeekPro, effort: "none"}}, managedOpenAIGPT56CutoverVersion, false)
	tenant := tenants[0]
	profile := managedProviderProfileRecord{TenantID: tenant.TenantID, ProviderID: ProviderNameAnthropic, TextModel: "claude-sonnet-4-5", CreatedAt: tenant.CreatedAt, UpdatedAt: tenant.UpdatedAt}
	if err := database.Create(&profile).Error; err != nil {
		t.Fatal(err)
	}
	seedCatalogRefreshHostedGrant(t, database, tenant, ProviderNameAnthropic, []byte(`[{"model":"claude-sonnet-4-5","operations":["text"]},{"model":"claude-sonnet-5","operations":["text"]}]`))
	before := catalogRefreshHostedState(t, database)
	writes := openAIRetirementObserveWrites(t, database)
	err := initializeManagedTenantSchema(database, internalManagedProviderKeyCipher(), internalManagementProviderRegistry())
	if !errors.Is(err, errManagedTenantSchemaMigration) || !strings.Contains(err.Error(), "scope=provider_profile") || !strings.Contains(err.Error(), "provider_reasoning_decision_required") || *writes != 0 {
		t.Fatalf("conflicting hosted profile effort: error=%v writes=%d", err, *writes)
	}
	if after := catalogRefreshHostedState(t, database); after != before {
		t.Fatal("failed hosted cutover changed retained state")
	}
}

func TestClaudeRetirementCatalogNormalizesSavedProfiles(t *testing.T) {
	for _, predecessor := range []bool{false, true} {
		for _, source := range []string{"Claude-Sonnet-4-5", " \tCLAUDE-sonnet-4-5-20250929\u00a0"} {
			t.Run(fmt.Sprintf("predecessor-%t/%q", predecessor, source), func(t *testing.T) {
				const target = "claude-sonnet-5"
				database, _, profiles, _ := textRetirementDatabase(t, ProviderNameAnthropic, []textRetirementMapping{{source: target, effort: "high"}}, managedOpenAIGPT56CutoverVersion, predecessor)
				want := profiles[0]
				identity := managedProviderProfileRecord{TenantID: want.TenantID, ProviderID: want.ProviderID}
				if err := database.Model(&managedProviderProfileRecord{}).Where(&identity).UpdateColumn("text_model", source).Error; err != nil {
					t.Fatal(err)
				}
				for range 2 {
					if err := initializeManagedTenantSchema(database, internalManagedProviderKeyCipher(), internalManagementProviderRegistry()); err != nil {
						t.Fatal(err)
					}
					var profile managedProviderProfileRecord
					if err := database.Where(&identity).First(&profile).Error; err != nil {
						t.Fatal(err)
					}
					if profile != want {
						t.Fatalf("provider profile = %+v, want %+v", profile, want)
					}
				}
			})
		}
	}
}

func TestClaudeRetirementCatalogNormalizesPredecessorKeySelection(t *testing.T) {
	const target = "claude-sonnet-5"
	fixture := newManagedProviderConnectionsMigrationFixture(t, ProviderNameAnthropic, target, "")
	fixture.updatePredecessor(t, map[string]any{"text_model": " \tClaude-Sonnet-4-5 "})
	if err := fixture.database.Create(&managedSchemaMigrationRecord{Version: managedZAIProviderSchemaVersion, AppliedAt: fixture.predecessor.CreatedAt}).Error; err != nil {
		t.Fatal(err)
	}
	if err := initializeManagedTenantSchema(fixture.database, fixture.providerKeyCipher, fixture.providers); err != nil {
		t.Fatal(err)
	}
	var profile managedProviderProfileRecord
	if err := fixture.database.Where(&managedProviderProfileRecord{TenantID: fixture.predecessor.TenantID, ProviderID: ProviderNameAnthropic}).First(&profile).Error; err != nil {
		t.Fatal(err)
	}
	if profile.TextModel != target || profile.SystemPrompt != fixture.predecessor.SystemPrompt {
		t.Fatalf("predecessor key profile = %+v", profile)
	}
}

func TestClaudeRetirementCatalogChecksEffortAfterPredecessorMigrations(t *testing.T) {
	for _, scenario := range []struct {
		provider, source, replacement, model, wantEffort string
		failRead                                         bool
	}{
		{ProviderNameAnthropic, "claude-sonnet-4-5", "claude-sonnet-5", "deepseek-chat", "none", false},
		{ProviderNameAnthropic, "claude-sonnet-4-5", "claude-sonnet-5", "deepseek-reasoner", "high", false},
		{ProviderNameOpenAI, "gpt-4.1", "gpt-6.2-sol", "deepseek-chat", "none", false},
		{ProviderNameOpenAI, "gpt-4.1", "gpt-6.2-sol", "deepseek-reasoner", "high", false},
		{ProviderNameAnthropic, "claude-sonnet-4-5", "claude-sonnet-5", "deepseek-reasoner", "high", true},
	} {
		t.Run(fmt.Sprintf("%s/%s/read-error-%t", scenario.provider, scenario.model, scenario.failRead), func(t *testing.T) {
			mappings := []textRetirementMapping{{source: scenario.model, target: ModelNameDeepSeekFlash}}
			database, tenants, _, usage := textRetirementDatabase(t, ProviderNameDeepSeek, mappings, 0, true)
			if err := database.Model(&managedSchemaMigrationRecord{}).Where(&managedSchemaMigrationRecord{Version: managedOpenAITranscriptionSchemaVersion}).UpdateColumn("version", managedUsageDispositionSchemaVersion).Error; err != nil {
				t.Fatal(err)
			}
			tenant := tenants[0]
			profile := managedProviderProfileRecord{TenantID: tenant.TenantID, ProviderID: scenario.provider, TextModel: scenario.source, SystemPrompt: "Keep profile prompt", CreatedAt: tenant.CreatedAt, UpdatedAt: tenant.UpdatedAt}
			cipher := internalManagedProviderKeyCipher()
			encrypted, err := cipher.encryptConnection(strings.NewReader(strings.Repeat("n", 64)), tenant.TenantID, profile.ProviderID, "api_key", "fixture-sonnet-key")
			if err != nil {
				t.Fatal(err)
			}
			credential := managedProviderConnectionRecord{TenantID: tenant.TenantID, ProviderID: profile.ProviderID, FieldID: "api_key", Value: encrypted, CreatedAt: tenant.CreatedAt, UpdatedAt: tenant.UpdatedAt}
			for _, record := range []any{&profile, &credential} {
				if err := database.Create(record).Error; err != nil {
					t.Fatal(err)
				}
			}
			var markersBefore []managedSchemaMigrationRecord
			if err := database.Find(&markersBefore).Error; err != nil {
				t.Fatal(err)
			}
			fault := errors.New("migrated effort read rejected")
			if scenario.failRead {
				if err := database.Callback().Query().Before("gorm:query").Register("migrated-effort-read", func(tx *gorm.DB) {
					if tx.Statement.Table == managedTenantTable && reflect.DeepEqual(tx.Statement.Selects, []string{"default_reasoning_effort"}) {
						tx.AddError(fault)
					}
				}); err != nil {
					t.Fatal(err)
				}
			}
			err = initializeManagedTenantSchema(database, cipher, internalManagementProviderRegistry())
			var gotTenant managedTenantRecord
			var gotProfile managedProviderProfileRecord
			var gotUsage []managedUsageEventRecord
			if readErr := database.Where(&managedTenantRecord{TenantID: tenant.TenantID}).First(&gotTenant).Error; readErr != nil {
				t.Fatal(readErr)
			}
			if readErr := database.Where(&managedProviderProfileRecord{TenantID: tenant.TenantID, ProviderID: profile.ProviderID}).First(&gotProfile).Error; readErr != nil {
				t.Fatal(readErr)
			}
			if readErr := database.Find(&gotUsage).Error; readErr != nil || !reflect.DeepEqual(gotUsage, usage) {
				t.Fatalf("historical usage changed: %v", readErr)
			}
			if scenario.wantEffort == "none" || scenario.failRead {
				if !errors.Is(err, errManagedTenantSchemaMigration) || !strings.Contains(err.Error(), `scope=provider_profile`) {
					t.Fatalf("expected a scoped migration failure, got %v", err)
				}
				if scenario.failRead && !errors.Is(err, fault) || !scenario.failRead && !strings.Contains(err.Error(), `effort="none"`) {
					t.Fatalf("unexpected migration failure: %v", err)
				}
				if !reflect.DeepEqual(gotTenant, tenant) || !reflect.DeepEqual(gotProfile, profile) || database.Migrator().HasTable(&managedAccountConnectionRecord{}) {
					t.Fatal("incompatible projected effort changed predecessor state")
				}
				var markersAfter []managedSchemaMigrationRecord
				if err := database.Find(&markersAfter).Error; err != nil || !reflect.DeepEqual(markersBefore, markersAfter) {
					t.Fatalf("migration markers changed: %v", err)
				}
				var retainedCredential managedProviderConnectionRecord
				if err := database.Where(&managedProviderConnectionRecord{TenantID: tenant.TenantID, ProviderID: profile.ProviderID}).First(&retainedCredential).Error; err != nil || !reflect.DeepEqual(credential, retainedCredential) {
					t.Fatalf("predecessor credential changed: %v", err)
				}
				return
			}
			if err != nil || gotTenant.DefaultModel != ModelNameDeepSeekFlash || gotTenant.DefaultReasoningEffort != scenario.wantEffort || gotProfile.TextModel != scenario.replacement || gotProfile.SystemPrompt != profile.SystemPrompt {
				t.Fatalf("compatible effort failed: tenant=%+v profile=%+v error=%v", gotTenant.defaults(), gotProfile, err)
			}
		})
	}
}

func TestClaudeRetirementCatalogCombinedCutoverRollback(t *testing.T) {
	database, tenants, _, _ := openAIRetirementDatabase(t, false)
	profile := managedProviderProfileRecord{TenantID: tenants[0].TenantID, ProviderID: ProviderNameAnthropic, TextModel: "claude-sonnet-4-5", SystemPrompt: "Retain Sonnet instructions", CreatedAt: tenants[0].CreatedAt, UpdatedAt: tenants[0].UpdatedAt}
	if err := database.Create(&profile).Error; err != nil {
		t.Fatal(err)
	}
	if err := database.Model(&managedTenantRecord{}).Where(&managedTenantRecord{TenantID: tenants[0].TenantID}).UpdateColumn("default_reasoning_effort", "high").Error; err != nil {
		t.Fatal(err)
	}
	before := openAIRetirementState(t, database)
	fault := errors.New("controlled_sonnet_completion_record_failure")
	openAIRecorded, sonnetRecorded := false, false
	if err := database.Callback().Create().Before("gorm:create").Register("sonnet-completion-record", func(tx *gorm.DB) {
		record, ok := tx.Statement.Dest.(*managedSchemaMigrationRecord)
		if !ok {
			return
		}
		if record.Version == managedOpenAIGPT56CutoverVersion {
			openAIRecorded = true
		}
		if record.Version == managedCatalogRefreshVersion {
			sonnetRecorded = true
			tx.AddError(fault)
		}
	}); err != nil {
		t.Fatal(err)
	}
	err := initializeManagedTenantSchema(database, internalManagedProviderKeyCipher(), internalManagementProviderRegistry())
	if removeError := database.Callback().Create().Remove("sonnet-completion-record"); removeError != nil {
		t.Fatal(removeError)
	}
	if !openAIRecorded || !sonnetRecorded || !errors.Is(err, fault) {
		t.Fatalf("combined rollback: OpenAI=%t Sonnet=%t error=%v", openAIRecorded, sonnetRecorded, err)
	}
	if after := openAIRetirementState(t, database); after != before {
		t.Fatal("failed Sonnet cutover retained part of the OpenAI or Sonnet migration")
	}
}

func TestClaudeRetirementCatalogGuardReadFailureRollsBack(t *testing.T) {
	for _, read := range []struct {
		scope       string
		destination reflect.Type
	}{
		{"profile", reflect.TypeFor[*managedProviderProfileRecord]()},
		{"default", reflect.TypeFor[*managedTenantRecord]()},
	} {
		t.Run(read.scope, func(t *testing.T) {
			mappings := []textRetirementMapping{{source: "claude-sonnet-4-5", target: "claude-sonnet-5"}}
			database, _, _, _ := textRetirementDatabase(t, ProviderNameAnthropic, mappings, managedOpenAIGPT56CutoverVersion, false)
			before := openAIRetirementState(t, database)
			fault := errors.New("cutover model read rejected")
			const callback = "cutover-guard-read"
			if err := database.Callback().Query().Before("gorm:query").Register(callback, func(tx *gorm.DB) {
				if reflect.TypeOf(tx.Statement.Dest) == read.destination {
					tx.AddError(fault)
				}
			}); err != nil {
				t.Fatal(err)
			}
			err := initializeManagedTenantSchema(database, internalManagedProviderKeyCipher(), internalManagementProviderRegistry())
			if removeErr := database.Callback().Query().Remove(callback); removeErr != nil {
				t.Fatal(removeErr)
			}
			if !errors.Is(err, fault) || !strings.Contains(err.Error(), "operation=apply_catalog_cutover") || !strings.Contains(err.Error(), "scope="+read.scope) {
				t.Fatalf("expected a scoped model read failure, got %v", err)
			}
			if after := openAIRetirementState(t, database); after != before {
				t.Fatal("failed cutover changed retained selections or markers")
			}
		})
	}
}

func TestClaudeRetirementCatalogPreservesSupportedEfforts(t *testing.T) {
	for _, source := range []string{"claude-sonnet-4-5", "claude-sonnet-4-5-20250929"} {
		for _, effort := range []string{"", "low", "medium", "high", "xhigh", "max"} {
			for _, profileOnly := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/effort-%s/profile-only-%t", source, effort, profileOnly), func(t *testing.T) {
					mappings := []textRetirementMapping{{source: source, target: "claude-sonnet-5", effort: effort}}
					database, tenants, profiles, usage := textRetirementDatabase(t, ProviderNameAnthropic, mappings, managedOpenAIGPT56CutoverVersion, false)
					wantTenant, wantProfile := tenants[0], profiles[0]
					wantTenant.DefaultModel = "claude-sonnet-5"
					wantProfile.TextModel = "claude-sonnet-5"
					if profileOnly {
						if err := database.Model(&managedTenantRecord{}).Where(&managedTenantRecord{TenantID: wantTenant.TenantID}).UpdateColumn("default_model", wantTenant.DefaultModel).Error; err != nil {
							t.Fatal(err)
						}
					}
					for range 2 {
						if err := initializeManagedTenantSchema(database, internalManagedProviderKeyCipher(), internalManagementProviderRegistry()); err != nil {
							t.Fatal(err)
						}
						var tenant managedTenantRecord
						var profile managedProviderProfileRecord
						var retainedUsage []managedUsageEventRecord
						if err := database.Where(&managedTenantRecord{TenantID: wantTenant.TenantID}).First(&tenant).Error; err != nil {
							t.Fatal(err)
						}
						if err := database.Where(&managedProviderProfileRecord{TenantID: wantProfile.TenantID, ProviderID: wantProfile.ProviderID}).First(&profile).Error; err != nil {
							t.Fatal(err)
						}
						if err := database.Find(&retainedUsage).Error; err != nil {
							t.Fatal(err)
						}
						if !reflect.DeepEqual(tenant, wantTenant) || !reflect.DeepEqual(profile, wantProfile) || !reflect.DeepEqual(retainedUsage, usage) {
							t.Fatal("Sonnet migration changed retained effort, timestamps, prompts, or historical usage")
						}
					}
				})
			}
		}
	}
}

func TestClaudeRetirementCatalogOldestOwnershipImport(t *testing.T) {
	for _, source := range []string{"claude-sonnet-4-5", "claude-sonnet-4-5-20250929"} {
		t.Run(source, func(t *testing.T) {
			database := openLegacyManagedTenantDatabase(t, filepath.Join(t.TempDir(), "sonnet-ownership.db"))
			now := time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC)
			before := legacyManagedTenantRecord{
				UserID: "sonnet-import-owner", TenantID: "sonnet-import-tenant",
				DefaultProvider: ProviderNameAnthropic, DefaultModel: source, DefaultReasoningEffort: "high",
				DefaultSystemPrompt: "Retain default instructions", CreatedAt: now, UpdatedAt: now,
			}
			if err := database.Table(managedTenantTable).Create(&before).Error; err != nil {
				t.Fatal(err)
			}
			cipher := internalManagedProviderKeyCipher()
			encrypted, err := cipher.encrypt(strings.NewReader(strings.Repeat("x", 64)), before.UserID, ProviderNameAnthropic, "retained-sonnet-key")
			if err != nil {
				t.Fatal(err)
			}
			key := legacyManagedProviderAPIKeyRecord{UserID: before.UserID, ProviderID: ProviderNameAnthropic, TextModel: source, EncryptedAPIKey: encrypted, SystemPrompt: "Retain profile instructions", CreatedAt: now, UpdatedAt: now}
			if err := database.Table(managedProviderKeyTable).Create(&key).Error; err != nil {
				t.Fatal(err)
			}
			usage := legacyManagedUsageEventRecord{ID: 1, UserID: before.UserID, TenantID: before.TenantID, Endpoint: usageEndpointV2, ProviderID: ProviderNameAnthropic, ModelID: source, StatusCode: 200, Success: true, RequestTokens: 2, ResponseTokens: 3, TotalTokens: 5, CreatedAt: now}
			if err := database.Table(managedUsageEventTable).Create(&usage).Error; err != nil {
				t.Fatal(err)
			}
			for range 2 {
				if err := initializeManagedTenantSchema(database, cipher, internalManagementProviderRegistry()); err != nil {
					t.Fatal(err)
				}
				var tenant managedTenantRecord
				var profile managedProviderProfileRecord
				var retainedUsage managedUsageEventRecord
				if err := database.Where(&managedTenantRecord{TenantID: before.TenantID}).First(&tenant).Error; err != nil {
					t.Fatal(err)
				}
				if err := database.Where(&managedProviderProfileRecord{TenantID: before.TenantID, ProviderID: ProviderNameAnthropic}).First(&profile).Error; err != nil {
					t.Fatal(err)
				}
				if err := database.Where(&managedUsageEventRecord{ID: usage.ID}).First(&retainedUsage).Error; err != nil {
					t.Fatal(err)
				}
				if tenant.OwnerUserID != before.UserID || tenant.DefaultProvider != ProviderNameAnthropic || tenant.DefaultModel != "claude-sonnet-5" || tenant.DefaultReasoningEffort != before.DefaultReasoningEffort || tenant.DefaultSystemPrompt != before.DefaultSystemPrompt || tenant.CreatedAt != now || tenant.UpdatedAt != now {
					t.Fatal("ownership import changed tenant values outside the selected model")
				}
				if profile.TextModel != "claude-sonnet-5" || profile.SystemPrompt != key.SystemPrompt || profile.CreatedAt != now || profile.UpdatedAt != now {
					t.Fatal("ownership import changed the retained provider profile")
				}
				field := assignedConnectionFieldForTest(t, database, before.TenantID, ProviderNameAnthropic, CatalogCredentialAPIKey)
				credential, err := cipher.decryptConnectionValue(field.ConnectionID, ProviderNameAnthropic, CatalogCredentialAPIKey, field.Value)
				if err != nil || credential != "retained-sonnet-key" || field.CreatedAt != now || field.UpdatedAt != now {
					t.Fatalf("ownership import changed the retained credential: %v", err)
				}
				if retainedUsage.ProviderID != usage.ProviderID || retainedUsage.ModelID != source || retainedUsage.RequestTokens != usage.RequestTokens || retainedUsage.ResponseTokens != usage.ResponseTokens || retainedUsage.TotalTokens != usage.TotalTokens || retainedUsage.CreatedAt != now {
					t.Fatal("ownership import changed historical usage identity or accounting")
				}
			}
		})
	}
}

func TestClaudeRetirementCatalogMarkerRejectsReintroducedSelectors(t *testing.T) {
	for _, source := range []string{"claude-sonnet-4-5", "claude-sonnet-4-5-20250929"} {
		for _, scope := range []string{"default", "profile"} {
			t.Run(source+"/"+scope, func(t *testing.T) {
				database, tenants, profiles, _ := textRetirementDatabase(t, ProviderNameAnthropic, []textRetirementMapping{{source: source, target: "claude-sonnet-5"}}, managedOpenAIGPT56CutoverVersion, false)
				if err := initializeManagedTenantSchema(database, internalManagedProviderKeyCipher(), internalManagementProviderRegistry()); err != nil {
					t.Fatal(err)
				}
				if scope == "default" {
					if err := database.Model(&managedTenantRecord{}).Where(&managedTenantRecord{TenantID: tenants[0].TenantID}).UpdateColumn("default_model", source).Error; err != nil {
						t.Fatal(err)
					}
				} else if err := database.Model(&managedProviderProfileRecord{}).Where(&managedProviderProfileRecord{TenantID: profiles[0].TenantID, ProviderID: ProviderNameAnthropic}).UpdateColumn("text_model", " \t"+strings.ToUpper(source)).Error; err != nil {
					t.Fatal(err)
				}
				before := openAIRetirementState(t, database)
				writes := openAIRetirementObserveWrites(t, database)
				err := initializeManagedTenantSchema(database, internalManagedProviderKeyCipher(), internalManagementProviderRegistry())
				if !errors.Is(err, errManagedTenantSchemaMigration) || !strings.Contains(err.Error(), "operation=preflight_catalog_cutover reason=retired_selection_after_cutover") || *writes != 0 {
					t.Fatalf("reintroduced %s selector: error=%v writes=%d", scope, err, *writes)
				}
				if after := openAIRetirementState(t, database); after != before {
					t.Fatal("reintroduced selector rejection changed retained state")
				}
			})
		}
	}
}
