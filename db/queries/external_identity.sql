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

-- name: ListZitadelUserIdentityLinks :many
SELECT
    u.id AS user_id,
    ui.subject,
    ui.external_id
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

-- name: CreateExternalRoleMapping :one
INSERT INTO external_role_mappings (
    provider,
    external_project_id,
    external_role_key,
    target_scope,
    target_role_code,
    created_by_user_id
) VALUES (
    sqlc.arg(provider),
    sqlc.arg(external_project_id),
    sqlc.arg(external_role_key),
    sqlc.arg(target_scope),
    sqlc.arg(target_role_code),
    sqlc.arg(created_by_user_id)
)
RETURNING *;

-- name: ListExternalRoleMappings :many
SELECT *
FROM external_role_mappings
WHERE provider = sqlc.arg(provider)
  AND (sqlc.arg(include_revoked)::boolean OR status = 'active')
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(limit_count);

-- name: ListActiveExternalRoleMappings :many
SELECT *
FROM external_role_mappings
WHERE provider = sqlc.arg(provider)
  AND status = 'active'
ORDER BY external_project_id, external_role_key, target_scope, target_role_code, id;

-- name: RevokeExternalRoleMapping :one
UPDATE external_role_mappings
SET status = 'revoked',
    revoked_by_user_id = sqlc.arg(revoked_by_user_id),
    revoked_at = now(),
    updated_at = now()
WHERE public_id = sqlc.arg(public_id)
  AND provider = sqlc.arg(provider)
  AND status = 'active'
RETURNING *;

-- name: ListActiveTenantIdentityMappings :many
SELECT
    m.*,
    t.slug AS tenant_slug,
    t.display_name AS tenant_display_name
FROM tenant_identity_mappings m
JOIN tenants t ON t.id = m.tenant_id
WHERE m.provider = sqlc.arg(provider)
  AND m.status = 'active'
ORDER BY m.id ASC;

-- name: UpdateTenantIdentityMappingSyncState :exec
UPDATE tenant_identity_mappings
SET last_synced_at = CASE WHEN sqlc.arg(sync_error)::text = '' THEN now() ELSE last_synced_at END,
    sync_error = sqlc.arg(sync_error),
    updated_at = now()
WHERE id = sqlc.arg(id);

-- name: ListActiveZitadelIAMGroups :many
SELECT *
FROM iam_groups
WHERE source = 'zitadel'
  AND status = 'active'
  AND deleted_at IS NULL
ORDER BY id ASC;

-- name: ListZitadelGroupMembers :many
SELECT
    ig.external_id AS external_group_id,
    gm.group_id,
    gm.user_id
FROM iam_group_members gm
JOIN iam_groups ig ON ig.id = gm.group_id
WHERE ig.source = 'zitadel'
  AND ig.status = 'active'
  AND ig.deleted_at IS NULL
  AND gm.deleted_at IS NULL
ORDER BY ig.external_id, gm.user_id;

-- name: UpsertExternalRoleAssignment :one
INSERT INTO external_role_assignments (
    provider,
    external_assignment_id,
    external_project_id,
    external_org_id,
    external_user_id,
    external_role_key,
    role_mapping_id,
    user_id,
    tenant_id,
    role_id,
    target_scope,
    status,
    last_synced_at,
    sync_error
) VALUES (
    sqlc.arg(provider),
    sqlc.arg(external_assignment_id),
    sqlc.arg(external_project_id),
    sqlc.arg(external_org_id),
    sqlc.arg(external_user_id),
    sqlc.arg(external_role_key),
    sqlc.arg(role_mapping_id),
    sqlc.arg(user_id),
    sqlc.arg(tenant_id),
    sqlc.arg(role_id),
    sqlc.arg(target_scope),
    'active',
    now(),
    ''
)
ON CONFLICT (provider, external_project_id, external_org_id, external_user_id, external_role_key, target_scope, COALESCE(tenant_id, 0), role_id)
WHERE status = 'active'
DO UPDATE
SET external_assignment_id = EXCLUDED.external_assignment_id,
    role_mapping_id = EXCLUDED.role_mapping_id,
    last_synced_at = now(),
    sync_error = '',
    updated_at = now()
RETURNING *;

-- name: ListActiveExternalRoleAssignments :many
SELECT *
FROM external_role_assignments
WHERE provider = sqlc.arg(provider)
  AND status = 'active'
ORDER BY id ASC;

-- name: RevokeExternalRoleAssignmentByID :one
UPDATE external_role_assignments
SET status = 'revoked',
    revoked_at = now(),
    updated_at = now()
WHERE id = sqlc.arg(id)
  AND status = 'active'
RETURNING *;

-- name: DeleteUserRoleIfNoActiveExternalOwner :exec
DELETE FROM user_roles ur
WHERE ur.user_id = sqlc.arg(user_id)
  AND ur.role_id = sqlc.arg(role_id)
  AND NOT EXISTS (
      SELECT 1
      FROM external_role_assignments era
      WHERE era.provider = sqlc.arg(provider)
        AND era.user_id = ur.user_id
        AND era.role_id = ur.role_id
        AND era.target_scope = 'platform'
        AND era.status = 'active'
  );

-- name: DeactivateZitadelTenantMembershipIfNoActiveExternalOwner :exec
UPDATE tenant_memberships tm
SET active = false,
    updated_at = now()
WHERE tm.user_id = sqlc.arg(user_id)
  AND tm.tenant_id = sqlc.arg(tenant_id)
  AND tm.role_id = sqlc.arg(role_id)
  AND tm.source = 'zitadel'
  AND NOT EXISTS (
      SELECT 1
      FROM external_role_assignments era
      WHERE era.provider = sqlc.arg(provider)
        AND era.user_id = tm.user_id
        AND era.tenant_id = tm.tenant_id
        AND era.role_id = tm.role_id
        AND era.target_scope = 'tenant'
        AND era.status = 'active'
  );

-- name: CreateExternalIdentitySyncRun :one
INSERT INTO external_identity_sync_runs (
    provider,
    trigger,
    created_by_user_id
) VALUES (
    sqlc.arg(provider),
    sqlc.arg(trigger),
    sqlc.arg(created_by_user_id)
)
RETURNING *;

-- name: CompleteExternalIdentitySyncRun :one
UPDATE external_identity_sync_runs
SET status = sqlc.arg(status),
    group_count = sqlc.arg(group_count),
    member_count = sqlc.arg(member_count),
    role_assignment_count = sqlc.arg(role_assignment_count),
    drift_count = sqlc.arg(drift_count),
    repaired_count = sqlc.arg(repaired_count),
    sync_error = sqlc.arg(sync_error),
    completed_at = now(),
    updated_at = now()
WHERE id = sqlc.arg(id)
  AND status = 'running'
RETURNING *;
