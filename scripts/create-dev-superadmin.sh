#!/usr/bin/env bash
if [ -z "${BASH_VERSION:-}" ]; then
  exec bash "$0" "$@"
fi

set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT_DIR"

EMAIL="superadmin@haohao.local"
PASSWORD="${DEV_SUPERADMIN_PASSWORD:-}"
DISPLAY_NAME="HaoHao Superadmin"
TENANT_SLUG="acme"
TENANT_DISPLAY_NAME="Acme"
DEV_CREDENTIALS_FILE=".dev/credentials.env"

usage() {
  cat <<'USAGE'
Usage: scripts/create-dev-superadmin.sh [options]

Creates or updates a development Zitadel-backed platform superadmin.
The user also receives tenant_admin on the selected development tenant so the UI
has an active tenant immediately after login.

Options:
  --email EMAIL               Superadmin email. Defaults to superadmin@haohao.local.
  --password PASSWORD         Superadmin password. Defaults to DEV_SUPERADMIN_PASSWORD or .dev/credentials.env.
  --display-name NAME         Display name. Defaults to "HaoHao Superadmin".
  --tenant SLUG               Tenant slug for default tenant_admin membership. Defaults to "acme".
  --tenant-display-name NAME  Tenant display name when creating it. Defaults to "Acme".
  -h, --help                  Show this help.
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
    --display-name)
      DISPLAY_NAME="${2:-}"
      shift 2
      ;;
    --tenant)
      TENANT_SLUG="${2:-}"
      shift 2
      ;;
    --tenant-display-name)
      TENANT_DISPLAY_NAME="${2:-}"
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

require_command psql

[[ -f .env ]] || fail ".env is missing"
set -a
# shellcheck disable=SC1091
source .env
set +a
PASSWORD="${PASSWORD:-${DEV_SUPERADMIN_PASSWORD:-}}"

if [[ -z "$PASSWORD" && -f "$DEV_CREDENTIALS_FILE" ]]; then
  set -a
  # shellcheck disable=SC1090
  source "$DEV_CREDENTIALS_FILE"
  set +a
  PASSWORD="${DEV_SUPERADMIN_PASSWORD:-}"
fi

[[ -n "${DATABASE_URL:-}" ]] || fail "DATABASE_URL is missing from .env"

EMAIL="$(printf '%s' "$EMAIL" | tr '[:upper:]' '[:lower:]' | xargs)"
DISPLAY_NAME="$(printf '%s' "$DISPLAY_NAME" | xargs)"
TENANT_SLUG="$(printf '%s' "$TENANT_SLUG" | tr '[:upper:]' '[:lower:]' | xargs)"
TENANT_DISPLAY_NAME="$(printf '%s' "$TENANT_DISPLAY_NAME" | xargs)"
[[ -n "$EMAIL" ]] || fail "--email is required"
[[ "$EMAIL" == *"@"* ]] || fail "--email must look like an email address"
[[ -n "$PASSWORD" ]] || fail "--password is required. Run scripts/setup-dev-env.sh first or pass --password / DEV_SUPERADMIN_PASSWORD."
[[ -n "$DISPLAY_NAME" ]] || fail "--display-name is required"
[[ -n "$TENANT_SLUG" ]] || fail "--tenant is required"
[[ -n "$TENANT_DISPLAY_NAME" ]] || fail "--tenant-display-name is required"

info "Ensuring superadmin tenant exists: $TENANT_SLUG"
scripts/create-dev-tenant.sh --slug "$TENANT_SLUG" --display-name "$TENANT_DISPLAY_NAME"

info "Ensuring Zitadel-backed superadmin user: $EMAIL"
scripts/create-dev-zitadel-user.sh \
  --email "$EMAIL" \
  --password "$PASSWORD" \
  --tenant "$TENANT_SLUG" \
  --role tenant_admin \
  --display-name "$DISPLAY_NAME" \
  --given-name HaoHao \
  --family-name Superadmin

info "Granting platform_system_superadmin: $EMAIL"
psql_query "
WITH ensure_role AS (
  INSERT INTO roles (code)
  VALUES ('platform_system_superadmin')
  ON CONFLICT (code) DO NOTHING
  RETURNING id
),
target_user AS (
  SELECT id
  FROM users
  WHERE email = :'email'
  LIMIT 1
),
target_role AS (
  SELECT id
  FROM roles
  WHERE code = 'platform_system_superadmin'
  LIMIT 1
)
INSERT INTO user_roles (user_id, role_id)
SELECT target_user.id, target_role.id
FROM target_user, target_role
ON CONFLICT (user_id, role_id) DO NOTHING
RETURNING user_id, role_id;
" -v email="$EMAIL"

cat <<EOF

Created or updated development superadmin:
  email:        $EMAIL
  display name: $DISPLAY_NAME
  password:     $PASSWORD
  tenant:       $TENANT_SLUG
  platform role: platform_system_superadmin
EOF
