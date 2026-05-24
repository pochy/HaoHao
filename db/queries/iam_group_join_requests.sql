-- name: CreateIAMGroupJoinRequest :one
INSERT INTO iam_group_join_requests (
    tenant_id,
    group_id,
    requester_user_id,
    reason,
    requested_expires_at
) VALUES (
    sqlc.arg(tenant_id),
    sqlc.arg(group_id),
    sqlc.arg(requester_user_id),
    sqlc.arg(reason),
    sqlc.arg(requested_expires_at)
)
RETURNING *;

-- name: UserIsActiveIAMGroupMember :one
SELECT EXISTS (
    SELECT 1
    FROM iam_group_members
    WHERE group_id = sqlc.arg(group_id)
      AND user_id = sqlc.arg(user_id)
      AND deleted_at IS NULL
)::boolean AS ok;

-- name: GetIAMGroupJoinRequestByPublicIDForGroup :one
SELECT *
FROM iam_group_join_requests
WHERE public_id = sqlc.arg(public_id)
  AND group_id = sqlc.arg(group_id);

-- name: ListIAMGroupJoinRequestsForRequester :many
SELECT
    r.*,
    g.public_id AS group_public_id,
    g.name AS group_name,
    g.display_name AS group_display_name,
    u.public_id AS requester_user_public_id,
    u.email AS requester_email,
    u.display_name AS requester_display_name
FROM iam_group_join_requests r
JOIN iam_groups g ON g.id = r.group_id
JOIN users u ON u.id = r.requester_user_id
WHERE r.tenant_id = sqlc.arg(tenant_id)
  AND r.requester_user_id = sqlc.arg(requester_user_id)
  AND (sqlc.arg(status)::text = '' OR r.status = sqlc.arg(status))
ORDER BY r.created_at DESC, r.id DESC
LIMIT sqlc.arg(limit_count);

-- name: ListIAMGroupJoinRequestsForGroup :many
SELECT
    r.*,
    g.public_id AS group_public_id,
    g.name AS group_name,
    g.display_name AS group_display_name,
    u.public_id AS requester_user_public_id,
    u.email AS requester_email,
    u.display_name AS requester_display_name
FROM iam_group_join_requests r
JOIN iam_groups g ON g.id = r.group_id
JOIN users u ON u.id = r.requester_user_id
WHERE r.tenant_id = sqlc.arg(tenant_id)
  AND r.group_id = sqlc.arg(group_id)
  AND (sqlc.arg(status)::text = '' OR r.status = sqlc.arg(status))
ORDER BY r.created_at DESC, r.id DESC
LIMIT sqlc.arg(limit_count);

-- name: DecideIAMGroupJoinRequest :one
UPDATE iam_group_join_requests
SET
    status = sqlc.arg(status),
    decided_by_user_id = sqlc.arg(decided_by_user_id),
    decided_at = now(),
    decision_note = sqlc.arg(decision_note),
    updated_at = now()
WHERE id = sqlc.arg(id)
  AND status = 'pending'
RETURNING *;
