CREATE TABLE tenant_identity_mappings (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    public_id UUID NOT NULL DEFAULT uuidv7(),
    provider TEXT NOT NULL CHECK (provider IN ('zitadel')),
    tenant_id BIGINT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    external_org_id TEXT NOT NULL CHECK (btrim(external_org_id) <> ''),
    external_org_domain TEXT NOT NULL DEFAULT '',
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

CREATE UNIQUE INDEX tenant_identity_mappings_public_id_key
    ON tenant_identity_mappings(public_id);

CREATE UNIQUE INDEX tenant_identity_mappings_active_provider_org_key
    ON tenant_identity_mappings(provider, external_org_id)
    WHERE status = 'active';

CREATE UNIQUE INDEX tenant_identity_mappings_active_provider_tenant_key
    ON tenant_identity_mappings(provider, tenant_id)
    WHERE status = 'active';

CREATE INDEX tenant_identity_mappings_tenant_idx
    ON tenant_identity_mappings(tenant_id, status, id);

ALTER TABLE iam_groups
    DROP CONSTRAINT iam_groups_source_check,
    ADD CONSTRAINT iam_groups_source_check CHECK (source IN ('local', 'scim', 'provider_claim', 'system', 'drive_group', 'dataset_permission_group', 'zitadel')),
    ADD CONSTRAINT iam_groups_zitadel_external_id_check CHECK (source <> 'zitadel' OR external_id IS NOT NULL);

CREATE UNIQUE INDEX iam_groups_zitadel_external_id_key
    ON iam_groups(external_id)
    WHERE source = 'zitadel'
      AND external_id IS NOT NULL
      AND deleted_at IS NULL;
