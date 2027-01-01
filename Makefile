.DEFAULT_GOAL := help

## Tool Versions

# renovate: datasource=github-releases depName=golangci/golangci-lint
GOLANGCI_LINT_VERSION ?= v2.15.0

# renovate: datasource=github-releases depName=gi8lino/dev-tools
DEV_TOOLS_VERSION ?= v0.9.0

# renovate: datasource=github-releases depName=kumbuka-me/cli
KUMBUKA_CLI_VERSION ?= v0.23.0
KUMBUKA_CLI := bin/.kumbuka/$(KUMBUKA_CLI_VERSION)/kumbuka-cli
KUMBUKA_CLI_ASSET ?= kumbuka-cli_{version}_{os}_{arch}.tar.gz

## End-to-end Compose Configuration

ifneq ($(filter e2e-oidc-%,$(MAKECMDGOALS)),)
E2E_PROJECT ?= warden-webui-oidc
E2E_WARDEN_PORT ?= 18181
E2E_WARDEN_MANAGEMENT_PORT ?= 18182
E2E_HOOKGLASS_PORT ?= 18190
E2E_WEBUI_PORT ?= 18192
E2E_WEBUI_MANAGEMENT_PORT ?= 18193
export E2E_KEYCLOAK_PORT ?= 18180
E2E_OVERLAY := -f test/e2e/compose.oidc.yaml
endif

E2E_PROJECT ?= warden-webui-e2e
E2E_COMPOSE_FILE ?= test/e2e/compose.yaml
# The standalone Warden stack publishes 18081, 18082 and 18090.
E2E_WARDEN_PORT ?= 18281
E2E_WARDEN_MANAGEMENT_PORT ?= 18282
E2E_HOOKGLASS_PORT ?= 18290
E2E_WEBUI_PORT ?= 18092
E2E_WEBUI_MANAGEMENT_PORT ?= 18093
E2E_STACK_TEST ?= 0
ifeq ($(E2E_STACK_TEST),1)
E2E_TEST_OVERLAY := -f test/e2e/compose.test.yaml
endif
E2E_COMPOSE := docker compose -p $(E2E_PROJECT) -f $(E2E_COMPOSE_FILE) $(E2E_OVERLAY) $(E2E_TEST_OVERLAY)

export E2E_WARDEN_PORT E2E_WARDEN_MANAGEMENT_PORT E2E_HOOKGLASS_PORT
export E2E_WEBUI_PORT E2E_WEBUI_MANAGEMENT_PORT

## Shared Development Tools

include bin/dev-tools.mk
include $(call dev-tools-module,tag)
include $(call dev-tools-module,port)
include $(call dev-tools-module,browser)
include $(call dev-tools-module,help)

## Project-local Tools

GOLANGCI_LINT := bin/.golangci-lint/$(GOLANGCI_LINT_VERSION)/golangci-lint
FAVICON_GENERATE := $(DEV_TOOLS_BIN)/favicon-generate
SVG_TO_PNG := $(DEV_TOOLS_BIN)/svg-to-png

## Build Configuration

BINARY ?= build/warden-webui
COMMAND ?= ./cmd/warden-webui
BUILD_VERSION ?= dev
LDFLAGS ?= -s -w -X main.Version=$(BUILD_VERSION)

## Local Development

WEBUI_ASSIGNED_PORT ?= $(call dev-port,webui)
WEBUI_MANAGEMENT_ASSIGNED_PORT ?= $(call dev-port,management)
WARDEN_ASSIGNED_PORT ?= $(call dev-port,warden)
WARDEN_MANAGEMENT_ASSIGNED_PORT ?= $(call dev-port,warden-management)
HOOKGLASS_ASSIGNED_PORT ?= $(call dev-port,hookglass)
DEV_WARDEN_URL = http://127.0.0.1:$(WARDEN_ASSIGNED_PORT)

LISTEN_ADDRESS ?= 127.0.0.1:$(WEBUI_ASSIGNED_PORT)
MANAGEMENT_LISTEN_ADDRESS ?= 127.0.0.1:$(WEBUI_MANAGEMENT_ASSIGNED_PORT)
PUBLIC_URL ?= http://127.0.0.1:$(WEBUI_ASSIGNED_PORT)
RUN_ARGS ?= --log-format=text --access-log --debug

.PHONY: modernize
modernize: ## Show Go code modernization opportunities.
	go fix -diff ./...

.PHONY: modernize-fix
modernize-fix: ## Apply Go code modernization fixes.
	go fix ./...

## Documentation Configuration

SITE_CONFIG ?= docs/site.yaml
SITE_PORT = $(call dev-port,site)
SITE_URL = http://127.0.0.1:$(SITE_PORT)/
BUILD_ARGS ?=

## Asset Configuration

LOGO_SOURCE ?= web/static/assets/warden-webui.svg
LOGO_PNG ?= web/static/assets/warden-webui.png
LOGO_PNG_WIDTH ?= 1200
FAVICON_SOURCE ?= $(LOGO_SOURCE)
FAVICON_DIR ?= web/static/assets
FAVICON_SIZES ?= 16x16 32x32

## SQLite Migration Consolidation

MIGRATION_DIR := internal/sqlite/migrations
MIGRATION_OUTPUT_DIR := build/migrations
MIGRATION_MERGE := scripts/db/merge_migrations.sh
MIGRATION_CLEANUP := scripts/db/cleanup_migrations.sh
MIGRATION_HELPER := scripts/db/baseline.py

##@ Migration

.PHONY: merge-migrations
merge-migrations: $(MIGRATION_MERGE) $(MIGRATION_HELPER) ## Generate and validate the next SQLite baseline without changing source migrations.
	$(MIGRATION_MERGE) --migrations "$(MIGRATION_DIR)" --output-dir "$(MIGRATION_OUTPUT_DIR)"

.PHONY: cleanup-migrations
cleanup-migrations: merge-migrations $(MIGRATION_CLEANUP) ## Replace old SQL migration files with the validated baseline.
	$(MIGRATION_CLEANUP) --migrations "$(MIGRATION_DIR)" --generated-dir "$(MIGRATION_OUTPUT_DIR)"

.PHONY: test-migrations
test-migrations: ## Run SQLite baseline generation and cleanup regression tests.
	PYTHONDONTWRITEBYTECODE=1 python3 -m unittest discover -s scripts/db -p 'test_*.py'

##@ Development

.PHONY: ports
ports: $(DEV_PORT) ## Print and persist the assigned local HTTP ports.
	@$(DEV_PORT) webui --port "$(WEBUI_ASSIGNED_PORT)" > /dev/null
	@$(DEV_PORT) management --port "$(WEBUI_MANAGEMENT_ASSIGNED_PORT)" > /dev/null
	@echo "Web UI:     $(PUBLIC_URL)/"
	@echo "Management: http://$(MANAGEMENT_LISTEN_ADDRESS)/healthz"
ifeq ($(strip $(WARDEN_WEBUI__WARDEN_URL)),)
	@$(DEV_PORT) warden --port "$(WARDEN_ASSIGNED_PORT)" > /dev/null
	@$(DEV_PORT) warden-management --port "$(WARDEN_MANAGEMENT_ASSIGNED_PORT)" > /dev/null
	@$(DEV_PORT) hookglass --port "$(HOOKGLASS_ASSIGNED_PORT)" > /dev/null
	@echo "Warden:     $(DEV_WARDEN_URL)/"
	@echo "Readiness:  http://127.0.0.1:$(WARDEN_MANAGEMENT_ASSIGNED_PORT)/readyz"
	@echo "Hookglass:  http://127.0.0.1:$(HOOKGLASS_ASSIGNED_PORT)/header"
endif

.PHONY: ports-reset
ports-reset: $(DEV_PORT) ## Clear saved ports after stopping local services.
	$(call run-tool,$(DEV_PORT),--reset)

.PHONY: download
download: dev-tools golangci-lint ## Download Go modules and pinned development tools.
	go mod download

.PHONY: build
build: ## Build the Warden Web UI binary.
	@mkdir -p "$(dir $(BINARY))"
	CGO_ENABLED=0 go build -trimpath -ldflags="$(LDFLAGS)" -o "$(BINARY)" "$(COMMAND)"

.PHONY: serve
serve: DATABASE ?= warden-webui.dev.db
serve: export WARDEN_WEBUI__SETUP_TOKEN ?= development-setup-token-0123456789abcdef
serve: export WARDEN_WEBUI__WARDEN_ADMIN_TOKEN ?= development-admin-token
serve: ports ## Run Warden Web UI with assigned ports.
	@WARDEN_WEBUI__WARDEN_URL="$(or $(WARDEN_WEBUI__WARDEN_URL),$(DEV_WARDEN_URL))" \
	go run "$(COMMAND)" \
		--listen-address="$(LISTEN_ADDRESS)" \
		--management-listen-address="$(MANAGEMENT_LISTEN_ADDRESS)" \
		--public-url="$(PUBLIC_URL)" \
		--database="$(DATABASE)" \
		$(RUN_ARGS)

# Release builds use the matching image. Unreleased clients need the same server commit.
WARDEN_MODULE := github.com/gi8lino/keycloak-warden
WARDEN_VERSION := $(shell awk '$$1 == "$(WARDEN_MODULE)" {print $$2}' go.mod)
WARDEN_DEFAULT := ghcr.io/gi8lino/keycloak-warden:$(WARDEN_VERSION)
ifneq ($(findstring -0.,$(WARDEN_VERSION)),)
WARDEN_DEFAULT := warden-local:$(WARDEN_VERSION)
endif
export WARDEN_IMAGE ?= $(WARDEN_DEFAULT)
export E2E_WARDEN_IMAGE ?= $(WARDEN_DEFAULT)

.PHONY: warden-image
warden-image:
	@set -eu; \
	context=$$(go list -m -f '{{.Dir}}' $(WARDEN_MODULE)); \
	if [ -z "$$context" ]; then \
		go mod download $(WARDEN_MODULE); \
		context=$$(go list -m -f '{{.Dir}}' $(WARDEN_MODULE)); \
	fi; \
	test -n "$$context"; \
	docker build --build-arg VERSION=$(WARDEN_VERSION) -t "$(WARDEN_DEFAULT)" "$$context"

DEV_COMPOSE = DEV_WARDEN_PORT=$(WARDEN_ASSIGNED_PORT) \
	DEV_MANAGEMENT_PORT=$(WARDEN_MANAGEMENT_ASSIGNED_PORT) \
	DEV_HOOKGLASS_PORT=$(HOOKGLASS_ASSIGNED_PORT) \
	docker compose -p warden-webui-dev -f test/e2e/compose.yaml -f dev/compose.yaml

.PHONY: dev-up
ifeq ($(WARDEN_IMAGE),warden-local:$(WARDEN_VERSION))
dev-up: warden-image
dev-up: export WARDEN_PULL_POLICY := never
endif
dev-up: export WARDEN_WEBUI__WARDEN_ADMIN_TOKEN ?= development-admin-token
dev-up: ports ## Start Warden and Hookglass on the saved development ports.
	@set -eu; \
	$(DEV_COMPOSE) up -d warden receiver; \
	for url in 127.0.0.1:$(WARDEN_MANAGEMENT_ASSIGNED_PORT)/readyz 127.0.0.1:$(HOOKGLASS_ASSIGNED_PORT)/healthz; do \
		curl -fsS --retry 30 --retry-delay 1 --retry-connrefused --max-time 2 "http://$$url" -o /dev/null || \
			{ $(DEV_COMPOSE) logs --tail=50; exit 1; }; \
	done; \
	curl -fsS --max-time 10 -H "Authorization: Bearer $$WARDEN_WEBUI__WARDEN_ADMIN_TOKEN" \
		"$(DEV_WARDEN_URL)/bans?page=1&state=overview" -o /dev/null || \
		{ echo "Cannot read the first ban page. Check WARDEN_IMAGE against go.mod and verify the admin token." >&2; exit 1; }

.PHONY: dev-down
dev-down: $(DEV_PORT) ## Stop development containers and keep SQLite data.
	$(DEV_COMPOSE) down

.PHONY: open
open: ports $(OPEN_BROWSER) ## Open the running Web UI.
	$(call run-tool,$(OPEN_BROWSER),"$(PUBLIC_URL)/")

.PHONY: run
ifeq ($(strip $(WARDEN_WEBUI__WARDEN_URL)),)
run: dev-up
endif
run: $(DEV_PORT) $(OPEN_BROWSER) ## Start dependencies, open the browser and run the local Web UI.
	@$(OPEN_BROWSER) "$(PUBLIC_URL)/" & \
	browser_pid=$$!; \
	trap 'kill "$$browser_pid" 2>/dev/null || true' EXIT; \
	$(MAKE) serve

.PHONY: seed
seed: $(DEV_PORT) ## Populate the local development stack with sample bans and incidents.
	@test -z "$$WARDEN_WEBUI__WARDEN_URL" && test "$$($(DEV_COMPOSE) port warden 8080)" = "127.0.0.1:$(WARDEN_ASSIGNED_PORT)" || \
		{ echo "Start the local Compose stack with make dev-up or make run before seeding." >&2; exit 1; }
	DEV_WARDEN_PORT=$(WARDEN_ASSIGNED_PORT) node dev/seed.mjs

.PHONY: clean
clean: ## Remove built binaries and coverage reports.
	rm -rf build
	rm -f coverage.out coverage.html

##@ Assets

$(FAVICON_GENERATE): | $(DEV_TOOLS_BIN)
	$(call download-dev-tool,favicon-generate,$@)

$(SVG_TO_PNG): | $(DEV_TOOLS_BIN)
	$(call download-dev-tool,svg-to-png,$@)

.PHONY: logo-png
logo-png: $(SVG_TO_PNG) $(LOGO_SOURCE) ## Generate a PNG version of the Web UI logo.
	$(call run-tool,$(SVG_TO_PNG),--width "$(LOGO_PNG_WIDTH)" "$(LOGO_SOURCE)" "$(LOGO_PNG)")

.PHONY: favicon
favicon: $(FAVICON_GENERATE) $(FAVICON_SOURCE) ## Generate Web UI favicons from the SVG logo.
	$(call run-tool,$(FAVICON_GENERATE),--apple-touch "$(FAVICON_SOURCE)" "$(FAVICON_DIR)" $(FAVICON_SIZES))

##@ Documentation

.PHONY: screenshots
screenshots: build ## Generate documentation screenshots using Playwright.
	WARDEN_SCREENSHOTS=1 E2E_WEBUI_BINARY="$(abspath $(BINARY))" \
		npx --no-install playwright test test/e2e/screenshots --workers=1 --output=build/screenshot-results

.PHONY: build-docs
build-docs: cli ## Build the production Kumbuka documentation site.
	$(call run-tool,$(KUMBUKA_CLI),build --config "$(SITE_CONFIG)" $(BUILD_ARGS))

.PHONY: serve-docs
serve-docs: $(DEV_PORT) $(OPEN_BROWSER) cli ## Serve, watch, and open the documentation locally.
	@(until curl --fail --silent --output /dev/null "$(SITE_URL)"; do sleep 0.2; done; \
		$(OPEN_BROWSER) "$(SITE_URL)") & \
	browser_pid=$$!; \
	trap 'kill "$$browser_pid" 2>/dev/null || true' EXIT; \
	$(KUMBUKA_CLI) serve \
		--config "$(SITE_CONFIG)" \
		--site-url "$(SITE_URL)" \
		--listen-address "127.0.0.1:$(SITE_PORT)"

##@ End-to-end Compose

.PHONY: e2e-up
e2e-up: ## Build Web UI and start the matching Warden image with Hookglass.
	@case "$$E2E_WARDEN_IMAGE" in warden-local:$(WARDEN_VERSION)) $(MAKE) warden-image;; esac
	$(E2E_COMPOSE) up --build --detach --remove-orphans
	@set -eu; \
	wait_ready() { \
		label="$$1"; url="$$2"; attempt=0; \
		until curl --fail --silent --output /dev/null --max-time 2 "$$url"; do \
			attempt=$$((attempt + 1)); \
			if [ "$$attempt" -ge 60 ]; then \
				printf 'Timed out waiting for %s (%s)\n' "$$label" "$$url" >&2; \
				$(E2E_COMPOSE) ps >&2; \
				$(E2E_COMPOSE) logs --tail=80 >&2; \
				exit 1; \
			fi; \
			sleep 2; \
		done; \
		printf '%s ready\n' "$$label"; \
	}; \
	wait_ready Warden "http://127.0.0.1:$(E2E_WARDEN_MANAGEMENT_PORT)/readyz"; \
	wait_ready Hookglass "http://127.0.0.1:$(E2E_HOOKGLASS_PORT)/healthz"; \
	wait_ready 'Warden Web UI' "http://127.0.0.1:$(E2E_WEBUI_MANAGEMENT_PORT)/readyz"
	@printf '\nWeb UI:    http://127.0.0.1:$(E2E_WEBUI_PORT)/\n'
	@printf 'Setup:     http://127.0.0.1:$(E2E_WEBUI_PORT)/setup\n'
	@printf 'Token:     development-setup-token-0123456789abcdef (demo only)\n'
	@printf 'Hookglass: http://127.0.0.1:$(E2E_HOOKGLASS_PORT)/header (webhook receiver)\n'
	@printf 'Warden:    http://127.0.0.1:$(E2E_WARDEN_PORT)/\n'
	@printf 'Logs:      make $(if $(E2E_OVERLAY),e2e-oidc-logs,e2e-logs)\n'
	@printf 'Stop:      make $(if $(E2E_OVERLAY),e2e-oidc-down,e2e-down)\n'

.PHONY: e2e-logs
e2e-logs: ## Follow the local end-to-end stack logs.
	$(E2E_COMPOSE) logs --follow --tail=100

.PHONY: e2e-down
e2e-down: ## Stop the stack without deleting SQLite data.
	$(E2E_COMPOSE) down --remove-orphans

.PHONY: e2e-reset
e2e-reset: ## Stop the stack and delete its dedicated SQLite volumes.
	$(E2E_COMPOSE) down --volumes --remove-orphans

.PHONY: e2e-oidc-up
e2e-oidc-up: e2e-up ## Start the local Keycloak OIDC end-to-end stack.
	@printf 'Keycloak login: operator / test-provider-password (demo only)\n'

.PHONY: e2e-oidc-logs
e2e-oidc-logs: e2e-logs ## Follow the OIDC end-to-end stack logs.

.PHONY: e2e-oidc-down
e2e-oidc-down: e2e-down ## Stop the OIDC end-to-end stack.

.PHONY: e2e-oidc-reset
e2e-oidc-reset: e2e-reset ## Delete the OIDC end-to-end stack and SQLite volumes.

.PHONY: e2e-test test-e2e
e2e-test: test-e2e
test-e2e: ## Reset the local E2E stack and test WebUI against the real Warden API.
	$(MAKE) e2e-reset E2E_STACK_TEST=1
	$(MAKE) e2e-up E2E_STACK_TEST=1
	npx --no-install playwright test test/e2e/stack --workers=1 --output=build/e2e-test-results

.PHONY: e2e-auth-test test-e2e-auth
e2e-auth-test: test-e2e-auth
test-e2e-auth: build ## Exercise local, trusted-proxy, and Keycloak browser login and UI behavior.
	E2E_WEBUI_BINARY="$(abspath $(BINARY))" npx --no-install playwright test test/e2e/auth --workers=3 --output=build/auth-test-results

##@ Testing

.PHONY: test
test: ## Run Go tests.
	go test -count=1 -timeout=3m ./...

.PHONY: test-race
test-race: ## Run Go tests with the race detector.
	go test -race -count=1 -timeout=3m ./...

.PHONY: cover
cover: ## Generate and view Go test coverage.
	go test -coverpkg=./... -coverprofile=coverage.out -covermode=atomic -count=1 -timeout=3m ./...
	go tool cover -html=coverage.out

##@ Formatting

.PHONY: fmt
fmt: ## Format Go source code.
	go fmt ./...

.PHONY: check-format
check-format: ## Verify Go source formatting and whitespace.
	@set -eu; unformatted="$$(gofmt -l cmd internal web)"; \
	if [ -n "$$unformatted" ]; then \
		printf 'Go files need formatting:\n%s\n' "$$unformatted"; \
		exit 1; \
	fi
	git diff --check

##@ Linting

.PHONY: vet
vet: ## Run Go static analysis.
	go vet ./...

.PHONY: lint
lint: lint-go ## Run Go linters.

.PHONY: lint-go
lint-go: golangci-lint ## Run golangci-lint.
	$(call run-tool,$(GOLANGCI_LINT),run)

.PHONY: lint-fix
lint-fix: golangci-lint ## Run golangci-lint and apply fixes.
	$(call run-tool,$(GOLANGCI_LINT),run --fix)

.PHONY: check
check: check-format vet test-race test-migrations ## Run formatting, vet, race, and migration checks.

.PHONY: verify
verify: check lint ## Run all local checks.

##@ Dependencies

.PHONY: dev-tools
dev-tools: $(DEV_PORT) $(DEV_TAG) $(OPEN_BROWSER) $(MAKE_HELP) $(GO_INSTALL_TOOL) ## Download the pinned shared development tools.

$(GOLANGCI_LINT): $(GO_INSTALL_TOOL)
	@mkdir -p "$(dir $@)"
	@$(GO_INSTALL_TOOL) \
		--target "$@" \
		--package github.com/golangci/golangci-lint/v2/cmd/golangci-lint \
		--tool-version "$(GOLANGCI_LINT_VERSION)"

.PHONY: golangci-lint
golangci-lint: $(GOLANGCI_LINT) ## Install the pinned golangci-lint version.

$(KUMBUKA_CLI): $(GITHUB_RELEASE_INSTALL)
	@mkdir -p "$(dir $@)"
	@$(GITHUB_RELEASE_INSTALL) \
		--repo kumbuka-me/cli \
		--tag "$(KUMBUKA_CLI_VERSION)" \
		--asset "$(KUMBUKA_CLI_ASSET)" \
		--binary kumbuka-cli \
		--target "$@"

.PHONY: cli
cli: $(KUMBUKA_CLI) ## Download the pinned Kumbuka CLI release.
