#!/usr/bin/env bash
set -euo pipefail

if [[ -f .env ]]; then
  set -a
  # shellcheck disable=SC1091
  source .env
  set +a
fi

BASE_URL="${BASE_URL:-http://127.0.0.1:8080}"
DATABASE_URL="${DATABASE_URL:?DATABASE_URL is required for smoke-iam-group-drive-bindings setup}"
ADMIN_EMAIL="${IAM_GROUP_DRIVE_SMOKE_ADMIN_EMAIL:-demo@example.com}"
TARGET_EMAIL="${IAM_GROUP_DRIVE_SMOKE_TARGET_EMAIL:-iam-drive-target@example.com}"
PASSWORD="${IAM_GROUP_DRIVE_SMOKE_PASSWORD:-changeme123}"
TENANT_SLUG="${IAM_GROUP_DRIVE_SMOKE_TENANT_SLUG:-iam-drive-smoke}"
RUN_ID="iam-drive-smoke-$(date +%s)-$$"

ADMIN_COOKIE="$(mktemp)"
TARGET_COOKIE="$(mktemp)"
UPLOAD_FILE="$(mktemp)"
BODY_FILE="$(mktemp)"
GROUP_FILE="$(mktemp)"
BINDING_FILE="$(mktemp)"
trap 'rm -f "$ADMIN_COOKIE" "$TARGET_COOKIE" "$UPLOAD_FILE" "$BODY_FILE" "$GROUP_FILE" "$BINDING_FILE"' EXIT

command -v psql >/dev/null
command -v curl >/dev/null
command -v rg >/dev/null

psql "$DATABASE_URL" -v ON_ERROR_STOP=1 >/dev/null <<SQL
INSERT INTO roles (code)
VALUES ('platform_system_admin'), ('tenant_admin'), ('tenant_user')
ON CONFLICT (code) DO NOTHING;

INSERT INTO tenants (slug, display_name)
VALUES ('$TENANT_SLUG', 'IAM Group Drive Smoke')
ON CONFLICT (slug) DO UPDATE
SET active = true,
    display_name = EXCLUDED.display_name,
    updated_at = now();

INSERT INTO users (email, display_name, password_hash)
VALUES
  ('$ADMIN_EMAIL', 'IAM Drive Smoke Admin', crypt('$PASSWORD', gen_salt('bf'))),
  ('$TARGET_EMAIL', 'IAM Drive Smoke Target', crypt('$PASSWORD', gen_salt('bf')))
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
SQL

target_public_id="$(psql "$DATABASE_URL" -At -c "SELECT public_id FROM users WHERE email = '$TARGET_EMAIL' LIMIT 1")"
if [[ -z "$target_public_id" ]]; then
  echo "failed to resolve target user public id" >&2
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
target_csrf="$(login "$TARGET_EMAIL" "$TARGET_COOKIE")"

printf 'hello from iam group drive smoke\n' > "$UPLOAD_FILE"
upload_response="$(curl -fsS -c "$ADMIN_COOKIE" -b "$ADMIN_COOKIE" \
  -H "X-CSRF-Token: $admin_csrf" \
  -F "file=@$UPLOAD_FILE;filename=$RUN_ID.txt;type=text/plain" \
  "$BASE_URL/api/v1/drive/files")"
file_id="$(printf '%s' "$upload_response" | extract_json_string publicId)"
if [[ -z "$file_id" ]]; then
  echo "missing file id: $upload_response" >&2
  exit 1
fi

expect_status 403 -c "$TARGET_COOKIE" -b "$TARGET_COOKIE" "$BASE_URL/api/v1/drive/files/$file_id/content"

curl -fsS -c "$ADMIN_COOKIE" -b "$ADMIN_COOKIE" \
  -H 'Content-Type: application/json' \
  -H "X-CSRF-Token: $admin_csrf" \
  -d "{\"groupType\":\"access\",\"name\":\"$RUN_ID-viewers\",\"displayName\":\"IAM Drive Smoke Viewers\"}" \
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

curl -fsS -c "$ADMIN_COOKIE" -b "$ADMIN_COOKIE" \
  -H 'Content-Type: application/json' \
  -H "X-CSRF-Token: $admin_csrf" \
  -d "{\"scopeType\":\"drive_file\",\"resourcePublicId\":\"$file_id\",\"roleCode\":\"viewer\"}" \
  "$BASE_URL/api/v1/admin/tenants/$TENANT_SLUG/iam/groups/$group_public_id/drive-bindings" >"$BINDING_FILE"
binding_public_id="$(extract_json_string publicId <"$BINDING_FILE" | head -n 1)"
if [[ -z "$binding_public_id" ]]; then
  echo "failed to create iam group drive binding: $(cat "$BINDING_FILE")" >&2
  exit 1
fi
rg '"status":"active"' "$BINDING_FILE" >/dev/null

curl -fsS -c "$TARGET_COOKIE" -b "$TARGET_COOKIE" \
  "$BASE_URL/api/v1/drive/files/$file_id/content" | rg 'hello from iam group drive smoke' >/dev/null

curl -fsS -X DELETE -c "$ADMIN_COOKIE" -b "$ADMIN_COOKIE" \
  -H "X-CSRF-Token: $admin_csrf" \
  "$BASE_URL/api/v1/admin/tenants/$TENANT_SLUG/iam/groups/$group_public_id/members/$target_public_id" >/dev/null
expect_status 403 -c "$TARGET_COOKIE" -b "$TARGET_COOKIE" "$BASE_URL/api/v1/drive/files/$file_id/content"

curl -fsS -c "$ADMIN_COOKIE" -b "$ADMIN_COOKIE" \
  -H 'Content-Type: application/json' \
  -H "X-CSRF-Token: $admin_csrf" \
  -d "{\"userPublicId\":\"$target_public_id\"}" \
  "$BASE_URL/api/v1/admin/tenants/$TENANT_SLUG/iam/groups/$group_public_id/members" >/dev/null

curl -fsS -X DELETE -c "$ADMIN_COOKIE" -b "$ADMIN_COOKIE" \
  -H "X-CSRF-Token: $admin_csrf" \
  "$BASE_URL/api/v1/admin/tenants/$TENANT_SLUG/iam/groups/$group_public_id/drive-bindings/$binding_public_id" >/dev/null
expect_status 403 -c "$TARGET_COOKIE" -b "$TARGET_COOKIE" "$BASE_URL/api/v1/drive/files/$file_id/content"

echo "iam group drive bindings smoke ok: $BASE_URL"
