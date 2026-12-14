# Waygate — Agent Instructions

Shared guidelines for working on Waygate. Before modifying domain-specific code, read the corresponding local guide:

- Backend (Go: `cmd/`, `internal/`): [`internal/AGENTS.md`](internal/AGENTS.md)
- Frontend (React / TypeScript: `web/`): [`web/AGENTS.md`](web/AGENTS.md)

## Project Overview

Waygate is a lightweight, self-hosted management system for VPN and proxy infrastructure. It consists of three main components:

- **Control Plane (`waygated`)** — central service managing nodes, multi-hop routing chains (`1..16` hops), users, multi-format subscriptions (VLESS, Sing-box, Clash/Mihomo, customizable HTML portal with QR), external gateways, telemetry, alerts, Telegram notifications, and IP rotation.
- **Node Agent (`waygate-agent`)** — lightweight per-node daemon accepting commands over mTLS or reverse-tunnel enrollment, validating and applying modular proxy core configurations (Xray, HAProxy), running route probes, and collecting host metrics.
- **Web UI (`web/`)** — administrative SPA console (EN / RU) for cluster operations, users, chains, gateways, providers, alerts, settings, and audit logging.

**Tech Stack:** Go 1.27, PostgreSQL 16+ (`pgx/v5`), gRPC/Protobuf, OpenAPI 3.0.3, React 19, TypeScript 5.9, Vite, Tailwind CSS v4, TanStack (Router, Query, Table, Form), Vitest, Storybook 11, Playwright.

## Architecture

- `cmd/` — binary entrypoints (`waygated`, `waygate-agent`, and `waygate-provider-example`) and dependency wiring (composition root).
- `internal/` — Go backend domain logic and services. See [`internal/AGENTS.md`](internal/AGENTS.md).
- `web/` — React + TypeScript SPA, design tokens, Storybook, MSW mocks, visual UI verifier, and Playwright E2E suite. See [`web/AGENTS.md`](web/AGENTS.md).
- `docs/` — architecture docs (`ARCHITECTURE.md`, `CHAINS_ARCHITECTURE.md`, `PROVIDER_PLUGINS.md`, `ROADMAP.md`) and API contract (`API_CONTRACT.md`, `openapi.yaml`).
- `configs/` — reference configuration examples and validation tests.
- `deploy/` — hardened systemd units (`systemd/`), cloud-init node template (`cloud-init/`), and multi-arch Dockerfiles (`docker/`).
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

- `make test-db-up` / `make test-db-down` — start or stop the ephemeral local PostgreSQL 17 test container (`127.0.0.1:55432`, `tmpfs`) used by `make test` and `make web-e2e`.
- `make check` — full baseline gate (`web-check` + `lint` + `test` + `gitleaks`).
- `make lint` — run `golangci-lint` across all Go packages.
- `make test` — run `gofmt` check, `go vet`, and `go test -race ./...` against local PostgreSQL (`WAYGATE_TEST_DATABASE_URL`, zero external network calls).
- `make generate-check` — verify zero uncommitted drift in `mockery`-generated mocks.
- `make web-check` — ESLint, Prettier, design-token checks, OpenAPI drift check, `tsc`, Vitest unit tests, and production frontend build.
- `make web-e2e` — Playwright Chromium UI/UX E2E tests against the built `bin/waygated`.
- `make coverage` — generate Go (`-race -covermode=atomic`) and Web UI (Vitest) coverage reports.
- `make gitleaks` — scan the entire Git history for leaked secrets.

**Mandatory rule for frontend changes:** verification must never stop at `make web-check`. Any UI change requires running Storybook (`npm --prefix web run test:stories`, `build-storybook`), the visual UI verifier (`npm --prefix web run verify:ui`), and Playwright UI E2E tests (`make web-e2e`) covering realistic user scenarios and edge cases. See [`web/AGENTS.md`](web/AGENTS.md).

## Workflow

1. **Feature branch / isolated worktree:** develop on a dedicated branch created from the latest `origin/main` (preferring an isolated `git worktree`). Never commit directly to `main`.
2. **PR-only changes:** direct pushes to `main`, force pushes, bypassing hooks (`--no-verify`), and history rewrites on `main` are forbidden. Update feature branches using `git merge origin/main`.
3. **Design & verification:** for non-trivial changes, agree on architecture/API contract first (`docs/openapi.yaml` for HTTP changes), implement with test coverage, and run all required verification suites (`make check`, `make generate-check`, plus Storybook, `verify:ui`, and `make web-e2e` for UI changes).
4. **Open PR from template:** after code and checks are green, push the feature branch and open a PR against `main` using [`.github/PULL_REQUEST_TEMPLATE.md`](.github/PULL_REQUEST_TEMPLATE.md) (`Summary`, `Evidence`, `Merge Danger`).
5. **Review & merge:** address all review findings, re-verify checks, and merge only via PR. Roll back merged changes via a separate revert PR without rewriting `main` history.

> Local/private agent workflow overrides (not tracked in Git) may be stored in gitignored `AGENTS.local.md` or `.local/`.
