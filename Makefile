# Build and test entry points. See README.md.
GO ?= go
BIN := $(abspath bin)
VERSION ?= $(shell git describe --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -X main.version=$(VERSION)
# The arc42 CLI is pinned: the architecture documents and the architecture test use this version.
ARC42 ?= npx -y @doctc/arc42@0.39.0
# golangci-lint is pinned too, so that CI and every computer report the same (.golangci.yml).
GOLANGCI_VERSION ?= v2.14.0

# whisper.cpp is the STT engine behind app/voice/whisper (cgo); the binary links it statically. The
# commit is pinned — change it on purpose, never by a fresh clone.
WHISPER_DIR := $(abspath third_party/whisper.cpp)
WHISPER_BUILD := $(WHISPER_DIR)/build_go
WHISPER_REF ?= 727d3e7666485e12450746b523bfb4e7f057cc5e
# ON builds for the CPU of this computer (fastest, for local work). Every machine builds its own
# checkout, so no binary built with ON ever crosses to another CPU.
WHISPER_NATIVE ?= ON

# WHY: the include paths go to cgo only. As C_INCLUDE_PATH, CMake would take ggml/include for a
# built-in path of the compiler and drop it from the Objective-C files of the Metal backend on
# macOS. On Linux the metal and blas directories do not exist; a -L for a missing directory does
# no harm.
export CGO_CFLAGS := -O2 -g -I$(WHISPER_DIR)/include -I$(WHISPER_DIR)/ggml/include
export CGO_LDFLAGS := -O2 -g -L$(WHISPER_BUILD)/src -L$(WHISPER_BUILD)/ggml/src -L$(WHISPER_BUILD)/ggml/src/ggml-metal -L$(WHISPER_BUILD)/ggml/src/ggml-blas

.PHONY: all build run vet lint lint-tools test arc42 arch docs docs-serve check pre-commit hooks clean whisper
all: build

# Builds or verifies the pinned whisper.cpp checkout and its static libraries. Every go target
# depends on it: the cgo compile needs the headers and the libraries, and the go.mod replace needs
# the tree to exist.
third_party/whisper.cpp:
	git init -q $@
	git -C $@ fetch -q --depth 1 https://github.com/ggml-org/whisper.cpp.git $(WHISPER_REF)
	git -C $@ checkout -q FETCH_HEAD

whisper: third_party/whisper.cpp
	@head=$$(git -C $(WHISPER_DIR) rev-parse HEAD 2>/dev/null); \
	if [ "$$head" != "$(WHISPER_REF)" ]; then \
	  echo "whisper.cpp is at $$head; moving it to $(WHISPER_REF) and building from scratch"; \
	  git -C $(WHISPER_DIR) fetch -q --depth 1 https://github.com/ggml-org/whisper.cpp.git $(WHISPER_REF) && \
	  git -C $(WHISPER_DIR) checkout -q --force FETCH_HEAD && \
	  rm -rf $(WHISPER_BUILD); \
	fi
	@# CMake keeps the CPU options of the last build in its cache, so a change of WHISPER_NATIVE
	@# needs a new build directory.
	@if [ -d $(WHISPER_BUILD) ] && [ ! -f $(WHISPER_BUILD)/.native-$(WHISPER_NATIVE) ]; then \
	  echo "WHISPER_NATIVE changed to $(WHISPER_NATIVE); building whisper.cpp from scratch"; \
	  rm -rf $(WHISPER_BUILD); \
	fi
	cmake -S $(WHISPER_DIR) -B $(WHISPER_BUILD) -DCMAKE_BUILD_TYPE=Release -DBUILD_SHARED_LIBS=OFF -DGGML_NATIVE=$(WHISPER_NATIVE)
	touch $(WHISPER_BUILD)/.native-$(WHISPER_NATIVE)
	cmake --build $(WHISPER_BUILD) -j --target whisper

build: whisper
	$(GO) build ./...
	$(GO) build -ldflags "$(LDFLAGS)" -o $(BIN)/talk-to-learn ./app

# Builds the binary and runs it against a local LLM server (a local oMLX server needs no key; see docs/users/engine-configuration.md).
# Flags pass through ARGS: make run ARGS="-max-words 10 -level B2".
run: build
	$(BIN)/talk-to-learn $(ARGS)

vet: whisper
	$(GO) vet ./...

# Installs the pinned golangci-lint into GOBIN (or GOPATH/bin). CI runs it before the checks.
lint-tools:
	$(GO) install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_VERSION)

# Formatting and static checks. golangci-lint runs too if it is installed.
lint: whisper
	@unformatted="$$(gofmt -l app tests)"; \
	if [ -n "$$unformatted" ]; then echo "gofmt needed on:"; echo "$$unformatted"; exit 1; fi
	$(GO) vet ./...
	@if command -v golangci-lint >/dev/null 2>&1; then golangci-lint run ./...; fi

# The architecture documents are valid (strict: warnings and hints fail).
arc42:
	$(ARC42) --dir docs/architecture validate --strict

# Architecture: the documents are valid, and the code follows the building blocks and interfaces of
# docs/architecture/ (see .vibe/docs/design.md).
arch: arc42 whisper
	$(GO) test -count=1 ./tests/architecture/...

test: whisper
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
