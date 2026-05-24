#!/usr/bin/env bash
set -euo pipefail

if [[ -f .env ]]; then
  set -a
  # shellcheck disable=SC1091
  source .env
  set +a
fi

DATABASE_URL="${DATABASE_URL:?DATABASE_URL is required for smoke-zitadel-identity-sync setup}"
BASE_URL="${BASE_URL:-http://127.0.0.1:18086}"
FAKE_ZITADEL_PORT="${FAKE_ZITADEL_PORT:-19091}"
FAKE_ZITADEL_URL="http://127.0.0.1:$FAKE_ZITADEL_PORT"
RUN_ID="zitadel-sync-smoke-$(date +%s)-$$"
TENANT_SLUG="${ZITADEL_SYNC_SMOKE_TENANT_SLUG:-$RUN_ID}"
ADMIN_EMAIL="${ZITADEL_SYNC_SMOKE_ADMIN_EMAIL:-$RUN_ID-admin@example.com}"
TARGET_EMAIL="${ZITADEL_SYNC_SMOKE_TARGET_EMAIL:-$RUN_ID-target@example.com}"
PASSWORD="${ZITADEL_SYNC_SMOKE_PASSWORD:-changeme123}"
ORG_ID="${ZITADEL_SYNC_SMOKE_ORG_ID:-$RUN_ID-org}"
GROUP_ID="${ZITADEL_SYNC_SMOKE_GROUP_ID:-$RUN_ID-group}"
USER_ID="${ZITADEL_SYNC_SMOKE_USER_ID:-$RUN_ID-user}"
PROJECT_ID="${ZITADEL_SYNC_SMOKE_PROJECT_ID:-$RUN_ID-project}"

ADMIN_COOKIE="$(mktemp)"
BODY_FILE="$(mktemp)"
FAKE_SERVER_FILE="$(mktemp --suffix=.mjs)"
FAKE_SERVER_LOG="$(mktemp)"
BACKEND_LOG="$(mktemp)"
MAPPING_FILE="$(mktemp)"
ROLE_MAPPING_FILE="$(mktemp)"
SYNC_FILE="$(mktemp)"
FAKE_PID=""
BACKEND_PID=""
cleanup() {
  local status="$?"
  if [[ "$status" != "0" ]]; then
    echo "fake zitadel log:" >&2
    tail -n 80 "$FAKE_SERVER_LOG" >&2 || true
    echo "backend log:" >&2
    tail -n 120 "$BACKEND_LOG" >&2 || true
  fi
  [[ -n "$BACKEND_PID" ]] && kill "$BACKEND_PID" 2>/dev/null || true
  [[ -n "$FAKE_PID" ]] && kill "$FAKE_PID" 2>/dev/null || true
  rm -f "$ADMIN_COOKIE" "$BODY_FILE" "$FAKE_SERVER_FILE" "$FAKE_SERVER_LOG" "$BACKEND_LOG" "$MAPPING_FILE" "$ROLE_MAPPING_FILE" "$SYNC_FILE"
  exit "$status"
}
trap cleanup EXIT

command -v curl >/dev/null
command -v node >/dev/null
command -v psql >/dev/null
command -v rg >/dev/null

cat >"$FAKE_SERVER_FILE" <<'NODE'
import http from 'node:http'

const port = Number(process.env.FAKE_ZITADEL_PORT)
const groupId = process.env.GROUP_ID
const userId = process.env.USER_ID
const projectId = process.env.PROJECT_ID

const server = http.createServer((req, res) => {
  res.setHeader('content-type', 'application/json')
  if (req.method === 'GET' && req.url === '/.well-known/openid-configuration') {
    res.end(JSON.stringify({ issuer: `http://127.0.0.1:${port}`, jwks_uri: `http://127.0.0.1:${port}/keys`, authorization_endpoint: `http://127.0.0.1:${port}/authorize`, token_endpoint: `http://127.0.0.1:${port}/token` }))
    return
  }
  if (req.method === 'GET' && req.url === '/keys') {
    res.end(JSON.stringify({ keys: [] }))
    return
  }
  if (req.method === 'GET' && req.url === '/management/v1/groups') {
    res.end(JSON.stringify({ result: [{ id: groupId, name: 'Engineering', displayName: 'Engineering', description: 'Fake Zitadel group' }] }))
    return
  }
  if (req.method === 'GET' && req.url === `/management/v1/groups/${encodeURIComponent(groupId)}/members`) {
    res.end(JSON.stringify({ result: [{ userId }] }))
    return
  }
  if (req.method === 'POST' && req.url === '/management/v1/users/grants/_search') {
    req.resume()
    req.on('end', () => {
      res.end(JSON.stringify({ result: [{ id: `${userId}-grant`, userId, projectId, roleKeys: ['platform_viewer', 'tenant_viewer'] }] }))
    })
    return
  }
  res.statusCode = 404
  res.end(JSON.stringify({ error: `unexpected ${req.method} ${req.url}` }))
})

server.listen(port, '127.0.0.1')
NODE

FAKE_ZITADEL_PORT="$FAKE_ZITADEL_PORT" GROUP_ID="$GROUP_ID" USER_ID="$USER_ID" PROJECT_ID="$PROJECT_ID" node "$FAKE_SERVER_FILE" >"$FAKE_SERVER_LOG" 2>&1 &
FAKE_PID="$!"

for _ in $(seq 1 50); do
  if curl -fsS "$FAKE_ZITADEL_URL/management/v1/groups" >/dev/null 2>&1; then
    break
  fi
  sleep 0.1
done

psql "$DATABASE_URL" -v ON_ERROR_STOP=1 >/dev/null <<SQL
INSERT INTO roles (code)
VALUES ('platform_system_superadmin'), ('platform_system_admin'), ('platform_viewer'), ('tenant_admin'), ('tenant_viewer')
ON CONFLICT (code) DO NOTHING;

INSERT INTO tenants (slug, display_name, active)
VALUES ('$TENANT_SLUG', 'Zitadel Sync Smoke', true)
ON CONFLICT (slug) DO UPDATE
SET display_name = EXCLUDED.display_name,
    active = true,
    updated_at = now();

INSERT INTO users (email, display_name, password_hash)
VALUES
  ('$ADMIN_EMAIL', 'Zitadel Sync Smoke Admin', crypt('$PASSWORD', gen_salt('bf'))),
  ('$TARGET_EMAIL', 'Zitadel Sync Smoke Target', crypt('$PASSWORD', gen_salt('bf')))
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
JOIN roles r ON r.code = 'platform_system_superadmin'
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
SELECT u.id, 'zitadel', '$USER_ID', u.email, true, '$USER_ID', 'smoke'
FROM users u
WHERE u.email = '$TARGET_EMAIL'
ON CONFLICT (provider, subject) DO UPDATE
SET email = EXCLUDED.email,
    email_verified = EXCLUDED.email_verified,
    external_id = EXCLUDED.external_id,
    provisioning_source = EXCLUDED.provisioning_source,
    updated_at = now();
SQL

AUTH_MODE=local \
ENABLE_LOCAL_PASSWORD_LOGIN=true \
HTTP_PORT=18086 \
DB_MIGRATION_CHECK_MODE=warn \
ZITADEL_ISSUER="$FAKE_ZITADEL_URL" \
ZITADEL_MANAGEMENT_API_TOKEN=dummy \
ZITADEL_SYNC_PROJECT_ID="$PROJECT_ID" \
GOCACHE=/tmp/haohao-go-build \
go run ./backend/cmd/main >"$BACKEND_LOG" 2>&1 &
BACKEND_PID="$!"

for _ in $(seq 1 100); do
  if curl -fsS "$BASE_URL/healthz" >/dev/null 2>&1; then
    break
  fi
  sleep 0.2
done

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
    echo "backend log:" >&2
    tail -n 80 "$BACKEND_LOG" >&2 || true
    exit 1
  fi
}

curl -fsS -c "$ADMIN_COOKIE" -b "$ADMIN_COOKIE" \
  -H 'Content-Type: application/json' \
  -d "{\"email\":\"$ADMIN_EMAIL\",\"password\":\"$PASSWORD\"}" \
  "$BASE_URL/api/v1/login" >/dev/null
curl -fsS -c "$ADMIN_COOKIE" -b "$ADMIN_COOKIE" "$BASE_URL/api/v1/csrf" >/dev/null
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

curl -fsS -c "$ADMIN_COOKIE" -b "$ADMIN_COOKIE" \
  -H 'Content-Type: application/json' \
  -H "X-CSRF-Token: $csrf" \
  -d "{\"tenantSlug\":\"$TENANT_SLUG\",\"externalOrgId\":\"$ORG_ID\",\"externalOrgDomain\":\"$TENANT_SLUG.example.test\"}" \
  "$BASE_URL/api/v1/admin/external-identity/zitadel/tenant-mappings" >"$MAPPING_FILE"
extract_json_string publicId <"$MAPPING_FILE" | rg '.+' >/dev/null

curl -fsS -c "$ADMIN_COOKIE" -b "$ADMIN_COOKIE" \
  -H 'Content-Type: application/json' \
  -H "X-CSRF-Token: $csrf" \
  -d "{\"externalProjectId\":\"$PROJECT_ID\",\"externalRoleKey\":\"platform_viewer\",\"targetScope\":\"platform\",\"targetRoleCode\":\"platform_viewer\"}" \
  "$BASE_URL/api/v1/admin/external-identity/zitadel/role-mappings" >"$ROLE_MAPPING_FILE"
extract_json_string publicId <"$ROLE_MAPPING_FILE" | rg '.+' >/dev/null

curl -fsS -c "$ADMIN_COOKIE" -b "$ADMIN_COOKIE" \
  -H 'Content-Type: application/json' \
  -H "X-CSRF-Token: $csrf" \
  -d "{\"externalProjectId\":\"$PROJECT_ID\",\"externalRoleKey\":\"tenant_viewer\",\"targetScope\":\"tenant\",\"targetRoleCode\":\"tenant_viewer\"}" \
  "$BASE_URL/api/v1/admin/external-identity/zitadel/role-mappings" >/dev/null

curl -fsS -c "$ADMIN_COOKIE" -b "$ADMIN_COOKIE" "$BASE_URL/api/v1/admin/external-identity/zitadel/drift" | rg '"missing_group"|"missing_member"|"missing_role_assignment"' >/dev/null

curl -fsS -c "$ADMIN_COOKIE" -b "$ADMIN_COOKIE" \
  -H "X-CSRF-Token: $csrf" \
  -X POST \
  "$BASE_URL/api/v1/admin/external-identity/zitadel/repair" >"$SYNC_FILE"

if ! rg '"status":"succeeded"' "$SYNC_FILE" >/dev/null; then
  echo "unexpected sync response: $(cat "$SYNC_FILE")" >&2
  exit 1
fi
psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -At -c "SELECT source || ':' || external_id || ':' || status FROM iam_groups WHERE external_id = '$GROUP_ID' AND source = 'zitadel' ORDER BY id DESC LIMIT 1" | rg "^zitadel:$GROUP_ID:active$" >/dev/null
psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -At -c "SELECT count(*) FROM iam_group_members gm JOIN iam_groups g ON g.id = gm.group_id JOIN users u ON u.id = gm.user_id WHERE g.external_id = '$GROUP_ID' AND u.email = '$TARGET_EMAIL' AND gm.deleted_at IS NULL" | rg '^1$' >/dev/null
psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -At -c "SELECT r.code FROM users u JOIN user_roles ur ON ur.user_id = u.id JOIN roles r ON r.id = ur.role_id WHERE u.email = '$TARGET_EMAIL' AND r.code = 'platform_viewer'" | rg '^platform_viewer$' >/dev/null
psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -At -c "SELECT r.code FROM users u JOIN tenant_memberships tm ON tm.user_id = u.id JOIN tenants t ON t.id = tm.tenant_id JOIN roles r ON r.id = tm.role_id WHERE u.email = '$TARGET_EMAIL' AND t.slug = '$TENANT_SLUG' AND tm.source = 'zitadel' AND tm.active = true AND r.code = 'tenant_viewer'" | rg '^tenant_viewer$' >/dev/null
psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -At -c "SELECT count(*) FROM external_role_assignments era JOIN users u ON u.id = era.user_id WHERE u.email = '$TARGET_EMAIL' AND era.external_org_id = '$ORG_ID' AND era.status = 'active'" | rg '^2$' >/dev/null

expect_status 200 -c "$ADMIN_COOKIE" -b "$ADMIN_COOKIE" "$BASE_URL/api/v1/admin/external-identity/zitadel/role-mappings"

echo "zitadel identity sync smoke ok: $BASE_URL"
