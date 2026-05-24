#!/usr/bin/env bash
set -euo pipefail

if [[ -f .env ]]; then
  set -a
  # shellcheck disable=SC1091
  source .env
  set +a
fi

BASE_URL="${BASE_URL:-http://127.0.0.1:8080}"
DATABASE_URL="${DATABASE_URL:?DATABASE_URL is required for smoke-zitadel-identity-mapping setup}"
RUN_ID="zitadel-identity-smoke-$(date +%s)-$$"
ADMIN_EMAIL="${ZITADEL_IDENTITY_SMOKE_ADMIN_EMAIL:-zitadel-identity-admin@example.com}"
TARGET_EMAIL="${ZITADEL_IDENTITY_SMOKE_TARGET_EMAIL:-zitadel-identity-target@example.com}"
PASSWORD="${ZITADEL_IDENTITY_SMOKE_PASSWORD:-changeme123}"
TENANT_SLUG="${ZITADEL_IDENTITY_SMOKE_TENANT_SLUG:-zitadel-identity-smoke}"
ZITADEL_USER_SUBJECT="${ZITADEL_IDENTITY_SMOKE_USER_SUBJECT:-$RUN_ID-user}"
ZITADEL_USER_EXTERNAL_ID="${ZITADEL_IDENTITY_SMOKE_USER_EXTERNAL_ID:-$RUN_ID-user-ext}"
ZITADEL_ORG_ID="${ZITADEL_IDENTITY_SMOKE_ORG_ID:-$RUN_ID-org}"
ZITADEL_GROUP_ID="${ZITADEL_IDENTITY_SMOKE_GROUP_ID:-$RUN_ID-group}"

ADMIN_COOKIE="$(mktemp)"
BODY_FILE="$(mktemp)"
MAPPING_FILE="$(mktemp)"
GROUP_FILE="$(mktemp)"
trap 'rm -f "$ADMIN_COOKIE" "$BODY_FILE" "$MAPPING_FILE" "$GROUP_FILE"' EXIT

command -v psql >/dev/null
command -v curl >/dev/null
command -v rg >/dev/null

psql "$DATABASE_URL" -v ON_ERROR_STOP=1 >/dev/null <<SQL
INSERT INTO roles (code)
VALUES ('platform_system_superadmin'), ('platform_system_admin'), ('tenant_admin'), ('tenant_viewer')
ON CONFLICT (code) DO NOTHING;

INSERT INTO tenants (slug, display_name)
VALUES ('$TENANT_SLUG', 'Zitadel Identity Smoke')
ON CONFLICT (slug) DO UPDATE
SET active = true,
    display_name = EXCLUDED.display_name,
    updated_at = now();

INSERT INTO users (email, display_name, password_hash)
VALUES
  ('$ADMIN_EMAIL', 'Zitadel Identity Smoke Admin', crypt('$PASSWORD', gen_salt('bf'))),
  ('$TARGET_EMAIL', 'Zitadel Identity Smoke Target', crypt('$PASSWORD', gen_salt('bf')))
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

INSERT INTO user_identities (user_id, provider, subject, email, email_verified, external_id, provisioning_source)
SELECT u.id, 'zitadel', '$ZITADEL_USER_SUBJECT', u.email, true, '$ZITADEL_USER_EXTERNAL_ID', 'smoke'
FROM users u
WHERE u.email = '$TARGET_EMAIL'
ON CONFLICT (provider, subject) DO UPDATE
SET email = EXCLUDED.email,
    email_verified = EXCLUDED.email_verified,
    external_id = EXCLUDED.external_id,
    provisioning_source = EXCLUDED.provisioning_source,
    updated_at = now();
SQL

target_public_id="$(psql "$DATABASE_URL" -At -c "SELECT public_id FROM users WHERE email = '$TARGET_EMAIL' LIMIT 1")"
if [[ -z "$target_public_id" ]]; then
  echo "failed to resolve target user public id" >&2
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

csrf="$(login)"

curl -fsS -c "$ADMIN_COOKIE" -b "$ADMIN_COOKIE" \
  -H 'Content-Type: application/json' \
  -H "X-CSRF-Token: $csrf" \
  -d "{\"tenantSlug\":\"$TENANT_SLUG\",\"externalOrgId\":\"$ZITADEL_ORG_ID\",\"externalOrgDomain\":\"$TENANT_SLUG.example.test\"}" \
  "$BASE_URL/api/v1/admin/external-identity/zitadel/tenant-mappings" >"$MAPPING_FILE"

mapping_public_id="$(extract_json_string publicId <"$MAPPING_FILE" | head -n 1)"
if [[ -z "$mapping_public_id" ]]; then
  echo "failed to create tenant identity mapping: $(cat "$MAPPING_FILE")" >&2
  exit 1
fi

psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -At -c "SELECT provider || ':' || status || ':' || external_org_id FROM tenant_identity_mappings WHERE public_id = '$mapping_public_id'::uuid" | rg "^zitadel:active:$ZITADEL_ORG_ID$" >/dev/null
curl -fsS -c "$ADMIN_COOKIE" -b "$ADMIN_COOKIE" "$BASE_URL/api/v1/admin/external-identity/zitadel/tenant-mappings" | rg "\"publicId\":\"$mapping_public_id\"" >/dev/null

expect_status 409 \
  -c "$ADMIN_COOKIE" -b "$ADMIN_COOKIE" \
  -H 'Content-Type: application/json' \
  -H "X-CSRF-Token: $csrf" \
  -d "{\"tenantSlug\":\"$TENANT_SLUG\",\"externalOrgId\":\"$ZITADEL_ORG_ID\"}" \
  "$BASE_URL/api/v1/admin/external-identity/zitadel/tenant-mappings"

curl -fsS -c "$ADMIN_COOKIE" -b "$ADMIN_COOKIE" \
  -H 'Content-Type: application/json' \
  -H "X-CSRF-Token: $csrf" \
  -d "{\"externalGroupId\":\"$ZITADEL_GROUP_ID\",\"displayName\":\"Zitadel Identity Smoke Group\"}" \
  "$BASE_URL/api/v1/admin/external-identity/zitadel/groups/import" >"$GROUP_FILE"

group_public_id="$(extract_json_string publicId <"$GROUP_FILE" | head -n 1)"
if [[ -z "$group_public_id" ]]; then
  echo "failed to import zitadel group: $(cat "$GROUP_FILE")" >&2
  exit 1
fi

psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -At -c "SELECT source || ':' || external_id FROM iam_groups WHERE public_id = '$group_public_id'::uuid" | rg "^zitadel:$ZITADEL_GROUP_ID$" >/dev/null

expect_status 403 \
  -c "$ADMIN_COOKIE" -b "$ADMIN_COOKIE" \
  -H 'Content-Type: application/json' \
  -H "X-CSRF-Token: $csrf" \
  -d "{\"userPublicId\":\"$target_public_id\"}" \
  "$BASE_URL/api/v1/admin/iam/groups/$group_public_id/members"
psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -At -c "SELECT action FROM audit_events WHERE action = 'iam_group.local_mutation_blocked' AND target_id = '$group_public_id' ORDER BY id DESC LIMIT 1" | rg '^iam_group.local_mutation_blocked$' >/dev/null

curl -fsS -X PUT -c "$ADMIN_COOKIE" -b "$ADMIN_COOKIE" \
  -H 'Content-Type: application/json' \
  -H "X-CSRF-Token: $csrf" \
  -d "{\"tenantSlugs\":[\"$TENANT_SLUG\"]}" \
  "$BASE_URL/api/v1/admin/iam/groups/$group_public_id/tenant-policies" >/dev/null

curl -fsS -X PUT -c "$ADMIN_COOKIE" -b "$ADMIN_COOKIE" \
  -H 'Content-Type: application/json' \
  -H "X-CSRF-Token: $csrf" \
  -d "{\"tenantSlug\":\"$TENANT_SLUG\",\"items\":[{\"roleCode\":\"tenant_viewer\"}]}" \
  "$BASE_URL/api/v1/admin/iam/groups/$group_public_id/bindings" >/dev/null

psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -At -c "SELECT b.role_code FROM iam_group_bindings b JOIN iam_groups g ON g.id = b.group_id WHERE g.public_id = '$group_public_id'::uuid AND b.status = 'active'" | rg '^tenant_viewer$' >/dev/null

curl -fsS -X DELETE -c "$ADMIN_COOKIE" -b "$ADMIN_COOKIE" \
  -H "X-CSRF-Token: $csrf" \
  "$BASE_URL/api/v1/admin/external-identity/zitadel/tenant-mappings/$mapping_public_id" >/dev/null

psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -At -c "SELECT status FROM tenant_identity_mappings WHERE public_id = '$mapping_public_id'::uuid" | rg '^revoked$' >/dev/null

bootstrap_ids="${ZITADEL_BOOTSTRAP_SUPERADMIN_USER_IDS:-}"
if [[ -n "$bootstrap_ids" ]] && { [[ ",$bootstrap_ids," == *",$ZITADEL_USER_SUBJECT,"* ]] || [[ ",$bootstrap_ids," == *",$ZITADEL_USER_EXTERNAL_ID,"* ]]; }; then
  psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -At -c "SELECT r.code FROM users u JOIN user_roles ur ON ur.user_id = u.id JOIN roles r ON r.id = ur.role_id WHERE u.email = '$TARGET_EMAIL' AND r.code = 'platform_system_superadmin'" | rg '^platform_system_superadmin$' >/dev/null
fi

echo "zitadel identity mapping smoke ok: $BASE_URL"
