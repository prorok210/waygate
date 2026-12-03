# 13 — Unresolved Questions, Backend/Spec Gaps & Product Decisions

**Sources:** `internal/server/`, `10-backend-to-ui-mapping.md §6`, `docs/openapi.yaml`, `04-information-architecture.md`, `06-art-direction.md`.

Each item below documents an observed backend/spec mismatch, missing API capability, or open product decision, paired with:
1. **Verified Evidence** (from `backend_spec.md` / Go source / `docs/openapi.yaml`)
2. **Recommended UI Workaround** (already designed into `04`–`12` so frontend delivery is never blocked)
3. **Suggested Backend / Spec Resolution**
4. **Owner Decision Prompt**

---

## Part A — Confirmed Backend & OpenAPI Discrepancies

### UQ-01 · `POST/PATCH /api/v1/nodes` vs `PUT /api/v1/nodes/{id}/config` & `openapi.yaml` Mismatch on `client_transport`
- **Observed Evidence:**
  - `docs/openapi.yaml` and `GET /api/v1/cores` (`XrayCoreConfig.client_transport`) list 5 client transports: `xhttp`, `vision`, `ws`, `grpc`, `httpupgrade`.
  - However, `POST /api/v1/nodes` and `PATCH /api/v1/nodes/{id}` (`handlers_cluster.go` + DB `CHECK` constraint in `0001_init.sql:42`) strictly reject any value outside `xhttp | vision`. Extended transports (`ws`, `grpc`, `httpupgrade`) are only accepted by `PUT /api/v1/nodes/{id}/config`, which folds them onto `"xhttp"` in `nodes.client_transport` (`xray_driver.go:393-402`).
- **Recommended UI Workaround:**
  - In `S04` (Create Node centered `Dialog`), limit the initial selector to `xhttp | vision` with a helper note (*"WebSocket, gRPC, and HTTPUpgrade transports can be enabled immediately after creation in Core Config"*), OR transparently chain `POST /api/v1/nodes` (`xhttp`) followed by `PUT /api/v1/nodes/{id}/config` when an extended transport is selected. Surface all 5 transports in `S05?tab=config`.
- **Suggested Backend / Spec Resolution:**
  - Either align `docs/openapi.yaml` `Node` create/patch schemas to `enum: [xhttp, vision]` (documenting `PUT /nodes/{id}/config` as canonical for extended transports), OR update `POST/PATCH /nodes` to accept all 5 transports and delegate to `applyBasicXrayFields`.
- **Decision Prompt for Owner:** Should `S04` onboarding restrict `client_transport` to `xhttp | vision` cleanly, or transparently chain `POST /nodes` + `PUT /nodes/{id}/config`? Should `openapi.yaml` or `handlers_cluster.go` be aligned?

---

### UQ-02 · Missing `PATCH /api/v1/providers/{id}` for In-Place Credential Rotation
- **Observed Evidence:**
  - `internal/server/server.go:349-351` exposes only `GET /api/v1/providers`, `POST /api/v1/providers`, and `DELETE /api/v1/providers/{id}`. There is no `PATCH` or `PUT` route to update provider API tokens or rename a provider without deleting it (`ON DELETE SET NULL` clears bound `nodes.ip_provider_id` / `dns_provider_id`).
- **Recommended UI Workaround:**
  - `S13` (Cloud & DNS Providers) implements a guided 3-step **Rotate Credentials** centered `Dialog` (`Create replacement provider -> Rebind all affected nodes via PATCH /nodes/{id} -> Delete legacy provider`), halting before deletion if any node rebind fails.
- **Suggested Backend / Spec Resolution:**
  - Add `PATCH /api/v1/providers/{id}` accepting `{name?, config?}` (re-encrypting `config_enc` with `master.key` while preserving `id` and all node foreign-key bindings).
- **Decision Prompt for Owner:** Is the 3-step UI rotation wizard sufficient for v1, or should `PATCH /api/v1/providers/{id}` be scheduled in the backend backlog?

---

### UQ-03 · Missing `total` / `has_more` Metadata on `ListEnvelope` Endpoints
- **Observed Evidence:**
  - Every list endpoint returns `{"items": [...]}` (`internal/server/json.go`) with zero `total`, `next_cursor`, or `has_more` metadata. This affects offset-paginated `/api/v1/audit` (`limit`, `offset`) and capped-window endpoints `/api/v1/alerts/events` (`1..500`), `/api/v1/ip/checks` (`1..500`), and `/api/v1/ip/rotations` (`1..200`).
- **Recommended UI Workaround:**
  - `/audit` (`S14`) uses `limit + 1` probing (requesting `101` rows to render `100` and detect whether a next page exists, showing *"Page K (entries X–Y)"* without fabricating a total).
  - `/alerts/events`, `/ip/checks`, and `/ip/rotations` (`S11`, `S12`) provide a **Window Size** selector (`50 / 100 / 250 / 500` or `200` max) and explicitly label footers *"Showing up to N most recent records (server cap)"*.
- **Suggested Backend / Spec Resolution:**
  - Add optional `has_more: bool` (and/or `total: int64` on `/audit`) to `ListEnvelope` or a dedicated `PaginatedEnvelope` without breaking existing `items` consumers.
- **Decision Prompt for Owner:** Accept `limit+1` probing and capped-window labels as permanent UX, or extend `ListEnvelope` with `has_more` / `total`?

---

### UQ-04 · `SubscriptionFormatsDTO` (`GET /api/v1/subscriptions/{id}/subscription`) Omits `xray` / `xray-json`
- **Observed Evidence:**
  - The public subscription listener (`internal/sub/format.go:21,45`) supports `?format=xray` and `?format=xray-json`, `sub.JSONPayload.formats` includes `xray`, and `CoreSettingsDTO` includes `xray_json_template`.
  - However, the admin preview endpoint `GET /api/v1/subscriptions/{id}/subscription` (`internal/server/dto.go:319-325`) returns `formats` containing only `{vless, singbox, clash, html, json}`.
- **Recommended UI Workaround:**
  - `SubscriptionDeliveryCard` (`S10`) renders interactive preview tabs for the 5 returned payloads (`VLESS`, `Sing-Box`, `Clash`, `HTML`, `JSON`), provides direct copyable URLs appending `?format=xray` and `?format=xray-json` derived from `sub_url`, and shows an explicit inline note explaining the preview omission.
- **Suggested Backend / Spec Resolution:**
  - Add `xray?: string` to `SubscriptionFormatsDTO` in `internal/server/dto.go`, populate it in `GET /api/v1/subscriptions/{id}/subscription`, and document it in `docs/openapi.yaml`.
- **Decision Prompt for Owner:** Should backend add `xray` to `SubscriptionFormatsDTO` so operators can inspect rendered Xray JSON directly in the Admin Console without fetching the public URL?

---

### UQ-05 · `GET /api/v1/alerts/mutes` Hardcodes `activeOnly=true` (No Mute History)
- **Observed Evidence:**
  - `handlers_alerts.go:76` hardcodes `activeOnly=true` when querying `alert_mutes`. Expired or deleted mutes cannot be queried via `/api/v1/alerts/mutes`.
- **Recommended UI Workaround:**
  - Name `S11?tab=mutes` explicitly **Active Mutes** with a sub-caption (*"Expired mutes drop automatically; inspect Audit Log for historical mute actions"*) and a deep link to `/audit?target_kind=alert_mute` (`S14`).
- **Suggested Backend / Spec Resolution:**
  - Optionally add `?include_expired=true` query parameter to `GET /api/v1/alerts/mutes` if operators want in-place mute history.
- **Decision Prompt for Owner:** Is active-only mutes + Audit Log cross-link sufficient, or is `?include_expired=true` needed?

---

### UQ-06 · Missing `GET /api/v1/nodes/{id}` Route
- **Observed Evidence:**
  - `internal/server/server.go` registers `PATCH` and `DELETE` on `/api/v1/nodes/{id}` and `GET` on `/api/v1/nodes/{id}/detail`, `/hostinfo`, and `/config`, but no `GET /api/v1/nodes/{id}` exists.
- **Recommended UI Workaround:**
  - Frontend API client strictly calls `GET /api/v1/nodes/{id}/detail` for single-node reads (`S05`), avoiding any `GET /nodes/{id}` (`405 method_not_allowed`).
- **Suggested Backend / Spec Resolution:**
  - None strictly required if `/detail` remains canonical; optionally register `GET /api/v1/nodes/{id}` returning `NodeDTO` for REST symmetry if external API consumers expect it.
- **Decision Prompt for Owner:** Confirm `/nodes/{id}/detail` remains the single canonical read endpoint and no `GET /nodes/{id}` alias is needed.

---

### UQ-07 · `metrics_interval_sec` Not Exposed in `/api/v1/metrics/summary` or `/api/v1/health`
- **Observed Evidence:**
  - `metrics_interval_sec` defaults to `15s` (`5..3600s` configurable in server config `internal/config/config.go`), and `GET /api/v1/metrics/summary` / `SSEMetricTickEvent` emit `ts` and `nodes[]` without echoing the configured interval.
- **Recommended UI Workaround:**
  - `LiveStatusPill` displays `Live` with the latest `metric_tick` timestamp (toggleable to `Paused`) and dynamically reflects non-default intervals without hardcoding `15s`.
- **Suggested Backend / Spec Resolution:**
  - Include `metrics_interval_sec` (and optionally `ip_check_interval_sec`) in `MetricsSummaryResponse` or `GET /api/v1/health` so the UI knows the exact cadence immediately on page load.
- **Decision Prompt for Owner:** Should `metrics_interval_sec` be exposed in `/api/v1/metrics/summary` so non-default intervals display accurately before the second `metric_tick` arrives?

---

## Part B — Open Product & UX Decisions (For Owner Sign-Off)

### UQ-08 · `S03` Cluster Overview Telemetry & Decoupled Clickable KPI Design *(RESOLVED)*
- **Context:** `GET /api/v1/metrics/timeseries` requires a single `node_id` parameter (there is no server-side cluster-wide aggregated timeseries endpoint and no historical `24h` baseline field).
- **Decision (Resolved):** `S03` renders **clickable decoupled cluster-level KPIs** (`Active Nodes` with honest `Needs Attention` count for `!xray_up || last_error !== "" || apply_error`, `Cluster Throughput` RX/TX, **`Total Traffic`** cumulative `traffic_used_bytes` across subscriptions, `Active Subscriptions`, `Alerts & Attention` — whole card clickable without tiny `↗` buttons), a full-width edge-to-edge **`Cluster Telemetry`** (`TelemetryChart` driven by `ResizeObserver`) defaulting to client-aggregated **`All Nodes (Cluster)`** (fanning out `/metrics/timeseries` across fleet nodes via `useQueries`, summing `net_rx_bps`/`net_tx_bps`/`active_users`/`mem_*` and averaging `cpu_pct`/`disk_used_pct`/`load1`) with every individual node selectable in the explicit Radix `Select` + metric tabs + top-right range switcher (`1h | 6h | 24h | 7d`) + honest **`Window Avg`** reference line (never a fabricated `"24h Baseline"` and never secretly triggered by clicking cluster KPI cards), a clickable nodes-only **`RingGauge`**, clickable **`Live Fleet`** rows with verbatim `last_error` banners, **`Recent Alert Transitions`** (`GET /api/v1/alerts/events?limit=15`, firing + resolved), and clickable **`Recent Audit Activity`** (`GET /api/v1/audit?limit=5`).

### UQ-09 · `S17?tab=sub-page` Sandboxed Preview Viewport Controls
- **Context:** `POST /api/v1/settings/subscription-page/preview` returns rendered `html` + `csp` for `P01`, which end-users primarily view on mobile phones (`390px`) as well as desktop browsers.
- **Option A (Recommended):** Provide a `Desktop (100%) | Mobile (390×720)` frame toggle above the `<iframe sandbox="">` preview box in `S17?tab=sub-page` (`default height: 560px`).
- **Option B:** Single fixed-width responsive container preview only.
- **Owner Decision Needed:** Approve **Option A** (`Mobile 390px` / `Desktop` toggle in `S17?tab=sub-page`)?

### UQ-10 · Global `ActiveRotationChip` Discovery on Initial App Boot
- **Context:** `GET /api/v1/metrics/summary` does not include active `ip_rotations` state. To render `ActiveRotationChip` in the `60px` `TopPillNavBar` across all screens when an operator navigates away from `S12`, the shell must know if any rotation is non-terminal (`planned|gated|cutting_over|verifying|rolling_back|failed`).
- **Option A (Recommended):** Fetch `GET /api/v1/ip/rotations?limit=20` once on authenticated boot and refresh when rotation actions run.
- **Option B:** Show active rotation status only on `S12` (`IP Lifecycle`) and `S05?tab=ip` to eliminate an extra boot request.
- **Owner Decision Needed:** Prefer **Option A** (global header visibility for in-flight fail-closed rotations) or **Option B** (scoped to `S12`/`S05`)?

### UQ-11 · Proactive `singbox` Transport Compatibility Warning on `S10`
- **Context:** Public `sub_listen` (`?format=singbox`) returns `422 unprocessable_entity` if an active endpoint uses a transport incompatible with sing-box client generation (`10-backend-to-ui-mapping.md §5`).
- **Question:** When an operator previews a subscription in `S10` (`SubscriptionDeliveryCard`) whose `singbox` format fails or warns, should `S10` also highlight the specific chain/node transport causing incompatibility on the subscription detail header?
- **Recommended Answer:** Yes — render a `Warning` `InlineAlertBanner` inside the `Sing-Box` preview tab naming the affected transport and linking to `S05?tab=config`.

### UQ-12 · Design System Redesign & Round-2 / Round-3 UX Polish Sync *(RESOLVED)*
- **Decision (Resolved):** All specification documents (`01`–`13` + `README.md`) and FigCraft Doc 1 (`waygate-redesign`) are aligned to Direction D (Dark Obsidian Bento) including all Round-2 and Round-3 UX refinements:
  - **Full-Width `TopPillNavBar` & Below-Header Hover-Expand `FloatingIconRail`:** Full-width sticky `TopPillNavBar` owns the sole `waygate` brand lockup (`<Link to="/">`), static `Search ⌘K`, interactive `LiveStatusPill`, `LangSwitcher`, rounded `[Bell | count]` `Notifications` trigger, and `Admin` chip, while `FloatingIconRail` sits cleanly below it (`top-[84px]`, `64px ↔ 220px` hover/focus overlay without duplicate desktop logo or manual sidebar toggle) so expansion never covers `Search ⌘K` or shifts `<main>`; compact mobile brand mark (`md:hidden`) stays in the mobile top bar.
  - **Clean Buttons (Zero Double `+`) & Uniform Table Hover:** CTA buttons (`Add Node`, `New User`, `Add Subscription`, `New Rule`, `Create Mute`, `Plan Staged Rotation`, `Create Chain`, `Add Hop`) render one `<Plus />`/action icon with zero leading `+ ` text; `DataTable` rows use `tr.group` + `group-hover:bg-elevated-hover` for uniform row hover across sticky first, middle, and sticky last columns.
  - **Overview `Cluster Telemetry` (`All Nodes`) & Full-Width Plot:** `S03` defaults to client-aggregated **`All Nodes (Cluster)`** with a responsive `ResizeObserver` edge-to-edge plot (zero lateral whitespace), clickable decoupled KPIs + **Total Traffic** card, nodes-only `RingGauge`, clickable `Live Fleet` rows, firing+resolved alerts, and `Recent Audit Activity`.
  - **Legacy-Style `Transport` Pills (Zero `managed` Noise):** `S04` & `S05` rename the column to **`Transport`** and render `NodeTransportBadges` (`client xhttp`/`vision`, `transit xhttp`/`vision`, or `L4 · passthrough` for HAProxy), NEVER rendering `managed` noise (`template`/`raw` amber pill shown only when overridden).
  - **Clean `/users` & `/subscriptions` `N chains` `HoverPopover`:** `/users` displays a single `New User` CTA (zero low-count guidance duplicate CTA) and zero inline `>` accordions (row click navigates to `/users/:id`), with per-subscription IP summary (`IP — subscription`); `/subscriptions` renders the violet **`N chains`** `HoverPopover` (backed by Radix `Popover` with hover + click/tap toggle, `aria-expanded`, `waygate-touch-target`, and keyboard-tabbable `/chains/:id` links + 8-char truncated `client_uuid`s) and multi-chip **`Online IPs`**.
  - **Unified Centered `Dialog` Forms vs. Read-Only `Drawer`s:** ALL create/edit resource forms (`AddNode`, `GatewayForm`, `AddProvider`, `RotateProviderCredentials`, `UserForm`, `SubscriptionForm`, `RuleBuilder`, `Mute`, `OneClickRotate`, `PlanRotation`, `CreateAdmin` [`sm` `440px`], `StepUpResetPassword` [`sm` `440px`]) use centered **`Dialog`** (`z-50`; `Select`/`HoverPopover` portals `z-[60]`; `ConfirmDialog` `z-[70]`), while read-only/inspection surfaces (`Notifications Center`, `Subscription Delivery & QR`, `Alert Event Inspector`, `Audit Detail`) stay right-side **`Drawer`**s.
  - **Core Simplification & Chain Canvas:** Removal of standalone `S04b · Cores & Templates` (`/cores` redirects to `/settings?tab=core`); per-node `core_type` (`xray` ↔ `haproxy`) switching in `S05 · Node Detail`; `S06 · Chains` pure inventory list + **`Probe All`** linking into dedicated full-width **`S06c · Chain Detail`** (`/chains/:id` & `/chains/new`) with full-card hop drag-and-drop, zoom (`− / 100% / + / Auto-Fit`), and inline broken-hop/edge probe failure visualization; tokenized custom Radix **`Select`** & always-visible inline filter strips; `P01` server-rendered (`internal/sub/html.go`) outside `web/` SPA routes.

---

### UQ-13 · Multi-Protocol Ingress Support Classification (`VLESS` Native Node vs. `SS / VMess / Trojan / WireGuard / SOCKS5 / HTTP` Gateway & Raw Ingress)
- **Observed Evidence (from `backend_spec.md`):**
  - **Confirmed Native Node Client Termination:** **`VLESS` only** (`xray` driver `managed`/`template` modes: `xhttp`, `vision`, `ws`, `grpc`, `httpupgrade`, REALITY `self_steal` or `external`).
  - **Confirmed Gateway / Raw Ingress:** **`Shadowsocks (SS)`**, **`VMess`**, **`Trojan`**, **`WireGuard`**, **`SOCKS5`**, and **`HTTP`** exist natively on `external_gateways` (`POST /api/v1/gateways`, SQLite `protocol` check constraint) and can be authored on nodes **only** via `raw` Xray JSON (`PUT /api/v1/nodes/{id}/config` with `config_mode="raw"`).
  - **Extensible Future Managed Node Ingress:** Structured UI configuration forms for `Shadowsocks`, `VMess`, and `Trojan` as first-class managed node inbounds are **not** backed by current `CoreSpec` / `XrayCoreConfig` / `nodes` DB columns.
- **Recommended UI Workaround:**
  - `03 · Components` (`07-design-system-plan.md` Component 15 & Component 16) provides `IngressProtocolBadge` (`VLESS`, `Shadowsocks (SS)`, `VMess`, `Trojan`, `WireGuard`, `SOCKS5`, `HTTP`) and 4 unified Direction D `IngressProtocolCard` / `IngressConfigForm` cards with explicit capability badges separating **`Confirmed Node Ingress`** (`VLESS`) from **`Gateway / Raw Ingress`** (`Shadowsocks (SS)`, `VMess`, `Trojan`), avoiding any false promise of native managed node support.
- **Suggested Backend / Spec Resolution:**
  - Extend `CoreSpec` / `XrayCoreConfig` and `nodes` schema if structured managed node inbounds for `Shadowsocks`, `VMess`, or `Trojan` are promoted beyond `external_gateways` and `raw` JSON.
- **Decision Prompt for Owner:** Keep `Shadowsocks`, `VMess`, and `Trojan` scoped to `external_gateways` + `raw` Xray JSON for v1, or schedule multi-protocol managed node inbound support in `CoreSpec`?

---

## Part C — Deferred Backend + UI Follow-Up Specifications (Next PR — Out of Scope for PR #164)

The two capabilities below require coordinated Go control-plane (`waygated`), SQLite migration, `waygate-agent` mTLS endpoint, and `web/` UI work. They are explicitly **deferred out of PR #164** (which keeps Go packages untouched) and specified here as the baseline for the dedicated next backend+UI PR.

### UQ-14 · Nodeless Core Onboarding (`core_type: none`) & Remote Core Install / Reinstall Endpoints
- **Product Motivation:**
  - Operators often provision a fresh Linux host with `waygate-agent` over WireGuard (`wg0`) before deciding whether that host will run `xray` or `haproxy` (or before installing/upgrading the core binary). Today `POST /api/v1/nodes` requires a concrete `core_type` (`xray` | `haproxy`) and assumes the core service is already provisioned out-of-band (e.g., via Ansible).
- **Target Backend & Agent Contract (Next PR):**
  1. **Schema & Core State:**
     - Extend `nodes.core_type` check constraint / domain enum to accept `"none"` (connected host with `waygate-agent` healthy, host telemetry/mTLS active, **zero proxy core installed**, excluded from chain hop pickers until a core is installed).
     - Expose `installed_cores` / `core_install_state` (`not_installed` | `installing` | `installed` | `failed`) and `core_version` in `GET /agent/v1/health` and `NodeDetailDTO`.
  2. **Agent mTLS Endpoints (`waygate-agent` `:9223`):**
     - `POST /agent/v1/core/install` (`{core_type: "xray"|"haproxy", version?: string, force_reinstall?: bool}`) — fail-closed verified binary/package installation + systemd unit validation + rollback to previous binary on failure.
     - `POST /agent/v1/core/uninstall` (optional, blocked if node belongs to an enabled chain).
  3. **Control-Plane REST Endpoints (`waygated`):**
     - `POST /api/v1/nodes/{id}/core/install` and `POST /api/v1/nodes/{id}/core/reinstall` (Session + CSRF, audited via `node.core_install` / `node.core_reinstall`, emitting SSE `node_status` progress/completion and failing closed with `409` if switching away from an in-use chain core).
- **Target UI Integration (`S04` & `S05`):**
  - `S04` Onboarding Centered `Dialog` allows registering an agent-only host (`core_type: "none"`) with immediate mTLS health & `hostinfo` visibility.
  - `S05 · Node Detail` (`?tab=config`) renders a clean **Install Core** empty state (`Install Xray (VLESS)` / `Install HAProxy (L4)`) when `core_type === "none"`, and adds a guarded **Reinstall / Switch Core** action with version display and in-flight progress feedback once installed.
- **Current PR #164 Behavior:**
  - `S05 · Node Detail` provides a single per-node `core_type` (`xray` ↔ `haproxy`) switcher in `NodeDetailHeader` backed by existing `PATCH /api/v1/nodes/{id}` (`core_type`) with `ConfirmDialog` confirmation and `409 Conflict` blocking chain handling (plus `GET /api/v1/cores` schema capabilities), without fabricating install/reinstall endpoints.

---

### UQ-15 · Multi-IP per Subscription (`online_ips: string[]`) & Persistent SQLite IP Activity History (`GET /api/v1/users/{id}/ip-logs`)
- **Product Motivation:**
  - A single subscription profile is frequently active on multiple devices or dual-stack/roaming IPs simultaneously, and operators need historical visibility into *which IP connected under which subscription and when* to investigate credential sharing or abuse. Today `ConnectedIPTracker` is in-memory only and exposes a single transient `connected_ip` string.
- **Target Backend & Agent Contract (Next PR):**
  1. **Agent Multi-IP Reporting (`waygate-agent`):**
     - Extend `GET /agent/v1/metrics` to return per-subscription active client IP lists (`active_ips_by_email: map[string][]string`, retaining RFC 5737 / IPv4 & IPv6 normalization and bounded cardinality per subscription).
  2. **Control-Plane DTOs (`waygated`):**
     - Add `online_ips: string[]` to `SubscriptionDTO` (keeping `connected_ip` for backward compatibility if needed) and per-subscription summaries on `UserDTO` / `UserDetailDTO`.
  3. **Persistent SQLite IP Activity History:**
     - Add a new SQLite migration (e.g., `subscription_ip_logs` table with `id`, `user_id`, `subscription_id`, `node_id`, `ip`, `first_seen_at`, `last_seen_at`, pruned on a configurable retention window matching `metrics_retention_days`).
     - Register `GET /api/v1/users/{id}/ip-logs` (Session auth, query filters: `subscription_id?`, `ip?`, `limit` `1..500`, `offset` `>= 0` using `limit+1` probing consistent with `/audit`), returning `ListEnvelope[UserIPLogDTO]` (`subscription_id`, `subscription_name`, `node_id`, `node_name`, `ip`, `first_seen_at`, `last_seen_at`).
- **Target UI Integration (`S08`, `S09`, `S10`):**
  - `S08` Users & `S09` User Detail already present per-subscription IP summaries (`IP — subscription`) and `S09` will add an expandable/tabbed **IP Activity Log** table wired directly to `GET /api/v1/users/{id}/ip-logs`.
  - `S09` User Detail & `S10` Subscriptions already render **`Online IPs`** as a multi-chip list so switching from the single transient `connected_ip` fallback to `online_ips: string[]` requires zero layout rework.
- **Current PR #164 Behavior:**
  - UI renders the Round-2 `IP — subscription` summary on Users and multi-chip `Online IPs` on Subscriptions derived cleanly from existing `SubscriptionDTO` / `UserDTO` fields without calling non-existent endpoints.
