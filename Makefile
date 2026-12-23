.PHONY: help docs-check web-install web-build web-check web-e2e test-db-up test-db-down test test-embedweb lint lint-embedweb generate generate-check coverage build-go build build-linux gitleaks check hooks clean

GO ?= go
NPM ?= npm
DOCKER ?= docker
GOARCH ?= amd64
WEB_TEST_SCRIPT ?= test
GO_COVERPROFILE ?=
WAYGATE_TEST_DATABASE_URL ?= postgres://waygate:waygate@127.0.0.1:55432/waygate_test?sslmode=disable
export WAYGATE_TEST_DATABASE_URL
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT ?= $(shell git rev-parse --short=12 HEAD 2>/dev/null || echo none)
BUILD_DATE ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
PKG_VERSION := github.com/prorok210/waygate/internal/version
LDFLAGS := -s -w -X $(PKG_VERSION).Version=$(VERSION) -X $(PKG_VERSION).Commit=$(COMMIT) -X $(PKG_VERSION).BuildDate=$(BUILD_DATE)
EMBEDWEB_PKGS := ./web ./internal/server ./cmd/waygated

help: ## Show available targets
	@awk 'BEGIN {FS = ":.*##"} /^[a-zA-Z0-9_-]+:.*##/ {printf "  %-16s %s\n", $$1, $$2}' $(MAKEFILE_LIST)

docs-check: ## Verify documentation hygiene, forbidden stale terms, and local links
	bash scripts/docs-check.sh

web-install: ## Install frontend dependencies from package-lock.json
	$(NPM) --prefix web ci

web-build: ## Build production TypeScript SPA into web/dist
	@if [ ! -d web/node_modules ]; then $(NPM) --prefix web ci; fi
	$(NPM) --prefix web run build

web-check: ## Run Web UI lint, format check, design-token check, OpenAPI drift check, typecheck, tests, and build
	@if [ ! -d web/node_modules ]; then $(NPM) --prefix web ci; fi
	$(NPM) --prefix web run lint
	$(NPM) --prefix web run format:check
	$(NPM) --prefix web run tokens:check
	$(NPM) --prefix web run api:check
	$(NPM) --prefix web run typecheck
	$(NPM) --prefix web run $(WEB_TEST_SCRIPT)
	$(NPM) --prefix web run test:verify:unit
	$(NPM) --prefix web run build

test-db-up: ## Start local ephemeral PostgreSQL 17 test container (127.0.0.1:55432)
	$(DOCKER) compose -f deploy/docker/docker-compose.test.yml up -d --wait

test-db-down: ## Stop and remove local PostgreSQL test container
	$(DOCKER) compose -f deploy/docker/docker-compose.test.yml down -v

web-e2e: build ## Run Playwright Chromium UI/UX E2E tests against live waygated
	@if [ ! -d web/node_modules ]; then $(NPM) --prefix web ci; fi
	WAYGATE_E2E_BIN="$(CURDIR)/bin/waygated" WAYGATE_E2E_AGENT_BIN="$(CURDIR)/bin/waygate-agent" WAYGATE_E2E_REBUILD=0 $(NPM) --prefix web run test:e2e

test: ## Run gofmt check, go vet, and go test -race (plus embedweb on affected packages)
	@unformatted="$$(gofmt -l cmd configs internal $(wildcard web/*.go))"; \
	if [ -n "$$unformatted" ]; then \
		echo "Unformatted Go files:"; \
		echo "$$unformatted"; \
		exit 1; \
	fi
	$(GO) vet ./...
	$(GO) test -race $(if $(strip $(GO_COVERPROFILE)),-coverprofile=$(GO_COVERPROFILE) -covermode=atomic) ./...
	@if [ -f web/dist/index.html ]; then \
		$(MAKE) test-embedweb; \
	fi

test-embedweb: ## Run go vet and targeted race tests with -tags embedweb (requires web/dist)
	@test -f web/dist/index.html || { echo "web/dist/index.html is missing; run 'make web-build' first" >&2; exit 1; }
	@set -e; \
	run_embed_test() { \
		pkg="$$1"; pattern="$$2"; \
		out="$$($(GO) test -tags embedweb -race -count=1 -run "$$pattern" "$$pkg" 2>&1)" || { printf '%s\n' "$$out"; exit 1; }; \
		printf '%s\n' "$$out"; \
		if printf '%s\n' "$$out" | grep -q 'no tests to run'; then \
			echo "embedweb filter $$pattern matched 0 tests in $$pkg" >&2; \
			exit 1; \
		fi; \
	}; \
	$(GO) vet -tags embedweb $(EMBEDWEB_PKGS); \
	$(GO) test -tags embedweb -race ./web; \
	run_embed_test ./internal/server '^TestSPAFallbackVsAPI404$$'; \
	run_embed_test ./cmd/waygated '^TestVersionSubcommand$$'; \
	run_embed_test ./cmd/waygated '^TestWaygatedEndToEndJourney$$'

lint: ## Run golangci-lint across Go packages (plus embedweb when web/dist exists)
	$(GO) tool -modfile=tools/go.mod golangci-lint run ./...
	@if [ -f web/dist/index.html ]; then \
		$(MAKE) lint-embedweb; \
	fi

lint-embedweb: ## Run golangci-lint with -tags embedweb on affected packages (requires web/dist)
	@test -f web/dist/index.html || { echo "web/dist/index.html is missing; run 'make web-build' first" >&2; exit 1; }
	$(GO) tool -modfile=tools/go.mod golangci-lint run --build-tags embedweb $(EMBEDWEB_PKGS)

generate: ## Generate test mocks with mockery and OpenAPI strict-server pilot code
	$(GO) tool -modfile=tools/go.mod mockery
	$(GO) tool -modfile=tools/go.mod oapi-codegen -config internal/server/gen/oapi-codegen.yaml docs/openapi.yaml

generate-check: ## Verify generated mocks and OpenAPI strict-server code have zero uncommitted drift
	$(GO) tool -modfile=tools/go.mod mockery
	$(GO) tool -modfile=tools/go.mod oapi-codegen -config internal/server/gen/oapi-codegen.yaml docs/openapi.yaml
	@if [ -n "$$(git status --porcelain -- 'internal/**/mock_*_test.go' 'internal/server/gen/*.gen.go')" ] || ! git diff --exit-code -- 'internal/**/mock_*_test.go' 'internal/server/gen/*.gen.go'; then \
		echo "Generated files are out of date; run 'make generate' and commit the changes." >&2; \
		exit 1; \
	fi

coverage: ## Run Go atomic race coverage and Web UI Vitest coverage
	$(GO) test -race -coverprofile=coverage.out -covermode=atomic ./...
	@$(GO) tool cover -func=coverage.out | tail -n 1
	@if [ ! -d web/node_modules ]; then $(NPM) --prefix web ci; fi
	$(NPM) --prefix web run test:coverage

build-go: ## Build local waygated (using existing web/dist) and waygate-agent binaries
	@test -f web/dist/index.html || { echo "web/dist/index.html is missing; run 'make web-build' first" >&2; exit 1; }
	@mkdir -p bin
	CGO_ENABLED=0 $(GO) build -trimpath -tags embedweb -ldflags "$(LDFLAGS)" -o bin/waygated ./cmd/waygated
	CGO_ENABLED=0 $(GO) build -trimpath -ldflags "$(LDFLAGS)" -o bin/waygate-agent ./cmd/waygate-agent

build: web-build ## Build local waygated (with embedded SPA) and waygate-agent binaries
	@$(MAKE) build-go

build-linux: web-build ## Cross-compile static Linux binaries (GOARCH=amd64|arm64) and dist/SHA256SUMS
	@mkdir -p dist
	CGO_ENABLED=0 GOOS=linux GOARCH=$(GOARCH) $(GO) build -trimpath -tags embedweb -ldflags "$(LDFLAGS)" -o dist/waygated-linux-$(GOARCH) ./cmd/waygated
	CGO_ENABLED=0 GOOS=linux GOARCH=$(GOARCH) $(GO) build -trimpath -ldflags "$(LDFLAGS)" -o dist/waygate-agent-linux-$(GOARCH) ./cmd/waygate-agent
	@cd dist && if command -v sha256sum >/dev/null 2>&1; then \
		sha256sum waygate*-linux-* > SHA256SUMS.tmp; \
	else \
		shasum -a 256 waygate*-linux-* > SHA256SUMS.tmp; \
	fi && mv SHA256SUMS.tmp SHA256SUMS

gitleaks: ## Scan full git history for secrets (excluding generated gh-pages bundles)
	@command -v gitleaks >/dev/null 2>&1 || { echo "gitleaks is required in PATH" >&2; exit 1; }
	gitleaks git --log-opts="--exclude=refs/heads/gh-pages --exclude=refs/remotes/*/gh-pages --all" --redact --no-banner .

check: docs-check web-check lint test gitleaks ## Run the full local verification gate

hooks: ## Install local pre-commit hook (blocks direct commits to main + runs gitleaks)
	@hook_path="$$(git rev-parse --git-path hooks/pre-commit)"; \
	mkdir -p "$$(dirname "$$hook_path")"; \
	cp scripts/pre-commit.sh "$$hook_path"; \
	chmod +x "$$hook_path"; \
	echo "Installed pre-commit hook at $$hook_path"

clean: ## Remove generated binaries, build outputs, and coverage reports
	rm -rf bin dist test-results web/dist web/coverage web/test-results web/playwright-report web/.verify web/storybook-static coverage.out coverage.html
