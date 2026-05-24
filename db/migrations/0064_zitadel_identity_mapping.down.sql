DROP INDEX IF EXISTS iam_groups_zitadel_external_id_key;

DELETE FROM iam_groups
WHERE source = 'zitadel';

ALTER TABLE iam_groups
    DROP CONSTRAINT IF EXISTS iam_groups_zitadel_external_id_check,
    DROP CONSTRAINT iam_groups_source_check,
    ADD CONSTRAINT iam_groups_source_check CHECK (source IN ('local', 'scim', 'provider_claim', 'system', 'drive_group', 'dataset_permission_group'));

DROP INDEX IF EXISTS tenant_identity_mappings_tenant_idx;
DROP INDEX IF EXISTS tenant_identity_mappings_active_provider_tenant_key;
DROP INDEX IF EXISTS tenant_identity_mappings_active_provider_org_key;
DROP INDEX IF EXISTS tenant_identity_mappings_public_id_key;
DROP TABLE IF EXISTS tenant_identity_mappings;
