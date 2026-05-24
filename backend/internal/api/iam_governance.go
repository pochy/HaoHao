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

type SensitivePermissionReportSummaryBody struct {
	Total                 int32 `json:"total"`
	UserPrincipalCount    int32 `json:"userPrincipalCount"`
	GroupPrincipalCount   int32 `json:"groupPrincipalCount"`
	TenantRoleCount       int32 `json:"tenantRoleCount"`
	DrivePermissionCount  int32 `json:"drivePermissionCount"`
	DataPermissionCount   int32 `json:"dataPermissionCount"`
	DirectSourceCount     int32 `json:"directSourceCount"`
	IAMGroupSourceCount   int32 `json:"iamGroupSourceCount"`
	OtherGroupSourceCount int32 `json:"otherGroupSourceCount"`
}

type SensitivePermissionReportItemBody struct {
	PermissionKind    string     `json:"permissionKind" enum:"tenant_role,drive_permission,data_access_permission"`
	PermissionID      string     `json:"permissionId,omitempty"`
	PrincipalType     string     `json:"principalType" enum:"user,group"`
	PrincipalPublicID string     `json:"principalPublicId" format:"uuid"`
	PrincipalName     string     `json:"principalName"`
	PrincipalEmail    string     `json:"principalEmail,omitempty" format:"email"`
	Source            string     `json:"source"`
	RoleCode          string     `json:"roleCode,omitempty"`
	Action            string     `json:"action,omitempty"`
	ResourceType      string     `json:"resourceType,omitempty"`
	ResourcePublicID  string     `json:"resourcePublicId,omitempty" format:"uuid"`
	ResourceName      string     `json:"resourceName,omitempty"`
	GroupPublicID     string     `json:"groupPublicId,omitempty" format:"uuid"`
	GroupName         string     `json:"groupName,omitempty"`
	BindingPublicID   string     `json:"bindingPublicId,omitempty" format:"uuid"`
	Status            string     `json:"status"`
	Effective         bool       `json:"effective"`
	Reason            string     `json:"reason"`
	CreatedAt         *time.Time `json:"createdAt,omitempty" format:"date-time"`
	UpdatedAt         *time.Time `json:"updatedAt,omitempty" format:"date-time"`
	RevokedAt         *time.Time `json:"revokedAt,omitempty" format:"date-time"`
	ExpiresAt         *time.Time `json:"expiresAt,omitempty" format:"date-time"`
}

type SensitivePermissionReportBody struct {
	Tenant  EffectivePermissionTenantBody        `json:"tenant"`
	Summary SensitivePermissionReportSummaryBody `json:"summary"`
	Items   []SensitivePermissionReportItemBody  `json:"items"`
}

type SensitivePermissionReportOutput struct {
	Body SensitivePermissionReportBody
}

type UnusedGroupReportSummaryBody struct {
	Total                    int32 `json:"total"`
	NoActiveMembersCount     int32 `json:"noActiveMembersCount"`
	NoOwnersCount            int32 `json:"noOwnersCount"`
	NoBindingsCount          int32 `json:"noBindingsCount"`
	NoEffectiveBindingsCount int32 `json:"noEffectiveBindingsCount"`
	SyncErrorCount           int32 `json:"syncErrorCount"`
	StaleCount               int32 `json:"staleCount"`
	LocalSourceCount         int32 `json:"localSourceCount"`
	SCIMSourceCount          int32 `json:"scimSourceCount"`
	ProviderClaimSourceCount int32 `json:"providerClaimSourceCount"`
	SystemSourceCount        int32 `json:"systemSourceCount"`
}

type UnusedGroupReportItemBody struct {
	GroupPublicID         string     `json:"groupPublicId" format:"uuid"`
	Name                  string     `json:"name"`
	DisplayName           string     `json:"displayName"`
	GroupType             string     `json:"groupType"`
	Source                string     `json:"source"`
	Reasons               []string   `json:"reasons"`
	ActiveMemberCount     int64      `json:"activeMemberCount"`
	MemberCount           int64      `json:"memberCount"`
	ActiveOwnerCount      int64      `json:"activeOwnerCount"`
	OwnerCount            int64      `json:"ownerCount"`
	BindingCount          int64      `json:"bindingCount"`
	EffectiveBindingCount int64      `json:"effectiveBindingCount"`
	SyncErrorCount        int64      `json:"syncErrorCount"`
	ExpiredBindingCount   int64      `json:"expiredBindingCount"`
	LastActivityAt        *time.Time `json:"lastActivityAt,omitempty" format:"date-time"`
	CreatedAt             *time.Time `json:"createdAt,omitempty" format:"date-time"`
	UpdatedAt             *time.Time `json:"updatedAt,omitempty" format:"date-time"`
}

type UnusedGroupReportBody struct {
	Tenant  EffectivePermissionTenantBody `json:"tenant"`
	Summary UnusedGroupReportSummaryBody  `json:"summary"`
	Items   []UnusedGroupReportItemBody   `json:"items"`
}

type UnusedGroupReportOutput struct {
	Body UnusedGroupReportBody
}

type AccessReviewReportSummaryBody struct {
	Total                         int32 `json:"total"`
	SensitivePermissionItemCount  int32 `json:"sensitivePermissionItemCount"`
	UnusedGroupItemCount          int32 `json:"unusedGroupItemCount"`
	HighPriorityCount             int32 `json:"highPriorityCount"`
	MediumPriorityCount           int32 `json:"mediumPriorityCount"`
	UserSubjectCount              int32 `json:"userSubjectCount"`
	GroupSubjectCount             int32 `json:"groupSubjectCount"`
	DirectSensitivePrincipalCount int32 `json:"directSensitivePrincipalCount"`
}

type AccessReviewReportItemBody struct {
	ReviewKind       string     `json:"reviewKind" enum:"sensitive_permission,unused_group"`
	Priority         string     `json:"priority" enum:"high,medium"`
	SubjectType      string     `json:"subjectType" enum:"user,group"`
	SubjectPublicID  string     `json:"subjectPublicId" format:"uuid"`
	SubjectName      string     `json:"subjectName"`
	SubjectEmail     string     `json:"subjectEmail,omitempty" format:"email"`
	Finding          string     `json:"finding"`
	Recommendation   string     `json:"recommendation"`
	PermissionKind   string     `json:"permissionKind,omitempty"`
	RoleCode         string     `json:"roleCode,omitempty"`
	Action           string     `json:"action,omitempty"`
	ResourceType     string     `json:"resourceType,omitempty"`
	ResourcePublicID string     `json:"resourcePublicId,omitempty" format:"uuid"`
	ResourceName     string     `json:"resourceName,omitempty"`
	GroupPublicID    string     `json:"groupPublicId,omitempty" format:"uuid"`
	GroupName        string     `json:"groupName,omitempty"`
	BindingPublicID  string     `json:"bindingPublicId,omitempty" format:"uuid"`
	Reasons          []string   `json:"reasons"`
	LastActivityAt   *time.Time `json:"lastActivityAt,omitempty" format:"date-time"`
	CreatedAt        *time.Time `json:"createdAt,omitempty" format:"date-time"`
	UpdatedAt        *time.Time `json:"updatedAt,omitempty" format:"date-time"`
}

type AccessReviewReportBody struct {
	Tenant  EffectivePermissionTenantBody `json:"tenant"`
	Summary AccessReviewReportSummaryBody `json:"summary"`
	Items   []AccessReviewReportItemBody  `json:"items"`
}

type AccessReviewReportOutput struct {
	Body AccessReviewReportBody
}

type GetTenantDirectGrantReportInput struct {
	SessionCookie   http.Cookie `cookie:"SESSION_ID"`
	TenantSlug      string      `path:"tenantSlug" minLength:"3" maxLength:"64"`
	Kind            string      `query:"kind,omitempty" enum:"all,tenant_role,tenant_role_override,drive_share,data_access_grant" default:"all"`
	IncludeInactive bool        `query:"includeInactive,omitempty" default:"false"`
	Limit           int32       `query:"limit,omitempty" minimum:"1" maximum:"1000" default:"200"`
}

type GetTenantSensitivePermissionReportInput struct {
	SessionCookie   http.Cookie `cookie:"SESSION_ID"`
	TenantSlug      string      `path:"tenantSlug" minLength:"3" maxLength:"64"`
	Kind            string      `query:"kind,omitempty" enum:"all,tenant_role,drive_permission,data_access_permission" default:"all"`
	PrincipalType   string      `query:"principalType,omitempty" enum:"all,user,group" default:"all"`
	IncludeInactive bool        `query:"includeInactive,omitempty" default:"false"`
	Limit           int32       `query:"limit,omitempty" minimum:"1" maximum:"1000" default:"200"`
}

type GetTenantUnusedGroupReportInput struct {
	SessionCookie http.Cookie `cookie:"SESSION_ID"`
	TenantSlug    string      `path:"tenantSlug" minLength:"3" maxLength:"64"`
	Reason        string      `query:"reason,omitempty" enum:"all,no_active_members,no_owners,no_bindings,no_effective_bindings,sync_error,stale" default:"all"`
	Source        string      `query:"source,omitempty" enum:"all,local,scim,provider_claim" default:"all"`
	IncludeSystem bool        `query:"includeSystem,omitempty" default:"false"`
	StaleDays     int32       `query:"staleDays,omitempty" minimum:"1" maximum:"3650" default:"90"`
	Limit         int32       `query:"limit,omitempty" minimum:"1" maximum:"1000" default:"200"`
}

type GetTenantAccessReviewReportInput struct {
	SessionCookie http.Cookie `cookie:"SESSION_ID"`
	TenantSlug    string      `path:"tenantSlug" minLength:"3" maxLength:"64"`
	Focus         string      `query:"focus,omitempty" enum:"all,sensitive_permissions,unused_groups" default:"all"`
	IncludeSystem bool        `query:"includeSystem,omitempty" default:"false"`
	StaleDays     int32       `query:"staleDays,omitempty" minimum:"1" maximum:"3650" default:"90"`
	Limit         int32       `query:"limit,omitempty" minimum:"1" maximum:"1000" default:"200"`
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

	huma.Register(api, huma.Operation{
		OperationID: "getTenantSensitivePermissionReport",
		Method:      http.MethodGet,
		Path:        "/api/v1/admin/tenants/{tenantSlug}/iam/governance/sensitive-permissions",
		Summary:     "tenant admin 用 sensitive permission report を返す",
		Tags:        []string{DocTagTenantAdministration},
		Security:    []map[string][]string{{"cookieAuth": {}}},
	}, func(ctx context.Context, input *GetTenantSensitivePermissionReportInput) (*SensitivePermissionReportOutput, error) {
		if deps.EffectivePermissionService == nil {
			return nil, huma.Error503ServiceUnavailable("effective permission service is not configured")
		}
		if _, _, err := requireAdminTenantID(ctx, deps, input.SessionCookie.Value, "", input.TenantSlug); err != nil {
			return nil, err
		}
		report, err := deps.EffectivePermissionService.SensitivePermissionReport(ctx, input.TenantSlug, service.SensitivePermissionReportFilter{
			Kind:            input.Kind,
			PrincipalType:   input.PrincipalType,
			IncludeInactive: input.IncludeInactive,
			Limit:           input.Limit,
		})
		if err != nil {
			return nil, toSensitivePermissionReportHTTPError(err)
		}
		return &SensitivePermissionReportOutput{Body: toSensitivePermissionReportBody(report)}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "getTenantUnusedGroupReport",
		Method:      http.MethodGet,
		Path:        "/api/v1/admin/tenants/{tenantSlug}/iam/governance/unused-groups",
		Summary:     "tenant admin 用 unused IAM group report を返す",
		Tags:        []string{DocTagTenantAdministration},
		Security:    []map[string][]string{{"cookieAuth": {}}},
	}, func(ctx context.Context, input *GetTenantUnusedGroupReportInput) (*UnusedGroupReportOutput, error) {
		if deps.EffectivePermissionService == nil {
			return nil, huma.Error503ServiceUnavailable("effective permission service is not configured")
		}
		if _, _, err := requireAdminTenantID(ctx, deps, input.SessionCookie.Value, "", input.TenantSlug); err != nil {
			return nil, err
		}
		report, err := deps.EffectivePermissionService.UnusedGroupReport(ctx, input.TenantSlug, service.UnusedGroupReportFilter{
			Reason:        input.Reason,
			Source:        input.Source,
			IncludeSystem: input.IncludeSystem,
			StaleDays:     input.StaleDays,
			Limit:         input.Limit,
		})
		if err != nil {
			return nil, toUnusedGroupReportHTTPError(err)
		}
		return &UnusedGroupReportOutput{Body: toUnusedGroupReportBody(report)}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "getTenantAccessReviewReport",
		Method:      http.MethodGet,
		Path:        "/api/v1/admin/tenants/{tenantSlug}/iam/governance/access-review",
		Summary:     "tenant admin 用 access review report を返す",
		Tags:        []string{DocTagTenantAdministration},
		Security:    []map[string][]string{{"cookieAuth": {}}},
	}, func(ctx context.Context, input *GetTenantAccessReviewReportInput) (*AccessReviewReportOutput, error) {
		if deps.EffectivePermissionService == nil {
			return nil, huma.Error503ServiceUnavailable("effective permission service is not configured")
		}
		if _, _, err := requireAdminTenantID(ctx, deps, input.SessionCookie.Value, "", input.TenantSlug); err != nil {
			return nil, err
		}
		report, err := deps.EffectivePermissionService.AccessReviewReport(ctx, input.TenantSlug, service.AccessReviewReportFilter{
			Focus:         input.Focus,
			IncludeSystem: input.IncludeSystem,
			StaleDays:     input.StaleDays,
			Limit:         input.Limit,
		})
		if err != nil {
			return nil, toAccessReviewReportHTTPError(err)
		}
		return &AccessReviewReportOutput{Body: toAccessReviewReportBody(report)}, nil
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

func toSensitivePermissionReportBody(report service.SensitivePermissionReport) SensitivePermissionReportBody {
	body := SensitivePermissionReportBody{
		Tenant: toEffectivePermissionTenantBody(report.Tenant),
		Summary: SensitivePermissionReportSummaryBody{
			Total:                 report.Summary.Total,
			UserPrincipalCount:    report.Summary.UserPrincipalCount,
			GroupPrincipalCount:   report.Summary.GroupPrincipalCount,
			TenantRoleCount:       report.Summary.TenantRoleCount,
			DrivePermissionCount:  report.Summary.DrivePermissionCount,
			DataPermissionCount:   report.Summary.DataPermissionCount,
			DirectSourceCount:     report.Summary.DirectSourceCount,
			IAMGroupSourceCount:   report.Summary.IAMGroupSourceCount,
			OtherGroupSourceCount: report.Summary.OtherGroupSourceCount,
		},
		Items: make([]SensitivePermissionReportItemBody, 0, len(report.Items)),
	}
	for _, item := range report.Items {
		body.Items = append(body.Items, SensitivePermissionReportItemBody{
			PermissionKind:    item.PermissionKind,
			PermissionID:      item.PermissionID,
			PrincipalType:     item.PrincipalType,
			PrincipalPublicID: item.PrincipalPublicID,
			PrincipalName:     item.PrincipalName,
			PrincipalEmail:    item.PrincipalEmail,
			Source:            item.Source,
			RoleCode:          item.RoleCode,
			Action:            item.Action,
			ResourceType:      item.ResourceType,
			ResourcePublicID:  item.ResourcePublicID,
			ResourceName:      item.ResourceName,
			GroupPublicID:     item.GroupPublicID,
			GroupName:         item.GroupName,
			BindingPublicID:   item.BindingPublicID,
			Status:            item.Status,
			Effective:         item.Effective,
			Reason:            item.Reason,
			CreatedAt:         item.CreatedAt,
			UpdatedAt:         item.UpdatedAt,
			RevokedAt:         item.RevokedAt,
			ExpiresAt:         item.ExpiresAt,
		})
	}
	return body
}

func toUnusedGroupReportBody(report service.UnusedGroupReport) UnusedGroupReportBody {
	body := UnusedGroupReportBody{
		Tenant: toEffectivePermissionTenantBody(report.Tenant),
		Summary: UnusedGroupReportSummaryBody{
			Total:                    report.Summary.Total,
			NoActiveMembersCount:     report.Summary.NoActiveMembersCount,
			NoOwnersCount:            report.Summary.NoOwnersCount,
			NoBindingsCount:          report.Summary.NoBindingsCount,
			NoEffectiveBindingsCount: report.Summary.NoEffectiveBindingsCount,
			SyncErrorCount:           report.Summary.SyncErrorCount,
			StaleCount:               report.Summary.StaleCount,
			LocalSourceCount:         report.Summary.LocalSourceCount,
			SCIMSourceCount:          report.Summary.SCIMSourceCount,
			ProviderClaimSourceCount: report.Summary.ProviderClaimSourceCount,
			SystemSourceCount:        report.Summary.SystemSourceCount,
		},
		Items: make([]UnusedGroupReportItemBody, 0, len(report.Items)),
	}
	for _, item := range report.Items {
		body.Items = append(body.Items, UnusedGroupReportItemBody{
			GroupPublicID:         item.GroupPublicID,
			Name:                  item.Name,
			DisplayName:           item.DisplayName,
			GroupType:             item.GroupType,
			Source:                item.Source,
			Reasons:               item.Reasons,
			ActiveMemberCount:     item.ActiveMemberCount,
			MemberCount:           item.MemberCount,
			ActiveOwnerCount:      item.ActiveOwnerCount,
			OwnerCount:            item.OwnerCount,
			BindingCount:          item.BindingCount,
			EffectiveBindingCount: item.EffectiveBindingCount,
			SyncErrorCount:        item.SyncErrorCount,
			ExpiredBindingCount:   item.ExpiredBindingCount,
			LastActivityAt:        item.LastActivityAt,
			CreatedAt:             item.CreatedAt,
			UpdatedAt:             item.UpdatedAt,
		})
	}
	return body
}

func toAccessReviewReportBody(report service.AccessReviewReport) AccessReviewReportBody {
	body := AccessReviewReportBody{
		Tenant: toEffectivePermissionTenantBody(report.Tenant),
		Summary: AccessReviewReportSummaryBody{
			Total:                         report.Summary.Total,
			SensitivePermissionItemCount:  report.Summary.SensitivePermissionItemCount,
			UnusedGroupItemCount:          report.Summary.UnusedGroupItemCount,
			HighPriorityCount:             report.Summary.HighPriorityCount,
			MediumPriorityCount:           report.Summary.MediumPriorityCount,
			UserSubjectCount:              report.Summary.UserSubjectCount,
			GroupSubjectCount:             report.Summary.GroupSubjectCount,
			DirectSensitivePrincipalCount: report.Summary.DirectSensitivePrincipalCount,
		},
		Items: make([]AccessReviewReportItemBody, 0, len(report.Items)),
	}
	for _, item := range report.Items {
		body.Items = append(body.Items, AccessReviewReportItemBody{
			ReviewKind:       item.ReviewKind,
			Priority:         item.Priority,
			SubjectType:      item.SubjectType,
			SubjectPublicID:  item.SubjectPublicID,
			SubjectName:      item.SubjectName,
			SubjectEmail:     item.SubjectEmail,
			Finding:          item.Finding,
			Recommendation:   item.Recommendation,
			PermissionKind:   item.PermissionKind,
			RoleCode:         item.RoleCode,
			Action:           item.Action,
			ResourceType:     item.ResourceType,
			ResourcePublicID: item.ResourcePublicID,
			ResourceName:     item.ResourceName,
			GroupPublicID:    item.GroupPublicID,
			GroupName:        item.GroupName,
			BindingPublicID:  item.BindingPublicID,
			Reasons:          item.Reasons,
			LastActivityAt:   item.LastActivityAt,
			CreatedAt:        item.CreatedAt,
			UpdatedAt:        item.UpdatedAt,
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

func toSensitivePermissionReportHTTPError(err error) error {
	switch {
	case errors.Is(err, service.ErrEffectivePermissionNotFound):
		return huma.Error404NotFound("tenant not found")
	case errors.Is(err, service.ErrEffectivePermissionInvalidInput):
		return huma.Error400BadRequest("invalid sensitive permission report request")
	default:
		return huma.Error500InternalServerError("sensitive permission report failed")
	}
}

func toUnusedGroupReportHTTPError(err error) error {
	switch {
	case errors.Is(err, service.ErrEffectivePermissionNotFound):
		return huma.Error404NotFound("tenant not found")
	case errors.Is(err, service.ErrEffectivePermissionInvalidInput):
		return huma.Error400BadRequest("invalid unused group report request")
	default:
		return huma.Error500InternalServerError("unused group report failed")
	}
}

func toAccessReviewReportHTTPError(err error) error {
	switch {
	case errors.Is(err, service.ErrEffectivePermissionNotFound):
		return huma.Error404NotFound("tenant not found")
	case errors.Is(err, service.ErrEffectivePermissionInvalidInput):
		return huma.Error400BadRequest("invalid access review report request")
	default:
		return huma.Error500InternalServerError("access review report failed")
	}
}
