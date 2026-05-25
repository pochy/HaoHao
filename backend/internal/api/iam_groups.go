package api

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"example.com/haohao/backend/internal/service"

	"github.com/danielgtaylor/huma/v2"
)

type IAMGroupBody struct {
	PublicID        string               `json:"publicId" format:"uuid"`
	TenantID        *int64               `json:"tenantId,omitempty"`
	ScopeType       string               `json:"scopeType" enum:"platform,tenant"`
	GroupType       string               `json:"groupType" enum:"org,access,collaboration,enforcement,system"`
	Name            string               `json:"name"`
	DisplayName     string               `json:"displayName"`
	Description     string               `json:"description"`
	Source          string               `json:"source"`
	ExternalID      string               `json:"externalId,omitempty"`
	Status          string               `json:"status"`
	CreatedByUserID *int64               `json:"createdByUserId,omitempty"`
	CreatedAt       time.Time            `json:"createdAt" format:"date-time"`
	UpdatedAt       time.Time            `json:"updatedAt" format:"date-time"`
	Members         []IAMGroupMemberBody `json:"members,omitempty"`
	Owners          []IAMGroupMemberBody `json:"owners,omitempty"`
}

type IAMGroupMemberBody struct {
	UserPublicID  string     `json:"userPublicId" format:"uuid"`
	Email         string     `json:"email"`
	DisplayName   string     `json:"displayName"`
	AddedByUserID *int64     `json:"addedByUserId,omitempty"`
	ExpiresAt     *time.Time `json:"expiresAt,omitempty" format:"date-time"`
	CreatedAt     time.Time  `json:"createdAt" format:"date-time"`
}

type IAMGroupListOutput struct {
	Body struct {
		Items []IAMGroupBody `json:"items"`
	}
}

type IAMGroupOutput struct {
	Body IAMGroupBody
}

type IAMGroupPrincipalListOutput struct {
	Body struct {
		Items []IAMGroupMemberBody `json:"items"`
	}
}

type IAMGroupPrincipalOutput struct {
	Body IAMGroupMemberBody
}

type IAMGroupJoinRequestBody struct {
	PublicID              string     `json:"publicId" format:"uuid"`
	TenantID              int64      `json:"tenantId"`
	GroupPublicID         string     `json:"groupPublicId" format:"uuid"`
	GroupName             string     `json:"groupName"`
	GroupDisplayName      string     `json:"groupDisplayName"`
	RequesterUserPublicID string     `json:"requesterUserPublicId" format:"uuid"`
	RequesterEmail        string     `json:"requesterEmail"`
	RequesterDisplayName  string     `json:"requesterDisplayName"`
	Reason                string     `json:"reason"`
	RequestedExpiresAt    *time.Time `json:"requestedExpiresAt,omitempty" format:"date-time"`
	Status                string     `json:"status" enum:"pending,approved,rejected,cancelled"`
	DecidedByUserID       *int64     `json:"decidedByUserId,omitempty"`
	DecidedAt             *time.Time `json:"decidedAt,omitempty" format:"date-time"`
	DecisionNote          string     `json:"decisionNote,omitempty"`
	CreatedAt             time.Time  `json:"createdAt" format:"date-time"`
	UpdatedAt             time.Time  `json:"updatedAt" format:"date-time"`
}

type IAMGroupJoinRequestListOutput struct {
	Body struct {
		Items []IAMGroupJoinRequestBody `json:"items"`
	}
}

type IAMGroupJoinRequestOutput struct {
	Body IAMGroupJoinRequestBody
}

type IAMGroupBindingBody struct {
	PublicID               string                      `json:"publicId" format:"uuid"`
	ScopeType              string                      `json:"scopeType" enum:"tenant"`
	ScopeTenantID          int64                       `json:"scopeTenantId"`
	ScopeTenantSlug        string                      `json:"scopeTenantSlug,omitempty"`
	ScopeTenantDisplayName string                      `json:"scopeTenantDisplayName,omitempty"`
	RoleCode               string                      `json:"roleCode"`
	Status                 string                      `json:"status"`
	ExpiresAt              *time.Time                  `json:"expiresAt,omitempty" format:"date-time"`
	Conditions             service.IAMPolicyConditions `json:"conditions,omitempty"`
	CreatedByUserID        *int64                      `json:"createdByUserId,omitempty"`
	RevokedByUserID        *int64                      `json:"revokedByUserId,omitempty"`
	RevokedAt              *time.Time                  `json:"revokedAt,omitempty" format:"date-time"`
	CreatedAt              time.Time                   `json:"createdAt" format:"date-time"`
	UpdatedAt              time.Time                   `json:"updatedAt" format:"date-time"`
}

type IAMGroupBindingListOutput struct {
	Body struct {
		Items []IAMGroupBindingBody `json:"items"`
	}
}

type IAMGroupTenantPolicyBody struct {
	PublicID          string     `json:"publicId" format:"uuid"`
	TenantID          int64      `json:"tenantId"`
	TenantSlug        string     `json:"tenantSlug"`
	TenantDisplayName string     `json:"tenantDisplayName"`
	Status            string     `json:"status" enum:"active,revoked"`
	CreatedByUserID   *int64     `json:"createdByUserId,omitempty"`
	RevokedByUserID   *int64     `json:"revokedByUserId,omitempty"`
	RevokedAt         *time.Time `json:"revokedAt,omitempty" format:"date-time"`
	CreatedAt         time.Time  `json:"createdAt" format:"date-time"`
	UpdatedAt         time.Time  `json:"updatedAt" format:"date-time"`
}

type IAMGroupTenantPolicyListOutput struct {
	Body struct {
		Items []IAMGroupTenantPolicyBody `json:"items"`
	}
}

type IAMGroupDriveBindingBody struct {
	PublicID               string                      `json:"publicId" format:"uuid"`
	ScopeType              string                      `json:"scopeType" enum:"drive_workspace,drive_folder,drive_file"`
	ScopeTenantID          int64                       `json:"scopeTenantId"`
	ScopeTenantSlug        string                      `json:"scopeTenantSlug,omitempty"`
	ScopeTenantDisplayName string                      `json:"scopeTenantDisplayName,omitempty"`
	ResourcePublicID       string                      `json:"resourcePublicId" format:"uuid"`
	ResourceName           string                      `json:"resourceName,omitempty"`
	RoleCode               string                      `json:"roleCode" enum:"owner,editor,viewer"`
	Status                 string                      `json:"status" enum:"pending_sync,active,revoked"`
	ExpiresAt              *time.Time                  `json:"expiresAt,omitempty" format:"date-time"`
	Conditions             service.IAMPolicyConditions `json:"conditions,omitempty"`
	SyncError              string                      `json:"syncError,omitempty"`
	SyncedAt               *time.Time                  `json:"syncedAt,omitempty" format:"date-time"`
	CreatedByUserID        *int64                      `json:"createdByUserId,omitempty"`
	RevokedByUserID        *int64                      `json:"revokedByUserId,omitempty"`
	RevokedAt              *time.Time                  `json:"revokedAt,omitempty" format:"date-time"`
	CreatedAt              time.Time                   `json:"createdAt" format:"date-time"`
	UpdatedAt              time.Time                   `json:"updatedAt" format:"date-time"`
}

type IAMGroupDriveBindingListOutput struct {
	Body struct {
		Items []IAMGroupDriveBindingBody `json:"items"`
	}
}

type IAMGroupDriveBindingOutput struct {
	Body IAMGroupDriveBindingBody
}

type IAMGroupDataAccessBindingBody struct {
	PublicID               string                      `json:"publicId" format:"uuid"`
	ScopeType              string                      `json:"scopeType" enum:"data_scope,dataset,work_table,data_pipeline"`
	ScopeTenantID          int64                       `json:"scopeTenantId"`
	ScopeTenantSlug        string                      `json:"scopeTenantSlug,omitempty"`
	ScopeTenantDisplayName string                      `json:"scopeTenantDisplayName,omitempty"`
	ResourcePublicID       string                      `json:"resourcePublicId,omitempty" format:"uuid"`
	ResourceName           string                      `json:"resourceName,omitempty"`
	RoleCode               string                      `json:"roleCode" enum:"can_view,can_query,can_export,can_run,can_manage_permissions,can_create_dataset,can_create_work_table,can_create_pipeline"`
	Status                 string                      `json:"status" enum:"pending_sync,active,revoked"`
	ExpiresAt              *time.Time                  `json:"expiresAt,omitempty" format:"date-time"`
	Conditions             service.IAMPolicyConditions `json:"conditions,omitempty"`
	SyncError              string                      `json:"syncError,omitempty"`
	SyncedAt               *time.Time                  `json:"syncedAt,omitempty" format:"date-time"`
	CreatedByUserID        *int64                      `json:"createdByUserId,omitempty"`
	RevokedByUserID        *int64                      `json:"revokedByUserId,omitempty"`
	RevokedAt              *time.Time                  `json:"revokedAt,omitempty" format:"date-time"`
	CreatedAt              time.Time                   `json:"createdAt" format:"date-time"`
	UpdatedAt              time.Time                   `json:"updatedAt" format:"date-time"`
}

type IAMGroupDataAccessBindingListOutput struct {
	Body struct {
		Items []IAMGroupDataAccessBindingBody `json:"items"`
	}
}

type IAMGroupDataAccessBindingOutput struct {
	Body IAMGroupDataAccessBindingBody
}

type IAMGroupNoContentOutput struct{}

type IAMGroupCreateBody struct {
	GroupType   string `json:"groupType" enum:"org,access,collaboration,enforcement"`
	Name        string `json:"name" maxLength:"160"`
	DisplayName string `json:"displayName,omitempty" maxLength:"200"`
	Description string `json:"description,omitempty" maxLength:"2000"`
}

type IAMGroupUpdateBody struct {
	GroupType   string `json:"groupType" enum:"org,access,collaboration,enforcement"`
	Name        string `json:"name" maxLength:"160"`
	DisplayName string `json:"displayName,omitempty" maxLength:"200"`
	Description string `json:"description,omitempty" maxLength:"2000"`
}

type IAMGroupPrincipalWriteBody struct {
	UserPublicID string     `json:"userPublicId" format:"uuid"`
	ExpiresAt    *time.Time `json:"expiresAt,omitempty" format:"date-time"`
}

type IAMGroupPrincipalExpiryBody struct {
	ExpiresAt *time.Time `json:"expiresAt,omitempty" format:"date-time"`
}

type IAMGroupJoinRequestCreateBody struct {
	Reason             string     `json:"reason,omitempty" maxLength:"2000"`
	RequestedExpiresAt *time.Time `json:"requestedExpiresAt,omitempty" format:"date-time"`
}

type IAMGroupJoinRequestDecisionBody struct {
	DecisionNote string `json:"decisionNote,omitempty" maxLength:"2000"`
}

type IAMGroupBindingWriteBody struct {
	RoleCode   string                       `json:"roleCode"`
	ExpiresAt  *time.Time                   `json:"expiresAt,omitempty" format:"date-time"`
	Conditions *service.IAMPolicyConditions `json:"conditions,omitempty"`
}

type PlatformIAMGroupBindingReplaceBody struct {
	TenantSlug string                     `json:"tenantSlug"`
	Items      []IAMGroupBindingWriteBody `json:"items"`
}

type PlatformIAMGroupTenantPolicyReplaceBody struct {
	TenantSlugs []string `json:"tenantSlugs"`
}

type TenantIAMGroupBindingReplaceBody struct {
	Items []IAMGroupBindingWriteBody `json:"items"`
}

type IAMGroupDriveBindingCreateBody struct {
	ScopeType        string                       `json:"scopeType" enum:"drive_workspace,drive_folder,drive_file"`
	ResourcePublicID string                       `json:"resourcePublicId" format:"uuid"`
	RoleCode         string                       `json:"roleCode" enum:"owner,editor,viewer"`
	ExpiresAt        *time.Time                   `json:"expiresAt,omitempty" format:"date-time"`
	Conditions       *service.IAMPolicyConditions `json:"conditions,omitempty"`
}

type PlatformIAMGroupDriveBindingCreateBody struct {
	TenantSlug string `json:"tenantSlug"`
	IAMGroupDriveBindingCreateBody
}

type IAMGroupDataAccessBindingCreateBody struct {
	ScopeType        string                       `json:"scopeType" enum:"data_scope,dataset,work_table,data_pipeline"`
	ResourcePublicID string                       `json:"resourcePublicId,omitempty" format:"uuid"`
	RoleCode         string                       `json:"roleCode" enum:"can_view,can_query,can_export,can_run,can_manage,can_manage_permissions,can_create_dataset,can_create_work_table,can_create_pipeline"`
	ExpiresAt        *time.Time                   `json:"expiresAt,omitempty" format:"date-time"`
	Conditions       *service.IAMPolicyConditions `json:"conditions,omitempty"`
}

type PlatformIAMGroupDataAccessBindingCreateBody struct {
	TenantSlug string `json:"tenantSlug"`
	IAMGroupDataAccessBindingCreateBody
}

type ListPlatformIAMGroupsInput struct {
	SessionCookie http.Cookie `cookie:"SESSION_ID"`
	Limit         int32       `query:"limit" minimum:"1" maximum:"200" default:"100"`
}

type CreatePlatformIAMGroupInput struct {
	SessionCookie http.Cookie `cookie:"SESSION_ID"`
	CSRFToken     string      `header:"X-CSRF-Token" required:"true"`
	Body          IAMGroupCreateBody
}

type PlatformIAMGroupInput struct {
	SessionCookie http.Cookie `cookie:"SESSION_ID"`
	GroupPublicID string      `path:"groupPublicId" format:"uuid"`
}

type UpdatePlatformIAMGroupInput struct {
	SessionCookie http.Cookie `cookie:"SESSION_ID"`
	CSRFToken     string      `header:"X-CSRF-Token" required:"true"`
	GroupPublicID string      `path:"groupPublicId" format:"uuid"`
	Body          IAMGroupUpdateBody
}

type ArchivePlatformIAMGroupInput struct {
	SessionCookie http.Cookie `cookie:"SESSION_ID"`
	CSRFToken     string      `header:"X-CSRF-Token" required:"true"`
	GroupPublicID string      `path:"groupPublicId" format:"uuid"`
}

type PlatformIAMGroupPrincipalCreateInput struct {
	SessionCookie http.Cookie `cookie:"SESSION_ID"`
	CSRFToken     string      `header:"X-CSRF-Token" required:"true"`
	GroupPublicID string      `path:"groupPublicId" format:"uuid"`
	Body          IAMGroupPrincipalWriteBody
}

type PlatformIAMGroupPrincipalDeleteInput struct {
	SessionCookie http.Cookie `cookie:"SESSION_ID"`
	CSRFToken     string      `header:"X-CSRF-Token" required:"true"`
	GroupPublicID string      `path:"groupPublicId" format:"uuid"`
	UserPublicID  string      `path:"userPublicId" format:"uuid"`
}

type PlatformIAMGroupPrincipalUpdateInput struct {
	SessionCookie http.Cookie `cookie:"SESSION_ID"`
	CSRFToken     string      `header:"X-CSRF-Token" required:"true"`
	GroupPublicID string      `path:"groupPublicId" format:"uuid"`
	UserPublicID  string      `path:"userPublicId" format:"uuid"`
	Body          IAMGroupPrincipalExpiryBody
}

type ReplacePlatformIAMGroupBindingsInput struct {
	SessionCookie http.Cookie `cookie:"SESSION_ID"`
	CSRFToken     string      `header:"X-CSRF-Token" required:"true"`
	GroupPublicID string      `path:"groupPublicId" format:"uuid"`
	Body          PlatformIAMGroupBindingReplaceBody
}

type DeletePlatformIAMGroupBindingInput struct {
	SessionCookie   http.Cookie `cookie:"SESSION_ID"`
	CSRFToken       string      `header:"X-CSRF-Token" required:"true"`
	GroupPublicID   string      `path:"groupPublicId" format:"uuid"`
	BindingPublicID string      `path:"bindingPublicId" format:"uuid"`
}

type ReplacePlatformIAMGroupTenantPoliciesInput struct {
	SessionCookie http.Cookie `cookie:"SESSION_ID"`
	CSRFToken     string      `header:"X-CSRF-Token" required:"true"`
	GroupPublicID string      `path:"groupPublicId" format:"uuid"`
	Body          PlatformIAMGroupTenantPolicyReplaceBody
}

type CreatePlatformIAMGroupDriveBindingInput struct {
	SessionCookie http.Cookie `cookie:"SESSION_ID"`
	CSRFToken     string      `header:"X-CSRF-Token" required:"true"`
	GroupPublicID string      `path:"groupPublicId" format:"uuid"`
	Body          PlatformIAMGroupDriveBindingCreateBody
}

type DeletePlatformIAMGroupDriveBindingInput struct {
	SessionCookie   http.Cookie `cookie:"SESSION_ID"`
	CSRFToken       string      `header:"X-CSRF-Token" required:"true"`
	GroupPublicID   string      `path:"groupPublicId" format:"uuid"`
	BindingPublicID string      `path:"bindingPublicId" format:"uuid"`
}

type CreatePlatformIAMGroupDataAccessBindingInput struct {
	SessionCookie http.Cookie `cookie:"SESSION_ID"`
	CSRFToken     string      `header:"X-CSRF-Token" required:"true"`
	GroupPublicID string      `path:"groupPublicId" format:"uuid"`
	Body          PlatformIAMGroupDataAccessBindingCreateBody
}

type DeletePlatformIAMGroupDataAccessBindingInput struct {
	SessionCookie   http.Cookie `cookie:"SESSION_ID"`
	CSRFToken       string      `header:"X-CSRF-Token" required:"true"`
	GroupPublicID   string      `path:"groupPublicId" format:"uuid"`
	BindingPublicID string      `path:"bindingPublicId" format:"uuid"`
}

type ListTenantIAMGroupsInput struct {
	SessionCookie http.Cookie `cookie:"SESSION_ID"`
	TenantSlug    string      `path:"tenantSlug"`
	Limit         int32       `query:"limit" minimum:"1" maximum:"200" default:"100"`
}

type CreateTenantIAMGroupInput struct {
	SessionCookie http.Cookie `cookie:"SESSION_ID"`
	CSRFToken     string      `header:"X-CSRF-Token" required:"true"`
	TenantSlug    string      `path:"tenantSlug"`
	Body          IAMGroupCreateBody
}

type TenantIAMGroupInput struct {
	SessionCookie http.Cookie `cookie:"SESSION_ID"`
	TenantSlug    string      `path:"tenantSlug"`
	GroupPublicID string      `path:"groupPublicId" format:"uuid"`
}

type UpdateTenantIAMGroupInput struct {
	SessionCookie http.Cookie `cookie:"SESSION_ID"`
	CSRFToken     string      `header:"X-CSRF-Token" required:"true"`
	TenantSlug    string      `path:"tenantSlug"`
	GroupPublicID string      `path:"groupPublicId" format:"uuid"`
	Body          IAMGroupUpdateBody
}

type ArchiveTenantIAMGroupInput struct {
	SessionCookie http.Cookie `cookie:"SESSION_ID"`
	CSRFToken     string      `header:"X-CSRF-Token" required:"true"`
	TenantSlug    string      `path:"tenantSlug"`
	GroupPublicID string      `path:"groupPublicId" format:"uuid"`
}

type TenantIAMGroupPrincipalCreateInput struct {
	SessionCookie http.Cookie `cookie:"SESSION_ID"`
	CSRFToken     string      `header:"X-CSRF-Token" required:"true"`
	TenantSlug    string      `path:"tenantSlug"`
	GroupPublicID string      `path:"groupPublicId" format:"uuid"`
	Body          IAMGroupPrincipalWriteBody
}

type TenantIAMGroupPrincipalDeleteInput struct {
	SessionCookie http.Cookie `cookie:"SESSION_ID"`
	CSRFToken     string      `header:"X-CSRF-Token" required:"true"`
	TenantSlug    string      `path:"tenantSlug"`
	GroupPublicID string      `path:"groupPublicId" format:"uuid"`
	UserPublicID  string      `path:"userPublicId" format:"uuid"`
}

type TenantIAMGroupPrincipalUpdateInput struct {
	SessionCookie http.Cookie `cookie:"SESSION_ID"`
	CSRFToken     string      `header:"X-CSRF-Token" required:"true"`
	TenantSlug    string      `path:"tenantSlug"`
	GroupPublicID string      `path:"groupPublicId" format:"uuid"`
	UserPublicID  string      `path:"userPublicId" format:"uuid"`
	Body          IAMGroupPrincipalExpiryBody
}

type CreateTenantIAMGroupJoinRequestInput struct {
	SessionCookie http.Cookie `cookie:"SESSION_ID"`
	CSRFToken     string      `header:"X-CSRF-Token" required:"true"`
	TenantSlug    string      `path:"tenantSlug"`
	GroupPublicID string      `path:"groupPublicId" format:"uuid"`
	Body          IAMGroupJoinRequestCreateBody
}

type ListMyTenantIAMGroupJoinRequestsInput struct {
	SessionCookie http.Cookie `cookie:"SESSION_ID"`
	TenantSlug    string      `path:"tenantSlug"`
	Status        string      `query:"status" enum:"pending,approved,rejected,cancelled,all" default:"all"`
	Limit         int32       `query:"limit" minimum:"1" maximum:"200" default:"100"`
}

type CancelTenantIAMGroupJoinRequestInput struct {
	SessionCookie   http.Cookie `cookie:"SESSION_ID"`
	CSRFToken       string      `header:"X-CSRF-Token" required:"true"`
	TenantSlug      string      `path:"tenantSlug"`
	GroupPublicID   string      `path:"groupPublicId" format:"uuid"`
	RequestPublicID string      `path:"requestPublicId" format:"uuid"`
}

type ListTenantIAMGroupJoinRequestsInput struct {
	SessionCookie http.Cookie `cookie:"SESSION_ID"`
	TenantSlug    string      `path:"tenantSlug"`
	GroupPublicID string      `path:"groupPublicId" format:"uuid"`
	Status        string      `query:"status" enum:"pending,approved,rejected,cancelled,all" default:"pending"`
	Limit         int32       `query:"limit" minimum:"1" maximum:"200" default:"100"`
}

type DecideTenantIAMGroupJoinRequestInput struct {
	SessionCookie   http.Cookie `cookie:"SESSION_ID"`
	CSRFToken       string      `header:"X-CSRF-Token" required:"true"`
	TenantSlug      string      `path:"tenantSlug"`
	GroupPublicID   string      `path:"groupPublicId" format:"uuid"`
	RequestPublicID string      `path:"requestPublicId" format:"uuid"`
	Body            IAMGroupJoinRequestDecisionBody
}

type ReplaceTenantIAMGroupBindingsInput struct {
	SessionCookie http.Cookie `cookie:"SESSION_ID"`
	CSRFToken     string      `header:"X-CSRF-Token" required:"true"`
	TenantSlug    string      `path:"tenantSlug"`
	GroupPublicID string      `path:"groupPublicId" format:"uuid"`
	Body          TenantIAMGroupBindingReplaceBody
}

type DeleteTenantIAMGroupBindingInput struct {
	SessionCookie   http.Cookie `cookie:"SESSION_ID"`
	CSRFToken       string      `header:"X-CSRF-Token" required:"true"`
	TenantSlug      string      `path:"tenantSlug"`
	GroupPublicID   string      `path:"groupPublicId" format:"uuid"`
	BindingPublicID string      `path:"bindingPublicId" format:"uuid"`
}

type CreateTenantIAMGroupDriveBindingInput struct {
	SessionCookie http.Cookie `cookie:"SESSION_ID"`
	CSRFToken     string      `header:"X-CSRF-Token" required:"true"`
	TenantSlug    string      `path:"tenantSlug"`
	GroupPublicID string      `path:"groupPublicId" format:"uuid"`
	Body          IAMGroupDriveBindingCreateBody
}

type DeleteTenantIAMGroupDriveBindingInput struct {
	SessionCookie   http.Cookie `cookie:"SESSION_ID"`
	CSRFToken       string      `header:"X-CSRF-Token" required:"true"`
	TenantSlug      string      `path:"tenantSlug"`
	GroupPublicID   string      `path:"groupPublicId" format:"uuid"`
	BindingPublicID string      `path:"bindingPublicId" format:"uuid"`
}

type CreateTenantIAMGroupDataAccessBindingInput struct {
	SessionCookie http.Cookie `cookie:"SESSION_ID"`
	CSRFToken     string      `header:"X-CSRF-Token" required:"true"`
	TenantSlug    string      `path:"tenantSlug"`
	GroupPublicID string      `path:"groupPublicId" format:"uuid"`
	Body          IAMGroupDataAccessBindingCreateBody
}

type DeleteTenantIAMGroupDataAccessBindingInput struct {
	SessionCookie   http.Cookie `cookie:"SESSION_ID"`
	CSRFToken       string      `header:"X-CSRF-Token" required:"true"`
	TenantSlug      string      `path:"tenantSlug"`
	GroupPublicID   string      `path:"groupPublicId" format:"uuid"`
	BindingPublicID string      `path:"bindingPublicId" format:"uuid"`
}

func registerIAMGroupRoutes(api huma.API, deps Dependencies) {
	registerPlatformIAMGroupRoutes(api, deps)
	registerTenantIAMGroupRoutes(api, deps)
}

func registerPlatformIAMGroupRoutes(api huma.API, deps Dependencies) {
	huma.Register(api, huma.Operation{OperationID: "listPlatformIAMGroups", Method: http.MethodGet, Path: "/api/v1/admin/iam/groups", Tags: []string{DocTagTenantAdministration}, Security: []map[string][]string{{"cookieAuth": {}}}}, func(ctx context.Context, input *ListPlatformIAMGroupsInput) (*IAMGroupListOutput, error) {
		if _, err := requirePlatformIAMGroupAdmin(ctx, deps, input.SessionCookie.Value, ""); err != nil {
			return nil, err
		}
		groups, err := deps.IAMGroupService.ListPlatformGroups(ctx, input.Limit)
		if err != nil {
			return nil, toIAMGroupHTTPError(ctx, deps, err)
		}
		out := &IAMGroupListOutput{}
		out.Body.Items = iamGroupBodies(groups)
		return out, nil
	})

	huma.Register(api, huma.Operation{OperationID: "createPlatformIAMGroup", Method: http.MethodPost, Path: "/api/v1/admin/iam/groups", Tags: []string{DocTagTenantAdministration}, Security: []map[string][]string{{"cookieAuth": {}}}}, func(ctx context.Context, input *CreatePlatformIAMGroupInput) (*IAMGroupOutput, error) {
		current, err := requirePlatformIAMGroupAdmin(ctx, deps, input.SessionCookie.Value, input.CSRFToken)
		if err != nil {
			return nil, err
		}
		group, err := deps.IAMGroupService.CreateGroup(ctx, current.User.ID, platformIAMGroupInput(input.Body), sessionAuditContext(ctx, current, nil))
		if err != nil {
			return nil, toIAMGroupHTTPError(ctx, deps, err)
		}
		return &IAMGroupOutput{Body: toIAMGroupBody(group, nil, nil)}, nil
	})

	huma.Register(api, huma.Operation{OperationID: "getPlatformIAMGroup", Method: http.MethodGet, Path: "/api/v1/admin/iam/groups/{groupPublicId}", Tags: []string{DocTagTenantAdministration}, Security: []map[string][]string{{"cookieAuth": {}}}}, func(ctx context.Context, input *PlatformIAMGroupInput) (*IAMGroupOutput, error) {
		if _, err := requirePlatformIAMGroupAdmin(ctx, deps, input.SessionCookie.Value, ""); err != nil {
			return nil, err
		}
		group, members, owners, err := deps.IAMGroupService.GetGroup(ctx, input.GroupPublicID)
		if err != nil {
			return nil, toIAMGroupHTTPError(ctx, deps, err)
		}
		if group.ScopeType != service.IAMGroupScopePlatform {
			return nil, huma.Error404NotFound("iam group not found")
		}
		return &IAMGroupOutput{Body: toIAMGroupBody(group, members, owners)}, nil
	})

	huma.Register(api, huma.Operation{OperationID: "updatePlatformIAMGroup", Method: http.MethodPatch, Path: "/api/v1/admin/iam/groups/{groupPublicId}", Tags: []string{DocTagTenantAdministration}, Security: []map[string][]string{{"cookieAuth": {}}}}, func(ctx context.Context, input *UpdatePlatformIAMGroupInput) (*IAMGroupOutput, error) {
		current, err := requirePlatformIAMGroupAdmin(ctx, deps, input.SessionCookie.Value, input.CSRFToken)
		if err != nil {
			return nil, err
		}
		if err := requirePlatformIAMGroupScope(ctx, deps, input.GroupPublicID); err != nil {
			return nil, err
		}
		group, err := deps.IAMGroupService.UpdateGroup(ctx, current.User.ID, input.GroupPublicID, platformIAMGroupUpdateInput(input.Body), sessionAuditContext(ctx, current, nil))
		if err != nil {
			return nil, toIAMGroupHTTPError(ctx, deps, err)
		}
		return &IAMGroupOutput{Body: toIAMGroupBody(group, nil, nil)}, nil
	})

	huma.Register(api, huma.Operation{OperationID: "archivePlatformIAMGroup", Method: http.MethodDelete, Path: "/api/v1/admin/iam/groups/{groupPublicId}", Tags: []string{DocTagTenantAdministration}, DefaultStatus: http.StatusNoContent, Security: []map[string][]string{{"cookieAuth": {}}}}, func(ctx context.Context, input *ArchivePlatformIAMGroupInput) (*IAMGroupNoContentOutput, error) {
		current, err := requirePlatformIAMGroupAdmin(ctx, deps, input.SessionCookie.Value, input.CSRFToken)
		if err != nil {
			return nil, err
		}
		if err := requirePlatformIAMGroupScope(ctx, deps, input.GroupPublicID); err != nil {
			return nil, err
		}
		if err := deps.IAMGroupService.ArchiveGroup(ctx, current.User.ID, input.GroupPublicID, sessionAuditContext(ctx, current, nil)); err != nil {
			return nil, toIAMGroupHTTPError(ctx, deps, err)
		}
		return &IAMGroupNoContentOutput{}, nil
	})

	registerPlatformIAMGroupPrincipalRoutes(api, deps)
}

func registerPlatformIAMGroupPrincipalRoutes(api huma.API, deps Dependencies) {
	huma.Register(api, huma.Operation{OperationID: "listPlatformIAMGroupMembers", Method: http.MethodGet, Path: "/api/v1/admin/iam/groups/{groupPublicId}/members", Tags: []string{DocTagTenantAdministration}, Security: []map[string][]string{{"cookieAuth": {}}}}, func(ctx context.Context, input *PlatformIAMGroupInput) (*IAMGroupPrincipalListOutput, error) {
		if _, err := requirePlatformIAMGroupAdmin(ctx, deps, input.SessionCookie.Value, ""); err != nil {
			return nil, err
		}
		group, members, _, err := deps.IAMGroupService.GetGroup(ctx, input.GroupPublicID)
		if err != nil {
			return nil, toIAMGroupHTTPError(ctx, deps, err)
		}
		if group.ScopeType != service.IAMGroupScopePlatform {
			return nil, huma.Error404NotFound("iam group not found")
		}
		return &IAMGroupPrincipalListOutput{Body: struct {
			Items []IAMGroupMemberBody `json:"items"`
		}{Items: iamGroupPrincipalBodies(members)}}, nil
	})

	huma.Register(api, huma.Operation{OperationID: "addPlatformIAMGroupMember", Method: http.MethodPost, Path: "/api/v1/admin/iam/groups/{groupPublicId}/members", Tags: []string{DocTagTenantAdministration}, DefaultStatus: http.StatusNoContent, Security: []map[string][]string{{"cookieAuth": {}}}}, func(ctx context.Context, input *PlatformIAMGroupPrincipalCreateInput) (*IAMGroupNoContentOutput, error) {
		current, err := requirePlatformIAMGroupMemberManager(ctx, deps, input.SessionCookie.Value, input.CSRFToken, input.GroupPublicID)
		if err != nil {
			return nil, err
		}
		if err := deps.IAMGroupService.AddMember(ctx, current.User.ID, input.GroupPublicID, input.Body.UserPublicID, input.Body.ExpiresAt, sessionAuditContext(ctx, current, nil)); err != nil {
			return nil, toIAMGroupHTTPError(ctx, deps, err)
		}
		return &IAMGroupNoContentOutput{}, nil
	})

	huma.Register(api, huma.Operation{OperationID: "updatePlatformIAMGroupMemberExpiry", Method: http.MethodPatch, Path: "/api/v1/admin/iam/groups/{groupPublicId}/members/{userPublicId}", Tags: []string{DocTagTenantAdministration}, Security: []map[string][]string{{"cookieAuth": {}}}}, func(ctx context.Context, input *PlatformIAMGroupPrincipalUpdateInput) (*IAMGroupPrincipalOutput, error) {
		current, err := requirePlatformIAMGroupMemberManager(ctx, deps, input.SessionCookie.Value, input.CSRFToken, input.GroupPublicID)
		if err != nil {
			return nil, err
		}
		member, err := deps.IAMGroupService.UpdateMemberExpiry(ctx, current.User.ID, input.GroupPublicID, input.UserPublicID, input.Body.ExpiresAt, sessionAuditContext(ctx, current, nil))
		if err != nil {
			return nil, toIAMGroupHTTPError(ctx, deps, err)
		}
		return &IAMGroupPrincipalOutput{Body: iamGroupPrincipalBody(member)}, nil
	})

	huma.Register(api, huma.Operation{OperationID: "removePlatformIAMGroupMember", Method: http.MethodDelete, Path: "/api/v1/admin/iam/groups/{groupPublicId}/members/{userPublicId}", Tags: []string{DocTagTenantAdministration}, DefaultStatus: http.StatusNoContent, Security: []map[string][]string{{"cookieAuth": {}}}}, func(ctx context.Context, input *PlatformIAMGroupPrincipalDeleteInput) (*IAMGroupNoContentOutput, error) {
		current, err := requirePlatformIAMGroupMemberManager(ctx, deps, input.SessionCookie.Value, input.CSRFToken, input.GroupPublicID)
		if err != nil {
			return nil, err
		}
		if err := deps.IAMGroupService.RemoveMember(ctx, current.User.ID, input.GroupPublicID, input.UserPublicID, sessionAuditContext(ctx, current, nil)); err != nil {
			return nil, toIAMGroupHTTPError(ctx, deps, err)
		}
		return &IAMGroupNoContentOutput{}, nil
	})

	registerPlatformIAMGroupOwnerRoutes(api, deps)
}

func registerPlatformIAMGroupOwnerRoutes(api huma.API, deps Dependencies) {
	huma.Register(api, huma.Operation{OperationID: "listPlatformIAMGroupOwners", Method: http.MethodGet, Path: "/api/v1/admin/iam/groups/{groupPublicId}/owners", Tags: []string{DocTagTenantAdministration}, Security: []map[string][]string{{"cookieAuth": {}}}}, func(ctx context.Context, input *PlatformIAMGroupInput) (*IAMGroupPrincipalListOutput, error) {
		if _, err := requirePlatformIAMGroupAdmin(ctx, deps, input.SessionCookie.Value, ""); err != nil {
			return nil, err
		}
		group, _, owners, err := deps.IAMGroupService.GetGroup(ctx, input.GroupPublicID)
		if err != nil {
			return nil, toIAMGroupHTTPError(ctx, deps, err)
		}
		if group.ScopeType != service.IAMGroupScopePlatform {
			return nil, huma.Error404NotFound("iam group not found")
		}
		return &IAMGroupPrincipalListOutput{Body: struct {
			Items []IAMGroupMemberBody `json:"items"`
		}{Items: iamGroupPrincipalBodies(owners)}}, nil
	})

	huma.Register(api, huma.Operation{OperationID: "addPlatformIAMGroupOwner", Method: http.MethodPost, Path: "/api/v1/admin/iam/groups/{groupPublicId}/owners", Tags: []string{DocTagTenantAdministration}, DefaultStatus: http.StatusNoContent, Security: []map[string][]string{{"cookieAuth": {}}}}, func(ctx context.Context, input *PlatformIAMGroupPrincipalCreateInput) (*IAMGroupNoContentOutput, error) {
		current, err := requirePlatformIAMGroupAdmin(ctx, deps, input.SessionCookie.Value, input.CSRFToken)
		if err != nil {
			return nil, err
		}
		if err := requirePlatformIAMGroupScope(ctx, deps, input.GroupPublicID); err != nil {
			return nil, err
		}
		if err := deps.IAMGroupService.AddOwner(ctx, current.User.ID, input.GroupPublicID, input.Body.UserPublicID, sessionAuditContext(ctx, current, nil)); err != nil {
			return nil, toIAMGroupHTTPError(ctx, deps, err)
		}
		return &IAMGroupNoContentOutput{}, nil
	})

	huma.Register(api, huma.Operation{OperationID: "removePlatformIAMGroupOwner", Method: http.MethodDelete, Path: "/api/v1/admin/iam/groups/{groupPublicId}/owners/{userPublicId}", Tags: []string{DocTagTenantAdministration}, DefaultStatus: http.StatusNoContent, Security: []map[string][]string{{"cookieAuth": {}}}}, func(ctx context.Context, input *PlatformIAMGroupPrincipalDeleteInput) (*IAMGroupNoContentOutput, error) {
		current, err := requirePlatformIAMGroupAdmin(ctx, deps, input.SessionCookie.Value, input.CSRFToken)
		if err != nil {
			return nil, err
		}
		if err := requirePlatformIAMGroupScope(ctx, deps, input.GroupPublicID); err != nil {
			return nil, err
		}
		if err := deps.IAMGroupService.RemoveOwner(ctx, current.User.ID, input.GroupPublicID, input.UserPublicID, sessionAuditContext(ctx, current, nil)); err != nil {
			return nil, toIAMGroupHTTPError(ctx, deps, err)
		}
		return &IAMGroupNoContentOutput{}, nil
	})

	registerPlatformIAMGroupBindingRoutes(api, deps)
}

func registerPlatformIAMGroupBindingRoutes(api huma.API, deps Dependencies) {
	huma.Register(api, huma.Operation{OperationID: "listPlatformIAMGroupBindings", Method: http.MethodGet, Path: "/api/v1/admin/iam/groups/{groupPublicId}/bindings", Tags: []string{DocTagTenantAdministration}, Security: []map[string][]string{{"cookieAuth": {}}}}, func(ctx context.Context, input *PlatformIAMGroupInput) (*IAMGroupBindingListOutput, error) {
		if _, err := requirePlatformIAMGroupAdmin(ctx, deps, input.SessionCookie.Value, ""); err != nil {
			return nil, err
		}
		group, bindings, err := deps.IAMGroupService.ListBindings(ctx, input.GroupPublicID)
		if err != nil {
			return nil, toIAMGroupHTTPError(ctx, deps, err)
		}
		if group.ScopeType != service.IAMGroupScopePlatform {
			return nil, huma.Error404NotFound("iam group not found")
		}
		out := &IAMGroupBindingListOutput{}
		out.Body.Items = iamGroupBindingBodies(bindings)
		return out, nil
	})

	huma.Register(api, huma.Operation{OperationID: "listPlatformIAMGroupTenantPolicies", Method: http.MethodGet, Path: "/api/v1/admin/iam/groups/{groupPublicId}/tenant-policies", Tags: []string{DocTagTenantAdministration}, Security: []map[string][]string{{"cookieAuth": {}}}}, func(ctx context.Context, input *PlatformIAMGroupInput) (*IAMGroupTenantPolicyListOutput, error) {
		if _, err := requirePlatformIAMGroupAdmin(ctx, deps, input.SessionCookie.Value, ""); err != nil {
			return nil, err
		}
		group, policies, err := deps.IAMGroupService.ListSCIMGroupTenantPolicies(ctx, input.GroupPublicID)
		if err != nil {
			return nil, toIAMGroupHTTPError(ctx, deps, err)
		}
		if group.ScopeType != service.IAMGroupScopePlatform {
			return nil, huma.Error404NotFound("iam group not found")
		}
		out := &IAMGroupTenantPolicyListOutput{}
		out.Body.Items = iamGroupTenantPolicyBodies(policies)
		return out, nil
	})

	huma.Register(api, huma.Operation{OperationID: "replacePlatformIAMGroupTenantPolicies", Method: http.MethodPut, Path: "/api/v1/admin/iam/groups/{groupPublicId}/tenant-policies", Tags: []string{DocTagTenantAdministration}, Security: []map[string][]string{{"cookieAuth": {}}}}, func(ctx context.Context, input *ReplacePlatformIAMGroupTenantPoliciesInput) (*IAMGroupTenantPolicyListOutput, error) {
		current, err := requirePlatformIAMGroupAdmin(ctx, deps, input.SessionCookie.Value, input.CSRFToken)
		if err != nil {
			return nil, err
		}
		if err := requirePlatformIAMGroupScope(ctx, deps, input.GroupPublicID); err != nil {
			return nil, err
		}
		tenantIDs, err := tenantIDsForIAMTenantPolicies(ctx, deps, input.Body.TenantSlugs)
		if err != nil {
			return nil, err
		}
		policies, err := deps.IAMGroupService.ReplaceSCIMGroupTenantPolicies(ctx, current.User.ID, input.GroupPublicID, tenantIDs, sessionAuditContext(ctx, current, nil))
		if err != nil {
			return nil, toIAMGroupHTTPError(ctx, deps, err)
		}
		out := &IAMGroupTenantPolicyListOutput{}
		out.Body.Items = iamGroupTenantPolicyBodies(policies)
		return out, nil
	})

	huma.Register(api, huma.Operation{OperationID: "replacePlatformIAMGroupBindings", Method: http.MethodPut, Path: "/api/v1/admin/iam/groups/{groupPublicId}/bindings", Tags: []string{DocTagTenantAdministration}, Security: []map[string][]string{{"cookieAuth": {}}}}, func(ctx context.Context, input *ReplacePlatformIAMGroupBindingsInput) (*IAMGroupBindingListOutput, error) {
		current, err := requirePlatformIAMGroupAdmin(ctx, deps, input.SessionCookie.Value, input.CSRFToken)
		if err != nil {
			return nil, err
		}
		if err := requirePlatformIAMGroupScope(ctx, deps, input.GroupPublicID); err != nil {
			return nil, err
		}
		tenant, err := tenantForIAMBinding(ctx, deps, input.Body.TenantSlug)
		if err != nil {
			return nil, err
		}
		bindings, err := deps.IAMGroupService.ReplaceTenantRoleBindings(ctx, current.User.ID, input.GroupPublicID, tenant.ID, iamGroupBindingInputs(input.Body.Items), sessionAuditContext(ctx, current, &tenant.ID))
		if err != nil {
			return nil, toIAMGroupHTTPError(ctx, deps, err)
		}
		out := &IAMGroupBindingListOutput{}
		out.Body.Items = iamGroupBindingBodies(bindings)
		return out, nil
	})

	huma.Register(api, huma.Operation{OperationID: "deletePlatformIAMGroupBinding", Method: http.MethodDelete, Path: "/api/v1/admin/iam/groups/{groupPublicId}/bindings/{bindingPublicId}", Tags: []string{DocTagTenantAdministration}, DefaultStatus: http.StatusNoContent, Security: []map[string][]string{{"cookieAuth": {}}}}, func(ctx context.Context, input *DeletePlatformIAMGroupBindingInput) (*IAMGroupNoContentOutput, error) {
		current, err := requirePlatformIAMGroupAdmin(ctx, deps, input.SessionCookie.Value, input.CSRFToken)
		if err != nil {
			return nil, err
		}
		if err := requirePlatformIAMGroupScope(ctx, deps, input.GroupPublicID); err != nil {
			return nil, err
		}
		if _, err := deps.IAMGroupService.RevokeBinding(ctx, current.User.ID, input.GroupPublicID, input.BindingPublicID, sessionAuditContext(ctx, current, nil)); err != nil {
			return nil, toIAMGroupHTTPError(ctx, deps, err)
		}
		return &IAMGroupNoContentOutput{}, nil
	})

	registerPlatformIAMGroupDriveBindingRoutes(api, deps)
	registerPlatformIAMGroupDataAccessBindingRoutes(api, deps)
}

func registerPlatformIAMGroupDriveBindingRoutes(api huma.API, deps Dependencies) {
	huma.Register(api, huma.Operation{OperationID: "listPlatformIAMGroupDriveBindings", Method: http.MethodGet, Path: "/api/v1/admin/iam/groups/{groupPublicId}/drive-bindings", Tags: []string{DocTagTenantAdministration}, Security: []map[string][]string{{"cookieAuth": {}}}}, func(ctx context.Context, input *PlatformIAMGroupInput) (*IAMGroupDriveBindingListOutput, error) {
		if _, err := requirePlatformIAMGroupAdmin(ctx, deps, input.SessionCookie.Value, ""); err != nil {
			return nil, err
		}
		group, bindings, err := deps.IAMGroupService.ListDriveBindings(ctx, input.GroupPublicID)
		if err != nil {
			return nil, toIAMGroupHTTPError(ctx, deps, err)
		}
		if group.ScopeType != service.IAMGroupScopePlatform {
			return nil, huma.Error404NotFound("iam group not found")
		}
		out := &IAMGroupDriveBindingListOutput{}
		out.Body.Items = iamGroupDriveBindingBodies(bindings)
		return out, nil
	})

	huma.Register(api, huma.Operation{OperationID: "createPlatformIAMGroupDriveBinding", Method: http.MethodPost, Path: "/api/v1/admin/iam/groups/{groupPublicId}/drive-bindings", Tags: []string{DocTagTenantAdministration}, Security: []map[string][]string{{"cookieAuth": {}}}}, func(ctx context.Context, input *CreatePlatformIAMGroupDriveBindingInput) (*IAMGroupDriveBindingOutput, error) {
		current, err := requirePlatformIAMGroupAdmin(ctx, deps, input.SessionCookie.Value, input.CSRFToken)
		if err != nil {
			return nil, err
		}
		if err := requirePlatformIAMGroupScope(ctx, deps, input.GroupPublicID); err != nil {
			return nil, err
		}
		tenant, err := tenantForIAMBinding(ctx, deps, input.Body.TenantSlug)
		if err != nil {
			return nil, err
		}
		binding, err := deps.IAMGroupService.CreateDriveBinding(ctx, current.User.ID, input.GroupPublicID, tenant.ID, iamGroupDriveBindingInput(input.Body.IAMGroupDriveBindingCreateBody), sessionAuditContext(ctx, current, &tenant.ID))
		if err != nil {
			return nil, toIAMGroupHTTPError(ctx, deps, err)
		}
		return &IAMGroupDriveBindingOutput{Body: toIAMGroupDriveBindingBody(binding)}, nil
	})

	huma.Register(api, huma.Operation{OperationID: "deletePlatformIAMGroupDriveBinding", Method: http.MethodDelete, Path: "/api/v1/admin/iam/groups/{groupPublicId}/drive-bindings/{bindingPublicId}", Tags: []string{DocTagTenantAdministration}, DefaultStatus: http.StatusNoContent, Security: []map[string][]string{{"cookieAuth": {}}}}, func(ctx context.Context, input *DeletePlatformIAMGroupDriveBindingInput) (*IAMGroupNoContentOutput, error) {
		current, err := requirePlatformIAMGroupAdmin(ctx, deps, input.SessionCookie.Value, input.CSRFToken)
		if err != nil {
			return nil, err
		}
		if err := requirePlatformIAMGroupScope(ctx, deps, input.GroupPublicID); err != nil {
			return nil, err
		}
		if _, err := deps.IAMGroupService.RevokeDriveBinding(ctx, current.User.ID, input.GroupPublicID, input.BindingPublicID, sessionAuditContext(ctx, current, nil)); err != nil {
			return nil, toIAMGroupHTTPError(ctx, deps, err)
		}
		return &IAMGroupNoContentOutput{}, nil
	})
}

func registerPlatformIAMGroupDataAccessBindingRoutes(api huma.API, deps Dependencies) {
	huma.Register(api, huma.Operation{OperationID: "listPlatformIAMGroupDataAccessBindings", Method: http.MethodGet, Path: "/api/v1/admin/iam/groups/{groupPublicId}/data-access-bindings", Tags: []string{DocTagTenantAdministration}, Security: []map[string][]string{{"cookieAuth": {}}}}, func(ctx context.Context, input *PlatformIAMGroupInput) (*IAMGroupDataAccessBindingListOutput, error) {
		if _, err := requirePlatformIAMGroupAdmin(ctx, deps, input.SessionCookie.Value, ""); err != nil {
			return nil, err
		}
		group, bindings, err := deps.IAMGroupService.ListDataAccessBindings(ctx, input.GroupPublicID)
		if err != nil {
			return nil, toIAMGroupHTTPError(ctx, deps, err)
		}
		if group.ScopeType != service.IAMGroupScopePlatform {
			return nil, huma.Error404NotFound("iam group not found")
		}
		out := &IAMGroupDataAccessBindingListOutput{}
		out.Body.Items = iamGroupDataAccessBindingBodies(bindings)
		return out, nil
	})

	huma.Register(api, huma.Operation{OperationID: "createPlatformIAMGroupDataAccessBinding", Method: http.MethodPost, Path: "/api/v1/admin/iam/groups/{groupPublicId}/data-access-bindings", Tags: []string{DocTagTenantAdministration}, Security: []map[string][]string{{"cookieAuth": {}}}}, func(ctx context.Context, input *CreatePlatformIAMGroupDataAccessBindingInput) (*IAMGroupDataAccessBindingOutput, error) {
		current, err := requirePlatformIAMGroupAdmin(ctx, deps, input.SessionCookie.Value, input.CSRFToken)
		if err != nil {
			return nil, err
		}
		tenant, err := tenantForIAMBinding(ctx, deps, input.Body.TenantSlug)
		if err != nil {
			return nil, err
		}
		binding, err := deps.IAMGroupService.CreateDataAccessBinding(ctx, current.User.ID, input.GroupPublicID, tenant.ID, iamGroupDataAccessBindingInput(input.Body.IAMGroupDataAccessBindingCreateBody), sessionAuditContext(ctx, current, &tenant.ID))
		if err != nil {
			return nil, toIAMGroupHTTPError(ctx, deps, err)
		}
		return &IAMGroupDataAccessBindingOutput{Body: toIAMGroupDataAccessBindingBody(binding)}, nil
	})

	huma.Register(api, huma.Operation{OperationID: "deletePlatformIAMGroupDataAccessBinding", Method: http.MethodDelete, Path: "/api/v1/admin/iam/groups/{groupPublicId}/data-access-bindings/{bindingPublicId}", Tags: []string{DocTagTenantAdministration}, DefaultStatus: http.StatusNoContent, Security: []map[string][]string{{"cookieAuth": {}}}}, func(ctx context.Context, input *DeletePlatformIAMGroupDataAccessBindingInput) (*IAMGroupNoContentOutput, error) {
		current, err := requirePlatformIAMGroupAdmin(ctx, deps, input.SessionCookie.Value, input.CSRFToken)
		if err != nil {
			return nil, err
		}
		group, _, _, err := deps.IAMGroupService.GetGroup(ctx, input.GroupPublicID)
		if err != nil {
			return nil, toIAMGroupHTTPError(ctx, deps, err)
		}
		if group.ScopeType != service.IAMGroupScopePlatform {
			return nil, huma.Error404NotFound("iam group not found")
		}
		if _, err := deps.IAMGroupService.RevokeDataAccessBinding(ctx, current.User.ID, input.GroupPublicID, input.BindingPublicID, sessionAuditContext(ctx, current, nil)); err != nil {
			return nil, toIAMGroupHTTPError(ctx, deps, err)
		}
		return &IAMGroupNoContentOutput{}, nil
	})
}

func registerTenantIAMGroupRoutes(api huma.API, deps Dependencies) {
	huma.Register(api, huma.Operation{OperationID: "listTenantIAMGroups", Method: http.MethodGet, Path: "/api/v1/admin/tenants/{tenantSlug}/iam/groups", Tags: []string{DocTagTenantAdministration}, Security: []map[string][]string{{"cookieAuth": {}}}}, func(ctx context.Context, input *ListTenantIAMGroupsInput) (*IAMGroupListOutput, error) {
		_, tenant, err := requireAdminTenantID(ctx, deps, input.SessionCookie.Value, "", input.TenantSlug)
		if err != nil {
			return nil, err
		}
		groups, err := deps.IAMGroupService.ListTenantGroups(ctx, tenant.ID, input.Limit)
		if err != nil {
			return nil, toIAMGroupHTTPError(ctx, deps, err)
		}
		out := &IAMGroupListOutput{}
		out.Body.Items = iamGroupBodies(groups)
		return out, nil
	})

	huma.Register(api, huma.Operation{OperationID: "createTenantIAMGroup", Method: http.MethodPost, Path: "/api/v1/admin/tenants/{tenantSlug}/iam/groups", Tags: []string{DocTagTenantAdministration}, Security: []map[string][]string{{"cookieAuth": {}}}}, func(ctx context.Context, input *CreateTenantIAMGroupInput) (*IAMGroupOutput, error) {
		current, tenant, err := requireAdminTenantID(ctx, deps, input.SessionCookie.Value, input.CSRFToken, input.TenantSlug)
		if err != nil {
			return nil, err
		}
		group, err := deps.IAMGroupService.CreateGroup(ctx, current.User.ID, tenantIAMGroupInput(tenant.ID, input.Body), sessionAuditContext(ctx, current, &tenant.ID))
		if err != nil {
			return nil, toIAMGroupHTTPError(ctx, deps, err)
		}
		return &IAMGroupOutput{Body: toIAMGroupBody(group, nil, nil)}, nil
	})

	huma.Register(api, huma.Operation{OperationID: "getTenantIAMGroup", Method: http.MethodGet, Path: "/api/v1/admin/tenants/{tenantSlug}/iam/groups/{groupPublicId}", Tags: []string{DocTagTenantAdministration}, Security: []map[string][]string{{"cookieAuth": {}}}}, func(ctx context.Context, input *TenantIAMGroupInput) (*IAMGroupOutput, error) {
		_, tenant, err := requireAdminTenantID(ctx, deps, input.SessionCookie.Value, "", input.TenantSlug)
		if err != nil {
			return nil, err
		}
		group, members, owners, err := deps.IAMGroupService.GetGroup(ctx, input.GroupPublicID)
		if err != nil {
			return nil, toIAMGroupHTTPError(ctx, deps, err)
		}
		if !iamGroupBelongsToTenant(group, tenant.ID) {
			return nil, huma.Error404NotFound("iam group not found")
		}
		return &IAMGroupOutput{Body: toIAMGroupBody(group, members, owners)}, nil
	})

	huma.Register(api, huma.Operation{OperationID: "updateTenantIAMGroup", Method: http.MethodPatch, Path: "/api/v1/admin/tenants/{tenantSlug}/iam/groups/{groupPublicId}", Tags: []string{DocTagTenantAdministration}, Security: []map[string][]string{{"cookieAuth": {}}}}, func(ctx context.Context, input *UpdateTenantIAMGroupInput) (*IAMGroupOutput, error) {
		current, tenant, err := requireAdminTenantID(ctx, deps, input.SessionCookie.Value, input.CSRFToken, input.TenantSlug)
		if err != nil {
			return nil, err
		}
		group, err := deps.IAMGroupService.UpdateGroup(ctx, current.User.ID, input.GroupPublicID, tenantIAMGroupUpdateInput(tenant.ID, input.Body), sessionAuditContext(ctx, current, &tenant.ID))
		if err != nil {
			return nil, toIAMGroupHTTPError(ctx, deps, err)
		}
		if !iamGroupBelongsToTenant(group, tenant.ID) {
			return nil, huma.Error404NotFound("iam group not found")
		}
		return &IAMGroupOutput{Body: toIAMGroupBody(group, nil, nil)}, nil
	})

	huma.Register(api, huma.Operation{OperationID: "archiveTenantIAMGroup", Method: http.MethodDelete, Path: "/api/v1/admin/tenants/{tenantSlug}/iam/groups/{groupPublicId}", Tags: []string{DocTagTenantAdministration}, DefaultStatus: http.StatusNoContent, Security: []map[string][]string{{"cookieAuth": {}}}}, func(ctx context.Context, input *ArchiveTenantIAMGroupInput) (*IAMGroupNoContentOutput, error) {
		current, tenant, err := requireAdminTenantID(ctx, deps, input.SessionCookie.Value, input.CSRFToken, input.TenantSlug)
		if err != nil {
			return nil, err
		}
		group, _, _, err := deps.IAMGroupService.GetGroup(ctx, input.GroupPublicID)
		if err != nil {
			return nil, toIAMGroupHTTPError(ctx, deps, err)
		}
		if !iamGroupBelongsToTenant(group, tenant.ID) {
			return nil, huma.Error404NotFound("iam group not found")
		}
		if err := deps.IAMGroupService.ArchiveGroup(ctx, current.User.ID, input.GroupPublicID, sessionAuditContext(ctx, current, &tenant.ID)); err != nil {
			return nil, toIAMGroupHTTPError(ctx, deps, err)
		}
		return &IAMGroupNoContentOutput{}, nil
	})

	registerTenantIAMGroupJoinRequestRoutes(api, deps)
	registerTenantIAMGroupPrincipalRoutes(api, deps)
}

func registerTenantIAMGroupJoinRequestRoutes(api huma.API, deps Dependencies) {
	huma.Register(api, huma.Operation{OperationID: "createTenantIAMGroupJoinRequest", Method: http.MethodPost, Path: "/api/v1/tenants/{tenantSlug}/iam/groups/{groupPublicId}/join-requests", Tags: []string{DocTagTenantAdministration}, Security: []map[string][]string{{"cookieAuth": {}}}}, func(ctx context.Context, input *CreateTenantIAMGroupJoinRequestInput) (*IAMGroupJoinRequestOutput, error) {
		current, tenant, err := requireTenantIAMGroupRequester(ctx, deps, input.SessionCookie.Value, input.CSRFToken, input.TenantSlug)
		if err != nil {
			return nil, err
		}
		request, err := deps.IAMGroupService.CreateJoinRequest(ctx, current.User.ID, tenant.ID, input.GroupPublicID, iamGroupJoinRequestInput(input.Body), sessionAuditContext(ctx, current, &tenant.ID))
		if err != nil {
			return nil, toIAMGroupHTTPError(ctx, deps, err)
		}
		return &IAMGroupJoinRequestOutput{Body: toIAMGroupJoinRequestBody(request)}, nil
	})

	huma.Register(api, huma.Operation{OperationID: "listMyTenantIAMGroupJoinRequests", Method: http.MethodGet, Path: "/api/v1/tenants/{tenantSlug}/iam/join-requests", Tags: []string{DocTagTenantAdministration}, Security: []map[string][]string{{"cookieAuth": {}}}}, func(ctx context.Context, input *ListMyTenantIAMGroupJoinRequestsInput) (*IAMGroupJoinRequestListOutput, error) {
		current, tenant, err := requireTenantIAMGroupRequester(ctx, deps, input.SessionCookie.Value, "", input.TenantSlug)
		if err != nil {
			return nil, err
		}
		requests, err := deps.IAMGroupService.ListJoinRequestsForRequester(ctx, current.User.ID, tenant.ID, input.Status, input.Limit)
		if err != nil {
			return nil, toIAMGroupHTTPError(ctx, deps, err)
		}
		out := &IAMGroupJoinRequestListOutput{}
		out.Body.Items = iamGroupJoinRequestBodies(requests)
		return out, nil
	})

	huma.Register(api, huma.Operation{OperationID: "cancelTenantIAMGroupJoinRequest", Method: http.MethodPost, Path: "/api/v1/tenants/{tenantSlug}/iam/groups/{groupPublicId}/join-requests/{requestPublicId}/cancel", Tags: []string{DocTagTenantAdministration}, Security: []map[string][]string{{"cookieAuth": {}}}}, func(ctx context.Context, input *CancelTenantIAMGroupJoinRequestInput) (*IAMGroupJoinRequestOutput, error) {
		current, tenant, err := requireTenantIAMGroupRequester(ctx, deps, input.SessionCookie.Value, input.CSRFToken, input.TenantSlug)
		if err != nil {
			return nil, err
		}
		request, err := deps.IAMGroupService.CancelJoinRequest(ctx, current.User.ID, tenant.ID, input.GroupPublicID, input.RequestPublicID, sessionAuditContext(ctx, current, &tenant.ID))
		if err != nil {
			return nil, toIAMGroupHTTPError(ctx, deps, err)
		}
		return &IAMGroupJoinRequestOutput{Body: toIAMGroupJoinRequestBody(request)}, nil
	})

	huma.Register(api, huma.Operation{OperationID: "listTenantIAMGroupJoinRequests", Method: http.MethodGet, Path: "/api/v1/admin/tenants/{tenantSlug}/iam/groups/{groupPublicId}/join-requests", Tags: []string{DocTagTenantAdministration}, Security: []map[string][]string{{"cookieAuth": {}}}}, func(ctx context.Context, input *ListTenantIAMGroupJoinRequestsInput) (*IAMGroupJoinRequestListOutput, error) {
		_, tenant, err := requireTenantIAMGroupMemberManager(ctx, deps, input.SessionCookie.Value, "", input.TenantSlug, input.GroupPublicID)
		if err != nil {
			return nil, err
		}
		requests, err := deps.IAMGroupService.ListJoinRequestsForGroup(ctx, tenant.ID, input.GroupPublicID, input.Status, input.Limit)
		if err != nil {
			return nil, toIAMGroupHTTPError(ctx, deps, err)
		}
		out := &IAMGroupJoinRequestListOutput{}
		out.Body.Items = iamGroupJoinRequestBodies(requests)
		return out, nil
	})

	huma.Register(api, huma.Operation{OperationID: "approveTenantIAMGroupJoinRequest", Method: http.MethodPost, Path: "/api/v1/admin/tenants/{tenantSlug}/iam/groups/{groupPublicId}/join-requests/{requestPublicId}/approve", Tags: []string{DocTagTenantAdministration}, Security: []map[string][]string{{"cookieAuth": {}}}}, func(ctx context.Context, input *DecideTenantIAMGroupJoinRequestInput) (*IAMGroupJoinRequestOutput, error) {
		current, tenant, err := requireTenantIAMGroupMemberManager(ctx, deps, input.SessionCookie.Value, input.CSRFToken, input.TenantSlug, input.GroupPublicID)
		if err != nil {
			return nil, err
		}
		request, err := deps.IAMGroupService.ApproveJoinRequest(ctx, current.User.ID, tenant.ID, input.GroupPublicID, input.RequestPublicID, iamGroupJoinRequestDecisionInput(input.Body), sessionAuditContext(ctx, current, &tenant.ID))
		if err != nil {
			return nil, toIAMGroupHTTPError(ctx, deps, err)
		}
		return &IAMGroupJoinRequestOutput{Body: toIAMGroupJoinRequestBody(request)}, nil
	})

	huma.Register(api, huma.Operation{OperationID: "rejectTenantIAMGroupJoinRequest", Method: http.MethodPost, Path: "/api/v1/admin/tenants/{tenantSlug}/iam/groups/{groupPublicId}/join-requests/{requestPublicId}/reject", Tags: []string{DocTagTenantAdministration}, Security: []map[string][]string{{"cookieAuth": {}}}}, func(ctx context.Context, input *DecideTenantIAMGroupJoinRequestInput) (*IAMGroupJoinRequestOutput, error) {
		current, tenant, err := requireTenantIAMGroupMemberManager(ctx, deps, input.SessionCookie.Value, input.CSRFToken, input.TenantSlug, input.GroupPublicID)
		if err != nil {
			return nil, err
		}
		request, err := deps.IAMGroupService.RejectJoinRequest(ctx, current.User.ID, tenant.ID, input.GroupPublicID, input.RequestPublicID, iamGroupJoinRequestDecisionInput(input.Body), sessionAuditContext(ctx, current, &tenant.ID))
		if err != nil {
			return nil, toIAMGroupHTTPError(ctx, deps, err)
		}
		return &IAMGroupJoinRequestOutput{Body: toIAMGroupJoinRequestBody(request)}, nil
	})
}

func registerTenantIAMGroupPrincipalRoutes(api huma.API, deps Dependencies) {
	huma.Register(api, huma.Operation{OperationID: "listTenantIAMGroupMembers", Method: http.MethodGet, Path: "/api/v1/admin/tenants/{tenantSlug}/iam/groups/{groupPublicId}/members", Tags: []string{DocTagTenantAdministration}, Security: []map[string][]string{{"cookieAuth": {}}}}, func(ctx context.Context, input *TenantIAMGroupInput) (*IAMGroupPrincipalListOutput, error) {
		_, tenant, err := requireAdminTenantID(ctx, deps, input.SessionCookie.Value, "", input.TenantSlug)
		if err != nil {
			return nil, err
		}
		group, members, _, err := deps.IAMGroupService.GetGroup(ctx, input.GroupPublicID)
		if err != nil {
			return nil, toIAMGroupHTTPError(ctx, deps, err)
		}
		if !iamGroupBelongsToTenant(group, tenant.ID) {
			return nil, huma.Error404NotFound("iam group not found")
		}
		return &IAMGroupPrincipalListOutput{Body: struct {
			Items []IAMGroupMemberBody `json:"items"`
		}{Items: iamGroupPrincipalBodies(members)}}, nil
	})

	huma.Register(api, huma.Operation{OperationID: "addTenantIAMGroupMember", Method: http.MethodPost, Path: "/api/v1/admin/tenants/{tenantSlug}/iam/groups/{groupPublicId}/members", Tags: []string{DocTagTenantAdministration}, DefaultStatus: http.StatusNoContent, Security: []map[string][]string{{"cookieAuth": {}}}}, func(ctx context.Context, input *TenantIAMGroupPrincipalCreateInput) (*IAMGroupNoContentOutput, error) {
		current, tenant, err := requireTenantIAMGroupMemberManager(ctx, deps, input.SessionCookie.Value, input.CSRFToken, input.TenantSlug, input.GroupPublicID)
		if err != nil {
			return nil, err
		}
		if err := deps.IAMGroupService.AddMember(ctx, current.User.ID, input.GroupPublicID, input.Body.UserPublicID, input.Body.ExpiresAt, sessionAuditContext(ctx, current, &tenant.ID)); err != nil {
			return nil, toIAMGroupHTTPError(ctx, deps, err)
		}
		return &IAMGroupNoContentOutput{}, nil
	})

	huma.Register(api, huma.Operation{OperationID: "updateTenantIAMGroupMemberExpiry", Method: http.MethodPatch, Path: "/api/v1/admin/tenants/{tenantSlug}/iam/groups/{groupPublicId}/members/{userPublicId}", Tags: []string{DocTagTenantAdministration}, Security: []map[string][]string{{"cookieAuth": {}}}}, func(ctx context.Context, input *TenantIAMGroupPrincipalUpdateInput) (*IAMGroupPrincipalOutput, error) {
		current, tenant, err := requireTenantIAMGroupMemberManager(ctx, deps, input.SessionCookie.Value, input.CSRFToken, input.TenantSlug, input.GroupPublicID)
		if err != nil {
			return nil, err
		}
		member, err := deps.IAMGroupService.UpdateMemberExpiry(ctx, current.User.ID, input.GroupPublicID, input.UserPublicID, input.Body.ExpiresAt, sessionAuditContext(ctx, current, &tenant.ID))
		if err != nil {
			return nil, toIAMGroupHTTPError(ctx, deps, err)
		}
		return &IAMGroupPrincipalOutput{Body: iamGroupPrincipalBody(member)}, nil
	})

	huma.Register(api, huma.Operation{OperationID: "removeTenantIAMGroupMember", Method: http.MethodDelete, Path: "/api/v1/admin/tenants/{tenantSlug}/iam/groups/{groupPublicId}/members/{userPublicId}", Tags: []string{DocTagTenantAdministration}, DefaultStatus: http.StatusNoContent, Security: []map[string][]string{{"cookieAuth": {}}}}, func(ctx context.Context, input *TenantIAMGroupPrincipalDeleteInput) (*IAMGroupNoContentOutput, error) {
		current, tenant, err := requireTenantIAMGroupMemberManager(ctx, deps, input.SessionCookie.Value, input.CSRFToken, input.TenantSlug, input.GroupPublicID)
		if err != nil {
			return nil, err
		}
		if err := deps.IAMGroupService.RemoveMember(ctx, current.User.ID, input.GroupPublicID, input.UserPublicID, sessionAuditContext(ctx, current, &tenant.ID)); err != nil {
			return nil, toIAMGroupHTTPError(ctx, deps, err)
		}
		return &IAMGroupNoContentOutput{}, nil
	})

	registerTenantIAMGroupOwnerRoutes(api, deps)
}

func registerTenantIAMGroupOwnerRoutes(api huma.API, deps Dependencies) {
	huma.Register(api, huma.Operation{OperationID: "listTenantIAMGroupOwners", Method: http.MethodGet, Path: "/api/v1/admin/tenants/{tenantSlug}/iam/groups/{groupPublicId}/owners", Tags: []string{DocTagTenantAdministration}, Security: []map[string][]string{{"cookieAuth": {}}}}, func(ctx context.Context, input *TenantIAMGroupInput) (*IAMGroupPrincipalListOutput, error) {
		_, tenant, err := requireAdminTenantID(ctx, deps, input.SessionCookie.Value, "", input.TenantSlug)
		if err != nil {
			return nil, err
		}
		group, _, owners, err := deps.IAMGroupService.GetGroup(ctx, input.GroupPublicID)
		if err != nil {
			return nil, toIAMGroupHTTPError(ctx, deps, err)
		}
		if !iamGroupBelongsToTenant(group, tenant.ID) {
			return nil, huma.Error404NotFound("iam group not found")
		}
		return &IAMGroupPrincipalListOutput{Body: struct {
			Items []IAMGroupMemberBody `json:"items"`
		}{Items: iamGroupPrincipalBodies(owners)}}, nil
	})

	huma.Register(api, huma.Operation{OperationID: "addTenantIAMGroupOwner", Method: http.MethodPost, Path: "/api/v1/admin/tenants/{tenantSlug}/iam/groups/{groupPublicId}/owners", Tags: []string{DocTagTenantAdministration}, DefaultStatus: http.StatusNoContent, Security: []map[string][]string{{"cookieAuth": {}}}}, func(ctx context.Context, input *TenantIAMGroupPrincipalCreateInput) (*IAMGroupNoContentOutput, error) {
		current, tenant, err := requireAdminTenantID(ctx, deps, input.SessionCookie.Value, input.CSRFToken, input.TenantSlug)
		if err != nil {
			return nil, err
		}
		group, _, _, err := deps.IAMGroupService.GetGroup(ctx, input.GroupPublicID)
		if err != nil {
			return nil, toIAMGroupHTTPError(ctx, deps, err)
		}
		if !iamGroupBelongsToTenant(group, tenant.ID) {
			return nil, huma.Error404NotFound("iam group not found")
		}
		if err := deps.IAMGroupService.AddOwner(ctx, current.User.ID, input.GroupPublicID, input.Body.UserPublicID, sessionAuditContext(ctx, current, &tenant.ID)); err != nil {
			return nil, toIAMGroupHTTPError(ctx, deps, err)
		}
		return &IAMGroupNoContentOutput{}, nil
	})

	huma.Register(api, huma.Operation{OperationID: "removeTenantIAMGroupOwner", Method: http.MethodDelete, Path: "/api/v1/admin/tenants/{tenantSlug}/iam/groups/{groupPublicId}/owners/{userPublicId}", Tags: []string{DocTagTenantAdministration}, DefaultStatus: http.StatusNoContent, Security: []map[string][]string{{"cookieAuth": {}}}}, func(ctx context.Context, input *TenantIAMGroupPrincipalDeleteInput) (*IAMGroupNoContentOutput, error) {
		current, tenant, err := requireAdminTenantID(ctx, deps, input.SessionCookie.Value, input.CSRFToken, input.TenantSlug)
		if err != nil {
			return nil, err
		}
		group, _, _, err := deps.IAMGroupService.GetGroup(ctx, input.GroupPublicID)
		if err != nil {
			return nil, toIAMGroupHTTPError(ctx, deps, err)
		}
		if !iamGroupBelongsToTenant(group, tenant.ID) {
			return nil, huma.Error404NotFound("iam group not found")
		}
		if err := deps.IAMGroupService.RemoveOwner(ctx, current.User.ID, input.GroupPublicID, input.UserPublicID, sessionAuditContext(ctx, current, &tenant.ID)); err != nil {
			return nil, toIAMGroupHTTPError(ctx, deps, err)
		}
		return &IAMGroupNoContentOutput{}, nil
	})

	registerTenantIAMGroupBindingRoutes(api, deps)
}

func registerTenantIAMGroupBindingRoutes(api huma.API, deps Dependencies) {
	huma.Register(api, huma.Operation{OperationID: "listTenantIAMGroupBindings", Method: http.MethodGet, Path: "/api/v1/admin/tenants/{tenantSlug}/iam/groups/{groupPublicId}/bindings", Tags: []string{DocTagTenantAdministration}, Security: []map[string][]string{{"cookieAuth": {}}}}, func(ctx context.Context, input *TenantIAMGroupInput) (*IAMGroupBindingListOutput, error) {
		_, tenant, err := requireAdminTenantID(ctx, deps, input.SessionCookie.Value, "", input.TenantSlug)
		if err != nil {
			return nil, err
		}
		group, bindings, err := deps.IAMGroupService.ListBindings(ctx, input.GroupPublicID)
		if err != nil {
			return nil, toIAMGroupHTTPError(ctx, deps, err)
		}
		if !iamGroupBelongsToTenant(group, tenant.ID) {
			return nil, huma.Error404NotFound("iam group not found")
		}
		out := &IAMGroupBindingListOutput{}
		out.Body.Items = iamGroupBindingBodies(filterIAMGroupBindingsForTenant(bindings, tenant.ID))
		return out, nil
	})

	huma.Register(api, huma.Operation{OperationID: "replaceTenantIAMGroupBindings", Method: http.MethodPut, Path: "/api/v1/admin/tenants/{tenantSlug}/iam/groups/{groupPublicId}/bindings", Tags: []string{DocTagTenantAdministration}, Security: []map[string][]string{{"cookieAuth": {}}}}, func(ctx context.Context, input *ReplaceTenantIAMGroupBindingsInput) (*IAMGroupBindingListOutput, error) {
		current, tenant, err := requireAdminTenantID(ctx, deps, input.SessionCookie.Value, input.CSRFToken, input.TenantSlug)
		if err != nil {
			return nil, err
		}
		group, _, _, err := deps.IAMGroupService.GetGroup(ctx, input.GroupPublicID)
		if err != nil {
			return nil, toIAMGroupHTTPError(ctx, deps, err)
		}
		if !iamGroupBelongsToTenant(group, tenant.ID) {
			return nil, huma.Error404NotFound("iam group not found")
		}
		bindings, err := deps.IAMGroupService.ReplaceTenantRoleBindings(ctx, current.User.ID, input.GroupPublicID, tenant.ID, iamGroupBindingInputs(input.Body.Items), sessionAuditContext(ctx, current, &tenant.ID))
		if err != nil {
			return nil, toIAMGroupHTTPError(ctx, deps, err)
		}
		out := &IAMGroupBindingListOutput{}
		out.Body.Items = iamGroupBindingBodies(bindings)
		return out, nil
	})

	huma.Register(api, huma.Operation{OperationID: "deleteTenantIAMGroupBinding", Method: http.MethodDelete, Path: "/api/v1/admin/tenants/{tenantSlug}/iam/groups/{groupPublicId}/bindings/{bindingPublicId}", Tags: []string{DocTagTenantAdministration}, DefaultStatus: http.StatusNoContent, Security: []map[string][]string{{"cookieAuth": {}}}}, func(ctx context.Context, input *DeleteTenantIAMGroupBindingInput) (*IAMGroupNoContentOutput, error) {
		current, tenant, err := requireAdminTenantID(ctx, deps, input.SessionCookie.Value, input.CSRFToken, input.TenantSlug)
		if err != nil {
			return nil, err
		}
		group, bindings, err := deps.IAMGroupService.ListBindings(ctx, input.GroupPublicID)
		if err != nil {
			return nil, toIAMGroupHTTPError(ctx, deps, err)
		}
		if !iamGroupBelongsToTenant(group, tenant.ID) || !iamGroupBindingBelongsToTenant(bindings, input.BindingPublicID, tenant.ID) {
			return nil, huma.Error404NotFound("iam group binding not found")
		}
		if _, err := deps.IAMGroupService.RevokeBinding(ctx, current.User.ID, input.GroupPublicID, input.BindingPublicID, sessionAuditContext(ctx, current, &tenant.ID)); err != nil {
			return nil, toIAMGroupHTTPError(ctx, deps, err)
		}
		return &IAMGroupNoContentOutput{}, nil
	})

	registerTenantIAMGroupDriveBindingRoutes(api, deps)
	registerTenantIAMGroupDataAccessBindingRoutes(api, deps)
}

func registerTenantIAMGroupDriveBindingRoutes(api huma.API, deps Dependencies) {
	huma.Register(api, huma.Operation{OperationID: "listTenantIAMGroupDriveBindings", Method: http.MethodGet, Path: "/api/v1/admin/tenants/{tenantSlug}/iam/groups/{groupPublicId}/drive-bindings", Tags: []string{DocTagTenantAdministration}, Security: []map[string][]string{{"cookieAuth": {}}}}, func(ctx context.Context, input *TenantIAMGroupInput) (*IAMGroupDriveBindingListOutput, error) {
		_, tenant, err := requireAdminTenantID(ctx, deps, input.SessionCookie.Value, "", input.TenantSlug)
		if err != nil {
			return nil, err
		}
		group, bindings, err := deps.IAMGroupService.ListDriveBindings(ctx, input.GroupPublicID)
		if err != nil {
			return nil, toIAMGroupHTTPError(ctx, deps, err)
		}
		if !iamGroupBelongsToTenant(group, tenant.ID) {
			return nil, huma.Error404NotFound("iam group not found")
		}
		out := &IAMGroupDriveBindingListOutput{}
		out.Body.Items = iamGroupDriveBindingBodies(filterIAMGroupDriveBindingsForTenant(bindings, tenant.ID))
		return out, nil
	})

	huma.Register(api, huma.Operation{OperationID: "createTenantIAMGroupDriveBinding", Method: http.MethodPost, Path: "/api/v1/admin/tenants/{tenantSlug}/iam/groups/{groupPublicId}/drive-bindings", Tags: []string{DocTagTenantAdministration}, Security: []map[string][]string{{"cookieAuth": {}}}}, func(ctx context.Context, input *CreateTenantIAMGroupDriveBindingInput) (*IAMGroupDriveBindingOutput, error) {
		current, tenant, err := requireAdminTenantID(ctx, deps, input.SessionCookie.Value, input.CSRFToken, input.TenantSlug)
		if err != nil {
			return nil, err
		}
		group, _, _, err := deps.IAMGroupService.GetGroup(ctx, input.GroupPublicID)
		if err != nil {
			return nil, toIAMGroupHTTPError(ctx, deps, err)
		}
		if !iamGroupBelongsToTenant(group, tenant.ID) {
			return nil, huma.Error404NotFound("iam group not found")
		}
		binding, err := deps.IAMGroupService.CreateDriveBinding(ctx, current.User.ID, input.GroupPublicID, tenant.ID, iamGroupDriveBindingInput(input.Body), sessionAuditContext(ctx, current, &tenant.ID))
		if err != nil {
			return nil, toIAMGroupHTTPError(ctx, deps, err)
		}
		return &IAMGroupDriveBindingOutput{Body: toIAMGroupDriveBindingBody(binding)}, nil
	})

	huma.Register(api, huma.Operation{OperationID: "deleteTenantIAMGroupDriveBinding", Method: http.MethodDelete, Path: "/api/v1/admin/tenants/{tenantSlug}/iam/groups/{groupPublicId}/drive-bindings/{bindingPublicId}", Tags: []string{DocTagTenantAdministration}, DefaultStatus: http.StatusNoContent, Security: []map[string][]string{{"cookieAuth": {}}}}, func(ctx context.Context, input *DeleteTenantIAMGroupDriveBindingInput) (*IAMGroupNoContentOutput, error) {
		current, tenant, err := requireAdminTenantID(ctx, deps, input.SessionCookie.Value, input.CSRFToken, input.TenantSlug)
		if err != nil {
			return nil, err
		}
		group, bindings, err := deps.IAMGroupService.ListDriveBindings(ctx, input.GroupPublicID)
		if err != nil {
			return nil, toIAMGroupHTTPError(ctx, deps, err)
		}
		if !iamGroupBelongsToTenant(group, tenant.ID) || !iamGroupDriveBindingBelongsToTenant(bindings, input.BindingPublicID, tenant.ID) {
			return nil, huma.Error404NotFound("iam group drive binding not found")
		}
		if _, err := deps.IAMGroupService.RevokeDriveBinding(ctx, current.User.ID, input.GroupPublicID, input.BindingPublicID, sessionAuditContext(ctx, current, &tenant.ID)); err != nil {
			return nil, toIAMGroupHTTPError(ctx, deps, err)
		}
		return &IAMGroupNoContentOutput{}, nil
	})
}

func registerTenantIAMGroupDataAccessBindingRoutes(api huma.API, deps Dependencies) {
	huma.Register(api, huma.Operation{OperationID: "listTenantIAMGroupDataAccessBindings", Method: http.MethodGet, Path: "/api/v1/admin/tenants/{tenantSlug}/iam/groups/{groupPublicId}/data-access-bindings", Tags: []string{DocTagTenantAdministration}, Security: []map[string][]string{{"cookieAuth": {}}}}, func(ctx context.Context, input *TenantIAMGroupInput) (*IAMGroupDataAccessBindingListOutput, error) {
		_, tenant, err := requireAdminTenantID(ctx, deps, input.SessionCookie.Value, "", input.TenantSlug)
		if err != nil {
			return nil, err
		}
		group, bindings, err := deps.IAMGroupService.ListDataAccessBindings(ctx, input.GroupPublicID)
		if err != nil {
			return nil, toIAMGroupHTTPError(ctx, deps, err)
		}
		if !iamGroupBelongsToTenant(group, tenant.ID) {
			return nil, huma.Error404NotFound("iam group not found")
		}
		out := &IAMGroupDataAccessBindingListOutput{}
		out.Body.Items = iamGroupDataAccessBindingBodies(filterIAMGroupDataAccessBindingsForTenant(bindings, tenant.ID))
		return out, nil
	})

	huma.Register(api, huma.Operation{OperationID: "createTenantIAMGroupDataAccessBinding", Method: http.MethodPost, Path: "/api/v1/admin/tenants/{tenantSlug}/iam/groups/{groupPublicId}/data-access-bindings", Tags: []string{DocTagTenantAdministration}, Security: []map[string][]string{{"cookieAuth": {}}}}, func(ctx context.Context, input *CreateTenantIAMGroupDataAccessBindingInput) (*IAMGroupDataAccessBindingOutput, error) {
		current, tenant, err := requireAdminTenantID(ctx, deps, input.SessionCookie.Value, input.CSRFToken, input.TenantSlug)
		if err != nil {
			return nil, err
		}
		group, _, _, err := deps.IAMGroupService.GetGroup(ctx, input.GroupPublicID)
		if err != nil {
			return nil, toIAMGroupHTTPError(ctx, deps, err)
		}
		if !iamGroupBelongsToTenant(group, tenant.ID) {
			return nil, huma.Error404NotFound("iam group not found")
		}
		if input.Body.RoleCode == "can_export" {
			if err := requireStepUp(ctx, deps, current, "createTenantIAMGroupDataAccessBinding.can_export", &tenant.ID); err != nil {
				return nil, err
			}
		}
		binding, err := deps.IAMGroupService.CreateDataAccessBinding(ctx, current.User.ID, input.GroupPublicID, tenant.ID, iamGroupDataAccessBindingInput(input.Body), sessionAuditContext(ctx, current, &tenant.ID))
		if err != nil {
			return nil, toIAMGroupHTTPError(ctx, deps, err)
		}
		return &IAMGroupDataAccessBindingOutput{Body: toIAMGroupDataAccessBindingBody(binding)}, nil
	})

	huma.Register(api, huma.Operation{OperationID: "deleteTenantIAMGroupDataAccessBinding", Method: http.MethodDelete, Path: "/api/v1/admin/tenants/{tenantSlug}/iam/groups/{groupPublicId}/data-access-bindings/{bindingPublicId}", Tags: []string{DocTagTenantAdministration}, DefaultStatus: http.StatusNoContent, Security: []map[string][]string{{"cookieAuth": {}}}}, func(ctx context.Context, input *DeleteTenantIAMGroupDataAccessBindingInput) (*IAMGroupNoContentOutput, error) {
		current, tenant, err := requireAdminTenantID(ctx, deps, input.SessionCookie.Value, input.CSRFToken, input.TenantSlug)
		if err != nil {
			return nil, err
		}
		group, bindings, err := deps.IAMGroupService.ListDataAccessBindings(ctx, input.GroupPublicID)
		if err != nil {
			return nil, toIAMGroupHTTPError(ctx, deps, err)
		}
		if !iamGroupBelongsToTenant(group, tenant.ID) || !iamGroupDataAccessBindingBelongsToTenant(bindings, input.BindingPublicID, tenant.ID) {
			return nil, huma.Error404NotFound("iam group binding not found")
		}
		if _, err := deps.IAMGroupService.RevokeDataAccessBinding(ctx, current.User.ID, input.GroupPublicID, input.BindingPublicID, sessionAuditContext(ctx, current, &tenant.ID)); err != nil {
			return nil, toIAMGroupHTTPError(ctx, deps, err)
		}
		return &IAMGroupNoContentOutput{}, nil
	})
}

func requirePlatformIAMGroupAdmin(ctx context.Context, deps Dependencies, sessionID, csrfToken string) (service.CurrentSession, error) {
	if deps.IAMGroupService == nil {
		return service.CurrentSession{}, huma.Error503ServiceUnavailable("iam group service is not configured")
	}
	current, authCtx, err := currentIAMGroupSession(ctx, deps, sessionID, csrfToken)
	if err != nil {
		return service.CurrentSession{}, err
	}
	if !authCtx.HasPlatformSystemAdminRole() {
		return service.CurrentSession{}, huma.Error403Forbidden("platform_system_admin role is required")
	}
	return current, nil
}

func requirePlatformIAMGroupMemberManager(ctx context.Context, deps Dependencies, sessionID, csrfToken, groupPublicID string) (service.CurrentSession, error) {
	current, authCtx, err := currentIAMGroupSession(ctx, deps, sessionID, csrfToken)
	if err != nil {
		return service.CurrentSession{}, err
	}
	if err := requirePlatformIAMGroupScope(ctx, deps, groupPublicID); err != nil {
		return service.CurrentSession{}, err
	}
	if authCtx.HasPlatformSystemAdminRole() {
		return current, nil
	}
	ok, err := deps.IAMGroupService.IsOwner(ctx, groupPublicID, current.User.ID)
	if err != nil {
		return service.CurrentSession{}, toIAMGroupHTTPError(ctx, deps, err)
	}
	if !ok {
		return service.CurrentSession{}, huma.Error403Forbidden("iam group owner or platform_system_admin role is required")
	}
	return current, nil
}

func requirePlatformIAMGroupScope(ctx context.Context, deps Dependencies, groupPublicID string) error {
	group, _, _, err := deps.IAMGroupService.GetGroup(ctx, groupPublicID)
	if err != nil {
		return toIAMGroupHTTPError(ctx, deps, err)
	}
	if group.ScopeType != service.IAMGroupScopePlatform {
		return huma.Error404NotFound("iam group not found")
	}
	return nil
}

func requireTenantIAMGroupMemberManager(ctx context.Context, deps Dependencies, sessionID, csrfToken, tenantSlug, groupPublicID string) (service.CurrentSession, service.TenantAdminTenant, error) {
	current, authCtx, err := currentIAMGroupSession(ctx, deps, sessionID, csrfToken)
	if err != nil {
		return service.CurrentSession{}, service.TenantAdminTenant{}, err
	}
	detail, err := deps.TenantAdminService.GetTenant(ctx, tenantSlug)
	if err != nil {
		return service.CurrentSession{}, service.TenantAdminTenant{}, toTenantAdminHTTPError(err)
	}
	group, _, _, err := deps.IAMGroupService.GetGroup(ctx, groupPublicID)
	if err != nil {
		return service.CurrentSession{}, service.TenantAdminTenant{}, toIAMGroupHTTPError(ctx, deps, err)
	}
	if !iamGroupBelongsToTenant(group, detail.Tenant.ID) {
		return service.CurrentSession{}, service.TenantAdminTenant{}, huma.Error404NotFound("iam group not found")
	}
	if authCtx.HasPlatformSystemAdminRole() || authContextHasTenantRole(authCtx, detail.Tenant.Slug, "tenant_admin") {
		return current, detail.Tenant, nil
	}
	ok, err := deps.IAMGroupService.IsOwner(ctx, groupPublicID, current.User.ID)
	if err != nil {
		return service.CurrentSession{}, service.TenantAdminTenant{}, toIAMGroupHTTPError(ctx, deps, err)
	}
	if !ok {
		return service.CurrentSession{}, service.TenantAdminTenant{}, huma.Error403Forbidden("tenant_admin role or iam group owner is required")
	}
	return current, detail.Tenant, nil
}

func requireTenantIAMGroupRequester(ctx context.Context, deps Dependencies, sessionID, csrfToken, tenantSlug string) (service.CurrentSession, service.TenantAccess, error) {
	if deps.IAMGroupService == nil {
		return service.CurrentSession{}, service.TenantAccess{}, huma.Error503ServiceUnavailable("iam group service is not configured")
	}
	current, tenant, err := requireActiveTenantRole(ctx, deps, sessionID, csrfToken, "", "iam group service")
	if err != nil {
		return service.CurrentSession{}, service.TenantAccess{}, err
	}
	if normalizeTenantSlugForAuth(tenant.Slug) != normalizeTenantSlugForAuth(tenantSlug) {
		return service.CurrentSession{}, service.TenantAccess{}, huma.Error403Forbidden("active tenant must match tenant slug")
	}
	return current, tenant, nil
}

func currentIAMGroupSession(ctx context.Context, deps Dependencies, sessionID, csrfToken string) (service.CurrentSession, service.AuthContext, error) {
	if deps.IAMGroupService == nil {
		return service.CurrentSession{}, service.AuthContext{}, huma.Error503ServiceUnavailable("iam group service is not configured")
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
	return current, authCtx, nil
}

func platformIAMGroupInput(body IAMGroupCreateBody) service.IAMGroupInput {
	return service.IAMGroupInput{ScopeType: service.IAMGroupScopePlatform, GroupType: body.GroupType, Name: body.Name, DisplayName: body.DisplayName, Description: body.Description}
}

func platformIAMGroupUpdateInput(body IAMGroupUpdateBody) service.IAMGroupInput {
	return service.IAMGroupInput{ScopeType: service.IAMGroupScopePlatform, GroupType: body.GroupType, Name: body.Name, DisplayName: body.DisplayName, Description: body.Description}
}

func tenantIAMGroupInput(tenantID int64, body IAMGroupCreateBody) service.IAMGroupInput {
	return service.IAMGroupInput{TenantID: &tenantID, ScopeType: service.IAMGroupScopeTenant, GroupType: body.GroupType, Name: body.Name, DisplayName: body.DisplayName, Description: body.Description}
}

func tenantIAMGroupUpdateInput(tenantID int64, body IAMGroupUpdateBody) service.IAMGroupInput {
	return service.IAMGroupInput{TenantID: &tenantID, ScopeType: service.IAMGroupScopeTenant, GroupType: body.GroupType, Name: body.Name, DisplayName: body.DisplayName, Description: body.Description}
}

func iamGroupBodies(groups []service.IAMGroup) []IAMGroupBody {
	items := make([]IAMGroupBody, 0, len(groups))
	for _, group := range groups {
		items = append(items, toIAMGroupBody(group, nil, nil))
	}
	return items
}

func toIAMGroupBody(group service.IAMGroup, members, owners []service.IAMGroupPrincipal) IAMGroupBody {
	return IAMGroupBody{
		PublicID:        group.PublicID,
		TenantID:        group.TenantID,
		ScopeType:       group.ScopeType,
		GroupType:       group.GroupType,
		Name:            group.Name,
		DisplayName:     group.DisplayName,
		Description:     group.Description,
		Source:          group.Source,
		ExternalID:      group.ExternalID,
		Status:          group.Status,
		CreatedByUserID: group.CreatedByUserID,
		CreatedAt:       group.CreatedAt.Time,
		UpdatedAt:       group.UpdatedAt.Time,
		Members:         iamGroupPrincipalBodies(members),
		Owners:          iamGroupPrincipalBodies(owners),
	}
}

func iamGroupPrincipalBodies(items []service.IAMGroupPrincipal) []IAMGroupMemberBody {
	out := make([]IAMGroupMemberBody, 0, len(items))
	for _, item := range items {
		out = append(out, iamGroupPrincipalBody(item))
	}
	return out
}

func iamGroupPrincipalBody(item service.IAMGroupPrincipal) IAMGroupMemberBody {
	return IAMGroupMemberBody{
		UserPublicID:  item.UserPublicID,
		Email:         item.Email,
		DisplayName:   item.DisplayName,
		AddedByUserID: item.AddedByUserID,
		ExpiresAt:     item.ExpiresAt,
		CreatedAt:     item.CreatedAt.Time,
	}
}

func iamGroupJoinRequestInput(body IAMGroupJoinRequestCreateBody) service.IAMGroupJoinRequestInput {
	return service.IAMGroupJoinRequestInput{
		Reason:             body.Reason,
		RequestedExpiresAt: body.RequestedExpiresAt,
	}
}

func iamGroupJoinRequestDecisionInput(body IAMGroupJoinRequestDecisionBody) service.IAMGroupJoinRequestDecisionInput {
	return service.IAMGroupJoinRequestDecisionInput{DecisionNote: body.DecisionNote}
}

func iamGroupJoinRequestBodies(items []service.IAMGroupJoinRequest) []IAMGroupJoinRequestBody {
	out := make([]IAMGroupJoinRequestBody, 0, len(items))
	for _, item := range items {
		out = append(out, toIAMGroupJoinRequestBody(item))
	}
	return out
}

func toIAMGroupJoinRequestBody(item service.IAMGroupJoinRequest) IAMGroupJoinRequestBody {
	return IAMGroupJoinRequestBody{
		PublicID:              item.PublicID,
		TenantID:              item.TenantID,
		GroupPublicID:         item.GroupPublicID,
		GroupName:             item.GroupName,
		GroupDisplayName:      item.GroupDisplayName,
		RequesterUserPublicID: item.RequesterUserPublicID,
		RequesterEmail:        item.RequesterEmail,
		RequesterDisplayName:  item.RequesterDisplayName,
		Reason:                item.Reason,
		RequestedExpiresAt:    item.RequestedExpiresAt,
		Status:                item.Status,
		DecidedByUserID:       item.DecidedByUserID,
		DecidedAt:             item.DecidedAt,
		DecisionNote:          item.DecisionNote,
		CreatedAt:             item.CreatedAt.Time,
		UpdatedAt:             item.UpdatedAt.Time,
	}
}

func tenantForIAMBinding(ctx context.Context, deps Dependencies, tenantSlug string) (service.TenantAdminTenant, error) {
	if deps.TenantAdminService == nil {
		return service.TenantAdminTenant{}, huma.Error503ServiceUnavailable("tenant admin service is not configured")
	}
	detail, err := deps.TenantAdminService.GetTenant(ctx, tenantSlug)
	if err != nil {
		return service.TenantAdminTenant{}, toTenantAdminHTTPError(err)
	}
	return detail.Tenant, nil
}

func tenantIDsForIAMTenantPolicies(ctx context.Context, deps Dependencies, tenantSlugs []string) ([]int64, error) {
	seen := make(map[string]struct{}, len(tenantSlugs))
	tenantIDs := make([]int64, 0, len(tenantSlugs))
	for _, slug := range tenantSlugs {
		slug = strings.TrimSpace(slug)
		if slug == "" {
			continue
		}
		if _, ok := seen[slug]; ok {
			continue
		}
		seen[slug] = struct{}{}
		tenant, err := tenantForIAMBinding(ctx, deps, slug)
		if err != nil {
			return nil, err
		}
		tenantIDs = append(tenantIDs, tenant.ID)
	}
	return tenantIDs, nil
}

func iamGroupBindingInputs(items []IAMGroupBindingWriteBody) []service.IAMGroupBindingInput {
	out := make([]service.IAMGroupBindingInput, 0, len(items))
	for _, item := range items {
		out = append(out, service.IAMGroupBindingInput{
			RoleCode:   item.RoleCode,
			ExpiresAt:  item.ExpiresAt,
			Conditions: item.Conditions,
		})
	}
	return out
}

func iamGroupTenantPolicyBodies(items []service.IAMGroupTenantPolicy) []IAMGroupTenantPolicyBody {
	out := make([]IAMGroupTenantPolicyBody, 0, len(items))
	for _, item := range items {
		out = append(out, IAMGroupTenantPolicyBody{
			PublicID:          item.PublicID,
			TenantID:          item.TenantID,
			TenantSlug:        item.TenantSlug,
			TenantDisplayName: item.TenantDisplayName,
			Status:            item.Status,
			CreatedByUserID:   item.CreatedByUserID,
			RevokedByUserID:   item.RevokedByUserID,
			RevokedAt:         item.RevokedAt,
			CreatedAt:         item.CreatedAt.Time,
			UpdatedAt:         item.UpdatedAt.Time,
		})
	}
	return out
}

func iamGroupBindingBodies(items []service.IAMGroupBinding) []IAMGroupBindingBody {
	out := make([]IAMGroupBindingBody, 0, len(items))
	for _, item := range items {
		out = append(out, toIAMGroupBindingBody(item))
	}
	return out
}

func toIAMGroupBindingBody(item service.IAMGroupBinding) IAMGroupBindingBody {
	return IAMGroupBindingBody{
		PublicID:               item.PublicID,
		ScopeType:              item.ScopeType,
		ScopeTenantID:          item.ScopeTenantID,
		ScopeTenantSlug:        item.ScopeTenantSlug,
		ScopeTenantDisplayName: item.ScopeTenantDisplayName,
		RoleCode:               item.RoleCode,
		Status:                 item.Status,
		ExpiresAt:              item.ExpiresAt,
		Conditions:             item.Conditions,
		CreatedByUserID:        item.CreatedByUserID,
		RevokedByUserID:        item.RevokedByUserID,
		RevokedAt:              item.RevokedAt,
		CreatedAt:              item.CreatedAt.Time,
		UpdatedAt:              item.UpdatedAt.Time,
	}
}

func iamGroupDriveBindingInput(body IAMGroupDriveBindingCreateBody) service.IAMGroupDriveBindingInput {
	return service.IAMGroupDriveBindingInput{
		ScopeType:        body.ScopeType,
		ResourcePublicID: body.ResourcePublicID,
		RoleCode:         body.RoleCode,
		ExpiresAt:        body.ExpiresAt,
		Conditions:       body.Conditions,
	}
}

func iamGroupDataAccessBindingInput(body IAMGroupDataAccessBindingCreateBody) service.IAMGroupDataAccessBindingInput {
	return service.IAMGroupDataAccessBindingInput{
		ScopeType:        body.ScopeType,
		ResourcePublicID: body.ResourcePublicID,
		RoleCode:         body.RoleCode,
		ExpiresAt:        body.ExpiresAt,
		Conditions:       body.Conditions,
	}
}

func iamGroupDriveBindingBodies(items []service.IAMGroupDriveBinding) []IAMGroupDriveBindingBody {
	out := make([]IAMGroupDriveBindingBody, 0, len(items))
	for _, item := range items {
		out = append(out, toIAMGroupDriveBindingBody(item))
	}
	return out
}

func iamGroupDataAccessBindingBodies(items []service.IAMGroupDataAccessBinding) []IAMGroupDataAccessBindingBody {
	out := make([]IAMGroupDataAccessBindingBody, 0, len(items))
	for _, item := range items {
		out = append(out, toIAMGroupDataAccessBindingBody(item))
	}
	return out
}

func toIAMGroupDriveBindingBody(item service.IAMGroupDriveBinding) IAMGroupDriveBindingBody {
	return IAMGroupDriveBindingBody{
		PublicID:               item.PublicID,
		ScopeType:              item.ScopeType,
		ScopeTenantID:          item.ScopeTenantID,
		ScopeTenantSlug:        item.ScopeTenantSlug,
		ScopeTenantDisplayName: item.ScopeTenantDisplayName,
		ResourcePublicID:       item.ScopeResourcePublicID,
		ResourceName:           item.ScopeResourceName,
		RoleCode:               item.RoleCode,
		Status:                 item.Status,
		ExpiresAt:              item.ExpiresAt,
		Conditions:             item.Conditions,
		SyncError:              item.SyncError,
		SyncedAt:               item.SyncedAt,
		CreatedByUserID:        item.CreatedByUserID,
		RevokedByUserID:        item.RevokedByUserID,
		RevokedAt:              item.RevokedAt,
		CreatedAt:              item.CreatedAt.Time,
		UpdatedAt:              item.UpdatedAt.Time,
	}
}

func toIAMGroupDataAccessBindingBody(item service.IAMGroupDataAccessBinding) IAMGroupDataAccessBindingBody {
	return IAMGroupDataAccessBindingBody{
		PublicID:               item.PublicID,
		ScopeType:              item.ScopeType,
		ScopeTenantID:          item.ScopeTenantID,
		ScopeTenantSlug:        item.ScopeTenantSlug,
		ScopeTenantDisplayName: item.ScopeTenantDisplayName,
		ResourcePublicID:       item.ScopeResourcePublicID,
		ResourceName:           item.ScopeResourceName,
		RoleCode:               item.RoleCode,
		Status:                 item.Status,
		ExpiresAt:              item.ExpiresAt,
		Conditions:             item.Conditions,
		SyncError:              item.SyncError,
		SyncedAt:               item.SyncedAt,
		CreatedByUserID:        item.CreatedByUserID,
		RevokedByUserID:        item.RevokedByUserID,
		RevokedAt:              item.RevokedAt,
		CreatedAt:              item.CreatedAt.Time,
		UpdatedAt:              item.UpdatedAt.Time,
	}
}

func filterIAMGroupBindingsForTenant(items []service.IAMGroupBinding, tenantID int64) []service.IAMGroupBinding {
	out := make([]service.IAMGroupBinding, 0, len(items))
	for _, item := range items {
		if item.ScopeTenantID == tenantID {
			out = append(out, item)
		}
	}
	return out
}

func iamGroupBindingBelongsToTenant(items []service.IAMGroupBinding, bindingPublicID string, tenantID int64) bool {
	for _, item := range items {
		if item.PublicID == bindingPublicID && item.ScopeTenantID == tenantID {
			return true
		}
	}
	return false
}

func filterIAMGroupDriveBindingsForTenant(items []service.IAMGroupDriveBinding, tenantID int64) []service.IAMGroupDriveBinding {
	out := make([]service.IAMGroupDriveBinding, 0, len(items))
	for _, item := range items {
		if item.ScopeTenantID == tenantID {
			out = append(out, item)
		}
	}
	return out
}

func filterIAMGroupDataAccessBindingsForTenant(items []service.IAMGroupDataAccessBinding, tenantID int64) []service.IAMGroupDataAccessBinding {
	out := make([]service.IAMGroupDataAccessBinding, 0, len(items))
	for _, item := range items {
		if item.ScopeTenantID == tenantID {
			out = append(out, item)
		}
	}
	return out
}

func iamGroupDriveBindingBelongsToTenant(items []service.IAMGroupDriveBinding, bindingPublicID string, tenantID int64) bool {
	for _, item := range items {
		if item.PublicID == bindingPublicID && item.ScopeTenantID == tenantID {
			return true
		}
	}
	return false
}

func iamGroupDataAccessBindingBelongsToTenant(items []service.IAMGroupDataAccessBinding, bindingPublicID string, tenantID int64) bool {
	for _, item := range items {
		if item.PublicID == bindingPublicID && item.ScopeTenantID == tenantID {
			return true
		}
	}
	return false
}

func iamGroupBelongsToTenant(group service.IAMGroup, tenantID int64) bool {
	return group.ScopeType == service.IAMGroupScopeTenant && group.TenantID != nil && *group.TenantID == tenantID
}

func toIAMGroupHTTPError(ctx context.Context, deps Dependencies, err error) error {
	switch {
	case errors.Is(err, service.ErrIAMGroupInvalidInput):
		return huma.Error400BadRequest(err.Error())
	case errors.Is(err, service.ErrIAMGroupNotFound):
		return huma.Error404NotFound("iam group not found")
	case errors.Is(err, service.ErrIAMGroupUserNotFound):
		return huma.Error404NotFound("user not found")
	case errors.Is(err, service.ErrIAMGroupDuplicate):
		return huma.Error409Conflict("iam group already exists")
	case errors.Is(err, service.ErrIAMGroupJoinRequestDuplicate):
		return huma.Error409Conflict("iam group join request already exists")
	case errors.Is(err, service.ErrIAMGroupJoinRequestNotFound):
		return huma.Error404NotFound("iam group join request not found")
	case errors.Is(err, service.ErrIAMGroupJoinRequestNotPending):
		return huma.Error409Conflict("iam group join request is not pending")
	case errors.Is(err, service.ErrIAMGroupAlreadyMember):
		return huma.Error409Conflict("user is already an iam group member")
	case errors.Is(err, service.ErrIAMGroupUserInactive):
		return huma.Error409Conflict("user is inactive")
	case errors.Is(err, service.ErrIAMGroupTenantUser):
		return huma.Error403Forbidden("user is not an active tenant member")
	case errors.Is(err, service.ErrIAMGroupTenantPolicy):
		return huma.Error403Forbidden("iam group tenant policy does not allow this tenant")
	case errors.Is(err, service.ErrIAMGroupSystem):
		return huma.Error403Forbidden("system iam group cannot be modified")
	case errors.Is(err, service.ErrIAMGroupExternal):
		return huma.Error403Forbidden("externally managed iam group cannot be modified locally")
	case errors.Is(err, service.ErrIAMGroupLastOwner):
		return huma.Error409Conflict("cannot remove the last iam group owner")
	case errors.Is(err, service.ErrIAMGroupBindingRole):
		return huma.Error400BadRequest("unsupported tenant role for iam group binding")
	case errors.Is(err, service.ErrIAMGroupBindingScope):
		return huma.Error403Forbidden("iam group binding scope is not allowed")
	case errors.Is(err, service.ErrIAMGroupDriveResource):
		return huma.Error404NotFound("drive resource not found")
	case errors.Is(err, service.ErrIAMGroupDataResource):
		return huma.Error404NotFound("data access resource not found")
	case errors.Is(err, service.ErrIAMGroupBindingSync):
		return huma.Error503ServiceUnavailable("iam group binding sync failed")
	default:
		return toHTTPErrorWithLog(ctx, deps, "iam group operation failed", err)
	}
}
