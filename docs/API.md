# Waygate HTTP & Agent API Reference

[`docs/openapi.yaml`](openapi.yaml) (OpenAPI 3.0.3) defines every `/api/v1/*` path, schema, status code, and security requirement. Contract tests verify live handlers against it, and `web/src/api/schema.generated.ts` is generated from it.

This page documents cross-endpoint invariants not visible in individual OpenAPI schemas, plus the internal Node Agent `/agent/v1/*` mTLS contract.

---

## 1. Listener Isolation & Common Envelopes

- **Three separate listeners:** `admin_listen` (default `127.0.0.1:8090`, `/api/v1/*` + embedded SPA), read-only `sub_listen` (default `127.0.0.1:8091`, `/<sub_prefix>/<sub_token>` and `/healthz` only), and optional `agent_tunnel_listen` (TLS 1.3 reverse tunnels and `GET`/`POST /agent/enroll`).
- **Routing:** `/api` and `/api/*` never fall back to SPA `index.html`. Unknown routes return `404` JSON; unsupported methods return `405` JSON with `Allow`.
- **Envelopes & JSON parsing:** Errors return `{"code", "error"}`; lists wrap arrays in `{"items": [...]}` (never `null`); delete and logout return `{"ok": true}`. Bodies are capped at 1 MiB (`413`), reject unknown fields and trailing tokens (`400`), use UTC RFC 3339 timestamps, and clear nullable fields on explicit `null`. Action `POST` routes with no required fields accept `{}` or an empty body.

---

## 2. Auth, RBAC, Step-Up & Rate Limits

- **Public routes:** `GET /api/v1/health`, `GET /api/v1/ready`, `POST /api/v1/auth/login`, `POST /api/v1/auth/totp`, `POST /api/v1/auth/passkeys/login/begin`, and `POST /api/v1/auth/passkeys/login/finish`. All other `/api/v1/*` routes require a valid `waygate_session` cookie (`401`), except the optional `POST /api/v1/alerts/webhook/security` (disabled by default -> `503`; authenticates with `Authorization: Bearer` or `X-Waygate-Webhook-Token`, 16 KiB cap, `Content-Type: application/json`). Passkey login routes enforce same-origin checks (`Origin`, `Sec-Fetch-Site`, `Referer`) and the Auth IP rate limit.
- **Cookies & CSRF:** `waygate_session` is `HttpOnly; SameSite=Strict; Path=/` (`Secure` follows `secure_cookies`: `auto`/`always`/`never`). Unsafe methods (`POST`, `PUT`, `PATCH`, `DELETE`) check same-origin headers (`Origin`, `Sec-Fetch-Site`, `Referer`) and constant-time `X-Waygate-CSRF` matching on authenticated routes.

### Roles (`owner` / `operator` / `viewer`)

Authenticated `/api/v1/*` routes reject missing permissions with `403 {"code":"forbidden"}`:

| Role | Allowed | Denied |
| --- | --- | --- |
| `viewer` | Read-only `GET` across cluster, nodes, chains, gateways, users, subscriptions (tokens/UUIDs masked), metrics, alerts, mirrors, IP checks, DNS providers (metadata only), settings, audit, DB status; own-account routes and SSE | All mutations, subscription preview, secret reveals, `/api/v1/admins*` |
| `operator` | All `viewer` reads, plus day-to-day CRUD/ops on nodes (probe, keygen, core install/switch/sync/restart, managed configs, DNS sync, TLS renew), join tokens, chains, gateways, users, subscriptions (links & rotation), mirrors, IP checks, alerts/mutes, `/notify/test`, subscription-page preview, and zone listing using a saved `provider_id` | `/api/v1/admins*`, global settings writes/reset, DNS provider CRUD/tests or ad-hoc zone listing, node PKI revoke, secret reveals, `raw` core configs |
| `owner` | Full access, including admin CRUD/resets, global settings writes/reset, DNS provider CRUD/tests/ad-hoc zones, node PKI revoke, secret reveals, and opt-in `raw` core configs | Deleting self, deleting the last admin, or demoting/deleting the last `owner` (`409 conflict`) |

### Step-Up Verification & Auth Mutations

Calling `POST /api/v1/auth/step-up` with current credentials — or completing `POST /api/v1/auth/passkeys/step-up/begin` and `POST /api/v1/auth/passkeys/step-up/finish` with a registered WebAuthn passkey — grants a 10-minute session grace window. Without it, protected routes return `403 {"code":"step_up_required"}`:

- **Admin accounts:** `POST`/`PATCH`/`DELETE /api/v1/admins*`, `POST /api/v1/admins/{id}/reset-password` (also accepts inline `current_password`/`totp_code`).
- **TOTP setup:** `POST /api/v1/auth/totp/setup`, `POST /api/v1/auth/totp/enable`.
- **Passkeys (WebAuthn):** `POST /api/v1/auth/passkeys/register/begin`, `POST /api/v1/auth/passkeys/register/finish`, and `DELETE /api/v1/auth/passkeys/{id}`. All authenticated passkey routes (including list and step-up) are strictly denied for personal access tokens (`403` + audit).
- **DNS providers:** `POST`/`PATCH`/`DELETE /api/v1/providers*`, `POST /api/v1/providers/test`, and `POST /api/v1/providers/zones` when passing inline `config` or omitting `provider_id`. (`POST /api/v1/providers/{id}/test` is read-only and does not require step-up.)
- **Global settings:** `PUT /api/v1/settings/telegram`, and `PUT /api/v1/settings/subscription-page` when enabling or changing `custom_template_html`.
- **Node security & secrets:** `POST /api/v1/nodes/{id}/core/install`, `POST /api/v1/nodes/{id}/pki/revoke`, `POST /api/v1/nodes/{id}/config/reveal-secrets`, `POST /api/v1/nodes/{id}/config/preview` with `reveal_secrets: true`, and opt-in `raw` core config writes (`POST /api/v1/nodes`, `PATCH /api/v1/nodes/{id}`, `PUT /api/v1/nodes/{id}/config`).

Wrong-credential behavior:

- Incorrect current password, TOTP, or passkey assertion on `/auth/step-up`, `/auth/passkeys/step-up/finish`, `/auth/change-password`, `/admins/{id}/reset-password`, or `/auth/totp/{enable,disable}` returns `400` (not `401`) so typos or cancelled/mismatched prompts do not drop active UI sessions.
- Eight consecutive failures in one session across those checks revoke the session (`401 session_revoked` + SSE disconnect); progressive cooldown starts after 3 failures, and responses report remaining attempts.
- Repeated TOTP or passkey step-up failures during `/auth/totp`, `/auth/step-up`, or `/auth/passkeys/step-up/finish` apply cross-session per-admin exponential backoff (`429` + `Retry-After`) and emit a deduplicated `critical` alert.
- Custom DNS provider and Telegram API base URLs default to official origins unless listed in `allowed_custom_api_origins`. Raw core config mode is disabled by default (`allow_unsafe_raw_config: false` -> `403 raw_config_disabled`).

### Rate Limits

Buckets group IPv6 clients by `/64` (respecting `trusted_proxies`) so guessing one account cannot lock out legitimate admins sharing a NAT:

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

Security headers, encryption at rest, and redaction details live in [`docs/SECURITY_MODEL.md`](SECURITY_MODEL.md).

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

- **Staged cluster apply:** Structural edits (nodes, chains, inbounds) persist without restarting cores. Inspect queued nodes via `GET /api/v1/cluster/pending` and push them via `POST /api/v1/cluster/apply` in exit -> relay -> entry waves.
- **Referential integrity (`409 conflict`):** Nodes, gateways, and inbounds used by chains cannot be deleted, disabled, or switched incompatibly. Built-in alert rules cannot be deleted.
- **Enrollment & subscription rotation:** Single-use join tokens (`POST /api/v1/node-join-tokens`) default to a 15-minute TTL (`1..1440` min). `POST /api/v1/subscriptions/{id}/rotate-token` defaults to `rotate_credentials: true` (rotating `sub_token`, `vless_uuid`, and chain `client_uuid`s while evicting stale mirror caches); pass `{"rotate_credentials": false}` to rotate `sub_token` only.
- **DNS provider `PATCH` merge:** Omitted `config` keys stay unchanged; blank non-secret values clear the key; blank secret values keep the stored secret; non-empty secret values replace it.
- **Async jobs & SSE:** Core installs (`202`) and mirror provisioning run asynchronously. `GET /api/v1/events/stream` (cookie-authenticated, capped globally/per-admin/per-session -> `429`) emits `retry: 3000`, keepalives, and `metric_tick`, `node_status`, `alert_transition`, `mirrors.updated`, `node_tls_certs.updated`, `cluster_pending`, and `session_expired` (sent before disconnecting on logout, revocation, expiry, password/TOTP change, role change, or admin deletion).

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

`waygate-agent` serves an internal HTTP/JSON API over TLS 1.3 mTLS (unknown JSON fields are rejected) across the outbound reverse tunnel or, in legacy direct mode, on `:9223`. Mirror proxy streams use separate budgets from control-plane RPCs.

### Current Reverse-Tunnel & Core Endpoints

| Method & Path | Purpose |
| --- | --- |
| `GET /agent/v1/health` | Agent/core version, `core_type` (`none`\|`xray`\|`singbox`\|`haproxy`), capabilities, installed cores (optional `X-Waygate-Include-Build-Tags: 1`), config hash, optional host IPs (`X-Waygate-Include-Host-IPs: 1`), cert expiry, mirror status |
| `GET /agent/v1/metrics` | Host CPU/memory/disk/network metrics plus per-user traffic & online IPs (`X-Waygate-Traffic-Mode: cumulative` returns stateless totals) |
| `GET /agent/v1/hostinfo` | OS, kernel, arch, CPU, RAM/swap, disks, interfaces, optional host IPs, TCP congestion, socket counts |
| `GET /agent/v1/core/config` | Safe read of active core config (no symlinks), config hash, `last_good_hash`, `active_inbounds` |
| `PUT /agent/v1/core/config` | Atomic apply (`xray`/`singbox`/`haproxy`) with `expected_hash`, dry-run check, reload/restart, and rollback to `last-good` on failure |
| `POST /agent/v1/core/validate` | Dry-run validate candidate config in a `0600` temp file without mutating state |
| `POST /agent/v1/core/restart` | Restart or reload (`{"graceful_reload": true\|false}`) the active proxy core |
| `POST /agent/v1/core/activate` | Switch active core (`none`/`xray`/`singbox`/`haproxy`) and persist state |
| `POST /agent/v1/core/stop` | Stop the active proxy core and switch node to `none` |
| `POST /agent/v1/core/install` | Start async `xray`/`singbox` download & verified install (`202 Accepted`, `409` on conflict) |
| `POST /agent/v1/core/install/upload` | Streaming mTLS upload (`<= 64 MiB`, `X-Waygate-Core-*` headers) for `proxy_via_cp` installs |
| `GET /agent/v1/core/install/status` | Poll async install state and progress |
| `PUT /agent/v1/mirrors/sync` | Reconcile enabled HTTPS mirror listeners and certs (optional cache flush headers) |
| `POST /agent/v1/mirrors/acme-challenge` | Install (`set`) or remove (`clear`) an ephemeral in-memory TLS-ALPN-01 challenge cert |
| `POST /agent/v1/mirrors/cache/invalidate` | Evict cached stale subscription snapshots for one SHA-256 `token_hash` |
| `POST /agent/v1/tls-certs/sync` | Persist or prune node-scoped managed ACME TLS cert bundles (`tls-certs/`) |
| `POST /agent/v1/probe/upstream` | Isolated candidate gateway probe via a temporary core process (`ok`, `rtt_ms`, `egress_ip`) |
| `POST /agent/v1/probe/transit` | Next-hop TLS/TCP reachability and optional bounded payload-stall probe |
| `POST /agent/v1/xray/users/sync` | Live Xray user diff via loopback `127.0.0.1:10085` (`409 core_type_mismatch` on non-`xray`) |

### Legacy Agent Endpoints

Kept for older control-plane clients; prefer `/agent/v1/core/*` and `/agent/v1/tls-certs/sync`:

| Method & Path | Replacement & Behavior |
| --- | --- |
| `PUT /agent/v1/xray/config` | Superseded by `PUT /agent/v1/core/config` (`409 core_type_mismatch` on non-`xray`) |
| `POST /agent/v1/xray/restart` | Superseded by `POST /agent/v1/core/restart` (`409 core_type_mismatch` on non-`xray`) |
| `POST /v1/tls-certs/sync` | Legacy alias for `POST /agent/v1/tls-certs/sync` |

See [`docs/ARCHITECTURE.md`](ARCHITECTURE.md), [`docs/DEPLOYMENT.md`](DEPLOYMENT.md), and [`docs/SECURITY_MODEL.md`](SECURITY_MODEL.md) for supervision, deployment, and security details.
