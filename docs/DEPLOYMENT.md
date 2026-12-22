# Waygate Deployment & Operations Guide

Single reference for installing, configuring, and operating `waygated` (Control Plane) and `waygate-agent` (Node Agent). All examples use reserved addresses (`example.com`, RFC 5737, RFC 1918, ULA).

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

- **PostgreSQL 16+** (PostgreSQL 17 recommended). Supply the DSN via one of: `WAYGATE_DATABASE_URL`, `WAYGATE_DATABASE_URL_FILE` (or `database.url_file`, regular file with mode `<= 0600`, no symlinks), `DATABASE_URL`, or `database.url` (`url` and `url_file` cannot both be set). Use TLS (`sslmode=require` or `verify-full`) for non-loopback PostgreSQL connections (`waygated` logs a startup warning when a remote DSN uses `sslmode=disable`).
- **Reference config (SSOT):** [`configs/waygated.example.json`](../configs/waygated.example.json) (all fields can also be overridden with `WAYGATE_*` env vars).
- **Listeners:**
  - `admin_listen` (default `127.0.0.1:8090`) — Admin API + Web UI. Never exposed publicly by default.
  - `sub_listen` (default `127.0.0.1:8091`) — isolated read-only Subscription listener. Must not overlap `admin_listen` or `agent_tunnel_listen`.
  - `agent_tunnel_listen` (optional, e.g. `0.0.0.0:9443` or `127.0.0.1:9443` behind an L7 proxy) + `agent_tunnel_public_url` (`tls://tunnel.example.com:9443` or `wss://tunnel.example.com/agent/tunnel`) — TLS 1.3 reverse-tunnel and enrollment listener.
- **State files:** `master.key` (`0600`, owner UID verified, symlinks refused) and internal CA/mTLS files under `pki/` (`0700`/`0600`) default inside `data_dir` (`/var/lib/waygate`). During key rotation cutover, `WAYGATE_PREVIOUS_MASTER_KEY_PATH` can supply a previous `master.key` for read fallback.

### Initial Bootstrap

```sh
waygated pki init --config /etc/waygate/waygated.json
waygated migrate --config /etc/waygate/waygated.json
waygated admin init --config /etc/waygate/waygated.json --username admin --password-file /etc/waygate/admin.pass
waygated serve --config /etc/waygate/waygated.json
```

### `waygated` CLI Reference

Run `waygated <subcommand> --help` for full flag details:

- `waygated version` — print version, commit, build date, and `web_embedded` status.
- `waygated pki init [--config <path>] [--pki-dir <dir>] [--force]` — create the internal ECDSA P-256 CA and `waygated` client mTLS cert.
- `waygated pki issue-node --name <node> [--ip <ip,...>] [--dns <fqdn>] [--out-dir <dir>]` — issue a server mTLS cert/key for legacy direct-mode (`listen`) agents.
- `waygated pki rotate-node --name <node> [--ip <ip,...>] [--dns <fqdn>] [--days <0|1..3650>]` — atomically reissue a node certificate (preserving SANs when `--ip`/`--dns` are omitted).
- `waygated pki status [--json]` — inspect CA, client, and node certificate expiry and SANs.
- `waygated pki revoke --serial <hex> [--reason <text>] [--config <path>]` — persist a revoked client certificate serial in `revoked_cert_serials` so compromised node certificates are rejected immediately on tunnel handshake.
- `waygated crypto rotate-key [--config <path>] [--new-key-file <path> | --in-place | --upgrade-only] [--previous-key-file <path>] [--dry-run] [--json]` — durably stages the new key (`0600`, `O_NOFOLLOW`, `fsync`) before atomically re-encrypting all 10 encrypted database columns (9 `*_enc` columns plus encrypted `admins.recovery_hashes_json`) under a new `v2:<kid>` key (or upgrading legacy `v1:` rows to `v2:` with row-bound AAD) inside a single advisory-locked PostgreSQL transaction with round-trip verification before commit.
- `waygated reality keygen [--json]` — generate an X25519 REALITY keypair and 16-hex-char `short_id`.
- `waygated admin init --username <user> [--role owner|operator|viewer] [--password-stdin | --password-file <0600-path>]` and `waygated admin reset-password --username <user> ...` — create an admin with an explicit RBAC role (default `owner`) or reset a password (revoking active sessions).
- `waygated migrate [--config <path>]` — run pending PostgreSQL migrations under an advisory lock and exit (recommended before rolling out `serve` when `database.auto_migrate` is `false`).
- `waygated serve [--config <path>] [--allow-unsafe-raw-config]` — run control-plane listeners, metrics, alerts, reconciliation, and Telegram integration.

---

## 3. Node Agent (`waygate-agent`)

### Recommended: One-Command Reverse-Tunnel Enrollment

Create a short-lived single-use join token in the Web UI (**Nodes -> Add Node**) and run the generated command on the Linux host (`amd64`/`arm64`):

```sh
curl -fsSL https://github.com/prorok210/waygate/releases/latest/download/install-agent.sh | \
  sudo WAYGATE_JOIN_TOKEN='<token>' sh -s -- \
    --server 'tls://tunnel.example.com:9443' \
    --ca-sha256 '<64-hex-ca-fingerprint>'
```

- The agent generates its ECDSA P-256 key locally, pins the control-plane CA fingerprint strictly (`tls://` refuses system CA fallback; `wss://` fetches the CA/enrollment cert from `GET /agent/enroll` and encrypts the enrollment request end-to-end with ECDH P-256 + HKDF-SHA256 + AES-256-GCM before sending the token), exchanges the token for a CA-signed client certificate, writes `/etc/waygate-agent/agent.json` and `pki/` (`0700`/`0600`), automatically adjusts ownership to `waygate-agent:waygate-agent` when invoked as `root`, and installs/starts `waygate-agent.service` with zero inbound management ports.
- If the `waygate-agent` binary is already installed (e.g. via `.deb`/`.rpm`), run `WAYGATE_JOIN_TOKEN='<token>' waygate-agent join --server <url> --ca-sha256 <64-hex>` directly (or pass `--token-stdin` / `--token-file <0600-path>` to avoid exposing tokens in `ps` or shell history; `install-agent.sh` pipes tokens over `--token-stdin`). Tagged `waygated` releases generate commands pinned to that exact release tag.
- For automated cloud provisioning, see [`deploy/cloud-init/waygate-agent.yaml`](../deploy/cloud-init/waygate-agent.yaml).

### Manual Configuration & Runtime Layout

- **Reference config (SSOT):** [`configs/waygate-agent.example.json`](../configs/waygate-agent.example.json). Run `waygate-agent serve --help` for the complete CLI flag list.
- **Precedence for `serve`:** CLI flags > `WAYGATE_AGENT_*` env vars > JSON config (`--config` or `WAYGATE_AGENT_CONFIG`).
- **Self-contained `/var/lib/waygate-agent` (`0700`/`0600`, no symlinks):** stores `state.json`, `cores/` (UI-installed `xray` and `sing-box` binaries), `runtime/` (active/`last-good` configs and `proc.json`), `logs/core.log`, `tls-certs/`, and `mirrors/`. No `polkit` rules, `/etc/{xray,sing-box,haproxy}` directories, or separate per-core systemd units are required.
- **Zero-downtime agent restarts:** [`deploy/systemd/waygate-agent.service`](../deploy/systemd/waygate-agent.service) pairs `KillMode=process` with `--keep-core-on-exit` so restarting or upgrading `waygate-agent` (`systemctl try-restart`) keeps active VPN connections alive and re-attaches via `runtime/proc.json`. Package removal (`waygate-agent.prerm`) stops the full cgroup (`systemctl kill --kill-who=all`) so proxy cores do not linger orphaned.

---

## 4. Systemd & Docker Compose

### Hardened Systemd Units

- **Control Plane:** [`deploy/systemd/waygated.service`](../deploy/systemd/waygated.service) runs as `waygate:waygate` with `ReadWritePaths=/var/lib/waygate`, `ReadOnlyPaths=/etc/waygate`, and bounded memory (`MemoryHigh=512M`, `MemoryMax=768M`, `MemorySwapMax=0`, `GOMEMLIMIT=512MiB`). Raw core config editing is disabled by default (`allow_unsafe_raw_config: false`; opt in via `--allow-unsafe-raw-config` or `WAYGATE_ALLOW_UNSAFE_RAW_CONFIG=true`). Keep secret files (`0600 waygate:waygate`) in `/etc/waygate/`:
  - `/etc/waygate/database.url` (required when using `database.url_file`)
  - `/etc/waygate/telegram.token` (when Telegram is enabled)
  - `/etc/waygate/security-webhook.secret` (when `security_webhook.enabled` is `true`)
- **Node Agent:** [`deploy/systemd/waygate-agent.service`](../deploy/systemd/waygate-agent.service) runs as `waygate-agent:waygate-agent` with `CAP_NET_BIND_SERVICE` so managed proxy cores and subscription mirrors can bind privileged ports (such as `:443`) without root.

### Docker Compose

- Reference stack: [`deploy/docker/docker-compose.yml`](../deploy/docker/docker-compose.yml) (digest-pinned PostgreSQL 17 + `waygated` with `8090`/`8091` bound to `127.0.0.1`, `read_only: true`, `tmpfs: [/tmp]`, `cap_drop: [ALL]`, `no-new-privileges:true`, memory/PID limits, and `WAYGATE_DATABASE_URL_FILE` secret-file guidance).
- Dockerfiles: [`deploy/docker/Dockerfile.waygated`](../deploy/docker/Dockerfile.waygated) and [`deploy/docker/Dockerfile.waygate-agent`](../deploy/docker/Dockerfile.waygate-agent) (digest-pinned multi-arch base images).
- When enabling `agent_tunnel_listen` in Docker, publish the tunnel port (e.g. `9443:9443` or `127.0.0.1:9443:9443` behind a reverse proxy) and set `WAYGATE_AGENT_TUNNEL_LISTEN` and `WAYGATE_AGENT_TUNNEL_PUBLIC_URL`.

---

## 5. Reverse Proxy & Listener Isolation

- **Admin/UI (`admin_listen`):** access via SSH tunnel, private overlay/VPN, or an HTTPS reverse proxy. When behind a reverse proxy, set `trust_proxy_client: true`, restrict `trusted_proxies` to the exact proxy CIDRs (default `["127.0.0.0/8", "::1/128"]`), and disable response buffering for SSE (`GET /api/v1/events/stream`, `X-Accel-Buffering: no`).
- **Subscriptions (`sub_listen`):** expose publicly over HTTPS behind a reverse proxy (setting `sub_base_url` to the public origin) and/or distribute via **Managed Subscription Mirrors** running on reverse-tunnel nodes.
- **Reverse-tunnel over `wss://`:** if `agent_tunnel_public_url` uses `wss://`, configure the L7 reverse proxy to forward `/agent/tunnel` (with WebSocket upgrade headers and long read/idle timeouts) and `/agent/enroll` to `agent_tunnel_listen`.

---

## 6. PKI Rotation & Backups

### Zero-Downtime Certificate Reload (`SIGHUP`)

Both `waygated` and `waygate-agent` reload mTLS certificates and CA bundles on `SIGHUP` without dropping active listeners or restarting running proxy cores:

```sh
waygated pki rotate-node --config /etc/waygate/waygated.json --name node-1 --days 365
# Copy updated node.crt / node.key to the direct-mode host, then:
systemctl reload waygate-agent
systemctl reload waygated
```

### Backups & Recovery

Waygate does not provide an in-app database backup endpoint; back up at the PostgreSQL and secret-file layer:

1. **PostgreSQL:** schedule logical dumps (`pg_dump --format=custom`) or continuous archiving (`pgBackRest` / managed snapshots).
2. **Encryption key & PKI:** back up `/var/lib/waygate/master.key` and `/var/lib/waygate/pki/` offline with restricted permissions (`0600`). Encrypted database columns (`*_enc`) cannot be decrypted without the matching `master.key`. To rotate `master.key` safely, run `waygated crypto rotate-key --config /etc/waygate/waygated.json --in-place` (or write a new key with `--new-key-file` and roll over with `WAYGATE_PREVIOUS_MASTER_KEY_PATH`).

See also [`docs/ARCHITECTURE.md`](ARCHITECTURE.md), [`docs/API.md`](API.md), and [`SECURITY.md`](../SECURITY.md).
