# Security Policy

## Supported Versions

Security fixes are released for the latest minor version on `main`. Maintainers aim to acknowledge private reports within 72 hours.

## Reporting a Vulnerability

**Do not report security vulnerabilities via public GitHub Issues or Pull Requests.**

If you discover a potential security issue:

1. Report it privately using **GitHub Security Advisories** (*Security -> Advisories -> Report a vulnerability*) or contact the maintainers through a private channel.
2. Include the affected component (`waygated`, `waygate-agent`, Web UI, or deployment config), minimal reproduction steps, impact assessment, and any suggested fix.
3. Use only reserved test addresses (RFC 5737, RFC 3849, RFC 1918, `example.com`) — never attach real keys, tokens, certificates, or live database dumps.

## Security Guarantees

Waygate is built around defense in depth for self-hosted proxy fleets:

- **Isolated listeners:** Admin/UI, read-only subscription delivery, and node reverse-tunnel endpoints run on separate listeners, with management surfaces bound to loopback by default.
- **Mutual TLS & live revocation:** Control-plane and node traffic requires TLS 1.3 mTLS with strict CA fingerprint pinning during enrollment, live certificate revocation, and zero-downtime reloads.
- **Role-based access & session safety:** Administrative routes enforce fail-closed `owner` / `operator` / `viewer` roles, CSRF checks, optional TOTP 2FA with step-up verification for sensitive actions, and immediate session/SSE disconnect on credential changes.
- **Encryption at rest & secret hygiene:** Stored secrets are encrypted at rest with a dedicated master key, secret files enforce `0600` permissions and refuse symlinks, and diagnostics redact credentials before logging.
- **Validated core changes & outbound guards:** Proxy core configs are dry-run validated with automatic rollback on failure; outbound requests and custom subscription templates enforce SSRF, DNS-rebinding, and CSP protections.
- **Read-only integrations & supply-chain checks:** Telegram bot commands are strictly read-only with sender-ID verification for alert muting, and CI runs automated secret and dependency vulnerability scanning.

For the detailed threat model, cryptographic formats, rate limits, and implementation invariants, see [`docs/SECURITY_MODEL.md`](docs/SECURITY_MODEL.md).
