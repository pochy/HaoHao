package service

import (
	"errors"
	"testing"
	"time"

	db "example.com/haohao/backend/internal/db"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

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

func TestEffectivePermissionConditionDecisionsMissingStepUpDoesNotDeny(t *testing.T) {
	item, ok := IAMActionCatalogForCheck(DataResourceDataset, DataActionExport)
	if !ok {
		t.Fatal("dataset export catalog item not found")
	}
	decisions := effectivePermissionConditionDecisions(item, []EffectiveResourcePermissionSource{{
		PermissionID: "grant-1",
		ResourceType: DataResourceDataset,
		Action:       DataActionExport,
		Source:       "direct",
		Effective:    true,
		Conditions:   IAMPolicyConditions{},
	}})
	if len(decisions) != 1 {
		t.Fatalf("condition decisions = %#v", decisions)
	}
	if decisions[0].Condition != IAMActionConditionStepUp || decisions[0].Decision != "missing" {
		t.Fatalf("condition decision = %#v", decisions[0])
	}
}

func TestEvaluateIAMPolicyConditionsRuntime(t *testing.T) {
	expiresAt := time.Date(2026, 6, 30, 0, 0, 0, 0, time.UTC)
	conditions := IAMPolicyConditions{
		ExpiresAt:               &expiresAt,
		RequiresStepUp:          true,
		AllowedClientIPCIDRs:    []string{"192.0.2.0/24"},
		ResourceClassifications: []string{"restricted"},
		ResourceTags:            []string{"finance"},
		AllowedTriggerKinds:     []string{"manual"},
	}
	ok, decisions := evaluateIAMPolicyConditions(conditions, IAMConditionEvaluationContext{
		Now:             expiresAt.Add(-time.Hour),
		ClientIP:        "192.0.2.10",
		StepUpSatisfied: true,
		TriggerKind:     "manual",
		ResourceAttributes: IAMResourceAttributes{
			Classifications: []string{"restricted"},
			Tags:            []string{"finance"},
		},
	})
	if !ok || len(decisions) != 6 {
		t.Fatalf("condition evaluation = ok:%v decisions:%#v", ok, decisions)
	}
	ok, decisions = evaluateIAMPolicyConditions(conditions, IAMConditionEvaluationContext{
		Now:             expiresAt.Add(-time.Hour),
		ClientIP:        "198.51.100.10",
		StepUpSatisfied: true,
		TriggerKind:     "scheduled",
		ResourceAttributes: IAMResourceAttributes{
			Classifications: []string{"public"},
			Tags:            []string{"finance"},
		},
	})
	if ok {
		t.Fatalf("condition evaluation should deny: %#v", decisions)
	}
}

func TestEffectivePermissionRuntimeConditionDecisions(t *testing.T) {
	got := effectivePermissionRuntimeConditionDecisions(EffectiveResourcePermissionSource{
		Source:          "iam_group",
		PermissionID:    "permission-1",
		BindingPublicID: "binding-1",
	}, []IAMConditionDecision{{
		Condition: "resourceTags",
		Decision:  "denied",
		Reason:    "tag_not_matched",
	}})
	if len(got) != 1 {
		t.Fatalf("runtime condition decisions = %#v", got)
	}
	if got[0].Condition != "resourceTags" || got[0].Decision != "denied" || got[0].Reason != "tag_not_matched" {
		t.Fatalf("runtime condition decision = %#v", got[0])
	}
	if got[0].Source != "iam_group" || got[0].PermissionID != "permission-1" || got[0].BindingPublicID != "binding-1" {
		t.Fatalf("runtime condition decision source = %#v", got[0])
	}
}

func TestAccessReviewRemediationConditionMissingGroupBindingAvailable(t *testing.T) {
	svc := NewEffectivePermissionService(nil, nil)
	got := svc.accessReviewRemediationForItem(AccessReviewReportItem{
		Fingerprint:     "fp",
		ReviewKind:      "condition_missing",
		BindingPublicID: uuid.NewString(),
		source:          "iam_group",
	}, AccessReviewRemediationInput{})
	if got.Action != "add_required_condition" || got.Status != "available" {
		t.Fatalf("remediation option = %#v", got)
	}
}

func TestAccessReviewRemediationConditionMissingDirectGrantUnsupported(t *testing.T) {
	svc := NewEffectivePermissionService(nil, nil)
	got := svc.accessReviewRemediationForItem(AccessReviewReportItem{
		Fingerprint:   "fp",
		ReviewKind:    "condition_missing",
		principalType: "user",
		source:        "direct",
	}, AccessReviewRemediationInput{})
	if got.Status != "not_supported" {
		t.Fatalf("remediation option = %#v", got)
	}
}

func TestAccessReviewRemediationOverbroadGrantRequiresTargetGroup(t *testing.T) {
	svc := NewEffectivePermissionService(nil, nil)
	item := AccessReviewReportItem{
		Fingerprint:   "fp",
		ReviewKind:    "overbroad_grant",
		principalType: "user",
		source:        "direct",
	}
	got := svc.accessReviewRemediationForItem(item, AccessReviewRemediationInput{})
	if got.Status != "requires_input" || len(got.RequiredInputs) != 1 || got.RequiredInputs[0] != "targetGroupPublicId" {
		t.Fatalf("remediation option without target group = %#v", got)
	}
	got = svc.accessReviewRemediationForItem(item, AccessReviewRemediationInput{TargetGroupPublicID: uuid.NewString()})
	if got.Status != "available" || got.Action != "create_group_binding" {
		t.Fatalf("remediation option with target group = %#v", got)
	}
}

func TestAccessReviewStepUpConditionPreservesExistingConditions(t *testing.T) {
	expiresAt := time.Now().Add(24 * time.Hour).UTC().Truncate(time.Second)
	conditions, err := normalizeIAMPolicyConditions(&expiresAt, &IAMPolicyConditions{
		AllowedClientIPCIDRs: []string{"192.0.2.0/24"},
	})
	if err != nil {
		t.Fatalf("normalizeIAMPolicyConditions() error = %v", err)
	}
	conditions.RequiresStepUp = true
	normalized, err := normalizeIAMPolicyConditions(&expiresAt, &conditions)
	if err != nil {
		t.Fatalf("normalizeIAMPolicyConditions() error = %v", err)
	}
	if !normalized.RequiresStepUp || len(normalized.AllowedClientIPCIDRs) != 1 || normalized.ExpiresAt == nil || !normalized.ExpiresAt.Equal(expiresAt) {
		t.Fatalf("normalized conditions = %#v", normalized)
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

func TestIAMActionCatalogLookup(t *testing.T) {
	pipelineRun, ok := IAMActionCatalogForIAMBinding(IAMRolePolicyDataAccess, IAMGroupScopeDataPipeline, DataActionRun)
	if !ok || pipelineRun.Action != "data.pipeline.run" || pipelineRun.Sensitivity != IAMActionSensitivityHighRisk {
		t.Fatalf("pipeline run catalog item = %#v, ok=%v", pipelineRun, ok)
	}

	datasetExport, ok := IAMActionCatalogForDirectGrant(DataResourceDataset, DataActionExport)
	if !ok || datasetExport.Action != "data.dataset.export" || len(datasetExport.RequiredConditions) != 1 || datasetExport.RequiredConditions[0] != IAMActionConditionStepUp {
		t.Fatalf("dataset export catalog item = %#v, ok=%v", datasetExport, ok)
	}

	scopeView, ok := IAMActionCatalogForIAMBinding(IAMRolePolicyDataAccess, IAMGroupScopeDataScope, DataActionView)
	if !ok || scopeView.Action != "data.scope.view" || len(scopeView.OpenFGARelations) != 3 {
		t.Fatalf("data scope view catalog item = %#v, ok=%v", scopeView, ok)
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
		{PermissionKind: "data_access_permission", PrincipalType: "group", Source: "iam_group"},
		{PermissionKind: "data_access_permission", PrincipalType: "user", Source: "local"},
	}
	got := summarizeSensitivePermissionReportItems(items)
	if got.Total != 4 ||
		got.UserPrincipalCount != 2 ||
		got.GroupPrincipalCount != 2 ||
		got.TenantRoleCount != 1 ||
		got.DrivePermissionCount != 1 ||
		got.DataPermissionCount != 2 ||
		got.DirectSourceCount != 2 ||
		got.IAMGroupSourceCount != 2 ||
		got.OtherGroupSourceCount != 0 {
		t.Fatalf("sensitive permission summary = %#v", got)
	}
}

func TestNormalizeUnusedGroupReportFilter(t *testing.T) {
	got := normalizeUnusedGroupReportFilter(UnusedGroupReportFilter{})
	if got.Reason != "all" || got.Source != "all" || got.StaleDays != 90 || got.Limit != 200 || got.IncludeSystem {
		t.Fatalf("default unused group filter = %#v", got)
	}

	got = normalizeUnusedGroupReportFilter(UnusedGroupReportFilter{
		Reason:        "sync_error",
		Source:        IAMGroupSourceSCIM,
		IncludeSystem: true,
		StaleDays:     5000,
		Limit:         2000,
	})
	if got.Reason != "sync_error" || got.Source != IAMGroupSourceSCIM || !got.IncludeSystem || got.StaleDays != 3650 || got.Limit != 1000 {
		t.Fatalf("bounded unused group filter = %#v", got)
	}

	got = normalizeUnusedGroupReportFilter(UnusedGroupReportFilter{Reason: "unknown", Source: "system", StaleDays: -1, Limit: -1})
	if got.Reason != "all" || got.Source != IAMGroupSourceSystem || got.StaleDays != 90 || got.Limit != 200 {
		t.Fatalf("fallback unused group filter = %#v", got)
	}
}

func TestUnusedGroupReasons(t *testing.T) {
	now := time.Date(2026, 5, 24, 12, 0, 0, 0, time.UTC)
	row := db.ListUnusedIAMGroupReportRowsRow{
		GroupPublicID:         uuid.New(),
		Name:                  "stale-empty",
		DisplayName:           "Stale Empty",
		GroupType:             IAMGroupTypeAccess,
		Source:                IAMGroupSourceLocal,
		ActiveMemberCount:     0,
		ActiveOwnerCount:      0,
		BindingCount:          1,
		EffectiveBindingCount: 0,
		SyncErrorCount:        1,
		LastActivityAt:        pgtype.Timestamptz{Time: now.AddDate(0, 0, -91), Valid: true},
	}
	got := unusedGroupReasons(row, now.AddDate(0, 0, -90))
	want := []string{"no_active_members", "no_owners", "no_effective_bindings", "sync_error", "stale"}
	if len(got) != len(want) {
		t.Fatalf("unused group reasons = %#v, want %#v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("unused group reasons = %#v, want %#v", got, want)
		}
	}

	row.ActiveMemberCount = 1
	row.ActiveOwnerCount = 1
	row.EffectiveBindingCount = 1
	row.SyncErrorCount = 0
	row.LastActivityAt = pgtype.Timestamptz{Time: now, Valid: true}
	if got := unusedGroupReasons(row, now.AddDate(0, 0, -90)); len(got) != 0 {
		t.Fatalf("healthy group reasons = %#v, want empty", got)
	}
}

func TestUnusedGroupReportSummary(t *testing.T) {
	items := []UnusedGroupReportItem{
		{Source: IAMGroupSourceLocal, Reasons: []string{"no_active_members", "no_bindings"}},
		{Source: IAMGroupSourceSCIM, Reasons: []string{"sync_error"}},
		{Source: IAMGroupSourceZitadel, Reasons: []string{"stale", "no_owners"}},
		{Source: IAMGroupSourceSystem, Reasons: []string{"no_effective_bindings"}},
	}
	got := summarizeUnusedGroupReportItems(items)
	if got.Total != 4 ||
		got.NoActiveMembersCount != 1 ||
		got.NoOwnersCount != 1 ||
		got.NoBindingsCount != 1 ||
		got.NoEffectiveBindingsCount != 1 ||
		got.SyncErrorCount != 1 ||
		got.StaleCount != 1 ||
		got.LocalSourceCount != 1 ||
		got.SCIMSourceCount != 1 ||
		got.ProviderClaimSourceCount != 1 ||
		got.SystemSourceCount != 1 {
		t.Fatalf("unused group summary = %#v", got)
	}
}

func TestNormalizeAccessReviewReportFilter(t *testing.T) {
	got := normalizeAccessReviewReportFilter(AccessReviewReportFilter{})
	if got.Focus != "all" || got.StaleDays != 90 || got.Limit != 200 || got.IncludeSystem {
		t.Fatalf("default access review filter = %#v", got)
	}

	got = normalizeAccessReviewReportFilter(AccessReviewReportFilter{Focus: "unused_groups", IncludeSystem: true, StaleDays: 5000, Limit: 2000})
	if got.Focus != "unused_groups" || !got.IncludeSystem || got.StaleDays != 3650 || got.Limit != 1000 {
		t.Fatalf("bounded access review filter = %#v", got)
	}

	got = normalizeAccessReviewReportFilter(AccessReviewReportFilter{Focus: "unknown", StaleDays: -1, Limit: -1})
	if got.Focus != "all" || got.StaleDays != 90 || got.Limit != 200 {
		t.Fatalf("fallback access review filter = %#v", got)
	}

	got = normalizeAccessReviewReportFilter(AccessReviewReportFilter{Focus: "break_glass_usage"})
	if got.Focus != "break_glass_usage" {
		t.Fatalf("new access review focus = %#v", got)
	}
}

func TestNormalizeAccessReviewDecisionInput(t *testing.T) {
	got, err := normalizeAccessReviewDecisionInput(AccessReviewDecisionInput{
		Status: " Remediation_Required ",
		Note:   " Needs owner confirmation ",
	})
	if err != nil {
		t.Fatalf("normalizeAccessReviewDecisionInput() error = %v", err)
	}
	if got.Status != AccessReviewDecisionRemediationRequired || got.Note != "Needs owner confirmation" {
		t.Fatalf("normalized decision = %#v", got)
	}

	if _, err := normalizeAccessReviewDecisionInput(AccessReviewDecisionInput{Status: "unknown"}); !errors.Is(err, ErrEffectivePermissionInvalidInput) {
		t.Fatalf("normalizeAccessReviewDecisionInput() error = %v, want %v", err, ErrEffectivePermissionInvalidInput)
	}
}

func TestAccessReviewFingerprintStableAndDistinct(t *testing.T) {
	item := AccessReviewReportItem{
		ReviewKind:       "sensitive_permission",
		SubjectType:      "user",
		SubjectPublicID:  "user-1",
		Finding:          "sensitive_permission",
		PermissionKind:   "drive_permission",
		RoleCode:         "editor",
		ResourceType:     "drive_file",
		ResourcePublicID: "file-1",
		Reasons:          []string{"b", "a"},
	}
	reordered := item
	reordered.Reasons = []string{"a", "b"}
	if accessReviewFingerprint(item) != accessReviewFingerprint(reordered) {
		t.Fatalf("fingerprint changed for reordered reasons")
	}
	changed := item
	changed.RoleCode = "owner"
	if accessReviewFingerprint(item) == accessReviewFingerprint(changed) {
		t.Fatalf("fingerprint did not change for role change")
	}
}

func TestAccessReviewReportSummary(t *testing.T) {
	items := []AccessReviewReportItem{
		{ReviewKind: "sensitive_permission", Priority: "high", SubjectType: "user", DecisionStatus: AccessReviewDecisionApproved, source: "direct", principalType: "user"},
		{ReviewKind: "sensitive_permission", Priority: "high", SubjectType: "group", source: "iam_group", principalType: "group"},
		{ReviewKind: "unused_group", Priority: "medium", SubjectType: "group"},
		{ReviewKind: "boundary_violation", Priority: "high", SubjectType: "user"},
		{ReviewKind: "condition_missing", Priority: "high", SubjectType: "group"},
		{ReviewKind: "overbroad_grant", Priority: "high", SubjectType: "user"},
		{ReviewKind: "break_glass_usage", Priority: "high", SubjectType: "user"},
	}
	got := summarizeAccessReviewReportItems(items)
	if got.Total != 7 ||
		got.SensitivePermissionItemCount != 2 ||
		got.UnusedGroupItemCount != 1 ||
		got.BoundaryViolationItemCount != 1 ||
		got.ConditionMissingItemCount != 1 ||
		got.OverbroadGrantItemCount != 1 ||
		got.BreakGlassUsageItemCount != 1 ||
		got.HighPriorityCount != 6 ||
		got.MediumPriorityCount != 1 ||
		got.UserSubjectCount != 4 ||
		got.GroupSubjectCount != 3 ||
		got.DirectSensitivePrincipalCount != 1 ||
		got.ReviewedItemCount != 1 ||
		got.PendingItemCount != 6 {
		t.Fatalf("access review summary = %#v", got)
	}
}

func TestAccessReviewItemMapping(t *testing.T) {
	sensitive := accessReviewSensitiveItem(SensitivePermissionReportItem{
		PermissionKind:    "drive_permission",
		PrincipalType:     "user",
		PrincipalPublicID: "user-1",
		PrincipalName:     "Target User",
		Source:            "direct",
		RoleCode:          "editor",
	})
	if sensitive.ReviewKind != "sensitive_permission" ||
		sensitive.Priority != "high" ||
		sensitive.Recommendation != "review_or_move_direct_grant_to_group" {
		t.Fatalf("sensitive access review item = %#v", sensitive)
	}

	unused := accessReviewUnusedGroupItem(UnusedGroupReportItem{
		GroupPublicID: "group-1",
		Name:          "sync-error",
		DisplayName:   "Sync Error",
		Source:        IAMGroupSourceSCIM,
		Reasons:       []string{"sync_error"},
	})
	if unused.ReviewKind != "unused_group" ||
		unused.Priority != "high" ||
		unused.Recommendation != "fix_sync_or_revoke_stale_binding" {
		t.Fatalf("unused access review item = %#v", unused)
	}

	conditionMissing, ok := accessReviewConditionMissingItem(SensitivePermissionReportItem{
		PermissionKind:    "data_access_permission",
		PrincipalType:     "group",
		PrincipalPublicID: "group-1",
		PrincipalName:     "Data Exporters",
		Source:            "iam_group",
		RoleCode:          DataActionExport,
		Action:            DataActionExport,
		ResourceType:      DataResourceDataset,
	})
	if !ok || conditionMissing.ReviewKind != "condition_missing" || !accessReviewReasonContains(conditionMissing.Reasons, "missing_step_up") {
		t.Fatalf("condition missing access review item = %#v, ok=%v", conditionMissing, ok)
	}

	overbroad, ok := accessReviewOverbroadGrantItem(SensitivePermissionReportItem{
		PermissionKind:    "tenant_role",
		PrincipalType:     "user",
		PrincipalPublicID: "user-1",
		PrincipalName:     "Tenant Admin",
		Source:            "direct",
		RoleCode:          "tenant_admin",
	})
	if !ok || overbroad.ReviewKind != "overbroad_grant" || !accessReviewReasonContains(overbroad.Reasons, "direct_tenant_admin") {
		t.Fatalf("overbroad access review item = %#v, ok=%v", overbroad, ok)
	}
}

func TestBreakGlassUsageAction(t *testing.T) {
	if !breakGlassUsageAction("drive.admin_content_access.start") ||
		!breakGlassUsageAction("support_access.start") ||
		!breakGlassUsageAction("tenant_data_export.download") {
		t.Fatal("expected break-glass usage action")
	}
	if breakGlassUsageAction("drive.admin_content_access.denied") {
		t.Fatal("denied break-glass action should not count as usage")
	}
}
