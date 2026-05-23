DROP INDEX IF EXISTS dataset_permission_group_members_expiry_idx;
DROP INDEX IF EXISTS iam_group_members_expiry_idx;

ALTER TABLE dataset_permission_group_members
    DROP COLUMN IF EXISTS expires_at;

ALTER TABLE iam_group_members
    DROP COLUMN IF EXISTS expires_at;
