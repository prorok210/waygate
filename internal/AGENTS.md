# Waygate Backend (`cmd/`, `internal/`) — Agent Instructions

Backend supplement to the root [`AGENTS.md`](../AGENTS.md) for all Go work under `cmd/` and `internal/`.

## Project Overview

The Waygate backend implements:

- **`waygated`** — control plane with isolated Admin/UI, Subscription, and Agent Reverse-Tunnel listeners, PostgreSQL persistence (`pgxpool`), HTTP/JSON mTLS agent client, **Xray / sing-box / HAProxy** configuration compiler, Managed Subscription Mirrors & ACME cert orchestration, host-native IP auto-detection & drift tracking, metrics collector, alert engine, read-only Telegram notifier/bot, IP health monitor, and Cloudflare DNS sync.
- **`waygate-agent`** — node daemon communicating over HTTP/JSON TLS 1.3 mTLS (`reverse` outbound tunnel via `tls://`/`wss://` + `yamux`, or legacy `listen` mode), dynamic core lifecycle management (`none`, `xray`, `singbox`, `haproxy`), embedded `ProcessSupervisor`, `GenericCoreManager`, and `CoreInstaller`, HTTPS subscription mirrors, host public IPv4/IPv6 detection, `/proc`/`/sys` host metrics, and isolated route probing.

**Tech Stack:** Go 1.27 (`CGO_ENABLED=0`), PostgreSQL 16+ (`github.com/jackc/pgx/v5`), Go stdlib `h2c` gRPC framing + local protobuf wire codec (`internal/agent/h2cgrpc`, agent <-> loopback `127.0.0.1:10085` only, zero `google.golang.org/grpc` or `google.golang.org/protobuf` dependencies), `golang.org/x/crypto` (Argon2id), `golang.org/x/sync` (DAG wave fan-out), OpenAPI 3.0.3 (`kin-openapi` in tests only), `testify` + `mockery` (tests only), `golangci-lint`.

## Package Map

- `cmd/waygated/` — thin CLI (`serve`, `migrate`, `pki`, `crypto`, `reality`, `admin`, `version`), composition root (`app.go`), tunnel wiring, SSE, Telegram integration, and thin adapter bindings to `internal/service/*`.
- `cmd/waygate-agent/` — node agent CLI and daemon (`serve`, `join`, `version`).
- `internal/agent/` — mTLS HTTP/JSON agent server (`/agent/v1/*`), `CoreController` (`none`, `xray`, `singbox`, `haproxy`), shared `GenericCoreManager`, `ProcessSupervisor`, `CoreInstaller`, mirror server, host public IPv4/IPv6 detection, stdlib `h2c` gRPC framing (`internal/agent/h2cgrpc/`), sing-box `clash_api` client, SSRF guards, host metrics, and probers.
- `internal/auth/` — Argon2id hashing, 3-role RBAC (`owner`/`operator`/`viewer`), session lifecycle, CSRF protection, TOTP 2FA, step-up verification, and redacted audit logger.
- `internal/certs/` — unified ACME account management, authoritative NS DNS-01 TXT propagation verification, TLS-ALPN-01 challenges, shared X.509/key-sealing helpers, managed node TLS cert orchestration, and leak-free ref-counted locks/backoff.
- `internal/config/` — configuration loading and validation (JSON + `WAYGATE_*` env vars; CLI flag precedence is applied in `cmd/`).
- `internal/core/` — core-agnostic `CoreDriver` contracts, registry, and schema definitions for `waygated` (zero imports of `internal/xray` or `internal/driver/*`).
- `internal/crypto/` — `v2:<kid>` AES-256-GCM envelope encryption with mandatory `(table, column, row_id)` AAD (plus legacy `v1:` read compatibility and dual-key keyring rollover) using `master.key`.
- `internal/driver/` — default driver registration (`registry.go`) and isolated core drivers (`internal/driver/xray`, `internal/driver/singbox`, `internal/driver/haproxy`) implementing `internal/core` interfaces.
- `internal/ipmgmt/` — IP reachability health monitoring (`ip_checks`), DNS provider registry, and Cloudflare DNS A/AAAA + ACME DNS-01 TXT sync.
- `internal/metrics/` — metrics polling scheduler (with once-per-cycle topology preloading), retention cleanup, and alert rule engine with bounded async notification dispatch.
- `internal/notify/` — Telegram alert notifications, read-only bot commands (`/start`, `/help`, `/status`, `/nodes`, `/alerts`), and `From.ID`-verified alert mute callbacks with SSRF protection.
- `internal/pki/` — internal ECDSA P-256 CA and mTLS certificate issuance, rotation, and status inspection.
- `internal/proto/` — shared HTTP/JSON DTO contracts between `waygated` and `waygate-agent`.
- `internal/ratelimit/` — stdlib-only sliding-window IP rate limiter (with IPv6 `/64` bucketing and `trusted_proxies` support) and bounded per-username exponential `AccountBackoff`.
- `internal/redact/` — stdlib-only surgical secret redaction (`redact.Secret`, `redact.MaskDiagnostic`) masking PEM blocks, tokens, passwords, URL userinfo, Bearer headers, and proxy URIs while preserving diagnostic context.
- `internal/server/` — Admin/UI HTTP API (`/api/v1/*`), fail-closed RBAC middleware, split rate limiters, security headers, session-bound SSE hub, mirror proxy, SPA handler, and service interfaces (`interfaces.go`).
- `internal/service/` — control-plane domain services extracted from `cmd/waygated` (`internal/service/chains`, `internal/service/cluster`, `internal/service/subpreview`).
- `internal/store/` — PostgreSQL (`pgxpool`), advisory-locked versioned SQL migrations (`migrations/`), CRUD repositories with bounded chunked retention, and isolated PG test helper (`storetest/`).
- `internal/sub/` — isolated read-only Subscription HTTP listener, format renderers (VLESS, sing-box, Clash, Xray JSON, HTML portal, JSON), and per-IP rate limiting.
- `internal/sync/` — control-plane mTLS agent client (direct + reverse tunnel), per-node lock + wave-parallel DAG cluster reconciler, single-pass `topology.CompileCluster`, separated `observed_config_hash` vs pushed `last_config_hash`, staged apply with full per-node reports, TTL/revision-cached `SubProvider`, managed mirror orchestration (decoupled health vs renewal loops), and thin node TLS cert adapters over `internal/certs`.
- `internal/topology/` — core-agnostic multi-hop graph IR, HAProxy/L4 edge resolution, transit probe target resolution, validation, subscription endpoint extraction, and single-pass `O(N+C+B)` cluster compiler (imports only stdlib, `internal/proto`, and `internal/upstream`).
- `internal/tunnel/` — reverse-tunnel TLS 1.3 / `wss://` + inner mTLS + `yamux` registry with certificate revocation checks, isolated control-plane RPC vs per-node/global `SubProxy` stream budgets, and E2E-encrypted one-time node enrollment (`GET`/`POST /agent/enroll`).
- `internal/upstream/` — URI/WireGuard parser, core-agnostic `NormalizedConfig` IR, and Xray outbound builder for `external_gateways`.
- `internal/version/` — build metadata (`Version`, `Commit`, `BuildDate`).
- `internal/xray/` — Xray wire JSON configuration generator and REALITY keygen (pure Xray serialization; sing-box lives in `internal/driver/singbox`).

## Code Conventions

- **Formatting & linting:** `gofmt` and `goimports` with local prefix `github.com/prorok210/waygate`. Authoritative linter list and complexity thresholds (`cyclop`, `gocognit`, `funlen`, etc.) live in [`.golangci.yml`](../.golangci.yml).
- **HTTP API sync:** when changing HTTP routes or schemas, update [`docs/openapi.yaml`](../docs/openapi.yaml) (and [`docs/API.md`](../docs/API.md) if cross-endpoint invariants or `/agent/v1/*` routes change), then run `npm --prefix web run api:generate`.
- **Error handling:** wrap errors with `%w`, inspect with `errors.Is`/`errors.As`, handle each error once (never log and return the same error), and never expose internal file paths, stack traces, or SQL errors in HTTP responses.
- **Contexts & resources:** propagate `context.Context` into all I/O, HTTP, and SQL calls, always close `resp.Body`, and set explicit timeouts.
- **Mocks:** generate mocks for `.mockery.yaml` interfaces exclusively via `make generate`; never hand-edit `mock_*_test.go`.
- **Style & modularity:** avoid `init()`, mutable package globals, and `utils`/`helpers` packages; keep consumer-defined interfaces small.

## Engineering Rules

- **Production binary dependency hygiene:** dev/test packages (`testify`, `objx`, `kin-openapi`, `gorilla/mux`, `jsonschema`, `mockery`, `golangci`), banned embedded-DB drivers, and banned external gRPC/protobuf modules (`google.golang.org/grpc`, `google.golang.org/protobuf`, `google.golang.org/genproto`) enforced by [`.github/workflows/ci.yml`](../.github/workflows/ci.yml) must never enter the dependency graph of `cmd/waygated` or `cmd/waygate-agent`; `cmd/waygate-agent` must never import `internal/store`, `internal/auth`, or `jackc/pgx`.
- **PostgreSQL & migrations:** use parameterized `$1..$N` queries through `*pgxpool.Pool` with `TimeZone=UTC`, explicit row-level locking (`FOR UPDATE`) or atomic conditional SQL for concurrent mutations, and express schema changes as new versioned SQL migrations without modifying already-applied migrations.
- **Encryption & secrets:** store sensitive DB fields in `*_enc` columns using `v2:<kid>` AES-256-GCM with row-bound `(table, column, row_id)` AAD, hash admin passwords with Argon2id, store session tokens as SHA-256 hashes only, and redact diagnostics via `internal/redact`.
- **mTLS & outbound safety:** control-plane <-> agent HTTP/JSON transport enforces TLS 1.3, `RequireAndVerifyClientCert`, CN/SAN verification, and `SIGHUP` hot-reload; outbound HTTP calls (DNS providers, Telegram, probes, ACME) must pass SSRF and DNS-rebinding guards.
- **Safe core config apply:** write candidates to a `0600` temp file (refusing symlinks), run dry-run validation (`xray run -test` / `sing-box check` / `haproxy -c -f`), swap atomically, verify readiness, and immediately roll back to `last-good` on failure.

## Testing & Pre-PR Checklist

- All tests must pass under the race detector (`make test` -> `go test -race ./...`) with zero external network access.
- HTTP endpoint tests must cover `docs/openapi.yaml` contract validation, auth, CSRF, rate limiting, and error status boundaries.
- Critical paths (auth, mTLS, migrations, core config rollback, multi-hop chains, managed mirrors, SSRF guards) require failure-mode and edge-case coverage.
- Follow the root [`AGENTS.md`](../AGENTS.md#workflow) PR workflow and verify before opening a PR:
  1. HTTP API changes have synchronized `docs/openapi.yaml`, `docs/API.md` (if applicable), and `web/src/api/schema.generated.ts`.
  2. `make generate-check` is green if mocked interfaces changed.
  3. `make check` (`docs-check`, `web-check`, `lint`, `test`, `gitleaks`) is green; re-check `go list -deps ./cmd/waygated ./cmd/waygate-agent` whenever `go.mod` or imports change.
