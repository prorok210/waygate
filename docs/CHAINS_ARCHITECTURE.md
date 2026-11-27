# Waygate Multi-Hop Chains & Universal Nodes Architecture

This document defines the target architecture, data model invariants, migration guarantees, Xray graph synthesis rules, and phased rollout plan for Waygate **Universal Nodes**, **External Gateways**, and **Multi-Hop Chains** (`1..4` managed hops).

---

## 1. Rollout Phases

### Phase 1 — Backend Core, Lossless `0007` Migration, Graph Xray & Compat Shim
- **Storage & Lossless Migration (`0007_universal_nodes_and_chains.sql`):**
  - Rebuilds `nodes` (and all 4 FK-referencing tables: `metric_samples`, `alert_events`, `ip_checks`, `ip_rotations`) under `PRAGMA foreign_keys = ON` so `role` defaults to `'node'` (`'node' | 'exit' | 'relay'`), adding `publish_ipv6` and `wg_ip`.
  - Introduces `external_gateways`, `chains`, `chain_hops`, and `subscription_chains`.
  - Migrates all `upstreams` -> `external_gateways`, v6 relay-to-exit `egress_slots` -> 2-hop `chains`, v6 `exit` nodes -> 1-hop direct `chains`, and `subscriptions` -> `subscription_chains` preserving `vless_uuid`.
  - Keeps legacy tables (`upstreams`, `egress_slots`, `upstream_history`) and legacy columns (`nodes.role`, `nodes.target_exit_node_id`, `nodes.relay_slot_ports_json`, `subscriptions.assigned_slot`, `subscriptions.allow_direct`) intact for Phase 1 compatibility.
- **Graph Xray Config Generation & IPv6/wg0 Transit:**
  - Compiles arbitrary 1..4 hop chains into per-node Xray inbounds, transit listeners, outbounds, and fail-closed routing rules.
  - Supports inter-hop `transit_family`: `ipv4` (default), `ipv6`, and `wg0` (WireGuard overlay).
  - Reconciles nodes in reverse topological order (downstream hops before upstream hops).
- **Gateways/Chains Admin API & Phase 1 Compatibility Shim:**
  - Exposes CRUD + probe endpoints for `/api/v1/gateways*` and `/api/v1/chains*` plus subscription chain bindings.
  - Preserves Phase 1 compat endpoints (`/api/v1/slots*`, legacy `role`, `assigned_slot`, `allow_direct`) mapped cleanly onto the underlying chains model.

### Phase 2 — Web UI & Playwright E2E
- Delivered after `feat/ui-deep-refactor` merges:
  - Universal Nodes UI (`role` optional/informational, `publish_ipv6`, `wg_ip`, `behind_sni_mux`).
  - External Gateways management & live probe UI.
  - Visual Chain builder (1..4 hops, `transit_family` selector, `entry_port`, `egress_mode`) and Subscription chain assignment UI.
  - Full Playwright E2E coverage against live `waygated`.

### Phase 3 — Legacy Compat Shim & Schema Removal
- Once Phase 2 Web UI and all API consumers operate exclusively on Universal Nodes, External Gateways, and Chains:
  - Remove `/api/v1/slots*` compat handlers and legacy `role` / `assigned_slot` / `allow_direct` translation shims.
  - Drop `upstreams`, `egress_slots`, `upstream_history`, and legacy columns (`nodes.target_exit_node_id`, `nodes.relay_slot_ports_json`, `subscriptions.assigned_slot`, `subscriptions.allow_direct`) in a dedicated cleanup migration.

---

## 2. Domain Model & Invariants

### 2.1. Universal Nodes (`nodes`)
Every managed server running `waygate-agent` is a uniform node capable of acting as an entry hop, intermediate transit hop, final egress hop, or any combination across different chains simultaneously:
- `role`: `'node' | 'exit' | 'relay'` (defaults to `'node'` for newly created universal nodes; `'exit'` and `'relay'` remain valid during Phase 1 compat).
- `publish_ipv6` (`0 | 1`, default `0`): controls whether the node's `public_ipv6` is advertised as a client-facing subscription endpoint. Keeping `publish_ipv6 = 0` allows a node to use `public_ipv6` strictly for IPv6 inter-hop transit or IP health checks without exposing an IPv6 endpoint to clients.
- `wg_ip` (`TEXT`, default `''`): optional WireGuard `wg0` overlay IPv4/IPv6 address used when a downstream hop accepts `wg0` transit.
- `behind_sni_mux` (backed by `exit_sni_mux` column in Phase 1): when `1`, client-facing entry on port `443` is fronted by `sni_mux` using `acceptProxyProtocol: true` on `direct_port` (typically `127.0.0.1:8443` / `[::1]:8443`), while subscriptions still advertise port `443`.

### 2.2. External Gateways (`external_gateways`)
External outbound proxies/tunnels decoupled from numbered slots:
- Globally unique `name`.
- `protocol` in `('vless', 'vmess', 'trojan', 'shadowsocks', 'socks', 'http', 'wireguard')`.
- `config_enc`: encrypted opaque outbound payload (`v1:<base64>`), never returned in API responses or logs.
- Probe status (`last_probe_ok`, `last_probe_rtt_ms`, `last_probe_egress_ip`, `last_probe_at`, `last_probe_error`).
- Referenced by `chains.gateway_id` with `ON DELETE RESTRICT` (deleting a gateway in use fails closed with `ErrConflict` / HTTP `409`).

### 2.3. Chains & Hops (`chains`, `chain_hops`)
A `Chain` defines an ordered, acyclic path of `1..4` managed nodes plus an egress disposition on the final hop:
- **Hop count:** `1 <= len(hops) <= 4`.
- **Contiguous ordering:** `hop_order` MUST be contiguous `0 .. len(hops)-1` (`CHECK (hop_order >= 0 AND hop_order <= 3)` and `UNIQUE(chain_id, hop_order)`).
- **Acyclicity (no duplicate nodes):** `UNIQUE(chain_id, node_id)` guarantees a node cannot appear more than once in the same chain.
- **Node deletion protection:** `chain_hops.node_id REFERENCES nodes(id) ON DELETE RESTRICT`; deleting a node referenced by any chain hop fails closed with `ErrConflict`.
- **`entry_port`:** `0..65535` (`0` = hop 0's default client port, `443` publicly; `1..65535` = dedicated client inbound port on hop 0).
- **`egress_mode` & `gateway_id`:**
  - `'direct'`: final hop exits directly via Xray `freedom` outbound; `gateway_id` MUST be `NULL`.
  - `'gateway'`: final hop exits through `external_gateways(id)`; `gateway_id` MUST be non-NULL (`> 0`).
  - `'blackhole'`: chain is blocked at egress (and excluded from client subscriptions); `gateway_id` MUST be `NULL`.
- **`transit_family`:** `'ipv4'` (default) | `'ipv6'` | `'wg0'`. Specifies how `hop_order = i-1` dials `hop_order = i`:
  - `'ipv4'` -> `node[i].public_ipv4`
  - `'ipv6'` -> `node[i].public_ipv6`
  - `'wg0'` -> `node[i].wg_ip`
- **`transit_uuid`:** empty (`''`) for `hop_order = 0`; MUST be a non-empty UUID (RFC 4122 UUIDv4 generated on migration/creation) for every `hop_order > 0`.

### 2.4. Legacy Slot Distinguishability Convention (`legacy_slot`)
During migration `0007` and Phase 1 compatibility:
- Migrated **2-hop `relay -> exit`** chains carry `legacy_slot = egress_slots.slot` (`0, 1, 2, ...`).
- Migrated **1-hop direct `exit`** chains carry `legacy_slot = NULL`.
- Because `legacy_slot = 0` belongs exclusively to migrated slot-0 relay chains and `legacy_slot IS NULL` identifies 1-hop exit chains, migrating `subscriptions` preserves exact v6 semantics:
  - `subscriptions.assigned_slot` binds to chains where `chains.legacy_slot = subscriptions.assigned_slot`.
  - `subscriptions.allow_direct = 1` additionally binds to migrated 1-hop exit chains (`chains.legacy_slot IS NULL` and `hop_count = 1`).
  - A subscription with `assigned_slot = 0` and `allow_direct = 0` is **never** bound to 1-hop direct exit chains.

---

## 3. Xray Graph, Traffic Accounting & Reconcile Safety

### 3.1. Per-Chain `client_uuid` & `#c<chainID>` Traffic Accounting (No Double Counting)
- `subscription_chains(subscription_id, chain_id)` stores a per-chain `client_uuid` (migrated subscriptions preserve `subscriptions.vless_uuid`; newly bound chains may share or isolate UUIDs).
- On a chain's **entry hop (`hop_order = 0`)**, each enabled client inbound registers the user with Xray email `<xray_email>#c<chainID>` (for example `alice/phone#c12`).
- **Intermediate and final transit hops (`hop_order > 0`)** authenticate the previous hop exclusively via the per-hop `transit_uuid` (`transit-c<chainID>-h<hop_order>` — protected alongside `egress-*` and `chain-*` prefixes), **not** per-user identities.
- When `waygated` polls Xray `StatsService` (`user>>><email>>>>traffic>>>uplink|downlink`), it strips `#c<chainID>` to attribute bytes to the owning `subscription`. Because user-tagged accounting exists solely on `hop_order = 0`, multi-hop traffic is counted **exactly once** regardless of chain length (`1..4` hops).

### 3.2. Reverse Topological Reconcile Order
- When pushing updated Xray configurations across the cluster, `waygated` reconciles nodes in **reverse topological order** (downstream hops with higher `hop_order` before upstream hops with lower `hop_order`, with exit-only nodes before relay/entry nodes).
- This ensures downstream transit listeners and `transit_uuid` client entries are active on node `i` before node `i-1` starts routing client traffic into `transit-hop` outbounds.

### 3.3. Fail-Closed Validation
1. **Store layer (`internal/store`):** enforces `1 <= len(Hops) <= 4`, contiguous `HopOrder 0..len-1`, unique `NodeID`s, valid `TransitFamily`, non-empty `TransitUUID` for `HopOrder > 0`, `GatewayID != nil` iff `EgressMode == "gateway"`, `ON DELETE RESTRICT` conflicts (`ErrConflict`) on nodes/gateways in use, and atomic transactional replacement for hops and subscription bindings.
2. **Graph / Xray compiler (`internal/xray/chains.go`):** fails closed if any hop node is disabled/missing required address for `transit_family` (`public_ipv4`, `public_ipv6`, or `wg_ip`), if `entry_port` conflicts on the same node, or if a chain references an invalid/missing gateway.
3. **Agent apply (`waygate-agent`):** writes config atomically (`0600`), validates with `xray run -test -c <tmp.json>`, checks process health after reload, and rolls back to `last-good.json` on failure.
