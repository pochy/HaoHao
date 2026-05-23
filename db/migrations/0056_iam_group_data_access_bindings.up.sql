ALTER TABLE iam_group_bindings
    DROP CONSTRAINT IF EXISTS iam_group_bindings_scope_type_check,
    DROP CONSTRAINT IF EXISTS iam_group_bindings_scope_shape_check;

ALTER TABLE iam_group_bindings
    ADD COLUMN dataset_permission_group_id BIGINT REFERENCES dataset_permission_groups(id) ON DELETE SET NULL,
    ADD CONSTRAINT iam_group_bindings_scope_type_check CHECK (
        scope_type IN (
            'tenant',
            'drive_workspace',
            'drive_folder',
            'drive_file',
            'data_scope',
            'dataset',
            'work_table',
            'data_pipeline'
        )
    ),
    ADD CONSTRAINT iam_group_bindings_scope_shape_check CHECK (
        (scope_type IN ('tenant', 'data_scope') AND scope_resource_id IS NULL)
        OR (scope_type NOT IN ('tenant', 'data_scope') AND scope_resource_id IS NOT NULL)
    );

CREATE UNIQUE INDEX iam_group_bindings_active_data_scope_role_key
    ON iam_group_bindings(group_id, scope_type, scope_tenant_id, role_code)
    WHERE status IN ('pending_sync', 'active') AND scope_type = 'data_scope';

CREATE UNIQUE INDEX iam_group_bindings_active_data_resource_role_key
    ON iam_group_bindings(group_id, scope_type, scope_tenant_id, scope_resource_id, role_code)
    WHERE status IN ('pending_sync', 'active') AND scope_type IN ('dataset', 'work_table', 'data_pipeline');

CREATE INDEX iam_group_bindings_data_access_resource_idx
    ON iam_group_bindings(scope_type, scope_tenant_id, scope_resource_id, status)
    WHERE scope_type IN ('data_scope', 'dataset', 'work_table', 'data_pipeline');
