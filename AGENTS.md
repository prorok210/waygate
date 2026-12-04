# Waygate — Agent Instructions

Shared guidelines for working on Waygate. Before modifying domain-specific code, read the corresponding local guide:

- Backend (Go: `cmd/`, `internal/`): [`internal/AGENTS.md`](internal/AGENTS.md)
- Frontend (React / TypeScript: `web/`): [`web/AGENTS.md`](web/AGENTS.md)

## Project Overview

Waygate is a lightweight, self-hosted management system for Xray and HAProxy proxy infrastructure. It consists of three main components:

- **Control Plane (`waygated`)** — central service managing nodes, multi-hop routing chains (`1..16` hops), users, multi-format subscriptions (VLESS, Sing-box, Clash/Mihomo, customizable HTML portal with QR), external gateways, telemetry, alerts, Telegram notifications, and IP rotation.
- **Node Agent (`waygate-agent`)** — lightweight per-node daemon accepting commands over mTLS, validating and applying Xray/HAProxy configurations, running route probes, and collecting host metrics.
- **Web UI (`web/`)** — administrative SPA console (EN / RU) for cluster operations, users, chains, gateways, providers, alerts, settings, and audit logging.

**Tech Stack:** Go 1.27, SQLite (WAL), gRPC/Protobuf, OpenAPI 3.0.3, React 19, TypeScript 5.9, Vite, Tailwind CSS v4, TanStack (Router, Query, Table, Form), Vitest, Storybook 11, Playwright.

## Architecture

- `cmd/` — binary entrypoints (`waygated`, `waygate-agent`, and `waygate-provider-example`) and dependency wiring (composition root).
- `internal/` — Go backend domain logic and services. See [`internal/AGENTS.md`](internal/AGENTS.md).
- `web/` — React + TypeScript SPA, design tokens, Storybook, MSW mocks, visual UI verifier, and Playwright E2E suite. See [`web/AGENTS.md`](web/AGENTS.md).
- `docs/` — architecture docs (`ARCHITECTURE.md`, `CHAINS_ARCHITECTURE.md`, `PROVIDER_PLUGINS.md`), API contract (`API_CONTRACT.md`, `openapi.yaml`), and UI/UX specifications (`ui-ux-design/`).
- `configs/` — reference configuration examples and validation tests.
- `scripts/` — helper scripts (including `pre-commit.sh`).
- `tools/` — isolated `go.mod` for dev tools (`golangci-lint`, `mockery`).

`docs/openapi.yaml` is the single source of truth for the HTTP contract between backend and frontend.

## Development

Run commands from the project root via `Makefile`:

- `make help` — list all available targets.
- `make hooks` — install the local `pre-commit` hook (blocks direct commits to `main` and runs `gitleaks`).
- `make web-install` — install frontend dependencies (`npm --prefix web ci`).
- `make build` — build local `bin/waygated` and `bin/waygate-agent` binaries with the current frontend bundle.
- `make build-linux` — cross-compile static Linux binaries into `dist/` with `SHA256SUMS` (`GOARCH=amd64|arm64`).
- `make generate` — regenerate Go test mocks via `mockery`.
- `npm --prefix web run dev` — start the Vite dev server (use `VITE_API_MOCKS=on` for standalone deterministic MSW mocks).
- `npm --prefix web run storybook` — start the local Storybook server on port `6006`.
- `npm --prefix web run api:generate` — regenerate TypeScript API types from `docs/openapi.yaml`.
- `make clean` — remove build outputs, verification caches, and coverage reports.

## Code Conventions

- Always read existing code and documentation before editing; match local module conventions.
- Keep HTTP API changes synchronized end-to-end: backend handler -> `docs/openapi.yaml` -> `npm --prefix web run api:generate` -> frontend & tests.
- Write real, verifiable tests. Never add fake tests, stubs, or empty packages for appearance, and never weaken or delete existing assertions to make tests pass.
- Use only reserved addresses in examples, tests, fixtures, and docs: RFC 5737 (`192.0.2.0/24`, `198.51.100.0/24`, `203.0.113.0/24`), RFC 3849 (`2001:db8::/32`), ULA (`fd00:db8::/48`), RFC 1918 (`10.250.0.0/24`, `172.28.240.0/28`), and `example.com`.
- Stack-specific rules live in [`internal/AGENTS.md`](internal/AGENTS.md) and [`web/AGENTS.md`](web/AGENTS.md).

## Engineering Rules

- **Zero secrets or real data:** never include secrets, real IPs, real domains, tokens, keys, passwords, TOTP seeds, mTLS certificates, or live dumps in Git, commits, PRs, issues, logs, or replies.
- **Filesystem security:** create secret, database, and key files atomically with `0600` permissions (directories `0700`) and refuse to follow symlinks.
- **Network isolation:** the Admin/UI listener must never bind publicly by default (default `127.0.0.1:8090`; explicit wildcard/IP binds and `trusted_proxies` CIDRs are opt-in via config), while the internal Xray gRPC API remains strictly loopback-only (`127.0.0.1:10085`). The Subscription listener is strictly read-only and exposes zero admin routes.
- **Fail-closed mutations:** all mutating operations (applying Xray/HAProxy configs, IP rotation, upstream/gateway changes) validate before applying and explicitly roll back on failure.
- **Honest reporting:** report only actually modified files and commands that were truly executed.

## Testing

Core local verification gate and domain checks:

- `make check` — full baseline gate (`web-check` + `lint` + `test` + `gitleaks`).
- `make lint` — run `golangci-lint` across all Go packages.
- `make test` — run `gofmt` check, `go vet`, and `go test -race ./...` (offline, no external network calls).
- `make generate-check` — verify zero uncommitted drift in `mockery`-generated mocks.
- `make web-check` — ESLint, Prettier, design-token checks, OpenAPI drift check, `tsc`, Vitest unit tests, and production frontend build.
- `make web-e2e` — Playwright Chromium UI/UX E2E tests against the built `bin/waygated`.
- `make coverage` — generate Go (`-race -covermode=atomic`) and Web UI (Vitest) coverage reports.
- `make gitleaks` — scan the entire Git history for leaked secrets.

**Mandatory rule for frontend changes:** verification must never stop at `make web-check`. Any UI change requires running Storybook (`npm --prefix web run test:stories`, `build-storybook`), the visual UI verifier (`npm --prefix web run verify:ui`), and Playwright UI E2E tests (`make web-e2e`) covering realistic user scenarios and edge cases. See [`web/AGENTS.md`](web/AGENTS.md).

## Workflow

1. **Isolated worktree (mandatory):** execute every task strictly inside a dedicated `git worktree` (or Orca worktree) on a new feature branch created from the latest `origin/main`. Never work directly on `main`.
2. **PR-only changes:** direct commits or pushes to `main`, `force push`, deleting `main`, bypassing hooks (`--no-verify`), and administrative bypasses are forbidden. Update feature branches using `git merge origin/main`.
3. **Design & implementation:** for new features and non-trivial changes, establish the design first (`brainstorming`), implement (preferring test-first via `tdd`), and run all relevant verification suites (`make check`, `make generate-check`, plus Storybook, `verify:ui`, and `make web-e2e` for UI changes).
4. **Open PR from template:** after code and checks are green, push the feature branch and open a PR against `main` using the `pr` skill template (`.github/PULL_REQUEST_TEMPLATE.md`: `Summary`, `Evidence`, `Merge Danger`).
5. **Independent review in waves (until 0 findings, max 3 waves):**
   - Run an independent two-axis review (`code-review`: Standards + Spec in separate subagents with fresh context).
   - Fix every finding, re-run checks, and start the next review wave.
   - Repeat until **0 findings**, up to a maximum of **3 waves**.
   - If findings remain after wave 3, stop patching incrementally, rethink the approach, and redo the PR cleanly.
6. **Merging PRs:**
   - By default, once review reaches 0 findings and checks are green, **ask the user** before merging.
   - **Exception:** small bugfixes and minor local features that do not require manual user review may be merged immediately after 0 review findings and green checks.
7. **Reverts:** roll back merged changes only via a separate revert PR without rewriting `main` history.

## Skills

Use installed skills at the appropriate stage (always read the skill's `SKILL.md` before applying it):

- **Design, Architecture & API Contracts:**
  - `brainstorming` — explore requirements and design options before building new features or changing behavior.
  - `codebase-design` — design deep modules, clean boundaries, interfaces, and testability.
  - `domain-modeling` — sharpen domain terminology, `GLOSSARY.md`, and ADRs.
  - `rest-api-design` — RESTful endpoint design, HTTP semantics, status codes, pagination, and versioning.
  - `openapi-spec-generation` — authoring and maintaining clean OpenAPI 3.0.3 specifications (`docs/openapi.yaml`).
  - `prototype` — build a throwaway prototype to validate state models or UI concepts.
  - `research` — investigate technical topics, docs, and APIs against primary sources.
- **Development & Debugging:**
  - `tdd` — test-first feature development and bug fixing (red-green-refactor) and integration testing.
  - `diagnosing-bugs` — structured root-cause diagnosis for hard bugs and performance regressions.
- **PRs, Review & Orchestration:**
  - `pr` — format Pull Request descriptions (`Summary`, `Evidence`, `Merge Danger`).
  - `code-review` — independent two-axis review (Standards + Spec) via parallel subagents.
  - `orca-cli` — manage Orca worktrees, terminals, and embedded browser when working in Orca.
  - `orchestration` — coordinate separate Orca worker agents when cross-agent review or isolated workspaces are needed.
- **Domain-specific skills:**
  - Go backend, SQLite & gRPC — see [`internal/AGENTS.md`](internal/AGENTS.md#skills).
  - Frontend, UI/UX & Playwright — see [`web/AGENTS.md`](web/AGENTS.md#skills).
