# Security Policy

## Supported Versions

Security fixes are released for the latest minor version on `main`. Maintainers aim to acknowledge private reports within 72 hours.

## Reporting a Vulnerability

**Do not open public GitHub Issues or Pull Requests for security vulnerabilities.**

1. Report the issue privately via **GitHub Security Advisories** (*Security -> Advisories -> Report a vulnerability*).
2. Include the affected component (`waygated`, `waygate-agent`, Web UI, or deployment config), minimal reproduction steps, expected impact, and any suggested fix.
3. Use reserved test addresses only (RFC 5737, RFC 3849, RFC 1918, `example.com`). Never attach real keys, tokens, certificates, or live database dumps.

## Security Overview

Waygate separates admin, read-only subscription, and node-tunnel listeners; binds management ports to loopback by default; requires TLS 1.3 mTLS with live certificate revocation between control plane and nodes; enforces `owner`/`operator`/`viewer` RBAC with CSRF checks and optional TOTP step-up verification; encrypts stored secrets at rest with `master.key`; and validates proxy core configs with automatic rollback before applying changes.

For the full threat model, cryptographic details, HTTP security headers, and outbound guards, see [`docs/SECURITY_MODEL.md`](docs/SECURITY_MODEL.md).
