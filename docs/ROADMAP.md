# Waygate Roadmap

Overview of completed milestones and upcoming directions. Development workflow and verification gates are defined in [`AGENTS.md`](../AGENTS.md) and [`CONTRIBUTING.md`](../CONTRIBUTING.md).

---

## Phase 0 — Foundation *(completed)*

- Go service scaffolding (`cmd/waygated`, `cmd/waygate-agent`, `internal/version`) and React + TypeScript + Vite SPA (`web/`).
- Unified `Makefile` (`help`, `web-install`, `web-build`, `web-check`, `web-e2e`, `test`, `lint`, `generate`, `generate-check`, `coverage`, `build`, `build-linux`, `gitleaks`, `check`, `hooks`, `clean`) and `.gitleaks.toml`.
- Architecture and API contract documentation (`docs/ARCHITECTURE.md`, `docs/API_CONTRACT.md`, `docs/openapi.yaml`).

---

## Phase 1 — Core Control Plane & Node Agent *(completed)*

1. **Protocol, PKI & Encryption (`internal/proto`, `internal/pki`, `internal/crypto`):**
   - Shared `waygated <-> waygate-agent` JSON contract (`DisallowUnknownFields`, zero secret leaks), including `POST /agent/v1/probe/transit`.
   - Internal ECDSA P-256 CA, mTLS certificate lifecycle (`waygated pki <init|issue-node|rotate-node|status>`, `SIGHUP` hot-reload, `waygated reality keygen`).
   - AES-256-GCM encryption for sensitive SQLite columns (`v1:<base64>`, `0600` `master.key`).
2. **Storage, Core Drivers & Xray Compiler (`internal/store`, `internal/core`, `internal/xray`):**
   - SQLite WAL (separate RW/RO pools), versioned SQL migrations, atomic backups (`VACUUM INTO`), and CRUD repositories.
   - Control-plane `CoreDriver` registry (`xray`, `haproxy`) and Xray config generator (`xhttp`/`vision`, `1..16` hop chain graph, `exit_sni_mux` + `acceptProxyProtocol`, `self_steal`/`external` SNI, fail-closed private CIDR/domain blocking, loopback gRPC API `127.0.0.1:10085`).
3. **Multi-Format Subscriptions (`internal/sub`):**
   - `VLESS base64`, `sing-box` JSON, `Clash / Mihomo` YAML, `json`, and customizable HTML portal with inline SVG QR.
   - Isolated read-only Subscription HTTP listener with zero admin routes and per-IP rate limiting.
4. **Node Agent (`internal/agent`, `cmd/waygate-agent`):**
   - mTLS HTTP/JSON server (TLS 1.3, `RequireAndVerifyClientCert`).
   - Dynamic `CoreController` (`CoreManager`: `none` agent-first mode, `xray`, and `haproxy`) with dry-run validation, atomic apply, and automatic `last-good` rollback.
   - `/proc`/`/sys` host metrics collection, Xray gRPC `HandlerService`/`StatsService` integration, and isolated upstream/transit probes.
5. **Sync & CLI (`internal/sync`, `internal/config`, `cmd/waygated`):**
   - Config loading/validation, cluster reconciliation, live user sync, CLI commands, and in-process integration tests.

---

## Phase 2 — Auth, Web UI, Monitoring, Telegram & External Gateways *(completed)*

1. **Auth & Admin API (`internal/auth`, `internal/server`, `docs/openapi.yaml`):**
   - Argon2id, SQLite sessions (SHA-256 tokens, `HttpOnly`/`SameSite=Strict`), CSRF, rate limiting, TOTP 2FA with recovery codes, multi-admin management, runtime `app_settings`, SSE event stream, and audit log.
   - Full `/api/v1/*` contract in `docs/openapi.yaml` with `kin-openapi` contract tests and generated TypeScript API types.
2. **Monitoring & Notifications (`internal/metrics`, `internal/notify`):**
   - Background metrics polling and retention cleanup, threshold alerts with `duration_sec`, deduplication and `mutes`, inbound security webhook, and Telegram bot with read-only commands.
3. **External Gateways (`internal/upstream`):**
   - URI (`vless://`, `vmess://`, `trojan://`, `ss://`, `socks5://`, `http://`) and WireGuard parser/validator with fail-closed SSRF guards, Xray outbound builder, and isolated agent probes.
4. **Administrative Web Console (`web/`):**
   - Layered modular React 19, TypeScript, Tailwind CSS v4, TanStack (Router, Query, Table, Form), and tokenized design system (EN/RU localization).
   - Full verification stack: `make web-check`, Storybook (`test:stories` + axe-core a11y + layout invariants), visual UI verifier (`verify:ui`), and Playwright Chromium E2E (`make web-e2e`).

---

## Phase 3 — IP Health Monitoring, Rotation, Providers & Plugins *(completed)*

1. **IP & Provider Manager (`internal/ipmgmt`, `cmd/waygate-provider-example`):**
   - Periodic IPv4/IPv6 reachability checks (`ip_checks`, `ip_unhealthy` alerts).
   - Unified `Provider` interface (`vm` and `dns`), built-in adapters (`manual`, `hetzner`, `sprintbox`, `cloudflare`), and external JSON-over-stdio v1 plugins from `providers_dir` ([`docs/PROVIDER_PLUGINS.md`](PROVIDER_PLUGINS.md)).
   - Crash-resumable IP rotation state machine (`plan` -> `gate` -> `cutover` -> `verify` / `rollback`).
2. **IP & Providers Web UI:** per-IP health, check history, `vm`/`dns` provider management, and step-by-step IP rotation wizard with rollback.

---

## Phase 4 — Universal Nodes, Multi-Hop Chains & Multi-Core *(completed)*

- Universal nodes and multi-hop chains (`docs/CHAINS_ARCHITECTURE.md`): `internal/xray/chains.go` graph compiler, `transit_family` (`ipv4`, `ipv6`, `ipv6_prefer`, `ipv4_prefer`, `wg0`) with native fallback and `DEGRADED` status, reverse topological reconciliation, and exact single-count traffic accounting on the entry hop.
- Agent-first multi-core nodes (`none`, `xray`, `haproxy`), core-agnostic `/agent/v1/core/*` endpoints (`POST /agent/v1/core/activate`, `/stop`), `POST /api/v1/nodes/probe-agent` pre-add discovery, fail-closed `POST /api/v1/nodes/{id}/core/switch`, and full multi-core Web UI + E2E coverage.
- Unprivileged Xray binary installer (`CoreInstaller`): rootless install, upgrade, and reinstall by `waygate-agent` under `/var/lib/waygate-agent/cores/xray/versions/<version>/xray` with atomic `current` symlink (`AmbientCapabilities=CAP_NET_BIND_SERVICE` on `xray.service`), `SHA-256` verification, `xray run -test`, and automatic rollback to `previous`; Control Plane `POST /api/v1/nodes/{id}/core/install` (`direct` and `proxy_via_cp` with SSRF-safe download and mTLS streaming), `GET /api/v1/nodes/{id}/core/install/status`, audit logging, and SSE notifications.

---

## Next Directions

- Expanding external VM/DNS provider plugins and route diagnostics.
- Deeper traffic analytics, flexible quota policies, and additional subscription formats.
- Continuous expansion of Playwright E2E coverage, Storybook edge-case stories, and visual regression checks.
