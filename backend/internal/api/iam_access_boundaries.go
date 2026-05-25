package api

import (
	"context"
	"errors"
	"net/http"
	"time"

	"example.com/haohao/backend/internal/service"

	"github.com/danielgtaylor/huma/v2"
)

type IAMAccessBoundaryBody struct {
	PublicID             string                      `json:"publicId" format:"uuid"`
	TenantID             int64                       `json:"tenantId"`
	Name                 string                      `json:"name"`
	PrincipalType        string                      `json:"principalType" enum:"user,iam_group"`
	PrincipalPublicID    string                      `json:"principalPublicId" format:"uuid"`
	PrincipalDisplayName string                      `json:"principalDisplayName"`
	ScopeType            string                      `json:"scopeType" enum:"drive_workspace,drive_folder,drive_file,data_scope,dataset,work_table,data_pipeline"`
	ResourcePublicID     string                      `json:"resourcePublicId,omitempty" format:"uuid"`
	ResourceName         string                      `json:"resourceName"`
	AllowedActions       []string                    `json:"allowedActions"`
	Conditions           service.IAMPolicyConditions `json:"conditions,omitempty"`
	Status               string                      `json:"status" enum:"active,revoked"`
	CreatedByUserID      *int64                      `json:"createdByUserId,omitempty"`
	RevokedByUserID      *int64                      `json:"revokedByUserId,omitempty"`
	RevokedAt            *time.Time                  `json:"revokedAt,omitempty" format:"date-time"`
	CreatedAt            time.Time                   `json:"createdAt" format:"date-time"`
	UpdatedAt            time.Time                   `json:"updatedAt" format:"date-time"`
}

type IAMAccessBoundaryWriteBody struct {
	Name              string                       `json:"name" maxLength:"160"`
	PrincipalType     string                       `json:"principalType" enum:"user,iam_group"`
	PrincipalPublicID string                       `json:"principalPublicId" format:"uuid"`
	ScopeType         string                       `json:"scopeType" enum:"drive_workspace,drive_folder,drive_file,data_scope,dataset,work_table,data_pipeline"`
	ResourcePublicID  string                       `json:"resourcePublicId,omitempty" format:"uuid"`
	AllowedActions    []string                     `json:"allowedActions" minItems:"1"`
	Conditions        *service.IAMPolicyConditions `json:"conditions,omitempty"`
}

type IAMAccessBoundaryListOutput struct {
	Body struct {
		Items []IAMAccessBoundaryBody `json:"items"`
	}
}

type IAMAccessBoundaryOutput struct {
	Body IAMAccessBoundaryBody
}

type IAMAccessBoundaryNoContentOutput struct{}

type ListTenantIAMAccessBoundariesInput struct {
	SessionCookie http.Cookie `cookie:"SESSION_ID"`
	TenantSlug    string      `path:"tenantSlug"`
}

type CreateTenantIAMAccessBoundaryInput struct {
	SessionCookie http.Cookie `cookie:"SESSION_ID"`
	CSRFToken     string      `header:"X-CSRF-Token" required:"true"`
	TenantSlug    string      `path:"tenantSlug"`
	Body          IAMAccessBoundaryWriteBody
}

type TenantIAMAccessBoundaryInput struct {
	SessionCookie    http.Cookie `cookie:"SESSION_ID"`
	TenantSlug       string      `path:"tenantSlug"`
	BoundaryPublicID string      `path:"boundaryPublicId" format:"uuid"`
}

type UpdateTenantIAMAccessBoundaryInput struct {
	SessionCookie    http.Cookie `cookie:"SESSION_ID"`
	CSRFToken        string      `header:"X-CSRF-Token" required:"true"`
	TenantSlug       string      `path:"tenantSlug"`
	BoundaryPublicID string      `path:"boundaryPublicId" format:"uuid"`
	Body             IAMAccessBoundaryWriteBody
}

type DeleteTenantIAMAccessBoundaryInput struct {
	SessionCookie    http.Cookie `cookie:"SESSION_ID"`
	CSRFToken        string      `header:"X-CSRF-Token" required:"true"`
	TenantSlug       string      `path:"tenantSlug"`
	BoundaryPublicID string      `path:"boundaryPublicId" format:"uuid"`
}

func registerIAMAccessBoundaryRoutes(api huma.API, deps Dependencies) {
	huma.Register(api, huma.Operation{OperationID: "listTenantIAMAccessBoundaries", Method: http.MethodGet, Path: "/api/v1/admin/tenants/{tenantSlug}/iam/access-boundaries", Tags: []string{DocTagTenantAdministration}, Security: []map[string][]string{{"cookieAuth": {}}}}, func(ctx context.Context, input *ListTenantIAMAccessBoundariesInput) (*IAMAccessBoundaryListOutput, error) {
		_, tenant, err := requireAdminTenantID(ctx, deps, input.SessionCookie.Value, "", input.TenantSlug)
		if err != nil {
			return nil, err
		}
		if deps.IAMAccessBoundaryService == nil {
			return nil, huma.Error503ServiceUnavailable("iam access boundary service is not configured")
		}
		items, err := deps.IAMAccessBoundaryService.ListBoundaries(ctx, tenant.ID)
		if err != nil {
			return nil, toIAMAccessBoundaryHTTPError(err)
		}
		out := &IAMAccessBoundaryListOutput{}
		out.Body.Items = iamAccessBoundaryBodies(items)
		return out, nil
	})

	huma.Register(api, huma.Operation{OperationID: "createTenantIAMAccessBoundary", Method: http.MethodPost, Path: "/api/v1/admin/tenants/{tenantSlug}/iam/access-boundaries", Tags: []string{DocTagTenantAdministration}, Security: []map[string][]string{{"cookieAuth": {}}}}, func(ctx context.Context, input *CreateTenantIAMAccessBoundaryInput) (*IAMAccessBoundaryOutput, error) {
		current, tenant, err := requireAdminTenantID(ctx, deps, input.SessionCookie.Value, input.CSRFToken, input.TenantSlug)
		if err != nil {
			return nil, err
		}
		if deps.IAMAccessBoundaryService == nil {
			return nil, huma.Error503ServiceUnavailable("iam access boundary service is not configured")
		}
		item, err := deps.IAMAccessBoundaryService.CreateBoundary(ctx, current.User.ID, tenant.ID, iamAccessBoundaryInput(input.Body), sessionAuditContext(ctx, current, &tenant.ID))
		if err != nil {
			return nil, toIAMAccessBoundaryHTTPError(err)
		}
		return &IAMAccessBoundaryOutput{Body: toIAMAccessBoundaryBody(item)}, nil
	})

	huma.Register(api, huma.Operation{OperationID: "getTenantIAMAccessBoundary", Method: http.MethodGet, Path: "/api/v1/admin/tenants/{tenantSlug}/iam/access-boundaries/{boundaryPublicId}", Tags: []string{DocTagTenantAdministration}, Security: []map[string][]string{{"cookieAuth": {}}}}, func(ctx context.Context, input *TenantIAMAccessBoundaryInput) (*IAMAccessBoundaryOutput, error) {
		_, tenant, err := requireAdminTenantID(ctx, deps, input.SessionCookie.Value, "", input.TenantSlug)
		if err != nil {
			return nil, err
		}
		if deps.IAMAccessBoundaryService == nil {
			return nil, huma.Error503ServiceUnavailable("iam access boundary service is not configured")
		}
		item, err := deps.IAMAccessBoundaryService.GetBoundary(ctx, tenant.ID, input.BoundaryPublicID)
		if err != nil {
			return nil, toIAMAccessBoundaryHTTPError(err)
		}
		return &IAMAccessBoundaryOutput{Body: toIAMAccessBoundaryBody(item)}, nil
	})

	huma.Register(api, huma.Operation{OperationID: "updateTenantIAMAccessBoundary", Method: http.MethodPatch, Path: "/api/v1/admin/tenants/{tenantSlug}/iam/access-boundaries/{boundaryPublicId}", Tags: []string{DocTagTenantAdministration}, Security: []map[string][]string{{"cookieAuth": {}}}}, func(ctx context.Context, input *UpdateTenantIAMAccessBoundaryInput) (*IAMAccessBoundaryOutput, error) {
		current, tenant, err := requireAdminTenantID(ctx, deps, input.SessionCookie.Value, input.CSRFToken, input.TenantSlug)
		if err != nil {
			return nil, err
		}
		if deps.IAMAccessBoundaryService == nil {
			return nil, huma.Error503ServiceUnavailable("iam access boundary service is not configured")
		}
		item, err := deps.IAMAccessBoundaryService.UpdateBoundary(ctx, current.User.ID, tenant.ID, input.BoundaryPublicID, iamAccessBoundaryInput(input.Body), sessionAuditContext(ctx, current, &tenant.ID))
		if err != nil {
			return nil, toIAMAccessBoundaryHTTPError(err)
		}
		return &IAMAccessBoundaryOutput{Body: toIAMAccessBoundaryBody(item)}, nil
	})

	huma.Register(api, huma.Operation{OperationID: "deleteTenantIAMAccessBoundary", Method: http.MethodDelete, Path: "/api/v1/admin/tenants/{tenantSlug}/iam/access-boundaries/{boundaryPublicId}", Tags: []string{DocTagTenantAdministration}, DefaultStatus: http.StatusNoContent, Security: []map[string][]string{{"cookieAuth": {}}}}, func(ctx context.Context, input *DeleteTenantIAMAccessBoundaryInput) (*IAMAccessBoundaryNoContentOutput, error) {
		current, tenant, err := requireAdminTenantID(ctx, deps, input.SessionCookie.Value, input.CSRFToken, input.TenantSlug)
		if err != nil {
			return nil, err
		}
		if deps.IAMAccessBoundaryService == nil {
			return nil, huma.Error503ServiceUnavailable("iam access boundary service is not configured")
		}
		if err := deps.IAMAccessBoundaryService.RevokeBoundary(ctx, current.User.ID, tenant.ID, input.BoundaryPublicID, sessionAuditContext(ctx, current, &tenant.ID)); err != nil {
			return nil, toIAMAccessBoundaryHTTPError(err)
		}
		return &IAMAccessBoundaryNoContentOutput{}, nil
	})
}

func iamAccessBoundaryInput(body IAMAccessBoundaryWriteBody) service.IAMAccessBoundaryInput {
	return service.IAMAccessBoundaryInput{Name: body.Name, PrincipalType: body.PrincipalType, PrincipalPublicID: body.PrincipalPublicID, ScopeType: body.ScopeType, ResourcePublicID: body.ResourcePublicID, AllowedActions: body.AllowedActions, Conditions: body.Conditions}
}

func iamAccessBoundaryBodies(items []service.IAMAccessBoundary) []IAMAccessBoundaryBody {
	out := make([]IAMAccessBoundaryBody, 0, len(items))
	for _, item := range items {
		out = append(out, toIAMAccessBoundaryBody(item))
	}
	return out
}

func toIAMAccessBoundaryBody(item service.IAMAccessBoundary) IAMAccessBoundaryBody {
	return IAMAccessBoundaryBody{
		PublicID:             item.PublicID,
		TenantID:             item.TenantID,
		Name:                 item.Name,
		PrincipalType:        item.PrincipalType,
		PrincipalPublicID:    item.PrincipalPublicID,
		PrincipalDisplayName: item.PrincipalDisplayName,
		ScopeType:            item.ScopeType,
		ResourcePublicID:     item.ResourcePublicID,
		ResourceName:         item.ResourceName,
		AllowedActions:       item.AllowedActions,
		Conditions:           item.Conditions,
		Status:               item.Status,
		CreatedByUserID:      item.CreatedByUserID,
		RevokedByUserID:      item.RevokedByUserID,
		RevokedAt:            item.RevokedAt,
		CreatedAt:            item.CreatedAt.Time,
		UpdatedAt:            item.UpdatedAt.Time,
	}
}

func toIAMAccessBoundaryHTTPError(err error) error {
	switch {
	case errors.Is(err, service.ErrIAMAccessBoundaryInvalidInput):
		return huma.Error400BadRequest(err.Error())
	case errors.Is(err, service.ErrIAMAccessBoundaryNotFound):
		return huma.Error404NotFound("iam access boundary not found")
	default:
		return huma.Error500InternalServerError(err.Error())
	}
}
