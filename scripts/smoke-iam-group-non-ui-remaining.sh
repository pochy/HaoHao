#!/usr/bin/env bash
set -euo pipefail

if [[ -f .env ]]; then
  set -a
  # shellcheck disable=SC1091
  source .env
  set +a
fi

BASE_URL="${BASE_URL:-http://127.0.0.1:8080}"
DATABASE_URL="${DATABASE_URL:?DATABASE_URL is required for smoke-iam-group-non-ui-remaining setup}"
ADMIN_EMAIL="${IAM_GROUP_REMAINING_SMOKE_ADMIN_EMAIL:-demo@example.com}"
TARGET_EMAIL="${IAM_GROUP_REMAINING_SMOKE_TARGET_EMAIL:-iam-remaining-target@example.com}"
PASSWORD="${IAM_GROUP_REMAINING_SMOKE_PASSWORD:-changeme123}"
TENANT_SLUG="${IAM_GROUP_REMAINING_SMOKE_TENANT_SLUG:-iam-remaining-smoke}"
RUN_ID="iam-remaining-smoke-$(date +%s)-$$"

ADMIN_COOKIE="$(mktemp)"
BODY_FILE="$(mktemp)"
DRIVE_GROUP_FILE="$(mktemp)"
DATA_GROUP_FILE="$(mktemp)"
IAM_GROUP_FILE="$(mktemp)"
BINDING_FILE="$(mktemp)"
DRIFT_FILE="$(mktemp)"
REPORT_FILE="$(mktemp)"
trap 'rm -f "$ADMIN_COOKIE" "$BODY_FILE" "$DRIVE_GROUP_FILE" "$DATA_GROUP_FILE" "$IAM_GROUP_FILE" "$BINDING_FILE" "$DRIFT_FILE" "$REPORT_FILE"' EXIT

command -v psql >/dev/null
command -v curl >/dev/null
command -v rg >/dev/null

step() {
  printf 'smoke step: %s\n' "$1" >&2
}

step "seed users, tenant, and dataset"
psql "$DATABASE_URL" -v ON_ERROR_STOP=1 >/dev/null <<SQL
INSERT INTO roles (code)
VALUES ('platform_system_admin'), ('tenant_admin'), ('tenant_user')
ON CONFLICT (code) DO NOTHING;

INSERT INTO tenants (slug, display_name)
VALUES ('$TENANT_SLUG', 'IAM Remaining Smoke')
ON CONFLICT (slug) DO UPDATE
SET active = true,
    display_name = EXCLUDED.display_name,
    updated_at = now();

INSERT INTO users (email, display_name, password_hash)
VALUES
  ('$ADMIN_EMAIL', 'IAM Remaining Smoke Admin', crypt('$PASSWORD', gen_salt('bf'))),
  ('$TARGET_EMAIL', 'IAM Remaining Smoke Target', crypt('$PASSWORD', gen_salt('bf')))
ON CONFLICT (email) DO UPDATE
SET display_name = EXCLUDED.display_name,
    password_hash = EXCLUDED.password_hash,
    deactivated_at = NULL,
    updated_at = now();

UPDATE users
SET default_tenant_id = (SELECT id FROM tenants WHERE slug = '$TENANT_SLUG'),
    updated_at = now()
WHERE email IN ('$ADMIN_EMAIL', '$TARGET_EMAIL');

INSERT INTO user_roles (user_id, role_id)
SELECT u.id, r.id
FROM users u
JOIN roles r ON r.code = 'platform_system_admin'
WHERE u.email = '$ADMIN_EMAIL'
ON CONFLICT (user_id, role_id) DO NOTHING;

INSERT INTO tenant_memberships (user_id, tenant_id, role_id, source, active)
SELECT u.id, t.id, r.id, 'local_override', true
FROM users u
JOIN tenants t ON t.slug = '$TENANT_SLUG'
JOIN roles r ON r.code = 'tenant_admin'
WHERE u.email = '$ADMIN_EMAIL'
ON CONFLICT (user_id, tenant_id, role_id, source) DO UPDATE
SET active = true,
    updated_at = now();

INSERT INTO tenant_memberships (user_id, tenant_id, role_id, source, active)
SELECT u.id, t.id, r.id, 'local_override', true
FROM users u
JOIN tenants t ON t.slug = '$TENANT_SLUG'
JOIN roles r ON r.code = 'tenant_user'
WHERE u.email = '$TARGET_EMAIL'
ON CONFLICT (user_id, tenant_id, role_id, source) DO UPDATE
SET active = true,
    updated_at = now();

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
      repeat('0', 64),
      'smoke',
      '$RUN_ID.csv',
      'active'
  FROM tenants t
  JOIN users admin ON admin.email = '$ADMIN_EMAIL'
  WHERE t.slug = '$TENANT_SLUG'
  RETURNING id
)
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
    'raw_$RUN_ID',
    'raw_table_$RUN_ID',
    'work_$RUN_ID',
    'ready',
    0,
    'file'
FROM tenants t
JOIN users admin ON admin.email = '$ADMIN_EMAIL'
JOIN source_file ON true
WHERE t.slug = '$TENANT_SLUG';
SQL

target_public_id="$(psql "$DATABASE_URL" -At -c "SELECT public_id FROM users WHERE email = '$TARGET_EMAIL' LIMIT 1")"
dataset_public_id="$(psql "$DATABASE_URL" -At -c "SELECT public_id FROM datasets WHERE name = '$RUN_ID' LIMIT 1")"
if [[ -z "$target_public_id" || -z "$dataset_public_id" ]]; then
  echo "failed to resolve smoke public ids" >&2
  exit 1
fi

extract_json_string() {
  local key="$1"
  sed -n "s/.*\"$key\":\"\\([^\"]*\\)\".*/\\1/p"
}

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
  printf '%s' "$csrf"
}

expect_status() {
  local expected="$1"
  shift
  local status
  status="$(curl -sS -o "$BODY_FILE" -w '%{http_code}' "$@")"
  if [[ "$status" != "$expected" ]]; then
    echo "expected HTTP $expected but got $status: $(cat "$BODY_FILE")" >&2
    exit 1
  fi
}

admin_csrf="$(login)"

step "create drive group and verify iam_groups link"
curl -fsS -c "$ADMIN_COOKIE" -b "$ADMIN_COOKIE" \
  -H 'Content-Type: application/json' \
  -H "X-CSRF-Token: $admin_csrf" \
  -d "{\"name\":\"$RUN_ID-drive\",\"description\":\"legacy drive group link smoke\"}" \
  "$BASE_URL/api/v1/drive/groups" >"$DRIVE_GROUP_FILE"
drive_group_public_id="$(extract_json_string publicId <"$DRIVE_GROUP_FILE" | head -n 1)"
if [[ -z "$drive_group_public_id" ]]; then
  echo "failed to create drive group: $(cat "$DRIVE_GROUP_FILE")" >&2
  exit 1
fi

curl -fsS -c "$ADMIN_COOKIE" -b "$ADMIN_COOKIE" \
  -H 'Content-Type: application/json' \
  -H "X-CSRF-Token: $admin_csrf" \
  -d "{\"userPublicId\":\"$target_public_id\"}" \
  "$BASE_URL/api/v1/drive/groups/$drive_group_public_id/members" >/dev/null

psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -At -c "
SELECT ig.source || ':' || count(m.id)
FROM drive_groups dg
JOIN iam_groups ig ON ig.id = dg.iam_group_id
LEFT JOIN iam_group_members m ON m.group_id = ig.id AND m.deleted_at IS NULL
WHERE dg.public_id = '$drive_group_public_id'::uuid
GROUP BY ig.source" | rg '^drive_group:1$' >/dev/null

step "create data access group and verify iam_groups link"
curl -fsS -c "$ADMIN_COOKIE" -b "$ADMIN_COOKIE" \
  -H 'Content-Type: application/json' \
  -H "X-CSRF-Token: $admin_csrf" \
  -d "{\"name\":\"$RUN_ID-data\",\"description\":\"legacy data group link smoke\"}" \
  "$BASE_URL/api/v1/admin/tenants/$TENANT_SLUG/data-access/groups" >"$DATA_GROUP_FILE"
data_group_public_id="$(extract_json_string publicId <"$DATA_GROUP_FILE" | head -n 1)"
if [[ -z "$data_group_public_id" ]]; then
  echo "failed to create data access group: $(cat "$DATA_GROUP_FILE")" >&2
  exit 1
fi

curl -fsS -c "$ADMIN_COOKIE" -b "$ADMIN_COOKIE" \
  -H 'Content-Type: application/json' \
  -H "X-CSRF-Token: $admin_csrf" \
  -d "{\"userPublicId\":\"$target_public_id\"}" \
  "$BASE_URL/api/v1/admin/tenants/$TENANT_SLUG/data-access/groups/$data_group_public_id/members" >/dev/null

psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -At -c "
SELECT ig.source || ':' || count(m.id)
FROM dataset_permission_groups dg
JOIN iam_groups ig ON ig.id = dg.iam_group_id
LEFT JOIN iam_group_members m ON m.group_id = ig.id AND m.deleted_at IS NULL
WHERE dg.public_id = '$data_group_public_id'::uuid
GROUP BY ig.source" | rg '^dataset_permission_group:1$' >/dev/null

step "create iam group data access binding"
curl -fsS -c "$ADMIN_COOKIE" -b "$ADMIN_COOKIE" \
  -H 'Content-Type: application/json' \
  -H "X-CSRF-Token: $admin_csrf" \
  -d "{\"groupType\":\"access\",\"name\":\"$RUN_ID-iam\",\"displayName\":\"IAM Remaining Smoke\"}" \
  "$BASE_URL/api/v1/admin/tenants/$TENANT_SLUG/iam/groups" >"$IAM_GROUP_FILE"
iam_group_public_id="$(extract_json_string publicId <"$IAM_GROUP_FILE" | head -n 1)"
if [[ -z "$iam_group_public_id" ]]; then
  echo "failed to create iam group: $(cat "$IAM_GROUP_FILE")" >&2
  exit 1
fi

curl -fsS -c "$ADMIN_COOKIE" -b "$ADMIN_COOKIE" \
  -H 'Content-Type: application/json' \
  -H "X-CSRF-Token: $admin_csrf" \
  -d "{\"userPublicId\":\"$target_public_id\"}" \
  "$BASE_URL/api/v1/admin/tenants/$TENANT_SLUG/iam/groups/$iam_group_public_id/members" >/dev/null

curl -fsS -c "$ADMIN_COOKIE" -b "$ADMIN_COOKIE" \
  -H 'Content-Type: application/json' \
  -H "X-CSRF-Token: $admin_csrf" \
  -d "{\"scopeType\":\"dataset\",\"resourcePublicId\":\"$dataset_public_id\",\"roleCode\":\"can_view\"}" \
  "$BASE_URL/api/v1/admin/tenants/$TENANT_SLUG/iam/groups/$iam_group_public_id/data-access-bindings" >"$BINDING_FILE"
binding_public_id="$(extract_json_string publicId <"$BINDING_FILE" | head -n 1)"
if [[ -z "$binding_public_id" ]]; then
  echo "failed to create data access binding: $(cat "$BINDING_FILE")" >&2
  exit 1
fi

step "seed drift and verify data access repair API"
psql "$DATABASE_URL" -v ON_ERROR_STOP=1 >/dev/null <<SQL
INSERT INTO dataset_permission_grants (
    tenant_id,
    resource_type,
    resource_public_id,
    subject_type,
    subject_group_id,
    action,
    created_by_user_id
)
SELECT
    t.id,
    'dataset',
    d.public_id,
    'group',
    g.id,
    'can_export',
    admin.id
FROM tenants t
JOIN datasets d ON d.tenant_id = t.id AND d.public_id = '$dataset_public_id'::uuid
JOIN dataset_permission_groups g ON g.public_id = '$data_group_public_id'::uuid
JOIN users admin ON admin.email = '$ADMIN_EMAIL'
WHERE t.slug = '$TENANT_SLUG'
ON CONFLICT DO NOTHING;
SQL

curl -fsS -c "$ADMIN_COOKIE" -b "$ADMIN_COOKIE" \
  "$BASE_URL/api/v1/admin/tenants/$TENANT_SLUG/data-access/openfga-sync/drift" >"$DRIFT_FILE"
rg '"dryRun":true' "$DRIFT_FILE" >/dev/null
rg '"kind":"dataset_permission_grant"' "$DRIFT_FILE" >/dev/null
rg '"action":"write"' "$DRIFT_FILE" >/dev/null

curl -fsS -X POST -c "$ADMIN_COOKIE" -b "$ADMIN_COOKIE" \
  -H "X-CSRF-Token: $admin_csrf" \
  "$BASE_URL/api/v1/admin/tenants/$TENANT_SLUG/data-access/openfga-sync/repair" >"$DRIFT_FILE"
rg '"dryRun":false' "$DRIFT_FILE" >/dev/null
rg '"kind":"dataset_permission_grant"' "$DRIFT_FILE" >/dev/null
expect_status 200 -c "$ADMIN_COOKIE" -b "$ADMIN_COOKIE" \
  "$BASE_URL/api/v1/admin/tenants/$TENANT_SLUG/data-access/openfga-sync/drift"

step "verify effective permission API and DB binding state"
curl -fsS -c "$ADMIN_COOKIE" -b "$ADMIN_COOKIE" \
  "$BASE_URL/api/v1/admin/tenants/$TENANT_SLUG/users/$target_public_id/effective-permissions?checkResourceType=dataset&checkResourcePublicId=$dataset_public_id&checkAction=can_view" >"$REPORT_FILE"
rg '"decision":"allowed"' "$REPORT_FILE" >/dev/null
rg "\"bindingPublicId\":\"$binding_public_id\"" "$REPORT_FILE" >/dev/null
rg '"matchedSources":' "$REPORT_FILE" >/dev/null

psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -At -c "
SELECT count(*)
FROM iam_group_bindings b
JOIN dataset_permission_groups g ON g.id = b.dataset_permission_group_id
WHERE b.public_id = '$binding_public_id'::uuid
  AND b.status = 'active'
  AND g.system_key = 'iam_group:$iam_group_public_id'" | rg '^1$' >/dev/null

echo "iam group non-ui remaining smoke ok: $BASE_URL"
