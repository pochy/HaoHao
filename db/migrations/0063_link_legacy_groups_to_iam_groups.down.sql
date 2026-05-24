DROP INDEX IF EXISTS dataset_permission_groups_iam_group_id_idx;
DROP INDEX IF EXISTS drive_groups_iam_group_id_idx;
DROP INDEX IF EXISTS iam_groups_legacy_external_id_key;

ALTER TABLE dataset_permission_groups
    DROP COLUMN IF EXISTS iam_group_id;

ALTER TABLE drive_groups
    DROP COLUMN IF EXISTS iam_group_id;

DELETE FROM iam_groups
WHERE source IN ('drive_group', 'dataset_permission_group');

ALTER TABLE iam_groups
    DROP CONSTRAINT iam_groups_source_check,
    ADD CONSTRAINT iam_groups_source_check CHECK (source IN ('local', 'scim', 'provider_claim', 'system'));
