# Waygate Deployment & Operations Guide

Single reference for installing, configuring, upgrading, and operating `waygated` (Control Plane) and `waygate-agent` (Node Agent). All examples use reserved addresses (`example.com`, RFC 5737, RFC 1918, ULA).

---

## 1. Release Artifacts

Every tagged release (`v*`) on [GitHub Releases](https://github.com/prorok210/waygate/releases) publishes:

- **Linux `.tar.gz` bundles** (`linux/amd64`, `linux/arm64`) containing the static binary (`CGO_ENABLED=0`), example config, and systemd unit, plus `SHA256SUMS`.
- **`.deb` and `.rpm` packages** for `waygated` and `waygate-agent`.
- **Node installer script:** [`scripts/install-agent.sh`](../scripts/install-agent.sh) (also published as a release asset).
- **Multi-arch container images (GHCR):** `ghcr.io/prorok210/waygated` and `ghcr.io/prorok210/waygate-agent`.

---

## 2. Control Plane (`waygated`)

### Requirements & Configuration

- **PostgreSQL 16+** (PostgreSQL 17 recommended). Supply the DSN via `WAYGATE_DATABASE_URL`, `WAYGATE_DATABASE_URL_FILE` (or `database.url_file`, a regular `0600` file with no symlinks), `DATABASE_URL`, or `database.url` (`url` and `url_file` are mutually exclusive). Use TLS (`sslmode=require` or `verify-full`) for non-loopback databases (`waygated` logs a startup warning when a remote DSN uses `sslmode=disable`).
- **Reference config (SSOT):** [`configs/waygated.example.json`](../configs/waygated.example.json). On bare-metal hosts without an L4 proxy in front of the reverse-tunnel listener, change `"agent_tunnel_listen"` from the loopback default (`127.0.0.1:9443`) to `0.0.0.0:9443`.
- **State & encryption files:** `master.key` (`0600`, symlinks refused) and internal PKI files under `pki/` (`0700`/`0600`) default inside `data_dir` (`/var/lib/waygate`). During key rotation cutover, set `WAYGATE_PREVIOUS_MASTER_KEY_PATH` for read fallback. Once legacy rows are upgraded, set `crypto.strict_v2: true` (`WAYGATE_CRYPTO_STRICT_V2=true`) to reject legacy `v1:` ciphertexts.
- **Custom API base URLs (`allowed_custom_api_origins`):** DNS provider (Cloudflare) and Telegram integrations default strictly to their official origins (`https://api.cloudflare.com`, `https://api.telegram.org`). To route through a custom HTTPS proxy or mirror origin, list canonical HTTPS origins (`https://host[:port]`, no path or query) in `allowed_custom_api_origins` (or `WAYGATE_ALLOWED_CUSTOM_API_ORIGINS` as a comma-separated list). Allowlisted origins also appear as selectable choices in the Web UI provider and Telegram settings forms.

### Environment Variable Overrides (`WAYGATE_*` & `WAYGATE_DB_*`)

JSON config fields can be overridden via environment variables. Note that PostgreSQL connection pool overrides use the **`WAYGATE_DB_*`** prefix (not `WAYGATE_DATABASE_*`):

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
| `waygated` | `agent_tunnel_listen` | *(disabled)* (`0.0.0.0:9443` in Docker) | Public TLS 1.3 or L7 `wss://` proxy | Outbound `waygate-agent` reverse tunnels and enrollment |
| `waygate-agent` | `listen_addr` | `127.0.0.1:9223` *(legacy `listen` mode only)* | Private overlay / mTLS | Direct-mode mTLS agent API (unused in `reverse` mode) |
| Proxy cores | `xray_grpc_addr` / `clash_api` | `127.0.0.1:10085` / `127.0.0.1:9090` | Loopback only | Agent-local traffic stats and live user sync |

`admin_listen`, `sub_listen`, and `agent_tunnel_listen` must not overlap. Set `agent_tunnel_public_url` (`tls://tunnel.example.com:9443` or `wss://tunnel.example.com/agent/tunnel`) when enabling the reverse-tunnel listener.

### Initial Bootstrap

```sh
waygated pki init --config /etc/waygate/waygated.json
waygated migrate --config /etc/waygate/waygated.json
waygated admin init --config /etc/waygate/waygated.json --username admin
waygated serve --config /etc/waygate/waygated.json
```

In an interactive terminal, `waygated admin init` prompts for the password securely with echo disabled. For non-interactive provisioning, pass `--password-stdin` or `--password-file /etc/waygate/admin.pass` (the file must have `0600` permissions; delete it immediately after initialization).

### `waygated` CLI Reference

All subcommands accepting `--config` also honor `WAYGATE_CONFIG` (and `pki` subcommands honor `WAYGATE_PKI_DIR` / `WAYGATE_DATA_DIR`). Run `waygated <subcommand> --help` for full details:

- `waygated version` — print version, commit, build date, and `web_embedded` status.
- `waygated pki init [--config <path>] [--pki-dir <dir>] [--force]` — create the internal ECDSA P-256 CA and `waygated` client mTLS cert.
- `waygated pki issue-node --name <node> <--ip <ip,...> | --dns <fqdn>> [--config <path>] [--pki-dir <dir>] [--out-dir <dir>]` — issue a server mTLS cert/key for legacy direct-mode (`listen`) agents.
- `waygated pki rotate-node --name <node> [--ip <ip,...>] [--dns <fqdn>] [--days <0|1..3650>] [--config <path>] [--pki-dir <dir>] [--out-dir <dir>]` — atomically reissue a direct-mode node certificate (preserving existing SANs when `--ip`/`--dns` are omitted).
- `waygated pki status [--config <path>] [--pki-dir <dir>] [--json]` — inspect CA, client, and direct-mode node certificate expiry and SANs.
- `waygated pki revoke --serial <hex> [--cn <agent-id>] [--reason <text>] [--config <path>]` — revoke a node certificate serial immediately (persists to PostgreSQL and drops live reverse-tunnel sessions via `LISTEN/NOTIFY`).
- `waygated crypto rotate-key <--in-place | --new-key-file <path> | --upgrade-only> [--config <path>] [--master-key <path>] [--previous-key-file <path>] [--dry-run] [--json]` — re-encrypt all stored database secrets in a single atomic transaction with round-trip verification before commit. Run `--dry-run` first; `--upgrade-only` upgrades legacy `v1:` ciphertexts to `v2:` under the current key. Restart `waygated` after rotation.
- `waygated reality keygen [--json]` — generate an X25519 REALITY keypair and 16-hex-char `short_id`.
- `waygated admin init --username <user> [--role owner|operator|viewer] [--password-stdin | --password-file <0600-path>] [--config <path>]` — create an administrator account (default role `owner`).
- `waygated admin reset-password --username <user> [--password-stdin | --password-file <0600-path>] [--config <path>]` — reset an admin password and revoke active sessions.
- `waygated migrate [--config <path>]` — run pending PostgreSQL migrations under an advisory lock and exit (recommended before rolling out `serve` when `database.auto_migrate` is `false`).
- `waygated serve [--config <path>] [--allow-unsafe-raw-config]` — run control-plane listeners, metrics, alerts, reconciliation, and Telegram integration.

---

## 3. Node Agent (`waygate-agent`)

### Recommended: One-Command Reverse-Tunnel Enrollment

Create a short-lived single-use join token (default TTL 15 minutes, configurable `1..1440` min) in the Web UI (**Nodes -> Add Node**) and run the generated command on the Linux host (`amd64`/`arm64`):

```sh
curl -fsSL https://github.com/prorok210/waygate/releases/latest/download/install-agent.sh | \
  sudo WAYGATE_JOIN_TOKEN='<token>' sh -s -- \
    --server 'tls://tunnel.example.com:9443' \
    --ca-sha256 '<64-hex-ca-fingerprint>'
```

- `install-agent.sh` downloads and verifies `SHA256SUMS`, creates the `waygate-agent` system account and `0700` directories, pipes `WAYGATE_JOIN_TOKEN` via `--token-stdin` into `waygate-agent join` as `waygate-agent`, and installs/starts `waygate-agent.service` with zero inbound management ports.
- Useful `install-agent.sh` options: `--name <node-name>`, `--version <vX.Y.Z>`, `--release-base-url <url>`, `--config-dir <path>` (default `/etc/waygate-agent`), `--data-dir <path>` (default `/var/lib/waygate-agent`), and `--no-start` (plus env `WAYGATE_INSTALL_ALLOW_HTTP=1` for private HTTP mirrors).
- If `waygate-agent` is already installed (e.g. via `.deb`/`.rpm`), run `sudo -u waygate-agent env WAYGATE_JOIN_TOKEN='<token>' waygate-agent join --server <url> --ca-sha256 <64-hex>` directly (or pass `--token-stdin` / `--token-file <0600-path>`). When invoked manually as `root`, `waygate-agent join` adjusts ownership of written files to `waygate-agent:waygate-agent`.
- For enrollment cryptographic details (`tls://` fingerprint pinning and `wss://` E2E encryption), see [`docs/SECURITY_MODEL.md`](SECURITY_MODEL.md#3-node-mtls-enrollment-pinning--live-revocation). For automated VPS provisioning, see [`deploy/cloud-init/waygate-agent.yaml`](../deploy/cloud-init/waygate-agent.yaml).

### Manual Configuration & Runtime Layout

- **Reference config (SSOT):** [`configs/waygate-agent.example.json`](../configs/waygate-agent.example.json). Run `waygate-agent serve --help` for the complete CLI flag list.
- **Precedence for `serve`:** CLI flags > `WAYGATE_AGENT_*` env vars > JSON config (`--config` or `WAYGATE_AGENT_CONFIG`).
- **Self-contained `/var/lib/waygate-agent` (`0700`/`0600`, symlinks refused):** `waygate-agent` supervises its active proxy core directly under this directory (`state.json`, `cores/`, `runtime/`, `logs/core.log`, `tls-certs/`, `mirrors/`).
- **Zero-downtime restarts & `KillMode=process`:** [`deploy/systemd/waygate-agent.service`](../deploy/systemd/waygate-agent.service) pairs `KillMode=process` with `--keep-core-on-exit` so restarting or upgrading `waygate-agent` (`systemctl restart` / `try-restart`) keeps active VPN connections alive and re-attaches via `runtime/proc.json`. Because `KillMode=process` intentionally leaves the running proxy core alive across `systemctl stop waygate-agent`, stop the proxy core explicitly from the Web UI (**Deactivate**) or `POST /agent/v1/core/stop` when taking a node out of service. Package removal stops the full cgroup cleanly.

---

## 4. Packages, Systemd & Docker Compose

### `.deb` / `.rpm` Post-Install Steps

Installing the `.deb` or `.rpm` packages from GitHub Releases creates the system accounts, directories, tmpfiles rules, systemd units, and example configs without starting services automatically:

- **`waygated` package:** installs `/usr/local/bin/waygated`, `/lib/systemd/system/waygated.service`, and `/etc/waygate/waygated.example.json` (plus `waygate:waygate` user and `/var/lib/waygate`).
  1. Copy `/etc/waygate/waygated.example.json` to `/etc/waygate/waygated.json` and edit your public URLs and `agent_tunnel_listen`.
  2. Write your PostgreSQL DSN to `/etc/waygate/database.url` (`chmod 0600`, `chown waygate:waygate`).
  3. Run `pki init`, `migrate`, and `admin init` as `waygate` (e.g. `sudo -u waygate waygated pki init --config /etc/waygate/waygated.json`), then `sudo systemctl enable --now waygated`.
- **`waygate-agent` package:** installs `/usr/local/bin/waygate-agent`, `/lib/systemd/system/waygate-agent.service`, and `/etc/waygate-agent/agent.example.json` (plus `waygate-agent:waygate-agent` user and `/var/lib/waygate-agent`).
  1. Enroll with a single-use join token: `sudo -u waygate-agent env WAYGATE_JOIN_TOKEN='<token>' waygate-agent join --server 'tls://tunnel.example.com:9443' --ca-sha256 '<64-hex>'`.
  2. Start the daemon: `sudo systemctl enable --now waygate-agent`.

### Hardened Systemd Units

- **Control Plane:** [`deploy/systemd/waygated.service`](../deploy/systemd/waygated.service) runs as `waygate:waygate` with `ReadWritePaths=/var/lib/waygate`, `ReadOnlyPaths=/etc/waygate`, and bounded memory (`MemoryHigh=512M`, `MemoryMax=768M`, `MemorySwapMax=0`, `GOMEMLIMIT=512MiB`). Raw core config editing is disabled by default (`allow_unsafe_raw_config: false`; opt in via `--allow-unsafe-raw-config` or `WAYGATE_ALLOW_UNSAFE_RAW_CONFIG=true`). Keep secret files (`0600 waygate:waygate`) in `/etc/waygate/`:
  - `/etc/waygate/database.url` (when using `database.url_file`)
  - `/etc/waygate/telegram.token` (when Telegram is enabled)
  - `/etc/waygate/security-webhook.secret` (when `security_webhook.enabled` is `true`)
- **Node Agent:** [`deploy/systemd/waygate-agent.service`](../deploy/systemd/waygate-agent.service) runs as `waygate-agent:waygate-agent` with `CAP_NET_BIND_SERVICE` so managed proxy cores and subscription mirrors can bind privileged ports (such as `:443`) without root.

### Docker Compose

- Reference stack: [`deploy/docker/docker-compose.yml`](../deploy/docker/docker-compose.yml), [`deploy/docker/.env.example`](../deploy/docker/.env.example), and [`deploy/docker/waygated.docker.json`](../deploy/docker/waygated.docker.json).
  - Runs digest-pinned PostgreSQL 17 with low-RAM tuning alongside `ghcr.io/prorok210/waygated` (`read_only: true`, `tmpfs: [/tmp]`, `cap_drop: [ALL]`, `no-new-privileges:true`, `mem_limit: 768m`, `GOMEMLIMIT=512MiB`).
  - Loads credentials exclusively from secret files (`POSTGRES_PASSWORD_FILE` and `database.url_file` -> `/run/secrets/waygate_db_url`). On Linux, set `chmod 600` on `./secrets/postgres.password` and `./secrets/database.url`, and `chown 65532:65532 ./secrets/database.url` so the non-root container user (`65532`) can read it.
  - Publishes Admin/UI (`127.0.0.1:8090`) and Subscriptions (`127.0.0.1:8091`) on loopback by default, plus the reverse-tunnel listener (`0.0.0.0:9443`).
  - Run `docker compose build` until the pinned `WAYGATE_VERSION` tag (`v0.13.0`) is published on GHCR (once published, `docker compose pull` works directly), then initialize PKI, start the stack, and create the first admin: `docker compose run --rm waygated pki init`, `docker compose up -d`, `docker compose run --rm -it waygated admin init --username admin`.
  - **Expected startup log:** `waygated` logs a security reminder that `postgres:5432` uses `sslmode=disable`; this is normal inside the isolated Compose bridge network.
  - **Host reverse proxy note:** traffic from a host-installed Nginx/Caddy enters the container from the Docker bridge IP (not `127.0.0.1`). Set `trust_proxy_client: true` and add your Docker bridge subnet (e.g. `172.16.0.0/12`) to `trusted_proxies` in `waygated.docker.json`.
- Dockerfiles: [`deploy/docker/Dockerfile.waygated`](../deploy/docker/Dockerfile.waygated) (`EXPOSE 8090 8091 9443`) and [`deploy/docker/Dockerfile.waygate-agent`](../deploy/docker/Dockerfile.waygate-agent) (reverse-first, zero exposed inbound ports). Both use digest-pinned multi-arch base images and run as non-root (`65532:65532`).

---

## 5. Reverse Proxy & Listener Isolation

- **Admin/UI (`admin_listen`, `:8090`):** access via SSH tunnel (`ssh -L 8090:127.0.0.1:8090 user@panel.example.com`), private VPN, or HTTPS reverse proxy. When behind a proxy, enable `trust_proxy_client: true`, restrict `trusted_proxies` to exact proxy CIDRs (default `["127.0.0.0/8", "::1/128"]`), and disable response buffering on `/api/v1/events/stream`.
- **Subscriptions (`sub_listen`, `:8091`):** expose publicly over HTTPS on a separate host/block (setting `sub_base_url` to that origin) and/or distribute via **Managed Subscription Mirrors** on reverse-tunnel nodes.
- **Reverse-tunnel over `wss://` (optional):** if `agent_tunnel_public_url` uses `wss://`, forward `/agent/tunnel` (WebSocket upgrade, long read/send timeouts) and `/agent/enroll` to `agent_tunnel_listen` (`127.0.0.1:9443`).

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

- **Upgrading `waygated`:**
  1. Take a PostgreSQL backup (`pg_dump --format=custom`) before upgrading across minor versions.
  2. If `database.auto_migrate` is `false`, run `waygated migrate --config /etc/waygate/waygated.json` before starting the new binary.
  3. **`.deb` / `.rpm`:** install the new package (`apt install ./waygated_*.deb` or `rpm -Uvh waygated_*.rpm`); the post-install script reloads systemd and runs `systemctl try-restart waygated.service`.
  4. **Docker Compose:** update `WAYGATE_VERSION` in `.env` and run `docker compose pull && docker compose up -d` (or `docker compose up -d --build` for local builds).
- **Upgrading `waygate-agent` (zero-downtime):**
  - Upgrade the `.deb`/`.rpm` package (which runs `systemctl try-restart waygate-agent.service`) or replace `/usr/local/bin/waygate-agent` and run `systemctl restart waygate-agent`.
  - Because `waygate-agent.service` uses `KillMode=process` and `--keep-core-on-exit`, the supervised proxy core keeps serving client traffic uninterrupted while the upgraded agent re-attaches via `runtime/proc.json`.

---

## 7. PKI Rotation, Revocation & Backups

### Node PKI Revocation & Rotation

1. **Immediate revocation (Web UI, Admin API, or CLI):**
   - **Web UI (`owner` + step-up):** open **Node -> Overview -> Revoke certificate**. Works for both online and offline nodes (automatically resolves the live tunnel peer certificate, direct-mode node certificate, or persisted `last_cert_serial_hex`, with manual hex input fallback if unrecorded).
     - On **reverse-mode** nodes, closing the revocation confirmation offers **Create Join Token / Re-enroll** to immediately generate a replacement single-use join token (the token intentionally omits `node_name` so the replacement node does not collide with the existing node name; delete or rename the revoked node first if you want to reuse its name).
     - On **direct-mode** nodes, the confirmation dialog displays the `waygated pki rotate-node --name <node>` command to reissue and deploy a replacement certificate.
   - **Admin API (`owner` + active step-up):** call `POST /api/v1/nodes/{id}/pki/revoke` with optional `{"serial_hex": "...", "reason": "..."}`.
   - **CLI:** run `waygated pki revoke --config /etc/waygate/waygated.json --serial <hex> --cn <agent-id> --reason "key rotation"`.
   - Revocation persists the serial in PostgreSQL, broadcasts a schema-scoped `LISTEN/NOTIFY` event (with periodic sync fallback), immediately drops live reverse-tunnel sessions presenting that serial, evicts cached direct-mode mTLS clients, and rejects future handshakes.
2. **Re-enrolling a reverse-mode node:**
   - Reverse-mode agents keep their private keys strictly on the node host. After revoking the old serial, generate a fresh single-use join token (from the post-revoke dialog or **Nodes -> Add Node**) and run `waygate-agent join` (or `install-agent.sh`) on the host with `--server` and `--ca-sha256` to generate a new ECDSA P-256 keypair, write updated `/etc/waygate-agent/pki/` credentials, and reconnect.
3. **Zero-downtime certificate reload (`SIGHUP`):**
   - Both `waygated` and `waygate-agent` reload mTLS certificates and CA bundles on `SIGHUP` without restarting running proxy cores (reverse agents recycle their outbound tunnel to present updated client certificates):

```sh
# Direct-mode (legacy) node certificate rotation:
waygated pki rotate-node --config /etc/waygate/waygated.json --name node-1 --days 365
# Copy updated node.crt / node.key to the direct-mode host, then reload:
systemctl reload waygate-agent
systemctl reload waygated
```

### Backups & Recovery

Waygate does not provide an in-app database backup endpoint; back up at the PostgreSQL and secret-file layer:

1. **PostgreSQL:** schedule logical dumps (`pg_dump --format=custom`) or continuous archiving (`pgBackRest` / managed snapshots).
2. **Encryption key & PKI:** back up `/var/lib/waygate/master.key` and `/var/lib/waygate/pki/` offline with restricted permissions (`0600`). Encrypted database fields cannot be decrypted without the matching `master.key`. To rotate `master.key` safely, run `waygated crypto rotate-key --config /etc/waygate/waygated.json --in-place` (or write a new key with `--new-key-file` and roll over with `WAYGATE_PREVIOUS_MASTER_KEY_PATH`).

See also [`docs/ARCHITECTURE.md`](ARCHITECTURE.md), [`docs/API.md`](API.md), [`docs/SECURITY_MODEL.md`](SECURITY_MODEL.md), and [`SECURITY.md`](../SECURITY.md).
