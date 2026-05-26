package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"example.com/haohao/backend/internal/platform"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type iamConditionalGrant struct {
	BindingPublicID  string
	ScopeType        string
	ResourcePublicID string
	RoleCode         string
	Conditions       IAMPolicyConditions
}

func iamConditionContextFromRequest(ctx context.Context, now time.Time, stepUpSatisfied bool, triggerKind string, attrs IAMResourceAttributes) IAMConditionEvaluationContext {
	meta := platform.RequestMetadataFromContext(ctx)
	if !stepUpSatisfied {
		stepUpSatisfied = iamConditionStepUpFromContext(ctx)
	}
	return IAMConditionEvaluationContext{
		Now:                now,
		ClientIP:           meta.ClientIP,
		StepUpSatisfied:    stepUpSatisfied,
		TriggerKind:        triggerKind,
		ResourceAttributes: attrs,
	}
}

func iamPolicyConditionsPassAny(conditions []IAMPolicyConditions, eval IAMConditionEvaluationContext) bool {
	if len(conditions) == 0 {
		return true
	}
	for _, condition := range conditions {
		if ok, _ := evaluateIAMPolicyConditions(condition, eval); ok {
			return true
		}
	}
	return false
}

func listMatchingIAMGroupConditionalGrants(ctx context.Context, pool *pgxpool.Pool, tenantID, actorUserID int64, resourceType, resourcePublicID, action string) ([]iamConditionalGrant, error) {
	if pool == nil {
		return nil, nil
	}
	rows, err := pool.Query(ctx, `
SELECT
    b.public_id::text,
    b.scope_type,
    CASE
        WHEN b.scope_type = 'data_scope' THEN COALESCE(tas.public_id::text, '')
        ELSE COALESCE(w.public_id::text, df.public_id::text, fo.public_id::text, d.public_id::text, wt.public_id::text, dp.public_id::text, '')
    END AS scope_resource_public_id,
    b.role_code,
    b.expires_at,
    b.conditions_json
FROM iam_group_members gm
JOIN iam_groups g ON g.id = gm.group_id
JOIN iam_group_bindings b ON b.group_id = g.id
LEFT JOIN drive_workspaces w ON b.scope_type = 'drive_workspace' AND w.id = b.scope_resource_id AND w.tenant_id = b.scope_tenant_id
LEFT JOIN drive_folders df ON b.scope_type = 'drive_folder' AND df.id = b.scope_resource_id AND df.tenant_id = b.scope_tenant_id
LEFT JOIN file_objects fo ON b.scope_type = 'drive_file' AND fo.id = b.scope_resource_id AND fo.tenant_id = b.scope_tenant_id AND fo.purpose = 'drive'
LEFT JOIN datasets d ON b.scope_type = 'dataset' AND d.id = b.scope_resource_id AND d.tenant_id = b.scope_tenant_id
LEFT JOIN dataset_work_tables wt ON b.scope_type = 'work_table' AND wt.id = b.scope_resource_id AND wt.tenant_id = b.scope_tenant_id
LEFT JOIN data_pipelines dp ON b.scope_type = 'data_pipeline' AND dp.id = b.scope_resource_id AND dp.tenant_id = b.scope_tenant_id
LEFT JOIN tenant_data_access_scopes tas ON b.scope_type = 'data_scope' AND tas.tenant_id = b.scope_tenant_id
WHERE gm.user_id = $1
  AND gm.deleted_at IS NULL
  AND (gm.expires_at IS NULL OR gm.expires_at > now())
  AND g.scope_type = 'tenant'
  AND g.tenant_id = $2
  AND g.status = 'active'
  AND g.deleted_at IS NULL
  AND b.scope_tenant_id = $2
  AND b.status = 'active'
  AND (b.expires_at IS NULL OR b.expires_at > now())
  AND b.sync_error = ''
ORDER BY b.id ASC`, actorUserID, tenantID)
	if err != nil {
		return nil, fmt.Errorf("list iam group conditional grants: %w", err)
	}
	defer rows.Close()
	out := make([]iamConditionalGrant, 0)
	for rows.Next() {
		var grant iamConditionalGrant
		var expiresAt pgtype.Timestamptz
		var data []byte
		if err := rows.Scan(&grant.BindingPublicID, &grant.ScopeType, &grant.ResourcePublicID, &grant.RoleCode, &expiresAt, &data); err != nil {
			return nil, err
		}
		if !iamGrantActionMatches(grant.ScopeType, grant.RoleCode, resourceType, action) {
			continue
		}
		matches, err := iamGrantResourceMatches(ctx, pool, tenantID, grant.ScopeType, grant.ResourcePublicID, resourceType, resourcePublicID)
		if err != nil {
			return nil, err
		}
		if !matches {
			continue
		}
		grant.Conditions = iamPolicyConditionsFromDB(data, effectiveTimePtr(expiresAt.Time, expiresAt.Valid))
		out = append(out, grant)
	}
	return out, rows.Err()
}

func iamGrantActionMatches(scopeType, roleCode, resourceType, action string) bool {
	if strings.HasPrefix(resourceType, "drive_") {
		return strings.HasPrefix(scopeType, "drive_") && driveRoleAllowsAction(roleCode, action)
	}
	if scopeType == DataResourceScope {
		return dataScopeActionAllows(resourceType, roleCode, action)
	}
	return scopeType == resourceType && (dataActionAllows(roleCode, action) || roleCode == action)
}

func iamGrantResourceMatches(ctx context.Context, pool *pgxpool.Pool, tenantID int64, grantScope, grantResourcePublicID, resourceType, resourcePublicID string) (bool, error) {
	if grantScope == DataResourceScope {
		return isDataScopeResourceType(resourceType), nil
	}
	if grantScope == resourceType && strings.EqualFold(grantResourcePublicID, resourcePublicID) {
		return true, nil
	}
	switch grantScope {
	case IAMGroupScopeDriveWorkspace:
		return iamDriveWorkspaceScopeMatches(ctx, pool, tenantID, grantResourcePublicID, resourceType, resourcePublicID)
	case IAMGroupScopeDriveFolder:
		return iamDriveFolderScopeMatches(ctx, pool, tenantID, grantResourcePublicID, resourceType, resourcePublicID)
	default:
		return false, nil
	}
}

func iamDriveWorkspaceScopeMatches(ctx context.Context, pool *pgxpool.Pool, tenantID int64, workspacePublicID, resourceType, resourcePublicID string) (bool, error) {
	var ok bool
	switch resourceType {
	case IAMGroupScopeDriveFolder:
		err := pool.QueryRow(ctx, `SELECT EXISTS (
SELECT 1 FROM drive_folders f JOIN drive_workspaces w ON w.id = f.workspace_id
WHERE f.tenant_id = $1 AND f.public_id = $2 AND f.deleted_at IS NULL AND w.public_id = $3
)`, tenantID, uuidMust(resourcePublicID), uuidMust(workspacePublicID)).Scan(&ok)
		return ok, err
	case IAMGroupScopeDriveFile:
		err := pool.QueryRow(ctx, `SELECT EXISTS (
SELECT 1 FROM file_objects f JOIN drive_workspaces w ON w.id = f.workspace_id
WHERE f.tenant_id = $1 AND f.public_id = $2 AND f.purpose = 'drive' AND f.deleted_at IS NULL AND w.public_id = $3
)`, tenantID, uuidMust(resourcePublicID), uuidMust(workspacePublicID)).Scan(&ok)
		return ok, err
	default:
		return false, nil
	}
}

func iamDriveFolderScopeMatches(ctx context.Context, pool *pgxpool.Pool, tenantID int64, folderPublicID, resourceType, resourcePublicID string) (bool, error) {
	var ok bool
	switch resourceType {
	case IAMGroupScopeDriveFolder:
		err := pool.QueryRow(ctx, `
WITH RECURSIVE ancestors AS (
  SELECT id, parent_folder_id FROM drive_folders WHERE tenant_id = $1 AND public_id = $2 AND deleted_at IS NULL
  UNION ALL
  SELECT parent.id, parent.parent_folder_id FROM drive_folders parent JOIN ancestors child ON child.parent_folder_id = parent.id
  WHERE parent.tenant_id = $1 AND parent.deleted_at IS NULL
)
SELECT EXISTS (SELECT 1 FROM ancestors a JOIN drive_folders boundary ON boundary.id = a.id WHERE boundary.public_id = $3)`, tenantID, uuidMust(resourcePublicID), uuidMust(folderPublicID)).Scan(&ok)
		return ok, err
	case IAMGroupScopeDriveFile:
		err := pool.QueryRow(ctx, `
WITH RECURSIVE ancestors AS (
  SELECT folder.id, folder.parent_folder_id
  FROM file_objects file
  JOIN drive_folders folder ON folder.id = file.drive_folder_id
  WHERE file.tenant_id = $1 AND file.public_id = $2 AND file.purpose = 'drive' AND file.deleted_at IS NULL AND folder.deleted_at IS NULL
  UNION ALL
  SELECT parent.id, parent.parent_folder_id FROM drive_folders parent JOIN ancestors child ON child.parent_folder_id = parent.id
  WHERE parent.tenant_id = $1 AND parent.deleted_at IS NULL
)
SELECT EXISTS (SELECT 1 FROM ancestors a JOIN drive_folders boundary ON boundary.id = a.id WHERE boundary.public_id = $3)`, tenantID, uuidMust(resourcePublicID), uuidMust(folderPublicID)).Scan(&ok)
		return ok, err
	default:
		return false, nil
	}
}

func iamResourceAttributes(ctx context.Context, pool *pgxpool.Pool, tenantID int64, resourceType, resourcePublicID string) (IAMResourceAttributes, error) {
	if pool == nil || strings.TrimSpace(resourcePublicID) == "" || resourceType == DataResourceScope {
		return IAMResourceAttributes{}, nil
	}
	switch resourceType {
	case IAMGroupScopeDriveFile:
		return iamDriveResourceAttributes(ctx, pool, tenantID, "file", resourcePublicID)
	case IAMGroupScopeDriveFolder:
		return iamDriveResourceAttributes(ctx, pool, tenantID, "folder", resourcePublicID)
	case DataResourceDataset:
		return iamMedallionResourceAttributes(ctx, pool, tenantID, "dataset", resourcePublicID)
	case DataResourceWorkTable:
		return iamMedallionResourceAttributes(ctx, pool, tenantID, "work_table", resourcePublicID)
	case DataResourceDataPipeline:
		return iamMedallionResourceAttributes(ctx, pool, tenantID, "data_pipeline", resourcePublicID)
	default:
		return IAMResourceAttributes{}, nil
	}
}

func iamDriveResourceAttributes(ctx context.Context, pool *pgxpool.Pool, tenantID int64, resourceKind, resourcePublicID string) (IAMResourceAttributes, error) {
	var id int64
	var metadata []byte
	var err error
	switch resourceKind {
	case "file":
		err = pool.QueryRow(ctx, `SELECT id, metadata FROM file_objects WHERE tenant_id = $1 AND public_id = $2 AND purpose = 'drive' AND deleted_at IS NULL`, tenantID, uuidMust(resourcePublicID)).Scan(&id, &metadata)
	case "folder":
		err = pool.QueryRow(ctx, `SELECT id, '{}'::jsonb FROM drive_folders WHERE tenant_id = $1 AND public_id = $2 AND deleted_at IS NULL`, tenantID, uuidMust(resourcePublicID)).Scan(&id, &metadata)
	default:
		return IAMResourceAttributes{}, nil
	}
	if err != nil {
		if err == pgx.ErrNoRows {
			return IAMResourceAttributes{}, nil
		}
		return IAMResourceAttributes{}, err
	}
	attrs := iamAttributesFromMetadata(metadata)
	tags, err := iamDriveTags(ctx, pool, tenantID, resourceKind, id)
	if err != nil {
		return IAMResourceAttributes{}, err
	}
	attrs.Tags = append(attrs.Tags, tags...)
	if resourceKind == "file" {
		labels, err := iamDriveAIClassifications(ctx, pool, tenantID, id)
		if err != nil {
			return IAMResourceAttributes{}, err
		}
		attrs.Classifications = append(attrs.Classifications, labels...)
	}
	return attrs, nil
}

func iamDriveTags(ctx context.Context, pool *pgxpool.Pool, tenantID int64, resourceType string, resourceID int64) ([]string, error) {
	rows, err := pool.Query(ctx, `SELECT tag FROM drive_item_tags WHERE tenant_id = $1 AND resource_type = $2 AND resource_id = $3`, tenantID, resourceType, resourceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var tag string
		if err := rows.Scan(&tag); err != nil {
			return nil, err
		}
		out = append(out, tag)
	}
	return out, rows.Err()
}

func iamDriveAIClassifications(ctx context.Context, pool *pgxpool.Pool, tenantID, fileObjectID int64) ([]string, error) {
	rows, err := pool.Query(ctx, `SELECT label FROM drive_ai_classifications WHERE tenant_id = $1 AND file_object_id = $2`, tenantID, fileObjectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var label string
		if err := rows.Scan(&label); err != nil {
			return nil, err
		}
		out = append(out, label)
	}
	return out, rows.Err()
}

func iamMedallionResourceAttributes(ctx context.Context, pool *pgxpool.Pool, tenantID int64, resourceKind, resourcePublicID string) (IAMResourceAttributes, error) {
	var metadata []byte
	err := pool.QueryRow(ctx, `
SELECT metadata
FROM medallion_assets
WHERE tenant_id = $1
  AND resource_kind = $2
  AND resource_public_id = $3
  AND status <> 'archived'
ORDER BY updated_at DESC
LIMIT 1`, tenantID, resourceKind, uuidMust(resourcePublicID)).Scan(&metadata)
	if err != nil {
		if err == pgx.ErrNoRows {
			return IAMResourceAttributes{}, nil
		}
		return IAMResourceAttributes{}, err
	}
	return iamAttributesFromMetadata(metadata), nil
}

func iamAttributesFromMetadata(data []byte) IAMResourceAttributes {
	var raw map[string]any
	if len(data) == 0 || json.Unmarshal(data, &raw) != nil {
		return IAMResourceAttributes{}
	}
	var attrs IAMResourceAttributes
	attrs.Classifications = append(attrs.Classifications, iamMetadataStrings(raw["classification"])...)
	attrs.Classifications = append(attrs.Classifications, iamMetadataStrings(raw["classifications"])...)
	attrs.Tags = append(attrs.Tags, iamMetadataStrings(raw["tag"])...)
	attrs.Tags = append(attrs.Tags, iamMetadataStrings(raw["tags"])...)
	return attrs
}

func iamMetadataStrings(value any) []string {
	switch v := value.(type) {
	case string:
		if strings.TrimSpace(v) == "" {
			return nil
		}
		return []string{v}
	case []any:
		out := make([]string, 0, len(v))
		for _, item := range v {
			if s, ok := item.(string); ok && strings.TrimSpace(s) != "" {
				out = append(out, s)
			}
		}
		return out
	default:
		return nil
	}
}
