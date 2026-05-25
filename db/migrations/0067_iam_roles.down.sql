DROP INDEX IF EXISTS iam_role_materialized_bindings_binding_idx;
DROP INDEX IF EXISTS iam_role_materialized_bindings_active_key;
DROP TABLE IF EXISTS iam_role_materialized_bindings;

DROP INDEX IF EXISTS iam_role_group_assignments_group_idx;
DROP INDEX IF EXISTS iam_role_group_assignments_active_key;
DROP TABLE IF EXISTS iam_role_group_assignments;

DROP INDEX IF EXISTS iam_role_policy_items_role_idx;
DROP TABLE IF EXISTS iam_role_policy_items;

DROP INDEX IF EXISTS iam_roles_tenant_status_idx;
DROP INDEX IF EXISTS iam_roles_active_name_key;
DROP TABLE IF EXISTS iam_roles;
