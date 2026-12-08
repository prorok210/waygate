# Waygate Admin REST API Contract (`/api/v1/*`)

> **Single Source of Truth:** [`docs/openapi.yaml`](./openapi.yaml) (OpenAPI 3.0.3) is the authoritative, machine-readable specification for every `/api/v1/*` path, parameter, request/response schema, status code, and security requirement.
> - Go contract tests validate live `internal/server` HTTP requests and responses against `docs/openapi.yaml` via `kin-openapi`.
> - TypeScript API types in `web/` are generated directly from `docs/openapi.yaml` via `openapi-typescript`.
> - Every API change MUST update `docs/openapi.yaml` first so Go handlers, contract tests, and the Web UI stay locked in sync.

This document summarizes the non-schema operational, security, CSRF, and listener-isolation invariants that govern the Admin/UI server alongside [`docs/openapi.yaml`](./openapi.yaml).

---

## 1. Listener & Network Isolation

- **Admin/UI listener (`internal/server`):** defaults to loopback `127.0.0.1:8090` (never binds publicly by default), and accepts explicit `:port`, `0.0.0.0:port`, `[::]:port`, or any valid literal private/public IP with a strict port `1..65535` (distinct from `sub_listen` and `agent_tunnel_listen`).
- **Subscription listener (`internal/sub`):** physically separated read-only listener (default `127.0.0.1:8091`) that exposes **zero** admin routes and shares no HTTP mux with the Admin/UI server.
- **Agent Reverse-Tunnel listener (`internal/tunnel`, optional `agent_tunnel_listen`):** physically separated TLS 1.3 listener exposing **only** reverse-tunnel sessions (direct mTLS ALPN `"waygate-tunnel-v1"` or `GET /agent/tunnel` WebSocket with inner mTLS) and rate-limited one-time node enrollment (`POST /agent/enroll`). Exposes **zero** admin or subscription routes.
- **Strict `/api/*` routing:** `/api` and any `/api/*` path are dispatched exclusively to the JSON API mux. Unknown `/api/*` paths always return `404 Not Found` JSON (`{"code":"not_found","error":"endpoint not found"}`), never SPA `index.html`. Unsupported HTTP methods on known `/api/*` paths return `405 Method Not Allowed` JSON with an `Allow` header.

---

## 2. Common Envelopes & Strict JSON Parsing

- **Errors (all 4xx/5xx `/api/*` responses):** `{"code": "<machine_code>", "error": "<sanitized human message>"}`.
- **List responses:** always wrap arrays in `{"items": [...]}` (empty collections serialize as `[]`, never `null`).
- **Delete / Logout responses:** `200 OK` with `{"ok": true}`.
- **Strict JSON parsing:**
  - Request bodies are bounded to **1 MiB** (`413 payload_too_large`).
  - Decoding enforces `DisallowUnknownFields` and rejects trailing tokens (`400 bad_request`).
  - Action POST endpoints without required payloads (`logout`, `totp/setup`, `sessions/revoke-others`, `nodes/reality-keygen`, `nodes/{id}/sync`, `nodes/{id}/restart`, `nodes/{id}/rotate-ip`, `nodes/{id}/reboot`, `subscriptions/{id}/rotate-token`, `gateways/{id}/probe`, `chains/{id}/probe`, `mirrors/{id}/check`, `mirrors/{id}/renew`, `ip/checks/run`, `ip/rotations/{id}/{gate,cutover,verify,rollback}`, `settings/subscription-page/preview`, `settings/subscription-page/reset`, `notify/test`, `system/backup`) accept either `{}` or an empty body (`nodes/{id}/rotate-ip` optionally accepts `{"family":"ipv4"|"ipv6"}`).
  - Timestamps use UTC RFC 3339 strings; explicit `null` clears optional nullable timestamps/bindings (`expire_at`, `muted_until`, `gateway_id`, `ip_provider_id`, `dns_provider_id`).

---

## 3. Authentication, Cookies, CSRF & Rate Limiting

- **Public vs. Authenticated routes:**
  - **Public (no session cookie):** `GET /api/v1/health`, `POST /api/v1/auth/login`, `POST /api/v1/auth/totp`.
  - **Pre-shared token webhook (no session cookie or CSRF):** `POST /api/v1/alerts/webhook/security` is an optional machine-to-machine endpoint on the Admin/internal listener only (strictly absent on `sub_listen`, disabled by default returning `503 service_unavailable`). It authenticates requests via constant-time comparison (`crypto/subtle.ConstantTimeCompare`) against `Authorization: Bearer <secret>` or `X-Waygate-Webhook-Token` (`401 unauthorized`), enforces `Content-Type: application/json` (`415 unsupported_media_type`), bounds bodies to 16 KiB (`413 payload_too_large`), applies a dedicated per-IP rate limit (`429 rate_limited` + `Retry-After`), and validates/sanitizes all fields (`400 bad_request`).
  - **Authenticated:** all other `/api/v1/*` routes (including `GET /api/v1/events/stream`) return `401 unauthorized` without a valid unexpired session cookie. `GET /api/v1/events/stream` also enforces a bounded active-connection limit (`429 rate_limited` + `Retry-After`).
- **Session cookie (`waygate_session`):** `HttpOnly; SameSite=Strict; Path=/`. The `Secure` attribute follows `secure_cookies` (`auto` | `always` | `never`, default `auto`, where `auto` sets `Secure` on direct TLS or when `trust_proxy_client` / `WAYGATE_TRUST_PROXY_CLIENT` is enabled from a peer matching `trusted_proxies` / `WAYGATE_TRUSTED_PROXIES`, defaulting to `["127.0.0.0/8", "::1/128"]`, with rightmost `X-Forwarded-Proto: https`). SQLite stores only `SHA-256(token)` hex.
- **CSRF cookie (`waygate_csrf`):** `SameSite=Strict; Path=/` (non-HttpOnly), issued/refreshed on login, `GET /api/v1/auth/me`, TOTP enable/disable session rotation, and password change session rotation. The matching token is also returned in JSON (`csrf_token`).
- **CSRF enforcement on ALL unsafe methods (`POST`, `PUT`, `PATCH`, `DELETE`):**
  - Fails closed (`403 csrf_failed`) on cross-site `Origin`, `Origin: null`, non-`same-origin` `Sec-Fetch-Site`, or cross-site `Referer`.
  - Every authenticated unsafe route additionally requires header `X-Waygate-CSRF` constant-time matching the session's `csrf_token`.
  - JSON auth POST endpoints (`login`, `totp`, `totp/enable`, `totp/disable`, `change-password`) strictly require `Content-Type: application/json` (`415 unsupported_media_type` on missing or non-JSON media types).
- **Rate limiting & Argon2id concurrency:**
  - `POST /api/v1/auth/login`, `POST /api/v1/auth/totp`, `POST /api/v1/auth/totp/enable`, `POST /api/v1/auth/totp/disable`, `POST /api/v1/auth/change-password`, `POST /api/v1/notify/test`, `POST /api/v1/system/backup`, and `POST /api/v1/alerts/webhook/security` (dedicated `security_webhook.rate_limit_per_min`, default 30/min) enforce a bounded in-memory sliding-window rate limit keyed by client IP (IPv6 bucketed to `/64`; when `trust_proxy_client` is `true` from a peer matching `trusted_proxies`, preferring `X-Real-IP` over `X-Forwarded-For` walked right-to-left past intermediate `trusted_proxies` hops), returning `429 rate_limited` + `Retry-After`.
  - Argon2id password hashing/verification is guarded by a bounded concurrency semaphore returning `503 service_busy` + `Retry-After: 2` when saturated.
- **Security headers:** all responses include `X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY`, and `Referrer-Policy: no-referrer`; all `/api/*` responses include `Cache-Control: no-store`.
- **Secret isolation:** `password_hash`, `*_enc` (`totp_secret_enc`, `reality_private_key_enc`, `config_enc`), and plaintext provider secrets are **never** returned in API responses or recorded in `audit_log`.

---

## 4. Endpoint Groups & Key Operational Invariants

Full endpoint definitions, query/path parameters, and field schemas live in [`docs/openapi.yaml`](./openapi.yaml):

| Group | Base Paths | Key Operational Notes |
| --- | --- | --- |
| **Health & Auth** | `/api/v1/health`, `/api/v1/auth/*` | TOTP enable/disable and password change return `400` (not `401`) on invalid credentials/codes so active UI sessions are not dropped on typos, and rotate session + CSRF cookies on success. |
| **Nodes & Join Tokens** | `/api/v1/nodes*`, `/api/v1/node-join-tokens*` | Universal nodes supporting both legacy `connection_mode: "direct"` (`agent_addr` mTLS) and outbound `connection_mode: "reverse"` (zero inbound management ports, `agent_id`, live `tunnel` status: `connected`, `transport` `mtls`\|`wss`, `remote_addr`, `connected_at`, `uptime_sec`) simultaneously in mixed clusters; deleting a reverse node closes its active tunnel session. `GET /api/v1/node-join-tokens` reports `tunnel_enabled`, `server_url`, `ca_sha256`, and non-secret token metadata; `POST /api/v1/node-join-tokens` generates a single-use, time-bounded token (`ttl_minutes` 1..1440, default 15, optional `node_name`, returning the plaintext `token` and ready-to-run `join_command` once while persisting only `SHA-256(token)`); `DELETE /api/v1/node-join-tokens/{id}` revokes an unused token fail-closed. Agent-first onboarding (`core_type: "none"`, skipping Xray/REALITY validation while preserving default `"xray"` when omitted) as well as `"xray"` and `"haproxy"`; `NodeDTO` exposes `core_configured`, `core_running`, `agent_version`, and `installed_cores`; `agent_addr` accepts canonical literal IPv4/IPv6 (loopback, RFC 1918, ULA, CGNAT, or public) or RFC 1123 DNS `host:port` verified against mTLS SANs; `POST /api/v1/nodes/probe-agent` validates `agent_addr` fail-closed and queries live mTLS `/agent/v1/health` + `/agent/v1/hostinfo` without creating a DB row (returning agent version, active core, installed cores, capabilities, host OS/arch, and auto-detected public IPv4/IPv6 + `wg*` overlay IP); `POST /api/v1/nodes/{id}/core/switch` switches the active core (`none` / `xray` / `haproxy`) fail-closed (checking active chains -> `409 conflict`, invoking agent `POST /agent/v1/core/activate` -> `409 core_unavailable` without DB mutation on rejection, then persisting updated `core_type` and resetting `core_config`/`config_mode`); `POST /api/v1/nodes/{id}/core/install` (`202 Accepted`) validates `core_type: "xray"`, strict semver `version`, mandatory 64-char hex `sha256`, optional allowlisted `source_url` (`https://github.com/XTLS/Xray-core/releases/download/...`, derived from node `arch` when omitted), `delivery` (`direct` default or `proxy_via_cp` with SSRF-safe CP download + constant-time SHA-256 verification + `0600` temp file streaming over mTLS), and `reinstall: bool`, mapping agent conflicts to `409 install_in_progress` / `409 version_already_installed` and recording `node.core.install` or `node.core.reinstall` in `audit_log`; `GET /api/v1/nodes/{id}/core/install/status` (`200 OK`) polls asynchronous install state/progress and refreshes persisted node runtime metadata (`installed_cores`, `last_core_version`, `core_running`) + emits SSE `node_status` upon terminal `succeeded`; `PATCH /api/v1/nodes/{id}` coordinates `core_type` changes via `ActivateCore` when `NodeController` is wired; `GET /api/v1/nodes/{id}/config` handles `core_type: "none"` cleanly (`200 OK`, empty config, `in_sync: true`); `sync`/`restart` return `409 core_not_configured` on `core_type: "none"` nodes and `503` if `NodeController` is unwired; `wg_ip` accepts RFC 1918 / CGNAT (`100.64.0.0/10`) / ULA (`fd00::/8`); `behind_sni_mux` and `exit_sni_mux` are synchronized (`400` on conflict); external `reality_dest` is validated fail-closed; optional `ip_provider_id` (`vm`) and `dns_provider_id` (`dns`) bindings validate category compatibility, reject secret-like keys/values in `*_provider_meta`, and clear on explicit `null` in `PATCH`; `GET /api/v1/nodes/{id}/hostinfo` queries live mTLS host telemetry (`502` when unreachable, `503` if unwired); `GET /api/v1/nodes/{id}/detail` aggregates local node/provider capabilities, Xray status, mTLS cert expiry (`valid`/`expiring_soon`/`expired`/`unavailable`), chains, metrics, and IP checks without making outbound provider calls; `GET /api/v1/nodes/{id}/provider-info` queries live cloud VM status (`running`/`off`/...) and detects `ipv4_drift`/`ipv6_drift` strictly on demand when bound to a `can_discover_servers` provider with `server_id` (returning `supported: false, server: null` otherwise with zero outbound calls, and degrading upstream/missing-VM lookup failures to `server: null` with sanitized `error_code`/`error`); `POST /api/v1/nodes/{id}/rotate-ip` executes provider-driven rotation (with per-node lock `409`, DNS auto-update, cluster reconcile, and sanitized audit); `POST /api/v1/nodes/{id}/reboot` triggers provider VPS reboot (`400` if `can_reboot_server: false`); disabling, clearing required IPs/WGIP, or deleting a node referenced by chains returns `409 conflict`. |
| **Users & Subscriptions** | `/api/v1/users*`, `/api/v1/subscriptions*` | Accounts (`users`) own 0..N device subscriptions (`subscriptions`); `username` allows `[A-Za-z0-9_.-@]` (1..64 chars) and rejects reserved transit names/prefixes (`egress`, `egress-*`, `transit`, `transit-*`, `chain`, `chain-*`, case-insensitive); subscription `name` (max 64 bytes, no `/` or `\`) normalizes empty/whitespace to `"default"`; `POST /api/v1/users` supports atomic `initial_subscription`; `chain_ids` binds explicit routing chains with per-`(entry_node, entry_port)` `client_uuid` auto-allocation; `xray_email`, `vless_uuid`, and `sub_token` are generated server-side; disabling a user immediately drops all owned subscriptions from Xray fail-closed; user/subscription mutations emit `X-Waygate-Sync-Warning` if live Xray user sync fails; `/api/v1/subscriptions/{id}/rotate-token` rotates `sub_token` independently; `/api/v1/subscriptions/{id}/subscription` returns `vless`, `singbox`, `clash`, `html`, and `json` links. |
| **Metrics & Alerts** | `/api/v1/metrics/*`, `/api/v1/alerts/*` | Timeseries supports `1h`, `6h`, `24h`, `7d` (default `1h`); `limit` query params are clamped to server maximums. Nine built-in default rules (`Node unreachable`, `Xray down`, `CPU > 90%`, `RAM > 90%`, `Disk > 85%`, `mTLS cert < 14d`, `IP probe failed`, `Mirror down`, `Mirror TLS cert < 14d`) are seeded idempotently, support instant `enabled` toggling (`PATCH`), and reject `DELETE` with `409 conflict`. `GET /api/v1/alerts/events` supports `source=rule\|webhook`, `state`, and `limit` (webhook events serialize `rule_id: null`). `/api/v1/alerts/mutes*` manages rule/node/`(rule,node)` mutes (`15m`, `1h`, `8h`, `24h`, `until_resolved`, `custom`). `GET /api/v1/alerts/webhook/security/status` exposes read-only configuration status with zero secrets. |
| **Real-time Events (SSE)** | `/api/v1/events/stream` | Cookie-authenticated `GET`-only Server-Sent Events stream on the Admin/UI listener only (strictly absent on `sub_listen`; unsupported methods return `405` + `Allow: GET`). Clears per-request write deadlines via `http.NewResponseController(w).SetWriteDeadline(time.Time{})`, sends `Content-Type: text/event-stream; charset=utf-8`, `Cache-Control: no-cache`, and `X-Accel-Buffering: no` alongside base security headers, flushes `retry: 3000\n\n` and `: connected\n\n`, emits periodic `: keepalive\n\n` heartbeats, and broadcasts secret-free `metric_tick` (`SSEMetricTickEvent`), `node_status` (`SSENodeStatusEvent`), `alert_transition` (`SSEAlertTransitionEvent` for both rule transitions and `#125` security webhooks), and `mirrors.updated` (`SSEMirrorsUpdatedEvent`). Enforces a bounded active-client cap (`429 rate_limited` + `Retry-After`) and non-blocking buffered broadcast (slow clients evicted without blocking publishers or peers). |
| **Gateways & Chains** | `/api/v1/gateways*`, `/api/v1/chains*` | External gateways store SSRF-validated outbound configs encrypted at rest and return only secret-free summaries (`409 conflict` on delete while referenced by `chains.gateway_id` or `chain_hops.gateway_id`); `POST /api/v1/gateways/probe` dry-run validates and probes unsaved `raw_config` on an enabled Xray node without DB writes; chains define `1..16` acyclic ordered hops (`hop_order 0..15`) mixing managed `node` hops (`hop 0` always a managed node) and `gateway` hops (`dialerProxy` chaining; `wg0` forbidden immediately after a `gateway` hop), reconcile fail-closed with DB rollback on failure, and probe every transition stepwise (`Node->Node`, `Node->Gateway`, `Gateway->Gateway`, `Gateway->Node`, plus optional trailing `gateway_id`). |
| **Managed Mirrors** | `/api/v1/mirrors*` | Reverse-node HTTPS subscription mirrors pushed to `waygate-agent` over mTLS yamux and proxied back to the isolated `sub.Handler` (`GET`/`HEAD` on `/healthz` and `/<sub_prefix>/*` only; zero Admin API exposure). Supports `dedicated_port`, shared `:443` via built-in L4 `agent_sni_mux` (for `none` nodes and `xray` nodes with `exit_sni_mux=true`, preserving client IP via PROXY protocol v2 on loopback and forwarding Xray REALITY SNI to `127.0.0.1:<direct_port>` with zero-drop live reloads), and `haproxy_sni` (auto-injecting `req.ssl_sni` ACL + `backend waygate_sub_mirror` `send-proxy-v2` into `haproxy.cfg`), `custom_pem`, centralized ACME `acme_dns01` (via `TXTRecordProvider`) and `acme_alpn01` (ephemeral in-memory `acme-tls/1` challenge certs on `:443`), background 30-day renewal with backoff, optional `auto_dns` + `dns_proxied` (`A`/`AAAA` sync & IP rotation updates + `DELETE ?cleanup_dns=true`), `POST /api/v1/mirrors/{id}/renew`, structured preflight readiness checks (`POST /api/v1/mirrors/preflight` checking Linux `CAP_NET_BIND_SERVICE` `CapEff`, `exit_sni_mux`, `core_type`, and returning actionable hints/systemd drop-in snippets), encrypted `key_pem_enc` and `acme_accounts.account_key_enc` storage (never returned via API), global 16-mirror cap, immediate `POST /api/v1/mirrors/{id}/check`, 3-failure hysteresis auto-failover (`active` ↔ `degraded`/`error`), `mirror_down` and `mirror_cert_expiry_days` alert metrics, Telegram `/status` summary counts, automatic merge of active managed mirrors with manual `sub_mirror_urls`, and `mirrors.updated` SSE events. |
| **IP Health, Providers & Rotations** | `/api/v1/ip/*`, `/api/v1/providers*` | `GET /api/v1/providers/catalog` exposes built-in (`hetzner`, `sprintbox` official `api.from.sh/sprintbox` adapter with `auth_login`/`auth_key`, `can_discover_servers: true`, `can_reboot_server: true`, `requires_manual_ip: true`, `can_allocate_ip: false`, and `cloudflare` — `manual` is no longer selectable) and `providers_dir` plugin descriptors (capabilities including `can_discover_servers`, account `fields`, per-node `node_fields`, and optional `advanced` UI grouping); providers include `category` (`vm` \| `dns`), support `?category=vm\|dns`, reject `POST /api/v1/providers` with `kind: "manual"` (`400`, while keeping legacy DB rows readable/deletable), auto-generate sequential `<kind>-<N>` names when `name` is omitted or blank on creation, support partial updates via `PATCH /api/v1/providers/{id}` (`kind` and `category` immutable; partial-merge preserves omitted keys including secrets, non-secret fields, and legacy keys while cleaning up retired Sprintbox legacy keys when migrating to `auth_login` + `auth_key`; empty/whitespace-only non-secret strings clear those fields; omitted or whitespace-only secret fields preserve stored encrypted credentials; 400 validation errors return secret-scrubbed reasons), live connectivity testing via `POST /api/v1/providers/test` (candidate config with optional `provider_id` partial-merge; persists `last_test_ok`/`last_test_at`/`last_test_detail` when testing unchanged saved credentials) and `POST /api/v1/providers/{id}/test` (saved credentials, secret-scrubbed output, persisted `last_test_ok`/`last_test_at`/`last_test_detail` cleared on config mutation, and `provider.test` audit), live DNS zone discovery via `POST /api/v1/providers/zones` (candidate config or `provider_id` partial-merge returning managed zones `{id, name, status}` without persisting changes), and expose sorted `configured_keys` plus strictly non-secret `public_config`; `GET /api/v1/providers/{id}/servers` (`?refresh=true`) discovers cloud VMs (`id`, `name`, `status`, `datacenter`, `location`, `server_type`, public IPs, primary IP IDs) with a short in-memory cache (`30s`) for VM providers advertising `can_discover_servers: true` (`400 discovery_unsupported` otherwise); per-node bindings validate `ip_provider_meta`/`dns_provider_meta` and compute effective Hetzner rotation capability (`ip_type: "floating"` clears `can_rotate_ip` and `rotation_flow`); rotations validate `provider_id` (`can_allocate_ip`) and `dns_provider_id` (`can_manage_dns`) by catalog capability and follow crash-resumable fail-closed transitions (`planned` -> `gated` -> `cutting_over` -> `verifying` -> `completed` / `rolled_back` / `failed`). |
| **Admins** | `/api/v1/admins*` | Multi-admin listing, creation, deletion (`409 conflict` on self-delete or last remaining admin), and password reset requiring acting admin `current_password` (plus `totp_code` when TOTP is enabled on the acting admin). |
| **Settings** | `/api/v1/settings/*` | Live runtime `general`, `telegram` (bot token write-only/encrypted, hot-reloads bot loop on save), and `subscription-page` (`default_lang`: `""`/`"en"`/`"ru"`, `default_theme`: `""`/`"system"`/`"dark"`/`"light"`, `enabled_apps`: `happ`/`v2rayng`/`hiddify`/`streisand`/`shadowrocket`/`clash` with `[]` resetting to all 6, `support_url`: `http`/`https`/`tg` with host, `custom_template_html` <= 262144 bytes validated fail-closed, preview HTML+CSP, and reset to defaults/file fallback). |
| **Audit & Operations** | `/api/v1/audit`, `/api/v1/notify/test`, `/api/v1/system/backup` | `POST /api/v1/system/backup` stages an atomic `VACUUM INTO` SQLite snapshot inside a `0700` temp dir (`0600` regular file, symlinks refused, cleaned up after streaming) and streams `application/octet-stream` (`waygate-backup.db`). |

---

## 5. Embedded SPA Serving

- All non-`/api/*` `GET`/`HEAD` requests serve static assets from `web.DistFS()` with strict CSP headers (`default-src 'self'`, `img-src 'self' data:`, `frame-ancestors 'none'`) applied to **all** SPA handler responses (HTML, static assets, and error responses).
- Client-side navigation routes (paths without a static file extension and outside `/assets/`) fall back to `index.html`.
- Missing static asset paths (`/assets/*` or files with extensions) return `404 Not Found`.
- Any `/api` or `/api/*` request **never** falls back to `index.html`.

---

## 6. Inbound Security Webhook Example (`pam_exec`)

When `security_webhook.enabled` is `true` in `waygated` (`secret_file` with `0600` permissions, e.g. `/etc/waygate/security-webhook.secret`), hosts on the private overlay network (e.g. control plane `10.250.0.10:8090` or `https://waygate.example.com`) can report SSH login events from `pam_exec` without granting `waygate-agent` root privileges:

```sh
#!/bin/sh
# /usr/local/sbin/waygate-pam-webhook.sh (chmod 0700, invoked by pam_exec.so)
[ "${PAM_TYPE:-}" = "open_session" ] || exit 0
SECRET_FILE="/etc/waygate/security-webhook.secret"
[ -r "$SECRET_FILE" ] || exit 0
TOKEN=$(tr -d '\r\n' < "$SECRET_FILE")

curl -fsS --max-time 3 \
  -X POST "https://waygate.example.com/api/v1/alerts/webhook/security" \
  -H "Authorization: Bearer ${TOKEN}" \
  -H "Content-Type: application/json" \
  -d "$(printf '{"event_type":"ssh_login","host":"%s","node":"%s","username":"%s","remote_ip":"%s","severity":"warning"}' \
    "$(hostname -f)" "$(hostname -s)" "${PAM_USER:-unknown}" "${PAM_RHOST:-198.51.100.42}")" \
  >/dev/null 2>&1 || true
```

---

## 7. Node Agent Multi-Core mTLS Contract (`/agent/v1/*`) & `haproxy.service` Polkit Requirements

`waygate-agent` serves an internal mTLS-only HTTP/JSON API (`TLS 1.3`, `RequireAndVerifyClientCert`, `DisallowUnknownFields`, default bind `127.0.0.1:9223`, configurable to `:port`, `0.0.0.0:port`, `[::]:port`, or any valid private/public IP):

- **Core-agnostic endpoints:**
  - `GET /agent/v1/health`: returns `core_type` (`"xray"` | `"haproxy"`), `core_version`, `core_running`, `capabilities` (`CoreCapabilities`), `config_hash`, `active_inbounds`, `uptime_sec`, `role`, `cert_expiry_days`, plus legacy `xray_version` and `xray_running` for rolling-upgrade compatibility (`xray_running` is `false` on `haproxy` nodes).
  - `GET /agent/v1/core/config`: safely reads the active config (refusing symlinks and world-accessible permissions) along with SHA-256 `config_hash`, `last_good_hash`, and `active_inbounds`.
  - `PUT /agent/v1/core/config`: validates `expected_hash` and candidate syntax (`xray run -test -c <tmp>` or `haproxy -c -f <tmp>` in a `0600` temp file), backs up the previous config (`last-good.json` / `last-good.cfg`), atomically writes the active config (`0600`/`0640` for Xray; `0640` for `/etc/haproxy/haproxy.cfg`), gracefully reloads (`systemctl reload haproxy` when active) or restarts the service, and immediately rolls back on failure.
  - `POST /agent/v1/core/validate`: dry-run validates a candidate config in a `0600` temp file (always deleted afterward) without mutating disk state.
  - `POST /agent/v1/core/restart`: accepts optional `{"graceful_reload": true|false}` (empty body or `{}` supported) to restart or gracefully reload the active core.
  - `POST /agent/v1/core/activate` / `POST /agent/v1/core/stop`: dynamically activates (`none` / `xray` / `haproxy`) or stops the active core on agent-first nodes and persists active core state.
  - `POST /agent/v1/core/install`: accepts `InstallCoreRequest` (`core_type: "xray"`, semver `version`, 64-char hex `sha256`, allowlisted GitHub `source_url`, optional `format` & `reinstall`), returns `202 Accepted` (`job_id`) or `409 Conflict` (`install_in_progress` / `version_already_installed`), and asynchronously downloads, verifies SHA-256, extracts with ZipSlip protection, runs `xray version` + `xray run -test`, atomically swaps `/var/lib/waygate-agent/cores/xray/current` (keeping `previous`), and restarts/rolls back `xray.service` without root.
  - `POST /agent/v1/core/install/upload`: accepts streaming `application/octet-stream` (`<= 64 MiB`) with `X-Waygate-Core-*` metadata headers for `proxy_via_cp` delivery from `waygated` over mTLS, verifying SHA-256 fail-closed before returning `202 Accepted`.
  - `GET /agent/v1/core/install/status`: returns `InstallCoreStatusResponse` (`idle` | `downloading` | `verifying` | `testing` | `switching` | `restarting` | `succeeded` | `rolled_back` | `failed`, `version`, `previous_version`, `reinstall`, `progress_pct`, `error`, `started_at`, `finished_at`).
- **Backward-compatible Xray routes (`/agent/v1/xray/*`):**
  - `PUT /agent/v1/xray/config`, `POST /agent/v1/xray/users/sync`, and `POST /agent/v1/xray/restart` continue proxying to `XrayManager` when `core_type == "xray"` and fail closed with **`409 Conflict` (`core_type_mismatch`)** on `haproxy` or `none` nodes.
- **Host deployment requirements for managed Xray (`cores/xray/current`) & `haproxy.service`:**
  - `waygate-agent.service` keeps `NoNewPrivileges=yes` and `RestrictSUIDSGID=yes` (no SUID `sudo` or `root`).
  - For agent-managed Xray binaries, `xray.service` runs `ExecStart=/var/lib/waygate-agent/cores/xray/current run -c /etc/xray/config.json` (with `Group=waygate-agent` or shared group traversal over `0750` `/var/lib/waygate-agent/cores/xray`) and sets `AmbientCapabilities=CAP_NET_BIND_SERVICE` + `CapabilityBoundingSet=CAP_NET_BIND_SERVICE` on `xray.service` (instead of `setcap` on the binary file).
  - On `haproxy` nodes, host provisioning MUST configure directory/file ownership so `waygate-agent` can write `/etc/haproxy/haproxy.cfg` (`0640`, parent `/etc/haproxy` `0750` without world bits) and include `/etc/haproxy` in `ReadWritePaths=/etc/haproxy /var/lib/waygate-agent`.
  - Polkit MUST authorize `subject.user == "waygate-agent"` on `org.freedesktop.systemd1.manage-units` **exclusively** for `xray.service` and `haproxy.service` with verbs `start`, `stop`, `restart`, and `reload` (`stop` is required for dynamic core switching via `/agent/v1/core/activate` and `/agent/v1/core/stop`):

```javascript
// /etc/polkit-1/rules.d/50-waygate-agent.rules
polkit.addRule(function(action, subject) {
    if (action.id == "org.freedesktop.systemd1.manage-units" &&
        subject.user == "waygate-agent") {
        var unit = action.lookup("unit");
        var verb = action.lookup("verb");
        if ((unit == "xray.service" || unit == "haproxy.service") &&
            (verb == "start" || verb == "stop" || verb == "restart" || verb == "reload")) {
            return polkit.Result.YES;
        }
    }
});
```
