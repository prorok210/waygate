# Waygate Architecture

This document defines the architecture, protocol contracts, storage schema, and security model for `waygated` (Control Plane), `waygate-agent` (Node Agent), and the Web UI (`web/`).

---

## 1. Topology & Binaries

Waygate ships as **two static Linux binaries** (`CGO_ENABLED=0`, `amd64` and `arm64`):

1. **`waygated`** (lightweight Control Plane, runs on a dedicated host or alongside a node):
   - **PostgreSQL 16+** database (`github.com/jackc/pgx/v5` / `pgxpool`, zero CGO) + advisory-locked versioned SQL migrations (`internal/store/migrations/0001_init.sql`, `waygated migrate`), public readiness probe (`GET /api/v1/ready`), and authenticated pool diagnostics (`GET /api/v1/system/database`);
   - physically separated listeners:
     - **Admin/UI HTTP (`admin_listen`, default `127.0.0.1:8090`):** REST API `/api/v1/*` + bundled TypeScript SPA (`web/dist`); accepts explicit `:port`, `0.0.0.0:port`, `[::]:port`, or any valid literal private/public IP;
     - **Subscription HTTP (`sub_listen`, default `127.0.0.1:8091`):** strictly read-only subscription delivery under a configurable `sub_prefix` (can sit behind a reverse proxy / SNI multiplexer on `:443`, or bind any valid literal IP/wildcard distinct from `admin_listen`);
     - **Agent Reverse-Tunnel TLS (`agent_tunnel_listen`, optional, e.g. `0.0.0.0:9443` or `127.0.0.1:9443`):** isolated TLS 1.3 listener accepting outbound `waygate-agent` reverse tunnels (`ALPN "waygate-tunnel-v1"` direct mTLS + `yamux`, or `GET /agent/tunnel` WebSocket `wss://` with end-to-end inner mTLS 1.3 + `yamux` for L7 reverse proxy / CDN compatibility) and rate-limited one-time node enrollment (`POST /agent/enroll`), with `agent_tunnel_public_url` (`tls://...` or `wss://...`) rendered into one-command join instructions;
   - hybrid agent client factory (`internal/sync`): routes `connection_mode = "reverse"` nodes over the in-memory `tunnel.Registry` (`yamux` streams) and legacy `connection_mode = "direct"` nodes over direct mTLS (private/overlay IP, loopback, public IP, or DNS hostname) simultaneously in mixed clusters;
   - Xray configuration compiler for universal nodes and multi-hop chains (`1..16` hops over `ipv4` / `ipv6` / Private & Overlay via `wg0`, `sni_mux`, `self_steal`, and `external` SNI);
   - system/traffic metrics scheduler + threshold alert engine -> Telegram bot;
   - external gateway manager (`external_gateways`): URI/WireGuard parser, isolated probe via agent, and Xray outbound synthesis for chains;
   - IP and provider manager (IPv4/IPv6 health monitoring + resumable IP rotation + built-in `vm`/`dns` adapters and external JSON-over-stdio plugins from `providers_dir`; see [`docs/PROVIDER_PLUGINS.md`](PROVIDER_PLUGINS.md) and [`cmd/waygate-provider-example`](../cmd/waygate-provider-example/main.go)).

2. **`waygate-agent`** (lightweight Node Agent, runs on each managed host with `--role node`):
   - **two transport modes (`mode`):**
     - **`reverse` (recommended, zero inbound management ports & no WireGuard required):** dials outbound to `control_plane_addr` (`tls://host:port` over direct mTLS 1.3 + `yamux`, or `wss://host/agent/tunnel` with end-to-end inner mTLS 1.3 + `yamux`) with exponential backoff + jitter auto-reconnect without restarting running proxy cores; bootstraps non-root via `waygate-agent join --server <url> --ca-sha256 <fp>` (passing the token via `WAYGATE_JOIN_TOKEN`, `--token-file`, or `--token`; local ECDSA P-256 key generation -> CSR -> CA-pinned TLS -> CA-signed `node.crt` + `agent.json` stored at `0600` under `--config-dir` `/etc/waygate-agent` and runtime state under `--data-dir` `/var/lib/waygate-agent`, or automated via [`deploy/cloud-init/waygate-agent.yaml`](../deploy/cloud-init/waygate-agent.yaml));
     - **`listen` (default/legacy direct mode):** mTLS HTTP/JSON server (default `127.0.0.1:9223`; configurable to `:port`, `0.0.0.0:port`, `[::]:port`, or any valid literal private/public IP);
   - **agent-first mode & dynamic multi-core controller (`CoreController`):** starts and serves host telemetry (`/agent/v1/health`, `/agent/v1/metrics`, `/agent/v1/hostinfo`) without an installed or active proxy core (`core_type: "none"`), detects available cores (`installed_cores`: `xray`, `haproxy`, path, and `managed` flag), and switches the active core dynamically without restarting the agent (`POST /agent/v1/core/activate`, `POST /agent/v1/core/stop`);
   - multi-core `CoreManager` abstraction (`core_type`: `none`, `xray`, `singbox`, or `haproxy` for L4 SNI/TCP passthrough relays) with optional `LiveUserSyncer` and `TrafficCollector` interfaces:
     - **`XrayManager` (`core_type: "xray"`):** writes candidate config to a `0600` temp file -> validates via `xray run -test -c <tmp>` -> atomic swap (`0600` inside `0700` `/var/lib/waygate-agent/runtime/xray/`) + supervised restart -> gRPC readiness check -> automatic rollback to `last-good.json` on failure; live user management and traffic stats via local **Xray gRPC API** (`127.0.0.1:10085`, `HandlerService` + `StatsService`);
     - **`SingboxManager` (`core_type: "singbox"`):** dry-run validates via `sing-box check -c <tmp>` -> atomic write (`0600`) -> graceful `SIGHUP` reload with stability verification (or restart) -> automatic rollback to `last-good.json` on failure;
     - **`HAProxyManager` (`core_type: "haproxy"`):** dry-run validates candidate in a `0600` temp file (`haproxy -c -f <tmp>`, always deleted) -> refuses symlinks -> backs up active config to `last-good.cfg` -> atomically writes `/var/lib/waygate-agent/runtime/haproxy/haproxy.cfg` (`0600`) -> graceful `SIGUSR2` reload of `haproxy -W` when active (else supervised start) -> immediate rollback to `last-good.cfg` on failure; inspects version (`haproxy -v`) and supervisor `InstanceID` (`<core>:<pid>:<startTicks>:<reloadGen>`) to detect restarts/reloads;
   - **embedded `ProcessSupervisor`:** directly manages at most one active proxy core process under `/var/lib/waygate-agent/` (`Setpgid: true`, filtered child env stripping all `WAYGATE_*` variables, stdout/stderr written directly to size-rotated `logs/core.log` + `core.log.1`, crash backoff auto-restart cancelled unconditionally on `Stop`). On systemd hosts using `KillMode=process` + `--keep-core-on-exit`, restarting `waygate-agent` leaves the running core alive and re-attaches via `runtime/proc.json` (`pid`, `pgid`, kernel `start_ticks`, `reload_gen`); on reboot, `StartRuntime` auto-starts the active core unless intentionally stopped (`stopped: true` in `state.json`).
   - **unprivileged core binary installer (`CoreInstaller`):** stores installed versions under `cores_dir` (`/var/lib/waygate-agent/cores/{xray,singbox}/versions/<version>/<bin>`, `0700`) with atomic `current` and `previous` symlinks (no `root`, `apt`/`dnf`, `polkit`, or `setcap`). Supports two delivery modes:
     - **`direct`:** the agent downloads the release directly from an allowlisted HTTPS URL (`https://github.com/XTLS/Xray-core/releases/download/...`, SSRF-safe dialer, TLS >= 1.2, max 5 redirects, 64 MiB limit);
     - **`proxy_via_cp`:** `waygated` downloads and SHA-256 verifies the artifact into a `0600` temp file (inside a `0700` temp directory with guaranteed cleanup) via an SSRF-safe HTTPS client and streams the verified payload to the agent over mTLS (`POST /agent/v1/core/install/upload`), enabling updates on isolated nodes without direct GitHub access;
     - the agent pipeline runs fail-closed and asynchronously (`202 Accepted` + polling `GET /agent/v1/core/install/status`): constant-time `SHA-256` verification -> safe `.zip` extraction with ZipSlip protection and a 128 MiB limit -> pre-swap `xray version` and `xray run -test` -> locked atomic `current`/`previous` swap -> service restart and readiness check with automatic rollback to `previous` (or backup on `reinstall: true`) on failure;
   - host telemetry directly from `/proc` and `/sys` (CPU %, RAM total/used/avail, Network Rx/Tx bytes & rates, Disk usage, LoadAvg, Uptime), independent of an active core;
   - on-demand isolated outbound probes (`POST /agent/v1/probe/upstream`, temporary isolated `xray` process on a local SOCKS port -> HTTP probe URL -> RTT & egress IP) and inter-node transit probes (`POST /agent/v1/probe/transit`) without mutating live configs.

```text
                        Internet
                           │
        ┌──────────────────┴──────────────────┐
        ▼                                     ▼
  [entry node:443]                      [egress node:443] (sni_mux)
  Xray VLESS+(XHTTP|Vision)+REALITY      ├─ SNI=sub.example.com ──► reverse proxy ──► waygated sub (127.0.0.1:8091)
  (fallback -> cover HTTPS)              ├─ SNI=node.example.com ─► Xray direct (127.0.0.1:8443, acceptProxyProtocol)
        │                                └─ unknown/empty SNI ────► reject (ssl_reject_handshake)
        │ 1..16 hops: VLESS+(XHTTP|Vision)+REALITY (ipv4/ipv6) | VLESS+XHTTP (private/overlay)
        └──────────────────────────────► [next hop / egress node]
                                              ├─ direct (freedom)
                                              ├─ gateway (external_gateways)
                                              └─ blackhole (blocked, not published)

  Management plane (mTLS / HTTP):
  waygated ◄── reverse tunnel (outbound TLS 1.3 / WSS + inner mTLS + yamux, 0 inbound ports) ◄── waygate-agent (mode=reverse)
  waygated ◄── direct mTLS (:9223, private/overlay IP / public IP / DNS, legacy/mixed) ───────► waygate-agent (mode=listen)
  waygate-agent ◄── loopback APIs (gRPC 127.0.0.1:10085; sing-box clash_api 127.0.0.1:9090) ──► xray / sing-box
  Operator ◄── SSH tunnel / VPN overlay / reverse proxy ──► waygated Admin UI (default 127.0.0.1:8090)
```

---

## 2. Security & Authentication

### 2.1. Admin/UI Access (default `127.0.0.1:8090`)
- **Passwords:** Argon2id (`time=3, memory=64 MiB, threads=2, keyLen=32`, cryptographically random 16-byte salt). Zero default passwords — initial admin accounts are created explicitly via `waygated admin init` (or `waygated admin reset-password`).
- **Sessions:** random 32-byte token in an `HttpOnly; SameSite=Strict; Path=/` cookie (`Secure` on direct HTTPS or when `trust_proxy_client` is enabled from a peer matching `trusted_proxies`, default `["127.0.0.0/8", "::1/128"]`, with `X-Forwarded-Proto: https`); PostgreSQL stores only `SHA-256(token)` + `expires_at` + `last_seen_at` + `user_agent`.
- **CSRF:** mandatory `Origin`/`Sec-Fetch-Site` validation + `X-Waygate-CSRF` header (matching per-session token) on all unsafe HTTP methods (`POST`, `PUT`, `PATCH`, `DELETE`).
- **Rate limiting:** bounded sliding-window rate limits on `/api/v1/auth/login`, `/api/v1/auth/totp`, and sensitive operational routes.
- **TOTP 2FA (RFC 6238):** optional in-UI activation (secret encrypted in DB with `master.key`, QR provisioning + single-use recovery codes).
- **Audit log:** all mutating actions (login, user/subscription CRUD, gateway and chain updates, IP rotation, alert edits) are recorded in `audit_log` without secret values.

### 2.2. mTLS & Reverse-Tunnel Enrollment Between `waygated` and `waygate-agent`
- `waygated pki init` creates an internal ECDSA P-256 CA (`0600`) and client certificate for `waygated`; `waygated` automatically ensures a tunnel server certificate (`tunnel-server.crt`/`tunnel-server.key`) when `agent_tunnel_listen` is enabled. For legacy direct nodes, `waygated pki issue-node` and `waygated pki rotate-node` issue/rotate per-node server certificates (SAN: private/public IP and/or node DNS name); `waygated pki status` audits expiry and SANs.
- **One-command reverse-tunnel enrollment (`waygate-agent join`):** an admin generates a single-use, time-bounded join token (`POST /api/v1/node-join-tokens`, stored only as `SHA-256(token)`). The agent generates its ECDSA P-256 private key locally (the key never leaves the node), verifies the server via `--ca-sha256` pinning (supporting both direct CA certs and WebPKI certificates behind L7 reverse proxies), submits a CSR to `POST /agent/enroll` (rate-limited, atomic single-transaction consume), and receives an authoritative CA-signed `ExtKeyUsageClientAuth` certificate bound to a server-assigned `agent_id` (CSR Subject/SANs are ignored; reserved `"waygated"` and `"waygated-tunnel"` identities are rejected).
- **Reverse-tunnel sessions (`internal/tunnel`):** both direct `tls://` (`ALPN "waygate-tunnel-v1"`) and `wss://` (`GET /agent/tunnel` with end-to-end inner TLS 1.3 `RequireAndVerifyClientCert` inside WebSocket frames) enforce TLS 1.3, verified CA chain, `ClientAuth` EKU, and CN/SAN match against a persisted `reverse` node's `agent_id`. Active `yamux` sessions apply bounded keepalive, 256 KiB stream windows, per-node concurrent stream caps, and monotonic session tokens so reconnecting agents atomically replace stale sessions without races.
- Both `waygated` and `waygate-agent` hot-reload mTLS certificates and CA on `SIGHUP` (with `reverse` agents recycling their tunnel cleanly without restarting `xray`/`haproxy`).
- Direct-mode agents enforce `tls.RequireAndVerifyClientCert`, validate client CN/SAN (`waygated`), and require TLS 1.3.
- All agent runtime files, configs, logs, certificates, and managed core binaries use strict `0700` directories and `0600` files inside `/var/lib/waygate-agent` while refusing symlinks.
- **Zero `polkit` & single-unit systemd hardening:** `waygate-agent.service` runs under `waygate-agent:waygate-agent` with `NoNewPrivileges=yes`, `RestrictSUIDSGID=yes`, `KillMode=process`, `--keep-core-on-exit`, `CAP_NET_BIND_SERVICE`, `ReadWritePaths=/var/lib/waygate-agent`, and `ReadOnlyPaths=/etc/waygate-agent`. No separate `xray.service`, `sing-box.service`, `haproxy.service`, or Polkit rules are required.

### 2.3. Subscription Listener Isolation (default `127.0.0.1:8091`)
- Exposes **only** `GET`/`HEAD /<prefix>/<sub_token>` (where `<prefix>` is `sub_prefix`) and `GET`/`HEAD /healthz`.
- `sub_token` is a cryptographically random 128-bit URL-safe identifier (independent of VLESS UUID and rotatable independently).
- Enforces per-IP rate limiting (honoring `trust_proxy_client` only from peers matching `trusted_proxies` CIDRs, default `["127.0.0.0/8", "::1/128"]`), forbids all mutations and admin routes, and suppresses internal error details.

---

## 3. PostgreSQL Schema

All control-plane state lives in **PostgreSQL 16+** accessed via a bounded `*pgxpool.Pool` (`TimeZone=UTC`, native `BOOLEAN`, `TIMESTAMPTZ`, `JSONB`, `BYTEA`, and `BIGINT GENERATED BY DEFAULT AS IDENTITY` primary keys). Schema migrations run inside per-migration transactions protected by a schema-scoped `pg_advisory_lock` (`0001_init.sql` initializes all **23 domain tables** plus `schema_migrations`):

- `schema_migrations(version INTEGER PRIMARY KEY, applied_at TIMESTAMPTZ NOT NULL)`
- `admins(id, username UNIQUE, password_hash, totp_secret_enc, totp_enabled BOOLEAN, totp_last_step DEFAULT -1, recovery_hashes_json TEXT, created_at, updated_at)`
- `sessions(id, admin_id FK->admins ON DELETE CASCADE, token_hash UNIQUE, csrf_token, user_agent, expires_at, last_seen_at, created_at)` + indexes `idx_sessions_admin_id`, `idx_sessions_expires_at`
- `providers(id, name UNIQUE, kind CHECK(2..32 chars, ^[a-z][a-z0-9_-]*$), category CHECK('vm'|'dns'), config_enc, created_at, updated_at)`
- `nodes(id, name UNIQUE, connection_mode CHECK('direct'|'reverse'), agent_id, agent_addr, public_ipv4, public_ipv6, public_domain, publish_ipv6 BOOLEAN, wg_ip, reality_mode CHECK('self_steal'|'external'), reality_sni, reality_dest, cover_tls_port CHECK(0..65535), exit_sni_mux BOOLEAN, direct_port CHECK(0..65535), transit_port CHECK(0..65535), client_transport CHECK('xhttp'|'vision'), transit_transport CHECK('xhttp'|'vision'), core_type, core_config_json JSONB, config_mode, config_template_enc, reality_private_key_enc, reality_public_key, reality_short_id, host_label_base, enabled BOOLEAN, last_seen_at, last_xray_version, last_core_version, last_config_hash, last_error, provider_id FK->providers ON DELETE SET NULL, provider_server_id, provider_server_meta_json JSONB, dns_provider_id FK->providers ON DELETE SET NULL, dns_zone_id, dns_record_name, dns_proxied BOOLEAN, created_at, updated_at)` + unique partial index `idx_nodes_agent_id` (`WHERE agent_id <> ''`)
- `node_join_tokens(id, token_hash UNIQUE, node_name, provider_id FK->providers ON DELETE SET NULL, provider_server_id, provider_server_meta_json JSONB, created_by, expires_at, used_at, used_node_id FK->nodes ON DELETE SET NULL, revoked_at, created_at)` + index `idx_node_join_tokens_expires_at`
- `users(id, username UNIQUE, display_name, telegram_id, status CHECK('active'|'disabled'), note, created_at, updated_at)` + index `idx_users_status`
- `subscriptions(id, user_id FK->users ON DELETE CASCADE, name, xray_email UNIQUE, vless_uuid UNIQUE, sub_token UNIQUE, status CHECK('active'|'disabled'|'expired'|'limited'), traffic_limit_bytes CHECK(>=0), traffic_used_bytes CHECK(>=0), traffic_reset_strategy CHECK('none'|'day'|'week'|'month'), last_reset_at, expire_at, note, created_at, updated_at, UNIQUE(user_id, name))` + indexes `idx_subscriptions_user_id`, `idx_subscriptions_status`
- `app_settings(key PRIMARY KEY, value_json JSONB, secret_enc, updated_at)` — live runtime settings overrides (`subscription-page`, `general`, `core`, `telegram`, `mirrors`, etc.)
- `external_gateways(id, name UNIQUE, protocol CHECK('vless'|'vmess'|'trojan'|'shadowsocks'|'socks'|'http'|'wireguard'), config_enc, summary_json JSONB, last_probe_ok BOOLEAN, last_probe_rtt_ms, last_probe_egress_ip, last_probe_at, last_probe_error, created_at, updated_at)`
- `chains(id, name UNIQUE, label, entry_port CHECK(0..65535), egress_mode CHECK('direct'|'gateway'|'blackhole'), gateway_id FK->external_gateways ON DELETE RESTRICT, enabled BOOLEAN, created_at, updated_at)` + index `idx_chains_enabled`
- `chain_hops(id, chain_id FK->chains ON DELETE CASCADE, hop_order, kind, node_id FK->nodes ON DELETE RESTRICT, gateway_id FK->external_gateways ON DELETE RESTRICT, transit_family, transit_uuid, ...)` + index `idx_chain_hops_node_id`
- `subscription_chains(subscription_id FK->subscriptions ON DELETE CASCADE, chain_id FK->chains ON DELETE CASCADE, client_uuid, created_at, PRIMARY KEY(subscription_id, chain_id))` + index `idx_subscription_chains_chain_id`
- `node_traffic_state` & `node_traffic_baselines` — idempotent per-node `core_instance_id` and cumulative Xray traffic counter baselines
- `metric_samples(id, node_id FK->nodes ON DELETE CASCADE, ts BIGINT, cpu_pct DOUBLE PRECISION, mem_used_bytes BIGINT, mem_total_bytes BIGINT, net_rx_bps BIGINT, net_tx_bps BIGINT, disk_used_pct DOUBLE PRECISION, load1 DOUBLE PRECISION, xray_up BOOLEAN, active_users INTEGER)` + indexes `idx_metric_samples_node_ts`, `idx_metric_samples_ts` and scheduled retention cleanup (default 14 days raw)
- `alert_rules(id, name UNIQUE, builtin_key UNIQUE, metric, operator CHECK('>'|'>='|'<'|'<='|'=='), threshold DOUBLE PRECISION, duration_sec INTEGER, severity CHECK('info'|'warning'|'critical'), enabled BOOLEAN, muted_until TIMESTAMPTZ NULL)`
- `alert_events(id, rule_id FK->alert_rules ON DELETE CASCADE, node_id FK->nodes ON DELETE CASCADE NULL, state CHECK('firing'|'resolved'), value DOUBLE PRECISION, message, fired_at, resolved_at)` + indexes `idx_alert_events_rule_node_state`, `idx_alert_events_fired_at`
- `alert_mutes(id, rule_id FK->alert_rules ON DELETE CASCADE NULL, node_id FK->nodes ON DELETE CASCADE NULL, mode, muted_until, reason, created_by, created_at)` — scoped alert silences by rule, node, or `(rule, node)`
- `ip_checks(id, node_id FK->nodes ON DELETE CASCADE, ip, family CHECK('ipv4'|'ipv6'), port CHECK(1..65535), ok BOOLEAN, rtt_ms INTEGER, detail, checked_at)` + indexes `idx_ip_checks_node_checked`, `idx_ip_checks_node_ip_family_time`, `idx_ip_checks_checked_at`
- `ip_rotations(id, node_id FK->nodes ON DELETE CASCADE, provider_id FK->providers ON DELETE SET NULL, state CHECK('planned'|'gated'|'cutting_over'|'verifying'|'completed'|'rolling_back'|'rolled_back'|'failed'), old_ipv4, new_ipv4, old_ipv6, new_ipv6, plan_json JSONB, rollback_json JSONB, error, created_at, updated_at)` + indexes `idx_ip_rotations_node_state`, `idx_ip_rotations_created_at`
- `subscription_mirrors(id, domain UNIQUE, provider_id FK->providers ON DELETE SET NULL, ...)` & `acme_accounts` — managed subscription mirror provisioning and encrypted ACME account state
- `audit_log(id, actor, action, target_kind, target_id, meta_json JSONB, created_at)` + indexes `idx_audit_log_created_at`, `idx_audit_log_target`

**Encryption at rest (`*_enc` columns):** **AES-256-GCM** (`v1:<base64>`) using an external 32-byte key file `master.key` (`0600`).

---

## 4. `waygated <-> waygate-agent` Contract (`internal/proto`)

All requests run over mTLS HTTPS (`/agent/v1/...`), JSON with `DisallowUnknownFields`, strict timeouts, and zero secret leaks in error responses:

| Endpoint | Purpose |
| --- | --- |
| `GET /agent/v1/health` | Agent version, `core_type` (`none` \| `xray` \| `haproxy`), `core_version`, `core_running`, `capabilities` (`CoreCapabilities`), `installed_cores`, `config_hash`, uptime, role, `cert_expiry_days`, active inbound/frontend tags; also populates `xray_version` and `xray_running` for rolling-upgrade compatibility |
| `GET /agent/v1/metrics` | `/proc` snapshot (CPU %, RAM, Net Rx/Tx counters & rates, Disk, LoadAvg) + Xray user traffic & online IPs (`X-Waygate-Traffic-Mode: cumulative` returns stateless `core_instance_id` + `user_traffic_totals` reconciled in `waygated` PostgreSQL; legacy callers without the header receive incremental `user_traffic` deltas; HAProxy/`none` returns `user_traffic: []`) |
| `GET /agent/v1/hostinfo` | Detailed host telemetry (OS, kernel, arch, CPU, RAM/swap, disks, network interfaces, TCP congestion, socket counts) |
| `GET /agent/v1/core/config` | Safe read of active core config (refusing symlinks) + SHA-256, `last_good_hash`, `active_inbounds`, and status |
| `PUT /agent/v1/core/config` | Core-agnostic atomic apply (`xray` or `haproxy`) + `expected_hash`, dry-run validation (`xray run -test` or `haproxy -c -f <tmp>`), graceful reload (HAProxy) or restart, readiness check, and rollback |
| `POST /agent/v1/core/validate` | Dry-run validation of a candidate config in a `0600` temp file (always deleted afterward) |
| `POST /agent/v1/core/restart` | Controlled restart/reload of the active core (`{"graceful_reload": true\|false}`) |
| `POST /agent/v1/core/activate` | Dynamic core switching (`none` <-> `xray` <-> `haproxy`) persisted to agent state |
| `POST /agent/v1/core/stop` | Stop the active core and transition to `none` |
| `POST /agent/v1/core/install` | Start asynchronous Xray binary install/reinstall from an allowlisted HTTPS URL (`202 Accepted` + `job_id`, SHA-256, `run -test`, atomic `cores/xray/current` swap + rollback) |
| `POST /agent/v1/core/install/upload` | Streaming mTLS upload of an Xray artifact (`application/octet-stream`, `<= 64 MiB`, `X-Waygate-Core-*` headers) for `proxy_via_cp` delivery |
| `GET /agent/v1/core/install/status` | Status and progress of the current/last Xray binary installation (`idle` ... `succeeded` / `rolled_back` / `failed`) |
| `PUT /agent/v1/xray/config` | Legacy Xray route proxying to `XrayManager` when `core_type == "xray"`, returning `409 Conflict` (`core_type_mismatch`) otherwise |
| `POST /agent/v1/xray/users/sync` | Live user diff across inbound tags via Xray gRPC `HandlerService` (`AddUser` / `RemoveUser`); returns `409 Conflict` on non-Xray nodes |
| `POST /agent/v1/probe/upstream` | Isolated candidate outbound probe via temporary Xray process (timeout <= 10s) -> `{ok, rtt_ms, egress_ip, error}` |
| `POST /agent/v1/probe/transit` | Next-hop transit reachability probe (`{target_ip, port, sni, timeout_sec}`) -> `{ok, rtt_ms, error}` |
| `POST /agent/v1/xray/restart` | Legacy Xray restart route; returns `409 Conflict` (`core_type_mismatch`) on non-Xray nodes |

---

## 5. Xray Config Synthesis (`internal/xray`)

Graph compilation for universal nodes and chains is detailed in [`docs/CHAINS_ARCHITECTURE.md`](CHAINS_ARCHITECTURE.md):

- **Client & inter-node transports (`client_transport`, `transit_transport`):**
  - `xhttp` (default): `VLESS + XHTTP (mode: stream-one, path: /xhttp, xPaddingBytes: 100-1000) + REALITY`.
  - `vision`: `VLESS + TCP + xtls-rprx-vision + REALITY`.
  - Public REALITY transit (`transit_family` = `ipv4` | `ipv6`) uses the destination node's `transit_transport` (`xhttp` or `vision`); Private / Overlay transit (API/DB value `wg0`, `transit-wg` with `security: "none"`, supporting WireGuard, AmneziaWG, Tailscale, ZeroTier, cloud VPC, or any RFC 1918 / CGNAT / ULA IP without binding to an interface name) always uses `VLESS + XHTTP` without `flow`.
- **Multi-hop chains (`1..16` hops, `internal/xray/chains.go`):**
  - Each transit/egress managed hop (`hop_order > 0`) authenticates the preceding hop via a unique `transit_uuid` (tags `transit-c<chainID>-h<hop_order>`), not per-user UUIDs; traffic accounting happens strictly on the entry hop (`hop_order = 0`, email `<xray_email>#c<chainID>`) with zero double-counting.
  - Cluster reconciliation pushes configs in reverse topological order (downstream hops before upstream hops).
  - Fail-closed routing without `geoip.dat`: explicit blocking of local domains (`blockedPrivateDomains`) and private/reserved IPv4/IPv6 CIDRs (`blockedPrivateCIDRs`) -> `block`, `bittorrent -> block`, chain rules (`direct` / `gateway` / `blackhole`), and catch-all `tcp,udp -> block`.
- **Unified port `443` & published address:**
  - Entry with `entry_port = 0` publishes client port `443` (under `exit_sni_mux: true` listens on `127.0.0.1:8443` / `::1:8443` with `sockopt.acceptProxyProtocol: true`; otherwise binds `:443` directly); `entry_port > 0` binds a dedicated port.
  - Subscription address prefers `public_domain` when set, falls back to `public_ipv4`, and publishes `public_ipv6` only when `publish_ipv6 = 1` (allowing IPv6-only transit). `wg_ip` (Private / Overlay IP) is used solely for private/overlay transit (`transit_family: "wg0"`).
- **Per-host SNI modes:**
  - `self_steal` (default): `dest = 127.0.0.1:<cover_tls_port>`.
  - `external` (optional): `dest = <reality_dest>` (strict validation rejects loopback, RFC 1918, ULA, CGNAT, NAT64 `64:ff9b::/96`, and cluster IPs).
- **Subscription display names:** taken from `chains.label`, falling back to `host_label_base` or node name. Disabled and `blackhole` chains are never published.
- **Xray gRPC API:** loopback `api` inbound (`127.0.0.1:10085`, `dokodemo-door`) + `stats` + `policy` for live user sync and traffic accounting.

---

## 6. Multi-Format Subscriptions (`internal/sub`)

Unified endpoint `https://<sub_domain>/<prefix>/<sub_token>`:
- Response headers: `Subscription-Userinfo: upload=...; download=...; total=...; expire=...`, `Profile-Title: base64:...`, `Profile-Update-Interval: 12`, `Cache-Control: no-store`.
- Format selection (explicit `?format=vless|singbox|clash|xray|html|json` overrides `User-Agent` / `Accept` auto-detection):
  1. **`vless` (default for VPN clients):** base64-encoded list of `vless://...` URIs compatible with Happ, v2rayNG, v2rayN, Hiddify, Streisand, Shadowrocket, V2Box, FoxRay, Karing, and Nekobox.
  2. **`singbox`:** valid `sing-box` `1.12+` JSON config (VLESS + REALITY + XHTTP/HTTP outbounds, selector + urltest). Auto-detection falls back to `vless` for XHTTP profiles (unsupported upstream in `sing-box`), while explicit `?format=singbox` sets `X-Waygate-Format-Warning: xhttp-transport-unsupported-by-upstream-sing-box`.
  3. **`clash`:** valid Clash / Mihomo YAML config (`proxies`, `proxy-groups`, `rules`).
  4. **`xray` (`?format=xray` / `xray-json`):** client-ready Xray JSON configuration with outbounds and routing.
  5. **`html` (browser `Accept: text/html`):** self-contained HTML portal (zero external CDNs or trackers) displaying status, traffic, expiration, inline SVG QR code, copy action, and deep-link buttons; customizable via `sub_page_template_file` or runtime `subscription-page` settings in `app_settings`.
  6. **`json` (`?format=json` or `Accept: application/json`):** structured JSON with subscription metadata, status, quotas, and endpoint list.

---

## 7. Monitoring, Alerts, Gateways & IP/Providers

- **Monitoring (`internal/metrics`):** polls all `waygate-agent` instances every 15-30s, stores `metric_samples` in PostgreSQL, and serves aggregated time series (`1h`, `6h`, `24h`, `7d`).
- **Alerts & Telegram (`internal/notify`):** evaluates rules across `cpu_pct`, `mem_used_pct`, `net_rx_bps`, `net_tx_bps`, `disk_used_pct`, `load1`, `node_down`, `xray_down`, `transit_down`, `ip_unhealthy`, and `cert_expiry_days` -> deduplicates with `duration_sec` and `muted_until` -> notifies Telegram and handles read-only commands (`/start`, `/help`, `/status`, `/nodes`, `/alerts`).
- **External gateways (`external_gateways`, `internal/upstream`):** supports URI (`vless://`, `vmess://`, `trojan://`, `ss://`, `socks5://`, `http://`) and WireGuard configs; mandatory validation (rejecting loopback/private/nested proxy chains) -> live probe on agent -> chain attachment (`egress_mode = gateway`).
- **IP & providers (`internal/ipmgmt`):**
  - periodic reachability checks on entry and egress IPs (TCP/TLS/REALITY handshake);
  - unified `Provider` interface split into `vm` and `dns` categories:
    - `manual` (`vm`: operator supplies a new IP from any hoster; `waygated` runs pre-check gate, updates DNS when configured, regenerates configs, and stores rollback metadata);
    - `hetzner` (`vm`, Hetzner Cloud API — experimental);
    - `sprintbox` (`vm`, official Sprintbox API `api.from.sh/sprintbox` — server discovery and VM reboot with manual IP updates);
    - `webdock` (`vm`, official Webdock REST API v1 `api.webdock.io/v1` — server discovery and VM reboot with manual IP updates);
    - `cloudflare` (`dns`, A/AAAA record management);
    - external executable plugins from `providers_dir` using JSON-over-stdio (`protocol_version: 1`, refusing symlinks and world-writable permissions, secrets strictly via `stdin`; see [`docs/PROVIDER_PLUGINS.md`](PROVIDER_PLUGINS.md)).

---

## 8. Release Artifacts & Host Requirements

`make build-linux` produces static Linux artifacts (`CGO_ENABLED=0`) and checksums:

- `dist/waygated-linux-amd64` / `dist/waygated-linux-arm64`
- `dist/waygate-agent-linux-amd64` / `dist/waygate-agent-linux-arm64`
- `dist/SHA256SUMS`

Reference configs and systemd units live in [`configs/`](../configs/) and [`deploy/systemd/`](../deploy/systemd/). On managed hosts, run `waygate-agent` as a single hardened unit (`NoNewPrivileges=yes`, `RestrictSUIDSGID=yes`, `KillMode=process`, `--keep-core-on-exit`, `CAP_NET_BIND_SERVICE`, `ReadWritePaths=/var/lib/waygate-agent`).
