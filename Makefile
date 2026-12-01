# Makefile for vanxpi-autoterm-controller (debug targets removed)

# Binary settings
BIN_DIR := bin
UNIFIED_BINARY := vanxpi-autoterm-controller

# Default goal: run the debug target when `make` is invoked without args
.DEFAULT_GOAL := run

.PHONY: build run test clean

# Lazy (=) so git only runs when a target expands LDFLAGS.
VERSION = $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS = -X github.com/vanxpi/vanxpi-autoterm-controller/internal/version.Version=$(VERSION)

build:
	@mkdir -p $(BIN_DIR)
	@echo "Building $(UNIFIED_BINARY) $(VERSION)";
	@go build -ldflags "$(LDFLAGS)" -o $(BIN_DIR)/$(UNIFIED_BINARY) ./

run: build
	@echo "Starting $(UNIFIED_BINARY)";
	@DEBUG=1 $(BIN_DIR)/$(UNIFIED_BINARY)

test:
	@go test ./...

clean:
	@go clean
	@rm -f $(BIN_DIR)/$(UNIFIED_BINARY)