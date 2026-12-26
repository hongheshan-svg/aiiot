# Sourced by live.sh and phone.sh: a demo server built from this repository, on
# an empty data directory and free loopback ports, with one brand, two toy
# products, and two industrial gateways with a meter each and a box of a product that
# nothing in the app knows, both waiting to be claimed. The caller has set `repo`
# and runs under `set -euo pipefail`.
#
#   new_run_dir [work-directory]   sets work, run and pids
#   stop_processes                 stops what is listed in $pids
#   free_ports <n>                 prints n free loopback ports
#   start_server                   sets base, app_key, open_key, closed_key,
#                                  gateway_code, open_code, box_code; also runs
#                                  the simulated gateways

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

# The claim code in the JSON list `device claim-code` prints.
_code() {
  printf '%s' "$1" | python3 -I -c 'import json,sys; print(json.load(sys.stdin)[0]["code"])'
}

# Two gateways with a meter each, and the box. The link is not encrypted: the
# first gateway's product refuses writes over it, the second's lets them pass.
# The first meter starts above its threshold, so an alarm is raised as soon as it
# is polled.
_add_products() {
  local gateway open_gateway box_id
  cat >"$run/link.json" <<'JSON'
{"link":{"response_timeout":"300ms","retries":1,"quiet_time":"100ms","backoff_initial":"1s","backoff_max":"2s"}}
JSON
  cat >"$run/meter-model.json" <<'JSON'
{"properties":[
 {"id":"voltage","name":"Voltage","type":"float","access":"r","unit":"V"},
 {"id":"energy","name":"Energy","type":"int","access":"r","unit":"Wh"},
 {"id":"setpoint","name":"Setpoint","type":"float","access":"rw","min":0,"max":100},
 {"id":"relay","name":"Contactor","type":"bool","access":"rw"}]}
JSON
  cat >"$run/meter-points.json" <<'JSON'
{"points":[
 {"id":"voltage","function":3,"address":0,"type":"uint16","scale":0.1},
 {"id":"energy","function":3,"address":2,"type":"uint32"},
 {"id":"setpoint","function":3,"address":10,"type":"uint16","scale":0.1,"access":"rw","min":0,"max":100},
 {"id":"relay","function":1,"address":0,"type":"bool","access":"rw"}],
 "poll_groups":[{"name":"fast","interval":"500ms","points":["voltage","energy","setpoint","relay"]}]}
JSON
  cat >"$run/box-model.json" <<'JSON'
{"properties":[{"id":"level","name":"Level","type":"int","access":"r"},
 {"id":"open","name":"Lid","type":"bool","access":"rw"}],"services":[{"id":"reset"}]}
JSON
  "$run/aiiotd" product create --name 'Gateway' --key live-gateway --category industrial_gateway >/dev/null
  "$run/aiiotd" product set live-gateway --protocol-config-file "$run/link.json" >/dev/null
  "$run/aiiotd" product create --name 'Meter' --key live-meter --category modbus_meter \
    --model-file "$run/meter-model.json" >/dev/null
  "$run/aiiotd" product set live-meter --protocol-config-file "$run/meter-points.json" >/dev/null
  "$run/aiiotd" product create --name 'Open gateway' --key live-gateway-open \
    --category industrial_gateway >/dev/null
  "$run/aiiotd" product set live-gateway-open --protocol-config-file "$run/link.json" \
    --allow-plaintext-control >/dev/null
  "$run/aiiotd" product create --name 'Box' --key live-box --category generic --protocol dtu \
    --provisioning preregistered --model-file "$run/box-model.json" >/dev/null
  gateway="$("$run/aiiotd" device add --product live-gateway --key SN-LIVE-1 --name 'Workshop gateway')"
  "$run/aiiotd" device add --product live-meter --key M1 --parent "$gateway" --address 1 --name 'Pump' >/dev/null
  open_gateway="$("$run/aiiotd" device add --product live-gateway-open --key SN-LIVE-2 --name 'Pond gateway')"
  "$run/aiiotd" device add --product live-meter --key M2 --parent "$open_gateway" --address 1 --name 'Aerator' >/dev/null
  "$run/aiiotd" alarm-rule create --product live-meter --property voltage --op '>' \
    --threshold 250 --clear 245 --severity critical >/dev/null
  box_id="$("$run/aiiotd" device add --product live-box --key BOX-1 --name 'Plain box')"
  gateway_code="$(_code "$("$run/aiiotd" device claim-code "$gateway" --json)")"
  open_code="$(_code "$("$run/aiiotd" device claim-code "$open_gateway" --json)")"
  box_code="$(_code "$("$run/aiiotd" device claim-code "$box_id" --json)")"
}

_field() {
  printf '%s' "$2" | python3 -I -c 'import json,sys; print(json.load(sys.stdin)[sys.argv[1]])' "$1"
}

start_server() {
  echo '== build server and simulator'
  (cd "$repo" && CGO_ENABLED=1 go build -tags demo -o "$run/aiiotd" ./cmd/aiiotd)
  (cd "$repo" && CGO_ENABLED=1 go build -o "$run/aiiot-sim" ./cmd/aiiot-sim)

  local ports http_port ops_port dtu_port name setup agent_id server
  ports="$(free_ports 3)"
  read -r http_port ops_port dtu_port <<<"$ports"

  # Settings of the caller's shell must not reach the server.
  for name in $(env | sed -n 's/^\(AIIOT_[A-Za-z0-9_]*\)=.*/\1/p'); do unset "$name"; done
  base="http://127.0.0.1:$http_port"
  export AIIOT_DATA_DIR="$run/data"
  export AIIOT_HTTP__LISTEN="127.0.0.1:$http_port"
  export AIIOT_HTTP__PUBLIC_URL="$base"
  export AIIOT_OPS__LISTEN="127.0.0.1:$ops_port"
  export AIIOT_DTU__LISTEN="127.0.0.1:$dtu_port"
  export AIIOT_DTU__HEARTBEAT=1s
  export AIIOT_DTU__RELOAD_INTERVAL=1s
  export AIIOT_SMS__DRIVER=fake
  export AIIOT_XIAOZHI__REQUESTS_PER_MINUTE=100000
  # Names of consent texts that exist nowhere: the app's development builds show
  # a placeholder for them. Never set these like this on a real server.
  export AIIOT_VOICE__WAKE_CONSENT_VERSION=test-recording-1
  export AIIOT_VOICE__WAKE_CHECK_CONSENT_VERSION=test-check-1
  export AIIOT_VOICE__SETTINGS_MAX_AGE=1s
  # Pushes are sent at once, and by the demo channel into data/dev-push.jsonl.
  export AIIOT_PUSH__INTERVAL=500ms
  export AIIOT_PUSH__MERGE_WINDOW=0s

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
  _add_products

  echo '== start the server'
  "$run/aiiotd" serve >"$run/server.log" 2>&1 &
  server=$!
  echo "$server" >>"$pids"
  for _ in $(seq 600); do
    if curl -fsS -o /dev/null -H "X-App-Key: $app_key" "$base/api/app/v1/brand" 2>/dev/null; then
      _enable_wake_check
      _start_dtu "$dtu_port" live-gateway SN-LIVE-1 -hold 1:0=2600
      _start_dtu "$dtu_port" live-gateway-open SN-LIVE-2
      return
    fi
    kill -0 "$server" 2>/dev/null || { cat "$run/server.log"; return 1; }
    sleep 0.2
  done
  echo 'the server did not answer' >&2
  return 1
}

# Turns the second check of wake words on for the open toy product only, which
# takes the console. Its administrator's password is made up here and kept in the
# environment only.
_enable_wake_check() {
  local password token products id
  password="$(python3 -I -c 'import secrets; print(secrets.token_urlsafe(24))')"
  RUN_PASSWORD="$password" "$run/aiiotd" account create --username run-admin \
    --role tenant_admin --password-env RUN_PASSWORD >/dev/null
  token="$(printf '{"username":"run-admin","password":"%s"}' "$password" |
    curl -fsS -H 'Content-Type: application/json' --data @- "$base/api/admin/v1/auth/login")"
  token="$(_field access_token "$token")"
  # The demo push channel. Through the API: the server has the data directory it
  # writes to, which `aiiotd credential set` does not give it.
  curl -fsS -o /dev/null -H @<(printf 'Authorization: Bearer %s' "$token") \
    -H 'Content-Type: application/json' \
    --data '{"kind":"push","provider":"fake","name":"demo-push"}' \
    "$base/api/admin/v1/provider-credentials"
  # The token goes through a file descriptor, not the command line.
  products="$(curl -fsS -H @<(printf 'Authorization: Bearer %s' "$token") \
    "$base/api/admin/v1/products?limit=100")"
  id="$(printf '%s' "$products" | python3 -I -c '
import json, sys
print(next(p["id"] for p in json.load(sys.stdin)["items"] if p["key"] == sys.argv[1]))' "$open_key")"
  curl -fsS -o /dev/null -X PUT -H @<(printf 'Authorization: Bearer %s' "$token") \
    -H 'Content-Type: application/json' \
    --data '{"model_id":null,"sensitivity":"medium","second_check":true}' \
    "$base/api/admin/v1/products/$id/wake-settings"
}

# A simulated gateway with one meter: port, product, serial, further flags. Its
# key is passed in the environment only.
_start_dtu() {
  local port="$1" product="$2" serial="$3"
  shift 3
  AIIOT_SIM_HMAC_KEY="$("$run/aiiotd" device serial-key --product "$product" --serial "$serial")" \
    "$run/aiiot-sim" dtu -addr "127.0.0.1:$port" -product "$product" -serial "$serial" \
    -meters 1 "$@" >"$run/dtu-$serial.log" 2>&1 &
  echo "$!" >>"$pids"
}
