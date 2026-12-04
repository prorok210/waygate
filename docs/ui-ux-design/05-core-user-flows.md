# 05 — Core End-to-End User Flows

All examples use synthetic RFC 5737 (`192.0.2.0/24`, `198.51.100.0/24`, `203.0.113.0/24`), RFC 3849 (`2001:db8::/32`), ULA (`fd00:db8::/48`), RFC 1918 (`10.250.0.0/24`), and `example.com` identifiers. UI copy supports EN and RU localization via `I18nProvider` and `LangSwitcher` (examples below are shown in English).

---

## Flow 1 — App Boot (`S00`), Admin Login (`S01`), 2FA/TOTP Challenge (`S02`) & Recovery Flow (`S03`)

- **Entry Point**: Initial app load or unauthenticated visit to any Admin Console URL (`/`, `/nodes`, etc.) entering at `S00 · App Boot & Session Loading`, then routing to `/login` (`S01`) or `/`.
- **Preconditions**: At least one admin exists in `waygated` (created via `waygated admin init`). Browser has no valid `waygate_session` cookie (confirmed by `GET /api/v1/auth/me` returning `401`).
- **Permissions / Confirmations**: Public auth endpoints (`10/min/IP` rate limit); Argon2id semaphore (`4` slots, `2s` timeout).

### Step-by-Step Actions & Transitions
1. **App Boot & Session Gate (`S00`)**:
   - On cold load, `S00 · App Boot & Session Loading` renders on the `#07070A` obsidian canvas with subtle violet/teal glow, centered `waygate` Brand Mark + `Space Grotesk` wordmark, thin gradient progress bar, and status (`Connecting to control plane…` → `Verifying session…`).
   - App calls `GET /api/v1/health` (displaying build version/embedded badge in `S00` once resolved) followed by `GET /api/v1/auth/me`:
     - If `/health` fails (network error / `502` / `503`), `S00` displays the **Boot Connection Error** state (`Control plane unreachable · Retry`) without redirecting.
     - If `/auth/me` returns `200`, client hydrates `admin` + in-memory `csrf_token`, opens SSE `GET /api/v1/events/stream`, and navigates directly to intended `returnUrl` or `S03 · Cluster Overview` (`/`).
     - If `/auth/me` returns `401`, client stores intended `returnUrl` and routes cleanly to `S01 · Sign In` (`/login`).
2. **Credential Submission (`S01`)**:
   - `S01` renders a focused `420px` obsidian bento auth card.
   - Operator enters `username` (e.g., `ops-admin`) and `password`, then clicks **Sign In**.
   - UI calls `POST /api/v1/auth/login` with `Content-Type: application/json`.
3. **Branch A — TOTP Disabled**:
   - Server sets `waygate_session` HttpOnly cookie and returns `200` with `{authenticated: true, totp_required: false, admin: {...}, csrf_token: "..."}`.
   - Client stores `csrf_token` in memory, opens SSE `GET /api/v1/events/stream`, and navigates to intended route (default `/` `S03`).
4. **Branch B — TOTP Enabled (`S01` → `S02`)**:
   - Server returns `200` with `{authenticated: false, totp_required: true, challenge_token: "<token>"}`.
   - UI navigates to `/login/totp` (`S02`), keeping `challenge_token` in memory only (never `localStorage`), and renders a 6-digit TOTP input plus a **"Use a recovery code instead"** toggle.
   - Operator enters either a 6-digit TOTP code (e.g., `482910`) or an 8-code recovery token and clicks **Verify & Sign In**.
   - UI calls `POST /api/v1/auth/totp` `{challenge_token, code}`.
5. **Challenge Verified**:
   - Server sets `waygate_session` cookie and returns `{authenticated: true, totp_required: false, admin, csrf_token}`.
   - If a recovery code was used, UI surfaces a post-login banner suggesting checking remaining codes / re-enrolling in `S15`.

### Exact API Calls
- `GET /api/v1/health`
- `GET /api/v1/auth/me`
- `POST /api/v1/auth/login`
- `POST /api/v1/auth/totp`
- `GET /api/v1/events/stream` (post-auth)

### Success & Failure Handling
- **`401 unauthorized`**: Inline banner `"Invalid username or password"` (on `S01`) or `"Invalid or expired verification code"` (on `S02`; tracks remaining attempts mentally or clears expired challenge after 5 failures and offers **"Back to Sign In"**).
- **`429 rate_limited`**: Read `Retry-After` header; disable submit button with live countdown (`"Too many attempts. Try again in 42s."`).
- **`503 auth_busy`**: Show `"Authentication service is busy — please retry in a few seconds"` with form values preserved; if `challenge_token` capacity (`1024`) is saturated, prompt retry without clearing credentials.

---

## Flow 2 — Cluster Overview, Notifications Center & Live Incident Triage (`S03` → `S05` / `S11`)

- **Entry Point**: Authenticated landing on Cluster Overview `/` (`S03`), clicking the `TopPillNavBar` **Notifications** Bell button (with dynamic `<active_alerts_count>` badge when `> 0`) to open `Notifications Center`, or clicking `View all in Alerts ↗` (`S11`).
- **Preconditions**: Valid admin session; `GET /api/v1/events/stream` open (or polling fallback active).
- **Permissions / Confirmations**: Destructive node restart requires confirmation dialog; alert mute opens a centered `Dialog` (`Create Alert Mute`) for preset/reason selection.

### Step-by-Step Actions & Transitions
1. **Initial Hydration (`S03` & `Notifications Center`)**:
   - UI loads `GET /api/v1/metrics/summary`, `GET /api/v1/nodes`, `GET /api/v1/alerts/events?limit=15` (omitting `state` so both firing and recently resolved alerts appear), `GET /api/v1/audit?limit=5` (`Recent Audit Activity`), and recent `GET /api/v1/ip/rotations?limit=20`.
   - `TopPillNavBar` displays the interactive **`LiveStatusPill`** (`Live / Pause`), **`LangSwitcher`** (`EN | RU`), and the **Notifications** Bell button with dynamic `active_alerts_count` badge (hidden when `0`).
   - Any enabled node with `!xray_up || last_error !== "" || apply_error` increments `Needs Attention`, suppresses `"All clear"`, and renders its verbatim `last_error` / `apply_error` banner inside `Live Fleet`.
2. **Live Incident Arrival (SSE) & In-Place `Notifications Center` Triage**:
   - `alert_transition` arrives (`state: "firing"`, e.g., `rule_name: "node_unreachable"` or `"ip_probe_failed"` on `exit-us-03` at `203.0.113.77`) and `metric_tick` updates `xray_up: false` / `last_error` in the node health matrix without resetting scroll position.
   - Clicking the Bell button opens **`Notifications Center`** (`380–420px` popover on desktop/tablet; bottom sheet/drawer on mobile) with `Notifications · <N> Active · SSE Live` header, `All | Firing | System` filter tabs, backend-grounded alert & `ip_rotations`/node sync cards, quick actions (`Mute 1h` / `Inspect`), and footer actions (`View all in Alerts ↗` → `S11`, `Notification Settings` → `S17?tab=telegram`). When `0` active alerts or system items exist, displays `"All clear · No active alerts"`.
   - `Recent Alert Transitions` on `S03` shows firing alerts first and recently resolved alerts when `firing === 0`, alongside the `Recent Audit Activity` card (`5` latest entries + `View Audit ↗`).
   - If any mutation response includes `X-Waygate-Sync-Warning`, `useSyncWarningToast` surfaces a persistent warning toast (`id: "sync-warning"`).
3. **Node Drill-Down (`S03` → `S05`)**:
   - Operator clicks `edge-ams-01` → navigates to `/nodes/2?tab=overview` (`S05`).
   - UI calls `GET /api/v1/nodes/2/detail` and `GET /api/v1/metrics/timeseries?node_id=2&range=1h`.
   - Operator inspects `xray_status.last_error`, `mtls_cert.days_left`, and recent `latest_ip_checks`.
4. **Live Host Diagnostics (`S05?tab=host`)**:
   - Operator switches to **Host Diagnostics** tab; UI calls `GET /api/v1/nodes/2/hostinfo` (live mTLS hop to agent) showing OS/kernel, CPU cores, RAM/swap, disk mount usage, network interfaces (`eth0`, `wg0`), `tcp_congestion` (`bbr`), and socket counts.
5. **Remediation & Silencing**:
   - **Option A (Mute while fixing)**: Click **Mute Node/Rule** → opens Mute modal (`preset: "1h"`, `reason: "Investigating core crash"`) → `POST /api/v1/alerts/mutes` (`rule_id`, `node_id`). Suppresses Telegram spam while preserving `alert_events`.
   - **Option B (Restart Core)**: Click **Restart Core** → confirmation dialog warns of brief active-connection interruption → `POST /api/v1/nodes/2/restart` (up to `60s` sync wait).
   - **Option C (Force Sync)**: Click **Sync Config & Users** → `POST /api/v1/nodes/2/sync`.
6. **Resolution**:
   - Next 15s collector tick triggers SSE `node_status` (`xray_up: true`) and `alert_transition` (`state: "resolved"`). Active alert badge decrements automatically.

### Exact API Calls
- `GET /api/v1/events/stream`
- `GET /api/v1/metrics/summary`, `GET /api/v1/nodes`, `GET /api/v1/alerts/events?limit=15`, `GET /api/v1/audit?limit=5`
- `GET /api/v1/nodes/{id}/detail`, `GET /api/v1/metrics/timeseries?node_id={id}&range=1h`
- `GET /api/v1/nodes/{id}/hostinfo`
- `POST /api/v1/alerts/mutes`
- `POST /api/v1/nodes/{id}/restart` / `POST /api/v1/nodes/{id}/sync`

### Failure Handling
- **`502 node_unreachable`** on `hostinfo`, `sync`, or `restart`: Display exact mTLS/agent failure message (`last_error`), distinguish agent connectivity failure from core process failure, and keep Mute action available.
- **SSE `503`** (64-client cap) or network drop: `LiveStatusPill` transitions to `Polling Fallback` and polls `/metrics/summary` + `/alerts/events?limit=15` every 15s (or pauses completely when operator toggles `Paused`).

---

## Flow 3 — Node Onboarding, REALITY Keygen & Multi-Core Config Preview, Dry-Run, Diff & Apply (`S04` → `S05`)

- **Entry Point**: **Add Node** button on Nodes Inventory `/nodes` (`S04`), followed by Core Config Workbench `/nodes/:id?tab=config` (`S05`).
- **Preconditions**: `waygate-agent` installed on target host listening on mTLS address (e.g., `10.250.0.11:9223`, `198.51.100.20:9223`, or `fra01.example.com:9223`) with valid mTLS cert matching SAN.
- **Permissions / Confirmations**: Saving raw/template config with `apply: true` warns about potential core reload/restart.

### Step-by-Step Actions & Transitions
1. **Load Driver Catalog & Providers (`S04`)**:
   - On centered **`Add Cluster Node` `Dialog`** (`size="lg"`, `740px`) open, UI ensures `GET /api/v1/cores` (returns `xray` and `haproxy` specs, capabilities, default configs, field metadata) and `GET /api/v1/providers` are loaded.
2. **Basic Node Onboarding (`S04`)**:
   - Operator picks `core_type` (`xray` or `haproxy`), enters `name` (`edge-fra-01`), `agent_addr` (`10.250.0.11:9223`, `198.51.100.20:9223`, or `fra01.example.com:9223` without scheme), `public_ipv4` (`198.51.100.20`), optional `public_ipv6` (`2001:db8::20`), `public_domain` (`fra01.example.com`), `wg_ip` (`10.250.0.11`), ports (`direct_port: 8443`, `transit_port: 8444`), and optional `ip_provider_id`/`dns_provider_id` + non-secret metadata.
   - If `core_type === "xray"`: Operator clicks **Generate REALITY Keypair** → `POST /api/v1/nodes/reality-keygen` `{}` populates `reality_private_key` (write-only), `reality_public_key`, and `reality_short_id` (16 hex chars). Operator selects `reality_mode` (`self_steal` or `external`) and transport (`xhttp` or `vision`; if extended transport `ws`/`grpc`/`httpupgrade` is desired, UI notes it applies in step 3 via Core Config).
   - Operator submits **Create Node** → `POST /api/v1/nodes` (`201 Created`).
3. **Config Workbench — Per-Node Core Switcher, Specialized Core Form, JSON Editor & Mode Editing (`S05?tab=config`)**:
   - Operator opens `/nodes/{id}?tab=config` by clicking any node row/card in `S03` or `S04`.
   - UI fetches `GET /api/v1/nodes/{id}/config?reveal_secrets=false` and `GET /api/v1/cores`, showing the per-node **Core Driver switcher** (`Xray (VLESS)` ↔ `HAProxy`, using tokenized custom `Select` or segmented switch), current `config_mode` (`managed` | `template` | `raw`), `rendered_config`, `deployed_config`, `rendered_hash`, `deployed_hash`, and `in_sync` badge. Global client templates remain accessible in `Settings → Core & Templates` (`S17?tab=core`).
   - Workbench exposes a single top-level **`Form | JSON | Diff`** switcher:
     - **`Form` (`NodeCoreForm`)**: Specialized driver sections (plus optional read-only rendered preview pane) — for **Xray**: `Transport` (`client_transport`, `transit_transport`, `client_fingerprint`, `spider_x`, `xhttp_*`, conditional WS/gRPC/HTTPUpgrade fields), `REALITY` (inline **Generate REALITY Keypair** calling `POST /api/v1/nodes/reality-keygen` + one-click **Apply keys to node**), `Keepalive` (`xmux.*`, `sockopt.*`), and `Routing & Sniffing` (`domain_strategy`, `sniffing.enabled`, `block_private_ips`, `dest_override`, `route_only`); for **HAProxy**: `Frontends` (`bind_ipv4`/`bind_ipv6`, `default_listen_port`), `Routing` (`sni_routing_mode`, `send_proxy_v2`, `tcpka`, `splice_auto`, `dontlognull`, `tcplog`, plus **`HAProxyActiveRoutesTable`** showing live referencing chain routes), and `Limits` (`maxconn`, `timeout_*`).
     - **`JSON` (`NodeCoreJsonEditor`)**: Full `core_config` / `template` / `raw` editor with **`Format JSON`**, live JSON syntax validity pill, `Load from Rendered`, `Copy`, and explicit **Reveal / Mask Secrets** toggle (`GET /api/v1/nodes/{id}/config?reveal_secrets=true`).
     - **`Diff` (`CodeDiffWorkbench`)**: Side-by-side `Rendered ↔ Deployed` diff on flat `#0D0D14` panes.
   - Operator switches `config_mode` to `template` (JSON override <= 256 KiB for Xray or allowlisted `HAProxyTemplateOverrides` for HAProxy) or `raw` (full Xray JSON <= 1 MiB preserving `api` inbound + `dialerProxy` graph, or full HAProxy text), or updates extended `core_config` fields (e.g., `client_transport: "ws"`).
4. **Preview (`POST .../config/preview`)**:
   - Operator clicks **Preview Rendered Config** → `POST /api/v1/nodes/{id}/config/preview` `{core_type, core_config, config_mode, config_template, reveal_secrets}` (no DB write).
   - UI renders a **Side-by-Side Diff**: *Live Deployed Config* vs. *Candidate Rendered Config*, displaying `rendered_hash` and `structural_hash`.
5. **Validate & Agent Dry-Run (`POST .../config/validate`)**:
   - Operator checks **Run live agent dry-run** (`dry_run_agent: true`) and clicks **Validate**.
   - UI calls `POST /api/v1/nodes/{id}/config/validate` → displays `valid`, `errors[]`, `warnings[]`, `agent_checked`, `agent_valid`, and `agent_error`.
6. **Save & Apply (`PUT .../config`) or Reset (`POST .../config/reset`)**:
   - **Save & Apply**: Operator clicks **Save & Apply to Node** → `PUT /api/v1/nodes/{id}/config` with `apply: true`. Server returns `200` with `{applied, applied_hash, apply_error, node}`.
   - **Reset**: Clicking **Reset to Managed Defaults** opens confirmation dialog → `POST /api/v1/nodes/{id}/config/reset` `{apply: true/false}`.

### Exact API Calls
- `GET /api/v1/cores`, `GET /api/v1/providers`
- `POST /api/v1/nodes/reality-keygen`, `POST /api/v1/nodes`
- `GET /api/v1/nodes/{id}/config?reveal_secrets=false|true`
- `POST /api/v1/nodes/{id}/config/preview`
- `POST /api/v1/nodes/{id}/config/validate`
- `PUT /api/v1/nodes/{id}/config`
- `POST /api/v1/nodes/{id}/config/reset`

### Success & Failure / Rollback Handling
- **Success**: `in_sync` badge turns green (`rendered_hash === deployed_hash`); SSE emits `node_status` (`action: "config_apply"`).
- **Validation Error (`400` or `valid: false`)**: Highlight exact `errors[]` / `agent_error` lines in the workbench; prevent misleading "in sync" display.
- **Detached Apply Failure (`200` with `applied: false`, `apply_error != ""`)**: Prominently warn `"Configuration saved to database, but live apply on node failed: <apply_error>. Rendered vs. Deployed remain out of sync."` and offer **Retry Sync** (`POST /nodes/{id}/sync`).

---

## Flow 4 — Multi-Hop Chains Inventory, `Probe All`, Dedicated Chain Detail Canvas & Fail-Closed Reconcile (`S06` → `S06c`)

- **Entry Point**: Chains `/chains` (`S06`), clicking any chain row to open **`S06c · Chain Detail`** (`/chains/:id`), or clicking `Create Chain` (single `<Plus />` icon) to open `/chains/new` (`S06c` in creation mode).
- **Preconditions**: At least one enabled `xray` node with public IPv4/IPv6; optional `haproxy` relay nodes and external gateways (`S07`).
- **Permissions / Confirmations**: Creating/editing an enabled chain reconciles affected nodes immediately; confirmation notes live reload across involved nodes.

### Step-by-Step Actions & Transitions
1. **Browse Chains Inventory & Run `Probe All` (`S06`)**:
   - UI fetches `GET /api/v1/chains`, `GET /api/v1/nodes`, and `GET /api/v1/gateways`.
   - `S06` displays a clean, pure **Chains Inventory `DataTable`** (`Name`, `Status`, `Hops`, `xray`/`haproxy` core badges, `Last Probe / RTT`, `Linked Subscriptions`, `Actions` — **zero expanded bottom preview**).
   - Operator can click **`Probe All`** (`Button/Secondary` in header) to probe all enabled chains (`POST /api/v1/chains/{id}/probe` with bounded concurrency) and watch live per-chain RTT or failure badges update directly inside the table rows.
   - Clicking any chain row navigates directly to `/chains/:id` (`S06c`).
2. **Open Dedicated Interactive Chain Detail Canvas (`S06` → `S06c · Chain Detail` `/chains/:id` or `/chains/new`)**:
   - Breadcrumbs show `Chains / eu-relay-exit` (or `Chains / New Chain`).
   - Inline editable chain metadata bar (`Name`, `Label`, `Entry Port` `0` for auto-allocate or `1..65535`, `Egress Mode` `direct` | `gateway` | `blackhole` via custom Radix `Select`, optional `Gateway` picker, and `Enabled` switch).
   - **Full-Width Interactive Chain Canvas (`TransitPatchbay` + `ChainPuzzleBuilder` + Zoom Controls):**
     - **Zoom Toolbar (`− | 100% | + | Auto-Fit`):** Long chains (e.g., 5–16 hops) automatically scale down via `Auto-Fit` so the entire routing path stays visible without horizontal clipping; operators can zoom in/out or snap back to `Auto-Fit`.
     - **Full-Card Hop Drag-and-Drop + Keyboard Reordering:** Operators drag **anywhere on a hop card** (not a tiny drag handle) to reorder hops, or drag/click items from the Resource Catalog (Nodes/Gateways) alongside accessible `Move Up` / `Move Down` buttons.
     - **Hop 0 (Entry):** Picker filters strictly to `enabled === true` nodes with `public_ipv4 || public_ipv6` (e.g., `relay-nl-02` `haproxy`, `transit_family: "ipv4"`, `Entry Relay` role tag).
     - **Client-Terminating Hop:** Selecting `edge-fra-01` (`xray`, `SupportsClientTermination: true`) with `transit_family: "wg0"` automatically marks it with the `Client Termination · Billing` header tag (`#4FD1C5` dot/top accent strip) inside uniform `1px` structural capsule borders and updates the 1-line header legend (`Entry Relay → Client Termination (Traffic Accounting) → Egress`).
     - **Preventative Placement Guardrails:** Real-time validation disables `haproxy` after the Client Termination hop, as final hop, or immediately before a `gateway` hop; already-used `node_id`/`gateway_id` values are disabled; intermediate `gateway` hops lock `transit_family` to `"auto"`.
3. **Save / Create & Reconcile with Automatic Rollback (`S06c`)**:
   - Operator clicks **`Save & Reconcile`** (or **`Create & Reconcile`** on `/chains/new`).
   - UI shows blocking status `"Validating routing graph and updating affected nodes…"` while calling `PATCH /api/v1/chains/{id}` or `POST /api/v1/chains`.
   - Server returns `200`/`201` with assigned `entry_port` and generated `transit_uuid`s; UI updates the canvas in place (or routes from `/chains/new` to `/chains/:id`).
4. **Inline Probe Failure Localization on the Canvas (`S06c` → `POST /api/v1/chains/{id}/probe`)**:
   - Operator clicks **`Probe Chain`** in the `S06c` header (with optional custom `probe_url`, default `https://probe.example.com/trace`).
   - UI calls `POST /api/v1/chains/{id}/probe` and visualizes edge states directly on the Chain Canvas (`probing` / `ok` / `degraded` / `fail` / `skipped-wg0` / `skipped-fail`). When any hop or egress check fails, the **exact broken hop/edge** renders a crimson break marker + inline error callout right on the diagram, paired with the Stepwise Hop Probe details table below (`from → to`, `transit_family`, `target`, `rtt_ms`, `ok` / `skipped`, and optional `gateway_probe` egress IP `203.0.113.77`).

### Exact API Calls
- `GET /api/v1/chains`, `GET /api/v1/nodes`, `GET /api/v1/gateways`
- `POST /api/v1/chains`, `GET /api/v1/chains/{id}`, `PATCH /api/v1/chains/{id}`, `DELETE /api/v1/chains/{id}`
- `POST /api/v1/chains/{id}/probe` (`S06` `Probe All` and `S06c` `Probe Chain`)

### Failure & Rollback Handling
- **Graph Validation Failure (`400`)**: e.g., missing terminating `xray` hop, duplicate node, invalid `haproxy` placement, or `sni_routing_mode: "off"` collision on shared port → inline validation alert on `S06c` pointing to the offending hop before or after submission.
- **Reconcile Failure (`502` / `409`)**: Backend automatically restores prior DB state and rolls back already-updated nodes. `S06c` displays an explicit **Rollback Confirmed** alert with the failing node error, preserving the operator's unsaved edits on the canvas.

---

## Flow 5 — Users Directory, User Detail & Subscriptions Delivery (`S08` / `S09` / `S10`)

- **Entry Point**: **Users** directory `/users` (`S08`), User Detail `/users/:id` (`S09`), or **Subscriptions** `/subscriptions` (`S10`).
- **Preconditions**: At least one enabled chain exists (for active delivery).
- **Permissions / Confirmations**: Token rotation invalidates old subscription URLs immediately (requires confirmation); deleting user cascades to all subscriptions and syncs Xray.

### Step-by-Step Actions & Transitions
1. **Create User with Initial Subscription (`S08`)**:
   - Operator clicks the single **`New User`** primary CTA (opens centered `Dialog`, `size="md"`, `560px`; zero duplicate low-count CTA), enters `username` (`alice.ops`), `display_name` (`Alice`), `telegram_id` (`100020003`), and toggles **Create initial subscription** (`name: "laptop-main"`, `traffic_limit_bytes: 100 GiB`, `traffic_reset_strategy: "month"`, `expire_at`, `chain_ids: [1, 2]`).
   - UI calls `POST /api/v1/users` (`201 Created`), automatically syncing Xray nodes.
2. **Inspect User Detail & Owned Subscriptions (`S08` → `S09` & `S10`)**:
   - On `/users`, each User row displays a **Per-Subscription IP Activity summary (`IP — subscription`)** with **zero inline `>` accordion chevrons**. Clicking any User row navigates directly to **`/users/:id` (`S09`)**, showing user metadata, per-subscription `IP Activity Log`, and the full Owned Subscriptions table. Row actions (`Add Subscription`, `Edit`) open centered `Dialog` forms.
   - On **`/subscriptions` (`S10`)** and `S09`, each subscription row displays: subscription `name` (`laptop-main`), `StatusBadge` (`active` | `disabled` | `expired` | `limited`), quota readout + `SegmentedQuotaBar` (or explicit `"Unlimited"` pill when `traffic_limit_bytes === 0`), `expire_at`, **`N chains` violet pill** whose hover/click/keyboard **`HoverPopover` (`Bound Chains`)** lists clickable keyboard-tabbable links to `/chains/:id` and truncated 8-char `client_uuid`s (`0 chains` renders a muted pill), multi-chip **`Online IPs`** list, and row actions: **`Delivery / QR`**, **`Rotate Token`**, **`Edit`** (centered `Dialog`).
   - Clicking **`Edit`** opens the centered `SubscriptionForm` `Dialog`, calling `GET /api/v1/subscriptions/{id}` (live quota/expiry re-evaluation), showing `chains[]` with `chain_name`, `chain_label`, per-link `client_uuid` (noting shared `(entry_node, effective_entry_port)` UUIDs), and allowing limit/expiry/`reset_traffic: true` updates via `PATCH /api/v1/subscriptions/{id}`.
3. **Open `480px` Read-Only Subscription Delivery Drawer & QR (`S09` / `S10`)**:
   - Clicking **`Delivery / QR`** calls `GET /api/v1/subscriptions/{id}/subscription` and opens the **`480px` right Subscription Delivery `Drawer`** (`100vw` delivery sheet on mobile `390×844`).
   - Drawer displays:
     - Inline white-backed `qr_svg` (`#FFFFFF` container) and copyable `sub_url` (e.g., `https://sub.example.com/sub/<token>`).
     - Format tabs for the 5 preview payloads returned by API: `VLESS`, `sing-box`, `Clash`, `HTML`, `JSON` — plus quick copy links and note for `?format=xray` and `?format=xray-json` (for clients requesting raw Xray JSON from `sub_listen`).
4. **Rotate Subscription Token (`S09` / `S10`)**:
   - If a link leaks, operator clicks **Rotate Token** (in the subscription row or inside the Delivery Drawer) → confirms `ConfirmDialog` explaining that the old `sub_url` stops working immediately while existing `vless_uuid`/`client_uuid` tunnel credentials remain intact → `POST /api/v1/subscriptions/{id}/rotate-token` → refreshes `sub_url` and `qr_svg`.

### Exact API Calls
- `GET /api/v1/users`, `POST /api/v1/users`, `GET/PATCH/DELETE /api/v1/users/{id}`
- `GET /api/v1/subscriptions?user_id={id}`, `POST /api/v1/subscriptions`, `GET/PATCH/DELETE /api/v1/subscriptions/{id}`
- `POST /api/v1/subscriptions/{id}/rotate-token`
- `GET /api/v1/subscriptions/{id}/subscription`

### Failure Handling
- **Inactive subscription preview (`409 subscription_inactive`):** Replace preview payload area with a plain-language status explanation (`disabled`, `expired`, `limited`, or owner disabled) and quick action to re-enable or reset traffic (do not show raw HTTP status codes as the headline).
- **Duplicate name / username (`409`):** Inline field error on `username` or `name`.
- **Partial live user sync (`X-Waygate-Sync-Warning`):** Persisted change succeeds while `useSyncWarningToast` alerts the operator that one or more Xray nodes need manual sync.

---

## Flow 6 — Staged 5-Step Fail-Closed IP Rotation vs. One-Click Rotate (`S12` & `S05`)

- **Entry Point**: IP Health & Rotations `/ip-lifecycle?tab=rotations` (`S12`) or quick action in Node Detail `/nodes/:id?tab=ip` (`S05`).
- **Preconditions**: Target node has an IPv4/IPv6 address and optionally bound `ip_provider_id` / `dns_provider_id`.
- **Permissions / Confirmations**: Cutover & One-Click Rotate mutate live cloud IPs, DNS records, and cluster configs; require explicit operator confirmation.

### Path A — Recommended Staged 5-Step Wizard (`S12`)
1. **Inspect IP Health (`S12?tab=checks`)**:
   - Operator reviews `GET /api/v1/ip/checks` or clicks **Run IP Checks** (`POST /api/v1/ip/checks/run` `{node_id}`) and sees `edge-fra-01` (`198.51.100.20:8443`) failing (`ok: false`).
2. **Step 1 — Plan (`POST /api/v1/ip/rotations/plan`)**:
   - Operator clicks **`Plan Staged Rotation`** (single-icon button, opening centered `Dialog` `size="lg"`), selects `node_id`, optional `provider_id`/`dns_provider_id`, `allocate_ipv4: true` (or manual `new_ipv4: "198.51.100.44"`), and `domain` (`fra01.example.com`).
   - API returns `IPRotationDTO` in state `planned` (`201 Created`), populating `plan` and `rollback` snapshots.
3. **Step 2 — Gate (`POST /api/v1/ip/rotations/{id}/gate`)**:
   - Operator reviews planned changes and clicks **Run Gate Check**.
   - Transitions `planned → gated`.
4. **Step 3 — Cutover (`POST /api/v1/ip/rotations/{id}/cutover`)**:
   - Operator confirms cutover modal → executes VM IP allocation/assignment, DNS A/AAAA update, node record update, and cluster reconciliation.
   - Transitions `gated → cutting_over → verifying`, showing `new_ipv4` / `new_ipv6`.
5. **Step 4 — Verify (`POST /api/v1/ip/rotations/{id}/verify`)**:
   - Operator clicks **Verify New IP & Complete** → probes new IP(s) and resets IP failure counters.
   - Transitions `verifying → completed`.
6. **Step 5 (Escape Hatch) — Rollback (`POST /api/v1/ip/rotations/{id}/rollback`)**:
   - Available anytime in `gated`, `cutting_over`, `verifying`, or `failed`.
   - Confirmation modal explains that prior IP assignment, DNS records, and node configs will be restored → transitions to `rolling_back → rolled_back`.

### Path B — One-Click Rotate Shortcut (`S05` / `S12`)
- Operator opens Node Detail (`S05`) → **Quick Rotate IP** → chooses `family: "ipv4" | "ipv6"` → confirms warning modal (*"Skips manual gate/verify pause; allocates, updates DNS, and reconciles immediately"*).
- Calls `POST /api/v1/nodes/{id}/rotate-ip` `{"family":"ipv4"}`.
- Displays `NodeRotateIPResponse` summary checklist: `old_ip → new_ip`, `steps_completed[]`, `dns_updated` (`dns_domain` / `dns_error`), and `reconciled` (`reconcile_error`).

### Failure Handling
- **`409 conflict`** on gate or invalid state transition: Refresh `GET /api/v1/ip/rotations` and display exact transition/busy error.
- **`502 ip_rotation_failed`** on `verify`: Keep rotation in `verifying`/`failed` state with **Rollback Rotation** highlighted as the primary recovery action.

---

## Flow 7 — Provider Binding & Credential Rotation Workaround (`S13` & `S05`)

- **Entry Point**: Cloud & DNS Providers `/providers` (`S13`).
- **Preconditions**: Cloud API credentials (e.g., Hetzner, Sprintbox, Cloudflare) or manual provider config.
- **Permissions / Confirmations**: Deleting a provider sets bound nodes' `ip_provider_id`/`dns_provider_id` to `NULL` (`ON DELETE SET NULL`), so replacement must precede deletion.

### Step-by-Step Actions & Transitions
1. **Browse Catalog & Existing Providers (`S13`)**:
   - UI fetches `GET /api/v1/providers/catalog` (schema-driven fields, `secret` flags, `capabilities`, `source: "builtin"|"plugin"`) and `GET /api/v1/providers` (shows `configured_keys` only — never secrets).
2. **Create Provider (`POST /api/v1/providers`)**:
   - Operator picks a descriptor (e.g., `cloudflare`, `category: "dns"`), fills dynamic fields (`api_token`, `zone_id`), and submits → `201 Created`.
3. **Bind Provider to Node (`S05`)**:
   - In Node Detail (`S05`), operator selects `ip_provider_id` / `dns_provider_id` and non-secret `ip_provider_meta` / `dns_provider_meta` (e.g., `server_id`, `record_name`) → `PATCH /api/v1/nodes/{id}`.
4. **Rotate Provider Credentials (Workaround for missing `PATCH /providers/{id}`) (`S13`)**:
   - Operator clicks **Rotate Credentials** on an existing provider row (e.g., `cf-main`, ID `1`).
   - Guided 3-step centered `Dialog` (`size="md"`) launches:
     1. **Create Replacement**: Pre-fills `kind` and new `name` (`cf-main-2026-12`), prompts for fresh secret values (`POST /api/v1/providers` → new ID `4`).
     2. **Rebind Nodes**: Queries `GET /api/v1/nodes`, lists all nodes referencing ID `1` (`ip_provider_id === 1` or `dns_provider_id === 1`), and runs `PATCH /api/v1/nodes/{nodeId}` with the new ID `4` (preserving `*_meta`).
     3. **Retire Old Provider**: Prompts confirmation and calls `DELETE /api/v1/providers/1`.

### Failure Handling
- **`400 bad_request`** on `ip_provider_meta`/`dns_provider_meta`: Reject secret-like key names (`token`, `secret`, `password`, `private_key`) client-side with clear guidance to store secrets in Providers (`S13`).
- If step 2 of credential rotation partially fails on one node, halt step 3 (`DELETE`) so no node loses its provider reference, and display retry button for remaining nodes.

---

## Flow 8 — Alert Rules, Mutes, Security Webhook & Telegram Test (`S11` & `S17`)

- **Entry Point**: Alerts `/alerts` (`S11`) and System Settings `/settings?tab=telegram` (`S17`).
- **Preconditions**: Authenticated admin session.
- **Permissions / Confirmations**: Deleting custom alert rules or mutes prompts confirmation.

### Step-by-Step Actions & Transitions
1. **Manage Rules (`S11?tab=rules`)**:
   - `GET /api/v1/alerts/rules` lists the 7 built-in rules + custom rules.
   - Editing a built-in rule allows changing `name`, `threshold`, `duration_sec`, `severity`, `enabled`, `muted_until` (`metric` and `operator` shown read-only) via `PATCH /api/v1/alerts/rules/{id}`.
   - Clicking **New Custom Rule** lets operator pick `metric` (from the 11 backend metrics), `operator` (`>`, `>=`, `<`, `<=`, `==`), `threshold`, `duration_sec`, `severity`, and submit `POST /api/v1/alerts/rules`.
   - Custom rules show **Delete** (`DELETE /api/v1/alerts/rules/{id}`); built-in rules omit or disable Delete (`409` protected).
2. **Manage Active Mutes (`S11?tab=mutes`)**:
   - `GET /api/v1/alerts/mutes` shows currently active mutes (with explicit note that expired mutes are not retained in this list).
   - **Create Mute** (`POST /api/v1/alerts/mutes`): Operator selects `rule_id` and/or `node_id` (at least one required), `preset` (`15m`, `1h`, `8h`, `24h`, `until_resolved`, `custom` <= 30d), and `reason`, then submits (`201 Created`).
   - **Unmute Early**: `DELETE /api/v1/alerts/mutes/{id}`.
3. **Inspect Security Webhook (`S11?tab=webhook`)**:
   - `GET /api/v1/alerts/webhook/security/status` displays `enabled`, `endpoint_path` (`/api/v1/alerts/webhook/security`), `auth_header`, `rate_limit_per_min`, `max_body_bytes` (`16384`), and an example payload snippet (`POST` with bearer token; note that secret is server-config managed and never exposed).
4. **Configure & Test Telegram (`S17?tab=telegram`)**:
   - `GET /api/v1/settings/telegram` shows `enabled`, `bot_token_configured` boolean, `allowed_chat_ids`, and `api_base_url`.
   - Operator enters new `bot_token` (or checks **Clear stored token** `clear_token: true`), edits `allowed_chat_ids`, saves via `PUT /api/v1/settings/telegram`, and clicks **Send Test Notification** → `POST /api/v1/notify/test` → displays `"Sent test message to N chat(s)"`.

### Failure Handling
- **`503 service_unavailable`** on `/notify/test`: Show `"Telegram notifications are disabled or missing bot token / allowed chat IDs"`.
- **`409 conflict`** if attempting to delete a built-in rule.

---

## Flow 9 — Account Security, Sessions & Multi-Admin Step-Up Governance (`S15` & `S16`)

- **Entry Point**: Account Security `/account` (`S15`) or Admin Accounts `/settings/admins` (`S16`) via sidebar or global admin menu.
- **Preconditions**: Authenticated admin session.
- **Permissions / Confirmations**: Password change, TOTP enable/disable, and admin password reset require current credentials / TOTP step-up.

### Step-by-Step Actions & Transitions
1. **Enable Two-Factor Auth (`S15?tab=security`)**:
   - Operator clicks **Set Up 2FA** → `POST /api/v1/auth/totp/setup` → displays `qr_svg` + copyable `secret` + `otpauth_uri`.
   - Operator enters 6-digit authenticator `code` and clicks **Enable 2FA** → `POST /api/v1/auth/totp/enable`.
   - Backend returns `{totp_enabled: true, recovery_codes: [...8 codes...], csrf_token}`.
   - Client **immediately updates in-memory `csrf_token`** and displays the 8 recovery codes in a mandatory **Save Recovery Codes** modal (Copy / Download `.txt` / Acknowledge checkbox).
2. **Disable 2FA or Change Own Password (`S15?tab=security`)**:
   - **Disable 2FA**: Modal requires `password` + `code` (TOTP or recovery) → `POST /api/v1/auth/totp/disable` → updates in-memory `csrf_token`.
   - **Change Password**: Requires `current_password`, `new_password` (12..1024 bytes), and `totp_code` (if TOTP enabled) → `POST /api/v1/auth/change-password` → updates in-memory `csrf_token` and notes that other sessions were revoked.
3. **Inspect & Revoke Own Sessions (`S15?tab=sessions`)**:
   - `GET /api/v1/auth/sessions` lists active sessions for the current admin (`user_agent`, `created_at`, `last_seen_at`, `expires_at`, `current: true|false`).
   - Operator can click **Revoke** on a non-current session (`DELETE /api/v1/auth/sessions/{id}`) or **Revoke All Other Sessions** (`POST /api/v1/auth/sessions/revoke-others`, reporting `{revoked: N}`).
4. **Multi-Admin Governance (`S16`)**:
   - `GET /api/v1/admins` lists all admins (`id`, `username`, `totp_enabled`, timestamps).
   - **Create Admin**: `POST /api/v1/admins` `{username, password}` (`201 Created`).
   - **Step-Up Password Reset**: Clicking **Reset Password** on target admin opens step-up modal collecting `new_password`, acting admin's `current_password`, and `totp_code` (if acting admin has TOTP enabled) → `POST /api/v1/admins/{id}/reset-password` (revokes target admin's sessions).
   - **Delete Admin**: Disabled on own account row and when `admins.length <= 1`; otherwise requires confirmation → `DELETE /api/v1/admins/{id}`.

### Failure Handling
- **`401 unauthorized`** on step-up / password change / TOTP disable: Keep modal open with `"Current password or TOTP code is incorrect"`.
- **`409 conflict`** on self-delete or last-admin delete: Explain invariant `"Cannot delete your own account or the last remaining administrator"`.

---

## Flow 10 — System Settings, Subscription Page Live Preview, Backup & Audit Log (`S17` & `S14`)

- **Entry Point**: System Settings `/settings` (`S17`) and Audit Log `/audit` (`S14`).
- **Preconditions**: Authenticated admin session.
- **Permissions / Confirmations**: Resetting subscription page settings requires confirmation; downloading backup streams an unencrypted SQLite snapshot directly to the operator's browser.

### Step-by-Step Actions & Transitions
1. **General & Subscription Routing (`S17?tab=general`)**:
   - `GET /api/v1/settings/general` loads `profile_title`, `profile_update_hours` (`1..168`), `sub_base_url`, `sub_base_url_placeholder`, and `sub_prefix`.
   - If `sub_base_url_placeholder === true`, display a clear warning banner advising the operator to configure their public HTTPS origin (e.g., `https://sub.example.com`). Save via `PUT /api/v1/settings/general`.
2. **Core Defaults & Client Templates (`S17?tab=core`)**:
   - `GET /api/v1/settings` loads `default_fingerprint`, `xhttp_path`, `xhttp_mode`, `x_padding_bytes`, and `<= 256 KiB` templates (`clash_template`, `singbox_template`, `xray_json_template`). Save via `PUT /api/v1/settings`.
3. **Subscription Landing Page & Live Preview (`S17?tab=sub-page`)**:
   - `GET /api/v1/settings/subscription-page` loads `title`, `subtitle`, `support_url`, `announcement`, `default_lang` (`en`|`ru`), `default_theme` (`system`|`dark`|`light`), `enabled_apps[]`, `custom_template_enabled`, `custom_template_html`, and `using_template_file`.
   - As the operator edits fields or custom HTML, clicking **Refresh Preview** calls `POST /api/v1/settings/subscription-page/preview` and renders the returned `html` inside a sandboxed `<iframe>` (`sandbox=""`) alongside the returned `csp` header string.
   - **Save**: `PUT /api/v1/settings/subscription-page` (validates XSS/CSP/256 KiB limits).
   - **Reset**: **Reset to Defaults** → confirmation modal → `POST /api/v1/settings/subscription-page/reset`.
4. **SQLite Backup Download (`S17?tab=system`)**:
   - Displays `GET /api/v1/health` (`version`, `commit`, `web_embedded`).
   - Clicking **Download Database Snapshot** triggers `POST /api/v1/system/backup` (with CSRF header via `fetch` Blob download), saving `waygate-backup.db` (`application/octet-stream`) produced via atomic `VACUUM INTO`.
5. **Audit Trail Inspection (`S14`)**:
   - Navigating to `/audit` calls `GET /api/v1/audit?limit=101&offset=0` (`limit + 1` probing for a `100`-row page).
   - Operator filters by `actor`, `action` (e.g., `node.rotate_ip`, `chain.update`), `target_kind`, and `target_id`, clicks any row to inspect formatted `meta` JSON, and navigates pages via **Previous** / **Next** (`offset += 100` when `101` items returned).

### Failure Handling
- **`400 bad_request`** on custom subscription HTML (`<script>`, `on*=`, `javascript:`, `> 256 KiB`): Highlight exact sanitizer rejection reason before saving.
- **`413 payload_too_large`** on oversized templates (`> 1 MiB` total body): Surface exact byte budget error.
