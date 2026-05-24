DROP INDEX IF EXISTS iam_group_bindings_tenant_role_idx;
DROP INDEX IF EXISTS iam_group_bindings_active_tenant_role_key;

CREATE UNIQUE INDEX iam_group_bindings_active_tenant_role_key
    ON iam_group_bindings(group_id, scope_tenant_id, role_code)
    WHERE status = 'active' AND scope_type = 'tenant';

CREATE INDEX iam_group_bindings_tenant_role_idx
    ON iam_group_bindings(scope_tenant_id, role_code, status)
    WHERE status = 'active' AND scope_type = 'tenant';
