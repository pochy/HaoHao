-- name: ListIAMGroupTenantPolicies :many
SELECT
    p.id,
    p.public_id,
    p.group_id,
    p.tenant_id,
    t.slug AS tenant_slug,
    t.display_name AS tenant_display_name,
    p.status,
    p.created_by_user_id,
    p.revoked_by_user_id,
    p.revoked_at,
    p.created_at,
    p.updated_at
FROM iam_group_tenant_policies p
JOIN tenants t ON t.id = p.tenant_id
WHERE p.group_id = sqlc.arg(group_id)
  AND p.status = 'active'
ORDER BY t.slug ASC, p.id ASC;

-- name: IAMGroupTenantPolicyAllows :one
SELECT EXISTS (
    SELECT 1
    FROM iam_group_tenant_policies
    WHERE group_id = sqlc.arg(group_id)
      AND tenant_id = sqlc.arg(tenant_id)
      AND status = 'active'
)::boolean;

-- name: UpsertIAMGroupTenantPolicy :one
INSERT INTO iam_group_tenant_policies (
    group_id,
    tenant_id,
    created_by_user_id
) VALUES (
    sqlc.arg(group_id),
    sqlc.arg(tenant_id),
    sqlc.arg(created_by_user_id)
)
ON CONFLICT (group_id, tenant_id) WHERE status = 'active' DO UPDATE
SET
    updated_at = now()
RETURNING *;

-- name: RevokeIAMGroupTenantPoliciesExcept :execrows
UPDATE iam_group_tenant_policies
SET
    status = 'revoked',
    revoked_by_user_id = sqlc.arg(revoked_by_user_id),
    revoked_at = now(),
    updated_at = now()
WHERE group_id = sqlc.arg(group_id)
  AND status = 'active'
  AND NOT (tenant_id = ANY(sqlc.arg(tenant_ids)::bigint[]));
