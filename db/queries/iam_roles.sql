-- name: CreateIAMRole :one
INSERT INTO iam_roles (
    tenant_id,
    name,
    description,
    trusted_entity_type,
    created_by_user_id
) VALUES (
    sqlc.arg(tenant_id),
    sqlc.arg(name),
    sqlc.arg(description),
    'iam_group',
    sqlc.arg(created_by_user_id)
)
RETURNING *;

-- name: ListIAMRolesForTenant :many
SELECT
    r.*,
    (
        SELECT COUNT(*)::bigint
        FROM iam_role_policy_items item
        WHERE item.role_id = r.id
    ) AS policy_count,
    (
        SELECT COUNT(*)::bigint
        FROM iam_role_group_assignments assignment
        WHERE assignment.role_id = r.id
          AND assignment.status = 'active'
    ) AS group_count
FROM iam_roles r
WHERE r.tenant_id = sqlc.arg(tenant_id)
  AND r.status = 'active'
ORDER BY r.name ASC, r.id ASC;

-- name: GetIAMRoleByPublicIDForTenant :one
SELECT *
FROM iam_roles
WHERE tenant_id = sqlc.arg(tenant_id)
  AND public_id = sqlc.arg(public_id);

-- name: UpdateIAMRole :one
UPDATE iam_roles
SET
    name = sqlc.arg(name),
    description = sqlc.arg(description),
    updated_at = now()
WHERE id = sqlc.arg(id)
  AND status = 'active'
RETURNING *;

-- name: ArchiveIAMRole :one
UPDATE iam_roles
SET
    status = 'archived',
    archived_by_user_id = sqlc.arg(archived_by_user_id),
    archived_at = now(),
    updated_at = now()
WHERE id = sqlc.arg(id)
  AND status = 'active'
RETURNING *;

-- name: CreateIAMRolePolicyItem :one
INSERT INTO iam_role_policy_items (
    role_id,
    kind,
    scope_type,
    scope_tenant_id,
    resource_public_id,
    role_code,
    expires_at,
    conditions_json
) VALUES (
    sqlc.arg(role_id),
    sqlc.arg(kind),
    sqlc.arg(scope_type),
    sqlc.arg(scope_tenant_id),
    sqlc.arg(resource_public_id),
    sqlc.arg(role_code),
    sqlc.arg(expires_at),
    COALESCE(sqlc.arg(conditions_json)::jsonb, '{}'::jsonb)
)
RETURNING *;

-- name: ListIAMRolePolicyItems :many
SELECT *
FROM iam_role_policy_items
WHERE role_id = sqlc.arg(role_id)
ORDER BY kind ASC, scope_type ASC, role_code ASC, id ASC;

-- name: CreateIAMRoleGroupAssignment :one
INSERT INTO iam_role_group_assignments (
    role_id,
    group_id,
    created_by_user_id
) VALUES (
    sqlc.arg(role_id),
    sqlc.arg(group_id),
    sqlc.arg(created_by_user_id)
)
ON CONFLICT (role_id, group_id)
    WHERE status = 'active'
DO UPDATE
SET updated_at = now()
RETURNING *;

-- name: ListIAMRoleGroupAssignments :many
SELECT
    a.id,
    a.role_id,
    a.group_id,
    g.public_id AS group_public_id,
    g.name AS group_name,
    g.display_name AS group_display_name,
    a.status,
    a.created_by_user_id,
    a.revoked_by_user_id,
    a.revoked_at,
    a.created_at,
    a.updated_at
FROM iam_role_group_assignments a
JOIN iam_groups g ON g.id = a.group_id
WHERE a.role_id = sqlc.arg(role_id)
ORDER BY a.status ASC, g.name ASC, a.id ASC;

-- name: RevokeIAMRoleGroupAssignments :execrows
UPDATE iam_role_group_assignments
SET
    status = 'revoked',
    revoked_by_user_id = sqlc.arg(revoked_by_user_id),
    revoked_at = now(),
    updated_at = now()
WHERE role_id = sqlc.arg(role_id)
  AND status = 'active';

-- name: CreateIAMRoleMaterializedBinding :one
INSERT INTO iam_role_materialized_bindings (
    role_id,
    assignment_id,
    policy_item_id,
    binding_id
) VALUES (
    sqlc.arg(role_id),
    sqlc.arg(assignment_id),
    sqlc.arg(policy_item_id),
    sqlc.arg(binding_id)
)
ON CONFLICT (role_id, assignment_id, policy_item_id, binding_id)
    WHERE status = 'active'
DO UPDATE
SET updated_at = now()
RETURNING *;

-- name: ListActiveIAMRoleMaterializedBindings :many
SELECT
    m.id,
    m.role_id,
    m.assignment_id,
    m.policy_item_id,
    m.binding_id,
    b.group_id,
    g.public_id AS group_public_id,
    b.public_id AS binding_public_id,
    b.scope_type,
    b.scope_tenant_id,
    b.scope_resource_id,
    b.role_code,
    b.status AS binding_status,
    m.status,
    m.created_at,
    m.updated_at
FROM iam_role_materialized_bindings m
JOIN iam_group_bindings b ON b.id = m.binding_id
JOIN iam_groups g ON g.id = b.group_id
WHERE m.role_id = sqlc.arg(role_id)
  AND m.status = 'active'
ORDER BY m.id ASC;

-- name: RevokeIAMRoleMaterializedBindings :execrows
UPDATE iam_role_materialized_bindings
SET
    status = 'revoked',
    updated_at = now()
WHERE role_id = sqlc.arg(role_id)
  AND status = 'active';

-- name: RevokeIAMGroupBindingByID :one
UPDATE iam_group_bindings
SET
    status = 'revoked',
    revoked_by_user_id = sqlc.arg(revoked_by_user_id),
    revoked_at = now(),
    updated_at = now()
WHERE id = sqlc.arg(id)
  AND status IN ('pending_sync', 'active')
RETURNING *;
