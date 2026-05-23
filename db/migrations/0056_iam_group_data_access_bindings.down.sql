DROP INDEX IF EXISTS iam_group_bindings_data_access_resource_idx;
DROP INDEX IF EXISTS iam_group_bindings_active_data_resource_role_key;
DROP INDEX IF EXISTS iam_group_bindings_active_data_scope_role_key;

DELETE FROM iam_group_bindings
WHERE scope_type IN ('data_scope', 'dataset', 'work_table', 'data_pipeline');

ALTER TABLE iam_group_bindings
    DROP CONSTRAINT IF EXISTS iam_group_bindings_scope_type_check,
    DROP CONSTRAINT IF EXISTS iam_group_bindings_scope_shape_check;

ALTER TABLE iam_group_bindings
    DROP COLUMN dataset_permission_group_id,
    ADD CONSTRAINT iam_group_bindings_scope_type_check CHECK (
        scope_type IN ('tenant', 'drive_workspace', 'drive_folder', 'drive_file')
    ),
    ADD CONSTRAINT iam_group_bindings_scope_shape_check CHECK (
        (scope_type = 'tenant' AND scope_resource_id IS NULL)
        OR (scope_type <> 'tenant' AND scope_resource_id IS NOT NULL)
    );
