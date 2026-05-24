#!/usr/bin/env bash
if [ -z "${BASH_VERSION:-}" ]; then
  exec bash "$0" "$@"
fi

set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT_DIR"

TENANT_SLUG="acme"
TENANT_DISPLAY_NAME="Acme"

usage() {
  cat <<'USAGE'
Usage: scripts/create-dev-tenant.sh [options]

Creates or updates a development tenant and baseline IAM roles.

Options:
  --slug SLUG                 Tenant slug. Defaults to "acme".
  --display-name NAME         Tenant display name. Defaults to "Acme".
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

while [[ $# -gt 0 ]]; do
  case "$1" in
    --slug)
      TENANT_SLUG="${2:-}"
      shift 2
      ;;
    --display-name)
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

[[ -n "${DATABASE_URL:-}" ]] || fail "DATABASE_URL is missing from .env"

TENANT_SLUG="$(printf '%s' "$TENANT_SLUG" | tr '[:upper:]' '[:lower:]' | xargs)"
TENANT_DISPLAY_NAME="$(printf '%s' "$TENANT_DISPLAY_NAME" | xargs)"
[[ -n "$TENANT_SLUG" ]] || fail "--slug is required"
[[ -n "$TENANT_DISPLAY_NAME" ]] || fail "--display-name is required"

info "Ensuring development tenant: $TENANT_SLUG"
psql "$DATABASE_URL" -v ON_ERROR_STOP=1 \
  -v tenant_slug="$TENANT_SLUG" \
  -v tenant_display_name="$TENANT_DISPLAY_NAME" <<'SQL'
INSERT INTO roles (code)
VALUES
  ('platform_system_superadmin'),
  ('platform_system_admin'),
  ('platform_user'),
  ('platform_viewer'),
  ('platform_contractor'),
  ('tenant_admin'),
  ('tenant_user'),
  ('tenant_viewer'),
  ('tenant_contractor')
ON CONFLICT (code) DO NOTHING;

INSERT INTO tenants (slug, display_name, active)
VALUES (:'tenant_slug', :'tenant_display_name', true)
ON CONFLICT (slug) DO UPDATE
SET display_name = EXCLUDED.display_name,
    active = true,
    updated_at = now()
RETURNING id, slug, display_name, active;
SQL

