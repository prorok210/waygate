# Security Policy

## Reporting a Vulnerability

**Do not report security vulnerabilities via public GitHub Issues or Pull Requests.**

If you discover a potential security issue:

1. Report it privately using **GitHub Security Advisories** (*Security -> Advisories -> Report a vulnerability*) or contact the maintainers directly through a private channel.
2. Include:
   - the affected component (`waygated`, `waygate-agent`, `web/`, plugins, or configuration);
   - minimal reproduction steps or proof of concept;
   - impact assessment and any suggested remediation.
3. Use only reserved test addresses (RFC 5737 / RFC 3849 / RFC 1918 / `example.com`) in examples and PoCs — never attach real keys, tokens, certificates, or live database dumps.

## Core Security Guarantees

- **Isolated network listeners:** the Admin/UI and Subscription HTTP servers are physically separated. Admin/UI and `waygate-agent` bind to loopback (`127.0.0.1`) by default, and the Subscription listener is strictly read-only with zero admin routes.
- **Mutual TLS (mTLS) between Control Plane and agents:** TLS 1.3 with `RequireAndVerifyClientCert`, CN/SAN verification, and zero-downtime certificate hot-reload via `SIGHUP`.
- **Administrator authentication:** Argon2id password hashing, SHA-256 hashed session tokens in PostgreSQL, `HttpOnly; SameSite=Strict` cookies, CSRF enforcement, rate limiting, and optional TOTP 2FA.
- **Secrets and filesystem hygiene:** sensitive DB columns (`*_enc`) are encrypted with AES-256-GCM using an external `master.key`; secret, credential, and key files (`master.key`, `database.url`, PKI keys) enforce `0600` permissions (directories `0700`) while refusing symlinks.
- **Fail-closed mutations and SSRF guards:** Xray and HAProxy configurations are validated prior to apply and automatically rolled back to `last-good` on failure; outbound requests to cloud/DNS providers, Telegram, and probe URLs enforce SSRF and DNS-rebinding protections.
- **Repository secret scanning:** Git history and staged changes are scanned with `gitleaks`.
