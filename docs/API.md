# Waygate HTTP & Agent API Reference

> **Single Source of Truth:** [`docs/openapi.yaml`](openapi.yaml) (OpenAPI 3.0.3) defines every `/api/v1/*` path, schema, status code, and security requirement. Go contract tests validate live handlers against it, and `web/src/api/schema.generated.ts` is generated from it.

This document covers cross-endpoint Admin API invariants not visible in individual OpenAPI schemas, plus the internal Node Agent `/agent/v1/*` mTLS contract.

---

## 1. Listener Isolation & Common Envelopes

- **Three isolated listeners:** `admin_listen` (default `127.0.0.1:8090`, `/api/v1/*` + embedded SPA), read-only `sub_listen` (default `127.0.0.1:8091`, `/<sub_prefix>/<sub_token>` and `/healthz` only), and optional `agent_tunnel_listen` (TLS 1.3 reverse tunnels and `GET`/`POST /agent/enroll` only).
- **Routing:** `/api` and `/api/*` never fall back to SPA `index.html`; unknown routes return `404` JSON and unsupported methods return `405` JSON with `Allow`.
- **Envelopes & JSON:** errors return `{"code", "error"}`; lists wrap arrays in `{"items": [...]}` (never `null`); delete/logout return `{"ok": true}`. Request bodies are capped at 1 MiB (`413`), reject unknown fields (`DisallowUnknownFields`) and trailing tokens (`400`), use UTC RFC 3339 timestamps, and clear nullable fields on explicit `null`. Action POSTs without required fields accept `{}` or an empty body.

---

## 2. Auth, RBAC, CSRF, Rate Limits & Behavioral Invariants

- **Public routes:** `GET /api/v1/health`, `GET /api/v1/ready`, `POST /api/v1/auth/login`, `POST /api/v1/auth/totp`. All other `/api/v1/*` routes require a valid `waygate_session` cookie (`401`), except optional `POST /api/v1/alerts/webhook/security` (disabled by default -> `503`; authenticates with Bearer / `X-Waygate-Webhook-Token`, 16 KiB body cap, `Content-Type: application/json`).
- **Role-based access control (`owner` / `operator` / `viewer`):** enforced fail-closed across all authenticated `/api/v1/*` routes (`403 {"code":"forbidden"}`):
  - `viewer`: read-only GETs across cluster, nodes, chains, gateways, users, subscriptions, metrics, alerts, settings, and audit; `GET /api/v1/subscriptions*` and `GET /api/v1/users/{id}` mask `sub_token`, `sub_url`, `mirror_urls`, `vless_uuid`, and chain `client_uuid`; `GET /api/v1/subscriptions/{id}/subscription`, all mutations, secret reveals, and `/api/v1/admins*` are denied.
  - `operator`: day-to-day operations across nodes, chains, gateways, users, subscriptions, mirrors, DNS sync, and alerts/mutes; cannot access `/api/v1/admins*`, destructive global settings mutations, provider CRUD, secret reveals, or `raw` core config mutations.
  - `owner`: full cluster access including admin CRUD (`GET`/`POST /api/v1/admins`, `PATCH`/`DELETE /api/v1/admins/{id}`, `POST /api/v1/admins/{id}/reset-password`), global settings, secret reveals, and opt-in `raw` core configs. Demoting or deleting the last remaining `owner` is rejected atomically with `409 conflict`.
- **Cookies & CSRF:** `waygate_session` is `HttpOnly; SameSite=Strict; Path=/` (`Secure` per `secure_cookies`: `auto`/`always`/`never`). All unsafe methods (`POST`/`PUT`/`PATCH`/`DELETE`) enforce same-origin checks (`Origin`, `Sec-Fetch-Site`, `Referer`) and constant-time `X-Waygate-CSRF` header matching on authenticated routes.
- **Rate limits & headers:** auth IP limits (20/min with IPv6 `/64` bucketing), per-username exponential login backoff (after 5 failures, 5s..5m), per-admin step-up limits (10/min), per-admin `/nodes/probe-agent` limits (15/min), per-admin `/notify/test` limits (5/min), and security webhook limits are isolated so brute force against one account cannot lock out legitimate admins on shared NAT (`429` + `Retry-After`); Argon2id concurrency saturation returns `503 service_busy`. Responses set `X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY`, `Referrer-Policy: no-referrer`, `Permissions-Policy: camera=(), microphone=(), geolocation=()`, `Cross-Origin-Opener-Policy: same-origin`, `Strict-Transport-Security` over HTTPS/trusted proxy, and `Cache-Control: no-store` on `/api/*`. Encrypted columns (`*_enc`), hashes, and secrets are never returned or logged, and error/audit diagnostics are redacted via `internal/redact`.
- **Staged cluster apply:** structural changes (nodes, chains, inbounds) validate and persist without silently restarting proxy cores. Inspect affected enabled nodes via `GET /api/v1/cluster/pending` and apply via `POST /api/v1/cluster/apply` in wave-parallel reverse topological order (`exit -> relay -> entry`, concurrent within independent DAG waves); failed downstream hops skip only their dependent upstream branches while independent healthy branches continue applying and unapplied nodes remain queued.
- **Referential integrity (`409 conflict`):** referenced nodes, gateways, and inbounds cannot be deleted, disabled, or switched incompatibly while used by chains; self-delete, deleting/demoting the last `owner`, deleting the last admin, and deleting built-in alert rules are rejected.
- **Auth mutation & step-up UX:** wrong current password or TOTP code on `/auth/change-password`, `/auth/step-up`, `/admins/{id}/reset-password`, and `/auth/totp/{enable,disable}` returns `400` (not `401`) so typos do not drop active UI sessions; 5 consecutive failures in a session revoke that session (`401 session_revoked` + SSE disconnect), and repeated TOTP failures apply cross-session per-admin exponential backoff (`429` + `Retry-After`) and emit a deduplicated `critical` alert via Telegram & SSE. Sensitive operations (`POST`/`PATCH`/`DELETE /api/v1/admins*`, `POST /api/v1/admins/{id}/reset-password`, `POST /api/v1/auth/totp/{setup,enable}`, `POST`/`PATCH`/`DELETE /api/v1/providers*`, `PUT /api/v1/settings/telegram`, `POST /api/v1/nodes/{id}/core/install`, `PUT /api/v1/settings/subscription-page` when enabling or changing `custom_template_enabled` / `custom_template_html`, `POST /api/v1/nodes/{id}/pki/revoke`, `POST /api/v1/nodes/{id}/config/reveal-secrets`, `POST /api/v1/nodes/{id}/config/preview` with `reveal_secrets: true`, and opt-in `raw` core config mutations) require recent step-up verification (`POST /api/v1/auth/step-up`, 10-minute session grace window) and return `403 {"code":"step_up_required"}` otherwise. Custom provider/Telegram API base URLs default strictly to official origins unless explicitly allowlisted via `allowed_custom_api_origins`, and `provider.test` / `provider.zones.list` are audit-logged. Raw core config mode is disabled by default (`allow_unsafe_raw_config: false` -> `403 raw_config_disabled`).
- **Node enrollment & subscription rotation:** single-use join tokens (`POST /api/v1/node-join-tokens`) default to a 15-minute TTL (`1..1440` min). `POST /api/v1/subscriptions/{id}/rotate-token` defaults to `rotate_credentials: true` (atomically rotating `sub_token`, `vless_uuid`, and chain `client_uuid`s while evicting stale mirror cache entries); passing `{"rotate_credentials": false}` rotates `sub_token` only.
- **Provider `PATCH` partial merge:** omitted `config` keys stay unchanged; blank non-secret values clear the key; blank secret values preserve the stored encrypted secret; non-empty secret values replace it.
- **Async jobs & SSE:** core installs (`POST /nodes/{id}/core/install` -> `202`) and mirror provisioning (`status: "provisioning"`) run asynchronously. `GET /api/v1/events/stream` (`admin_listen` only, cookie-authenticated, bound to `(admin_id, session_id, expires_at)` with global/per-admin/per-session caps `429`) emits `retry: 3000`, keepalive comments, and events `metric_tick`, `node_status`, `alert_transition`, `mirrors.updated`, `node_tls_certs.updated`, `cluster_pending`, and `session_expired` (immediately before disconnecting a stream on logout, session revocation, session expiry, password change/reset, TOTP enable/disable, session rotation, role change, or admin deletion).

---

## 3. Inbound Security Webhook Example (`pam_exec`)

```sh
#!/bin/sh
# /usr/local/sbin/waygate-pam-webhook.sh (chmod 0700, invoked by pam_exec.so)
[ "${PAM_TYPE:-}" = "open_session" ] || exit 0
TOKEN=$(tr -d '\r\n' < /etc/waygate/security-webhook.secret)
curl -fsS --max-time 3 -X POST "https://waygate.example.com/api/v1/alerts/webhook/security" \
  -H "Authorization: Bearer ${TOKEN}" -H "Content-Type: application/json" \
  -d "$(printf '{"event_type":"ssh_login","host":"%s","node":"%s","username":"%s","remote_ip":"%s","severity":"warning"}' \
    "$(hostname -f)" "$(hostname -s)" "${PAM_USER:-unknown}" "${PAM_RHOST:-198.51.100.42}")" >/dev/null 2>&1 || true
```

---

## 4. Node Agent mTLS Contract (`/agent/v1/*`)

`waygate-agent` serves an internal HTTP/JSON API (`internal/agent/server.go`, `internal/proto`) over TLS 1.3 mTLS (`RequireAndVerifyClientCert`, `DisallowUnknownFields`) via reverse-tunnel `yamux` streams or direct `:9223`. Reverse subscription mirror proxy streams (`SubProxy`) run under isolated per-node and server-wide stream budgets separate from `/agent/v1/*` control-plane RPCs:

| Method & Path | Purpose |
| --- | --- |
| `GET /agent/v1/health` | Agent/core version, `core_type` (`none`\|`xray`\|`singbox`\|`haproxy`), `capabilities`, `installed_cores` (optional `build_tags` via `X-Waygate-Include-Build-Tags: 1`), `config_hash`, (optional `detected_ipv4`/`detected_ipv6` via `X-Waygate-Include-Host-IPs: 1`), cert expiry, mirror status |
| `GET /agent/v1/metrics` | `/proc` & `/sys` host metrics plus per-user traffic & online IPs (`X-Waygate-Traffic-Mode: cumulative` returns stateless `core_instance_id` + `user_traffic_totals`) |
| `GET /agent/v1/hostinfo` | OS, kernel, arch, CPU, RAM/swap, disks, interfaces, (optional `detected_ipv4`/`detected_ipv6` via `X-Waygate-Include-Host-IPs: 1`), TCP congestion, socket counts |
| `GET /agent/v1/core/config` | Safe read of active core config (refusing symlinks), SHA-256 `config_hash`, `last_good_hash`, `active_inbounds` |
| `PUT /agent/v1/core/config` | Atomic apply (`xray`/`singbox`/`haproxy`) with `expected_hash`, pre-apply dry-run check, reload/restart, and rollback to `last-good` on failure |
| `POST /agent/v1/core/validate` | Dry-run validate candidate config in a `0600` temp file without mutating state |
| `POST /agent/v1/core/restart` | Restart or reload (`{"graceful_reload": true\|false}`) the active proxy core |
| `POST /agent/v1/core/activate` | Dynamically switch active core (`none`/`xray`/`singbox`/`haproxy`) and persist state |
| `POST /agent/v1/core/stop` | Stop the active proxy core and switch node to `none` |
| `POST /agent/v1/core/install` | Start async `xray`/`singbox` download & verified install (`202 Accepted`, `409` on conflict) |
| `POST /agent/v1/core/install/upload` | Streaming mTLS upload (`<= 64 MiB`, `X-Waygate-Core-*` headers) for `proxy_via_cp` installs |
| `GET /agent/v1/core/install/status` | Poll async core installation state (`idle`..`succeeded`/`rolled_back`/`failed`) and progress |
| `PUT /agent/v1/mirrors/sync` | Reconcile enabled HTTPS subscription mirror listeners and certs on the agent (optional `X-Waygate-Mirror-Cache-Epoch` / `X-Waygate-Mirror-Cache-Flush` headers flush stale mirror cache on reconnect or epoch advance) |
| `POST /agent/v1/mirrors/acme-challenge` | Install (`set`) or remove (`clear`) an ephemeral in-memory TLS-ALPN-01 challenge cert |
| `POST /agent/v1/mirrors/cache/invalidate` | Evict cached stale subscription snapshots for one SHA-256 `token_hash` |
| `POST /agent/v1/tls-certs/sync` | Persist/prune node-scoped managed ACME TLS cert bundles (`tls-certs/`); legacy alias: `POST /v1/tls-certs/sync` |
| `POST /agent/v1/probe/upstream` | Isolated candidate gateway outbound probe via temporary core process (`ok`, `rtt_ms`, `egress_ip`) |
| `POST /agent/v1/probe/transit` | Next-hop TLS/TCP reachability and optional bounded payload-stall probe (`failure_stage`, `bytes_read`) |
| `PUT /agent/v1/xray/config` | Legacy Xray config apply (`409 core_type_mismatch` on `singbox`, `haproxy`, or `none`) |
| `POST /agent/v1/xray/users/sync` | Live Xray user diff via loopback `h2c` gRPC `HandlerService` (`127.0.0.1:10085`; `409 core_type_mismatch` on non-`xray`) |
| `POST /agent/v1/xray/restart` | Legacy Xray restart (`409 core_type_mismatch` on `singbox`, `haproxy`, or `none`) |

See [`docs/ARCHITECTURE.md`](ARCHITECTURE.md), [`docs/DEPLOYMENT.md`](DEPLOYMENT.md), and [`docs/SECURITY_MODEL.md`](SECURITY_MODEL.md) for supervision, deployment, and security invariants.
