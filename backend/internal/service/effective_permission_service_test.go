package service

import "testing"

func TestDriveRoleAllowsAction(t *testing.T) {
	tests := []struct {
		role   string
		action string
		want   bool
	}{
		{role: "owner", action: "can_share", want: true},
		{role: "owner", action: "can_delete", want: true},
		{role: "editor", action: "can_edit", want: true},
		{role: "editor", action: "can_share", want: false},
		{role: "viewer", action: "can_view", want: true},
		{role: "viewer", action: "can_edit", want: false},
	}
	for _, tt := range tests {
		if got := driveRoleAllowsAction(tt.role, tt.action); got != tt.want {
			t.Fatalf("driveRoleAllowsAction(%q, %q) = %v, want %v", tt.role, tt.action, got, tt.want)
		}
	}
}

func TestMatchingSourcesIncludesEffectiveExactResource(t *testing.T) {
	sources := []EffectiveResourcePermissionSource{
		{ResourceType: IAMGroupScopeDriveFile, ResourcePublicID: "file-1", RoleCode: "viewer", Effective: true},
		{ResourceType: IAMGroupScopeDriveFile, ResourcePublicID: "file-1", RoleCode: "editor", Effective: false},
		{ResourceType: IAMGroupScopeDriveFile, ResourcePublicID: "file-2", RoleCode: "owner", Effective: true},
		{ResourceType: DataResourceDataset, ResourcePublicID: "dataset-1", Action: DataActionQuery, Effective: true},
	}

	got := matchingSources(EffectivePermissionCheckInput{ResourceType: IAMGroupScopeDriveFile, ResourcePublicID: "file-1", Action: "can_view"}, sources)
	if len(got) != 1 || got[0].RoleCode != "viewer" {
		t.Fatalf("drive matching sources = %#v", got)
	}

	got = matchingSources(EffectivePermissionCheckInput{ResourceType: DataResourceDataset, ResourcePublicID: "dataset-1", Action: DataActionQuery}, sources)
	if len(got) != 1 || got[0].Action != DataActionQuery {
		t.Fatalf("data matching sources = %#v", got)
	}
}

func TestValidDataCheckAction(t *testing.T) {
	if !validDataCheckAction(DataResourceDataset, DataActionQuery) {
		t.Fatal("dataset can_query should be valid")
	}
	if validDataCheckAction(DataResourceDataset, DataActionRun) {
		t.Fatal("dataset can_run should be invalid")
	}
	if !validDataCheckAction(DataResourceScope, DataActionCreateDataset) {
		t.Fatal("data_scope can_create_dataset should be valid")
	}
	if validDataCheckAction(DataResourceScope, DataActionView) {
		t.Fatal("data_scope can_view should be invalid in Phase 6 check")
	}
}
