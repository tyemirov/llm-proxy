package proxy

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	managementPrepaidAccessPath = managementBillingAccountPath + "/prepaid-access"
	prepaidAccessSuspended      = "suspended"
	prepaidAccessSelectReason   = "Tenant selected prepaid access"
	prepaidAccessDetachReason   = "Tenant detached prepaid access"
)

// prepaidOffering is one model of a provider with the operations that
// hosted.offerings enables for prepaid access. Provider services have no model.
type prepaidOffering struct {
	Model      string   `json:"model,omitempty"`
	Operations []string `json:"operations"`
}

// prepaidOfferings groups the enabled hosted offering scopes by provider. It is
// the only authority for the models and operations of prepaid access.
type prepaidOfferings map[providerID][]prepaidOffering

func newPrepaidOfferings(settings *hostedRuntimeSettings) prepaidOfferings {
	offerings := prepaidOfferings{}
	if settings == nil {
		return offerings
	}
	grouped := map[providerID]map[string][]string{}
	for key := range settings.offerings {
		provider := providerID(key.provider)
		if grouped[provider] == nil {
			grouped[provider] = map[string][]string{}
		}
		grouped[provider][key.model] = append(grouped[provider][key.model], key.operation)
	}
	for provider, models := range grouped {
		for model, operations := range models {
			slices.Sort(operations)
			offerings[provider] = append(offerings[provider], prepaidOffering{Model: model, Operations: operations})
		}
		slices.SortFunc(offerings[provider], func(left, right prepaidOffering) int { return strings.Compare(left.Model, right.Model) })
	}
	return offerings
}

func prepaidOffers(offerings []prepaidOffering, model, operation string) bool {
	return slices.ContainsFunc(offerings, func(offering prepaidOffering) bool {
		return offering.Model == model && slices.Contains(offering.Operations, operation)
	})
}

// prepaidTextModel returns the catalog default text model when it is an
// enabled offering. Otherwise the tenant chooses the model.
func prepaidTextModel(definition providerDefinition, offerings []prepaidOffering) string {
	model := definition.defaultTextModel.string()
	if model != "" && prepaidOffers(offerings, model, ModelOperationText) {
		return model
	}
	return ""
}

type managedPrepaidAccessRevisionRecord struct {
	BillingAccountID string                      `gorm:"primaryKey"`
	Revision         uint64                      `gorm:"primaryKey;check:revision > 1"`
	BillingAccount   managedBillingAccountRecord `gorm:"foreignKey:BillingAccountID;references:ID;constraint:OnDelete:RESTRICT"`
	State            string                      `gorm:"not null;check:state IN ('active','suspended')"`
	ActorUserID      string                      `gorm:"not null"`
	Reason           string                      `gorm:"not null"`
	CreatedAt        time.Time                   `gorm:"not null"`
}

type managementPrepaidAccessChange struct {
	State    string `json:"state"`
	Revision uint64 `json:"revision"`
	Reason   string `json:"reason"`
}

type managementPrepaidAccessResponse struct {
	BillingAccountID string `json:"billing_account_id"`
	State            string `json:"state"`
	Revision         uint64 `json:"revision"`
}

// initializePrepaidAccessSchema creates the prepaid access audit table when
// it is missing and validates it otherwise.
func initializePrepaidAccessSchema(database *gorm.DB) error {
	model := &managedPrepaidAccessRevisionRecord{}
	if !database.Migrator().HasTable(model) {
		if err := database.AutoMigrate(model); err != nil {
			return fmt.Errorf("%w: operation=create_prepaid_access_schema: %w", errManagedTenantSchemaMigration, err)
		}
		return nil
	}
	if err := validateHostedTable(database, model); err != nil {
		return fmt.Errorf("%w: operation=validate_prepaid_access_schema: %w", errManagedTenantSchemaMigration, err)
	}
	return nil
}

func readPrepaidAccess(transaction *gorm.DB, accountID string) (managementPrepaidAccessResponse, error) {
	access := managementPrepaidAccessResponse{BillingAccountID: accountID, State: fundsAccountActive, Revision: 1}
	var financial managedFundsAccountRecord
	err := transaction.Where("billing_account_id = ?", accountID).First(&financial).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return access, fmt.Errorf("read financial account %s: %w", accountID, err)
	}
	if err == nil {
		access.State = financial.State
	}
	var transitions int64
	if err := transaction.Model(&managedPrepaidAccessRevisionRecord{}).Where("billing_account_id = ?", accountID).Count(&transitions).Error; err != nil {
		return access, fmt.Errorf("read prepaid access revisions for %s: %w", accountID, err)
	}
	access.Revision += uint64(transitions)
	return access, nil
}

func (database *gormManagedTenantDatabase) prepaidAccess(ctx context.Context, principal managementPrincipal, accountID string) (managementPrepaidAccessResponse, error) {
	var access managementPrepaidAccessResponse
	err := database.database.WithContext(ctx).Transaction(func(transaction *gorm.DB) error {
		if err := requireVisibleBillingAccount(transaction, principal, accountID); err != nil {
			return err
		}
		var err error
		access, err = readPrepaidAccess(transaction, accountID)
		return err
	})
	return access, err
}

func (database *gormManagedTenantDatabase) changePrepaidAccess(ctx context.Context, accountID string, change managementPrepaidAccessChange, actor string, now time.Time) (managementPrepaidAccessResponse, error) {
	var access managementPrepaidAccessResponse
	err := database.database.WithContext(ctx).Transaction(func(transaction *gorm.DB) error {
		lock := lockManagedBillingAccount(transaction, accountID)
		if lock.Error != nil {
			return fmt.Errorf("lock billing account %s: %w", accountID, lock.Error)
		}
		if lock.RowsAffected != 1 {
			return errHostedAccessNotFound
		}
		current, err := readPrepaidAccess(transaction, accountID)
		if err != nil {
			return err
		}
		if current.Revision != change.Revision || current.State == change.State || (current.State != fundsAccountActive && current.State != prepaidAccessSuspended) {
			return errHostedAccessConflict
		}
		financial := managedFundsAccountRecord{BillingAccountID: accountID, State: fundsAccountActive, RemainderNumerator: "0", RemainderDenominator: "1", CreatedAt: now}
		if err := transaction.Omit(clause.Associations).Clauses(clause.OnConflict{DoNothing: true}).Create(&financial).Error; err != nil {
			return fmt.Errorf("create financial account %s: %w", accountID, err)
		}
		if err := transaction.Model(&managedFundsAccountRecord{}).Where("billing_account_id = ?", accountID).Update("state", change.State).Error; err != nil {
			return fmt.Errorf("change prepaid access for %s: %w", accountID, err)
		}
		audit := managedPrepaidAccessRevisionRecord{BillingAccountID: accountID, Revision: current.Revision + 1, State: change.State, ActorUserID: actor, Reason: change.Reason, CreatedAt: now}
		if err := transaction.Omit(clause.Associations).Create(&audit).Error; err != nil {
			return fmt.Errorf("record prepaid access change for %s: %w", accountID, err)
		}
		access = managementPrepaidAccessResponse{BillingAccountID: accountID, State: change.State, Revision: audit.Revision}
		return nil
	})
	return access, err
}

func requireVisibleBillingAccount(transaction *gorm.DB, principal managementPrincipal, accountID string) error {
	query := transaction.Model(&managedBillingAccountRecord{}).Where("id = ?", accountID)
	if !principal.isAdmin {
		query = query.Where("owner_user_id = ?", principal.userID)
	}
	var count int64
	if err := query.Count(&count).Error; err != nil {
		return fmt.Errorf("read billing account %s: %w", accountID, err)
	}
	if count != 1 {
		return errHostedAccessNotFound
	}
	return nil
}

// requirePrepaidAccountActive denies new work for a billing account whose
// prepaid access is not active. A missing financial account is active.
func requirePrepaidAccountActive(transaction *gorm.DB, accountID string) error {
	var count int64
	if err := transaction.Model(&managedFundsAccountRecord{}).Where("billing_account_id = ? AND state != ?", accountID, fundsAccountActive).Count(&count).Error; err != nil {
		return fmt.Errorf("%w: read prepaid access for %s: %w", errFinancialAdmissionUnavailable, accountID, err)
	}
	if count != 0 {
		return errFinancialAccountSuspended
	}
	return nil
}

func (service *managementService) prepaidAccessHandler() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		principal := managementPrincipalFromContext(ctx)
		accountID := ctx.Param("billing_account_id")
		if ctx.Request.Method == http.MethodGet {
			access, err := service.store.database.prepaidAccess(ctx.Request.Context(), principal, accountID)
			if err != nil {
				writeHostedAccessError(ctx, err)
				return
			}
			ctx.JSON(http.StatusOK, access)
			return
		}
		if !requireHostedOperator(ctx) {
			return
		}
		var change managementPrepaidAccessChange
		if err := decodeManagementJSON(ctx, &change); err != nil || change.Revision == 0 || change.Revision >= math.MaxInt64 ||
			!validHostedGrantReason(change.Reason) || (change.State != fundsAccountActive && change.State != prepaidAccessSuspended) {
			writeHostedAccessError(ctx, errHostedAccessInvalid)
			return
		}
		access, err := service.store.database.changePrepaidAccess(ctx.Request.Context(), accountID, change, principal.userID, service.store.now().UTC())
		if err != nil {
			writeHostedAccessError(ctx, err)
			return
		}
		ctx.JSON(http.StatusOK, access)
	}
}

// selectPrepaidAccess issues an active grant for the tenant and provider and
// assigns it in one transaction under the tenant lock. A repeated selection
// keeps the current grant.
func (database *gormManagedTenantDatabase) selectPrepaidAccess(ctx context.Context, selection prepaidAccessSelection) error {
	return database.database.WithContext(ctx).Transaction(func(transaction *gorm.DB) error {
		if _, err := lockProviderAssignmentTenant(transaction, selection.owner, selection.tenantID); err != nil {
			return err
		}
		var existing managedHostedTenantAssignmentRecord
		err := transaction.Where("tenant_id = ? AND provider_id = ?", selection.tenantID, selection.provider).First(&existing).Error
		if err == nil {
			return nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return fmt.Errorf("read prepaid assignment for tenant %s: %w", selection.tenantID, err)
		}
		if len(selection.offerings) == 0 {
			return errManagedConnectionConflict
		}
		var accountAssignments int64
		if err := transaction.Model(&managedTenantConnectionRecord{}).Where("tenant_id = ? AND provider_id = ?", selection.tenantID, selection.provider).Count(&accountAssignments).Error; err != nil {
			return fmt.Errorf("read account assignment for tenant %s: %w", selection.tenantID, err)
		}
		if accountAssignments != 0 {
			return errManagedConnectionConflict
		}
		var account managedBillingAccountRecord
		if err := transaction.Where("owner_user_id = ?", selection.owner).First(&account).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errManagedConnectionConflict
			}
			return fmt.Errorf("read billing account for tenant %s: %w", selection.tenantID, err)
		}
		connection, err := prepaidPlatformConnection(transaction, selection.provider)
		if err != nil {
			return err
		}
		id, err := newHostedResourceID(hostedGrantIDPrefix, selection.entropy)
		if err != nil {
			return err
		}
		grant := managedHostedGrantRecord{ID: id, BillingAccountID: account.ID, TenantID: selection.tenantID, PlatformConnectionID: connection.ID,
			Provider: selection.provider, State: hostedGrantActive, Revision: 1, CreatedAt: selection.now, UpdatedAt: selection.now}
		if err := transaction.Omit(clause.Associations).Create(&grant).Error; err != nil {
			return fmt.Errorf("issue prepaid grant for tenant %s: %w", selection.tenantID, err)
		}
		audit := managedHostedGrantRevisionRecord{GrantID: id, Revision: 1, State: hostedGrantActive, ActorUserID: selection.owner, Reason: prepaidAccessSelectReason, CreatedAt: selection.now}
		if err := transaction.Omit(clause.Associations).Create(&audit).Error; err != nil {
			return fmt.Errorf("record prepaid grant for tenant %s: %w", selection.tenantID, err)
		}
		assignment := managedHostedTenantAssignmentRecord{TenantID: selection.tenantID, ProviderID: selection.provider, GrantID: id, CreatedAt: selection.now}
		if err := transaction.Omit(clause.Associations).Create(&assignment).Error; err != nil {
			return fmt.Errorf("assign prepaid grant for tenant %s: %w", selection.tenantID, err)
		}
		if err := savePrepaidProfile(transaction, selection); err != nil {
			return err
		}
		return applyAssignmentRoutingDefaults(transaction, selection.owner, selection.tenantID, selection.provider, selection.planDefaults, selection.now)
	})
}

type prepaidAccessSelection struct {
	owner, tenantID, provider string
	offerings                 []prepaidOffering
	textModel                 string
	planDefaults              managedAssignmentDefaultsPlanner
	now                       time.Time
	entropy                   io.Reader
}

// savePrepaidProfile keeps a profile text model that is an enabled offering.
// Otherwise the profile receives the enabled catalog default or no model.
func savePrepaidProfile(transaction *gorm.DB, selection prepaidAccessSelection) error {
	var profile managedProviderProfileRecord
	err := transaction.Where("tenant_id = ? AND provider_id = ?", selection.tenantID, selection.provider).First(&profile).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		profile = managedProviderProfileRecord{TenantID: selection.tenantID, ProviderID: selection.provider, TextModel: selection.textModel, CreatedAt: selection.now, UpdatedAt: selection.now}
		if err := transaction.Create(&profile).Error; err != nil {
			return fmt.Errorf("create prepaid provider profile for tenant %s: %w", selection.tenantID, err)
		}
		return nil
	}
	if err != nil {
		return fmt.Errorf("read prepaid provider profile for tenant %s: %w", selection.tenantID, err)
	}
	if profile.TextModel == "" || prepaidOffers(selection.offerings, profile.TextModel, ModelOperationText) {
		return nil
	}
	if err := transaction.Model(&managedProviderProfileRecord{}).Where("tenant_id = ? AND provider_id = ?", selection.tenantID, selection.provider).
		Updates(map[string]any{"text_model": selection.textModel, "updated_at": selection.now}).Error; err != nil {
		return fmt.Errorf("save prepaid provider profile for tenant %s: %w", selection.tenantID, err)
	}
	return nil
}

// prepaidPlatformConnection returns the provider's single platform connection.
func prepaidPlatformConnection(transaction *gorm.DB, provider string) (managedPlatformConnectionRecord, error) {
	var connection managedPlatformConnectionRecord
	if err := transaction.Where("provider = ?", provider).First(&connection).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return connection, errManagedConnectionConflict
		}
		return connection, fmt.Errorf("read platform connection for %s: %w", provider, err)
	}
	return connection, nil
}

// prepaidProviders lists the providers that have a platform connection.
// Creation and rotation qualify each platform credential before they store it.
func (database *gormManagedTenantDatabase) prepaidProviders(ctx context.Context) (map[providerID]bool, error) {
	var providers []string
	if err := database.database.WithContext(ctx).Model(&managedPlatformConnectionRecord{}).Pluck("provider", &providers).Error; err != nil {
		return nil, fmt.Errorf("read prepaid providers: %w", err)
	}
	available := make(map[providerID]bool, len(providers))
	for _, provider := range providers {
		available[providerID(provider)] = true
	}
	return available, nil
}

// revokeAssignedGrant revokes the grant of a detached prepaid assignment.
// Detach is the only revocation, so an assigned grant is always active.
func revokeAssignedGrant(transaction *gorm.DB, assignment managedHostedTenantAssignmentRecord, actor string, now time.Time) error {
	var grant managedHostedGrantRecord
	if err := transaction.Where("id = ?", assignment.GrantID).First(&grant).Error; err != nil {
		return fmt.Errorf("read prepaid grant %s: %w", assignment.GrantID, err)
	}
	if err := transaction.Model(&managedHostedGrantRecord{}).Where("id = ?", grant.ID).
		Updates(map[string]any{"state": hostedGrantRevoked, "revision": grant.Revision + 1, "updated_at": now}).Error; err != nil {
		return fmt.Errorf("revoke prepaid grant %s: %w", grant.ID, err)
	}
	audit := managedHostedGrantRevisionRecord{GrantID: grant.ID, Revision: grant.Revision + 1, State: hostedGrantRevoked, ActorUserID: actor, Reason: prepaidAccessDetachReason, CreatedAt: now}
	if err := transaction.Omit(clause.Associations).Create(&audit).Error; err != nil {
		return fmt.Errorf("record prepaid grant %s revocation: %w", grant.ID, err)
	}
	return nil
}
