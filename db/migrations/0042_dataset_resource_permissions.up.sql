CREATE TABLE tenant_data_access_scopes (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    public_id UUID NOT NULL DEFAULT uuidv7(),
    tenant_id BIGINT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX tenant_data_access_scopes_public_id_key
    ON tenant_data_access_scopes(public_id);

CREATE UNIQUE INDEX tenant_data_access_scopes_tenant_key
    ON tenant_data_access_scopes(tenant_id);

CREATE TABLE dataset_permission_grants (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    tenant_id BIGINT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    resource_type TEXT NOT NULL,
    resource_public_id UUID,
    subject_type TEXT NOT NULL,
    subject_user_id BIGINT REFERENCES users(id) ON DELETE CASCADE,
    action TEXT NOT NULL,
    created_by_user_id BIGINT REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    revoked_at TIMESTAMPTZ,
    CHECK (resource_type IN ('data_scope', 'dataset', 'work_table', 'data_pipeline')),
    CHECK ((resource_type = 'data_scope' AND resource_public_id IS NULL) OR (resource_type <> 'data_scope' AND resource_public_id IS NOT NULL)),
    CHECK (subject_type = 'user'),
    CHECK (subject_user_id IS NOT NULL),
    CHECK (btrim(action) <> '')
);

CREATE UNIQUE INDEX dataset_permission_grants_active_user_key
    ON dataset_permission_grants(tenant_id, resource_type, COALESCE(resource_public_id, '00000000-0000-0000-0000-000000000000'::uuid), subject_user_id, action)
    WHERE revoked_at IS NULL AND subject_type = 'user';

CREATE INDEX dataset_permission_grants_resource_idx
    ON dataset_permission_grants(tenant_id, resource_type, resource_public_id, subject_type, created_at DESC)
    WHERE revoked_at IS NULL;

INSERT INTO tenant_data_access_scopes (tenant_id)
SELECT t.id
FROM tenants t
ON CONFLICT (tenant_id) DO NOTHING;
