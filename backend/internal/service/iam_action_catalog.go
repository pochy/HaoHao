package service

const (
	IAMActionSensitivityStandard  = "standard"
	IAMActionSensitivitySensitive = "sensitive"
	IAMActionSensitivityHighRisk  = "high_risk"

	IAMActionConditionStepUp = "step_up"
)

type IAMActionCatalogItem struct {
	Action             string
	LabelKey           string
	Domain             string
	ResourceType       string
	ScopeType          string
	CheckAction        string
	IAMBindingKind     string
	IAMRoleCode        string
	DirectGrantAction  string
	OpenFGARelations   []string
	Sensitivity        string
	RequiredConditions []string
}

func IAMActionCatalog() []IAMActionCatalogItem {
	items := make([]IAMActionCatalogItem, len(iamActionCatalogItems))
	copy(items, iamActionCatalogItems)
	for i := range items {
		items[i].OpenFGARelations = append([]string(nil), iamActionCatalogItems[i].OpenFGARelations...)
		items[i].RequiredConditions = append([]string(nil), iamActionCatalogItems[i].RequiredConditions...)
	}
	return items
}

func IAMActionCatalogForIAMBinding(kind, scopeType, roleCode string) (IAMActionCatalogItem, bool) {
	for _, item := range iamActionCatalogItems {
		if item.IAMBindingKind == kind && item.ScopeType == scopeType && item.IAMRoleCode == roleCode {
			return cloneIAMActionCatalogItem(item), true
		}
	}
	return IAMActionCatalogItem{}, false
}

func IAMActionCatalogForDirectGrant(resourceType, action string) (IAMActionCatalogItem, bool) {
	for _, item := range iamActionCatalogItems {
		if item.ResourceType == resourceType && item.DirectGrantAction == action {
			return cloneIAMActionCatalogItem(item), true
		}
	}
	return IAMActionCatalogItem{}, false
}

func IAMActionCatalogForCheck(resourceType, action string) (IAMActionCatalogItem, bool) {
	for _, item := range iamActionCatalogItems {
		if item.ResourceType == resourceType && item.CheckAction == action {
			return cloneIAMActionCatalogItem(item), true
		}
	}
	return IAMActionCatalogItem{}, false
}

func IAMActionCatalogSensitivityForIAMBinding(kind, scopeType, roleCode string) string {
	if item, ok := IAMActionCatalogForIAMBinding(kind, scopeType, roleCode); ok {
		return item.Sensitivity
	}
	return IAMActionSensitivityStandard
}

func IAMActionCatalogSensitivityForDirectGrant(resourceType, action string) string {
	if item, ok := IAMActionCatalogForDirectGrant(resourceType, action); ok {
		return item.Sensitivity
	}
	return IAMActionSensitivityStandard
}

func cloneIAMActionCatalogItem(item IAMActionCatalogItem) IAMActionCatalogItem {
	item.OpenFGARelations = append([]string(nil), item.OpenFGARelations...)
	item.RequiredConditions = append([]string(nil), item.RequiredConditions...)
	return item
}

func driveCatalogItem(action, resourceType, scopeType, checkAction, roleCode, sensitivity string, requiredConditions []string) IAMActionCatalogItem {
	return IAMActionCatalogItem{
		Action:             "drive." + resourceType + "." + action,
		LabelKey:           "iamActions.drive." + resourceType + "." + action,
		Domain:             "drive",
		ResourceType:       "drive_" + resourceType,
		ScopeType:          scopeType,
		CheckAction:        checkAction,
		IAMBindingKind:     IAMRolePolicyDrive,
		IAMRoleCode:        roleCode,
		OpenFGARelations:   []string{roleCode},
		Sensitivity:        sensitivity,
		RequiredConditions: requiredConditions,
	}
}

func dataCatalogItem(action, resourceType, scopeType, checkAction, iamRoleCode, sensitivity string, requiredConditions []string, relations ...string) IAMActionCatalogItem {
	return IAMActionCatalogItem{
		Action:             "data." + resourceType + "." + action,
		LabelKey:           "iamActions.data." + resourceType + "." + action,
		Domain:             "data",
		ResourceType:       scopeType,
		ScopeType:          scopeType,
		CheckAction:        checkAction,
		IAMBindingKind:     bindingKindForIAMRoleCode(iamRoleCode),
		IAMRoleCode:        iamRoleCode,
		DirectGrantAction:  checkAction,
		OpenFGARelations:   relations,
		Sensitivity:        sensitivity,
		RequiredConditions: requiredConditions,
	}
}

func bindingKindForIAMRoleCode(roleCode string) string {
	if roleCode == "" {
		return ""
	}
	return IAMRolePolicyDataAccess
}

var iamActionCatalogItems = []IAMActionCatalogItem{
	driveCatalogItem("view", "workspace", IAMGroupScopeDriveWorkspace, "can_view", string(DriveRoleViewer), IAMActionSensitivityStandard, nil),
	driveCatalogItem("edit", "workspace", IAMGroupScopeDriveWorkspace, "can_edit", string(DriveRoleEditor), IAMActionSensitivitySensitive, nil),
	driveCatalogItem("delete", "workspace", IAMGroupScopeDriveWorkspace, "can_delete", string(DriveRoleOwner), IAMActionSensitivityHighRisk, nil),
	driveCatalogItem("share", "workspace", IAMGroupScopeDriveWorkspace, "can_share", string(DriveRoleOwner), IAMActionSensitivityHighRisk, []string{IAMActionConditionStepUp}),
	driveCatalogItem("view", "folder", IAMGroupScopeDriveFolder, "can_view", string(DriveRoleViewer), IAMActionSensitivityStandard, nil),
	driveCatalogItem("edit", "folder", IAMGroupScopeDriveFolder, "can_edit", string(DriveRoleEditor), IAMActionSensitivitySensitive, nil),
	driveCatalogItem("delete", "folder", IAMGroupScopeDriveFolder, "can_delete", string(DriveRoleOwner), IAMActionSensitivityHighRisk, nil),
	driveCatalogItem("share", "folder", IAMGroupScopeDriveFolder, "can_share", string(DriveRoleOwner), IAMActionSensitivityHighRisk, []string{IAMActionConditionStepUp}),
	driveCatalogItem("view", "file", IAMGroupScopeDriveFile, "can_view", string(DriveRoleViewer), IAMActionSensitivityStandard, nil),
	driveCatalogItem("download", "file", IAMGroupScopeDriveFile, "can_download", string(DriveRoleViewer), IAMActionSensitivityStandard, nil),
	driveCatalogItem("edit", "file", IAMGroupScopeDriveFile, "can_edit", string(DriveRoleEditor), IAMActionSensitivitySensitive, nil),
	driveCatalogItem("delete", "file", IAMGroupScopeDriveFile, "can_delete", string(DriveRoleOwner), IAMActionSensitivityHighRisk, nil),
	driveCatalogItem("share", "file", IAMGroupScopeDriveFile, "can_share", string(DriveRoleOwner), IAMActionSensitivityHighRisk, []string{IAMActionConditionStepUp}),

	dataCatalogItem("view", "dataset", IAMGroupScopeDataset, DataActionView, DataActionView, IAMActionSensitivityStandard, nil, "viewer"),
	dataCatalogItem("preview", "dataset", IAMGroupScopeDataset, DataActionPreview, "", IAMActionSensitivityStandard, nil, "viewer"),
	dataCatalogItem("query", "dataset", IAMGroupScopeDataset, DataActionQuery, DataActionQuery, IAMActionSensitivityStandard, nil, "query_runner"),
	dataCatalogItem("export", "dataset", IAMGroupScopeDataset, DataActionExport, DataActionExport, IAMActionSensitivityHighRisk, []string{IAMActionConditionStepUp}, "exporter"),
	dataCatalogItem("update", "dataset", IAMGroupScopeDataset, DataActionUpdate, "", IAMActionSensitivitySensitive, nil, "updater"),
	dataCatalogItem("delete", "dataset", IAMGroupScopeDataset, DataActionDelete, "", IAMActionSensitivityHighRisk, nil, "deleter"),
	dataCatalogItem("manage_permissions", "dataset", IAMGroupScopeDataset, DataActionManagePermissions, "", IAMActionSensitivityHighRisk, []string{IAMActionConditionStepUp}, "permission_manager"),
	dataCatalogItem("view", "work_table", IAMGroupScopeWorkTable, DataActionView, DataActionView, IAMActionSensitivityStandard, nil, "viewer"),
	dataCatalogItem("preview", "work_table", IAMGroupScopeWorkTable, DataActionPreview, "", IAMActionSensitivityStandard, nil, "viewer"),
	dataCatalogItem("query", "work_table", IAMGroupScopeWorkTable, DataActionQuery, DataActionQuery, IAMActionSensitivityStandard, nil, "query_runner"),
	dataCatalogItem("export", "work_table", IAMGroupScopeWorkTable, DataActionExport, DataActionExport, IAMActionSensitivityHighRisk, []string{IAMActionConditionStepUp}, "exporter"),
	dataCatalogItem("update", "work_table", IAMGroupScopeWorkTable, DataActionUpdate, "", IAMActionSensitivitySensitive, nil, "updater"),
	dataCatalogItem("delete", "work_table", IAMGroupScopeWorkTable, DataActionDelete, "", IAMActionSensitivityHighRisk, nil, "deleter"),
	dataCatalogItem("manage_permissions", "work_table", IAMGroupScopeWorkTable, DataActionManagePermissions, "", IAMActionSensitivityHighRisk, []string{IAMActionConditionStepUp}, "permission_manager"),
	dataCatalogItem("view", "pipeline", IAMGroupScopeDataPipeline, DataActionView, DataActionView, IAMActionSensitivityStandard, nil, "viewer"),
	dataCatalogItem("preview", "pipeline", IAMGroupScopeDataPipeline, DataActionPreview, "", IAMActionSensitivityStandard, nil, "viewer"),
	dataCatalogItem("run", "pipeline", IAMGroupScopeDataPipeline, DataActionRun, DataActionRun, IAMActionSensitivityHighRisk, nil, "runner"),
	dataCatalogItem("update", "pipeline", IAMGroupScopeDataPipeline, DataActionUpdate, "", IAMActionSensitivitySensitive, nil, "updater"),
	dataCatalogItem("delete", "pipeline", IAMGroupScopeDataPipeline, DataActionDelete, "", IAMActionSensitivityHighRisk, nil, "deleter"),
	dataCatalogItem("save_version", "pipeline", IAMGroupScopeDataPipeline, DataActionSaveVersion, "", IAMActionSensitivitySensitive, nil, "updater"),
	dataCatalogItem("publish_version", "pipeline", IAMGroupScopeDataPipeline, DataActionPublishVersion, "", IAMActionSensitivityHighRisk, nil, "publisher"),
	dataCatalogItem("manage_schedule", "pipeline", IAMGroupScopeDataPipeline, DataActionManageSchedule, "", IAMActionSensitivitySensitive, nil, "scheduler"),
	dataCatalogItem("manage_permissions", "pipeline", IAMGroupScopeDataPipeline, DataActionManagePermissions, DataActionManagePermissions, IAMActionSensitivityHighRisk, []string{IAMActionConditionStepUp}, "permission_manager"),
	dataCatalogItem("view", "scope", IAMGroupScopeDataScope, DataActionView, DataActionView, IAMActionSensitivityStandard, nil, "dataset_viewer", "work_table_viewer", "pipeline_viewer"),
	dataCatalogItem("create_dataset", "scope", IAMGroupScopeDataScope, DataActionCreateDataset, DataActionCreateDataset, IAMActionSensitivityStandard, nil, "dataset_creator"),
	dataCatalogItem("create_work_table", "scope", IAMGroupScopeDataScope, DataActionCreateWorkTable, DataActionCreateWorkTable, IAMActionSensitivityStandard, nil, "work_table_creator"),
	dataCatalogItem("create_pipeline", "scope", IAMGroupScopeDataScope, DataActionCreatePipeline, DataActionCreatePipeline, IAMActionSensitivityStandard, nil, "pipeline_creator"),
}
