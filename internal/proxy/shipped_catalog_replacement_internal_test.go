package proxy

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/tyemirov/llm-proxy/internal/testfixtures/catalogdata"
	"gopkg.in/yaml.v3"
	"gorm.io/gorm"
)

// Exercise deployment inputs independently of the fixed protocol examples.
// This also catches an enabled provider whose credential check still names a
// disabled offering, a supported configuration for deliberate outage tests.
func TestProviderCatalogShippedSelections(t *testing.T) {
	var source ProviderCatalogSchema
	if err := yaml.Unmarshal(catalogdata.YAML(t, catalogdata.ShippedProviders), &source); err != nil {
		t.Fatal(err)
	}
	verifyConfiguredSelections(t, source, internalShippedProviderCatalog(t))
}

func TestProviderCatalogSplitDefaults(t *testing.T) {
	source := internalCanonicalProviderCatalog().Schema()
	for _, provider := range source.Providers {
		if provider.ID == ProviderNameDictator {
			for index := range provider.Offerings {
				route := &provider.Offerings[index]
				switch route.Model {
				case "whisper-base":
					route.DefaultOperations = slices.DeleteFunc(route.DefaultOperations, func(operation string) bool { return operation == ModelOperationAudioDiarization })
				case "whisper-small":
					route.DefaultOperations = []string{ModelOperationAudioDiarization}
				}
			}
		}
	}
	verifyConfiguredSelections(t, source, replacementRegistry(t, source).catalog)
}

func verifyConfiguredSelections(t *testing.T, source ProviderCatalogSchema, catalog *ProviderCatalog) {
	t.Helper()
	registry := newProviderRegistry(Configuration{ProviderCatalog: catalog})
	service, err := NewCatalogService(catalog.ModelCatalog())
	if err != nil {
		t.Fatal(err)
	}
	models := map[string]bool{}
	for _, model := range source.Models {
		models[model.ID] = model.Enabled == ModelEnabled
	}
	for _, provider := range source.Providers {
		definition, present := registry.definitions[providerID(provider.ID)]
		if present != (provider.Enabled != ModelDisabled) {
			t.Fatalf("provider=%s active=%t", provider.ID, present)
		}
		if !present {
			continue
		}
		if definition.verification != provider.Verification {
			t.Fatalf("%s verification = %+v", provider.ID, definition.verification)
		}
		if check := provider.Verification; check.Model != "" {
			selection, found := definition.textModels[check.Model]
			if !found || selection.transportIdentifier != check.Transport {
				t.Errorf("provider=%s unavailable verification=%+v", provider.ID, check)
			}
		}
		var transcriptionDefaults []string
		for _, route := range provider.Offerings {
			pair := provider.ID + "/" + route.Model
			actual, err := service.ResolveOffering(provider.ID, route.Model)
			if !models[route.Model] || route.Enabled == ModelDisabled {
				if err == nil {
					t.Errorf("disabled route %s resolved", pair)
				}
				continue
			}
			if err != nil || actual.ProviderModel != route.UpstreamModel || actual.Transport != route.Transport || !slices.Equal(actual.Operations, route.Operations) || !slices.Equal(actual.DefaultOperations, route.DefaultOperations) {
				t.Fatalf("route %s lost its configured mapping: %v", pair, err)
			}
			if slices.Contains(route.Operations, ModelOperationText) {
				_, model, err := registry.resolveTextModel(provider.ID, route.Model, "", "", route.WebSearch)
				if err != nil || model.providerIdentifier.string() != route.UpstreamModel || model.transportIdentifier != route.Transport {
					t.Fatalf("text route=%s upstream=%s err=%v", pair, model.providerIdentifier, err)
				}
			}
			for _, operation := range route.DefaultOperations {
				var resolved modelID
				switch operation {
				case ModelOperationText:
					resolved = definition.defaultTextModel
				case ModelOperationTypedDecision:
					resolved = definition.defaultTypedDecisionModel
				case ModelOperationDictation, ModelOperationAudioTranscription, ModelOperationAudioDiarization, ModelOperationAudioAlignment, ModelOperationSubtitleCreation:
					transcriptionDefaults = append(transcriptionDefaults, route.Model)
					transcription := definition.transcriptionModels[route.Model]
					if !slices.Contains(transcription.operations, operation) {
						t.Errorf("%s missing default operation %s", pair, operation)
					}
					resolved = transcription.identifier
				case ModelOperationSpeechGeneration:
					resolved = definition.defaultSpeechModel
				default:
					continue
				}
				if resolved.string() != route.Model {
					t.Errorf("%s default=%s want %s", operation, resolved, pair)
				}
			}
		}
		// Management has one transcription preference across these operations.
		if len(transcriptionDefaults) > 0 && !slices.Contains(transcriptionDefaults, definition.defaultTranscriptionModel.string()) {
			t.Errorf("%s managed selection %s outside defaults %v", provider.ID, definition.defaultTranscriptionModel, transcriptionDefaults)
		}
	}
	for _, edge := range source.ModelReplacements {
		t.Run(edge.Provider+"/"+edge.Operation+"/"+edge.SourceModel, func(t *testing.T) {
			if route, err := service.ResolveOffering(edge.Provider, edge.SourceModel); err == nil && slices.Contains(route.Operations, edge.Operation) {
				t.Fatal("retired operation resolved")
			}
			target := edge.TargetModel
			for {
				index := slices.IndexFunc(source.ModelReplacements, func(candidate ProviderCatalogModelReplacement) bool {
					return candidate.Provider == edge.Provider && candidate.Operation == edge.Operation && candidate.SourceModel == target
				})
				if index < 0 {
					break
				}
				target = source.ModelReplacements[index].TargetModel
			}
			route, err := service.ResolveOffering(edge.Provider, target)
			if err != nil || !slices.Contains(route.Operations, edge.Operation) {
				t.Fatalf("terminal target %s: %v", target, err)
			}
			switch edge.Operation {
			case ModelOperationText:
				if _, _, err := registry.resolveTextModel(edge.Provider, edge.SourceModel, "", "", false); !errors.Is(err, ErrUnknownModel) {
					t.Fatalf("retired text selector error=%v", err)
				}
			case ModelOperationTypedDecision:
				if _, _, err := registry.resolveSystemOneRequest(edge.SourceModel); !errors.Is(err, ErrUnknownModel) {
					t.Fatalf("retired decision selector error=%v", err)
				}
			case ModelOperationDictation, ModelOperationAudioTranscription, ModelOperationAudioDiarization, ModelOperationAudioAlignment, ModelOperationSubtitleCreation:
				if _, _, err := registry.resolveDictationModel(edge.Provider, edge.SourceModel, "", ""); err == nil {
					t.Fatal("retired transcription resolved")
				}
			case ModelOperationSpeechGeneration:
				if _, _, err := registry.resolveSpeechModel(edge.Provider, edge.SourceModel); err == nil {
					t.Fatal("retired speech resolved")
				}
			default:
				return
			}
			if edge.Operation != ModelOperationTypedDecision {
				checkShippedStoredReplacement(t, registry, edge, target)
			}
		})
	}
}

// Seed an old installation with the original selection. Opening it twice with
// the shipped catalog must keep the exact historical grant and usage identity.
func checkShippedStoredReplacement(t *testing.T, registry *providerRegistry, edge ProviderCatalogModelReplacement, target string) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(t.TempDir()+"/selections.db"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := initializeManagedTenantSchema(db, internalManagedProviderKeyCipher(), internalManagementProviderRegistry()); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	user := managedUserRecord{UserID: "owner", CreatedAt: now, UpdatedAt: now}
	tenant := fakeTenantRecord(user.UserID, "refresh", "Refresh", now)
	profile := managedProviderProfileRecord{TenantID: tenant.TenantID, ProviderID: edge.Provider, TextModel: registry.definitions[providerID(edge.Provider)].defaultTextModel.string(), CreatedAt: now, UpdatedAt: now}
	event := managedUsageEventRecord{ID: 1, TenantID: tenant.TenantID, Endpoint: usageEndpointMedia, ProviderID: edge.Provider, ModelID: edge.SourceModel, StatusCode: 200, Disposition: managedUsageDispositionSucceeded, OutcomeCode: managedUsageOutcomeSuccess, CreatedAt: now}
	selectModel := func(model string) {
		switch edge.Operation {
		case ModelOperationText:
			tenant.DefaultProvider, tenant.DefaultModel, profile.TextModel = edge.Provider, model, model
			event.Endpoint = usageEndpointV2
		case ModelOperationSpeechGeneration:
			tenant.DefaultSpeechProvider, tenant.DefaultSpeechModel = edge.Provider, model
		default:
			tenant.DefaultTranscriptionProvider, tenant.DefaultTranscriptionModel = edge.Provider, model
			event.Endpoint = usageEndpointDictation
		}
	}
	selectModel(edge.SourceModel)
	for _, record := range []any{&user, &tenant, &profile, &event} {
		if err := db.Create(record).Error; err != nil {
			t.Fatal(err)
		}
	}
	seedCatalogRefreshHostedGrant(t, db, tenant, edge.Provider)
	selectModel(target)
	for range 2 {
		if err := initializeManagedTenantSchema(db, internalManagedProviderKeyCipher(), registry); err != nil {
			t.Fatal(err)
		}
		assertReplacementState(t, db, tenant, profile, event)
		requireCatalogRefreshGrantUnchanged(t, db)
	}
}
