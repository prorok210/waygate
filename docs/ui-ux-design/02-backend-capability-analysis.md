# 02 — Backend Capability Analysis

This analysis synthesizes the `waygate` backend implementation (`cmd/waygated`, `internal/*`, `internal/store/migrations/*.sql`, and `docs/openapi.yaml`) as the ground-truth contract for the UI specification.

---

## 1. Architecture, Listeners & Transport Boundaries

### 1.1 Dual HTTP Listeners & Agent mTLS Plane
- **Admin / UI Listener (`admin_listen`, default `127.0.0.1:8090`)**:
  - Serves **71 distinct `/api/v1/*` route patterns** (95 HTTP method+path operations), an `/api/*` JSON `404` catch-all (`{"code":"not_found","error":"endpoint not found"}`), and a non-`/api/` fallback handler for the embedded SPA (`-tags embedweb`).
  - Defaults to loopback `127.0.0.1:8090` (never binds publicly by default); startup listener validation permits explicit `:port`, `0.0.0.0:port`, `[::]:port`, and any valid literal private/public IPv4/IPv6 with strict port `1..65535` while failing closed on malformed/control-char/hostname/link-local/multicast inputs and `admin_listen`/`sub_listen` port collisions. When `trust_proxy_client` is enabled, `X-Forwarded-Proto`/`X-Real-IP`/`X-Forwarded-For` are honored only from peers matching configured `trusted_proxies` CIDRs (default `["127.0.0.0/8", "::1/128"]`).
  - Server timeouts: `ReadHeaderTimeout=10s`, `ReadTimeout=30s`, `WriteTimeout=60s`, `IdleTimeout=120s`, `MaxHeaderBytes=64 KiB`. (`GET /api/v1/events/stream` clears the HTTP write deadline per request via `http.NewResponseController`.)
- **Subscription Listener (`sub_listen`, default `127.0.0.1:8091`)**:
  - Strictly isolated `http.ServeMux` exposing **only** `GET/HEAD /healthz` and `GET/HEAD /<sub_prefix>/<sub_token>`.
  - Server-renders the HTML subscriber portal (`P01`) directly via Go `html/template` (`internal/sub/handler.go`, `internal/sub/html.go`); `P01` is outside the admin SPA (`web/`).
  - Contains zero `/api/*` or administrative handlers.
  - Rate-limited per IP (`60/min`, burst `40`, max `8192` buckets, respecting `trusted_proxies` when `trust_proxy_client` is enabled).
- **Node Agent Plane (`waygate-agent`, default `127.0.0.1:9223`)**:
  - Exposes **11 `/agent/v1/*` URL paths** (**12 HTTP method+path operations**, as `/agent/v1/core/config` accepts both `GET` and `PUT`) strictly over **mTLS (TLS 1.3 minimum)** signed by the cluster CA (`pki_dir/ca.crt`), accepting wildcard or literal private/public binds while keeping Xray gRPC strictly loopback-only (`127.0.0.1:10085`).
  - `waygated` reloads mTLS PKI on `SIGHUP`.
  - Agents are never called directly by the browser; all diagnostics, config pushes, probes, and restarts flow through `waygated`.

### 1.2 Request Framing & Parsing Rules
- Mutating JSON endpoints (`POST`, `PUT`, `PATCH`) require `Content-Type: application/json` (`415 unsupported_media_type` otherwise).
- Default request body limit: **1 MiB** (`1,048,576` bytes); `/api/v1/alerts/webhook/security` cap is **16 KiB** (`16,384` bytes). Exceeding returns `413 payload_too_large`.
- Strict JSON decoding (`DisallowUnknownFields()`, no trailing tokens).
- `PATCH` payloads use explicit tri-state sentinels (`OptionalTime`, `OptionalInt64`, `OptionalStringMap`) distinguishing *omitted* (no change), *`null`* (clear FK/timestamp/map), and *concrete value*.

---

## 2. Authentication, Sessions, TOTP, CSRF & Authorization

### 2.1 Credential & Session Lifecycle
- **Password Hashing**: Argon2id (`time=3`, `memory=64 MiB`, `threads=2`), protected by a concurrency semaphore of `4` with a `2s` acquire timeout (`503 auth_busy` if saturated).
- **Password Policy**: `12..1024` bytes, non-whitespace-only, checked against common weak passwords.
- **Admin Username Policy**: `2..64` chars matching `[a-zA-Z0-9._-]`, normalized to lowercase.
- **Session Cookie**: `waygate_session` (`HttpOnly`, `SameSite=Lax`, `Path=/`, `Secure` policy `auto|always|never`), SHA-256 hashed in SQLite `sessions`, default TTL `24h` (`session_ttl_hours` configurable `1..720`).
- **CSRF & Origin Enforcement**: All authenticated `POST`, `PUT`, `PATCH`, and `DELETE` requests validate:
  1. `Sec-Fetch-Site` (if present, must be `same-origin` or `none`).
  2. `Origin` (if present, scheme+host+port must match request `Host` / trusted proxy host).
  3. `X-Waygate-CSRF` constant-time match against `sessions.csrf_token`.
- **CSRF Token Rotation**: `POST /api/v1/auth/totp/enable`, `POST /api/v1/auth/totp/disable`, and `POST /api/v1/auth/change-password` rotate the session and return a fresh `csrf_token` in the response body (clients must update their in-memory CSRF token immediately).

### 2.2 Two-Factor Authentication (TOTP)
- When `totp_enabled == true`, `POST /api/v1/auth/login` returns `{authenticated: false, totp_required: true, challenge_token: "..."}` without setting a session cookie.
- Ephemeral `challenge_token`: in-memory, `5m` TTL, max `5` failed attempts, max `1024` concurrent challenges (`503` if exhausted).
- `POST /api/v1/auth/totp` accepts either a 6-digit RFC 6238 code (`totp_last_step` replay protection) or one of the 8 single-use recovery codes (consumed on use).
- Rate limit on `/auth/login` and `/auth/totp`: `10/min` per client IP (IPv6 masked to `/64`, `Retry-After` returned on `429`).
- Enrollment (`POST /api/v1/auth/totp/setup` → `enable`) yields `secret`, `otpauth_uri`, optional `qr_svg`, and **8 one-time recovery codes** returned **only once** upon enable. Disabling (`POST /api/v1/auth/totp/disable`) requires both `password` and `code`.

### 2.3 Roles, Permissions & Guardrails
- **Confirmed Flat Privilege Model**: `admins` table has no `role` or `permissions` column. Every authenticated admin has identical full cluster privileges.
- **Explicit Guardrails**:
  - `GET /api/v1/auth/sessions`, `DELETE /api/v1/auth/sessions/{id}`, and `POST /api/v1/auth/sessions/revoke-others` are strictly scoped to the currently authenticated admin's own sessions.
  - `DELETE /api/v1/admins/{id}` returns `409` on self-deletion or deleting the last remaining admin.
  - `POST /api/v1/admins/{id}/reset-password` requires acting-admin step-up (`current_password` + acting admin's `totp_code` if TOTP is enabled) and revokes all active sessions of the target admin.

---

## 3. Multi-Core Nodes (`xray` & `haproxy`) & Chain Topology Rules

### 3.1 Core Drivers (`GET /api/v1/cores`)
1. **`xray`** (`DisplayName: "Xray (VLESS)"`, `config_format: "json"`, `template_format: "json"`):
   - Capabilities: `supports_client_termination=true`, `supports_l4_passthrough=false`, `supports_live_user_sync=true`, `supports_traffic_stats=true`, `supports_graceful_reload=false`, `supports_raw_template=true`, `supports_template_mode=true`.
   - Transports (`core_config.client_transport`): `"xhttp"`, `"vision"`, `"ws"`, `"grpc"`, `"httpupgrade"`. `transit_transport`: `"xhttp"` or `"vision"`.
   - REALITY modes: `"self_steal"` (uses `cover_tls_port`, `exit_sni_mux`/`behind_sni_mux`) or `"external"` (`reality_sni`, `reality_dest`).
   - Keygen helper: `POST /api/v1/nodes/reality-keygen` returns X25519 `{private_key, public_key, short_id}` (`Cache-Control: no-store`).
2. **`haproxy`** (`DisplayName` in UI: `"HAProxy"`, TCP passthrough & SNI routing, `config_format: "haproxy"`, `template_format: "json"`):
   - Capabilities: `supports_client_termination=false`, `supports_l4_passthrough=true`, `supports_live_user_sync=false`, `supports_traffic_stats=false`, `supports_graceful_reload=true`, `supports_raw_template=true`, `supports_template_mode=true`.
   - Template mode accepts allowlisted `HAProxyTemplateOverrides` JSON (`bind_ipv4`, `bind_ipv6`, `default_listen_port`, `sni_routing_mode`, `send_proxy_v2`, `tcpka`, `splice_auto`, `dontlognull`, `tcplog`, `maxconn`, timeouts, `nbthread`, `retries`, `balance`, `option_redispatch`).

### 3.2 Node Config Lifecycle (`managed` / `template` / `raw`)
- `GET /api/v1/nodes/{id}/config?reveal_secrets=<bool>`: Returns `NodeConfigSnapshot` comparing `rendered_config` (`rendered_hash`) with live `deployed_config` fetched from the agent (`deployed_hash`, `in_sync`, `deployed_fetch_error?`). Secrets are replaced with `[REDACTED]` unless `reveal_secrets=true`.
- `POST /api/v1/nodes/{id}/config/preview`: Renders candidate config without persisting (`structural_hash` + `rendered_hash` + `config_format`).
- `POST /api/v1/nodes/{id}/config/validate`: Validates locally (e.g., Xray `raw` must keep `api` inbound and valid `dialerProxy` graph; `template` <= 256 KiB; `raw` <= 1 MiB) and optionally executes agent dry-run (`dry_run_agent: true` → `POST /agent/v1/core/validate`).
- `PUT /api/v1/nodes/{id}/config`: Saves core config; when `apply: true`, runs a detached apply (`30s` timeout) and returns HTTP `200` with `{applied, applied_hash?, apply_error?, node}` rather than `502`.
- `POST /api/v1/nodes/{id}/config/reset`: Resets `core_config` to `{}`, `config_mode` to `managed`, clears template, with optional `apply: true`.
- `POST /api/v1/nodes/{id}/sync` & `POST /api/v1/nodes/{id}/restart`: Synchronous up to `60s`; return `502` on agent failure.
- **Node Error Semantics (`last_error` vs. `xray_up` vs. `apply_error`)**: `NodeDTO.last_error` and `NodeMetricSummaryDTO.last_error` persist the last agent/health/sync failure string. Because `xray_up` comes from `latestMetricSample`, a node can report `xray_up: true` while `last_error` is non-empty (e.g., an agent health timeout or failed sync). The `apply_error` field is returned only on `PUT /api/v1/nodes/{id}/config` and `POST /api/v1/nodes/{id}/config/reset`. UI health aggregation must treat any enabled node with `!xray_up || last_error !== "" || apply_error` as needing attention.
- Note: `GET /api/v1/nodes/{id}` does **not** exist (`PATCH` and `DELETE` only on `/nodes/{id}`; read uses `GET /api/v1/nodes/{id}/detail` or `GET /api/v1/nodes/{id}/hostinfo`).

### 3.3 Chain Topology Constraints (`internal/core/graph.go`)
- **Length & Ordering**: `1..16` hops (`hop_order` contiguous `0..N-1`).
- **Hop 0 Rule**: MUST be `kind: "node"`, enabled, with non-empty `public_ipv4` or `public_ipv6`.
- **Client Termination Rule**: Every chain MUST include at least one client-terminating node (`xray`). The first such hop is `TerminatingHopIdx`.
- **HAProxy (TCP Passthrough) Placement Rules**:
  - Cannot be the final/egress hop.
  - Cannot appear *after* `TerminatingHopIdx` (only before it as an entry/relay SNI forwarder).
  - Cannot immediately precede a `kind: "gateway"` hop.
  - When multiple chains share a `(haproxy node, port)`, `sni_routing_mode` cannot be `"off"`, downstream SNIs must be unique, and `send_proxy_v2` must agree.
- **Uniqueness & Family Rules**:
  - No duplicate `node_id` or `gateway_id` within a single chain.
  - `kind: "node"` hops require `transit_family` in `ipv4 | ipv6 | wg0`; `kind: "gateway"` hops require `transit_family: "auto"`.
  - `egress_mode`: `"direct"` | `"gateway"` (`gateway_id` required) | `"blackhole"` (`gateway_id` must be null).
  - `entry_port: 0` auto-allocates the next unused port on create.
- **Fail-Closed Reconcile & Probe**:
  - Creating/updating/deleting a chain reconciles affected nodes in reverse topological order (egress first, entry last) and **rolls back DB + already-updated nodes** on any agent failure.
  - `POST /api/v1/chains/{id}/probe` executes a hop-by-hop probe returning per-hop RTT, `skipped` status (for HAProxy/gateway traversal semantics), and optional `gateway_probe`.

### 3.4 Multi-Protocol Ingress Classification (Honest Backend Alignment)
Based strictly on `backend_spec.md`, protocol support across nodes and external gateways falls into three distinct tiers:
1. **Confirmed Native Node Client Termination (`VLESS` only):**
   - Managed and template node inbounds (`xray` driver) terminate **`VLESS` only** (`xhttp`, `vision`, `ws`, `grpc`, `httpupgrade` transports with REALITY `self_steal` or `external`).
2. **Confirmed Gateway / Raw Ingress (`Shadowsocks`, `VMess`, `Trojan`, `WireGuard`, `SOCKS5`, `HTTP`):**
   - `Shadowsocks (SS)`, `VMess`, `Trojan`, `WireGuard`, `SOCKS5`, and `HTTP` (alongside `VLESS`) exist natively on `external_gateways` (`POST /api/v1/gateways`, SQLite `protocol` check constraint).
   - On managed nodes, these protocols can be authored **only** via `raw` Xray JSON (`PUT /api/v1/nodes/{id}/config` with `config_mode="raw"`).
3. **Extensible Future Managed Node Ingress:**
   - Structured UI forms (`IngressConfigForm` cards for `Shadowsocks`, `VMess`, and `Trojan`) as first-class managed node inbounds are **not** backed by current `CoreSpec` / `XrayCoreConfig` / `nodes` DB columns and require future backend schema & driver support if promoted beyond `external_gateways` and `raw` JSON (tracked in `13-unresolved-questions.md` `UQ-13`).

---

## 4. Users, Subscriptions, Quotas & Multi-Format Delivery

- **Users**: Unique `username`, `display_name`, `telegram_id`, `status` (`active` | `disabled`), `note`, aggregated `subscriptions_count`, `active_subscriptions_count`, `total_traffic_used_bytes`, `total_traffic_limit_bytes`, and transient `connected_ip` (from `ConnectedIPTracker`). Because a user may own multiple subscriptions and a subscription may carry multiple active devices, the UI presents per-subscription IP summaries (`IP — subscription`) on Users and multi-chip `Online IPs` on Subscriptions (ready for future multi-IP `online_ips: string[]` and persistent SQLite IP history tracked in `13-unresolved-questions.md`). Deleting a user cascades to subscriptions and syncs Xray nodes.
- **Subscriptions**: Unique `(user_id, name)`, generated `xray_email`, `vless_uuid`, and `sub_token`. Linked M:N to chains via `subscription_chains`.
  - **Shared Entry Client UUID Rule**: Chains bound to the same subscription that share the same `(entry_node_id, effective_entry_port)` share one `client_uuid` to avoid Xray duplicate-user conflicts; distinct `(entry_node, port)` pairs receive distinct UUIDs.
  - **Single-Point Accounting**: Only the first terminating `xray` hop records traffic stats per `#c<chainID>` inbound tag to prevent double-counting.
- **Automatic Quota & Expiry Re-evaluation**:
  - Reset strategies: `none`, `day` (UTC 00:00), `week` (UTC Monday 00:00), `month` (UTC 1st 00:00). Passing a boundary resets `traffic_used_bytes = 0` and restores `limited` → `active`.
  - `expire_at <= now` transitions `active`/`limited` → `expired`.
  - `traffic_limit_bytes > 0 && traffic_used_bytes >= traffic_limit_bytes` transitions `active` → `limited`.
- **Delivery & Preview**:
  - `POST /api/v1/subscriptions/{id}/rotate-token` rotates `sub_token` only (preserves `vless_uuid` and `client_uuid`s).
  - `GET /api/v1/subscriptions/{id}/subscription` returns `sub_url`, `qr_svg`, and 5 format strings (`vless`, `singbox`, `clash`, `html`, `json`); returns `409 subscription_inactive` if subscription or owner is inactive.
  - Public `sub_listen` (`GET /<sub_prefix>/<sub_token>?format=...`) supports **7 format tokens** (`vless`, `singbox`, `clash`, `html`, `json`, `xray`, `xray-json`). When inactive: `html` and `json` render `200` status-only payloads without endpoints; machine formats return `403 subscription_unavailable`. `singbox` returns `422` if an active endpoint transport is unsupported.

---

## 5. Gateways, Providers, IP Health & Staged IP Rotations

- **External Gateways**: Parsed from `raw_config` (URI `vless://`, `vmess://`, `trojan://`, `ss://`, `socks5://`, `http://`, WireGuard INI, or Xray outbound JSON). SSRF validation blocks loopback, RFC1918, link-local, CGNAT, ULA, multicast, `.local`/`.internal`/`.localhost`, and nested `dialerProxy`/`sockopt.interface` keys. API exposes redacted `summary` JSON + probe results (`POST /gateways/{id}/probe` with `node_id`). Delete returns `409` if referenced by any chain.
- **Providers (`vm` & `dns`)**:
  - Catalog (`GET /api/v1/providers/catalog`) returns schema-driven `ProviderDescriptorDTO`s (`fields`, `capabilities`: `can_allocate_ip`, `can_manage_dns`, `requires_manual_ip`, `can_rotate_ip`, `can_reboot_server`, `rotation_flow`) for built-ins (`manual`, `hetzner`, `sprintbox`, `cloudflare`) and external plugins (`providers_dir`).
  - Configured providers (`GET /api/v1/providers`) expose `configured_keys` only — never secrets.
  - Nodes bind `ip_provider_id` + `ip_provider_meta` and `dns_provider_id` + `dns_provider_meta` (meta rejects secret-like keys and control chars).
  - `POST /api/v1/nodes/{id}/reboot` delegates reboot to the node's bound VM provider.
- **IP Health Checks**: Background ticker (`ip_check_interval_sec`, default `300s`) and manual trigger (`POST /api/v1/ip/checks/run` for one node or all enabled nodes) probe public IPv4/IPv6 ports and write `ip_checks`.
- **IP Rotations**:
  - **Staged 5-step state machine**:
    `planned` (`POST /ip/rotations/plan`) → `gated` (`POST .../{id}/gate`) → `cutting_over` → `verifying` (`POST .../{id}/cutover`) → `completed` (`POST .../{id}/verify`).
    Rollback (`POST .../{id}/rollback`) valid from `gated`, `cutting_over`, `verifying`, or `failed` → `rolling_back` → `rolled_back` (or `failed`).
  - **One-click shortcut**: `POST /api/v1/nodes/{id}/rotate-ip` (`{"family":"ipv4"|"ipv6"}`) executes rotation + DNS update + cluster reconcile synchronously.

---

## 6. Alerts, Mutes, Security Webhook & Telegram

- **Built-in & Custom Rules**: 7 seeded built-in rules (`node_unreachable`, `xray_down`, `cpu_high`, `ram_high`, `disk_high`, `mtls_cert_expiry`, `ip_probe_failed`). Built-ins allow editing `name`, `threshold`, `duration_sec`, `severity`, `enabled`, `muted_until` (`metric` and `operator` immutable); `DELETE` on built-ins returns `409`. Custom rules support 11 metrics (`cpu_pct`, `mem_used_pct`, `net_rx_bps`, `net_tx_bps`, `disk_used_pct`, `load1`, `node_down`, `xray_down`, `transit_down`, `ip_unhealthy`, `cert_expiry_days`) and 5 operators (`>`, `>=`, `<`, `<=`, `==`).
- **Mutes**:
  - Rule-level (`alert_rules.muted_until`) or flexible `alert_mutes` targeting `rule_id`, `node_id`, or `(rule_id, node_id)` with presets `15m`, `1h`, `8h`, `24h`, `until_resolved`, `custom` (max 30 days) and optional `reason` (<= 256 runes).
  - Muting suppresses Telegram dispatch while still persisting `alert_events`.
- **Alert Events (`GET /api/v1/alerts/events`)**: Accepts optional `state` (`firing` | `resolved`), `source` (`rule` | `webhook`), and `limit` (`1..500`, default `100`). Omitting `state` returns **both** firing and recently resolved alerts.
- **Security Webhook**: `POST /api/v1/alerts/webhook/security` accepts pre-shared bearer/header tokens (no cookie/CSRF), max 16 KiB, rate-limited (default `30/min`), records `alert_events` (`source='webhook'`), emits `alert_transition` SSE, and notifies Telegram if unmuted. `GET /api/v1/alerts/webhook/security/status` exposes metadata (never the token).
- **Telegram Bot**: Configurable via `PUT /api/v1/settings/telegram` (`enabled`, `bot_token` / `clear_token`, `allowed_chat_ids`, `api_base_url`) and verifiable via `POST /api/v1/notify/test`.

---

## 7. Real-Time SSE Stream, Background Workers, Pagination & Error Taxonomy

### 7.1 Server-Sent Events (`GET /api/v1/events/stream`)
- Requires valid `waygate_session`; `retry: 3000`, `: keepalive` every `25s`, `MaxClients = 64` (`503` when full), `ClientBuffer = 32` (`2s` frame write timeout).
- **Exactly 3 event types**:
  1. `metric_tick`: `{ts, active_alerts_count, nodes: NodeMetricSummaryDTO[]}` (every `metrics_interval_sec`, default `15s`).
  2. `node_status`: `{ts, action ("created"|"sync"|"restart"|"config_apply"|"update"|"delete"), node_id, name, enabled, xray_up, last_seen_at, last_xray_version, last_error}`.
  3. `alert_transition`: `{ts, active_alerts_count, event: AlertEventDTO}`.

### 7.2 Background Workers
1. **Metrics Collector & Alert Engine** (`metrics_interval_sec`, default `15s`, concurrency `8`, per-node timeout `5s`): polls `/agent/v1/health` + `/agent/v1/metrics`, updates `metric_samples`, `ConnectedIPTracker`, `subscriptions.traffic_used_bytes`, quota/expiry transitions, alert rules, SSE events; hourly prunes `metric_samples` older than `metrics_retention_days` (`14d`).
2. **IP Health Monitor** (`ip_check_interval_sec`, default `300s`).
3. **Telegram Bot Poller** (`getUpdates` long-poll when enabled).
4. **Auth Housekeeping** (expired SQLite `sessions` + 5m in-memory TOTP challenges).

### 7.3 Pagination & Filtering Constraints
All list endpoints return `{"items": [...]}` with **no `total`, `has_more`, or cursor metadata**:
- **Full-list endpoints (no `limit`/`offset`)**: `/nodes` (`enabled`), `/users` (`status`, `search`), `/subscriptions` (`user_id`, `status`), `/gateways`, `/chains`, `/admins`, `/auth/sessions`, `/alerts/rules`, `/alerts/mutes` (active only), `/providers/catalog` (`category`), `/providers` (`category`).
- **Bounded-limit endpoints (no `offset`)**: `/alerts/events` (`state`, `source`, `limit` 1..500 def 100), `/ip/checks` (`node_id`, `limit` 1..500 def 100), `/ip/rotations` (`node_id`, `limit` 1..200 def 50).
- **Offset-paginated endpoint**: `/audit` (`actor`, `action`, `target_kind`, `target_id`, `limit` 1..500 def 100, `offset` >= 0).
- **Bucketed timeseries**: `/metrics/timeseries` requires a single `node_id` (`range`: `1h` [60 pts], `6h` [72 pts], `24h` [96 pts], `7d` [168 pts]). There is **no** dedicated server-side cluster-wide timeseries endpoint and **no** historical prior-window (`24h`) baseline comparison field in `MetricsTimeseriesResponse` or `MetricsSummaryResponse`. For the **`S03` Overview `All Nodes (Cluster)`** aggregate view, the UI fans out `GET /api/v1/metrics/timeseries?node_id=<id>&range=<range>` across registered nodes via `useQueries` and aggregates buckets client-side (summing `net_rx_bps`, `net_tx_bps`, `active_users`, `mem_used_bytes`/`mem_total_bytes`; averaging `cpu_pct`, `disk_used_pct`, `load1`).

### 7.4 HTTP Error Taxonomy & Sync Warning Header (`{"code": string, "error": string}`)
`400 bad_request`, `401 unauthorized`, `403 forbidden` (`csrf_failed`, `subscription_unavailable`), `404 not_found`, `405 method_not_allowed` (with `Allow`), `409 conflict` (`subscription_inactive`, chain/rule/admin/rotation conflicts), `413 payload_too_large`, `415 unsupported_media_type`, `422 unprocessable_entity`, `429 rate_limited` (with `Retry-After`), `500 internal_error`, `502 bad_gateway` (`node_unreachable`, `gateway_probe_failed`, `ip_rotation_failed`), `503 service_unavailable` (`auth_busy`, SSE cap, Telegram/webhook/subsystem disabled).

- **Partial-Sync Warning Header (`X-Waygate-Sync-Warning`)**: Mutations that persist to SQLite but encounter a non-fatal downstream node/user sync failure (e.g., structural `PATCH /nodes/{id}` or user/subscription changes calling `maybeSyncUsersLive`) return HTTP `200`/`201` with `X-Waygate-Sync-Warning` (`"node config sync failed"` or `"live user sync failed"`). The API client surfaces this header globally via a persistent warning toast (`useSyncWarningToast`).

---

## 8. Confirmed vs. Inferred vs. Missing/Unresolved Classification

### 8.1 Confirmed Capabilities (Direct Source Evidence)
- Dual listener isolation (`admin_listen`, `sub_listen`) + 11 mTLS `/agent/v1/*` paths (12 operations).
- 71 `/api/v1/*` route registrations (95 method+path operations) + `/api/*` JSON 404 catch-all.
- 18 SQLite user tables + `schema_migrations`; single flat `admins` model with no role column.
- Multi-core `xray` and `haproxy` drivers with `managed`/`template`/`raw` modes, dry-run validation, and HAProxy chain placement validation.
- 5-step staged IP rotation state machine + synchronous one-click shortcut.
- 3 SSE events (`metric_tick`, `node_status`, `alert_transition`) and `limit`/`offset` semantics per endpoint.
- Audit log (`GET /api/v1/audit`) and streaming SQLite `VACUUM INTO` backup (`POST /api/v1/system/backup`).

### 8.2 Inferred Design Implications
- **No role-based route hiding required in Admin UI**: All authenticated admins share full cluster access; UI gating only separates *Unauthenticated*, *TOTP Challenge*, *Authenticated Admin*, and *Isolated Subscription Consumer*.
- **Client-side search/sort/pagination is appropriate for bounded core entities** (`/nodes`, `/users`, `/subscriptions`, `/chains`, `/gateways`, `/providers`, `/admins`, `/alerts/rules`, `/alerts/mutes`), while `/audit` uses `limit + 1` probing to detect `hasNextPage` without a `total` count.
- **Node creation vs. multi-core configuration split**: Basic node onboarding (`POST /nodes`) only accepts `client_transport` in `{xhttp, vision}`, whereas extended transports (`ws`, `grpc`, `httpupgrade`) must be applied via `PUT /api/v1/nodes/{id}/config` (`XrayCoreConfig`).

### 8.3 Missing / Unresolved Backend Gaps (Explicit UI Design Mitigations Required)
1. **No `PATCH /api/v1/providers/{id}` endpoint**: Rotating provider credentials (e.g., Cloudflare or Hetzner API token) cannot be done in-place. **UI mitigation**: Provide a guided *Rotate Provider Credentials* workflow (`Create replacement provider → Rebind affected nodes → Delete legacy provider`).
2. **Extended `client_transport` (`ws`, `grpc`, `httpupgrade`) split**: `POST/PATCH /nodes` rejects non-`xhttp|vision` values even though `docs/openapi.yaml` lists all five on `Node` schemas (`PUT /nodes/{id}/config` accepts all five and folds them onto `xhttp` in `nodes.client_transport`). **UI mitigation**: Restrict onboarding transport selector to `xhttp`/`vision` or automatically chain `POST /nodes` + `PUT /nodes/{id}/config` when the user chooses `ws`/`grpc`/`httpupgrade`, and clarify this in the Node Config Workbench.
3. **No `total` or `has_more` metadata on list endpoints**: Affects `/audit` (`limit`+`offset`) and capped lists (`/alerts/events`, `/ip/checks`, `/ip/rotations`). **UI mitigation**: Request `limit + 1` on `/audit` to determine if a next page exists, and render explicit "Showing latest N records (server cap M)" indicators on `/alerts/events`, `/ip/checks`, and `/ip/rotations`.
4. **`SubscriptionFormatsDTO` (`GET /subscriptions/{id}/subscription`) omits `xray` / `xray-json`**: Public `sub_listen` supports `?format=xray` and `?format=xray-json`, and `CoreSettingsDTO` exposes `xray_json_template`, yet the admin preview endpoint returns only `{vless, singbox, clash, html, json}`. **UI mitigation**: Display the 5 returned format payloads plus a derived `?format=xray` / `?format=xray-json` direct link helper synthesized from `sub_url` (or flag backend alignment as an open question).
5. **Active mutes only (`GET /api/v1/alerts/mutes`)**: Expired/historical mutes are pruned from the list response (`activeOnly=true` hardcoded). **UI mitigation**: Label the view clearly as *Active Mutes* and link historical mute actions via the Audit Log.
6. **No live node log streaming / interactive shell**: Agent API provides no log tail or PTY endpoint. **UI mitigation**: Surface `last_error`, `deployed_fetch_error`, `hostinfo`, `ip_checks`, and `xray_status` cleanly without implying live log tailing.
7. **No `GET /api/v1/nodes/{id}` route**: Single-node reads must call `GET /api/v1/nodes/{id}/detail` (and `GET /api/v1/nodes/{id}/hostinfo` / `/config` as needed).
8. **Deferred Backend+UI Follow-Up Scope (tracked in `13-unresolved-questions.md` `UQ-14` & `UQ-15`)**:
   - **Nodeless core onboarding (`core_type: none`)**: Currently nodes must declare `xray` or `haproxy` at creation; connecting an agent before installing a core and triggering install/reinstall from the control plane is scheduled for a dedicated backend+UI follow-up PR.
   - **Multi-IP per subscription (`online_ips: string[]`) & persistent IP activity history (`GET /api/v1/users/{id}/ip-logs`)**: Currently `ConnectedIPTracker` exposes a single transient `connected_ip` string; the UI already adopts the per-subscription `IP — subscription` and multi-chip `Online IPs` presentation so backend multi-IP and SQLite history integrate cleanly without layout rework.
