package proxy

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

const (
	managementHostedGrantsPath         = "/hosted-access-grants"
	managementHostedGrantPath          = managementHostedGrantsPath + "/:grant_id"
	managementHostedGrantRevisionsPath = managementHostedGrantPath + "/revisions"
	hostedGrantIDPrefix                = "grant-"
	hostedGrantReasonMaximum           = 500
)

var errManagedTenantHostedHistory = errors.New("managed_tenant_hosted_history")

type hostedGrantState string

const (
	hostedGrantActive  hostedGrantState = "active"
	hostedGrantRevoked hostedGrantState = "revoked"
)

// managedHostedGrantRecord is a system-issued authority for one tenant and
// provider to spend its owner's prepaid balance through the provider's
// platform connection. hosted.offerings scopes the models and operations.
type managedHostedGrantRecord struct {
	ID                   string                          `gorm:"primaryKey"`
	BillingAccountID     string                          `gorm:"not null;index"`
	BillingAccount       managedBillingAccountRecord     `gorm:"foreignKey:BillingAccountID;references:ID;constraint:OnDelete:RESTRICT"`
	TenantID             string                          `gorm:"not null;index"`
	Tenant               managedTenantRecord             `gorm:"foreignKey:TenantID;references:TenantID;constraint:OnDelete:RESTRICT"`
	PlatformConnectionID string                          `gorm:"not null"`
	PlatformConnection   managedPlatformConnectionRecord `gorm:"foreignKey:PlatformConnectionID;references:ID;constraint:OnDelete:RESTRICT"`
	Provider             string                          `gorm:"not null"`
	State                hostedGrantState                `gorm:"not null;check:state IN ('active','revoked')"`
	Revision             uint64                          `gorm:"not null;check:revision > 0"`
	CreatedAt            time.Time
	UpdatedAt            time.Time
}

type managedHostedGrantRevisionRecord struct {
	GrantID     string                   `gorm:"primaryKey"`
	Revision    uint64                   `gorm:"primaryKey;check:revision > 0"`
	Grant       managedHostedGrantRecord `gorm:"foreignKey:GrantID;references:ID;constraint:OnDelete:RESTRICT"`
	State       hostedGrantState         `gorm:"not null;check:state IN ('active','revoked')"`
	ActorUserID string                   `gorm:"not null"`
	Reason      string                   `gorm:"not null"`
	CreatedAt   time.Time
}

type managementHostedGrantResponse struct {
	ID               string           `json:"id"`
	BillingAccountID string           `json:"billing_account_id"`
	TenantID         string           `json:"tenant_id"`
	Provider         string           `json:"provider"`
	State            hostedGrantState `json:"state"`
	Revision         uint64           `json:"revision"`
	CreatedAt        string           `json:"created_at"`
	UpdatedAt        string           `json:"updated_at"`
}

type managementHostedGrantsResponse struct {
	Grants     []managementHostedGrantResponse `json:"hosted_access_grants"`
	NextCursor string                          `json:"next_cursor"`
}

type managementHostedGrantRevisionResponse struct {
	Revision    uint64           `json:"revision"`
	State       hostedGrantState `json:"state"`
	ActorUserID string           `json:"actor_user_id"`
	Reason      string           `json:"reason"`
	CreatedAt   string           `json:"created_at"`
}

type managementHostedGrantRevisionsResponse struct {
	Revisions  []managementHostedGrantRevisionResponse `json:"revisions"`
	NextCursor string                                  `json:"next_cursor"`
}

func validHostedGrantReason(reason string) bool {
	return reason != "" && reason == strings.TrimSpace(reason) && utf8.RuneCountInString(reason) <= hostedGrantReasonMaximum
}

func hostedGrantResponse(record managedHostedGrantRecord) managementHostedGrantResponse {
	return managementHostedGrantResponse{
		ID: record.ID, BillingAccountID: record.BillingAccountID, TenantID: record.TenantID, Provider: record.Provider,
		State: record.State, Revision: record.Revision,
		CreatedAt: record.CreatedAt.UTC().Format(time.RFC3339Nano), UpdatedAt: record.UpdatedAt.UTC().Format(time.RFC3339Nano),
	}
}

func hostedGrantOwnerQuery(database *gorm.DB, principal managementPrincipal) *gorm.DB {
	query := database.Model(&managedHostedGrantRecord{})
	if !principal.isAdmin {
		query = query.Where("billing_account_id IN (?)", database.Model(&managedBillingAccountRecord{}).Select("id").Where("owner_user_id = ?", principal.userID))
	}
	return query
}

func (database *gormManagedTenantDatabase) hostedGrant(ctx context.Context, principal managementPrincipal, id string) (managedHostedGrantRecord, error) {
	var record managedHostedGrantRecord
	err := hostedGrantOwnerQuery(database.database.WithContext(ctx), principal).Where("id = ?", id).First(&record).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return record, errHostedAccessNotFound
	}
	if err != nil {
		return record, fmt.Errorf("read hosted access grant %s: %w", id, err)
	}
	return record, nil
}

func (database *gormManagedTenantDatabase) hostedGrants(ctx context.Context, principal managementPrincipal, page managedConnectionPage) ([]managedHostedGrantRecord, error) {
	records := []managedHostedGrantRecord{}
	err := hostedGrantOwnerQuery(database.database.WithContext(ctx), principal).Where("id > ?", page.after).Order("id").Limit(page.limit + 1).Find(&records).Error
	if err != nil {
		return nil, fmt.Errorf("list hosted access grants for actor %s: %w", principal.userID, err)
	}
	return records, nil
}

func (database *gormManagedTenantDatabase) hostedGrantRevisions(ctx context.Context, id string, page managedConnectionPage) ([]managedHostedGrantRevisionRecord, error) {
	records := []managedHostedGrantRevisionRecord{}
	err := database.database.WithContext(ctx).Where("grant_id = ? AND revision > ?", id, page.after).Order("revision").Limit(page.limit + 1).Find(&records).Error
	if err != nil {
		return nil, fmt.Errorf("list hosted access grant %s revisions: %w", id, err)
	}
	return records, nil
}

func (service *managementService) getHostedGrantHandler() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		principal := managementPrincipalFromContext(ctx)
		record, err := service.store.database.hostedGrant(ctx.Request.Context(), principal, ctx.Param("grant_id"))
		if err != nil {
			writeHostedAccessError(ctx, err)
			return
		}
		ctx.JSON(http.StatusOK, hostedGrantResponse(record))
	}
}

func (service *managementService) listHostedGrantsHandler() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		page, err := newHostedResourcePage(ctx.Request.URL.RawQuery, hostedGrantIDPrefix)
		if err != nil {
			writeHostedAccessError(ctx, err)
			return
		}
		principal := managementPrincipalFromContext(ctx)
		records, err := service.store.database.hostedGrants(ctx.Request.Context(), principal, page)
		if err != nil {
			writeHostedAccessError(ctx, err)
			return
		}
		response := managementHostedGrantsResponse{Grants: []managementHostedGrantResponse{}}
		if len(records) > page.limit {
			records = records[:page.limit]
			response.NextCursor = records[len(records)-1].ID
		}
		for _, record := range records {
			response.Grants = append(response.Grants, hostedGrantResponse(record))
		}
		ctx.JSON(http.StatusOK, response)
	}
}

func newHostedRevisionPage(rawQuery string) (managedConnectionPage, error) {
	query, err := url.ParseQuery(rawQuery)
	if err != nil {
		return managedConnectionPage{}, errHostedAccessInvalid
	}
	page := managedConnectionPage{limit: managementConnectionPageDefault, after: "0"}
	for name, values := range query {
		if len(values) != 1 {
			return managedConnectionPage{}, errHostedAccessInvalid
		}
		switch name {
		case "limit":
			page.limit, err = strconv.Atoi(values[0])
			if err != nil || page.limit < 1 || page.limit > managementConnectionPageMaximum {
				return managedConnectionPage{}, errHostedAccessInvalid
			}
		case "cursor":
			revision, err := strconv.ParseUint(values[0], 10, 63)
			if err != nil || revision == 0 || strconv.FormatUint(revision, 10) != values[0] {
				return managedConnectionPage{}, errHostedAccessInvalid
			}
			page.after = values[0]
		default:
			return managedConnectionPage{}, errHostedAccessInvalid
		}
	}
	return page, nil
}

func (service *managementService) listHostedGrantRevisionsHandler() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		if !requireHostedOperator(ctx) {
			return
		}
		page, err := newHostedRevisionPage(ctx.Request.URL.RawQuery)
		if err != nil {
			writeHostedAccessError(ctx, err)
			return
		}
		id := ctx.Param("grant_id")
		if _, err := service.store.database.hostedGrant(ctx.Request.Context(), managementPrincipalFromContext(ctx), id); err != nil {
			writeHostedAccessError(ctx, err)
			return
		}
		records, err := service.store.database.hostedGrantRevisions(ctx.Request.Context(), id, page)
		if err != nil {
			writeHostedAccessError(ctx, err)
			return
		}
		response := managementHostedGrantRevisionsResponse{Revisions: []managementHostedGrantRevisionResponse{}}
		if len(records) > page.limit {
			records = records[:page.limit]
			response.NextCursor = strconv.FormatUint(records[len(records)-1].Revision, 10)
		}
		for _, record := range records {
			response.Revisions = append(response.Revisions, managementHostedGrantRevisionResponse{Revision: record.Revision, State: record.State,
				ActorUserID: record.ActorUserID, Reason: record.Reason, CreatedAt: record.CreatedAt.UTC().Format(time.RFC3339Nano)})
		}
		ctx.JSON(http.StatusOK, response)
	}
}
