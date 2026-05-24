ALTER TABLE iam_groups
    DROP CONSTRAINT iam_groups_source_check,
    ADD CONSTRAINT iam_groups_source_check CHECK (source IN ('local', 'scim', 'provider_claim', 'system', 'drive_group', 'dataset_permission_group'));

ALTER TABLE drive_groups
    ADD COLUMN iam_group_id BIGINT REFERENCES iam_groups(id) ON DELETE SET NULL;

ALTER TABLE dataset_permission_groups
    ADD COLUMN iam_group_id BIGINT REFERENCES iam_groups(id) ON DELETE SET NULL;

CREATE UNIQUE INDEX iam_groups_legacy_external_id_key
    ON iam_groups(source, external_id)
    WHERE source IN ('drive_group', 'dataset_permission_group')
      AND external_id IS NOT NULL
      AND deleted_at IS NULL;

CREATE INDEX drive_groups_iam_group_id_idx
    ON drive_groups(iam_group_id)
    WHERE iam_group_id IS NOT NULL;

CREATE INDEX dataset_permission_groups_iam_group_id_idx
    ON dataset_permission_groups(iam_group_id)
    WHERE iam_group_id IS NOT NULL;

WITH inserted AS (
    INSERT INTO iam_groups (
        tenant_id,
        scope_type,
        group_type,
        name,
        display_name,
        description,
        source,
        external_id,
        status,
        created_by_user_id,
        deleted_at,
        created_at,
        updated_at
    )
    SELECT
        g.tenant_id,
        'tenant',
        'collaboration',
        'drive_group_' || g.public_id::text,
        g.name,
        g.description,
        'drive_group',
        'drive_group:' || g.public_id::text,
        CASE WHEN g.deleted_at IS NULL THEN 'active' ELSE 'archived' END,
        g.created_by_user_id,
        g.deleted_at,
        g.created_at,
        g.updated_at
    FROM drive_groups g
    WHERE g.iam_group_id IS NULL
    ON CONFLICT (source, external_id) WHERE source IN ('drive_group', 'dataset_permission_group') AND external_id IS NOT NULL AND deleted_at IS NULL DO UPDATE
    SET display_name = EXCLUDED.display_name,
        description = EXCLUDED.description,
        updated_at = now()
    RETURNING id, external_id
)
UPDATE drive_groups g
SET iam_group_id = inserted.id
FROM inserted
WHERE inserted.external_id = 'drive_group:' || g.public_id::text
  AND g.iam_group_id IS NULL;

WITH inserted AS (
    INSERT INTO iam_groups (
        tenant_id,
        scope_type,
        group_type,
        name,
        display_name,
        description,
        source,
        external_id,
        status,
        created_by_user_id,
        deleted_at,
        created_at,
        updated_at
    )
    SELECT
        g.tenant_id,
        'tenant',
        CASE WHEN g.system_key IS NULL THEN 'access' ELSE 'system' END,
        'dataset_permission_group_' || g.public_id::text,
        g.name,
        g.description,
        'dataset_permission_group',
        'dataset_permission_group:' || g.public_id::text,
        CASE WHEN g.deleted_at IS NULL THEN 'active' ELSE 'archived' END,
        g.created_by_user_id,
        g.deleted_at,
        g.created_at,
        g.updated_at
    FROM dataset_permission_groups g
    WHERE g.iam_group_id IS NULL
    ON CONFLICT (source, external_id) WHERE source IN ('drive_group', 'dataset_permission_group') AND external_id IS NOT NULL AND deleted_at IS NULL DO UPDATE
    SET display_name = EXCLUDED.display_name,
        description = EXCLUDED.description,
        updated_at = now()
    RETURNING id, external_id
)
UPDATE dataset_permission_groups g
SET iam_group_id = inserted.id
FROM inserted
WHERE inserted.external_id = 'dataset_permission_group:' || g.public_id::text
  AND g.iam_group_id IS NULL;

INSERT INTO iam_group_members (group_id, user_id, added_by_user_id, created_at, updated_at)
SELECT g.iam_group_id, m.user_id, m.added_by_user_id, m.created_at, m.updated_at
FROM drive_group_members m
JOIN drive_groups g ON g.id = m.group_id
WHERE g.iam_group_id IS NOT NULL
  AND m.deleted_at IS NULL
ON CONFLICT (group_id, user_id) WHERE deleted_at IS NULL DO NOTHING;

INSERT INTO iam_group_members (group_id, user_id, added_by_user_id, expires_at, created_at, updated_at)
SELECT g.iam_group_id, m.user_id, m.added_by_user_id, m.expires_at, m.created_at, COALESCE(m.created_at, now())
FROM dataset_permission_group_members m
JOIN dataset_permission_groups g ON g.id = m.group_id
WHERE g.iam_group_id IS NOT NULL
  AND m.deleted_at IS NULL
ON CONFLICT (group_id, user_id) WHERE deleted_at IS NULL DO UPDATE
SET expires_at = EXCLUDED.expires_at,
    updated_at = now();

INSERT INTO iam_group_owners (group_id, user_id, added_by_user_id, created_at, updated_at)
SELECT iam_group_id, created_by_user_id, created_by_user_id, created_at, updated_at
FROM drive_groups
WHERE iam_group_id IS NOT NULL
  AND created_by_user_id IS NOT NULL
ON CONFLICT (group_id, user_id) WHERE deleted_at IS NULL DO NOTHING;

INSERT INTO iam_group_owners (group_id, user_id, added_by_user_id, created_at, updated_at)
SELECT iam_group_id, created_by_user_id, created_by_user_id, created_at, updated_at
FROM dataset_permission_groups
WHERE iam_group_id IS NOT NULL
  AND created_by_user_id IS NOT NULL
ON CONFLICT (group_id, user_id) WHERE deleted_at IS NULL DO NOTHING;
