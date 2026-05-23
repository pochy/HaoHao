CREATE TABLE iam_group_tenant_policies (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    public_id UUID NOT NULL DEFAULT uuidv7(),
    group_id BIGINT NOT NULL REFERENCES iam_groups(id) ON DELETE CASCADE,
    tenant_id BIGINT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'revoked')),
    created_by_user_id BIGINT REFERENCES users(id) ON DELETE SET NULL,
    revoked_by_user_id BIGINT REFERENCES users(id) ON DELETE SET NULL,
    revoked_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (
        (status = 'active' AND revoked_at IS NULL)
        OR (status = 'revoked' AND revoked_at IS NOT NULL)
    )
);

CREATE UNIQUE INDEX iam_group_tenant_policies_public_id_key
    ON iam_group_tenant_policies(public_id);

CREATE UNIQUE INDEX iam_group_tenant_policies_active_group_tenant_key
    ON iam_group_tenant_policies(group_id, tenant_id)
    WHERE status = 'active';

CREATE INDEX iam_group_tenant_policies_group_idx
    ON iam_group_tenant_policies(group_id, status, tenant_id);

INSERT INTO iam_group_tenant_policies (
    group_id,
    tenant_id
)
SELECT DISTINCT
    g.id,
    b.scope_tenant_id
FROM iam_groups g
JOIN iam_group_bindings b ON b.group_id = g.id
WHERE g.source = 'scim'
  AND g.deleted_at IS NULL
  AND b.status IN ('active', 'pending_sync');
