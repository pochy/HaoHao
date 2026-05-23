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
