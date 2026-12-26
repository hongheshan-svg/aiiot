#!/bin/sh
# Downloads the speaker model (CAM++ Chinese-English, Apache-2.0, see NOTICE)
# and checks it against the pinned SHA-256. The model is not committed.
#
# Usage: download-model.sh [destination]
set -eu
dest="${1:-$(dirname "$0")/models/model.onnx}"
url=https://github.com/k2-fsa/sherpa-onnx/releases/download/speaker-recongition-models/3dspeaker_speech_campplus_sv_zh_en_16k-common_advanced.onnx
want=53cab20ba8f2eb2f6e2d89ecc18e88ef3222169b61b4419cbc13666744a4574b

sum() {
	if command -v sha256sum >/dev/null 2>&1; then sha256sum "$1"; else shasum -a 256 "$1"; fi | cut -d' ' -f1
}

mkdir -p "$(dirname "$dest")"
if [ -f "$dest" ] && [ "$(sum "$dest")" = "$want" ]; then
	echo "already there: $dest"
	exit 0
fi
part="$dest.part"
trap 'rm -f "$part"' EXIT
curl -fsSL --retry 3 -o "$part" "$url"
got="$(sum "$part")"
if [ "$got" != "$want" ]; then
	echo "SHA-256 of the download is $got, want $want" >&2
	exit 1
fi
mv "$part" "$dest"
echo "downloaded: $dest"
