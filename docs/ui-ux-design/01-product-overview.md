# 01 — Product Overview

## 1. Product Purpose

**Waygate** is a lightweight, self-hosted VPN cluster control plane (`waygated`) paired with privileged per-node host agents (`waygate-agent`) for operating multi-node **VLESS/REALITY** and **Layer-4 SNI-passthrough** proxy infrastructure. Rather than functioning as a generic multi-tenant cloud billing suite, Waygate is purpose-built for infrastructure operators who need deterministic control over:

- **Multi-core proxy & relay fleets**: Managing heterogeneous nodes running either `xray` (client VLESS termination, REALITY/XHTTP/Vision/WS/gRPC/HTTPUpgrade transports, live user sync, and per-user traffic accounting) or `haproxy` (high-throughput L4 TCP/SNI passthrough relays), backed by the registered core capability catalog (`GET /api/v1/cores`), with per-node core switching in Node Detail and global client templates in `Settings → Core & Templates`.
- **Multi-hop traffic chains**: Composing 1-to-16-hop routing graphs across managed nodes and encrypted external upstream gateways (`vless`, `vmess`, `trojan`, `shadowsocks`, `socks`, `http`, `wireguard`) with fail-closed cluster reconciliation and hop-by-hop connectivity probing.
- **User access & multi-format subscription delivery**: Issuing user-owned device subscriptions with automatic quota enforcement, scheduled traffic resets, expiry checks, per-chain client UUIDs, and isolated multi-format client delivery (`vless`, `singbox`, `clash`, `xray`, `xray-json`, `html`, `json`).
- **Continuous observability & IP lifecycle management**: Collecting 15-second node telemetry over mTLS, streaming real-time health and alert transitions via Server-Sent Events (SSE), checking public IPv4/IPv6 reachability, integrating with Telegram & security webhooks, and executing fail-closed 5-step IP rotations (`plan → gate → cutover → verify` with deterministic `rollback`).

---

## 2. Operational & Runtime Context

Waygate is engineered for minimal attack surface and zero heavyweight runtime dependencies:

| Architectural Component | Runtime Role | Security & Network Boundary |
|---|---|---|
| **`waygated`** (Control Plane) | Single static Go binary (`CGO_ENABLED=0`) backed by SQLite (WAL mode) and AES-256-GCM AEAD encryption (`master.key`). Runs metrics polling, IP checks, alert evaluation, quota enforcement, and optional Telegram bot polling. | Binds **two strictly isolated HTTP servers** (`admin_listen`, default `127.0.0.1:8090`, and `sub_listen`, default `127.0.0.1:8091`; both allow explicit `:port`, `0.0.0.0:port`, `[::]:port`, or any valid literal private/public IP, distinct from each other). |
| **Admin / UI Listener** (`admin_listen`) | Serves `/api/v1/*` REST API, `/api/*` JSON 404 catch-all, and the embedded single-page application (`-tags embedweb`). | Defaults to loopback `127.0.0.1:8090` (never binds publicly by default) and accepts explicit wildcard or literal private/public IP binds; honors proxy headers only from configured `trusted_proxies` CIDRs when `trust_proxy_client` is enabled. Enforces `waygate_session` HttpOnly cookies, Origin/`Sec-Fetch-Site` checks, and `X-Waygate-CSRF` tokens. |
| **Subscription Listener** (`sub_listen`) | Serves **only** `GET/HEAD /healthz` and `GET/HEAD /<sub_prefix>/<sub_token>`, including the server-rendered HTML portal (`internal/sub/html.go`, `P01`). | Contains **zero** admin or `/api/*` routes and is **not** part of the admin SPA. Publicly reachable (typically via reverse proxy / `cp_proxy`), rate-limited per client IP (`60/min`, burst `40`, respecting `trusted_proxies` when `trust_proxy_client` is enabled), with strict `Cache-Control: no-store`, `Referrer-Policy: no-referrer`, and CSP headers. |
| **`waygate-agent`** (Node Daemon) | Per-node privileged Go binary managing local `xray` or `haproxy` service lifecycle, collecting host `/proc` & `/sys` metrics, querying Xray gRPC stats (`127.0.0.1:10085`), and executing outbound transit/upstream probes. | Listens exclusively over **mutual TLS (TLS 1.3+)** (default `127.0.0.1:9223`, configurable to `:port`, `0.0.0.0:port`, `[::]:port`, or any valid literal private/public IP), authenticated by a private CA (`pki_dir/ca.crt`); Xray gRPC API remains strictly loopback-only (`127.0.0.1:10085`). |
| **External Integrations** | Cloud VM providers (`manual`, `hetzner`, `sprintbox`, plugins), DNS providers (`cloudflare`, plugins), Telegram Bot API, and inbound security webhooks. | Credentials encrypted at rest via `master.key`; never returned in API responses (only `configured_keys` are exposed). |

**Zero-Footprint Invariant**: Production deployments have **no Node.js, Docker, PostgreSQL, or Redis**. The UI compiles into static assets embedded directly in `waygated`, meaning UI bundle weight, zero external runtime font/CDN dependencies, and resilient degradation over SSH/WireGuard tunnels are first-class engineering requirements.

---

## 3. User Personas & Role Boundaries

### 3.1 Primary Persona: Cluster Infrastructure Operator (Single Flat Admin Role)

Backend analysis confirms that the `admins` table carries **no `role` or `permissions` column** (`0001_init.sql`). Every authenticated administrator holds full read/write privileges across the cluster.

- **Profile**: DevOps engineer, network architect, or self-hosted VPN operator managing 2–50+ edge/relay/exit nodes across cloud providers.
- **Technical fluency**: High — comfortable with CIDR ranges, TLS/SNI, REALITY keypairs, Xray JSON / HAProxy configs, multi-hop routing, and cloud API tokens.
- **Primary goals**:
  1. Verify fleet health, Xray/HAProxy core status, and active alert count within seconds of opening the console.
  2. Triage incidents (unreachable agent, crashed core, blocked IPv4/IPv6, expiring mTLS cert) with minimal context switching.
  3. Safely compose and validate multi-hop chains and raw/template node configs without taking live subscribers offline.
  4. Rotate compromised or blocked node IPs and update DNS records cleanly with verified cutover and instant rollback capability.
  5. Provision users, manage device subscriptions/quotas, and quickly share multi-format subscription links or QR codes.
- **Operational guardrails needed in UI**:
  - Personal account security boundaries (TOTP 2FA setup/disable, own session management, password change).
  - Step-up re-authentication (`current_password` + `totp_code`) when resetting another admin's password.
  - Protection against accidental self-deletion or deleting the last remaining admin.

### 3.2 Secondary Surface Consumer: End-User Subscriber (Unauthenticated Token Context)

- **Profile**: Non-technical or semi-technical VPN client user receiving a personal subscription URL (`https://sub.example.com/sub/<token>`).
- **Access boundary**: Strictly confined to the isolated `sub_listen` server (`P01`). Has zero visibility into nodes, chains, other users, or admin APIs.
- **Primary goals**:
  1. Check subscription status (`active`, `limited`, `expired`, `disabled`), traffic consumption, and expiration date.
  2. Open one-tap deep links for supported client apps (`Happ`, `v2rayNG`, `Hiddify`, `Streisand`, `Shadowrocket`, `Clash`) or copy the raw subscription URL.
  3. Contact support via the configured `support_url` or read operator announcements when service is limited or expired.

---

## 4. Core Value Propositions & Decision-Making Needs

| Operational Area | Key Questions the Operator Must Answer | How the UI Creates Value |
|---|---|---|
| **Fleet & Incident Triage** | *Which node is down, why did it fail, is Xray or HAProxy running, and is an alert muted?* | Live SSE-driven fleet health strip + instant drill-down into host info, timeseries (`1h`–`7d`), mTLS cert countdown, and scoped mutes. |
| **Safe Configuration & Topology** | *Will this raw config or chain edit break active subscribers?* | Inline `Preview` + `Validate (Dry-Run)` + `Rendered vs. Deployed` config diff before apply; visual chain graph enforcing HAProxy/Xray placement rules and fail-closed rollback reporting. |
| **Access & Quota Operations** | *Who is hitting their bandwidth cap, which devices/IPs are currently connected per subscription, and what chains can they reach?* | Unified user-to-subscription hierarchy showing per-subscription IP summaries (`IP — subscription`) on users, multi-chip `Online IPs` on subscriptions, quota progress bars, reset cadence, per-chain `client_uuid` awareness, and instant multi-format + QR preview. |
| **IP Reputation & Fail-Closed Cutover** | *Is an edge IP blocked, and can I swap it cleanly without leaving DNS or chains out of sync?* | Live IP check telemetry paired with a 5-stage stateful rotation wizard (`plan → gate → cutover → verify` + `rollback`) clearly separated from the one-click shortcut. |
| **Security & Blast-Radius Control** | *Who changed that node or rotated that token, and are all admin accounts protected by 2FA?* | Filterable audit log (`actor`, `action`, `target_kind`, `target_id`), explicit TOTP enrollment/recovery code UX, session inventory, and on-demand SQLite `VACUUM INTO` backup downloads. |

---

## 5. Security Posture Summary (UI Implications)

1. **No raw secrets in browser state after submission**: Write-only fields (`reality_private_key`, provider API tokens, Telegram bot token, gateway raw configs, admin passwords) are never returned by read APIs. The UI must render masked indicators (`[REDACTED]`, `configured_keys`, `bot_token_configured`) and explicit opt-in toggles (`reveal_secrets=true` where supported) rather than pre-filling secret inputs.
2. **Cookie + CSRF + Same-Origin discipline**: Session cookies are `HttpOnly` (`waygate_session`); every mutating API call (`POST`, `PUT`, `PATCH`, `DELETE`) must supply the `X-Waygate-CSRF` header retrieved from login/me/rotation responses and automatically refresh it after `totp/enable`, `totp/disable`, and `change-password`.
3. **Strict listener separation**: Admin UI links to subscriber previews must clearly distinguish internal admin preview endpoints (`/api/v1/subscriptions/{id}/subscription`) from the external public `sub_url` served by `sub_listen`, and warn when `sub_base_url_placeholder` is active.
4. **Rate-limit & concurrency resilience**: Auth flows must handle `429 rate_limited` (`Retry-After` countdown) and `503 auth_busy` (Argon2id semaphore saturation) gracefully without losing form context.
