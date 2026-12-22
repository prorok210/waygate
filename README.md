<div align="center">

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/logo-dark.svg" />
  <source media="(prefers-color-scheme: light)" srcset="docs/assets/logo-light.svg" />
  <img alt="waygate" src="docs/assets/logo-dark.svg" height="64" />
</picture>

<p>
  <strong>Self-hosted control plane and node agent for multi-hop VPN and proxy fleets.</strong>
</p>

[![CI](https://github.com/prorok210/waygate/actions/workflows/ci.yml/badge.svg)](https://github.com/prorok210/waygate/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/prorok210/waygate?display_name=tag)](https://github.com/prorok210/waygate/releases)
![Go 1.27](https://img.shields.io/badge/Go-1.27-00ADD8?logo=go&logoColor=white)
![Static CGO_ENABLED=0](https://img.shields.io/badge/Static-CGO__ENABLED%3D0-2ea44f)
[![OpenAPI 3.0.3](https://img.shields.io/badge/OpenAPI-3.0.3-6BA539?logo=openapiinitiative&logoColor=white)](docs/openapi.yaml)
![Web UI React + TypeScript](https://img.shields.io/badge/Web%20UI-React%20%2B%20TypeScript-3178C6?logo=typescript&logoColor=white)
[![License: MPL-2.0](https://img.shields.io/badge/License-MPL__2.0-brightgreen.svg)](LICENSE)

</div>

**Waygate** is a self-hosted control plane (`waygated` with an embedded EN/RU Web UI) and lightweight node agent (`waygate-agent`) for managing private multi-hop proxy fleets. It runs **Xray**, **sing-box**, and **HAProxy**, stores state in **PostgreSQL 16+**, and ships as two static Go binaries (`CGO_ENABLED=0`).

## Capabilities

- **Zero-inbound-port node onboarding:** generate a single-use join token in the console and run `install-agent.sh` (or `waygate-agent join`) on a host. The lightweight `waygate-agent` binary (zero external gRPC/protobuf runtime dependencies) generates its key locally, verifies the control-plane CA SHA-256 fingerprint, and connects over an outbound TLS 1.3 mTLS or `wss://` reverse tunnel (`yamux`).
- **Three proxy cores + agent-first mode:** nodes start in `none` mode with live host telemetry, then install or upgrade **Xray** and **sing-box** directly from the Web UI (direct GitHub download or `proxy_via_cp` over mTLS for isolated hosts) and switch dynamically between `xray`, `singbox`, and `haproxy` under the embedded process supervisor.
- **Universal nodes & 1..16-hop routing chains:** any node can act as an entry, transit, or egress hop across multiple chains simultaneously, with IPv4, IPv6, dual-stack failover, Private/Overlay (`wg_ip`) transit, external gateways (`vless`, `vmess`, `trojan`, `shadowsocks`, `socks`, `http`, `wireguard`), single-pass cluster compilation, wave-parallel DAG apply, and stepwise + payload route probing.
- **Multi-format subscriptions & managed mirrors:** an isolated read-only subscription listener serves VLESS, sing-box, Clash/Mihomo, Xray JSON, JSON, and a self-contained HTML portal with QR codes. **Managed Subscription Mirrors** run HTTPS subscription mirrors on reverse-tunnel nodes with unified ACME TLS (authoritative DNS-01 / TLS-ALPN-01), isolated reverse-tunnel stream budgets, and a bounded stale-if-error cache (up to 7 days) for resilient anti-censorship delivery.
- **Security by default:** Admin/UI (`127.0.0.1:8090`) and Subscription (`127.0.0.1:8091`) listeners are physically separated and default to loopback; admin access enforces 3-role fail-closed RBAC (`owner`/`operator`/`viewer`), Argon2id, `HttpOnly; SameSite=Strict` cookies, CSRF checks, TOTP 2FA, split rate limiters with per-account backoff, and session-bound SSE disconnect; database secrets use `v2:<kid>` AES-256-GCM with row-bound AAD and `waygated crypto rotate-key`; mTLS enforces strict CA pinning, certificate revocation (`waygated pki revoke`), and `SIGHUP` hot-reload; proxy configs validate before apply with automatic rollback; secret and key files enforce `0700`/`0600` permissions and refuse symlinks.
- **Operations & monitoring:** live host metrics over SSE, threshold alerts with mutes and firing deduplication, inbound security webhooks, read-only Telegram alert notifications & commands (`/start`, `/help`, `/status`, `/nodes`, `/alerts` + `From.ID`-verified alert mute), host-native IPv4/IPv6 auto-detection with drift reporting, IP reachability checks, Cloudflare DNS A/AAAA & ACME DNS-01 TXT sync, append-only audit log, and bounded chunked retention (metrics, resolved alerts, and audit history).

## Quickstart

Pre-built Linux `.tar.gz` archives, `.deb`/`.rpm` packages, `install-agent.sh`, `SHA256SUMS`, and multi-arch GHCR images (`ghcr.io/prorok210/waygated`, `ghcr.io/prorok210/waygate-agent`) are published on [GitHub Releases](https://github.com/prorok210/waygate/releases).

1. **Configure and start `waygated`** using [`configs/waygated.example.json`](configs/waygated.example.json) and a PostgreSQL 16+ database:

```sh
waygated pki init --config /etc/waygate/waygated.json
waygated migrate --config /etc/waygate/waygated.json
waygated admin init --config /etc/waygate/waygated.json --username admin
waygated serve --config /etc/waygate/waygated.json
```

2. **Enroll a node** with the one-command installer generated under **Nodes -> Add Node**:

```sh
curl -fsSL https://github.com/prorok210/waygate/releases/latest/download/install-agent.sh | \
  sudo WAYGATE_JOIN_TOKEN='<token>' sh -s -- \
    --server 'tls://tunnel.example.com:9443' \
    --ca-sha256 '<64-hex-ca-fingerprint>'
```

For Docker Compose, hardened systemd units, reverse proxy setup, manual agent flags, PKI rotation, and PostgreSQL backups, see [`docs/DEPLOYMENT.md`](docs/DEPLOYMENT.md) and [`configs/waygate-agent.example.json`](configs/waygate-agent.example.json).

## Development & Verification

Run `make help` for the full target list. Common commands:

```sh
make hooks        # install pre-commit hook (blocks commits to main + gitleaks)
make test-db-up   # start ephemeral PostgreSQL 17 test container (127.0.0.1:55432)
make check        # full gate: docs-check + web-check + lint + test + gitleaks
make build        # build local bin/waygated (embedded SPA) and bin/waygate-agent
make web-e2e      # Playwright Chromium E2E tests against live bin/waygated
```

## Documentation

- [`docs/DEPLOYMENT.md`](docs/DEPLOYMENT.md) — installation, configuration references, systemd, Docker Compose, reverse proxy, PKI rotation, and backups.
- [`docs/ARCHITECTURE.md`](docs/ARCHITECTURE.md) — system topology, proxy cores, multi-hop chains, managed mirrors, security model, and database schema overview.
- [`docs/API.md`](docs/API.md) — cross-endpoint Admin API invariants, security webhook example, and Node Agent `/agent/v1/*` mTLS contract.
- [`docs/openapi.yaml`](docs/openapi.yaml) — machine-readable OpenAPI 3.0.3 SSOT for `/api/v1/*`.
- [`SECURITY.md`](SECURITY.md) — vulnerability reporting and core security guarantees.
- [`CONTRIBUTING.md`](CONTRIBUTING.md) — contributor setup and PR workflow.
- [`AGENTS.md`](AGENTS.md) — engineering rules and verification gates ([`internal/AGENTS.md`](internal/AGENTS.md), [`web/AGENTS.md`](web/AGENTS.md), [`web/docs/VERIFY.md`](web/docs/VERIFY.md)).

## License

Licensed under the [Mozilla Public License 2.0 (MPL-2.0)](LICENSE).
