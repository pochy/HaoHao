ALTER TABLE tenant_memberships
    DROP CONSTRAINT tenant_memberships_source_check,
    ADD CONSTRAINT tenant_memberships_source_check CHECK (source IN ('provider_claim', 'scim', 'local_override', 'zitadel'));

CREATE TABLE external_role_mappings (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    public_id UUID NOT NULL DEFAULT uuidv7(),
    provider TEXT NOT NULL CHECK (provider IN ('zitadel')),
    external_project_id TEXT NOT NULL DEFAULT '',
    external_role_key TEXT NOT NULL CHECK (btrim(external_role_key) <> ''),
    target_scope TEXT NOT NULL CHECK (target_scope IN ('platform', 'tenant')),
    target_role_code TEXT NOT NULL CHECK (btrim(target_role_code) <> ''),
    status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'revoked')),
    last_synced_at TIMESTAMPTZ,
    sync_error TEXT NOT NULL DEFAULT '',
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

CREATE UNIQUE INDEX external_role_mappings_public_id_key
    ON external_role_mappings(public_id);

CREATE UNIQUE INDEX external_role_mappings_active_key
    ON external_role_mappings(provider, external_project_id, external_role_key, target_scope, target_role_code)
    WHERE status = 'active';

CREATE INDEX external_role_mappings_provider_status_idx
    ON external_role_mappings(provider, status, id);

CREATE TABLE external_role_assignments (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    public_id UUID NOT NULL DEFAULT uuidv7(),
    provider TEXT NOT NULL CHECK (provider IN ('zitadel')),
    external_assignment_id TEXT NOT NULL,
    external_project_id TEXT NOT NULL DEFAULT '',
    external_org_id TEXT NOT NULL DEFAULT '',
    external_user_id TEXT NOT NULL CHECK (btrim(external_user_id) <> ''),
    external_role_key TEXT NOT NULL CHECK (btrim(external_role_key) <> ''),
    role_mapping_id BIGINT REFERENCES external_role_mappings(id) ON DELETE SET NULL,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    tenant_id BIGINT REFERENCES tenants(id) ON DELETE CASCADE,
    role_id BIGINT NOT NULL REFERENCES roles(id) ON DELETE CASCADE,
    target_scope TEXT NOT NULL CHECK (target_scope IN ('platform', 'tenant')),
    status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'revoked')),
    last_synced_at TIMESTAMPTZ,
    sync_error TEXT NOT NULL DEFAULT '',
    revoked_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK ((target_scope = 'platform' AND tenant_id IS NULL) OR (target_scope = 'tenant' AND tenant_id IS NOT NULL)),
    CHECK (
        (status = 'active' AND revoked_at IS NULL)
        OR (status = 'revoked' AND revoked_at IS NOT NULL)
    )
);

CREATE UNIQUE INDEX external_role_assignments_public_id_key
    ON external_role_assignments(public_id);

CREATE UNIQUE INDEX external_role_assignments_active_key
    ON external_role_assignments(provider, external_project_id, external_org_id, external_user_id, external_role_key, target_scope, COALESCE(tenant_id, 0), role_id)
    WHERE status = 'active';

CREATE INDEX external_role_assignments_provider_status_idx
    ON external_role_assignments(provider, status, id);

CREATE TABLE external_identity_sync_runs (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    public_id UUID NOT NULL DEFAULT uuidv7(),
    provider TEXT NOT NULL CHECK (provider IN ('zitadel')),
    trigger TEXT NOT NULL CHECK (trigger IN ('manual_sync', 'scheduled_sync', 'manual_repair', 'startup')),
    status TEXT NOT NULL DEFAULT 'running' CHECK (status IN ('running', 'succeeded', 'failed')),
    group_count INTEGER NOT NULL DEFAULT 0 CHECK (group_count >= 0),
    member_count INTEGER NOT NULL DEFAULT 0 CHECK (member_count >= 0),
    role_assignment_count INTEGER NOT NULL DEFAULT 0 CHECK (role_assignment_count >= 0),
    drift_count INTEGER NOT NULL DEFAULT 0 CHECK (drift_count >= 0),
    repaired_count INTEGER NOT NULL DEFAULT 0 CHECK (repaired_count >= 0),
    sync_error TEXT NOT NULL DEFAULT '',
    created_by_user_id BIGINT REFERENCES users(id) ON DELETE SET NULL,
    started_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    completed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK ((status = 'running' AND completed_at IS NULL) OR (status <> 'running' AND completed_at IS NOT NULL))
);

CREATE UNIQUE INDEX external_identity_sync_runs_public_id_key
    ON external_identity_sync_runs(public_id);

CREATE INDEX external_identity_sync_runs_provider_started_idx
    ON external_identity_sync_runs(provider, started_at DESC, id DESC);
