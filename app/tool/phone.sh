#!/usr/bin/env bash
# Runs the app's on-device suite (integration_test/) on an Android phone
# connected by USB, against a real server, simulated toys and simulated gateways
# with meters on this machine.
# Needs flutter, adb, Go, a C toolchain, libopus and python3. Nobody has to
# touch the phone; it must be unlocked, with USB debugging and installation
# over USB allowed.
#
# Usage: tool/phone.sh [-s serial] [-o screenshot-directory] [work-directory]
# Without -s, the one connected device. Binaries, data and logs go to the work
# directory (without one, a new temporary directory); screenshots to
# <run directory>/shots unless -o says otherwise. Never point it at real data.
#
# On the phone it installs a debug build of this app over the installed one,
# clears that app's data, adds two `adb reverse` entries and keeps the screen on
# while on USB. The entries and the setting are put back at the end.
set -euo pipefail
cd "$(dirname "$0")/.."
app="$PWD"
repo="$(dirname "$app")"

serial=
shots=
while getopts 's:o:' option; do
  case "$option" in
    s) serial="$OPTARG" ;;
    o) mkdir -p "$OPTARG" && shots="$(cd "$OPTARG" && pwd)" ;;
    *) echo 'usage: tool/phone.sh [-s serial] [-o screenshot-directory] [work-directory]' >&2; exit 2 ;;
  esac
done
shift $((OPTIND - 1))

if [ -z "$serial" ]; then
  devices="$(adb devices | awk 'NR > 1 && $2 == "device" { print $1 }')"
  if [ "$(printf '%s' "$devices" | grep -c .)" != 1 ]; then
    echo 'connect exactly one phone, or name one with -s' >&2
    exit 2
  fi
  serial="$devices"
fi
phone() { adb -s "$serial" "$@"; }

if phone shell dumpsys window | grep -qE 'isKeyguardShowing=true|mDreamingLockscreen=true|mShowingLockscreen=true'; then
  echo 'the phone is locked: unlock it once and run again' >&2
  exit 2
fi

# shellcheck source=server.sh
. "$app/tool/server.sh"
new_run_dir "${1:-}"
shots="${shots:-$run/shots}"

reversed=()
stay_on=
started=$(date +%s)
cleanup() {
  status=$?
  trap - EXIT INT TERM
  stop_processes
  for port in ${reversed[@]+"${reversed[@]}"}; do
    phone reverse --remove "tcp:$port" >/dev/null 2>&1 || echo "could not remove the reverse entry of port $port" >&2
  done
  if [ -n "$stay_on" ]; then
    if [ "$stay_on" = null ]; then
      phone shell settings delete global stay_on_while_plugged_in >/dev/null 2>&1 || true
    else
      phone shell settings put global stay_on_while_plugged_in "$stay_on" >/dev/null 2>&1 || true
    fi
    echo "== screen setting stay_on_while_plugged_in is $(phone shell settings get global stay_on_while_plugged_in | tr -d '\r') (was $stay_on)"
  fi
  echo "== took $(($(date +%s) - started)) s; logs and data are in $run"
  exit "$status"
}
trap cleanup EXIT INT TERM

start_server
helper_port="$(free_ports 1)"

echo '== build the app with its suite'
cd "$app"
flutter build apk --debug --target-platform android-arm64 \
  --target integration_test/phone_test.dart \
  --dart-define=AIIOT_BACKEND=http \
  --dart-define=AIIOT_API_BASE_URL="$base" \
  --dart-define=AIIOT_APP_KEY="$app_key" \
  --dart-define=AIIOT_AUTOFILL=false \
  --dart-define=AIIOT_FAKE_PUSH=true \
  --dart-define=PHONE_GATEWAY_CODE="$gateway_code" \
  --dart-define=PHONE_OPEN_GATEWAY_CODE="$open_code" \
  --dart-define=PHONE_BOX_CODE="$box_code" \
  --dart-define=PHONE_HELPER="http://127.0.0.1:$helper_port" >"$run/build.log" 2>&1 ||
  { tail -40 "$run/build.log"; exit 1; }
apk="$run/suite.apk"
cp build/app/outputs/flutter-apk/app-debug.apk "$apk"

for port in "${base##*:}" "$helper_port"; do
  # --no-rebind: an entry that is not ours is never taken over.
  phone reverse --no-rebind "tcp:$port" "tcp:$port" >/dev/null
  reversed+=("$port")
done

stay_on="$(phone shell settings get global stay_on_while_plugged_in | tr -d '\r')"
# 2: while powered over USB.
phone shell settings put global stay_on_while_plugged_in 2 >/dev/null 2>&1 ||
  echo 'the screen setting cannot be changed; the screen may go off' >&2

python3 -I "$app/tool/phone_helper.py" \
  --serial "$serial" --apk "$apk" --port "$helper_port" --run "$run" \
  --base "$base" --open-product "$open_key" --closed-product "$closed_key" \
  --sim "$run/aiiot-sim" --shots "$shots"
