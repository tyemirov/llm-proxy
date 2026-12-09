package proxy

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// The released grant shapes: operator grants with offerings and a catalog revision.
type releasedHostedGrantRecord struct {
	ID                   string `gorm:"primaryKey"`
	BillingAccountID     string `gorm:"not null;index"`
	TenantID             string `gorm:"not null;index"`
	PlatformConnectionID string `gorm:"not null"`
	Provider             string `gorm:"not null"`
	CatalogRevision      string `gorm:"not null"`
	Offerings            []byte `gorm:"not null"`
	State                string `gorm:"not null;check:state IN ('active','suspended','revoked')"`
	Revision             uint64 `gorm:"not null;check:revision > 0"`
	CreatedAt            time.Time
	UpdatedAt            time.Time
}

func (releasedHostedGrantRecord) TableName() string { return "managed_hosted_grant_records" }

type releasedHostedGrantRevisionRecord struct {
	GrantID     string                    `gorm:"primaryKey"`
	Revision    uint64                    `gorm:"primaryKey;check:revision > 0"`
	Grant       releasedHostedGrantRecord `gorm:"foreignKey:GrantID;references:ID;constraint:OnDelete:RESTRICT"`
	State       string                    `gorm:"not null;check:state IN ('active','suspended','revoked')"`
	ActorUserID string                    `gorm:"not null"`
	Reason      string                    `gorm:"not null"`
	CreatedAt   time.Time
}

func (releasedHostedGrantRevisionRecord) TableName() string {
	return "managed_hosted_grant_revision_records"
}

// newReleasedGrantDatabase returns the journal fixture database in the
// released shape: an operator grant for openai assigned to managed-first, a
// grant creation intent, and tenant defaults that name openai.
func newReleasedGrantDatabase(t *testing.T) (*gormManagedTenantDatabase, func(string) journalAdmissionIntent) {
	t.Helper()
	database, intent, _ := newJournalTransactionFixture(t)
	db := database.database
	now := time.Date(2026, 9, 22, 12, 0, 0, 0, time.UTC)
	steps := []func() error{
		func() error {
			return db.Where("tenant_id IS NOT NULL").Delete(&managedHostedTenantAssignmentRecord{}).Error
		},
		func() error {
			return db.Migrator().DropTable(&managedHostedGrantRevisionRecord{}, &managedHostedGrantRecord{})
		},
		func() error {
			return db.AutoMigrate(&releasedHostedGrantRecord{}, &releasedHostedGrantRevisionRecord{})
		},
		func() error {
			return db.Migrator().DropIndex(&managedPlatformConnectionRecord{}, "Provider")
		},
		func() error {
			return db.Create(&releasedHostedGrantRecord{ID: hostedJournalFixtureGrantID, BillingAccountID: "billing-journal", TenantID: "managed-first", PlatformConnectionID: "platform-journal",
				Provider: "openai", CatalogRevision: "journal-catalog", Offerings: []byte(`[{"model":"gpt-6.2-sol","operations":["text"]}]`), State: "suspended", Revision: 2, CreatedAt: now, UpdatedAt: now}).Error
		},
		func() error {
			return db.Omit(clause.Associations).Create(&[]releasedHostedGrantRevisionRecord{
				{GrantID: hostedJournalFixtureGrantID, Revision: 1, State: "active", ActorUserID: "operator", Reason: "Released grant", CreatedAt: now},
				{GrantID: hostedJournalFixtureGrantID, Revision: 2, State: "suspended", ActorUserID: "operator", Reason: "Released suspension", CreatedAt: now},
			}).Error
		},
		func() error {
			return db.Omit(clause.Associations).Create(&managedHostedTenantAssignmentRecord{TenantID: "managed-first", ProviderID: "openai", GrantID: hostedJournalFixtureGrantID, CreatedAt: now}).Error
		},
		func() error {
			return db.Create(&[]managedHostedCreationRecord{
				{ActorUserID: "operator", Kind: "hosted_access_grant", KeyDigest: strings.Repeat("b", 64), RequestMAC: "mac", ResourceID: hostedJournalFixtureGrantID, Response: []byte(`{}`), CreatedAt: now},
				{ActorUserID: "operator", Kind: "platform_connection", KeyDigest: strings.Repeat("c", 64), RequestMAC: "mac", ResourceID: "platform-journal", Response: []byte(`{}`), CreatedAt: now},
			}).Error
		},
		func() error {
			return db.Model(&managedTenantRecord{}).Where("tenant_id = ?", "managed-first").
				Updates(map[string]any{"default_provider": "openai", "default_model": "gpt-6.2-sol"}).Error
		},
	}
	for _, step := range steps {
		if err := step(); err != nil {
			t.Fatal(err)
		}
	}
	return database, intent
}

func initializeReleasedGrantDatabase(database *gormManagedTenantDatabase) error {
	return initializeManagedTenantSchema(database.database, internalManagedProviderKeyCipher(), internalManagementProviderRegistry())
}

// parentTableSchemas returns the stored definitions of the tables that the
// released grants reference. The migration must leave them unchanged.
func parentTableSchemas(t *testing.T, db *gorm.DB) []string {
	t.Helper()
	var schemas []string
	if err := db.Raw("SELECT sql FROM sqlite_master WHERE type = 'table' AND name IN ('managed_user_records','managed_tenant_records','managed_billing_account_records','managed_platform_connection_records') ORDER BY name").Scan(&schemas).Error; err != nil || len(schemas) != 4 {
		t.Fatalf("parent table schemas=%v error=%v", schemas, err)
	}
	return schemas
}

func TestPrepaidAccessMigrationReplacesReleasedGrants(t *testing.T) {
	database, intent := newReleasedGrantDatabase(t)
	parents := parentTableSchemas(t, database.database)
	if err := initializeReleasedGrantDatabase(database); err != nil {
		t.Fatal(err)
	}
	db := database.database
	if migrated := parentTableSchemas(t, db); strings.Join(migrated, "\n") != strings.Join(parents, "\n") {
		t.Fatalf("migration changed parent tables:\n%v\nwant:\n%v", migrated, parents)
	}
	for _, model := range []any{&managedHostedGrantRecord{}, &managedHostedGrantRevisionRecord{}, &managedHostedTenantAssignmentRecord{}} {
		var count int64
		if err := db.Model(model).Count(&count).Error; err != nil || count != 0 {
			t.Fatalf("%T rows=%d error=%v", model, count, err)
		}
	}
	if db.Migrator().HasColumn(&managedHostedGrantRecord{}, "catalog_revision") || db.Migrator().HasColumn(&managedHostedGrantRecord{}, "offerings") {
		t.Fatal("migration kept released grant columns")
	}
	var kinds []string
	if err := db.Model(&managedHostedCreationRecord{}).Order("kind").Pluck("kind", &kinds).Error; err != nil || strings.Join(kinds, ",") != "platform_connection" {
		t.Fatalf("creation intents=%v error=%v", kinds, err)
	}
	var tenant managedTenantRecord
	if err := db.Where("tenant_id = ?", "managed-first").First(&tenant).Error; err != nil || tenant.DefaultProvider != "" || tenant.DefaultModel != "" {
		t.Fatalf("migration kept defaults for the removed assignment: %+v error=%v", tenant, err)
	}
	var profile managedProviderProfileRecord
	if err := db.Where("tenant_id = ? AND provider_id = ?", "managed-first", "openai").First(&profile).Error; err != nil || profile.TextModel != "gpt-6.2-sol" {
		t.Fatalf("migration changed the provider profile: %+v error=%v", profile, err)
	}
	if !db.Migrator().HasIndex(&managedPlatformConnectionRecord{}, "Provider") {
		t.Fatal("migration did not add the platform connection provider index")
	}
	var violations int64
	if err := db.Raw("SELECT COUNT(*) FROM pragma_foreign_key_check").Scan(&violations).Error; err != nil || violations != 0 {
		t.Fatalf("foreign key violations=%d error=%v", violations, err)
	}
	// The tenant selects prepaid access again; a new request references the recreated grant tables.
	err := database.selectPrepaidAccess(t.Context(), prepaidAccessSelection{owner: "owner", tenantID: "managed-first", provider: "openai",
		offerings: []prepaidOffering{{Model: "gpt-6.2-sol", Operations: []string{ModelOperationText}}}, textModel: "gpt-6.2-sol",
		planDefaults: func(record managedTenantRecord, _ providerID) (managedRoutingDefaults, error) {
			return managedRoutingDefaults{tenantDefaults: record.defaults()}, nil
		}, now: time.Date(2026, 9, 22, 12, 0, 0, 0, time.UTC), entropy: strings.NewReader(strings.Repeat("e", 64))})
	if err != nil {
		t.Fatal(err)
	}
	accepted, err := database.admitJournalRequest(t.Context(), intent("after-migration"), func(*gorm.DB, managedJournalRequestRecord) error { return nil })
	if err != nil || accepted.GrantRevision != 1 || !strings.HasPrefix(accepted.GrantID, hostedGrantIDPrefix) {
		t.Fatalf("admission after migration=%+v error=%v", accepted, err)
	}
	if err := initializeReleasedGrantDatabase(database); err != nil {
		t.Fatalf("repeated startup after migration: %v", err)
	}
}

func TestPrepaidAccessMigrationStopsOnJournalHistory(t *testing.T) {
	database, intent := newReleasedGrantDatabase(t)
	if err := database.database.Model(&releasedHostedGrantRecord{}).Where("id = ?", hostedJournalFixtureGrantID).Updates(map[string]any{"state": "active", "revision": 2}).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := database.admitJournalRequest(context.Background(), intent("released-history"), func(*gorm.DB, managedJournalRequestRecord) error { return nil }); err != nil {
		t.Fatal(err)
	}
	err := initializeReleasedGrantDatabase(database)
	if !errors.Is(err, errManagedTenantSchemaMigration) || !strings.Contains(err.Error(), "reason=journal_history requests=1") {
		t.Fatalf("journal history migration error=%v", err)
	}
	var grants int64
	if err := database.database.Model(&releasedHostedGrantRecord{}).Count(&grants).Error; err != nil || grants != 1 {
		t.Fatalf("stopped migration changed grants=%d error=%v", grants, err)
	}
}

func TestPrepaidAccessMigrationStopsOnDuplicatePlatformConnections(t *testing.T) {
	database, _ := newReleasedGrantDatabase(t)
	now := time.Date(2026, 9, 22, 12, 0, 0, 0, time.UTC)
	if err := database.database.Create(&managedPlatformConnectionRecord{ID: "platform-duplicate", Provider: "openai", Name: "Duplicate", Version: 1, CreatedAt: now, UpdatedAt: now}).Error; err != nil {
		t.Fatal(err)
	}
	err := initializeReleasedGrantDatabase(database)
	if !errors.Is(err, errManagedTenantSchemaMigration) || !strings.Contains(err.Error(), "reason=duplicate_platform_connection providers=openai") {
		t.Fatalf("duplicate platform migration error=%v", err)
	}
}
