package proxy

import (
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const managedReplacementTable = "managed_model_replacement_records"

// Each receipt stores the direct edge, even on an empty installation. Later
// refreshes add edges. They cannot change a decision already made here.
type managedModelReplacementRecord struct {
	Provider    string    `gorm:"primaryKey"`
	Operation   string    `gorm:"primaryKey"`
	SourceModel string    `gorm:"primaryKey"`
	TargetModel string    `gorm:"not null"`
	AppliedAt   time.Time `gorm:"autoCreateTime"`
}

type managedReplacementPlan struct {
	receipts []managedModelReplacementRecord
	applied  map[replacementKey]bool
	text     managedTextCutoverPlan
	audio    []managedAudioSelection
}

type managedAudioSelection struct {
	previous       managedTenantRecord
	column, target string
}

// Check the immutable history and pending work before any schema transition.
// The outer startup transaction owns the preflight, all writes and validation.
func preflightCatalogHistory(db *gorm.DB, tables []string, providers *providerRegistry) (managedReplacementPlan, error) {
	plan := managedReplacementPlan{applied: make(map[replacementKey]bool)}
	plan.text.cutover.label = "replacement"
	seen := make(map[replacementKey]bool)
	if slices.Contains(tables, managedReplacementTable) {
		var receipts []managedModelReplacementRecord
		if err := db.Find(&receipts).Error; err != nil {
			return plan, fmt.Errorf("%w: read model replacement history: %w", errManagedTenantSchemaMigration, err)
		}
		for _, receipt := range receipts {
			key := replacementKey{receipt.Provider, receipt.Operation, receipt.SourceModel}
			if target, present := providers.replacements.direct[key]; !present || target != receipt.TargetModel {
				return plan, fmt.Errorf("%w: reason=replacement_history_changed provider=%s operation=%s source_model=%s target_model=%s", errManagedTenantSchemaMigration, key.provider, key.operation, key.model, receipt.TargetModel)
			}
			seen[key] = true
			plan.applied[key.stored()] = true
		}
	}
	for key, target := range providers.replacements.direct {
		if !seen[key] {
			plan.receipts = append(plan.receipts, managedModelReplacementRecord{Provider: key.provider, Operation: key.operation, SourceModel: key.model, TargetModel: target})
		}
	}
	if slices.Contains(tables, "media_operation_records") {
		var active []mediaOperationRecord
		if err := db.Select("OperationID", "Provider", "CatalogOperation", "Model", "CatalogRevision", "NormalizedControls", "ExecutionBinding").Where(clause.IN{
			Column: clause.Column{Name: "public_state"}, Values: []any{MediaOperationStateQueued, MediaOperationStateRunning},
		}).Find(&active).Error; err != nil {
			return plan, fmt.Errorf("%w: read pending media operations: %w", errManagedTenantSchemaMigration, err)
		}
		routes := make(map[replacementKey]ProviderOffering)
		for _, offering := range providers.catalog.modelCatalog.Offerings {
			for _, operation := range offering.Operations {
				routes[replacementKey{offering.Provider, operation, offering.Model}] = offering
			}
		}
		for _, work := range active {
			if work.Model != "" && !providers.preservesMediaRoute(work, routes) {
				return plan, fmt.Errorf("%w: reason=pending_media_operation id=%s provider=%s operation=%s model=%s", errManagedTenantSchemaMigration, work.OperationID, work.Provider, work.CatalogOperation, work.Model)
			}
		}
	}
	return plan, nil
}

// An accepted job retains its exact adapter. Responses jobs also pin the
// selected text model and upstream transport for execution and recovery.
func (providers *providerRegistry) preservesMediaRoute(work mediaOperationRecord, routes map[replacementKey]ProviderOffering) bool {
	offering, found := routes[replacementKey{work.Provider, work.CatalogOperation, work.Model}]
	if !found {
		return false
	}
	definition := providers.definitions[providerID(work.Provider)]
	switch offering.WireContract {
	case CatalogProtocolDictatorSpeechV1:
		return work.ExecutionBinding == dictatorExecutionBinding(offering.ProviderModel)
	case CatalogProtocolFALQueueImages:
		return work.ExecutionBinding == queueImageExecutionBinding(offering)
	case CatalogProtocolElevenLabsSpeech, CatalogProtocolElevenLabsConversion:
		// The stored voice authority also includes the catalog revision.
		return work.CatalogRevision == providers.catalog.modelCatalog.Revision &&
			work.ExecutionBinding == speechExecutionBinding(offering, definition, work.CatalogOperation, offering.WireContract)
	case CatalogProtocolOpenAIImages:
		return preservesImageRoute(work, definition, offering, routes)
	default:
		return work.ExecutionBinding == ""
	}
}

func preservesImageRoute(work mediaOperationRecord, definition providerDefinition, offering ProviderOffering, routes map[replacementKey]ProviderOffering) bool {
	var controls imageGenerationControls
	if json.Unmarshal(work.NormalizedControls, &controls) != nil {
		return false
	}
	if controls.Surface != "responses" {
		return work.ExecutionBinding == ""
	}
	text, enabled := routes[replacementKey{work.Provider, ModelOperationText, controls.ResponsesModel}]
	for _, control := range offering.Controls {
		if control.ID == imageControlResponsesModel && slices.Contains(control.Values, controls.ResponsesModel) {
			return enabled && work.ExecutionBinding == imageResponsesExecutionBinding(definition, offering, text.ProviderModel)
		}
	}
	return false
}

func (plan managedReplacementPlan) validateSource(key replacementKey, tenantID string) error {
	if plan.applied[key] {
		return fmt.Errorf("%w: reason=retired_selection_after_replacement tenant=%s provider=%s operation=%s model=%s", errManagedTenantSchemaMigration, tenantID, key.provider, key.operation, key.model)
	}
	return nil
}

func (plan *managedReplacementPlan) selectRoutes(db *gorm.DB, providers *providerRegistry) error {
	var tenants []managedTenantRecord
	if err := db.Select("TenantID", "DefaultProvider", "DefaultModel", "DefaultTranscriptionProvider", "DefaultTranscriptionModel", "DefaultSpeechProvider", "DefaultSpeechModel").Find(&tenants).Error; err != nil {
		return fmt.Errorf("%w: read replacement defaults: %w", errManagedTenantSchemaMigration, err)
	}
	for _, tenant := range tenants {
		defaults := tenant.defaults()
		for _, route := range prepaidRoutes(&defaults) {
			key := storedReplacementKey(*route.provider, route.operation, *route.model)
			target, changed := providers.replacements.terminal[key]
			if !changed {
				continue
			}
			if err := plan.validateSource(key, tenant.TenantID); err != nil {
				return err
			}
			switch key.operation {
			case ModelOperationText:
				plan.text.tenants = append(plan.text.tenants, managedTextCutoverSelection{tenant.TenantID, *route.provider, *route.model, target})
			case ModelOperationDictation:
				previous := managedTenantRecord{TenantID: tenant.TenantID, DefaultTranscriptionProvider: *route.provider, DefaultTranscriptionModel: *route.model}
				plan.audio = append(plan.audio, managedAudioSelection{previous, managedTranscriptionModelColumn, target})
			case ModelOperationSpeechGeneration:
				previous := managedTenantRecord{TenantID: tenant.TenantID, DefaultSpeechProvider: *route.provider, DefaultSpeechModel: *route.model}
				plan.audio = append(plan.audio, managedAudioSelection{previous, managedSpeechModelColumn, target})
			}
		}
	}
	var profiles []managedProviderProfileRecord
	if err := db.Select("TenantID", "ProviderID", "TextModel").Find(&profiles).Error; err != nil {
		return fmt.Errorf("%w: read replacement profiles: %w", errManagedTenantSchemaMigration, err)
	}
	for _, profile := range profiles {
		key := storedReplacementKey(profile.ProviderID, ModelOperationText, profile.TextModel)
		if target, changed := providers.replacements.terminal[key]; changed {
			if err := plan.validateSource(key, profile.TenantID); err != nil {
				return err
			}
			plan.text.profiles = append(plan.text.profiles, managedTextCutoverSelection{profile.TenantID, profile.ProviderID, profile.TextModel, target})
		}
	}
	return plan.text.validateMigratedEfforts(db, providers)
}

func (plan managedReplacementPlan) apply(db *gorm.DB, providers *providerRegistry) error {
	if len(providers.replacements.direct) == 0 {
		return nil
	}
	if err := plan.selectRoutes(db, providers); err != nil {
		return err
	}
	if err := applyManagedTextCutover(db, plan.text); err != nil {
		return err
	}
	for _, update := range plan.audio {
		result := db.Model(&managedTenantRecord{}).Where(&update.previous).UpdateColumn(update.column, update.target)
		if result.Error != nil || result.RowsAffected != 1 {
			return fmt.Errorf("%w: replace model tenant=%s column=%s rows=%d: %v", errManagedTenantSchemaMigration, update.previous.TenantID, update.column, result.RowsAffected, result.Error)
		}
	}
	if len(plan.receipts) == 0 {
		return nil
	}
	if slices.ContainsFunc(plan.receipts, retiresDictatorQwen3) {
		if err := migrateDictatorHiggsVoices(db); err != nil {
			return err
		}
	}
	if err := db.AutoMigrate(&managedModelReplacementRecord{}); err != nil {
		return fmt.Errorf("%w: create replacement history: %w", errManagedTenantSchemaMigration, err)
	}
	if err := db.Create(&plan.receipts).Error; err != nil {
		return fmt.Errorf("%w: record model replacements: %w", errManagedTenantSchemaMigration, err)
	}
	return nil
}
