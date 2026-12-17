# Issue #261 Design Spec — Node Core Inbounds & Chain Inbound Selection

**Date:** 2026-12-17  
**Branch:** `feat/261-node-core-inbounds`  
**Base:** `origin/main` (`0099d95d`)  
**Scope:** Support multiple client transports / security profiles on a single Xray node by declaring named `client_inbounds[]` in Node Core configuration and selecting the target inbound on Chains, with a core-agnostic `ClientInboundProvider` foundation ready for `#263` (`sing-box`: Hysteria2 / TUIC / AnyTLS / VLESS).

---

## 1. Architectural Decision & Critic Resolutions

Instead of duplicating per-chain transport/TLS overrides inside chains, client listener profiles live on the **Node Core** (where ports, PEM certificates, REALITY keys, and loopback bindings physically belong), while each **Chain** simply selects a `client_inbound_tag` on its terminating node (`""` = node's primary/default inbound).

### Critical Adversarial Review Findings Resolved Upfront
1. **Strict `entry_port == 0` for direct named-inbound chains:** Direct chains (`terminatingIdx == 0`) with `client_inbound_tag != ""` strictly require `entry_port == 0` (rejecting non-zero with `400`). This eliminates circular `409 Conflict` lockouts when changing an inbound's `port`, `behind_sni_mux`, or `security_mode` later. Behind HAProxy (`terminatingIdx > 0`), `entry_port` controls HAProxy's frontend port only, while the `HAProxy -> Xray` edge always targets `inbound.ListenPort` (`HAProxy -> HAProxy` edges stay on `entry_port` / `haDefaultPort`).
2. **Collision-free wire tag namespace (`--` delimiter):** Inbound tag slugs match `^[a-z0-9](?:[a-z0-9_]|-[a-z0-9_]){0,31}$` (forbidding `--` and reserved prefixes `transit*`, `client*`, `api*`, `egress-*`, `chain-*` plus `default`, `primary`, `direct`, `block`, `blackhole`). Rendered Xray wire tags use `client-in-<slug>` and `client-in-<slug>--v4|--v6|--l4|--l4-wg|--l4-v4|--l4-v6` — mathematically disjoint from primary tags, matching `isLiveClientInboundTag` (`client-*`) and `waygate-agent`'s `isProtectedInboundTag` with **zero agent upgrade required**.
3. **Deadlock-free locking & complete mutation coverage:** Consistent lock order `reconcileMu -> syncer.syncMu -> syncer.nodeStateMu` (with `MirrorManager` outside both). `reconcileMu` guards `UpdateNodeConfig`, `ResetNodeConfig` (calling `syncer.ResetNodeConfig` directly), `SwitchNodeCore`, `PATCH /api/v1/nodes/{id}` (without re-entering `reconcileMu`), `ToggleChain`, and `Create/Update/DeleteChain`. Inside `ClusterSyncer.UpdateNodeConfig` (`syncMu` held), upstream HAProxy updates use an internal `*Locked` reconcile path (never re-locking `syncMu`). `maybeUpdateRotatedPrimaryIPMeta` uses a narrow `UpdateNodeIPProviderMeta` write so IP rotation cannot clobber `core_config_json`.
4. **No cross-inbound `xhttp_download.inbound_tag`:** Xray-core's `splithttp` maintains isolated per-inbound session maps (`requestHandler.sessions`); pointing uplink on Inbound A to downlink on Inbound B cannot correlate sessions. `xhttp_download` remains strictly per-inbound (`transport == "xhttp"` only), with `target_mode: "node"` targeting the target node's primary inbound.
5. **SSRF, gRPC API (`10085`), & Bind-Collision Hardening:**
   - External `reality_dest` on every named inbound is SSRF-validated (`ValidateExternalDestWithResolver`) in `validateNodeReality`, `validateExternalRealityDests`, and `prepareAndRenderCandidate`.
   - `cover_tls_port` on every `self_steal` inbound is checked against `apiPort (10085)`, `transitPort`, all client listen ports, and mirrors; `inbound.port == apiPort` is rejected across all families.
   - `(network, port)` uniqueness across ALL `client_inbounds[]` (enabled + disabled) prevents latent re-enable clashes and supports TCP `:443` + UDP `:443` for `#263` `sing-box`.
   - Direct + non-`wg0` HAProxy L4 on the same named inbound is rejected fail-closed; direct + `wg0` L4 narrows direct binds via `narrowDirectSpecsForWG0`. Mixed HAProxy `send_proxy_v2` on the same named inbound is rejected fail-closed. `behind_sni_mux: true` forbids `port: 443`, `security_mode: none`, and HAProxy L4 (`supports_l4_passthrough: false`).
   - Primary `sockopt.accept_proxy_protocol` never bleeds into named inbounds.
6. **Live Sync, Probing, Mirrors, UUIDs, & Subscriptions:**
   - Per-group `flow := clientFlowForTransport(g.inbound.transport)` inside loops in `buildGraphInboundUsers` & `appendClientSections`.
   - `checkNodeInboundsForSingleChain` verifies `client-in-<slug>*` wire tags (exempting `xray`+`raw`); `transitEdgeKey` includes `port`.
   - IP monitor probes per-port `ProbeTarget{Port, SNI}` skipping loopback `none` and UDP-only inbounds.
   - Mirror collision checks (`mirrors_sni_modes.go`) include all TCP `client_inbounds[].port`, `cover_tls_port`, and terminating inbound SNIs (`reality_sni` + `tls_sni`).
   - UUID reallocation (`handlers_subscriptions.go` + `adapters_chains.go`) keys on `(TerminatingNodeID, inboundBucket)`.
   - `ws`/`grpc`/`httpupgrade` path/host enrichment consolidated into `xray.BuildSubscriptionEndpointsFromChains` (no clobber from primary); `strictSingBoxTransport` returns `422` only when zero sing-box-compatible endpoints remain after filtering `xhttp`.
7. **UX & Frontend Architecture Guardrails:**
   - `NodeDTO.client_inbounds` and `ChainDTO.client_inbound_tag` stay optional in OpenAPI `required:` lists (wire always emits `[]` / `""`).
   - Every file stays `<= 450` lines (`arch-check.mjs`) with zero `nodes <-> chains` import cycles (`resolveNodeClientInbound` exported from `modules/chains`, consumed along existing `nodes -> chains` edge).
   - `XrayClientInboundDrawer` uses `useId()` `idPrefix` (zero duplicate DOM IDs), max `sm:grid-cols-2`, compact `SegmentedControl` for Security Mode, progressive disclosure `<details>` for advanced security/CDN and XHTTP Split, explicit `"Apply to draft"` / `"Add to draft"` CTA, per-row `"Draft"` badge + staged-changes reminder banner, `<Drawer dirty={...}>` guard, and TanStack Router `useBlocker` on `NodeCoreEditPage` so SPA navigation cannot silently discard staged inbounds.
   - Chain Builder auto-normalizes `entryPort = 0` on direct named-inbound selection / HAProxy removal, renders disabled synthetic `<option>` for disabled/missing bound tags, and provides a quiet `"Add inbound on node →"` discoverability link when an Xray node only has 1 inbound.

---

## 2. Data Model & PostgreSQL Migration

### 2.1 `internal/store/migrations/0002_chain_client_inbound.sql`
```sql
ALTER TABLE chains
    ADD COLUMN client_inbound_tag TEXT NOT NULL DEFAULT ''
    CHECK (
        client_inbound_tag = '' OR (
            char_length(client_inbound_tag) BETWEEN 1 AND 32
            AND client_inbound_tag ~ '^[a-z0-9](?:[a-z0-9_]|-[a-z0-9_])*$'
            AND client_inbound_tag NOT IN ('default', 'primary', 'api', 'client', 'transit', 'direct', 'block', 'blackhole')
            AND client_inbound_tag NOT LIKE 'client-%'
            AND client_inbound_tag NOT LIKE 'transit%'
            AND client_inbound_tag NOT LIKE 'api-%'
            AND client_inbound_tag NOT LIKE 'egress-%'
            AND client_inbound_tag NOT LIKE 'chain-%'
        )
    );

CREATE INDEX idx_chains_client_inbound_tag
    ON chains (client_inbound_tag)
    WHERE client_inbound_tag <> '';
```

### 2.2 `XrayClientInboundConfig` in `nodes.core_config_json`
Stored in `XrayCoreConfig.ClientInbounds []XrayClientInboundConfig` (`maxItems: 16`; empty `[]` normalized to `nil` with `omitempty` for zero drift on existing nodes):
- Identity & listener: `tag`, `label`, `enabled` (`*bool`, nil -> true), `port` (`1..65535`), `transport` (`xhttp|vision|ws|grpc|httpupgrade`), `security_mode` (`"" -> reality|tls|none`), `behind_sni_mux` (`*bool`, nil -> false), `accept_proxy_protocol` (`*bool`).
- REALITY (optional overrides inheriting node X25519 keys + node REALITY defaults): `reality_mode`, `reality_sni`, `reality_dest`, `cover_tls_port`, `short_ids`, `client_fingerprint`, `spider_x`.
- TLS (cert/key inherit top-level when empty; ALPN/reject per-inbound): `tls_cert_file`, `tls_key_file`, `tls_sni`, `tls_alpn`, `tls_reject_unknown_sni`.
- Loopback plaintext: `none_listen_addr` (`127.0.0.1` default or `::1`).
- CDN (strictly per-inbound, never inherited from primary): `cdn_host`, `cdn_port`.
- Transport fields (strictly per-inbound): `xhttp_path`, `xhttp_mode`, `xhttp_host`, `x_padding_bytes`, `xmux`, `xhttp_download`, `ws_path`, `ws_host`, `grpc_service_name`, `httpupgrade_path`, `httpupgrade_host`.

### 2.3 Core-Agnostic `ClientInboundDescriptor` (`internal/core/types.go`)
`CoreDriver` implementations that support client termination implement `ClientInboundProvider`:
- `ClientInbounds(nc NodeContext) ([]ClientInboundDescriptor, error)` returning `[primary, ...additional]` with `tag`, `label`, `is_default`, `enabled`, `protocol`, `network` (`tcp|udp|both`), `transport`, `security_mode`, `listen_port`, `listen_scope`, `published_port`, `sni`, `alpn`, `cdn_host`, `cdn_port`, `behind_sni_mux`, `accept_proxy_protocol`, `supports_l4_passthrough`, `sni_routable`, `wire_tag_prefix`.

---

## 3. Implementation Plan

1. **Phase 1 — Storage & Core Domain (`internal/store`, `internal/core`, `internal/xray`):**
   - Migration `0002_chain_client_inbound.sql`, `store.Chain.ClientInboundTag`, `repo_chains.go` (`RestoreChainWithBindings`, etc.), `UpdateNodeIPProviderMeta`, update version assertions.
   - `ClientInboundDescriptor` & `ClientInboundProvider` in `internal/core/types.go`.
   - `XrayClientInboundConfig` schema, validation, port/tag/SSRF/cover-port checks, template post-merge bind collision check, and `ClientInbounds()` in `internal/core/xray_driver.go` & `xray_security.go`.
   - `internal/xray/`: `core_hints.go`, `client_inbounds.go` (dedicated clean module), `l4_listeners.go`, `chains.go` (per-group `flow`, `--` wire tags, per-inbound REALITY/TLS/none/split, unique tag guard, `ComputeNodeChainRoutingSig`), `subscription.go` (consolidated transport path/host + `resolvePublishedSubscriptionPort`), `download_settings.go`.
   - `internal/core/graph.go`: query `ClientInboundProvider`, validate strict `entry_port == 0` on direct named inbounds, `edgeTargetPort` only switching on `nextNC == xray`, direct+L4 & mixed `send_proxy_v2` guards, per-inbound `nodeAllowsLoopbackOnlyHop0`.
2. **Phase 2 — Sync, Subscriptions, API & OpenAPI (`internal/sync`, `internal/sub`, `cmd/waygated`, `internal/server`, `docs/`):**
   - Shared `StoreChainToXrayChain` helper; `state.go` (`writeRelevantChainTopologySig`, `nodeRequiresRealityPrivateKey`, `validateExternalRealityDests`); `node_config.go` (referential guards for enabled+disabled chains, mirror port checks, dry-run unbound validation, internal locked upstream HAProxy reconcile); `node_config_preview.go` (synthetic unbound previews + `synthetic_inbounds`); `syncer.go` (`checkNodeInboundsForSingleChain`, `transitEdgeKey`, `syncUsersLiveLocked` HAProxy drift sync, `ResolveNodeProbeTargets`); `mirrors_sni_modes.go`; `agent_first.go` (`SwitchNodeCore` all-chains guard); `sub_provider.go` (remove primary clobber); `internal/sub/handler.go` (strict sing-box mixed transport fix).
   - `cmd/waygated/`: lock hierarchy (`reconcileMu` on `UpdateNodeConfig`, `ResetNodeConfig`, `SwitchNodeCore`, `PatchNode`, `ToggleChain`, `allocateSubscriptionChainBindings`), `ChainTerminatingClientGroupKey` UUID allocation, `effectiveL4TargetPort`, `UpdateNodeIPProviderMeta`, IP monitor `ProbeTarget{Port, SNI}`.
   - `internal/server/`: `dto.go`, `handlers_chains.go`, `handlers_cluster.go`, `handlers_node_config.go`, `handlers_subscriptions.go`, `docs/openapi.yaml`, `docs/API_CONTRACT.md`, `npm --prefix web run api:generate`.
3. **Phase 3 — Web UI, Tests, Storybook, Visual Verify, E2E & Preview Stand (`web/`):**
   - Node Workbench: `clientInboundsModel.ts`, `XrayClientInboundsSection.tsx`, `XrayClientInboundDrawer.tsx`, `XrayInboundSecurityFields.tsx`, `NodeXrayInboundsSpecCard.tsx`, `NodeConfigPreviewView.tsx`, `NodeTransportBadges.tsx`, `NodeCoreEditPage.tsx` (`useBlocker`), `useWorkbenchMutations.ts` (`nodesKeys.all()`), `useNodeConfigWorkbench.ts` (validate before Diff/Raw).
   - Chains: `clientInboundValidation.ts`, `haproxyValidation.ts`, `sniMuxValidation.ts`, `chainEntryPort.ts`, `chainDraft.ts`, `useChainBuilder.ts`, `ChainMetadataForm.tsx`, `CanvasHopNode.tsx`, `ChainStatusCells.tsx`, `ChainDetailPage.tsx` (<= 450 lines), `ChainsPage.tsx`, `SubscriptionFormDrawer.tsx`, `useShellLiveData.ts`, EN/RU i18n, interactive MSW mocks (`fixtures.ts`, `fixturesEntities.ts`, `fixturesSubPreview.ts`, `nodeStore.ts`, `chainStore.ts`).
   - Tests: Go unit/integration tests (`internal/store`, `internal/xray`, `internal/core`, `internal/sync`, `internal/sub`, `internal/server`, `cmd/waygated`), Vitest unit/component tests, Storybook stories + `test:stories` + `build-storybook`, `verify:ui`, Playwright E2E (`node-core-inbounds.spec.ts`), and local preview stand (`127.0.0.1:5173` & `127.0.0.1:6006`).
