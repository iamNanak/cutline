# Cutline: everyday commands. `make help` lists them.
GO      ?= go
TOOL    := $(GO) tool -modfile=tools.mod
BIN     := bin/cutline
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)

.DEFAULT_GOAL := help

.PHONY: help
help: ## List commands
	@grep -hE '^[a-z][a-z-]*:.*## ' $(MAKEFILE_LIST) | awk 'BEGIN{FS=":.*## "}{printf "  %-12s %s\n", $$1, $$2}'

.PHONY: build
build: ## Build bin/cutline
	$(GO) build -ldflags "-X main.version=$(VERSION)" -o $(BIN) ./cmd/cutline

.PHONY: fmt
fmt: ## Format Go code
	$(TOOL) golangci-lint fmt ./...

.PHONY: vet
vet: ## go vet
	$(GO) vet ./...

.PHONY: lint
lint: ## golangci-lint (pinned in tools.mod)
	$(TOOL) golangci-lint run ./...

.PHONY: test
test: ## Unit tests with the race detector
	$(GO) test -race -count=1 ./...

.PHONY: cover
cover: ## Tests with a coverage report in coverage.out
	$(GO) test -race -count=1 -coverprofile=coverage.out ./...
	$(GO) tool cover -func=coverage.out | tail -1

.PHONY: boundaries
boundaries: ## Module boundary rules (tools/archcheck)
	$(GO) test -count=1 ./tools/archcheck/

.PHONY: modcheck
modcheck: ## Prove every module builds on its own
	./scripts/modcheck.sh

.PHONY: contracts
contracts: ## Regenerate contracts/ops.json from the operation registry
	$(GO) test ./cmd/cutline -run TestContractIsUpToDate -update -count=1

.PHONY: tidy-check
tidy-check: ## Fail if go.mod/go.sum are not tidy
	$(GO) mod tidy -diff

.PHONY: check-fast
check-fast: vet boundaries ## Quick gate while working

.PHONY: check
check: tidy-check vet lint test boundaries modcheck ## The full gate (CI and pre-push)

.PHONY: hooks
hooks: ## Install git hooks (lefthook)
	$(TOOL) lefthook install

.PHONY: doctor
doctor: build ## Check this computer's setup
	./$(BIN) doctor
