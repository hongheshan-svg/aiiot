#!/usr/bin/env bash
# Voice cloning against a real server with the demo speech vendor, without a
# phone: the app runs headless with a microphone that plays a generated sound,
# records it, waits for the voice, gives it to a character and deletes it.
# Needs flutter, Go, a C toolchain, libopus, python3 and sqlite3.
#
# Usage: tool/live_voice.sh [work-directory]
# Like tool/live.sh, on its own server. Never point it at real data.
set -euo pipefail
cd "$(dirname "$0")/.."
app="$PWD"
repo="$(dirname "$app")"

# shellcheck source=server.sh
. "$app/tool/server.sh"
new_run_dir "${1:-}"

cleanup() {
  status=$?
  stop_processes
  echo "== logs and data are in $run"
  exit "$status"
}
trap cleanup EXIT INT TERM

start_server

# The brand gets voice cloning through the console's API. The administrator's
# password is made up here and kept in the environment only.
enable_cloning() {
  local password token brands id
  password="$(python3 -I -c 'import secrets; print(secrets.token_urlsafe(24))')"
  RUN_PASSWORD="$password" "$run/aiiotd" account create --username run-brand \
    --role tenant_admin --password-env RUN_PASSWORD >/dev/null
  token="$(printf '{"username":"run-brand","password":"%s"}' "$password" |
    curl -fsS -H 'Content-Type: application/json' --data @- "$base/api/admin/v1/auth/login")"
  token="$(_field access_token "$token")"
  brands="$(curl -fsS -H @<(printf 'Authorization: Bearer %s' "$token") "$base/api/admin/v1/brands")"
  id="$(printf '%s' "$brands" | python3 -I -c 'import json,sys; print(json.load(sys.stdin)["items"][0]["id"])')"
  curl -fsS -o /dev/null -X PATCH -H @<(printf 'Authorization: Bearer %s' "$token") \
    -H 'Content-Type: application/json' \
    --data '{"features":["custom_agents","voice_clone"],"login_methods":["email"],"voice_clone_limit":3}' \
    "$base/api/admin/v1/brands/$id"
}
enable_cloning

echo '== test'
cd "$app"
AIIOT_LIVE_BASE_URL="$base" \
  AIIOT_LIVE_APP_KEY="$app_key" \
  AIIOT_LIVE_DIR="$run" \
  flutter test test_live/voice_live_test.dart --reporter expanded
