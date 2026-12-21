<div align="center">

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/logo-dark.svg" />
  <source media="(prefers-color-scheme: light)" srcset="docs/assets/logo-light.svg" />
  <img alt="waygate" src="docs/assets/logo-dark.svg" height="64" />
</picture>

<p>
  <strong>Lightweight, self-hosted control plane and node agent for managing VPN and proxy infrastructure.</strong>
</p>

[![CI](https://github.com/prorok210/waygate/actions/workflows/ci.yml/badge.svg)](https://github.com/prorok210/waygate/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/prorok210/waygate?display_name=tag)](https://github.com/prorok210/waygate/releases)
![Go 1.27](https://img.shields.io/badge/Go-1.27-00ADD8?logo=go&logoColor=white)
![Static CGO_ENABLED=0](https://img.shields.io/badge/Static-CGO__ENABLED%3D0-2ea44f)
[![OpenAPI 3.0.3](https://img.shields.io/badge/OpenAPI-3.0.3-6BA539?logo=openapiinitiative&logoColor=white)](docs/openapi.yaml)
![Web UI React + TypeScript](https://img.shields.io/badge/Web%20UI-React%20%2B%20TypeScript-3178C6?logo=typescript&logoColor=white)
![gitleaks](https://img.shields.io/badge/gitleaks-enabled-1f6feb)
[![License: MPL-2.0](https://img.shields.io/badge/License-MPL__2.0-brightgreen.svg)](LICENSE)

</div>

Lightweight, self-hosted control plane (`waygated`), node agent (`waygate-agent`), and web console (`web/`) for managing VPN and proxy infrastructure — supporting modular proxy cores (`Xray`, `HAProxy`), one-command node enrollment over reverse mTLS/WSS tunnels, universal nodes, multi-hop routing chains (`1..16` hops over IPv4 / IPv6 / Private & Overlay networks), external gateways, multi-format client subscriptions, telemetry, and alerts backed by PostgreSQL 16+.

## Key Features

- **Effortless cluster onboarding:**
  - one-command node enrollment (`waygate-agent join`) with single-use, time-bounded tokens and CA SHA-256 fingerprint pinning — automatically provisions mTLS certificates and connects over an outbound reverse tunnel (`tls://` or `wss://`) with **zero inbound management ports** on the node;
  - agent-first onboarding (`core_type: none`) with live host/IP discovery, dynamic core switching (`none` / `Xray` / `HAProxy`), and unprivileged Xray binary install/upgrade directly from the Web UI (direct download or proxied via the control plane for restricted hosts).
- **Lightweight binaries & PostgreSQL control plane:** static Go binaries (`waygated` and `waygate-agent` — the agent stays minimal with zero database driver dependencies), PostgreSQL 16+ persistence (`pgxpool`) with advisory-locked migrations, and modular proxy core management (`Xray`, `HAProxy`).
- **Secure by default:**
  - mutual TLS (TLS 1.3) between `waygated` and `waygate-agent` (direct mTLS or outbound reverse tunnel) with zero-downtime `SIGHUP` certificate hot-reload;
  - isolated Admin/UI listener (default `127.0.0.1:8090`) with Argon2id password hashing, `HttpOnly`/`SameSite=Strict` sessions, session rotation on TOTP changes, CSRF protection (`Origin`/`Sec-Fetch-Site` + `X-Waygate-CSRF`), rate limiting, and TOTP 2FA;
  - separate read-only Subscription listener exposing zero admin routes;
  - fail-closed validation of Xray (`xray run -test`) and HAProxy (`haproxy -c -f`) configs with automatic rollback on the agent, SSRF/DNS-rebinding protection for outbound integrations and probes, symlink refusal, and strict `0700`/`0600` permissions for secrets and databases.
- **Unified operations console (EN / RU):**
  - cluster overview, real-time SSE CPU/RAM/network/disk telemetry, threshold alert rules with mutes, inbound security webhooks, and interactive Telegram bot notifications/commands;
  - 1:N user-to-subscription model (user -> devices/subscriptions) with traffic quotas, reset schedules, and expiration dates;
  - multi-format subscriptions (VLESS, Sing-box 1.12+, Clash/Mihomo, Xray JSON, customizable HTML portal with QR & mirror URLs, and JSON metadata), `xhttp` / `vision` transports, multi-hop chains (`1..16` hops over IPv4 / IPv6 / Private & Overlay IPs with interactive canvas & stepwise probing), external gateways (`external_gateways` with probe -> attach), admin management, PostgreSQL status diagnostics, and audit logs.

## Installation & Packages

Pre-built artifacts are published on every tagged release (`v*`):

- **Linux archives & binaries:** `.tar.gz` bundles (binary + example config + systemd unit) and `SHA256SUMS` for `linux/amd64` and `linux/arm64` on [GitHub Releases](https://github.com/prorok210/waygate/releases).
- **Debian / Ubuntu (`.deb`) & RHEL / Fedora (`.rpm`):** ready-to-install packages for `waygated` and `waygate-agent` attached to each release.
- **Container images (GHCR):** multi-arch (`linux/amd64`, `linux/arm64`) images published to `ghcr.io/prorok210/waygated` and `ghcr.io/prorok210/waygate-agent`.

## CLI Reference

### `waygated` (Control Plane)

```sh
waygated version
waygated pki init [--config <path>] [--pki-dir <dir>] [--force]
waygated pki issue-node --name <node> [--ip <ip1,ip2>] [--dns <fqdn>] [--config <path>] [--pki-dir <dir>] [--out-dir <dir>]
waygated pki rotate-node --name <node> [--ip <ip1,ip2>] [--dns <fqdn>] [--days <0|1..3650>] [--config <path>] [--pki-dir <dir>] [--out-dir <dir>]
waygated pki status [--config <path>] [--pki-dir <dir>] [--json]
waygated reality keygen [--json]
waygated admin init --username <user> [--password-stdin | --password-file <0600-path>] [--config <path>]
waygated admin reset-password --username <user> [--password-stdin | --password-file <0600-path>] [--config <path>]
waygated migrate [--config <path>]
waygated serve [--config <path>]
```

- `version` (`--version`, `-v`) — print version, commit, and build date.
- `pki init` — initialize the internal ECDSA P-256 CA (`ca.crt`, `ca.key`) and `waygated` client mTLS certificate.
- `pki issue-node` — issue a server mTLS certificate and key (`<name>.crt`, `<name>.key`, `0600`); requires at least one SAN (`--ip` and/or `--dns`, comma-separated or repeatable). Place on the agent host as `/etc/waygate-agent/pki/node.crt` and `/etc/waygate-agent/pki/node.key`.
- `pki rotate-node` — atomically reissue a node certificate; omits `--ip`/`--dns` to preserve existing SANs; `--days` sets validity (`0` = default 3 years, otherwise `1..3650`).
- `pki status` — inspect `ca.crt`, `waygated.crt`, and node certificates (`NotAfter`, serial, days remaining, SANs).
- `reality keygen` — generate an X25519 REALITY keypair and 16-character hex `short_id`.
- `admin init` / `admin reset-password` — create an admin account or reset a password while revoking all active sessions (no-echo TTY prompt, `--password-stdin`, or `--password-file` with mode `<= 0600`).
- `migrate` — run pending PostgreSQL schema migrations under a schema-scoped advisory lock and exit cleanly (recommended before rolling out `serve` when `database.auto_migrate` is `false`).
- `serve` — run separated `admin_listen` and `sub_listen` servers, metrics polling, quota/alert/IP checks, config drift reconciliation, and the Telegram bot; hot-reloads mTLS certificates and CA on `SIGHUP`.

Initial bootstrap example (RFC 1918 / ULA / `example.com`):

```sh
waygated pki init --config /etc/waygate/waygated.json
waygated pki issue-node --config /etc/waygate/waygated.json \
  --name node-1 --ip 10.250.0.1,fd00:db8::1 --dns node-1.example.com
waygated pki issue-node --config /etc/waygate/waygated.json \
  --name node-2 --ip 10.250.0.2,fd00:db8::2 --dns node-2.example.com
waygated pki status --config /etc/waygate/waygated.json
waygated reality keygen --json
waygated admin init --config /etc/waygate/waygated.json --username admin --password-file /etc/waygate/admin.pass
waygated serve --config /etc/waygate/waygated.json
```

Zero-downtime node certificate rotation (`SIGHUP`):

```sh
waygated pki rotate-node --config /etc/waygate/waygated.json --name node-1 --days 365
systemctl reload waygate-agent
systemctl reload waygated
```

### `waygate-agent` (Node Agent)

One-liner install and enroll on Linux (`amd64` / `arm64`):

```sh
curl -fsSL https://github.com/prorok210/waygate/releases/latest/download/install-agent.sh | \
  sudo WAYGATE_JOIN_TOKEN='<token>' sh -s -- \
    --server 'tls://tunnel.example.com:9443' \
    --ca-sha256 '<64-hex>'
```

Manual CLI:

```sh
waygate-agent version
WAYGATE_JOIN_TOKEN='<token>' waygate-agent join --server <tls://host:port|wss://host/path> \
  --ca-sha256 <hex-fingerprint> \
  [--name <node>] [--config-dir /etc/waygate-agent] \
  [--data-dir /var/lib/waygate-agent] [--config-out <path>] [--serve]
waygate-agent serve [--config <path>] [--listen <ip:port|:port>] [--role node] \
  [--core-type none|xray|singbox|haproxy] [--data-dir /var/lib/waygate-agent] \
  [--state-path <path>] [--runtime-dir <path>] [--logs-dir <path>] \
  [--keep-core-on-exit] \
  --ca-cert <path> --cert <path> --key <path> \
  [--allowed-client-cn waygated] [--xray-config <path>] \
  [--xray-last-good <path>] [--xray-bin xray] \
  [--xray-grpc-addr 127.0.0.1:10085] \
  [--singbox-bin sing-box] [--singbox-config <path>] [--singbox-last-good <path>] \
  [--haproxy-bin haproxy] [--haproxy-config-path <path>] \
  [--proc-root /proc] [--disk-path /] \
  [--probe-default-url https://api.ipify.org]
```

- `join` — enrolls a host into the cluster in a single command (generated from the Web UI under **Nodes → Add Node**): pins the control-plane CA fingerprint, exchanges the single-use token (`--token-file`, `WAYGATE_JOIN_TOKEN`, or `--token`) for a node mTLS certificate, writes `agent.json` and `pki/` under `--config-dir` (`0700`) with non-root systemd layout, and optionally starts the outbound reverse tunnel immediately with `--serve` (no inbound management ports required). For automated VPS provisioning, see [`deploy/cloud-init/waygate-agent.yaml`](deploy/cloud-init/waygate-agent.yaml).
- Precedence for `serve`: CLI flags > `WAYGATE_AGENT_*` env vars > JSON config (`--config` or `WAYGATE_AGENT_CONFIG`).
- `--role` (`role`) accepts `node` (default `node`).
- `listen_addr` defaults to `127.0.0.1:9223` and accepts `:port`, `0.0.0.0:port`, `[::]:port`, or any valid literal private/public IPv4/IPv6 address (protected by strict TLS 1.3 mTLS; hostnames, link-local, multicast, zoned IPs, and invalid ports are rejected).
- `xray_grpc_addr` accepts loopback only (default `127.0.0.1:10085`, since Xray gRPC has no built-in authentication).
- `--data-dir` (`data_dir`, default `/var/lib/waygate-agent`) stores all runtime state strictly with `0700`/`0600` permissions: `state.json`, `cores/`, `runtime/` (configs, `last-good`, `proc.json`), `logs/core.log` (`core.log.1`), `tls-certs/`, and `mirrors/`. No `polkit` rules, `/etc/{xray,sing-box,haproxy}` directories, or per-core systemd units are needed.
- `--keep-core-on-exit` (`keep_core_on_exit`, default `false`) leaves the supervised proxy core running across `waygate-agent` restarts when paired with `KillMode=process` in `waygate-agent.service`; the restarted agent re-attaches via `runtime/proc.json`.
- `SIGHUP` hot-reloads server mTLS certificates and CA without dropping the listener.

## Topologies & Transports

- **Universal nodes & multi-hop chains (`1..16` hops):** any managed node can act as an entry, transit, or egress hop simultaneously across chains. Chains configure `entry_port`, `egress_mode` (`direct`, `gateway`, `blackhole`), optional `external_gateways`, and inter-node `transit_family` (`ipv4`, `ipv6`, `ipv6_prefer`, `ipv4_prefer`, or Private / Overlay via API value `wg0` — with native fallback via HAProxy `backup` and Xray `balancer`/`fallbackTag` and honest `DEGRADED` status on primary failure). Nodes configure `public_domain`, `publish_ipv6`, an optional Private / Overlay IP (`wg_ip` in the API/DB — works with WireGuard, AmneziaWG, Tailscale, ZeroTier, cloud VPCs, or any RFC 1918 / CGNAT / ULA address without requiring a `wg0` interface), and `behind_sni_mux` (`exit_sni_mux`). See [`docs/CHAINS_ARCHITECTURE.md`](docs/CHAINS_ARCHITECTURE.md).
- **Client & inter-node transports (`client_transport`, `transit_transport`):** each node independently selects `client_transport` for client entry and `transit_transport` for public REALITY transit (`ipv4`/`ipv6`) — `xhttp` (VLESS + XHTTP + REALITY, default) or `vision` (VLESS + TCP + `xtls-rprx-vision` + REALITY). Private / Overlay transit (`transit_family: "wg0"`) always uses `xhttp` without `flow`.

## Configuration & Systemd Units

- [`configs/waygated.example.json`](configs/waygated.example.json) — reference `waygated` configuration.
- [`configs/waygate-agent.example.json`](configs/waygate-agent.example.json) — reference `waygate-agent` configuration.
- [`deploy/systemd/waygated.service`](deploy/systemd/waygated.service) — systemd unit for `waygated`.
- [`deploy/systemd/waygate-agent.service`](deploy/systemd/waygate-agent.service) — systemd unit for `waygate-agent`.
- [`deploy/cloud-init/waygate-agent.yaml`](deploy/cloud-init/waygate-agent.yaml) — cloud-init template for automated non-root node enrollment.

### `waygated` (JSON + `WAYGATE_*`)

```json
{
  "data_dir": "/var/lib/waygate",
  "database": {
    "url_file": "/etc/waygate/database.url",
    "max_conns": 25,
    "min_conns": 2,
    "max_conn_lifetime_sec": 3600,
    "max_conn_idle_sec": 300,
    "connect_timeout_sec": 5,
    "auto_migrate": true
  },
  "providers_dir": "",
  "admin_listen": "127.0.0.1:8090",
  "sub_listen": "127.0.0.1:8091",
  "sub_base_url": "https://sub.example.com",
  "sub_prefix": "sub",
  "profile_title": "Waygate",
  "profile_update_hours": 12,
  "sub_page_template_file": "",
  "metrics_interval_sec": 15,
  "metrics_retention_days": 14,
  "ip_check_interval_sec": 60,
  "agent_timeout_sec": 15,
  "probe_url": "https://api.ipify.org",
  "session_ttl_hours": 24,
  "secure_cookies": "auto",
  "trust_proxy_client": false,
  "trusted_proxies": [
    "127.0.0.0/8",
    "::1/128"
  ],
  "telegram": {
    "enabled": false,
    "bot_token_file": "/etc/waygate/telegram.token",
    "allowed_chat_ids": [],
    "api_base_url": "https://api.telegram.org"
  }
}
```

Key constraints:
- PostgreSQL 16+ is required for `waygated`. Supply the connection string via `WAYGATE_DATABASE_URL`, `WAYGATE_DATABASE_URL_FILE` (or `database.url_file`, regular file with mode `<= 0600`, no symlinks), `DATABASE_URL`, or `database.url` (not both `url` and `url_file` simultaneously). See [`deploy/docker/docker-compose.yml`](deploy/docker/docker-compose.yml) for a reference deployment stack.
- When `master_key_path` and `pki_dir` are omitted, defaults under `data_dir` are used (`master.key`, `pki/`).
- `admin_listen` (default `127.0.0.1:8090`) and `sub_listen` (default `127.0.0.1:8091`) must be distinct and non-overlapping; `:port`, `0.0.0.0:port`, `[::]:port`, and any valid literal private/public IPv4/IPv6 addresses are permitted.
- `metrics_interval_sec`: `5..300`; `agent_timeout_sec`: `1..60` and `<= metrics_interval_sec`.
- `secure_cookies`: `auto`, `always`, or `never`.
- `trust_proxy_client` & `trusted_proxies` (`WAYGATE_TRUSTED_PROXIES`, default `["127.0.0.0/8", "::1/128"]`): when `trust_proxy_client` is `true`, trusts `X-Real-IP` / `X-Forwarded-For` and `X-Forwarded-Proto` only from peers matching the configured canonical CIDRs (supports multi-hop proxy chains; `/0` and non-canonical CIDRs with host bits are rejected fail-closed; an explicit empty `[]` trusts no proxy).
- `providers_dir` (`WAYGATE_PROVIDERS_DIR`): optional directory of external VM and DNS provider plugins; on startup `waygated` rejects symlinks and world-writable permissions (e.g., expects `0755`), discovers executables over JSON-over-stdio (`protocol_version: 1`), and surfaces them in **IP & Providers** and the IP rotation wizard (secrets are passed strictly via `stdin`). See [`docs/PROVIDER_PLUGINS.md`](docs/PROVIDER_PLUGINS.md) and [`cmd/waygate-provider-example`](cmd/waygate-provider-example/main.go).

### `waygate-agent` (JSON + `WAYGATE_AGENT_*`)

```json
{
  "listen_addr": "10.250.0.2:9223",
  "role": "node",
  "core_type": "xray",
  "data_dir": "/var/lib/waygate-agent",
  "state_path": "/var/lib/waygate-agent/state.json",
  "cores_dir": "/var/lib/waygate-agent/cores",
  "runtime_dir": "/var/lib/waygate-agent/runtime",
  "logs_dir": "/var/lib/waygate-agent/logs",
  "keep_core_on_exit": false,
  "ca_cert_path": "/etc/waygate-agent/pki/ca.crt",
  "server_cert_path": "/etc/waygate-agent/pki/node.crt",
  "server_key_path": "/etc/waygate-agent/pki/node.key",
  "allowed_client_cn": "waygated",
  "xray_config_path": "/var/lib/waygate-agent/runtime/xray/config.json",
  "xray_last_good_path": "/var/lib/waygate-agent/runtime/xray/last-good.json",
  "xray_bin": "/usr/local/bin/xray",
  "xray_grpc_addr": "127.0.0.1:10085",
  "haproxy_bin": "/usr/sbin/haproxy",
  "haproxy_config_path": "/var/lib/waygate-agent/runtime/haproxy/haproxy.cfg",
  "singbox_bin": "/usr/local/bin/sing-box",
  "singbox_config_path": "/var/lib/waygate-agent/runtime/singbox/config.json",
  "singbox_last_good_path": "/var/lib/waygate-agent/runtime/singbox/last-good.json",
  "proc_root": "/proc",
  "disk_path": "/",
  "probe_default_url": "https://api.ipify.org"
}
```

Notes:
- Both [`configs/waygate-agent.example.json`](configs/waygate-agent.example.json) and `waygate-agent` use `"role": "node"`.
- If `xray_last_good_path` is omitted, the rollback backup is saved as `last-good.json` alongside `xray_config_path`.

## Build & Local Verification

```sh
make help                          # list all available commands
make hooks                         # install local pre-commit hook
make web-install                   # install web/ dependencies (npm ci)
make web-build                     # build production SPA into web/dist
make web-check                     # ESLint + Prettier + design tokens + OpenAPI drift + tsc + Vitest + vite build
npm --prefix web run test:stories  # Storybook stories + axe-core a11y + layout invariants in Chromium
npm --prefix web run build-storybook # build static Storybook bundle
npm --prefix web run verify:ui -- --base origin/main # visual & geometry UI diff
make test-db-up                    # start ephemeral local PostgreSQL 17 test container (127.0.0.1:55432)
make test-db-down                  # stop and remove local PostgreSQL test container
make web-e2e                       # Playwright Chromium E2E tests against built bin/waygated + PostgreSQL
make lint                          # golangci-lint across Go packages
make test                          # gofmt + go vet + go test -race (requires local PostgreSQL / WAYGATE_TEST_DATABASE_URL)
make generate                      # regenerate Go test mocks via mockery
make generate-check                # verify zero drift in generated mocks
make coverage                      # Go and Web UI test coverage
make gitleaks                      # scan full Git history for secrets
make check                         # full baseline gate: web-check + lint + test + gitleaks
make build                         # build local bin/waygated and bin/waygate-agent
make build-linux GOARCH=amd64      # static Linux amd64 cross-build + dist/SHA256SUMS
make build-linux GOARCH=arm64      # static Linux arm64 cross-build + dist/SHA256SUMS
make clean                         # remove build outputs, verification caches, and coverage reports
```

## Documentation

- [AGENTS.md](AGENTS.md) — shared engineering rules, conventions, and verification guide (for contributors and AI coding agents).
- [internal/AGENTS.md](internal/AGENTS.md) — Go backend architecture, conventions, and rules (`cmd/`, `internal/`).
- [web/AGENTS.md](web/AGENTS.md) — frontend architecture, design tokens, and UI verification (`web/`).
- [CONTRIBUTING.md](CONTRIBUTING.md) — contribution guide and PR workflow.
- [SECURITY.md](SECURITY.md) — security policy and vulnerability reporting.
- [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) — system architecture, database schema, and security model.
- [docs/CHAINS_ARCHITECTURE.md](docs/CHAINS_ARCHITECTURE.md) — universal nodes, external gateways, and multi-hop chains (`1..16` hops).
- [docs/API_CONTRACT.md](docs/API_CONTRACT.md) — Admin REST API (`/api/v1/*`) and agent (`/agent/v1/*`) contracts.
- [docs/openapi.yaml](docs/openapi.yaml) — OpenAPI 3.0.3 specification.
- [docs/PROVIDER_PLUGINS.md](docs/PROVIDER_PLUGINS.md) — protocol and security requirements for external VM/DNS plugins (`providers_dir`).
- [web/docs/VERIFY.md](web/docs/VERIFY.md) — Storybook and visual UI verifier guide.
- [docs/ROADMAP.md](docs/ROADMAP.md) — current capabilities and upcoming directions.

## License

Licensed under the [Mozilla Public License 2.0 (MPL-2.0)](LICENSE).
