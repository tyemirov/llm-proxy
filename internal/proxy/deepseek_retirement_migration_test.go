package proxy

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tyemirov/llm-proxy/internal/testhttp"

	"github.com/glebarez/sqlite"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

func TestDeepSeekRetirementDirectFlashCutover(t *testing.T) {
	const source = "deepseek-v4-flash"
	for _, predecessor := range []bool{false, true} {
		t.Run(fmt.Sprintf("predecessor-%t", predecessor), func(t *testing.T) {
			mappings := []textRetirementMapping{{source: source, target: ModelNameDeepSeekFlash, effort: "max"}}
			database, tenants, profiles, usage := textRetirementDatabase(t, ProviderNameDeepSeek, mappings, 18, predecessor)
			baiduUsage := usage[0]
			baiduUsage.ID++
			baiduUsage.ProviderID = ProviderNameBaidu
			if err := database.Create(&baiduUsage).Error; err != nil {
				t.Fatal(err)
			}
			if err := initializeManagedTenantSchema(database, internalManagedProviderKeyCipher(), internalManagementProviderRegistry()); err != nil {
				t.Fatal(err)
			}
			var tenant managedTenantRecord
			var profile managedProviderProfileRecord
			var accounting []managedUsageEventRecord
			for _, read := range []struct{ into, where any }{
				{&tenant, &managedTenantRecord{TenantID: tenants[0].TenantID}},
				{&profile, &managedProviderProfileRecord{TenantID: tenants[0].TenantID, ProviderID: ProviderNameDeepSeek}},
			} {
				if err := database.Where(read.where).First(read.into).Error; err != nil {
					t.Fatal(err)
				}
			}
			tenants[0].DefaultModel, profiles[0].TextModel = ModelNameDeepSeekFlash, ModelNameDeepSeekFlash
			if !reflect.DeepEqual(tenant, tenants[0]) || !reflect.DeepEqual(profile, profiles[0]) {
				t.Fatalf("Flash cutover changed settings outside the selected model: defaults=%+v profile=%+v", tenant.defaults(), profile)
			}
			if err := database.Order("id").Find(&accounting).Error; err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(accounting, append(usage, baiduUsage)) {
				t.Fatal("Flash cutover changed direct or Baidu historical accounting")
			}
		})
	}
	testRetiredTextSelectionReadback(t, ProviderNameDeepSeek, source)
}

func TestDeepSeekRetirementStartup(t *testing.T) {
	for _, scenario := range []string{"success", "record failure", "missing policy", "profile failure", "tenant failure", "conflicting profile reasoning", "profile read failure"} {
		failRecord := scenario != "success"
		t.Run(scenario, func(t *testing.T) {
			database, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "retirement.db")), &gorm.Config{})
			if err != nil {
				t.Fatal(err)
			}
			if err = migrateCurrentManagedSchema(database); err != nil {
				t.Fatal(err)
			}
			if err = database.Migrator().DropTable(&managedProviderAPIKeyRecord{}); err != nil {
				t.Fatal(err)
			}
			now := time.Date(2026, 9, 5, 12, 0, 0, 0, time.UTC)
			if err = database.Create(&managedUserRecord{UserID: "retirement-owner", CreatedAt: now, UpdatedAt: now}).Error; err != nil {
				t.Fatal(err)
			}
			if err = database.Create(&managedSchemaMigrationRecord{Version: 13, AppliedAt: now}).Error; err != nil {
				t.Fatal(err)
			}
			cipher := internalManagedProviderKeyCipher()
			var tenants []managedTenantRecord
			var profiles []managedProviderProfileRecord
			var connections []managedProviderConnectionRecord
			var usage []managedUsageEventRecord
			for index, route := range []struct{ provider, model string }{{ProviderNameDeepSeek, "deepseek-chat"}, {ProviderNameDeepSeek, "deepseek-reasoner"}, {ProviderNameSiliconFlow, "deepseek-reasoner"}, {ProviderNameDeepSeek, ModelNameDeepSeekV4Pro}} {
				tenant := fakeTenantRecord("retirement-owner", fmt.Sprintf("retirement-%d", index), fmt.Sprintf("Retirement %d", index), now)
				secret := fmt.Sprintf("retirement-secret-%d", index)
				digest := sha256.Sum256([]byte(secret))
				digestText := hex.EncodeToString(digest[:])
				tenant.SecretDigest = &digestText
				tenant.DefaultProvider, tenant.DefaultModel = route.provider, route.model
				tenant.DefaultSystemPrompt = "preserve default prompt"
				if scenario == "conflicting profile reasoning" && index == 0 {
					tenant.DefaultModel = ModelNameDeepSeekV4Pro
					tenant.DefaultReasoningEffort = "max"
				}
				if route.provider == ProviderNameSiliconFlow {
					tenant.DefaultTranscriptionProvider = ProviderNameSiliconFlow
					tenant.DefaultTranscriptionModel = "sensevoice-small"
				}
				if route.model == ModelNameDeepSeekV4Pro {
					tenant.DefaultReasoningEffort = "low"
				}
				profile := managedProviderProfileRecord{TenantID: tenant.TenantID, ProviderID: route.provider, TextModel: route.model, SystemPrompt: "preserve profile prompt", CreatedAt: now, UpdatedAt: now}
				encrypted, err := cipher.encryptConnection(strings.NewReader(strings.Repeat("n", cipher.aeadCipher.NonceSize())), tenant.TenantID, route.provider, CatalogCredentialAPIKey, "retirement-key")
				if err != nil {
					t.Fatal(err)
				}
				connection := managedProviderConnectionRecord{TenantID: tenant.TenantID, ProviderID: route.provider, FieldID: CatalogCredentialAPIKey, Value: encrypted, CreatedAt: now, UpdatedAt: now}
				event := managedUsageEventRecord{ID: uint(index + 1), TenantID: tenant.TenantID, Endpoint: usageEndpointText, ProviderID: route.provider, ModelID: route.model, StatusCode: 200, Disposition: managedUsageDispositionSucceeded, OutcomeCode: managedUsageOutcomeSuccess, TotalTokens: 9, CreatedAt: now}
				for _, record := range []any{&tenant, &profile, &connection, &event} {
					if err = database.Create(record).Error; err != nil {
						t.Fatal(err)
					}
				}
				tenants = append(tenants, tenant)
				profiles = append(profiles, profile)
				connections = append(connections, connection)
				usage = append(usage, event)
			}
			if scenario == "record failure" {
				if err = database.Exec(`CREATE TRIGGER reject_retirement BEFORE INSERT ON managed_schema_migration_records WHEN NEW.version = 14 BEGIN SELECT RAISE(ABORT, 'retirement record rejected'); END`).Error; err != nil {
					t.Fatal(err)
				}
			}
			expectedFailure := "retirement record rejected"
			if scenario == "conflicting profile reasoning" {
				expectedFailure = "provider_reasoning_decision_required"
			}
			if scenario == "profile failure" || scenario == "tenant failure" {
				table := managedProviderProfileTable
				if scenario == "tenant failure" {
					table = managedTenantTable
				}
				if err = database.Exec("CREATE TRIGGER reject_retirement_update BEFORE UPDATE ON " + table + " BEGIN SELECT RAISE(ABORT, 'retirement update rejected'); END").Error; err != nil {
					t.Fatal(err)
				}
				expectedFailure = "retirement update rejected"
			}
			catalog := internalCanonicalProviderCatalog()
			if scenario == "missing policy" {
				schema := catalog.Schema()
				schema.ModelMigrations = slices.DeleteFunc(schema.ModelMigrations, func(migration ProviderCatalogModelMigration) bool { return migration.ManagedSchemaVersion == 14 })
				catalog, err = NewProviderCatalog(schema)
				if err != nil {
					t.Fatal(err)
				}
				expectedFailure = "operation=read_model_migrations version=14"
			}
			management := managedRouterTestManagementConfiguration()
			management.DatabaseDialector = database.Dialector
			payloads := make(chan map[string]any, 4)
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var payload map[string]any
				if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
					t.Error(err)
				}
				payloads <- payload
				w.Header().Set("Content-Type", "application/json")
				io.WriteString(w, `{"choices":[{"message":{"content":"migrated result"},"finish_reason":"stop"}]}`)
			}))
			defer upstream.Close()
			endpoints := NewEndpoints()
			endpoints.SetProviderBaseURL(ProviderNameDeepSeek, upstream.URL)
			configuration := Configuration{Endpoints: endpoints, ProviderCatalog: catalog, Management: management, AssetStorePath: t.TempDir()}
			if scenario == "profile read failure" {
				expectedFailure = "operation=preflight_reasoning"
				if err = database.Exec("ALTER TABLE " + managedProviderProfileTable + " RENAME COLUMN text_model TO unavailable_text_model").Error; err != nil {
					t.Fatal(err)
				}
			}
			router, err := buildRouterForTest(t, withInternalUpstreamCapacity(t, configuration), zap.NewNop().Sugar())
			if scenario == "profile read failure" {
				if restoreError := database.Exec("ALTER TABLE " + managedProviderProfileTable + " RENAME COLUMN unavailable_text_model TO text_model").Error; restoreError != nil {
					t.Fatal(restoreError)
				}
			}
			if failRecord {
				if err == nil || !strings.Contains(err.Error(), expectedFailure) {
					t.Fatalf("rollback error=%v", err)
				}
			} else {
				if err != nil {
					t.Fatalf("startup=%v", err)
				}
				if _, err = buildRouterForTest(t, withInternalUpstreamCapacity(t, configuration), zap.NewNop().Sugar()); err != nil {
					t.Fatalf("repeated startup=%v", err)
				}
				recorder := httptest.NewRecorder()
				router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, PublicCapabilitiesPath, nil))
				if recorder.Code != 200 || strings.Contains(recorder.Body.String(), `"deepseek-chat"`) {
					t.Fatalf("discovery status=%d still contains retired route", recorder.Code)
				}
			}
			if !failRecord {
				for index, mode := range []string{chatCompletionThinkingDisabled, chatCompletionThinkingEnabled} {
					response := httptest.NewRecorder()
					router.ServeHTTP(response, testhttp.BearerRequest(http.MethodGet, "/?prompt=test", nil, fmt.Sprintf("retirement-secret-%d", index)))
					if response.Code != 200 {
						t.Fatalf("migrated default status=%d body=%s", response.Code, response.Body.String())
					}
					payload := <-payloads
					thinking, _ := payload["thinking"].(map[string]any)
					if payload["model"] != ModelNameDeepSeekFlash || thinking["type"] != mode {
						t.Fatalf("default payload=%v", payload)
					}
				}
				deadline := time.Now().Add(time.Second)
				for {
					var currentUsage []managedUsageEventRecord
					if err := database.Where("id > ?", len(usage)).Find(&currentUsage).Error; err != nil {
						t.Fatalf("read migrated request usage: %v", err)
					}
					if len(currentUsage) == 2 {
						for _, event := range currentUsage {
							if event.ProviderID != ProviderNameDeepSeek || event.ModelID != ModelNameDeepSeekFlash || event.StatusCode != http.StatusOK {
								t.Fatalf("migrated request usage=%+v", event)
							}
						}
						break
					}
					if len(currentUsage) > 2 || time.Now().After(deadline) {
						t.Fatalf("persisted migrated request count=%d want=2", len(currentUsage))
					}
					time.Sleep(10 * time.Millisecond)
				}
			}
			var versionCount int64
			if err = database.Model(&managedSchemaMigrationRecord{}).Where("version = ?", 14).Count(&versionCount).Error; err != nil {
				t.Fatal(err)
			}
			expectedCount := int64(1)
			if failRecord {
				expectedCount = 0
			}
			if versionCount != expectedCount {
				t.Fatalf("migration records=%d expected=%d", versionCount, expectedCount)
			}
			for index, original := range tenants {
				var tenant managedTenantRecord
				var profile managedProviderProfileRecord
				var connection managedProviderConnectionRecord
				var event managedUsageEventRecord
				for _, query := range []struct {
					record any
					where  any
				}{{&tenant, &managedTenantRecord{TenantID: original.TenantID}}, {&profile, &managedProviderProfileRecord{TenantID: original.TenantID, ProviderID: original.DefaultProvider}}, {&event, &managedUsageEventRecord{ID: usage[index].ID}}} {
					if err = database.Where(query.where).First(query.record).Error; err != nil {
						t.Fatal(err)
					}
				}
				if failRecord {
					if err = database.Where(&managedProviderConnectionRecord{TenantID: original.TenantID, ProviderID: original.DefaultProvider}).First(&connection).Error; err != nil {
						t.Fatal(err)
					}
					if connection != connections[index] {
						t.Fatal("failed migration changed the predecessor credential")
					}
				} else {
					assertMigratedConnectionField(t, database, cipher, connections[index])
				}
				expectedProfile := profiles[index]
				if !failRecord && index < 2 {
					original.DefaultModel = ModelNameDeepSeekFlash
					original.DefaultReasoningEffort = []string{"none", "high"}[index]
					expectedProfile.TextModel = ModelNameDeepSeekFlash
				}
				if !reflect.DeepEqual(tenant, original) || profile != expectedProfile || event != usage[index] {
					t.Fatalf("state mismatch index=%d tenant=%+v expected=%+v profile=%+v usage=%+v", index, tenant, original, profile, event)
				}
			}
		})
	}
}

func TestDeepSeekRetirementPredecessorDefaultControls(t *testing.T) {
	providers := internalManagementProviderRegistry()
	for _, source := range []string{"deepseek-chat", "deepseek-reasoner"} {
		current, changed := canonicalManagedPendingModelDefaults(providers, TenantDefaults{Provider: ProviderNameDeepSeek, Model: source, SystemPrompt: "keep"})
		expected := "none"
		if source == "deepseek-reasoner" {
			expected = "high"
		}
		if !changed || current.Model != ModelNameDeepSeekFlash || current.ReasoningEffort != expected || current.SystemPrompt != "keep" {
			t.Fatalf("default migration=%+v", current)
		}
	}
}

func TestDeepSeekRetirementPredecessorStartup(t *testing.T) {
	for _, conflict := range []bool{false, true} {
		t.Run(fmt.Sprint(conflict), func(t *testing.T) {
			fixture := newManagedProviderConnectionsMigrationFixture(t, ProviderNameDeepSeek, "deepseek-chat", "")
			if err := fixture.database.Create(&managedSchemaMigrationRecord{Version: 8, AppliedAt: time.Now().UTC()}).Error; err != nil {
				t.Fatal(err)
			}
			if conflict {
				if err := fixture.database.Model(&managedTenantRecord{}).Where("tenant_id = ?", fixture.predecessor.TenantID).UpdateColumns(map[string]any{"default_model": ModelNameDeepSeekV4Pro, "default_reasoning_effort": "max"}).Error; err != nil {
					t.Fatal(err)
				}
			}
			management := managedRouterTestManagementConfiguration()
			management.DatabaseDialector = fixture.database.Dialector
			_, err := buildRouterForTest(t, withInternalUpstreamCapacity(t, Configuration{ProviderCatalog: internalCanonicalProviderCatalog(), Management: management, AssetStorePath: t.TempDir()}), zap.NewNop().Sugar())
			if conflict {
				if err == nil || !strings.Contains(err.Error(), "provider_reasoning_decision_required") {
					t.Fatalf("predecessor conflict=%v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			var tenant managedTenantRecord
			if err = fixture.database.Where("tenant_id = ?", fixture.predecessor.TenantID).First(&tenant).Error; err != nil {
				t.Fatal(err)
			}
			if tenant.DefaultModel != ModelNameDeepSeekFlash || tenant.DefaultReasoningEffort != "none" {
				t.Fatalf("predecessor defaults=%+v", tenant)
			}
		})
	}
}
