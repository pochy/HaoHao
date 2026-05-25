package api

import (
	"context"
	"errors"
	"net/http"
	"time"

	"example.com/haohao/backend/internal/service"

	"github.com/danielgtaylor/huma/v2"
)

type IAMRoleBody struct {
	PublicID          string     `json:"publicId" format:"uuid"`
	TenantID          int64      `json:"tenantId"`
	Name              string     `json:"name"`
	Description       string     `json:"description"`
	TrustedEntityType string     `json:"trustedEntityType" enum:"iam_group"`
	Status            string     `json:"status" enum:"active,archived"`
	PolicyCount       int64      `json:"policyCount"`
	GroupCount        int64      `json:"groupCount"`
	CreatedByUserID   *int64     `json:"createdByUserId,omitempty"`
	ArchivedByUserID  *int64     `json:"archivedByUserId,omitempty"`
	ArchivedAt        *time.Time `json:"archivedAt,omitempty" format:"date-time"`
	CreatedAt         time.Time  `json:"createdAt" format:"date-time"`
	UpdatedAt         time.Time  `json:"updatedAt" format:"date-time"`
}

type IAMRolePolicyItemBody struct {
	Kind             string                      `json:"kind" enum:"tenant_role,drive,data_access"`
	ScopeType        string                      `json:"scopeType"`
	ScopeTenantID    int64                       `json:"scopeTenantId"`
	ResourcePublicID string                      `json:"resourcePublicId,omitempty" format:"uuid"`
	RoleCode         string                      `json:"roleCode"`
	ExpiresAt        *time.Time                  `json:"expiresAt,omitempty" format:"date-time"`
	Conditions       service.IAMPolicyConditions `json:"conditions,omitempty"`
	CreatedAt        time.Time                   `json:"createdAt" format:"date-time"`
}

type IAMRoleGroupAssignmentBody struct {
	GroupPublicID    string     `json:"groupPublicId" format:"uuid"`
	GroupName        string     `json:"groupName"`
	GroupDisplayName string     `json:"groupDisplayName"`
	Status           string     `json:"status" enum:"active,revoked"`
	CreatedByUserID  *int64     `json:"createdByUserId,omitempty"`
	RevokedByUserID  *int64     `json:"revokedByUserId,omitempty"`
	RevokedAt        *time.Time `json:"revokedAt,omitempty" format:"date-time"`
	CreatedAt        time.Time  `json:"createdAt" format:"date-time"`
	UpdatedAt        time.Time  `json:"updatedAt" format:"date-time"`
}

type IAMRoleDetailBody struct {
	IAMRoleBody
	Policies    []IAMRolePolicyItemBody      `json:"policies"`
	Assignments []IAMRoleGroupAssignmentBody `json:"assignments"`
}

type IAMRoleListOutput struct {
	Body struct {
		Items []IAMRoleBody `json:"items"`
	}
}

type IAMRoleOutput struct {
	Body IAMRoleDetailBody
}

type IAMRoleNoContentOutput struct{}

type IAMRolePolicyItemWriteBody struct {
	Kind             string                       `json:"kind" enum:"tenant_role,drive,data_access"`
	ScopeType        string                       `json:"scopeType"`
	ResourcePublicID string                       `json:"resourcePublicId,omitempty" format:"uuid"`
	RoleCode         string                       `json:"roleCode"`
	ExpiresAt        *time.Time                   `json:"expiresAt,omitempty" format:"date-time"`
	Conditions       *service.IAMPolicyConditions `json:"conditions,omitempty"`
}

type IAMRoleCreateBody struct {
	Name           string                       `json:"name" maxLength:"160"`
	Description    string                       `json:"description,omitempty" maxLength:"2000"`
	GroupPublicIDs []string                     `json:"groupPublicIds" minItems:"1"`
	PolicyItems    []IAMRolePolicyItemWriteBody `json:"policyItems" minItems:"1"`
}

type IAMRoleUpdateBody struct {
	Name        string `json:"name" maxLength:"160"`
	Description string `json:"description,omitempty" maxLength:"2000"`
}

type ListTenantIAMRolesInput struct {
	SessionCookie http.Cookie `cookie:"SESSION_ID"`
	TenantSlug    string      `path:"tenantSlug"`
}

type CreateTenantIAMRoleInput struct {
	SessionCookie http.Cookie `cookie:"SESSION_ID"`
	CSRFToken     string      `header:"X-CSRF-Token" required:"true"`
	TenantSlug    string      `path:"tenantSlug"`
	Body          IAMRoleCreateBody
}

type TenantIAMRoleInput struct {
	SessionCookie http.Cookie `cookie:"SESSION_ID"`
	TenantSlug    string      `path:"tenantSlug"`
	RolePublicID  string      `path:"rolePublicId" format:"uuid"`
}

type UpdateTenantIAMRoleInput struct {
	SessionCookie http.Cookie `cookie:"SESSION_ID"`
	CSRFToken     string      `header:"X-CSRF-Token" required:"true"`
	TenantSlug    string      `path:"tenantSlug"`
	RolePublicID  string      `path:"rolePublicId" format:"uuid"`
	Body          IAMRoleUpdateBody
}

type ArchiveTenantIAMRoleInput struct {
	SessionCookie http.Cookie `cookie:"SESSION_ID"`
	CSRFToken     string      `header:"X-CSRF-Token" required:"true"`
	TenantSlug    string      `path:"tenantSlug"`
	RolePublicID  string      `path:"rolePublicId" format:"uuid"`
}

func registerIAMRoleRoutes(api huma.API, deps Dependencies) {
	huma.Register(api, huma.Operation{OperationID: "listTenantIAMRoles", Method: http.MethodGet, Path: "/api/v1/admin/tenants/{tenantSlug}/iam/roles", Tags: []string{DocTagTenantAdministration}, Security: []map[string][]string{{"cookieAuth": {}}}}, func(ctx context.Context, input *ListTenantIAMRolesInput) (*IAMRoleListOutput, error) {
		_, tenant, err := requireAdminTenantID(ctx, deps, input.SessionCookie.Value, "", input.TenantSlug)
		if err != nil {
			return nil, err
		}
		if deps.IAMRoleService == nil {
			return nil, huma.Error503ServiceUnavailable("iam role service is not configured")
		}
		roles, err := deps.IAMRoleService.ListRoles(ctx, tenant.ID)
		if err != nil {
			return nil, toIAMRoleHTTPError(ctx, deps, err)
		}
		out := &IAMRoleListOutput{}
		out.Body.Items = iamRoleBodies(roles)
		return out, nil
	})

	huma.Register(api, huma.Operation{OperationID: "createTenantIAMRole", Method: http.MethodPost, Path: "/api/v1/admin/tenants/{tenantSlug}/iam/roles", Tags: []string{DocTagTenantAdministration}, Security: []map[string][]string{{"cookieAuth": {}}}}, func(ctx context.Context, input *CreateTenantIAMRoleInput) (*IAMRoleOutput, error) {
		current, tenant, err := requireAdminTenantID(ctx, deps, input.SessionCookie.Value, input.CSRFToken, input.TenantSlug)
		if err != nil {
			return nil, err
		}
		if deps.IAMRoleService == nil {
			return nil, huma.Error503ServiceUnavailable("iam role service is not configured")
		}
		detail, err := deps.IAMRoleService.CreateRole(ctx, current.User.ID, tenant.ID, iamRoleCreateInput(input.Body), sessionAuditContext(ctx, current, &tenant.ID))
		if err != nil {
			return nil, toIAMRoleHTTPError(ctx, deps, err)
		}
		return &IAMRoleOutput{Body: toIAMRoleDetailBody(detail)}, nil
	})

	huma.Register(api, huma.Operation{OperationID: "getTenantIAMRole", Method: http.MethodGet, Path: "/api/v1/admin/tenants/{tenantSlug}/iam/roles/{rolePublicId}", Tags: []string{DocTagTenantAdministration}, Security: []map[string][]string{{"cookieAuth": {}}}}, func(ctx context.Context, input *TenantIAMRoleInput) (*IAMRoleOutput, error) {
		_, tenant, err := requireAdminTenantID(ctx, deps, input.SessionCookie.Value, "", input.TenantSlug)
		if err != nil {
			return nil, err
		}
		if deps.IAMRoleService == nil {
			return nil, huma.Error503ServiceUnavailable("iam role service is not configured")
		}
		detail, err := deps.IAMRoleService.GetRole(ctx, tenant.ID, input.RolePublicID)
		if err != nil {
			return nil, toIAMRoleHTTPError(ctx, deps, err)
		}
		return &IAMRoleOutput{Body: toIAMRoleDetailBody(detail)}, nil
	})

	huma.Register(api, huma.Operation{OperationID: "updateTenantIAMRole", Method: http.MethodPatch, Path: "/api/v1/admin/tenants/{tenantSlug}/iam/roles/{rolePublicId}", Tags: []string{DocTagTenantAdministration}, Security: []map[string][]string{{"cookieAuth": {}}}}, func(ctx context.Context, input *UpdateTenantIAMRoleInput) (*IAMRoleOutput, error) {
		current, tenant, err := requireAdminTenantID(ctx, deps, input.SessionCookie.Value, input.CSRFToken, input.TenantSlug)
		if err != nil {
			return nil, err
		}
		if deps.IAMRoleService == nil {
			return nil, huma.Error503ServiceUnavailable("iam role service is not configured")
		}
		detail, err := deps.IAMRoleService.UpdateRole(ctx, current.User.ID, tenant.ID, input.RolePublicID, service.IAMRoleInput{Name: input.Body.Name, Description: input.Body.Description}, sessionAuditContext(ctx, current, &tenant.ID))
		if err != nil {
			return nil, toIAMRoleHTTPError(ctx, deps, err)
		}
		return &IAMRoleOutput{Body: toIAMRoleDetailBody(detail)}, nil
	})

	huma.Register(api, huma.Operation{OperationID: "archiveTenantIAMRole", Method: http.MethodDelete, Path: "/api/v1/admin/tenants/{tenantSlug}/iam/roles/{rolePublicId}", Tags: []string{DocTagTenantAdministration}, DefaultStatus: http.StatusNoContent, Security: []map[string][]string{{"cookieAuth": {}}}}, func(ctx context.Context, input *ArchiveTenantIAMRoleInput) (*IAMRoleNoContentOutput, error) {
		current, tenant, err := requireAdminTenantID(ctx, deps, input.SessionCookie.Value, input.CSRFToken, input.TenantSlug)
		if err != nil {
			return nil, err
		}
		if deps.IAMRoleService == nil {
			return nil, huma.Error503ServiceUnavailable("iam role service is not configured")
		}
		if err := deps.IAMRoleService.ArchiveRole(ctx, current.User.ID, tenant.ID, input.RolePublicID, sessionAuditContext(ctx, current, &tenant.ID)); err != nil {
			return nil, toIAMRoleHTTPError(ctx, deps, err)
		}
		return &IAMRoleNoContentOutput{}, nil
	})
}

func iamRoleCreateInput(body IAMRoleCreateBody) service.IAMRoleInput {
	policies := make([]service.IAMRolePolicyInput, 0, len(body.PolicyItems))
	for _, item := range body.PolicyItems {
		policies = append(policies, service.IAMRolePolicyInput{Kind: item.Kind, ScopeType: item.ScopeType, ResourcePublicID: item.ResourcePublicID, RoleCode: item.RoleCode, ExpiresAt: item.ExpiresAt, Conditions: item.Conditions})
	}
	return service.IAMRoleInput{Name: body.Name, Description: body.Description, PolicyItems: policies, GroupPublicIDs: body.GroupPublicIDs}
}

func iamRoleBodies(items []service.IAMRole) []IAMRoleBody {
	out := make([]IAMRoleBody, 0, len(items))
	for _, item := range items {
		out = append(out, toIAMRoleBody(item))
	}
	return out
}

func toIAMRoleDetailBody(detail service.IAMRoleDetail) IAMRoleDetailBody {
	return IAMRoleDetailBody{IAMRoleBody: toIAMRoleBody(detail.Role), Policies: iamRolePolicyBodies(detail.Policies), Assignments: iamRoleAssignmentBodies(detail.Assignments)}
}

func toIAMRoleBody(item service.IAMRole) IAMRoleBody {
	return IAMRoleBody{PublicID: item.PublicID, TenantID: item.TenantID, Name: item.Name, Description: item.Description, TrustedEntityType: item.TrustedEntityType, Status: item.Status, PolicyCount: item.PolicyCount, GroupCount: item.GroupCount, CreatedByUserID: item.CreatedByUserID, ArchivedByUserID: item.ArchivedByUserID, ArchivedAt: item.ArchivedAt, CreatedAt: item.CreatedAt.Time, UpdatedAt: item.UpdatedAt.Time}
}

func iamRolePolicyBodies(items []service.IAMRolePolicyItem) []IAMRolePolicyItemBody {
	out := make([]IAMRolePolicyItemBody, 0, len(items))
	for _, item := range items {
		out = append(out, IAMRolePolicyItemBody{Kind: item.Kind, ScopeType: item.ScopeType, ScopeTenantID: item.ScopeTenantID, ResourcePublicID: item.ResourcePublicID, RoleCode: item.RoleCode, ExpiresAt: item.ExpiresAt, Conditions: item.Conditions, CreatedAt: item.CreatedAt.Time})
	}
	return out
}

func iamRoleAssignmentBodies(items []service.IAMRoleGroupAssignment) []IAMRoleGroupAssignmentBody {
	out := make([]IAMRoleGroupAssignmentBody, 0, len(items))
	for _, item := range items {
		out = append(out, IAMRoleGroupAssignmentBody{GroupPublicID: item.GroupPublicID, GroupName: item.GroupName, GroupDisplayName: item.GroupDisplayName, Status: item.Status, CreatedByUserID: item.CreatedByUserID, RevokedByUserID: item.RevokedByUserID, RevokedAt: item.RevokedAt, CreatedAt: item.CreatedAt.Time, UpdatedAt: item.UpdatedAt.Time})
	}
	return out
}

func toIAMRoleHTTPError(ctx context.Context, deps Dependencies, err error) error {
	switch {
	case errors.Is(err, service.ErrIAMRoleInvalidInput):
		return huma.Error400BadRequest(err.Error())
	case errors.Is(err, service.ErrIAMRoleNotFound):
		return huma.Error404NotFound("iam role not found")
	case errors.Is(err, service.ErrIAMRoleDuplicate):
		return huma.Error409Conflict("iam role already exists")
	default:
		return toIAMGroupHTTPError(ctx, deps, err)
	}
}
