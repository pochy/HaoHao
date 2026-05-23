#!/usr/bin/env bash
set -euo pipefail

if [[ -f .env ]]; then
  set -a
  # shellcheck disable=SC1091
  source .env
  set +a
fi

BASE_URL="${BASE_URL:-http://127.0.0.1:8080}"
SCIM_TOKEN="${SCIM_TOKEN:?SCIM_TOKEN is required for smoke-scim-groups}"
DATABASE_URL="${DATABASE_URL:?DATABASE_URL is required for smoke-scim-groups setup}"
RUN_ID="scim-groups-smoke-$(date +%s)-$$"
SCIM_BASE_PATH="${SCIM_BASE_PATH:-/api/scim/v2}"

BODY_FILE="$(mktemp)"
USER1_FILE="$(mktemp)"
USER2_FILE="$(mktemp)"
GROUP_FILE="$(mktemp)"
trap 'rm -f "$BODY_FILE" "$USER1_FILE" "$USER2_FILE" "$GROUP_FILE"' EXIT

command -v curl >/dev/null
command -v psql >/dev/null
command -v rg >/dev/null

scim_url() {
  printf '%s%s' "$BASE_URL" "$SCIM_BASE_PATH$1"
}

extract_json_string() {
  local key="$1"
  sed -n "s/.*\"$key\":\"\\([^\"]*\\)\".*/\\1/p"
}

curl_scim() {
  curl -fsS \
    -H "Authorization: Bearer $SCIM_TOKEN" \
    -H 'Content-Type: application/scim+json' \
    "$@"
}

expect_status() {
  local expected="$1"
  shift
  local status
  status="$(curl -sS -o "$BODY_FILE" -w '%{http_code}' \
    -H "Authorization: Bearer $SCIM_TOKEN" \
    -H 'Content-Type: application/scim+json' \
    "$@")"
  if [[ "$status" != "$expected" ]]; then
    echo "expected HTTP $expected but got $status: $(cat "$BODY_FILE")" >&2
    exit 1
  fi
}

curl_scim -X POST \
  -d "{\"externalId\":\"$RUN_ID-user-1\",\"userName\":\"$RUN_ID-user-1@example.com\",\"displayName\":\"SCIM Group Smoke User 1\",\"active\":true}" \
  "$(scim_url /Users)" >"$USER1_FILE"
user1_public_id="$(extract_json_string id <"$USER1_FILE" | head -n 1)"

curl_scim -X POST \
  -d "{\"externalId\":\"$RUN_ID-user-2\",\"userName\":\"$RUN_ID-user-2@example.com\",\"displayName\":\"SCIM Group Smoke User 2\",\"active\":true}" \
  "$(scim_url /Users)" >"$USER2_FILE"
user2_public_id="$(extract_json_string id <"$USER2_FILE" | head -n 1)"

if [[ -z "$user1_public_id" || -z "$user2_public_id" ]]; then
  echo "failed to create scim users" >&2
  exit 1
fi

curl_scim -X POST \
  -d "{\"externalId\":\"$RUN_ID-group\",\"displayName\":\"SCIM Group Smoke\",\"members\":[{\"value\":\"$user1_public_id\"},{\"value\":\"$user2_public_id\"}]}" \
  "$(scim_url /Groups)" >"$GROUP_FILE"
group_public_id="$(extract_json_string id <"$GROUP_FILE" | head -n 1)"
if [[ -z "$group_public_id" ]]; then
  echo "failed to create scim group: $(cat "$GROUP_FILE")" >&2
  exit 1
fi
rg "\"value\":\"$user1_public_id\"" "$GROUP_FILE" >/dev/null
rg "\"value\":\"$user2_public_id\"" "$GROUP_FILE" >/dev/null

psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -At -c "SELECT source || ':' || external_id FROM iam_groups WHERE public_id = '$group_public_id'::uuid" | rg "^scim:$RUN_ID-group$" >/dev/null

curl_scim "$(scim_url "/Groups?filter=externalId%20eq%20%22$RUN_ID-group%22")" | rg "\"id\":\"$group_public_id\"" >/dev/null

curl_scim -X PATCH \
  -d "{\"Operations\":[{\"op\":\"replace\",\"path\":\"displayName\",\"value\":\"SCIM Group Smoke Renamed\"},{\"op\":\"replace\",\"path\":\"members\",\"value\":[{\"value\":\"$user1_public_id\"}]}]}" \
  "$(scim_url "/Groups/$group_public_id")" >"$GROUP_FILE"
rg '"displayName":"SCIM Group Smoke Renamed"' "$GROUP_FILE" >/dev/null
rg "\"value\":\"$user1_public_id\"" "$GROUP_FILE" >/dev/null
if rg "\"value\":\"$user2_public_id\"" "$GROUP_FILE" >/dev/null; then
  echo "removed member is still present in SCIM group response" >&2
  exit 1
fi

curl_scim -X DELETE "$(scim_url "/Groups/$group_public_id")" >/dev/null
expect_status 404 "$(scim_url "/Groups/$group_public_id")"
psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -At -c "SELECT status FROM iam_groups WHERE public_id = '$group_public_id'::uuid" | rg '^archived$' >/dev/null

echo "scim groups smoke ok: $BASE_URL"
