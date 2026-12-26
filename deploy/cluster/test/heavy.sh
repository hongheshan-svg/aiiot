#!/bin/sh
# The heavy load runs on one node, in steps of under ten minutes each:
#
#   sh deploy/cluster/test/heavy.sh [step ...]
#
# Without arguments every step but "smoke" runs; "smoke" is a small run of
# about a minute that shows the script itself works. Reports and profiles go to OUT, which is
# outside the repository by default: a profile can show secrets. Everything
# stops, and the containers with it, when the machine has less than MIN_FREE_GB
# available, when its load stays above MAX_LOAD, or when a step takes too long.
# NO_BUILD=1 runs the image that is there, to compare settings on one binary.
# KEEP=1 leaves the cluster, and the devices registered in it, in place.
# Writing a number to OUT/min_free_gb changes that limit while it runs; a very
# high one stops it.
set -eu
cd "$(dirname "$0")/.."

PROJECT=aiiot-cluster-test # the only project this script touches
OUT="${OUT:-${TMPDIR:-/tmp}/aiiot-heavy-$(date +%Y%m%d-%H%M%S)}"
MIN_FREE_GB="${MIN_FREE_GB:-6}"
MAX_LOAD="${MAX_LOAD:-14}"
STEP_SECONDS="${STEP_SECONDS:-570}"
STEPS="${*:-idle-5k idle-20k idle-35k idle-50k talk-100 talk-500 talk-1000 auto-100 auto-500 auto-1000 dtu-1k dtu-2k dtu-5k storm-20k}"

export CPUSET="${CPUSET:-0-6}" AIIOTD_IMAGE=aiiotd:cluster-test BUILD_TAGS=demo
export NODE_MEM="${NODE_MEM:-7g}" LOAD_MEM="${LOAD_MEM:-4g}" PG_MEM="${PG_MEM:-2g}"
# The drills write presence every 10 s to see failures soon; measure with what
# is shipped, or the database is loaded eighteen times as much.
export PRESENCE_INTERVAL="${PRESENCE_INTERVAL:-3m}"
export MQTT_PUBLIC_ADDRESS=lb:1883 UDP_ADDRESS_1=aiiotd-1:8884 UDP_ADDRESS_2=aiiotd-2:8884

compose() { docker compose -p "$PROJECT" --env-file .env -f compose.yaml -f test/compose.test.yaml "$@"; }

# What macOS could give to a program now, in GB.
available() {
	if command -v vm_stat >/dev/null 2>&1; then
		vm_stat | awk '/page size of/ { size = $8 }
			/^Pages (free|inactive|speculative|purgeable):/ { gsub(/\./, "", $NF); pages += $NF }
			END { printf "%d", pages * size / 1073741824 }'
	else
		awk '/^MemAvailable:/ { printf "%d", $2 / 1048576 }' /proc/meminfo
	fi
}
load_average() { uptime | sed 's/.*load average[s]*: *//' | tr ',' ' ' | awk '{ printf "%d", $1 }'; }

say() { echo "$(date +%H:%M:%S) $*" | tee -a "$OUT/heavy.log"; }

# Ends a background job with what it has started.
end() {
	for child in $(pgrep -P "$1" 2>/dev/null); do end "$child"; done
	kill "$1" 2>/dev/null || true
}

stop_all() {
	docker rm -f "$PROJECT-load" >/dev/null 2>&1 || true
	if [ "${KEEP:-0}" = 1 ]; then
		compose stop -t 5 >/dev/null 2>&1 || true
	else
		compose --profile load down -v -t 5 >/dev/null 2>&1 || true
	fi
	left=$(docker ps -q --filter "label=com.docker.compose.project=$PROJECT" | wc -l | tr -d ' ')
	echo "$(date +%H:%M:%S) stopped; $left containers of $PROJECT still running" | tee -a "$OUT/heavy.log"
}

# watch <seconds> <pid>: waits for the process and ends everything if the
# machine runs short or the step overruns. Status 2 is a step that overran.
watch() {
	left=$1
	busy=0
	while kill -0 "$2" 2>/dev/null; do
		free=$(available)
		load=$(load_average)
		if [ -s "$OUT/min_free_gb" ]; then MIN_FREE_GB=$(cat "$OUT/min_free_gb"); fi
		if [ "$load" -gt "$MAX_LOAD" ]; then busy=$((busy + 1)); else busy=0; fi
		if [ "$free" -lt "$MIN_FREE_GB" ] || [ "$busy" -ge 6 ]; then
			say "stopping: ${free} GB available (limit $MIN_FREE_GB), load $load (limit $MAX_LOAD)"
			end "$2"
			[ -z "${profiler:-}" ] || end "$profiler"
			exit 3
		fi
		if [ "$left" -le 0 ]; then
			say "the step overran; load generator stopped"
			docker rm -f "$PROJECT-load" >/dev/null 2>&1 || true
			end "$2"
			return 2
		fi
		sleep 5
		left=$((left - 5))
	done
	wait "$2"
}

# profiles <step>: CPU for 30 s, then the heap and the goroutines of node 1.
profiles() {
	base=http://127.0.0.1:19091/debug/pprof
	curl -sf -o "$OUT/$1.cpu.pprof" "$base/profile?seconds=30" || true
	curl -sf -o "$OUT/$1.heap.pprof" "$base/heap" || true
	curl -sf -o "$OUT/$1.goroutine.txt" "$base/goroutine?debug=1" || true
	docker stats --no-stream --format '{{.Name}} {{.CPUPerc}} {{.MemUsage}}' | grep "^$PROJECT" >"$OUT/$1.stats.txt" || true
}

# The CPU that containers of others use now, in percent of one CPU.
others() {
	docker stats --no-stream --format '{{.Name}} {{.CPUPerc}}' |
		awk -v p="^$PROJECT" '$1 !~ p { sum += $2 } END { printf "%d", sum }'
}

# With WAIT_QUIET=<seconds>, a step starts only when the containers of others
# are idle, or after that long. What they used is reported with each step.
quiet() {
	waited=0
	while [ "$waited" -lt "${WAIT_QUIET:-0}" ] && { [ "$(others)" -gt 20 ] || [ "$(load_average)" -gt 6 ]; }; do
		sleep 10
		waited=$((waited + 12))
	done
	say "$1: waited ${waited}s; others use $(others)% CPU, load $(load_average)"
}

# run <step> <flags of aiiot-load...>
run() {
	step=$1
	shift
	quiet "$step"
	say "$step: aiiot-load $*"
	docker rm -f "$PROJECT-load" >/dev/null 2>&1 || true
	compose run --rm -T --no-deps --name "$PROJECT-load" load \
		-ops=http://aiiotd-1:9090 -prefix=heavy -settle=20s -json=- "$@" >"$OUT/$step.txt" 2>&1 &
	runner=$!
	# Profiles are taken once the ramp is over and the load has settled.
	(
		while ! grep -q "ramp done" "$OUT/$step.txt" 2>/dev/null; do
			kill -0 "$runner" 2>/dev/null || exit 0
			sleep 5
		done
		sleep "${PROFILE_AFTER:-40}"
		if [ "$step" = storm-20k ]; then
			compose kill aiiotd-2 >/dev/null 2>&1
			say "$step: killed aiiotd-2"
		fi
		say "$step: during the load others use $(others)% CPU, load $(load_average)"
		profiles "$step"
	) &
	profiler=$!
	status=0
	watch "$STEP_SECONDS" "$runner" || status=$?
	wait "$profiler" 2>/dev/null || true
	for f in cpu.pprof heap.pprof goroutine.txt stats.txt; do
		[ -s "$OUT/$step.$f" ] || say "$step: $f is missing"
	done
	say "$step: exit $status, $(available) GB available, load $(load_average)"
}

free=$(available)
[ "$free" -ge "$MIN_FREE_GB" ] || { echo "only ${free} GB available" >&2; exit 3; }
# Not to take down a cluster that someone else, such as the drills, is using.
[ -z "$(docker ps -q --filter "label=com.docker.compose.project=$PROJECT")" ] ||
	{ echo "containers of $PROJECT are running already" >&2; exit 1; }
mkdir -p "$OUT"
chmod 700 "$OUT"
say "reports in $OUT"
trap stop_all EXIT
trap 'exit 130' INT TERM
sh gen-env.sh >/dev/null 2>&1

say "building and starting the cluster"
({ [ "${NO_BUILD:-0}" = 1 ] || compose build aiiotd-1; } && compose up -d --wait && sh test/setup.sh) >"$OUT/up.log" 2>&1 &
watch 600 $! || { say "the cluster did not come up; see up.log"; exit 1; }
compose stop aiiotd-2 aiiotd-3 >>"$OUT/up.log" 2>&1

for s in $STEPS; do
	case $s in
	smoke) PROFILE_AFTER=5 run "$s" -toys 200 -talk 0.05 -pause 5s -dtus 20 -poll 1s -ramp 50 -settle 5s -duration 60s ;;
	idle-5k) run "$s" -toys 5000 -ramp 250 -duration 90s ;;
	idle-20k) run "$s" -toys 20000 -ramp 400 -duration 90s ;;
	idle-35k) run "$s" -toys 35000 -ramp 500 -duration 90s ;;
	idle-50k) run "$s" -toys 50000 -ramp 500 -duration 90s ;;
	talk-100) run "$s" -toys 100 -talk 1 -pause 5s -ramp 20 -duration 3m ;;
	talk-500) run "$s" -toys 500 -talk 1 -pause 5s -ramp 50 -duration 3m ;;
	talk-1000) run "$s" -toys 1000 -talk 1 -pause 5s -ramp 50 -duration 3m ;;
	# The toy does not say when it has stopped talking: the platform finds out.
	auto-100) run "$s" -listen auto -toys 100 -talk 1 -pause 5s -ramp 20 -duration 3m ;;
	auto-500) run "$s" -listen auto -toys 500 -talk 1 -pause 5s -ramp 50 -duration 3m ;;
	auto-750) run "$s" -listen auto -toys 750 -talk 1 -pause 5s -ramp 50 -duration 3m ;;
	auto-1000) run "$s" -listen auto -toys 1000 -talk 1 -pause 5s -ramp 50 -duration 3m ;;
	dtu-1k) run "$s" -dtus 500 -poll 1s -commands 5 -ramp 100 -duration 3m ;;
	dtu-2k) run "$s" -dtus 1000 -poll 1s -commands 5 -ramp 100 -duration 3m ;;
	dtu-5k) run "$s" -dtus 2500 -poll 1s -commands 5 -ramp 100 -duration 3m ;;
	storm-20k)
		compose start aiiotd-2 >>"$OUT/up.log" 2>&1
		sleep 20
		run "$s" -ops=http://aiiotd-1:9090,http://aiiotd-2:9090 -toys 20000 -ramp 400 -duration 4m
		compose stop aiiotd-2 >>"$OUT/up.log" 2>&1
		;;
	*) say "unknown step $s" ;;
	esac
done
say "done; reports in $OUT"
