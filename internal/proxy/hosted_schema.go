package proxy

import (
	"fmt"
	"slices"
	"strings"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func initializeHostedSchema(database *gorm.DB) error {
	if err := migratePrepaidAccessGrants(database); err != nil {
		return err
	}
	if err := initializeHostedAccessSchema(database); err != nil {
		return err
	}
	return initializePrepaidAccessSchema(database)
}

func initializeHostedAccessSchema(database *gorm.DB) error {
	models := []any{&managedBillingAccountRecord{}, &managedPlatformConnectionRecord{}, &managedPlatformCredentialRecord{},
		&managedHostedCreationRecord{}, &managedHostedGrantRecord{}, &managedHostedGrantRevisionRecord{}, &managedHostedTenantAssignmentRecord{}}
	migrator := database.Migrator()
	present := 0
	for _, model := range models {
		if migrator.HasTable(model) {
			present++
		}
	}
	if present == 0 {
		if err := database.AutoMigrate(models...); err != nil {
			return fmt.Errorf("%w: operation=create_hosted_schema: %w", errManagedTenantSchemaMigration, err)
		}
		if err := createManagedAssignmentConstraints(database); err != nil {
			return fmt.Errorf("%w: operation=create_hosted_schema: %w", errManagedTenantSchemaMigration, err)
		}
		return validateHostedRecords(database)
	}
	if present != len(models) {
		return fmt.Errorf("%w: operation=validate_hosted_schema reason=partial_schema", errManagedTenantSchemaMigration)
	}
	for _, model := range models {
		if err := validateHostedTable(database, model); err != nil {
			return fmt.Errorf("%w: operation=validate_hosted_schema: %w", errManagedTenantSchemaMigration, err)
		}
	}
	if err := validateManagedAssignmentConstraints(database); err != nil {
		return fmt.Errorf("%w: operation=validate_hosted_schema: %w", errManagedTenantSchemaMigration, err)
	}
	return validateHostedRecords(database)
}

func validateHostedTable(database *gorm.DB, model any) error {
	statement := &gorm.Statement{DB: database}
	// Each caller supplies a fixed repository model. Parse describes that Go
	// type; the database shape is checked through the migrator below.
	_ = statement.Parse(model)
	migrator := database.Migrator()
	columns, err := migrator.ColumnTypes(model)
	if err != nil {
		return fmt.Errorf("inspect table=%s: %w", statement.Schema.Table, err)
	}
	if len(columns) != len(statement.Schema.DBNames) {
		return fmt.Errorf("table=%s reason=column_count", statement.Schema.Table)
	}
	for _, column := range columns {
		field, exists := statement.Schema.FieldsByDBName[column.Name()]
		if !exists {
			return fmt.Errorf("table=%s column=%s reason=unknown", statement.Schema.Table, column.Name())
		}
		primary, primaryKnown := column.PrimaryKey()
		if !primaryKnown || primary != field.PrimaryKey {
			return fmt.Errorf("table=%s column=%s reason=primary_key", statement.Schema.Table, column.Name())
		}
		nullable, nullableKnown := column.Nullable()
		if field.NotNull && (!nullableKnown || nullable) {
			return fmt.Errorf("table=%s column=%s reason=nullable", statement.Schema.Table, column.Name())
		}
	}
	for name := range statement.Schema.ParseCheckConstraints() {
		if !migrator.HasConstraint(model, name) {
			return fmt.Errorf("table=%s constraint=%s reason=missing", statement.Schema.Table, name)
		}
	}
	for _, relation := range statement.Schema.Relationships.Relations {
		constraint := relation.ParseConstraint()
		if constraint != nil && constraint.Schema == statement.Schema && !migrator.HasConstraint(model, constraint.Name) {
			return fmt.Errorf("table=%s constraint=%s reason=missing", statement.Schema.Table, constraint.Name)
		}
	}
	expectedIndexes := statement.Schema.ParseIndexes()
	if len(expectedIndexes) == 0 {
		return nil
	}
	indexes, err := migrator.GetIndexes(model)
	if err != nil {
		return fmt.Errorf("inspect table=%s indexes: %w", statement.Schema.Table, err)
	}
	actualIndexes := make(map[string]gorm.Index, len(indexes))
	for _, index := range indexes {
		actualIndexes[index.Name()] = index
	}
	for _, expected := range expectedIndexes {
		actual, exists := actualIndexes[expected.Name]
		if !exists {
			return fmt.Errorf("table=%s index=%s reason=missing", statement.Schema.Table, expected.Name)
		}
		unique, known := actual.Unique()
		expectedColumns := make([]string, len(expected.Fields))
		for position, field := range expected.Fields {
			expectedColumns[position] = field.DBName
		}
		if !known || unique != (expected.Class == "UNIQUE") || !slices.Equal(actual.Columns(), expectedColumns) {
			return fmt.Errorf("table=%s index=%s reason=definition", statement.Schema.Table, expected.Name)
		}
	}
	return nil
}

// migratePrepaidAccessGrants is the one-off move from operator-issued grants,
// which carried offerings and a catalog revision, to system-issued prepaid
// grants. Operator grants never authorized a request: the released
// configuration had no hosted block, so no journal request can reference them.
// Tenants select prepaid access again after this step. Remove it once
// production has run it (I361).
func migratePrepaidAccessGrants(database *gorm.DB) error {
	migrator := database.Migrator()
	if !migrator.HasTable(&managedHostedGrantRecord{}) || !migrator.HasColumn(&managedHostedGrantRecord{}, "catalog_revision") {
		return nil
	}
	if migrator.HasTable(&managedJournalRequestRecord{}) {
		var requests int64
		if err := database.Model(&managedJournalRequestRecord{}).Count(&requests).Error; err != nil {
			return fmt.Errorf("%w: operation=migrate_prepaid_access read journal: %w", errManagedTenantSchemaMigration, err)
		}
		if requests != 0 {
			return fmt.Errorf("%w: operation=migrate_prepaid_access reason=journal_history requests=%d", errManagedTenantSchemaMigration, requests)
		}
	}
	var duplicates []string
	if err := database.Model(&managedPlatformConnectionRecord{}).Group("provider").Having("COUNT(*) > ?", 1).Pluck("provider", &duplicates).Error; err != nil {
		return fmt.Errorf("%w: operation=migrate_prepaid_access read platform connections: %w", errManagedTenantSchemaMigration, err)
	}
	if len(duplicates) != 0 {
		return fmt.Errorf("%w: operation=migrate_prepaid_access reason=duplicate_platform_connection providers=%s", errManagedTenantSchemaMigration, strings.Join(duplicates, ","))
	}
	var assignments []managedHostedTenantAssignmentRecord
	if err := database.Omit(clause.Associations).Find(&assignments).Error; err != nil {
		return fmt.Errorf("%w: operation=migrate_prepaid_access read assignments: %w", errManagedTenantSchemaMigration, err)
	}
	for _, assignment := range assignments {
		if err := clearProviderDefaults(database, assignment.TenantID, assignment.ProviderID); err != nil {
			return fmt.Errorf("%w: operation=migrate_prepaid_access tenant=%s: %w", errManagedTenantSchemaMigration, assignment.TenantID, err)
		}
	}
	steps := []func() error{
		func() error {
			return database.Where("kind = ?", "hosted_access_grant").Delete(&managedHostedCreationRecord{}).Error
		},
		func() error {
			return database.Where("tenant_id IS NOT NULL").Delete(&managedHostedTenantAssignmentRecord{}).Error
		},
		func() error {
			return migrator.DropTable(&managedHostedGrantRevisionRecord{})
		},
		func() error {
			return migrator.DropTable(&managedHostedGrantRecord{})
		},
		func() error {
			// CreateTable leaves the parent tables of the grant unchanged.
			return migrator.CreateTable(&managedHostedGrantRecord{}, &managedHostedGrantRevisionRecord{})
		},
		func() error {
			return migrator.CreateIndex(&managedPlatformConnectionRecord{}, "Provider")
		},
	}
	for index, step := range steps {
		if err := step(); err != nil {
			return fmt.Errorf("%w: operation=migrate_prepaid_access step=%d: %w", errManagedTenantSchemaMigration, index, err)
		}
	}
	return nil
}

// clearProviderDefaults clears each tenant default that names provider.
func clearProviderDefaults(database *gorm.DB, tenantID, provider string) error {
	for _, columns := range [][]string{
		{"default_provider", "default_model", "default_reasoning_effort"},
		{"default_transcription_provider", "default_transcription_model"},
		{"default_speech_provider", "default_speech_model"},
	} {
		updates := map[string]any{}
		for _, column := range columns {
			updates[column] = ""
		}
		if err := database.Model(&managedTenantRecord{}).Where("tenant_id = ?", tenantID).Where(columns[0]+" = ?", provider).Updates(updates).Error; err != nil {
			return err
		}
	}
	return nil
}
