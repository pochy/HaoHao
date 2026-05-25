CREATE TABLE iam_access_boundaries (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    public_id UUID NOT NULL DEFAULT uuidv7(),
    tenant_id BIGINT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    principal_type TEXT NOT NULL,
    principal_user_id BIGINT REFERENCES users(id) ON DELETE CASCADE,
    principal_group_id BIGINT REFERENCES iam_groups(id) ON DELETE CASCADE,
    scope_type TEXT NOT NULL,
    resource_public_id UUID,
    allowed_actions JSONB NOT NULL DEFAULT '[]'::jsonb,
    conditions_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    status TEXT NOT NULL DEFAULT 'active',
    created_by_user_id BIGINT REFERENCES users(id) ON DELETE SET NULL,
    revoked_by_user_id BIGINT REFERENCES users(id) ON DELETE SET NULL,
    revoked_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT iam_access_boundaries_name_check CHECK (btrim(name) <> ''),
    CONSTRAINT iam_access_boundaries_principal_type_check CHECK (principal_type IN ('user', 'iam_group')),
    CONSTRAINT iam_access_boundaries_principal_shape_check CHECK (
        (principal_type = 'user' AND principal_user_id IS NOT NULL AND principal_group_id IS NULL)
        OR (principal_type = 'iam_group' AND principal_group_id IS NOT NULL AND principal_user_id IS NULL)
    ),
    CONSTRAINT iam_access_boundaries_scope_type_check CHECK (scope_type IN ('drive_workspace', 'drive_folder', 'drive_file', 'data_scope', 'dataset', 'work_table', 'data_pipeline')),
    CONSTRAINT iam_access_boundaries_scope_shape_check CHECK (
        (scope_type = 'data_scope' AND resource_public_id IS NULL)
        OR (scope_type <> 'data_scope' AND resource_public_id IS NOT NULL)
    ),
    CONSTRAINT iam_access_boundaries_allowed_actions_array_check CHECK (jsonb_typeof(allowed_actions) = 'array'),
    CONSTRAINT iam_access_boundaries_conditions_object_check CHECK (jsonb_typeof(conditions_json) = 'object'),
    CONSTRAINT iam_access_boundaries_status_check CHECK (status IN ('active', 'revoked')),
    CONSTRAINT iam_access_boundaries_revoked_shape_check CHECK (
        (status = 'active' AND revoked_at IS NULL)
        OR (status = 'revoked' AND revoked_at IS NOT NULL)
    )
);

CREATE UNIQUE INDEX iam_access_boundaries_public_id_key ON iam_access_boundaries (public_id);
CREATE INDEX iam_access_boundaries_tenant_status_idx ON iam_access_boundaries (tenant_id, status, updated_at DESC, id DESC);
CREATE INDEX iam_access_boundaries_user_active_idx ON iam_access_boundaries (tenant_id, principal_user_id, scope_type, status)
    WHERE principal_type = 'user' AND status = 'active';
CREATE INDEX iam_access_boundaries_group_active_idx ON iam_access_boundaries (tenant_id, principal_group_id, scope_type, status)
    WHERE principal_type = 'iam_group' AND status = 'active';
