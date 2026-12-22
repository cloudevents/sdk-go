# Before every push:                         make
# After changing a protocol (needs Docker):  make integration
# When make reports a problem:               make fmt, make tidy
#
# Keep this working on GNU make 3.81, the version macOS ships: no .ONESHELL,
# .SHELLFLAGS, $(file ...) or grouped targets.
SHELL := /bin/bash

GO_VERSION := $(shell sed -n 's/^go //p' v2/go.mod)

# The only pin: go-lint.yaml reads it through `make print-lint-version`.
GOLANGCI_LINT_VERSION := v2.12.2
GOLANGCI_LINT := go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)

MODULES := $(patsubst %/go.mod,%,$(shell git ls-files '*go.mod'))

# The gofmt of the active toolchain; the one on PATH may be a different Go version.
# conformance/ is a submodule, so its files aren't ours to format.
GOFMT := find . -name '*.go' -not -path './conformance/*' -print0 | xargs -0 "$$(go env GOROOT)/bin/gofmt" -s

# Targets run in the order listed: tidy-check must finish before the hack/ scripts
# run their own `go mod tidy`, and build and test touch the same modules.
.NOTPARALLEL:

.PHONY: all fmt tidy integration \
	ci fresh integration-services integration-services-stop \
	tidy-check fmt-check lint build test conformance observability print-lint-version

all: tidy-check fmt-check lint build test

fmt:
	@$(GOFMT) -l -w

tidy:
	@for m in $(MODULES); do echo "--- $$m"; (cd "$$m" && go mod tidy) || exit 1; done

# Starts its own brokers, replacing any that `make integration-services` left running,
# and stops them even when a test fails.
integration:
	@trap './hack/run-integration-services.sh stop' EXIT; \
	./hack/run-integration-services.sh && ./hack/integration-test.sh

## Occasional

ci: all conformance observability integration

# Same as `make`, but re-runs every test instead of reusing Go's cached results.
fresh:
	@GOFLAGS="$$(go env GOFLAGS) -count=1" $(MAKE) all

# Brokers that stay up, for running single packages in test/integration.
integration-services:
	./hack/run-integration-services.sh

integration-services-stop:
	./hack/run-integration-services.sh stop

## Steps of the targets above, and what CI calls

# Writes nothing. Run `make tidy` to apply the fixes it reports.
tidy-check:
	@failed=""; \
	for m in $(MODULES); do \
		(cd "$$m" && go mod tidy -diff >/dev/null) || failed="$$failed $$m"; \
	done; \
	if [ -n "$$failed" ]; then \
		echo "go.mod/go.sum not tidy in:$$failed" >&2; \
		echo "Run 'make tidy' and commit what your change needs." >&2; \
		exit 1; \
	fi

fmt-check:
	@out=$$($(GOFMT) -l) || exit 1; \
	if [ -n "$$out" ]; then \
		echo "Run 'make fmt' to format:" >&2; echo "$$out" >&2; exit 1; \
	fi

# golangci-lint can't read export data from a Go newer than the one it was built with.
lint: export GOTOOLCHAIN ?= go$(GO_VERSION)
lint:
	cd v2 && $(GOLANGCI_LINT) run

build:
	./hack/build-test.sh

# unit-test.sh skips everything under test/, so the SQL suite runs here.
test:
	./hack/unit-test.sh
	cd test/sql && go test -v -race -timeout 30s ./...

conformance:
	git submodule sync && git submodule update --init
	./hack/conformance-test.sh

observability:
	./hack/observability-test.sh

print-lint-version:
	@echo $(GOLANGCI_LINT_VERSION)
