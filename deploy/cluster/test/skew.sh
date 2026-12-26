#!/bin/sh
# Writes a go build overlay under which time.Now is off by
# TEST_CLOCK_OFFSET_SECONDS, as on a machine whose clock is wrong: the wall clock
# moves, timers and the monotonic clock do not. For drills only; see
# deploy/cluster/Dockerfile.
set -eu
out="$1"
src="$(go env GOROOT)/src/time"
mkdir -p "$out"
sed 's/^\(	sec, nsec, mono := runtimeNow()\)$/\1\
	sec += testClockOffset/' "$src/time.go" >"$out/time.go"
grep -q 'testClockOffset' "$out/time.go" || { echo "time.Now has changed; update skew.sh" >&2; exit 1; }
cat >"$out/skew.go" <<'GO'
package time

import "syscall"

var testClockOffset = func() (n int64) {
	v, _ := syscall.Getenv("TEST_CLOCK_OFFSET_SECONDS")
	sign := int64(1)
	if len(v) > 0 && v[0] == '-' {
		sign, v = -1, v[1:]
	}
	for i := 0; i < len(v) && v[i] >= '0' && v[i] <= '9'; i++ {
		n = n*10 + int64(v[i]-'0')
	}
	return sign * n
}()
GO
cat >"$out/overlay.json" <<JSON
{"Replace": {"$src/time.go": "$out/time.go", "$src/zz_test_skew.go": "$out/skew.go"}}
JSON
