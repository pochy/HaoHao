package api

import (
	"context"
	"errors"
	"net/http"
	"time"

	"example.com/haohao/backend/internal/service"

	"github.com/danielgtaylor/huma/v2"
)

type DirectGrantReportSummaryBody struct {
	Total                   int32 `json:"total"`
	TenantRoleCount         int32 `json:"tenantRoleCount"`
	TenantRoleOverrideCount int32 `json:"tenantRoleOverrideCount"`
	DriveShareCount         int32 `json:"driveShareCount"`
	DataAccessGrantCount    int32 `json:"dataAccessGrantCount"`
}

type DirectGrantReportItemBody struct {
	GrantKind        string     `json:"grantKind" enum:"tenant_role,tenant_role_override,drive_share,data_access_grant"`
	PermissionID     string     `json:"permissionId,omitempty"`
	UserPublicID     string     `json:"userPublicId" format:"uuid"`
	Email            string     `json:"email" format:"email"`
	DisplayName      string     `json:"displayName"`
	Deactivated      bool       `json:"deactivated"`
	RoleCode         string     `json:"roleCode,omitempty"`
	Action           string     `json:"action,omitempty"`
	Source           string     `json:"source"`
	Status           string     `json:"status"`
	Effective        bool       `json:"effective"`
	Reason           string     `json:"reason"`
	ResourceType     string     `json:"resourceType,omitempty"`
	ResourcePublicID string     `json:"resourcePublicId,omitempty" format:"uuid"`
	ResourceName     string     `json:"resourceName,omitempty"`
	CreatedAt        *time.Time `json:"createdAt,omitempty" format:"date-time"`
	UpdatedAt        *time.Time `json:"updatedAt,omitempty" format:"date-time"`
	RevokedAt        *time.Time `json:"revokedAt,omitempty" format:"date-time"`
}

type DirectGrantReportBody struct {
	Tenant  EffectivePermissionTenantBody `json:"tenant"`
	Summary DirectGrantReportSummaryBody  `json:"summary"`
	Items   []DirectGrantReportItemBody   `json:"items"`
}

type DirectGrantReportOutput struct {
	Body DirectGrantReportBody
}

type GetTenantDirectGrantReportInput struct {
	SessionCookie   http.Cookie `cookie:"SESSION_ID"`
	TenantSlug      string      `path:"tenantSlug" minLength:"3" maxLength:"64"`
	Kind            string      `query:"kind,omitempty" enum:"all,tenant_role,tenant_role_override,drive_share,data_access_grant" default:"all"`
	IncludeInactive bool        `query:"includeInactive,omitempty" default:"false"`
	Limit           int32       `query:"limit,omitempty" minimum:"1" maximum:"1000" default:"200"`
}

func registerIAMGovernanceRoutes(api huma.API, deps Dependencies) {
	huma.Register(api, huma.Operation{
		OperationID: "getTenantDirectGrantReport",
		Method:      http.MethodGet,
		Path:        "/api/v1/admin/tenants/{tenantSlug}/iam/governance/direct-grants",
		Summary:     "tenant admin 用 direct grant detection report を返す",
		Tags:        []string{DocTagTenantAdministration},
		Security:    []map[string][]string{{"cookieAuth": {}}},
	}, func(ctx context.Context, input *GetTenantDirectGrantReportInput) (*DirectGrantReportOutput, error) {
		if deps.EffectivePermissionService == nil {
			return nil, huma.Error503ServiceUnavailable("effective permission service is not configured")
		}
		if _, _, err := requireAdminTenantID(ctx, deps, input.SessionCookie.Value, "", input.TenantSlug); err != nil {
			return nil, err
		}
		report, err := deps.EffectivePermissionService.DirectGrantReport(ctx, input.TenantSlug, service.DirectGrantReportFilter{
			Kind:            input.Kind,
			IncludeInactive: input.IncludeInactive,
			Limit:           input.Limit,
		})
		if err != nil {
			return nil, toDirectGrantReportHTTPError(err)
		}
		return &DirectGrantReportOutput{Body: toDirectGrantReportBody(report)}, nil
	})
}

func toDirectGrantReportBody(report service.DirectGrantReport) DirectGrantReportBody {
	body := DirectGrantReportBody{
		Tenant: toEffectivePermissionTenantBody(report.Tenant),
		Summary: DirectGrantReportSummaryBody{
			Total:                   report.Summary.Total,
			TenantRoleCount:         report.Summary.TenantRoleCount,
			TenantRoleOverrideCount: report.Summary.TenantRoleOverrideCount,
			DriveShareCount:         report.Summary.DriveShareCount,
			DataAccessGrantCount:    report.Summary.DataAccessGrantCount,
		},
		Items: make([]DirectGrantReportItemBody, 0, len(report.Items)),
	}
	for _, item := range report.Items {
		body.Items = append(body.Items, DirectGrantReportItemBody{
			GrantKind:        item.GrantKind,
			PermissionID:     item.PermissionID,
			UserPublicID:     item.UserPublicID,
			Email:            item.Email,
			DisplayName:      item.DisplayName,
			Deactivated:      item.Deactivated,
			RoleCode:         item.RoleCode,
			Action:           item.Action,
			Source:           item.Source,
			Status:           item.Status,
			Effective:        item.Effective,
			Reason:           item.Reason,
			ResourceType:     item.ResourceType,
			ResourcePublicID: item.ResourcePublicID,
			ResourceName:     item.ResourceName,
			CreatedAt:        item.CreatedAt,
			UpdatedAt:        item.UpdatedAt,
			RevokedAt:        item.RevokedAt,
		})
	}
	return body
}

func toDirectGrantReportHTTPError(err error) error {
	switch {
	case errors.Is(err, service.ErrEffectivePermissionNotFound):
		return huma.Error404NotFound("tenant not found")
	case errors.Is(err, service.ErrEffectivePermissionInvalidInput):
		return huma.Error400BadRequest("invalid direct grant report request")
	default:
		return huma.Error500InternalServerError("direct grant report failed")
	}
}
