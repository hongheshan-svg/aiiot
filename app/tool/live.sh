#!/usr/bin/env bash
# Runs the app's data layer against a real server, a simulated toy and a
# simulated gateway with a meter on this machine: test_live/. Needs flutter, Go, a C toolchain, libopus and python3.
#
# Usage: tool/live.sh [work-directory]
# Binaries, data and logs go there (kept for a look afterwards); without an
# argument, into a new temporary directory. Never point it at real data.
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
  AIIOT_LIVE_OPEN_PRODUCT="$open_key" \
  AIIOT_LIVE_CLOSED_PRODUCT="$closed_key" \
  AIIOT_LIVE_GATEWAY_CODE="$gateway_code" \
  AIIOT_LIVE_OPEN_GATEWAY_CODE="$open_code" \
  AIIOT_LIVE_BOX_CODE="$box_code" \
  flutter test test_live/app_live_test.dart --reporter expanded
