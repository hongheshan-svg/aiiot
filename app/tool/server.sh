# Sourced by live.sh and phone.sh: a demo server built from this repository, on
# an empty data directory and free loopback ports, with one brand and two toy
# products. The caller has set `repo` and runs under `set -euo pipefail`.
#
#   new_run_dir [work-directory]   sets work, run and pids
#   stop_processes                 stops what is listed in $pids
#   free_ports <n>                 prints n free loopback ports
#   start_server                   sets base, app_key, open_key, closed_key

new_run_dir() {
  work="${1:-$(mktemp -d "${TMPDIR:-/tmp}/aiiot-app.XXXXXX")}"
  mkdir -p "$work"
  work="$(cd "$work" && pwd)"
  # Every run starts from nothing, in its own directory.
  run="$(mktemp -d "$work/run.XXXXXX")"
  pids="$run/pids"
  : >"$pids"
}

# Only what this run started: the ids it wrote down.
stop_processes() {
  local pid alive
  while read -r pid; do kill "$pid" 2>/dev/null || true; done <"$pids"
  for _ in $(seq 50); do
    alive=
    while read -r pid; do kill -0 "$pid" 2>/dev/null && alive=1; done <"$pids"
    [ -z "$alive" ] && return
    sleep 0.2
  done
  while read -r pid; do kill -9 "$pid" 2>/dev/null || true; done <"$pids"
}

free_ports() {
  python3 -I -c '
import socket, sys
socks = [socket.socket() for _ in range(int(sys.argv[1]))]
for s in socks: s.bind(("127.0.0.1", 0))
print(*(s.getsockname()[1] for s in socks))' "$1"
}

_field() {
  printf '%s' "$2" | python3 -I -c 'import json,sys; print(json.load(sys.stdin)[sys.argv[1]])' "$1"
}

start_server() {
  echo '== build server and simulator'
  (cd "$repo" && CGO_ENABLED=1 go build -tags demo -o "$run/aiiotd" ./cmd/aiiotd)
  (cd "$repo" && CGO_ENABLED=1 go build -o "$run/aiiot-sim" ./cmd/aiiot-sim)

  local ports http_port ops_port name setup agent_id server
  ports="$(free_ports 2)"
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
  app_key=live-app
  closed_key=live-closed
  cd "$run"
  setup="$("$run/aiiotd" setup --slug live --app-key "$app_key" --locale zh-CN --json)"
  open_key="$(_field product_key "$setup")"
  agent_id="$(_field agent_id "$setup")"
  # Both products have what the toy category gives. One lets control pass over
  # this unencrypted link, one does not.
  "$run/aiiotd" product set "$open_key" --allow-plaintext-control >/dev/null
  "$run/aiiotd" product create --name 'Closed toy' --key "$closed_key" --agent "$agent_id" >/dev/null

  echo '== start the server'
  "$run/aiiotd" serve >"$run/server.log" 2>&1 &
  server=$!
  echo "$server" >>"$pids"
  for _ in $(seq 600); do
    curl -fsS -o /dev/null -H "X-App-Key: $app_key" "$base/api/app/v1/brand" 2>/dev/null && return
    kill -0 "$server" 2>/dev/null || { cat "$run/server.log"; return 1; }
    sleep 0.2
  done
  echo 'the server did not answer' >&2
  return 1
}
