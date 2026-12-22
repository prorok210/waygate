# Waygate HTTP & Agent API Reference

> **Single Source of Truth:** [`docs/openapi.yaml`](openapi.yaml) (OpenAPI 3.0.3) defines every `/api/v1/*` path, schema, status code, and security requirement. Automated contract tests validate live handlers against it, and `web/src/api/schema.generated.ts` is generated directly from it.

This document covers cross-endpoint Admin API invariants not visible in individual OpenAPI schemas, plus the internal Node Agent `/agent/v1/*` mTLS contract.

---

## 1. Listener Isolation & Common Envelopes

- **Three isolated listeners:** `admin_listen` (default `127.0.0.1:8090`, `/api/v1/*` + embedded SPA), read-only `sub_listen` (default `127.0.0.1:8091`, `/<sub_prefix>/<sub_token>` and `/healthz` only), and optional `agent_tunnel_listen` (TLS 1.3 reverse tunnels and `GET`/`POST /agent/enroll` only).
- **Strict API routing:** `/api` and `/api/*` never fall back to SPA `index.html`. Unknown routes return `404` JSON and unsupported methods return `405` JSON with `Allow`.
- **Envelopes & strict JSON:** errors return `{"code", "error"}`; lists wrap arrays in `{"items": [...]}` (never `null`); delete and logout return `{"ok": true}`. Request bodies are capped at 1 MiB (`413`), reject unknown fields and trailing tokens (`400`), use UTC RFC 3339 timestamps, and clear nullable fields on explicit `null`. Action `POST` endpoints without required fields accept `{}` or an empty body.

---

## 2. Auth, RBAC, Step-Up & Rate Limits

- **Public routes:** `GET /api/v1/health`, `GET /api/v1/ready`, `POST /api/v1/auth/login`, and `POST /api/v1/auth/totp`. All other `/api/v1/*` routes require a valid `waygate_session` cookie (`401`), except the optional `POST /api/v1/alerts/webhook/security` (disabled by default -> `503`; authenticates with `Authorization: Bearer` or `X-Waygate-Webhook-Token`, 16 KiB body cap, `Content-Type: application/json`).
- **Cookies & CSRF:** `waygate_session` is `HttpOnly; SameSite=Strict; Path=/` (`Secure` per `secure_cookies`: `auto`/`always`/`never`). All unsafe methods (`POST`/`PUT`/`PATCH`/`DELETE`) enforce same-origin validation (`Origin`, `Sec-Fetch-Site`, `Referer`) and constant-time `X-Waygate-CSRF` matching on authenticated routes.

### Roles (`owner` / `operator` / `viewer`)

All authenticated `/api/v1/*` routes enforce roles fail-closed (`403 {"code":"forbidden"}`):

| Role | Allowed | Denied |
| --- | --- | --- |
| `viewer` | Read-only `GET` across cluster, nodes, chains, gateways, users, subscriptions (tokens and UUIDs masked), metrics, alerts, mirrors, IP checks, DNS providers (secret-free metadata), settings, audit, and database status; own-account auth routes and SSE | All mutations, `GET /api/v1/subscriptions/{id}/subscription`, secret reveals, `/api/v1/admins*` |
| `operator` | Everything in `viewer`, plus CRUD/ops on nodes (including `probe-agent`, `reality-keygen`, core install/switch/sync/restart, managed/template config updates, DNS sync, TLS cert renew), join tokens, chains, gateways, users, subscriptions (links & rotation), mirrors, IP checks, alerts/mutes, `/notify/test`; `POST /api/v1/settings/subscription-page/preview`; `POST /api/v1/providers/zones` for an existing saved `provider_id` without inline `config` | `/api/v1/admins*`, all global settings writes (`PUT /api/v1/settings*` and `POST /api/v1/settings/subscription-page/reset`), DNS provider CRUD & tests (`POST`/`PATCH`/`DELETE /api/v1/providers*`, `POST /api/v1/providers/test`, `POST /api/v1/providers/{id}/test`, ad-hoc `POST /api/v1/providers/zones`), `POST /api/v1/nodes/{id}/pki/revoke`, secret reveals, `raw` core config operations |
| `owner` | Full cluster access, including admin CRUD and password resets, all global settings writes/reset, DNS provider CRUD/tests/ad-hoc zone listing, `POST /api/v1/nodes/{id}/pki/revoke`, secret reveals, and opt-in `raw` core configs | Deleting self, deleting the last admin, or demoting/deleting the last remaining `owner` (`409 conflict`) |

### Step-Up Verification & Auth Mutations

- **Step-up grace window:** calling `POST /api/v1/auth/step-up` with current credentials grants a 10-minute session grace window. Protected operations fail closed with `403 {"code":"step_up_required"}` without it:
  - **Admin accounts:** `POST`/`PATCH`/`DELETE /api/v1/admins*`, `POST /api/v1/admins/{id}/reset-password` (also accepts inline `current_password`/`totp_code`).
  - **TOTP setup:** `POST /api/v1/auth/totp/setup`, `POST /api/v1/auth/totp/enable`.
  - **DNS providers:** `POST`/`PATCH`/`DELETE /api/v1/providers*`, `POST /api/v1/providers/test`, `POST /api/v1/providers/{id}/test`, and `POST /api/v1/providers/zones` when supplying inline `config` or omitting `provider_id`.
  - **Global settings:** `PUT /api/v1/settings/telegram`, and `PUT /api/v1/settings/subscription-page` when enabling `custom_template_enabled` or modifying `custom_template_html`.
  - **Node security & secrets:** `POST /api/v1/nodes/{id}/core/install`, `POST /api/v1/nodes/{id}/pki/revoke`, `POST /api/v1/nodes/{id}/config/reveal-secrets`, `POST /api/v1/nodes/{id}/config/preview` with `reveal_secrets: true`, and opt-in `raw` core config mutations (`POST /api/v1/nodes`, `PATCH /api/v1/nodes/{id}`, `PUT /api/v1/nodes/{id}/config`).
- **Wrong-credential UX & lockout:** supplying an incorrect current password or TOTP code on `/auth/step-up`, `/auth/change-password`, `/admins/{id}/reset-password`, or `/auth/totp/{enable,disable}` returns `400` (not `401`) so typos do not drop active UI sessions. Five consecutive failures in a session across `/auth/step-up`, `/auth/change-password`, `/admins/{id}/reset-password`, and `/auth/totp/disable` revoke that session (`401 session_revoked` + SSE disconnect); repeated TOTP failures during login (`/auth/totp`) or step-up verification apply cross-session per-admin exponential backoff (`429` + `Retry-After`) and emit a deduplicated `critical` alert via Telegram and SSE.
- **Custom API origins & raw configs:** custom DNS provider and Telegram API base URLs default strictly to official origins unless explicitly allowlisted via `allowed_custom_api_origins`; `provider.test` and `provider.zones.list` are audit-logged. Raw core config mode is disabled by default (`allow_unsafe_raw_config: false` -> `403 raw_config_disabled`).

### Rate Limits

Buckets are isolated with IPv6 `/64` grouping and `trusted_proxies` enforcement so brute force against one account cannot lock out legitimate admins on a shared NAT:

| Scope | Limit / Policy | Response |
| --- | --- | --- |
| Auth IP (IPv6 `/64` bucketing) | `20 req / min` | `429` + `Retry-After` |
| Login pair `(IP-bucket, username)` | Exponential backoff after 5 failures (`5s..5m`) | `429` + `Retry-After` |
| Login global per username | Exponential backoff after 15 failures (`5s..2m`) | `429` + `Retry-After` |
| Step-up verification (per admin) | `10 req / min` | `429` + `Retry-After` |
| Agent probe `POST /api/v1/nodes/probe-agent` (per admin) | `15 req / min` | `429` + `Retry-After` |
| Notification test `POST /api/v1/notify/test` (per admin) | `5 req / min` | `429` + `Retry-After` |
| Security webhook `POST /api/v1/alerts/webhook/security` | Configurable (`30 req / min` default) | `429` + `Retry-After` |
| Password-hashing concurrency | Bounded worker pool | `503 service_busy` + `Retry-After` |

Security response headers, encryption at rest, and diagnostic redaction guarantees live in [`docs/SECURITY_MODEL.md`](SECURITY_MODEL.md).

### Quick `curl` Example (Login, CSRF & Step-Up)

```sh
# 1. Sign in and capture the session cookie + CSRF token
CSRF=$(curl -fsS -c cookies.txt -X POST https://panel.example.com/api/v1/auth/login \
  -H 'Content-Type: application/json' \
  -H 'Origin: https://panel.example.com' \
  -d '{"username":"admin","password":"your-password"}' | jq -r '.csrf_token')

# 2. Complete step-up verification (10-minute grace window; include "totp_code" when 2FA is enabled)
curl -fsS -b cookies.txt -X POST https://panel.example.com/api/v1/auth/step-up \
  -H 'Content-Type: application/json' \
  -H 'Origin: https://panel.example.com' \
  -H "X-Waygate-CSRF: ${CSRF}" \
  -d '{"password":"your-password"}'

# 3. Call a step-up-protected owner endpoint (e.g. revoke a node mTLS certificate)
curl -fsS -b cookies.txt -X POST https://panel.example.com/api/v1/nodes/1/pki/revoke \
  -H 'Content-Type: application/json' \
  -H 'Origin: https://panel.example.com' \
  -H "X-Waygate-CSRF: ${CSRF}" \
  -d '{"reason":"scheduled key rotation"}'
```

### Operational Invariants

- **Staged cluster apply:** structural edits (nodes, chains, inbounds) validate and persist without silently restarting proxy cores. Inspect affected enabled nodes via `GET /api/v1/cluster/pending` and apply via `POST /api/v1/cluster/apply` in wave-parallel reverse topological order (`exit -> relay -> entry`). Failed downstream hops skip only their dependent upstream branches while healthy branches finish applying and unapplied nodes remain queued.
- **Referential integrity (`409 conflict`):** nodes, gateways, and inbounds referenced by chains cannot be deleted, disabled, or switched incompatibly. Built-in alert rules cannot be deleted.
- **Enrollment & subscription rotation:** single-use join tokens (`POST /api/v1/node-join-tokens`) default to a 15-minute TTL (`1..1440` min). `POST /api/v1/subscriptions/{id}/rotate-token` defaults to `rotate_credentials: true` (atomically rotating `sub_token`, `vless_uuid`, and chain `client_uuid`s while evicting stale mirror cache entries); passing `{"rotate_credentials": false}` rotates `sub_token` only.
- **DNS provider `PATCH` partial merge:** omitted `config` keys stay unchanged, blank non-secret values clear the key, blank secret values preserve the stored secret, and non-empty secret values replace it.
- **Async jobs & SSE:** core installs (`POST /api/v1/nodes/{id}/core/install` -> `202`) and mirror provisioning (`status: "provisioning"`) run asynchronously. `GET /api/v1/events/stream` (`admin_listen` only, cookie-authenticated, with global/per-admin/per-session caps -> `429`) emits `retry: 3000`, keepalives, and events `metric_tick`, `node_status`, `alert_transition`, `mirrors.updated`, `node_tls_certs.updated`, `cluster_pending`, and `session_expired` (sent immediately before disconnecting on logout, revocation, expiry, password change/reset, TOTP toggle, session rotation, role change, or admin deletion).

---

## 3. Inbound Security Webhook Example (`pam_exec`)

```sh
#!/bin/sh
# /usr/local/sbin/waygate-pam-webhook.sh (chmod 0700, invoked by pam_exec.so)
[ "${PAM_TYPE:-}" = "open_session" ] || exit 0
TOKEN=$(tr -d '\r\n' < /etc/waygate/security-webhook.secret)
curl -fsS --max-time 3 -X POST "https://panel.example.com/api/v1/alerts/webhook/security" \
  -H "Authorization: Bearer ${TOKEN}" -H "Content-Type: application/json" \
  -d "$(printf '{"event_type":"ssh_login","host":"%s","node":"%s","username":"%s","remote_ip":"%s","severity":"warning"}' \
    "$(hostname -f)" "$(hostname -s)" "${PAM_USER:-unknown}" "${PAM_RHOST:-198.51.100.42}")" >/dev/null 2>&1 || true
```

---

## 4. Node Agent mTLS Contract (`/agent/v1/*`)

`waygate-agent` exposes an internal HTTP/JSON API over TLS 1.3 mTLS (unknown JSON fields are rejected) over the outbound reverse tunnel or, in legacy direct mode, on `:9223`. Reverse subscription mirror proxy streams run under isolated per-node and server-wide budgets separate from control-plane RPCs.

### Current Reverse-Tunnel & Core Endpoints

| Method & Path | Purpose |
| --- | --- |
| `GET /agent/v1/health` | Agent/core version, `core_type` (`none`\|`xray`\|`singbox`\|`haproxy`), `capabilities`, `installed_cores` (optional `build_tags` via `X-Waygate-Include-Build-Tags: 1`), `config_hash`, optional `detected_ipv4`/`detected_ipv6` (`X-Waygate-Include-Host-IPs: 1`), cert expiry, mirror status |
| `GET /agent/v1/metrics` | Host CPU/memory/disk/network metrics plus per-user traffic & online IPs (`X-Waygate-Traffic-Mode: cumulative` returns stateless `core_instance_id` + `user_traffic_totals`) |
| `GET /agent/v1/hostinfo` | OS, kernel, arch, CPU, RAM/swap, disks, interfaces, optional `detected_ipv4`/`detected_ipv6` (`X-Waygate-Include-Host-IPs: 1`), TCP congestion, socket counts |
| `GET /agent/v1/core/config` | Safe read of active core config (refusing symlinks), SHA-256 `config_hash`, `last_good_hash`, `active_inbounds` |
| `PUT /agent/v1/core/config` | Atomic apply (`xray`/`singbox`/`haproxy`) with `expected_hash`, pre-apply dry-run check, reload/restart, and rollback to `last-good` on failure |
| `POST /agent/v1/core/validate` | Dry-run validate candidate config in a `0600` temp file without mutating state |
| `POST /agent/v1/core/restart` | Restart or reload (`{"graceful_reload": true\|false}`) the active proxy core |
| `POST /agent/v1/core/activate` | Dynamically switch active core (`none`/`xray`/`singbox`/`haproxy`) and persist state |
| `POST /agent/v1/core/stop` | Stop the active proxy core and switch node to `none` |
| `POST /agent/v1/core/install` | Start async `xray`/`singbox` download & verified install (`202 Accepted`, `409` on conflict) |
| `POST /agent/v1/core/install/upload` | Streaming mTLS upload (`<= 64 MiB`, `X-Waygate-Core-*` headers) for `proxy_via_cp` installs |
| `GET /agent/v1/core/install/status` | Poll async core installation state (`idle`..`succeeded`/`rolled_back`/`failed`) and progress |
| `PUT /agent/v1/mirrors/sync` | Reconcile enabled HTTPS subscription mirror listeners and certs (optional `X-Waygate-Mirror-Cache-Epoch` / `X-Waygate-Mirror-Cache-Flush` headers flush stale mirror cache) |
| `POST /agent/v1/mirrors/acme-challenge` | Install (`set`) or remove (`clear`) an ephemeral in-memory TLS-ALPN-01 challenge cert |
| `POST /agent/v1/mirrors/cache/invalidate` | Evict cached stale subscription snapshots for one SHA-256 `token_hash` |
| `POST /agent/v1/tls-certs/sync` | Persist or prune node-scoped managed ACME TLS cert bundles (`tls-certs/`) |
| `POST /agent/v1/probe/upstream` | Isolated candidate gateway outbound probe via temporary core process (`ok`, `rtt_ms`, `egress_ip`) |
| `POST /agent/v1/probe/transit` | Next-hop TLS/TCP reachability and optional bounded payload-stall probe (`failure_stage`, `bytes_read`) |
| `POST /agent/v1/xray/users/sync` | Live Xray user diff via loopback `127.0.0.1:10085` (`409 core_type_mismatch` on non-`xray`) |

### Legacy Agent Endpoints

Retained only for backward compatibility with older control-plane clients; prefer the unified `/agent/v1/core/*` and `/agent/v1/tls-certs/sync` endpoints above:

| Method & Path | Replacement & Behavior |
| --- | --- |
| `PUT /agent/v1/xray/config` | Superseded by `PUT /agent/v1/core/config` (`409 core_type_mismatch` on `singbox`, `haproxy`, or `none`) |
| `POST /agent/v1/xray/restart` | Superseded by `POST /agent/v1/core/restart` (`409 core_type_mismatch` on `singbox`, `haproxy`, or `none`) |
| `POST /v1/tls-certs/sync` | Legacy alias for `POST /agent/v1/tls-certs/sync` |

See [`docs/ARCHITECTURE.md`](ARCHITECTURE.md), [`docs/DEPLOYMENT.md`](DEPLOYMENT.md), and [`docs/SECURITY_MODEL.md`](SECURITY_MODEL.md) for supervision, deployment, and security invariants.
