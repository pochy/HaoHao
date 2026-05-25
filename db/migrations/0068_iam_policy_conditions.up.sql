ALTER TABLE iam_group_bindings
    ADD COLUMN conditions_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    ADD CONSTRAINT iam_group_bindings_conditions_object_check CHECK (jsonb_typeof(conditions_json) = 'object');

ALTER TABLE iam_role_policy_items
    ADD COLUMN conditions_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    ADD CONSTRAINT iam_role_policy_items_conditions_object_check CHECK (jsonb_typeof(conditions_json) = 'object');
