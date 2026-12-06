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

# App version stamped into production builds, e.g. `make build VERSION=1.2.3`.
# Empty means the default in internal/app (0.0.1-dev).
VERSION ?=
export VERSION
TASK_VARS := $(if $(VERSION),VERSION=$(VERSION))

.PHONY: help dev build dmg check-version clean distclean lint lint-go lint-frontend test install_lint deadcode

help: ## List targets
	@grep -E '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | \
		awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-14s\033[0m %s\n", $$1, $$2}'

dev: ## Run the app with hot reload
	wails3 task dev

# Checks VERSION through the environment, so its value never becomes part of
# a shell command before it has been validated.
check-version:
	@case "$$VERSION" in *[!0-9A-Za-z.+-]*) \
		echo "VERSION may only contain letters, digits, '.', '+' and '-'" >&2; exit 1;; esac

build: check-version ## Build a production binary into bin/ (set VERSION=x.y.z to stamp it)
	wails3 task build $(TASK_VARS)

DMG_DEST ?= $(HOME)/Desktop
# Display name for the macOS bundle and installer. Only the macOS package uses
# it; Linux packaging still expects the lowercase binary name.
MAC_APP_NAME := Codeograph

dmg: check-version ## Build the macOS .dmg into bin/ and copy it to DMG_DEST (set VERSION=x.y.z to stamp it)
	wails3 task darwin:package:dmg APP_NAME=$(MAC_APP_NAME) $(TASK_VARS)
	cp bin/$(MAC_APP_NAME).dmg "$(DMG_DEST)/"
	@echo "Copied $(MAC_APP_NAME).dmg to $(DMG_DEST)"

# main.go embeds frontend/dist, and go:embed fails on a missing or empty
# directory, so leave a placeholder to keep lint and test working.
clean: ## Remove build outputs (bin/, frontend/dist, Task cache)
	rm -rf bin .task frontend/dist
	mkdir -p frontend/dist
	touch frontend/dist/.gitkeep

distclean: clean ## Also remove frontend/node_modules
	rm -rf frontend/node_modules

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
