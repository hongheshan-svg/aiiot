#!/usr/bin/env bash
# Builds a Go package on macOS with libopus linked statically and checks that
# the binary loads no libopus dylib.
#
# Usage: deploy/build/build-macos-static.sh [-t] <package> <output>
#   -t  build the package's test binary instead of a command
# OPUS_PREFIX selects the libopus installation (default: the one pkg-config
# finds, such as Homebrew's). MACOSX_DEPLOYMENT_TARGET sets the oldest macOS
# the binary runs on; libopus must have been built for that version or older.
# GO_LDFLAGS is passed to go as -ldflags.
set -euo pipefail

mode=(build)
if [ "${1:-}" = "-t" ]; then
	mode=(test -c)
	shift
fi
[ $# -eq 2 ] || { echo "usage: $0 [-t] <package> <output>" >&2; exit 2; }

prefix="${OPUS_PREFIX:-$(pkg-config --variable=prefix opus)}"
[ -f "$prefix/lib/libopus.a" ] || { echo "no libopus.a in $prefix/lib" >&2; exit 1; }

# The macOS linker prefers a dylib over an archive in the same directory, so
# give it a directory that holds only the archive.
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
cp "$prefix/lib/libopus.a" "$tmp/"
cat > "$tmp/opus.pc" <<PC
Name: opus
Description: static libopus
Version: $(PKG_CONFIG_PATH="$prefix/lib/pkgconfig" pkg-config --modversion opus)
Libs: -L$tmp -lopus
Cflags: -I$prefix/include/opus
PC

if [ -n "${MACOSX_DEPLOYMENT_TARGET:-}" ]; then
	# As flags so that the Go build cache notices a change of target.
	min="-mmacosx-version-min=$MACOSX_DEPLOYMENT_TARGET"
	export CGO_CFLAGS="${CGO_CFLAGS:--O2 -g} $min" CGO_LDFLAGS="${CGO_LDFLAGS:--O2 -g} $min"
fi

CGO_ENABLED=1 PKG_CONFIG_PATH="$tmp" go "${mode[@]}" -trimpath -ldflags "${GO_LDFLAGS:-}" -o "$2" "$1"

libs="$(otool -L "$2")"
echo "$libs"
if grep -q libopus <<<"$libs"; then
	echo "error: $2 still depends on a libopus dylib" >&2
	exit 1
fi
