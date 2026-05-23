package service

import (
	"errors"
	"testing"
)

func TestNormalizeIAMGroupInputRequiresScopeTenantShape(t *testing.T) {
	tenantID := int64(1)
	tests := []struct {
		name  string
		input IAMGroupInput
	}{
		{
			name: "platform group with tenant",
			input: IAMGroupInput{
				TenantID:  &tenantID,
				ScopeType: IAMGroupScopePlatform,
				GroupType: IAMGroupTypeAccess,
				Name:      "ops",
			},
		},
		{
			name: "tenant group without tenant",
			input: IAMGroupInput{
				ScopeType: IAMGroupScopeTenant,
				GroupType: IAMGroupTypeAccess,
				Name:      "ops",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := normalizeIAMGroupInput(tt.input, true); !errors.Is(err, ErrIAMGroupInvalidInput) {
				t.Fatalf("normalizeIAMGroupInput() error = %v, want %v", err, ErrIAMGroupInvalidInput)
			}
		})
	}
}

func TestNormalizeIAMGroupInputDefaultsAndNormalizes(t *testing.T) {
	got, err := normalizeIAMGroupInput(IAMGroupInput{
		ScopeType:   " Platform ",
		GroupType:   " Access ",
		Name:        " Engineering ",
		DisplayName: " Engineering Team ",
		Description: " Team members ",
	}, true)
	if err != nil {
		t.Fatalf("normalizeIAMGroupInput() error = %v", err)
	}
	if got.ScopeType != IAMGroupScopePlatform || got.GroupType != IAMGroupTypeAccess || got.Name != "engineering" || got.Source != IAMGroupSourceLocal {
		t.Fatalf("normalized input = %#v", got)
	}
	if got.DisplayName != "Engineering Team" || got.Description != "Team members" {
		t.Fatalf("normalized display fields = %#v", got)
	}
}

func TestNormalizeIAMGroupInputRejectsSystemGroup(t *testing.T) {
	_, err := normalizeIAMGroupInput(IAMGroupInput{
		ScopeType: IAMGroupScopePlatform,
		GroupType: IAMGroupTypeSystem,
		Name:      "system.dataset-managers",
		Source:    IAMGroupSourceSystem,
	}, true)
	if !errors.Is(err, ErrIAMGroupSystem) {
		t.Fatalf("normalizeIAMGroupInput() error = %v, want %v", err, ErrIAMGroupSystem)
	}
}

func TestValidateIAMGroupTenantBindingScope(t *testing.T) {
	tenantID := int64(10)
	tests := []struct {
		name        string
		group       IAMGroup
		scopeTenant int64
		wantErr     error
	}{
		{
			name: "platform group may bind to tenant",
			group: IAMGroup{
				ScopeType: IAMGroupScopePlatform,
				Status:    IAMGroupStatusActive,
			},
			scopeTenant: tenantID,
		},
		{
			name: "tenant group may bind to its own tenant",
			group: IAMGroup{
				TenantID:  &tenantID,
				ScopeType: IAMGroupScopeTenant,
				Status:    IAMGroupStatusActive,
			},
			scopeTenant: tenantID,
		},
		{
			name: "tenant group cannot bind to another tenant",
			group: IAMGroup{
				TenantID:  &tenantID,
				ScopeType: IAMGroupScopeTenant,
				Status:    IAMGroupStatusActive,
			},
			scopeTenant: 20,
			wantErr:     ErrIAMGroupBindingScope,
		},
		{
			name: "archived group is hidden",
			group: IAMGroup{
				ScopeType: IAMGroupScopePlatform,
				Status:    IAMGroupStatusArchived,
			},
			scopeTenant: tenantID,
			wantErr:     ErrIAMGroupNotFound,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateIAMGroupTenantBindingScope(tt.group, tt.scopeTenant)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("validateIAMGroupTenantBindingScope() error = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestNormalizeIAMGroupBindingInputs(t *testing.T) {
	got, err := normalizeIAMGroupBindingInputs([]IAMGroupBindingInput{
		{RoleCode: " Tenant_Admin "},
		{RoleCode: "tenant_viewer"},
		{RoleCode: "tenant_admin"},
	})
	if err != nil {
		t.Fatalf("normalizeIAMGroupBindingInputs() error = %v", err)
	}
	want := []IAMGroupBindingInput{
		{RoleCode: "tenant_admin"},
		{RoleCode: "tenant_viewer"},
	}
	if len(got) != len(want) {
		t.Fatalf("normalized bindings = %#v, want %#v", got, want)
	}
	for i := range want {
		if got[i].RoleCode != want[i].RoleCode {
			t.Fatalf("normalized bindings = %#v, want %#v", got, want)
		}
	}

	if _, err := normalizeIAMGroupBindingInputs([]IAMGroupBindingInput{{RoleCode: "platform_system_admin"}}); !errors.Is(err, ErrIAMGroupBindingRole) {
		t.Fatalf("normalizeIAMGroupBindingInputs() error = %v, want %v", err, ErrIAMGroupBindingRole)
	}
}
