#!/usr/bin/env bash
# Alarm pushes against a real server, without a phone: the app runs headless
# with its fake gateway, a simulated gateway's meter raises an alarm, the server
# writes the push to its demo channel's file, and that data is tapped in the
# app. Needs flutter, Go, a C toolchain, libopus, python3 and sqlite3.
#
# Usage: tool/live_push.sh [work-directory]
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

echo '== test'
cd "$app"
AIIOT_LIVE_BASE_URL="$base" \
  AIIOT_LIVE_APP_KEY="$app_key" \
  AIIOT_LIVE_DIR="$run" \
  AIIOT_LIVE_GATEWAY_CODE="$gateway_code" \
  flutter test test_live/push_live_test.dart --reporter expanded
