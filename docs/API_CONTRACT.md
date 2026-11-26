# Waygate Admin REST API Contract (`/api/v1/*`)

This document is the frozen HTTP/JSON contract between `waygated` (`internal/server`) and the embedded TypeScript Web UI (`web/`).

The Admin/UI listener binds **exclusively** to loopback (`127.0.0.0/8`, `::1`) or private/overlay RFC 1918 / ULA (`fc00::/7`) addresses (default `127.0.0.1:8090`). It is physically separated from the read-only Subscription listener (`127.0.0.1:8091`).

---

## 1. Common Conventions & Security

### Envelopes
- **Errors (all 4xx/5xx `/api/*` responses):**
  ```json
  {"code": "bad_request", "error": "human-readable message"}
  ```
- **List responses:** always wrap arrays in `{"items": [...]}` (empty lists serialize as `[]`, never `null`).
- **Delete / Logout responses:** `200 OK` with `{"ok": true}`.
- **Unknown `/api/*` paths:** always return `404 Not Found` JSON (`{"code":"not_found","error":"endpoint not found"}`), never SPA `index.html`.
- **Unsupported HTTP methods on known `/api/*` paths:** return `405 Method Not Allowed` JSON with an `Allow` header.

### Strict JSON Parsing
- Request bodies are bounded to **1 MiB** (`413 payload_too_large`).
- Decoding enforces `DisallowUnknownFields` and rejects trailing tokens (`400 bad_request`).
- Timestamps use UTC RFC 3339 strings.

### Authentication, Cookies, CSRF, and Rate Limiting
- **Session cookie:** `waygate_session` (`HttpOnly; SameSite=Strict; Path=/`). The `Secure` attribute follows `secure_cookies` (`auto` | `always` | `never`, default `auto`, where `auto` sets `Secure` on direct TLS or when `trust_proxy_client` (`WAYGATE_TRUST_PROXY_CLIENT`, default `false`) is enabled from a loopback peer with rightmost `X-Forwarded-Proto: https`). SQLite stores only `SHA-256(token)` hex.
- **CSRF cookie:** `waygate_csrf` (`SameSite=Strict; Path=/`, non-HttpOnly) set on login, `GET /api/v1/auth/me`, TOTP enable/disable session rotation, and password change session rotation. The same `csrf_token` is also returned in JSON.
- **CSRF enforcement on ALL unsafe methods (`POST`, `PUT`, `PATCH`, `DELETE`):**
  - Fails closed (`403 csrf_failed`) on cross-site `Origin`, `Origin: null`, non-`same-origin` `Sec-Fetch-Site`, or cross-site `Referer`.
  - All authenticated unsafe routes additionally require header `X-Waygate-CSRF` constant-time matching the session's `csrf_token`.
  - JSON auth POST endpoints (`login`, `totp`, `totp/enable`, `totp/disable`, `change-password`) strictly require `Content-Type: application/json` (`415 unsupported_media_type` on missing or non-JSON media types).
- **Rate limiting & auth concurrency:** `POST /api/v1/auth/login`, `POST /api/v1/auth/totp`, `POST /api/v1/auth/totp/enable`, `POST /api/v1/auth/totp/disable`, `POST /api/v1/auth/change-password`, `POST /api/v1/notify/test`, and `POST /api/v1/system/backup` enforce a bounded in-memory sliding-window rate limit keyed by client IP (IPv6 bucketed to `/64`; when `trust_proxy_client` is `true` from loopback, preferring `X-Real-IP` over rightmost `X-Forwarded-For`) returning `429 rate_limited` + `Retry-After`. Password hashing/verification (Argon2id) is guarded by a bounded concurrency semaphore returning `503 service_busy` + `Retry-After: 2` (`{"code":"service_busy","error":"authentication service busy, please retry"}`) when saturated.
- **Security headers:** all responses include `X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY`, `Referrer-Policy: no-referrer`; all `/api/*` responses include `Cache-Control: no-store`.
- **Secret isolation:** `password_hash`, `*_enc` (`totp_secret_enc`, `reality_private_key_enc`, `config_enc`), and plaintext provider secrets are **never** returned in API responses or recorded in `audit_log`.

### Public vs. Authenticated Endpoints
- **Public (no session required):** `GET /api/v1/health`, `POST /api/v1/auth/login`, `POST /api/v1/auth/totp`.
- **Authenticated:** every other `/api/v1/*` route returns `401 unauthorized` without a valid unexpired session cookie.

---

## 2. Health & Authentication

### `GET /api/v1/health` *(public)*
Response `200`:
```json
{"status": "ok", "version": "dev", "commit": "none", "web_embedded": true}
```

### `POST /api/v1/auth/login` *(public; Same-Origin + Rate Limited)*
Request:
```json
{"username": "admin", "password": "..."}
```
Response `200` (TOTP disabled — sets `waygate_session` and `waygate_csrf` cookies):
```json
{
  "authenticated": true,
  "totp_required": false,
  "admin": {"id": 1, "username": "admin", "totp_enabled": false},
  "csrf_token": "..."
}
```
Response `200` (TOTP enabled — issues 5-minute single-use `challenge_token`, **no** session cookie):
```json
{
  "authenticated": false,
  "totp_required": true,
  "challenge_token": "..."
}
```
Errors: `401 invalid_credentials`, `403 csrf_failed`, `415 unsupported_media_type`, `429 rate_limited`, `503 service_busy` (`Retry-After: 2`).

### `POST /api/v1/auth/totp` *(public; Same-Origin + Rate Limited)*
Request (`code` accepts either a live 6-digit RFC 6238 TOTP code or a single-use `XXXX-XXXX-XXXX-XXXX` recovery code; legacy `XXXX-XXXX` codes remain supported):
```json
{"challenge_token": "...", "code": "123456"}
```
Response `200` (sets `waygate_session` and `waygate_csrf` cookies):
```json
{
  "authenticated": true,
  "totp_required": false,
  "admin": {"id": 1, "username": "admin", "totp_enabled": true},
  "csrf_token": "..."
}
```
Errors: `401 invalid_challenge`, `401 invalid_totp`, `401 totp_replayed`, `403 csrf_failed`, `415 unsupported_media_type`, `429 rate_limited`, `503 service_busy` (`Retry-After: 2`).

### `POST /api/v1/auth/logout` *(auth + CSRF)*
Request: `{}` or empty body.  
Response `200`: `{"ok": true}` (clears session and CSRF cookies).

### `GET /api/v1/auth/me` *(auth)*
Response `200` (refreshes `waygate_csrf` cookie):
```json
{
  "admin": {"id": 1, "username": "admin", "totp_enabled": false},
  "csrf_token": "..."
}
```

### `POST /api/v1/auth/totp/setup` *(auth + CSRF)*
Request: `{}` or empty body.  
Response `200` (`qr_svg` is included when the server QR renderer is available and omitted otherwise):
```json
{
  "secret": "BASE32SECRET",
  "otpauth_uri": "otpauth://totp/Waygate:admin?secret=BASE32SECRET&issuer=Waygate&algorithm=SHA1&digits=6&period=30",
  "qr_svg": "<svg ...>...</svg>"
}
```
Errors: `409 conflict` if TOTP is already enabled.

### `POST /api/v1/auth/totp/enable` *(auth + CSRF + Rate Limited)*
Request (`Content-Type: application/json`):
```json
{"code": "123456"}
```
Response `200` (returns 8 one-time recovery codes **once**, revokes all prior sessions for the admin, and rotates `waygate_session` + `waygate_csrf` cookies):
```json
{
  "totp_enabled": true,
  "recovery_codes": ["ABCD-EFGH-IJKL-MNOP", "..."],
  "csrf_token": "..."
}
```
Errors: `400 invalid_totp`, `400 totp_not_setup`, `409 conflict`, `415 unsupported_media_type`, `429 rate_limited`, `503 service_busy` (`Retry-After: 2`) (returns `400`, not `401`, on a wrong code so the UI stays signed in).

### `POST /api/v1/auth/totp/disable` *(auth + CSRF + Rate Limited)*
Request (`Content-Type: application/json`; requires current password **and** a valid TOTP or recovery code):
```json
{"password": "...", "code": "123456"}
```
Response `200` (revokes all prior sessions for the admin and rotates `waygate_session` + `waygate_csrf` cookies):
```json
{
  "totp_enabled": false,
  "csrf_token": "..."
}
```
Errors: `400 invalid_credentials`, `400 invalid_totp`, `400 totp_replayed`, `409 conflict`, `415 unsupported_media_type`, `429 rate_limited`, `503 service_busy` (`Retry-After: 2`).

### `GET /api/v1/auth/sessions` *(auth)*
Lists active (unexpired) sessions belonging to the authenticated admin, ordered by most recently seen. Never exposes `token_hash` or `csrf_token`.
Response `200`:
```json
{
  "items": [
    {
      "id": 1,
      "current": true,
      "user_agent": "Mozilla/5.0 ...",
      "created_at": "2026-01-01T00:00:00Z",
      "last_seen_at": "2026-01-01T00:05:00Z",
      "expires_at": "2026-01-02T00:00:00Z"
    }
  ]
}
```

### `POST /api/v1/auth/sessions/revoke-others` *(auth + CSRF)*
Revokes all active sessions for the authenticated admin except the caller's current session.
Request: `{}` or empty body.  
Response `200`:
```json
{"revoked": 2}
```

### `DELETE /api/v1/auth/sessions/{id}` *(auth + CSRF)*
Revokes a single session owned by the authenticated admin. If `{id}` matches the caller's current session, `waygate_session` and `waygate_csrf` cookies are cleared immediately.
Response `200`: `{"ok": true}`  
Errors: `400 bad_request`, `403 csrf_failed`, `404 not_found` (when the session does not exist or belongs to a different admin).

### `POST /api/v1/auth/change-password` *(auth + CSRF + Rate Limited)*
Verifies `current_password` (and `totp_code` when TOTP 2FA is enabled), validates `new_password` strength (>= 12 chars), updates the Argon2id hash, revokes all prior sessions and pending TOTP challenges for the admin, and rotates `waygate_session` + `waygate_csrf` cookies.
Request (`Content-Type: application/json`):
```json
{"current_password": "...", "new_password": "...", "totp_code": "123456"}
```
Response `200`:
```json
{"ok": true, "csrf_token": "..."}
```
Errors: `400 weak_password`, `400 invalid_credentials`, `400 invalid_totp`, `400 totp_replayed`, `415 unsupported_media_type`, `429 rate_limited`, `503 service_busy` (`Retry-After: 2`), `503 service_unavailable` (returns `400`, not `401`, on wrong password/TOTP so the active UI session does not get logged out on a typo).

---

## 3. Cluster Nodes

### `NodeDTO`
```json
{
  "id": 1,
  "name": "exit-1",
  "role": "exit",
  "agent_addr": "10.250.0.1:9223",
  "public_ipv4": "198.51.100.10",
  "public_ipv6": "2001:db8::10",
  "reality_mode": "self_steal",
  "reality_sni": "exit.example.com",
  "reality_dest": "",
  "cover_tls_port": 9443,
  "exit_sni_mux": true,
  "direct_port": 8443,
  "transit_port": 8444,
  "relay_slot_ports": {},
  "reality_public_key": "...",
  "reality_short_id": "a1b2c3d4",
  "host_label_base": "Exit",
  "client_transport": "xhttp",
  "target_exit_node_id": null,
  "enabled": true,
  "last_seen_at": null,
  "last_xray_version": "",
  "last_config_hash": "",
  "last_error": "",
  "created_at": "2026-01-01T00:00:00Z",
  "updated_at": "2026-01-01T00:00:00Z"
}
```
`reality_private_key_enc` is **never** exposed.

- `GET /api/v1/nodes?role=exit|relay&enabled=true|false` -> `200 {"items": [NodeDTO]}`
- `POST /api/v1/nodes` -> `201 NodeDTO`
  - Request fields: `name`, `role` (`exit`|`relay`), `agent_addr` (canonical literal loopback `127.0.0.0/8`/`::1` or RFC 1918/ULA `fc00::/7` `ip:port` without scheme), optional `public_ipv4`, `public_ipv6`, `reality_mode` (`self_steal`|`external`), `reality_sni`, `reality_dest` (validated fail-closed via `xray.ValidateExternalDestWithResolver` when `external`), `cover_tls_port`, `exit_sni_mux`, `direct_port`, `transit_port`, `relay_slot_ports` (`Record<string, number>`), `reality_private_key` (encrypted at rest, never returned), `reality_public_key`, `reality_short_id`, `host_label_base`, `client_transport` (`xhttp` default | `vision`), `target_exit_node_id` (nullable positive integer; allowed only for `relay` nodes, must reference an existing `exit` node, cannot reference self), `enabled`.
- `PATCH /api/v1/nodes/{id}` -> `200 NodeDTO` (partial update of any fields above; `"target_exit_node_id": null` clears an explicit relay exit binding back to automatic selection; changing a relay's `role` to `exit` requires clearing `target_exit_node_id` to `null` or fails closed with `400`).
- `DELETE /api/v1/nodes/{id}` -> `200 {"ok": true}`
- `POST /api/v1/nodes/reality-keygen` *(auth + CSRF)* -> `200 {"private_key": "...", "public_key": "...", "short_id": "..."}` (`Cache-Control: no-store`; accepts `{}` or empty body; generates a fresh X25519 keypair + 8-byte hex `short_id` and records audit `node.reality_keygen` with only `public_key` and `short_id`, never logging `private_key`).
- `POST /api/v1/nodes/{id}/sync` -> `200 {"ok": true, "node_id": 1, "config_hash": "..."}` (`503` if runtime `NodeController` is nil)
- `POST /api/v1/nodes/{id}/restart` -> `200 {"ok": true, "node_id": 1, "xray_version": "..."}` (`503` if runtime `NodeController` is nil)

---

## 4. Users & Subscriptions

### `UserDTO`
```json
{
  "id": 1,
  "username": "alice",
  "vless_uuid": "11111111-2222-4333-8444-555555555555",
  "sub_token": "...",
  "sub_url": "https://sub.example.com/sub/...",
  "status": "active",
  "traffic_limit_bytes": 107374182400,
  "traffic_used_bytes": 0,
  "traffic_reset_strategy": "month",
  "last_reset_at": null,
  "expire_at": "2027-01-01T00:00:00Z",
  "assigned_slot": 0,
  "allow_direct": true,
  "note": "",
  "created_at": "2026-01-01T00:00:00Z",
  "updated_at": "2026-01-01T00:00:00Z"
}
```

- `GET /api/v1/users?status=active|disabled|expired|limited&slot=<n>` -> `200 {"items": [UserDTO]}`
- `POST /api/v1/users` -> `201 UserDTO`
  - Request: `{username, status?, traffic_limit_bytes?, traffic_reset_strategy?, expire_at?, assigned_slot?, allow_direct?, note?}` (`vless_uuid` and `sub_token` are generated server-side).
- `PATCH /api/v1/users/{id}` -> `200 UserDTO`
  - Request: partial update of the fields above plus `reset_traffic?: bool` (`expire_at: null` clears expiry). Updating `traffic_limit_bytes`, `expire_at`, or `reset_traffic` on a non-disabled user synchronously re-evaluates effective status (`active` | `expired` | `limited`) and triggers live Xray user sync whenever active membership, slot, UUID, or `allow_direct` changes.
- `POST /api/v1/users/{id}/rotate-token` -> `200 UserDTO` (regenerates `sub_token` independently of `vless_uuid`).
- `DELETE /api/v1/users/{id}` -> `200 {"ok": true}`
- `GET /api/v1/users/{id}/subscription` -> `200`:
  ```json
  {
    "sub_url": "https://sub.example.com/sub/...",
    "formats": {
      "vless": "https://sub.example.com/sub/...?format=vless",
      "singbox": "https://sub.example.com/sub/...?format=singbox",
      "clash": "https://sub.example.com/sub/...?format=clash",
      "html": "https://sub.example.com/sub/...?format=html"
    },
    "qr_svg": "<svg ...>...</svg>"
  }
  ```

---

## 5. Metrics & Alerts

- `GET /api/v1/metrics/summary` -> `200`:
  ```json
  {
    "nodes": [
      {
        "node_id": 1,
        "name": "exit-1",
        "role": "exit",
        "enabled": true,
        "xray_up": true,
        "active_users": 5,
        "cpu_pct": 12.5,
        "mem_used_bytes": 536870912,
        "mem_total_bytes": 2147483648,
        "net_rx_bps": 100000,
        "net_tx_bps": 200000,
        "disk_used_pct": 25.0,
        "load1": 0.4,
        "last_seen_at": "2026-01-01T00:00:00Z",
        "last_xray_version": "25.1.1",
        "last_error": ""
      }
    ],
    "active_alerts_count": 0,
    "total_users": 10,
    "active_users": 8
  }
  ```
- `GET /api/v1/metrics/timeseries?node_id=<id>&range=1h|6h|24h|7d` -> `200`:
  ```json
  {
    "node_id": 1,
    "range": "1h",
    "points": [
      {
        "ts": 1700000000,
        "cpu_pct": 12.5,
        "mem_used_bytes": 536870912,
        "mem_total_bytes": 2147483648,
        "net_rx_bps": 100000,
        "net_tx_bps": 200000,
        "disk_used_pct": 25.0,
        "load1": 0.4,
        "xray_up_ratio": 1.0,
        "active_users": 5
      }
    ]
  }
  ```
- `GET /api/v1/alerts/rules` -> `200 {"items": [AlertRuleDTO]}`
- `POST /api/v1/alerts/rules` -> `201 AlertRuleDTO`
  - Request: `{name, metric, operator, threshold, duration_sec?, severity?, enabled?, muted_until?}`
  - Supported `metric` values: `cpu_pct`, `mem_used_pct`, `net_rx_bps`, `net_tx_bps`, `disk_used_pct`, `load1`, `node_down`, `xray_down`, `transit_down`, `ip_unhealthy`, `cert_expiry_days`.
- `PATCH /api/v1/alerts/rules/{id}` -> `200 AlertRuleDTO` (`muted_until: null` clears mute)
- `DELETE /api/v1/alerts/rules/{id}` -> `200 {"ok": true}`
- `GET /api/v1/alerts/events?state=firing|resolved&limit=` -> `200 {"items": [AlertEventDTO]}`
  - `AlertEventDTO`: `{id, rule_id, rule_name, node_id, node_name, state, severity, value, message, fired_at, resolved_at}`

---

## 6. Egress Slots & Upstreams

- `GET /api/v1/slots` -> `200 {"items": [SlotDTO]}`
  - `SlotDTO`: `{slot, mode, active_upstream_id, transit_uuid, label, updated_at, upstreams: [UpstreamDTO], history: [UpstreamHistoryDTO]}`
  - `UpstreamDTO`: `{id, slot, name, protocol, summary, last_probe_ok, last_probe_rtt_ms, last_probe_egress_ip, last_probe_at, last_probe_error, created_at}` (`config_enc` is **never** returned!)
  - `UpstreamHistoryDTO`: `{id, slot, upstream_id, mode, applied_by, applied_at}`
- `POST /api/v1/slots/{slot}/upstreams` (`slot >= 1`) -> `201 UpstreamDTO`
  - Request: `{name?, raw_config}` (proxy URI or WireGuard INI config, validated fail-closed and encrypted at rest).
- `DELETE /api/v1/slots/{slot}/upstreams/{id}` -> `200 {"ok": true}` (`409 conflict` if upstream is currently active).
- `POST /api/v1/slots/{slot}/upstreams/{id}/probe` -> `200 {"ok": bool, "rtt_ms": int, "egress_ip": "...", "error": "...", "probed_at": "..."}`
  - Request: `{probe_url?}` or empty body (`503` if runtime `UpstreamService` is nil).
- `POST /api/v1/slots/{slot}/apply` (`slot >= 1`) -> `200 SlotDTO`
  - Request: `{mode?, upstream_id?, run_probe?, probe_url?, label?}` (defaults `mode` to `"upstream"` when `upstream_id` is provided; supports `"direct"` and `"blackhole"`). When `label` is provided, it is validated up to **64 Unicode runes** (excluding control characters) and applied atomically with the slot transition (automatically rolled back on reconcile failure).
- `POST /api/v1/slots/{slot}/rollback` (`slot >= 1`) -> `200 SlotDTO`
  - Request: `{}` or empty body.

---

## 7. IP Health, Providers & IP Rotations

- `GET /api/v1/ip/checks?node_id=&limit=` -> `200 {"items": [IPCheckDTO]}`
  - `IPCheckDTO`: `{id, node_id, node_name, ip, family, port, ok, rtt_ms, detail, checked_at}`
- `POST /api/v1/ip/checks/run` -> `200 {"items": [IPCheckDTO]}`
  - Request: `{node_id?}` or empty body (`node_id` omitted or `0` checks all enabled nodes; `503` if runtime `IPService` is nil).
- `GET /api/v1/providers` -> `200 {"items": [ProviderDTO]}`
  - `ProviderDTO`: `{id, name, kind, configured_keys, created_at, updated_at}` (exposes **only** key names, never secret values or `config_enc`).
- `POST /api/v1/providers` -> `201 ProviderDTO`
  - Request: `{name, kind, config}` (`kind` in `manual|hetzner|sprintbox|cloudflare`, `config` is `Record<string, string>` encrypted at rest).
- `DELETE /api/v1/providers/{id}` -> `200 {"ok": true}`
- `GET /api/v1/ip/rotations?node_id=&limit=` -> `200 {"items": [IPRotationDTO]}`
  - `IPRotationDTO`: `{id, node_id, node_name, provider_id, state, old_ipv4, new_ipv4, old_ipv6, new_ipv6, plan, rollback, error, created_at, updated_at}`
- `POST /api/v1/ip/rotations/plan` -> `201 IPRotationDTO`
  - Request: `{node_id, provider_id?, dns_provider_id?, new_ipv4?, new_ipv6?, allocate_ipv4?, allocate_ipv6?, domain?}` (`503` if runtime `IPService` is nil).
  - Validation (fail-closed): requires at least one of `new_ipv4`, `new_ipv6`, `allocate_ipv4`, `allocate_ipv6`; `new_ipv4` is mutually exclusive with `allocate_ipv4` (and likewise for IPv6); `allocate_ipv4`/`allocate_ipv6` require a cloud IP allocation `provider_id` (`hetzner`|`sprintbox`); `dns_provider_id`, when provided, must be `> 0` and reference an existing `cloudflare` provider.
- `POST /api/v1/ip/rotations/{id}/gate` -> `200 IPRotationDTO`
- `POST /api/v1/ip/rotations/{id}/cutover` -> `200 IPRotationDTO`
- `POST /api/v1/ip/rotations/{id}/verify` -> `200 IPRotationDTO`
- `POST /api/v1/ip/rotations/{id}/rollback` -> `200 IPRotationDTO`

---

## 8. Audit Log

- `GET /api/v1/audit?actor=&action=&target_kind=&target_id=&limit=&offset=` -> `200 {"items": [AuditDTO]}`
  - `AuditDTO`: `{id, actor, action, target_kind, target_id, meta, created_at}`

---

## 9. Operational Actions (Notifications & Backups)

### `POST /api/v1/notify/test` *(auth + CSRF + Rate Limited)*
Sends a test notification through the configured Telegram notifier.
Request: `{}` or empty body.  
Response `200` (records audit `notify.test`):
```json
{"ok": true, "sent_to": 1}
```
Errors: `400 bad_request`, `403 csrf_failed`, `429 rate_limited` (`Retry-After`), `502 bad_gateway` (`"failed to deliver telegram test notification"`, records sanitized audit `notify.test.failed` without leaking any bot token), `503 service_unavailable` (`"telegram notifications are not enabled"` when Telegram notifications are not configured).

### `POST /api/v1/system/backup` *(auth + CSRF + Rate Limited)*
Creates a consistent SQLite snapshot atomically via `VACUUM INTO` inside an isolated `0700` temporary staging directory (`0600` regular file, symlinks refused, temporary directory always removed after streaming) and streams the binary database download.
Request: `{}` or empty body (does not require `Content-Type: application/json`).  
Response `200` (records audit `system.backup` with `bytes`):
- Headers: `Content-Type: application/octet-stream`, `Content-Disposition: attachment; filename="waygate-backup.db"`, `Cache-Control: no-store`, `X-Content-Type-Options: nosniff`, `Content-Length: <bytes>`
- Body: raw SQLite 3 database file (`SQLite format 3\0...`)

Errors: `400 bad_request`, `403 csrf_failed`, `429 rate_limited` (`Retry-After`), `500 internal_error`.

---

## 10. Embedded SPA Serving

- All non-`/api/*` `GET`/`HEAD` requests serve static assets from `web.DistFS()` (`go:embed`) with strict CSP headers (`default-src 'self'`, `img-src 'self' data:`, `frame-ancestors 'none'`) applied to **all** SPA handler responses (HTML, static assets, and error responses).
- Client-side navigation routes (paths without a static file extension and outside `/assets/`) fall back to `index.html`.
- Missing static asset paths (`/assets/*` or files with extensions) return `404 Not Found`.
- Any `/api` or `/api/*` request **never** falls back to `index.html`.
