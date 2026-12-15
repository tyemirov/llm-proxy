package proxy

import (
	"errors"
	"net/http"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/tyemirov/llm-proxy/pkg/llmproxycontract"
	"gopkg.in/yaml.v3"
	"gorm.io/gorm"
)

func TestCatalogReplacementDocument(t *testing.T) {
	document, err := yaml.Marshal(internalCanonicalProviderCatalog().Schema())
	if err != nil {
		t.Fatal(err)
	}
	document = append(document, []byte(`
model_replacements:
  - {provider: openai, operation: text, source_model: removed-test-model, target_model: gpt-6.2-astra}
`)...)
	catalog, err := ParseProviderCatalog(document)
	if err != nil {
		t.Fatal(err)
	}
	registry := newProviderRegistry(Configuration{ProviderCatalog: catalog})
	if _, _, err := registry.resolveTextModel("openai", "removed-test-model", "", "", false); err == nil {
		t.Fatal("retired caller selection resolved")
	}
	if target, changed := managedTextCutoverTarget(registry, "openai", "removed-test-model"); !changed || target != "gpt-6.2-astra" {
		t.Fatalf("saved selection maps to %q, changed=%v", target, changed)
	}
}

func replacementRegistry(t *testing.T, schema ProviderCatalogSchema) *providerRegistry {
	t.Helper()
	catalog, err := NewProviderCatalog(schema)
	if err != nil {
		t.Fatal(err)
	}
	return newProviderRegistry(Configuration{ProviderCatalog: catalog})
}

// Rename an exact offering, its upstream ID and its model record entirely in
// configuration. Earlier migration declarations keep their original targets.
func textRefresh(t *testing.T, schema ProviderCatalogSchema, source, target string) ProviderCatalogSchema {
	t.Helper()
	for index := range schema.Models {
		model := &schema.Models[index]
		if model.ID == source {
			model.ID = target
			model.Version = target
		}
	}
	for index := range schema.Providers {
		provider := &schema.Providers[index]
		if provider.ID == ProviderNameOpenAI {
			for offeringIndex := range provider.Offerings {
				offering := &provider.Offerings[offeringIndex]
				if offering.Model == source {
					offering.Model = target
					offering.UpstreamModel = "upstream-" + target
				}
			}
		}
	}
	schema.ModelReplacements = append(schema.ModelReplacements, ProviderCatalogModelReplacement{ProviderNameOpenAI, ModelOperationText, source, target})
	return schema
}

func assertReplacementState(t *testing.T, db *gorm.DB, tenant managedTenantRecord, profile managedProviderProfileRecord, usage managedUsageEventRecord) {
	t.Helper()
	var afterTenant managedTenantRecord
	var afterProfile managedProviderProfileRecord
	var afterUsage managedUsageEventRecord
	for _, pair := range []struct{ filter, destination any }{
		{&managedTenantRecord{TenantID: tenant.TenantID}, &afterTenant},
		{&managedProviderProfileRecord{TenantID: tenant.TenantID, ProviderID: profile.ProviderID}, &afterProfile},
		{&managedUsageEventRecord{ID: usage.ID}, &afterUsage},
	} {
		if err := db.Where(pair.filter).First(pair.destination).Error; err != nil {
			t.Fatal(err)
		}
	}
	if !reflect.DeepEqual(tenant, afterTenant) || !reflect.DeepEqual(profile, afterProfile) || !reflect.DeepEqual(usage, afterUsage) {
		t.Fatalf("expected tenant=%q profile=%q usage=%q, got tenant=%+v profile=%+v usage=%+v", tenant.DefaultModel, profile.TextModel, usage.ModelID, afterTenant, afterProfile, afterUsage)
	}
}

func TestCatalogReplacementSuccessiveRefreshes(t *testing.T) {
	const original, second, third = "gpt-6.2-astra", "test-second", "test-third"
	firstRefresh := replacementRegistry(t, textRefresh(t, internalCanonicalProviderCatalog().Schema(), original, second))
	nextRefresh := replacementRegistry(t, textRefresh(t, firstRefresh.catalog.Schema(), second, third))
	for _, test := range []struct {
		name, initial string
		predecessor   bool
		refreshes     []*providerRegistry
	}{
		{"successive", original, false, []*providerRegistry{firstRefresh, nextRefresh}},
		{"skipped", original, false, []*providerRegistry{nextRefresh}},
		{"predecessor", original, true, []*providerRegistry{nextRefresh}},
		{"prior migration projected", "gpt-5.5-pro", true, []*providerRegistry{nextRefresh}},
	} {
		t.Run(test.name, func(t *testing.T) {
			db, tenants, profiles, events := textRetirementDatabase(t, ProviderNameOpenAI, []textRetirementMapping{{test.initial, third, "max"}}, managedCatalogRefreshVersion, test.predecessor)
			for _, registry := range test.refreshes {
				target := third
				if registry == firstRefresh {
					target = second
				}
				for attempt := 0; attempt < 2; attempt++ {
					if err := initializeManagedTenantSchema(db, internalManagedProviderKeyCipher(), registry); err != nil {
						t.Fatal(err)
					}
					tenants[0].DefaultModel, profiles[0].TextModel = target, target
					assertReplacementState(t, db, tenants[0], profiles[0], events[0])
					_, route, err := registry.resolveTextModel(ProviderNameOpenAI, target, "", "", false)
					if err != nil || route.providerIdentifier.string() != "upstream-"+target {
						t.Fatalf("new upstream selection = %q, error = %v", route.providerIdentifier, err)
					}
					if _, _, err := registry.resolveTextModel(ProviderNameOpenAI, original, "", "", false); err == nil {
						t.Fatal("removed explicit request succeeded")
					}
				}
			}
		})
	}
}

func TestCatalogReplacementRejectsInvalidGraph(t *testing.T) {
	source := ProviderCatalogModelReplacement{ProviderNameOpenAI, ModelOperationText, "old", "gpt-6.2-astra"}
	for _, test := range []struct {
		name, reason string
		entries      []ProviderCatalogModelReplacement
	}{
		{"blank source", "source_model", []ProviderCatalogModelReplacement{{"openai", "text", "", source.TargetModel}}},
		{"noncanonical", "not_canonical", []ProviderCatalogModelReplacement{{"openai", "text", "Old", source.TargetModel}}},
		{"invalid provider", "dangling_reference", []ProviderCatalogModelReplacement{{"missing", "text", "old", source.TargetModel}}},
		{"wrong operation", "dangling_reference", []ProviderCatalogModelReplacement{{"openai", "dictation", "old", source.TargetModel}}},
		{"disabled target", "dangling_reference", []ProviderCatalogModelReplacement{{"openai", "text", "old", "inactive"}}},
		{"active source", "active_source", []ProviderCatalogModelReplacement{{"openai", "text", "gpt-6-luna", source.TargetModel}}},
		{"duplicate", "duplicate_source", []ProviderCatalogModelReplacement{source, source}},
		{"historical shadow", "duplicate_source", []ProviderCatalogModelReplacement{{"openai", "text", "gpt-5.5-pro", source.TargetModel}}},
		{"cycle", "cycle", []ProviderCatalogModelReplacement{{"openai", "text", "old", "later"}, {"openai", "text", "later", "old"}}},
		{"conflicting shared default", "ambiguous_selection", []ProviderCatalogModelReplacement{{"dictator", "audio_transcription", "retired", "whisper-small"}, {"dictator", "audio_diarization", "retired", "whisper-medium"}}},
	} {
		t.Run(test.name, func(t *testing.T) {
			schema := internalCanonicalProviderCatalog().Schema()
			if test.name == "disabled target" {
				for _, model := range schema.Models {
					if model.ID == source.TargetModel {
						model.ID, model.Enabled = "inactive", ModelDisabled
						schema.Models = append(schema.Models, model)
						break
					}
				}
				for index := range schema.Providers {
					provider := &schema.Providers[index]
					if provider.ID == ProviderNameOpenAI {
						for _, offering := range provider.Offerings {
							if offering.Model == source.TargetModel {
								offering.Model, offering.UpstreamModel = "inactive", "inactive"
								provider.Offerings = append(provider.Offerings, offering)
								break
							}
						}
					}
				}
			}
			schema.ModelReplacements = test.entries
			_, err := NewProviderCatalog(schema)
			if !errors.Is(err, ErrInvalidModelCatalog) || !strings.Contains(err.Error(), test.reason) {
				t.Fatalf("want %s, got %v", test.reason, err)
			}
		})
	}
}

func replacementSchema(entries ...ProviderCatalogModelReplacement) ProviderCatalogSchema {
	schema := internalCanonicalProviderCatalog().Schema()
	schema.ModelReplacements = entries
	return schema
}

func TestCatalogReplacementHistory(t *testing.T) {
	const old, next, current = "old-test", "successor-test", "gpt-6.2-astra"
	edges := []ProviderCatalogModelReplacement{
		{ProviderNameOpenAI, ModelOperationText, old, next},
		{ProviderNameOpenAI, ModelOperationText, next, current},
	}
	registry := replacementRegistry(t, replacementSchema(slices.Clone(edges)...))
	exported := registry.catalog.Schema()
	exported.ModelReplacements[0].TargetModel = current
	if !slices.Equal(registry.catalog.Schema().ModelReplacements, edges) {
		t.Fatal("schema copy or compilation changed the immutable direct targets")
	}
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "fresh.db")), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	apply := func(providers *providerRegistry) error {
		return initializeManagedTenantSchema(db, internalManagedProviderKeyCipher(), providers)
	}
	read := func() map[string]managedModelReplacementRecord {
		var rows []managedModelReplacementRecord
		if err := db.Find(&rows).Error; err != nil {
			t.Fatal(err)
		}
		records := map[string]managedModelReplacementRecord{}
		for _, row := range rows {
			records[row.SourceModel] = row
		}
		return records
	}
	if err := apply(registry); err != nil {
		t.Fatal(err)
	}
	receipts := read()
	if len(receipts) != len(edges) || receipts[old].TargetModel != next || receipts[next].TargetModel != current || receipts[old].AppliedAt.IsZero() {
		t.Fatalf("fresh receipts = %+v", receipts)
	}
	if err := apply(replacementRegistry(t, replacementSchema(edges[1], edges[0]))); err != nil {
		t.Fatal(err)
	}
	for _, schema := range []ProviderCatalogSchema{replacementSchema(), exported} {
		if err := apply(replacementRegistry(t, schema)); !errors.Is(err, errManagedTenantSchemaMigration) || !strings.Contains(err.Error(), "replacement_history_changed") {
			t.Fatalf("changed history = %v", err)
		}
	}
	if !reflect.DeepEqual(receipts, read()) {
		t.Fatal("repeat or invalid startup rewrote replacement history")
	}
}

func TestCatalogReplacementStaleSelection(t *testing.T) {
	for _, profile := range []bool{true, false} {
		const old, current = "old-test", "gpt-6.2-astra"
		registry := replacementRegistry(t, replacementSchema(ProviderCatalogModelReplacement{ProviderNameOpenAI, ModelOperationText, old, current}))
		db, tenants, profiles, events := textRetirementDatabase(t, ProviderNameOpenAI, []textRetirementMapping{{current, current, "high"}}, managedCatalogRefreshVersion, false)
		if err := initializeManagedTenantSchema(db, internalManagedProviderKeyCipher(), registry); err != nil {
			t.Fatal(err)
		}
		if profile {
			if err := db.Model(&profiles[0]).UpdateColumn("TextModel", " OLD-Test ").Error; err != nil {
				t.Fatal(err)
			}
		} else {
			if err := db.Model(&tenants[0]).UpdateColumn("DefaultModel", " "+old+" ").Error; err != nil {
				t.Fatal(err)
			}
		}
		if err := initializeManagedTenantSchema(db, internalManagedProviderKeyCipher(), registry); !errors.Is(err, errManagedTenantSchemaMigration) || !strings.Contains(err.Error(), "retired_selection_after_replacement") {
			t.Fatalf("profile=%v stale selection = %v", profile, err)
		}
		assertReplacementState(t, db, tenants[0], profiles[0], events[0])
	}
}

func TestCatalogReplacementStoredSelectionSpelling(t *testing.T) {
	const old, next = "gpt-6.2-astra", "test-astra"
	registry := replacementRegistry(t, textRefresh(t, internalCanonicalProviderCatalog().Schema(), old, next))
	for _, predecessor := range []bool{false, true} {
		db, tenants, profiles, events := textRetirementDatabase(t, "openai", []textRetirementMapping{{old, next, "high"}}, managedCatalogRefreshVersion, predecessor)
		if err := db.Model(&tenants[0]).UpdateColumns(managedTenantRecord{DefaultProvider: " openai ", DefaultModel: " " + old + " "}).Error; err != nil {
			t.Fatal(err)
		}
		if err := db.Model(&profiles[0]).UpdateColumn("TextModel", " GPT-6.2-Astra ").Error; err != nil {
			t.Fatal(err)
		}
		if err := initializeManagedTenantSchema(db, internalManagedProviderKeyCipher(), internalManagementProviderRegistry()); err != nil {
			t.Fatalf("selector was invalid before replacement: %v", err)
		}
		if err := initializeManagedTenantSchema(db, internalManagedProviderKeyCipher(), registry); err != nil {
			t.Fatalf("predecessor=%t replacement: %v", predecessor, err)
		}
		tenants[0].DefaultModel, profiles[0].TextModel = next, next
		assertReplacementState(t, db, tenants[0], profiles[0], events[0])
	}
}

func TestCatalogReplacementHistoryByOperation(t *testing.T) {
	registry := replacementRegistry(t, replacementSchema(
		ProviderCatalogModelReplacement{"typesafe", "typed_decision", "past", "jev-1.14.0"},
		ProviderCatalogModelReplacement{"openai", "text", "past", "gpt-6.2-astra"},
		ProviderCatalogModelReplacement{"openai", "dictation", "prior-transcriber", "gpt-transcribe"},
		ProviderCatalogModelReplacement{"dictator", "subtitle_creation", "past", "whisper-small"},
		ProviderCatalogModelReplacement{"openai", "image_editing", "past-image", "gpt-image-2.6-flare"},
	))
	for _, test := range []struct {
		provider, model, endpoint string
		want                      bool
	}{
		{"typesafe", "past", usageEndpointSystemOne, true},
		{"openai", "past", usageEndpointText, true},
		{"openai", "past", usageEndpointV2, true},
		{"openai", "past", usageEndpointMCP, true},
		{"openai", "prior-transcriber", usageEndpointDictation, true},
		{"dictator", "past", usageEndpointMedia, true},
		{"openai", "past-image", usageEndpointMedia, true},
		{"openai", "past", usageEndpointMedia, false},
		{"openai", "past", usageEndpointDictation, false},
		{"openai", "past", usageEndpointSystemOne, false},
		{"openai", "past-image", usageEndpointV2, false},
		{"openai", "past", "unknown", false},
		{"other", "past", usageEndpointMCP, false},
	} {
		record := managedUsageEventRecord{ProviderID: test.provider, ModelID: test.model, Endpoint: test.endpoint}
		if got := managedUsageRouteIsCurrent(record, registry); got != test.want {
			t.Errorf("%+v got %v", test, got)
		}
	}
}

func TestCatalogReplacementAudioDefaults(t *testing.T) {
	registry := replacementRegistry(t, replacementSchema(
		ProviderCatalogModelReplacement{"openai", "dictation", "old-audio", "gpt-transcribe"},
		ProviderCatalogModelReplacement{"elevenlabs", "speech_generation", "old-voice", "eleven_flash_v2_5"},
		ProviderCatalogModelReplacement{"dictator", "audio_diarization", "past", "whisper-base"},
		ProviderCatalogModelReplacement{"dictator", "subtitle_creation", "past", "whisper-base"},
	))
	projected := projectTextCutoverPredecessorDefaults(registry, TenantDefaults{TranscriptionProvider: "dictator", TranscriptionModel: "past", SpeechProvider: "elevenlabs", SpeechModel: "old-voice"})
	if projected.TranscriptionModel != "whisper-base" || projected.SpeechModel != "eleven_flash_v2_5" {
		t.Fatalf("predecessor projection = %+v", projected)
	}
	db, tenants, profiles, events := textRetirementDatabase(t, ProviderNameOpenAI, []textRetirementMapping{{"gpt-6.2-astra", "gpt-6.2-astra", "high"}}, managedCatalogRefreshVersion, false)
	tenant := tenants[0]
	if err := db.Create(&managedProviderProfileRecord{TenantID: tenant.TenantID, ProviderID: "elevenlabs", CreatedAt: tenant.CreatedAt, UpdatedAt: tenant.UpdatedAt}).Error; err != nil {
		t.Fatal(err)
	}
	seedCatalogRefreshHostedGrant(t, db, tenant, "elevenlabs")
	if err := db.Model(&tenant).UpdateColumns(managedTenantRecord{
		DefaultTranscriptionProvider: "openai", DefaultTranscriptionModel: "old-audio",
		DefaultSpeechProvider: "elevenlabs", DefaultSpeechModel: "old-voice",
	}).Error; err != nil {
		t.Fatal(err)
	}
	tenant.DefaultTranscriptionModel, tenant.DefaultSpeechModel = "gpt-transcribe", "eleven_flash_v2_5"
	for attempt := 0; attempt < 2; attempt++ {
		if err := initializeManagedTenantSchema(db, internalManagedProviderKeyCipher(), registry); err != nil {
			t.Fatal(err)
		}
		assertReplacementState(t, db, tenant, profiles[0], events[0])
		requireCatalogRefreshGrantUnchanged(t, db)
	}
}

func TestCatalogReplacementRequiresCompatibleEffort(t *testing.T) {
	registry := replacementRegistry(t, replacementSchema(ProviderCatalogModelReplacement{"openai", "text", "old", "gpt-6.2-astra"}))
	for _, scope := range []string{textCutoverDefaultScope, textCutoverProfileScope, "hosted"} {
		t.Run(scope, func(t *testing.T) {
			db, tenants, _, _ := textRetirementDatabase(t, "openai", []textRetirementMapping{{"old", "gpt-6.2-astra", "none"}}, managedCatalogRefreshVersion, false)
			if scope != textCutoverDefaultScope {
				if err := db.Model(&tenants[0]).UpdateColumn("DefaultModel", "gpt-6-luna").Error; err != nil {
					t.Fatal(err)
				}
			}
			if scope == "hosted" {
				if err := db.Where(&managedTenantConnectionRecord{TenantID: tenants[0].TenantID, ProviderID: "openai"}).Delete(&managedTenantConnectionRecord{}).Error; err != nil {
					t.Fatal(err)
				}
				seedCatalogRefreshHostedGrant(t, db, tenants[0], "openai")
			}
			before := catalogRefreshHostedState(t, db)
			writes := 0
			if err := db.Callback().Update().Before("gorm:update").Register("detect_replacement_writes", func(tx *gorm.DB) { writes++ }); err != nil {
				t.Fatal(err)
			}
			err := initializeManagedTenantSchema(db, internalManagedProviderKeyCipher(), registry)
			if !errors.Is(err, errManagedTenantSchemaMigration) || !strings.Contains(err.Error(), "provider_reasoning_decision_required") || writes != 0 || db.Migrator().HasTable(&managedModelReplacementRecord{}) || before != catalogRefreshHostedState(t, db) {
				t.Fatalf("preflight writes=%d error=%v", writes, err)
			}
		})
	}
}

type replacementFailureDriver struct{ gorm.Dialector }
type replacementFailureMigrator struct{ gorm.Migrator }

func (driver replacementFailureDriver) Migrator(db *gorm.DB) gorm.Migrator {
	return replacementFailureMigrator{driver.Dialector.Migrator(db)}
}
func (migrator replacementFailureMigrator) AutoMigrate(models ...any) error {
	if _, marker := models[0].(*managedModelReplacementRecord); marker {
		return errInternalTestDatabase
	}
	return migrator.Migrator.AutoMigrate(models...)
}

func TestCatalogReplacementRollback(t *testing.T) {
	registry := replacementRegistry(t, replacementSchema(
		ProviderCatalogModelReplacement{"openai", "text", "old", "gpt-6.2-astra"},
		ProviderCatalogModelReplacement{"openai", "dictation", "old-transcription", "gpt-transcribe"},
	))
	for _, stage := range []string{"history", "media", "tenants", "profiles", "write profile", "write audio", "receipt table", "receipt", "validation"} {
		t.Run(stage, func(t *testing.T) {
			db, tenants, profiles, events := textRetirementDatabase(t, "openai", []textRetirementMapping{{"old", "gpt-6.2-astra", "high"}}, managedCatalogRefreshVersion, false)
			if err := db.Model(&tenants[0]).UpdateColumns(managedTenantRecord{DefaultTranscriptionProvider: "openai", DefaultTranscriptionModel: "old-transcription"}).Error; err != nil {
				t.Fatal(err)
			}
			if stage == "history" {
				if err := db.AutoMigrate(&managedModelReplacementRecord{}); err != nil {
					t.Fatal(err)
				}
			}
			if stage == "media" {
				if err := db.AutoMigrate(&mediaOperationRecord{}); err != nil {
					t.Fatal(err)
				}
			}
			if stage == "receipt table" {
				db.Dialector = replacementFailureDriver{db.Dialector}
			}
			if stage == "validation" {
				if err := db.Model(&tenants[0]).UpdateColumns(managedTenantRecord{DefaultSpeechProvider: "unconfigured", DefaultSpeechModel: "missing"}).Error; err != nil {
					t.Fatal(err)
				}
			}
			if err := db.Callback().Query().Before("gorm:query").Register("observe_replacement_reads", func(tx *gorm.DB) {
				switch {
				case stage == "history" && tx.Statement.Table == managedReplacementTable,
					stage == "media" && tx.Statement.Table == "media_operation_records",
					stage == "tenants" && tx.Statement.Table == managedTenantTable && slices.Contains(tx.Statement.Selects, "DefaultSpeechModel"),
					stage == "profiles" && tx.Statement.Table == managedProviderProfileTable && slices.Contains(tx.Statement.Selects, "TextModel"):
					tx.AddError(errInternalTestDatabase)
				}
			}); err != nil {
				t.Fatal(err)
			}
			if err := db.Callback().Update().Before("gorm:update").Register("observe_replacement_updates", func(tx *gorm.DB) {
				if stage == "write profile" && tx.Statement.Table == managedProviderProfileTable {
					tx.AddError(errInternalTestDatabase)
				}
				if columns, ok := tx.Statement.Dest.(map[string]any); ok && stage == "write audio" && columns[managedTranscriptionModelColumn] != nil {
					tx.AddError(errInternalTestDatabase)
				}
			}); err != nil {
				t.Fatal(err)
			}
			if err := db.Callback().Create().Before("gorm:create").Register("observe_replacement_receipts", func(tx *gorm.DB) {
				if stage == "receipt" && tx.Statement.Table == managedReplacementTable {
					tx.AddError(errInternalTestDatabase)
				}
			}); err != nil {
				t.Fatal(err)
			}
			err := initializeManagedTenantSchema(db, internalManagedProviderKeyCipher(), registry)
			if !errors.Is(err, errManagedTenantSchemaMigration) || (stage != "validation" && !strings.Contains(err.Error(), errInternalTestDatabase.Error())) {
				t.Fatalf("%s error = %v", stage, err)
			}
			if db.Migrator().HasTable(&managedModelReplacementRecord{}) != (stage == "history") {
				t.Fatal("failed startup changed receipt table")
			}
			assertReplacementState(t, db, tenants[0], profiles[0], events[0])
		})
	}
}

func TestCatalogReplacementPreservesAcceptedMedia(t *testing.T) {
	fixture := newMediaOperationInternalFixture(t)
	service := fixture.service
	// The worker uses the absolute deadline from acceptance.
	acceptedAt := time.Now().UTC()
	service.store.now = func() time.Time { return acceptedAt }
	payload := fixture.payload()
	const key = "preserved-media"
	job, created, err := service.create(t.Context(), fixture.tenant, key, payload)
	if err != nil || !created {
		t.Fatalf("acceptance created=%t error=%v", created, err)
	}
	schema := internalCanonicalProviderCatalog().Schema()
	const next = "test-video-generation"
	for index := range schema.Models {
		if model := &schema.Models[index]; model.ID == payload.Model {
			model.ID, model.Version = next, next
		}
	}
	for index := range schema.Providers {
		provider := &schema.Providers[index]
		if provider.ID != payload.Provider {
			continue
		}
		for route := range provider.Offerings {
			if offering := &provider.Offerings[route]; offering.Model == payload.Model {
				offering.Model, offering.UpstreamModel = next, next
			}
		}
	}
	schema.ModelReplacements = []ProviderCatalogModelReplacement{{payload.Provider, job.CatalogOperation, payload.Model, next}}
	registry := replacementRegistry(t, schema)
	tables, err := fixture.database.Migrator().GetTables()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := preflightCatalogHistory(fixture.database, tables, service.providers); err != nil {
		t.Fatalf("unchanged queued work = %v", err)
	}
	if _, err := preflightCatalogHistory(fixture.database, tables, registry); !errors.Is(err, errManagedTenantSchemaMigration) || !strings.Contains(err.Error(), job.OperationID) {
		t.Fatalf("queued work error = %v", err)
	}
	schema.ModelReplacements = nil
	if _, err := preflightCatalogHistory(fixture.database, tables, replacementRegistry(t, schema)); !errors.Is(err, errManagedTenantSchemaMigration) || !strings.Contains(err.Error(), job.OperationID) {
		t.Fatalf("undeclared removal with queued work = %v", err)
	}
	if err := service.executeOperation("drain-worker", job.OperationID); err != nil {
		t.Fatal(err)
	}
	before, err := service.store.publicResponse(t.Context(), job.TenantID, job.OperationID)
	if err != nil || before.State != MediaOperationStateSucceeded || len(before.Outputs) != 1 || before.Outputs[0].AssetID == "" {
		t.Fatalf("before=%+v error=%v", before, err)
	}
	if _, err := preflightCatalogHistory(fixture.database, tables, registry); err != nil {
		t.Fatal(err)
	}
	service.providers = registry
	service.catalog, err = NewCatalogService(registry.catalog.ModelCatalog())
	if err != nil {
		t.Fatal(err)
	}
	clear(service.adapters)
	replay, created, err := service.create(t.Context(), fixture.tenant, key, payload)
	if err != nil || created || replay.OperationID != job.OperationID || replay.Model != payload.Model {
		t.Fatalf("replay=%+v created=%v error=%v", replay, created, err)
	}
	after, err := service.store.publicResponse(t.Context(), job.TenantID, replay.OperationID)
	if err != nil || !reflect.DeepEqual(before, after) {
		t.Fatalf("after=%+v err=%v", after, err)
	}
	if _, _, err := service.create(t.Context(), fixture.tenant, "new-request", payload); !errors.Is(err, errMediaOperationUnavailable) {
		t.Fatalf("new request error=%v", err)
	}
}

func TestCatalogReplacementSystemOnePassthrough(t *testing.T) {
	registry := replacementRegistry(t, replacementSchema(ProviderCatalogModelReplacement{"typesafe", ModelOperationTypedDecision, "retired-decision", "jev-1.14.0"}))
	configured := registry.forTenant(tenant{providerSettings: map[providerID]managedProviderSettings{"typesafe": {connectionValues: map[string]string{"api_key": "test-key"}}}})
	for _, model := range []string{"jev-1.14.0", "jev-latest"} {
		if _, _, err := configured.resolveSystemOneRequest(model); err != nil {
			t.Fatalf("model=%s: %v", model, err)
		}
	}
	if _, _, err := configured.resolveSystemOneRequest("retired-decision"); !errors.Is(err, ErrUnknownModel) {
		t.Fatalf("explicit retired model passed through to TypeSafe: %v", err)
	}
}

func TestCatalogReplacementPendingDependencies(t *testing.T) {
	fixture, _, request := imageBoundaryFixture(t)
	registry := fixture.service.providers
	tables, err := fixture.database.Migrator().GetTables()
	if err != nil {
		t.Fatal(err)
	}
	const old = "gpt-6.2-sol"
	project := func(retire bool) *providerRegistry {
		schema := internalCanonicalProviderCatalog().Schema()
		next := "gpt-6.2-astra"
		if retire {
			next = "successor-sol"
			schema = textRefresh(t, schema, old, next)
		}
		for index := range schema.Providers {
			provider := &schema.Providers[index]
			if provider.ID != request.Provider {
				continue
			}
			if retire {
				provider.Verification.Model = next
			}
			for _, offering := range provider.Offerings {
				for i, control := range offering.Controls {
					if control.ID == imageControlResponsesModel {
						offering.Controls[i].Values = []string{next}
					}
				}
			}
		}
		return replacementRegistry(t, schema)
	}
	changedControls, retired := project(false), project(true)
	schema := internalCanonicalProviderCatalog().Schema()
	schema.Models = slices.DeleteFunc(schema.Models, func(m ProviderCatalogModel) bool { return m.ID == "whisper-small" })
	for index := range schema.Providers {
		provider := &schema.Providers[index]
		provider.Offerings = slices.DeleteFunc(provider.Offerings, func(o ProviderCatalogOffering) bool { return o.Model == "whisper-small" })
	}
	schema.ModelReplacements = []ProviderCatalogModelReplacement{{"dictator", "audio_transcription", "whisper-small", "whisper-base"}}
	missingSibling := replacementRegistry(t, schema)
	imageJob := mediaOperationRecord{
		OperationID: "accepted", PublicState: MediaOperationStateQueued, Provider: request.Provider,
		CatalogOperation: ModelOperationImageGeneration, Model: request.Model, NormalizedInput: request.Input,
		NormalizedControls: request.Controls, ExecutionBinding: request.ExecutionBinding,
	}
	for _, test := range []struct {
		name      string
		next      *providerRegistry
		change    func(*mediaOperationRecord)
		wantError bool
	}{
		{"unchanged", registry, nil, false},
		{"retired auxiliary model", retired, nil, true},
		{"dropped control", changedControls, func(job *mediaOperationRecord) { job.PublicState = MediaOperationStateRunning }, true},
		{"missing binding", registry, func(job *mediaOperationRecord) { job.ExecutionBinding = "" }, true},
		{"malformed controls", registry, func(job *mediaOperationRecord) { job.NormalizedControls = []byte("{") }, true},
		{"images surface", retired, func(job *mediaOperationRecord) {
			job.NormalizedControls = []byte(`{"surface":"images"}`)
			job.ExecutionBinding = ""
		}, false},
		{"model-free service", retired, func(job *mediaOperationRecord) { job.Model = ""; job.Provider = "heygen" }, false},
		{"running Dictator job without engine", registry, func(job *mediaOperationRecord) {
			job.Provider, job.Model = ProviderNameDictator, ModelNameDictatorWhisperBase
			job.CatalogOperation, job.PublicState = ModelOperationAudioTranscription, MediaOperationStateRunning
			job.ExecutionBinding = ""
		}, true},
		{"missing sibling operation", missingSibling, func(job *mediaOperationRecord) {
			job.Provider, job.Model, job.CatalogOperation, job.PublicState = "dictator", "whisper-small", "audio_diarization", MediaOperationStateRunning
		}, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			job := imageJob
			if test.change != nil {
				test.change(&job)
			}
			if err := fixture.database.Create(&job).Error; err != nil {
				t.Fatal(err)
			}
			_, err := preflightCatalogHistory(fixture.database, tables, test.next)
			if test.wantError && (!errors.Is(err, errManagedTenantSchemaMigration) || !strings.Contains(err.Error(), job.OperationID)) || !test.wantError && err != nil {
				t.Errorf("preflight = %v", err)
			}
			if err := fixture.database.Delete(&job).Error; err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestCatalogReplacementDictatorQueuedEngineOnRestart(t *testing.T) {
	database, _, _ := newJournalTransactionFixture(t)
	upstream := &hostedDictatorOperationsUpstream{}
	const model = ModelNameDictatorWhisperBase
	server, worker, intent := newHostedDictatorInputFixture(t, database, model, upstream, hostedDictatorInputScenario{
		capability: llmproxycontract.MediaCapabilityAudioTranscribe, operation: ModelOperationAudioTranscription, controls: `{"language":"en"}`,
	})
	accepted := hostedSpeechHTTP(t, server, "queued-transcription", intent, http.StatusAccepted)
	id := accepted["operation_id"].(string)
	if accepted["state"] != MediaOperationStateQueued || upstream.submissions.Load() != 0 {
		t.Fatalf("expected queued operation, got %v", accepted)
	}

	// Open the same database through the real startup transaction before any
	// worker runs. The public selector, provider and operation stay unchanged.
	restart := func(registry *providerRegistry) error {
		config := ManagementConfiguration{DatabaseDialector: database.database.Dialector}
		reopened, err := newGORMManagedTenantDatabase(config, internalManagedProviderKeyCipher(), registry)
		if err != nil {
			return err
		}
		return reopened.close()
	}
	schema := worker.providers.catalog.Schema()
	var routes []ProviderCatalogOffering
	for i := range schema.Providers {
		if provider := &schema.Providers[i]; provider.ID == ProviderNameDictator {
			provider.Label += " (updated)"
			routes = provider.Offerings
		}
	}
	relabeled := replacementRegistry(t, schema)
	// Swap both native IDs so the refreshed catalog still has unique engines.
	for i := range routes {
		switch routes[i].Model {
		case model:
			routes[i].UpstreamModel = ModelNameDictatorWhisperSmall
		case ModelNameDictatorWhisperSmall:
			routes[i].UpstreamModel = model
		}
	}
	remapped := replacementRegistry(t, schema)
	if err := restart(remapped); !errors.Is(err, errManagedTenantSchemaMigration) || !strings.Contains(err.Error(), "reason=pending_media_operation id="+id) {
		t.Fatalf("restart with a different Dictator engine for queued job %s: %v", id, err)
	}
	if err := restart(relabeled); err != nil {
		t.Fatalf("restart with the accepted engine: %v", err)
	}
	if result := hostedMediaWorkerStatus(t, server, id); result["state"] != MediaOperationStateQueued || upstream.submissions.Load() != 0 {
		t.Fatalf("restart changed queued work: %v", result)
	}
	worker.runOperation("dictator-worker", id)
	if result := hostedMediaWorkerStatus(t, server, id); result["state"] != MediaOperationStateSucceeded || upstream.submissions.Load() != 1 {
		t.Fatalf("original job did not finish exactly once: %v", result)
	}
	if err := restart(remapped); err != nil {
		t.Fatalf("completed job blocked the new engine: %v", err)
	}
}

func TestCatalogReplacementBoundWork(t *testing.T) {
	fixture := newMediaOperationInternalFixture(t)
	registry := fixture.service.providers
	catalog, err := NewCatalogService(registry.catalog.ModelCatalog())
	if err != nil {
		t.Fatal(err)
	}
	tables, err := fixture.database.Migrator().GetTables()
	if err != nil {
		t.Fatal(err)
	}
	for _, example := range []struct{ provider, model, operation string }{
		{"fal", "reve-2.1", ModelOperationImageGeneration},
		{"elevenlabs", "eleven_multilingual_v2", ModelOperationSpeechGeneration},
		{"elevenlabs", "eleven_english_sts_v2", ModelOperationSpeechConversion},
	} {
		t.Run(example.model, func(t *testing.T) {
			route, err := catalog.ResolveOffering(example.provider, example.model)
			if err != nil {
				t.Fatal(err)
			}
			provider := registry.definitions[providerID(example.provider)]
			job := mediaOperationRecord{OperationID: "bound-job", Provider: example.provider, Model: example.model, CatalogOperation: example.operation, CatalogRevision: catalog.Revision(), PublicState: MediaOperationStateRunning, NormalizedInput: []byte("{}"), NormalizedControls: []byte("{}")}
			switch example.operation {
			case ModelOperationImageGeneration:
				job.ExecutionBinding = newQueueImageAdapter(route, provider, nil, fixture.service.store, fixture.service.assets).binding
			case ModelOperationSpeechGeneration:
				job.ExecutionBinding = newProviderGenerationAdapter(route, provider, nil, fixture.service.store, fixture.service.assets, catalog.Revision()).binding
			case ModelOperationSpeechConversion:
				job.ExecutionBinding = newProviderConversionAdapter(route, provider, nil, fixture.service.store, fixture.service.assets, catalog.Revision()).binding
			}
			if err := fixture.database.Create(&job).Error; err != nil {
				t.Fatal(err)
			}
			check := func(next *providerRegistry, blocked bool) {
				t.Helper()
				_, err := preflightCatalogHistory(fixture.database, tables, next)
				if (blocked && (!errors.Is(err, errManagedTenantSchemaMigration) || !strings.Contains(err.Error(), job.OperationID))) || (!blocked && err != nil) {
					t.Errorf("blocked=%t preflight=%v", blocked, err)
				}
			}
			check(registry, false)
			schema := registry.catalog.Schema()
			if example.operation == ModelOperationImageGeneration {
				for _, model := range schema.Models {
					if model.ID == example.model {
						model.ID, model.Version = "reve-updated", "reve-updated"
						schema.Models = append(schema.Models, model)
						break
					}
				}
				for i := range schema.Providers {
					p := &schema.Providers[i]
					if p.ID == example.provider {
						added := p.Offerings[0]
						added.Model = "reve-updated"
						added.UpstreamModel = "reve/updated/text-to-image"
						p.Offerings[0].DefaultOperations = nil
						p.Offerings = append(p.Offerings, added)
					}
				}
				check(replacementRegistry(t, schema), true)
			} else {
				if err := fixture.database.Model(&job).UpdateColumn("CatalogRevision", "prior-voice-authority").Error; err != nil {
					t.Fatal(err)
				}
				check(registry, true)
				if err := fixture.database.Model(&job).UpdateColumns(mediaOperationRecord{CatalogRevision: catalog.Revision(), ExecutionBinding: "changed-speech-transport"}).Error; err != nil {
					t.Fatal(err)
				}
				check(registry, true)
			}
			if err := fixture.database.Delete(&job).Error; err != nil {
				t.Fatal(err)
			}
		})
	}
}

// A predecessor migration may have transferred the same ID before it was
// qualified again. Its old decision must agree with the next retirement.
func TestCatalogReplacementRestoredSelection(t *testing.T) {
	const restored, first, next = "gemini-3.1-pro-preview", "gemini-3.6-flash", "gemini-3.8-flash"
	edge := ProviderCatalogModelReplacement{ProviderNameGemini, ModelOperationText, restored, first}
	original := internalCanonicalProviderCatalog().Schema()
	for i := range original.Providers {
		provider := &original.Providers[i]
		if provider.ID == edge.Provider {
			for _, candidate := range provider.Offerings {
				if candidate.Model == first {
					candidate.Model, candidate.UpstreamModel, candidate.DefaultOperations = restored, restored, nil
					provider.Offerings = append(provider.Offerings, candidate)
					break
				}
			}
		}
	}
	db, tenants, profiles, events := textRetirementDatabase(t, edge.Provider, []textRetirementMapping{{restored, first, "high"}}, managedCatalogRefreshVersion, false)
	open := func(registry *providerRegistry, want string) {
		t.Helper()
		for range 2 {
			if err := initializeManagedTenantSchema(db, internalManagedProviderKeyCipher(), registry); err != nil {
				t.Fatal(err)
			}
			tenants[0].DefaultModel, profiles[0].TextModel = want, want
			assertReplacementState(t, db, tenants[0], profiles[0], events[0])
		}
	}
	open(replacementRegistry(t, original), restored)
	retired := replacementSchema(edge)
	open(replacementRegistry(t, retired), first)
	var receipt managedModelReplacementRecord
	if err := db.First(&receipt).Error; err != nil || receipt.SourceModel != restored || receipt.TargetModel != first {
		t.Fatalf("first receipt = %+v, err=%v", receipt, err)
	}
	conflict := edge
	conflict.TargetModel = next
	if _, err := NewProviderCatalog(replacementSchema(conflict)); !errors.Is(err, ErrInvalidModelCatalog) || !strings.Contains(err.Error(), "duplicate_source") {
		t.Fatalf("conflicting historical destination accepted: %v", err)
	}
	self := replacementSchema(edge)
	for i := range self.ModelMigrations {
		if self.ModelMigrations[i].SourceModel == restored {
			self.ModelMigrations[i].TargetModel = restored
		}
	}
	if _, err := NewProviderCatalog(self); !errors.Is(err, ErrInvalidModelCatalog) {
		t.Fatalf("replacement hid an invalid self-reference: %v", err)
	}
	retired.ModelReplacements = append(retired.ModelReplacements, ProviderCatalogModelReplacement{edge.Provider, edge.Operation, first, next})
	for i := range retired.Providers {
		provider := &retired.Providers[i]
		if provider.ID == edge.Provider {
			provider.Verification.Model = next
			for j := range provider.Offerings {
				route := &provider.Offerings[j]
				switch route.Model {
				case first:
					route.Enabled, route.DefaultOperations = ModelDisabled, nil
				case next:
					route.DefaultOperations = []string{edge.Operation}
				}
			}
		}
	}
	registry := replacementRegistry(t, retired)
	open(registry, next)
	if target, found := registry.modelMigrationTarget(managedGeminiRouteRetirementVersion, edge.Provider, edge.Operation, restored); !found || target != next || !slices.Equal(registry.catalog.Schema().ModelMigrations, original.ModelMigrations) {
		t.Fatalf("historical projection = %q, found=%v", target, found)
	}
	var again managedModelReplacementRecord
	if err := db.Where(&managedModelReplacementRecord{SourceModel: restored}).First(&again).Error; err != nil || !reflect.DeepEqual(receipt, again) {
		t.Fatalf("changed direct receipt = %+v, err=%v", again, err)
	}
}
