DROP INDEX IF EXISTS iam_group_bindings_drive_resource_idx;
DROP INDEX IF EXISTS iam_group_bindings_active_drive_resource_role_key;

DELETE FROM iam_group_bindings
WHERE scope_type IN ('drive_workspace', 'drive_folder', 'drive_file');

ALTER TABLE iam_group_bindings
    DROP CONSTRAINT iam_group_bindings_scope_shape_check,
    DROP CONSTRAINT iam_group_bindings_scope_type_check,
    DROP CONSTRAINT iam_group_bindings_status_check,
    DROP CONSTRAINT iam_group_bindings_revoked_shape_check;

ALTER TABLE iam_group_bindings
    DROP COLUMN sync_error,
    DROP COLUMN synced_at,
    DROP COLUMN scope_resource_id,
    ADD CONSTRAINT iam_group_bindings_scope_type_check CHECK (scope_type = 'tenant'),
    ADD CONSTRAINT iam_group_bindings_status_check CHECK (status IN ('active', 'revoked')),
    ADD CHECK (
        (status = 'active' AND revoked_at IS NULL)
        OR (status = 'revoked' AND revoked_at IS NOT NULL)
    );
