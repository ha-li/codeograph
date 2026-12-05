# Codeograph developer tasks.
# Wraps the Wails Taskfile for dev/build, and adds lint, test and deadcode.

GOBIN ?= $(shell go env GOPATH)/bin

GOLANGCI_LINT_VERSION ?= v2.15.0
DEADCODE_VERSION      ?= latest

GOLANGCI_LINT := $(GOBIN)/golangci-lint
DEADCODE      := $(GOBIN)/deadcode

# Go packages to check. build/ holds Wails platform stubs (iOS, Android)
# that only compile for those targets, so leave them out.
GO_PKGS := $(shell go list ./... | grep -v '/build/')
GO_DIRS := $(shell go list -f '{{.Dir}}' ./... | grep -v '/build/')

.DEFAULT_GOAL := help

.PHONY: help dev build lint lint-go lint-frontend test install_lint deadcode

help: ## List targets
	@grep -E '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | \
		awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-14s\033[0m %s\n", $$1, $$2}'

dev: ## Run the app with hot reload
	wails3 task dev

build: ## Build a production binary into bin/
	wails3 task build

lint: lint-go lint-frontend ## Lint Go and type-check the frontend

lint-go:
	$(GOLANGCI_LINT) run $(GO_DIRS)

lint-frontend: frontend/node_modules
	cd frontend && npx tsc --noEmit

test: ## Run Go tests with the race detector
	go test -race -count=1 $(GO_PKGS)

install_lint: ## Install golangci-lint and deadcode into GOBIN
	go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)
	go install golang.org/x/tools/cmd/deadcode@$(DEADCODE_VERSION)

deadcode: ## Report unreachable Go functions
	$(DEADCODE) -test .

frontend/node_modules: frontend/package.json
	cd frontend && npm install
	@touch $@
