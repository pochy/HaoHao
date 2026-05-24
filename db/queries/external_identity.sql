-- name: CreateTenantIdentityMapping :one
INSERT INTO tenant_identity_mappings (
    provider,
    tenant_id,
    external_org_id,
    external_org_domain,
    created_by_user_id
) VALUES (
    sqlc.arg(provider),
    sqlc.arg(tenant_id),
    sqlc.arg(external_org_id),
    sqlc.arg(external_org_domain),
    sqlc.arg(created_by_user_id)
)
RETURNING *;

-- name: ListTenantIdentityMappings :many
SELECT
    m.*,
    t.slug AS tenant_slug,
    t.display_name AS tenant_display_name
FROM tenant_identity_mappings m
JOIN tenants t ON t.id = m.tenant_id
WHERE m.provider = sqlc.arg(provider)
  AND (sqlc.arg(include_revoked)::boolean OR m.status = 'active')
ORDER BY m.created_at DESC, m.id DESC
LIMIT sqlc.arg(limit_count);

-- name: RevokeTenantIdentityMapping :one
UPDATE tenant_identity_mappings
SET status = 'revoked',
    revoked_by_user_id = sqlc.arg(revoked_by_user_id),
    revoked_at = now(),
    updated_at = now()
WHERE public_id = sqlc.arg(public_id)
  AND provider = sqlc.arg(provider)
  AND status = 'active'
RETURNING *;

-- name: UpsertZitadelPlatformIAMGroup :one
INSERT INTO iam_groups (
    tenant_id,
    scope_type,
    group_type,
    name,
    display_name,
    description,
    source,
    external_id,
    status,
    created_by_user_id
) VALUES (
    NULL,
    'platform',
    'org',
    sqlc.arg(name),
    sqlc.arg(display_name),
    sqlc.arg(description),
    'zitadel',
    sqlc.arg(external_id),
    'active',
    sqlc.arg(created_by_user_id)
)
ON CONFLICT (external_id) WHERE source = 'zitadel' AND external_id IS NOT NULL AND deleted_at IS NULL DO UPDATE
SET name = EXCLUDED.name,
    display_name = EXCLUDED.display_name,
    description = EXCLUDED.description,
    status = 'active',
    updated_at = now()
RETURNING *;

-- name: EnsureRoleCode :exec
INSERT INTO roles (code)
VALUES (sqlc.arg(role_code))
ON CONFLICT (code) DO NOTHING;

-- name: GrantExistingRoleByCodeToUser :exec
INSERT INTO user_roles (user_id, role_id)
SELECT sqlc.arg(user_id), r.id
FROM roles r
WHERE r.code = sqlc.arg(role_code)
ON CONFLICT (user_id, role_id) DO NOTHING;

-- name: ListUsersByZitadelSubjectOrExternalID :many
SELECT DISTINCT u.*
FROM users u
JOIN user_identities ui ON ui.user_id = u.id
WHERE ui.provider = 'zitadel'
  AND u.deactivated_at IS NULL
  AND (
      ui.subject = ANY(sqlc.arg(external_ids)::text[])
      OR ui.external_id = ANY(sqlc.arg(external_ids)::text[])
  )
ORDER BY u.id;

-- name: CountUsersWithRoleCode :one
SELECT count(*)::bigint
FROM user_roles ur
JOIN roles r ON r.id = ur.role_id
JOIN users u ON u.id = ur.user_id
WHERE r.code = sqlc.arg(role_code)
  AND u.deactivated_at IS NULL;
