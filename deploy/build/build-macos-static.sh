#!/usr/bin/env bash
# Builds a Go package on macOS with libopus linked statically and checks that
# the binary loads no libopus dylib.
#
# Usage: deploy/build/build-macos-static.sh [-t] <package> <output>
#   -t  build the package's test binary instead of a command
# OPUS_PREFIX selects the libopus installation (default: the one pkg-config
# finds, such as Homebrew's). MACOSX_DEPLOYMENT_TARGET sets the oldest macOS
# the binary runs on; libopus must have been built for that version or older.
# GO_LDFLAGS is passed to go as -ldflags. AIIOT_STATIC_CACHE moves the build's
# cache directory, by default "$(go env GOCACHE)-aiiot-static".
set -euo pipefail

mode=(build)
if [ "${1:-}" = "-t" ]; then
	mode=(test -c)
	shift
fi
[ $# -eq 2 ] || { echo "usage: $0 [-t] <package> <output>" >&2; exit 2; }

prefix="${OPUS_PREFIX:-$(pkg-config --variable=prefix opus)}"
[ -f "$prefix/lib/libopus.a" ] || { echo "no libopus.a in $prefix/lib" >&2; exit 1; }

# Go does not put the output of pkg-config into its cache key: it would reuse a
# compiled binding, or a linked binary, that names another libopus. So this
# build has a Go build cache of its own, and ordinary builds never see what it
# compiles. Cache and pkg-config directory are both named after the libopus in
# use, stay in place between runs, and are safe to delete.
version="$(PKG_CONFIG_PATH="$prefix/lib/pkgconfig" pkg-config --modversion opus)"
key="$({ echo "$prefix $version"; cat "$prefix/lib/libopus.a"; } | shasum -a 256 | cut -c1-16)"
root="${AIIOT_STATIC_CACHE:-$(go env GOCACHE)-aiiot-static}"
dir="$root/$key"
mkdir -p "$dir/lib" "$dir/gocache"

# The macOS linker prefers a dylib over an archive in the same directory, so
# give it a directory that holds only the archive. Files are moved into place,
# in case another run is reading them.
cp "$prefix/lib/libopus.a" "$dir/lib/libopus.a.$$"
mv "$dir/lib/libopus.a.$$" "$dir/lib/libopus.a"
cat > "$dir/lib/opus.pc.$$" <<PC
Name: opus
Description: static libopus
Version: $version
Libs: -L$dir/lib -lopus
Cflags: -I$prefix/include/opus
PC
mv "$dir/lib/opus.pc.$$" "$dir/lib/opus.pc"

if [ -n "${MACOSX_DEPLOYMENT_TARGET:-}" ]; then
	# As flags so that the Go build cache notices a change of target.
	min="-mmacosx-version-min=$MACOSX_DEPLOYMENT_TARGET"
	export CGO_CFLAGS="${CGO_CFLAGS:--O2 -g} $min" CGO_LDFLAGS="${CGO_LDFLAGS:--O2 -g} $min"
fi

# go leaves an existing output alone when its build ID matches, and an ordinary
# build of the same sources has the same ID although it loads the dylib.
rm -f "$2"
CGO_ENABLED=1 PKG_CONFIG_PATH="$dir/lib" GOCACHE="$dir/gocache" \
	go "${mode[@]}" -trimpath -ldflags "${GO_LDFLAGS:-}" -o "$2" "$1"

libs="$(otool -L "$2")"
echo "$libs"
if grep -q libopus <<<"$libs"; then
	echo "error: $2 still depends on a libopus dylib" >&2
	exit 1
fi
