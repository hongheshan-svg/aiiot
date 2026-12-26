SHELL := /bin/bash

export GOPRIVATE := github.com/hongheshan-svg/*

MODULE  := github.com/hongheshan-svg/aiiot
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT  ?= $(shell git rev-parse --verify --short HEAD 2>/dev/null || echo unknown)
DATE    ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
LDFLAGS := -X $(MODULE)/internal/version.Version=$(VERSION) \
           -X $(MODULE)/internal/version.Commit=$(COMMIT) \
           -X $(MODULE)/internal/version.Date=$(DATE)

# Only our own Go trees: docs/reference and web may hold third-party sources.
GOFMT_DIRS := $(wildcard cmd internal test)

# The web console as the server embeds it; not committed.
CONSOLE := internal/api/console/build/site

.PHONY: check fmt-check vet staticcheck test e2e build build-demo run console \
        generate migration migration-baseline static-linux build-macos-static sim \
        real-trial voiceprint-test

check: fmt-check vet staticcheck test

fmt-check:
	@out="$$(gofmt -l $(GOFMT_DIRS))" || exit 1; \
	if [ -n "$$out" ]; then echo "gofmt needed on:"; echo "$$out"; exit 1; fi

vet:
	go vet ./...
	go vet -tags demo ./cmd/...

staticcheck:
	go tool staticcheck ./...
	go tool staticcheck -tags demo ./cmd/...

test:
	go test ./...

# Build the console for the real admin API, with compressed copies beside the
# text files. Needs Node and pnpm. `go build` alone works without and makes a
# server that has no console.
console:
	cd web/admin && pnpm install --frozen-lockfile && \
		VITE_BACKEND=http pnpm exec vite build --outDir ../../$(CONSOLE) --emptyOutDir
	find $(CONSOLE) -type f \( -name '*.js' -o -name '*.css' -o -name '*.svg' -o -name '*.json' \) -size +1k \
		-exec gzip -9 -n -k -f {} +

build: console
	CGO_ENABLED=1 go build -trimpath -ldflags '$(LDFLAGS)' -o bin/aiiotd ./cmd/aiiotd

# A server with fake vendors: conversations work without any vendor account.
# Never deploy it.
build-demo: console
	CGO_ENABLED=1 go build -tags demo -trimpath -ldflags '$(LDFLAGS)' -o bin/aiiotd-demo ./cmd/aiiotd

# End-to-end test: builds the demo server, sets it up with its operator commands
# and drives it with the simulator. Also part of `make test`. Set
# AIIOT_TEST_POSTGRES_DSN to run it on PostgreSQL too.
e2e:
	go test -count=1 -v ./test/e2e

run: build
	bin/aiiotd serve --config deploy/standalone/aiiot.yaml

# Device simulator: plays a xiaozhi device against a running server.
sim:
	CGO_ENABLED=1 go build -trimpath -ldflags '$(LDFLAGS)' -o bin/aiiot-sim ./cmd/aiiot-sim

# Try the real vendors with the credentials of a local file (docs/quickstart.md);
# ARGS=--fake checks the script itself with fake ones.
real-trial:
	tool/real-trial.sh $(ARGS)

# Regenerate the ent code after changing internal/infra/store/schema.
generate:
	go generate ./internal/infra/store

# Add a versioned migration for both databases: make migration name=add_device_label
# Needs Docker (a throwaway PostgreSQL) or AIIOT_DEV_POSTGRES_DSN.
migration: generate
	cd internal/infra/store && go run ./internal/migrategen -name $(name)

# Rewrite the single baseline migration. Only before the first release.
migration-baseline: generate
	cd internal/infra/store && go run ./internal/migrategen -reset

# Prove the fully static Linux link (amd64 and arm64) in an empty image. Needs Docker.
static-linux:
	deploy/build/build-static.sh

# macOS binary with libopus linked statically.
build-macos-static: console
	GO_LDFLAGS='$(LDFLAGS)' deploy/build/build-macos-static.sh ./cmd/aiiotd bin/aiiotd

# The speaker embedding service is a module of its own; the platform does not
# need it. VOICEPRINT_MODEL=<file> also runs the model (services/voiceprint/download-model.sh).
voiceprint-test:
	cd services/voiceprint && go vet ./... && go test ./...
