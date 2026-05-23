-- name: CreateIAMGroup :one
INSERT INTO iam_groups (
    tenant_id,
    scope_type,
    group_type,
    name,
    display_name,
    description,
    source,
    external_id,
    created_by_user_id
) VALUES (
    sqlc.arg(tenant_id),
    sqlc.arg(scope_type),
    sqlc.arg(group_type),
    sqlc.arg(name),
    sqlc.arg(display_name),
    sqlc.arg(description),
    sqlc.arg(source),
    sqlc.arg(external_id),
    sqlc.arg(created_by_user_id)
)
RETURNING *;

-- name: GetIAMGroupByPublicID :one
SELECT *
FROM iam_groups
WHERE public_id = sqlc.arg(public_id)
  AND deleted_at IS NULL;

-- name: GetSCIMIAMGroupByExternalID :one
SELECT *
FROM iam_groups
WHERE source = 'scim'
  AND external_id = sqlc.arg(external_id)
  AND deleted_at IS NULL
LIMIT 1;

-- name: GetSCIMIAMGroupByPublicID :one
SELECT *
FROM iam_groups
WHERE source = 'scim'
  AND public_id = sqlc.arg(public_id)
  AND deleted_at IS NULL
LIMIT 1;

-- name: ListSCIMIAMGroups :many
SELECT *
FROM iam_groups
WHERE source = 'scim'
  AND deleted_at IS NULL
ORDER BY id ASC
LIMIT sqlc.arg(limit_count)
OFFSET sqlc.arg(offset_count);

-- name: UpsertSCIMPlatformIAMGroup :one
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
    'scim',
    sqlc.arg(external_id),
    'active',
    NULL
)
ON CONFLICT (external_id) WHERE source = 'scim' AND external_id IS NOT NULL AND deleted_at IS NULL DO UPDATE
SET display_name = EXCLUDED.display_name,
    description = EXCLUDED.description,
    status = 'active',
    updated_at = now()
RETURNING *;

-- name: ListPlatformIAMGroups :many
SELECT *
FROM iam_groups
WHERE scope_type = 'platform'
  AND status = 'active'
  AND deleted_at IS NULL
ORDER BY name ASC, id ASC
LIMIT sqlc.arg(limit_count);

-- name: ListTenantIAMGroups :many
SELECT *
FROM iam_groups
WHERE scope_type = 'tenant'
  AND tenant_id = sqlc.arg(tenant_id)
  AND status = 'active'
  AND deleted_at IS NULL
ORDER BY name ASC, id ASC
LIMIT sqlc.arg(limit_count);

-- name: UpdateIAMGroup :one
UPDATE iam_groups
SET
    group_type = sqlc.arg(group_type),
    name = sqlc.arg(name),
    display_name = sqlc.arg(display_name),
    description = sqlc.arg(description),
    updated_at = now()
WHERE id = sqlc.arg(id)
  AND status = 'active'
  AND deleted_at IS NULL
RETURNING *;

-- name: ArchiveIAMGroup :one
UPDATE iam_groups
SET
    status = 'archived',
    deleted_at = COALESCE(deleted_at, now()),
    updated_at = now()
WHERE id = sqlc.arg(id)
  AND status = 'active'
  AND deleted_at IS NULL
RETURNING *;

-- name: AddIAMGroupMember :one
INSERT INTO iam_group_members (
    group_id,
    user_id,
    added_by_user_id,
    expires_at
) VALUES (
    sqlc.arg(group_id),
    sqlc.arg(user_id),
    sqlc.arg(added_by_user_id),
    sqlc.arg(expires_at)
)
RETURNING *;

-- name: UpdateIAMGroupMemberExpiry :one
UPDATE iam_group_members
SET
    expires_at = sqlc.arg(expires_at),
    updated_at = now()
WHERE group_id = sqlc.arg(group_id)
  AND user_id = sqlc.arg(user_id)
  AND deleted_at IS NULL
RETURNING *;

-- name: RemoveIAMGroupMember :one
UPDATE iam_group_members
SET
    deleted_at = COALESCE(deleted_at, now()),
    updated_at = now()
WHERE group_id = sqlc.arg(group_id)
  AND user_id = sqlc.arg(user_id)
  AND deleted_at IS NULL
RETURNING *;

-- name: RemoveUserIAMGroupMemberships :execrows
UPDATE iam_group_members
SET
    deleted_at = COALESCE(deleted_at, now()),
    updated_at = now()
WHERE user_id = sqlc.arg(user_id)
  AND deleted_at IS NULL;

-- name: ListIAMGroupMembers :many
SELECT
    gm.id,
    gm.group_id,
    u.id AS user_id,
    u.public_id AS user_public_id,
    u.email,
    u.display_name,
    gm.added_by_user_id,
    gm.expires_at,
    gm.created_at
FROM iam_group_members gm
JOIN users u ON u.id = gm.user_id
WHERE gm.group_id = sqlc.arg(group_id)
  AND gm.deleted_at IS NULL
ORDER BY u.email ASC, gm.id ASC;

-- name: ReplaceIAMGroupMembers :exec
WITH requested_members AS (
    SELECT DISTINCT unnest(sqlc.arg(user_ids)::bigint[]) AS user_id
),
inserted_members AS (
    INSERT INTO iam_group_members (
        group_id,
        user_id,
        added_by_user_id
    )
    SELECT
        sqlc.arg(group_id),
        requested_members.user_id,
        sqlc.narg(added_by_user_id)
    FROM requested_members
    WHERE NOT EXISTS (
        SELECT 1
        FROM iam_group_members existing
        WHERE existing.group_id = sqlc.arg(group_id)
          AND existing.user_id = requested_members.user_id
          AND existing.deleted_at IS NULL
    )
    RETURNING id
)
UPDATE iam_group_members existing
SET deleted_at = COALESCE(existing.deleted_at, now()),
    updated_at = now()
WHERE existing.group_id = sqlc.arg(group_id)
  AND existing.deleted_at IS NULL
  AND NOT EXISTS (
      SELECT 1
      FROM requested_members
      WHERE requested_members.user_id = existing.user_id
  );

-- name: AddIAMGroupOwner :one
INSERT INTO iam_group_owners (
    group_id,
    user_id,
    added_by_user_id
) VALUES (
    sqlc.arg(group_id),
    sqlc.arg(user_id),
    sqlc.arg(added_by_user_id)
)
RETURNING *;

-- name: RemoveIAMGroupOwner :one
UPDATE iam_group_owners
SET
    deleted_at = COALESCE(deleted_at, now()),
    updated_at = now()
WHERE group_id = sqlc.arg(group_id)
  AND user_id = sqlc.arg(user_id)
  AND deleted_at IS NULL
RETURNING *;

-- name: ListIAMGroupOwners :many
SELECT
    go.id,
    go.group_id,
    u.id AS user_id,
    u.public_id AS user_public_id,
    u.email,
    u.display_name,
    go.added_by_user_id,
    go.created_at
FROM iam_group_owners go
JOIN users u ON u.id = go.user_id
WHERE go.group_id = sqlc.arg(group_id)
  AND go.deleted_at IS NULL
ORDER BY u.email ASC, go.id ASC;

-- name: CountIAMGroupOwners :one
SELECT COUNT(*)::bigint
FROM iam_group_owners
WHERE group_id = sqlc.arg(group_id)
  AND deleted_at IS NULL;

-- name: UserIsIAMGroupOwner :one
SELECT EXISTS (
    SELECT 1
    FROM iam_group_owners
    WHERE group_id = sqlc.arg(group_id)
      AND user_id = sqlc.arg(user_id)
      AND deleted_at IS NULL
)::boolean AS ok;
