#!/usr/bin/env bash
if [ -z "${BASH_VERSION:-}" ]; then
  exec bash "$0" "$@"
fi

set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT_DIR"

START_APP=1
INSTALL_TOOLS=1
BACKEND_STARTED=0
BACKEND_REUSED=0
FRONTEND_STARTED=0
FRONTEND_REUSED=0
SQLC_VERSION="1.31.0"
DEMO_TENANT_SLUG="acme"
DEMO_TENANT_DISPLAY_NAME="Acme"
DEV_SUPERADMIN_EMAIL="superadmin@haohao.local"
DEV_SUPERADMIN_PASSWORD="<generated-dev-superadmin-password>"
DEV_ZITADEL_EMAIL="acme-admin@example.com"
DEV_ZITADEL_PASSWORD="Password1!"
ZITADEL_PROJECT_NAME="HaoHao"
ZITADEL_APP_NAME="haohao-dev"

usage() {
  cat <<'EOF'
Usage: scripts/setup-dev-env.sh [options]

Options:
  --skip-app       Docker services, DB, OpenFGA, SeaweedFS, Zitadel だけ構築し、backend/frontend は起動しない
  --no-install     air / migrate / sqlc / fga / npm dependencies のインストールをスキップする
  -h, --help       このヘルプを表示する
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --skip-app)
      START_APP=0
      shift
      ;;
    --no-install)
      INSTALL_TOOLS=0
      shift
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      echo "Unknown option: $1" >&2
      usage >&2
      exit 2
      ;;
  esac
done

info() {
  printf '\n\033[1;34m==>\033[0m %s\n' "$*"
}

ok() {
  printf '\033[1;32mOK\033[0m %s\n' "$*"
}

warn() {
  printf '\033[1;33mWARN\033[0m %s\n' "$*" >&2
}

fail() {
  printf '\033[1;31mERROR\033[0m %s\n' "$*" >&2
  exit 1
}

require_command() {
  local cmd="$1"
  local hint="${2:-}"
  if ! command -v "$cmd" >/dev/null 2>&1; then
    if [[ -n "$hint" ]]; then
      fail "$cmd が見つかりません。$hint"
    fi
    fail "$cmd が見つかりません。"
  fi
}

go_bin_dir() {
  go env GOPATH 2>/dev/null | awk '{ print $1 "/bin" }'
}

export_go_bin_path() {
  local bin
  bin="$(go_bin_dir)"
  case ":$PATH:" in
    *":$bin:"*) ;;
    *) export PATH="$PATH:$bin" ;;
  esac
}

install_sqlc() {
  local version="$1"
  local os
  local arch
  local archive
  local url
  local tmp_dir
  local bin

  os="$(go env GOOS)"
  arch="$(go env GOARCH)"
  case "$os" in
    darwin|linux|windows) ;;
    *) fail "sqlc ${version} の自動インストールは未対応 OS です: ${os}" ;;
  esac
  case "$arch" in
    amd64|arm64) ;;
    *) fail "sqlc ${version} の自動インストールは未対応 architecture です: ${arch}" ;;
  esac

  archive="sqlc_${version}_${os}_${arch}.tar.gz"
  url="https://github.com/sqlc-dev/sqlc/releases/download/v${version}/${archive}"
  tmp_dir="$(mktemp -d)"
  bin="$(go_bin_dir)"
  mkdir -p "$bin"

  info "sqlc ${version} を公式リリースからインストールします"
  curl -fsSL "$url" -o "$tmp_dir/$archive"
  tar -xzf "$tmp_dir/$archive" -C "$tmp_dir"
  install -m 0755 "$tmp_dir/sqlc" "$bin/sqlc"
  rm -rf "$tmp_dir"
}

sqlc_version_matches() {
  local version="$1"
  command -v sqlc >/dev/null 2>&1 && sqlc version 2>/dev/null | grep -q "v${version}"
}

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

json_get() {
  local expr="$1"
  node -e "
const fs = require('fs')
const data = JSON.parse(fs.readFileSync(0, 'utf8') || '{}')
const value = (${expr})(data)
if (value !== undefined && value !== null) process.stdout.write(String(value))
"
}

json_payload() {
  node -e 'process.stdout.write(JSON.stringify(JSON.parse(process.argv[1])))' "$1"
}

zitadel_api() {
  local token="$1"
  local method="$2"
  local path="$3"
  local body="${4:-}"
  local host="${ZITADEL_DOMAIN:-${CADDY_ZITADEL_HOST:-zitadel.haohao.local}}"
  local port="${PROXY_HTTP_PUBLISHED_PORT:-8081}"
  local url="http://127.0.0.1:${port}${path}"

  if [[ -n "$body" ]]; then
    curl -fsS -X "$method" \
      -H "Host: ${host}" \
      -H "Authorization: Bearer ${token}" \
      -H "Content-Type: application/json" \
      -d "$body" \
      "$url"
  else
    curl -fsS -X "$method" \
      -H "Host: ${host}" \
      -H "Authorization: Bearer ${token}" \
      "$url"
  fi
}

read_zitadel_pat() {
  local container="${ZITADEL_LOGIN_CONTAINER:-zitadel-zitadel-login-1}"
  local path="$1"
  docker exec "$container" sh -c "test -f '$path' && tr -d '\r\n' < '$path'" 2>/dev/null || true
}

ensure_zitadel_oidc_app() {
  local admin_token="$1"
  local haohao_url="${APP_BASE_URL:-http://haohao.local}"
  local zitadel_url="${ZITADEL_ISSUER:-http://zitadel.haohao.local}"
  local project_response
  local project_id
  local app_response
  local app_id
  local client_id
  local client_secret

  info "Zitadel Project / OIDC application を作成または検出します"

  project_response="$(zitadel_api "$admin_token" POST /management/v1/projects/_search '{"query":{"offset":0,"limit":100}}')"
  project_id="$(printf '%s' "$project_response" | json_get "data => (data.result || []).find((item) => item.name === '$ZITADEL_PROJECT_NAME' || item.name === 'Dev')?.id")"
  if [[ -z "$project_id" ]]; then
    project_response="$(zitadel_api "$admin_token" POST /management/v1/projects "$(json_payload "{\"name\":\"$ZITADEL_PROJECT_NAME\"}")")"
    project_id="$(printf '%s' "$project_response" | json_get "data => data.id || data.projectId")"
  fi
  [[ -n "$project_id" ]] || fail "Zitadel project ID を取得できませんでした"

  app_response="$(zitadel_api "$admin_token" POST "/management/v1/projects/${project_id}/apps/_search" '{"query":{"offset":0,"limit":100}}')"
  app_id="$(printf '%s' "$app_response" | json_get "data => (data.result || []).find((item) => item.name === '$ZITADEL_APP_NAME' || item.name === 'dev')?.id")"
  if [[ -z "$app_id" ]]; then
    app_response="$(zitadel_api "$admin_token" POST "/management/v1/projects/${project_id}/apps/oidc" "$(json_payload "{
      \"name\":\"$ZITADEL_APP_NAME\",
      \"redirectUris\":[\"$haohao_url/api/v1/auth/callback\", \"http://127.0.0.1:8080/api/v1/auth/callback\"],
      \"responseTypes\":[\"OIDC_RESPONSE_TYPE_CODE\"],
      \"grantTypes\":[\"OIDC_GRANT_TYPE_AUTHORIZATION_CODE\"],
      \"appType\":\"OIDC_APP_TYPE_WEB\",
      \"authMethodType\":\"OIDC_AUTH_METHOD_TYPE_BASIC\",
      \"postLogoutRedirectUris\":[\"$haohao_url/login\", \"http://127.0.0.1:5173/login\"],
      \"additionalOrigins\":[\"$haohao_url\", \"http://127.0.0.1:8080\", \"http://127.0.0.1:5173\"],
      \"devMode\":true
    }")")"
    app_id="$(printf '%s' "$app_response" | json_get "data => data.appId || data.id")"
    client_id="$(printf '%s' "$app_response" | json_get "data => data.clientId || data.oidcConfig?.clientId")"
    client_secret="$(printf '%s' "$app_response" | json_get "data => data.clientSecret")"
  fi
  [[ -n "$app_id" ]] || fail "Zitadel OIDC application ID を取得できませんでした"

  if [[ -z "${client_id:-}" ]]; then
    app_response="$(zitadel_api "$admin_token" POST "/management/v1/projects/${project_id}/apps/_search" '{"query":{"offset":0,"limit":100}}')"
    client_id="$(printf '%s' "$app_response" | json_get "data => (data.result || []).find((item) => item.id === '$app_id')?.oidcConfig?.clientId")"
  fi
  [[ -n "$client_id" ]] || fail "Zitadel OIDC client ID を取得できませんでした"

  if [[ -z "${client_secret:-}" ]]; then
    app_response="$(zitadel_api "$admin_token" POST "/management/v1/projects/${project_id}/apps/${app_id}/oidc_config/_generate_client_secret")"
    client_secret="$(printf '%s' "$app_response" | json_get "data => data.clientSecret")"
  fi
  [[ -n "$client_secret" ]] || fail "Zitadel OIDC client secret を取得できませんでした"

  set_env_value .env AUTH_MODE zitadel
  set_env_value .env ZITADEL_ISSUER "$zitadel_url"
  set_env_value .env ZITADEL_CLIENT_ID "$client_id"
  set_env_value .env ZITADEL_CLIENT_SECRET "$client_secret"
  set_env_value .env ZITADEL_REDIRECT_URI "$haohao_url/api/v1/auth/callback"
  set_env_value .env ZITADEL_POST_LOGOUT_REDIRECT_URI "$haohao_url/login"
  set_env_value .env ZITADEL_SYNC_PROJECT_ID "$project_id"
  ok "Zitadel OIDC 設定を .env に反映しました"
}

wait_for_url() {
  local url="$1"
  local name="$2"
  local attempts="${3:-60}"
  local i
  for ((i = 1; i <= attempts; i++)); do
    if curl -fsS "$url" >/dev/null 2>&1; then
      ok "$name is ready: $url"
      return 0
    fi
    sleep 1
  done
  fail "$name が起動確認できませんでした: $url"
}

url_ready() {
  local url="$1"
  curl -fsS "$url" >/dev/null 2>&1
}

wait_for_head() {
  local url="$1"
  local name="$2"
  local attempts="${3:-60}"
  local i
  for ((i = 1; i <= attempts; i++)); do
    if curl -fsSI "$url" >/dev/null 2>&1; then
      ok "$name is ready: $url"
      return 0
    fi
    sleep 1
  done
  fail "$name が起動確認できませんでした: $url"
}

head_ready() {
  local url="$1"
  curl -fsSI "$url" >/dev/null 2>&1
}

stop_pid_file() {
  local pid_file="$1"
  local name="$2"
  if [[ ! -f "$pid_file" ]]; then
    return 0
  fi
  local pid
  pid="$(cat "$pid_file")"
  if [[ -n "$pid" ]] && kill -0 "$pid" >/dev/null 2>&1; then
    info "$name を再起動します (pid: $pid)"
    kill "$pid" >/dev/null 2>&1 || true
    sleep 1
  fi
  rm -f "$pid_file"
}

pid_file_running() {
  local pid_file="$1"
  [[ -f "$pid_file" ]] || return 1
  local pid
  pid="$(cat "$pid_file")"
  [[ -n "$pid" ]] && kill -0 "$pid" >/dev/null 2>&1
}

start_background() {
  local name="$1"
  local pid_file="$2"
  local log_file="$3"
  shift 3

  stop_pid_file "$pid_file" "$name"
  info "$name をバックグラウンド起動します"
  mkdir -p "$(dirname "$pid_file")" "$(dirname "$log_file")"
  ( "$@" >"$log_file" 2>&1 & echo $! > "$pid_file" )
  ok "$name started: pid=$(cat "$pid_file"), log=$log_file"
}

info "前提コマンドを確認します"
require_command go "Go 1.26.0 をインストールしてください。"
require_command node "Node.js 22 をインストールしてください。"
require_command npm "Node.js 22 付属の npm を利用してください。"
require_command docker "Docker Desktop を起動・インストールしてください。"
require_command make "GNU Make をインストールしてください。"
require_command curl "curl をインストールしてください。"
require_command jq "jq をインストールしてください。"
export_go_bin_path

if [[ "$INSTALL_TOOLS" == "1" ]]; then
  info "Go 開発ツールを確認・インストールします"
  if ! command -v air >/dev/null 2>&1; then
    go install github.com/air-verse/air@latest
  fi
  if ! command -v migrate >/dev/null 2>&1; then
    go install -tags 'postgres' github.com/golang-migrate/migrate/v4/cmd/migrate@latest
  fi
  if ! sqlc_version_matches "$SQLC_VERSION"; then
    install_sqlc "$SQLC_VERSION"
  fi
  export_go_bin_path

  info "OpenFGA CLI を確認します"
  if ! command -v fga >/dev/null 2>&1; then
    require_command brew "fga CLI を自動インストールするには Homebrew が必要です。手動の場合は https://github.com/openfga/cli を参照してください。"
    brew install openfga/tap/fga
  fi

  info "フロントエンド依存を npm ci で揃えます"
  ( cd frontend && npm ci )
else
  info "--no-install 指定のためインストール処理をスキップします"
  require_command air "air が必要です。--no-install を外すか go install github.com/air-verse/air@latest を実行してください。"
  require_command migrate "migrate が必要です。--no-install を外すか go install -tags 'postgres' github.com/golang-migrate/migrate/v4/cmd/migrate@latest を実行してください。"
  require_command sqlc "sqlc が必要です。--no-install を外すか go install github.com/sqlc-dev/sqlc/cmd/sqlc@v1.31.0 を実行してください。"
  require_command fga "fga CLI が必要です。--no-install を外すか brew install openfga/tap/fga を実行してください。"
fi

info ".env を準備します"
if [[ ! -f .env ]]; then
  cp .env.example .env
  ok ".env を .env.example から作成しました"
else
  ok ".env は既に存在します"
fi

info "Caddy / Zitadel 開発 URL を .env に反映します"
scripts/configure-dev-caddy-env.sh

set -a
# shellcheck disable=SC1091
source .env
set +a

info "Docker 開発サービスを起動します (PostgreSQL / Redis / ClickHouse / OpenFGA / SeaweedFS / Caddy / Zitadel)"
make up

info "DB migration とデモユーザー seed を適用します"
make db-up
make seed-demo-user

info "デモ tenant を作成します"
scripts/create-dev-tenant.sh \
  --slug "$DEMO_TENANT_SLUG" \
  --display-name "$DEMO_TENANT_DISPLAY_NAME"

info "生成物を更新します (sqlc + OpenAPI + frontend SDK)"
make gen

info "OpenFGA store/model を bootstrap します"
openfga_store_id_before="${OPENFGA_STORE_ID:-}"
if [[ -n "$openfga_store_id_before" ]]; then
  openfga_output="$(OPENFGA_STORE_ID="$openfga_store_id_before" make openfga-bootstrap)"
else
  openfga_output="$(make openfga-bootstrap)"
fi
printf '%s\n' "$openfga_output"
openfga_store_id="$(printf '%s\n' "$openfga_output" | awk -F= '$1 == "OPENFGA_STORE_ID" { print $2 }' | tail -n 1)"
openfga_model_id="$(printf '%s\n' "$openfga_output" | awk -F= '$1 == "OPENFGA_AUTHORIZATION_MODEL_ID" { print $2 }' | tail -n 1)"
[[ -n "$openfga_store_id" ]] || fail "OPENFGA_STORE_ID を取得できませんでした"
[[ -n "$openfga_model_id" ]] || fail "OPENFGA_AUTHORIZATION_MODEL_ID を取得できませんでした"
set_env_value .env OPENFGA_ENABLED true
set_env_value .env OPENFGA_STORE_ID "$openfga_store_id"
set_env_value .env OPENFGA_AUTHORIZATION_MODEL_ID "$openfga_model_id"
ok "OpenFGA 設定を .env に反映しました"

info "SeaweedFS に Drive 用 bucket を作成します"
docker exec haohao-seaweedfs sh -lc \
  'printf "s3.bucket.create -name haohao-drive-dev\ns3.bucket.list\n" | weed shell -master=localhost:9333 -filer=localhost:8888' || true
set_env_value .env FILE_STORAGE_DRIVER seaweedfs_s3
set_env_value .env FILE_S3_ENDPOINT http://127.0.0.1:8333
set_env_value .env FILE_S3_REGION us-east-1
set_env_value .env FILE_S3_BUCKET haohao-drive-dev
set_env_value .env FILE_S3_ACCESS_KEY_ID haohao
set_env_value .env FILE_S3_SECRET_ACCESS_KEY haohao-secret
set_env_value .env FILE_S3_FORCE_PATH_STYLE true
ok "SeaweedFS S3 設定を .env に反映しました"

info "Zitadel を起動します"
make zitadel-env
make zitadel-up

zitadel_admin_token="$(read_zitadel_pat /zitadel/bootstrap/admin.pat)"
if [[ -n "$zitadel_admin_token" ]]; then
  set_env_value .env ZITADEL_MANAGEMENT_API_TOKEN "$zitadel_admin_token"
  ok "Zitadel management token を .env に反映しました"
  ensure_zitadel_oidc_app "$zitadel_admin_token"
elif [[ -n "${ZITADEL_CLIENT_ID:-}" && -n "${ZITADEL_CLIENT_SECRET:-}" ]]; then
  warn "Zitadel admin PAT が見つからないため、既存の .env OIDC 設定を利用します。新規環境では admin PAT が自動作成されます。"
else
  fail "Zitadel admin PAT が見つからず、.env に ZITADEL_CLIENT_ID / ZITADEL_CLIENT_SECRET もありません。新しい環境では dev/zitadel/docker-compose.yml 更新後の Zitadel volume で scripts/setup-dev-env.sh を実行してください。"
fi

info "Zitadel superadmin を作成します"
scripts/create-dev-superadmin.sh \
  --email "$DEV_SUPERADMIN_EMAIL" \
  --password "$DEV_SUPERADMIN_PASSWORD" \
  --tenant "$DEMO_TENANT_SLUG" \
  --tenant-display-name "$DEMO_TENANT_DISPLAY_NAME" \
  --display-name "HaoHao Superadmin"

info "Zitadel 開発ログインユーザーを作成します"
scripts/create-dev-zitadel-user.sh \
  --email "$DEV_ZITADEL_EMAIL" \
  --password "$DEV_ZITADEL_PASSWORD" \
  --tenant "$DEMO_TENANT_SLUG" \
  --role tenant_admin \
  --display-name "Acme Admin"

if [[ "$START_APP" == "1" ]]; then
  info "HaoHao backend/frontend を起動します"
  mkdir -p .dev/logs .dev/pids
  if url_ready "http://127.0.0.1:8080/readyz"; then
    if pid_file_running ".dev/pids/backend.pid"; then
      info "既存の管理下 backend を .env 更新後の状態で再起動します"
      start_background "backend" ".dev/pids/backend.pid" ".dev/logs/backend.log" env "PATH=$PATH" make backend-dev
      wait_for_url "http://127.0.0.1:8080/readyz" "HaoHao backend"
      BACKEND_STARTED=1
    else
      warn "HaoHao backend は管理外プロセスとして既に起動しています: http://127.0.0.1:8080"
      warn "今回更新した .env が反映されていない可能性があります。sanity check が失敗する場合は管理外 backend を停止してください。"
      BACKEND_REUSED=1
    fi
  else
    start_background "backend" ".dev/pids/backend.pid" ".dev/logs/backend.log" env "PATH=$PATH" make backend-dev
    wait_for_url "http://127.0.0.1:8080/readyz" "HaoHao backend"
    BACKEND_STARTED=1
  fi

  if head_ready "http://127.0.0.1:5173/"; then
    ok "HaoHao frontend は既に起動しています: http://127.0.0.1:5173/"
    FRONTEND_REUSED=1
  else
    start_background "frontend" ".dev/pids/frontend.pid" ".dev/logs/frontend.log" make frontend-dev
    wait_for_head "http://127.0.0.1:5173/" "HaoHao frontend"
    FRONTEND_STARTED=1
  fi
else
  info "--skip-app 指定のため backend/frontend 起動をスキップします"
fi

info "追加サービスの疎通確認を行います"
auth_settings="$(curl -fsS "http://127.0.0.1:8080/api/v1/auth/settings")"
auth_mode="$(printf '%s' "$auth_settings" | jq -r '.mode // .authMode // empty')"
if [[ "$auth_mode" != "zitadel" ]]; then
  fail "backend auth mode が zitadel ではありません: ${auth_settings}。管理外 backend が古い .env で起動している可能性があります。make backend-stop または対象プロセスを停止して setup を再実行してください。"
fi
ok "HaoHao auth mode: zitadel"
curl -fsS "http://127.0.0.1:8088/healthz" >/dev/null
ok "OpenFGA health: http://127.0.0.1:8088/healthz"
curl -fsS "http://127.0.0.1:9333/cluster/status?pretty=y" >/dev/null
ok "SeaweedFS master: http://127.0.0.1:9333"
curl -fsSI "http://127.0.0.1:8888/" >/dev/null
ok "SeaweedFS filer: http://127.0.0.1:8888"
set -a
# shellcheck disable=SC1091
source dev/zitadel/.env
set +a
zitadel_discovery_host="${ZITADEL_DOMAIN:-zitadel.haohao.local}"
zitadel_discovery_port="${PROXY_HTTP_PUBLISHED_PORT:-8081}"
curl -fsS -H "Host: ${zitadel_discovery_host}" "http://127.0.0.1:${zitadel_discovery_port}/.well-known/openid-configuration" >/dev/null
ok "Zitadel discovery: http://${zitadel_discovery_host}/.well-known/openid-configuration"
tenant_count="$(docker compose exec -T postgres psql -U haohao -d haohao -Atc "SELECT count(*) FROM tenants WHERE slug = '${DEMO_TENANT_SLUG}' AND active")"
if [[ "$tenant_count" != "1" ]]; then
  fail "デモ tenant ${DEMO_TENANT_SLUG} が active ではありません"
fi
ok "Demo tenant exists: ${DEMO_TENANT_SLUG}"

cat <<EOF

================================================================
HaoHao 開発環境構築が完了しました
================================================================

App:
  Frontend:  http://127.0.0.1:5173/
  Backend:   http://127.0.0.1:8080
  Readiness: http://127.0.0.1:8080/readyz

HaoHao local login:
  email:    demo@example.com
  password: changeme123

HaoHao Zitadel login:
  email:    $DEV_ZITADEL_EMAIL
  password: $DEV_ZITADEL_PASSWORD

HaoHao superadmin login:
  email:    $DEV_SUPERADMIN_EMAIL
  password: $DEV_SUPERADMIN_PASSWORD

OpenFGA:
  API / Playground: http://127.0.0.1:8088
  OPENFGA_STORE_ID=$openfga_store_id
  OPENFGA_AUTHORIZATION_MODEL_ID=$openfga_model_id

SeaweedFS:
  Master UI:   http://127.0.0.1:9333
  Filer UI:    http://127.0.0.1:8888
  S3 endpoint: http://127.0.0.1:8333
  S3 bucket:   haohao-drive-dev
  S3 access:   haohao / haohao-secret

Zitadel:
  Issuer:    http://zitadel.haohao.local
  Console:   http://zitadel.haohao.local/ui/console?login_hint=zitadel-admin@zitadel.localhost
  Admin PW:  Password1!

Logs and PIDs:
EOF

if [[ "$START_APP" == "1" ]]; then
  if [[ "$BACKEND_STARTED" == "1" ]]; then
    cat <<'EOF'
  Backend log:  .dev/logs/backend.log
  Backend pid:  .dev/pids/backend.pid
EOF
  elif [[ "$BACKEND_REUSED" == "1" ]]; then
    cat <<'EOF'
  Backend: 既存プロセスを利用しています。今回更新した .env を反映するには backend を再起動してください。
EOF
  fi

  if [[ "$FRONTEND_STARTED" == "1" ]]; then
    cat <<'EOF'
  Frontend log: .dev/logs/frontend.log
  Frontend pid: .dev/pids/frontend.pid
EOF
  elif [[ "$FRONTEND_REUSED" == "1" ]]; then
    cat <<'EOF'
  Frontend: 既存プロセスを利用しています。
EOF
  fi

  if [[ "$BACKEND_STARTED" == "1" || "$FRONTEND_STARTED" == "1" ]]; then
    cat <<'EOF'
Stop app servers:
  test -f .dev/pids/backend.pid && kill $(cat .dev/pids/backend.pid)
  test -f .dev/pids/frontend.pid && kill $(cat .dev/pids/frontend.pid)
EOF
  fi
else
  cat <<'EOF'
  backend/frontend は --skip-app により起動していません。
  起動する場合:
    make backend-dev
    make frontend-dev
EOF
fi

cat <<'EOF'
Stop Docker services:
  make down
  make zitadel-down

EOF
