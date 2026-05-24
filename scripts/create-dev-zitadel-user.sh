#!/usr/bin/env bash
if [ -z "${BASH_VERSION:-}" ]; then
  exec bash "$0" "$@"
fi

set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT_DIR"

EMAIL=""
DISPLAY_NAME=""
GIVEN_NAME=""
FAMILY_NAME="User"
TENANT_SLUG="acme"
ROLE_CODE="tenant_admin"
PASSWORD=""
LOCAL_PASSWORD=""
ZITADEL_PASSWORD=""
LANGUAGE="ja"
PROVIDER="zitadel"
ZITADEL_LOGIN_CONTAINER="${ZITADEL_LOGIN_CONTAINER:-zitadel-zitadel-login-1}"
ZITADEL_API_URL="${ZITADEL_API_URL:-http://zitadel-api:8080}"

usage() {
  cat <<'USAGE'
Usage: scripts/create-dev-zitadel-user.sh --email EMAIL --password PASSWORD [options]

Creates or updates a development user in both:
  - local HaoHao PostgreSQL users / tenant_memberships / user_identities
  - local Zitadel Human User

Options:
  --email EMAIL                 User email and Zitadel username. Required.
  --password PASSWORD           Default password for both local DB and Zitadel. Required unless both specific passwords are set.
  --local-password PASSWORD     Local HaoHao password. Defaults to --password.
  --zitadel-password PASSWORD   Zitadel password. Defaults to --password.
  --display-name NAME           Display name. Defaults to the email local-part.
  --given-name NAME             Zitadel given name. Defaults to display name's first word.
  --family-name NAME            Zitadel family name. Defaults to "User".
  --tenant SLUG                 Tenant slug to grant. Defaults to "acme".
  --role CODE                   Role code to grant. Defaults to "tenant_admin".
  --language CODE               Zitadel preferred language. Defaults to "ja".
  -h, --help                    Show this help.

Example:
  scripts/create-dev-zitadel-user.sh \
    --email acme-admin@example.com \
    --password Password1! \
    --tenant acme \
    --role tenant_admin \
    --display-name "Acme Admin"
USAGE
}

fail() {
  printf 'ERROR: %s\n' "$*" >&2
  exit 1
}

info() {
  printf '==> %s\n' "$*"
}

require_command() {
  command -v "$1" >/dev/null 2>&1 || fail "$1 is required"
}

json_string() {
  node -e 'process.stdout.write(JSON.stringify(process.argv[1] ?? ""))' "$1"
}

json_payload_create_human() {
  node -e '
const [email, password, givenName, familyName, displayName, language] = process.argv.slice(1)
process.stdout.write(JSON.stringify({
  username: email,
  profile: {
    givenName,
    familyName,
    displayName,
    preferredLanguage: language,
  },
  email: {
    email,
    isVerified: true,
  },
  password: {
    password,
    changeRequired: false,
  },
}))
' "$EMAIL" "$ZITADEL_PASSWORD" "$GIVEN_NAME" "$FAMILY_NAME" "$DISPLAY_NAME" "$LANGUAGE"
}

json_payload_set_password() {
  node -e '
const [password] = process.argv.slice(1)
process.stdout.write(JSON.stringify({
  password,
  noChangeRequired: true,
}))
' "$ZITADEL_PASSWORD"
}

extract_user_id_for_email() {
  node -e '
const fs = require("fs")
const email = (process.argv[1] || "").toLowerCase()
const input = fs.readFileSync(0, "utf8").trim()
if (!input) process.exit(0)
const data = JSON.parse(input)
const user = (data.result || []).find((item) => {
  const username = String(item.username || "").toLowerCase()
  const preferred = String(item.preferredLoginName || "").toLowerCase()
  const loginNames = (item.loginNames || []).map((value) => String(value).toLowerCase())
  const humanEmail = String(item.human?.email?.email || "").toLowerCase()
  return username === email || preferred === email || humanEmail === email || loginNames.includes(email)
})
if (user?.userId) process.stdout.write(user.userId)
' "$1"
}

extract_created_user_id() {
  node -e '
const fs = require("fs")
const input = fs.readFileSync(0, "utf8").trim()
if (!input) process.exit(0)
const data = JSON.parse(input)
if (data.userId) process.stdout.write(data.userId)
'
}

zitadel_api_post() {
  local path="$1"
  local payload="$2"

  docker exec \
    -e PAYLOAD="$payload" \
    -e ZITADEL_MANAGEMENT_API_TOKEN="${ZITADEL_MANAGEMENT_API_TOKEN:-}" \
    -e ZITADEL_PUBLIC_HOST="$ZITADEL_PUBLIC_HOST" \
    -e ZITADEL_API_URL="$ZITADEL_API_URL" \
    "$ZITADEL_LOGIN_CONTAINER" \
    sh -c '
      set -eu
      if [ -n "${ZITADEL_MANAGEMENT_API_TOKEN:-}" ]; then
        token="${ZITADEL_MANAGEMENT_API_TOKEN}"
      elif [ -f /zitadel/bootstrap/admin.pat ]; then
        token="$(tr -d "\r\n" < /zitadel/bootstrap/admin.pat)"
      else
        token="$(tr -d "\r\n" < /zitadel/bootstrap/login-client.pat)"
      fi
      wget -qO- \
        --header="Host: ${ZITADEL_PUBLIC_HOST}" \
        --header="X-Forwarded-Proto: http" \
        --header="Authorization: Bearer ${token}" \
        --header="Content-Type: application/json" \
        --post-data="${PAYLOAD}" \
        "${ZITADEL_API_URL}${1}"
    ' sh "$path"
}

find_zitadel_user_id() {
  local query
  local response
  query='{"query":{"offset":0,"limit":500}}'
  response="$(zitadel_api_post "/v2/users" "$query")"
  printf '%s' "$response" | extract_user_id_for_email "$EMAIL"
}

create_or_find_zitadel_user() {
  local existing
  local payload
  local response
  local user_id

  existing="$(find_zitadel_user_id)"
  if [[ -n "$existing" ]]; then
    set_zitadel_password "$existing"
    printf '%s' "$existing"
    return
  fi

  payload="$(json_payload_create_human)"
  if response="$(zitadel_api_post "/v2/users/human" "$payload" 2>&1)"; then
    user_id="$(printf '%s' "$response" | extract_created_user_id)"
    [[ -n "$user_id" ]] || fail "Zitadel user was created but userId was not returned"
    set_zitadel_password "$user_id"
    printf '%s' "$user_id"
    return
  fi

  if grep -q "409 Conflict" <<<"$response"; then
    existing="$(find_zitadel_user_id)"
    [[ -n "$existing" ]] || fail "Zitadel user already exists but could not be found: $EMAIL"
    set_zitadel_password "$existing"
    printf '%s' "$existing"
    return
  fi

  printf '%s\n' "$response" >&2
  fail "failed to create Zitadel user"
}

set_zitadel_password() {
  local user_id="$1"
  local payload
  local response

  payload="$(json_payload_set_password)"
  if ! response="$(zitadel_api_post "/management/v1/users/${user_id}/password" "$payload" 2>&1)"; then
    printf '%s\n' "$response" >&2
    fail "failed to set Zitadel user password"
  fi
}

psql_cmd() {
  psql "$DATABASE_URL" -v ON_ERROR_STOP=1 "$@"
}

psql_query() {
  local sql="$1"
  shift
  printf '%s\n' "$sql" | psql "$DATABASE_URL" -v ON_ERROR_STOP=1 "$@"
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --email)
      EMAIL="${2:-}"
      shift 2
      ;;
    --password)
      PASSWORD="${2:-}"
      shift 2
      ;;
    --local-password)
      LOCAL_PASSWORD="${2:-}"
      shift 2
      ;;
    --zitadel-password)
      ZITADEL_PASSWORD="${2:-}"
      shift 2
      ;;
    --display-name)
      DISPLAY_NAME="${2:-}"
      shift 2
      ;;
    --given-name)
      GIVEN_NAME="${2:-}"
      shift 2
      ;;
    --family-name)
      FAMILY_NAME="${2:-}"
      shift 2
      ;;
    --tenant)
      TENANT_SLUG="${2:-}"
      shift 2
      ;;
    --role)
      ROLE_CODE="${2:-}"
      shift 2
      ;;
    --language)
      LANGUAGE="${2:-}"
      shift 2
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      fail "unknown option: $1"
      ;;
  esac
done

require_command docker
require_command node
require_command psql

[[ -f .env ]] || fail ".env is missing"
set -a
# shellcheck disable=SC1091
source .env
if [[ -f dev/zitadel/.env ]]; then
  # shellcheck disable=SC1091
  source dev/zitadel/.env
fi
set +a

EMAIL="$(printf '%s' "$EMAIL" | tr '[:upper:]' '[:lower:]' | xargs)"
[[ -n "$EMAIL" ]] || fail "--email is required"
[[ "$EMAIL" == *"@"* ]] || fail "--email must look like an email address"

LOCAL_PASSWORD="${LOCAL_PASSWORD:-$PASSWORD}"
ZITADEL_PASSWORD="${ZITADEL_PASSWORD:-$PASSWORD}"
[[ -n "$LOCAL_PASSWORD" ]] || fail "--password or --local-password is required"
[[ -n "$ZITADEL_PASSWORD" ]] || fail "--password or --zitadel-password is required"
[[ -n "${DATABASE_URL:-}" ]] || fail "DATABASE_URL is missing from .env"

if [[ -z "$DISPLAY_NAME" ]]; then
  DISPLAY_NAME="${EMAIL%@*}"
fi
if [[ -z "$GIVEN_NAME" ]]; then
  GIVEN_NAME="${DISPLAY_NAME%% *}"
fi
[[ -n "$GIVEN_NAME" ]] || GIVEN_NAME="$DISPLAY_NAME"

ZITADEL_PUBLIC_HOST="${ZITADEL_DOMAIN:-${CADDY_ZITADEL_HOST:-zitadel.haohao.local}}"

docker inspect "$ZITADEL_LOGIN_CONTAINER" >/dev/null 2>&1 || fail "Zitadel login container is not running: $ZITADEL_LOGIN_CONTAINER"

TENANT_ID="$(psql_query "select id from tenants where slug = :'tenant_slug' limit 1;" -At -v tenant_slug="$TENANT_SLUG")"
[[ -n "$TENANT_ID" ]] || fail "tenant not found: $TENANT_SLUG"

ROLE_ID="$(psql_query "select id from roles where code = :'role_code' limit 1;" -At -v role_code="$ROLE_CODE")"
[[ -n "$ROLE_ID" ]] || fail "role not found: $ROLE_CODE"

info "Ensuring Zitadel human user: $EMAIL"
ZITADEL_USER_ID="$(create_or_find_zitadel_user)"
[[ -n "$ZITADEL_USER_ID" ]] || fail "Zitadel user id is empty"

info "Upserting local HaoHao user and tenant membership"
psql_query "
WITH upsert_user AS (
  INSERT INTO users (email, display_name, password_hash, default_tenant_id)
  VALUES (:'email', :'display_name', crypt(:'local_password', gen_salt('bf')), :'tenant_id'::bigint)
  ON CONFLICT (email) DO UPDATE
  SET display_name = EXCLUDED.display_name,
      password_hash = EXCLUDED.password_hash,
      default_tenant_id = EXCLUDED.default_tenant_id,
      deactivated_at = NULL,
      updated_at = now()
  RETURNING id, email, display_name, default_tenant_id
),
upsert_membership AS (
  INSERT INTO tenant_memberships (user_id, tenant_id, role_id, source, active)
  SELECT id, :'tenant_id'::bigint, :'role_id'::bigint, 'zitadel', true
  FROM upsert_user
  ON CONFLICT (user_id, tenant_id, role_id, source) DO UPDATE
  SET active = true,
      updated_at = now()
  RETURNING user_id, tenant_id, role_id, source, active
),
upsert_identity AS (
  INSERT INTO user_identities (user_id, provider, subject, email, email_verified)
  SELECT id, :'provider', :'subject', :'email', true
  FROM upsert_user
  ON CONFLICT (provider, subject) DO UPDATE
  SET user_id = EXCLUDED.user_id,
      email = EXCLUDED.email,
      email_verified = EXCLUDED.email_verified,
      updated_at = now()
  RETURNING user_id, provider, subject, email, email_verified
)
SELECT
  u.id,
  u.email,
  u.display_name,
  t.slug AS default_tenant,
  r.code AS role_code,
  ui.provider,
  ui.subject
FROM upsert_user u
JOIN tenants t ON t.id = u.default_tenant_id
JOIN upsert_membership tm ON tm.user_id = u.id
JOIN roles r ON r.id = tm.role_id
JOIN upsert_identity ui ON ui.user_id = u.id;
" \
  -v email="$EMAIL" \
  -v display_name="$DISPLAY_NAME" \
  -v local_password="$LOCAL_PASSWORD" \
  -v tenant_id="$TENANT_ID" \
  -v role_id="$ROLE_ID" \
  -v provider="$PROVIDER" \
  -v subject="$ZITADEL_USER_ID"

cat <<EOF

Created or updated development user:
  email:          $EMAIL
  display name:   $DISPLAY_NAME
  tenant:         $TENANT_SLUG
  role:           $ROLE_CODE
  Zitadel userId: $ZITADEL_USER_ID

Login with Zitadel:
  username: $EMAIL
  password: <the password you provided>
EOF
