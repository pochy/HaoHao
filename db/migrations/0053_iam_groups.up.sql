CREATE TABLE iam_groups (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    public_id UUID NOT NULL DEFAULT uuidv7(),
    tenant_id BIGINT REFERENCES tenants(id) ON DELETE CASCADE,
    scope_type TEXT NOT NULL CHECK (scope_type IN ('platform', 'tenant')),
    group_type TEXT NOT NULL CHECK (group_type IN ('org', 'access', 'collaboration', 'enforcement', 'system')),
    name TEXT NOT NULL CHECK (btrim(name) <> ''),
    display_name TEXT NOT NULL CHECK (btrim(display_name) <> ''),
    description TEXT NOT NULL DEFAULT '',
    source TEXT NOT NULL DEFAULT 'local' CHECK (source IN ('local', 'scim', 'provider_claim', 'system')),
    external_id TEXT,
    status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'archived')),
    created_by_user_id BIGINT REFERENCES users(id) ON DELETE SET NULL,
    deleted_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (
        (scope_type = 'platform' AND tenant_id IS NULL)
        OR (scope_type = 'tenant' AND tenant_id IS NOT NULL)
    ),
    CHECK (external_id IS NULL OR btrim(external_id) <> '')
);

CREATE UNIQUE INDEX iam_groups_public_id_key
    ON iam_groups(public_id);

CREATE UNIQUE INDEX iam_groups_platform_active_name_key
    ON iam_groups(lower(name))
    WHERE scope_type = 'platform' AND status = 'active' AND deleted_at IS NULL;

CREATE UNIQUE INDEX iam_groups_tenant_active_name_key
    ON iam_groups(tenant_id, lower(name))
    WHERE scope_type = 'tenant' AND status = 'active' AND deleted_at IS NULL;

CREATE INDEX iam_groups_platform_list_idx
    ON iam_groups(name, id)
    WHERE scope_type = 'platform' AND status = 'active' AND deleted_at IS NULL;

CREATE INDEX iam_groups_tenant_list_idx
    ON iam_groups(tenant_id, name, id)
    WHERE scope_type = 'tenant' AND status = 'active' AND deleted_at IS NULL;

CREATE TABLE iam_group_members (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    group_id BIGINT NOT NULL REFERENCES iam_groups(id) ON DELETE CASCADE,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    added_by_user_id BIGINT REFERENCES users(id) ON DELETE SET NULL,
    deleted_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX iam_group_members_active_key
    ON iam_group_members(group_id, user_id)
    WHERE deleted_at IS NULL;

CREATE INDEX iam_group_members_user_idx
    ON iam_group_members(user_id)
    WHERE deleted_at IS NULL;

CREATE TABLE iam_group_owners (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    group_id BIGINT NOT NULL REFERENCES iam_groups(id) ON DELETE CASCADE,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    added_by_user_id BIGINT REFERENCES users(id) ON DELETE SET NULL,
    deleted_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX iam_group_owners_active_key
    ON iam_group_owners(group_id, user_id)
    WHERE deleted_at IS NULL;

CREATE INDEX iam_group_owners_user_idx
    ON iam_group_owners(user_id)
    WHERE deleted_at IS NULL;
