ALTER TABLE iam_group_members
    ADD COLUMN expires_at TIMESTAMPTZ;

CREATE INDEX iam_group_members_expiry_idx
    ON iam_group_members(expires_at)
    WHERE deleted_at IS NULL AND expires_at IS NOT NULL;

ALTER TABLE dataset_permission_group_members
    ADD COLUMN expires_at TIMESTAMPTZ;

CREATE INDEX dataset_permission_group_members_expiry_idx
    ON dataset_permission_group_members(expires_at)
    WHERE deleted_at IS NULL AND expires_at IS NOT NULL;
