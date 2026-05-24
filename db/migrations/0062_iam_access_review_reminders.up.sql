CREATE TABLE iam_access_review_reminders (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    public_id UUID NOT NULL DEFAULT uuidv7(),
    tenant_id BIGINT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    recipient_user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    fingerprint TEXT NOT NULL,
    reminder_kind TEXT NOT NULL CHECK (reminder_kind IN ('pending_high_priority', 'decision_followup', 'attestation_due')),
    reminder_key TEXT NOT NULL,
    reminder_date DATE NOT NULL,
    review_kind TEXT NOT NULL DEFAULT '',
    priority TEXT NOT NULL DEFAULT '',
    subject_type TEXT NOT NULL DEFAULT '',
    subject_public_id TEXT NOT NULL DEFAULT '',
    subject_name TEXT NOT NULL DEFAULT '',
    finding TEXT NOT NULL DEFAULT '',
    decision_status TEXT NOT NULL DEFAULT '',
    next_review_at TIMESTAMPTZ,
    item_snapshot JSONB NOT NULL DEFAULT '{}'::jsonb,
    notification_id BIGINT REFERENCES notifications(id) ON DELETE SET NULL,
    status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'sent', 'failed', 'skipped')),
    last_error TEXT NOT NULL DEFAULT '',
    sent_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (btrim(fingerprint) <> ''),
    CHECK (btrim(reminder_key) <> '')
);

CREATE UNIQUE INDEX iam_access_review_reminders_public_id_key
    ON iam_access_review_reminders(public_id);

CREATE UNIQUE INDEX iam_access_review_reminders_tenant_recipient_key_idx
    ON iam_access_review_reminders(tenant_id, recipient_user_id, reminder_key);

CREATE INDEX iam_access_review_reminders_tenant_created_idx
    ON iam_access_review_reminders(tenant_id, created_at DESC, id DESC);

CREATE INDEX iam_access_review_reminders_recipient_created_idx
    ON iam_access_review_reminders(recipient_user_id, created_at DESC, id DESC);
