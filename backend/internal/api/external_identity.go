package api

import (
	"context"
	"errors"
	"net/http"
	"time"

	"example.com/haohao/backend/internal/service"

	"github.com/danielgtaylor/huma/v2"
)

type TenantIdentityMappingBody struct {
	PublicID          string     `json:"publicId" format:"uuid"`
	Provider          string     `json:"provider" enum:"zitadel"`
	TenantID          int64      `json:"tenantId"`
	TenantSlug        string     `json:"tenantSlug"`
	TenantDisplayName string     `json:"tenantDisplayName"`
	ExternalOrgID     string     `json:"externalOrgId"`
	ExternalOrgDomain string     `json:"externalOrgDomain,omitempty"`
	Status            string     `json:"status" enum:"active,revoked"`
	LastSyncedAt      *time.Time `json:"lastSyncedAt,omitempty" format:"date-time"`
	SyncError         string     `json:"syncError,omitempty"`
	CreatedByUserID   *int64     `json:"createdByUserId,omitempty"`
	RevokedByUserID   *int64     `json:"revokedByUserId,omitempty"`
	RevokedAt         *time.Time `json:"revokedAt,omitempty" format:"date-time"`
	CreatedAt         time.Time  `json:"createdAt" format:"date-time"`
	UpdatedAt         time.Time  `json:"updatedAt" format:"date-time"`
}

type TenantIdentityMappingListOutput struct {
	Body struct {
		Items []TenantIdentityMappingBody `json:"items"`
	}
}

type TenantIdentityMappingOutput struct {
	Body TenantIdentityMappingBody
}

type CreateZitadelTenantMappingBody struct {
	TenantSlug        string `json:"tenantSlug"`
	ExternalOrgID     string `json:"externalOrgId"`
	ExternalOrgDomain string `json:"externalOrgDomain,omitempty"`
}

type ImportZitadelGroupBody struct {
	ExternalGroupID string `json:"externalGroupId"`
	Name            string `json:"name,omitempty"`
	DisplayName     string `json:"displayName,omitempty"`
	Description     string `json:"description,omitempty"`
}

type ListZitadelTenantMappingsInput struct {
	SessionCookie  http.Cookie `cookie:"SESSION_ID"`
	IncludeRevoked bool        `query:"includeRevoked" default:"false"`
	Limit          int32       `query:"limit" minimum:"1" maximum:"200" default:"100"`
}

type CreateZitadelTenantMappingInput struct {
	SessionCookie http.Cookie `cookie:"SESSION_ID"`
	CSRFToken     string      `header:"X-CSRF-Token" required:"true"`
	Body          CreateZitadelTenantMappingBody
}

type DeleteZitadelTenantMappingInput struct {
	SessionCookie   http.Cookie `cookie:"SESSION_ID"`
	CSRFToken       string      `header:"X-CSRF-Token" required:"true"`
	MappingPublicID string      `path:"mappingPublicId" format:"uuid"`
}

type ImportZitadelGroupInput struct {
	SessionCookie http.Cookie `cookie:"SESSION_ID"`
	CSRFToken     string      `header:"X-CSRF-Token" required:"true"`
	Body          ImportZitadelGroupBody
}

func registerExternalIdentityRoutes(api huma.API, deps Dependencies) {
	huma.Register(api, huma.Operation{OperationID: "listZitadelTenantIdentityMappings", Method: http.MethodGet, Path: "/api/v1/admin/external-identity/zitadel/tenant-mappings", Tags: []string{DocTagTenantAdministration}, Security: []map[string][]string{{"cookieAuth": {}}}}, func(ctx context.Context, input *ListZitadelTenantMappingsInput) (*TenantIdentityMappingListOutput, error) {
		if _, err := requireExternalIdentityAdmin(ctx, deps, input.SessionCookie.Value, ""); err != nil {
			return nil, err
		}
		items, err := deps.ExternalIdentityService.ListZitadelTenantMappings(ctx, input.IncludeRevoked, input.Limit)
		if err != nil {
			return nil, toExternalIdentityHTTPError(ctx, deps, err)
		}
		out := &TenantIdentityMappingListOutput{}
		out.Body.Items = tenantIdentityMappingBodies(items)
		return out, nil
	})

	huma.Register(api, huma.Operation{OperationID: "createZitadelTenantIdentityMapping", Method: http.MethodPost, Path: "/api/v1/admin/external-identity/zitadel/tenant-mappings", Tags: []string{DocTagTenantAdministration}, Security: []map[string][]string{{"cookieAuth": {}}}}, func(ctx context.Context, input *CreateZitadelTenantMappingInput) (*TenantIdentityMappingOutput, error) {
		current, err := requireExternalIdentityAdmin(ctx, deps, input.SessionCookie.Value, input.CSRFToken)
		if err != nil {
			return nil, err
		}
		mapping, err := deps.ExternalIdentityService.CreateZitadelTenantMapping(ctx, current.User.ID, service.TenantIdentityMappingInput{
			TenantSlug:        input.Body.TenantSlug,
			ExternalOrgID:     input.Body.ExternalOrgID,
			ExternalOrgDomain: input.Body.ExternalOrgDomain,
		}, sessionAuditContext(ctx, current, nil))
		if err != nil {
			return nil, toExternalIdentityHTTPError(ctx, deps, err)
		}
		return &TenantIdentityMappingOutput{Body: tenantIdentityMappingBody(mapping)}, nil
	})

	huma.Register(api, huma.Operation{OperationID: "revokeZitadelTenantIdentityMapping", Method: http.MethodDelete, Path: "/api/v1/admin/external-identity/zitadel/tenant-mappings/{mappingPublicId}", Tags: []string{DocTagTenantAdministration}, DefaultStatus: http.StatusNoContent, Security: []map[string][]string{{"cookieAuth": {}}}}, func(ctx context.Context, input *DeleteZitadelTenantMappingInput) (*IAMGroupNoContentOutput, error) {
		current, err := requireExternalIdentityAdmin(ctx, deps, input.SessionCookie.Value, input.CSRFToken)
		if err != nil {
			return nil, err
		}
		if err := deps.ExternalIdentityService.RevokeZitadelTenantMapping(ctx, current.User.ID, input.MappingPublicID, sessionAuditContext(ctx, current, nil)); err != nil {
			return nil, toExternalIdentityHTTPError(ctx, deps, err)
		}
		return &IAMGroupNoContentOutput{}, nil
	})

	huma.Register(api, huma.Operation{OperationID: "importZitadelIAMGroup", Method: http.MethodPost, Path: "/api/v1/admin/external-identity/zitadel/groups/import", Tags: []string{DocTagTenantAdministration}, Security: []map[string][]string{{"cookieAuth": {}}}}, func(ctx context.Context, input *ImportZitadelGroupInput) (*IAMGroupOutput, error) {
		current, err := requireExternalIdentityAdmin(ctx, deps, input.SessionCookie.Value, input.CSRFToken)
		if err != nil {
			return nil, err
		}
		group, err := deps.ExternalIdentityService.ImportZitadelGroup(ctx, current.User.ID, service.ZitadelGroupImportInput{
			ExternalGroupID: input.Body.ExternalGroupID,
			Name:            input.Body.Name,
			DisplayName:     input.Body.DisplayName,
			Description:     input.Body.Description,
		}, sessionAuditContext(ctx, current, nil))
		if err != nil {
			return nil, toExternalIdentityHTTPError(ctx, deps, err)
		}
		return &IAMGroupOutput{Body: toIAMGroupBody(group, nil, nil)}, nil
	})
}

func requireExternalIdentityAdmin(ctx context.Context, deps Dependencies, sessionID, csrfToken string) (service.CurrentSession, error) {
	if deps.ExternalIdentityService == nil {
		return service.CurrentSession{}, huma.Error503ServiceUnavailable("external identity service is not configured")
	}
	return requirePlatformIAMGroupAdmin(ctx, deps, sessionID, csrfToken)
}

func toExternalIdentityHTTPError(ctx context.Context, deps Dependencies, err error) error {
	switch {
	case errors.Is(err, service.ErrExternalIdentityInvalidInput):
		return huma.Error400BadRequest(err.Error())
	case errors.Is(err, service.ErrExternalIdentityDuplicate):
		return huma.Error409Conflict(err.Error())
	case errors.Is(err, service.ErrExternalIdentityNotFound):
		return huma.Error404NotFound(err.Error())
	default:
		return toHTTPErrorWithLog(ctx, deps, "external identity operation failed", err)
	}
}

func tenantIdentityMappingBodies(items []service.TenantIdentityMapping) []TenantIdentityMappingBody {
	out := make([]TenantIdentityMappingBody, 0, len(items))
	for _, item := range items {
		out = append(out, tenantIdentityMappingBody(item))
	}
	return out
}

func tenantIdentityMappingBody(item service.TenantIdentityMapping) TenantIdentityMappingBody {
	return TenantIdentityMappingBody{
		PublicID:          item.PublicID,
		Provider:          item.Provider,
		TenantID:          item.TenantID,
		TenantSlug:        item.TenantSlug,
		TenantDisplayName: item.TenantDisplayName,
		ExternalOrgID:     item.ExternalOrgID,
		ExternalOrgDomain: item.ExternalOrgDomain,
		Status:            item.Status,
		LastSyncedAt:      item.LastSyncedAt,
		SyncError:         item.SyncError,
		CreatedByUserID:   item.CreatedByUserID,
		RevokedByUserID:   item.RevokedByUserID,
		RevokedAt:         item.RevokedAt,
		CreatedAt:         item.CreatedAt.Time,
		UpdatedAt:         item.UpdatedAt.Time,
	}
}
