# Waygate Architecture

How `waygated` (Control Plane), `waygate-agent` (Node Agent), and `web/` (Admin Web UI) fit together. For hands-on onboarding, start with [`docs/GETTING_STARTED.md`](GETTING_STARTED.md).

---

## 1. Components & Transport

Waygate ships as two static Linux Go binaries (`CGO_ENABLED=0`, `amd64`/`arm64`) that stay outside the user data plane:

- **`waygated` (Control Plane):** Runs in **Active-Standby** mode backed by PostgreSQL 16+. Multiple replicas may share the same database; `internal/cluster` acquires a pinned PostgreSQL session-level advisory lock so exactly one leader runs background reconciliation, telemetry polling, alerts, and certificate renewals while standbys stay ready. Because leadership relies on a session-scoped lock, PostgreSQL must be accessed directly or via session-mode pooling with `max_conns >= 2` (transaction-mode poolers such as PgBouncer transaction pooling are unsupported). Each replica exposes three separate listeners:
  - **Admin/UI HTTP (`admin_listen`, default `127.0.0.1:8090`):** JSON REST API (`/api/v1/*`), SSE event stream, and embedded React/TypeScript SPA.
  - **Subscription HTTP (`sub_listen`, default `127.0.0.1:8091`):** Read-only subscription delivery (`/<sub_prefix>/<sub_token>`, `/healthz`) with no admin routes.
  - **Agent Reverse-Tunnel TLS (`agent_tunnel_listen`, disabled by default):** Optional TLS 1.3 listener accepting outbound `waygate-agent` tunnels (`tls://` or `wss://` carrying inner TLS 1.3 mTLS) and rate-limited one-time enrollment (`GET`/`POST /agent/enroll`).
- **`waygate-agent` (Node Agent):** A lightweight per-node daemon with no database. It dials outbound to `waygated` with automatic reconnect and exposes zero inbound management ports. Legacy direct mode (`listen`) remains supported only for older deployments (see [`docs/DEPLOYMENT.md`](DEPLOYMENT.md#8-legacy--migration-notes)).

Control-plane to agent communication uses HTTP/JSON over TLS 1.3 mTLS (unknown JSON fields are rejected). See [`docs/API.md`](API.md#4-node-agent-mtls-contract-agentv1) for the `/agent/v1/*` contract.

```mermaid
flowchart TB
  Operator["Operator (Browser / SSH tunnel)"] --> Admin["waygated admin_listen (127.0.0.1:8090)"]
  Admin --> PG[("PostgreSQL 16+")]
  SubClient["VPN Client (Subscription Fetch)"] --> SubEntry["HTTPS Proxy or Managed Mirror"]
  SubEntry -->|mTLS tunnel / local proxy| Sub["waygated sub_listen (127.0.0.1:8091)"]

  subgraph EntryNode["Entry Node (waygate-agent)"]
    AgentE["Agent (reverse mTLS)"] -->|":10085 / :9090 (Xray / sing-box)"| CoreE["Proxy Core (Xray / sing-box / HAProxy)"]
  end

  subgraph ExitNode["Exit Node (waygate-agent)"]
    AgentX["Agent (reverse mTLS)"] -->|":10085 / :9090 (Xray / sing-box)"| CoreX["Proxy Core (Xray / sing-box / HAProxy)"]
  end

  AgentE <-->|TLS 1.3 mTLS| Tunnel["waygated agent_tunnel_listen (:9443)"]
  AgentX <-->|TLS 1.3 mTLS| Tunnel
  Clients["VPN Clients (Data Plane)"] --> CoreE
  CoreE -->|1..16 hops: IPv4 / IPv6 / wg0| CoreX
  CoreX --> Dest["Destination or External Gateway"]
```

---

## 2. Proxy Cores & Agent Supervision

`waygate-agent` supervises at most one active proxy core under `/var/lib/waygate-agent` (`0700`/`0600`, refusing symlinks) and communicates with local Xray and sing-box APIs over loopback (`127.0.0.1:10085` and `127.0.0.1:9090`; Waygate does not expose an HAProxy stats API):

| Core | Protocols & Role | Validation & Rollback | Reload & Telemetry |
| --- | --- | --- | --- |
| `none` | Agent-only mode for host metrics, route probes, and managed mirrors | — | No active proxy process |
| `xray` | VLESS (`xhttp`, `vision`, `ws`, `grpc`, `httpupgrade`) over REALITY, TLS/ACME, or loopback `none` | `xray run -test`; rolls back to `last-good.json` on failure | Process restart; live user sync and cumulative traffic stats via loopback `:10085` |
| `singbox` | `sing-box` 1.12+: Hysteria2, TUIC, AnyTLS, and VLESS (interoperable with Xray hops) | `sing-box check`; rolls back to `last-good.json` on failure | Full process restart; traffic and online-IP stats via loopback `v2ray_api` (`:10085`) and `clash_api` (`:9090`) when built in |
| `haproxy` | L4 TCP/SNI passthrough relays and `haproxy_sni` mirror forwarding (`PROXY v2` to loopback `:19443`) | `haproxy -c -f`; rolls back to `last-good.cfg` on failure | Graceful `SIGUSR2` reload (`haproxy -W`); no per-user traffic stats |

- **Core binary installer & agent self-update:** Installs or upgrades `xray` and `sing-box` without root under `/var/lib/waygate-agent/cores/<core>/versions/<ver>/` using atomic `current`/`previous` links, downloading directly from GitHub Releases (`direct`) or streaming through `waygated` over mTLS (`proxy_via_cp`). `waygate-agent` itself supports checksum-verified atomic upgrades with a `<binary>.prev` rollback backup via `waygate-agent upgrade` or remote `POST /agent/v1/self-update`.
- **Writable PKI & zero-downtime agent restarts:** Packaged units store node mTLS files under writable `/var/lib/waygate-agent/pki/` (`0700`/`0600`) so automated certificate renewal works under `ProtectSystem=strict`. Pairing systemd `KillMode=process` with `--keep-core-on-exit` leaves the running proxy core up during agent upgrades and re-attaches via `runtime/proc.json`.
- **Internal package layout:** `internal/agent` delegates boundary-sensitive subsystems into focused subpackages: `safeio` (symlink-safe private file I/O, address/probe guards, safe artifact downloads, bounded exec, diagnostic sanitization), `metrics` (`/proc` sysmetrics and `hostinfo`), `mirror` (HTTPS subscription mirror listeners, `PROXY v2`, and stale cache), `selfupdate` (verified atomic binary swaps), `supervisor` (core process lifecycle and log rotation), and `h2cgrpc` (stdlib `h2c` gRPC framing).

---

## 3. Nodes, External Gateways & Multi-Hop Chains

Every managed node can act as an entry, intermediate transit, or exit hop across different chains at the same time.

### Node Addressing & Listeners

- **Public endpoints & IPv6 publishing:** Each node tracks its domain, IPv4, IPv6, and a `publish_ipv6` flag (default `false`), so nodes can use IPv6 for inter-hop transit without advertising IPv6 endpoints to clients.
- **Host-native IP auto-detection & drift:** `waygate-agent` inspects host interfaces for global unicast IPv4/IPv6 addresses (skipping private, loopback, CGNAT, link-local, and ULA ranges) and reports them on enrollment and health checks, with reverse-tunnel peer IP fallback on `waygated`. Empty address fields fill automatically on first detection; later changes keep your configured IP and flag drift for review in the node's **IP & DNS** tab.
- **Private overlay transit (`wg_ip`):** Optional RFC 1918, CGNAT, or ULA address selected via `transit_family: "wg0"` for WireGuard, AmneziaWG, Tailscale, ZeroTier, or private VPC links.
- **Front-end SNI mux (`behind_sni_mux`):** Accepts `:443` client traffic through an external SNI mux forwarding `PROXY` protocol traffic to loopback `direct_port` (typically `:8443`).
- **Named multi-inbounds:** Up to 16 named client inbounds and 16 named transit inbounds per Xray or sing-box node for mixed protocols, ports, TLS/ACME, or CDN profiles.

### External Gateways & Chain Rules

- **External gateways:** Standalone outbound proxies (`vless`, `vmess`, `trojan`, `shadowsocks`, `socks`, `http`, `wireguard`) validated against private/loopback targets and probed inside an isolated temporary core sandbox on an agent. Attach them as middle hops or chain egress.
- **Chain rules (1–16 ordered hops):**
  - Hop `0` is always a managed node (client entry); hops `1..15` may mix nodes and gateways with no duplicates. In-use nodes and gateways cannot be deleted.
  - Egress modes: `direct` (outbound freedom or trailing gateway hops), `gateway` (exits through the bound gateway), or `blackhole` (blocked and excluded from subscriptions).
  - Inter-hop `transit_family`: `ipv4`, `ipv6`, `ipv6_prefer`, `ipv4_prefer` (dual-stack failover surfacing `DEGRADED` when the primary fails), `wg0` (disallowed immediately after a gateway hop), and `auto` on gateway hops. Node hops also accept primary and fallback transit inbound tags.
  - **Multi-protocol transit (`transit_protocol`):** Hops may explicitly select `vless`, `anytls`, or `hysteria2` for inter-node transit links (validated against the target node's active core and inbounds).
  - **Failover and latency pools:** Consecutive node hops sharing a `pool_group` are grouped under `pool_strategy` (`failover` prefers the primary member and falls back on degradation; `urltest` continuously selects the lowest-latency healthy member).
- **Reusable Routing Profiles:** Named rule sets stored independently from chains and bound to managed nodes with deterministic priority (`0..10000`).
  - **Xray L7 profiles:** Match domains, IPs, ports, protocols, or network (`tcp`/`udp`) and apply `gateway`, `block`, or `direct`.
  - **sing-box L7 profiles:** Match domains, IPs, ports, protocols, network, or `rule_set` tags (validated against the node's configured rule sets) and apply `gateway`, `block`, or `direct`.
  - **HAProxy L4 profiles:** Match TLS SNI or source CIDRs and apply `reject`, `rate_limit` (stick-table connection/rate bounds), or `backend` routing.
  - Rule fields are strictly separated by profile `core_type`, and profiles bound to nodes cannot be deleted until unbound.
- **Single-count traffic accounting:** Entry hops tag clients as `<email>#c<chainID>`, while downstream nodes authenticate only the upstream hop with a per-hop transit UUID. `waygated` strips the chain suffix and reconciles cumulative baselines atomically in PostgreSQL so multi-hop traffic is counted once.

### Staged Compilation, Wave Apply & Probing

Editing a node, inbound, or chain never restarts proxy cores in the background:

1. **Stage:** `waygated` validates topology and DNS/SSRF constraints, persists changes in PostgreSQL, and queues affected enabled nodes in `GET /api/v1/cluster/pending` (using a batched `LoadClusterSnapshot` query and singleflight-cached revision tracking).
2. **Compile:** `POST /api/v1/cluster/apply` compiles the cluster snapshot into a core-agnostic graph (`internal/topology`, with slimmed `NodeHints`) and delegates rendering for each node to its isolated core driver under `internal/driver/{xray,singbox,haproxy}` via `internal/core` contracts, checking chained external gateways for cycles.
3. **Apply in waves (`exit -> relay -> entry`):** Downstream hops update before upstream entries that depend on them, with independent branches running in parallel (up to 16 nodes per wave). If a downstream node fails validation or readiness, already-mutated waves (including upstream peer updates) roll back in reverse order under bounded detached contexts, while failures and missing pre-push config snapshots emit structured `slog.Warn` logs and populate the in-process `ClusterApplyResult.Warnings` Go field.
4. **Drift & probes:** Agents report their running config hash independently from the last pushed hash, so failed applies or out-of-band edits show up as config drift. Stepwise probes (`POST /api/v1/chains/{id}/probe`) verify each hop transition and can run optional bounded TLS payload checks to catch mid-stream TLS payload stalls.

Control-plane reconciliation (`internal/sync`) separates `ClusterSyncer` state into narrow leaf-locked owners (`syncerHooks`, `nodeRuntimeState`, `pendingStateCache`, `singboxReloadScheduler`, and `certs.KeyedLocker`) plus six domain collaborators (`Reconciler`, `TelemetryFetcher`, `QuotaEngine`, `NodeConfigService`, `CoreInstaller`, and `Prober`).

---

## 4. Subscriptions & Managed Subscription Mirrors

- **Read-only subscription endpoint (`GET/HEAD /<sub_prefix>/<sub_token>`):** Serves `vless` (base64 URI list), `singbox` (1.12+ JSON), `clash` (Clash/Mihomo YAML), `xray` (client JSON), `json` (metadata), and a self-contained default `html` portal (no external CDNs, inline SVG QR, 8 one-click clients, OS-aware primary CTA, expandable **All apps** drawer, live `Devices: X / Y` pill, `?lang=en|ru` override, copyable fallback mirrors, and strict SHA-256 CSP) with `Subscription-Userinfo` headers. Responses stay cached and refresh automatically whenever nodes, chains, gateways, or mirrors change.
- **Access groups & HWID device binding:** Subscriptions may belong to an **Access Group** that supplies a shared set of chains plus default traffic limits and reset schedules (`none`, `day`, `week`, `month`). Optional `X-HWID` tracking binds unique devices per subscription (storing only a SHA-256 hash and short display prefix, never raw IDs) in `off`, `warn`, or `enforce` mode against `max_devices`. `HEAD` requests stay side-effect free and do not consume device slots.
- **Managed Subscription Mirrors:** Reverse-tunnel nodes can host HTTPS subscription mirrors managed under **Subscriptions**. Requests are proxied over the mTLS reverse tunnel to `waygated`'s read-only `sub_listen` handler with no Admin API exposure. Dedicated mirror stream budgets keep bursts from starving control-plane RPCs, falling back to a bounded `stale-if-error` cache (up to 7 days) during brief disconnects.
- **Mirror listen modes:** `dedicated_port` (any free port on `none`/`haproxy`, or a non-conflicting TCP port on `xray`/`singbox`, leaving UDP-only `:443` inbounds usable) or `haproxy_sni` on `:443` (HAProxy forwards matching SNI via `PROXY v2` to the agent's local mirror listener).
- **Certificates & failover:** Supports custom PEM or centralized ACME (`dns01` with authoritative DNS TXT verification, or `alpn01` on `:443` with collision checks). Health checks and 30-day renewals run independently so slow ACME calls never stall health probing. Mirrors support optional Cloudflare DNS sync, degraded-state transitions after repeated failures, and automatic inclusion in subscription feeds.

---

## 5. Security Boundaries

For listener isolation, RBAC, session/CSRF controls, mTLS enrollment pinning, certificate revocation, encryption at rest, redaction, and outbound SSRF guards, see [`docs/SECURITY_MODEL.md`](SECURITY_MODEL.md).

---

## 6. Monitoring, Alerts, Telegram & DNS

- **Telemetry & retention:** `waygated` polls agents every 15 seconds by default (configurable `5–300` seconds via `metrics_interval_sec`), stores samples in `metric_samples` (default 14-day retention), and pushes live updates over SSE. Bounded retention jobs prune `audit_log` (90 days) and resolved `alert_events` (30 days, keeping active firing alerts).
- **Alert engine:** Evaluates threshold rules for host vitals (CPU, memory, disk, load, network), service health (node, proxy core, transit, degraded failover, IP checks), certificate expiry, and mirror health/certificates. Alerts support scoped mutes, firing deduplication, bounded async delivery, and an optional inbound security webhook.
- **Outbound event webhooks:** `internal/webhooks` dispatches HMAC-SHA256 signed HTTPS events (`node.online`/`offline`, `alert.fired`/`resolved`, `user.created`/`deleted`, `subscription.created`/`deleted`, `node.cert_rotated`/`revoked`, `cluster.apply_failed`, and `webhook.test`) from a leader-gated retry worker with exponential backoff, lease-bounded batches, and terminal-row pruning. Managed under **Settings -> Integrations**.
- **Telegram integration:** Delivers firing/resolved alert notifications, serves five read-only bot commands (`/start`, `/help`, `/status`, `/nodes`, `/alerts`), and verifies sender IDs (`allowed_user_ids`) for alert mute callbacks. No bot command mutates cluster state.
- **Host IP health & DNS sync:** Runs periodic and on-demand reachability checks (`ip_checks`), tracks host IPv4/IPv6 drift, and syncs Cloudflare DNS A/AAAA and ACME DNS-01 TXT records using providers configured under **Settings -> DNS**.

---

## 7. PostgreSQL Storage Overview

Schema definitions, constraints, and indexes live in [`internal/store/migrations/`](../internal/store/migrations/) as versioned SQL migrations executed under a schema-scoped PostgreSQL advisory lock:

- **Auth, security & audit:** `admins`, `sessions`, `api_tokens`, `admin_webauthn_credentials`, `webauthn_challenges`, `audit_log`
- **Cluster & TLS:** `nodes`, `node_join_tokens`, `node_tls_certs`, `revoked_cert_serials`
- **Routing, profiles & gateways:** `external_gateways`, `chains`, `chain_hops`, `routing_profiles`, `node_routing_profiles`
- **Users, access groups, subscriptions & traffic:** `users`, `access_groups`, `access_group_chains`, `subscriptions`, `subscription_chains`, `subscription_devices`, `node_traffic_state`, `node_traffic_baselines`
- **Managed mirrors & ACME:** `subscription_mirrors`, `acme_accounts`
- **Observability, alerts & webhooks:** `metric_samples`, `alert_rules`, `alert_events`, `alert_mutes`, `event_webhooks`, `event_webhook_deliveries`
- **Settings, DNS & IP checks:** `app_settings`, `providers`, `ip_checks`

For deployment, systemd units, Docker Compose, reverse proxy examples, upgrades, backups, and troubleshooting, see [`docs/DEPLOYMENT.md`](DEPLOYMENT.md).
