package proxy

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type managedAssignmentKind string

const (
	assignmentAccountConnection managedAssignmentKind = "account_connection"
	assignmentPrepaidAccess     managedAssignmentKind = "prepaid_access"
)

type managedProviderAssignment struct {
	Provider   string                `json:"provider"`
	Kind       managedAssignmentKind `json:"kind"`
	ResourceID string                `json:"resource_id"`
}

type managementAssignmentRequest struct {
	Kind       managedAssignmentKind `json:"kind"`
	ResourceID string                `json:"resource_id"`
}

// An account connection names the tenant owner's connection. Prepaid access
// names no resource: the server issues the grant.
func (request managementAssignmentRequest) validate() error {
	switch {
	case request.Kind == assignmentAccountConnection && request.ResourceID != "":
		return nil
	case request.Kind == assignmentPrepaidAccess && request.ResourceID == "":
		return nil
	default:
		return errManagedConnectionInvalid
	}
}

type managedHostedTenantAssignmentRecord struct {
	TenantID   string                   `gorm:"primaryKey"`
	ProviderID string                   `gorm:"primaryKey"`
	GrantID    string                   `gorm:"not null;index"`
	Grant      managedHostedGrantRecord `gorm:"foreignKey:GrantID;references:ID;constraint:OnDelete:RESTRICT"`
	Tenant     managedTenantRecord      `gorm:"foreignKey:TenantID;references:TenantID;constraint:OnDelete:RESTRICT"`
	CreatedAt  time.Time
}

func readHostedTenantAssignments(database *gorm.DB, record *managedTenantRecord) error {
	if err := database.Preload("Grant").Where("tenant_id = ?", record.TenantID).Find(&record.HostedAssignments).Error; err != nil {
		return fmt.Errorf("read hosted assignments for tenant %s: %w", record.TenantID, err)
	}
	return nil
}

func providerAssignments(record managedTenantRecord) []managedProviderAssignment {
	assignments := make([]managedProviderAssignment, 0, len(record.ConnectionAssignments)+len(record.HostedAssignments))
	for _, assignment := range record.ConnectionAssignments {
		assignments = append(assignments, managedProviderAssignment{Provider: assignment.ProviderID, Kind: assignmentAccountConnection, ResourceID: assignment.ConnectionID})
	}
	for _, assignment := range record.HostedAssignments {
		assignments = append(assignments, managedProviderAssignment{Provider: assignment.ProviderID, Kind: assignmentPrepaidAccess, ResourceID: assignment.GrantID})
	}
	slices.SortFunc(assignments, func(left, right managedProviderAssignment) int { return strings.Compare(left.Provider, right.Provider) })
	return assignments
}

// managedAssignmentDefaultsPlanner returns the tenant defaults after the
// assignment of provider. The record includes the new assignment and profile.
type managedAssignmentDefaultsPlanner func(record managedTenantRecord, provider providerID) (managedRoutingDefaults, error)

// applyAssignmentRoutingDefaults persists the planned tenant defaults inside
// the assignment transaction, which already holds the tenant row lock. A
// repeated assignment of the same resource returns before this step and leaves
// the defaults unchanged.
func applyAssignmentRoutingDefaults(transaction *gorm.DB, owner, tenantID, provider string, planDefaults managedAssignmentDefaultsPlanner, now time.Time) error {
	var record managedTenantRecord
	if err := transaction.Preload("ConnectionAssignments.Connection.Fields").Preload("ProviderProfiles").
		Where(&managedTenantRecord{OwnerUserID: owner, TenantID: tenantID}).First(&record).Error; err != nil {
		return managedTenantQueryError(owner, tenantID, err)
	}
	if err := readHostedTenantAssignments(transaction, &record); err != nil {
		return err
	}
	defaults, err := planDefaults(record, providerID(provider))
	if err != nil {
		return fmt.Errorf("plan assignment defaults for tenant %s provider %s: %w", tenantID, provider, err)
	}
	if defaults.value() == record.defaults() {
		return nil
	}
	if err := transaction.Model(&managedTenantRecord{}).Where(&managedTenantRecord{TenantID: tenantID}).
		Updates(managedRoutingDefaultsDatabaseUpdates(defaults, now)).Error; err != nil {
		return fmt.Errorf("save assignment defaults for tenant %s: %w", tenantID, err)
	}
	return nil
}

// assignmentRoutingDefaults plans tenant defaults from the record's assigned
// provider settings and validates them as tenant authentication does.
func (store *managedTenantStore) assignmentRoutingDefaults(providers *providerRegistry) managedAssignmentDefaultsPlanner {
	return func(record managedTenantRecord, provider providerID) (managedRoutingDefaults, error) {
		settings, err := store.assignedProviderSettings(record)
		if err != nil {
			return managedRoutingDefaults{}, err
		}
		defaults, err := assignmentManagedRoutingDefaults(providers, provider, settings[provider], record.defaults())
		if err != nil {
			return managedRoutingDefaults{}, err
		}
		return validatePersistedManagedRoutingDefaults(providers, settings, defaults.value())
	}
}

func (service *managementService) listProviderAssignmentsHandler() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		tenantID, valid := managementTenantIdentifierFromContext(ctx)
		if !valid {
			return
		}
		record, err := service.store.database.tenantByOwnerAndID(managementPrincipalFromContext(ctx).userID, tenantID.string())
		if err != nil {
			writeConnectionError(ctx, managedTenantQueryError(managementPrincipalFromContext(ctx).userID, tenantID.string(), err))
			return
		}
		ctx.JSON(http.StatusOK, gin.H{"assignments": providerAssignments(record)})
	}
}
