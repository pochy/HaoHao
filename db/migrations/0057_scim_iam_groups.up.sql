CREATE UNIQUE INDEX IF NOT EXISTS iam_groups_scim_external_id_key
ON iam_groups (external_id)
WHERE source = 'scim'
  AND external_id IS NOT NULL
  AND deleted_at IS NULL;
