# Build and test entry points for the S1 spike. See README.md.
GO ?= go
WHISPER_DIR := $(abspath ../../third_party/whisper.cpp)
WHISPER_BUILD := $(WHISPER_DIR)/build_go

# WHY: the paths go to cgo only, for the same reason as the main Makefile: as C_INCLUDE_PATH,
# CMake would take ggml/include for a built-in path of the compiler and drop it from the
# Objective-C files of the Metal backend on macOS. On Linux the metal and blas directories do
# not exist; a -L for a missing directory does no harm.
export CGO_CFLAGS := -O2 -g -I$(WHISPER_DIR)/include -I$(WHISPER_DIR)/ggml/include
export CGO_LDFLAGS := -O2 -g -L$(WHISPER_BUILD)/src -L$(WHISPER_BUILD)/ggml/src -L$(WHISPER_BUILD)/ggml/src/ggml-metal -L$(WHISPER_BUILD)/ggml/src/ggml-blas

.PHONY: test build run clean
# The pure analysis tests — no cgo, no model, no audio.
test:
	$(GO) test ./analysis/ -count=1

# The full harness (cgo against the pinned whisper.cpp build).
build:
	$(GO) build -o bin/s1 .

# Example: make run ARGS="-recordings ~/recordings/s1 -model ~/.local/share/agentic-office/models/ggml-small.bin"
run: build
	./bin/s1 $(ARGS)

clean:
	rm -rf bin