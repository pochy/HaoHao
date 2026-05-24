CREATE TABLE iam_group_join_requests (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    public_id UUID NOT NULL DEFAULT uuidv7(),
    tenant_id BIGINT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    group_id BIGINT NOT NULL REFERENCES iam_groups(id) ON DELETE CASCADE,
    requester_user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    reason TEXT NOT NULL DEFAULT '',
    requested_expires_at TIMESTAMPTZ,
    status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'approved', 'rejected', 'cancelled')),
    decided_by_user_id BIGINT REFERENCES users(id) ON DELETE SET NULL,
    decided_at TIMESTAMPTZ,
    decision_note TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (btrim(reason) = reason),
    CHECK (btrim(decision_note) = decision_note),
    CHECK (
        (status = 'pending' AND decided_by_user_id IS NULL AND decided_at IS NULL)
        OR (status <> 'pending' AND decided_by_user_id IS NOT NULL AND decided_at IS NOT NULL)
    )
);

CREATE UNIQUE INDEX iam_group_join_requests_public_id_key
    ON iam_group_join_requests(public_id);

CREATE UNIQUE INDEX iam_group_join_requests_pending_user_group_key
    ON iam_group_join_requests(group_id, requester_user_id)
    WHERE status = 'pending';

CREATE INDEX iam_group_join_requests_tenant_status_idx
    ON iam_group_join_requests(tenant_id, status, created_at DESC, id DESC);

CREATE INDEX iam_group_join_requests_group_status_idx
    ON iam_group_join_requests(group_id, status, created_at DESC, id DESC);

CREATE INDEX iam_group_join_requests_requester_idx
    ON iam_group_join_requests(requester_user_id, tenant_id, created_at DESC, id DESC);
