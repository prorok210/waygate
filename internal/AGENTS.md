# Waygate Backend (`cmd/`, `internal/`) — Agent Instructions

Backend supplement to the root [`AGENTS.md`](../AGENTS.md) for all Go work under `cmd/` and `internal/`.

## Project Overview

The Waygate backend implements:

- **`waygated`** — control plane with isolated Admin/UI, Subscription, and Agent Reverse-Tunnel listeners, PostgreSQL persistence (`pgxpool`), HTTP/JSON mTLS agent client, **Xray / sing-box / HAProxy** configuration compiler, Managed Subscription Mirrors & ACME cert orchestration, metrics collector, alert engine, Telegram notifier/bot, and DNS sync *(legacy VM providers / IP rotation / stdio plugin loader are deprecated and scheduled for removal)*.
- **`waygate-agent`** — node daemon communicating over HTTP/JSON TLS 1.3 mTLS (`reverse` outbound tunnel via `tls://`/`wss://` + `yamux`, or legacy `listen` mode), dynamic core lifecycle management (`none`, `xray`, `singbox`, `haproxy`), embedded `ProcessSupervisor` and `CoreInstaller`, HTTPS subscription mirrors, `/proc`/`/sys` host metrics, and isolated route probing.
- **`waygate-provider-example`** — deprecated reference external provider plugin over JSON-over-stdio.

**Tech Stack:** Go 1.27 (`CGO_ENABLED=0`), PostgreSQL 16+ (`github.com/jackc/pgx/v5`), local loopback gRPC/Protobuf (agent <-> Xray `127.0.0.1:10085` only), `golang.org/x/crypto` (Argon2id), OpenAPI 3.0.3 (`kin-openapi` in tests only), `testify` + `mockery` (tests only), `golangci-lint`.

## Package Map

- `cmd/waygated/` — CLI (`serve`, `migrate`, `pki`, `reality`, `admin`, `version`), composition root (`app.go`), service adapters (`adapters*.go`), tunnel wiring, SSE, and Telegram integration.
- `cmd/waygate-agent/` — node agent CLI and daemon (`serve`, `join`, `version`).
- `cmd/waygate-provider-example/` — deprecated reference external provider plugin.
- `internal/agent/` — mTLS HTTP/JSON agent server (`/agent/v1/*`), `CoreController` (`none`, `xray`, `singbox`, `haproxy`), `ProcessSupervisor`, `CoreInstaller`, mirror server, local Xray gRPC / sing-box `clash_api` clients, SSRF guards, host metrics, and probers.
- `internal/auth/` — Argon2id hashing, session lifecycle, CSRF protection, TOTP 2FA, auth rate limiting, and audit logger.
- `internal/certs/` — unified ACME account management, authoritative NS DNS-01 TXT propagation verification, TLS-ALPN-01 challenges, shared X.509/key-sealing helpers, managed node TLS cert orchestration, and leak-free ref-counted locks/backoff.
- `internal/config/` — configuration loading and validation (JSON + `WAYGATE_*` env vars; CLI flag precedence is applied in `cmd/`).
- `internal/core/` — control-plane `CoreDriver` registry (`xray`, `singbox`, `haproxy`) and graph compilation for `waygated`.
- `internal/crypto/` — AES-256-GCM encryption (`*_enc` columns, with AAD on newer `BYTEA` columns) using `master.key`.
- `internal/ipmgmt/` — IP health monitoring, Cloudflare DNS sync, and deprecated VM providers / IP rotation / external stdio plugin loader.
- `internal/metrics/` — metrics polling scheduler, retention cleanup, and alert rule engine.
- `internal/notify/` — Telegram alert notifications, bot commands (`/start`, `/help`, `/menu`, `/status`, `/nodes`, `/alerts`), and interactive menu callbacks with SSRF protection.
- `internal/pki/` — internal ECDSA P-256 CA and mTLS certificate issuance, rotation, and status inspection.
- `internal/proto/` — shared HTTP/JSON DTO contracts between `waygated` and `waygate-agent`.
- `internal/ratelimit/` — stdlib-only sliding-window IP rate limiter shared by auth and tunnel enrollment.
- `internal/server/` — Admin/UI HTTP API (`/api/v1/*`), middleware, SSE hub, mirror proxy, SPA handler, and service interfaces (`interfaces.go`).
- `internal/store/` — PostgreSQL (`pgxpool`), advisory-locked versioned SQL migrations (`migrations/`), CRUD repositories, and isolated PG test helper (`storetest/`).
- `internal/sub/` — isolated read-only Subscription HTTP listener, format renderers (VLESS, sing-box, Clash, Xray JSON, HTML portal, JSON), and per-IP rate limiting.
- `internal/sync/` — control-plane mTLS agent client (direct + reverse tunnel), cluster reconciliation, staged apply, managed mirror orchestration (decoupled health vs renewal loops), and thin node TLS cert adapters over `internal/certs`.
- `internal/tunnel/` — reverse-tunnel TLS 1.3 / `wss://` + inner mTLS + `yamux` registry with isolated control-plane RPC vs per-node/global `SubProxy` stream budgets, and one-time node enrollment (`POST /agent/enroll`).
- `internal/upstream/` — URI/WireGuard parser and outbound builder for `external_gateways`.
- `internal/version/` — build metadata (`Version`, `Commit`, `BuildDate`).
- `internal/xray/` — Xray/sing-box config generation and validation, multi-hop chain compiler, REALITY keygen, and subscription endpoint extraction.

## Code Conventions

- **Formatting & linting:** `gofmt` and `goimports` with local prefix `github.com/prorok210/waygate`. Authoritative linter list and complexity thresholds (`cyclop`, `gocognit`, `funlen`, etc.) live in [`.golangci.yml`](../.golangci.yml).
- **HTTP API sync:** when changing HTTP routes or schemas, update [`docs/openapi.yaml`](../docs/openapi.yaml) (and [`docs/API.md`](../docs/API.md) if cross-endpoint invariants or `/agent/v1/*` routes change), then run `npm --prefix web run api:generate`.
- **Error handling:** wrap errors with `%w`, inspect with `errors.Is`/`errors.As`, handle each error once (never log and return the same error), and never expose internal file paths, stack traces, or SQL errors in HTTP responses.
- **Contexts & resources:** propagate `context.Context` into all I/O, HTTP, and SQL calls, always close `resp.Body`, and set explicit timeouts.
- **Mocks:** generate mocks for `.mockery.yaml` interfaces exclusively via `make generate`; never hand-edit `mock_*_test.go`.
- **Style & modularity:** avoid `init()`, mutable package globals, and `utils`/`helpers` packages; keep consumer-defined interfaces small.

## Engineering Rules

- **Production binary dependency hygiene:** dev/test packages (`testify`, `objx`, `kin-openapi`, `gorilla/mux`, `jsonschema`, `mockery`, `golangci`) and banned embedded-DB drivers enforced by [`.github/workflows/ci.yml`](../.github/workflows/ci.yml) must never enter the dependency graph of `cmd/waygated` or `cmd/waygate-agent`; `cmd/waygate-agent` must never import `internal/store`, `internal/auth`, or `jackc/pgx`.
- **PostgreSQL & migrations:** use parameterized `$1..$N` queries through `*pgxpool.Pool` with `TimeZone=UTC`, explicit row-level locking (`FOR UPDATE`) or atomic conditional SQL for concurrent mutations, and express schema changes as new versioned SQL migrations without modifying already-applied migrations.
- **Encryption & secrets:** store sensitive DB fields in `*_enc` columns (AES-256-GCM), hash admin passwords with Argon2id, and store session tokens as SHA-256 hashes only.
- **mTLS & outbound safety:** control-plane <-> agent HTTP/JSON transport enforces TLS 1.3, `RequireAndVerifyClientCert`, CN/SAN verification, and `SIGHUP` hot-reload; outbound HTTP calls (DNS/cloud providers, Telegram, probes, ACME) must pass SSRF and DNS-rebinding guards.
- **Safe core config apply:** write candidates to a `0600` temp file (refusing symlinks), run dry-run validation (`xray run -test` / `sing-box check` / `haproxy -c -f`), swap atomically, verify readiness, and immediately roll back to `last-good` on failure.
- **External provider plugins (deprecated):** pass secrets only via `stdin` (never CLI args or env vars) and refuse symlinks or world-writable directories/executables.

## Testing & Pre-PR Checklist

- All tests must pass under the race detector (`make test` -> `go test -race ./...`) with zero external network access.
- HTTP endpoint tests must cover `docs/openapi.yaml` contract validation, auth, CSRF, rate limiting, and error status boundaries.
- Critical paths (auth, mTLS, migrations, core config rollback, multi-hop chains, managed mirrors, SSRF guards) require failure-mode and edge-case coverage.
- Follow the root [`AGENTS.md`](../AGENTS.md#workflow) PR workflow and verify before opening a PR:
  1. HTTP API changes have synchronized `docs/openapi.yaml`, `docs/API.md` (if applicable), and `web/src/api/schema.generated.ts`.
  2. `make generate-check` is green if mocked interfaces changed.
  3. `make check` (`docs-check`, `web-check`, `lint`, `test`, `gitleaks`) is green; re-check `go list -deps ./cmd/waygated ./cmd/waygate-agent` whenever `go.mod` or imports change.
