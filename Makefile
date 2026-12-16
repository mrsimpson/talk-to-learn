# Build and test entry points. See README.md.
GO ?= go
BIN := $(abspath bin)
VERSION ?= $(shell git describe --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -X main.version=$(VERSION)
# The arc42 CLI is pinned: the architecture documents and the architecture test use this version.
ARC42 ?= npx -y @doctc/arc42@0.38.0

.PHONY: all build run vet lint test arc42 arch docs docs-serve check pre-commit hooks clean
all: build

build:
	$(GO) build ./...
	$(GO) build -ldflags "$(LDFLAGS)" -o $(BIN)/talk-to-learn ./app

# Builds the binary and runs it against a local LLM server (needs OMLX_KEY).
run: build
	$(BIN)/talk-to-learn

vet:
	$(GO) vet ./...

# Formatting and static checks. golangci-lint runs too if it is installed.
lint:
	@unformatted="$$(gofmt -l app tests)"; \
	if [ -n "$$unformatted" ]; then echo "gofmt needed on:"; echo "$$unformatted"; exit 1; fi
	$(GO) vet ./...
	@if command -v golangci-lint >/dev/null 2>&1; then golangci-lint run ./...; fi

# The architecture documents are valid (strict: warnings and hints fail).
arc42:
	$(ARC42) --dir docs/architecture validate --strict

# Architecture: the documents are valid, and the code follows the building blocks and interfaces of
# docs/architecture/ (see .vibe/docs/design.md).
arch: arc42
	$(GO) test -count=1 ./tests/architecture/...

test:
	$(GO) test -count=1 ./...

check: lint test

# The documentation site (docs/site): the pages of the repository and the architecture, built into
# docs/site/dist. Needs Node.js. docs/developers/maintain-the-docs.md says how it works.
docs:
	cd docs/site && npm ci --no-audit --no-fund
	cd docs/site && npm run build

docs-serve: docs
	cd docs/site && npm run preview

# What the pre-commit hook runs. The tests include the architecture test.
pre-commit: lint arc42 test

# Install the versioned git hooks of .githooks (sets core.hooksPath of this repository).
hooks:
	git config core.hooksPath .githooks
	chmod +x .githooks/*

clean:
	rm -rf $(BIN)
