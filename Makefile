# Scute — development entry points.
#
# `make check` is the gate that CI runs: formatting, vet, tests and build.

GO        ?= go
BIN_DIR   ?= bin
SCUTE     := $(BIN_DIR)/scute
PKGS      := ./...
VERSION   ?= $(or $(shell git describe --tags --match 'v*' --abbrev=0 2>/dev/null | sed 's/^v//'),0.0.0-dev)
COMMIT    ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo none)
BUILD_DATE ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
LDFLAGS   := -s -w \
	-X github.com/ddosian/scute/internal/version.Version=$(VERSION) \
	-X github.com/ddosian/scute/internal/version.Commit=$(COMMIT) \
	-X github.com/ddosian/scute/internal/version.BuildDate=$(BUILD_DATE)

.PHONY: all build install test test-race test-integration coverage fmt fmt-check vet lint check clean help

all: build

## build: compile the scute binary into bin/scute
build:
	@mkdir -p $(BIN_DIR)
	$(GO) build -trimpath -ldflags '$(LDFLAGS)' -o $(SCUTE) ./cmd/scute

## install: install scute into GOBIN/GOPATH
install:
	$(GO) install -trimpath -ldflags '$(LDFLAGS)' ./cmd/scute

## test: run all Go tests (unit, integration, conformance goldens)
test:
	$(GO) test $(PKGS)

## test-race: run tests under the race detector
test-race:
	$(GO) test -race -count=1 $(PKGS)

## test-integration: run CLI and end-to-end tests
test-integration:
	$(GO) test -count=1 -v ./tests/integration/...

## coverage: write coverage.txt and print a summary
coverage:
	$(GO) test -covermode=atomic -coverprofile=coverage.txt $(PKGS)
	$(GO) tool cover -func=coverage.txt | tail -n 1

## fmt: format all Go code
fmt:
	$(GO) fmt $(PKGS)

## fmt-check: fail if any Go file is not gofmt-clean
fmt-check:
	@unformatted=$$(gofmt -l .); \
	if [ -n "$$unformatted" ]; then \
		echo "gofmt needed on:"; echo "$$unformatted"; exit 1; \
	fi

## vet: run go vet
vet:
	$(GO) vet $(PKGS)

## lint: run staticcheck if it is installed (optional, not required for CI)
lint:
	@if command -v staticcheck >/dev/null 2>&1; then \
		staticcheck $(PKGS); \
	else \
		echo "staticcheck not installed; skipping (see docs/DEVELOPMENT.md)"; \
	fi

## check: the full pre-commit / CI gate
check: fmt-check vet test build

## clean: remove build artifacts
clean:
	rm -rf $(BIN_DIR) coverage.txt coverage.html

## help: list targets
help:
	@grep -E '^## ' $(MAKEFILE_LIST) | sed 's/^## /  /'
