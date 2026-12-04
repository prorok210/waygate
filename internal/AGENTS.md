# Waygate Backend (`cmd/`, `internal/`) — Agent Instructions

Backend supplement to the root [`AGENTS.md`](../AGENTS.md) for all Go work under `cmd/` and `internal/`.

## Project Overview

The Waygate backend implements:

- **`waygated`** — lightweight control plane with isolated Admin/UI and Subscription HTTP listeners, SQLite (WAL) persistence, mTLS agent client, Xray/HAProxy configuration compiler, metrics collector, alert engine, Telegram bot, and IP rotation / provider manager.
- **`waygate-agent`** — lightweight node daemon exposing an mTLS HTTP/JSON API, dynamic core lifecycle management (`none` agent-first mode, `xray` with gRPC API, and `haproxy`), `/proc`/`/sys` host metrics collection, and isolated route probing.
- **`waygate-provider-example`** — reference implementation of an external VM/DNS provider plugin over JSON-over-stdio.

**Tech Stack:** Go 1.27 (`CGO_ENABLED=0`), `modernc.org/sqlite` (WAL), gRPC/Protobuf, `golang.org/x/crypto` (Argon2id), OpenAPI 3.0.3 (`kin-openapi` in tests only), `testify` + `mockery` (tests only), `golangci-lint`.

## Architecture

- `cmd/waygated/` — CLI subcommands (`serve`, `pki`, `reality`, `admin`, `backup`, `version`), composition root (`app.go`), service adapters (`adapters*.go`), SSE, and Telegram integration.
- `cmd/waygate-agent/` — node agent CLI and daemon startup (`serve`, `version`).
- `cmd/waygate-provider-example/` — reference external provider plugin.
- `internal/server/` — Admin/UI HTTP API (`/api/v1/*`), middleware, service interfaces (`interfaces.go`), listeners.
- `internal/sub/` — isolated read-only Subscription HTTP listener, subscription format renderers, and per-IP rate limiting.
- `internal/auth/` — Argon2id hashing, session lifecycle, CSRF protection, TOTP 2FA, auth rate limiting.
- `internal/store/` — SQLite WAL (separate RW and RO pools), versioned SQL migrations, CRUD repositories.
- `internal/crypto/` — AES-256-GCM encryption for sensitive columns (`*_enc`) using `master.key`.
- `internal/pki/` — internal ECDSA P-256 CA and mTLS certificate issuance, rotation, and status inspection.
- `internal/config/` — configuration loading and strict validation (JSON + `WAYGATE_*` env vars; CLI flag precedence is applied in `cmd/`).
- `internal/agent/` — agent HTTP server, dynamic `CoreController` (`CoreManager`: `none` agent-first mode, `xray`, `haproxy`) with fail-closed config apply, Xray gRPC client (`HandlerService`/`StatsService`) for live user sync and traffic stats, SSRF/DNS-rebinding guards, host metrics, and probers.
- `internal/core/` — control-plane `CoreDriver` registry (`xray`, `haproxy`) and graph compilation for `waygated`.
- `internal/xray/` — Xray configuration generation and validation, multi-hop chain compiler, REALITY keygen, and subscription endpoint extraction.
- `internal/sync/` — control-plane mTLS client to `waygate-agent` and cluster reconciliation.
- `internal/upstream/` — URI/WireGuard parser and outbound builder for external gateways (`external_gateways`).
- `internal/ipmgmt/` — IP health monitoring, rotation state machine, built-in providers, and external stdio plugin loader.
- `internal/metrics/` — metrics polling scheduler, retention cleanup, and alert rule engine.
- `internal/notify/` — Telegram notifications and read-only bot commands with SSRF protection.
- `internal/proto/` — shared JSON DTO contracts between `waygated` and `waygate-agent`.
- `internal/version/` — build metadata (`Version`, `Commit`, `BuildDate`).

## Development

- `make build` — build local `bin/waygated` and `bin/waygate-agent`.
- `make build-linux` — cross-compile static Linux binaries (`CGO_ENABLED=0`, `GOARCH=amd64|arm64`) into `dist/`.
- `make generate` — regenerate mocks with `mockery` (`.mockery.yaml`).
- `make generate-check` — verify zero uncommitted drift in `internal/**/mock_*_test.go`.
- `make lint` — run `golangci-lint` (`.golangci.yml`).
- `make test` — run `gofmt` check, `go vet ./...`, and `go test -race ./...`.
- When changing HTTP routes or schemas, update `docs/openapi.yaml` and `docs/API_CONTRACT.md`, then run `npm --prefix web run api:generate`.

## Code Conventions

- **Formatting & imports:** `gofmt` and `goimports` with local prefix `github.com/prorok210/waygate`.
- **`golangci-lint` thresholds (`.golangci.yml`):**
  - `cyclop`: max cyclomatic complexity `15`.
  - `gocognit`: cognitive complexity `< 25`.
  - `funlen`: max `80` lines and `55` statements (ignoring comments).
  - Enabled linters: `errcheck` (including type assertions), `errorlint`, `bodyclose`, `nilerr`, `noctx`, `gosec`, `govet`, `revive`, `staticcheck`, `gocritic`, `unconvert`, `unparam`, `misspell`, `testifylint`.
- **Error handling:** wrap errors with `%w`, inspect with `errors.Is`/`errors.As`, handle each error once (never log and return the same error), and never expose internal file paths, stack traces, or SQL errors in HTTP responses.
- **Contexts & resources:** propagate `context.Context` into all I/O, HTTP, and SQL calls (`noctx`), always close `resp.Body` (`bodyclose`), and set explicit timeouts.
- **Mocks:** generate mocks for `.mockery.yaml` interfaces strictly via `make generate`; never hand-edit `mock_*_test.go`.
- **Style & modularity:** avoid `init()`, mutable package globals, and `utils`/`helpers` packages; keep consumer-defined interfaces small.

## Engineering Rules

- **Production binary dependency hygiene:** dev/test packages (`testify`, `objx`, `kin-openapi`, `gorilla/mux`, `jsonschema`, `mockery`, `golangci`) must never enter the dependency graph of `cmd/waygated` or `cmd/waygate-agent`.
- **SQLite WAL:** preserve the split between the single-writer RW pool and read-only WAL pool (`query_only=ON`) with `foreign_keys=ON`; express schema changes as new versioned SQL migrations without modifying already-applied migrations.
- **Encryption & secrets:** store sensitive DB fields in `*_enc` columns (AES-256-GCM), hash admin passwords with Argon2id, and store session tokens as SHA-256 hashes only.
- **Network security:**
  - mTLS between `waygated` and `waygate-agent` enforces TLS 1.3, `RequireAndVerifyClientCert`, CN/SAN verification, and `SIGHUP` hot-reload.
  - `admin_listen`, `sub_listen`, and `listen_addr` (`waygate-agent`) default to loopback (`127.0.0.1`) and never bind publicly by default; `xray_grpc_addr` is strictly loopback.
  - All outbound HTTP calls (cloud/DNS providers, Telegram, probe URLs) must pass SSRF and DNS-rebinding guards.
- **Fail-closed config apply:** write candidates to a `0600`/`0640` temp file (refusing symlinks), run dry-run validation (`xray run -test` / `haproxy -c -f`), swap atomically, verify readiness, and immediately roll back to `last-good` on failure.
- **External provider plugins:** pass secrets strictly via `stdin` (never CLI args or env vars) and refuse symlinks or world-writable directories/executables.

## Testing

- All tests must pass under the race detector (`make test` -> `go test -race ./...`) with zero external network access.
- HTTP endpoint tests must cover `docs/openapi.yaml` contract validation, auth, CSRF, rate limiting, and error status boundaries.
- Critical paths (auth, mTLS, migrations, fail-closed config rollback, multi-hop chains, IP rotation, SSRF guards) require failure-mode and edge-case coverage.
- Run before opening a PR:
  - `make generate-check`
  - `make lint`
  - `make test`
  - Production dependency hygiene check (`go list -deps ./cmd/waygated ./cmd/waygate-agent`) whenever `go.mod` or imports change.

## Workflow

Follow the root [`AGENTS.md`](../AGENTS.md#workflow) process (mandatory worktree, PR template, up to 3 independent review waves until 0 findings).

Backend pre-PR checklist:
1. If HTTP API changed: `docs/openapi.yaml`, `docs/API_CONTRACT.md`, and `web/src/api/schema.generated.ts` are synchronized.
2. If mocked interfaces changed: `make generate` has been run and `make generate-check` is green.
3. `make lint`, `make test`, and `make gitleaks` (or full `make check`) are green.

## Skills

Use these skills for Go backend, SQLite, gRPC, and REST API tasks:

- **Go Style, Naming & Architecture:**
  - `golang-how-to` — idiomatic Go solutions and general best-practice routing across Go topics.
  - `golang-code-style` — line length, variable declarations, control-flow clarity, and comment discipline.
  - `golang-naming` — idiomatic naming for packages, constructors, interfaces, enums, errors, booleans, and tests.
  - `golang-structs-interfaces` — struct layout, embedding, method receivers, and consumer-side interface design.
  - `golang-design-patterns` — constructors, functional options, avoiding `init()`/globals, graceful shutdown, timeouts, and retries.
  - `golang-lint` — configuring and resolving `golangci-lint` findings cleanly without weakening rules.
- **Reliability, Concurrency & Security:**
  - `golang-error-handling` — error wrapping (`%w`), `errors.Is`/`As`, `errors.Join`, sentinel/custom errors, and structured logging.
  - `golang-context` — `context.Context` propagation, cancellation, deadlines, and request-scoped values.
  - `golang-concurrency` — goroutine lifecycles, channels, sync primitives, worker pools, and race-free coordination.
  - `golang-security` — cryptography, TLS/mTLS, input validation, SSRF/injection prevention, and secure file handling.
  - `golang-safety` — nil-safety, bounds checks, resource cleanup, and defensive Go practices.
- **Databases, Protocols & APIs:**
  - `golang-database` — `database/sql` patterns, parameterized queries, transactions, connection pooling, and SQLite access in Go.
  - `sqlite-best-practices` — SQLite WAL tuning, indexing, schema design, migrations, and concurrency hygiene.
  - `golang-grpc` — gRPC client/server design, timeouts, interceptors, and error handling for Xray gRPC integration.
  - `rest-api-design` — REST resource modeling, HTTP status codes, pagination, and backward-compatible API design.
  - `openapi-spec-generation` — maintaining accurate OpenAPI 3.0.3 contracts (`docs/openapi.yaml`).
- **Testing, Observability & Troubleshooting:**
  - `golang-testing` — table-driven tests, subtests, race detection, fuzzing, and deterministic test fixtures.
  - `golang-stretchr-testify` — idiomatic `testify/require`, `testify/assert`, and `mockery` patterns matching `testifylint`.
  - `golang-observability` — structured logging (`slog`), metrics, and diagnostic telemetry.
  - `golang-troubleshooting` — diagnosing deadlocks, race conditions, memory/goroutine leaks, and runtime failures.
- **Shared skills from root `AGENTS.md`:** `codebase-design`, `domain-modeling`, `tdd`, `diagnosing-bugs`, `code-review`, `pr`.
