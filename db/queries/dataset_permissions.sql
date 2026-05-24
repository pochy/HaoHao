-- name: EnsureTenantDataAccessScope :one
INSERT INTO tenant_data_access_scopes (tenant_id)
VALUES (sqlc.arg(tenant_id))
ON CONFLICT (tenant_id) DO UPDATE
SET updated_at = tenant_data_access_scopes.updated_at
RETURNING *;

-- name: GetTenantDataAccessScope :one
SELECT *
FROM tenant_data_access_scopes
WHERE tenant_id = sqlc.arg(tenant_id)
LIMIT 1;

-- name: ListDatasetPermissionGrants :many
SELECT
    g.id,
    g.tenant_id,
    g.resource_type,
    g.resource_public_id,
    g.subject_type,
    g.subject_user_id,
    u.public_id AS subject_user_public_id,
    u.email AS subject_user_email,
    u.display_name AS subject_user_display_name,
    g.action,
    g.created_by_user_id,
    g.created_at
FROM dataset_permission_grants g
LEFT JOIN users u ON u.id = g.subject_user_id
WHERE g.tenant_id = sqlc.arg(tenant_id)
  AND g.resource_type = sqlc.arg(resource_type)
  AND (
      (sqlc.narg(resource_public_id)::uuid IS NULL AND g.resource_public_id IS NULL)
      OR g.resource_public_id = sqlc.narg(resource_public_id)::uuid
  )
  AND g.revoked_at IS NULL
ORDER BY u.display_name, g.action;

-- name: RevokeDatasetPermissionGrantsForSubject :exec
UPDATE dataset_permission_grants
SET revoked_at = COALESCE(revoked_at, now())
WHERE tenant_id = sqlc.arg(tenant_id)
  AND resource_type = sqlc.arg(resource_type)
  AND (
      (sqlc.narg(resource_public_id)::uuid IS NULL AND resource_public_id IS NULL)
      OR resource_public_id = sqlc.narg(resource_public_id)::uuid
  )
  AND subject_type = 'user'
  AND subject_user_id = sqlc.arg(subject_user_id)
  AND revoked_at IS NULL;

-- name: CreateDatasetPermissionGrant :one
INSERT INTO dataset_permission_grants (
    tenant_id,
    resource_type,
    resource_public_id,
    subject_type,
    subject_user_id,
    action,
    created_by_user_id
) VALUES (
    sqlc.arg(tenant_id),
    sqlc.arg(resource_type),
    sqlc.narg(resource_public_id),
    'user',
    sqlc.arg(subject_user_id),
    sqlc.arg(action),
    sqlc.narg(created_by_user_id)
)
ON CONFLICT DO NOTHING
RETURNING *;

-- name: ListTenantDataResourcesForPermissionBackfill :many
SELECT 'dataset'::text AS resource_type, d.public_id, d.created_by_user_id
FROM datasets d
WHERE d.tenant_id = sqlc.arg(backfill_tenant_id)
UNION ALL
SELECT 'work_table'::text AS resource_type, wt.public_id, wt.created_by_user_id
FROM dataset_work_tables wt
WHERE wt.tenant_id = sqlc.arg(backfill_tenant_id)
  AND wt.dropped_at IS NULL
UNION ALL
SELECT 'data_pipeline'::text AS resource_type, dp.public_id, dp.created_by_user_id
FROM data_pipelines dp
WHERE dp.tenant_id = sqlc.arg(backfill_tenant_id)
  AND dp.archived_at IS NULL
ORDER BY resource_type, public_id;
