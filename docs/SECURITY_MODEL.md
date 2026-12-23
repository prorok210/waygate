# Waygate Security Model & Invariants

Threat boundaries, authentication controls, mTLS lifecycle, encryption at rest, and outbound guards. For vulnerability reporting, see [`SECURITY.md`](../SECURITY.md).

---

## 1. Listener Isolation & HTTP Security Headers

`waygated` separates administrative, subscription, and node-tunnel traffic onto distinct listeners (see [`docs/DEPLOYMENT.md`](DEPLOYMENT.md#default-listen-addresses--ports) for default addresses):

- **Admin/UI (`admin_listen`):** Serves `/api/v1/*`, SSE (`/api/v1/events/stream`), and the embedded SPA. Defaults to loopback (`127.0.0.1:8090`).
- **Subscriptions (`sub_listen`):** Read-only delivery (`/<sub_prefix>/<sub_token>`, `/healthz`) with no admin routes. Defaults to loopback (`127.0.0.1:8091`).
- **Reverse tunnel (`agent_tunnel_listen`):** TLS 1.3 mTLS tunnels (`tls://` / `wss://`) and one-time node enrollment (`GET`/`POST /agent/enroll`) only.
- **Core local APIs:** Xray (`127.0.0.1:10085`) and sing-box (`127.0.0.1:10085`, `127.0.0.1:9090`) stay loopback-only on each node.

| Response Header | Policy |
| --- | --- |
| `X-Content-Type-Options` | `nosniff` |
| `X-Frame-Options` | `DENY` |
| `Referrer-Policy` | `no-referrer` |
| `Permissions-Policy` | `camera=(), microphone=(), geolocation=()` |
| `Cross-Origin-Opener-Policy` | `same-origin` |
| `Strict-Transport-Security` | Enabled over HTTPS or behind a trusted proxy sending `X-Forwarded-Proto: https` |
| `Content-Security-Policy` (SPA) | `default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; font-src 'self'; connect-src 'self'; object-src 'none'; base-uri 'self'; frame-ancestors 'none'; form-action 'self'` |
| `Cache-Control` | `no-store` on `/api/*` |

---

## 2. Administrator Authentication, RBAC & Sessions

Protected Admin API routes enforce role checks, hardened password hashing on login, and CSRF-protected sessions:

- **RBAC & viewer masking:** Three roles (`owner`, `operator`, `viewer`) with atomic last-owner protection and case-insensitive unique usernames. Viewers see masked tokens and UUIDs on subscription/user reads and cannot open subscription previews or `/api/v1/admins*`. Full route permissions live in [`docs/API.md`](API.md#roles-owner--operator--viewer).
- **Passwords:** Hashed with Argon2id inside a bounded worker pool that returns `503 service_busy` under saturation instead of exhausting memory.
- **Sessions & CSRF:** Random 32-byte session tokens are stored only as SHA-256 hex digests in PostgreSQL. Sessions use a sliding idle TTL (default `24h` via `WAYGATE_SESSION_TTL_HOURS`, extended at most once every 5 minutes on activity) clamped to a hard absolute lifetime from login (default `168h` / 7 days via `WAYGATE_SESSION_MAX_TTL_HOURS`). Cookies set `HttpOnly; SameSite=Strict; Path=/` (with `Secure` controlled by `secure_cookies`: `auto`, `always`, or `never`). Unsafe authenticated cookie requests verify both same-origin headers (`Origin`, `Sec-Fetch-Site`, `Referer`) and constant-time `X-Waygate-CSRF`.
- **TOTP 2FA, passkeys & step-up lock:** Optional RFC 6238 TOTP includes replay protection, encrypted single-use recovery codes (regenerable under step-up), and cross-session exponential backoff on repeated failures (raising a deduplicated `critical` alert). Optional **WebAuthn / FIDO2 passkeys** store public keys and sign counters in `admin_webauthn_credentials`, use single-use database-backed challenges (`webauthn_challenges`), validate exact `rp_id` and `rp_origins`, enforce same-origin checks on public login routes, and support both login and step-up. Sensitive mutations require a recent step-up check (10-minute grace window), which operators can revoke immediately via `POST /api/v1/auth/step-up/lock`. See [`docs/API.md`](API.md#step-up-verification--auth-mutations) for the complete route list and lockout behavior.
- **Scoped personal access tokens (`wg_pat_*`):** Automation tokens carry 256 bits of random entropy, persist only as SHA-256 hashes plus a short display prefix (`wg_pat_` plus the first 6 random characters) in `api_tokens`, enforce an explicit role ceiling (`owner` / `operator` / `viewer`, capped at the creator's role; UI defaults to 90-day expiry and requires explicit confirmation for non-expiring tokens), support optional expiry (`expires_in_days` `1..365` or `expires_at`, mutually exclusive) and CIDR allowlists, and follow a strict deny-by-default 14-scope allowlist. Auth routes (including passkeys), admins, API token management, global settings, node raw configs, and PKI revocation are always denied (`403` + `auth.api_token.denied` audit entry).
- **Rate limiting:** Isolated sliding-window IP buckets (IPv6 `/64` grouping, honoring `trusted_proxies`) and two-tier login backoff protect shared NATs from single-IP lockouts. Exact thresholds live in [`docs/API.md`](API.md#rate-limits).
- **Live SSE revocation:** Each SSE stream is bound to its owning session and disconnects immediately (after sending `session_expired`) on logout, revocation, expiry, password change/reset, TOTP toggle, role change, or admin deletion.

---

## 3. Node mTLS, Enrollment Pinning & Live Revocation

Node-to-control-plane communication authenticates both sides with pinned certificates and supports immediate revocation:

- **TLS 1.3 mTLS:** Control-plane and agent traffic enforces TLS 1.3 with client certificate verification, CN/SAN identity checks, and hot-reload on `SIGHUP`.
- **Enrollment pinning:** `waygate-agent join` generates its ECDSA P-256 key locally and requires `--ca-sha256` (64-hex fingerprint).
  - `tls://` refuses implicit system CA fallback.
  - `wss://` verifies the pinned CA via `GET /agent/enroll` and encrypts enrollment payloads end-to-end (ephemeral ECDH P-256 + HKDF-SHA256 + AES-256-GCM) before sending the single-use join token (15-minute default TTL, passed via stdin, file, or `WAYGATE_JOIN_TOKEN`).
- **Tunnel isolation:** Handshake rate limits group IPv6 clients by `/64`. Direct and WebSocket pools stay separate, disabled nodes are rejected on both tunnels and mirrors, and mirror proxy streams cannot exhaust control-plane RPC budgets.
- **Live & offline revocation:** Control-plane records track each node's active certificate serial and expiry so revocation works even while a node is offline. Revoking via **Node -> Overview -> Revoke certificate** (`POST /api/v1/nodes/{id}/pki/revoke`) or `waygated pki revoke --serial <hex>` persists the revocation in PostgreSQL, propagates it across running control-plane instances, drops live reverse-tunnel sessions presenting that serial immediately, evicts cached direct-mode clients, and blocks future handshakes.

---

## 4. Encryption at Rest, Redaction & Filesystem Hygiene

Sensitive database fields and host key files are protected across storage, logging, and upgrades:

- **Envelope encryption:** Secrets stored in PostgreSQL (private keys, provider credentials, webhook signing secrets, custom templates, TOTP seeds, and recovery codes) are encrypted with `v2:<kid>` AES-256-GCM bound to canonical `(table, column, row_id)` AAD using `master.key`.
  - Legacy `v1:` rows remain readable until upgraded with `waygated crypto rotate-key --upgrade-only`, after which `crypto.strict_v2: true` rejects `v1:` ciphertexts.
  - Key rotation writes the new key durably (`0600`, no symlinks) before re-encrypting every secret in one advisory-locked PostgreSQL transaction with round-trip verification before commit.
- **Redaction:** Logs, error responses, SSE payloads, and audit records mask PEM blocks, bearer headers, tokens, passwords, URL userinfo, and proxy URIs while keeping diagnostic context intact.
- **Filesystem safety:** Secret and key files (`master.key`, `database.url`, PKI keys, runtime configs) require `0600` permissions inside `0700` directories, check owner UID where applicable, and refuse symlinks on both the target file and parent directories.
- **Database TLS, systemd PKI & swap:** Non-loopback PostgreSQL DSNs using `sslmode=disable` log a startup warning. `waygated.service` sets `MemorySwapMax=0` to keep secrets out of swap. Packaged `waygate-agent` units place node mTLS files under writable `/var/lib/waygate-agent/pki/` (`0700`/`0600`) inside `ReadWritePaths=/var/lib/waygate-agent`, keeping `/etc/waygate-agent` read-only while allowing automated certificate renewal under `ProtectSystem=strict`.

---

## 5. Proxy Core Safety, Subscriptions & Outbound Guards

Mutations validate before applying, and outbound requests and subscription portals enforce strict safety bounds:

- **Validated core applies:** Xray, sing-box, and HAProxy configs write to `0600` temp files (refusing symlinks), run dry-run validation (`xray run -test`, `sing-box check`, `haproxy -c -f`), swap atomically, verify readiness, and roll back to `last-good` on failure.
- **Raw config restrictions:** Raw core editing is off by default (`allow_unsafe_raw_config: false`, owner + step-up when enabled). Raw HAProxy configs restrict directives to a TCP allowlist, and core configs cannot reference agent PKI paths.
- **Outbound SSRF & API origin guards:** Calls to DNS providers, Telegram, ACME servers, and probe targets reject private, loopback, link-local, and CGNAT IP resolutions and block unsafe redirects. Custom DNS provider and Telegram API base URLs default to official origins unless listed in `allowed_custom_api_origins`.
- **Subscription portal safety:** The built-in HTML portal runs under a strict hash-based CSP (`default-src 'none'; style-src 'sha256-...'; script-src 'sha256-...'`) with zero external assets. Custom HTML templates reject `<script>`, inline event handlers, and active URIs under a `script-src 'none'` CSP. Absolute links refuse untrusted `Host` headers when `sub_base_url` is unset.
- **HWID hash-only storage:** Optional subscription device tracking accepts `X-HWID` and persists only its SHA-256 hash and a short display prefix in `subscription_devices` — raw hardware IDs are never stored or logged, and duplicate or invalid headers return `400`.
- **Credential rotation:** `POST /api/v1/subscriptions/{id}/rotate-token` rotates subscription token, VLESS UUID, and chain client UUIDs atomically by default and invalidates cached mirror snapshots.
- **Outbound event webhook safety:** Event webhooks require `https://`, reject URL credentials, redirects, and proxies, and use a custom `DialContext` that validates every resolved IP against private, loopback, link-local, CGNAT, ULA, IPv4-mapped IPv6, and metadata ranges before dialing the literal IP. Payloads carry `X-Waygate-Signature-256` (`sha256=<hex>` HMAC-SHA256 over `<timestamp>.<body>`). Management routes require `owner` (step-up for create, update, delete, and secret rotation; PATs denied), and signing secrets are revealed once with `Cache-Control: no-store`.
- **Read-only Telegram integration:** Bot commands (`/start`, `/help`, `/status`, `/nodes`, `/alerts`) perform no cluster mutations, and mute callbacks verify the sender ID against `allowed_user_ids`.

---

## 6. Supply Chain & Container Hardening

Build checks and container defaults keep runtime privileges minimal:

- **Automated checks:** Pre-commit hooks and CI scan Git history with `gitleaks`; CI runs `govulncheck` and `npm audit --omit=dev --audit-level=high`.
- **Container defaults:** Dockerfiles use digest-pinned multi-arch base images and distroless non-root runtime (`65532:65532`). [`deploy/docker/docker-compose.yml`](../deploy/docker/docker-compose.yml) sets `read_only: true`, `cap_drop: [ALL]`, `no-new-privileges:true`, memory/PID limits, and secret-file mounts (`database.url_file` -> `/run/secrets/waygate_db_url`, `POSTGRES_PASSWORD_FILE`).
