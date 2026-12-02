# 10 — Backend-to-UI Traceability Mapping

This document maps every `waygate` backend surface (all **71 `/api/v1/*` Admin routes** / **95 HTTP method+path operations**, `/api/*` fallback, isolated **Subscription listener**, **12 `/agent/v1/*` mTLS operations**, DTOs, auth/guardrails, background workers, SSE events, sync warning headers, and HTTP error taxonomy) to the UI screens (`S00`–`S17`, including `S06c · Chain Detail`, `Global Shell`, `Notifications Center`, and server-rendered `P01`). *(Standalone `S04b · Cores & Templates` `/cores` was removed in Round 2.)*

**Status Legend**:
- **Confirmed**: Directly backed by Go source, SQLite migrations, or `docs/openapi.yaml`.
- **Inferred**: Derived directly from confirmed contracts (e.g., client-side paging or workflow sequencing).
- **Unresolved**: Backend/spec gap or mismatch requiring explicit UI mitigation or Phase C/backend decision.

---

## 1. Admin Listener REST API (`/api/v1/*` — All 71 Routes + `/api/*` Fallback)

### 1.1 Auth, Health, Sessions & Admins (Routes 1–16)

| # | Route Pattern | Method(s) | Auth / CSRF / Guardrail | Request / Response DTOs | Screen ID / UI Surface | Status |
|---|---|---|---|---|---|---|
| 1 | `/api/v1/health` | `GET` | Public (`no-store`) | `HealthResponse` (`status`, `version`, `commit`, `web_embedded`) | `S00` (Boot Gate & dynamic version badge), `S17?tab=system` | Confirmed |
| 2 | `/api/v1/auth/login` | `POST` | Public; RL `10/min/IP` | `loginRequest` → `LoginResponse` | `S01` Sign In | Confirmed |
| 3 | `/api/v1/auth/totp` | `POST` | Public; RL `10/min/IP`; 5 attempts/5m | `totpVerifyRequest` → `LoginResponse` | `S02` Two-Factor Challenge | Confirmed |
| 4 | `/api/v1/auth/logout` | `POST` | Session + CSRF | — → `OKResponse` | `Global Shell` (Account Menu) | Confirmed |
| 5 | `/api/v1/auth/me` | `GET` | Session | `MeResponse` (`admin`, `csrf_token`) | `S00` (Boot Session Gate) & `Global Shell` (CSRF sync) | Confirmed |
| 6 | `/api/v1/auth/totp/setup` | `POST` | Session + CSRF | — → `TOTPSetupResponse` (`secret`, `otpauth_uri`, `qr_svg`) | `S15?tab=security` (2FA Setup Modal) | Confirmed |
| 7 | `/api/v1/auth/totp/enable` | `POST` | Session + CSRF (rotates CSRF) | `totpEnableRequest` → `TOTPEnableResponse` (8 recovery codes) | `S15?tab=security` (Recovery Codes Modal) | Confirmed |
| 8 | `/api/v1/auth/totp/disable` | `POST` | Session + CSRF (rotates CSRF) | `totpDisableRequest` → `TOTPDisableResponse` | `S15?tab=security` (Disable 2FA Modal) | Confirmed |
| 9 | `/api/v1/auth/sessions` | `GET` | Session (own `admin_id` only) | `ListEnvelope[SessionInfo]` | `S15?tab=sessions` | Confirmed |
| 10 | `/api/v1/auth/sessions/revoke-others` | `POST` | Session + CSRF (own only) | — → `RevokeOtherSessionsResponse` | `S15?tab=sessions` | Confirmed |
| 11 | `/api/v1/auth/sessions/{id}` | `DELETE` | Session + CSRF (own only) | — → `OKResponse` | `S15?tab=sessions` | Confirmed |
| 12 | `/api/v1/auth/change-password` | `POST` | Session + CSRF + TOTP if enabled (rotates CSRF) | `changePasswordRequest` → `ChangePasswordResponse` | `S15?tab=security` | Confirmed |
| 13 | `/api/v1/admins` | `GET`, `POST` | Session (+ CSRF on `POST`) | `ListEnvelope[AdminDTO]` / `createAdminRequest` → `AdminDTO` (`201`) | `S16` Admin Accounts | Confirmed |
| 14 | `/api/v1/admins/{id}` | `DELETE` | Session + CSRF (`409` self/last admin) | — → `OKResponse` | `S16` Admin Accounts | Confirmed |
| 15 | `/api/v1/admins/{id}/reset-password` | `POST` | Session + CSRF + Step-up (`current_password` + `totp_code`) | `resetAdminPasswordRequest` → `OKResponse` | `S16` Admin Accounts (Step-Up Modal) | Confirmed |
| 16 | `/api/v1/events/stream` | `GET` | Session (`MaxClients=64`, `503` cap) | SSE stream (`metric_tick`, `node_status`, `alert_transition`) | `Global Shell`, `Notifications Center`, `S03`, `S04`, `S05`, `S11` | Confirmed |

### 1.2 Cores & Nodes (Routes 17–30)

| # | Route Pattern | Method(s) | Auth / CSRF / Guardrail | Request / Response DTOs | Screen ID / UI Surface | Status |
|---|---|---|---|---|---|---|
| 17 | `/api/v1/cores` | `GET` | Session | `ListEnvelope[CoreSpecDTO]` | `S04` (Onboarding), `S05?tab=config` (Per-node `core_type` switcher & driver schema) | Confirmed |
| 18 | `/api/v1/nodes` | `GET`, `POST` | Session (+ CSRF on `POST`) | Query `enabled`; `ListEnvelope[NodeDTO]` / `createNodeRequest` → `NodeDTO` (`201`) | `S03`, `S04` Nodes Inventory, `S06` (Chain context), `S06c` (Hop picker), `S12`, `S13` | Unresolved (see §6 #2: `POST/PATCH /nodes` rejects `ws`/`grpc`/`httpupgrade`; UI chains `PUT /nodes/{id}/config`) |
| 19 | `/api/v1/nodes/reality-keygen` | `POST` | Session + CSRF (`no-store`) | `{}` → `RealityKeypairDTO` | `S04` (Onboarding), `S05` (Edit REALITY keys) | Confirmed |
| 20 | `/api/v1/nodes/{id}` | `PATCH`, `DELETE` | Session + CSRF (`409` if breaks/used by chain) | `patchNodeRequest` (`core_type`, topology, providers) → `NodeDTO` / `OKResponse` (Note: **no `GET`** on `/nodes/{id}`) | `S04` (Quick toggle/delete), `S05` (Header Core Driver switcher via `ConfirmDialog` + `409` blocking chain handling, Settings/Providers), `S13` (Rebind) | Confirmed (no `GET /nodes/{id}`; use `/detail`) |
| 21 | `/api/v1/nodes/{id}/hostinfo` | `GET` | Session (`502` on agent err) | `NodeHostInfoDTO` | `S05?tab=host` Host & OS Diagnostics | Confirmed |
| 22 | `/api/v1/nodes/{id}/detail` | `GET` | Session | `NodeDetailDTO` (`node`, providers, `xray_status`, `mtls_cert`, `chains`, `latest_metrics`, `latest_ip_checks`) | `S05` Node Detail & Telemetry | Confirmed |
| 23 | `/api/v1/nodes/{id}/config` | `GET`, `PUT` | Session (+ CSRF on `PUT`) | Query `reveal_secrets`; `NodeConfigSnapshot` / `nodeConfigUpdateRequest` → `nodeConfigUpdateResponse` | `S05?tab=config` Core & Config Workbench | Confirmed |
| 24 | `/api/v1/nodes/{id}/config/preview` | `POST` | Session + CSRF | `nodeConfigPreviewRequest` → `NodeConfigPreview` | `S05?tab=config` (Preview & Diff) | Confirmed |
| 25 | `/api/v1/nodes/{id}/config/validate` | `POST` | Session + CSRF | `nodeConfigValidateRequest` (`dry_run_agent`) → `NodeConfigValidation` | `S05?tab=config` (Local + Agent Dry-Run) | Confirmed |
| 26 | `/api/v1/nodes/{id}/config/reset` | `POST` | Session + CSRF | `nodeConfigResetRequest` → `nodeConfigUpdateResponse` | `S05?tab=config` (Reset to Managed) | Confirmed |
| 27 | `/api/v1/nodes/{id}/rotate-ip` | `POST` | Session + CSRF | `nodeRotateIPRequest` (`family`) → `NodeRotateIPResponse` | `S05?tab=ip` / `S12?tab=rotations` (One-Click Shortcut) | Confirmed |
| 28 | `/api/v1/nodes/{id}/reboot` | `POST` | Session + CSRF | — → `NodeRebootResponse` | `S05` (Header Action: Reboot VM) | Confirmed |
| 29 | `/api/v1/nodes/{id}/sync` | `POST` | Session + CSRF (up to 60s, `502`) | — → `NodeSyncResponse` | `S04` (Row action), `S05` (Header action) | Confirmed |
| 30 | `/api/v1/nodes/{id}/restart` | `POST` | Session + CSRF (up to 60s, `502`) | — → `NodeRestartResponse` | `S04` (Row action), `S05` (Header action) | Confirmed |

### 1.3 Users & Subscriptions (Routes 31–36)

| # | Route Pattern | Method(s) | Auth / CSRF / Guardrail | Request / Response DTOs | Screen ID / UI Surface | Status |
|---|---|---|---|---|---|---|
| 31 | `/api/v1/users` | `GET`, `POST` | Session (+ CSRF on `POST`) | Query `status`, `search`; `ListEnvelope[UserDTO]` / `createUserRequest` → `UserDetailDTO` (`201`) | `S08` Users Directory (`/users` — clean flat table, single `New User` centered `Dialog`, row click → `/users/:id`) | Confirmed |
| 32 | `/api/v1/users/{id}` | `GET`, `PATCH`, `DELETE` | Session (+ CSRF on `PATCH`/`DELETE`) | `UserDetailDTO` / `patchUserRequest` → `UserDTO` / `OKResponse` | `S09` User Detail & Subscriptions | Confirmed |
| 33 | `/api/v1/subscriptions` | `GET`, `POST` | Session (+ CSRF on `POST`) | Query `user_id`, `status`; `ListEnvelope[SubscriptionDTO]` / `createSubscriptionRequest` → `SubscriptionDTO` (`201`) | `S03` (**Total Traffic** cumulative `traffic_used_bytes`), `S08` (quick `Add Subscription` centered `Dialog`), `S09`, `S10` (`/subscriptions` with `N chains` hover popover) | Confirmed |
| 34 | `/api/v1/subscriptions/{id}` | `GET`, `PATCH`, `DELETE` | Session (+ CSRF on `PATCH`/`DELETE`) | `SubscriptionDTO` (live quota/expiry re-eval) / `patchSubscriptionRequest` | `S09`, `S10` (Edit Subscription centered `Dialog`) | Confirmed |
| 35 | `/api/v1/subscriptions/{id}/rotate-token` | `POST` | Session + CSRF | — → `SubscriptionDTO` | `S09` & `S10` (Read-only `480px` Delivery `Drawer`) | Confirmed |
| 36 | `/api/v1/subscriptions/{id}/subscription` | `GET` | Session (`409 subscription_inactive` if inactive) | `SubscriptionPreviewDTO` (`sub_url`, `formats{5}`, `qr_svg`) | `S09` / `S10` (Read-only `480px` Subscription Delivery `Drawer` via `Delivery / QR`) | Unresolved (see §6 #4: omits `xray`/`xray-json` key in `formats`) |

### 1.4 External Gateways & Chains (Routes 37–42)

| # | Route Pattern | Method(s) | Auth / CSRF / Guardrail | Request / Response DTOs | Screen ID / UI Surface | Status |
|---|---|---|---|---|---|---|
| 37 | `/api/v1/gateways` | `GET`, `POST` | Session (+ CSRF on `POST`; SSRF checks) | `ListEnvelope[GatewayDTO]` / `createGatewayRequest` → `GatewayDTO` (`201`) | `S06` (Inventory metadata), `S06c` (Hop & egress picker + Canvas labels), `S07` External Gateways | Confirmed |
| 38 | `/api/v1/gateways/{id}` | `GET`, `PATCH`, `DELETE` | Session (+ CSRF; `409` if referenced by chain) | `GatewayDTO` / `patchGatewayRequest` / `OKResponse` | `S07` External Gateways | Confirmed |
| 39 | `/api/v1/gateways/{id}/probe` | `POST` | Session + CSRF (`502` probe fail) | `probeGatewayRequest` (`node_id`, `probe_url`) → `upstream.ProbeResult` | `S07` (Probe Modal) | Confirmed |
| 40 | `/api/v1/chains` | `GET`, `POST` | Session (+ CSRF; fail-closed reconcile + rollback) | `ListEnvelope[ChainDTO]` / `createChainRequest` → `ChainDTO` (`201`) | `GET` → `S06` Chains (Pure Inventory List), `S10` (Chain assignment); `POST` → `S06c` Chain Detail (`/chains/new` Interactive Canvas + `Create & Reconcile`) | Confirmed |
| 41 | `/api/v1/chains/{id}` | `GET`, `PATCH`, `DELETE` | Session (+ CSRF; fail-closed reconcile + rollback) | `ChainDTO` / `patchChainRequest` / `OKResponse` | `S06c` Chain Detail (`/chains/:id` Interactive Canvas, Inline Edit & Delete) & `S06` (Row Overflow Delete) | Confirmed |
| 42 | `/api/v1/chains/{id}/probe` | `POST` | Session + CSRF | `probeChainRequest` (`probe_url`) → `ChainProbeResult` | `S06` Chains (`Probe All` live table status) & `S06c` Chain Detail (Inline Broken-Edge Canvas Visualization & Stepwise Hop Probe Table) | Confirmed |

### 1.5 Metrics, Alerts, Mutes & Security Webhook (Routes 43–51)

| # | Route Pattern | Method(s) | Auth / CSRF / Guardrail | Request / Response DTOs | Screen ID / UI Surface | Status |
|---|---|---|---|---|---|---|
| 43 | `/api/v1/metrics/summary` | `GET` | Session | `MetricsSummaryResponse` | `S03` Cluster Overview, `Global Shell` (Alert count + polling fallback) | Confirmed |
| 44 | `/api/v1/metrics/timeseries` | `GET` | Session (Query `node_id` req, `range` `1h|6h|24h|7d`) | `MetricsTimeseriesResponse` (per-node endpoint; no historical baseline field) | `S03` (**`Cluster Telemetry`** defaulting to client-aggregated **`All Nodes (Cluster)`** via parallel `useQueries` + single-node switch, full-width responsive plot + `Window Avg`), `S05?tab=overview` (Charts) | Confirmed |
| 45 | `/api/v1/alerts/rules` | `GET`, `POST` | Session (+ CSRF on `POST`) | `ListEnvelope[AlertRuleDTO]` / `createAlertRuleRequest` (`201`) | `S11?tab=rules` | Confirmed |
| 46 | `/api/v1/alerts/rules/{id}` | `PATCH`, `DELETE` | Session + CSRF (`409` deleting built-in; built-in `metric`/`operator` immutable) | `patchAlertRuleRequest` → `AlertRuleDTO` / `OKResponse` | `S11?tab=rules` | Confirmed |
| 47 | `/api/v1/alerts/events` | `GET` | Session (Query `state`, `source`, `limit` 1..500) | `ListEnvelope[AlertEventDTO]` (omitting `state` returns firing + resolved) | `S03` (`Recent Alert Transitions`, `limit=15`, firing + resolved), `Notifications Center` (`All`/`Firing`), `S11?tab=events` | Inferred (`limit` window indicator; no `total`) |
| 48 | `/api/v1/alerts/mutes` | `GET`, `POST` | Session (+ CSRF on `POST`; `GET` active only) | `ListEnvelope[AlertMuteDTO]` / `createAlertMuteRequest` (`201`) | `Notifications Center` (`Mute 1h`), `S11?tab=mutes`, `S03`/`S05`/`S11?tab=events` (Quick Mute Modal) | Unresolved (`GET` omits expired mutes; UI labels *Active Mutes*) |
| 49 | `/api/v1/alerts/mutes/{id}` | `DELETE` | Session + CSRF | — → `OKResponse` | `S11?tab=mutes` | Confirmed |
| 50 | `/api/v1/alerts/webhook/security` | `POST` | Pre-shared bearer/header token (NO session/CSRF); 16 KiB max; RL def `30/min`; `503` if disabled | `securityWebhookEventRequest` → `SecurityWebhookEventResponse` | `S11?tab=webhook` (documented external endpoint; events appear in `S11?tab=events`) | Confirmed |
| 51 | `/api/v1/alerts/webhook/security/status` | `GET` | Session | `SecurityWebhookStatusDTO` | `S11?tab=webhook` | Confirmed |

### 1.6 IP Health, Providers & IP Rotations (Routes 52–62)

| # | Route Pattern | Method(s) | Auth / CSRF / Guardrail | Request / Response DTOs | Screen ID / UI Surface | Status |
|---|---|---|---|---|---|---|
| 52 | `/api/v1/ip/checks` | `GET` | Session (Query `node_id`, `limit` 1..500) | `ListEnvelope[IPCheckDTO]` | `S05?tab=ip`, `S12?tab=checks` | Inferred (`limit` window indicator) |
| 53 | `/api/v1/ip/checks/run` | `POST` | Session + CSRF | `{node_id?}` → `ListEnvelope[IPCheckDTO]` | `S05?tab=ip`, `S12?tab=checks` | Confirmed |
| 54 | `/api/v1/providers` | `GET`, `POST` | Session (+ CSRF on `POST`; Query `category`) | `ListEnvelope[ProviderDTO]` (`configured_keys` only) / `createProviderRequest` (`201`) | `S05?tab=ip`, `S13` Cloud & DNS Providers | Unresolved (no `PATCH /providers/{id}`; UI provides 3-step rotation wizard) |
| 55 | `/api/v1/providers/catalog` | `GET` | Session (Query `category`) | `ListEnvelope[ProviderDescriptorDTO]` | `S13` Cloud & DNS Providers (Add Provider centered `Dialog`) | Confirmed |
| 56 | `/api/v1/providers/{id}` | `DELETE` | Session + CSRF (`ON DELETE SET NULL` on nodes) | — → `OKResponse` | `S13` Cloud & DNS Providers | Confirmed |
| 57 | `/api/v1/ip/rotations` | `GET` | Session (Query `node_id`, `limit` 1..200) | `ListEnvelope[IPRotationDTO]` | `Notifications Center` (`System` tab), `Global Shell` (`ActiveRotationChip`), `S12?tab=rotations` | Inferred (`limit` window indicator) |
| 58 | `/api/v1/ip/rotations/plan` | `POST` | Session + CSRF | `PlanRotationRequest` → `IPRotationDTO` (`201`) | `S12?tab=rotations` (Stepper Step 1) | Confirmed |
| 59 | `/api/v1/ip/rotations/{id}/gate` | `POST` | Session + CSRF (`409` invalid transition/gate fail) | `{}` → `IPRotationDTO` | `S12?tab=rotations` (Stepper Step 2) | Confirmed |
| 60 | `/api/v1/ip/rotations/{id}/cutover` | `POST` | Session + CSRF | `{}` → `IPRotationDTO` | `S12?tab=rotations` (Stepper Step 3) | Confirmed |
| 61 | `/api/v1/ip/rotations/{id}/verify` | `POST` | Session + CSRF (`502` verify fail) | `{}` → `IPRotationDTO` | `S12?tab=rotations` (Stepper Step 4) | Confirmed |
| 62 | `/api/v1/ip/rotations/{id}/rollback` | `POST` | Session + CSRF | `{}` → `IPRotationDTO` | `S12?tab=rotations` (Rollback Action) | Confirmed |

### 1.7 Settings, Audit, Notifications, Backup & Catch-All (Routes 63–71 + `/api/*`)

| # | Route Pattern | Method(s) | Auth / CSRF / Guardrail | Request / Response DTOs | Screen ID / UI Surface | Status |
|---|---|---|---|---|---|---|
| 63 | `/api/v1/settings` | `GET`, `PUT` | Session (+ CSRF on `PUT`) | `CoreSettingsDTO` / `UpdateCoreSettingsRequest` | `S17?tab=core` (`Settings → Core & Templates`) | Confirmed |
| 64 | `/api/v1/settings/general` | `GET`, `PUT` | Session (+ CSRF on `PUT`) | `GeneralSettingsDTO` | `S17?tab=general` | Confirmed |
| 65 | `/api/v1/settings/telegram` | `GET`, `PUT` | Session (+ CSRF on `PUT`) | `TelegramSettingsDTO` / `UpdateTelegramSettingsRequest` | `S17?tab=telegram` | Confirmed |
| 66 | `/api/v1/settings/subscription-page` | `GET`, `PUT` | Session (+ CSRF on `PUT`; XSS/CSP check) | `SubscriptionPageSettingsDTO` | `S17?tab=sub-page` | Confirmed |
| 67 | `/api/v1/settings/subscription-page/preview` | `POST` | Session + CSRF | `SubscriptionPageSettingsDTO` (candidate) → `SubscriptionPagePreviewResponse` | `S17?tab=sub-page` (Sandboxed Live Preview) | Confirmed |
| 68 | `/api/v1/settings/subscription-page/reset` | `POST` | Session + CSRF | — → `SubscriptionPageSettingsDTO` | `S17?tab=sub-page` | Confirmed |
| 69 | `/api/v1/audit` | `GET` | Session (Query `actor`, `action`, `target_kind`, `target_id`, `limit` 1..500, `offset` >= 0) | `ListEnvelope[AuditDTO]` | `S03` (`Recent Audit Activity`, `limit=5`), `S14` Audit Log | Inferred (`limit+1` probing for Next Page) |
| 70 | `/api/v1/notify/test` | `POST` | Session + CSRF (`503` if Telegram unconfigured) | — → `NotifyTestResponse` (`sent_to`) | `S17?tab=telegram` | Confirmed |
| 71 | `/api/v1/system/backup` | `POST` | Session + CSRF | — → `application/octet-stream` (`waygate-backup.db`) | `S17?tab=system` | Confirmed |
| — | `/api/*` (catch-all) | `*` | Public | `ErrorEnvelope` (`404 not_found`) | Non-UI API boundary (prevented from returning SPA HTML) | Confirmed |

---

## 2. Isolated Subscription Listener Routes (`sub_listen`)

| Route Pattern | Method(s) | Auth / Rate Limit | Query / Payload / Formats | Screen ID / UI Surface | Status |
|---|---|---|---|---|---|
| `/healthz` | `GET`, `HEAD` | Public (`no-store`) | `{"ok": true}` | Public reverse-proxy / uptime check (no UI) | Confirmed |
| `/<sub_prefix>/<sub_token>` | `GET`, `HEAD` | Token in URL; RL `60/min` (burst `40`); strict CSP + `no-referrer` | `?format=`: `html` (default for browser `Accept: text/html`), `vless` (default for CLI/clients), `singbox`, `clash`, `json` (`sub.JSONPayload`), `xray`, `xray-json`. Inactive: `200` status-only on `html`/`json`, `403 subscription_unavailable` on machine formats; `422` if `singbox` incompatible. | `P01` Public Subscription Portal — **server-rendered by `waygated` (`internal/sub/html.go`); excluded from `web-v2/` SPA routes** | Confirmed |

---

## 3. Node Agent mTLS Plane (`/agent/v1/*` — 11 URL Paths, 12 Operations)

Browser clients **never** connect directly to `/agent/v1/*`; every operation is proxied through `waygated` over TLS 1.3+ mTLS (`:9223`):

| # | Agent Path & Method | Request / Response Proto | Triggered By (Control-Plane Endpoint / Worker) | Surfaced in UI (`Screen ID`) | Status |
|---|---|---|---|---|---|
| 1 | `GET /agent/v1/health` | `HealthResponse` | Background Metrics Collector (15s) | `S03`, `S04`, `S05` (`xray_up`, `last_core_version`, `last_config_hash`, `cert_expiry_days`) | Confirmed |
| 2 | `GET /agent/v1/metrics` | `MetricsResponse` | Background Metrics Collector (15s) | `S03`, `S05`, `S08`, `S10` (CPU/RAM/Net/Disk/Load, `traffic_used_bytes`, `connected_ip`) | Confirmed |
| 3 | `GET /agent/v1/hostinfo` | `HostInfoResponse` | `GET /api/v1/nodes/{id}/hostinfo` | `S05?tab=host` | Confirmed |
| 4 | `GET /agent/v1/core/config` | `GetCoreConfigResponse` | `GET /api/v1/nodes/{id}/config` | `S05?tab=config` (`deployed_config`, `deployed_hash`, `in_sync`) | Confirmed |
| 5 | `PUT /agent/v1/core/config` | `ApplyCoreConfigRequest` → `ApplyCoreConfigResponse` | `PUT /api/v1/nodes/{id}/config` (`apply: true`), `POST .../sync`, Chain Reconcile (`POST /chains` / `PATCH /chains/{id}`), IP Cutover/Rollback | `S05?tab=config`, `S06c`, `S12` (`applied`, `apply_error`, `rolled_back`) | Confirmed |
| 6 | `POST /agent/v1/core/validate` | `ValidateCoreConfigRequest` → `ValidateCoreConfigResponse` | `POST /api/v1/nodes/{id}/config/validate` (`dry_run_agent: true`) | `S05?tab=config` (`agent_checked`, `agent_valid`, `agent_error`) | Confirmed |
| 7 | `POST /agent/v1/core/restart` | `RestartCoreRequest` → `RestartCoreResponse` | `POST /api/v1/nodes/{id}/restart` | `S04`, `S05` | Confirmed |
| 8 | `PUT /agent/v1/xray/config` | `ApplyConfigRequest` → `ApplyConfigResponse` | Legacy agent fallback during config push | `S04`, `S05` (transparent fallback) | Confirmed |
| 9 | `POST /agent/v1/xray/users/sync` | `SyncUsersRequest` → `SyncUsersResponse` | `POST /nodes/{id}/sync`, user/sub mutations, chain reconcile | `S05`, `S08`–`S10` (transparent cluster sync) | Confirmed |
| 10 | `POST /agent/v1/xray/restart` | `RestartResponse` | Legacy agent fallback on `POST /nodes/{id}/restart` | `S04`, `S05` (transparent fallback) | Confirmed |
| 11 | `POST /agent/v1/probe/upstream` | `ProbeUpstreamRequest` → `ProbeUpstreamResponse` | `POST /api/v1/gateways/{id}/probe`, `POST /api/v1/chains/{id}/probe` | `S06`, `S06c`, `S07` | Confirmed |
| 12 | `POST /agent/v1/probe/transit` | `ProbeTransitRequest` → `ProbeTransitResponse` | `POST /api/v1/chains/{id}/probe` | `S06`, `S06c` | Confirmed |

---

## 4. Background Workers, Tickers & SSE Events

| Mechanism | Cadence / Trigger | Backend Effect | UI Reflection (`Screen ID`) | Status |
|---|---|---|---|---|
| **Metrics Collector & Alert Engine** | `metrics_interval_sec` (def `15s`, timeout `5s`), hourly prune (`metrics_retention_days=14d`) | Updates `metric_samples`, `subscriptions.traffic_used_bytes`, quota/expiry statuses, `ConnectedIPTracker`, alert state transitions; emits `metric_tick` + `alert_transition` | `Global Shell` alert badge + SSE health; `S03` KPIs/grid; `S05` charts; `S08`/`S10` `connected_ip` & traffic; `S11` events | Confirmed |
| **SSE `metric_tick`** | Every metrics tick (15s) | `{ts, active_alerts_count, nodes[]}` | Updates `S03`/`S04` metrics & Global alert count non-destructively | Confirmed |
| **SSE `node_status`** | On `created`, `sync`, `restart`, `config_apply`, `update`, `delete` | `{ts, action, node_id, name, enabled, xray_up, last_seen_at, last_xray_version, last_error}` | Updates `S03`/`S04`/`S05` status pills; shows non-clobbering refresh banner if editor open | Confirmed |
| **SSE `alert_transition`** | On rule `firing`↔`resolved` or webhook | `{ts, active_alerts_count, event}` | Updates `Global Shell` badge, `S03` firing strip, `S11?tab=events` | Confirmed |
| **IP Health Monitor** | `ip_check_interval_sec` (def `300s`, `0` disables) | Probes node public IPv4/IPv6 ports, writes `ip_checks`, feeds `ip_unhealthy` alert rule | `S05?tab=ip`, `S12?tab=checks` (refetched on view or manual run) | Confirmed |
| **Telegram Bot Poller** | Long-poll `getUpdates` when enabled | Handles `/menu`, `/status`, `/nodes`, `/alerts` & Mute 1h/24h callbacks; sends unmuted alert messages | `S17?tab=telegram`, `S11?tab=mutes` (mutes created in Telegram appear in Active Mutes) | Confirmed |
| **Session & TOTP Housekeeping** | Periodic cleanup | Removes expired `sessions` & 5m TOTP challenges | `S02` (expired challenge returns to `S01`), `S15?tab=sessions` | Confirmed |

---

## 5. HTTP Error Taxonomy & UI Handling Matrix

| HTTP Code | Backend `code` Values | Primary Causes | UI Handling Pattern | Status |
|---|---|---|---|---|
| `400` | `bad_request` | Invalid path ID, malformed/unknown JSON, weak password, SSRF gateway URL, invalid template/XSS, invalid chain graph | Inline field validation message or top form error banner retaining user input | Confirmed |
| `401` | `unauthorized` | Missing/expired `waygate_session`, wrong password/TOTP/recovery code, failed step-up password reset | Redirect to `S01` (preserving target URL) if session lost; inline auth error in `S01`/`S02`/`S15`/`S16` modals | Confirmed |
| `403` | `csrf_failed`, `subscription_unavailable` | Missing/stale `X-Waygate-CSRF`, cross-origin header mismatch; inactive sub on machine format (`sub_listen`) | Auto-refresh `/auth/me` once on `csrf_failed` or prompt re-auth; on `sub_listen` show status card (`P01`) | Confirmed |
| `404` | `not_found` | Non-existent resource ID or unknown `/api/*` route | Resource-not-found empty state with back navigation (`Nodes` / `Users` / `Chains`) | Confirmed |
| `405` | `method_not_allowed` | Disallowed HTTP method (`Allow` header returned) | Bug/guardrail safeguard; UI only invokes registered methods | Confirmed |
| `409` | `conflict`, `subscription_inactive` | Duplicate name/username, deleting referenced node/gateway or built-in rule, self/last-admin delete, invalid chain/rotation state, previewing inactive sub | Contextual conflict alert explaining constraint + actionable link (e.g., referencing chains or enable subscription) | Confirmed |
| `413` | `payload_too_large` | Body > `1 MiB` (or > `16 KiB` on security webhook) | Pre-submit client byte-size guard (`256 KiB` templates, `1 MiB` raw) + clear size error banner | Confirmed |
| `415` | `unsupported_media_type` | Missing `Content-Type: application/json` | Centralized API client enforces `application/json` on all JSON mutations | Confirmed |
| `422` | `unprocessable_entity` | `sub_listen` `?format=singbox` incompatible with an active endpoint transport | Inline notice on `S10` Delivery Preview & `P01` if sing-box generation fails | Confirmed |
| `429` | `rate_limited` | Auth (`10/min/IP`), webhook (`30/min`), or sub listener (`60/min`) throttled; includes `Retry-After` | Disable button + countdown timer from `Retry-After` header | Confirmed |
| `500` | `internal_error` | Unexpected server/DB/crypto error | Generic safe error toast with retry action; never fabricate details | Confirmed |
| `502` | `bad_gateway`, `node_unreachable`, `gateway_probe_failed`, `ip_rotation_failed` | Agent mTLS unreachable/timeout, `sync`/`restart`/`hostinfo`/`probe` failure, IP rotation `verify` failure | Surface verbatim backend `error` in node/probe/rotation panel; offer Retry or Rollback | Confirmed |
| `503` | `service_unavailable`, `auth_busy` | Argon2id semaphore saturated, SSE 64-client limit, Telegram/webhook/subsystem disabled | Auth retry prompt (`S01`), SSE polling fallback (`Global Shell`), disabled-integration callout (`S11`/`S17`) | Confirmed |
| `200`/`201` + `X-Waygate-Sync-Warning` | Header: `"node config sync failed"` / `"live user sync failed"` | DB mutation succeeded (`PATCH /nodes/{id}`, user/subscription mutations calling `maybeSyncUsersLive`), but live agent sync warned | Global `useSyncWarningToast` surfaces a persistent deduplicated warning toast (`id: "sync-warning"`) alerting the operator to sync affected nodes | Confirmed |

---

## 6. Consolidated Unresolved Gaps & UI Design Mitigations

1. **Missing `PATCH /api/v1/providers/{id}`**: Resolved in UX via 3-step **Rotate Credentials** wizard (`S13`) creating replacement provider, rebinding affected nodes, and deleting legacy provider.
2. **Extended `client_transport` (`ws`, `grpc`, `httpupgrade`) split between `/nodes` and `/nodes/{id}/config`**: Resolved in UX by using `xhttp`/`vision` on initial `POST /nodes` (`S04`) and unlocking/applying extended transports via `PUT /nodes/{id}/config` (`S05?tab=config`), or transparently chaining both requests.
3. **No `total` or `has_more` fields on paginated lists**: Resolved in UX via `limit + 1` probing on `/audit` (`S14`) and explicit capped-window footers on `/alerts/events`, `/ip/checks`, and `/ip/rotations` (`S11`, `S12`).
4. **`SubscriptionFormatsDTO` omits `xray` / `xray-json` keys**: Resolved in UX by rendering the 5 API-returned format previews plus derived `?format=xray` and `?format=xray-json` copyable subscription URLs on `S10` (and flagged for backend alignment in Phase G / section 13).
5. **No historical mutes list (`activeOnly=true`)**: Resolved in UX by naming `S11?tab=mutes` **Active Mutes** and cross-linking `S14` Audit Log for mute history.
6. **No `GET /api/v1/nodes/{id}` endpoint**: Resolved in UX by consistently using `GET /api/v1/nodes/{id}/detail` for single-node reads (`S05`).
