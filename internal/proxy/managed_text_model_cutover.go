package proxy

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	managedOpenAIGPT56CutoverVersion = 18
	managedCatalogRefreshVersion     = 19
	textCutoverDefaultScope          = "default"
	textCutoverProfileScope          = "provider_profile"
	textCutoverHostedAssignmentTable = "managed_hosted_tenant_assignment_records"
)

type managedTextCutover struct {
	version     int
	predecessor int
	label       string
	provider    string
}

var managedTextCutovers = [...]managedTextCutover{
	{version: managedOpenAIGPT56CutoverVersion, predecessor: managedAccountConnectionsSchemaVersion, label: "openai", provider: ProviderNameOpenAI},
	{version: managedCatalogRefreshVersion, predecessor: managedOpenAIGPT56CutoverVersion, label: "catalog"},
}

func (cutover managedTextCutover) canonicalProvider(provider string) string {
	if cutover.version == managedCatalogRefreshVersion && provider == retiredGrokProviderIdentifier {
		return ProviderNameXAI
	}
	return provider
}

type managedTextCutoverSelection struct {
	tenantID string
	provider string
	source   string
	target   string
}

type managedTextCutoverPlan struct {
	cutover  managedTextCutover
	tenants  []managedTextCutoverSelection
	profiles []managedTextCutoverSelection
	record   bool
}

func textCutoverSourceKey(model string) string {
	return strings.ToLower(newModelID(model).string())
}

func (cutover managedTextCutover) modelTarget(providers *providerRegistry, provider, source string) (string, bool) {
	return providers.modelMigrationTarget(cutover.version, provider, ModelOperationText, textCutoverSourceKey(source))
}

func managedTextCutoverTarget(providers *providerRegistry, provider, model string) (string, bool) {
	for _, cutover := range managedTextCutovers {
		if target, changed := cutover.modelTarget(providers, cutover.canonicalProvider(provider), model); changed {
			return target, true
		}
	}
	return model, false
}

// This projection is confined to predecessor-schema validation. Current request
// routing never resolves a retired selection through a replacement model.
func projectTextCutoverPredecessorDefaults(providers *providerRegistry, defaults TenantDefaults) TenantDefaults {
	if target, changed := managedTextCutoverTarget(providers, defaults.Provider, defaults.Model); changed {
		defaults.Model = target
	}
	return defaults
}

func projectTextCutoverPredecessorProfiles(providers *providerRegistry, profiles []managedProviderProfileRecord) []managedProviderProfileRecord {
	result := append([]managedProviderProfileRecord(nil), profiles...)
	for index := range result {
		if target, changed := managedTextCutoverTarget(providers, result[index].ProviderID, result[index].TextModel); changed {
			result[index].TextModel = target
		}
	}
	return result
}

// Earlier one-off migrations validate against the final catalog without
// mutating a selection ahead of this cutover's model-only update.
func validateTextCutoverPredecessorRoutingDefaults(providers *providerRegistry, settings map[providerID]managedProviderSettings, defaults TenantDefaults) (managedRoutingDefaults, error) {
	projected := make(map[providerID]managedProviderSettings, len(settings))
	for provider, value := range settings {
		if target, changed := managedTextCutoverTarget(providers, provider.string(), value.textModel); changed {
			value.textModel = target
		}
		projected[provider] = value
	}
	return validatePersistedManagedRoutingDefaults(providers, projected, projectTextCutoverPredecessorDefaults(providers, defaults))
}

func (cutover managedTextCutover) validateEffort(providers *providerRegistry, selection managedTextCutoverSelection, effort, scope string) error {
	definition, model, err := providers.resolveTextModel(selection.provider, selection.target, selection.provider, selection.target, false)
	if err == nil {
		err = validateReasoningEffortForResolvedTextRoute(definition, model, effort)
	}
	if err != nil {
		return fmt.Errorf("%w: operation=preflight_%s_cutover tenant=%s provider=%s scope=%s source_model=%s target_model=%s effort=%q reason=provider_reasoning_decision_required: %w", errManagedTenantSchemaMigration, cutover.label, selection.tenantID, selection.provider, scope, selection.source, selection.target, effort, err)
	}
	return nil
}

func (cutover managedTextCutover) validateAssignedProfileEffort(database *gorm.DB, providers *providerRegistry, selection managedTextCutoverSelection, effort string) error {
	assignments := []any{&managedTenantConnectionRecord{TenantID: selection.tenantID, ProviderID: selection.provider}}
	if database.Migrator().HasTable(textCutoverHostedAssignmentTable) {
		assignments = append(assignments, &managedHostedTenantAssignmentRecord{TenantID: selection.tenantID, ProviderID: selection.provider})
	}
	for _, assignment := range assignments {
		var count int64
		if err := database.Model(assignment).Where(assignment).Count(&count).Error; err != nil {
			return fmt.Errorf("%w: operation=preflight_%s_cutover tenant=%s provider=%s scope=%s assignment: %w", errManagedTenantSchemaMigration, cutover.label, selection.tenantID, selection.provider, textCutoverProfileScope, err)
		}
		if count != 0 {
			return cutover.validateEffort(providers, selection, effort, textCutoverProfileScope)
		}
	}
	return nil
}

// preflightManagedTextCutover reads selected model identities before earlier
// schema stages. Current schemas already supply the final inherited effort.
func preflightManagedTextCutover(database *gorm.DB, providers *providerRegistry, cutover managedTextCutover, currentSchema bool) (managedTextCutoverPlan, error) {
	plan := managedTextCutoverPlan{cutover: cutover}
	operation := "preflight_" + cutover.label + "_cutover"
	migrations := providers.modelMigrations[cutover.version]
	if len(migrations) == 0 {
		return plan, nil
	}
	var scopedProviders []any
	for _, migration := range migrations {
		if (cutover.provider != "" && migration.provider != cutover.provider) || migration.operation != ModelOperationText || migration.targetReasoningEffort != "" || !migration.preserveSourceUsage {
			return plan, fmt.Errorf("%w: operation=%s invalid_preservation_policy source_model=%s", errManagedTenantSchemaMigration, operation, migration.source)
		}
		if !slices.Contains(scopedProviders, any(migration.provider)) {
			scopedProviders = append(scopedProviders, migration.provider)
		}
	}
	if cutover.version == managedCatalogRefreshVersion && slices.Contains(scopedProviders, any(ProviderNameXAI)) {
		scopedProviders = append(scopedProviders, retiredGrokProviderIdentifier)
	}
	profileScope := clause.IN{Column: clause.Column{Name: "provider_id"}, Values: scopedProviders}
	if !database.Migrator().HasTable(&managedTenantRecord{}) {
		return plan, nil
	}
	var tenants []managedTenantRecord
	legacyTenantsByUser := map[string]legacyManagedTenantRecord{}
	tenantColumns, columnError := database.Migrator().ColumnTypes(managedTenantTable)
	if columnError != nil {
		return plan, fmt.Errorf("%w: operation=%s inspect_columns table=%s: %w", errManagedTenantSchemaMigration, operation, managedTenantTable, columnError)
	}
	legacyOwnership := false
	for _, column := range tenantColumns {
		if column.Name() == "user_id" {
			legacyOwnership = true
		}
	}
	if legacyOwnership {
		var legacyTenants []legacyManagedTenantRecord
		if err := database.Table(managedTenantTable).Find(&legacyTenants).Error; err != nil {
			return plan, fmt.Errorf("%w: operation=%s tenants: %w", errManagedTenantSchemaMigration, operation, err)
		}
		for _, legacy := range legacyTenants {
			legacyTenantsByUser[legacy.UserID] = legacy
			tenants = append(tenants, managedTenantRecord{TenantID: legacy.TenantID, OwnerUserID: legacy.UserID, DefaultProvider: legacy.DefaultProvider, DefaultModel: legacy.DefaultModel, DefaultReasoningEffort: legacy.DefaultReasoningEffort})
		}
	} else if err := database.Find(&tenants).Error; err != nil {
		return plan, fmt.Errorf("%w: operation=%s tenants: %w", errManagedTenantSchemaMigration, operation, err)
	}
	byID := make(map[string]managedTenantRecord, len(tenants))
	validateStoredEffort := currentSchema || cutover.version == managedOpenAIGPT56CutoverVersion
	for _, tenant := range tenants {
		byID[tenant.TenantID] = tenant
		provider := cutover.canonicalProvider(tenant.DefaultProvider)
		if target, changed := cutover.modelTarget(providers, provider, tenant.DefaultModel); changed {
			selection := managedTextCutoverSelection{tenant.TenantID, provider, tenant.DefaultModel, target}
			if validateStoredEffort {
				if err := cutover.validateEffort(providers, selection, tenant.DefaultReasoningEffort, textCutoverDefaultScope); err != nil {
					return plan, err
				}
			}
			plan.tenants = append(plan.tenants, selection)
		}
	}
	var profiles []managedProviderProfileRecord
	if database.Migrator().HasTable(&managedProviderProfileRecord{}) {
		if err := database.Where(profileScope).Find(&profiles).Error; err != nil {
			return plan, fmt.Errorf("%w: operation=%s profiles: %w", errManagedTenantSchemaMigration, operation, err)
		}
	}
	if legacyOwnership && database.Migrator().HasTable(&managedProviderAPIKeyRecord{}) {
		var predecessor []legacyManagedProviderAPIKeyRecord
		if err := database.Table(managedProviderKeyTable).Where(profileScope).Find(&predecessor).Error; err != nil {
			return plan, fmt.Errorf("%w: operation=%s predecessor profiles table=%s: %w", errManagedTenantSchemaMigration, operation, managedProviderKeyTable, err)
		}
		for _, record := range predecessor {
			owner, exists := legacyTenantsByUser[record.UserID]
			if !exists {
				return plan, fmt.Errorf("%w: operation=%s orphan_user=%s provider=%s", errManagedTenantSchemaMigration, operation, record.UserID, record.ProviderID)
			}
			profiles = append(profiles, managedProviderProfileRecord{TenantID: owner.TenantID, ProviderID: record.ProviderID, TextModel: record.TextModel})
		}
	} else if database.Migrator().HasTable(&managedProviderAPIKeyRecord{}) {
		var predecessor []managedProviderAPIKeyRecord
		if err := database.Where(profileScope).Find(&predecessor).Error; err != nil {
			return plan, fmt.Errorf("%w: operation=%s predecessor profiles table=%s: %w", errManagedTenantSchemaMigration, operation, managedProviderKeyTable, err)
		}
		for _, record := range predecessor {
			// The key-to-profile migration trims the value before the guarded update.
			profiles = append(profiles, managedProviderProfileRecord{TenantID: record.TenantID, ProviderID: record.ProviderID, TextModel: strings.TrimSpace(record.TextModel)})
		}
	}
	for _, profile := range profiles {
		provider := cutover.canonicalProvider(profile.ProviderID)
		if target, changed := cutover.modelTarget(providers, provider, profile.TextModel); changed {
			tenant, exists := byID[profile.TenantID]
			if !exists {
				return plan, fmt.Errorf("%w: operation=%s orphan_tenant=%s", errManagedTenantSchemaMigration, operation, profile.TenantID)
			}
			selection := managedTextCutoverSelection{profile.TenantID, provider, profile.TextModel, target}
			if currentSchema {
				if err := cutover.validateAssignedProfileEffort(database, providers, selection, tenant.DefaultReasoningEffort); err != nil {
					return plan, err
				}
			} else if validateStoredEffort {
				// Predecessor profiles receive assignments during account-connection conversion.
				if err := cutover.validateEffort(providers, selection, tenant.DefaultReasoningEffort, textCutoverProfileScope); err != nil {
					return plan, err
				}
			}
			plan.profiles = append(plan.profiles, selection)
		}
	}
	affected := len(plan.tenants)+len(plan.profiles) > 0
	if database.Migrator().HasTable(&managedSchemaMigrationRecord{}) {
		var marker managedSchemaMigrationRecord
		err := database.Where(&managedSchemaMigrationRecord{Version: cutover.version}).First(&marker).Error
		if err == nil {
			if affected {
				return plan, fmt.Errorf("%w: operation=%s reason=retired_selection_after_cutover", errManagedTenantSchemaMigration, operation)
			}
			return plan, nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return plan, fmt.Errorf("%w: operation=%s marker: %w", errManagedTenantSchemaMigration, operation, err)
		}
		var predecessorCount int64
		if err := database.Model(&managedSchemaMigrationRecord{}).Where(&managedSchemaMigrationRecord{Version: cutover.predecessor}).Count(&predecessorCount).Error; err != nil {
			return plan, err
		}
		plan.record = predecessorCount > 0 || affected
	} else {
		plan.record = affected
	}
	if cutover.version == managedCatalogRefreshVersion && affected && database.Migrator().HasTable(textCutoverHostedAssignmentTable) {
		if err := validateTextCutoverHostedScopes(database, plan.tenants, textCutoverDefaultScope); err != nil {
			return plan, err
		}
		if err := validateTextCutoverHostedScopes(database, plan.profiles, textCutoverProfileScope); err != nil {
			return plan, err
		}
	}
	return plan, nil
}

// Earlier schema migrations can set or clear the tenant's inherited effort.
// Read their actual result inside the startup transaction before changing any
// of this cutover's selections.
func (plan managedTextCutoverPlan) validateMigratedEfforts(database *gorm.DB, providers *providerRegistry) error {
	for _, group := range []struct {
		selections []managedTextCutoverSelection
		scope      string
	}{{plan.tenants, textCutoverDefaultScope}, {plan.profiles, textCutoverProfileScope}} {
		for _, selection := range group.selections {
			var tenant managedTenantRecord
			if err := database.Select("default_reasoning_effort").Where(&managedTenantRecord{TenantID: selection.tenantID}).First(&tenant).Error; err != nil {
				return fmt.Errorf("%w: operation=preflight_%s_cutover tenant=%s scope=%s migrated effort: %w", errManagedTenantSchemaMigration, plan.cutover.label, selection.tenantID, group.scope, err)
			}
			var err error
			if group.scope == textCutoverProfileScope {
				err = plan.cutover.validateAssignedProfileEffort(database, providers, selection, tenant.DefaultReasoningEffort)
			} else {
				err = plan.cutover.validateEffort(providers, selection, tenant.DefaultReasoningEffort, group.scope)
			}
			if err != nil {
				return err
			}
		}
	}
	return nil
}

func validateTextCutoverHostedScopes(database *gorm.DB, selections []managedTextCutoverSelection, scope string) error {
	for _, selection := range selections {
		identity := managedHostedTenantAssignmentRecord{TenantID: selection.tenantID, ProviderID: selection.provider}
		var assignment managedHostedTenantAssignmentRecord
		if err := database.Preload("Grant").Where(&identity).Find(&assignment).Error; err != nil {
			return fmt.Errorf("%w: operation=preflight_catalog_cutover tenant=%s provider=%s hosted assignment: %w", errManagedTenantSchemaMigration, selection.tenantID, selection.provider, err)
		}
		if assignment.GrantID == "" {
			continue
		}
		grant, err := decodeHostedGrant(assignment.Grant)
		if err != nil {
			return fmt.Errorf("%w: operation=preflight_catalog_cutover tenant=%s: %w", errManagedTenantSchemaMigration, selection.tenantID, err)
		}
		permitsTextModel := func(model string) bool {
			return slices.ContainsFunc(grant.offerings, func(offering hostedGrantOffering) bool {
				return offering.Model == model && slices.Contains(offering.Operations, ModelOperationText)
			})
		}
		if scope == textCutoverProfileScope && !permitsTextModel(textCutoverSourceKey(selection.source)) {
			continue
		}
		if !permitsTextModel(selection.target) {
			return fmt.Errorf("%w: operation=preflight_catalog_cutover tenant=%s provider=%s scope=%s grant=%s source_model=%s target_model=%s reason=hosted_scope_ineligible", errManagedTenantSchemaMigration, selection.tenantID, selection.provider, scope, assignment.GrantID, selection.source, selection.target)
		}
	}
	return nil
}

// applyManagedTextCutover changes only model columns. Timestamp, effort, key, prompt,
// assignment and historical usage records retain their exact previous values.
func applyManagedTextCutover(database *gorm.DB, plan managedTextCutoverPlan) error {
	operation := "apply_" + plan.cutover.label + "_cutover"
	for _, selection := range plan.profiles {
		var profile managedProviderProfileRecord
		if err := database.Where(&managedProviderProfileRecord{TenantID: selection.tenantID, ProviderID: selection.provider}).First(&profile).Error; err != nil {
			return fmt.Errorf("%w: operation=%s tenant=%s scope=profile: %w", errManagedTenantSchemaMigration, operation, selection.tenantID, err)
		}
		if profile.TextModel == selection.target {
			continue
		}
		result := database.Model(&managedProviderProfileRecord{}).Where(&managedProviderProfileRecord{TenantID: selection.tenantID, ProviderID: selection.provider, TextModel: selection.source}).UpdateColumn("text_model", selection.target)
		if result.Error != nil || result.RowsAffected != 1 {
			return fmt.Errorf("%w: operation=%s tenant=%s source_model=%s scope=profile rows=%d: %v", errManagedTenantSchemaMigration, operation, selection.tenantID, selection.source, result.RowsAffected, result.Error)
		}
	}
	for _, selection := range plan.tenants {
		var tenant managedTenantRecord
		if err := database.Where(&managedTenantRecord{TenantID: selection.tenantID}).First(&tenant).Error; err != nil {
			return fmt.Errorf("%w: operation=%s tenant=%s scope=default: %w", errManagedTenantSchemaMigration, operation, selection.tenantID, err)
		}
		if tenant.DefaultModel == selection.target {
			continue
		}
		result := database.Model(&managedTenantRecord{}).Where(&managedTenantRecord{TenantID: selection.tenantID, DefaultProvider: selection.provider, DefaultModel: selection.source}).UpdateColumn("default_model", selection.target)
		if result.Error != nil || result.RowsAffected != 1 {
			return fmt.Errorf("%w: operation=%s tenant=%s source_model=%s scope=default rows=%d: %v", errManagedTenantSchemaMigration, operation, selection.tenantID, selection.source, result.RowsAffected, result.Error)
		}
	}
	if !plan.record {
		return nil
	}
	if err := database.AutoMigrate(&managedSchemaMigrationRecord{}); err != nil {
		return fmt.Errorf("%w: operation=%s marker schema: %w", errManagedTenantSchemaMigration, operation, err)
	}
	if err := database.Clauses(clause.OnConflict{DoNothing: true}).Create(&managedSchemaMigrationRecord{Version: plan.cutover.version, AppliedAt: time.Now().UTC()}).Error; err != nil {
		return fmt.Errorf("%w: operation=%s marker: %w", errManagedTenantSchemaMigration, operation, err)
	}
	return nil
}
