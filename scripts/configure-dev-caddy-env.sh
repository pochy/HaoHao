#!/usr/bin/env bash
if [ -z "${BASH_VERSION:-}" ]; then
  exec bash "$0" "$@"
fi

set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT_DIR"

HAOHAO_HOST="${CADDY_HAOHAO_HOST:-haohao.local}"
ZITADEL_HOST="${CADDY_ZITADEL_HOST:-zitadel.haohao.local}"
POSTGRES_HOST="${CADDY_POSTGRES_HOST:-postgres.haohao.local}"
REDIS_HOST="${CADDY_REDIS_HOST:-redis.haohao.local}"
MAILPIT_HOST="${CADDY_MAILPIT_HOST:-mailpit.haohao.local}"
CLICKHOUSE_HOST="${CADDY_CLICKHOUSE_HOST:-clickhouse.haohao.local}"
SEAWEEDFS_MASTER_HOST="${CADDY_SEAWEEDFS_MASTER_HOST:-seaweedfs.haohao.local}"
SEAWEEDFS_FILER_HOST="${CADDY_SEAWEEDFS_FILER_HOST:-seaweedfs-filer.haohao.local}"
CADDY_HTTP_PORT="${CADDY_HTTP_PORT:-80}"
ZITADEL_LOGIN_CONTAINER="${ZITADEL_LOGIN_CONTAINER:-zitadel-zitadel-login-1}"

usage() {
  cat <<'USAGE'
Usage: scripts/configure-dev-caddy-env.sh

Configures local .env files for the Caddy development reverse proxy.
Override hosts with CADDY_*_HOST variables or CADDY_HTTP_PORT.
USAGE
}

if [[ "${1:-}" == "-h" || "${1:-}" == "--help" ]]; then
  usage
  exit 0
fi

set_env_value() {
  local file="$1"
  local key="$2"
  local value="$3"
  KEY="$key" VALUE="$value" perl -0pi -e '
    my $key = $ENV{KEY};
    my $value = $ENV{VALUE};
    if (!s/^\Q$key\E=.*$/$key=$value/m) {
      $_ .= "\n" if length($_) && $_ !~ /\n\z/;
      $_ .= "$key=$value\n";
    }
  ' "$file"
}

url_for_host() {
  local host="$1"
  if [[ "$CADDY_HTTP_PORT" == "80" ]]; then
    printf 'http://%s' "$host"
  else
    printf 'http://%s:%s' "$host" "$CADDY_HTTP_PORT"
  fi
}

test -f .env || cp .env.example .env
test -f dev/zitadel/.env || cp dev/zitadel/.env.example dev/zitadel/.env

HAOHAO_URL="$(url_for_host "$HAOHAO_HOST")"
ZITADEL_URL="$(url_for_host "$ZITADEL_HOST")"

set_env_value .env APP_BASE_URL "$HAOHAO_URL"
set_env_value .env FRONTEND_BASE_URL "$HAOHAO_URL"
set_env_value .env ZITADEL_ISSUER "$ZITADEL_URL"
set_env_value .env ZITADEL_REDIRECT_URI "$HAOHAO_URL/api/v1/auth/callback"
set_env_value .env ZITADEL_POST_LOGOUT_REDIRECT_URI "$HAOHAO_URL/login"
set_env_value .env ZITADEL_INVITE_DELIVERY_MODE return_code
set_env_value .env CADDY_HTTP_PORT "$CADDY_HTTP_PORT"
set_env_value .env CADDY_HAOHAO_HOST "$HAOHAO_HOST"
set_env_value .env CADDY_ZITADEL_HOST "$ZITADEL_HOST"
set_env_value .env CADDY_POSTGRES_HOST "$POSTGRES_HOST"
set_env_value .env CADDY_REDIS_HOST "$REDIS_HOST"
set_env_value .env CADDY_MAILPIT_HOST "$MAILPIT_HOST"
set_env_value .env CADDY_CLICKHOUSE_HOST "$CLICKHOUSE_HOST"
set_env_value .env CADDY_SEAWEEDFS_MASTER_HOST "$SEAWEEDFS_MASTER_HOST"
set_env_value .env CADDY_SEAWEEDFS_FILER_HOST "$SEAWEEDFS_FILER_HOST"

set_env_value dev/zitadel/.env ZITADEL_DOMAIN "$ZITADEL_HOST"
set_env_value dev/zitadel/.env ZITADEL_EXTERNALPORT "$CADDY_HTTP_PORT"
set_env_value dev/zitadel/.env ZITADEL_EXTERNALSECURE false
set_env_value dev/zitadel/.env ZITADEL_PUBLIC_SCHEME http
set_env_value dev/zitadel/.env ZITADEL_DEFAULT_REDIRECT_URI "$HAOHAO_URL/api/v1/auth/callback"

if command -v docker >/dev/null 2>&1 && docker inspect "$ZITADEL_LOGIN_CONTAINER" >/dev/null 2>&1; then
  token="$(docker exec "$ZITADEL_LOGIN_CONTAINER" sh -c 'if [ -f /zitadel/bootstrap/admin.pat ]; then tr -d "\r\n" < /zitadel/bootstrap/admin.pat; else tr -d "\r\n" < /zitadel/bootstrap/login-client.pat; fi' 2>/dev/null || true)"
  if [[ -n "$token" ]]; then
    set_env_value .env ZITADEL_MANAGEMENT_API_TOKEN "$token"
  fi
fi

cat <<EOF
Configured Caddy development URLs:
  HaoHao:             $HAOHAO_URL
  Zitadel:            $ZITADEL_URL
  Postgres UI:        $(url_for_host "$POSTGRES_HOST")
  Redis UI:           $(url_for_host "$REDIS_HOST")
  Mailpit UI:         $(url_for_host "$MAILPIT_HOST")
  ClickHouse HTTP:    $(url_for_host "$CLICKHOUSE_HOST")
  SeaweedFS Master:   $(url_for_host "$SEAWEEDFS_MASTER_HOST")
  SeaweedFS Filer:    $(url_for_host "$SEAWEEDFS_FILER_HOST")

Add this hosts entry on this machine and any client PC:
  <dev-machine-ip> $HAOHAO_HOST $ZITADEL_HOST $POSTGRES_HOST $REDIS_HOST $MAILPIT_HOST $CLICKHOUSE_HOST $SEAWEEDFS_MASTER_HOST $SEAWEEDFS_FILER_HOST

Then run:
  make up
  make backend-dev
  make frontend-dev
EOF
