#!/usr/bin/env bash
set -euo pipefail

if [[ -f .env ]]; then
  set -a
  # shellcheck disable=SC1091
  source .env
  set +a
fi

BASE_URL="${BASE_URL:-http://127.0.0.1:8080}"
DATABASE_URL="${DATABASE_URL:?DATABASE_URL is required for smoke-zitadel-step-up setup}"
STEP_UP_LOCAL_BYPASS_TOKEN="${STEP_UP_LOCAL_BYPASS_TOKEN:?STEP_UP_LOCAL_BYPASS_TOKEN is required on the running local backend}"
RUN_ID="step-up-smoke-$(date +%s)-$$"
ADMIN_EMAIL="${STEP_UP_SMOKE_ADMIN_EMAIL:-$RUN_ID-admin@example.com}"
PASSWORD="${STEP_UP_SMOKE_PASSWORD:-changeme123}"
TENANT_SLUG="${STEP_UP_SMOKE_TENANT_SLUG:-$RUN_ID-tenant}"
CREATED_TENANT_SLUG="${STEP_UP_SMOKE_CREATED_TENANT_SLUG:-$RUN_ID-created}"

COOKIE_FILE="$(mktemp)"
LOGIN_BODY="$(mktemp)"
RESPONSE_BODY="$(mktemp)"
trap 'rm -f "$COOKIE_FILE" "$LOGIN_BODY" "$RESPONSE_BODY"' EXIT

command -v curl >/dev/null
command -v psql >/dev/null
command -v rg >/dev/null

psql "$DATABASE_URL" -v ON_ERROR_STOP=1 >/dev/null <<SQL
INSERT INTO roles (code)
VALUES ('platform_system_superadmin'), ('platform_system_admin'), ('tenant_admin')
ON CONFLICT (code) DO NOTHING;

INSERT INTO tenants (slug, display_name, active)
VALUES ('$TENANT_SLUG', 'Step Up Smoke', true)
ON CONFLICT (slug) DO UPDATE
SET display_name = EXCLUDED.display_name,
    active = true,
    updated_at = now();

INSERT INTO users (email, display_name, password_hash)
VALUES ('$ADMIN_EMAIL', 'Step Up Smoke Admin', crypt('$PASSWORD', gen_salt('bf')))
ON CONFLICT (email) DO UPDATE
SET display_name = EXCLUDED.display_name,
    password_hash = EXCLUDED.password_hash,
    deactivated_at = NULL,
    updated_at = now();

UPDATE users
SET default_tenant_id = (SELECT id FROM tenants WHERE slug = '$TENANT_SLUG'),
    updated_at = now()
WHERE email = '$ADMIN_EMAIL';

INSERT INTO user_roles (user_id, role_id)
SELECT u.id, r.id
FROM users u
JOIN roles r ON r.code = 'platform_system_superadmin'
WHERE u.email = '$ADMIN_EMAIL'
ON CONFLICT (user_id, role_id) DO NOTHING;
SQL

curl -fsS -c "$COOKIE_FILE" -o "$LOGIN_BODY" \
  -H 'content-type: application/json' \
  -d "{\"email\":\"$ADMIN_EMAIL\",\"password\":\"$PASSWORD\"}" \
  "$BASE_URL/api/v1/login" >/dev/null

CSRF_TOKEN="$(awk '$6 == "XSRF-TOKEN" { print $7 }' "$COOKIE_FILE" | tail -n 1)"
if [[ -z "$CSRF_TOKEN" ]]; then
  echo "missing XSRF-TOKEN cookie after login" >&2
  exit 1
fi

status="$(
  curl -sS -b "$COOKIE_FILE" -o "$RESPONSE_BODY" -w '%{http_code}' \
    -H 'content-type: application/json' \
    -H "X-CSRF-Token: $CSRF_TOKEN" \
    -d "{\"slug\":\"$CREATED_TENANT_SLUG\",\"displayName\":\"Step Up Created Before\"}" \
    "$BASE_URL/api/v1/admin/tenants"
)"
if [[ "$status" != "403" ]]; then
  echo "expected tenant create without step-up to return 403, got $status" >&2
  cat "$RESPONSE_BODY" >&2
  exit 1
fi
rg -q 'step_up_required|Step-up authentication required' "$RESPONSE_BODY"

curl -fsS -b "$COOKIE_FILE" -c "$COOKIE_FILE" -o /dev/null \
  -H 'content-type: application/json' \
  -H "X-CSRF-Token: $CSRF_TOKEN" \
  -d "{\"token\":\"$STEP_UP_LOCAL_BYPASS_TOKEN\"}" \
  "$BASE_URL/api/v1/auth/local-step-up"

CSRF_TOKEN="$(awk '$6 == "XSRF-TOKEN" { print $7 }' "$COOKIE_FILE" | tail -n 1)"
curl -fsS -b "$COOKIE_FILE" -o "$RESPONSE_BODY" \
  -H 'content-type: application/json' \
  -H "X-CSRF-Token: $CSRF_TOKEN" \
  -d "{\"slug\":\"$CREATED_TENANT_SLUG\",\"displayName\":\"Step Up Created After\"}" \
  "$BASE_URL/api/v1/admin/tenants" >/dev/null

created_count="$(psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -tA <<SQL
SELECT count(*)
FROM tenants
WHERE slug = '$CREATED_TENANT_SLUG'
  AND display_name = 'Step Up Created After'
  AND active = true;
SQL
)"
if [[ "$created_count" != "1" ]]; then
  echo "expected created tenant to be persisted, got count=$created_count" >&2
  exit 1
fi

required_count="$(psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -tA <<SQL
SELECT count(*)
FROM audit_events
WHERE action = 'auth.step_up.required'
  AND target_id = 'createTenantAdminTenant'
  AND created_at > now() - interval '10 minutes';
SQL
)"
passed_count="$(psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -tA <<SQL
SELECT count(*)
FROM audit_events
WHERE action = 'auth.step_up.passed'
  AND created_at > now() - interval '10 minutes';
SQL
)"
if [[ "$required_count" == "0" || "$passed_count" == "0" ]]; then
  echo "expected step-up audit events, got required=$required_count passed=$passed_count" >&2
  exit 1
fi

echo "smoke-zitadel-step-up ok"
