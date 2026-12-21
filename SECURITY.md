# Security Policy

## Reporting a Vulnerability

**Do not report security vulnerabilities via public GitHub Issues or Pull Requests.**

If you discover a potential security issue:

1. Report it privately using **GitHub Security Advisories** (*Security -> Advisories -> Report a vulnerability*) or contact the maintainers directly through a private channel.
2. Include the affected component (`waygated`, `waygate-agent`, `web/`, plugins, or configuration), minimal reproduction steps or PoC, impact assessment, and any suggested remediation.
3. Use only reserved test addresses (RFC 5737 / RFC 3849 / RFC 1918 / `example.com`) in examples and PoCs — never attach real keys, tokens, certificates, or live database dumps.

## Core Security Guarantees

- **Isolated loopback-default listeners:** Admin/UI (`admin_listen`, default `127.0.0.1:8090`), Subscription (`sub_listen`, default `127.0.0.1:8091`), and `waygate-agent` (`127.0.0.1:9223`) are physically separated and bind to loopback by default. `sub_listen` is read-only and exposes zero admin routes.
- **Mutual TLS (mTLS) between Control Plane and agents:** TLS 1.3 with `RequireAndVerifyClientCert`, CN/SAN verification, CA SHA-256 pinning during enrollment, and zero-downtime certificate hot-reload via `SIGHUP`.
- **Administrator authentication:** Argon2id password hashing, SHA-256 hashed session tokens in PostgreSQL, `HttpOnly; SameSite=Strict` cookies, CSRF enforcement, rate limiting, and optional TOTP 2FA.
- **Secrets and filesystem hygiene:** sensitive DB columns (`*_enc`) are encrypted with AES-256-GCM using an external `master.key`; secret, credential, and key files (`master.key`, `database.url`, PKI keys) enforce `0600` permissions (directories `0700`) and refuse symlinks.
- **Validated core mutations and SSRF guards:** Xray, sing-box, and HAProxy configurations are validated prior to apply and automatically rolled back to `last-good` on failure; outbound requests to cloud/DNS providers, Telegram, ACME, and probe URLs enforce SSRF and DNS-rebinding protections.
- **Repository secret scanning:** Git history and staged changes are scanned with `gitleaks`.
