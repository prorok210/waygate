# 03 — UX Strategy

## 1. Workflow-First Design Philosophy (Rejecting 1:1 Endpoint CRUD)

Mapping Waygate's 71 Admin API routes 1:1 into separate CRUD forms would fragment operational tasks across dozens of disconnected pages—forcing an operator to visit four screens just to onboard an edge node, verify its REALITY config, attach it to a chain, and bind a user subscription.

Instead, the UI is structured around **four operator mental-model domains** and **outcome-oriented workbenches**:

1. **Cluster & Topology** (*"What infrastructure do I run, and how does traffic flow through it?"*)
   - **Cluster Overview (`S03`)**: Live situational command center synthesizing `/metrics/summary`, `/nodes` (with explicit `Needs Attention` aggregation and node `last_error` / `apply_error` banners), cumulative **Total Traffic** (`traffic_used_bytes` across subscriptions), **`Cluster Telemetry`** defaulting to **`All Nodes (Cluster)`** client-side bucket aggregation (with single-node drilldown and full-width responsive SVG plot), `/alerts/events?limit=15` (both firing and recently resolved alerts), `/audit?limit=5` (`Recent Audit Activity`), and live SSE ticks. Entire KPI cards, overview panels, and node rows are directly clickable without tiny `↗` icon buttons.
   - **Nodes & Per-Node Core Switching (`S04`, `S05`)**: Combines node inventory (`S04`, with a **`Transport`** column rendering legacy-style key-value pills — `client xhttp`/`vision`, `transit xhttp`/`vision`, or `L4 · passthrough` for HAProxy, omitting default `managed` noise and surfacing `template`/`raw` only when overridden) with **Node Detail & Telemetry (`S05`)** — hosting per-node `core_type` (`xray` ↔ `haproxy`) switching, mTLS certificate health, host OS diagnostics (`hostinfo`), specialized Xray/HAProxy core forms + JSON editor (`Format JSON`) + config diff workbench, and referencing chains. Global client templates stay centralized in `Settings → Core & Templates` (`S17?tab=core`), eliminating standalone `/cores` page duplication.
   - **Chains & Gateways (`S06`, `S06c`, `S07`)**: `S06 · Chains` is a calm inventory table with **`Probe All`** live table status and full-row click into dedicated **`S06c · Chain Detail` (`/chains/:id` & `/chains/new`)**, which provides a full-width interactive Chain Canvas with inline editing, full-card hop drag-and-drop + keyboard reordering, zoom controls (`− / 100% / + / Auto-Fit`) with automatic scale-down on long chains, proactive HAProxy/Xray placement guardrails, and inline probe failure visualization on the exact broken hop/edge.
2. **Access & Subscriptions** (*"Who has access, how much capacity are they using, and how do they connect?"*)
   - **Users (`S08`, `S09`)** and **Subscriptions (`S10`)**: `/users` is a clean directory with a single `New User` CTA (no duplicate low-count CTA, no inline `>` accordions — clicking any user row navigates directly to `/users/:id` `S09`) and per-subscription IP summaries (`IP — subscription`); `/subscriptions` surfaces multi-chip **`Online IPs`** alongside quota burn, a **`N chains`** violet interactive pill with hover/focus popover (`Bound Chains`) linking directly to `/chains/:id` with truncated `client_uuid`s, and a read-only **Multi-Format Delivery & QR** right-side `Drawer`. All resource creation/editing forms across the console open in unified **centered `Dialog` modals**.
3. **Operations, Health & IP Lifecycle** (*"Is anything degraded, which IPs are blocked, and who changed what?"*)
   - **Alerts & Incident Triage (`S11`)**: Unifies firing/resolved events, rule thresholds, active scoped mutes, and security webhook status in one incident console.
   - **IP Health & Rotations (`S12`)**: Pairs continuous IPv4/IPv6 reachability probes with the staged 5-step IP rotation state machine (`plan → gate → cutover → verify` + `rollback`).
   - **Providers (`S13`) & Audit Log (`S14`)**: Manages cloud/DNS integrations (including a guided credential-rotation workaround) and provides an immutable audit trail.
4. **Security & Settings** (*"Who governs this control plane, and how are global defaults & subscriber pages configured?"*)
   - **Account Security (`S15`)**, **Admin Accounts (`S16`)**, and **System Settings (`S17`)**: Separates personal security hygiene (TOTP, recovery codes, own sessions, password change) from fleet-wide admin governance, global core/client templates, Telegram notifications, live subscription-page preview, and atomic SQLite backups.

---

## 2. Fail-Closed & Rollback-Safe Interaction Patterns

Waygate's backend is built around fail-closed validation and explicit rollback semantics. The UI must mirror and reinforce that safety model so operators never confuse a staged check with a live cutover, or a saved DB config with a live applied daemon state.

### 2.1 Staged 5-Step IP Rotation Wizard vs. One-Click Rotate (`S12` & `S05`)
Because swapping an IP address and updating DNS affects live client reachability:
- **Primary Recommended Path — Staged 5-Step Stepper (`S12`)**:
  - Visualizes the exact backend state machine (`planned → gated → cutting_over → verifying → completed`, plus `rolling_back → rolled_back` / `failed`).
  - Each stage has an explicit single primary action button (`Plan Rotation`, `Run Pre-Cutover Gate`, `Execute Cutover`, `Verify New IP`), showing the exact `old_ipv4`/`new_ipv4`, `old_ipv6`/`new_ipv6`, `plan` JSON, and `rollback` snapshot before advancing.
  - Once in `gated`, `cutting_over`, `verifying`, or `failed`, a high-contrast **Rollback Rotation** action remains prominently available to revert VM IP assignment, DNS records, node record, and cluster configs.
- **Secondary Shortcut — One-Click Rotate (`POST /nodes/{id}/rotate-ip`)**:
  - Positioned in Node Detail (`S05`) / IP Lifecycle (`S12`) behind an explicit confirmation modal that names the target node, IP family (`IPv4` or `IPv6`), bound IP/DNS providers, and warns that cutover + DNS update + cluster reconcile run synchronously in one step without an intermediate gate pause.
  - Displays partial-completion outcomes (`steps_completed`, `dns_updated`, `dns_error`, `reconciled`, `reconcile_error`) verbatim if any sub-step warns or fails.

### 2.2 Node Core Config Workbench: Preview, Dry-Run Validate, Diff & Apply (`S05`)
Editing `xray` or `haproxy` configurations—especially in `template` or `raw` mode—carries high blast radius:
- **Explicit 3-Stage Safeguard**:
  1. **Preview (`POST /nodes/{id}/config/preview`)**: Renders candidate output with `rendered_hash` and `structural_hash` before touching SQLite.
  2. **Validate (`POST /nodes/{id}/config/validate`)**: Runs local structural checks (e.g., Xray `api` inbound & `dialerProxy` integrity) and offers an explicit **"Dry-Run on Agent"** toggle (`dry_run_agent: true`) that verifies syntax directly via `waygate-agent`.
  3. **Diff & Apply (`PUT /nodes/{id}/config`)**: Shows a side-by-side or unified diff comparing *Saved Rendered Config* (`rendered_hash`) vs. *Live Deployed Config on Node* (`deployed_hash`, `in_sync` badge). Allows *"Save Only"* (`apply: false`) or *"Save & Apply to Node"* (`apply: true`), clearly reporting detached `apply_error` in-context even when the HTTP status is `200`.
- **Secret Protection**: Secrets stay masked (`[REDACTED]`) by default; viewing plaintext requires an explicit, session-local **"Reveal Secrets"** toggle (`reveal_secrets=true`) with a clear visual banner.
- **Extended Transport Bridging**: Because `POST /api/v1/nodes` only accepts `xhttp`/`vision` while `PUT /api/v1/nodes/{id}/config` unlocks `ws`/`grpc`/`httpupgrade`, the Node Onboarding centered `Dialog` keeps transport choices safe (`xhttp` / `vision`) and points operators to the Node Config Workbench for extended transports—or transparently sequences `POST /nodes` followed by `PUT /nodes/{id}/config` when an extended transport is chosen during creation.

### 2.3 Chain Composition Guardrails & Fail-Closed Reconcile Feedback (`S06`, `S06c`)
Backend `core.ResolveChainGraph` enforces strict topological invariants (`hop_order`, HAProxy placement, uniqueness, transit families). Rather than letting operators build invalid graphs and fail on submit:
- **Preventative Visual Rules in the Interactive Chain Canvas (`S06c`):**
  - Hop `0` picker restricts choices to **enabled nodes** with a valid public IPv4/IPv6 (never gateways).
  - If a hop uses `haproxy` (`SupportsL4Passthrough=true && !SupportsClientTermination`), the builder prevents placing it as the final egress hop, after an `xray` terminating hop, or immediately before a `gateway` hop, with inline helper tooltips explaining why.
  - Already-selected `node_id`s and `gateway_id`s are disabled in subsequent hop pickers to enforce chain-level uniqueness.
  - `transit_family` locks to `"auto"` for `gateway` hops and restricts `node` hops to `"ipv4" | "ipv6" | "wg0"`.
- **Reconcile & Rollback Transparency**: Submitting `POST /chains` or `PATCH /chains/{id}` displays a blocking progress state ("Validating routing order and updating affected nodes with automatic rollback on failure…") and, if `409`/`502` occurs, clearly confirms that the control plane **rolled back** both DB state and previously updated nodes.
- **Inline Probe Failure Localization**: Running `Probe Chain` on `S06c` (or `Probe All` on `S06` then clicking a failed row) highlights the exact failing hop/edge directly on the Chain Canvas with a crimson break marker and error callout rather than burying failure diagnostics in a separate table alone.

### 2.4 Provider Credential Rotation Workaround (`S13`)
Because `PATCH /api/v1/providers/{id}` does not exist in the backend:
- Rather than misleading users with an "Edit Token" form, each configured provider row offers a **"Rotate Credentials"** guided flow (`3-step centered Dialog`):
  1. Pre-fills name/kind/fields (without secrets, which are never returned) to create a new provider (`POST /providers`).
  2. Lists all nodes currently bound to the old provider (`ip_provider_id` / `dns_provider_id`) and executes `PATCH /nodes/{id}` to rebind them.
  3. Deletes the superseded provider (`DELETE /providers/{id}`), surfacing any failures before cleanup.

### 2.5 Account & Admin Step-Up Guardrails (`S15`, `S16`)
- **One-Time Recovery Codes**: Immediately after `POST /auth/totp/enable`, display the 8 recovery codes in a blocking confirmation modal with **Copy All**, **Download `.txt`**, and an explicit *"I have saved these recovery codes"* acknowledgment before closing.
- **Step-Up Re-Authentication**: Resetting another admin's password (`POST /admins/{id}/reset-password`) uses a dedicated modal requiring the acting admin's `current_password` and `totp_code` (if TOTP enabled), plus explicit notice that all active sessions for the target admin will be revoked.
- **Self/Last-Admin Guard**: Disable or clearly annotate the delete action for the signed-in admin's own row and when `admins.length === 1` (mirroring backend `409`).

---

## 3. Real-Time SSE Updates vs. Explicit Mutation UX

The Admin API provides `GET /api/v1/events/stream` emitting `metric_tick` (15s), `node_status`, and `alert_transition` events (capped at 64 concurrent SSE clients).

- **Non-Destructive Live Updating**:
  - **Telemetry & Badges**: `metric_tick`, `node_status`, and `alert_transition` silently update read-only status indicators, sparklines, fleet KPIs, active alert counters, and node table status pills without triggering full-page spinners or scroll jumps.
  - **Never Clobber Active Edits**: Open modals, drawers, or dirty form fields (e.g., editing a node's `core_config` or a chain's hops) are **strictly isolated** from live SSE state updates. If a `node_status` event arrives for a node currently open in an editor, show a non-intrusive inline notice (*"Node state updated remotely at HH:MM:SS — Refresh snapshot"*) instead of overwriting unsaved input.
- **Connection Health, Live/Pause Control & Sync Warnings**:
  - Global header displays an interactive **`LiveStatusPill`** (`Live` / `Reconnecting…` / `Paused` / `Polling Fallback`) with `aria-pressed` so operators can pause and resume live SSE updates on demand.
  - If SSE returns `503` (64-client hub cap) or drops repeatedly, automatically fall back to periodic `GET /metrics/summary` + `GET /alerts/events?limit=15` polling with a manual **Reconnect Stream** action.
  - Whenever any mutation response carries `X-Waygate-Sync-Warning` (`"node config sync failed"` / `"live user sync failed"`), a global **`useSyncWarningToast`** displays a persistent warning toast (`id: "sync-warning"`) alerting the operator that database state diverged from one or more agents.
- **In-Place Incident Awareness (`Notifications Center` Popover/Drawer)**:
  - Clicking the `TopPillNavBar` **Notifications** Bell button (showing the unclipped `<active_alerts_count>` badge only when `> 0`) opens a `380px–420px` floating popover on desktop/tablet (or bottom sheet/drawer on mobile) without forcing operators off their active workbench.
  - Surfaces `Notifications · <N> Active · SSE Live` with `All | Firing | System` tabs, backend-grounded `alert_events` / `alert_transition` SSE cards (`node_unreachable`, `ip_probe_failed` with severity, node name, RFC 5737 IP, relative timestamp, and `Mute 1h` / `Inspect` actions) alongside `ip_rotations` / `node_status` sync cards, footer navigation (`View all in Alerts ↗` → `S11`, `Notification Settings` → `S17?tab=telegram`), and `"All clear · No active alerts"` empty state (shown only when `active_alerts_count === 0` and no nodes need attention).
- **CSRF Token Synchronization**:
  - Store `csrf_token` in memory (bootstrapped via `GET /auth/me` or login response). Whenever `POST /auth/totp/enable`, `POST /auth/totp/disable`, or `POST /auth/change-password` succeeds, immediately replace the in-memory `csrf_token` with the rotated token from the response so subsequent mutations never fail with `403 csrf_failed`.

---

## 4. Pagination, Filtering & Data-Loading Strategy

Because backend list endpoints return `{"items": [...]}` with **zero `total` or cursor metadata**, the UX uses two explicit strategies matched to backend capabilities:

| Endpoint Category | Endpoints | UX Strategy |
|---|---|---|
| **Unbounded Full-List Entities** | `/nodes`, `/users`, `/subscriptions`, `/gateways`, `/chains`, `/providers`, `/admins`, `/auth/sessions`, `/alerts/rules`, `/alerts/mutes` | Fetch full list once; perform instant **client-side search, sorting, and page slicing** (`25`/`50`/`100` rows per page) while preserving server filters (`enabled`, `status`, `search`, `user_id`, `category`) where available to minimize payload or keep URL shareable. |
| **Server-Capped Recent Logs (No Offset)** | `/alerts/events` (`limit` 1..500, def 100), `/ip/checks` (`limit` 1..500, def 100), `/ip/rotations` (`limit` 1..200, def 50) | Provide a **Window Size selector** (e.g., `50 / 100 / 250 / 500` or `50 / 100 / 200` for rotations) plus server query filters (`state`, `source`, `node_id`), and explicitly label the footer *"Showing up to N most recent entries"* so operators never mistake a server cap for the complete historical total. |
| **Offset-Paginated Audit Trail** | `/audit` (`limit` 1..500, `offset` >= 0) | Use **`limit + 1` probing**: request `pageSize + 1` items (e.g., `51` for a `50`-row page, clamped to max `500`); render the first `pageSize` rows and enable **Next Page** only when `items.length > pageSize`. Display *"Page K (items X–Y)"* without fabricating a total count. |
| **Bucketed Timeseries** | `/metrics/timeseries` (`1h`, `6h`, `24h`, `7d`) | Render segmented range switcher (`1h` default / `6h` / `24h` / `7d`) corresponding directly to the 60 / 72 / 96 / 168 backend points. |

---

## 5. Desktop-First Viewport Strategy & Responsive Adaptation

- **Primary Target (Desktop `>= 1280px`)**: High-density operational console with a single desktop brand logo in `FloatingIconRail` (`64px` collapsed `W` ↔ `220px` expanded `W waygate`, persisted in `localStorage` `waygate.sidebar.expanded`), controlled by a prominent bordered Expand/Collapse toggle at top-left of `TopPillNavBar` (`hidden md:inline-flex`, zero duplicate top navigation bars), always-visible compact inline filter strips using tokenized custom Radix `Select` dropdowns, uniform row hover across sticky table columns, clickable bento panels/node rows, split-pane config diff/preview (`S05`), dedicated full-width interactive Chain Canvas (`S06c`), unified centered `Dialog` modals for all create/edit forms, and non-blocking right-hand read-only inspection/delivery drawers (`Notifications`, `Delivery & QR`, `Alert Event`, `Audit Detail`).
- **Tablet (`768px–1279px`)**: Expandable rail (`64px` ↔ `220px` overlay), 2-column summary grids, stacked config editor/diff tabs instead of split-screen, horizontally scrollable data tables with pinned primary identifier + action columns.
- **Mobile (`< 768px`, tested at `390×844`)**: Optimized for **on-call incident triage & quick subscription sharing**, not heavy raw JSON authoring:
  - Bottom/drawer navigation, compact 2–3 line clickable summary cards (`Name + Core + Status` and a secondary IP/port line — never 6-row `label:value` table dumps), `>= 44×44px` touch targets on all buttons and filter pills, full-width search inputs (`w-full sm:w-56`), one-tap Copy Sub URL / QR code (`S10`), quick Sync/Restart/Mute actions (`S05`, `S11`), and explicit read-friendly notice when opening `raw` JSON/HAProxy editors on narrow screens.
- **Localization (EN / RU)**: All Admin UI labels, statuses, tooltips, and ARIA strings support English and Russian via `I18nProvider` + `LangSwitcher` (`localStorage` key `waygate.lang`, matching legacy `web/`).
- **Public Subscription Page (`P01`)**: Server-rendered by `waygated` (`internal/sub/html.go`) on `sub_listen` (outside the admin SPA), mobile-first & desktop-clean, since end-users frequently open subscription links directly on iOS/Android phones to tap deep links (`Happ`, `v2rayNG`, `Hiddify`, `Streisand`, `Shadowrocket`, `Clash`).
