-- name: UpsertIAMAccessReviewDecision :one
INSERT INTO iam_access_review_decisions (
    tenant_id,
    fingerprint,
    review_kind,
    subject_type,
    subject_public_id,
    subject_name,
    finding,
    item_snapshot,
    decision_status,
    decision_note,
    next_review_at,
    decided_by_user_id
) VALUES (
    sqlc.arg(tenant_id),
    sqlc.arg(fingerprint),
    sqlc.arg(review_kind),
    sqlc.arg(subject_type),
    sqlc.arg(subject_public_id),
    sqlc.arg(subject_name),
    sqlc.arg(finding),
    COALESCE(sqlc.arg(item_snapshot)::jsonb, '{}'::jsonb),
    sqlc.arg(decision_status),
    sqlc.arg(decision_note),
    sqlc.arg(next_review_at),
    sqlc.arg(decided_by_user_id)
)
ON CONFLICT (tenant_id, fingerprint) DO UPDATE
SET
    review_kind = EXCLUDED.review_kind,
    subject_type = EXCLUDED.subject_type,
    subject_public_id = EXCLUDED.subject_public_id,
    subject_name = EXCLUDED.subject_name,
    finding = EXCLUDED.finding,
    item_snapshot = EXCLUDED.item_snapshot,
    decision_status = EXCLUDED.decision_status,
    decision_note = EXCLUDED.decision_note,
    next_review_at = EXCLUDED.next_review_at,
    decided_by_user_id = EXCLUDED.decided_by_user_id,
    decided_at = now(),
    updated_at = now()
RETURNING *;

-- name: ListIAMAccessReviewDecisionsForTenant :many
SELECT *
FROM iam_access_review_decisions
WHERE tenant_id = sqlc.arg(tenant_id)
  AND fingerprint = ANY(sqlc.arg(fingerprints)::text[])
ORDER BY updated_at DESC, id DESC;

-- name: CreateIAMAccessReviewAttestation :one
INSERT INTO iam_access_review_attestations (
    tenant_id,
    focus,
    include_system,
    stale_days,
    item_limit,
    total_count,
    reviewed_count,
    pending_count,
    high_priority_count,
    medium_priority_count,
    filter_snapshot,
    note,
    submitted_by_user_id
) VALUES (
    sqlc.arg(tenant_id),
    sqlc.arg(focus),
    sqlc.arg(include_system),
    sqlc.arg(stale_days),
    sqlc.arg(item_limit),
    sqlc.arg(total_count),
    sqlc.arg(reviewed_count),
    sqlc.arg(pending_count),
    sqlc.arg(high_priority_count),
    sqlc.arg(medium_priority_count),
    COALESCE(sqlc.arg(filter_snapshot)::jsonb, '{}'::jsonb),
    sqlc.arg(note),
    sqlc.arg(submitted_by_user_id)
)
RETURNING *;

-- name: ListIAMAccessReviewAttestationsForTenant :many
SELECT *
FROM iam_access_review_attestations
WHERE tenant_id = sqlc.arg(tenant_id)
ORDER BY submitted_at DESC, id DESC
LIMIT sqlc.arg(limit_count);
