#!/usr/bin/env bash
set -euo pipefail

if [[ -f .env ]]; then
  set -a
  # shellcheck disable=SC1091
  source .env
  set +a
fi

BASE_URL="${BASE_URL:-http://127.0.0.1:8080}"
DATABASE_URL="${DATABASE_URL:?DATABASE_URL is required for smoke-iam-governance setup}"
PASSWORD="${IAM_GOVERNANCE_SMOKE_PASSWORD:-changeme123}"
RUN_ID="iam-governance-smoke-$(date +%s)-$$"
TENANT_SLUG="$RUN_ID"
ADMIN_EMAIL="$RUN_ID-admin@example.com"
TARGET_EMAIL="$RUN_ID-target@example.com"
GROUP_NAME="$RUN_ID-admins"
UNUSED_GROUP_NAME="$RUN_ID-unused-empty"
HEALTHY_GROUP_NAME="$RUN_ID-healthy"
SYNC_ERROR_GROUP_NAME="$RUN_ID-sync-error"
EXPIRED_GROUP_NAME="$RUN_ID-expired-binding"
DRIVE_GROUP_NAME="$RUN_ID-drive-editors"
DATA_GROUP_NAME="$RUN_ID-data-exporters"

ADMIN_COOKIE="$(mktemp)"
REPORT_FILE="$(mktemp)"
trap 'cleanup; rm -f "$ADMIN_COOKIE" "$REPORT_FILE"' EXIT

command -v psql >/dev/null
command -v curl >/dev/null
command -v rg >/dev/null

cleanup() {
  psql "$DATABASE_URL" -v ON_ERROR_STOP=1 >/dev/null <<SQL
WITH target_tenant AS (
  SELECT id FROM tenants WHERE slug = '$TENANT_SLUG'
),
target_users AS (
  SELECT id FROM users WHERE email IN ('$ADMIN_EMAIL', '$TARGET_EMAIL')
)
DELETE FROM dataset_permission_grants WHERE tenant_id IN (SELECT id FROM target_tenant);

WITH target_tenant AS (
  SELECT id FROM tenants WHERE slug = '$TENANT_SLUG'
)
DELETE FROM dataset_permission_groups WHERE tenant_id IN (SELECT id FROM target_tenant);

WITH target_tenant AS (
  SELECT id FROM tenants WHERE slug = '$TENANT_SLUG'
)
DELETE FROM drive_resource_shares WHERE tenant_id IN (SELECT id FROM target_tenant);

WITH target_tenant AS (
  SELECT id FROM tenants WHERE slug = '$TENANT_SLUG'
)
DELETE FROM drive_groups WHERE tenant_id IN (SELECT id FROM target_tenant);

WITH target_tenant AS (
  SELECT id FROM tenants WHERE slug = '$TENANT_SLUG'
)
DELETE FROM iam_groups WHERE tenant_id IN (SELECT id FROM target_tenant);

WITH target_tenant AS (
  SELECT id FROM tenants WHERE slug = '$TENANT_SLUG'
)
DELETE FROM datasets WHERE tenant_id IN (SELECT id FROM target_tenant);

WITH target_tenant AS (
  SELECT id FROM tenants WHERE slug = '$TENANT_SLUG'
)
DELETE FROM file_objects WHERE tenant_id IN (SELECT id FROM target_tenant);

WITH target_tenant AS (
  SELECT id FROM tenants WHERE slug = '$TENANT_SLUG'
)
DELETE FROM drive_workspaces WHERE tenant_id IN (SELECT id FROM target_tenant);

UPDATE users
SET default_tenant_id = NULL
WHERE email IN ('$ADMIN_EMAIL', '$TARGET_EMAIL');

WITH target_users AS (
  SELECT id FROM users WHERE email IN ('$ADMIN_EMAIL', '$TARGET_EMAIL')
)
DELETE FROM user_roles WHERE user_id IN (SELECT id FROM target_users);

WITH target_users AS (
  SELECT id FROM users WHERE email IN ('$ADMIN_EMAIL', '$TARGET_EMAIL')
)
DELETE FROM users WHERE id IN (SELECT id FROM target_users);

DELETE FROM tenants WHERE slug = '$TENANT_SLUG';
SQL
}

psql "$DATABASE_URL" -v ON_ERROR_STOP=1 >/dev/null <<SQL
INSERT INTO roles (code)
VALUES ('platform_system_admin'), ('tenant_admin'), ('tenant_user')
ON CONFLICT (code) DO NOTHING;

INSERT INTO tenants (slug, display_name)
VALUES ('$TENANT_SLUG', 'IAM Governance Smoke');

INSERT INTO users (email, display_name, password_hash)
VALUES
  ('$ADMIN_EMAIL', 'IAM Governance Smoke Admin', crypt('$PASSWORD', gen_salt('bf'))),
  ('$TARGET_EMAIL', 'IAM Governance Smoke Target', crypt('$PASSWORD', gen_salt('bf')));

UPDATE users
SET default_tenant_id = (SELECT id FROM tenants WHERE slug = '$TENANT_SLUG')
WHERE email IN ('$ADMIN_EMAIL', '$TARGET_EMAIL');

INSERT INTO user_roles (user_id, role_id)
SELECT u.id, r.id
FROM users u
JOIN roles r ON r.code = 'platform_system_admin'
WHERE u.email = '$ADMIN_EMAIL';

INSERT INTO tenant_memberships (user_id, tenant_id, role_id, source, active)
SELECT u.id, t.id, r.id, 'local_override', true
FROM users u
JOIN tenants t ON t.slug = '$TENANT_SLUG'
JOIN roles r ON r.code = 'tenant_admin'
WHERE u.email = '$ADMIN_EMAIL';

INSERT INTO tenant_memberships (user_id, tenant_id, role_id, source, active)
SELECT u.id, t.id, r.id, 'local_override', true
FROM users u
JOIN tenants t ON t.slug = '$TENANT_SLUG'
JOIN roles r ON r.code = 'tenant_admin'
WHERE u.email = '$TARGET_EMAIL';

INSERT INTO drive_workspaces (tenant_id, name, created_by_user_id)
SELECT t.id, '$RUN_ID Workspace', admin.id
FROM tenants t
JOIN users admin ON admin.email = '$ADMIN_EMAIL'
WHERE t.slug = '$TENANT_SLUG';

WITH drive_file AS (
  INSERT INTO file_objects (
      tenant_id,
      uploaded_by_user_id,
      purpose,
      workspace_id,
      original_filename,
      content_type,
      byte_size,
      sha256_hex,
      storage_driver,
      storage_key,
      status
  )
  SELECT
      t.id,
      admin.id,
      'drive',
      w.id,
      '$RUN_ID.txt',
      'text/plain',
      1,
      repeat('1', 64),
      'smoke',
      '$RUN_ID/drive.txt',
      'active'
  FROM tenants t
  JOIN users admin ON admin.email = '$ADMIN_EMAIL'
  JOIN drive_workspaces w ON w.tenant_id = t.id
  WHERE t.slug = '$TENANT_SLUG'
  RETURNING id, tenant_id
)
INSERT INTO drive_resource_shares (
    tenant_id,
    resource_type,
    resource_id,
    subject_type,
    subject_id,
    role,
    status,
    created_by_user_id
)
SELECT f.tenant_id, 'file', f.id, 'user', target.id, 'editor', 'active', admin.id
FROM drive_file f
JOIN users target ON target.email = '$TARGET_EMAIL'
JOIN users admin ON admin.email = '$ADMIN_EMAIL';

WITH source_file AS (
  INSERT INTO file_objects (
      tenant_id,
      uploaded_by_user_id,
      purpose,
      original_filename,
      content_type,
      byte_size,
      sha256_hex,
      storage_driver,
      storage_key,
      status
  )
  SELECT
      t.id,
      admin.id,
      'dataset_source',
      '$RUN_ID.csv',
      'text/csv',
      1,
      repeat('2', 64),
      'smoke',
      '$RUN_ID/dataset.csv',
      'active'
  FROM tenants t
  JOIN users admin ON admin.email = '$ADMIN_EMAIL'
  WHERE t.slug = '$TENANT_SLUG'
  RETURNING id
),
dataset AS (
  INSERT INTO datasets (
      tenant_id,
      created_by_user_id,
      source_file_object_id,
      name,
      original_filename,
      content_type,
      byte_size,
      raw_database,
      raw_table,
      work_database,
      status,
      row_count,
      source_kind
  )
  SELECT
      t.id,
      admin.id,
      source_file.id,
      '$RUN_ID',
      '$RUN_ID.csv',
      'text/csv',
      1,
      'raw_${RUN_ID//-/_}',
      'raw_table_${RUN_ID//-/_}',
      'work_${RUN_ID//-/_}',
      'ready',
      0,
      'file'
  FROM tenants t
  JOIN users admin ON admin.email = '$ADMIN_EMAIL'
  JOIN source_file ON true
  WHERE t.slug = '$TENANT_SLUG'
  RETURNING tenant_id, public_id
)
INSERT INTO dataset_permission_grants (
    tenant_id,
    resource_type,
    resource_public_id,
    subject_type,
    subject_user_id,
    action,
    created_by_user_id
)
SELECT d.tenant_id, 'dataset', d.public_id, 'user', target.id, 'can_export', admin.id
FROM dataset d
JOIN users target ON target.email = '$TARGET_EMAIL'
JOIN users admin ON admin.email = '$ADMIN_EMAIL';

WITH tenant_row AS (
  SELECT id FROM tenants WHERE slug = '$TENANT_SLUG'
),
admin_user AS (
  SELECT id FROM users WHERE email = '$ADMIN_EMAIL'
),
iam_group AS (
  INSERT INTO iam_groups (tenant_id, scope_type, group_type, name, display_name, created_by_user_id)
  SELECT tenant_row.id, 'tenant', 'access', '$GROUP_NAME', 'IAM Governance Smoke Admins', admin_user.id
  FROM tenant_row, admin_user
  RETURNING id
)
INSERT INTO iam_group_bindings (group_id, scope_type, scope_tenant_id, role_code, status, created_by_user_id)
SELECT iam_group.id, 'tenant', tenant_row.id, 'tenant_admin', 'active', admin_user.id
FROM iam_group, tenant_row, admin_user;

WITH tenant_row AS (
  SELECT id FROM tenants WHERE slug = '$TENANT_SLUG'
),
admin_user AS (
  SELECT id FROM users WHERE email = '$ADMIN_EMAIL'
),
drive_group AS (
  INSERT INTO drive_groups (tenant_id, name, description, created_by_user_id)
  SELECT tenant_row.id, '$DRIVE_GROUP_NAME', 'IAM governance smoke drive group', admin_user.id
  FROM tenant_row, admin_user
  RETURNING id, tenant_id
),
drive_file AS (
  SELECT id, tenant_id FROM file_objects WHERE tenant_id = (SELECT id FROM tenant_row) AND purpose = 'drive' LIMIT 1
)
INSERT INTO drive_resource_shares (
    tenant_id,
    resource_type,
    resource_id,
    subject_type,
    subject_id,
    role,
    status,
    created_by_user_id
)
SELECT drive_file.tenant_id, 'file', drive_file.id, 'group', drive_group.id, 'owner', 'active', admin_user.id
FROM drive_file, drive_group, admin_user;

WITH tenant_row AS (
  SELECT id FROM tenants WHERE slug = '$TENANT_SLUG'
),
admin_user AS (
  SELECT id FROM users WHERE email = '$ADMIN_EMAIL'
),
data_group AS (
  INSERT INTO dataset_permission_groups (tenant_id, name, description, created_by_user_id)
  SELECT tenant_row.id, '$DATA_GROUP_NAME', 'IAM governance smoke data group', admin_user.id
  FROM tenant_row, admin_user
  RETURNING id, tenant_id
),
dataset AS (
  SELECT public_id, tenant_id FROM datasets WHERE tenant_id = (SELECT id FROM tenant_row) AND name = '$RUN_ID' LIMIT 1
)
INSERT INTO dataset_permission_grants (
    tenant_id,
    resource_type,
    resource_public_id,
    subject_type,
    subject_group_id,
    action,
    created_by_user_id
)
SELECT dataset.tenant_id, 'dataset', dataset.public_id, 'group', data_group.id, 'can_export', admin_user.id
FROM dataset, data_group, admin_user;

WITH tenant_row AS (
  SELECT id FROM tenants WHERE slug = '$TENANT_SLUG'
),
admin_user AS (
  SELECT id FROM users WHERE email = '$ADMIN_EMAIL'
),
target_user AS (
  SELECT id FROM users WHERE email = '$TARGET_EMAIL'
),
unused_group AS (
  INSERT INTO iam_groups (tenant_id, scope_type, group_type, name, display_name, created_by_user_id, created_at, updated_at)
  SELECT tenant_row.id, 'tenant', 'access', '$UNUSED_GROUP_NAME', 'IAM Governance Smoke Empty', admin_user.id, now() - interval '120 days', now() - interval '120 days'
  FROM tenant_row, admin_user
  RETURNING id
),
healthy_group AS (
  INSERT INTO iam_groups (tenant_id, scope_type, group_type, name, display_name, created_by_user_id)
  SELECT tenant_row.id, 'tenant', 'access', '$HEALTHY_GROUP_NAME', 'IAM Governance Smoke Healthy', admin_user.id
  FROM tenant_row, admin_user
  RETURNING id
),
sync_group AS (
  INSERT INTO iam_groups (tenant_id, scope_type, group_type, name, display_name, source, created_by_user_id)
  SELECT tenant_row.id, 'tenant', 'access', '$SYNC_ERROR_GROUP_NAME', 'IAM Governance Smoke Sync Error', 'scim', admin_user.id
  FROM tenant_row, admin_user
  RETURNING id
),
expired_group AS (
  INSERT INTO iam_groups (tenant_id, scope_type, group_type, name, display_name, created_by_user_id)
  SELECT tenant_row.id, 'tenant', 'access', '$EXPIRED_GROUP_NAME', 'IAM Governance Smoke Expired Binding', admin_user.id
  FROM tenant_row, admin_user
  RETURNING id
),
healthy_member AS (
  INSERT INTO iam_group_members (group_id, user_id, added_by_user_id)
  SELECT healthy_group.id, target_user.id, admin_user.id
  FROM healthy_group, target_user, admin_user
),
healthy_owner AS (
  INSERT INTO iam_group_owners (group_id, user_id, added_by_user_id)
  SELECT healthy_group.id, admin_user.id, admin_user.id
  FROM healthy_group, admin_user
),
healthy_binding AS (
  INSERT INTO iam_group_bindings (group_id, scope_type, scope_tenant_id, role_code, status, created_by_user_id)
  SELECT healthy_group.id, 'tenant', tenant_row.id, 'tenant_user', 'active', admin_user.id
  FROM healthy_group, tenant_row, admin_user
),
sync_binding AS (
  INSERT INTO iam_group_bindings (group_id, scope_type, scope_tenant_id, role_code, status, sync_error, created_by_user_id)
  SELECT sync_group.id, 'tenant', tenant_row.id, 'tenant_user', 'pending_sync', 'smoke sync error', admin_user.id
  FROM sync_group, tenant_row, admin_user
)
INSERT INTO iam_group_bindings (group_id, scope_type, scope_tenant_id, role_code, status, expires_at, created_by_user_id)
SELECT expired_group.id, 'tenant', tenant_row.id, 'tenant_user', 'active', now() - interval '1 day', admin_user.id
FROM expired_group, tenant_row, admin_user;
SQL

login() {
  curl -fsS -c "$ADMIN_COOKIE" -b "$ADMIN_COOKIE" \
    -H 'Content-Type: application/json' \
    -d "{\"email\":\"$ADMIN_EMAIL\",\"password\":\"$PASSWORD\"}" \
    "$BASE_URL/api/v1/login" >/dev/null
  curl -fsS -c "$ADMIN_COOKIE" -b "$ADMIN_COOKIE" "$BASE_URL/api/v1/csrf" >/dev/null
  local csrf
  csrf="$(awk '$6 == "XSRF-TOKEN" { print $7 }' "$ADMIN_COOKIE" | tail -n 1)"
  if [[ -z "$csrf" ]]; then
    echo "missing csrf token" >&2
    exit 1
  fi
  curl -fsS -c "$ADMIN_COOKIE" -b "$ADMIN_COOKIE" \
    -H 'Content-Type: application/json' \
    -H "X-CSRF-Token: $csrf" \
    -d "{\"tenantSlug\":\"$TENANT_SLUG\"}" \
    "$BASE_URL/api/v1/session/tenant" >/dev/null
}

login

curl -fsS -c "$ADMIN_COOKIE" -b "$ADMIN_COOKIE" \
  "$BASE_URL/api/v1/admin/tenants/$TENANT_SLUG/iam/governance/sensitive-permissions?includeInactive=false&limit=1000" >"$REPORT_FILE"
rg '"permissionKind":"tenant_role"' "$REPORT_FILE" >/dev/null
rg '"principalType":"user"' "$REPORT_FILE" >/dev/null
rg '"principalType":"group"' "$REPORT_FILE" >/dev/null
rg '"roleCode":"tenant_admin"' "$REPORT_FILE" >/dev/null
rg '"permissionKind":"drive_permission"' "$REPORT_FILE" >/dev/null
rg '"roleCode":"editor"' "$REPORT_FILE" >/dev/null
rg '"roleCode":"owner"' "$REPORT_FILE" >/dev/null
rg '"permissionKind":"data_access_permission"' "$REPORT_FILE" >/dev/null
rg '"action":"can_export"' "$REPORT_FILE" >/dev/null
rg '"source":"iam_group"' "$REPORT_FILE" >/dev/null
rg '"source":"drive_group"' "$REPORT_FILE" >/dev/null
rg '"source":"data_access_group"' "$REPORT_FILE" >/dev/null

curl -fsS -c "$ADMIN_COOKIE" -b "$ADMIN_COOKIE" \
  "$BASE_URL/api/v1/admin/tenants/$TENANT_SLUG/iam/governance/sensitive-permissions?kind=drive_permission&principalType=user&includeInactive=false&limit=1000" >"$REPORT_FILE"
rg '"permissionKind":"drive_permission"' "$REPORT_FILE" >/dev/null
rg '"principalType":"user"' "$REPORT_FILE" >/dev/null
if rg '"principalType":"group"' "$REPORT_FILE" >/dev/null; then
  echo "principalType=user filter returned a group item: $(cat "$REPORT_FILE")" >&2
  exit 1
fi

curl -fsS -c "$ADMIN_COOKIE" -b "$ADMIN_COOKIE" \
  "$BASE_URL/api/v1/admin/tenants/$TENANT_SLUG/iam/governance/unused-groups?staleDays=90&limit=1000" >"$REPORT_FILE"
rg "\"name\":\"$UNUSED_GROUP_NAME\"" "$REPORT_FILE" >/dev/null
rg "\"name\":\"$SYNC_ERROR_GROUP_NAME\"" "$REPORT_FILE" >/dev/null
rg "\"name\":\"$EXPIRED_GROUP_NAME\"" "$REPORT_FILE" >/dev/null
rg '"no_active_members"' "$REPORT_FILE" >/dev/null
rg '"no_owners"' "$REPORT_FILE" >/dev/null
rg '"no_bindings"' "$REPORT_FILE" >/dev/null
rg '"no_effective_bindings"' "$REPORT_FILE" >/dev/null
rg '"sync_error"' "$REPORT_FILE" >/dev/null
rg '"stale"' "$REPORT_FILE" >/dev/null
if rg "\"name\":\"$HEALTHY_GROUP_NAME\"" "$REPORT_FILE" >/dev/null; then
  echo "healthy group returned in unused report: $(cat "$REPORT_FILE")" >&2
  exit 1
fi

curl -fsS -c "$ADMIN_COOKIE" -b "$ADMIN_COOKIE" \
  "$BASE_URL/api/v1/admin/tenants/$TENANT_SLUG/iam/governance/unused-groups?reason=sync_error&source=scim&limit=1000" >"$REPORT_FILE"
rg "\"name\":\"$SYNC_ERROR_GROUP_NAME\"" "$REPORT_FILE" >/dev/null
if rg "\"name\":\"$UNUSED_GROUP_NAME\"" "$REPORT_FILE" >/dev/null; then
  echo "reason/source filter returned unrelated group: $(cat "$REPORT_FILE")" >&2
  exit 1
fi

curl -fsS -c "$ADMIN_COOKIE" -b "$ADMIN_COOKIE" \
  "$BASE_URL/api/v1/admin/tenants/$TENANT_SLUG/iam/governance/access-review?focus=all&staleDays=90&limit=1000" >"$REPORT_FILE"
rg '"reviewKind":"sensitive_permission"' "$REPORT_FILE" >/dev/null
rg '"reviewKind":"unused_group"' "$REPORT_FILE" >/dev/null
rg '"priority":"high"' "$REPORT_FILE" >/dev/null
rg '"priority":"medium"' "$REPORT_FILE" >/dev/null
rg '"recommendation":"review_or_move_direct_grant_to_group"' "$REPORT_FILE" >/dev/null
rg '"recommendation":"fix_sync_or_revoke_stale_binding"' "$REPORT_FILE" >/dev/null

curl -fsS -c "$ADMIN_COOKIE" -b "$ADMIN_COOKIE" \
  "$BASE_URL/api/v1/admin/tenants/$TENANT_SLUG/iam/governance/access-review?focus=unused_groups&staleDays=90&limit=1000" >"$REPORT_FILE"
rg '"reviewKind":"unused_group"' "$REPORT_FILE" >/dev/null
if rg '"reviewKind":"sensitive_permission"' "$REPORT_FILE" >/dev/null; then
  echo "focus=unused_groups returned sensitive item: $(cat "$REPORT_FILE")" >&2
  exit 1
fi

cleanup

remaining_users="$(psql "$DATABASE_URL" -At -c "SELECT count(*) FROM users WHERE email IN ('$ADMIN_EMAIL', '$TARGET_EMAIL')")"
remaining_tenants="$(psql "$DATABASE_URL" -At -c "SELECT count(*) FROM tenants WHERE slug = '$TENANT_SLUG'")"
if [[ "$remaining_users" != "0" || "$remaining_tenants" != "0" ]]; then
  echo "cleanup failed: users=$remaining_users tenants=$remaining_tenants" >&2
  exit 1
fi

trap - EXIT
rm -f "$ADMIN_COOKIE" "$REPORT_FILE"
echo "iam governance smoke ok: $BASE_URL"
