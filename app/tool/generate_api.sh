#!/usr/bin/env bash
# Regenerates lib/core/api/generated from ../api/openapi/app-v1.yaml.
# Only needed after the contract changed; the output is committed.
set -euo pipefail
cd "$(dirname "$0")/.."

# swagger_parser cannot read a union of value types (HistoryPoint.value is a
# number, a string or null): such a member is generated untyped.
mkdir -p .dart_tool
sed "/type: \[number, string, 'null'\]/d" ../api/openapi/app-v1.yaml >.dart_tool/app-v1.yaml

dart run swagger_parser
dart run build_runner build
dart format lib/core/api/generated >/dev/null
