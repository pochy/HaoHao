-- name: ListActiveTenantsForAccessReviewReminders :many
SELECT
    id,
    slug,
    display_name,
    active,
    created_at,
    updated_at
FROM tenants
WHERE active = true
ORDER BY slug ASC;

-- name: ListTenantAdminRecipientsForAccessReviewReminder :many
SELECT DISTINCT
    u.id,
    u.public_id,
    u.email,
    u.display_name
FROM tenant_memberships tm
JOIN roles r ON r.id = tm.role_id
JOIN users u ON u.id = tm.user_id
WHERE tm.tenant_id = sqlc.arg(tenant_id)
  AND tm.active = true
  AND r.code = 'tenant_admin'
  AND u.deactivated_at IS NULL
ORDER BY u.email ASC, u.id ASC;

-- name: GetLatestIAMAccessReviewAttestationForTenant :one
SELECT *
FROM iam_access_review_attestations
WHERE tenant_id = sqlc.arg(tenant_id)
ORDER BY submitted_at DESC, id DESC
LIMIT 1;

-- name: CreateIAMAccessReviewReminder :one
INSERT INTO iam_access_review_reminders (
    tenant_id,
    recipient_user_id,
    fingerprint,
    reminder_kind,
    reminder_key,
    reminder_date,
    review_kind,
    priority,
    subject_type,
    subject_public_id,
    subject_name,
    finding,
    decision_status,
    next_review_at,
    item_snapshot
) VALUES (
    sqlc.arg(tenant_id),
    sqlc.arg(recipient_user_id),
    sqlc.arg(fingerprint),
    sqlc.arg(reminder_kind),
    sqlc.arg(reminder_key),
    sqlc.arg(reminder_date),
    sqlc.arg(review_kind),
    sqlc.arg(priority),
    sqlc.arg(subject_type),
    sqlc.arg(subject_public_id),
    sqlc.arg(subject_name),
    sqlc.arg(finding),
    sqlc.arg(decision_status),
    sqlc.arg(next_review_at),
    COALESCE(sqlc.arg(item_snapshot)::jsonb, '{}'::jsonb)
)
ON CONFLICT (tenant_id, recipient_user_id, reminder_key) DO NOTHING
RETURNING *;

-- name: MarkIAMAccessReviewReminderSent :one
UPDATE iam_access_review_reminders
SET
    status = 'sent',
    notification_id = sqlc.arg(notification_id),
    last_error = '',
    sent_at = now(),
    updated_at = now()
WHERE id = sqlc.arg(id)
RETURNING *;

-- name: MarkIAMAccessReviewReminderFailed :one
UPDATE iam_access_review_reminders
SET
    status = 'failed',
    last_error = sqlc.arg(last_error),
    updated_at = now()
WHERE id = sqlc.arg(id)
RETURNING *;
