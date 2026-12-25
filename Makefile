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

.PHONY: check fmt-check vet staticcheck test build run

check: fmt-check vet staticcheck test

fmt-check:
	@out="$$(gofmt -l $(GOFMT_DIRS))" || exit 1; \
	if [ -n "$$out" ]; then echo "gofmt needed on:"; echo "$$out"; exit 1; fi

vet:
	go vet ./...

staticcheck:
	go tool staticcheck ./...

test:
	go test ./...

build:
	CGO_ENABLED=1 go build -trimpath -ldflags '$(LDFLAGS)' -o bin/aiiotd ./cmd/aiiotd

run: build
	bin/aiiotd serve --config deploy/standalone/aiiot.yaml
