#!/usr/bin/env bash
# Voiceprints against a real server and a real speaker service on this machine:
# add members, enrol, lock a toy, delete. Needs flutter, Go, a C toolchain,
# libopus, python3 and curl.
#
# Usage: AIIOT_LIVE_RECORDINGS=<directory> tool/live_voiceprint.sh [work-directory]
# The directory holds a1.wav..a4.wav and b1.wav..b3.wav: 16-bit mono recordings
# of 2 to 10 seconds of two different people, licensed for this or your own.
# They stay outside the repository. VOICEPRINT_MODEL names a model file that is
# already there; without it the script downloads one.
# Like tool/live.sh, on its own server. Never point it at real data.
set -euo pipefail
recordings="$(cd "${AIIOT_LIVE_RECORDINGS:?name the directory of the recordings}" && pwd)"
model="${VOICEPRINT_MODEL:-}"
[ -z "$model" ] || model="$(cd "$(dirname "$model")" && pwd)/$(basename "$model")"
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

echo '== start the speaker service'
(cd "$repo/services/voiceprint" && CGO_ENABLED=1 go build -o "$run/voiceprint" .)
if [ -z "$model" ]; then
  model="$run/model.onnx"
  "$repo/services/voiceprint/download-model.sh" "$model"
fi
voice_port="$(free_ports 1)"
voice_token="$(python3 -I -c 'import secrets; print(secrets.token_urlsafe(24))')"
VOICEPRINT_TOKEN="$voice_token" VOICEPRINT_MODEL="$model" VOICEPRINT_LISTEN="127.0.0.1:$voice_port" \
  "$run/voiceprint" >"$run/voiceprint.log" 2>&1 &
echo "$!" >>"$pids"
for _ in $(seq 100); do
  curl -fsS -o /dev/null "http://127.0.0.1:$voice_port/healthz" 2>/dev/null && break
  sleep 0.2
done

# The platform's speaker service, which only its administrator sets up.
password="$(python3 -I -c 'import secrets; print(secrets.token_urlsafe(24))')"
RUN_PASSWORD="$password" "$run/aiiotd" account create --username run-root \
  --role platform_admin --password-env RUN_PASSWORD >/dev/null
token="$(printf '{"username":"run-root","password":"%s"}' "$password" |
  curl -fsS -H 'Content-Type: application/json' --data @- "$base/api/admin/v1/auth/login")"
token="$(_field access_token "$token")"
# Tokens and secrets go through file descriptors, not the command line.
auth() { printf 'Authorization: Bearer %s' "$token"; }
printf '{"kind":"speaker","provider":"voiceprint","name":"local","secret":"%s","config":{"base_url":"http://127.0.0.1:%s"}}' \
  "$voice_token" "$voice_port" |
  curl -fsS -o /dev/null -H @<(auth) -H 'Content-Type: application/json' --data @- \
    "$base/api/admin/v1/platform/provider-credentials"
tenant="$(curl -fsS -H @<(auth) "$base/api/admin/v1/tenants" |
  python3 -I -c 'import json,sys; print(json.load(sys.stdin)["items"][0]["id"])')"
curl -fsS -o /dev/null -X PATCH -H @<(auth) -H 'Content-Type: application/json' \
  --data '{"platform_services":true}' "$base/api/admin/v1/tenants/$tenant"
brands="$(curl -fsS -H @<(auth) -H "X-Tenant-ID: $tenant" "$base/api/admin/v1/brands")"
brand="$(printf '%s' "$brands" | python3 -I -c 'import json,sys; print(json.load(sys.stdin)["items"][0]["id"])')"
curl -fsS -o /dev/null -X PATCH -H @<(auth) -H "X-Tenant-ID: $tenant" -H 'Content-Type: application/json' \
  --data '{"features":["custom_agents","voiceprint"]}' "$base/api/admin/v1/brands/$brand"

echo '== test'
cd "$app"
AIIOT_LIVE_BASE_URL="$base" \
  AIIOT_LIVE_APP_KEY="$app_key" \
  AIIOT_LIVE_DIR="$run" \
  AIIOT_LIVE_OPEN_PRODUCT="$open_key" \
  AIIOT_LIVE_RECORDINGS="$recordings" \
  flutter test test_live/voiceprint_live_test.dart --reporter expanded
