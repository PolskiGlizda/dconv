# dconv — universal data-format converter
# ─────────────────────────────────────────
# Targets: build  test  lint  clean  install  completions

MODULE  := github.com/PolskiGlizda/dconv
BINARY  := dconv
VERSION := $(shell git describe --tags --always --dirty 2>/dev/null || echo "dev")
LDFLAGS := -ldflags "-s -w -X $(MODULE)/cmd.Version=$(VERSION)"

# Default target.
.PHONY: all
all: build

# ── Build ─────────────────────────────────────────────────────────────────────

.PHONY: build
build:
	go build $(LDFLAGS) -o $(BINARY) .

# Build for all common platforms.
.PHONY: build-all
build-all:
	GOOS=linux   GOARCH=amd64 go build $(LDFLAGS) -o dist/$(BINARY)-linux-amd64   .
	GOOS=linux   GOARCH=arm64 go build $(LDFLAGS) -o dist/$(BINARY)-linux-arm64   .
	GOOS=darwin  GOARCH=amd64 go build $(LDFLAGS) -o dist/$(BINARY)-darwin-amd64  .
	GOOS=darwin  GOARCH=arm64 go build $(LDFLAGS) -o dist/$(BINARY)-darwin-arm64  .
	GOOS=windows GOARCH=amd64 go build $(LDFLAGS) -o dist/$(BINARY)-windows-amd64.exe .

# ── Test ──────────────────────────────────────────────────────────────────────

.PHONY: test
test:
	go test ./... -v

.PHONY: test-short
test-short:
	go test ./... -short

# ── Lint ──────────────────────────────────────────────────────────────────────

.PHONY: lint
lint:
	golangci-lint run ./...

# ── Install ───────────────────────────────────────────────────────────────────

.PHONY: install
install:
	go install $(LDFLAGS) .

# ── Shell completions (generated into ./completions/) ─────────────────────────

.PHONY: completions
completions: build
	mkdir -p completions
	./$(BINARY) --completions bash > completions/$(BINARY).bash
	./$(BINARY) --completions zsh  > completions/_$(BINARY)
	./$(BINARY) --completions fish > completions/$(BINARY).fish

# ── Clean ─────────────────────────────────────────────────────────────────────

.PHONY: clean
clean:
	rm -f $(BINARY)
	rm -rf dist/ completions/

# ── Help ──────────────────────────────────────────────────────────────────────

.PHONY: help
help:
	@echo "dconv $(VERSION)"
	@echo ""
	@echo "Targets:"
	@echo "  build        Build $(BINARY) for the current platform"
	@echo "  build-all    Cross-compile for Linux/macOS/Windows (AMD64 + ARM64)"
	@echo "  test         Run all tests with -v"
	@echo "  test-short   Run tests with -short flag"
	@echo "  lint         Run golangci-lint"
	@echo "  install      go install to \$$GOPATH/bin"
	@echo "  completions  Generate shell completion scripts"
	@echo "  clean        Remove build artefacts"
