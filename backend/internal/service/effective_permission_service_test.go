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

func TestNormalizeDirectGrantReportFilter(t *testing.T) {
	got := normalizeDirectGrantReportFilter(DirectGrantReportFilter{})
	if got.Kind != "all" || got.Limit != 200 || got.IncludeInactive {
		t.Fatalf("default direct grant filter = %#v", got)
	}

	got = normalizeDirectGrantReportFilter(DirectGrantReportFilter{Kind: "drive_share", Limit: 2000, IncludeInactive: true})
	if got.Kind != "drive_share" || got.Limit != 1000 || !got.IncludeInactive {
		t.Fatalf("bounded direct grant filter = %#v", got)
	}

	got = normalizeDirectGrantReportFilter(DirectGrantReportFilter{Kind: "unknown", Limit: -1})
	if got.Kind != "all" || got.Limit != 200 {
		t.Fatalf("fallback direct grant filter = %#v", got)
	}
}

func TestDirectGrantReportSummary(t *testing.T) {
	items := []DirectGrantReportItem{
		{GrantKind: "tenant_role"},
		{GrantKind: "tenant_role_override"},
		{GrantKind: "drive_share"},
		{GrantKind: "data_access_grant"},
		{GrantKind: "data_access_grant"},
	}
	got := summarizeDirectGrantReportItems(items)
	if got.Total != 5 ||
		got.TenantRoleCount != 1 ||
		got.TenantRoleOverrideCount != 1 ||
		got.DriveShareCount != 1 ||
		got.DataAccessGrantCount != 2 {
		t.Fatalf("direct grant summary = %#v", got)
	}
}

func TestNormalizeSensitivePermissionReportFilter(t *testing.T) {
	got := normalizeSensitivePermissionReportFilter(SensitivePermissionReportFilter{})
	if got.Kind != "all" || got.PrincipalType != "all" || got.Limit != 200 || got.IncludeInactive {
		t.Fatalf("default sensitive permission filter = %#v", got)
	}

	got = normalizeSensitivePermissionReportFilter(SensitivePermissionReportFilter{
		Kind:            "drive_permission",
		PrincipalType:   "group",
		Limit:           2000,
		IncludeInactive: true,
	})
	if got.Kind != "drive_permission" || got.PrincipalType != "group" || got.Limit != 1000 || !got.IncludeInactive {
		t.Fatalf("bounded sensitive permission filter = %#v", got)
	}

	got = normalizeSensitivePermissionReportFilter(SensitivePermissionReportFilter{
		Kind:          "unknown",
		PrincipalType: "service_account",
		Limit:         -1,
	})
	if got.Kind != "all" || got.PrincipalType != "all" || got.Limit != 200 {
		t.Fatalf("fallback sensitive permission filter = %#v", got)
	}
}

func TestSensitivePermissionPredicates(t *testing.T) {
	if !sensitiveDriveRole("owner") || !sensitiveDriveRole("editor") {
		t.Fatal("owner and editor drive roles should be sensitive")
	}
	if sensitiveDriveRole("viewer") {
		t.Fatal("viewer drive role should not be sensitive")
	}

	if !sensitiveDataAction(DataResourceDataset, DataActionExport) {
		t.Fatal("dataset can_export should be sensitive")
	}
	if !sensitiveDataAction(DataResourceDataPipeline, DataActionRun) {
		t.Fatal("data_pipeline can_run should be sensitive")
	}
	if !sensitiveDataAction(DataResourceWorkTable, DataActionManagePermissions) {
		t.Fatal("work_table can_manage_permissions should be sensitive")
	}
	if sensitiveDataAction(DataResourceDataset, DataActionQuery) {
		t.Fatal("dataset can_query should not be sensitive")
	}
	if sensitiveDataAction(DataResourceScope, DataActionCreateDataset) {
		t.Fatal("data_scope can_create_dataset should not be included in sensitive permission report")
	}
}

func TestSensitivePermissionReportSummary(t *testing.T) {
	items := []SensitivePermissionReportItem{
		{PermissionKind: "tenant_role", PrincipalType: "user", Source: "direct"},
		{PermissionKind: "drive_permission", PrincipalType: "group", Source: "iam_group"},
		{PermissionKind: "data_access_permission", PrincipalType: "group", Source: "data_access_group"},
		{PermissionKind: "data_access_permission", PrincipalType: "user", Source: "tenant_role_override"},
	}
	got := summarizeSensitivePermissionReportItems(items)
	if got.Total != 4 ||
		got.UserPrincipalCount != 2 ||
		got.GroupPrincipalCount != 2 ||
		got.TenantRoleCount != 1 ||
		got.DrivePermissionCount != 1 ||
		got.DataPermissionCount != 2 ||
		got.DirectSourceCount != 2 ||
		got.IAMGroupSourceCount != 1 ||
		got.OtherGroupSourceCount != 1 {
		t.Fatalf("sensitive permission summary = %#v", got)
	}
}
