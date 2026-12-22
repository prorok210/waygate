# Waygate Architecture

System topology, proxy core model, multi-hop chain compilation, managed subscription mirrors, security guarantees, and storage overview for `waygated` (Control Plane), `waygate-agent` (Node Agent), and `web/` (Admin Web UI).

---

## 1. Components & Transport

Waygate ships as two static Linux Go binaries (`CGO_ENABLED=0`, `amd64`/`arm64`) running outside the VPN data plane:

1. **`waygated` (Control Plane):** single-instance management service backed by PostgreSQL 16+ (`pgxpool`) with three physically separated listeners:
   - **Admin/UI HTTP (`admin_listen`, default `127.0.0.1:8090`):** JSON REST API (`/api/v1/*`), SSE event stream, and embedded React/TypeScript SPA (`web/dist`).
   - **Subscription HTTP (`sub_listen`, default `127.0.0.1:8091`):** read-only subscription delivery (`/<sub_prefix>/<sub_token>`, `/healthz`) with zero admin routes.
   - **Agent Reverse-Tunnel TLS (`agent_tunnel_listen`, optional):** isolated TLS 1.3 listener accepting outbound `waygate-agent` tunnels (`ALPN "waygate-tunnel-v1"` direct mTLS + `yamux`, or `GET /agent/tunnel` WebSocket `wss://` with end-to-end inner TLS 1.3 mTLS + `yamux`) and rate-limited one-time enrollment (`GET`/`POST /agent/enroll`).
2. **`waygate-agent` (Node Agent, `--role node`):** lightweight daemon with zero database dependencies and two connection modes:
   - **`reverse` (recommended):** dials outbound to `waygated` over `tls://` or `wss://` with automatic reconnect and zero inbound management ports.
   - **`listen` (legacy/mixed):** listens directly on an mTLS HTTPS address (default `127.0.0.1:9223`).
   - **Control-Plane <-> Agent protocol:** HTTP/JSON over TLS 1.3 mTLS (`internal/proto`, `DisallowUnknownFields`) routed over `yamux` streams (`reverse`) or direct TCP (`listen`). See [`docs/API.md`](API.md) for all `/agent/v1/*` endpoints.

```text
  Clients ──► [entry node:443] (Xray / sing-box / HAProxy)
                   │ 1..16 hops: IPv4 / IPv6 / dual-stack failover / Private-Overlay (wg_ip)
                   ▼
              [next hop / egress node] ──► direct | external_gateway | blackhole

  Subscriptions ──► [reverse proxy or Managed Mirror on reverse node] ──► waygated sub_listen (127.0.0.1:8091)
  Control Plane ◄── HTTP/JSON over TLS 1.3 mTLS (reverse yamux tunnel or direct :9223) ──► waygate-agent
  Agent local   ◄── loopback APIs (Xray gRPC 127.0.0.1:10085; sing-box clash_api 127.0.0.1:9090) ──► proxy core
  Operator      ◄── SSH / VPN / HTTPS proxy ──► waygated admin_listen (127.0.0.1:8090)
```

---

## 2. Proxy Cores & Agent Supervision

`waygate-agent` embeds a `ProcessSupervisor`, `GenericCoreManager`, and `CoreController` managing at most one active proxy core under `/var/lib/waygate-agent` (`0700`/`0600`, no symlinks, no per-core systemd units). Local loopback gRPC calls to Xray (`127.0.0.1:10085`) and sing-box `v2ray_api` use Go 1.27 stdlib `h2c` HTTP/2 cleartext with 5-byte gRPC length-prefixed framing and local varint protobuf wire encoding (`internal/agent/h2cgrpc`), eliminating external `grpc` and `protobuf` runtime dependencies:

- **`none` (agent-first mode):** serves host telemetry (`/proc`/`/sys`), route probes, and managed subscription mirrors without an active proxy core.
- **`xray`:** VLESS with `xhttp`, `vision`, `ws`, `grpc`, or `httpupgrade` over REALITY, TLS (custom PEM or control-plane ACME), or loopback `none`. Validates via `xray run -test`, rolls back to `last-good.json` on failure, and supports live user sync + cumulative traffic stats via loopback `h2c` gRPC (`127.0.0.1:10085`).
- **`singbox` (`sing-box` 1.12+):** Hysteria2, TUIC, AnyTLS, and VLESS with `xray <-> sing-box` inter-hop compatibility (`vision`/`ws`/`grpc`). Validates via `sing-box check`, rolls back to `last-good.json` on failure, and collects traffic/online-IP telemetry via loopback `v2ray_api` (`127.0.0.1:10085`, over `h2c`) and `clash_api` (`127.0.0.1:9090`) when those build tags are present. Reports `supports_graceful_reload: false` honestly and treats reloads as disruptive (`reload_disruptive`).
- **`haproxy`:** L4 TCP/SNI passthrough relays and `haproxy_sni` subscription mirror forwarding (`PROXY v2` to agent loopback `:19443`). Validates via `haproxy -c -f`, applies graceful `SIGUSR2` reloads of `haproxy -W`, and rolls back to `last-good.cfg` on failure.
- **Core binary installer (`CoreInstaller`):** installs or upgrades `xray` and `sing-box` binaries without root under `/var/lib/waygate-agent/cores/<core>/versions/<ver>/` with atomic `current`/`previous` symlinks, either via `direct` GitHub Releases download or `proxy_via_cp` streamed from `waygated` over mTLS for isolated hosts.
- **Zero-downtime agent restarts:** pairing systemd `KillMode=process` with `--keep-core-on-exit` keeps the active proxy core running across agent upgrades and re-attaches via `runtime/proc.json`.

---

## 3. Universal Nodes, External Gateways & Multi-Hop Chains

Every managed node is uniform and can serve simultaneously as an entry, intermediate transit, or egress hop across different chains:

- **Node addressing & listeners:**
  - `public_domain`, `public_ipv4`, `public_ipv6`, and `publish_ipv6` (`BOOLEAN`, default `false` — keeping `false` allows IPv6 inter-hop transit without advertising IPv6 endpoints to clients).
  - **Host-native IPv4/IPv6 auto-detection & drift reporting:** `waygate-agent` inspects host network interfaces for non-private global unicast IPv4/IPv6 addresses and reports them during `join` enrollment and on `/agent/v1/health` (with reverse-tunnel peer IP fallback in `waygated`; loopback, RFC 1918, CGNAT, link-local, and ULA addresses are never recorded as public). Unspecified `public_ipv4`/`public_ipv6` fields auto-fill cleanly; when a host's public IP later changes, `waygated` preserves the configured IP, flags `ipv4_drift`/`ipv6_drift`, and lets operators apply the detected IP (with optional DNS sync) in one click from the Node Detail **IP & DNS** tab.
  - Optional Private/Overlay IP (`wg_ip` in DB/API, selected via `transit_family: "wg0"`): works over WireGuard, AmneziaWG, Tailscale, ZeroTier, cloud VPCs, or any RFC 1918 / CGNAT / ULA address without requiring a `wg0` interface name.
  - `behind_sni_mux` (`exit_sni_mux`): routes `:443` client entry through a front-end SNI mux via `acceptProxyProtocol` on loopback `direct_port` (typically `:8443`).
  - Up to 16 named `client_inbounds[]` and 16 named `transit_inbounds[]` per Xray/sing-box node for heterogeneous protocols, ports, TLS/ACME, or CDN profiles.
- **External gateways (`external_gateways`):** encrypted outbound proxies (`vless`, `vmess`, `trojan`, `shadowsocks`, `socks`, `http`, `wireguard`) validated against private/loopback targets, probed in an isolated temporary core sandbox on an agent, and attachable as intermediate hops or chain egress.
- **Chain invariants (`1..16` ordered hops):**
  - Hop `0` is always a managed `'node'` (client entry); hops `1..15` may mix `'node'` and `'gateway'` hops with zero duplicate nodes or gateways (`ON DELETE RESTRICT` prevents deleting in-use nodes/gateways).
  - Egress modes: `direct` (freedom or trailing gateway hops), `gateway` (exits through `chains.gateway_id`), or `blackhole` (blocked and excluded from subscriptions).
  - Inter-hop `transit_family` on node hops (`hop_order > 0`): `ipv4`, `ipv6`, `ipv6_prefer`, `ipv4_prefer` (dual-stack failover via HAProxy `backup` or Xray `balancers`/`observatory`, surfacing `DEGRADED` status when primary fails), `wg0` (Private/Overlay, forbidden immediately after a `gateway` hop), and `auto` on gateway hops. Node hops also support `transit_inbound_tag` and `fallback_transit_inbound_tag`.
- **Single-count traffic accounting:** entry hops (`hop_order = 0`) register clients as `<xray_email>#c<chainID>`; downstream managed hops authenticate only the upstream hop via per-hop `transit_uuid`, not per-user accounts. `waygated` strips `#c<chainID>` and reconciles cumulative baselines atomically in PostgreSQL so multi-hop traffic is counted exactly once.
- **Single-pass graph compilation, wave-parallel DAG apply & probing:** `internal/topology` compiles a cluster snapshot once in `O(N + C + B)` into a core-agnostic `CompiledCluster` IR (importing only stdlib, `internal/proto`, and `internal/upstream` for neutral gateway specs, with zero imports of `xray`, `core`, `driver/*`, `store`, or `server`). Isolated core drivers (`internal/driver/{xray,singbox,haproxy}`) render node artifacts natively behind neutral `internal/core` contracts, while domain services live in `internal/service/*` outside `cmd/waygated` and perform external DNS/SSRF resolution before acquiring `WithTopologyTx` (with strict fail-closed cache verification inside the transaction). Consecutive `'gateway'` hops compile into `dialerProxy` chains validated for acyclicity. Structural changes are staged (`GET /api/v1/cluster/pending`) and pushed (`POST /api/v1/cluster/apply`) using per-node locks and wave-parallel reverse topological order (`exit -> relay -> entry`, bounded `errgroup` concurrency cap 16), isolating failed downstream branches without blocking independent healthy waves: full apply returns `200 ClusterApplyResponse`, while partial failures return `502 ErrorEnvelope` diagnostics carrying sanitized `applied_nodes`, `applied_count`, `failed_nodes`, and `skipped_nodes` alongside partial apply audit records. Background health telemetry and failed config pushes update `nodes.observed_config_hash` separately from pushed `nodes.last_config_hash` (and `Store.UpdateNode` leaves runtime telemetry columns untouched) to avoid ABA and lost-update races. Stepwise probes (`POST /api/v1/chains/{id}/probe`) verify every transition and optionally run bounded TLS payload-transfer checks to detect mid-stream DPI stalls.

---

## 4. Subscriptions & Managed Subscription Mirrors

- **Read-only subscription endpoint (`GET/HEAD /<sub_prefix>/<sub_token>`):** renders `vless` (base64 URI list), `singbox` (1.12+ JSON), `clash` (Clash/Mihomo YAML), `xray` (client JSON), `json` (metadata), and a self-contained `html` portal (zero external CDNs, inline SVG QR, copy & deep-link actions) with `Subscription-Userinfo` headers, backed by an in-memory TTL/revision-cached `SubProvider` invalidated on node, chain, gateway, and mirror mutations.
- **Managed Subscription Mirrors (core anti-censorship feature):** reverse-tunnel nodes can host HTTPS subscription mirrors managed from a single **Subscriptions -> Mirrors** console (Managed mirrors, Manual fallback URLs, and Defaults & DNS Zones; legacy `/settings?tab=mirrors` bookmarks redirect automatically). Requests arriving at a mirror are proxied over the mTLS `yamux` tunnel to `waygated`'s read-only `sub_listen` handler (zero Admin API exposure, outside the VPN data plane). Dedicated per-node and server-wide `SubProxy` stream budgets isolate mirror traffic from control-plane RPC streams, shedding excess bursts fail-fast to a bounded `stale-if-error` cache (up to 7 days) so subscriptions stay reachable during traffic spikes or transient control-plane interruptions.
  - **Listen modes:** `dedicated_port` (any free port on `none`/`haproxy`, non-conflicting TCP port on `xray`/`singbox`, allowing UDP-only inbounds on `:443`) or `haproxy_sni` on `:443` (HAProxy forwards matching SNI via `PROXY v2` to agent loopback `:19443`).
  - **Certificates & failover:** unified in `internal/certs`, supporting custom PEM or centralized ACME (`dns01` with authoritative NS TXT propagation verification, `alpn01` on `:443` with strict port-443 collision checks), decoupled health-check and 30-day renewal loops (so slow ACME renewals never stall health probing), optional Cloudflare Auto-DNS sync, 3-failure hysteresis (`active -> degraded -> error`), and automatic merging into subscription mirror feeds.

---

## 5. Security Model

- **Admin authentication & RBAC:** fail-closed 3-role RBAC (`owner` / `operator` / `viewer`) with atomic last-owner protection and case-insensitive unique usernames, Argon2id password hashing (bounded concurrency semaphore), random 32-byte session tokens stored only as SHA-256 hex in PostgreSQL, `HttpOnly; SameSite=Strict` cookies, `Origin`/`Sec-Fetch-Site` + `X-Waygate-CSRF` enforcement on all unsafe methods, split rate limiters (auth IP with IPv6 `/64` bucketing, per-username exponential login backoff, per-admin step-up and `/notify/test`), optional TOTP 2FA with replay protection and recovery codes, step-up verification (10-minute session grace window), session-bound SSE disconnection on revocation/expiry/role change, and redacted `audit_log` (`internal/redact`).
- **mTLS, strict pinning & live revocation:** internal ECDSA P-256 CA, TLS 1.3 `RequireAndVerifyClientCert`, CN/SAN identity binding, persistent serial revocation (`revoked_cert_serials` via `POST /api/v1/nodes/{id}/pki/revoke` or `waygated pki revoke` with live PostgreSQL `LISTEN/NOTIFY` tunnel termination), strict `--ca-sha256` fingerprint pinning during `waygate-agent join` (zero system CA fallback on `tls://`; `GET /agent/enroll` + ephemeral ECDH P-256 / HKDF-SHA256 / AES-256-GCM end-to-end encrypted enrollment payload on `wss://`), and `SIGHUP` certificate hot-reload.
- **Encryption at rest:** all 10 encrypted database columns (9 `*_enc` columns plus encrypted `admins.recovery_hashes_json`) use `v2:<kid>` AES-256-GCM envelope encryption bound to canonical `(table, column, row_id)` AAD using `/var/lib/waygate/master.key` (`0600`), with transparent legacy `v1:` read compatibility, opt-in `crypto.strict_v2`, optional `WAYGATE_PREVIOUS_MASTER_KEY_PATH` rollover, and crash-safe atomic single-transaction key rotation via `waygated crypto rotate-key`.
- **Outbound & filesystem hardening:** SSRF, DNS-rebinding, and redirect guards on external integrations and probes; private/loopback/CGNAT CIDR blocking in core routing rules; symlink refusal, owner-UID verification, and `0700`/`0600` permissions on secret and runtime paths. See [`docs/SECURITY_MODEL.md`](SECURITY_MODEL.md) for the full threat model and invariants.

---

## 6. Monitoring, Alerts, Telegram & DNS

- **Telemetry, alerts & retention (`internal/metrics`):** preloads cluster topology once per collection cycle, polls agents every 15-30s, stores `metric_samples` (with a generated `sampled_at TIMESTAMPTZ` column and default 14-day retention pruned in bounded chunks), broadcasts live updates over SSE, and evaluates rules across 14 metrics (`cpu_pct`, `mem_used_pct`, `net_rx_bps`, `net_tx_bps`, `disk_used_pct`, `load1`, `node_down`, `xray_down`, `transit_down`, `transit_degraded`, `ip_unhealthy`, `cert_expiry_days`, `mirror_down`, `mirror_cert_expiry_days`) with scoped alert mutes, partial-unique deduplication on firing rule alerts, bounded asynchronous alert notification delivery cleanly drained on shutdown, and optional inbound security webhooks. Periodic retention jobs also prune `audit_log` (90 days) and resolved `alert_events` (30 days, preserving active firing alerts) in bounded batches.
- **Telegram (`internal/notify`):** delivers firing/resolved alert notifications, serves 5 read-only bot commands (`/start`, `/help`, `/status`, `/nodes`, `/alerts`), and supports `From.ID`-verified (`allowed_user_ids`) alert muting with zero cluster-mutating callbacks.
- **Host IP health & DNS sync (`internal/ipmgmt`, `internal/sync`):** runs periodic and on-demand node IP reachability checks (`ip_checks`), tracks host-native detected IPv4/IPv6 drift, and synchronizes Cloudflare DNS A/AAAA records and ACME DNS-01 TXT records.

---

## 7. PostgreSQL Storage Overview

Authoritative table definitions, columns, constraints, and indexes live in [`internal/store/migrations/`](../internal/store/migrations/) — **12 versioned migrations** (`0001_init.sql` through `0012_admin_username_ci_unique.sql`) running under a schema-scoped `pg_advisory_lock` across **24 domain tables** (plus `schema_migrations`):

- **Auth & audit (3):** `admins` (with RBAC `role`), `sessions`, `audit_log`
- **Cluster & TLS (4):** `nodes`, `node_join_tokens`, `node_tls_certs`, `revoked_cert_serials`
- **Routing & gateways (3):** `external_gateways`, `chains`, `chain_hops`
- **Users, subscriptions & traffic (5):** `users`, `subscriptions`, `subscription_chains`, `node_traffic_state`, `node_traffic_baselines`
- **Managed mirrors & ACME (2):** `subscription_mirrors`, `acme_accounts`
- **Observability & alerts (4):** `metric_samples`, `alert_rules`, `alert_events`, `alert_mutes`
- **Settings, DNS & IP checks (3):** `app_settings`, `providers`, `ip_checks`

For deployment, systemd units, Docker Compose, and backups, see [`docs/DEPLOYMENT.md`](DEPLOYMENT.md).
