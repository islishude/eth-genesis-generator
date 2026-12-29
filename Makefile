APP := ethgen
CMD := ./cmd/ethgen
BIN_DIR := bin
BIN := $(BIN_DIR)/$(APP)
GO_PACKAGES := ./...

.PHONY: all help build install test lint format check smoke client-spec clean

help:
	@printf '%s\n' \
		'Targets:' \
		'  all      Build, check, lint and test without rewriting sources' \
		'  build    Build the CLI into $(BIN)' \
		'  install  Install the CLI with go install' \
		'  test     Run Go tests' \
		'  lint     Run go vet and golangci-lint' \
		'  format   Apply golangci-lint formatters' \
		'  check    Check formatting and module files' \
		'  smoke    Build and run init + generate in a temporary directory' \
		'  client-spec  Check both presets with Prysm and Lighthouse in Docker' \
		'  clean    Remove build output'

all: build check lint test

build:
	@mkdir -p $(BIN_DIR)
	go build -o $(BIN) $(CMD)

install:
	go install -trimpath -ldflags="-s -w" $(CMD)

test:
	go test $(GO_PACKAGES)

lint:
	go vet $(GO_PACKAGES)
	golangci-lint run --timeout 10m

format:
	golangci-lint fmt

check:
	golangci-lint fmt -d .
	go mod tidy -diff

smoke: build
	@set -eu; \
	tmpdir=$$(mktemp -d); \
	trap 'rm -rf "$$tmpdir"' EXIT; \
	$(BIN) init --out "$$tmpdir/devnet"; \
	$(BIN) generate --config "$$tmpdir/devnet/genesis.yaml" --out "$$tmpdir/artifacts"; \
	test -s "$$tmpdir/artifacts/execution/genesis.json"; \
	test -s "$$tmpdir/artifacts/consensus/genesis.ssz"; \
	test -s "$$tmpdir/artifacts/manifest.json"

# An interrupted go test can skip t.TempDir cleanup and leave validator keys.
client-spec: build
	@set -eu; \
	tmpdir=$$(mktemp -d); \
	trap 'rm -rf "$$tmpdir"' EXIT; \
	trap 'exit 1' INT TERM; \
	GOTMPDIR="$$tmpdir" go test -count=1 -v -run '^TestClientSpecs$$' ./internal/specdiff \
		-args -ethgen "$(abspath $(BIN))"

clean:
	rm -rf $(BIN_DIR)
