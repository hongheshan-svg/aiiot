#!/usr/bin/env bash
# Regenerates lib/core/api/generated from ../api/openapi/app-v1.yaml.
# Only needed after the contract changed; the output is committed.
set -euo pipefail
cd "$(dirname "$0")/.."

dart run swagger_parser
dart run build_runner build
dart format lib/core/api/generated >/dev/null
