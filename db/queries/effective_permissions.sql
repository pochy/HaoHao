-- name: ListEffectivePlatformRoleRows :many
SELECT
    r.code AS role_code,
    ur.created_at
FROM user_roles ur
JOIN roles r ON r.id = ur.role_id
WHERE ur.user_id = sqlc.arg(user_id)
ORDER BY r.code ASC;

-- name: ListEffectiveTenantRoleRows :many
SELECT
    t.id AS tenant_id,
    t.slug AS tenant_slug,
    t.display_name AS tenant_display_name,
    t.active AS tenant_active,
    r.code AS role_code,
    tm.source,
    tm.active AS membership_active,
    tm.created_at,
    tm.updated_at
FROM tenant_memberships tm
JOIN tenants t ON t.id = tm.tenant_id
JOIN roles r ON r.id = tm.role_id
WHERE tm.user_id = sqlc.arg(user_id)
ORDER BY t.slug ASC, r.code ASC, tm.source ASC;

-- name: ListEffectiveTenantRoleOverrideRows :many
SELECT
    t.id AS tenant_id,
    t.slug AS tenant_slug,
    t.display_name AS tenant_display_name,
    r.code AS role_code,
    tro.effect,
    tro.created_at,
    tro.updated_at
FROM tenant_role_overrides tro
JOIN tenants t ON t.id = tro.tenant_id
JOIN roles r ON r.id = tro.role_id
WHERE tro.user_id = sqlc.arg(user_id)
ORDER BY t.slug ASC, r.code ASC, tro.effect ASC;

-- name: ListEffectiveIAMGroupBindingRows :many
SELECT
    g.id AS group_id,
    g.public_id AS group_public_id,
    g.name AS group_name,
    g.display_name AS group_display_name,
    g.scope_type AS group_scope_type,
    g.tenant_id AS group_tenant_id,
    g.status AS group_status,
    g.deleted_at AS group_deleted_at,
    gm.deleted_at AS member_deleted_at,
    gm.expires_at AS member_expires_at,
    b.public_id AS binding_public_id,
    b.scope_type,
    b.scope_tenant_id,
    t.slug AS scope_tenant_slug,
    t.display_name AS scope_tenant_display_name,
    b.scope_resource_id,
    CASE
        WHEN b.scope_type = 'tenant' THEN ''
        WHEN b.scope_type = 'data_scope' THEN COALESCE(tas.public_id::text, '')
        ELSE COALESCE(w.public_id::text, df.public_id::text, fo.public_id::text, d.public_id::text, wt.public_id::text, dp.public_id::text, '')
    END AS scope_resource_public_id,
    CASE
        WHEN b.scope_type = 'tenant' THEN t.display_name
        WHEN b.scope_type = 'data_scope' THEN 'Tenant data scope'
        ELSE COALESCE(w.name, df.name, fo.original_filename, d.name, wt.display_name, dp.name, '')
    END AS scope_resource_name,
    b.role_code,
    b.status,
    b.expires_at,
    b.sync_error,
    b.synced_at,
    b.created_at,
    b.updated_at,
    b.revoked_at
FROM iam_group_members gm
JOIN iam_groups g ON g.id = gm.group_id
JOIN iam_group_bindings b ON b.group_id = g.id
JOIN tenants t ON t.id = b.scope_tenant_id
LEFT JOIN drive_workspaces w ON b.scope_type = 'drive_workspace' AND w.id = b.scope_resource_id AND w.tenant_id = b.scope_tenant_id
LEFT JOIN drive_folders df ON b.scope_type = 'drive_folder' AND df.id = b.scope_resource_id AND df.tenant_id = b.scope_tenant_id
LEFT JOIN file_objects fo ON b.scope_type = 'drive_file' AND fo.id = b.scope_resource_id AND fo.tenant_id = b.scope_tenant_id AND fo.purpose = 'drive'
LEFT JOIN datasets d ON b.scope_type = 'dataset' AND d.id = b.scope_resource_id AND d.tenant_id = b.scope_tenant_id
LEFT JOIN dataset_work_tables wt ON b.scope_type = 'work_table' AND wt.id = b.scope_resource_id AND wt.tenant_id = b.scope_tenant_id
LEFT JOIN data_pipelines dp ON b.scope_type = 'data_pipeline' AND dp.id = b.scope_resource_id AND dp.tenant_id = b.scope_tenant_id
LEFT JOIN tenant_data_access_scopes tas ON b.scope_type = 'data_scope' AND tas.tenant_id = b.scope_tenant_id
WHERE gm.user_id = sqlc.arg(user_id)
ORDER BY t.slug ASC, b.scope_type ASC, scope_resource_name ASC, b.role_code ASC, b.id ASC;

-- name: ListEffectiveDirectDriveShareRows :many
SELECT
    s.public_id AS share_public_id,
    s.tenant_id,
    t.slug AS tenant_slug,
    t.display_name AS tenant_display_name,
    s.resource_type,
    s.resource_id,
    COALESCE(df.public_id::text, fo.public_id::text, '') AS resource_public_id,
    COALESCE(df.name, fo.original_filename, '') AS resource_name,
    s.role,
    s.status,
    s.created_at,
    s.updated_at,
    s.revoked_at
FROM drive_resource_shares s
JOIN tenants t ON t.id = s.tenant_id
LEFT JOIN drive_folders df ON s.resource_type = 'folder' AND df.id = s.resource_id AND df.tenant_id = s.tenant_id
LEFT JOIN file_objects fo ON s.resource_type = 'file' AND fo.id = s.resource_id AND fo.tenant_id = s.tenant_id AND fo.purpose = 'drive'
WHERE s.subject_type = 'user'
  AND s.subject_id = sqlc.arg(user_id)
ORDER BY t.slug ASC, s.resource_type ASC, resource_name ASC, s.role ASC, s.id ASC;

-- name: ListEffectiveDriveGroupShareRows :many
SELECT
    s.public_id AS share_public_id,
    s.tenant_id,
    t.slug AS tenant_slug,
    t.display_name AS tenant_display_name,
    dg.public_id AS group_public_id,
    dg.name AS group_name,
    dg.deleted_at AS group_deleted_at,
    gm.deleted_at AS member_deleted_at,
    s.resource_type,
    s.resource_id,
    COALESCE(df.public_id::text, fo.public_id::text, '') AS resource_public_id,
    COALESCE(df.name, fo.original_filename, '') AS resource_name,
    s.role,
    s.status,
    s.created_at,
    s.updated_at,
    s.revoked_at
FROM drive_group_members gm
JOIN drive_groups dg ON dg.id = gm.group_id
JOIN drive_resource_shares s ON s.subject_type = 'group' AND s.subject_id = dg.id AND s.tenant_id = dg.tenant_id
JOIN tenants t ON t.id = s.tenant_id
LEFT JOIN drive_folders df ON s.resource_type = 'folder' AND df.id = s.resource_id AND df.tenant_id = s.tenant_id
LEFT JOIN file_objects fo ON s.resource_type = 'file' AND fo.id = s.resource_id AND fo.tenant_id = s.tenant_id AND fo.purpose = 'drive'
WHERE gm.user_id = sqlc.arg(user_id)
ORDER BY t.slug ASC, dg.name ASC, s.resource_type ASC, resource_name ASC, s.role ASC, s.id ASC;

-- name: ListEffectiveDirectDataGrantRows :many
SELECT
    g.id AS grant_id,
    g.tenant_id,
    t.slug AS tenant_slug,
    t.display_name AS tenant_display_name,
    g.resource_type,
    COALESCE(g.resource_public_id::text, '') AS resource_public_id,
    CASE
        WHEN g.resource_type = 'data_scope' THEN 'Tenant data scope'
        ELSE COALESCE(d.name, wt.display_name, dp.name, '')
    END AS resource_name,
    g.action,
    g.created_at,
    g.revoked_at
FROM dataset_permission_grants g
JOIN tenants t ON t.id = g.tenant_id
LEFT JOIN datasets d ON g.resource_type = 'dataset' AND d.public_id = g.resource_public_id AND d.tenant_id = g.tenant_id
LEFT JOIN dataset_work_tables wt ON g.resource_type = 'work_table' AND wt.public_id = g.resource_public_id AND wt.tenant_id = g.tenant_id
LEFT JOIN data_pipelines dp ON g.resource_type = 'data_pipeline' AND dp.public_id = g.resource_public_id AND dp.tenant_id = g.tenant_id
WHERE g.subject_type = 'user'
  AND g.subject_user_id = sqlc.arg(user_id)::bigint
ORDER BY t.slug ASC, g.resource_type ASC, resource_name ASC, g.action ASC, g.id ASC;

-- name: ListEffectiveDataAccessGroupGrantRows :many
SELECT
    g.id AS grant_id,
    g.tenant_id,
    t.slug AS tenant_slug,
    t.display_name AS tenant_display_name,
    pg.public_id AS group_public_id,
    pg.name AS group_name,
    pg.deleted_at AS group_deleted_at,
    gm.deleted_at AS member_deleted_at,
    gm.expires_at AS member_expires_at,
    g.resource_type,
    COALESCE(g.resource_public_id::text, '') AS resource_public_id,
    CASE
        WHEN g.resource_type = 'data_scope' THEN 'Tenant data scope'
        ELSE COALESCE(d.name, wt.display_name, dp.name, '')
    END AS resource_name,
    g.action,
    g.created_at,
    g.revoked_at
FROM dataset_permission_group_members gm
JOIN dataset_permission_groups pg ON pg.id = gm.group_id
JOIN dataset_permission_grants g ON g.subject_type = 'group' AND g.subject_group_id = pg.id
JOIN tenants t ON t.id = g.tenant_id
LEFT JOIN datasets d ON g.resource_type = 'dataset' AND d.public_id = g.resource_public_id AND d.tenant_id = g.tenant_id
LEFT JOIN dataset_work_tables wt ON g.resource_type = 'work_table' AND wt.public_id = g.resource_public_id AND wt.tenant_id = g.tenant_id
LEFT JOIN data_pipelines dp ON g.resource_type = 'data_pipeline' AND dp.public_id = g.resource_public_id AND dp.tenant_id = g.tenant_id
WHERE gm.user_id = sqlc.arg(user_id)::bigint
ORDER BY t.slug ASC, pg.name ASC, g.resource_type ASC, resource_name ASC, g.action ASC, g.id ASC;

-- name: ListDirectGrantTenantRoleReportRows :many
SELECT
    u.public_id AS user_public_id,
    u.email,
    u.display_name,
    u.deactivated_at,
    r.code AS role_code,
    tm.source,
    tm.active,
    tm.created_at,
    tm.updated_at
FROM tenant_memberships tm
JOIN users u ON u.id = tm.user_id
JOIN roles r ON r.id = tm.role_id
WHERE tm.tenant_id = sqlc.arg(tenant_id)
ORDER BY tm.created_at DESC, u.email ASC, r.code ASC, tm.source ASC;

-- name: ListDirectGrantTenantRoleOverrideReportRows :many
SELECT
    u.public_id AS user_public_id,
    u.email,
    u.display_name,
    u.deactivated_at,
    r.code AS role_code,
    tro.effect,
    tro.created_at,
    tro.updated_at
FROM tenant_role_overrides tro
JOIN users u ON u.id = tro.user_id
JOIN roles r ON r.id = tro.role_id
WHERE tro.tenant_id = sqlc.arg(tenant_id)
ORDER BY tro.created_at DESC, u.email ASC, r.code ASC, tro.effect ASC;

-- name: ListDirectGrantDriveShareReportRows :many
SELECT
    s.public_id AS share_public_id,
    u.public_id AS user_public_id,
    u.email,
    u.display_name,
    u.deactivated_at,
    s.resource_type,
    COALESCE(df.public_id::text, fo.public_id::text, '') AS resource_public_id,
    COALESCE(df.name, fo.original_filename, '') AS resource_name,
    s.role,
    s.status,
    s.created_at,
    s.updated_at,
    s.revoked_at
FROM drive_resource_shares s
JOIN users u ON u.id = s.subject_id
LEFT JOIN drive_folders df ON s.resource_type = 'folder' AND df.id = s.resource_id AND df.tenant_id = s.tenant_id
LEFT JOIN file_objects fo ON s.resource_type = 'file' AND fo.id = s.resource_id AND fo.tenant_id = s.tenant_id AND fo.purpose = 'drive'
WHERE s.tenant_id = sqlc.arg(tenant_id)
  AND s.subject_type = 'user'
ORDER BY s.created_at DESC, u.email ASC, s.resource_type ASC, resource_name ASC, s.role ASC;

-- name: ListDirectGrantDataAccessReportRows :many
SELECT
    g.id AS grant_id,
    u.public_id AS user_public_id,
    u.email,
    u.display_name,
    u.deactivated_at,
    g.resource_type,
    COALESCE(g.resource_public_id::text, '') AS resource_public_id,
    CASE
        WHEN g.resource_type = 'data_scope' THEN 'Tenant data scope'
        ELSE COALESCE(d.name, wt.display_name, dp.name, '')
    END AS resource_name,
    g.action,
    g.created_at,
    g.revoked_at
FROM dataset_permission_grants g
JOIN users u ON u.id = g.subject_user_id
LEFT JOIN datasets d ON g.resource_type = 'dataset' AND d.public_id = g.resource_public_id AND d.tenant_id = g.tenant_id
LEFT JOIN dataset_work_tables wt ON g.resource_type = 'work_table' AND wt.public_id = g.resource_public_id AND wt.tenant_id = g.tenant_id
LEFT JOIN data_pipelines dp ON g.resource_type = 'data_pipeline' AND dp.public_id = g.resource_public_id AND dp.tenant_id = g.tenant_id
WHERE g.tenant_id = sqlc.arg(tenant_id)
  AND g.subject_type = 'user'
ORDER BY g.created_at DESC, u.email ASC, g.resource_type ASC, resource_name ASC, g.action ASC;

-- name: ListSensitiveDriveGroupShareReportRows :many
SELECT
    s.public_id AS share_public_id,
    dg.public_id AS group_public_id,
    dg.name AS group_name,
    dg.deleted_at AS group_deleted_at,
    s.resource_type,
    COALESCE(df.public_id::text, fo.public_id::text, '') AS resource_public_id,
    COALESCE(df.name, fo.original_filename, '') AS resource_name,
    s.role,
    s.status,
    s.created_at,
    s.updated_at,
    s.revoked_at
FROM drive_resource_shares s
JOIN drive_groups dg ON dg.id = s.subject_id AND dg.tenant_id = s.tenant_id
LEFT JOIN drive_folders df ON s.resource_type = 'folder' AND df.id = s.resource_id AND df.tenant_id = s.tenant_id
LEFT JOIN file_objects fo ON s.resource_type = 'file' AND fo.id = s.resource_id AND fo.tenant_id = s.tenant_id AND fo.purpose = 'drive'
WHERE s.tenant_id = sqlc.arg(tenant_id)
  AND s.subject_type = 'group'
ORDER BY s.created_at DESC, dg.name ASC, s.resource_type ASC, resource_name ASC, s.role ASC;

-- name: ListSensitiveDataAccessGroupGrantReportRows :many
SELECT
    g.id AS grant_id,
    pg.public_id AS group_public_id,
    pg.name AS group_name,
    pg.deleted_at AS group_deleted_at,
    g.resource_type,
    COALESCE(g.resource_public_id::text, '') AS resource_public_id,
    CASE
        WHEN g.resource_type = 'data_scope' THEN 'Tenant data scope'
        ELSE COALESCE(d.name, wt.display_name, dp.name, '')
    END AS resource_name,
    g.action,
    g.created_at,
    g.revoked_at
FROM dataset_permission_grants g
JOIN dataset_permission_groups pg ON pg.id = g.subject_group_id
LEFT JOIN datasets d ON g.resource_type = 'dataset' AND d.public_id = g.resource_public_id AND d.tenant_id = g.tenant_id
LEFT JOIN dataset_work_tables wt ON g.resource_type = 'work_table' AND wt.public_id = g.resource_public_id AND wt.tenant_id = g.tenant_id
LEFT JOIN data_pipelines dp ON g.resource_type = 'data_pipeline' AND dp.public_id = g.resource_public_id AND dp.tenant_id = g.tenant_id
WHERE g.tenant_id = sqlc.arg(tenant_id)
  AND g.subject_type = 'group'
ORDER BY g.created_at DESC, pg.name ASC, g.resource_type ASC, resource_name ASC, g.action ASC;

-- name: ListSensitiveIAMGroupBindingReportRows :many
SELECT
    g.public_id AS group_public_id,
    g.name AS group_name,
    g.display_name AS group_display_name,
    g.status AS group_status,
    g.deleted_at AS group_deleted_at,
    b.public_id AS binding_public_id,
    b.scope_type,
    b.scope_resource_id,
    CASE
        WHEN b.scope_type = 'tenant' THEN ''
        WHEN b.scope_type = 'data_scope' THEN COALESCE(tas.public_id::text, '')
        ELSE COALESCE(w.public_id::text, df.public_id::text, fo.public_id::text, d.public_id::text, wt.public_id::text, dp.public_id::text, '')
    END AS resource_public_id,
    CASE
        WHEN b.scope_type = 'tenant' THEN t.display_name
        WHEN b.scope_type = 'data_scope' THEN 'Tenant data scope'
        ELSE COALESCE(w.name, df.name, fo.original_filename, d.name, wt.display_name, dp.name, '')
    END AS resource_name,
    b.role_code,
    b.status,
    b.expires_at,
    b.sync_error,
    b.synced_at,
    b.created_at,
    b.updated_at,
    b.revoked_at
FROM iam_group_bindings b
JOIN iam_groups g ON g.id = b.group_id
JOIN tenants t ON t.id = b.scope_tenant_id
LEFT JOIN drive_workspaces w ON b.scope_type = 'drive_workspace' AND w.id = b.scope_resource_id AND w.tenant_id = b.scope_tenant_id
LEFT JOIN drive_folders df ON b.scope_type = 'drive_folder' AND df.id = b.scope_resource_id AND df.tenant_id = b.scope_tenant_id
LEFT JOIN file_objects fo ON b.scope_type = 'drive_file' AND fo.id = b.scope_resource_id AND fo.tenant_id = b.scope_tenant_id AND fo.purpose = 'drive'
LEFT JOIN datasets d ON b.scope_type = 'dataset' AND d.id = b.scope_resource_id AND d.tenant_id = b.scope_tenant_id
LEFT JOIN dataset_work_tables wt ON b.scope_type = 'work_table' AND wt.id = b.scope_resource_id AND wt.tenant_id = b.scope_tenant_id
LEFT JOIN data_pipelines dp ON b.scope_type = 'data_pipeline' AND dp.id = b.scope_resource_id AND dp.tenant_id = b.scope_tenant_id
LEFT JOIN tenant_data_access_scopes tas ON b.scope_type = 'data_scope' AND tas.tenant_id = b.scope_tenant_id
WHERE b.scope_tenant_id = sqlc.arg(tenant_id)
ORDER BY b.created_at DESC, g.name ASC, b.scope_type ASC, resource_name ASC, b.role_code ASC;

-- name: ListUnusedIAMGroupReportRows :many
WITH member_counts AS (
    SELECT
        gm.group_id,
        COUNT(*) FILTER (
            WHERE gm.deleted_at IS NULL
              AND (gm.expires_at IS NULL OR gm.expires_at > now())
              AND u.deactivated_at IS NULL
        )::bigint AS active_member_count,
        COUNT(*) FILTER (WHERE gm.deleted_at IS NULL)::bigint AS member_count,
        MAX(gm.updated_at) AS last_member_activity_at
    FROM iam_group_members gm
    JOIN users u ON u.id = gm.user_id
    GROUP BY gm.group_id
),
owner_counts AS (
    SELECT
        go.group_id,
        COUNT(*) FILTER (
            WHERE go.deleted_at IS NULL
              AND u.deactivated_at IS NULL
        )::bigint AS active_owner_count,
        COUNT(*) FILTER (WHERE go.deleted_at IS NULL)::bigint AS owner_count,
        MAX(go.updated_at) AS last_owner_activity_at
    FROM iam_group_owners go
    JOIN users u ON u.id = go.user_id
    GROUP BY go.group_id
),
binding_counts AS (
    SELECT
        b.group_id,
        COUNT(*) FILTER (WHERE b.status IN ('pending_sync', 'active'))::bigint AS binding_count,
        COUNT(*) FILTER (
            WHERE b.status = 'active'
              AND (b.expires_at IS NULL OR b.expires_at > now())
              AND b.sync_error = ''
        )::bigint AS effective_binding_count,
        COUNT(*) FILTER (
            WHERE b.status IN ('pending_sync', 'active')
              AND b.sync_error <> ''
        )::bigint AS sync_error_count,
        COUNT(*) FILTER (
            WHERE b.status IN ('pending_sync', 'active')
              AND b.expires_at IS NOT NULL
              AND b.expires_at <= now()
        )::bigint AS expired_binding_count,
        MAX(b.updated_at) AS last_binding_activity_at
    FROM iam_group_bindings b
    GROUP BY b.group_id
)
SELECT
    g.public_id AS group_public_id,
    g.name,
    g.display_name,
    g.group_type,
    g.source,
    COALESCE(mc.active_member_count, 0)::bigint AS active_member_count,
    COALESCE(mc.member_count, 0)::bigint AS member_count,
    COALESCE(oc.active_owner_count, 0)::bigint AS active_owner_count,
    COALESCE(oc.owner_count, 0)::bigint AS owner_count,
    COALESCE(bc.binding_count, 0)::bigint AS binding_count,
    COALESCE(bc.effective_binding_count, 0)::bigint AS effective_binding_count,
    COALESCE(bc.sync_error_count, 0)::bigint AS sync_error_count,
    COALESCE(bc.expired_binding_count, 0)::bigint AS expired_binding_count,
    GREATEST(
        g.updated_at,
        COALESCE(mc.last_member_activity_at, '-infinity'::timestamptz),
        COALESCE(oc.last_owner_activity_at, '-infinity'::timestamptz),
        COALESCE(bc.last_binding_activity_at, '-infinity'::timestamptz)
    )::timestamptz AS last_activity_at,
    g.created_at,
    g.updated_at
FROM iam_groups g
LEFT JOIN member_counts mc ON mc.group_id = g.id
LEFT JOIN owner_counts oc ON oc.group_id = g.id
LEFT JOIN binding_counts bc ON bc.group_id = g.id
WHERE g.scope_type = 'tenant'
  AND g.tenant_id = sqlc.arg(tenant_id)::bigint
  AND g.status = 'active'
  AND g.deleted_at IS NULL
  AND (sqlc.arg(include_system)::boolean OR (g.source <> 'system' AND g.group_type <> 'system'))
  AND (
      sqlc.arg(source_filter)::text = 'all'
      OR g.source = sqlc.arg(source_filter)::text
  )
ORDER BY last_activity_at ASC, g.name ASC, g.id ASC;
