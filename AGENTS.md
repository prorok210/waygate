# Waygate — Agent Instructions

Shared guidelines for working on Waygate. Before modifying domain-specific code, read the corresponding local guide:

- Backend (Go: `cmd/`, `internal/`): [`internal/AGENTS.md`](internal/AGENTS.md)
- Frontend (React / TypeScript: `web/`): [`web/AGENTS.md`](web/AGENTS.md)

## Project Overview

Waygate is a self-hosted management system for multi-hop VPN and proxy infrastructure:

- **Control Plane (`waygated`)** — coordinates Active-Standby leadership via PostgreSQL session-level advisory locks (`internal/cluster/`), provides break-glass CLI recovery (`waygated auth reset-totp|unlock-admin`), supports WebAuthn passkeys and scoped personal access tokens (`wg_pat_*`), and manages nodes, 1–16 hop routing chains (with failover/`urltest` pools and multi-protocol transit), reusable routing profiles, users, access groups, multi-format subscriptions with optional HWID device binding, managed HTTPS mirrors, external gateways, telemetry, alerts, read-only Telegram updates, IP health checks, and Cloudflare DNS sync.
- **Node Agent (`waygate-agent`)** — per-node daemon speaking HTTP/JSON over TLS 1.3 mTLS (outbound reverse tunnel or legacy direct mode), supervising **Xray**, **sing-box**, **HAProxy**, or agent-only `none`, serving mirrors, running probes, and collecting host metrics.
- **Web UI (`web/`)** — administrative SPA console (EN / RU) for cluster operations, nodes, chains, gateways, users, subscriptions, mirrors, alerts, settings, and audit logging.

**Tech Stack:** Go 1.27 (`CGO_ENABLED=0`), PostgreSQL 16+ (`pgx/v5`), OpenAPI 3.0.3, React 19, TypeScript 5.9, Vite, Tailwind CSS v4, TanStack (Router, Query, Form), Vitest, Storybook 11, Playwright.

## Repository Layout

- `cmd/` — binary entrypoints (`waygated`, `waygate-agent`) and composition root.
- `internal/` — Go backend domain logic and services. See [`internal/AGENTS.md`](internal/AGENTS.md).
- `web/` — React + TypeScript SPA, design tokens, Storybook, MSW mocks, visual UI verifier, and Playwright E2E suite. See [`web/AGENTS.md`](web/AGENTS.md).
- `docs/` — [`GETTING_STARTED.md`](docs/GETTING_STARTED.md), [`ARCHITECTURE.md`](docs/ARCHITECTURE.md), [`DEPLOYMENT.md`](docs/DEPLOYMENT.md), [`API.md`](docs/API.md), [`SECURITY_MODEL.md`](docs/SECURITY_MODEL.md), and [`openapi.yaml`](docs/openapi.yaml).
- `configs/` — reference configuration examples validated by AST tests.
- `deploy/` — hardened systemd units (`systemd/`), cloud-init node template (`cloud-init/`), packaging scripts (`packaging/`), and multi-arch Dockerfiles (`docker/`).
- `scripts/` — helper and gate scripts (`quickstart.sh`, `install-agent.sh`, `pre-commit.sh`, `docs-check.sh`).
- `tools/` — isolated `go.mod` for dev tools (`golangci-lint`, `mockery`, `oapi-codegen`).

`docs/openapi.yaml` is the single source of truth for the Admin HTTP contract (`/api/v1/*`).

## Code Conventions

- Always read existing code and documentation before editing; match local module conventions.
- Keep HTTP API changes synchronized end-to-end: backend handler -> `docs/openapi.yaml` -> `make generate` + `npm --prefix web run api:generate` -> frontend & tests.
- Write real, verifiable tests. Never add placeholder tests or weaken/delete existing assertions to make tests pass.
- Use only reserved addresses in examples, tests, fixtures, and docs: RFC 5737 (`192.0.2.0/24`, `198.51.100.0/24`, `203.0.113.0/24`), RFC 3849 (`2001:db8::/32`), ULA (`fd00:db8::/48`), RFC 1918 (`10.250.0.0/24`, `172.28.240.0/28`), and `example.com`.
- Stack-specific rules live in [`internal/AGENTS.md`](internal/AGENTS.md) and [`web/AGENTS.md`](web/AGENTS.md).

## Engineering Rules

- **Zero secrets or real data:** never include secrets, real IPs, real domains, tokens, keys, passwords, TOTP seeds, mTLS certificates, or live dumps in Git, commits, PRs, issues, logs, or replies.
- **Filesystem security:** create secret, credential, and key files (`master.key`, `database.url`, PKI keys, runtime configs) atomically with `0600` permissions (directories `0700`) and refuse to follow symlinks.
- **Network isolation:** `admin_listen` (default `127.0.0.1:8090`), `sub_listen` (default `127.0.0.1:8091`), and legacy direct-mode `waygate-agent` (`listen_addr` default `127.0.0.1:9223`; `reverse` mode opens no inbound port) default to loopback; explicit wildcard/IP binds and `trusted_proxies` CIDRs are opt-in. Internal proxy core APIs (Xray gRPC `127.0.0.1:10085`, sing-box `clash_api` `127.0.0.1:9090`) remain loopback-only. `sub_listen` is read-only with zero admin routes.
- **Safe mutations:** mutating operations (applying Xray, sing-box, or HAProxy configs, upstream/gateway changes, DNS sync) validate before applying and explicitly roll back on failure.
- **Honest reporting:** report only actually modified files and commands that were truly executed.

## Testing & Verification

Run `make help` for the complete target list. Required gates:

- `make test-db-up` / `make test-db-down` — start/stop ephemeral local PostgreSQL 17 test container (`127.0.0.1:55432`).
- `make check` — full baseline gate (`docs-check` + `web-check` + `lint` + `test` + `gitleaks`).
- `make generate-check` — verify zero uncommitted drift in `mockery`-generated mocks and `oapi-codegen` output (`internal/server/gen/*.gen.go`).

**Mandatory rule for frontend changes:** verification must never stop at `make web-check`. Any UI change requires Storybook (`npm --prefix web run test:stories`, `build-storybook`), the visual UI verifier (`npm --prefix web run verify:ui -- --base origin/main`), and Playwright E2E (`make web-e2e`) covering realistic user scenarios and edge cases. See [`web/AGENTS.md`](web/AGENTS.md).

## Workflow

1. **Feature branch / isolated worktree:** develop on a dedicated branch from the latest `origin/main` (preferring an isolated `git worktree`). Never commit directly to `main`.
2. **PR-only changes:** direct pushes to `main`, force pushes, bypassing hooks (`--no-verify`), and history rewrites on `main` are forbidden. Update feature branches using `git merge origin/main`.
3. **Design & verification:** keep `docs/openapi.yaml` synced for HTTP changes, implement with test coverage, and pass all required verification suites.
4. **Open PR from template:** push the feature branch and open a PR against `main` using [`.github/PULL_REQUEST_TEMPLATE.md`](.github/PULL_REQUEST_TEMPLATE.md) (`Summary`, `Evidence`, `Merge Danger`).
5. **Review & merge:** address all review findings, re-verify checks, and merge only via PR. Roll back merged changes via a separate revert PR without rewriting `main` history.

> Local/private agent workflow overrides (not tracked in Git) may be stored in gitignored `AGENTS.local.md` or `.local/`.
