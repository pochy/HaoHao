package api

import (
	"context"
	"errors"
	"net/http"
	"time"

	"example.com/haohao/backend/internal/service"

	"github.com/danielgtaylor/huma/v2"
)

type TenantAdminDataAccessGrantBody struct {
	SubjectType          string    `json:"subjectType" enum:"user"`
	SubjectUserPublicID  string    `json:"subjectUserPublicId,omitempty" format:"uuid"`
	SubjectUserEmail     string    `json:"subjectUserEmail,omitempty"`
	SubjectUserName      string    `json:"subjectUserName,omitempty"`
	Action               string    `json:"action"`
	CreatedAt            time.Time `json:"createdAt" format:"date-time"`
}

type TenantAdminDataAccessPermissionListOutput struct {
	Body struct {
		Items []TenantAdminDataAccessGrantBody `json:"items"`
	}
}

type TenantAdminDataAccessNoContentOutput struct{}

type TenantAdminDataAccessPermissionWriteBody struct {
	SubjectType     string   `json:"subjectType" enum:"user"`
	SubjectPublicID string   `json:"subjectPublicId" format:"uuid"`
	Actions         []string `json:"actions"`
}

type TenantAdminDataAccessResourcePermissionInput struct {
	SessionCookie    http.Cookie `cookie:"SESSION_ID"`
	TenantSlug       string      `path:"tenantSlug"`
	ResourceType     string      `path:"resourceType" enum:"dataset,work_table,data_pipeline"`
	ResourcePublicID string      `path:"resourcePublicId" format:"uuid"`
}

type TenantAdminDataAccessResourcePermissionUpdateInput struct {
	SessionCookie    http.Cookie `cookie:"SESSION_ID"`
	CSRFToken        string      `header:"X-CSRF-Token" required:"true"`
	TenantSlug       string      `path:"tenantSlug"`
	ResourceType     string      `path:"resourceType" enum:"dataset,work_table,data_pipeline"`
	ResourcePublicID string      `path:"resourcePublicId" format:"uuid"`
	Body             TenantAdminDataAccessPermissionWriteBody
}

type TenantAdminDataAccessScopePermissionInput struct {
	SessionCookie http.Cookie `cookie:"SESSION_ID"`
	TenantSlug    string      `path:"tenantSlug"`
}

type TenantAdminDataAccessScopePermissionUpdateInput struct {
	SessionCookie http.Cookie `cookie:"SESSION_ID"`
	CSRFToken     string      `header:"X-CSRF-Token" required:"true"`
	TenantSlug    string      `path:"tenantSlug"`
	Body          TenantAdminDataAccessPermissionWriteBody
}

type TenantAdminDataAccessMutationInput struct {
	SessionCookie http.Cookie `cookie:"SESSION_ID"`
	CSRFToken     string      `header:"X-CSRF-Token" required:"true"`
	TenantSlug    string      `path:"tenantSlug"`
}

func registerTenantAdminDataAccessRoutes(api huma.API, deps Dependencies) {
	huma.Register(api, huma.Operation{OperationID: "listTenantAdminDataAccessResourcePermissions", Method: http.MethodGet, Path: "/api/v1/admin/tenants/{tenantSlug}/data-access/{resourceType}/{resourcePublicId}/permissions", Tags: []string{DocTagTenantAdministration}, Security: []map[string][]string{{"cookieAuth": {}}}}, func(ctx context.Context, input *TenantAdminDataAccessResourcePermissionInput) (*TenantAdminDataAccessPermissionListOutput, error) {
		_, tenant, err := requireAdminTenantID(ctx, deps, input.SessionCookie.Value, "", input.TenantSlug)
		if err != nil {
			return nil, err
		}
		return listTenantAdminDataAccessPermissions(ctx, deps, tenant.ID, input.ResourceType, input.ResourcePublicID)
	})

	huma.Register(api, huma.Operation{OperationID: "putTenantAdminDataAccessResourcePermissions", Method: http.MethodPut, Path: "/api/v1/admin/tenants/{tenantSlug}/data-access/{resourceType}/{resourcePublicId}/permissions", Tags: []string{DocTagTenantAdministration}, DefaultStatus: http.StatusNoContent, Security: []map[string][]string{{"cookieAuth": {}}}}, func(ctx context.Context, input *TenantAdminDataAccessResourcePermissionUpdateInput) (*TenantAdminDataAccessNoContentOutput, error) {
		current, tenant, err := requireAdminTenantID(ctx, deps, input.SessionCookie.Value, input.CSRFToken, input.TenantSlug)
		if err != nil {
			return nil, err
		}
		if containsSensitiveExportAction(input.Body.Actions) {
			if err := requireStepUp(ctx, deps, current, "putTenantAdminDataAccessResourcePermissions.can_export", &tenant.ID); err != nil {
				return nil, err
			}
		}
		if err := deps.DatasetAuthorizationService.PutPermissionGrants(ctx, tenant.ID, current.User.ID, input.ResourceType, input.ResourcePublicID, input.Body.SubjectType, input.Body.SubjectPublicID, input.Body.Actions); err != nil {
			return nil, toDatasetDataAccessHTTPError(ctx, deps, "put tenant admin data access resource permissions", err)
		}
		return &TenantAdminDataAccessNoContentOutput{}, nil
	})

	huma.Register(api, huma.Operation{OperationID: "listTenantAdminDataAccessScopePermissions", Method: http.MethodGet, Path: "/api/v1/admin/tenants/{tenantSlug}/data-access/scope/permissions", Tags: []string{DocTagTenantAdministration}, Security: []map[string][]string{{"cookieAuth": {}}}}, func(ctx context.Context, input *TenantAdminDataAccessScopePermissionInput) (*TenantAdminDataAccessPermissionListOutput, error) {
		_, tenant, err := requireAdminTenantID(ctx, deps, input.SessionCookie.Value, "", input.TenantSlug)
		if err != nil {
			return nil, err
		}
		return listTenantAdminDataAccessPermissions(ctx, deps, tenant.ID, service.DataResourceScope, "")
	})

	huma.Register(api, huma.Operation{OperationID: "putTenantAdminDataAccessScopePermissions", Method: http.MethodPut, Path: "/api/v1/admin/tenants/{tenantSlug}/data-access/scope/permissions", Tags: []string{DocTagTenantAdministration}, DefaultStatus: http.StatusNoContent, Security: []map[string][]string{{"cookieAuth": {}}}}, func(ctx context.Context, input *TenantAdminDataAccessScopePermissionUpdateInput) (*TenantAdminDataAccessNoContentOutput, error) {
		current, tenant, err := requireAdminTenantID(ctx, deps, input.SessionCookie.Value, input.CSRFToken, input.TenantSlug)
		if err != nil {
			return nil, err
		}
		if containsSensitiveExportAction(input.Body.Actions) {
			if err := requireStepUp(ctx, deps, current, "putTenantAdminDataAccessScopePermissions.can_export", &tenant.ID); err != nil {
				return nil, err
			}
		}
		if err := deps.DatasetAuthorizationService.PutPermissionGrants(ctx, tenant.ID, current.User.ID, service.DataResourceScope, "", input.Body.SubjectType, input.Body.SubjectPublicID, input.Body.Actions); err != nil {
			return nil, toDatasetDataAccessHTTPError(ctx, deps, "put tenant admin data access scope permissions", err)
		}
		return &TenantAdminDataAccessNoContentOutput{}, nil
	})

	huma.Register(api, huma.Operation{OperationID: "getTenantAdminDataAccessOpenFGADrift", Method: http.MethodGet, Path: "/api/v1/admin/tenants/{tenantSlug}/data-access/openfga-sync/drift", Tags: []string{DocTagTenantAdministration}, Security: []map[string][]string{{"cookieAuth": {}}}}, func(ctx context.Context, input *TenantAdminDataAccessScopePermissionInput) (*TenantAdminDriveSyncOutput, error) {
		_, tenant, err := requireAdminTenantID(ctx, deps, input.SessionCookie.Value, "", input.TenantSlug)
		if err != nil {
			return nil, err
		}
		result, err := deps.DatasetAuthorizationService.OpenFGADrift(ctx, tenant.ID)
		if err != nil {
			return nil, toDatasetDataAccessHTTPError(ctx, deps, "get tenant admin data access openfga drift", err)
		}
		return toTenantAdminDriveSyncOutput(result), nil
	})

	huma.Register(api, huma.Operation{OperationID: "repairTenantAdminDataAccessOpenFGASync", Method: http.MethodPost, Path: "/api/v1/admin/tenants/{tenantSlug}/data-access/openfga-sync/repair", Tags: []string{DocTagTenantAdministration}, Security: []map[string][]string{{"cookieAuth": {}}}}, func(ctx context.Context, input *TenantAdminDataAccessMutationInput) (*TenantAdminDriveSyncOutput, error) {
		current, tenant, err := requireAdminTenantID(ctx, deps, input.SessionCookie.Value, input.CSRFToken, input.TenantSlug)
		if err != nil {
			return nil, err
		}
		if err := requireStepUp(ctx, deps, current, "repairTenantAdminDataAccessOpenFGASync", &tenant.ID); err != nil {
			return nil, err
		}
		result, err := deps.DatasetAuthorizationService.RepairOpenFGASync(ctx, tenant.ID, current.User.ID)
		if err != nil {
			return nil, toDatasetDataAccessHTTPError(ctx, deps, "repair tenant admin data access openfga sync", err)
		}
		return toTenantAdminDriveSyncOutput(result), nil
	})
}

func listTenantAdminDataAccessPermissions(ctx context.Context, deps Dependencies, tenantID int64, resourceType, resourcePublicID string) (*TenantAdminDataAccessPermissionListOutput, error) {
	authz, err := requireDatasetAuthz(deps)
	if err != nil {
		return nil, err
	}
	grants, err := authz.ListPermissionGrants(ctx, tenantID, resourceType, resourcePublicID)
	if err != nil {
		return nil, toDatasetDataAccessHTTPError(ctx, deps, "list tenant admin data access permissions", err)
	}
	out := &TenantAdminDataAccessPermissionListOutput{}
	for _, grant := range grants {
		out.Body.Items = append(out.Body.Items, toTenantAdminDataAccessGrantBody(grant))
	}
	return out, nil
}

func requireDatasetAuthz(deps Dependencies) (*service.DatasetAuthorizationService, error) {
	if deps.DatasetAuthorizationService == nil {
		return nil, huma.Error503ServiceUnavailable("dataset authorization service is not configured")
	}
	return deps.DatasetAuthorizationService, nil
}

func toTenantAdminDataAccessGrantBody(grant service.DatasetPermissionGrant) TenantAdminDataAccessGrantBody {
	return TenantAdminDataAccessGrantBody{
		SubjectType:          grant.SubjectType,
		SubjectUserPublicID:  grant.SubjectUserPublicID,
		SubjectUserEmail:     grant.SubjectUserEmail,
		SubjectUserName:      grant.SubjectUserName,
		Action:               grant.Action,
		CreatedAt:            grant.CreatedAt.Time,
	}
}

func toDatasetDataAccessHTTPError(ctx context.Context, deps Dependencies, operation string, err error) error {
	switch {
	case errors.Is(err, service.ErrDataPermissionDenied):
		return huma.Error403Forbidden(err.Error())
	case errors.Is(err, service.ErrDataAuthzUnavailable):
		return dataAccessAuthorizationUnavailableHTTPError(ctx, deps, operation, err)
	default:
		return toDatasetHTTPError(ctx, deps, operation, err)
	}
}
