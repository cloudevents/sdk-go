# Keep this working on GNU make 3.81, the version macOS ships: no .ONESHELL,
# .SHELLFLAGS, $(file ...) or grouped targets.
SHELL := /bin/bash

GO_VERSION := $(shell sed -n 's/^go //p' v2/go.mod)

# The only pin: go-lint.yaml reads it through `make print-lint-version`.
GOLANGCI_LINT_VERSION := v2.12.2
GOLANGCI_LINT := go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)

MODULES := $(patsubst %/go.mod,%,$(shell git ls-files '*go.mod'))

# Targets run in the order listed: tidy-check must finish before the hack/ scripts
# run their own `go mod tidy`, and build and test touch the same modules.
.NOTPARALLEL:

.PHONY: all ci tidy-check tidy build test test-sql fmt lint conformance observability \
	integration integration-services integration-services-stop print-lint-version

all: tidy-check build test test-sql fmt lint

ci: all conformance observability integration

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

tidy:
	@for m in $(MODULES); do echo "--- $$m"; (cd "$$m" && go mod tidy) || exit 1; done

build:
	./hack/build-test.sh

test:
	./hack/unit-test.sh

test-sql:
	cd test/sql && go test -v -race -timeout 30s ./...

# The gofmt of the active toolchain; the one on PATH may be a different Go version.
fmt:
	@out=$$(git ls-files -z '*.go' | xargs -0 "$$(go env GOROOT)/bin/gofmt" -s -l) || exit 1; \
	if [ -n "$$out" ]; then \
		echo "Run 'gofmt -s -w' on:" >&2; echo "$$out" >&2; exit 1; \
	fi

# golangci-lint can't read export data from a Go newer than the one it was built with.
lint: export GOTOOLCHAIN ?= go$(GO_VERSION)
lint:
	cd v2 && $(GOLANGCI_LINT) run

conformance:
	git submodule sync && git submodule update --init
	./hack/conformance-test.sh

observability:
	./hack/observability-test.sh

# Needs the brokers from `make integration-services`.
integration:
	./hack/integration-test.sh

integration-services:
	./hack/run-integration-services.sh

integration-services-stop:
	./hack/run-integration-services.sh stop

print-lint-version:
	@echo $(GOLANGCI_LINT_VERSION)
