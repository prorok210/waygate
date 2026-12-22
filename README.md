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

Waygate manages a fleet of Xray, sing-box, and HAProxy servers from one self-hosted web console (English and Russian). Design multi-hop routes, push validated configs, and deliver client subscriptions without editing JSON or YAML on each host.

```mermaid
flowchart LR
  Admin["Operator (Web UI)"] -->|HTTPS / SSH tunnel| CP["waygated (Control Plane)"]
  CP --> DB[("PostgreSQL 16+")]
  Entry["Entry Node (waygate-agent)"] -->|outbound mTLS| CP
  Exit["Exit Node (waygate-agent)"] -->|outbound mTLS| CP
  Clients["VPN Clients"] --> Entry
  Entry -->|1..16 hops| Exit
  Exit --> Internet["Destination / External Gateway"]
  Clients -.->|HTTPS subscriptions| SubListen["sub_listen (direct proxy)"]
  SubListen -.->|local / HTTPS proxy| CP
  Clients -.->|HTTPS subscriptions| Mirror["Managed Mirror"]
  Mirror -.->|mTLS tunnel| CP
```

## What You Get

- **Outbound node enrollment:** Add servers with a single-use join token; agents dial outbound to `waygated` over TLS 1.3 mTLS with no inbound management ports.
- **Multi-core management:** Install, upgrade, and switch between Xray, sing-box, and HAProxy from the UI, with dry-run checks and automatic rollback on failure.
- **Multi-hop routing:** Build 1–16 hop chains across managed nodes and external gateways, with IPv4/IPv6/overlay transit, failover, and route probing.
- **Subscriptions and mirrors:** Serve VLESS, sing-box, Clash/Mihomo, Xray JSON, and a QR web portal, backed by managed HTTPS mirrors with stale-cache fallback.
- **Monitoring and alerts:** Track live host vitals, per-user traffic, IP reachability, certificate expiry, threshold alerts, read-only Telegram updates, and Cloudflare DNS sync.
- **Access control and encryption:** Protect the console with `owner` / `operator` / `viewer` roles, optional TOTP 2FA, step-up checks, encrypted secrets at rest, and an audit log.

## 60-Second Quickstart (Docker Compose)

Requires Docker with the Compose plugin on Linux or macOS.

```sh
git clone https://github.com/prorok210/waygate.git
cd waygate
./scripts/quickstart.sh
```

The script creates private `0700` secret and data directories, generates `master.key` and PostgreSQL credentials, handles container file permissions, initializes internal PKI, pulls the digest-pinned PostgreSQL 17 image, builds `waygated` locally as `waygate/waygated:local`, starts the stack, and waits for `/api/v1/health`.

> Pass `--pull` to `./scripts/quickstart.sh` only after setting `WAYGATE_IMAGE` in `deploy/docker/.env` to a published release tag whose config schema matches `deploy/docker/waygated.docker.json` (published `v0.12.0` predates `allowed_custom_api_origins` and `crypto`).

Create your first admin account and open the console:

```sh
cd deploy/docker
docker compose run --rm -it waygated admin init --username admin
```

Open `http://127.0.0.1:8090` (or forward it from a remote server with `ssh -L 8090:127.0.0.1:8090 user@panel.example.com`). Before enrolling remote nodes, set your public domains in `deploy/docker/.env` and follow [`docs/DEPLOYMENT.md`](docs/DEPLOYMENT.md) for reverse proxy and TLS setup.

Prefer bare-metal packages? Grab Linux `.tar.gz` archives or `.deb`/`.rpm` packages from [GitHub Releases](https://github.com/prorok210/waygate/releases).

## Next Steps

- **Learn the concepts and build your first chain:** [`docs/GETTING_STARTED.md`](docs/GETTING_STARTED.md)
- **Configure TLS, reverse proxies, systemd, upgrades, and backups:** [`docs/DEPLOYMENT.md`](docs/DEPLOYMENT.md)
- **Explore topology, proxy cores, and storage internals:** [`docs/ARCHITECTURE.md`](docs/ARCHITECTURE.md)
- **Integrate with the HTTP and agent APIs:** [`docs/API.md`](docs/API.md) ([`docs/openapi.yaml`](docs/openapi.yaml))

## Community & License

Report vulnerabilities privately using [`SECURITY.md`](SECURITY.md) (details in [`docs/SECURITY_MODEL.md`](docs/SECURITY_MODEL.md)). See [`CONTRIBUTING.md`](CONTRIBUTING.md) to set up a local dev environment.

Licensed under the [Mozilla Public License 2.0 (MPL-2.0)](LICENSE).
