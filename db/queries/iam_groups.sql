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
    added_by_user_id
) VALUES (
    sqlc.arg(group_id),
    sqlc.arg(user_id),
    sqlc.arg(added_by_user_id)
)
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

-- name: ListIAMGroupMembers :many
SELECT
    gm.id,
    gm.group_id,
    u.id AS user_id,
    u.public_id AS user_public_id,
    u.email,
    u.display_name,
    gm.added_by_user_id,
    gm.created_at
FROM iam_group_members gm
JOIN users u ON u.id = gm.user_id
WHERE gm.group_id = sqlc.arg(group_id)
  AND gm.deleted_at IS NULL
ORDER BY u.email ASC, gm.id ASC;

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
