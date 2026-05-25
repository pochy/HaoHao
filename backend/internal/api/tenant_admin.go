package api

import (
	"context"
	"errors"
	"net/http"
	"time"

	"example.com/haohao/backend/internal/service"

	"github.com/danielgtaylor/huma/v2"
)

type TenantAdminTenantBody struct {
	ID                int64     `json:"id" example:"1"`
	Slug              string    `json:"slug" example:"acme"`
	DisplayName       string    `json:"displayName" example:"Acme"`
	Active            bool      `json:"active" example:"true"`
	ActiveMemberCount int64     `json:"activeMemberCount" example:"3"`
	CreatedAt         time.Time `json:"createdAt" format:"date-time"`
	UpdatedAt         time.Time `json:"updatedAt" format:"date-time"`
}

type TenantAdminRoleBindingBody struct {
	RoleCode string `json:"roleCode" example:"todo_user"`
	Source   string `json:"source" example:"local"`
	Active   bool   `json:"active" example:"true"`
}

type TenantAdminMembershipBody struct {
	UserPublicID string                       `json:"userPublicId" format:"uuid"`
	Email        string                       `json:"email" format:"email"`
	DisplayName  string                       `json:"displayName" example:"Demo User"`
	Deactivated  bool                         `json:"deactivated" example:"false"`
	Roles        []TenantAdminRoleBindingBody `json:"roles"`
}

type TenantAdminTenantDetailBody struct {
	Tenant      TenantAdminTenantBody       `json:"tenant"`
	Memberships []TenantAdminMembershipBody `json:"memberships"`
}

type TenantAdminTenantRequestBody struct {
	Slug        string `json:"slug,omitempty" minLength:"3" maxLength:"64" example:"acme"`
	DisplayName string `json:"displayName" minLength:"1" maxLength:"120" example:"Acme"`
	Active      *bool  `json:"active,omitempty" example:"true"`
}

type TenantAdminMembershipRequestBody struct {
	UserEmail string `json:"userEmail" format:"email" example:"demo@example.com"`
	RoleCode  string `json:"roleCode" example:"todo_user"`
}

type TenantAdminUserCreateRequestBody struct {
	Email          string   `json:"email" format:"email" example:"demo@example.com"`
	DisplayName    string   `json:"displayName,omitempty" maxLength:"200" example:"Demo User"`
	RoleCodes      []string `json:"roleCodes,omitempty" example:"tenant_user"`
	GroupPublicIDs []string `json:"groupPublicIds,omitempty" format:"uuid"`
}

type TenantAdminUserCreateBody struct {
	User              TenantAdminMembershipBody `json:"user"`
	GroupPublicIDs    []string                  `json:"groupPublicIds"`
	IdentityStatus    string                    `json:"identityStatus" example:"created"`
	GeneratedPassword string                    `json:"generatedPassword,omitempty"`
}

type ListTenantAdminTenantsInput struct {
	SessionCookie http.Cookie `cookie:"SESSION_ID"`
}

type ListTenantAdminTenantsOutput struct {
	Body struct {
		Items []TenantAdminTenantBody `json:"items"`
	}
}

type CreateTenantAdminTenantInput struct {
	SessionCookie http.Cookie `cookie:"SESSION_ID"`
	CSRFToken     string      `header:"X-CSRF-Token" required:"true"`
	Body          TenantAdminTenantRequestBody
}

type TenantAdminTenantOutput struct {
	Body TenantAdminTenantBody
}

type TenantAdminBySlugInput struct {
	SessionCookie http.Cookie `cookie:"SESSION_ID"`
	TenantSlug    string      `path:"tenantSlug" minLength:"3" maxLength:"64"`
}

type GetTenantAdminTenantOutput struct {
	Body TenantAdminTenantDetailBody
}

type UpdateTenantAdminTenantInput struct {
	SessionCookie http.Cookie `cookie:"SESSION_ID"`
	CSRFToken     string      `header:"X-CSRF-Token" required:"true"`
	TenantSlug    string      `path:"tenantSlug" minLength:"3" maxLength:"64"`
	Body          TenantAdminTenantRequestBody
}

type DeactivateTenantAdminTenantInput struct {
	SessionCookie http.Cookie `cookie:"SESSION_ID"`
	CSRFToken     string      `header:"X-CSRF-Token" required:"true"`
	TenantSlug    string      `path:"tenantSlug" minLength:"3" maxLength:"64"`
}

type GrantTenantAdminRoleInput struct {
	SessionCookie http.Cookie `cookie:"SESSION_ID"`
	CSRFToken     string      `header:"X-CSRF-Token" required:"true"`
	TenantSlug    string      `path:"tenantSlug" minLength:"3" maxLength:"64"`
	Body          TenantAdminMembershipRequestBody
}

type RevokeTenantAdminRoleInput struct {
	SessionCookie http.Cookie `cookie:"SESSION_ID"`
	CSRFToken     string      `header:"X-CSRF-Token" required:"true"`
	TenantSlug    string      `path:"tenantSlug" minLength:"3" maxLength:"64"`
	UserPublicID  string      `path:"userPublicId" format:"uuid"`
	RoleCode      string      `path:"roleCode"`
}

type RequestTenantAdminMemberPasswordResetInput struct {
	SessionCookie http.Cookie `cookie:"SESSION_ID"`
	CSRFToken     string      `header:"X-CSRF-Token" required:"true"`
	TenantSlug    string      `path:"tenantSlug" minLength:"3" maxLength:"64"`
	UserPublicID  string      `path:"userPublicId" format:"uuid"`
}

type CreateTenantAdminUserInput struct {
	SessionCookie http.Cookie `cookie:"SESSION_ID"`
	CSRFToken     string      `header:"X-CSRF-Token" required:"true"`
	TenantSlug    string      `path:"tenantSlug" minLength:"3" maxLength:"64"`
	Body          TenantAdminUserCreateRequestBody
}

type TenantAdminUserCreateOutput struct {
	Body TenantAdminUserCreateBody
}

type TenantAdminPasswordResetOutput struct {
	Body struct {
		Channels []string `json:"channels"`
	}
}

type TenantAdminNoContentOutput struct{}

func registerTenantAdminRoutes(api huma.API, deps Dependencies) {
	huma.Register(api, huma.Operation{
		OperationID: "listTenantAdminTenants",
		Method:      http.MethodGet,
		Path:        "/api/v1/admin/tenants",
		Summary:     "tenant admin 用の tenant 一覧を返す",
		Tags:        []string{DocTagTenantAdministration},
		Security: []map[string][]string{
			{"cookieAuth": {}},
		},
	}, func(ctx context.Context, input *ListTenantAdminTenantsInput) (*ListTenantAdminTenantsOutput, error) {
		_, authCtx, err := requireTenantAdminAuth(ctx, deps, input.SessionCookie.Value, "")
		if err != nil {
			return nil, err
		}
		items, err := listVisibleTenantAdminTenants(ctx, deps, authCtx)
		if err != nil {
			return nil, toTenantAdminHTTPError(err)
		}
		out := &ListTenantAdminTenantsOutput{}
		out.Body.Items = make([]TenantAdminTenantBody, 0, len(items))
		for _, item := range items {
			out.Body.Items = append(out.Body.Items, toTenantAdminTenantBody(item))
		}
		return out, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "createTenantAdminTenant",
		Method:      http.MethodPost,
		Path:        "/api/v1/admin/tenants",
		Summary:     "tenant を作成する",
		Tags:        []string{DocTagTenantAdministration},
		Security: []map[string][]string{
			{"cookieAuth": {}},
		},
	}, func(ctx context.Context, input *CreateTenantAdminTenantInput) (*TenantAdminTenantOutput, error) {
		current, err := requirePlatformTenantAdmin(ctx, deps, input.SessionCookie.Value, input.CSRFToken)
		if err != nil {
			return nil, err
		}
		if err := requireStepUp(ctx, deps, current, "createTenantAdminTenant", nil); err != nil {
			return nil, err
		}
		tenant, err := deps.TenantAdminService.CreateTenant(ctx, tenantAdminTenantInputFromBody(input.Body), sessionAuditContext(ctx, current, nil))
		if err != nil {
			return nil, toTenantAdminHTTPError(err)
		}
		return &TenantAdminTenantOutput{Body: toTenantAdminTenantBody(tenant)}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "getTenantAdminTenant",
		Method:      http.MethodGet,
		Path:        "/api/v1/admin/tenants/{tenantSlug}",
		Summary:     "tenant detail と membership を返す",
		Tags:        []string{DocTagTenantAdministration},
		Security: []map[string][]string{
			{"cookieAuth": {}},
		},
	}, func(ctx context.Context, input *TenantAdminBySlugInput) (*GetTenantAdminTenantOutput, error) {
		if _, _, err := requireAdminTenantID(ctx, deps, input.SessionCookie.Value, "", input.TenantSlug); err != nil {
			return nil, err
		}
		detail, err := deps.TenantAdminService.GetTenant(ctx, input.TenantSlug)
		if err != nil {
			return nil, toTenantAdminHTTPError(err)
		}
		return &GetTenantAdminTenantOutput{Body: toTenantAdminTenantDetailBody(detail)}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "updateTenantAdminTenant",
		Method:      http.MethodPut,
		Path:        "/api/v1/admin/tenants/{tenantSlug}",
		Summary:     "tenant を更新する",
		Tags:        []string{DocTagTenantAdministration},
		Security: []map[string][]string{
			{"cookieAuth": {}},
		},
	}, func(ctx context.Context, input *UpdateTenantAdminTenantInput) (*TenantAdminTenantOutput, error) {
		current, err := requirePlatformTenantAdmin(ctx, deps, input.SessionCookie.Value, input.CSRFToken)
		if err != nil {
			return nil, err
		}
		if err := requireStepUp(ctx, deps, current, "updateTenantAdminTenant", nil); err != nil {
			return nil, err
		}
		tenant, err := deps.TenantAdminService.UpdateTenant(ctx, input.TenantSlug, tenantAdminTenantInputFromBody(input.Body), sessionAuditContext(ctx, current, nil))
		if err != nil {
			return nil, toTenantAdminHTTPError(err)
		}
		return &TenantAdminTenantOutput{Body: toTenantAdminTenantBody(tenant)}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID:   "deactivateTenantAdminTenant",
		Method:        http.MethodDelete,
		Path:          "/api/v1/admin/tenants/{tenantSlug}",
		Summary:       "tenant を無効化する",
		Tags:          []string{DocTagTenantAdministration},
		DefaultStatus: http.StatusNoContent,
		Security: []map[string][]string{
			{"cookieAuth": {}},
		},
	}, func(ctx context.Context, input *DeactivateTenantAdminTenantInput) (*TenantAdminNoContentOutput, error) {
		current, err := requirePlatformTenantAdmin(ctx, deps, input.SessionCookie.Value, input.CSRFToken)
		if err != nil {
			return nil, err
		}
		if err := requireStepUp(ctx, deps, current, "deactivateTenantAdminTenant", nil); err != nil {
			return nil, err
		}
		if _, err := deps.TenantAdminService.DeactivateTenant(ctx, input.TenantSlug, sessionAuditContext(ctx, current, nil)); err != nil {
			return nil, toTenantAdminHTTPError(err)
		}
		return &TenantAdminNoContentOutput{}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID:   "grantTenantAdminRole",
		Method:        http.MethodPost,
		Path:          "/api/v1/admin/tenants/{tenantSlug}/memberships",
		Summary:       "tenant local role を付与する",
		Tags:          []string{DocTagTenantAdministration},
		DefaultStatus: http.StatusNoContent,
		Security: []map[string][]string{
			{"cookieAuth": {}},
		},
	}, func(ctx context.Context, input *GrantTenantAdminRoleInput) (*TenantAdminNoContentOutput, error) {
		current, _, err := requireAdminTenantID(ctx, deps, input.SessionCookie.Value, input.CSRFToken, input.TenantSlug)
		if err != nil {
			return nil, err
		}
		if _, err := deps.TenantAdminService.GrantRole(ctx, input.TenantSlug, service.TenantRoleGrantInput{
			UserEmail: input.Body.UserEmail,
			RoleCode:  input.Body.RoleCode,
		}, sessionAuditContext(ctx, current, nil)); err != nil {
			return nil, toTenantAdminHTTPError(err)
		}
		return &TenantAdminNoContentOutput{}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "createTenantAdminUser",
		Method:      http.MethodPost,
		Path:        "/api/v1/admin/tenants/{tenantSlug}/users",
		Summary:     "tenant admin 用 IAM user を作成する",
		Tags:        []string{DocTagTenantAdministration},
		Security: []map[string][]string{
			{"cookieAuth": {}},
		},
	}, func(ctx context.Context, input *CreateTenantAdminUserInput) (*TenantAdminUserCreateOutput, error) {
		current, tenant, err := requireAdminTenantID(ctx, deps, input.SessionCookie.Value, input.CSRFToken, input.TenantSlug)
		if err != nil {
			return nil, err
		}
		result, err := deps.TenantAdminService.CreateUser(ctx, current.User.ID, tenant.Slug, service.TenantUserCreateInput{
			Email:          input.Body.Email,
			DisplayName:    input.Body.DisplayName,
			RoleCodes:      input.Body.RoleCodes,
			GroupPublicIDs: input.Body.GroupPublicIDs,
		}, sessionAuditContext(ctx, current, &tenant.ID))
		if err != nil {
			return nil, toTenantAdminHTTPError(err)
		}
		return &TenantAdminUserCreateOutput{Body: toTenantAdminUserCreateBody(result)}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID:   "revokeTenantAdminRole",
		Method:        http.MethodDelete,
		Path:          "/api/v1/admin/tenants/{tenantSlug}/memberships/{userPublicId}/roles/{roleCode}",
		Summary:       "tenant local role を無効化する",
		Tags:          []string{DocTagTenantAdministration},
		DefaultStatus: http.StatusNoContent,
		Security: []map[string][]string{
			{"cookieAuth": {}},
		},
	}, func(ctx context.Context, input *RevokeTenantAdminRoleInput) (*TenantAdminNoContentOutput, error) {
		current, _, err := requireAdminTenantID(ctx, deps, input.SessionCookie.Value, input.CSRFToken, input.TenantSlug)
		if err != nil {
			return nil, err
		}
		if err := deps.TenantAdminService.RevokeLocalRole(ctx, input.TenantSlug, input.UserPublicID, input.RoleCode, sessionAuditContext(ctx, current, nil)); err != nil {
			return nil, toTenantAdminHTTPError(err)
		}
		return &TenantAdminNoContentOutput{}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID:   "requestTenantAdminMemberPasswordReset",
		Method:        http.MethodPost,
		Path:          "/api/v1/admin/tenants/{tenantSlug}/memberships/{userPublicId}/password-reset",
		Summary:       "tenant member のパスワード再設定を開始する",
		Tags:          []string{DocTagTenantAdministration},
		DefaultStatus: http.StatusAccepted,
		Security: []map[string][]string{
			{"cookieAuth": {}},
		},
	}, func(ctx context.Context, input *RequestTenantAdminMemberPasswordResetInput) (*TenantAdminPasswordResetOutput, error) {
		current, _, err := requireAdminTenantID(ctx, deps, input.SessionCookie.Value, input.CSRFToken, input.TenantSlug)
		if err != nil {
			return nil, err
		}
		channels, err := deps.TenantAdminService.RequestMemberPasswordReset(ctx, input.TenantSlug, input.UserPublicID, sessionAuditContext(ctx, current, nil))
		if err != nil {
			return nil, toTenantAdminHTTPError(err)
		}
		out := &TenantAdminPasswordResetOutput{}
		out.Body.Channels = channels
		return out, nil
	})

	registerTenantAdminDriveRoutes(api, deps)
}

func requirePlatformTenantAdmin(ctx context.Context, deps Dependencies, sessionID, csrfToken string) (service.CurrentSession, error) {
	if deps.TenantAdminService == nil {
		return service.CurrentSession{}, huma.Error503ServiceUnavailable("tenant admin service is not configured")
	}
	var current service.CurrentSession
	var authCtx service.AuthContext
	var err error
	if csrfToken == "" {
		current, authCtx, err = currentSessionAuthContext(ctx, deps, sessionID)
	} else {
		current, authCtx, err = currentSessionAuthContextWithCSRF(ctx, deps, sessionID, csrfToken)
	}
	if err != nil {
		var statusErr huma.StatusError
		if errors.As(err, &statusErr) {
			return service.CurrentSession{}, err
		}
		return service.CurrentSession{}, toHTTPErrorWithLog(ctx, deps, "", err)
	}
	if !authCtx.HasPlatformSystemAdminRole() {
		return service.CurrentSession{}, huma.Error403Forbidden("platform_system_admin role is required")
	}
	return current, nil
}

func requireTenantAdmin(ctx context.Context, deps Dependencies, sessionID, csrfToken string) (service.CurrentSession, error) {
	current, authCtx, err := requireTenantAdminAuth(ctx, deps, sessionID, csrfToken)
	if err != nil {
		return service.CurrentSession{}, err
	}
	if authCtx.HasPlatformSystemAdminRole() {
		return current, nil
	}
	if authCtx.ActiveTenant == nil || !tenantHasRole(*authCtx.ActiveTenant, "tenant_admin") {
		return service.CurrentSession{}, huma.Error403Forbidden("tenant_admin role is required for active tenant")
	}
	return current, nil
}

func requireTenantAdminAuth(ctx context.Context, deps Dependencies, sessionID, csrfToken string) (service.CurrentSession, service.AuthContext, error) {
	if deps.TenantAdminService == nil {
		return service.CurrentSession{}, service.AuthContext{}, huma.Error503ServiceUnavailable("tenant admin service is not configured")
	}

	var current service.CurrentSession
	var authCtx service.AuthContext
	var err error
	if csrfToken == "" {
		current, authCtx, err = currentSessionAuthContext(ctx, deps, sessionID)
	} else {
		current, authCtx, err = currentSessionAuthContextWithCSRF(ctx, deps, sessionID, csrfToken)
	}
	if err != nil {
		var statusErr huma.StatusError
		if errors.As(err, &statusErr) {
			return service.CurrentSession{}, service.AuthContext{}, err
		}
		return service.CurrentSession{}, service.AuthContext{}, toHTTPErrorWithLog(ctx, deps, "", err)
	}
	if !authCtx.HasPlatformSystemAdminRole() {
		hasTenantAdmin := false
		for _, tenant := range authCtx.Tenants {
			if tenantHasRole(tenant, "tenant_admin") {
				hasTenantAdmin = true
				break
			}
		}
		if !hasTenantAdmin {
			return service.CurrentSession{}, service.AuthContext{}, huma.Error403Forbidden("tenant_admin role is required")
		}
	}
	return current, authCtx, nil
}

func listVisibleTenantAdminTenants(ctx context.Context, deps Dependencies, authCtx service.AuthContext) ([]service.TenantAdminTenant, error) {
	if authCtx.HasPlatformSystemAdminRole() {
		return deps.TenantAdminService.ListTenants(ctx)
	}
	items := make([]service.TenantAdminTenant, 0, len(authCtx.Tenants))
	seen := make(map[string]struct{}, len(authCtx.Tenants))
	for _, tenant := range authCtx.Tenants {
		if !tenantHasRole(tenant, "tenant_admin") {
			continue
		}
		if _, ok := seen[tenant.Slug]; ok {
			continue
		}
		seen[tenant.Slug] = struct{}{}
		detail, err := deps.TenantAdminService.GetTenant(ctx, tenant.Slug)
		if err != nil {
			return nil, err
		}
		items = append(items, detail.Tenant)
	}
	return items, nil
}

func tenantAdminTenantInputFromBody(body TenantAdminTenantRequestBody) service.TenantAdminTenantInput {
	return service.TenantAdminTenantInput{
		Slug:        body.Slug,
		DisplayName: body.DisplayName,
		Active:      body.Active,
	}
}

func toTenantAdminTenantBody(item service.TenantAdminTenant) TenantAdminTenantBody {
	return TenantAdminTenantBody{
		ID:                item.ID,
		Slug:              item.Slug,
		DisplayName:       item.DisplayName,
		Active:            item.Active,
		ActiveMemberCount: item.ActiveMemberCount,
		CreatedAt:         item.CreatedAt,
		UpdatedAt:         item.UpdatedAt,
	}
}

func toTenantAdminTenantDetailBody(detail service.TenantAdminTenantDetail) TenantAdminTenantDetailBody {
	body := TenantAdminTenantDetailBody{
		Tenant:      toTenantAdminTenantBody(detail.Tenant),
		Memberships: make([]TenantAdminMembershipBody, 0, len(detail.Memberships)),
	}
	for _, item := range detail.Memberships {
		body.Memberships = append(body.Memberships, toTenantAdminMembershipBody(item))
	}
	return body
}

func toTenantAdminMembershipBody(item service.TenantAdminMembership) TenantAdminMembershipBody {
	body := TenantAdminMembershipBody{
		UserPublicID: item.UserPublicID,
		Email:        item.Email,
		DisplayName:  item.DisplayName,
		Deactivated:  item.Deactivated,
		Roles:        make([]TenantAdminRoleBindingBody, 0, len(item.Roles)),
	}
	for _, role := range item.Roles {
		body.Roles = append(body.Roles, TenantAdminRoleBindingBody{
			RoleCode: role.RoleCode,
			Source:   role.Source,
			Active:   role.Active,
		})
	}
	return body
}

func toTenantAdminUserCreateBody(result service.TenantUserCreateResult) TenantAdminUserCreateBody {
	return TenantAdminUserCreateBody{
		User:              toTenantAdminMembershipBody(result.Membership),
		GroupPublicIDs:    result.GroupPublicIDs,
		IdentityStatus:    result.IdentityStatus,
		GeneratedPassword: result.GeneratedPassword,
	}
}

func toTenantAdminHTTPError(err error) error {
	switch {
	case errors.Is(err, service.ErrTenantAdminInvalidInput):
		return huma.Error400BadRequest(err.Error())
	case errors.Is(err, service.ErrTenantAdminDuplicateTenant):
		return huma.Error409Conflict("tenant already exists")
	case errors.Is(err, service.ErrTenantAdminTenantNotFound):
		return huma.Error404NotFound("tenant not found")
	case errors.Is(err, service.ErrTenantAdminUserNotFound):
		return huma.Error404NotFound("user not found")
	case errors.Is(err, service.ErrTenantAdminUserInactive):
		return huma.Error400BadRequest("user is inactive")
	case errors.Is(err, service.ErrTenantAdminRoleNotFound):
		return huma.Error400BadRequest("unsupported tenant role")
	case errors.Is(err, service.ErrTenantAdminLocalRoleNotFound):
		return huma.Error404NotFound("local tenant role not found")
	case errors.Is(err, service.ErrTenantAdminLastAdmin):
		return huma.Error409Conflict("cannot remove the last tenant admin")
	case errors.Is(err, service.ErrAccountOperationDisabled):
		return huma.Error403Forbidden("account operation is managed by identity provider")
	case errors.Is(err, service.ErrAccountIdentityUnavailable):
		return huma.Error501NotImplemented("account identity management is not configured")
	case errors.Is(err, service.ErrIdentityProvisioningUnavailable):
		return huma.Error501NotImplemented("identity provisioning is not configured")
	case errors.Is(err, service.ErrIAMGroupNotFound):
		return huma.Error404NotFound("iam group not found")
	case errors.Is(err, service.ErrIAMGroupInvalidInput):
		return huma.Error400BadRequest("invalid iam group")
	case errors.Is(err, service.ErrIAMGroupTenantPolicy):
		return huma.Error403Forbidden("iam group is outside the tenant scope")
	case errors.Is(err, service.ErrIAMGroupSystem), errors.Is(err, service.ErrIAMGroupExternal):
		return huma.Error403Forbidden("iam group cannot be modified")
	default:
		return huma.Error500InternalServerError("internal server error")
	}
}
