#!/usr/bin/env bash
# Everything a change to the app must pass. Needs flutter on PATH.
set -euo pipefail
cd "$(dirname "$0")/.."

echo '== format'
dart format --output=none --set-exit-if-changed lib test test_live integration_test
echo '== analyze'
flutter analyze
echo '== test'
flutter test --reporter compact "$@"
