DROP INDEX IF EXISTS iam_group_members_expiry_idx;

ALTER TABLE iam_group_members
    DROP COLUMN IF EXISTS expires_at;
