#!/usr/bin/env bash
# Builds static Linux test binaries that include libopus and runs them in an
# empty container. Usage: deploy/build/build-static.sh [amd64] [arm64]
set -euo pipefail

cd "$(dirname "$0")/../.."
[ $# -gt 0 ] || set -- amd64 arm64

for arch in "$@"; do
	image="aiiot-opus-static:$arch"
	echo "==> linux/$arch: build"
	docker buildx build --platform "linux/$arch" --progress plain --load \
		-f deploy/build/Dockerfile.static -t "$image" .
	for bin in opus.test audio.test; do
		echo "==> linux/$arch: run $bin in an empty image"
		docker run --rm --platform "linux/$arch" --network none \
			--entrypoint "/$bin" "$image" -test.v
	done
done
