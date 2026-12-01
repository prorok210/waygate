# 13 — Unresolved Questions, Backend/Spec Gaps & Product Decisions

**Status:** Phase F/G Consolidation (Greenfield UI/UX Planning)  
**Sources:** `backend_spec.md §12.2`, `10-backend-to-ui-mapping.md §6`, `docs/openapi.yaml`, `04-information-architecture.md`, `06-art-direction.md`.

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
  - In `S04` (Create Node drawer), limit the initial selector to `xhttp | vision` with a helper note (*"WebSocket, gRPC, and HTTPUpgrade transports can be enabled immediately after creation in Core Config"*), OR transparently chain `POST /api/v1/nodes` (`xhttp`) followed by `PUT /api/v1/nodes/{id}/config` when an extended transport is selected. Surface all 5 transports in `S05?tab=config`.
- **Suggested Backend / Spec Resolution:**
  - Either align `docs/openapi.yaml` `Node` create/patch schemas to `enum: [xhttp, vision]` (documenting `PUT /nodes/{id}/config` as canonical for extended transports), OR update `POST/PATCH /nodes` to accept all 5 transports and delegate to `applyBasicXrayFields`.
- **Decision Prompt for Owner:** Should `S04` onboarding restrict `client_transport` to `xhttp | vision` cleanly, or transparently chain `POST /nodes` + `PUT /nodes/{id}/config`? Should `openapi.yaml` or `handlers_cluster.go` be aligned?

---

### UQ-02 · Missing `PATCH /api/v1/providers/{id}` for In-Place Credential Rotation
- **Observed Evidence:**
  - `internal/server/server.go:349-351` exposes only `GET /api/v1/providers`, `POST /api/v1/providers`, and `DELETE /api/v1/providers/{id}`. There is no `PATCH` or `PUT` route to update provider API tokens or rename a provider without deleting it (`ON DELETE SET NULL` clears bound `nodes.ip_provider_id` / `dns_provider_id`).
- **Recommended UI Workaround:**
  - `S13` (Cloud & DNS Providers) implements a guided 3-step **Rotate Credentials** drawer (`Create replacement provider -> Rebind all affected nodes via PATCH /nodes/{id} -> Delete legacy provider`), halting before deletion if any node rebind fails.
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
  - `SSEHealthPill` displays `Live · 15s` on initial connect and dynamically computes the delta between consecutive `metric_tick` timestamps (or displays `Live · <last tick HH:MM:SS>`) if an instance runs a non-default interval.
- **Suggested Backend / Spec Resolution:**
  - Include `metrics_interval_sec` (and optionally `ip_check_interval_sec`) in `MetricsSummaryResponse` or `GET /api/v1/health` so the UI knows the exact cadence immediately on page load.
- **Decision Prompt for Owner:** Should `metrics_interval_sec` be exposed in `/api/v1/metrics/summary` so non-default intervals display accurately before the second `metric_tick` arrives?

---

## Part B — Open Product & UX Decisions (For Owner Sign-Off)

### UQ-08 · `S03` Cluster Overview: Fleet Matrix Only vs. Finity-Style Bento Telemetry + Default-Selected Node Area Chart
- **Context:** `GET /api/v1/metrics/timeseries` requires a single `node_id` parameter (there is no cluster-wide aggregated timeseries endpoint).
- **Option A (Minimal Requests):** `S03` focuses solely on cluster KPIs, Live Fleet pill list, `RingGauge` core split, and Firing Alerts (`GET /metrics/summary` + `GET /nodes` + `GET /alerts/events?state=firing`), routing operators to `S05?tab=overview` for per-node timeseries charts.
- **Option B (Adopted in v2 Direction D Bento Layout, Pending Sign-Off):** Auto-select the primary enabled node (e.g., `core-de-02`) inside an asymmetric 2-row Finity-style bento layout: top row pairs split-weight cluster KPIs + `SegmentedQuotaBar` capacity meter (`span 3`), a smooth dual-series `MetricAreaChart` (`1h` CPU & Throughput with `#8B6EFF` / `#4FD1C5` gradient fills and tooltip pill, `span 6`), and a quick Subscription/Gateway summary card (`span 3`); bottom row pairs `Live Fleet` pill rows (`span 5`), `RingGauge` Fleet Core Split (`span 3`), and `Recent Alert Transitions (SSE)` (`span 4`).
- **Owner Decision Needed:** Confirm **Option B** (Direction D v2 asymmetric bento with auto-selected primary node `MetricAreaChart`) or switch to **Option A** (no timeseries panel on `S03`).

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

### UQ-12 · FigCraft v5 Visual Refinement & User Sign-Off Gate
- **Context:** Following the v4 User Sign-Off Gate review and the 7 user FigCraft comments (`#1`–`#7`), v5 defines: **`Space Grotesk`** + **`Quicksand`** + **`JetBrains Mono`** (`tabular-nums`) typography; a minimalist **`W-Ribbon` Brand Logo Spec** (`20/32/64/128px` monochrome & Direction D gradient + lockups); global navigation deduplication removing `DomainTrack` from `TopPillNavBar` so `FloatingIconRail` is the sole primary section nav (Comment #2); **`S00 · App Boot & Session Loading`** (plus `Boot Connection Error` state) while removing `HealthFooter` from `S01` (Comment #7); **`Notifications Center`** Popover/Drawer (`All | Firing | System`, backend alert/rotation cards, empty state); non-overlapping `S05` `SubHeaderStrip` & `InfraSubContext` (Comment #1); clean `ProbeRow` without latency bar (Comment #3); strict centering on `Btn/Probe Chain` (`"Probe Selected"`, Comment #4) and `16×16` `Icon/Close` inside `32×32` `Btn/Close` (Comment #6); and smooth curved cubic Bezier connectors in `WrappingPatchbay` paired with **`S06 · Chains — Live Transit & Hop Reorder Motion`** (Comment #5).
- **Current Status:** All planning documents (`01`–`13` + `README.md`) and live FigCraft pages (`01`–`05`) are synchronized to the v5 specification. `Space Grotesk`, `Quicksand`, and unpatched `JetBrains Mono` are installed locally in `~/Library/Fonts/` and verified live in FigCraft with `0` missing fonts (`text.missingFonts` -> `[]`). Local `.woff2` SPA bundling for runtime `go:embed` (`12-implementation-handoff-plan.md`) remains an implementation deliverable for frontend build time.
- **Action Required:** Complete final Phase G verification (`APPROVE`) and forensic compliance audit prior to autonomous handoff to the engineering team for frontend implementation.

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
