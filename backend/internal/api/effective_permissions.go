package api

import (
	"context"
	"errors"
	"net/http"
	"time"

	"example.com/haohao/backend/internal/service"

	"github.com/danielgtaylor/huma/v2"
)

type EffectivePermissionUserBody struct {
	PublicID    string `json:"publicId" format:"uuid"`
	Email       string `json:"email" format:"email"`
	DisplayName string `json:"displayName"`
	Deactivated bool   `json:"deactivated"`
}

type EffectivePermissionTenantBody struct {
	ID          int64  `json:"id"`
	Slug        string `json:"slug"`
	DisplayName string `json:"displayName"`
}

type EffectiveRoleSourceBody struct {
	RoleCode        string                         `json:"roleCode"`
	ScopeType       string                         `json:"scopeType"`
	Tenant          *EffectivePermissionTenantBody `json:"tenant,omitempty"`
	Source          string                         `json:"source"`
	Effective       bool                           `json:"effective"`
	Reason          string                         `json:"reason"`
	GroupPublicID   string                         `json:"groupPublicId,omitempty" format:"uuid"`
	GroupName       string                         `json:"groupName,omitempty"`
	BindingPublicID string                         `json:"bindingPublicId,omitempty" format:"uuid"`
	Effect          string                         `json:"effect,omitempty"`
	CreatedAt       *time.Time                     `json:"createdAt,omitempty" format:"date-time"`
	UpdatedAt       *time.Time                     `json:"updatedAt,omitempty" format:"date-time"`
	ExpiresAt       *time.Time                     `json:"expiresAt,omitempty" format:"date-time"`
	Conditions      service.IAMPolicyConditions    `json:"conditions,omitempty"`
}

type EffectiveResourcePermissionBody struct {
	PermissionID             string                        `json:"permissionId"`
	PermissionKind           string                        `json:"permissionKind"`
	ScopeType                string                        `json:"scopeType"`
	Tenant                   EffectivePermissionTenantBody `json:"tenant"`
	ResourceType             string                        `json:"resourceType"`
	ResourcePublicID         string                        `json:"resourcePublicId,omitempty" format:"uuid"`
	ResourceName             string                        `json:"resourceName,omitempty"`
	RoleCode                 string                        `json:"roleCode,omitempty"`
	Action                   string                        `json:"action,omitempty"`
	CatalogAction            string                        `json:"catalogAction,omitempty"`
	CatalogLabelKey          string                        `json:"catalogLabelKey,omitempty"`
	Sensitivity              string                        `json:"sensitivity,omitempty" enum:"standard,sensitive,high_risk"`
	RequiredConditions       []string                      `json:"requiredConditions,omitempty"`
	MatchedActionCatalogItem *IAMActionCatalogItemBody     `json:"matchedActionCatalogItem,omitempty"`
	Source                   string                        `json:"source"`
	Effective                bool                          `json:"effective"`
	Reason                   string                        `json:"reason"`
	GroupPublicID            string                        `json:"groupPublicId,omitempty" format:"uuid"`
	GroupName                string                        `json:"groupName,omitempty"`
	BindingPublicID          string                        `json:"bindingPublicId,omitempty" format:"uuid"`
	CreatedAt                *time.Time                    `json:"createdAt,omitempty" format:"date-time"`
	UpdatedAt                *time.Time                    `json:"updatedAt,omitempty" format:"date-time"`
	RevokedAt                *time.Time                    `json:"revokedAt,omitempty" format:"date-time"`
	ExpiresAt                *time.Time                    `json:"expiresAt,omitempty" format:"date-time"`
	Conditions               service.IAMPolicyConditions   `json:"conditions,omitempty"`
	SyncedAt                 *time.Time                    `json:"syncedAt,omitempty" format:"date-time"`
	OpenFGAUser              string                        `json:"openfgaUser,omitempty"`
	OpenFGARelation          string                        `json:"openfgaRelation,omitempty"`
	OpenFGAObject            string                        `json:"openfgaObject,omitempty"`
	InheritancePath          []EffectivePermissionPathBody `json:"inheritancePath,omitempty"`
}

type EffectivePermissionPathBody struct {
	ResourceType     string `json:"resourceType"`
	ResourcePublicID string `json:"resourcePublicId,omitempty" format:"uuid"`
	ResourceName     string `json:"resourceName,omitempty"`
	Relation         string `json:"relation"`
	Reason           string `json:"reason"`
}

type EffectiveOpenFGATupleBody struct {
	User     string `json:"user"`
	Relation string `json:"relation"`
	Object   string `json:"object"`
}

type EffectivePermissionCheckBody struct {
	Requested                bool                                       `json:"requested"`
	Allowed                  bool                                       `json:"allowed"`
	Decision                 string                                     `json:"decision"`
	Reason                   string                                     `json:"reason"`
	Tenant                   *EffectivePermissionTenantBody             `json:"tenant,omitempty"`
	ResourceType             string                                     `json:"resourceType"`
	ResourcePublicID         string                                     `json:"resourcePublicId,omitempty" format:"uuid"`
	Action                   string                                     `json:"action"`
	CatalogAction            string                                     `json:"catalogAction,omitempty"`
	CatalogLabelKey          string                                     `json:"catalogLabelKey,omitempty"`
	Sensitivity              string                                     `json:"sensitivity,omitempty" enum:"standard,sensitive,high_risk"`
	RequiredConditions       []string                                   `json:"requiredConditions,omitempty"`
	MatchedActionCatalogItem *IAMActionCatalogItemBody                  `json:"matchedActionCatalogItem,omitempty"`
	ConditionDecisions       []EffectivePermissionConditionDecisionBody `json:"conditionDecisions,omitempty"`
	Tuple                    *EffectiveOpenFGATupleBody                 `json:"tuple,omitempty"`
	MatchedSources           []EffectiveResourcePermissionBody          `json:"matchedSources"`
	ExplanationPaths         []EffectivePermissionPathBody              `json:"explanationPaths,omitempty"`
	OpenFGAError             string                                     `json:"openfgaError,omitempty"`
	BoundaryDecision         string                                     `json:"boundaryDecision,omitempty" enum:"allowed,denied,not_applicable"`
	BoundaryPublicID         string                                     `json:"boundaryPublicId,omitempty" format:"uuid"`
	DeniedBy                 string                                     `json:"deniedBy,omitempty"`
}

type EffectivePermissionConditionDecisionBody struct {
	Condition       string `json:"condition"`
	Decision        string `json:"decision" enum:"allowed,denied,missing,not_applicable"`
	Reason          string `json:"reason"`
	Source          string `json:"source,omitempty"`
	PermissionID    string `json:"permissionId,omitempty"`
	BindingPublicID string `json:"bindingPublicId,omitempty" format:"uuid"`
}

type EffectivePermissionReportBody struct {
	User                EffectivePermissionUserBody       `json:"user"`
	Tenant              *EffectivePermissionTenantBody    `json:"tenant,omitempty"`
	PlatformRoles       []EffectiveRoleSourceBody         `json:"platformRoles"`
	TenantRoles         []EffectiveRoleSourceBody         `json:"tenantRoles"`
	ResourcePermissions []EffectiveResourcePermissionBody `json:"resourcePermissions"`
	Check               *EffectivePermissionCheckBody     `json:"check,omitempty"`
}

type EffectivePermissionOutput struct {
	Body EffectivePermissionReportBody
}

type GetPlatformEffectivePermissionsInput struct {
	SessionCookie         http.Cookie `cookie:"SESSION_ID"`
	UserPublicID          string      `path:"userPublicId" format:"uuid"`
	CheckTenantSlug       string      `query:"checkTenantSlug,omitempty"`
	CheckResourceType     string      `query:"checkResourceType,omitempty"`
	CheckResourcePublicID string      `query:"checkResourcePublicId,omitempty" format:"uuid"`
	CheckAction           string      `query:"checkAction,omitempty"`
}

type GetTenantEffectivePermissionsInput struct {
	SessionCookie         http.Cookie `cookie:"SESSION_ID"`
	TenantSlug            string      `path:"tenantSlug" minLength:"3" maxLength:"64"`
	UserPublicID          string      `path:"userPublicId" format:"uuid"`
	CheckResourceType     string      `query:"checkResourceType,omitempty"`
	CheckResourcePublicID string      `query:"checkResourcePublicId,omitempty" format:"uuid"`
	CheckAction           string      `query:"checkAction,omitempty"`
}

func registerEffectivePermissionRoutes(api huma.API, deps Dependencies) {
	huma.Register(api, huma.Operation{
		OperationID: "getPlatformEffectivePermissions",
		Method:      http.MethodGet,
		Path:        "/api/v1/admin/users/{userPublicId}/effective-permissions",
		Summary:     "platform admin 用 effective permission preview を返す",
		Tags:        []string{DocTagTenantAdministration},
		Security: []map[string][]string{
			{"cookieAuth": {}},
		},
	}, func(ctx context.Context, input *GetPlatformEffectivePermissionsInput) (*EffectivePermissionOutput, error) {
		if deps.EffectivePermissionService == nil {
			return nil, huma.Error503ServiceUnavailable("effective permission service is not configured")
		}
		_, authCtx, err := currentSessionAuthContext(ctx, deps, input.SessionCookie.Value)
		if err != nil {
			var statusErr huma.StatusError
			if errors.As(err, &statusErr) {
				return nil, err
			}
			return nil, toHTTPErrorWithLog(ctx, deps, "", err)
		}
		if !authCtx.HasPlatformSystemAdminRole() {
			return nil, huma.Error403Forbidden("platform_system_admin role is required")
		}
		report, err := deps.EffectivePermissionService.Report(ctx, input.UserPublicID, "", effectivePermissionCheckInput(input.CheckTenantSlug, input.CheckResourceType, input.CheckResourcePublicID, input.CheckAction))
		if err != nil {
			return nil, toEffectivePermissionHTTPError(err)
		}
		return &EffectivePermissionOutput{Body: toEffectivePermissionReportBody(report)}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "getTenantEffectivePermissions",
		Method:      http.MethodGet,
		Path:        "/api/v1/admin/tenants/{tenantSlug}/users/{userPublicId}/effective-permissions",
		Summary:     "tenant admin 用 effective permission preview を返す",
		Tags:        []string{DocTagTenantAdministration},
		Security: []map[string][]string{
			{"cookieAuth": {}},
		},
	}, func(ctx context.Context, input *GetTenantEffectivePermissionsInput) (*EffectivePermissionOutput, error) {
		if deps.EffectivePermissionService == nil {
			return nil, huma.Error503ServiceUnavailable("effective permission service is not configured")
		}
		if _, _, err := requireAdminTenantID(ctx, deps, input.SessionCookie.Value, "", input.TenantSlug); err != nil {
			return nil, err
		}
		report, err := deps.EffectivePermissionService.Report(ctx, input.UserPublicID, input.TenantSlug, effectivePermissionCheckInput("", input.CheckResourceType, input.CheckResourcePublicID, input.CheckAction))
		if err != nil {
			return nil, toEffectivePermissionHTTPError(err)
		}
		return &EffectivePermissionOutput{Body: toEffectivePermissionReportBody(report)}, nil
	})
}

func effectivePermissionCheckInput(tenantSlug, resourceType, resourcePublicID, action string) *service.EffectivePermissionCheckInput {
	if resourceType == "" && action == "" && resourcePublicID == "" && tenantSlug == "" {
		return nil
	}
	return &service.EffectivePermissionCheckInput{
		TenantSlug:       tenantSlug,
		ResourceType:     resourceType,
		ResourcePublicID: resourcePublicID,
		Action:           action,
	}
}

func toEffectivePermissionReportBody(report service.EffectivePermissionReport) EffectivePermissionReportBody {
	body := EffectivePermissionReportBody{
		User:                toEffectivePermissionUserBody(report.User),
		Tenant:              toEffectivePermissionTenantBodyPtr(report.Tenant),
		PlatformRoles:       make([]EffectiveRoleSourceBody, 0, len(report.PlatformRoles)),
		TenantRoles:         make([]EffectiveRoleSourceBody, 0, len(report.TenantRoles)),
		ResourcePermissions: make([]EffectiveResourcePermissionBody, 0, len(report.ResourcePermissions)),
	}
	for _, item := range report.PlatformRoles {
		body.PlatformRoles = append(body.PlatformRoles, toEffectiveRoleSourceBody(item))
	}
	for _, item := range report.TenantRoles {
		body.TenantRoles = append(body.TenantRoles, toEffectiveRoleSourceBody(item))
	}
	for _, item := range report.ResourcePermissions {
		body.ResourcePermissions = append(body.ResourcePermissions, toEffectiveResourcePermissionBody(item))
	}
	if report.Check != nil {
		check := toEffectivePermissionCheckBody(*report.Check)
		body.Check = &check
	}
	return body
}

func toEffectivePermissionUserBody(item service.EffectivePermissionUser) EffectivePermissionUserBody {
	return EffectivePermissionUserBody{PublicID: item.PublicID, Email: item.Email, DisplayName: item.DisplayName, Deactivated: item.Deactivated}
}

func toEffectivePermissionTenantBody(item service.EffectivePermissionTenant) EffectivePermissionTenantBody {
	return EffectivePermissionTenantBody{ID: item.ID, Slug: item.Slug, DisplayName: item.DisplayName}
}

func toEffectivePermissionTenantBodyPtr(item *service.EffectivePermissionTenant) *EffectivePermissionTenantBody {
	if item == nil {
		return nil
	}
	body := toEffectivePermissionTenantBody(*item)
	return &body
}

func toEffectiveRoleSourceBody(item service.EffectiveRoleSource) EffectiveRoleSourceBody {
	return EffectiveRoleSourceBody{
		RoleCode:        item.RoleCode,
		ScopeType:       item.ScopeType,
		Tenant:          toEffectivePermissionTenantBodyPtr(item.Tenant),
		Source:          item.Source,
		Effective:       item.Effective,
		Reason:          item.Reason,
		GroupPublicID:   item.GroupPublicID,
		GroupName:       item.GroupName,
		BindingPublicID: item.BindingPublicID,
		Effect:          item.Effect,
		CreatedAt:       item.CreatedAt,
		UpdatedAt:       item.UpdatedAt,
		ExpiresAt:       item.ExpiresAt,
		Conditions:      item.Conditions,
	}
}

func toEffectiveResourcePermissionBody(item service.EffectiveResourcePermissionSource) EffectiveResourcePermissionBody {
	metadata := iamCatalogMetadataForResourcePermission(item.PermissionKind, item.ScopeType, item.ResourceType, item.RoleCode, item.Action)
	body := EffectiveResourcePermissionBody{
		PermissionID:             item.PermissionID,
		PermissionKind:           item.PermissionKind,
		ScopeType:                item.ScopeType,
		Tenant:                   toEffectivePermissionTenantBody(item.Tenant),
		ResourceType:             item.ResourceType,
		ResourcePublicID:         item.ResourcePublicID,
		ResourceName:             item.ResourceName,
		RoleCode:                 item.RoleCode,
		Action:                   item.Action,
		CatalogAction:            metadata.Action,
		CatalogLabelKey:          metadata.LabelKey,
		Sensitivity:              metadata.Sensitivity,
		RequiredConditions:       metadata.RequiredConditions,
		MatchedActionCatalogItem: iamCatalogBodyPtr(metadata.Item),
		Source:                   item.Source,
		Effective:                item.Effective,
		Reason:                   item.Reason,
		GroupPublicID:            item.GroupPublicID,
		GroupName:                item.GroupName,
		BindingPublicID:          item.BindingPublicID,
		CreatedAt:                item.CreatedAt,
		UpdatedAt:                item.UpdatedAt,
		RevokedAt:                item.RevokedAt,
		ExpiresAt:                item.ExpiresAt,
		Conditions:               item.Conditions,
		SyncedAt:                 item.SyncedAt,
		OpenFGAUser:              item.OpenFGAUser,
		OpenFGARelation:          item.OpenFGARelation,
		OpenFGAObject:            item.OpenFGAObject,
	}
	for _, step := range item.InheritancePath {
		body.InheritancePath = append(body.InheritancePath, toEffectivePermissionPathBody(step))
	}
	return body
}

func toEffectivePermissionCheckBody(item service.EffectivePermissionCheck) EffectivePermissionCheckBody {
	metadata := iamCatalogMetadataForCheck(item.ResourceType, item.Action)
	body := EffectivePermissionCheckBody{
		Requested:                item.Requested,
		Allowed:                  item.Allowed,
		Decision:                 item.Decision,
		Reason:                   item.Reason,
		Tenant:                   toEffectivePermissionTenantBodyPtr(item.Tenant),
		ResourceType:             item.ResourceType,
		ResourcePublicID:         item.ResourcePublicID,
		Action:                   item.Action,
		CatalogAction:            metadata.Action,
		CatalogLabelKey:          metadata.LabelKey,
		Sensitivity:              metadata.Sensitivity,
		RequiredConditions:       metadata.RequiredConditions,
		MatchedActionCatalogItem: iamCatalogBodyPtr(item.MatchedActionCatalogItem),
		ConditionDecisions:       make([]EffectivePermissionConditionDecisionBody, 0, len(item.ConditionDecisions)),
		MatchedSources:           make([]EffectiveResourcePermissionBody, 0, len(item.MatchedSources)),
		OpenFGAError:             item.OpenFGAError,
		BoundaryDecision:         item.BoundaryDecision,
		BoundaryPublicID:         item.BoundaryPublicID,
		DeniedBy:                 item.DeniedBy,
	}
	if item.Tuple != nil {
		body.Tuple = &EffectiveOpenFGATupleBody{User: item.Tuple.User, Relation: item.Tuple.Relation, Object: item.Tuple.Object}
	}
	for _, source := range item.MatchedSources {
		body.MatchedSources = append(body.MatchedSources, toEffectiveResourcePermissionBody(source))
	}
	for _, decision := range item.ConditionDecisions {
		body.ConditionDecisions = append(body.ConditionDecisions, EffectivePermissionConditionDecisionBody{
			Condition:       decision.Condition,
			Decision:        decision.Decision,
			Reason:          decision.Reason,
			Source:          decision.Source,
			PermissionID:    decision.PermissionID,
			BindingPublicID: decision.BindingPublicID,
		})
	}
	for _, step := range item.ExplanationPaths {
		body.ExplanationPaths = append(body.ExplanationPaths, toEffectivePermissionPathBody(step))
	}
	return body
}

func toEffectivePermissionPathBody(item service.EffectivePermissionPathStep) EffectivePermissionPathBody {
	return EffectivePermissionPathBody{
		ResourceType:     item.ResourceType,
		ResourcePublicID: item.ResourcePublicID,
		ResourceName:     item.ResourceName,
		Relation:         item.Relation,
		Reason:           item.Reason,
	}
}

func toEffectivePermissionHTTPError(err error) error {
	switch {
	case errors.Is(err, service.ErrEffectivePermissionInvalidInput):
		return huma.Error400BadRequest(err.Error())
	case errors.Is(err, service.ErrEffectivePermissionNotFound):
		return huma.Error404NotFound("effective permission target not found")
	default:
		return huma.Error500InternalServerError("effective permission preview failed")
	}
}
