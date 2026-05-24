DROP INDEX IF EXISTS external_identity_sync_runs_provider_started_idx;
DROP INDEX IF EXISTS external_identity_sync_runs_public_id_key;
DROP TABLE IF EXISTS external_identity_sync_runs;

DROP INDEX IF EXISTS external_role_assignments_provider_status_idx;
DROP INDEX IF EXISTS external_role_assignments_active_key;
DROP INDEX IF EXISTS external_role_assignments_public_id_key;
DROP TABLE IF EXISTS external_role_assignments;

DROP INDEX IF EXISTS external_role_mappings_provider_status_idx;
DROP INDEX IF EXISTS external_role_mappings_active_key;
DROP INDEX IF EXISTS external_role_mappings_public_id_key;
DROP TABLE IF EXISTS external_role_mappings;

ALTER TABLE tenant_memberships
    DROP CONSTRAINT tenant_memberships_source_check,
    ADD CONSTRAINT tenant_memberships_source_check CHECK (source IN ('provider_claim', 'scim', 'local_override'));
