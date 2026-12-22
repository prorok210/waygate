# Waygate Architecture

System topology, proxy core model, multi-hop chain compilation, managed subscription mirrors, security boundaries, and storage layout for `waygated` (Control Plane), `waygate-agent` (Node Agent), and `web/` (Admin Web UI).

---

## 1. Components & Transport

Waygate ships as two static Linux Go binaries (`CGO_ENABLED=0`, `amd64`/`arm64`) running outside the VPN data plane:

1. **`waygated` (Control Plane):** single-instance management service backed by PostgreSQL 16+ with three physically separated listeners:
   - **Admin/UI HTTP (`admin_listen`, default `127.0.0.1:8090`):** JSON REST API (`/api/v1/*`), SSE event stream, and embedded React/TypeScript SPA.
   - **Subscription HTTP (`sub_listen`, default `127.0.0.1:8091`):** read-only subscription delivery (`/<sub_prefix>/<sub_token>`, `/healthz`) with zero admin routes.
   - **Agent Reverse-Tunnel TLS (`agent_tunnel_listen`, optional):** isolated TLS 1.3 listener accepting outbound `waygate-agent` tunnels (direct mTLS `tls://` or WebSocket `wss://` carrying inner TLS 1.3 mTLS) and rate-limited one-time enrollment (`GET`/`POST /agent/enroll`).
2. **`waygate-agent` (Node Agent):** lightweight per-node daemon with zero database dependencies and two connection modes:
   - **`reverse` (recommended):** dials outbound to `waygated` over `tls://` or `wss://` with automatic reconnect and zero inbound management ports.
   - **`listen` (legacy/mixed):** listens directly on an mTLS HTTPS address (default `127.0.0.1:9223`).
   - **Control-Plane <-> Agent protocol:** strict HTTP/JSON over TLS 1.3 mTLS (unknown JSON fields are rejected) multiplexed over the reverse tunnel or direct TCP. See [`docs/API.md`](API.md#4-node-agent-mtls-contract-agentv1) for all `/agent/v1/*` endpoints.

```text
  Clients ──► [entry node:443] (Xray / sing-box / HAProxy)
                   │ 1..16 hops: IPv4 / IPv6 / dual-stack failover / Private-Overlay (wg_ip)
                   ▼
              [next hop / egress node] ──► direct | external_gateway | blackhole

  Subscriptions ──► [reverse proxy or Managed Mirror on reverse node] ──► waygated sub_listen (127.0.0.1:8091)
  Control Plane ◄── HTTP/JSON over TLS 1.3 mTLS (reverse tunnel or direct :9223) ──► waygate-agent
  Agent local   ◄── loopback APIs (Xray 127.0.0.1:10085; sing-box 127.0.0.1:10085 / :9090) ──► proxy core
  Operator      ◄── SSH / VPN / HTTPS proxy ──► waygated admin_listen (127.0.0.1:8090)
```

---

## 2. Proxy Cores & Agent Supervision

`waygate-agent` embeds a process supervisor that manages at most one active proxy core under `/var/lib/waygate-agent` (`0700`/`0600`, refusing symlinks) and talks to local core telemetry APIs strictly over loopback (`127.0.0.1:10085` and `127.0.0.1:9090`):

| Core | Protocols & Role | Validation & Rollback | Reload & Telemetry |
| --- | --- | --- | --- |
| `none` | Agent-first mode (host metrics, route probes, managed mirrors) | — | No active proxy process |
| `xray` | VLESS (`xhttp`, `vision`, `ws`, `grpc`, `httpupgrade`) over REALITY, TLS/ACME, or loopback `none` | `xray run -test`; rolls back to `last-good.json` on failure | Process restart; live user sync and cumulative traffic stats via loopback `:10085` |
| `singbox` | `sing-box` 1.12+: Hysteria2, TUIC, AnyTLS, and VLESS (`xray <-> sing-box` inter-hop compatible) | `sing-box check`; rolls back to `last-good.json` on failure | Disruptive reload (`supports_graceful_reload: false`); traffic/online-IP stats via loopback `v2ray_api` (`:10085`) and `clash_api` (`:9090`) when built in |
| `haproxy` | L4 TCP/SNI passthrough relays and `haproxy_sni` mirror forwarding (`PROXY v2` to loopback `:19443`) | `haproxy -c -f`; rolls back to `last-good.cfg` on failure | Graceful `SIGUSR2` reload (`haproxy -W`); no per-user traffic stats |

- **Core binary installer:** installs or upgrades `xray` and `sing-box` binaries without root under `/var/lib/waygate-agent/cores/<core>/versions/<ver>/` with atomic `current`/`previous` links, either via direct GitHub Releases download (`direct`) or streamed from `waygated` over mTLS (`proxy_via_cp`) for isolated hosts.
- **Zero-downtime agent restarts:** pairing systemd `KillMode=process` with `--keep-core-on-exit` keeps the running proxy core alive across agent upgrades and re-attaches via `runtime/proc.json`.

---

## 3. Universal Nodes, External Gateways & Multi-Hop Chains

Every managed node is uniform and can serve simultaneously as an entry, intermediate transit, or egress hop across different chains.

### Node Addressing & Listeners

- **Public endpoints & IPv6 publishing:** each node stores `public_domain`, `public_ipv4`, `public_ipv6`, and `publish_ipv6` (default `false`, allowing IPv6 inter-hop transit without advertising IPv6 endpoints to clients).
- **Host-native IP auto-detection & drift reporting:** `waygate-agent` inspects host interfaces for global unicast IPv4/IPv6 addresses (excluding private, loopback, CGNAT, link-local, and ULA ranges) and reports them during enrollment and health checks, with reverse-tunnel peer IP fallback in `waygated`. Unset `public_ipv4`/`public_ipv6` fields auto-fill on first detection; later IP changes preserve the configured address, flag `ipv4_drift`/`ipv6_drift`, and can be applied (with optional DNS sync) from the Node Detail **IP & DNS** tab.
- **Private/Overlay transit (`wg_ip`):** optional RFC 1918, CGNAT, or ULA address selected via `transit_family: "wg0"` for WireGuard, AmneziaWG, Tailscale, ZeroTier, or private cloud VPC links.
- **Front-end SNI mux (`behind_sni_mux`):** routes `:443` client entry through an external SNI mux using `acceptProxyProtocol` on loopback `direct_port` (typically `:8443`).
- **Named multi-inbounds:** up to 16 named `client_inbounds[]` and 16 named `transit_inbounds[]` per Xray or sing-box node for heterogeneous protocols, ports, TLS/ACME, or CDN profiles.

### External Gateways & Chain Invariants

- **External gateways:** encrypted outbound proxies (`vless`, `vmess`, `trojan`, `shadowsocks`, `socks`, `http`, `wireguard`) validated against private/loopback targets, probed inside an isolated temporary core sandbox on an agent, and attachable as intermediate hops or chain egress.
- **Chain rules (`1..16` ordered hops):**
  - Hop `0` is always a managed `node` (client entry); hops `1..15` may mix `node` and `gateway` hops with no duplicate nodes or gateways. In-use nodes and gateways cannot be deleted.
  - Egress modes: `direct` (freedom or trailing gateway hops), `gateway` (exits through the chain's bound gateway), or `blackhole` (blocked and excluded from subscriptions).
  - Inter-hop `transit_family`: `ipv4`, `ipv6`, `ipv6_prefer`, `ipv4_prefer` (dual-stack failover via HAProxy `backup` or Xray balancers/observatory, surfacing `DEGRADED` when primary fails), `wg0` (Private/Overlay, disallowed immediately after a `gateway` hop), and `auto` on gateway hops. Node hops also support `transit_inbound_tag` and `fallback_transit_inbound_tag`.
- **Single-count traffic accounting:** entry hops register clients as `<xray_email>#c<chainID>`, while downstream managed hops authenticate only the upstream hop via per-hop `transit_uuid`. `waygated` strips `#c<chainID>` and reconciles cumulative baselines atomically in PostgreSQL so multi-hop traffic is counted once.

### Staged Compilation, Wave Apply & Route Probing

Editing a node, inbound, or chain never restarts proxy cores silently. Structural changes follow a staged pipeline:

1. **Stage:** `waygated` validates topology and DNS/SSRF constraints, persists the change in PostgreSQL, and adds affected enabled nodes to `GET /api/v1/cluster/pending`.
2. **Compile once:** `POST /api/v1/cluster/apply` compiles the cluster snapshot into a core-agnostic graph plan, then delegates rendering of each node's artifact to its core driver (`xray`, `singbox`, or `haproxy`). Consecutive external gateway hops are chained and checked for cycles.
3. **Apply in waves (`exit -> relay -> entry`):** downstream hops are updated before upstream entries that depend on them. Independent branches run in parallel (up to 16 nodes per wave). If a downstream node fails validation or readiness, only its dependent upstream branch is skipped (`502` response lists applied, failed, and skipped node IDs) while healthy branches complete cleanly.
4. **Track drift & verify:** agents report their running config hash (`observed_config_hash`) independently from the last pushed hash (`last_config_hash`), so failed applies or out-of-band restarts surface immediately as config drift (`observed_drift`). Stepwise probes (`POST /api/v1/chains/{id}/probe`) verify every hop transition and can run bounded TLS payload checks to catch mid-stream DPI stalls.

---

## 4. Subscriptions & Managed Subscription Mirrors

- **Read-only subscription endpoint (`GET/HEAD /<sub_prefix>/<sub_token>`):** serves `vless` (base64 URI list), `singbox` (1.12+ JSON), `clash` (Clash/Mihomo YAML), `xray` (client JSON), `json` (metadata), and a self-contained `html` portal (zero external CDNs, inline SVG QR, copy and deep-link actions) with `Subscription-Userinfo` headers. Responses are served from an in-memory TTL/revision cache invalidated whenever nodes, chains, gateways, or mirrors change.
- **Managed Subscription Mirrors:** reverse-tunnel nodes can host HTTPS subscription mirrors configured in **Subscriptions -> Mirrors** (Managed mirrors, Manual fallback URLs, and Defaults & DNS Zones).
  - Requests arriving at a mirror are proxied over the mTLS reverse tunnel to `waygated`'s read-only `sub_listen` handler with zero Admin API exposure.
  - Dedicated per-node and server-wide mirror proxy stream budgets isolate mirror traffic from control-plane RPCs, shedding excess bursts fail-fast to a bounded `stale-if-error` cache (up to 7 days) so subscriptions stay reachable during traffic spikes or brief control-plane interruptions.
- **Mirror listen modes:** `dedicated_port` (any free port on `none`/`haproxy`, or a non-conflicting TCP port on `xray`/`singbox`, allowing UDP-only inbounds on `:443`) or `haproxy_sni` on `:443` (HAProxy forwards matching SNI via `PROXY v2` to agent loopback `:19443`).
- **Certificates & failover:** supports custom PEM or centralized ACME (`dns01` with authoritative NS TXT verification, or `alpn01` on `:443` with strict port-443 collision checks). Health-check and 30-day renewal loops run independently so slow ACME renewals never stall health probing. Mirrors support optional Cloudflare Auto-DNS sync, 3-failure hysteresis (`active -> degraded -> error`), and automatic merging into subscription feeds.

---

## 5. Security Boundaries

Waygate enforces defense in depth across control-plane, node, and subscription surfaces:

- **Control-plane auth & RBAC:** fail-closed `owner` / `operator` / `viewer` roles, cookie sessions with same-origin + CSRF validation, optional TOTP 2FA with step-up verification for sensitive operations, isolated rate limiters, and session-bound SSE disconnection on credential or role changes.
- **Node mTLS & PKI lifecycle:** internal ECDSA P-256 CA, TLS 1.3 mTLS, strict `--ca-sha256` enrollment pinning, zero-downtime `SIGHUP` certificate reloads, and immediate online/offline certificate revocation from the Web UI (**Node -> Overview -> Revoke certificate**), Admin API, or CLI.
- **Encryption at rest & secret hygiene:** database secrets are envelope-encrypted with `master.key` and row-bound AAD, key rotation runs atomically in a single transaction, and logs/audit entries redact credentials before output.
- **Validated core mutations & outbound guards:** proxy core configs dry-run validate with automatic rollback, custom API base URLs default to official origins unless explicitly allowlisted, and outbound integrations enforce SSRF and redirect guards.

For the full threat model, HTTP security headers, rate-limit thresholds, cryptographic formats, and filesystem invariants, see [`docs/SECURITY_MODEL.md`](SECURITY_MODEL.md).

---

## 6. Monitoring, Alerts, Telegram & DNS

- **Telemetry & retention:** `waygated` preloads cluster topology once per cycle, polls agents every 15–30 seconds, stores `metric_samples` (default 14-day retention), and streams live updates over SSE. Periodic retention jobs prune `audit_log` (90 days) and resolved `alert_events` (30 days, preserving active firing alerts) in bounded batches.
- **Alert engine:** evaluates threshold rules across host vitals (CPU, memory, disk, load, network), service health (node, proxy core, transit, degraded failover, IP health), certificate expiry, and mirror health/certificate expiry. Alerts support scoped mutes, deduplication while firing, bounded async delivery, and an optional inbound security webhook.
- **Telegram integration:** delivers firing/resolved alert notifications, serves five read-only bot commands (`/start`, `/help`, `/status`, `/nodes`, `/alerts`), and requires Telegram sender-ID verification (`allowed_user_ids`) for alert mute callbacks with zero cluster-mutating actions.
- **Host IP health & DNS sync:** runs periodic and on-demand node IP reachability checks (`ip_checks`), tracks host-detected IPv4/IPv6 drift, and synchronizes Cloudflare DNS A/AAAA and ACME DNS-01 TXT records using DNS providers managed under **Settings -> DNS**.

---

## 7. PostgreSQL Storage Overview

Authoritative table definitions, constraints, and indexes live in [`internal/store/migrations/`](../internal/store/migrations/) as versioned SQL migrations executed under a schema-scoped PostgreSQL advisory lock:

- **Auth & audit:** `admins`, `sessions`, `audit_log`
- **Cluster & TLS:** `nodes`, `node_join_tokens`, `node_tls_certs`, `revoked_cert_serials`
- **Routing & gateways:** `external_gateways`, `chains`, `chain_hops`
- **Users, subscriptions & traffic:** `users`, `subscriptions`, `subscription_chains`, `node_traffic_state`, `node_traffic_baselines`
- **Managed mirrors & ACME:** `subscription_mirrors`, `acme_accounts`
- **Observability & alerts:** `metric_samples`, `alert_rules`, `alert_events`, `alert_mutes`
- **Settings, DNS & IP checks:** `app_settings`, `providers`, `ip_checks`

For deployment, systemd units, Docker Compose, reverse proxy configs, upgrades, and backups, see [`docs/DEPLOYMENT.md`](DEPLOYMENT.md).
