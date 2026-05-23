#!/usr/bin/env bash
set -euo pipefail

if [[ -f .env ]]; then
  set -a
  # shellcheck disable=SC1091
  source .env
  set +a
fi

BASE_URL="${BASE_URL:-http://127.0.0.1:8080}"
DATABASE_URL="${DATABASE_URL:?DATABASE_URL is required for smoke-effective-permissions setup}"
ADMIN_EMAIL="${EFFECTIVE_PERMISSIONS_SMOKE_ADMIN_EMAIL:-demo@example.com}"
TARGET_EMAIL="${EFFECTIVE_PERMISSIONS_SMOKE_TARGET_EMAIL:-effective-permissions-target@example.com}"
PASSWORD="${EFFECTIVE_PERMISSIONS_SMOKE_PASSWORD:-changeme123}"
TENANT_SLUG="${EFFECTIVE_PERMISSIONS_SMOKE_TENANT_SLUG:-effective-permissions-smoke}"
RUN_ID="effective-permissions-smoke-$(date +%s)-$$"

ADMIN_COOKIE="$(mktemp)"
TARGET_COOKIE="$(mktemp)"
BODY_FILE="$(mktemp)"
GROUP_FILE="$(mktemp)"
BINDING_FILE="$(mktemp)"
REPORT_FILE="$(mktemp)"
trap 'rm -f "$ADMIN_COOKIE" "$TARGET_COOKIE" "$BODY_FILE" "$GROUP_FILE" "$BINDING_FILE" "$REPORT_FILE"' EXIT

command -v psql >/dev/null
command -v curl >/dev/null
command -v rg >/dev/null

psql "$DATABASE_URL" -v ON_ERROR_STOP=1 >/dev/null <<SQL
INSERT INTO roles (code)
VALUES ('platform_system_admin'), ('tenant_admin'), ('tenant_user'), ('tenant_viewer')
ON CONFLICT (code) DO NOTHING;

INSERT INTO tenants (slug, display_name)
VALUES ('$TENANT_SLUG', 'Effective Permissions Smoke')
ON CONFLICT (slug) DO UPDATE
SET active = true,
    display_name = EXCLUDED.display_name,
    updated_at = now();

INSERT INTO users (email, display_name, password_hash)
VALUES
  ('$ADMIN_EMAIL', 'Effective Permissions Smoke Admin', crypt('$PASSWORD', gen_salt('bf'))),
  ('$TARGET_EMAIL', 'Effective Permissions Smoke Target', crypt('$PASSWORD', gen_salt('bf')))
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
WHERE t.slug = '$TENANT_SLUG'
ON CONFLICT DO NOTHING;
SQL

target_public_id="$(psql "$DATABASE_URL" -At -c "SELECT public_id FROM users WHERE email = '$TARGET_EMAIL' LIMIT 1")"
dataset_public_id="$(psql "$DATABASE_URL" -At -c "SELECT public_id FROM datasets WHERE name = '$RUN_ID' LIMIT 1")"
if [[ -z "$target_public_id" || -z "$dataset_public_id" ]]; then
  echo "failed to resolve smoke public ids" >&2
  exit 1
fi

login() {
  local email="$1"
  local jar="$2"
  curl -fsS -c "$jar" -b "$jar" \
    -H 'Content-Type: application/json' \
    -d "{\"email\":\"$email\",\"password\":\"$PASSWORD\"}" \
    "$BASE_URL/api/v1/login" >/dev/null
  curl -fsS -c "$jar" -b "$jar" "$BASE_URL/api/v1/csrf" >/dev/null
  local csrf
  csrf="$(awk '$6 == "XSRF-TOKEN" { print $7 }' "$jar" | tail -n 1)"
  if [[ -z "$csrf" ]]; then
    echo "missing csrf token for $email" >&2
    exit 1
  fi
  curl -fsS -c "$jar" -b "$jar" \
    -H 'Content-Type: application/json' \
    -H "X-CSRF-Token: $csrf" \
    -d "{\"tenantSlug\":\"$TENANT_SLUG\"}" \
    "$BASE_URL/api/v1/session/tenant" >/dev/null
  printf '%s' "$csrf"
}

extract_json_string() {
  local key="$1"
  sed -n "s/.*\"$key\":\"\\([^\"]*\\)\".*/\\1/p"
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

admin_csrf="$(login "$ADMIN_EMAIL" "$ADMIN_COOKIE")"
login "$TARGET_EMAIL" "$TARGET_COOKIE" >/dev/null

expect_status 403 -c "$TARGET_COOKIE" -b "$TARGET_COOKIE" "$BASE_URL/api/v1/datasets/$dataset_public_id"

curl -fsS -c "$ADMIN_COOKIE" -b "$ADMIN_COOKIE" \
  -H 'Content-Type: application/json' \
  -H "X-CSRF-Token: $admin_csrf" \
  -d "{\"groupType\":\"access\",\"name\":\"$RUN_ID-viewers\",\"displayName\":\"Effective Permissions Smoke Viewers\"}" \
  "$BASE_URL/api/v1/admin/tenants/$TENANT_SLUG/iam/groups" >"$GROUP_FILE"
group_public_id="$(extract_json_string publicId <"$GROUP_FILE" | head -n 1)"
if [[ -z "$group_public_id" ]]; then
  echo "failed to create iam group: $(cat "$GROUP_FILE")" >&2
  exit 1
fi

curl -fsS -c "$ADMIN_COOKIE" -b "$ADMIN_COOKIE" \
  -H 'Content-Type: application/json' \
  -H "X-CSRF-Token: $admin_csrf" \
  -d "{\"userPublicId\":\"$target_public_id\"}" \
  "$BASE_URL/api/v1/admin/tenants/$TENANT_SLUG/iam/groups/$group_public_id/members" >/dev/null

curl -fsS -X PUT -c "$ADMIN_COOKIE" -b "$ADMIN_COOKIE" \
  -H 'Content-Type: application/json' \
  -H "X-CSRF-Token: $admin_csrf" \
  -d '{"items":[{"roleCode":"tenant_viewer"}]}' \
  "$BASE_URL/api/v1/admin/tenants/$TENANT_SLUG/iam/groups/$group_public_id/bindings" >"$BINDING_FILE"
rg '"roleCode":"tenant_viewer"' "$BINDING_FILE" >/dev/null

curl -fsS -c "$ADMIN_COOKIE" -b "$ADMIN_COOKIE" \
  -H 'Content-Type: application/json' \
  -H "X-CSRF-Token: $admin_csrf" \
  -d "{\"scopeType\":\"dataset\",\"resourcePublicId\":\"$dataset_public_id\",\"roleCode\":\"can_view\"}" \
  "$BASE_URL/api/v1/admin/tenants/$TENANT_SLUG/iam/groups/$group_public_id/data-access-bindings" >"$BINDING_FILE"
binding_public_id="$(extract_json_string publicId <"$BINDING_FILE" | head -n 1)"
if [[ -z "$binding_public_id" ]]; then
  echo "failed to create iam group data access binding: $(cat "$BINDING_FILE")" >&2
  exit 1
fi
rg '"status":"active"' "$BINDING_FILE" >/dev/null

curl -fsS -c "$ADMIN_COOKIE" -b "$ADMIN_COOKIE" \
  "$BASE_URL/api/v1/admin/tenants/$TENANT_SLUG/users/$target_public_id/effective-permissions?checkResourceType=dataset&checkResourcePublicId=$dataset_public_id&checkAction=can_view" >"$REPORT_FILE"
rg '"roleCode":"tenant_viewer"' "$REPORT_FILE" >/dev/null
rg '"source":"iam_group"' "$REPORT_FILE" >/dev/null
rg "\"bindingPublicId\":\"$binding_public_id\"" "$REPORT_FILE" >/dev/null
rg '"decision":"allowed"' "$REPORT_FILE" >/dev/null
rg '"permissionKind":"iam_group_binding"' "$REPORT_FILE" >/dev/null

curl -fsS -c "$TARGET_COOKIE" -b "$TARGET_COOKIE" \
  "$BASE_URL/api/v1/datasets/$dataset_public_id" | rg "\"publicId\":\"$dataset_public_id\"" >/dev/null

curl -fsS -X DELETE -c "$ADMIN_COOKIE" -b "$ADMIN_COOKIE" \
  -H "X-CSRF-Token: $admin_csrf" \
  "$BASE_URL/api/v1/admin/tenants/$TENANT_SLUG/iam/groups/$group_public_id/members/$target_public_id" >/dev/null
expect_status 403 -c "$TARGET_COOKIE" -b "$TARGET_COOKIE" "$BASE_URL/api/v1/datasets/$dataset_public_id"

curl -fsS -c "$ADMIN_COOKIE" -b "$ADMIN_COOKIE" \
  "$BASE_URL/api/v1/admin/tenants/$TENANT_SLUG/users/$target_public_id/effective-permissions?checkResourceType=dataset&checkResourcePublicId=$dataset_public_id&checkAction=can_view" >"$REPORT_FILE"
rg '"decision":"denied"' "$REPORT_FILE" >/dev/null
rg '"reason":"member_removed"' "$REPORT_FILE" >/dev/null

echo "effective permissions smoke ok: $BASE_URL"
