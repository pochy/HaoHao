CREATE TABLE iam_group_bindings (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    public_id UUID NOT NULL DEFAULT uuidv7(),
    group_id BIGINT NOT NULL REFERENCES iam_groups(id) ON DELETE CASCADE,
    scope_type TEXT NOT NULL CHECK (scope_type = 'tenant'),
    scope_tenant_id BIGINT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    role_code TEXT NOT NULL CHECK (btrim(role_code) <> ''),
    status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'revoked')),
    expires_at TIMESTAMPTZ,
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

CREATE UNIQUE INDEX iam_group_bindings_public_id_key
    ON iam_group_bindings(public_id);

CREATE UNIQUE INDEX iam_group_bindings_active_tenant_role_key
    ON iam_group_bindings(group_id, scope_tenant_id, role_code)
    WHERE status = 'active' AND scope_type = 'tenant';

CREATE INDEX iam_group_bindings_group_idx
    ON iam_group_bindings(group_id, status, id);

CREATE INDEX iam_group_bindings_tenant_role_idx
    ON iam_group_bindings(scope_tenant_id, role_code, status)
    WHERE status = 'active' AND scope_type = 'tenant';
