ALTER TABLE iam_role_policy_items
    DROP CONSTRAINT IF EXISTS iam_role_policy_items_conditions_object_check,
    DROP COLUMN IF EXISTS conditions_json;

ALTER TABLE iam_group_bindings
    DROP CONSTRAINT IF EXISTS iam_group_bindings_conditions_object_check,
    DROP COLUMN IF EXISTS conditions_json;
