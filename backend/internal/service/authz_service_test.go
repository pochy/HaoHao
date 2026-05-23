package service

import (
	"reflect"
	"testing"

	db "example.com/haohao/backend/internal/db"

	"github.com/google/uuid"
)

func TestParseTenantRoleClaims(t *testing.T) {
	got := ParseTenantRoleClaims([]string{
		"tenant:acme:todo_user",
		"tenant:acme:tenant_admin",
		"tenant:acme:todo_user",
		"tenant:beta:docs_reader",
		"external_api_user",
		"tenant:acme:external_api_user",
		"tenant::todo_user",
		"tenant:bad",
	})

	want := []TenantRoleClaim{
		{TenantSlug: "acme", RoleCode: "tenant_admin"},
		{TenantSlug: "acme", RoleCode: "todo_user"},
		{TenantSlug: "beta", RoleCode: "docs_reader"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ParseTenantRoleClaims() = %#v, want %#v", got, want)
	}
}

func TestTenantAccessFromRowsAppliesOverrides(t *testing.T) {
	rows := []db.ListTenantMembershipRowsByUserIDRow{
		{TenantID: 1, TenantSlug: "acme", TenantDisplayName: "Acme", TenantActive: true, RoleCode: "todo_user", Source: "local_override", MembershipActive: true},
		{TenantID: 1, TenantSlug: "acme", TenantDisplayName: "Acme", TenantActive: true, RoleCode: "docs_reader", Source: "local_override", MembershipActive: true},
	}

	got := tenantAccessFromRows(rows, nil, []db.ListTenantRoleOverridesByUserIDRow{
		{TenantID: 1, TenantSlug: "acme", RoleCode: "todo_user", Effect: "deny"},
		{TenantID: 1, TenantSlug: "acme", RoleCode: "docs_reader", Effect: "allow"},
	})

	want := []TenantAccess{{
		ID:          1,
		Slug:        "acme",
		DisplayName: "Acme",
		Roles:       []string{"docs_reader"},
		RoleSources: []TenantRoleSource{
			{RoleCode: "docs_reader", Source: "local_override"},
			{RoleCode: "docs_reader", Source: "tenant_role_override"},
		},
	}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("tenant access = %#v, want %#v", got, want)
	}
}

func TestTenantAccessFromRowsAddsIAMGroupInheritedRoles(t *testing.T) {
	groupID := int64(42)
	groupPublicID := uuid.MustParse("01912345-6789-7abc-8def-0123456789ab")
	bindingPublicID := uuid.MustParse("01912345-6789-7abc-8def-1123456789ab")

	got := tenantAccessFromRows(nil, []db.ListInheritedTenantRoleRowsByUserIDRow{{
		TenantID:          2,
		TenantSlug:        "beta",
		TenantDisplayName: "Beta",
		TenantActive:      true,
		RoleCode:          "tenant_admin",
		GroupID:           groupID,
		GroupPublicID:     groupPublicID,
		GroupName:         "ops-admins",
		BindingPublicID:   bindingPublicID,
	}}, nil)

	want := []TenantAccess{{
		ID:          2,
		Slug:        "beta",
		DisplayName: "Beta",
		Roles:       []string{"tenant_admin"},
		RoleSources: []TenantRoleSource{{
			RoleCode:        "tenant_admin",
			Source:          "iam_group",
			GroupID:         &groupID,
			GroupPublicID:   groupPublicID.String(),
			GroupName:       "ops-admins",
			BindingPublicID: bindingPublicID.String(),
		}},
	}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("tenant access = %#v, want %#v", got, want)
	}
}

func TestIsSupportedTenantRole(t *testing.T) {
	for _, role := range []string{"tenant_admin", "tenant_user", "tenant_viewer", "tenant_contractor"} {
		if !IsSupportedTenantRole(role) {
			t.Fatalf("IsSupportedTenantRole(%q) = false, want true", role)
		}
	}
	if IsSupportedTenantRole("platform_system_admin") {
		t.Fatal("IsSupportedTenantRole(platform_system_admin) = true, want false")
	}
}
