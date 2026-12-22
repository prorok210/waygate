<div align="center">

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/logo-dark.svg" />
  <source media="(prefers-color-scheme: light)" srcset="docs/assets/logo-light.svg" />
  <img alt="waygate" src="docs/assets/logo-dark.svg" height="64" />
</picture>

<p>
  <strong>Self-hosted control plane for multi-hop VPN and proxy fleets.</strong>
</p>

[![CI](https://github.com/prorok210/waygate/actions/workflows/ci.yml/badge.svg)](https://github.com/prorok210/waygate/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/prorok210/waygate?display_name=tag)](https://github.com/prorok210/waygate/releases)
[![OpenAPI 3.0.3](https://img.shields.io/badge/OpenAPI-3.0.3-6BA539?logo=openapiinitiative&logoColor=white)](docs/openapi.yaml)
[![License: MPL-2.0](https://img.shields.io/badge/License-MPL__2.0-brightgreen.svg)](LICENSE)

</div>

**Waygate** lets you run a private multi-hop VPN and proxy fleet from one self-hosted web console (English and Russian). Manage Xray, sing-box, and HAProxy servers without editing configs by hand, and deliver resilient client subscriptions from a single dashboard.

## Capabilities

- **One-command node onboarding:** Add a server with a single-use join token; the agent connects outbound to your control plane so no inbound management ports are exposed.
- **Multi-core fleet management:** Install, upgrade, and switch between Xray, sing-box, and HAProxy from the console, with pre-apply validation and automatic rollback if a config fails.
- **Flexible multi-hop routing:** Chain any combination of managed nodes and external gateways (up to 16 hops) with IPv4, IPv6, private overlay transit, failover, and built-in route probing.
- **Resilient subscriptions and mirrors:** Serve VLESS, sing-box, Clash/Mihomo, Xray JSON, and a QR web portal, backed by managed HTTPS mirrors with automatic TLS and stale-cache fallback.
- **Observability and DNS sync:** Monitor live server metrics, per-user traffic, IP reachability, threshold alerts, read-only Telegram notifications, Cloudflare DNS updates, and an audit log.
- **Role-based access and encryption:** Protect the console with owner/operator/viewer roles, optional 2FA, mutual TLS between nodes, and encrypted secrets at rest.

## 5-Minute Quickstart (Docker Compose)

Requires Docker with the Compose plugin on a Linux VPS or local machine.

1. **Clone the repository, configure your domains, and generate database secret files:**

```sh
git clone https://github.com/prorok210/waygate.git
cd waygate/deploy/docker
cp .env.example .env
# Edit .env to set WAYGATE_AGENT_TUNNEL_PUBLIC_URL and WAYGATE_SUB_BASE_URL to your real domains.

mkdir -p secrets && chmod 700 secrets
openssl rand -hex 24 | tr -d '\n' > secrets/postgres.password
printf 'postgres://waygate:%s@postgres:5432/waygate?sslmode=disable' \
  "$(cat secrets/postgres.password)" > secrets/database.url
chmod 600 secrets/postgres.password secrets/database.url
sudo chown 65532:65532 secrets/database.url   # Linux: readable by the non-root container user
```

2. **Build the image (until `v0.13.0` is published on GHCR), initialize PKI, start the stack, and create your first admin:**

```sh
docker compose build                          # skip once WAYGATE_VERSION is published on GHCR
docker compose run --rm waygated pki init
docker compose up -d
docker compose run --rm -it waygated admin init --username admin
```

> **Note:** On startup, `waygated` logs a reminder that `postgres:5432` uses `sslmode=disable`; this is expected inside the isolated Compose network. If you place a host HTTPS reverse proxy in front of Docker, set `trust_proxy_client: true` and add your Docker bridge subnet (e.g. `172.16.0.0/12`) to `trusted_proxies` in `waygated.docker.json`.

3. **Open the web console** at `http://localhost:8090` (or forward the port from a remote server via `ssh -L 8090:127.0.0.1:8090 user@panel.example.com`), sign in, and go to **Nodes -> Add Node** to enroll your first server.

Prefer bare-metal packages? Download Linux `.tar.gz` archives, `.deb`/`.rpm` packages, or systemd units from [GitHub Releases](https://github.com/prorok210/waygate/releases) and follow [`docs/DEPLOYMENT.md`](docs/DEPLOYMENT.md).

## Documentation

- [`docs/DEPLOYMENT.md`](docs/DEPLOYMENT.md) — bare-metal install, Docker Compose, default ports, reverse proxy, PKI rotation, and backups.
- [`docs/ARCHITECTURE.md`](docs/ARCHITECTURE.md) — system topology, proxy cores, multi-hop chains, mirrors, and storage overview.
- [`docs/API.md`](docs/API.md) — Admin API invariants, webhooks, and node agent endpoints ([`docs/openapi.yaml`](docs/openapi.yaml)).
- [`SECURITY.md`](SECURITY.md) — vulnerability reporting and security overview ([`docs/SECURITY_MODEL.md`](docs/SECURITY_MODEL.md)).
- [`CONTRIBUTING.md`](CONTRIBUTING.md) — local setup, testing, and pull request workflow.

## License

Licensed under the [Mozilla Public License 2.0 (MPL-2.0)](LICENSE).
