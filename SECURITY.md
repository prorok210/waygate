# Security Policy

## Supported Versions

Security fixes are released for the latest minor version on `main`. Maintainers aim to acknowledge private reports within 72 hours.

## Reporting a Vulnerability

**Do not open public GitHub Issues or Pull Requests for security vulnerabilities.**

1. Report the issue privately via **GitHub Security Advisories** (*Security -> Advisories -> Report a vulnerability*).
2. Include the affected component (`waygated`, `waygate-agent`, Web UI, or deployment config), minimal reproduction steps, expected impact, and any suggested fix.
3. Use reserved test addresses only (RFC 5737, RFC 3849, RFC 1918, `example.com`). Never attach real keys, tokens, certificates, or live database dumps.

## Security Overview

- **Isolated listeners:** Admin, read-only subscription, and node-tunnel listeners are strictly separated and bind management ports to loopback by default.
- **Mutual TLS for nodes:** Control-plane and agent traffic uses TLS 1.3 mTLS with pinned enrollment and live certificate revocation.
- **Console authentication:** Access is gated by `owner`/`operator`/`viewer` RBAC, CSRF checks, sliding and absolute session lifetimes, optional TOTP 2FA, WebAuthn passkeys, and step-up verification with instant lock.
- **Least-privilege automation:** Scoped personal access tokens (`wg_pat_*`) allow limited API access while blocking authentication, settings, and raw configuration routes.
- **Data protection:** Stored secrets are encrypted at rest with `master.key`, client HWID identifiers are stored only as hashes, and proxy core configs are validated with automatic rollback before apply.

For the full threat model, cryptographic details, HTTP security headers, and outbound guards, see [`docs/SECURITY_MODEL.md`](docs/SECURITY_MODEL.md).
