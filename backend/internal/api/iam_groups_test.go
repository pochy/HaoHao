package api

import (
	"testing"

	"example.com/haohao/backend/internal/service"
)

func TestIAMGroupBelongsToTenant(t *testing.T) {
	tenantID := int64(10)
	if !iamGroupBelongsToTenant(service.IAMGroup{
		ScopeType: service.IAMGroupScopeTenant,
		TenantID:  &tenantID,
	}, tenantID) {
		t.Fatal("iamGroupBelongsToTenant() = false, want true")
	}
	if iamGroupBelongsToTenant(service.IAMGroup{
		ScopeType: service.IAMGroupScopePlatform,
	}, tenantID) {
		t.Fatal("platform group matched tenant")
	}
	otherTenantID := int64(11)
	if iamGroupBelongsToTenant(service.IAMGroup{
		ScopeType: service.IAMGroupScopeTenant,
		TenantID:  &otherTenantID,
	}, tenantID) {
		t.Fatal("other tenant group matched tenant")
	}
}
