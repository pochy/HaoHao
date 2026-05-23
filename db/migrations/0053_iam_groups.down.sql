DROP INDEX IF EXISTS iam_group_owners_user_idx;
DROP INDEX IF EXISTS iam_group_owners_active_key;
DROP TABLE IF EXISTS iam_group_owners;

DROP INDEX IF EXISTS iam_group_members_user_idx;
DROP INDEX IF EXISTS iam_group_members_active_key;
DROP TABLE IF EXISTS iam_group_members;

DROP INDEX IF EXISTS iam_groups_tenant_list_idx;
DROP INDEX IF EXISTS iam_groups_platform_list_idx;
DROP INDEX IF EXISTS iam_groups_tenant_active_name_key;
DROP INDEX IF EXISTS iam_groups_platform_active_name_key;
DROP INDEX IF EXISTS iam_groups_public_id_key;
DROP TABLE IF EXISTS iam_groups;
