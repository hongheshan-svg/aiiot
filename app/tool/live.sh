#!/usr/bin/env bash
# Runs the app's data layer against a real server and a simulated toy on this
# machine: test_live/. Needs flutter, Go, a C toolchain, libopus and python3.
#
# Usage: tool/live.sh [work-directory]
# Binaries, data and logs go there (kept for a look afterwards); without an
# argument, into a new temporary directory. Never point it at real data.
set -euo pipefail
cd "$(dirname "$0")/.."
app="$PWD"
repo="$(dirname "$app")"

work="${1:-$(mktemp -d "${TMPDIR:-/tmp}/aiiot-live.XXXXXX")}"
mkdir -p "$work"
work="$(cd "$work" && pwd)"
# Every run starts from nothing, in its own directory.
run="$(mktemp -d "$work/run.XXXXXX")"
pids="$run/pids"
: >"$pids"

cleanup() {
  status=$?
  # Only what this run started: the ids it wrote down.
  while read -r pid; do kill "$pid" 2>/dev/null || true; done <"$pids"
  for _ in $(seq 50); do
    alive=
    while read -r pid; do kill -0 "$pid" 2>/dev/null && alive=1; done <"$pids"
    [ -z "$alive" ] && break
    sleep 0.2
  done
  while read -r pid; do kill -9 "$pid" 2>/dev/null || true; done <"$pids"
  echo "== logs and data are in $run"
  exit "$status"
}
trap cleanup EXIT INT TERM

echo '== build server and simulator'
(cd "$repo" && CGO_ENABLED=1 go build -tags demo -o "$run/aiiotd" ./cmd/aiiotd)
(cd "$repo" && CGO_ENABLED=1 go build -o "$run/aiiot-sim" ./cmd/aiiot-sim)

ports="$(python3 -I -c '
import socket
socks = [socket.socket() for _ in range(2)]
for s in socks: s.bind(("127.0.0.1", 0))
print(*(s.getsockname()[1] for s in socks))')"
http_port="${ports% *}"
ops_port="${ports#* }"

# Settings of the caller's shell must not reach the server.
for name in $(env | sed -n 's/^\(AIIOT_[A-Za-z0-9_]*\)=.*/\1/p'); do unset "$name"; done
base="http://127.0.0.1:$http_port"
export AIIOT_DATA_DIR="$run/data"
export AIIOT_HTTP__LISTEN="127.0.0.1:$http_port"
export AIIOT_HTTP__PUBLIC_URL="$base"
export AIIOT_OPS__LISTEN="127.0.0.1:$ops_port"
export AIIOT_SMS__DRIVER=fake
export AIIOT_XIAOZHI__REQUESTS_PER_MINUTE=100000

echo '== prepare'
# The simulated toy has the volume tool; the thing model is what the app shows.
cat >"$run/model.json" <<'JSON'
{"properties":[
  {"id":"volume","name":"Volume","type":"int","min":0,"max":100,"step":1,"unit":"%","access":"rw"}
],
"services":[
  {"id":"self.audio_speaker.set_volume","name":"Set volume","source":"mcp",
   "input_schema":{"type":"object","properties":{"volume":{"type":"integer","minimum":0,"maximum":100}},"required":["volume"]}}
]}
JSON
field() {
  printf '%s' "$2" | python3 -I -c 'import json,sys; print(json.load(sys.stdin)[sys.argv[1]])' "$1"
}
cd "$run"
setup="$("$run/aiiotd" setup --slug live --app-key live-app --locale zh-CN --json)"
open_key="$(field product_key "$setup")"
agent_id="$(field agent_id "$setup")"
# One product lets control pass over this unencrypted link, one does not.
"$run/aiiotd" product set "$open_key" --model-file "$run/model.json" --allow-plaintext-control >/dev/null
closed_key=live-closed
"$run/aiiotd" product create --name 'Closed toy' --key "$closed_key" --agent "$agent_id" \
  --model-file "$run/model.json" >/dev/null

echo '== start the server'
"$run/aiiotd" serve >"$run/server.log" 2>&1 &
server=$!
echo "$server" >>"$pids"
for _ in $(seq 300); do
  curl -fsS -o /dev/null -H 'X-App-Key: live-app' "$base/api/app/v1/brand" 2>/dev/null && break
  kill -0 "$server" 2>/dev/null || { cat "$run/server.log"; exit 1; }
  sleep 0.2
done

echo '== test'
cd "$app"
AIIOT_LIVE_BASE_URL="$base" \
  AIIOT_LIVE_APP_KEY=live-app \
  AIIOT_LIVE_DIR="$run" \
  AIIOT_LIVE_OPEN_PRODUCT="$open_key" \
  AIIOT_LIVE_CLOSED_PRODUCT="$closed_key" \
  flutter test test_live --reporter expanded
