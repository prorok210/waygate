# Waygate Roadmap

High-level overview of implemented capabilities and upcoming work.

## Implemented

- **Control Plane & Node Agent (`waygated`, `waygate-agent`):** static Go binaries (`CGO_ENABLED=0`), SQLite WAL storage with versioned migrations, internal ECDSA P-256 PKI with mTLS (direct and outbound reverse-tunnel enrollment) and `SIGHUP` certificate hot-reload, AES-256-GCM encryption at rest.
- **Modular Proxy Cores:** dynamic `CoreController` supporting agent-first (`none`), `Xray` (with unprivileged managed binary installer, gRPC live user sync, and stats), and `HAProxy` (L4 SNI/TCP passthrough with graceful reload and rollback).
- **Universal Nodes, Gateways & Multi-Hop Chains:** `1..16` hop polymorphic chains combining managed nodes and external gateways (`dialerProxy`), `ipv4` / `ipv6` / `ipv6_prefer` / `ipv4_prefer` / `wg0` transit with native failover and `DEGRADED` status reporting, stepwise route probing, and single-count entry-hop traffic accounting.
- **Users & Multi-Format Subscriptions:** 1:N user-to-subscription model, traffic quotas and reset schedules, isolated read-only subscription listener with mirror URL support, VLESS, Sing-box 1.12+, Clash/Mihomo, Xray JSON, JSON metadata, and customizable HTML portal with QR codes.
- **Observability, Security & Web Console (`web/`):** Argon2id auth, TOTP 2FA, CSRF & rate limiting, SSE live telemetry, threshold alerts with mutes, Telegram bot & security webhook, audit log, bilingual EN/RU React + TypeScript console, Storybook, and Playwright E2E coverage.
- **IP Monitoring & Extensible Providers:** periodic IPv4/IPv6 reachability checks, resumable IP rotation state machine, `manual` and `cloudflare` adapters, plus external JSON-over-stdio v1 plugin interface ([`docs/PROVIDER_PLUGINS.md`](PROVIDER_PLUGINS.md)).
- **Packaging & Distribution:** automated Linux release archives (`.tar.gz` + `SHA256SUMS`), `.deb` / `.rpm` system packages, and multi-arch (`linux/amd64`, `linux/arm64`) container images on GHCR.

## Planned & In Progress

- **Cloud VM Provider Stabilization:** end-to-end live testing and hardening of built-in cloud IP adapters (`hetzner`, `sprintbox`, currently experimental) and additional provider plugins.
- **Routing Profiles & Policies:** reusable routing rulesets and L4/L7 policy profiles for chains and subscriptions.
- **Deeper Analytics & Operations:** extended traffic analytics, flexible quota policies, and expanded client format compatibility.
- **Node Bootstrap & Provisioning:** streamlined one-command host provisioning and package-repository distribution.
