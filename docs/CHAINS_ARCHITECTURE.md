# Waygate Multi-Hop Chains & Universal Nodes Architecture

This document defines the architecture, data model invariants, Xray graph synthesis rules, and operational model for Waygate **Universal Nodes**, **External Gateways**, and **Polymorphic Multi-Hop Chains** (`1..16` ordered hops).

---

## 1. Architecture Overview

- **Versioned PostgreSQL Schema (`internal/store/migrations/0001_init.sql`):**
  - Squashed PostgreSQL initialization across all 23 domain tables (`admins`, `sessions`, `providers`, `nodes`, `users`, `subscriptions`, `app_settings`, `external_gateways`, `chains`, `chain_hops`, `subscription_chains`, `metric_samples`, `alert_rules`, `alert_events`, `alert_mutes`, `ip_checks`, `ip_rotations`, `audit_log`, `node_join_tokens`, `subscription_mirrors`, `acme_accounts`, `node_traffic_state`, `node_traffic_baselines`) plus `schema_migrations`.
  - Universal `nodes` have no legacy role partitioning, target-exit pinning, or slot-port JSON maps.
  - Subscriptions bind explicitly to multi-hop chains via `subscription_chains` (`chain_ids`).
- **Graph Xray Config Generation, `dialerProxy` Chaining & Dual-Stack Prefer / IPv6 / Private & Overlay Transit:**
  - Compiles arbitrary `1..16` hop chains mixing managed `node` hops and external `gateway` hops (`streamSettings.sockopt.dialerProxy`) into per-node Xray inbounds, transit listeners, outbounds, native balancers/observatory, and fail-closed routing rules.
  - Supports inter-hop `transit_family`: `ipv4` (default), `ipv6`, `ipv6_prefer`, `ipv4_prefer` (dual-stack public transit with native failover: HAProxy `backup` + health checks on L4 edges, Xray `routing.balancers` (`leastPing` + `fallbackTag`) + root `observatory` on Xray edges), `wg0` (Private / Overlay IP transit between managed nodes over WireGuard, AmneziaWG, Tailscale, ZeroTier, cloud VPC, or any RFC 1918 / CGNAT / ULA network — neither Xray nor HAProxy binds to a `wg0` interface name; the `wg0` enum value and `wg_ip` column are preserved for backward compatibility), and `auto` (gateway hops).
  - Reconciles managed nodes in reverse topological order (downstream managed nodes before upstream managed nodes, spanning across intermediate gateway hops).
- **Gateways & Chains API + Embedded Web UI:**
  - Exposes CRUD + stepwise probe endpoints strictly via `/api/v1/gateways*` and `/api/v1/chains*` plus subscription chain bindings (`docs/openapi.yaml`).
  - Embedded TypeScript SPA provides Universal Nodes management, External Gateways management & live probing, interactive puzzle `1..16` hop Chain builder (`node`/`gateway` blocks, `transit_family`, `entry_port`, `egress_mode`), animated stepwise probe diagnostics, and Subscription chain assignment, covered by Vitest and Playwright E2E tests.

---

## 2. Domain Model & Invariants

### 2.1. Universal Nodes (`nodes`)
Every managed server running `waygate-agent` is a uniform node capable of acting as an entry hop, intermediate transit hop, final egress hop, or any combination across different chains simultaneously:
- `publish_ipv6` (`0 | 1`, default `0`): controls whether the node's `public_ipv6` is advertised as a client-facing subscription endpoint. Keeping `publish_ipv6 = 0` allows a node to use `public_ipv6` strictly for IPv6 inter-hop transit or IP health checks without exposing an IPv6 endpoint to clients.
- `wg_ip` (`TEXT`, default `''`): optional Private / Overlay IPv4/IPv6 address (RFC 1918, CGNAT `100.64.0.0/10`, or ULA `fd00::/8` — e.g., WireGuard, AmneziaWG, Tailscale, ZeroTier, or cloud VPC) used when a downstream hop accepts Private / Overlay transit (`transit_family: "wg0"`). No specific OS interface name is required.
- `behind_sni_mux` (backed by `exit_sni_mux` column in PostgreSQL and `exit_sni_mux` / `behind_sni_mux` aliases in the API): when `true`, client-facing entry on hop 0 with `entry_port: 0` or `entry_port: 443` is fronted equivalently by `sni_mux` using `acceptProxyProtocol: true` on `direct_port` (typically `127.0.0.1:8443` / `[::1]:8443`), sharing a single listener group (`client-v4`/`client-v6`) while subscriptions and IP health checks still advertise/probe public port `443`. Setting `entry_port == direct_port` (when not `0`/`443`) on such an entry node is rejected fail-closed (`400 bad_request` on chain create/update, `409 conflict` on node update) to avoid conflicting with the reserved `sni_mux` loopback port; other non-zero `entry_port` values bind a dedicated public listener bypassing `sni_mux`.
- `transit_transport` (`'xhttp' | 'vision'`, default `'xhttp'`): selects the inter-hop transport for public REALITY transit (`ipv4` / `ipv6`) targeting this node — either `VLESS + XHTTP + REALITY` (`xhttp`) or `VLESS + TCP + xtls-rprx-vision + REALITY` (`vision`), automatically matched on both the target node's public transit inbound(s) and upstream sending nodes' hop outbounds (including with `sockopt.dialerProxy`). Private / Overlay transit (`transit_family: "wg0"` / `transit-wg`, `security: "none"`) always remains `xhttp` with empty `flow` because Xray-core rejects `xtls-rprx-vision` without TLS/REALITY.

### 2.2. External Gateways (`external_gateways`)
External outbound proxies/tunnels managed via `/api/v1/gateways*`:
- Globally unique `name`.
- `protocol` in `('vless', 'vmess', 'trojan', 'shadowsocks', 'socks', 'http', 'wireguard')`.
- `config_enc`: encrypted opaque outbound payload (`v1:<base64>`), never returned in API responses or logs.
- Probe status (`last_probe_ok`, `last_probe_rtt_ms`, `last_probe_egress_ip`, `last_probe_at`, `last_probe_error`).
- Referenced by both `chains.gateway_id` and `chain_hops.gateway_id` with `ON DELETE RESTRICT` (deleting a gateway in use fails closed with `ErrConflict` / HTTP `409`).

### 2.3. Polymorphic Chains & Hops (`chains`, `chain_hops`)
A `Chain` defines an ordered, acyclic path of `1..16` polymorphic hops (`node` and `gateway`) plus an egress disposition on the final segment:
- **Hop count:** `1 <= len(hops) <= 16` (`store.MaxChainHops = 16`).
- **Contiguous ordering:** `hop_order` MUST be contiguous `0 .. len(hops)-1` (`CHECK (hop_order >= 0 AND hop_order <= 15)` and `UNIQUE(chain_id, hop_order)`).
- **Polymorphic hop kind (`kind`):**
  - `'node'`: `node_id IS NOT NULL AND gateway_id IS NULL`. `hop_order = 0` MUST always be `'node'` (client entry + `#c<chainID>` accounting).
  - `'gateway'`: `gateway_id IS NOT NULL AND node_id IS NULL` (`hop_order > 0` only).
- **Acyclicity (no duplicate nodes or gateways):** partial unique indexes `UNIQUE(chain_id, node_id) WHERE node_id IS NOT NULL` and `UNIQUE(chain_id, gateway_id) WHERE gateway_id IS NOT NULL` guarantee no node or gateway repeats in the same chain; in `'gateway'` egress mode, hop `gateway_id` values also MUST NOT duplicate `chains.gateway_id`.
- **Deletion protection:** `chain_hops.node_id REFERENCES nodes(id) ON DELETE RESTRICT` and `chain_hops.gateway_id REFERENCES external_gateways(id) ON DELETE RESTRICT`; deleting a referenced node or gateway fails closed with `ErrConflict`.
- **`entry_port`:** `0..65535` (`0` = hop 0's default client port, `443` publicly or HAProxy `default_listen_port`; `1..65535` = explicit client port on hop 0). On an Xray entry node with `behind_sni_mux = true`, `entry_port: 0` and `entry_port: 443` are treated equivalently (single deduplicated loopback listener on `direct_port` with `acceptProxyProtocol: true`, advertising public port `443`), `entry_port == direct_port` (when not `0`/`443`) is rejected fail-closed, and other non-zero ports bind dedicated public listeners bypassing `sni_mux`.
- **`egress_mode` & `gateway_id`:**
  - `'direct'`: final segment exits directly via Xray `freedom` outbound (or through the trailing `gateway` hop(s) if the last hop is a `'gateway'`); `chains.gateway_id` MUST be `NULL`.
  - `'gateway'`: final segment exits through `external_gateways(id)` (`egress-c<chainID>`, dialed via any trailing `gateway` hop(s)); `chains.gateway_id` MUST be non-NULL (`> 0`).
  - `'blackhole'`: chain is blocked at egress (and excluded from client subscriptions); `chains.gateway_id` MUST be `NULL`.
- **`transit_family`:**
  - On entry hop (`hop_order = 0`): has no incoming transit edge; MUST be omitted/empty on chain create/update API inputs (`POST /api/v1/chains`, `PATCH /api/v1/chains/{id}`), otherwise rejected with HTTP `400 bad_request` (stored internally as `'ipv4'`).
  - On `'node'` hops (`hop_order > 0`): `'ipv4'` (default) | `'ipv6'` | `'ipv6_prefer'` | `'ipv4_prefer'` | `'wg0'` (Private / Overlay IP). Specifies how the preceding managed node dials `node[i]` (`public_ipv4`, `public_ipv6`, dual-stack primary + native fallback, or Private / Overlay `wg_ip`). Prefer modes (`ipv6_prefer` / `ipv4_prefer`) require both `public_ipv4` and `public_ipv6` on the target node and (when preceded by a managed node) on the preceding node; downstream Xray nodes bind dual-stack transit / L4 listeners (`transit` / `client-l4`, or split `-v4` + `-v6` alongside Private / Overlay `wg0`). When primary fails and fallback succeeds, chain probes (`POST /api/v1/chains/{id}/probe`), background `ClusterSyncer` snapshots (`transit_degraded`), `transit_degraded` alerts, SSE metrics, Telegram, and the Web UI honestly report `DEGRADED` status instead of masking the outage as healthy. A `'node'` hop immediately following a `'gateway'` hop MUST NOT use `'wg0'`.
  - On `'gateway'` hops: normalized to `'auto'` (external gateways dial using their encrypted outbound config).
- **`transit_uuid`:** empty (`''`) for `hop_order = 0` and all `'gateway'` hops; MUST be a non-empty UUID (RFC 4122 UUIDv4 generated on creation) for every `'node'` hop with `hop_order > 0`.

---

## 3. Xray Graph, Traffic Accounting, `dialerProxy` & Reconcile Safety

### 3.1. Per-Chain `client_uuid` & `#c<chainID>` Traffic Accounting (No Double Counting)
- `subscription_chains(subscription_id, chain_id)` stores a per-chain `client_uuid` (migrated subscriptions preserve `subscriptions.vless_uuid`; newly bound chains may share or isolate UUIDs).
- On a chain's **entry hop (`hop_order = 0`, always `'node'`)**, each enabled client inbound registers the user with Xray email `<xray_email>#c<chainID>` (for example `alice/phone#c12`).
- **Intermediate and final managed `'node'` hops (`hop_order > 0`)** authenticate the preceding node via the per-hop `transit_uuid` (`transit-c<chainID>-h<hop_order>` — protected alongside `egress-*` and `chain-*` prefixes), **not** per-user identities.
- When `waygated` polls Xray `StatsService` (`user>>><email>>>>traffic>>>uplink|downlink`), it strips `#c<chainID>` to attribute bytes to the owning `subscription`. Because user-tagged accounting exists solely on `hop_order = 0`, multi-hop traffic is counted **exactly once** regardless of chain length (`1..16` hops).

### 3.2. `dialerProxy` Compilation & Reverse Topological Reconcile Order
- On managed node `H_i`, any consecutive external `'gateway'` hops `[r .. m]` immediately following `H_i` emit canonicalized outbounds tagged `gw-c<chainID>-h<hop_order>` where each `gw-c<id>-h<k>` after the first sets `streamSettings.sockopt.dialerProxy = "gw-c<id>-h<k-1>"`.
- The following target — either the next managed node outbound `hop-c<chainID>-h<j>`, the chain egress gateway `egress-c<chainID>`, or (when `egress_mode = 'direct'` after trailing gateways) direct routing to `gw-c<chainID>-h<m>` — sets `streamSettings.sockopt.dialerProxy = "gw-c<chainID>-h<m>"`.
- `ValidateDialerProxyGraph` verifies every `dialerProxy` target tag exists with zero self-loops or cycles; user-supplied `dialerProxy` / `proxySettings` inside external gateway configs remain strictly forbidden.
- When pushing updated Xray configurations across the cluster, `xray.TopologicalNodeOrder` skips `'gateway'` hops so reverse topological dependencies span `Node A -> Gw... -> Node B` (downstream managed nodes are pushed before upstream managed nodes).

### 3.3. Fail-Closed Validation & Stepwise Probing
1. **Store layer (`internal/store`):** enforces `1 <= len(Hops) <= 16`, contiguous `HopOrder 0..len-1`, `hop 0` = `'node'`, unique `NodeID`s, unique `GatewayID`s across `chain_hops` and `chains.gateway_id`, `'wg0'` forbidden after `'gateway'`, valid `TransitFamily` (`'auto'` on gateways), non-empty `TransitUUID` only on `'node'` hops with `HopOrder > 0`, `GatewayID != nil` iff `EgressMode == "gateway"`, `ON DELETE RESTRICT` conflicts (`ErrConflict`) on nodes/gateways in use, and atomic transactional replacement for hops and subscription bindings.
2. **Graph / Xray compiler (`internal/xray/chains.go`, `internal/xray/validate.go`):** fails closed if any hop node is disabled/missing required address for `transit_family`, if `entry_port` conflicts on the same node, if a chain references an invalid/missing gateway, or if `dialerProxy` references form an invalid or cyclic graph.
3. **Agent apply & gateway-assisted probing (`waygate-agent`, `internal/sync`, `waygated`):**
   - `waygate-agent` implements a core-agnostic `CoreManager` interface (`xray` and `haproxy`) via `/agent/v1/core/{config,validate,restart}` while keeping `/agent/v1/xray/*` backward-compatible on `xray` nodes (returning `409 Conflict` on `haproxy` L4 passthrough nodes).
   - **`XrayManager` (`core_type = "xray"`):** writes config atomically (`0600` or `0640` with `xray_group_readable`), validates with `xray run -test -c <tmp.json>`, verifies process + gRPC readiness after restart, and rolls back to `last-good.json` on failure.
   - **`HAProxyManager` (`core_type = "haproxy"`):** validates candidate configs in a `0600` temp file (`haproxy -c -f <tmp>`, always deleted), refuses symlinks, backs up the active config to `last-good.cfg`, atomically writes `/etc/haproxy/haproxy.cfg` with `0640` permissions, executes graceful `systemctl reload haproxy` when active (else `systemctl restart haproxy`), verifies health + `haproxy -v` + systemd `InvocationID`/`MainPID`, and rolls back to `last-good.cfg` on failure.
   - **Systemd & Polkit host requirement:** `waygate-agent.service` retains `NoNewPrivileges=yes` and `RestrictSUIDSGID=yes`; HAProxy host provisioning must grant `waygate-agent` write access to `/etc/haproxy` (`0750`, config `0640`) via `ReadWritePaths=/etc/haproxy /var/lib/waygate-agent` and a narrow Polkit rule on `org.freedesktop.systemd1.manage-units` allowing `waygate-agent` only `start`, `stop`, `restart`, and `reload` on `xray.service` and `haproxy.service`.
   - `ProbeTransitRequest` accepts optional `dialer_outbound_json` or `dialer_chain_json` (mutually exclusive) and `ProbeUpstreamRequest` accepts `dialer_chain_json`, allowing both background `TransitOK` health checks and `POST /api/v1/chains/{id}/probe` to probe `Node -> Gw`, `Gw_k -> Gw_{k+1}`, `Gw_m -> Node`, and trailing `gateway_id` transitions accurately inside isolated `0700` Xray sandboxes.
   - In `ProbeChain`, when an earlier gateway transition from an anchoring managed node fails, dependent gateway-assisted transitions in that segment are marked `ok: false, skipped: true` while subsequent independent managed node segments continue probing.
