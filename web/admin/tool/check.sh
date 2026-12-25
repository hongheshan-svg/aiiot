#!/bin/sh
# Everything that must pass before the console is handed over.
set -eu
cd "$(dirname "$0")/.."
pnpm install --frozen-lockfile
pnpm run check:api
pnpm run typecheck
pnpm run lint
pnpm run test
pnpm run build
