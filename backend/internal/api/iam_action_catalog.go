package api

import (
	"context"
	"net/http"

	"example.com/haohao/backend/internal/service"

	"github.com/danielgtaylor/huma/v2"
)

type IAMActionCatalogItemBody struct {
	Action             string   `json:"action"`
	LabelKey           string   `json:"labelKey"`
	Domain             string   `json:"domain" enum:"drive,data"`
	ResourceType       string   `json:"resourceType"`
	ScopeType          string   `json:"scopeType"`
	CheckAction        string   `json:"checkAction"`
	IAMBindingKind     string   `json:"iamBindingKind,omitempty" enum:"drive,data_access"`
	IAMRoleCode        string   `json:"iamRoleCode,omitempty"`
	DirectGrantAction  string   `json:"directGrantAction,omitempty"`
	OpenFGARelations   []string `json:"openfgaRelations"`
	Sensitivity        string   `json:"sensitivity" enum:"standard,sensitive,high_risk"`
	RequiredConditions []string `json:"requiredConditions"`
}

type IAMActionCatalogBody struct {
	Tenant EffectivePermissionTenantBody `json:"tenant"`
	Items  []IAMActionCatalogItemBody    `json:"items"`
}

type IAMActionCatalogOutput struct {
	Body IAMActionCatalogBody
}

type ListTenantIAMActionCatalogInput struct {
	SessionCookie http.Cookie `cookie:"SESSION_ID"`
	TenantSlug    string      `path:"tenantSlug"`
}

func registerIAMActionCatalogRoutes(api huma.API, deps Dependencies) {
	huma.Register(api, huma.Operation{
		OperationID: "listTenantIAMActionCatalog",
		Method:      http.MethodGet,
		Path:        "/api/v1/admin/tenants/{tenantSlug}/iam/action-catalog",
		Summary:     "tenant IAM action catalog を返す",
		Tags:        []string{DocTagTenantAdministration},
		Security:    []map[string][]string{{"cookieAuth": {}}},
	}, func(ctx context.Context, input *ListTenantIAMActionCatalogInput) (*IAMActionCatalogOutput, error) {
		_, tenant, err := requireAdminTenantID(ctx, deps, input.SessionCookie.Value, "", input.TenantSlug)
		if err != nil {
			return nil, err
		}
		body := IAMActionCatalogBody{
			Tenant: EffectivePermissionTenantBody{ID: tenant.ID, Slug: tenant.Slug, DisplayName: tenant.DisplayName},
			Items:  make([]IAMActionCatalogItemBody, 0, len(service.IAMActionCatalog())),
		}
		for _, item := range service.IAMActionCatalog() {
			body.Items = append(body.Items, toIAMActionCatalogItemBody(item))
		}
		return &IAMActionCatalogOutput{Body: body}, nil
	})
}

func toIAMActionCatalogItemBody(item service.IAMActionCatalogItem) IAMActionCatalogItemBody {
	return IAMActionCatalogItemBody{
		Action:             item.Action,
		LabelKey:           item.LabelKey,
		Domain:             item.Domain,
		ResourceType:       item.ResourceType,
		ScopeType:          item.ScopeType,
		CheckAction:        item.CheckAction,
		IAMBindingKind:     item.IAMBindingKind,
		IAMRoleCode:        item.IAMRoleCode,
		DirectGrantAction:  item.DirectGrantAction,
		OpenFGARelations:   item.OpenFGARelations,
		Sensitivity:        item.Sensitivity,
		RequiredConditions: item.RequiredConditions,
	}
}

type iamCatalogMetadata struct {
	Action             string
	LabelKey           string
	Sensitivity        string
	RequiredConditions []string
	Item               *service.IAMActionCatalogItem
}

func iamCatalogMetadataForResourcePermission(permissionKind, scopeType, resourceType, roleCode, action string) iamCatalogMetadata {
	var item service.IAMActionCatalogItem
	var ok bool
	switch {
	case permissionKind == "data_access_grant":
		item, ok = service.IAMActionCatalogForDirectGrant(resourceType, action)
	case scopeType == service.IAMGroupScopeDriveWorkspace || scopeType == service.IAMGroupScopeDriveFolder || scopeType == service.IAMGroupScopeDriveFile:
		item, ok = service.IAMActionCatalogForIAMBinding(service.IAMRolePolicyDrive, scopeType, roleCode)
	case scopeType == service.IAMGroupScopeDataset || scopeType == service.IAMGroupScopeWorkTable || scopeType == service.IAMGroupScopeDataPipeline || scopeType == service.IAMGroupScopeDataScope:
		item, ok = service.IAMActionCatalogForIAMBinding(service.IAMRolePolicyDataAccess, scopeType, roleCode)
	}
	if !ok {
		return iamCatalogMetadata{}
	}
	return iamCatalogMetadataFromItem(item)
}

func iamCatalogMetadataForCheck(resourceType, action string) iamCatalogMetadata {
	item, ok := service.IAMActionCatalogForCheck(resourceType, action)
	if !ok {
		return iamCatalogMetadata{}
	}
	return iamCatalogMetadataFromItem(item)
}

func iamCatalogMetadataFromItem(item service.IAMActionCatalogItem) iamCatalogMetadata {
	copied := item
	return iamCatalogMetadata{
		Action:             item.Action,
		LabelKey:           item.LabelKey,
		Sensitivity:        item.Sensitivity,
		RequiredConditions: item.RequiredConditions,
		Item:               &copied,
	}
}

func iamCatalogBodyPtr(item *service.IAMActionCatalogItem) *IAMActionCatalogItemBody {
	if item == nil {
		return nil
	}
	body := toIAMActionCatalogItemBody(*item)
	return &body
}
