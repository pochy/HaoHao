package service

import (
	"errors"
	"testing"
	"time"

	db "example.com/haohao/backend/internal/db"

	"github.com/jackc/pgx/v5/pgtype"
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

func TestNormalizeIAMPolicyConditionsExpiresAtCompatibility(t *testing.T) {
	expiresAt := time.Date(2026, 6, 30, 23, 59, 59, 0, time.UTC)
	conditionsAt := expiresAt
	conditions, err := normalizeIAMPolicyConditions(&expiresAt, &IAMPolicyConditions{ExpiresAt: &conditionsAt})
	if err != nil {
		t.Fatalf("normalizeIAMPolicyConditions() error = %v", err)
	}
	if conditions.ExpiresAt == nil || !conditions.ExpiresAt.Equal(expiresAt) {
		t.Fatalf("conditions.expiresAt = %#v, want %v", conditions.ExpiresAt, expiresAt)
	}
}

func TestNormalizeIAMPolicyConditionsRejectsConflictingExpiresAt(t *testing.T) {
	expiresAt := time.Date(2026, 6, 30, 23, 59, 59, 0, time.UTC)
	conditionsAt := expiresAt.Add(time.Hour)
	if _, err := normalizeIAMPolicyConditions(&expiresAt, &IAMPolicyConditions{ExpiresAt: &conditionsAt}); !errors.Is(err, ErrIAMGroupInvalidInput) {
		t.Fatalf("normalizeIAMPolicyConditions() error = %v, want %v", err, ErrIAMGroupInvalidInput)
	}
}

func TestNormalizeIAMPolicyConditionsCIDRsAndTriggerKinds(t *testing.T) {
	conditions, err := normalizeIAMPolicyConditions(nil, &IAMPolicyConditions{
		AllowedClientIPCIDRs: []string{" 203.0.113.1/24 ", "203.0.113.0/24"},
		AllowedTriggerKinds:  []string{"Manual", "scheduled", "manual"},
	})
	if err != nil {
		t.Fatalf("normalizeIAMPolicyConditions() error = %v", err)
	}
	if got := conditions.AllowedClientIPCIDRs; len(got) != 1 || got[0] != "203.0.113.0/24" {
		t.Fatalf("AllowedClientIPCIDRs = %#v", got)
	}
	if got := conditions.AllowedTriggerKinds; len(got) != 2 || got[0] != "manual" || got[1] != "scheduled" {
		t.Fatalf("AllowedTriggerKinds = %#v", got)
	}
}

func TestNormalizeIAMPolicyConditionsRejectsInvalidTriggerKind(t *testing.T) {
	if _, err := normalizeIAMPolicyConditions(nil, &IAMPolicyConditions{AllowedTriggerKinds: []string{"webhook"}}); !errors.Is(err, ErrIAMGroupInvalidInput) {
		t.Fatalf("normalizeIAMPolicyConditions() error = %v, want %v", err, ErrIAMGroupInvalidInput)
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

func TestNormalizeIAMGroupJoinRequestInput(t *testing.T) {
	expiresAt := time.Now().Add(time.Hour)
	got, err := normalizeIAMGroupJoinRequestInput(IAMGroupJoinRequestInput{
		Reason:             " Please add me ",
		RequestedExpiresAt: &expiresAt,
	})
	if err != nil {
		t.Fatalf("normalizeIAMGroupJoinRequestInput() error = %v", err)
	}
	if got.Reason != "Please add me" || got.RequestedExpiresAt != &expiresAt {
		t.Fatalf("normalized join request = %#v", got)
	}

	past := time.Now().Add(-time.Hour)
	if _, err := normalizeIAMGroupJoinRequestInput(IAMGroupJoinRequestInput{RequestedExpiresAt: &past}); !errors.Is(err, ErrIAMGroupInvalidInput) {
		t.Fatalf("normalizeIAMGroupJoinRequestInput() past expiry error = %v, want %v", err, ErrIAMGroupInvalidInput)
	}
}

func TestNormalizeIAMGroupJoinRequestStatusFilter(t *testing.T) {
	got, err := normalizeIAMGroupJoinRequestStatusFilter(" Approved ")
	if err != nil {
		t.Fatalf("normalizeIAMGroupJoinRequestStatusFilter() error = %v", err)
	}
	if got != IAMGroupJoinRequestStatusApproved {
		t.Fatalf("status = %q, want %q", got, IAMGroupJoinRequestStatusApproved)
	}
	got, err = normalizeIAMGroupJoinRequestStatusFilter("all")
	if err != nil {
		t.Fatalf("normalizeIAMGroupJoinRequestStatusFilter(all) error = %v", err)
	}
	if got != "" {
		t.Fatalf("status all = %q, want empty", got)
	}
	if _, err := normalizeIAMGroupJoinRequestStatusFilter("unknown"); !errors.Is(err, ErrIAMGroupInvalidInput) {
		t.Fatalf("normalizeIAMGroupJoinRequestStatusFilter() error = %v, want %v", err, ErrIAMGroupInvalidInput)
	}
}

func TestEnsureIAMGroupMutableRejectsExternallyManagedGroup(t *testing.T) {
	if err := ensureIAMGroupMutable(IAMGroup{Source: IAMGroupSourceSCIM}); !errors.Is(err, ErrIAMGroupExternal) {
		t.Fatalf("ensureIAMGroupMutable() error = %v, want %v", err, ErrIAMGroupExternal)
	}
	if err := ensureIAMGroupMutable(IAMGroup{Source: IAMGroupSourceLocal}); err != nil {
		t.Fatalf("ensureIAMGroupMutable() local error = %v", err)
	}
}

func TestIAMGroupBindingRevocable(t *testing.T) {
	for _, status := range []string{IAMGroupBindingStatusActive, IAMGroupBindingStatusPendingSync} {
		if !iamGroupBindingRevocable(status) {
			t.Fatalf("iamGroupBindingRevocable(%q) = false, want true", status)
		}
	}
	if iamGroupBindingRevocable(IAMGroupBindingStatusRevoked) {
		t.Fatalf("iamGroupBindingRevocable(%q) = true, want false", IAMGroupBindingStatusRevoked)
	}
}

func TestIAMGroupTupleWithExpiry(t *testing.T) {
	expiresAt := time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)
	tuple := iamGroupMemberTuple(IAMGroup{PublicID: "group-1"}, "user-1", &expiresAt)
	if tuple.Condition == nil || tuple.Condition.Name != "not_expired" {
		t.Fatalf("condition = %#v, want not_expired", tuple.Condition)
	}
	if tuple.Condition.Context["expires_at"] != expiresAt {
		t.Fatalf("expires_at context = %#v, want %#v", tuple.Condition.Context["expires_at"], expiresAt)
	}
}

func TestEffectiveIAMGroupBindingMembershipExpired(t *testing.T) {
	now := time.Date(2026, 5, 2, 0, 0, 0, 0, time.UTC)
	active, reason := effectiveIAMGroupBinding(db.ListEffectiveIAMGroupBindingRowsRow{
		GroupStatus:     IAMGroupStatusActive,
		Status:          IAMGroupBindingStatusActive,
		MemberExpiresAt: pgtype.Timestamptz{Time: now.Add(-time.Hour), Valid: true},
	}, true, now)
	if active || reason != "membership_expired" {
		t.Fatalf("effectiveIAMGroupBinding() = %v/%q, want false/membership_expired", active, reason)
	}
}

func TestNormalizeInt64Set(t *testing.T) {
	got := normalizeInt64Set([]int64{3, 0, 2, 3, -1, 1})
	want := []int64{1, 2, 3}
	if len(got) != len(want) {
		t.Fatalf("normalizeInt64Set() = %#v, want %#v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("normalizeInt64Set() = %#v, want %#v", got, want)
		}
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

func TestNormalizeIAMGroupDriveBindingInput(t *testing.T) {
	got, err := normalizeIAMGroupDriveBindingInput(IAMGroupDriveBindingInput{
		ScopeType:        " Drive_File ",
		ResourcePublicID: " 019e54e2-752a-7d0c-bdea-3421fd550577 ",
		RoleCode:         " Viewer ",
	})
	if err != nil {
		t.Fatalf("normalizeIAMGroupDriveBindingInput() error = %v", err)
	}
	if got.ScopeType != IAMGroupScopeDriveFile || got.RoleCode != string(DriveRoleViewer) || got.ResourcePublicID != "019e54e2-752a-7d0c-bdea-3421fd550577" {
		t.Fatalf("normalized drive binding = %#v", got)
	}

	if _, err := normalizeIAMGroupDriveBindingInput(IAMGroupDriveBindingInput{ScopeType: "dataset", ResourcePublicID: "x", RoleCode: "viewer"}); !errors.Is(err, ErrIAMGroupBindingScope) {
		t.Fatalf("normalizeIAMGroupDriveBindingInput() error = %v, want %v", err, ErrIAMGroupBindingScope)
	}
	if _, err := normalizeIAMGroupDriveBindingInput(IAMGroupDriveBindingInput{ScopeType: IAMGroupScopeDriveFile, ResourcePublicID: "x", RoleCode: "can_view"}); !errors.Is(err, ErrIAMGroupBindingRole) {
		t.Fatalf("normalizeIAMGroupDriveBindingInput() error = %v, want %v", err, ErrIAMGroupBindingRole)
	}
}

func TestNormalizeIAMGroupDataAccessBindingInput(t *testing.T) {
	got, err := normalizeIAMGroupDataAccessBindingInput(IAMGroupDataAccessBindingInput{
		ScopeType:        " Dataset ",
		ResourcePublicID: " 019e54e2-752a-7d0c-bdea-3421fd550577 ",
		RoleCode:         " Can_Query ",
	})
	if err != nil {
		t.Fatalf("normalizeIAMGroupDataAccessBindingInput() error = %v", err)
	}
	if got.ScopeType != IAMGroupScopeDataset || got.RoleCode != DataActionQuery || got.ResourcePublicID != "019e54e2-752a-7d0c-bdea-3421fd550577" {
		t.Fatalf("normalized data access binding = %#v", got)
	}

	got, err = normalizeIAMGroupDataAccessBindingInput(IAMGroupDataAccessBindingInput{
		ScopeType: IAMGroupScopeDataPipeline,
		RoleCode:  "can_manage",
	})
	if !errors.Is(err, ErrIAMGroupDataResource) {
		t.Fatalf("normalizeIAMGroupDataAccessBindingInput() error = %v, want %v", err, ErrIAMGroupDataResource)
	}
	got, err = normalizeIAMGroupDataAccessBindingInput(IAMGroupDataAccessBindingInput{
		ScopeType:        IAMGroupScopeDataPipeline,
		ResourcePublicID: "019e54e2-752a-7d0c-bdea-3421fd550577",
		RoleCode:         "can_manage",
	})
	if err != nil {
		t.Fatalf("normalizeIAMGroupDataAccessBindingInput() can_manage error = %v", err)
	}
	if got.RoleCode != DataActionManagePermissions {
		t.Fatalf("pipeline can_manage alias normalized to %q, want %q", got.RoleCode, DataActionManagePermissions)
	}

	if _, err := normalizeIAMGroupDataAccessBindingInput(IAMGroupDataAccessBindingInput{ScopeType: IAMGroupScopeDataset, ResourcePublicID: "x", RoleCode: DataActionRun}); !errors.Is(err, ErrIAMGroupBindingRole) {
		t.Fatalf("normalizeIAMGroupDataAccessBindingInput() error = %v, want %v", err, ErrIAMGroupBindingRole)
	}
	if _, err := normalizeIAMGroupDataAccessBindingInput(IAMGroupDataAccessBindingInput{ScopeType: IAMGroupScopeDataScope, ResourcePublicID: "x", RoleCode: DataActionView}); !errors.Is(err, ErrIAMGroupDataResource) {
		t.Fatalf("normalizeIAMGroupDataAccessBindingInput() error = %v, want %v", err, ErrIAMGroupDataResource)
	}
}

func TestIAMGroupDriveBindingTuple(t *testing.T) {
	group := IAMGroup{PublicID: "group-public-id"}
	binding := IAMGroupDriveBinding{
		ScopeType:             IAMGroupScopeDriveFile,
		ScopeResourcePublicID: "file-public-id",
		RoleCode:              string(DriveRoleViewer),
	}

	got := iamGroupDriveBindingTuple(group, binding)
	want := OpenFGATuple{User: "group:group-public-id#member", Relation: "viewer", Object: "file:file-public-id"}
	if got != want {
		t.Fatalf("iamGroupDriveBindingTuple() = %#v, want %#v", got, want)
	}
}

func TestIAMGroupDataAccessBindingUsesIAMGroupMemberPrincipal(t *testing.T) {
	got := dataAccessGrantExpectedTuples(1, DataResourceDataset, "dataset-public-id", "group", "group-public-id", DataActionView, "scope-public-id", nil, "binding-public-id")
	want := []dataAccessExpectedTuple{{
		Kind:             "dataset_permission_grant",
		PublicID:         "binding-public-id:viewer",
		Status:           "active",
		Tuple:            OpenFGATuple{User: "group:group-public-id#member", Relation: "viewer", Object: "dataset:dataset-public-id"},
		ResourceType:     DataResourceDataset,
		ResourcePublicID: "dataset-public-id",
		Action:           DataActionView,
	}}
	if len(got) != len(want) {
		t.Fatalf("tuple count = %d, want %d: %#v", len(got), len(want), got)
	}
	if got[0].Tuple != want[0].Tuple || got[0].PublicID != want[0].PublicID || got[0].Kind != want[0].Kind {
		t.Fatalf("dataAccessGrantExpectedTuples() = %#v, want %#v", got, want)
	}
}

func TestIAMGroupOpenFGAWriteRequiresClient(t *testing.T) {
	svc := NewIAMGroupService(nil, nil, nil)
	err := svc.writeOpenFGATuples(nil, []OpenFGATuple{{User: "user:a", Relation: "member", Object: "group:b"}})
	if !errors.Is(err, ErrIAMGroupBindingSync) {
		t.Fatalf("writeOpenFGATuples() error = %v, want %v", err, ErrIAMGroupBindingSync)
	}
}
