-- name: CreatePasswordResetToken :one
INSERT INTO password_reset_tokens (
    user_id,
    tenant_id,
    requested_by_user_id,
    token_hash,
    source,
    expires_at
) VALUES (
    $1,
    $2,
    $3,
    $4,
    $5,
    $6
)
RETURNING
    id,
    public_id,
    user_id,
    tenant_id,
    requested_by_user_id,
    token_hash,
    source,
    expires_at,
    used_at,
    created_at;

-- name: GetPendingPasswordResetTokenByHash :one
SELECT
    id,
    public_id,
    user_id,
    tenant_id,
    requested_by_user_id,
    token_hash,
    source,
    expires_at,
    used_at,
    created_at
FROM password_reset_tokens
WHERE token_hash = $1
  AND used_at IS NULL
  AND expires_at > now()
LIMIT 1;

-- name: MarkPasswordResetTokenUsed :execrows
UPDATE password_reset_tokens
SET used_at = now()
WHERE id = $1
  AND used_at IS NULL;
