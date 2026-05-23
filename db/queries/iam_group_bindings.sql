-- name: CreateIAMGroupBinding :one
INSERT INTO iam_group_bindings (
    group_id,
    scope_type,
    scope_tenant_id,
    role_code,
    expires_at,
    created_by_user_id
) VALUES (
    sqlc.arg(group_id),
    'tenant',
    sqlc.arg(scope_tenant_id),
    sqlc.arg(role_code),
    sqlc.arg(expires_at),
    sqlc.arg(created_by_user_id)
)
ON CONFLICT (group_id, scope_tenant_id, role_code) WHERE status = 'active' DO UPDATE
SET
    expires_at = EXCLUDED.expires_at,
    updated_at = now()
RETURNING *;

-- name: GetIAMGroupBindingByPublicID :one
SELECT *
FROM iam_group_bindings
WHERE public_id = sqlc.arg(public_id);

-- name: ListActiveIAMGroupBindingsForGroupTenant :many
SELECT *
FROM iam_group_bindings
WHERE group_id = sqlc.arg(group_id)
  AND scope_type = 'tenant'
  AND scope_tenant_id = sqlc.arg(scope_tenant_id)
  AND status = 'active'
ORDER BY role_code ASC, id ASC;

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
    b.expires_at
FROM iam_group_members gm
JOIN iam_groups g ON g.id = gm.group_id
JOIN iam_group_bindings b ON b.group_id = g.id
JOIN tenants t ON t.id = b.scope_tenant_id
WHERE gm.user_id = sqlc.arg(user_id)
  AND gm.deleted_at IS NULL
  AND g.status = 'active'
  AND g.deleted_at IS NULL
  AND b.scope_type = 'tenant'
  AND b.status = 'active'
  AND (b.expires_at IS NULL OR b.expires_at > now())
ORDER BY t.slug ASC, b.role_code ASC, g.name ASC, b.id ASC;
