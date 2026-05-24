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

type ExternalRoleMappingBody struct {
	PublicID          string     `json:"publicId" format:"uuid"`
	Provider          string     `json:"provider" enum:"zitadel"`
	ExternalProjectID string     `json:"externalProjectId,omitempty"`
	ExternalRoleKey   string     `json:"externalRoleKey"`
	TargetScope       string     `json:"targetScope" enum:"platform,tenant"`
	TargetRoleCode    string     `json:"targetRoleCode"`
	Status            string     `json:"status" enum:"active,revoked"`
	LastSyncedAt      *time.Time `json:"lastSyncedAt,omitempty" format:"date-time"`
	SyncError         string     `json:"syncError,omitempty"`
	CreatedByUserID   *int64     `json:"createdByUserId,omitempty"`
	RevokedByUserID   *int64     `json:"revokedByUserId,omitempty"`
	RevokedAt         *time.Time `json:"revokedAt,omitempty" format:"date-time"`
	CreatedAt         time.Time  `json:"createdAt" format:"date-time"`
	UpdatedAt         time.Time  `json:"updatedAt" format:"date-time"`
}

type ExternalRoleMappingListOutput struct {
	Body struct {
		Items []ExternalRoleMappingBody `json:"items"`
	}
}

type ExternalRoleMappingOutput struct {
	Body ExternalRoleMappingBody
}

type ZitadelDriftItemBody struct {
	Kind          string `json:"kind"`
	ExternalOrgID string `json:"externalOrgId,omitempty"`
	ExternalID    string `json:"externalId,omitempty"`
	Subject       string `json:"subject,omitempty"`
	TargetScope   string `json:"targetScope,omitempty"`
	RoleCode      string `json:"roleCode,omitempty"`
	Message       string `json:"message"`
	Repairable    bool   `json:"repairable"`
}

type ZitadelSyncOutput struct {
	Body struct {
		RunPublicID         string                 `json:"runPublicId,omitempty" format:"uuid"`
		Status              string                 `json:"status"`
		GroupCount          int32                  `json:"groupCount"`
		MemberCount         int32                  `json:"memberCount"`
		RoleAssignmentCount int32                  `json:"roleAssignmentCount"`
		DriftCount          int32                  `json:"driftCount"`
		RepairedCount       int32                  `json:"repairedCount"`
		SyncError           string                 `json:"syncError,omitempty"`
		Items               []ZitadelDriftItemBody `json:"items"`
	}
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

type CreateZitadelRoleMappingBody struct {
	ExternalProjectID string `json:"externalProjectId,omitempty"`
	ExternalRoleKey   string `json:"externalRoleKey"`
	TargetScope       string `json:"targetScope" enum:"platform,tenant"`
	TargetRoleCode    string `json:"targetRoleCode"`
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

type ListZitadelRoleMappingsInput struct {
	SessionCookie  http.Cookie `cookie:"SESSION_ID"`
	IncludeRevoked bool        `query:"includeRevoked" default:"false"`
	Limit          int32       `query:"limit" minimum:"1" maximum:"200" default:"100"`
}

type CreateZitadelRoleMappingInput struct {
	SessionCookie http.Cookie `cookie:"SESSION_ID"`
	CSRFToken     string      `header:"X-CSRF-Token" required:"true"`
	Body          CreateZitadelRoleMappingBody
}

type DeleteZitadelRoleMappingInput struct {
	SessionCookie   http.Cookie `cookie:"SESSION_ID"`
	CSRFToken       string      `header:"X-CSRF-Token" required:"true"`
	MappingPublicID string      `path:"mappingPublicId" format:"uuid"`
}

type ZitadelDriftInput struct {
	SessionCookie http.Cookie `cookie:"SESSION_ID"`
}

type ZitadelSyncInput struct {
	SessionCookie http.Cookie `cookie:"SESSION_ID"`
	CSRFToken     string      `header:"X-CSRF-Token" required:"true"`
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
		if err := requireStepUp(ctx, deps, current, "createZitadelTenantIdentityMapping", nil); err != nil {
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
		if err := requireStepUp(ctx, deps, current, "revokeZitadelTenantIdentityMapping", nil); err != nil {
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
		if err := requireStepUp(ctx, deps, current, "importZitadelIAMGroup", nil); err != nil {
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

	huma.Register(api, huma.Operation{OperationID: "listZitadelRoleMappings", Method: http.MethodGet, Path: "/api/v1/admin/external-identity/zitadel/role-mappings", Tags: []string{DocTagTenantAdministration}, Security: []map[string][]string{{"cookieAuth": {}}}}, func(ctx context.Context, input *ListZitadelRoleMappingsInput) (*ExternalRoleMappingListOutput, error) {
		if _, err := requireExternalIdentityAdmin(ctx, deps, input.SessionCookie.Value, ""); err != nil {
			return nil, err
		}
		items, err := deps.ExternalIdentityService.ListZitadelRoleMappings(ctx, input.IncludeRevoked, input.Limit)
		if err != nil {
			return nil, toExternalIdentityHTTPError(ctx, deps, err)
		}
		out := &ExternalRoleMappingListOutput{}
		out.Body.Items = externalRoleMappingBodies(items)
		return out, nil
	})

	huma.Register(api, huma.Operation{OperationID: "createZitadelRoleMapping", Method: http.MethodPost, Path: "/api/v1/admin/external-identity/zitadel/role-mappings", Tags: []string{DocTagTenantAdministration}, Security: []map[string][]string{{"cookieAuth": {}}}}, func(ctx context.Context, input *CreateZitadelRoleMappingInput) (*ExternalRoleMappingOutput, error) {
		current, err := requireExternalIdentitySuperAdmin(ctx, deps, input.SessionCookie.Value, input.CSRFToken)
		if err != nil {
			return nil, err
		}
		if err := requireStepUp(ctx, deps, current, "createZitadelRoleMapping", nil); err != nil {
			return nil, err
		}
		mapping, err := deps.ExternalIdentityService.CreateZitadelRoleMapping(ctx, current.User.ID, service.ExternalRoleMappingInput{
			ExternalProjectID: input.Body.ExternalProjectID,
			ExternalRoleKey:   input.Body.ExternalRoleKey,
			TargetScope:       input.Body.TargetScope,
			TargetRoleCode:    input.Body.TargetRoleCode,
		}, sessionAuditContext(ctx, current, nil))
		if err != nil {
			return nil, toExternalIdentityHTTPError(ctx, deps, err)
		}
		return &ExternalRoleMappingOutput{Body: externalRoleMappingBody(mapping)}, nil
	})

	huma.Register(api, huma.Operation{OperationID: "revokeZitadelRoleMapping", Method: http.MethodDelete, Path: "/api/v1/admin/external-identity/zitadel/role-mappings/{mappingPublicId}", Tags: []string{DocTagTenantAdministration}, DefaultStatus: http.StatusNoContent, Security: []map[string][]string{{"cookieAuth": {}}}}, func(ctx context.Context, input *DeleteZitadelRoleMappingInput) (*IAMGroupNoContentOutput, error) {
		current, err := requireExternalIdentitySuperAdmin(ctx, deps, input.SessionCookie.Value, input.CSRFToken)
		if err != nil {
			return nil, err
		}
		if err := requireStepUp(ctx, deps, current, "revokeZitadelRoleMapping", nil); err != nil {
			return nil, err
		}
		if err := deps.ExternalIdentityService.RevokeZitadelRoleMapping(ctx, current.User.ID, input.MappingPublicID, sessionAuditContext(ctx, current, nil)); err != nil {
			return nil, toExternalIdentityHTTPError(ctx, deps, err)
		}
		return &IAMGroupNoContentOutput{}, nil
	})

	huma.Register(api, huma.Operation{OperationID: "getZitadelIdentityDrift", Method: http.MethodGet, Path: "/api/v1/admin/external-identity/zitadel/drift", Tags: []string{DocTagTenantAdministration}, Security: []map[string][]string{{"cookieAuth": {}}}}, func(ctx context.Context, input *ZitadelDriftInput) (*ZitadelSyncOutput, error) {
		if _, err := requireExternalIdentityAdmin(ctx, deps, input.SessionCookie.Value, ""); err != nil {
			return nil, err
		}
		if deps.ZitadelIdentitySyncService == nil {
			return nil, huma.Error503ServiceUnavailable("zitadel identity sync service is not configured")
		}
		result, err := deps.ZitadelIdentitySyncService.Drift(ctx)
		if err != nil {
			return nil, toExternalIdentityHTTPError(ctx, deps, err)
		}
		return zitadelSyncOutput(result), nil
	})

	huma.Register(api, huma.Operation{OperationID: "syncZitadelIdentity", Method: http.MethodPost, Path: "/api/v1/admin/external-identity/zitadel/sync", Tags: []string{DocTagTenantAdministration}, Security: []map[string][]string{{"cookieAuth": {}}}}, func(ctx context.Context, input *ZitadelSyncInput) (*ZitadelSyncOutput, error) {
		current, err := requireExternalIdentityAdmin(ctx, deps, input.SessionCookie.Value, input.CSRFToken)
		if err != nil {
			return nil, err
		}
		if err := requireStepUp(ctx, deps, current, "syncZitadelIdentity", nil); err != nil {
			return nil, err
		}
		if deps.ZitadelIdentitySyncService == nil {
			return nil, huma.Error503ServiceUnavailable("zitadel identity sync service is not configured")
		}
		result, err := deps.ZitadelIdentitySyncService.Sync(ctx, service.ZitadelSyncInput{ActorUserID: current.User.ID, Trigger: service.ZitadelSyncTriggerManualSync, Repair: true, AuditContext: sessionAuditContext(ctx, current, nil)})
		if err != nil {
			return nil, toExternalIdentityHTTPError(ctx, deps, err)
		}
		return zitadelSyncOutput(result), nil
	})

	huma.Register(api, huma.Operation{OperationID: "repairZitadelIdentityDrift", Method: http.MethodPost, Path: "/api/v1/admin/external-identity/zitadel/repair", Tags: []string{DocTagTenantAdministration}, Security: []map[string][]string{{"cookieAuth": {}}}}, func(ctx context.Context, input *ZitadelSyncInput) (*ZitadelSyncOutput, error) {
		current, err := requireExternalIdentitySuperAdmin(ctx, deps, input.SessionCookie.Value, input.CSRFToken)
		if err != nil {
			return nil, err
		}
		if err := requireStepUp(ctx, deps, current, "repairZitadelIdentityDrift", nil); err != nil {
			return nil, err
		}
		if deps.ZitadelIdentitySyncService == nil {
			return nil, huma.Error503ServiceUnavailable("zitadel identity sync service is not configured")
		}
		result, err := deps.ZitadelIdentitySyncService.Sync(ctx, service.ZitadelSyncInput{ActorUserID: current.User.ID, Trigger: service.ZitadelSyncTriggerManualRepair, Repair: true, AuditContext: sessionAuditContext(ctx, current, nil)})
		if err != nil {
			return nil, toExternalIdentityHTTPError(ctx, deps, err)
		}
		return zitadelSyncOutput(result), nil
	})
}

func requireExternalIdentityAdmin(ctx context.Context, deps Dependencies, sessionID, csrfToken string) (service.CurrentSession, error) {
	if deps.ExternalIdentityService == nil {
		return service.CurrentSession{}, huma.Error503ServiceUnavailable("external identity service is not configured")
	}
	return requirePlatformIAMGroupAdmin(ctx, deps, sessionID, csrfToken)
}

func requireExternalIdentitySuperAdmin(ctx context.Context, deps Dependencies, sessionID, csrfToken string) (service.CurrentSession, error) {
	if deps.ExternalIdentityService == nil {
		return service.CurrentSession{}, huma.Error503ServiceUnavailable("external identity service is not configured")
	}
	current, authCtx, err := currentIAMGroupSession(ctx, deps, sessionID, csrfToken)
	if err != nil {
		return service.CurrentSession{}, err
	}
	if !authCtx.HasRole("platform_system_superadmin") {
		return service.CurrentSession{}, huma.Error403Forbidden("platform_system_superadmin role is required")
	}
	return current, nil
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

func externalRoleMappingBodies(items []service.ExternalRoleMapping) []ExternalRoleMappingBody {
	out := make([]ExternalRoleMappingBody, 0, len(items))
	for _, item := range items {
		out = append(out, externalRoleMappingBody(item))
	}
	return out
}

func externalRoleMappingBody(item service.ExternalRoleMapping) ExternalRoleMappingBody {
	return ExternalRoleMappingBody{
		PublicID:          item.PublicID,
		Provider:          item.Provider,
		ExternalProjectID: item.ExternalProjectID,
		ExternalRoleKey:   item.ExternalRoleKey,
		TargetScope:       item.TargetScope,
		TargetRoleCode:    item.TargetRoleCode,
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

func zitadelSyncOutput(result service.ZitadelSyncResult) *ZitadelSyncOutput {
	out := &ZitadelSyncOutput{}
	out.Body.RunPublicID = result.RunPublicID
	out.Body.Status = result.Status
	out.Body.GroupCount = result.GroupCount
	out.Body.MemberCount = result.MemberCount
	out.Body.RoleAssignmentCount = result.RoleAssignmentCount
	out.Body.DriftCount = result.DriftCount
	out.Body.RepairedCount = result.RepairedCount
	out.Body.SyncError = result.SyncError
	out.Body.Items = make([]ZitadelDriftItemBody, 0, len(result.Items))
	for _, item := range result.Items {
		out.Body.Items = append(out.Body.Items, ZitadelDriftItemBody{
			Kind:          item.Kind,
			ExternalOrgID: item.ExternalOrgID,
			ExternalID:    item.ExternalID,
			Subject:       item.Subject,
			TargetScope:   item.TargetScope,
			RoleCode:      item.RoleCode,
			Message:       item.Message,
			Repairable:    item.Repairable,
		})
	}
	return out
}
