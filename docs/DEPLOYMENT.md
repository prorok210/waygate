# Waygate Deployment & Operations Guide

Install, configure, upgrade, back up, and troubleshoot `waygated` (Control Plane) and `waygate-agent` (Node Agent). All examples use reserved addresses (`example.com`, RFC 5737, RFC 1918, ULA).

For concepts and your first chain after installing, see [`docs/GETTING_STARTED.md`](GETTING_STARTED.md).

---

## 1. Release Artifacts

Each tagged release (`v*`) on [GitHub Releases](https://github.com/prorok210/waygate/releases) publishes:

- **Linux `.tar.gz` archives** (`linux/amd64`, `linux/arm64`) with static binaries (`CGO_ENABLED=0`), example config, systemd unit, and `SHA256SUMS`.
- **`.deb` and `.rpm` packages** for `waygated` and `waygate-agent`.
- **Node installer script:** [`scripts/install-agent.sh`](../scripts/install-agent.sh) (also attached to each release).
- **Multi-arch container images (GHCR):** `ghcr.io/prorok210/waygated` and `ghcr.io/prorok210/waygate-agent` (latest release tag: `v0.12.0`).

---

## 2. Control Plane (`waygated`)

### Requirements & Configuration

Before starting `waygated`, confirm PostgreSQL access and review listener and encryption file settings:

- **PostgreSQL 16+** (17 recommended). Supply the DSN via `WAYGATE_DATABASE_URL`, `WAYGATE_DATABASE_URL_FILE` (or `database.url_file`, a regular `0600` file with no symlinks), `DATABASE_URL`, or `database.url` (`url` and `url_file` are mutually exclusive). Use TLS (`sslmode=require` or `verify-full`) for remote databases; `waygated` logs a warning when a non-loopback DSN uses `sslmode=disable`.
- **Reference config:** [`configs/waygated.example.json`](../configs/waygated.example.json). `agent_tunnel_listen` is disabled (`""`) by default in `waygated`, set to `127.0.0.1:9443` in the example config (for placing behind an L4 or `wss://` proxy), and set to `0.0.0.0:9443` in Docker Compose and bare-metal `tls://` setups without an L4 proxy.
- **State & encryption files:** `master.key` (`0600`, no symlinks) and internal PKI files under `pki/` (`0700`/`0600`) default inside `data_dir` (`/var/lib/waygate`).
- **Custom API base URLs (`allowed_custom_api_origins`):** Cloudflare DNS and Telegram default to their official origins (`https://api.cloudflare.com`, `https://api.telegram.org`). To route through a custom HTTPS proxy origin, list canonical HTTPS origins (`https://host[:port]`, no path or query) in `allowed_custom_api_origins` or `WAYGATE_ALLOWED_CUSTOM_API_ORIGINS` (CSV).

### Control-Plane Environment Variables (`WAYGATE_*` & `WAYGATE_DB_*`)

JSON config fields can be overridden via environment variables. Note that PostgreSQL pool overrides use the `WAYGATE_DB_*` prefix (not `WAYGATE_DATABASE_*`):

| Category | Environment Variables |
| --- | --- |
| Config & state | `WAYGATE_CONFIG`, `WAYGATE_DATA_DIR`, `WAYGATE_MASTER_KEY_PATH`, `WAYGATE_PKI_DIR`, `WAYGATE_PREVIOUS_MASTER_KEY_PATH`, `WAYGATE_CRYPTO_STRICT_V2` |
| Database DSN & pool | `WAYGATE_DATABASE_URL`, `WAYGATE_DATABASE_URL_FILE`, `DATABASE_URL` (fallback), `WAYGATE_DB_MAX_CONNS`, `WAYGATE_DB_MIN_CONNS`, `WAYGATE_DB_MAX_CONN_LIFETIME_SEC`, `WAYGATE_DB_MAX_CONN_IDLE_SEC`, `WAYGATE_DB_CONNECT_TIMEOUT_SEC`, `WAYGATE_DB_AUTO_MIGRATE` |
| Listeners & subscriptions | `WAYGATE_ADMIN_LISTEN`, `WAYGATE_SUB_LISTEN`, `WAYGATE_AGENT_TUNNEL_LISTEN`, `WAYGATE_AGENT_TUNNEL_PUBLIC_URL`, `WAYGATE_SUB_BASE_URL`, `WAYGATE_SUB_MIRROR_URLS` (CSV), `WAYGATE_SUB_PREFIX`, `WAYGATE_PROFILE_TITLE`, `WAYGATE_PROFILE_UPDATE_HOURS`, `WAYGATE_SUB_PAGE_TEMPLATE_FILE` |
| Security & proxies | `WAYGATE_SESSION_TTL_HOURS`, `WAYGATE_SECURE_COOKIES`, `WAYGATE_TRUST_PROXY_CLIENT`, `WAYGATE_TRUSTED_PROXIES` (CSV CIDRs), `WAYGATE_ALLOW_UNSAFE_RAW_CONFIG`, `WAYGATE_ALLOWED_CUSTOM_API_ORIGINS` (CSV origins) |
| Polling & probes | `WAYGATE_METRICS_INTERVAL_SEC`, `WAYGATE_METRICS_RETENTION_DAYS`, `WAYGATE_IP_CHECK_INTERVAL_SEC`, `WAYGATE_AGENT_TIMEOUT_SEC`, `WAYGATE_PROBE_URL`, `WAYGATE_TRANSIT_PAYLOAD_PROBE_INTERVAL_SEC`, `WAYGATE_TRANSIT_PAYLOAD_PROBE_BYTES`, `WAYGATE_TRANSIT_PAYLOAD_PROBE_URL` |
| Telegram & webhooks | `WAYGATE_TELEGRAM_ENABLED`, `WAYGATE_TELEGRAM_BOT_TOKEN_FILE`, `WAYGATE_TELEGRAM_ALLOWED_CHAT_IDS`, `WAYGATE_TELEGRAM_ALLOWED_USER_IDS`, `WAYGATE_TELEGRAM_API_BASE_URL`, `WAYGATE_SECURITY_WEBHOOK_ENABLED`, `WAYGATE_SECURITY_WEBHOOK_SECRET_FILE`, `WAYGATE_SECURITY_WEBHOOK_SECRET`, `WAYGATE_SECURITY_WEBHOOK_RATE_LIMIT_PER_MIN` |

### Default Listen Addresses & Ports

| Component | Config Field | Default Address | Recommended Exposure | Purpose |
| --- | --- | --- | --- | --- |
| `waygated` | `admin_listen` | `127.0.0.1:8090` | Loopback, SSH tunnel, or HTTPS proxy | Admin API (`/api/v1/*`), SSE, embedded Web UI |
| `waygated` | `sub_listen` | `127.0.0.1:8091` | Public HTTPS reverse proxy (read-only) | Subscription delivery (`/<sub_prefix>/<sub_token>`, `/healthz`) |
| `waygated` | `agent_tunnel_listen` | `""` (disabled) | Public TLS 1.3 or L7 `wss://` proxy | Outbound `waygate-agent` reverse tunnels and enrollment (`127.0.0.1:9443` in example config, `0.0.0.0:9443` in Docker and bare-metal `tls://`) |
| `waygate-agent` | `listen_addr` | `127.0.0.1:9223` *(legacy `listen` mode only)* | Private overlay / mTLS | Direct-mode mTLS agent API (unused in `reverse` mode) |
| Proxy cores | `xray_grpc_addr` / `clash_api` | `127.0.0.1:10085` / `127.0.0.1:9090` | Loopback only | Local traffic stats and live user sync |

`admin_listen`, `sub_listen`, and `agent_tunnel_listen` cannot overlap. When enabling the reverse-tunnel listener, set `agent_tunnel_public_url` to `tls://tunnel.example.com:9443` or `wss://tunnel.example.com/agent/tunnel`.

### Initial Bootstrap

```sh
waygated pki init --config /etc/waygate/waygated.json
waygated migrate --config /etc/waygate/waygated.json
waygated admin init --config /etc/waygate/waygated.json --username admin
waygated serve --config /etc/waygate/waygated.json
```

In a terminal, `waygated admin init` hides password input. For automation, pass `--password-stdin` or `--password-file /etc/waygate/admin.pass` (`0600`; delete it right after).

### `waygated` CLI Reference

All subcommands accepting `--config` honor `WAYGATE_CONFIG`; `pki` subcommands also honor `WAYGATE_PKI_DIR` and `WAYGATE_DATA_DIR`. Run `waygated <subcommand> --help` for details:

- `waygated version` — print version, commit, build date, and `web_embedded` status.
- `waygated pki init [--config <path>] [--pki-dir <dir>] [--force]` — create the internal ECDSA P-256 CA and `waygated` client mTLS cert.
- `waygated pki status [--config <path>] [--pki-dir <dir>] [--json]` — inspect CA, client, and node certificate expiry and SANs.
- `waygated pki revoke --serial <hex> [--cn <agent-id>] [--reason <text>] [--config <path>]` — revoke a node certificate serial and drop live tunnel sessions.
- `waygated pki issue-node` / `waygated pki rotate-node` — direct-mode certificate helpers (see [Legacy & Migration Notes](#8-legacy--migration-notes)).
- `waygated crypto rotate-key <--in-place | --new-key-file <path> | --upgrade-only> [--config <path>] [--master-key <path>] [--previous-key-file <path>] [--dry-run] [--json]` — re-encrypt all database secrets inside one atomic transaction with round-trip verification before commit. Run `--dry-run` first, then restart `waygated` after rotation.
- `waygated reality keygen [--json]` — generate an X25519 REALITY keypair and 16-hex-char `short_id`.
- `waygated admin init --username <user> [--role owner|operator|viewer] [--password-stdin | --password-file <0600-path>] [--config <path>]` — create an administrator (default role `owner`).
- `waygated admin reset-password --username <user> [--password-stdin | --password-file <0600-path>] [--config <path>]` — reset an admin password and revoke active sessions.
- `waygated migrate [--config <path>]` — apply pending PostgreSQL migrations under an advisory lock and exit.
- `waygated serve [--config <path>] [--allow-unsafe-raw-config]` — run control-plane listeners, metrics, alerts, reconciliation, and Telegram integration.

---

## 3. Node Agent (`waygate-agent`)

### Recommended: One-Command Reverse-Tunnel Enrollment

Create a single-use join token (default TTL 15 minutes, range `1..1440`) under **Nodes -> Add Node** and run the printed command on the target Linux host (`amd64`/`arm64`):

```sh
curl -fsSL https://github.com/prorok210/waygate/releases/latest/download/install-agent.sh | \
  sudo WAYGATE_JOIN_TOKEN='<token>' sh -s -- \
    --server 'tls://tunnel.example.com:9443' \
    --ca-sha256 '<64-hex-ca-fingerprint>'
```

- `install-agent.sh` verifies `SHA256SUMS`, creates the `waygate-agent` account and `0700` directories, passes the token over stdin to `waygate-agent join`, and starts `waygate-agent.service` with zero inbound management ports.
- Useful flags: `--name <node-name>`, `--version <vX.Y.Z>`, `--release-base-url <url>`, `--config-dir <path>` (`/etc/waygate-agent`), `--data-dir <path>` (`/var/lib/waygate-agent`), and `--no-start` (plus env `WAYGATE_INSTALL_ALLOW_HTTP=1` for local HTTP test mirrors).
- If `waygate-agent` is already installed, run `sudo -u waygate-agent env WAYGATE_JOIN_TOKEN='<token>' waygate-agent join --server <url> --ca-sha256 <64-hex>` (or use `--token-stdin` / `--token-file <0600-path>`). When run manually as `root`, `join` sets ownership of written files to `waygate-agent:waygate-agent`.
- See [`docs/SECURITY_MODEL.md`](SECURITY_MODEL.md#3-node-mtls-enrollment-pinning--live-revocation) for enrollment cryptography and [`deploy/cloud-init/waygate-agent.yaml`](../deploy/cloud-init/waygate-agent.yaml) for cloud-init provisioning.

### Agent Configuration & Environment Variables (`WAYGATE_AGENT_*`)

Reference config: [`configs/waygate-agent.example.json`](../configs/waygate-agent.example.json). Precedence for `waygate-agent serve` is **CLI flags > `WAYGATE_AGENT_*` env vars > JSON config**.

| Category | Environment Variables |
| --- | --- |
| Config & transport | `WAYGATE_AGENT_CONFIG`, `WAYGATE_AGENT_MODE` (`reverse` or legacy `listen`), `WAYGATE_AGENT_CONTROL_PLANE_ADDR`, `WAYGATE_AGENT_TUNNEL_KEEPALIVE_SEC` (`5..120`), `WAYGATE_AGENT_LISTEN_ADDR` (legacy `listen` mode) |
| Identity & core | `WAYGATE_AGENT_ROLE` (`node`), `WAYGATE_AGENT_CORE_TYPE` (`none`/`xray`/`singbox`/`haproxy`), `WAYGATE_AGENT_KEEP_CORE_ON_EXIT` (bool) |
| Directories & state | `WAYGATE_AGENT_DATA_DIR`, `WAYGATE_AGENT_STATE_PATH`, `WAYGATE_AGENT_CORES_DIR`, `WAYGATE_AGENT_RUNTIME_DIR`, `WAYGATE_AGENT_LOGS_DIR`, `WAYGATE_AGENT_TLS_CERTS_DIR` |
| mTLS & enrollment | `WAYGATE_AGENT_CA_CERT`, `WAYGATE_AGENT_CERT`, `WAYGATE_AGENT_KEY`, `WAYGATE_AGENT_ALLOWED_CLIENT_CN`, `WAYGATE_JOIN_TOKEN` (`join` command only) |
| Subscription mirrors | `WAYGATE_AGENT_MIRROR_LISTEN_HOST`, `WAYGATE_AGENT_MIRROR_CACHE_ENABLED` (bool), `WAYGATE_AGENT_MIRROR_CACHE_STALE_TTL_SEC` (`1..604800`), `WAYGATE_AGENT_MIRROR_CACHE_MAX_ENTRIES` (`1..65536`), `WAYGATE_AGENT_MIRROR_CACHE_MAX_BYTES` (`1024..134217728`) |
| Xray core | `WAYGATE_AGENT_XRAY_BIN`, `WAYGATE_AGENT_XRAY_CONFIG`, `WAYGATE_AGENT_XRAY_LAST_GOOD`, `WAYGATE_AGENT_XRAY_GRPC_ADDR` (loopback only) |
| sing-box core | `WAYGATE_AGENT_SINGBOX_BIN`, `WAYGATE_AGENT_SINGBOX_CONFIG`, `WAYGATE_AGENT_SINGBOX_LAST_GOOD` |
| HAProxy core | `WAYGATE_AGENT_HAPROXY_BIN`, `WAYGATE_AGENT_HAPROXY_CONFIG_PATH` |
| Metrics & probes | `WAYGATE_AGENT_PROC_ROOT`, `WAYGATE_AGENT_DISK_PATH`, `WAYGATE_AGENT_PROBE_DEFAULT_URL` |

### Runtime Layout & Zero-Downtime Restarts

`waygate-agent` keeps all state under `/var/lib/waygate-agent` (`0700`/`0600`, symlinks refused): `state.json`, `cores/`, `runtime/`, `logs/core.log`, `tls-certs/`, and `mirrors/`.

[`deploy/systemd/waygate-agent.service`](../deploy/systemd/waygate-agent.service) pairs `KillMode=process` with `--keep-core-on-exit`, so restarting or upgrading `waygate-agent` leaves active proxy connections running and re-attaches via `runtime/proc.json`. To stop the proxy core itself, click **Deactivate** in the Web UI (or call `POST /agent/v1/core/stop`). Removing the package stops the full cgroup.

---

## 4. Packages, Systemd & Docker Compose

### Turnkey Docker Compose (`scripts/quickstart.sh`)

Run from the repository root:

```sh
./scripts/quickstart.sh
```

The script checks Docker and Compose, creates `0700` `deploy/docker/secrets/` and `deploy/docker/data/` directories (refusing symlinks), generates `postgres.password`, `database.url`, and a 32-byte `master.key` (`0600`), sets UID `65532:65532` ownership on Linux automatically, seeds `master.key` into the `waygate_state` volume if empty, pulls the pinned PostgreSQL 17 image and builds `waygated` locally as `waygate/waygated:local` (pass `--pull` with a schema-compatible `WAYGATE_IMAGE` to pull pinned PostgreSQL 17 and `waygated` images instead), runs `pki init` if needed, starts the stack, and waits for `/api/v1/health`.

Manual Compose details ([`deploy/docker/docker-compose.yml`](../deploy/docker/docker-compose.yml), [`deploy/docker/.env.example`](../deploy/docker/.env.example), [`deploy/docker/waygated.docker.json`](../deploy/docker/waygated.docker.json)):

- Runs digest-pinned PostgreSQL 17 alongside `waygate/waygated:local` (built from this checkout so it matches `waygated.docker.json`) with `read_only: true`, `tmpfs: [/tmp]`, `cap_drop: [ALL]`, `no-new-privileges:true`, `mem_limit: 768m`, and `GOMEMLIMIT=512MiB`. Set `WAYGATE_IMAGE` to a published GHCR tag only when its config schema matches `waygated.docker.json`; `v0.12.0` predates `allowed_custom_api_origins` and `crypto` and will reject `main`'s file.
- Loads DB credentials from secret files (`POSTGRES_PASSWORD_FILE` and `database.url_file` -> `/run/secrets/waygate_db_url`). If setting up manually on Linux without `quickstart.sh`, run `chmod 600` on both files and `chown 65532:65532 ./secrets/database.url`.
- Publishes `127.0.0.1:8090` (Admin/UI), `127.0.0.1:8091` (Subscriptions), and `0.0.0.0:9443` (reverse tunnel).
- Startup logs a warning that `postgres:5432` uses `sslmode=disable`; this is normal on the isolated Compose bridge network.
- If a host Nginx/Caddy proxies into Docker, set `trust_proxy_client: true` and add your Docker bridge subnet (for example `172.16.0.0/12`) to `trusted_proxies` in `waygated.docker.json`.
- Dockerfiles: [`deploy/docker/Dockerfile.waygated`](../deploy/docker/Dockerfile.waygated) (`EXPOSE 8090 8091 9443`) and [`deploy/docker/Dockerfile.waygate-agent`](../deploy/docker/Dockerfile.waygate-agent) (zero exposed ports). Both run as non-root (`65532:65532`).

### `.deb` / `.rpm` Post-Install Steps

Packages create system accounts, directories, tmpfiles rules, systemd units, and example configs without starting services:

- **`waygated`:**
  1. Copy `/etc/waygate/waygated.example.json` to `/etc/waygate/waygated.json` and update public URLs and `agent_tunnel_listen`.
  2. Save your PostgreSQL DSN in `/etc/waygate/database.url` (`0600 waygate:waygate`).
  3. Run `pki init`, `migrate`, and `admin init` as `waygate`, then `sudo systemctl enable --now waygated`.
- **`waygate-agent`:**
  1. Run `sudo -u waygate-agent env WAYGATE_JOIN_TOKEN='<token>' waygate-agent join --server 'tls://tunnel.example.com:9443' --ca-sha256 '<64-hex>'`.
  2. Run `sudo systemctl enable --now waygate-agent`.

### Hardened Systemd Units

- [`deploy/systemd/waygated.service`](../deploy/systemd/waygated.service) runs as `waygate:waygate` with `ReadWritePaths=/var/lib/waygate`, `ReadOnlyPaths=/etc/waygate`, `MemoryHigh=512M`, `MemoryMax=768M`, `MemorySwapMax=0`, and `GOMEMLIMIT=512MiB`. Keep secret files (`0600 waygate:waygate`) in `/etc/waygate/`: `database.url`, `telegram.token` (if enabled), and `security-webhook.secret` (if enabled). Raw core config mode is off by default (`allow_unsafe_raw_config: false`).
- [`deploy/systemd/waygate-agent.service`](../deploy/systemd/waygate-agent.service) runs as `waygate-agent:waygate-agent` with `CAP_NET_BIND_SERVICE` so managed cores and mirrors can bind `:443` without root.

---

## 5. Reverse Proxy & Listener Isolation

- **Admin/UI (`:8090`):** Access via SSH tunnel (`ssh -L 8090:127.0.0.1:8090 user@panel.example.com`), private VPN, or HTTPS proxy. Behind a proxy, set `trust_proxy_client: true`, list exact proxy CIDRs in `trusted_proxies` (default `["127.0.0.0/8", "::1/128"]`), and disable response buffering on `/api/v1/events/stream`.
- **Subscriptions (`:8091`):** Expose publicly over HTTPS on its own server block (matching `sub_base_url`) and/or serve via Managed Subscription Mirrors on reverse-tunnel nodes.
- **Reverse tunnel over `wss://` (optional):** Forward `/agent/tunnel` (with WebSocket upgrade and long timeouts) and `/agent/enroll` to `agent_tunnel_listen` (`127.0.0.1:9443`).

### Nginx Example

```nginx
# Admin/UI (panel.example.com -> 127.0.0.1:8090)
server {
    listen 443 ssl http2;
    server_name panel.example.com;
    # ssl_certificate / ssl_certificate_key ...

    location = /api/v1/events/stream {
        proxy_pass http://127.0.0.1:8090;
        proxy_http_version 1.1;
        proxy_set_header Connection "";
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_buffering off;
        proxy_cache off;
        add_header X-Accel-Buffering no;
        proxy_read_timeout 1h;
    }

    location / {
        proxy_pass http://127.0.0.1:8090;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
    }
}

# Read-only Subscriptions (sub.example.com -> 127.0.0.1:8091)
server {
    listen 443 ssl http2;
    server_name sub.example.com;
    # ssl_certificate / ssl_certificate_key ...

    location / {
        proxy_pass http://127.0.0.1:8091;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
    }
}

# Optional: wss:// Agent Reverse-Tunnel (tunnel.example.com -> 127.0.0.1:9443)
server {
    listen 443 ssl http2;
    server_name tunnel.example.com;
    # ssl_certificate / ssl_certificate_key ...

    location = /agent/tunnel {
        proxy_pass https://127.0.0.1:9443;
        proxy_ssl_trusted_certificate /etc/waygate/ca.crt; # readable copy of /var/lib/waygate/pki/ca.crt
        proxy_ssl_verify on;
        proxy_http_version 1.1;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection "upgrade";
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_read_timeout 24h;
        proxy_send_timeout 24h;
    }

    location = /agent/enroll {
        proxy_pass https://127.0.0.1:9443;
        proxy_ssl_trusted_certificate /etc/waygate/ca.crt; # readable copy of /var/lib/waygate/pki/ca.crt
        proxy_ssl_verify on;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
    }
}
```

### Caddy Example

```caddyfile
panel.example.com {
    reverse_proxy 127.0.0.1:8090 {
        flush_interval -1
    }
}

sub.example.com {
    reverse_proxy 127.0.0.1:8091
}

# Optional: wss:// Agent Reverse-Tunnel
tunnel.example.com {
    @agent path /agent/tunnel /agent/enroll
    reverse_proxy @agent https://127.0.0.1:9443 {
        transport http {
            tls_trusted_ca_certs /etc/waygate/ca.crt # readable copy of /var/lib/waygate/pki/ca.crt
        }
    }
}
```

---

## 6. Upgrades

- **`waygated`:**
  1. Back up PostgreSQL (`pg_dump --format=custom`) before minor upgrades.
  2. If `database.auto_migrate` is `false`, run `waygated migrate --config /etc/waygate/waygated.json` first.
  3. **`.deb`/`.rpm`:** install the new package (`apt install ./waygated_*.deb` or `rpm -Uvh waygated_*.rpm`); post-install runs `systemctl try-restart waygated.service`.
  4. **Docker Compose:** update the checkout and run `docker compose up -d --build` (or set `WAYGATE_IMAGE` in `deploy/docker/.env` to a schema-compatible release tag and run `docker compose pull && docker compose up -d`).
- **`waygate-agent` (zero-downtime):** Upgrade the package or replace `/usr/local/bin/waygate-agent` and run `systemctl restart waygate-agent`. Because of `KillMode=process` and `--keep-core-on-exit`, active client traffic continues while the new agent re-attaches.

---

## 7. PKI Revocation, Rotation & Backups

### Revoking and Re-Enrolling a Reverse-Mode Node

- **Web UI (`owner` + step-up):** Open **Node -> Overview -> Revoke certificate**. Works for online and offline nodes. After revocation, the dialog offers **Create Join Token / Re-enroll** (without reusing `node_name`, so rename or delete the old node first if you want the same name).
- **Admin API (`owner` + step-up):** `POST /api/v1/nodes/{id}/pki/revoke` with optional `{"serial_hex": "...", "reason": "..."}`.
- **CLI:** `waygated pki revoke --config /etc/waygate/waygated.json --serial <hex> --cn <agent-id> --reason "key rotation"`.
- Revocation persists in PostgreSQL, broadcasts over `LISTEN/NOTIFY`, drops live tunnel sessions presenting that serial immediately, and rejects future handshakes.
- To re-enroll, generate a fresh join token and re-run `waygate-agent join` (or `install-agent.sh`) with `--server` and `--ca-sha256`.
- Both `waygated` and `waygate-agent` hot-reload certificates and CA bundles on `SIGHUP` (`systemctl reload ...`).

### Backups & Recovery

Back up at the PostgreSQL and secret-file layers (there is no in-app dump endpoint):

1. **PostgreSQL:** Schedule `pg_dump --format=custom` or continuous archiving (`pgBackRest` / managed snapshots).
2. **Encryption key & PKI:** Back up `master.key` (on Docker Compose quickstart: `deploy/docker/data/master.key`; on systemd: `/var/lib/waygate/master.key`) and `/var/lib/waygate/pki/` offline with `0600` permissions. Encrypted database fields cannot be recovered without the matching `master.key`.
3. **Rotating `master.key`:** Run `waygated crypto rotate-key --config /etc/waygate/waygated.json --in-place` (dry-run first with `--dry-run`) or `--new-key-file <path>`.

---

## 8. Legacy & Migration Notes

- **Legacy `v1:` encryption migration:** New deployments write `v2:<kid>` AES-256-GCM ciphertexts automatically. Existing installs with legacy `v1:` rows can read them transparently, upgrade them with `waygated crypto rotate-key --upgrade-only`, and then set `crypto.strict_v2: true` (`WAYGATE_CRYPTO_STRICT_V2=true`) to reject `v1:`. During manual dual-key rollover, set `WAYGATE_PREVIOUS_MASTER_KEY_PATH` for read fallback until rotation completes.
- **Legacy direct-mode (`listen`) agents:** Prefer outbound `reverse` mode for new nodes. If maintaining older direct-mode nodes listening on `:9223`:
  - Issue a server cert with `waygated pki issue-node --name <node> <--ip <ip,...> | --dns <fqdn>>`.
  - Rotate existing certs with `waygated pki rotate-node --config /etc/waygate/waygated.json --name node-1 --days 365`, copy `node.crt` and `node.key` to the host, then run `systemctl reload waygate-agent && systemctl reload waygated`.

---

## 9. Troubleshooting & FAQ

### Agent reverse tunnel cannot connect

1. Confirm `agent_tunnel_listen` is non-empty and listening on a reachable interface (`0.0.0.0:9443` for bare-metal `tls://`, or `127.0.0.1:9443` behind a `wss://` proxy) and that firewall rules allow TCP `9443` (or `443` for `wss://`) on the `waygated` host.
2. Verify `agent_tunnel_public_url` matches the exact scheme, host, and port passed to `--server`.
3. For `wss://`, check that the proxy forwards `Upgrade` and `Connection "upgrade"` on `/agent/tunnel` with long read/send timeouts and trusts `/etc/waygate/ca.crt`.
4. Confirm `--ca-sha256` matches the current `ca.crt` fingerprint; regenerate the command in **Nodes -> Add Node** if the CA was re-initialized.

### `403` CSRF errors or login loop behind Nginx/Caddy

1. Enable `trust_proxy_client: true` and list the proxy IP or CIDR in `trusted_proxies` (for host Nginx/Caddy in front of Docker Compose, add the Docker bridge subnet such as `172.16.0.0/12`).
2. Forward `Host`, `X-Forwarded-Proto $scheme`, and `X-Forwarded-For` consistently.
3. If testing over plain HTTP locally, keep `secure_cookies: "auto"` (or `"never"` only on isolated loopback). Using `"always"` over plain HTTP causes browsers to drop the `waygate_session` cookie and loop back to login.

### Live updates (SSE) stay stuck polling

Reverse proxies often buffer `text/event-stream` responses. Disable buffering on `/api/v1/events/stream`:

- **Nginx:** `proxy_buffering off;`, `proxy_cache off;`, `add_header X-Accel-Buffering no;`, `proxy_http_version 1.1;`, `proxy_set_header Connection "";`, and `proxy_read_timeout 1h;`.
- **Caddy:** `flush_interval -1` inside the `reverse_proxy` block.

### Managed mirror ACME TLS-ALPN-01 fails or collides on `:443`

- `acme_alpn01` requires direct TCP port `443` reachability to the node. An HTTP-terminating proxy or CDN (such as Cloudflare orange-cloud proxy mode) intercepts the ALPN handshake and breaks issuance — switch the DNS record to DNS-only or use `acme_dns01` instead.
- If another service or `xray`/`singbox` inbound already listens on TCP `:443`, use `haproxy_sni` mode on `:443`, switch the mirror to `dedicated_port` on another port with `acme_dns01`, or pick a different node.

### Locked-out admin password or lost 2FA device

- **Forgotten password:** Run `waygated admin reset-password --config /etc/waygate/waygated.json --username <user>` (works inside Docker via `docker compose run --rm -it waygated admin reset-password --username <user>`). This updates the password and revokes existing sessions.
- **Lost authenticator app:** Sign in with one of your single-use recovery codes (`XXXX-XXXX-XXXX-XXXX`).
- **Lost both authenticator app and recovery codes:** There is currently no CLI subcommand for disabling TOTP. Connect to PostgreSQL as an operator with DB access, run `BEGIN; UPDATE admins SET totp_enabled = FALSE, totp_secret_enc = '', totp_last_step = -1, recovery_hashes_json = '[]', updated_at = NOW() WHERE LOWER(username) = LOWER('<user>'); DELETE FROM sessions WHERE admin_id = (SELECT id FROM admins WHERE LOWER(username) = LOWER('<user>')); COMMIT;`, sign in with your password, and immediately re-enable 2FA.

---

See also [`docs/ARCHITECTURE.md`](ARCHITECTURE.md), [`docs/API.md`](API.md), [`docs/SECURITY_MODEL.md`](SECURITY_MODEL.md), and [`SECURITY.md`](../SECURITY.md).
