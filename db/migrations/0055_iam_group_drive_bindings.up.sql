ALTER TABLE iam_group_bindings
    DROP CONSTRAINT IF EXISTS iam_group_bindings_scope_type_check,
    DROP CONSTRAINT IF EXISTS iam_group_bindings_status_check,
    DROP CONSTRAINT IF EXISTS iam_group_bindings_check,
    DROP CONSTRAINT IF EXISTS iam_group_bindings_revoked_shape_check;

ALTER TABLE iam_group_bindings
    ADD COLUMN scope_resource_id BIGINT,
    ADD COLUMN sync_error TEXT NOT NULL DEFAULT '',
    ADD COLUMN synced_at TIMESTAMPTZ,
    ADD CONSTRAINT iam_group_bindings_scope_type_check CHECK (
        scope_type IN ('tenant', 'drive_workspace', 'drive_folder', 'drive_file')
    ),
    ADD CONSTRAINT iam_group_bindings_status_check CHECK (
        status IN ('pending_sync', 'active', 'revoked')
    ),
    ADD CONSTRAINT iam_group_bindings_revoked_shape_check CHECK (
        (status IN ('pending_sync', 'active') AND revoked_at IS NULL)
        OR (status = 'revoked' AND revoked_at IS NOT NULL)
    ),
    ADD CONSTRAINT iam_group_bindings_scope_shape_check CHECK (
        (scope_type = 'tenant' AND scope_resource_id IS NULL)
        OR (scope_type <> 'tenant' AND scope_resource_id IS NOT NULL)
    );

CREATE UNIQUE INDEX iam_group_bindings_active_drive_resource_role_key
    ON iam_group_bindings(group_id, scope_type, scope_tenant_id, scope_resource_id, role_code)
    WHERE status IN ('pending_sync', 'active') AND scope_type IN ('drive_workspace', 'drive_folder', 'drive_file');

CREATE INDEX iam_group_bindings_drive_resource_idx
    ON iam_group_bindings(scope_type, scope_tenant_id, scope_resource_id, status)
    WHERE scope_type IN ('drive_workspace', 'drive_folder', 'drive_file');
