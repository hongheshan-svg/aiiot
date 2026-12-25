#!/usr/bin/env bash
# Trial of the real vendors: speech recognition, language model and synthesis,
# through the whole product path with a simulated toy. See docs/quickstart.md.
#
#   tool/real-trial.sh [options] [credentials-file]
#
# Runs on the bash 3.2 of macOS and on Linux. The credentials file is parsed,
# never sourced; secrets reach other programs only through their environment.

set +x
set -u
umask 077

usage() {
	cat <<'EOF'
Usage: tool/real-trial.sh [options] [credentials-file]

The credentials file is the argument, else $AIIOT_REAL_ENV, else
$HOME/.config/aiiot/real.env. It must not be readable by others (chmod 600).

  --fake              demo build with fake vendors; needs no credentials
  --wav FILE          speak this 16-bit PCM WAV instead of generating one
  --lang TAG          language of the toy and tenant (default: from the sample)
  --mode MODE         listening mode: auto (default) or manual
  --keep-running      leave the server up, for a real device
  --strict-egress     fail if a vendor resolves to a non-public address,
                      instead of allowing private addresses for the trial
  --device-host ADDR  with --keep-running: address the device reaches this
                      machine at (default: detected)
  -h, --help          this text

Exit status: 0 all stages that ran passed, 1 a stage failed, 2 bad usage or
credentials file.
EOF
}

die() {
	printf 'real-trial: %s\n' "$*" >&2
	exit 2
}

# ---- arguments -----------------------------------------------------------

fake=0 keep=0 strict=0 wav_in="" lang="" mode=auto device_host="" env_file=""
while [ $# -gt 0 ]; do
	case $1 in
	--fake) fake=1 ;;
	--keep-running) keep=1 ;;
	--strict-egress) strict=1 ;;
	--wav | --lang | --mode | --device-host)
		[ $# -ge 2 ] || die "$1 needs a value"
		case $1 in
		--wav) wav_in=$2 ;;
		--lang) lang=$2 ;;
		--mode) mode=$2 ;;
		--device-host) device_host=$2 ;;
		esac
		shift
		;;
	-h | --help)
		usage
		exit 0
		;;
	-*) die "unknown option $1 (see --help)" ;;
	*)
		[ -z "$env_file" ] || die "more than one credentials file given"
		env_file=$1
		;;
	esac
	shift
done
case $mode in auto | manual) ;; *) die "--mode must be auto or manual" ;; esac
[ -n "$env_file" ] || env_file=${AIIOT_REAL_ENV:-${HOME:-}/.config/aiiot/real.env}
if [ -n "$wav_in" ]; then
	[ -r "$wav_in" ] || die "cannot read the WAV file given with --wav"
	wav_in=$(cd "$(dirname "$wav_in")" && pwd)/$(basename "$wav_in")
fi

root=$(cd "$(dirname "$0")/.." && pwd) || die "cannot find the repository"

# A server or test started here must not pick up the caller's configuration,
# except the rules that narrow or widen where vendors may be: the server and the
# address check below apply the same ones.
blocked_networks=${AIIOT_VOICE__BLOCKED_VENDOR_NETWORKS:-}
extra_ports=${AIIOT_VOICE__EXTRA_VENDOR_PORTS:-}
for name in $(env | sed -n 's/^\(AIIOT_[A-Za-z0-9_]*\)=.*/\1/p'); do
	unset "$name"
done
[ -z "$blocked_networks" ] || export AIIOT_VOICE__BLOCKED_VENDOR_NETWORKS="$blocked_networks"
[ -z "$extra_ports" ] || export AIIOT_VOICE__EXTRA_VENDOR_PORTS="$extra_ports"

# ---- credentials ---------------------------------------------------------

doubao_key="" doubao_app="" doubao_token="" asr_resource="" tts_resource="" voice=""
llm_url="" llm_model="" llm_key="" llm_extra=""

trim() {
	local s=$1
	s=${s#"${s%%[![:space:]]*}"}
	s=${s%"${s##*[![:space:]]}"}
	printf '%s' "$s"
}

read_credentials() {
	local perm line name value n=0
	[ -f "$env_file" ] || die "no credentials file at $env_file (give its path, set AIIOT_REAL_ENV, or use --fake)"
	# GNU stat first; the BSD one of macOS rejects -c.
	perm=$(stat -L -c '%a' "$env_file" 2>/dev/null) || perm=$(stat -L -f '%Lp' "$env_file" 2>/dev/null) ||
		die "cannot read the permissions of the credentials file"
	if [ $((8#$perm & 8#177)) -ne 0 ]; then
		die "the credentials file has mode $perm, so others may read it; run: chmod 600 $(printf '%q' "$env_file")"
	fi
	[ -r "$env_file" ] || die "the credentials file is not readable"
	# Lines are only ever split and copied; nothing in them is evaluated.
	while IFS= read -r line || [ -n "$line" ]; do
		n=$((n + 1))
		line=$(trim "$line")
		case $line in '' | '#'*) continue ;; esac
		case $line in
		*=*) ;;
		*) die "line $n of the credentials file is not NAME=value" ;;
		esac
		name=$(trim "${line%%=*}")
		value=$(trim "${line#*=}")
		case $value in *[[:cntrl:]]*) die "line $n of the credentials file has a control character" ;; esac
		case $value in
		\"*\" | \'*\') printf 'note: line %s has quotes; they are taken as part of the value\n' "$n" >&2 ;;
		esac
		case $name in
		AIIOT_REAL_DOUBAO_API_KEY) doubao_key=$value ;;
		AIIOT_REAL_DOUBAO_APP_ID) doubao_app=$value ;;
		AIIOT_REAL_DOUBAO_ACCESS_TOKEN) doubao_token=$value ;;
		AIIOT_REAL_DOUBAO_ASR_RESOURCE_ID) asr_resource=$value ;;
		AIIOT_REAL_DOUBAO_TTS_RESOURCE_ID) tts_resource=$value ;;
		AIIOT_REAL_DOUBAO_VOICE) voice=$value ;;
		AIIOT_REAL_LLM_BASE_URL) llm_url=$value ;;
		AIIOT_REAL_LLM_MODEL) llm_model=$value ;;
		AIIOT_REAL_LLM_API_KEY) llm_key=$value ;;
		AIIOT_REAL_LLM_EXTRA_BODY) llm_extra=$value ;; # not a secret
		*) printf 'note: line %s of the credentials file has an unknown name; ignored\n' "$n" >&2 ;;
		esac
	done <"$env_file"
}

# scrub copies standard input, replacing every secret by ***. The secrets go to
# awk in its environment, so they are on no command line.
# shellcheck disable=SC2016 # an awk program
scrub_program='
	{
		for (i = 1; i <= 4; i++) {
			s = ENVIRON["S" i]
			if (s == "") continue
			out = ""; rest = $0
			while ((p = index(rest, s)) > 0) {
				out = out substr(rest, 1, p - 1) "***"
				rest = substr(rest, p + length(s))
			}
			$0 = out rest
		}
		print
		fflush()
	}'
scrub() {
	S1=$doubao_key S2=$doubao_token S3=$llm_key S4=$doubao_app awk "$scrub_program"
}

# ---- reporting -----------------------------------------------------------

summary="" failed=0

# report STATUS STAGE [detail]
report() {
	local line
	line=$(printf '%-8s %s%s' "$1" "$2" "${3:+: $3}" | scrub)
	printf '%s\n' "$line"
	summary="$summary$line
"
	[ "$1" != FAILED ] || failed=1
}

heading() { printf '\n== %s\n' "$*"; }

# excerpt FILE [lines]: the end of a file, scrubbed and indented.
excerpt() {
	[ -s "$1" ] || return 0
	tail -n "${2:-15}" "$1" | cut -c1-700 | scrub | sed 's/^/    | /'
}

# ---- processes -----------------------------------------------------------

run="" server_pid="" scrubber_pid="" child_pid="" left_running=0

stop_pid() {
	local pid=$1 i=0
	[ -n "$pid" ] || return 0
	kill "$pid" 2>/dev/null || return 0
	while kill -0 "$pid" 2>/dev/null; do
		i=$((i + 1))
		if [ "$i" -gt 100 ]; then
			kill -9 "$pid" 2>/dev/null
			break
		fi
		sleep 0.1
	done
	wait "$pid" 2>/dev/null
}

# shellcheck disable=SC2329 # called by the trap
cleanup() {
	local status=$?
	trap - EXIT
	trap '' INT TERM HUP
	stop_pid "$child_pid"
	if [ "$left_running" = 0 ]; then
		stop_pid "$server_pid"
		stop_pid "$scrubber_pid" # it ends by itself when the server does
		if [ -n "$run" ]; then
			# The database holds the sealed credentials next to their master key.
			rm -rf "${run:?}/data" "${run:?}/bin" "${run:?}/server.fifo"
		fi
	fi
	[ -z "$run" ] || printf '\nRun directory: %s\n' "$run"
	exit "$status"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM HUP

# background NAME LOG COMMAND...: starts a child and records its process id.
# The caller waits for $child_pid.
background() {
	local name=$1 log=$2
	shift 2
	"$@" >"$log" 2>&1 &
	child_pid=$!
	echo "$name $child_pid" >>"$run/pids"
}

# ---- what is there to test -------------------------------------------------

missing="" speech_ok=1 llm_ok=1
if [ "$fake" = 0 ]; then
	read_credentials
	if [ -z "$doubao_key" ]; then
		if [ -n "$doubao_app" ] || [ -n "$doubao_token" ]; then
			[ -n "$doubao_app" ] || missing="$missing AIIOT_REAL_DOUBAO_APP_ID"
			[ -n "$doubao_token" ] || missing="$missing AIIOT_REAL_DOUBAO_ACCESS_TOKEN"
			[ -n "$doubao_app" ] && [ -n "$doubao_token" ] || speech_ok=0
		else
			missing="$missing AIIOT_REAL_DOUBAO_API_KEY(or_APP_ID_and_ACCESS_TOKEN)"
			speech_ok=0
		fi
	fi
	[ -n "$llm_url" ] || { missing="$missing AIIOT_REAL_LLM_BASE_URL" llm_ok=0; }
	[ -n "$llm_model" ] || { missing="$missing AIIOT_REAL_LLM_MODEL" llm_ok=0; }
	[ -n "$llm_key" ] || { missing="$missing AIIOT_REAL_LLM_API_KEY" llm_ok=0; }
fi

command -v go >/dev/null 2>&1 || die "go is not on PATH"
command -v curl >/dev/null 2>&1 || die "curl is not on PATH"

run=$(mktemp -d "${TMPDIR:-/tmp}/aiiot-real-trial.XXXXXX") || die "cannot make a run directory"
run=$(cd "$run" && pwd)
mkdir "$run/bin" "$run/data"
: >"$run/pids"

# The extra request fields go into the settings as they are, so they have to be
# one JSON object. Go is there anyway; the value reaches it in its environment.
if [ -n "$llm_extra" ]; then
	cat >"$run/jsonobject.go" <<'EOF'
package main

import (
	"encoding/json"
	"os"
)

func main() {
	var m map[string]any
	if json.Unmarshal([]byte(os.Getenv("TRIAL_JSON")), &m) != nil || m == nil {
		os.Exit(1)
	}
}
EOF
	TRIAL_JSON=$llm_extra go run "$run/jsonobject.go" >/dev/null 2>&1 ||
		die 'AIIOT_REAL_LLM_EXTRA_BODY must be one JSON object on one line, such as {"name":"value"}'
	rm -f "$run/jsonobject.go"
fi

if [ -n "$missing" ]; then
	report FAILED "credentials file" "missing:$missing"
fi

# ---- live tests of the adapters ------------------------------------------

live_asr=skipped live_tts=skipped live_llm=skipped

# live NAME PACKAGE VAR... : runs TestLive with the given NAME=value variables,
# which env(1) does not see on its command line.
live() {
	local name=$1 pkg=$2 log="$run/live-$1.log" status
	heading "live test: $name"
	(cd "$root" && go test -count=1 -timeout 3m -v -run '^TestLive$' "$pkg" 2>&1) | scrub >"$log" &
	child_pid=$!
	echo "live-test-$name $child_pid" >>"$run/pids"
	wait "$child_pid"
	child_pid=""
	if grep -q -- '^--- PASS: TestLive' "$log"; then
		status=passed
		report passed "live test $name"
	elif grep -q -- '^--- SKIP: TestLive' "$log"; then
		status=skipped
		report skipped "live test $name" "the test skipped itself"
	else
		status=failed
		report FAILED "live test $name" "vendor's answer below; full log $log"
		grep -E 'provider: |Error:|error|FAIL|panic' "$log" >"$log.errors"
		excerpt "$log.errors" 10
	fi
	case $name in
	recognition) live_asr=$status ;;
	synthesis) live_tts=$status ;;
	model) live_llm=$status ;;
	esac
}

if [ "$fake" = 1 ]; then
	report skipped "live tests" "--fake: there is no vendor to call"
else
	# The API key of the new console comes first, as in the setup below.
	variant=""
	if [ -n "$doubao_key" ]; then
		variant="API key of the new console"
		export AIIOT_TEST_DOUBAO_API_KEY="$doubao_key"
	elif [ -n "$doubao_app" ] && [ -n "$doubao_token" ]; then
		variant="app id and access token of the old console"
		export AIIOT_TEST_DOUBAO_APP_ID="$doubao_app" AIIOT_TEST_DOUBAO_ACCESS_TOKEN="$doubao_token"
	fi
	if [ -n "$variant" ]; then
		printf '\nDoubao live tests use the %s.\n' "$variant"
		export AIIOT_TEST_DOUBAO_ASR_RESOURCE_ID="$asr_resource" AIIOT_TEST_DOUBAO_TTS_RESOURCE_ID="$tts_resource"
		export AIIOT_TEST_DOUBAO_VOICE="$voice"
		live recognition ./internal/capability/voice/asr/doubao
		live synthesis ./internal/capability/voice/tts/doubao
		unset AIIOT_TEST_DOUBAO_API_KEY AIIOT_TEST_DOUBAO_APP_ID AIIOT_TEST_DOUBAO_ACCESS_TOKEN \
			AIIOT_TEST_DOUBAO_ASR_RESOURCE_ID AIIOT_TEST_DOUBAO_TTS_RESOURCE_ID AIIOT_TEST_DOUBAO_VOICE
	else
		report skipped "live tests recognition and synthesis" \
			"an API key, or app id and access token, is needed"
	fi
	if [ "$llm_ok" = 1 ]; then
		export AIIOT_TEST_OPENAI_BASE_URL="$llm_url" AIIOT_TEST_OPENAI_API_KEY="$llm_key"
		export AIIOT_TEST_OPENAI_MODEL="$llm_model"
		live model ./internal/capability/voice/llm/openaicompat
		unset AIIOT_TEST_OPENAI_BASE_URL AIIOT_TEST_OPENAI_API_KEY AIIOT_TEST_OPENAI_MODEL
	else
		report skipped "live test model" "base URL, model and API key are all needed"
	fi
fi

# ---- the product path ----------------------------------------------------

v_asr="not reached" v_llm="not reached" v_tts="not reached"
note_asr="" note_llm="" note_tts=""

finish() {
	heading "verdict per vendor"
	verdict recognition "$v_asr" "$note_asr" "$live_asr"
	verdict model "$v_llm" "$note_llm" "$live_llm"
	verdict synthesis "$v_tts" "$note_tts" "$live_tts"
	if [ "$v_llm" = failed ] || [ "$live_llm" = failed ]; then
		cat <<'EOF'
Hint for the model: once a model shows that it is thinking, the toy waits for its
words up to voice.thinking_timeout (20 s; without such a sign voice.reply_timeout,
10 s), then only apologises. Reasoning also uses up the answer's token allowance,
so a model can end without a word: max_tokens in the settings of the model
credential (default 1024, which the trial uses). AIIOT_REAL_LLM_EXTRA_BODY in the
credentials file (one JSON object) adds vendor fields to the request, for example
to switch thinking off; see docs/quickstart.md. The live test does not use it.
EOF
	fi
	heading "summary"
	printf '%s' "$summary"
	exit "$failed"
}

# verdict VENDOR CONVERSATION NOTE LIVE
verdict() {
	local status
	if [ "$2" = failed ] || [ "$4" = failed ]; then
		status=FAILED
	elif [ "$2" = passed ] || [ "$4" = passed ]; then
		status=passed
	else
		status=skipped
	fi
	report "$status" "vendor $1" "conversation: $2${3:+ ($3)}; live test: $4"
}

if [ "$speech_ok" = 0 ] || [ "$llm_ok" = 0 ]; then
	report skipped "conversation turns" "they need the speech and the model credentials, see the missing values"
	finish
fi

# The server calls vendors at public addresses only. A development machine whose
# proxy answers with fake addresses could not run the trial under that rule, so
# the trial then allows private addresses, and says so.
if [ "$fake" = 0 ]; then
	heading "vendor addresses"
	# The Doubao host is the default of both speech adapters.
	if ! hosts=$(cd "$root" && EGRESS_URLS="wss://openspeech.bytedance.com $llm_url" \
		EGRESS_BLOCKED_NETWORKS="$blocked_networks" EGRESS_EXTRA_PORTS="$extra_ports" \
		go run ./tool/egresscheck 2>"$run/egresscheck.log"); then
		report FAILED "vendor addresses" "the check could not run"
		excerpt "$run/egresscheck.log"
		finish
	fi
	refused=$(printf '%s\n' "$hosts" | sed -n 's/^refused //p' | tr '\n' ';')
	if [ -n "$refused" ]; then
		report FAILED "vendor addresses" "the server would refuse to call: $refused"
		finish
	fi
	if [ -z "$hosts" ]; then
		report passed "vendor addresses" "the server's address and port rules refuse none"
	else
		why="not public: $(printf '%s' "$hosts" | tr '\n' ';'). Typical of a local proxy in fake-IP mode on a development machine."
		advice="A production server must resolve vendors to public addresses, or set voice.allow_private_vendor_addresses deliberately."
		if [ "$strict" = 1 ]; then
			report FAILED "vendor addresses" "$why Refused because of --strict-egress. $advice"
			finish
		fi
		export AIIOT_VOICE__ALLOW_PRIVATE_VENDOR_ADDRESSES=true
		report note "vendor addresses" "$why This trial therefore runs with private vendor addresses allowed (and the environment's proxy): a pass here does not show that the address guard and the vendors work together. $advice"
	fi
fi

heading "1. build and set up"
tags=""
[ "$fake" = 0 ] || tags=demo
# shellcheck disable=SC2329 # called through background
build() {
	cd "$root" || return 1
	CGO_ENABLED=1 go build -tags "$tags" -o "$run/bin/aiiotd" ./cmd/aiiotd &&
		CGO_ENABLED=1 go build -o "$run/bin/aiiot-sim" ./cmd/aiiot-sim
}
background build "$run/build.log" build
if wait "$child_pid"; then
	child_pid=""
	report passed "build"
else
	child_pid=""
	report FAILED "build" "needs Go, a C toolchain and libopus (docs/quickstart.md section 1)"
	excerpt "$run/build.log"
	finish
fi

# ---- sample (before setup: it decides the language) ----------------------

heading "2. spoken sample"
sample=""
if [ -n "$wav_in" ]; then
	sample=$wav_in
	[ -n "$lang" ] || lang=zh-CN
	report passed "sample" "the file given with --wav, language $lang"
elif command -v say >/dev/null 2>&1 && command -v afconvert >/dev/null 2>&1; then
	voices=$(say -v '?' 2>/dev/null)
	# make_sample LOCALE TEXT PREFERRED
	make_sample() {
		local v
		v=$(printf '%s\n' "$voices" | sed -n "s/[[:space:]]\{1,\}$1[[:space:]]\{1,\}#.*//p")
		[ -n "$v" ] || return 1
		if printf '%s\n' "$v" | grep -q "^$3"; then
			v=$(printf '%s\n' "$v" | grep "^$3" | head -n 1)
		else
			v=$(printf '%s\n' "$v" | head -n 1)
		fi
		say -v "$v" -o "$run/sample.aiff" "$2" >"$run/sample.log" 2>&1 &&
			afconvert -f WAVE -d LEI16@16000 -c 1 "$run/sample.aiff" "$run/sample.wav" >>"$run/sample.log" 2>&1 &&
			[ "$(wc -c <"$run/sample.wav")" -gt 16000 ]
	}
	case $lang in
	'' | zh*) make_sample zh_CN "你好，请给我讲一个小兔子的故事。" Tingting && sample="$run/sample.wav" sample_lang=zh-CN ;;
	esac
	if [ -z "$sample" ]; then
		case $lang in
		'' | en* | zh*)
			make_sample en_US "Hello, please tell me a story about a little rabbit." Samantha &&
				sample="$run/sample.wav" sample_lang=en-US
			;;
		esac
	fi
	if [ -n "$sample" ]; then
		lang=$sample_lang
		rm -f "$run/sample.aiff"
		report passed "sample" "generated with say, language $lang: $sample"
	fi
fi
if [ -z "$sample" ]; then
	[ -n "$lang" ] || lang=zh-CN
	if [ "$fake" = 1 ]; then
		report skipped "sample" "no speech generator; the simulator's tone is enough for fake vendors"
	else
		report FAILED "sample" "no speech could be generated here; give a recording with --wav FILE"
		excerpt "$run/sample.log"
		finish
	fi
fi

# ---- ports, setup, server ------------------------------------------------

heading "3. set up and start the server"

free_port() {
	local p i=0
	while [ "$i" -lt 100 ]; do
		p=$((20000 + RANDOM % 20000))
		if [ "$p" != "${1:-}" ] && ! (exec 3<>"/dev/tcp/127.0.0.1/$p") 2>/dev/null; then
			echo "$p"
			return 0
		fi
		i=$((i + 1))
	done
	return 1
}
http_port=$(free_port) || die "no free port"
ops_port=$(free_port "$http_port") || die "no free port"

host=127.0.0.1 listen="127.0.0.1:$http_port"
if [ "$keep" = 1 ]; then
	if [ -z "$device_host" ]; then
		device_host=$(ipconfig getifaddr en0 2>/dev/null || ipconfig getifaddr en1 2>/dev/null)
		[ -n "$device_host" ] || device_host=$(hostname -I 2>/dev/null | awk '{print $1}')
	fi
	if [ -n "$device_host" ]; then
		host=$device_host listen=":$http_port"
	fi
fi
export AIIOT_DATA_DIR="$run/data"
export AIIOT_HTTP__LISTEN="$listen"
export AIIOT_HTTP__PUBLIC_URL="http://$host:$http_port"
export AIIOT_OPS__LISTEN="127.0.0.1:$ops_port"
export AIIOT_LOG__LEVEL=debug
export NO_PROXY="127.0.0.1,localhost,$host${NO_PROXY:+,$NO_PROXY}"
aiiotd="$run/bin/aiiotd"

# operator LOG COMMAND...: an operator command, its output scrubbed into LOG.
operator() {
	local log=$1
	shift
	"$aiiotd" "$@" 2>&1 | scrub >>"$log"
	return "${PIPESTATUS[0]}"
}

json_string() { printf '%s' "$1" | sed 's/\\/\\\\/g; s/"/\\"/g'; }

# settings NAME=value...: a JSON object of the values that are not empty.
settings() {
	local pair out=""
	for pair in "$@"; do
		[ -n "${pair#*=}" ] || continue
		out="$out${out:+,}\"${pair%%=*}\":\"$(json_string "${pair#*=}")\""
	done
	printf '{%s}\n' "$out"
}

set_up() {
	local log="$run/setup.log" app="" secret
	if [ -n "$voice" ]; then
		operator "$log" setup --locale "$lang" --voice-id "$voice" || return 1
	else
		operator "$log" setup --locale "$lang" || return 1
	fi
	[ "$fake" = 0 ] || return 0
	secret=$doubao_key
	if [ -z "$secret" ]; then
		secret=$doubao_token app=$doubao_app
	fi
	settings "app_id=$app" "resource_id=$asr_resource" >"$run/data/asr.json"
	settings "app_id=$app" "resource_id=$tts_resource" >"$run/data/tts.json"
	local llm_settings
	llm_settings=$(settings "base_url=$llm_url" "model=$llm_model")
	[ -z "$llm_extra" ] || llm_settings="${llm_settings%\}},\"extra_body\":$llm_extra}"
	printf '%s\n' "$llm_settings" >"$run/data/llm.json"
	TRIAL_SECRET=$secret operator "$log" credential set --kind asr --provider doubao --name trial-asr --default \
		--settings-file "$run/data/asr.json" --secret-env TRIAL_SECRET || return 1
	TRIAL_SECRET=$secret operator "$log" credential set --kind tts --provider doubao --name trial-tts --default \
		--settings-file "$run/data/tts.json" --secret-env TRIAL_SECRET || return 1
	TRIAL_SECRET=$llm_key operator "$log" credential set --kind llm --provider openai_compat --name trial-llm \
		--default --settings-file "$run/data/llm.json" --secret-env TRIAL_SECRET || return 1
}

if set_up; then
	report passed "setup" "tenant, product, voice and the three credentials"
else
	report FAILED "setup" "an operator command refused a setting; see $run/setup.log"
	excerpt "$run/setup.log"
	finish
fi
ota_url=$(grep -m 1 '^http.*/xiaozhi/ota/$' "$run/setup.log")

# The log goes through the scrubber on its way to disk. nohup lets both outlive
# this script with --keep-running.
server_log="$run/server.log"
mkfifo "$run/server.fifo"
S1=$doubao_key S2=$doubao_token S3=$llm_key S4=$doubao_app nohup awk "$scrub_program" \
	<"$run/server.fifo" >"$server_log" 2>/dev/null &
scrubber_pid=$!
nohup "$aiiotd" serve >"$run/server.fifo" 2>&1 </dev/null &
server_pid=$!
printf 'log-scrubber %s\nserver %s\n' "$scrubber_pid" "$server_pid" >>"$run/pids"

ready=0
for _ in $(seq 1 300); do
	kill -0 "$server_pid" 2>/dev/null || break
	if curl -fsS --noproxy '*' -m 2 "http://127.0.0.1:$http_port/readyz" >/dev/null 2>&1; then
		ready=1
		break
	fi
	sleep 0.2
done
if [ "$ready" = 1 ] && [ -n "$ota_url" ]; then
	report passed "server start" "http port $http_port, metrics port $ops_port"
else
	report FAILED "server start" "see $server_log"
	excerpt "$server_log"
	finish
fi

# ---- the toy --------------------------------------------------------------

sim="$run/bin/aiiot-sim"
sim_common=(--ota-url "$ota_url" --lang "$lang")

# activate: the toy checks in, is confirmed with its code and connects.
activate() {
	local log="$run/sim-activate.log" code=""
	background simulator "$log" "$sim" "${sim_common[@]}" --turns 0 --activation-timeout 90s
	for _ in $(seq 1 300); do
		code=$(sed -n 's/.*activation code: \([0-9]\{6\}\).*/\1/p' "$log" | head -n 1)
		[ -z "$code" ] || break
		kill -0 "$child_pid" 2>/dev/null || break
		sleep 0.2
	done
	if [ -z "$code" ] || ! operator "$run/setup.log" device confirm "$code"; then
		stop_pid "$child_pid"
		child_pid=""
		return 1
	fi
	wait "$child_pid"
	local status=$?
	child_pid=""
	return "$status"
}

heading "4. activation and connection"
if activate; then
	report passed "activation" "the simulated toy activated and connected"
else
	report FAILED "activation" "see $run/sim-activate.log and $server_log"
	excerpt "$run/sim-activate.log"
	excerpt "$server_log"
	finish
fi

# turn NAME ARGS...: one conversation turn. Leaves events in NAME.events, the
# simulator's progress in NAME.log, the server's lines of the turn in NAME.server.
turn() {
	local name=$1 before status args
	shift
	before=$(wc -l <"$server_log")
	args=("${sim_common[@]}" --mode "$mode" --json --turns 1 --out "$run/$name-reply.wav"
		--reply-timeout 45s --reply-max 3m)
	[ -z "$sample" ] || args=("${args[@]}" --wav "$sample")
	"$sim" "${args[@]}" "$@" >"$run/$name.events" 2>"$run/$name.log" &
	child_pid=$!
	echo "simulator $child_pid" >>"$run/pids"
	wait "$child_pid"
	status=$?
	child_pid=""
	sleep 2 # the server settles the turn after the toy has left
	tail -n +$((before + 1)) "$server_log" >"$run/$name.server"
	return "$status"
}

# event FILE PATTERN: the first event of the simulator that matches.
event() { grep -m 1 -F "$2" "$1"; }
field() { sed -n "s/.*\"$1\":\\([0-9.]*\\).*/\\1/p"; }
ms() { if [ -n "$1" ]; then printf '%.0f ms' "$1"; else printf 'n/a'; fi; }

# server_stage FILE STAGE: from the last "turn ended" line of the debug log.
server_stage() {
	grep -F 'msg="turn ended"' "$1" | head -n 1 | sed -n "s/.*[[ \"]$2:\\([0-9]*\\).*/\\1/p"
}

metrics() {
	curl -fsS --noproxy '*' -m 5 "http://127.0.0.1:$ops_port/metrics" 2>/dev/null
}

# errors_of KIND: the labels of the failures counted for that vendor kind.
errors_of() {
	grep '^aiiot_voice_provider_errors_total{' "$run/metrics.txt" | grep "kind=\"$1\"" |
		sed -n 's/.*error="\([^"]*\)".*} \(.*\)/\1 x\2/p' | tr '\n' ' ' | sed 's/ $//'
}

heading "5. conversation turn"
if turn turn1 --expect stt,llm,tts,audio; then turn_status=0; else turn_status=1; fi
metrics >"$run/metrics.txt"

heard=$(sed -n 's/^\[[^]]*\] >> //p' "$run/turn1.log" | tail -n 1)
answer=$(sed -n 's/^\[[^]]*\] << //p' "$run/turn1.log" | tr '\n' ' ')
first_audio=$(event "$run/turn1.events" '"type":"audio","state":"first"')
printf 'recognised text : %s\n' "$heard" | scrub
if grep -q -E 'msg="(speech recognition failed|the turn failed)"' "$run/turn1.server"; then
	answer="$answer(the platform's own apology, not the model)"
fi
printf 'answer text     : %s\n' "$answer" | scrub
if [ -s "$run/turn1-reply.wav" ]; then
	bytes=$(($(wc -c <"$run/turn1-reply.wav") - 44))
	# The sample rate is at offset 24 of the WAV header the simulator writes.
	rate=$(od -An -j24 -N4 -tu4 "$run/turn1-reply.wav" | tr -d ' ')
	if [ "$bytes" -gt 0 ] && [ -n "$rate" ]; then
		printf 'answer audio    : %s s, %s\n' \
			"$(awk -v b="$bytes" -v r="$rate" 'BEGIN { printf "%.1f", b / (2 * r) }')" "$run/turn1-reply.wav"
	else
		printf 'answer audio    : none\n'
	fi
else
	printf 'answer audio    : none\n'
fi

stt_line=$(event "$run/turn1.events" '"dir":"recv","type":"stt"')
sentence_line=$(event "$run/turn1.events" '"type":"tts","state":"sentence_start"')
stt_ms=$(printf '%s' "$stt_line" | field latency_ms)
sentence_ms=""
if [ -n "$stt_ms" ] && [ -n "$sentence_line" ]; then
	sentence_ms=$(awk -v s="$(printf '%s' "$sentence_line" | field t_ms)" \
		-v t="$(printf '%s' "$stt_line" | field t_ms)" -v l="$stt_ms" 'BEGIN { printf "%.3f", s - (t - l) }')
fi
printf 'timings at the toy, from the last frame of the sample (source: simulator events)\n'
printf '  recognised text       : %s\n' "$(ms "$stt_ms")"
printf '  first answer sentence : %s\n' "$(ms "$sentence_ms")"
printf '  first audio frame     : %s\n' "$(ms "$(printf '%s' "$first_audio" | field latency_ms)")"
printf '  end of the answer     : %s\n' "$(ms "$(event "$run/turn1.events" '"type":"tts","state":"stop"' | field latency_ms)")"
printf 'timings in the server, from when it saw the speech end (source: debug log, "turn ended")\n'
printf '  transcript            : %s\n' "$(ms "$(server_stage "$run/turn1.server" transcript)")"
model_first=$(server_stage "$run/turn1.server" llm_first_text)
printf "  model's first text    : %s\n" "$(ms "$model_first")"
printf '  first synthesised     : %s\n' "$(ms "$(server_stage "$run/turn1.server" tts_first_audio)")"
printf '  first frame sent      : %s\n' "$(ms "$(server_stage "$run/turn1.server" first_frame)")"

# Which vendor did what.
e=$(errors_of asr)
if [ -n "$e" ]; then
	v_asr=failed note_asr=$e
elif [ -n "$heard" ]; then
	v_asr=passed
else
	v_asr=failed note_asr="no text came back"
fi
e=$(errors_of llm)
if [ -n "$e" ]; then
	v_llm=failed note_llm=$e
elif [ -n "$model_first" ]; then
	v_llm=passed
elif grep -q -F 'msg="the model declined"' "$run/turn1.server"; then
	v_llm=failed note_llm="the model declined to answer"
elif [ "$v_asr" = passed ]; then
	v_llm=failed note_llm="no text from the model"
fi
e=$(errors_of tts)
if [ -n "$e" ]; then
	v_tts=failed note_tts=$e
elif [ -n "$first_audio" ]; then
	v_tts=passed
	[ "$v_llm" = passed ] || note_tts="it spoke the platform's apology"
elif [ "$v_llm" = passed ]; then
	v_tts=failed note_tts="no audio came back"
fi

# where VENDOR: what to check when it failed.
where() {
	case $1 in
	asr) echo "recognition: key or app_id+token, resource id (ASR_RESOURCE_ID) enabled for the account; docs/quickstart.md 4.1" ;;
	llm) echo "model: LLM_BASE_URL (API root without /chat/completions), LLM_MODEL, LLM_API_KEY; docs/quickstart.md 4.2" ;;
	tts) echo "synthesis: key or app_id+token, resource id and a voice of the same generation; docs/quickstart.md 4.1" ;;
	esac
}

if [ "$turn_status" = 0 ] && [ "$v_asr$v_llm$v_tts" = passedpassedpassed ]; then
	report passed "conversation turn"
else
	why=$(sed -n 's/^aiiot-sim: [^ ]*: //p' "$run/turn1.log" | tail -n 1)
	turn_status=1 # nothing worth interrupting
	report FAILED "conversation turn" "${why:-the toy got a reply, but a vendor did not do its part}"
	[ "$v_asr" != failed ] || echo "  look at $(where asr)"
	[ "$v_llm" != failed ] || echo "  look at $(where llm)"
	[ "$v_tts" != failed ] || echo "  look at $(where tts)"
	echo "  warnings and errors of the server during the turn (all: $server_log):"
	grep -E 'level=(WARN|ERROR)|msg="the model declined"' "$run/turn1.server" >"$run/turn1.problems"
	excerpt "$run/turn1.problems" 20
fi

heading "6. interrupted turn"
if [ "$turn_status" != 0 ]; then
	report skipped "interrupted turn" "the first turn did not complete"
else
	if turn turn2 --abort-after 1s --expect stt,tts,audio; then
		outcome=$(grep -m 1 -F 'msg="turn ended"' "$run/turn2.server" | sed -n 's/.*outcome=\([a-z]*\).*/\1/p')
		if [ "$outcome" = interrupted ]; then
			report passed "interrupted turn" "aborted 1 s into the reply, no late audio; server outcome interrupted"
		else
			report FAILED "interrupted turn" "the toy aborted but the server's outcome is '${outcome:-unknown}'"
		fi
	elif grep -q 'the reply ended before the abort time' "$run/turn2.log"; then
		report skipped "interrupted turn" "the reply was shorter than 1 s, nothing to interrupt"
	else
		report FAILED "interrupted turn" "$(sed -n 's/^aiiot-sim: [^ ]*: //p' "$run/turn2.log" | tail -n 1)"
		grep -E 'level=(WARN|ERROR)' "$run/turn2.server" >"$run/turn2.problems"
		excerpt "$run/turn2.problems"
	fi
	# A vendor may fail on the second call only, for example by a rate limit.
	metrics >"$run/metrics.txt"
	e=$(errors_of asr)
	[ -z "$e" ] || v_asr=failed note_asr=$e
	e=$(errors_of llm)
	[ -z "$e" ] || v_llm=failed note_llm=$e
	e=$(errors_of tts)
	[ -z "$e" ] || v_tts=failed note_tts=$e
fi

# ---- leaving it up ---------------------------------------------------------

if [ "$keep" = 1 ]; then
	left_running=1
	rm -f "$run/server.fifo" "$run/data/"{asr,tts,llm}.json
	heading "the server stays up"
	cat <<EOF
Server process $server_pid, log $server_log
Stop it, then delete its data (it holds the sealed credentials and their key):
  kill $server_pid
  rm -rf '$run/data' '$run/bin'
Real device: set its OTA address (CONFIG_OTA_URL, or the stored OTA setting) to
  $ota_url
and confirm the 6-digit code it shows:
  AIIOT_DATA_DIR='$run/data' '$aiiotd' device confirm <code>
EOF
	if [ "$host" = 127.0.0.1 ]; then
		echo "That address works on this machine only; give --device-host for a real device."
	fi
	echo "Controlling a toy over unencrypted ws:// is refused by default; see docs/quickstart.md section 6."
fi

finish
