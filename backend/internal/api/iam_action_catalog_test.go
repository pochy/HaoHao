package api

import (
	"testing"

	"example.com/haohao/backend/internal/service"
)

func TestIAMActionCatalogItemBody(t *testing.T) {
	item, ok := service.IAMActionCatalogForDirectGrant(service.DataResourceDataset, service.DataActionExport)
	if !ok {
		t.Fatal("missing dataset export action catalog item")
	}
	body := toIAMActionCatalogItemBody(item)
	if body.Action != "data.dataset.export" ||
		body.DirectGrantAction != service.DataActionExport ||
		body.IAMRoleCode != service.DataActionExport ||
		body.Sensitivity != service.IAMActionSensitivityHighRisk ||
		len(body.RequiredConditions) != 1 ||
		body.RequiredConditions[0] != service.IAMActionConditionStepUp {
		t.Fatalf("catalog body = %#v", body)
	}
}

func TestIAMCatalogMetadataForResourcePermission(t *testing.T) {
	metadata := iamCatalogMetadataForResourcePermission("iam_group_binding", service.IAMGroupScopeDataPipeline, service.IAMGroupScopeDataPipeline, service.DataActionRun, service.DataActionRun)
	if metadata.Action != "data.pipeline.run" || metadata.Sensitivity != service.IAMActionSensitivityHighRisk {
		t.Fatalf("pipeline metadata = %#v", metadata)
	}

	metadata = iamCatalogMetadataForResourcePermission("drive_permission", service.IAMGroupScopeDriveFile, service.IAMGroupScopeDriveFile, string(service.DriveRoleViewer), "")
	if metadata.Action != "drive.file.view" || metadata.Sensitivity != service.IAMActionSensitivityStandard {
		t.Fatalf("drive metadata = %#v", metadata)
	}
}
