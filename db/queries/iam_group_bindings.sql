-- name: CreateIAMGroupBinding :one
INSERT INTO iam_group_bindings (
    group_id,
    scope_type,
    scope_tenant_id,
    role_code,
    expires_at,
    conditions_json,
    created_by_user_id
) VALUES (
    sqlc.arg(group_id),
    'tenant',
    sqlc.arg(scope_tenant_id),
    sqlc.arg(role_code),
    sqlc.arg(expires_at),
    COALESCE(sqlc.arg(conditions_json)::jsonb, '{}'::jsonb),
    sqlc.arg(created_by_user_id)
)
ON CONFLICT (group_id, scope_tenant_id, role_code)
    WHERE status = 'active' AND scope_type = 'tenant'
DO UPDATE
SET
    expires_at = EXCLUDED.expires_at,
    conditions_json = EXCLUDED.conditions_json,
    updated_at = now()
RETURNING *;

-- name: GetIAMGroupBindingByPublicID :one
SELECT *
FROM iam_group_bindings
WHERE public_id = sqlc.arg(public_id);

-- name: UpdateIAMGroupBindingConditionsByPublicID :one
UPDATE iam_group_bindings
SET
    conditions_json = COALESCE(sqlc.arg(conditions_json)::jsonb, '{}'::jsonb),
    updated_at = now()
WHERE public_id = sqlc.arg(public_id)
RETURNING *;

-- name: ListActiveIAMGroupBindingsForGroupTenant :many
SELECT *
FROM iam_group_bindings
WHERE group_id = sqlc.arg(group_id)
  AND scope_type = 'tenant'
  AND scope_tenant_id = sqlc.arg(scope_tenant_id)
  AND status = 'active'
ORDER BY role_code ASC, id ASC;

-- name: CreateIAMGroupDriveBinding :one
INSERT INTO iam_group_bindings (
    group_id,
    scope_type,
    scope_tenant_id,
    scope_resource_id,
    role_code,
    expires_at,
    conditions_json,
    status,
    created_by_user_id
) VALUES (
    sqlc.arg(group_id),
    sqlc.arg(scope_type),
    sqlc.arg(scope_tenant_id),
    sqlc.arg(scope_resource_id),
    sqlc.arg(role_code),
    sqlc.arg(expires_at),
    COALESCE(sqlc.arg(conditions_json)::jsonb, '{}'::jsonb),
    'pending_sync',
    sqlc.arg(created_by_user_id)
)
ON CONFLICT (group_id, scope_type, scope_tenant_id, scope_resource_id, role_code)
    WHERE status IN ('pending_sync', 'active') AND scope_type IN ('drive_workspace', 'drive_folder', 'drive_file')
DO UPDATE
SET
    expires_at = EXCLUDED.expires_at,
    conditions_json = EXCLUDED.conditions_json,
    status = 'pending_sync',
    sync_error = '',
    synced_at = NULL,
    revoked_by_user_id = NULL,
    revoked_at = NULL,
    updated_at = now()
RETURNING *;

-- name: CreateIAMGroupDataScopeBinding :one
INSERT INTO iam_group_bindings (
    group_id,
    scope_type,
    scope_tenant_id,
    role_code,
    expires_at,
    conditions_json,
    status,
    created_by_user_id
) VALUES (
    sqlc.arg(group_id),
    'data_scope',
    sqlc.arg(scope_tenant_id),
    sqlc.arg(role_code),
    sqlc.arg(expires_at),
    COALESCE(sqlc.arg(conditions_json)::jsonb, '{}'::jsonb),
    'pending_sync',
    sqlc.arg(created_by_user_id)
)
ON CONFLICT (group_id, scope_type, scope_tenant_id, role_code)
    WHERE status IN ('pending_sync', 'active') AND scope_type = 'data_scope'
DO UPDATE
SET
    expires_at = EXCLUDED.expires_at,
    conditions_json = EXCLUDED.conditions_json,
    status = 'pending_sync',
    sync_error = '',
    synced_at = NULL,
    revoked_by_user_id = NULL,
    revoked_at = NULL,
    updated_at = now()
RETURNING *;

-- name: CreateIAMGroupDataResourceBinding :one
INSERT INTO iam_group_bindings (
    group_id,
    scope_type,
    scope_tenant_id,
    scope_resource_id,
    role_code,
    expires_at,
    conditions_json,
    status,
    created_by_user_id
) VALUES (
    sqlc.arg(group_id),
    sqlc.arg(scope_type),
    sqlc.arg(scope_tenant_id),
    sqlc.arg(scope_resource_id),
    sqlc.arg(role_code),
    sqlc.arg(expires_at),
    COALESCE(sqlc.arg(conditions_json)::jsonb, '{}'::jsonb),
    'pending_sync',
    sqlc.arg(created_by_user_id)
)
ON CONFLICT (group_id, scope_type, scope_tenant_id, scope_resource_id, role_code)
    WHERE status IN ('pending_sync', 'active') AND scope_type IN ('dataset', 'work_table', 'data_pipeline')
DO UPDATE
SET
    expires_at = EXCLUDED.expires_at,
    conditions_json = EXCLUDED.conditions_json,
    status = 'pending_sync',
    sync_error = '',
    synced_at = NULL,
    revoked_by_user_id = NULL,
    revoked_at = NULL,
    updated_at = now()
RETURNING *;

-- name: MarkIAMGroupBindingActive :one
UPDATE iam_group_bindings
SET
    status = 'active',
    sync_error = '',
    synced_at = now(),
    updated_at = now()
WHERE id = sqlc.arg(id)
  AND status = 'pending_sync'
RETURNING *;

-- name: MarkIAMGroupBindingSyncError :one
UPDATE iam_group_bindings
SET
    sync_error = sqlc.arg(sync_error),
    updated_at = now()
WHERE id = sqlc.arg(id)
  AND status = 'pending_sync'
RETURNING *;

-- name: ListActiveIAMGroupDriveBindingsForGroup :many
SELECT *
FROM iam_group_bindings
WHERE group_id = sqlc.arg(group_id)
  AND scope_type IN ('drive_workspace', 'drive_folder', 'drive_file')
  AND status = 'active'
ORDER BY scope_type ASC, scope_resource_id ASC, role_code ASC, id ASC;

-- name: ListActiveIAMGroupDataAccessBindingsForGroup :many
SELECT *
FROM iam_group_bindings
WHERE group_id = sqlc.arg(group_id)
  AND scope_type IN ('data_scope', 'dataset', 'work_table', 'data_pipeline')
  AND status = 'active'
ORDER BY scope_type ASC, scope_resource_id ASC NULLS FIRST, role_code ASC, id ASC;

-- name: CountActiveOrPendingIAMGroupRuntimeBindingsForGroup :one
SELECT count(*)::bigint
FROM iam_group_bindings
WHERE group_id = sqlc.arg(group_id)
  AND scope_type IN (
      'drive_workspace',
      'drive_folder',
      'drive_file',
      'data_scope',
      'dataset',
      'work_table',
      'data_pipeline'
  )
  AND status IN ('active', 'pending_sync');

-- name: ListIAMGroupDriveBindingsForGroup :many
SELECT
    b.id,
    b.public_id,
    b.group_id,
    b.scope_type,
    b.scope_tenant_id,
    t.slug AS scope_tenant_slug,
    t.display_name AS scope_tenant_display_name,
    b.scope_resource_id,
    COALESCE(w.public_id, f.public_id, fo.public_id)::uuid AS scope_resource_public_id,
    COALESCE(w.name, f.name, fo.original_filename, '') AS scope_resource_name,
    b.role_code,
    b.expires_at,
    b.conditions_json,
    b.status,
    b.sync_error,
    b.synced_at,
    b.created_by_user_id,
    b.revoked_by_user_id,
    b.revoked_at,
    b.created_at,
    b.updated_at
FROM iam_group_bindings b
JOIN tenants t ON t.id = b.scope_tenant_id
LEFT JOIN drive_workspaces w ON b.scope_type = 'drive_workspace' AND w.id = b.scope_resource_id AND w.tenant_id = b.scope_tenant_id
LEFT JOIN drive_folders f ON b.scope_type = 'drive_folder' AND f.id = b.scope_resource_id AND f.tenant_id = b.scope_tenant_id
LEFT JOIN file_objects fo ON b.scope_type = 'drive_file' AND fo.id = b.scope_resource_id AND fo.tenant_id = b.scope_tenant_id AND fo.purpose = 'drive'
WHERE b.group_id = sqlc.arg(group_id)
  AND b.scope_type IN ('drive_workspace', 'drive_folder', 'drive_file')
ORDER BY b.status ASC, t.slug ASC, b.scope_type ASC, scope_resource_name ASC, b.role_code ASC, b.id ASC;

-- name: GetIAMGroupDriveBindingByPublicIDForGroup :one
SELECT
    b.id,
    b.public_id,
    b.group_id,
    b.scope_type,
    b.scope_tenant_id,
    t.slug AS scope_tenant_slug,
    t.display_name AS scope_tenant_display_name,
    b.scope_resource_id,
    COALESCE(w.public_id, f.public_id, fo.public_id)::uuid AS scope_resource_public_id,
    COALESCE(w.name, f.name, fo.original_filename, '') AS scope_resource_name,
    b.role_code,
    b.expires_at,
    b.conditions_json,
    b.status,
    b.sync_error,
    b.synced_at,
    b.created_by_user_id,
    b.revoked_by_user_id,
    b.revoked_at,
    b.created_at,
    b.updated_at
FROM iam_group_bindings b
JOIN tenants t ON t.id = b.scope_tenant_id
LEFT JOIN drive_workspaces w ON b.scope_type = 'drive_workspace' AND w.id = b.scope_resource_id AND w.tenant_id = b.scope_tenant_id
LEFT JOIN drive_folders f ON b.scope_type = 'drive_folder' AND f.id = b.scope_resource_id AND f.tenant_id = b.scope_tenant_id
LEFT JOIN file_objects fo ON b.scope_type = 'drive_file' AND fo.id = b.scope_resource_id AND fo.tenant_id = b.scope_tenant_id AND fo.purpose = 'drive'
WHERE b.public_id = sqlc.arg(public_id)
  AND b.group_id = sqlc.arg(group_id)
  AND b.scope_type IN ('drive_workspace', 'drive_folder', 'drive_file');

-- name: ListIAMGroupDataAccessBindingsForGroup :many
SELECT
    b.id,
    b.public_id,
    b.group_id,
    b.scope_type,
    b.scope_tenant_id,
    t.slug AS scope_tenant_slug,
    t.display_name AS scope_tenant_display_name,
    b.scope_resource_id,
    CASE
        WHEN b.scope_type = 'data_scope' THEN NULL::uuid
        ELSE COALESCE(d.public_id, wt.public_id, dp.public_id)::uuid
    END AS scope_resource_public_id,
    CASE
        WHEN b.scope_type = 'data_scope' THEN 'Tenant data scope'
        ELSE COALESCE(d.name, wt.display_name, dp.name, '')
    END AS scope_resource_name,
    b.role_code,
    b.expires_at,
    b.conditions_json,
    b.status,
    b.sync_error,
    b.synced_at,
    b.created_by_user_id,
    b.revoked_by_user_id,
    b.revoked_at,
    b.created_at,
    b.updated_at
FROM iam_group_bindings b
JOIN tenants t ON t.id = b.scope_tenant_id
LEFT JOIN datasets d ON b.scope_type = 'dataset' AND d.id = b.scope_resource_id AND d.tenant_id = b.scope_tenant_id
LEFT JOIN dataset_work_tables wt ON b.scope_type = 'work_table' AND wt.id = b.scope_resource_id AND wt.tenant_id = b.scope_tenant_id
LEFT JOIN data_pipelines dp ON b.scope_type = 'data_pipeline' AND dp.id = b.scope_resource_id AND dp.tenant_id = b.scope_tenant_id
WHERE b.group_id = sqlc.arg(group_id)
  AND b.scope_type IN ('data_scope', 'dataset', 'work_table', 'data_pipeline')
ORDER BY b.status ASC, t.slug ASC, b.scope_type ASC, scope_resource_name ASC, b.role_code ASC, b.id ASC;

-- name: GetIAMGroupDataAccessBindingByPublicIDForGroup :one
SELECT
    b.id,
    b.public_id,
    b.group_id,
    b.scope_type,
    b.scope_tenant_id,
    t.slug AS scope_tenant_slug,
    t.display_name AS scope_tenant_display_name,
    b.scope_resource_id,
    CASE
        WHEN b.scope_type = 'data_scope' THEN NULL::uuid
        ELSE COALESCE(d.public_id, wt.public_id, dp.public_id)::uuid
    END AS scope_resource_public_id,
    CASE
        WHEN b.scope_type = 'data_scope' THEN 'Tenant data scope'
        ELSE COALESCE(d.name, wt.display_name, dp.name, '')
    END AS scope_resource_name,
    b.role_code,
    b.expires_at,
    b.conditions_json,
    b.status,
    b.sync_error,
    b.synced_at,
    b.created_by_user_id,
    b.revoked_by_user_id,
    b.revoked_at,
    b.created_at,
    b.updated_at
FROM iam_group_bindings b
JOIN tenants t ON t.id = b.scope_tenant_id
LEFT JOIN datasets d ON b.scope_type = 'dataset' AND d.id = b.scope_resource_id AND d.tenant_id = b.scope_tenant_id
LEFT JOIN dataset_work_tables wt ON b.scope_type = 'work_table' AND wt.id = b.scope_resource_id AND wt.tenant_id = b.scope_tenant_id
LEFT JOIN data_pipelines dp ON b.scope_type = 'data_pipeline' AND dp.id = b.scope_resource_id AND dp.tenant_id = b.scope_tenant_id
WHERE b.public_id = sqlc.arg(public_id)
  AND b.group_id = sqlc.arg(group_id)
  AND b.scope_type IN ('data_scope', 'dataset', 'work_table', 'data_pipeline');

-- name: RevokeIAMGroupDriveBindingByID :one
UPDATE iam_group_bindings
SET
    status = 'revoked',
    revoked_by_user_id = sqlc.arg(revoked_by_user_id),
    revoked_at = now(),
    updated_at = now()
WHERE id = sqlc.arg(id)
  AND status IN ('pending_sync', 'active')
RETURNING *;

-- name: RevokeIAMGroupDataAccessBindingByID :one
UPDATE iam_group_bindings
SET
    status = 'revoked',
    revoked_by_user_id = sqlc.arg(revoked_by_user_id),
    revoked_at = now(),
    updated_at = now()
WHERE id = sqlc.arg(id)
  AND status IN ('pending_sync', 'active')
RETURNING *;

-- name: ResolveIAMGroupDriveResource :one
SELECT id, public_id, name
FROM drive_workspaces
WHERE sqlc.arg(scope_type)::text = 'drive_workspace'
  AND drive_workspaces.tenant_id = sqlc.arg(tenant_id)
  AND drive_workspaces.public_id = sqlc.arg(public_id)
  AND deleted_at IS NULL
UNION ALL
SELECT id, public_id, name
FROM drive_folders
WHERE sqlc.arg(scope_type)::text = 'drive_folder'
  AND drive_folders.tenant_id = sqlc.arg(tenant_id)
  AND drive_folders.public_id = sqlc.arg(public_id)
  AND deleted_at IS NULL
UNION ALL
SELECT id, public_id, original_filename AS name
FROM file_objects
WHERE sqlc.arg(scope_type)::text = 'drive_file'
  AND file_objects.tenant_id = sqlc.arg(tenant_id)
  AND file_objects.public_id = sqlc.arg(public_id)
  AND purpose = 'drive'
  AND deleted_at IS NULL
LIMIT 1;

-- name: ResolveIAMGroupDataAccessResource :one
SELECT id, public_id, name
FROM datasets
WHERE sqlc.arg(scope_type)::text = 'dataset'
  AND datasets.tenant_id = sqlc.arg(tenant_id)
  AND datasets.public_id = sqlc.arg(public_id)
  AND deleted_at IS NULL
UNION ALL
SELECT id, public_id, display_name AS name
FROM dataset_work_tables
WHERE sqlc.arg(scope_type)::text = 'work_table'
  AND dataset_work_tables.tenant_id = sqlc.arg(tenant_id)
  AND dataset_work_tables.public_id = sqlc.arg(public_id)
  AND dropped_at IS NULL
UNION ALL
SELECT id, public_id, name
FROM data_pipelines
WHERE sqlc.arg(scope_type)::text = 'data_pipeline'
  AND data_pipelines.tenant_id = sqlc.arg(tenant_id)
  AND data_pipelines.public_id = sqlc.arg(public_id)
  AND archived_at IS NULL
LIMIT 1;

-- name: ListIAMGroupActiveMembers :many
SELECT
    u.id AS user_id,
    u.public_id AS user_public_id,
    u.email,
    u.display_name,
    m.expires_at
FROM iam_group_members m
JOIN users u ON u.id = m.user_id
WHERE m.group_id = sqlc.arg(group_id)
  AND m.deleted_at IS NULL
  AND (m.expires_at IS NULL OR m.expires_at > now())
  AND u.deactivated_at IS NULL
ORDER BY u.email ASC, u.id ASC;

-- name: ListIAMGroupBindingsForGroup :many
SELECT
    b.id,
    b.public_id,
    b.group_id,
    b.scope_type,
    b.scope_tenant_id,
    t.slug AS scope_tenant_slug,
    t.display_name AS scope_tenant_display_name,
    b.role_code,
    b.status,
    b.expires_at,
    b.conditions_json,
    b.created_by_user_id,
    b.revoked_by_user_id,
    b.revoked_at,
    b.created_at,
    b.updated_at
FROM iam_group_bindings b
JOIN tenants t ON t.id = b.scope_tenant_id
WHERE b.group_id = sqlc.arg(group_id)
ORDER BY b.status ASC, t.slug ASC, b.role_code ASC, b.id ASC;

-- name: RevokeIAMGroupBinding :one
UPDATE iam_group_bindings
SET
    status = 'revoked',
    revoked_by_user_id = sqlc.arg(revoked_by_user_id),
    revoked_at = now(),
    updated_at = now()
WHERE public_id = sqlc.arg(public_id)
  AND group_id = sqlc.arg(group_id)
  AND status = 'active'
RETURNING *;

-- name: RevokeIAMGroupBindingsForGroupTenantExceptRoles :execrows
UPDATE iam_group_bindings
SET
    status = 'revoked',
    revoked_by_user_id = sqlc.arg(revoked_by_user_id),
    revoked_at = now(),
    updated_at = now()
WHERE group_id = sqlc.arg(group_id)
  AND scope_type = 'tenant'
  AND scope_tenant_id = sqlc.arg(scope_tenant_id)
  AND status = 'active'
  AND NOT (role_code = ANY(sqlc.arg(role_codes)::text[]));

-- name: ListInheritedTenantRoleRowsByUserID :many
SELECT
    t.id AS tenant_id,
    t.slug AS tenant_slug,
    t.display_name AS tenant_display_name,
    t.active AS tenant_active,
    b.role_code,
    g.id AS group_id,
    g.public_id AS group_public_id,
    g.name AS group_name,
    b.public_id AS binding_public_id,
    gm.expires_at AS membership_expires_at,
    b.expires_at
FROM iam_group_members gm
JOIN iam_groups g ON g.id = gm.group_id
JOIN iam_group_bindings b ON b.group_id = g.id
JOIN tenants t ON t.id = b.scope_tenant_id
WHERE gm.user_id = sqlc.arg(user_id)
  AND gm.deleted_at IS NULL
  AND (gm.expires_at IS NULL OR gm.expires_at > now())
  AND g.status = 'active'
  AND g.deleted_at IS NULL
  AND b.scope_type = 'tenant'
  AND b.status = 'active'
  AND (b.expires_at IS NULL OR b.expires_at > now())
ORDER BY t.slug ASC, b.role_code ASC, g.name ASC, b.id ASC;
