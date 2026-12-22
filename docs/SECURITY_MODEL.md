# Waygate Security Model & Invariants

Technical reference for Waygate's threat boundaries, authentication controls, mTLS lifecycle, encryption at rest, and outbound safety guards. For vulnerability reporting, see [`SECURITY.md`](../SECURITY.md).

---

## 1. Listener Isolation & HTTP Security Headers

`waygated` physically separates administrative, subscription, and node-tunnel surfaces (see the default listen addresses table in [`docs/DEPLOYMENT.md`](DEPLOYMENT.md#default-listen-addresses--ports)):

- **Admin/UI listener (`admin_listen`):** serves `/api/v1/*`, SSE (`/api/v1/events/stream`), and the embedded SPA. Defaults to loopback (`127.0.0.1:8090`).
- **Subscription listener (`sub_listen`):** strictly read-only (`/<sub_prefix>/<sub_token>`, `/healthz`) with zero admin routes. Defaults to loopback (`127.0.0.1:8091`).
- **Reverse-tunnel listener (`agent_tunnel_listen`):** TLS 1.3 mTLS reverse tunnels (`tls://` / `wss://`) and one-time node enrollment (`GET`/`POST /agent/enroll`) only.
- **Proxy core loopback APIs:** Xray (`127.0.0.1:10085`) and sing-box (`127.0.0.1:10085`, `127.0.0.1:9090`) remain strictly loopback-only on each node.

| Response Header | Policy |
| --- | --- |
| `X-Content-Type-Options` | `nosniff` |
| `X-Frame-Options` | `DENY` |
| `Referrer-Policy` | `no-referrer` |
| `Permissions-Policy` | `camera=(), microphone=(), geolocation=()` |
| `Cross-Origin-Opener-Policy` | `same-origin` |
| `Strict-Transport-Security` | Enabled over HTTPS or via a trusted proxy sending `X-Forwarded-Proto: https` |
| `Cache-Control` | `no-store` on `/api/*` |

---

## 2. Administrator Authentication, RBAC & Session Controls

| Control | Security Invariant |
| --- | --- |
| **RBAC roles** | Fail-closed 3-role model (`owner` / `operator` / `viewer`) with atomic last-owner protection and case-insensitive unique admin usernames. See [`docs/API.md`](API.md#roles-owner--operator--viewer) for the route matrix. |
| **Viewer secret masking** | `viewer` responses on `GET /api/v1/subscriptions*` and `GET /api/v1/users/{id}` mask `sub_token`, `sub_url`, `mirror_urls`, `vless_uuid`, and chain `client_uuid`; subscription preview (`GET /api/v1/subscriptions/{id}/subscription`) and `/api/v1/admins*` are denied. |
| **Password hashing** | Bounded-concurrency Argon2id (`503 service_busy` on saturation rather than memory exhaustion). |
| **Sessions & cookies** | Random 32-byte session tokens stored only as SHA-256 hex in PostgreSQL; `HttpOnly; SameSite=Strict; Path=/` cookies (`Secure` controlled by `secure_cookies`: `auto`/`always`/`never`). |
| **CSRF protection** | Same-origin validation (`Origin`, `Sec-Fetch-Site`, `Referer`) plus constant-time `X-Waygate-CSRF` header verification on all unsafe authenticated methods. |
| **TOTP 2FA & step-up** | Optional RFC 6238 TOTP with replay protection, cross-session exponential TOTP backoff (`429` + `Retry-After` + deduplicated `critical` Telegram/SSE alert), and encrypted single-use recovery codes (`XXXX-XXXX-XXXX-XXXX`). Step-up (`POST /api/v1/auth/step-up`, 10-minute session grace window; 5 consecutive failures across `step-up`, `reset-password`, `change-password`, and `totp/disable` revoke the session) guards admin account mutations, TOTP setup/enable, DNS provider CRUD/tests and ad-hoc zone listing, Telegram settings updates, node core installs, custom subscription template changes, owner-only secret reveals, node PKI revocation, and opt-in raw core config edits. |
| **Rate limiters & two-tier login backoff** | Isolated buckets with IPv6 `/64` grouping and `trusted_proxies` enforcement: auth IP (`20/min`), two-tier login backoff pairing `(IP-bucket, username)` (after 5 failures, `5s..5m`) with a global per-username cap (after 15 failures, `5s..2m`) so a single-IP attacker cannot lock out a legitimate admin after 5 attempts, per-admin step-up (`10/min`), per-admin `/nodes/probe-agent` (`15/min`), per-admin `/notify/test` (`5/min`), and configurable security webhook limits (`30/min` default). |
| **Live SSE revocation** | SSE streams are bound to `(admin_id, session_id, expires_at)` and emit `session_expired` before immediately disconnecting on logout, session revocation, expiry, password change/reset, TOTP toggle, session rotation, role change, or admin deletion. |

---

## 3. Node mTLS, Enrollment Pinning & Live Revocation

- **TLS 1.3 mTLS:** Control-plane <-> agent HTTP/JSON transport enforces TLS 1.3 with mandatory client certificate verification, CN/SAN identity binding, and zero-downtime `SIGHUP` certificate hot-reload.
- **Strict enrollment pinning:** `waygate-agent join` generates its ECDSA P-256 key locally and requires `--ca-sha256` (64-hex SHA-256 fingerprint).
  - `tls://` refuses implicit system CA fallback.
  - `wss://` fetches and verifies the pinned CA certificate via `GET /agent/enroll` and encrypts enrollment payloads end-to-end with ephemeral ECDH P-256 + HKDF-SHA256 + AES-256-GCM before transmitting the single-use join token (default TTL 15 minutes, configurable `1..1440` min; passed via `--token-stdin`, `--token-file`, or `WAYGATE_JOIN_TOKEN`).
- **Tunnel rate limiting & isolation:** Per-IP reverse-tunnel handshake limits (IPv6 `/64` bucketing + `trusted_proxies`), separate direct/WSS connection pools, disabled-node tunnel and mirror rejection, and isolated mirror proxy vs control-plane RPC stream budgets.
- **Live & offline certificate revocation:** Node enrollment, certificate issuance/rotation, and mTLS handshakes record each node's active certificate serial (`last_cert_serial_hex`) and expiry (`last_cert_expires_at`). Revoking via **Node -> Overview -> Revoke certificate** (`POST /api/v1/nodes/{id}/pki/revoke`, owner + step-up) or `waygated pki revoke --serial <hex>` resolves active or persisted serials (including offline reverse nodes), persists the revocation in PostgreSQL, broadcasts a schema-scoped `LISTEN/NOTIFY` event (with periodic sync fallback), immediately drops live reverse-tunnel sessions presenting that serial, evicts cached direct-mode mTLS clients, and rejects subsequent handshakes.

---

## 4. Encryption at Rest, Redaction & Filesystem Hygiene

- **Database envelope encryption:** All encrypted secret fields in PostgreSQL (private keys, credentials, custom templates, TOTP secrets, and recovery codes) use `v2:<kid>` AES-256-GCM bound to canonical `(table, column, row_id)` AAD via `master.key`.
  - Transparent legacy `v1:` read compatibility is supported by default; once upgraded with `waygated crypto rotate-key --upgrade-only`, operators can set `crypto.strict_v2: true` (`WAYGATE_CRYPTO_STRICT_V2=true`) to reject legacy `v1:` ciphertexts.
  - `waygated crypto rotate-key` stages the new key durably with `0600` permissions (refusing symlinks) and flushes it to disk before re-encrypting all stored database secrets inside a single advisory-locked PostgreSQL transaction with round-trip verification prior to commit. `WAYGATE_PREVIOUS_MASTER_KEY_PATH` supports dual-key read rollover.
- **Credential redaction:** Diagnostic logs, error messages, SSE payloads, and audit entries redact PEM blocks, bearer headers, tokens, passwords, URL userinfo, and proxy URIs while preserving actionable context.
- **Filesystem permissions:** Secret, credential, and key files (`master.key`, `database.url`, PKI keys, runtime configs) enforce `0600` permissions (directories `0700`), verify owner UID where applicable, and refuse symlinks on both the target file and ancestor directories.
- **Database TLS, packaging & swap protection:** Non-loopback PostgreSQL DSNs with `sslmode=disable` emit a startup security warning. Package installs rely on `systemd-tmpfiles` and unprivileged directory creation (never recursive root `chown`), and `waygated.service` sets `MemorySwapMax=0` to keep secrets out of swap.

---

## 5. Proxy Core Safety, Subscriptions & Outbound Guards

- **Validated core mutations:** Xray, sing-box, and HAProxy configs are written to `0600` temp files (refusing symlinks), dry-run validated (`xray run -test`, `sing-box check`, `haproxy -c -f`), swapped atomically, verified for readiness, and automatically rolled back to `last-good` on failure.
- **Restricted raw config mode:** `raw` core config mode is disabled by default (`allow_unsafe_raw_config: false`, owner + step-up when opted in). HAProxy raw configs enforce a strict TCP allowlist, and agent PKI paths are blocked from core configs.
- **Outbound SSRF & custom API origin guards:** Outbound requests to DNS providers, Telegram, ACME endpoints, and probe URLs validate resolved IPs against private, loopback, link-local, and CGNAT ranges and block unsafe HTTP redirects. Custom DNS provider and Telegram API base URLs default strictly to official origins unless explicitly allowlisted via `allowed_custom_api_origins`.
- **Subscription portal safety:** Custom HTML subscription templates reject `<script>`, inline event handlers, and active URIs under a `script-src 'none'` CSP. Absolute links refuse untrusted `Host` headers when `sub_base_url` is unset.
- **Atomic subscription credential rotation:** `POST /api/v1/subscriptions/{id}/rotate-token` defaults to `rotate_credentials: true`, atomically rotating `sub_token`, `vless_uuid`, and chain `client_uuid`s while actively invalidating stale mirror cache entries via `POST /agent/v1/mirrors/cache/invalidate`.
- **Read-only Telegram integration:** Bot commands (`/start`, `/help`, `/status`, `/nodes`, `/alerts`) perform zero cluster mutations, and alert mute callbacks require Telegram sender-ID verification against `allowed_user_ids`.

---

## 6. Supply Chain & Container Hardening

- **Automated scanning:** Pre-commit hooks and CI scan Git history with `gitleaks`; CI runs `govulncheck` and `npm audit --omit=dev --audit-level=high`.
- **Container defaults:** Dockerfiles use digest-pinned multi-arch base images and distroless non-root runtime (`65532:65532`). [`deploy/docker/docker-compose.yml`](../deploy/docker/docker-compose.yml) enforces `read_only: true`, `cap_drop: [ALL]`, `no-new-privileges:true`, memory/PID limits, and secret-file mounting (`database.url_file` -> `/run/secrets/waygate_db_url`, `POSTGRES_PASSWORD_FILE`).
