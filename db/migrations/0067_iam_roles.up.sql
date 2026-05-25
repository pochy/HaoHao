CREATE TABLE iam_roles (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    public_id UUID NOT NULL DEFAULT uuidv7(),
    tenant_id BIGINT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    trusted_entity_type TEXT NOT NULL DEFAULT 'iam_group'
        CHECK (trusted_entity_type IN ('iam_group')),
    status TEXT NOT NULL DEFAULT 'active'
        CHECK (status IN ('active', 'archived')),
    created_by_user_id BIGINT REFERENCES users(id) ON DELETE SET NULL,
    archived_by_user_id BIGINT REFERENCES users(id) ON DELETE SET NULL,
    archived_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT iam_roles_public_id_key UNIQUE (public_id),
    CONSTRAINT iam_roles_name_check CHECK (btrim(name) <> '')
);

CREATE UNIQUE INDEX iam_roles_active_name_key
    ON iam_roles(tenant_id, lower(name))
    WHERE status = 'active';

CREATE INDEX iam_roles_tenant_status_idx
    ON iam_roles(tenant_id, status, updated_at DESC, id DESC);

CREATE TABLE iam_role_policy_items (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    role_id BIGINT NOT NULL REFERENCES iam_roles(id) ON DELETE CASCADE,
    kind TEXT NOT NULL CHECK (kind IN ('tenant_role', 'drive', 'data_access')),
    scope_type TEXT NOT NULL,
    scope_tenant_id BIGINT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    resource_public_id UUID,
    role_code TEXT NOT NULL,
    expires_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT iam_role_policy_items_role_code_check CHECK (btrim(role_code) <> ''),
    CONSTRAINT iam_role_policy_items_scope_check CHECK (
        (kind = 'tenant_role' AND scope_type = 'tenant' AND resource_public_id IS NULL)
        OR (kind = 'drive' AND scope_type IN ('drive_workspace', 'drive_folder', 'drive_file') AND resource_public_id IS NOT NULL)
        OR (kind = 'data_access' AND scope_type = 'data_scope' AND resource_public_id IS NULL)
        OR (kind = 'data_access' AND scope_type IN ('dataset', 'work_table', 'data_pipeline') AND resource_public_id IS NOT NULL)
    )
);

CREATE INDEX iam_role_policy_items_role_idx
    ON iam_role_policy_items(role_id, kind, scope_type, role_code, id);

CREATE TABLE iam_role_group_assignments (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    role_id BIGINT NOT NULL REFERENCES iam_roles(id) ON DELETE CASCADE,
    group_id BIGINT NOT NULL REFERENCES iam_groups(id) ON DELETE CASCADE,
    status TEXT NOT NULL DEFAULT 'active'
        CHECK (status IN ('active', 'revoked')),
    created_by_user_id BIGINT REFERENCES users(id) ON DELETE SET NULL,
    revoked_by_user_id BIGINT REFERENCES users(id) ON DELETE SET NULL,
    revoked_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX iam_role_group_assignments_active_key
    ON iam_role_group_assignments(role_id, group_id)
    WHERE status = 'active';

CREATE INDEX iam_role_group_assignments_group_idx
    ON iam_role_group_assignments(group_id, status);

CREATE TABLE iam_role_materialized_bindings (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    role_id BIGINT NOT NULL REFERENCES iam_roles(id) ON DELETE CASCADE,
    assignment_id BIGINT NOT NULL REFERENCES iam_role_group_assignments(id) ON DELETE CASCADE,
    policy_item_id BIGINT NOT NULL REFERENCES iam_role_policy_items(id) ON DELETE CASCADE,
    binding_id BIGINT NOT NULL REFERENCES iam_group_bindings(id) ON DELETE CASCADE,
    status TEXT NOT NULL DEFAULT 'active'
        CHECK (status IN ('active', 'revoked', 'retained')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX iam_role_materialized_bindings_active_key
    ON iam_role_materialized_bindings(role_id, assignment_id, policy_item_id, binding_id)
    WHERE status = 'active';

CREATE INDEX iam_role_materialized_bindings_binding_idx
    ON iam_role_materialized_bindings(binding_id, status);
