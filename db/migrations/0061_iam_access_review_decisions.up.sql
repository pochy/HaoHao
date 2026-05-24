CREATE TABLE iam_access_review_decisions (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    public_id UUID NOT NULL DEFAULT uuidv7(),
    tenant_id BIGINT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    fingerprint TEXT NOT NULL,
    review_kind TEXT NOT NULL CHECK (review_kind IN ('sensitive_permission', 'unused_group')),
    subject_type TEXT NOT NULL CHECK (subject_type IN ('user', 'group')),
    subject_public_id TEXT NOT NULL,
    subject_name TEXT NOT NULL DEFAULT '',
    finding TEXT NOT NULL,
    item_snapshot JSONB NOT NULL DEFAULT '{}'::jsonb,
    decision_status TEXT NOT NULL CHECK (decision_status IN ('approved', 'remediation_required', 'remediated', 'dismissed')),
    decision_note TEXT NOT NULL DEFAULT '',
    next_review_at TIMESTAMPTZ,
    decided_by_user_id BIGINT REFERENCES users(id) ON DELETE SET NULL,
    decided_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (btrim(fingerprint) <> ''),
    CHECK (btrim(subject_public_id) <> ''),
    CHECK (btrim(finding) <> ''),
    CHECK (btrim(decision_note) = decision_note)
);

CREATE UNIQUE INDEX iam_access_review_decisions_public_id_key
    ON iam_access_review_decisions(public_id);

CREATE UNIQUE INDEX iam_access_review_decisions_tenant_fingerprint_key
    ON iam_access_review_decisions(tenant_id, fingerprint);

CREATE INDEX iam_access_review_decisions_tenant_status_idx
    ON iam_access_review_decisions(tenant_id, decision_status, updated_at DESC, id DESC);

CREATE TABLE iam_access_review_attestations (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    public_id UUID NOT NULL DEFAULT uuidv7(),
    tenant_id BIGINT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    focus TEXT NOT NULL,
    include_system BOOLEAN NOT NULL DEFAULT false,
    stale_days INTEGER NOT NULL,
    item_limit INTEGER NOT NULL,
    total_count INTEGER NOT NULL,
    reviewed_count INTEGER NOT NULL,
    pending_count INTEGER NOT NULL,
    high_priority_count INTEGER NOT NULL,
    medium_priority_count INTEGER NOT NULL,
    filter_snapshot JSONB NOT NULL DEFAULT '{}'::jsonb,
    note TEXT NOT NULL DEFAULT '',
    submitted_by_user_id BIGINT REFERENCES users(id) ON DELETE SET NULL,
    submitted_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (btrim(focus) <> ''),
    CHECK (stale_days > 0),
    CHECK (item_limit > 0),
    CHECK (total_count >= 0),
    CHECK (reviewed_count >= 0),
    CHECK (pending_count >= 0),
    CHECK (high_priority_count >= 0),
    CHECK (medium_priority_count >= 0),
    CHECK (btrim(note) = note)
);

CREATE UNIQUE INDEX iam_access_review_attestations_public_id_key
    ON iam_access_review_attestations(public_id);

CREATE INDEX iam_access_review_attestations_tenant_submitted_idx
    ON iam_access_review_attestations(tenant_id, submitted_at DESC, id DESC);
