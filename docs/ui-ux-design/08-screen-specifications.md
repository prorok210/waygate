# 08 — Screen Specifications

**Design Direction:** Direction D — Dark Obsidian Bento (hover/focus-expand `FloatingIconRail` `64px` collapsed `W` ↔ `220px` overlay `W waygate`, sole desktop brand logo home & sole section navigation; clean `60px` sticky `TopPillNavBar` aligned to `max-w-[1440px]` with zero duplicate desktop logo or top-bar sidebar toggle [mobile `<768px` retains compact brand], `Search ⌘K`, `ActiveRotationChip`, interactive `LiveStatusPill`, `LangSwitcher` (`EN | RU`), rounded `[Bell | count]` `Notifications` trigger opening `Notifications Center`, and `Admin` chip — zero duplicate top navigation; `#0A0B0D` canvas; `#12151B`–`#181C24` clickable bento panels; `#0D0D14` flat input/diff wells; custom tokenized Radix `Select` + `HoverPopover`; single-icon CTAs with zero double `+`; uniform row hover across sticky table columns; single-line `flex-nowrap` row action clusters `[Primary] [⋮]`; centered `Dialog` for all create/edit forms vs right-side `Drawer` for read-only inspection/delivery; strict `0/8/12/16/20/9999px` radii; `Space Grotesk` headings + `Quicksand` UI & subtitles + `JetBrains Mono` data)  
**Localization:** Bilingual **EN / RU** via `I18nProvider` and `LangSwitcher` (examples below shown in English).  
**Synthetic Specimen Policy:** All specimen values use RFC 5737 (`192.0.2.0/24`, `198.51.100.0/24`, `203.0.113.0/24`), RFC 3849 (`2001:db8::/32`), ULA (`fd00:db8::/48`), RFC 1918 (`10.250.0.0/24`), and `example.com` only.

---

## 0. Global Authenticated Shell & FigCraft Frame Inventory

### 0.1 Global Authenticated Shell (`S03`–`S17` Shared Frame & `Notifications Center`)
- **Desktop (`1440×900`, `>= 1280px`):**
  - **`FloatingIconRail` (`64px` collapsed ↔ `220px` expanded floating sidebar, `12px` outer inset, `20px` radius, `--bg-rail` `#0E0E15`, `1px solid rgba(255,255,255,0.08)` — Sole Section Navigation & Single Desktop Brand Home):**
    - **Single Desktop Brand Mark (`<Link to="/">`):** Renders `W` when collapsed (`64px`) and `W waygate` when expanded (`220px`), navigating directly to Cluster Overview (`/`). Bottom expand/collapse toggle removed (moved to top-left of `TopPillNavBar`).
    - Grouped `40×40px` pill targets (full-width icon+label rows when expanded, `9999px` radius, `20×20` vector icons, hover/focus tooltips when collapsed, `aria-current="page"`) matching the **6 top-level sections** in `04-information-architecture.md`:
      1. *Overview:* `Overview` (`S03`, `/`)
      2. *Infrastructure:* `Nodes` (`S04`/`S05`, `/nodes`), `Gateways` (`S07`, `/gateways`), `Providers` (`S13`, `/providers`) *(standalone `/cores` removed in Round 2; per-node core lives in `S05`, global templates in `S17?tab=core`)*
      3. *Chains:* `Chains` (`S06`/`S06c`, `/chains`)
      4. *Users:* `Users` (`S08`/`S09`, `/users`), `Subscriptions` (`S10`, `/subscriptions`)
      5. *Operations:* `Alerts` (`S11`, `/alerts`, live numeric dot when `active_alerts_count > 0`), `IP Lifecycle` (`S12`, `/ip-lifecycle`), `Audit Log` (`S14`, `/audit`)
      6. *System (bottom-anchored):* `System Settings` (`S17`, `/settings`), `Admin Accounts` (`S16`, `/settings/admins`), `Account Security` (`S15`, `/account`)
    - Active route pill uses `--btn-primary-bg` (`#5B40DF → #6D4FF2`) with `#FFFFFF` icon/label (`5.18:1–6.47:1` WCAG AA) and `--shadow-glow-cta`.
  - **`TopPillNavBar` (`60px` sticky height, `--bg-rail` `#0E0E15` — Global Utilities & Top-Left Sidebar Toggle, Zero Duplicate Desktop Logo/Section Nav):**
    - **Left Slot:**
      - *Desktop/Tablet (`hidden md:inline-flex`):* Prominent bordered **Expand / Collapse Sidebar Toggle** (`data-testid="sidebar-toggle"`, `aria-expanded`, `PanelLeft` + localized `Expand` / `Collapse` on `lg+` + directional chevron), persisted in `localStorage` under `waygate.sidebar.expanded`. **No duplicate desktop brand logo** and **no active-section pill**.
      - *Mobile (`md:hidden`):* Hamburger trigger + compact `waygate` horizontal lockup (`<Link to="/">`).
    - **Right Quick-Action Cluster (`8px` gap):**
      - **`Search ⌘K` Pill Trigger:** Recessed `#0D0D14` pill trigger (`9999px`) with `⌘K` keycap shortcut for quick navigation across nodes, chains, users, and alerts.
      - **`ActiveRotationChip`** *(conditional)*: Pill indicator rendered whenever an `ip_rotation` is non-terminal (`gated`, `cutting_over`, `verifying`, `rolling_back`), linking directly to `/ip-lifecycle?tab=rotations`.
      - **`LiveStatusPill` (`SSE Live / Pause`):** Interactive pill toggle (`aria-pressed`) showing `Live` (`#34D399` dot + last `metric_tick` time), `Paused`, `Reconnecting…` (`#FBBF24`), or `Polling Fallback` (`#A0A4B8` + `Reconnect` trigger on `503` 64-client cap). Global `useSyncWarningToast` surfaces `X-Waygate-Sync-Warning` headers as a persistent warning toast (`id: "sync-warning"`).
      - **`LangSwitcher` (`EN | RU`):** Segmented toggle persisted in `localStorage` (`waygate.lang`), updating `I18nProvider` and `document.documentElement.lang`.
      - **Notifications Circular Trigger (`40×40px`, `9999px`, `overflow: visible`):** Bell icon + dynamic `<active_alerts_count>` badge (rendered only when `> 0`, `#F87171` on `#311B22`) toggling **`Notifications Center`**.
      - **Admin Profile Chip (`40px` height, `9999px`):** Avatar badge + `admin.username` + `2FA On/Off` status dot opening menu (`Account Security`, `Admin Accounts`, `Sign Out`), with visible `2px solid #9D86FF` `:focus-visible` ring on every menu item.
  - **`SubHeaderStrip` (Detail Breadcrumbs Only — Zero Top Sub-Nav Tabs):**
    - Top-level pages omit `InfraSubContext`, `Users | Subscriptions` sub-context bars, 1-level breadcrumbs, and toggleable `Filters (N)` header buttons.
    - Breadcrumbs appear **only** on detail/nested routes: `/nodes/:id`, `/chains/:id`, `/chains/new`, `/users/:id`, and `/settings/admins`.
  - **`Notifications Center` Popover / Drawer (`TopPillNavBar` Bell Trigger):**
    - **Desktop/Tablet:** `380px–420px` floating popover (`16px` radius, `--bg-elevated` `#171721`, `Escape` + outside-click close + focus restoration).
    - **Mobile (`390×844`):** Modal bottom sheet (`100vw`, `16px` top radius, `aria-modal="true"`, focus trap, `>= 44×44px` tap targets).
    - **Content:** Header (`Notifications` + `<N> Active` pill when `N > 0` + `LiveStatusPill` + `Btn/Close` + shared `SegmentedControl` `All | Firing | System`), backend-grounded cards (`alert_events` / `alert_transition` SSE + `ip_rotations` / `node_status`), footer (`View all in Alerts ↗` → `S11` + `Notification Settings` → `S17?tab=telegram`), and empty state (`"All clear · No active alerts"`).
  - **Main Workspace Canvas (`flex: 1`, `max-width: 1600px`, `24px` outer padding, `16px`–`20px` bento card gap, asymmetric 12-column grid, `scroll-padding-top: 76px`).**
  - **Centered `Dialog` (All Create/Edit Resource Forms & Confirmations) vs. Contextual Right `Drawer` (Read-Only Inspection & Delivery):** Shared primitives in `src/common/ui/` enforcing `aria-modal="true"`, focus trap, and deterministic z-index (`Dialog` `z-50`, `Select`/`HoverPopover` portals `z-[60]`, `ConfirmDialog` `z-[70]`). All create/edit resource forms use centered `Dialog`; right `Drawer` (`480px`) is strictly for read-only inspection/alerts/delivery (`Notifications`, `Subscription Delivery`, `Alert Event`, `Audit Detail`).
- **Tablet (`1024×768`, `768px–1279px`):** Same `64px ↔ 220px` expandable `FloatingIconRail` (single brand) + clean `60px` `TopPillNavBar` (top-left bordered toggle) + `20px` outer padding + `8-col` bento grid (`16px` gap); read-only `Drawer` opens at `480px` overlay (`max-width: calc(100vw - 80px)`).
- **Mobile (`390×844`, `< 768px`):** `56px` compact top bar (`Menu` drawer button + compact `waygate` brand mark + SSE dot + `Notifications` Bell + Admin button) + `280px` slide-over nav drawer (6 sections + `LangSwitcher` + `LiveStatusPill`) + consistent 5-item quick-triage bottom bar (`Overview`, `Nodes`, `Chains`, `Alerts`, `More` for `Users`/`Settings`) with `>= 44×44px` tap targets; `1-col` bento stack (`12px` outer padding, `12px` gap); compact 2–3 line clickable summary cards for tables (`Name + Core + Status`), full-width search (`w-full sm:w-56`); `Drawer` expands to `100vw` sheet.

### 0.2 FigCraft Artboards vs. Shared-Kit Composed Screens
- **FigCraft Doc 1 Artboards (see `README.md` for live frame IDs):**
  - *Desktop (`1440×900`–`1140`, `1280×800` for `P01`):* `S00`, `S01`, `S02`, `S03` (clickable KPIs + Total Traffic), `S03b` (`Notifications Center`), `S05` (Xray Core Form + Core Driver switcher), `S05b` (Overview Telemetry), `S05c` (HAProxy Core Form), `S06` (pure Chains list + `Probe All`), **`S06c` (`Chain Detail & Live Canvas`)**, `S08/S10` (per-sub IP summary + multi-chip `Online IPs`), `S11`, `S12`, `S17` (`System Settings`), and `P01` *(server-rendered reference — excluded from `web-v2/` SPA routes)*. *(Standalone `S04b · Cores & Templates` removed in Round 2.)*
  - *Tablet (`1024×768`):* `S05`, `S06`.
  - *Mobile (`390×844`):* `S03`, `S04` (compact clickable summary cards), `S06`, `S08/S10`.
  - *States:* Loading/Empty, Errors/Guards, `S06` Live Transit & Hop Reorder Motion, `S00` Error/Mobile, `S03` Notifications Mobile & Empty.
- **Spec-Defined Screens Composed from the Shared `03 · Components` Kit (no standalone desktop artboards in Doc 1):** `S04` (desktop), `S07`, `S09`, `S13`, `S14`, `S15`, `S16`.

---

## Screen Specifications (`S00`–`S17`, `P01`)

---

## `S00` — App Boot & Session Loading (`/` Pre-Auth Boot Gate)

1. **Purpose & Mental Model**
   Verify control-plane reachability (`GET /api/v1/health`) and existing session validity (`GET /api/v1/auth/me`) during cold app startup before rendering either `S01 · Sign In` or `S03 · Cluster Overview`, preventing authenticated chrome from flashing to unauthenticated visitors.
2. **Primary User & Auth Context**
   Cold-load visitor on `admin_listen` (`127.0.0.1:8090` or private `wg0` proxy) before auth resolution completes. Preserves deep-link target (`returnUrl`) in memory.
3. **Layout & Information Hierarchy**
   - **Desktop (`1440×900`):** Deep obsidian `#07070A` canvas with subtle `--bg-canvas-glow`. Centered stacked brand lockup (`W-Ribbon` `64px` + `Space Grotesk` `waygate`), thin gradient progress bar (`220px × 3px`), two-phase boot status (`"Connecting to control plane…"` → `"Verifying session…"` in `Quicksand` `#A0A4B8`), and subtle bottom version/health status pill (`<health.version> · embedded`) populated dynamically from `GET /api/v1/health`.
   - **Tablet (`1024×768`) & Mobile (`390×844`):** Identical centered stacked lockup, `200px` progress bar, and `>= 44×44px` `Retry` CTA on error.
4. **Key Information Displayed**
   - Brand stacked lockup (`W-Ribbon` + `Space Grotesk` `waygate`).
   - Boot step message: `Connecting to control plane…` → `Verifying session…`.
   - Dynamic bottom health/build indicator (once `/api/v1/health` responds): `Healthy · <health.version> · embedded`.
5. **Primary & Secondary Actions**
   - **Automatic (Normal Boot):** Sequential `GET /api/v1/health` → `GET /api/v1/auth/me` → redirect to `returnUrl` / `S03` (`200`) or `S01` (`401`).
   - **Error State Action (`Control plane unreachable`):** Primary **`Retry`** pill CTA re-running the health + session probe.
6. **Required Design System Components**
   `BrandLogoStacked`, `GradientProgressBar`, `InlineAlertBanner` (error mode), `Button` (`Primary` `Retry`).
7. **Backend Data & Exact API Operations**
   - `GET /api/v1/health` → `HealthResponse` (`status`, `version`, `commit`, `web_embedded`)
   - `GET /api/v1/auth/me` → `MeResponse` (`200` → hydrate `admin` + `csrf_token`, open SSE, enter `S03`; `401` → save `returnUrl` and route to `S01`).
8. **Supported Interaction States**
   - Phase 1 (`Connecting to control plane…`); Phase 2 (`Verifying session…`); **Boot Connection Error** (`Control plane unreachable · Retry` when `/api/v1/health` times out or returns `502`/`503`, `09 §1.2`); Reduced-motion static indicator.
9. **FigCraft Frame Blueprint**
   - **Core Desktop (`1440×900`):** `S00 · App Boot & Session Loading — Desktop`.
   - **Responsive & State Variant:** `S00 · Boot Connection Error & Mobile Adaptation`.

---

## `S01` — Sign In (`/login`)

1. **Purpose & Mental Model**
   Provide a fast, distraction-free, hardened authentication gate into the isolated Admin Console (`admin_listen`) with transparent rate-limit or Argon2id saturation feedback.
2. **Primary User & Auth Context**
   Unauthenticated operator on `admin_listen` (`127.0.0.1:8090` or private `wg0` proxy). Entered from `S00` when `GET /api/v1/auth/me` returns `401` (preserving intended `returnUrl`).
3. **Layout & Information Hierarchy**
   - **Desktop (`1440×900`):** Centered single-column obsidian bento auth card (`420px` wide, `20px` radius, `--bg-surface` `#111118`, `1px` `--border-hero-gradient` rim, `32px` padding) on `--bg-canvas` `#07070A` with `--bg-canvas-glow`. Top: horizontal `waygate` brand lockup + `Control Plane Console` subtitle + `admin.example.com` pill. Body: `Username` input (`#0D0D14` `12px` well), `Password` `SecretInput`, `InlineAlertBanner` slot, and full-width `Sign In` `Button/Primary`.
   - **Tablet (`1024×768`):** Identical centered `420px` bento card with `48px` vertical breathing room.
   - **Mobile (`390×844`):** Full-width card with `12px` outer margin (`366px` width), `44px` input/button heights (`font-size: 16px` inputs to prevent iOS zoom), virtual-keyboard-safe top alignment.
4. **Key Information Displayed**
   - `Username` (placeholder `ops-admin`, normalized lowercase server-side, `2..64` chars, `spellCheck={false}`, `autocomplete="username"`).
   - `Password` (masked dots, `type="password"` with `Icon/EyeOpen`/`EyeOff` reveal toggle, `autocomplete="current-password"`, paste never blocked).
   - Optional redirect notice if navigated from protected route: `Sign in to continue to /nodes/2`.
5. **Primary & Secondary Actions**
   - **Primary:** `Sign In` (`Button/Primary` pill, `POST /api/v1/auth/login`). Disabled while in-flight or during `429` countdown.
   - **Secondary:** Show/hide password toggle; CLI hint tooltip/collapsible note (`Forgot password? Reset via waygated admin reset-password on the control plane host.`).
6. **Required Design System Components**
   `AuthBentoCard`, `BrandLogoHorizontal`, `FormField`, `TextInput`, `SecretInput`, `Button` (`Primary`, `IconOnly`), `InlineAlertBanner`.
7. **Backend Data & Exact API Operations**
   - `POST /api/v1/auth/login` (`loginRequest {username, password}`) → `LoginResponse` (`authenticated`, `totp_required`, `challenge_token`, `admin`, `csrf_token`).
8. **Supported Interaction States**
   - Redirect from `S00` (`401`); `401` `"Invalid username or password"`; `429` `Retry-After` live countdown (`09 §6`); `503 auth_busy` retry prompt preserving form fields (`09 §6`); `totp_required: true` transition to `S02` storing `challenge_token` strictly in memory (`09 §12`).
9. **FigCraft Frame Blueprint**
   - **Core Desktop (`1440×900`):** `S01 · Sign In — Desktop`.
   - **Responsive Mobile (`390×844`):** `S01 · Sign In — Mobile`.
   - **State Variant (`1440×900`):** `S01 · Rate Limited (429) & Auth Busy (503)`.

---

## `S02` — Two-Factor Challenge (`/login/totp`)

1. **Purpose & Mental Model**
   Complete the second authentication factor (`6-digit TOTP` or one-time `recovery code`) using the ephemeral 5-minute in-memory `challenge_token` issued by `S01`.
2. **Primary User & Auth Context**
   Operator in **TOTP Challenge** context (ephemeral `challenge_token` in memory only; never persisted to `localStorage`/`sessionStorage`). If `challenge_token` is absent (e.g., page refresh), immediately redirect to `S01`.
3. **Layout & Information Hierarchy**
   - **Desktop (`1440×900`):** Centered `400px` obsidian bento card (`20px` radius, `#111118`, `1px` `--border-hero-gradient` rim) matching `S01` shell. Header (`Two-Factor Verification` + username pill), `6-digit code` monospace input inside `#0D0D14` `12px` well (autofocused, `autocomplete="one-time-code"`), mode switch link (`Use a recovery code instead` ↔ `Use authenticator code`), primary CTA, and `Back to Sign In` ghost pill.
   - **Tablet (`1024×768`):** Identical `400px` centered bento card.
   - **Mobile (`390×844`):** `366px` full-width card with `inputMode="numeric"` for TOTP mode and `inputMode="text"` for recovery-code mode (`44px` tap targets).
4. **Key Information Displayed**
   - Challenge context: `Verifying session for <username>`.
   - Code input: 6-digit TOTP or recovery code (`JetBrains Mono`).
   - Security constraint hint: `Code expires in 5 minutes · Max 5 attempts`.
5. **Primary & Secondary Actions**
   - **Primary:** `Verify & Sign In` (`Button/Primary` pill, `POST /api/v1/auth/totp`).
   - **Secondary:** Toggle `Use a recovery code instead`; `Back to Sign In` (`Button/Ghost` pill, clears in-memory `challenge_token` and returns to `S01`).
6. **Required Design System Components**
   `AuthBentoCard`, `FormField`, `MonoCodeInput`, `Button` (`Primary`, `Ghost`), `InlineAlertBanner`.
7. **Backend Data & Exact API Operations**
   - `POST /api/v1/auth/totp` (`totpVerifyRequest {challenge_token, code}`) → `LoginResponse` (`authenticated`, `admin`, `csrf_token`).
8. **Supported Interaction States**
   - In-flight spinner; `401` invalid/expired code (`"Invalid or expired verification code"`); after 5 failed attempts or 5m expiry, disable verify button and highlight `Back to Sign In`; `429` `Retry-After` timer; `503` challenge store saturated (`09 §6, §12`). If signed in via recovery code, display post-login `ToastNotification` linking to `S15?tab=security`.
9. **FigCraft Frame Blueprint**
   - **Core Desktop (`1440×900`):** `S02 · Two-Factor Challenge — Desktop`.

---

## `S03` — Cluster Overview (`/`)

1. **Purpose & Mental Model**
   Provide an honest, operator-first command center for the VPN fleet: *"Are any nodes degraded or reporting errors right now, what alerts fired or resolved recently, what changed in the audit log, and how is a selected node performing over its selected window?"*
2. **Primary User & Auth Context**
   Authenticated Admin (`S03`–`S17` flat admin access) inside `AppShell` (`64px` `FloatingIconRail` + `60px` `TopPillNavBar`).
3. **Layout & Information Hierarchy (Asymmetric 12-Col Bento Grid, `16px` gap)**
   - **Desktop (`1440×900`):**
     1. **`SubHeaderStrip`:** Left: title `Cluster Overview` (`Display/24` `Space Grotesk`) and concise subtitle (`Body/14` `Quicksand`) — zero redundant 1-level breadcrumb or sub-context bar. Right pill controls (`8px` gap): `Run IP Checks` (`Button/Secondary`) and **`Add Node`** (sole `Button/Primary` CTA with single `<Plus />` icon, no leading `+ ` in text, opening centered `AddNode` `Dialog`).
     2. **Bento Row 1 — Clickable Decoupled `KPICard` Strip (`5` cards across responsive grid, `16px` radius, flat `#111118`):**
        - **Whole-Card Clickability:** Every KPI card is clickable across its full surface (`to="/..."`, hover border/surface lift + `:focus-visible` ring), removing tiny `↗` arrow buttons.
        - **Card 1 — `Active Nodes` (clicks to `/nodes`):** Split-weight `<online> / <enabled>` + truthful 3-row breakdown (`Healthy`, **`Needs Attention`**, `Disabled`). Any enabled node with `!xray_up || last_error !== "" || apply_error` increments **`Needs Attention`** and flips the card/attention badge into warning/critical state (suppressing any `"All clear"` / `"All monitored services operating normally"` copy).
        - **Card 2 — `Cluster Throughput` (clicks to `/nodes`):** Aggregate cluster `RX + TX` from `MetricsSummaryResponse` + `RX` / `TX` breakdown rows. No unanchored percentage deltas and no fabricated `15m/1h/24h avg` rows.
        - **Card 3 — `Total Traffic` (clicks to `/subscriptions`):** Cumulative `traffic_used_bytes` summed across subscriptions (e.g., `1.42 TiB` used) paired with quota summary (`2.50 TiB quota` or `Unlimited` count breakdown) from `GET /api/v1/subscriptions` / `GET /api/v1/users`.
        - **Card 4 — `Active Subscriptions` (clicks to `/subscriptions`):** Split-weight `<active_subscriptions> / <total_subscriptions>` + breakdown (`Active Users`, `Limited`, `Expired`).
        - **Card 5 — `Alerts & Attention` (clicks to `/alerts?tab=events`):** Dynamic `<active_alerts_count> Firing` + breakdown (`Critical`, `Warning`, `Recently Resolved`).
        - *Decoupling Rule:* Clicking cluster KPI cards navigates to their domain view — they do **not** secretly rebind the telemetry chart below.
     3. **Bento Row 2 (`span 8 + span 4`, `20px` / `16px` radii):**
        - **Left (`span 8`) — Unified `Cluster Telemetry` (`TelemetryChart`, `#111118`, `20px` radius):**
          - Header: **`Cluster Telemetry`** (`Heading/16` `Space Grotesk`; shows `<node_name>` link to `/nodes/:selectedId?tab=overview` when filtered to an individual node), explicit tokenized Radix **`Select`** target selector defaulting to **`All Nodes (Cluster)`** (client-aggregated across all fleet nodes via fanned-out timeseries: summed `net_rx_bps`/`net_tx_bps`/`active_users`/`mem_used_bytes`/`mem_total_bytes` and averaged `cpu_pct`/`disk_used_pct`/`load1`) with every individual node selectable below, metric `Tabs` (`CPU % | Net Throughput | Active Users | RAM`), and **top-right `SegmentedControl` range switcher (`1h | 6h | 24h | 7d`)**.
          - Responsive full-width edge-to-edge SVG area chart (`ResizeObserver`-driven width eliminating lateral whitespace) with honest **`Window Avg`** horizontal dashed reference line computed strictly from the returned window points (never `"24h Baseline"`), non-colliding X-axis timestamps (`HH:mm` on `1h`/`6h`, `MM-DD HH:mm` on `24h`/`7d`), and floating `#171721` tooltip comparing point value vs. `Window Avg`.
        - **Right (`span 4`) — Clickable Fleet Core Split (`RingGauge`, `#111118`, `16px` radius, whole card clicks to `/nodes`):**
          - SVG donut/ring counting **managed nodes only** (`Xray + HAProxy` — never adding external Gateways to the node fleet total), centered split-weight `<N> Nodes`, `ProportionalBar` strips (`Xray` / `HAProxy`), and nested `InsetMiniTile`s (`In Sync` | `Drifted / Error`).
     4. **Bento Row 3 (`5 + 4 + 3` Split, `16px` radii):**
        - **Left (`span 5`) — `Live Fleet` Bento List (`#111118`, `16px` radius, header clicks to `/nodes`):**
          - **Whole-row clickable** `12px`-rounded `#171721` rows (clicking anywhere on a node row navigates to `/nodes/:id` — no tiny `↗` arrow button per row), using `TwoLineEntityCell` (node name + RFC 5737 IP/`wg0`), `Core` badge (`xray` / `haproxy`), `CPU %` / `RAM` / `Net`, `Sync` + `Status` badges, and clean inline `Sync` / `Restart` `Secondary` buttons (`e.stopPropagation()`).
          - **Error Reason Banner (C1 Fix):** Any node with `last_error !== ""` or `apply_error` displays a high-contrast crimson inline banner directly inside its fleet row showing the verbatim error string (e.g., `agent health timed out`).
        - **Center (`span 4`) — `Recent Alert Transitions` (`#111118`, `16px` radius, clickable panel/header → `/alerts?tab=events`):**
          - Fetches `GET /api/v1/alerts/events?limit=15` **without** `state=firing` so both firing and **recently resolved** alerts are visible (C4 Fix). Shows firing alerts first (with `Mute 1h` quick action) and recently resolved alerts below so incident history stays visible instead of an empty `"All clear"` box.
        - **Right (`span 3`) — `Recent Audit Activity` (`RecentAuditCard`, `#111118`, `16px` radius, whole card clickable → `/audit`):**
          - Fetches `GET /api/v1/audit?limit=5`, rendering the 5 most recent operator actions (actor, color-coded action pill, `target_kind:target_id`, relative timestamp).
   - **Tablet (`1024×768`):** `64px ↔ 220px` expandable `FloatingIconRail` + clean `60px` `TopPillNavBar` + `8-col` bento grid (clickable KPI strip → `span 8` `TelemetryChart` → `span 4` `RingGauge` + `span 4` `Recent Audit Activity` → `span 8` `Live Fleet` → `span 8` `Recent Alert Transitions`).
   - **Mobile (`390×844`):** `56px` compact top bar (retaining brand mark on mobile) + `280px` nav drawer + 5-item quick-triage bar (`Overview`, `Nodes`, `Chains`, `Alerts`, `More`); `Add Node` (single `<Plus />` icon) stays cleanly positioned in the header row; `1-col` bento stack (clickable `KPICard`s incl. Total Traffic → full-width `Cluster Telemetry` defaulting to `All Nodes` → `Live Fleet` compact 2–3 line clickable summary cards with verbatim `last_error` banner → `Recent Alert Transitions` → `Recent Audit Activity` → `RingGauge`), all interactive controls `>= 44×44px`.
4. **Key Information Displayed**
   - Fleet KPIs from `MetricsSummaryResponse` + `NodeDTO[]` + `SubscriptionDTO[]` (`total_users`, `active_users`, `total_subscriptions`, `active_subscriptions`, cumulative `total_traffic_used_bytes`, `active_alerts_count`, `needs_attention_count`).
   - Synthetic Specimen Node Rows (`TwoLineEntityCell`):
     - `edge-eu-01` (`192.0.2.10 · wg0 10.250.0.10`) | `haproxy` | `In Sync` | `Up`
     - `core-de-02` (`198.51.100.42 · wg0 10.250.0.11`) | `xray` | `In Sync` | `Up`
     - `exit-us-03` (`203.0.113.77 · wg0 10.250.0.12`) | `xray` | `Apply Error` | `Degraded` — Error banner: `agent health timed out`
   - Specimen Alerts: Firing + recently resolved transitions from `/api/v1/alerts/events?limit=15`.
   - Specimen Audit: Latest 5 entries from `/api/v1/audit?limit=5`.
5. **Primary & Secondary Actions**
   - **Primary:** `Add Node` (single `<Plus />` icon) → opens centered `Add Cluster Node` `Dialog` (`lg` `740px`).
   - **Secondary:** `Run IP Checks` (`POST /api/v1/ip/checks/run`); Click any KPI card / overview panel / `Live Fleet` node row to navigate directly; `Mute 1h` (`POST /api/v1/alerts/mutes`); row `Sync` (`POST /nodes/{id}/sync`) and `Restart` (`POST /nodes/{id}/restart`, `ConfirmDialog`); switch `TelemetryChart` between `All Nodes (Cluster)` aggregate and any individual node (Radix `Select`), metric tab, or range (`1h`–`7d`).
6. **Required Design System Components**
   `AppShell`, `NotificationsCenter`, `SubHeaderStrip`, clickable `KPICard`, `Select` (Radix), `InsetMiniTile`, `ProportionalBar`, unified `TelemetryChart`, `RingGauge`, `RecentAuditCard`, `DataTable`, `StatusBadge`, `Button` (`Primary`, `Secondary`, `Ghost`, `IconOnly`), `ConfirmDialog`, `LiveStatusPill`, `LangSwitcher`.
7. **Backend Data & Exact API Operations**
   - `GET /api/v1/metrics/summary` → `MetricsSummaryResponse`
   - `GET /api/v1/nodes` → `ListEnvelope[NodeDTO]`
   - `GET /api/v1/subscriptions` → `ListEnvelope[SubscriptionDTO]` (cumulative `traffic_used_bytes` for **Total Traffic** card)
   - `GET /api/v1/metrics/timeseries?node_id={id}&range=1h|6h|24h|7d` → `MetricsTimeseriesResponse` (fanned out via `useQueries` for client-side `All Nodes (Cluster)` aggregation by default, or scoped to one selected `node_id`)
   - `GET /api/v1/alerts/events?limit=15` → `ListEnvelope[AlertEventDTO]` (firing + resolved)
   - `GET /api/v1/audit?limit=5` → `ListEnvelope[AuditDTO]`
   - `GET /api/v1/events/stream` (`metric_tick`, `node_status`, `alert_transition`)
   - `POST /api/v1/alerts/mutes`, `POST /api/v1/nodes/{id}/sync`, `POST /api/v1/nodes/{id}/restart`, `POST /api/v1/ip/checks/run`.
8. **Supported Interaction States**
   - Initial bento skeleton (`09 §1`); Fresh cluster empty state (`0` nodes CTA, zero fake curves, `09 §3`); `Needs Attention` active state suppressing `"All clear"` (`09 §5`); `Notifications Center` Popover/Drawer (`09 §2.1`); SSE `Live / Paused / Polling Fallback` (`09 §11`); `useSyncWarningToast` on `X-Waygate-Sync-Warning`.
9. **FigCraft Frame Blueprint**
   - **Core Desktop (`1440×900`):** `S03 · Cluster Overview — Desktop` + `S03b · Notifications Center Popover`.
   - **Responsive Mobile (`390×844`):** `S03 · Cluster Overview — Mobile` + `Notifications Center — Mobile Sheet`.
   - **State Variant (`1440×900`):** `S03 · Loading / Empty & SSE Polling Fallback`.

---

## `S04` — Nodes Inventory (`/nodes`)

1. **Purpose & Mental Model**
   Maintain the complete registry of managed Linux hosts (`xray` and `haproxy`), inspect onboarding readiness (`agent_addr`, public IPs, mTLS/sync status, bound providers), filter enabled/disabled nodes, and onboard new nodes with generated X25519 REALITY keys.
2. **Primary User & Auth Context**
   Authenticated Admin inside `AppShell` (`Infrastructure` section active in `FloatingIconRail`).
3. **Layout & Information Hierarchy**
   - **Desktop (`1440×900`):**
     - **`SubHeaderStrip`:** Clean top-level header (`Nodes` `Display/24` `Space Grotesk` + subtitle `Body/14` `Quicksand`) with sole Primary CTA **`Add Node`** (single `<Plus />` icon, zero leading `+ ` text) — zero redundant `InfraSubContext` bar, zero 1-level breadcrumb, and zero toggleable `Filters` header button.
     - **Always-Visible Inline Filter Strip:** Compact search input (`w-full sm:w-56`, `#0D0D14`), `SegmentedControl` status filter (`All` | `Enabled` | `Disabled` mapped to `?enabled=`), and tokenized custom Radix `Select` core filter (`All Cores` | `Xray` | `HAProxy`), with `Clear Filters` in `filteredEmptyState` (no toolbar `Reset` button).
     - **Inventory `DataTable` (`16px` `#12151B` bento container):** **Whole-row clickable** with **uniform row hover** across sticky first, middle, and sticky last columns (`tr.group` + `group-hover:bg-elevated-hover`). Columns: `Node`, `Core`, `Endpoints`, `Health`, **`Transport`** (`NodeTransportBadges`: legacy-style key-value pills **`client xhttp`** / **`client vision`** + **`transit xhttp`** / **`transit vision`** for Xray, or **`L4 · passthrough`** for HAProxy; amber **`raw`** pill only when in Raw override mode), `Actions` (single-line `flex-nowrap` `Sync` + `⋮` overflow menu containing `Restart`, `Enable/Disable`, `Delete`). Nodes with `last_error` display an error indicator and tooltip/sub-line.
     - **Onboarding Centered `Dialog` (`size="lg"`, `740px` centered modal on `Add Node` — NOT a side drawer):**
       - Section 1: Core Driver & Identity (`core_type` tokenized Radix `Select` at `z-[60]` from `/api/v1/cores`: `xray` or `haproxy`; `name`, `agent_addr`, `wg_ip`, `enabled`).
       - Section 2: Public Addressing (`public_ipv4`, `public_ipv6`, `publish_ipv6`, `public_domain`, `host_label_base`).
       - Section 3 (Xray only): REALITY & Ports (`direct_port: 8443`, `transit_port: 8444`, `cover_tls_port: 9443`, `exit_sni_mux`, `reality_mode: self_steal|external`, `reality_sni`, `reality_dest`, `client_transport: xhttp|vision` with info note for `ws/grpc/httpupgrade` via `S05?tab=config`, `transit_transport: xhttp|vision`, plus **Generate REALITY Keypair** `Secondary` CTA calling `POST /nodes/reality-keygen`).
       - Section 4: Provider Binding (`ip_provider_id`, `ip_provider_meta`, `dns_provider_id`, `dns_provider_meta`).
   - **Tablet (`1024×768`):** `64px ↔ 220px` `FloatingIconRail`; horizontal scroll inside table frame with sticky `Node` and pinned `Actions` column sharing uniform row hover; centered `Add Node` `Dialog`.
   - **Mobile (`390×844`):** Full-width search (`w-full`) + `>= 44px` inline filter pills; **compact 2–3 line clickable summary cards** (`Name + Core + Status` on line 1, `Public IPv4 · Transport` (`client xhttp` / `L4 · passthrough`, zero `managed` noise) on line 2, optional error sub-line; tapping anywhere on the card opens `/nodes/:id`, plus compact `>= 44px` `Sync` / overflow menu); `Add Node` opens centered responsive `Dialog`.
4. **Key Information Displayed**
   - Specimen rows:
     - `core-de-02` (`de02.example.com`) | `Xray` | `198.51.100.42 · wg0 10.250.0.11` | `Up` | `client xhttp` `transit xhttp` | `Sync · ⋮`
     - `edge-eu-01` (`eu01.example.com`) | `HAProxy` | `192.0.2.10 · wg0 10.250.0.10` | `Up` | `L4 · passthrough` | `Sync · ⋮`
     - `exit-us-03` (`us03.example.com`) | `Xray` | `203.0.113.77 · wg0 10.250.0.13` | `Degraded` | `client vision` `transit vision` | `Sync · ⋮`
   - Keypair specimen in Onboarding `Dialog`: `reality_public_key: "X25519_PUB_KEY_EXAMPLE_BASE64"`, `reality_short_id: "a1b2c3d4e5f67890"`, `reality_private_key: "[Generated · Write-Only]"`.
5. **Primary & Secondary Actions**
   - **Primary:** `Add Node` (single `<Plus />` icon, opens centered `Dialog` → `POST /api/v1/nodes`); Click anywhere on row/card → `/nodes/:id` (`S05`).
   - **Secondary:** `Generate Keypair` (`POST /api/v1/nodes/reality-keygen`); Row menu: `Sync` (`POST /nodes/{id}/sync`), `Restart` (`POST /nodes/{id}/restart`, `ConfirmDialog`), `Enable/Disable` (`PATCH /nodes/{id}`), `Delete` (`DELETE /nodes/{id}`, `ConfirmDialog` warning about chain references).
6. **Required Design System Components**
   `SubHeaderStrip`, `DataTable` (whole-row clickable, uniform sticky-column hover + mobile compact summary card slot), `NodeTransportBadges`, `Select` (Radix), `SegmentedControl`, `Button`, `StatusBadge` (`Node`, `Sync`, `Core`), centered `Dialog` (`lg`), `FormField`, `TextInput`, `SecretInput`, `KeyValueMetaEditor`, `ConfirmDialog`.
7. **Backend Data & Exact API Operations**
   - `GET /api/v1/nodes` (optional `?enabled=true|false`) → `ListEnvelope[NodeDTO]`
   - `GET /api/v1/cores` → `ListEnvelope[CoreSpecDTO]`
   - `GET /api/v1/providers` → `ListEnvelope[ProviderDTO]`
   - `POST /api/v1/nodes/reality-keygen` → `RealityKeypair`
   - `POST /api/v1/nodes` (`createNodeRequest`) → `NodeDTO` (`201`)
   - `PATCH /api/v1/nodes/{id}`, `DELETE /api/v1/nodes/{id}`, `POST /api/v1/nodes/{id}/sync`, `POST /api/v1/nodes/{id}/restart`.
8. **Supported Interaction States**
   - Empty state (`0` nodes or `0` matching filter, `09 §3`); `400` SSRF rejection on public `agent_addr` (`09 §7`); `400` secret key name in `*_provider_meta` (`09 §7`); `409` delete blocked if referenced by chain hop (`09 §6`); `409` disable blocked if breaks enabled chain (`09 §6`); `client_transport` extended-transport guidance (`09 §7`).
9. **FigCraft Frame Blueprint**
   - **Desktop (`1440×900`):** Composed from shared `DataTable` + `SubHeaderStrip` kit.
   - **Responsive Mobile (`390×844`):** `S04 · Nodes (Mobile 390×844)` (Page `4131`).

> **Round-2 Scope Note (Removal of `S04b · Cores & Templates` `/cores`):** The standalone `/cores` screen has been removed to eliminate navigation redundancy. Global client templates stay in **`S17?tab=core` (`Settings → Core & Templates`)**, and per-node `core_type` (`xray` ↔ `haproxy`) switching lives directly inside **`S05 · Node Detail`**. Visiting `/cores` redirects cleanly to `/settings?tab=core`.

---

## `S05` — Node Detail & Telemetry (`/nodes/:id`)

1. **Purpose & Mental Model**
   Unified single-node engineering workbench combining honest `TelemetryChart` series, mTLS certificate health, host OS diagnostics, **per-node `core_type` (`xray` ↔ `haproxy`) driver switching**, specialized Xray/HAProxy `NodeCoreForm` + JSON editor (`Format JSON`) + `CodeDiffWorkbench` (`managed`/`template`/`raw`), referencing chains, and IP health/quick rotation.
2. **Primary User & Auth Context**
   Authenticated Admin inside `AppShell` (`Infrastructure` section active). Deep-linkable tabs: `?tab=overview|host|config|chains|ip`.
3. **Layout & Information Hierarchy**
   - **Desktop (`1440×900`):**
     - **Persistent Node `SubHeaderStrip` (`16px` radius `#111118`):**
       - *Row 1:* Detail Breadcrumb (`Nodes / core-de-02`) — zero `InfraSubContext` bar.
       - *Row 2:* Left: Node `H1` (`Space Grotesk` `Display/24`), Core badge (`Xray (VLESS)` / `HAProxy`), Public IPv4 (`JetBrains Mono`), triple-encoded `StatusBadge`, and legacy-style **`NodeTransportBadges`** (`client xhttp`, `transit xhttp`, optional amber `raw` only when overridden; or `L4 · passthrough` for HAProxy — zero `managed` noise). Right: aligned pill actions (**`Sync (60s)` `Secondary`**, `Restart Core` `Secondary`, `Reboot VM` `Secondary`, `Delete` `Danger` outline). `Sync` is a routine operation and never uses `Primary` gradient; `Save & Apply` inside Config Workbench is the sole `Primary` CTA when editing config.
     - **Shared `Tabs` (`role="tablist"`):** `Overview` | `Host Diagnostics` | `Core & Config` | `Referencing Chains` | `IP & Providers`.
     - **Tab `overview`:**
       - Top 3-card `16px` clickable bento grid (`span 4` each, whole card switches tab without tiny `↗` buttons): `Core & Sync Status` (clicks to `?tab=config`, nested `InsetMiniTile`s + verbatim `last_error` banner if present), `mTLS Agent Certificate` (clicks to `?tab=host`, `days_left` warning `< 14d`), `Bound Providers` (clicks to `?tab=ip`).
       - **Unified `TelemetryChart` Cards (`span 6` each):** Every chart card places its **`SegmentedControl` range switcher (`1h | 6h | 24h | 7d`) in the top-right header**, plots an honest **`Window Avg`** reference line (never `"24h avg"` or `"24h Baseline"`), and formats `24h`/`7d` X-axis ticks with date+time (`MM-DD HH:mm`):
         - `CPU & Memory (%)` (compatible `%` scale)
         - `Network Throughput (RX / TX Mbps)` (`net_rx_bps` / `net_tx_bps`)
         - `Disk Utilization (%)` (disk metrics **only** — never network `rx`/`tx`)
         - `Active Users` and `Load1` rendered on **separate cards or separate Y-axes** (never combining incompatible units on one shared axis).
     - **Tab `host`:** Top `waygate-card` header strip (`Host Diagnostics` + read-only subtitle *"Read-only snapshot from node agent (OS, CPU, memory, network interfaces). To deploy config changes, use Sync."* on left, `Refresh Host Info` `Secondary` on right) → OS/Kernel/Arch/Uptime/TCP Congestion (`bbr`) strip, CPU/RAM/Swap meters, Disk Mounts `DataTable`, Network Interfaces `DataTable` (`eth0`, `wg0`), Active Socket Counters (`TCP`, `UDP`, `TIME_WAIT`, `Total`).
     - **Tab `config` (Per-Node Core Driver Switcher + Specialized `NodeCoreForm` + `NodeCoreJsonEditor` + `CodeDiffWorkbench` — flat `#0D0D14` monospace panes):**
       - `48px` Header Bar (`#181C24`): 2-mode `config_mode` (`SegmentedControl`: `Builder` | `Raw`), `StatusBadge` (`In Sync` vs `Drifted` vs `Apply Error`, plus `Agent Dry-Run: Checked` / `Validation Failed`), truncated SHA hashes (`Rendered` vs `Deployed`), `Reveal Secrets` lock toggle (`reveal_secrets=false|true`), `Copy`, `Reset to Builder` (`Ghost`/`Secondary`), and link to `Global Client Templates` (`/settings?tab=core`). The single interactive **Core Driver switcher** (`Xray (VLESS)` ↔ `HAProxy (L4)`) lives in `NodeDetailHeader` above the tabs, backed by `PATCH /api/v1/nodes/{id}` (`core_type`) with `ConfirmDialog` confirmation and `409 Conflict` blocking chain links (never duplicated inside `NodeConfigWorkbench`).
       - **Single Top-Level Switcher (`Tabs`: `Form | JSON | Diff` — no nested duplicate tab bar):**
         - **`Form` (`NodeCoreForm` + optional read-only rendered preview):**
           - *Xray specialized sections:* **Transport** (`client_transport` via custom Radix `Select` incl. `xhttp`/`vision`/`ws`/`grpc`/`httpupgrade`, `transit_transport`, `client_fingerprint` with Chrome warning banner, `spider_x`, `xhttp_path`, `xhttp_mode`, `x_padding_bytes`, conditional WS/gRPC/HTTPUpgrade fields), **REALITY** (inline **`Generate REALITY Keypair`** calling `POST /api/v1/nodes/reality-keygen` + one-click **Apply keys to node**, `reality_mode`, `reality_sni`, `reality_dest`, `short_ids`, ports, `exit_sni_mux`), **Keepalive** (`xmux.*`, `sockopt.*`), **Routing & Sniffing** (`domain_strategy`, `sniffing.enabled`, `block_private_ips`, `dest_override` chips `http|tls|quic`, `route_only`).
           - *HAProxy specialized sections (shown on `haproxy` nodes):* **Frontends** (`bind_ipv4`/`bind_ipv6` with mutual-off warning, `default_listen_port`), **Routing** (`sni_routing_mode`, `send_proxy_v2`, `tcpka`, `splice_auto`, `dontlognull`, `tcplog`, plus **`HAProxyActiveRoutesTable`** displaying live referencing chain routes: Chain, Entry Port, Downstream SNI, Target Node + Transit Family), **Limits** (`maxconn`, `timeout_*`).
         - **`JSON` (`NodeCoreJsonEditor`):** Full `core_config` / `raw` editor on flat `#0D0D14` with **`Format JSON`**, `Copy`, live JSON syntax validity pill, `Load from Rendered`, live byte counter against `256 KiB` / `1 MiB` limits, and `[REDACTED]` reveal/mask toggle.
         - **`Diff` (`CodeDiffWorkbench`):** Synchronized side-by-side diff (*Rendered* ↔ *Live Deployed :9223*) with WCAG AA syntax highlighting and `[REDACTED]` pills.
       - Action Footer (with hover `title` tooltips on each control): `Reset to Builder`, `Preview` (`Secondary`), `Validate (Dry-Run)` (`Secondary`), `Save Only` (`Secondary`), **`Save & Apply`** (sole `Button/Primary` CTA).
     - **Tab `chains`:** `DataTable` of referencing chains (`NodeDetailDTO.chains`, clicking any chain opens `/chains/:id`) + `Edit Node Topology & Keys` form (`PATCH /api/v1/nodes/{id}` + REALITY keygen).
     - **Tab `ip`:** Latest IP checks + `Run Check on This Node`, Bound IP/DNS provider assignment (tokenized Radix `Select`) & metadata editor, and **Quick Rotate IP** (`IPv4`/`IPv6` + warning `ConfirmDialog` → `POST /nodes/{id}/rotate-ip`) + link to Staged Wizard in `S12`.
   - **Tablet (`1024×768`):** `64px ↔ 220px` `FloatingIconRail`; Overview 3-card grid stacks `2+1`; `TelemetryChart` stays `2×2`; `CodeDiffWorkbench` uses `Tabs` (`Candidate / Editor | Live Deployed | Unified Diff`).
   - **Mobile (`390×844`):** Node header collapses into `Sync` (`Secondary`) + `More (Restart / Reboot / Delete)` overflow menu (`>= 44px` hit areas); horizontal scrollable `Tabs`; `TelemetryChart` stacks `1-col`; `raw`/`template` editor shows read-friendly notice.
4. **Key Information Displayed**
   - `mTLS Cert`: `Valid · CN=edge-fra-01 · Expires 2027-02-14 (76 days left)`.
   - `Config Hashes`: `Rendered` vs `Deployed` (`In Sync` / `Drifted` / `Apply Error`).
   - `Hostinfo`: OS, kernel, vCPU, RAM, TCP congestion (`bbr`), socket counters.
5. **Primary & Secondary Actions**
   - **Primary:** `Save & Apply` (`PUT /nodes/{id}/config` `{apply: true}`) inside Config Workbench.
   - **Secondary:** Switch Core Driver (`xray` ↔ `haproxy`), `Sync` (`POST /nodes/{id}/sync`), `Format JSON`, `Preview`, `Validate` (`dry_run_agent`), `Save Only`, `Reset to Managed`, `Generate REALITY Keypair`, `Reveal Secrets`, `Restart Core` (`ConfirmDialog`), `Reboot VM` (`ConfirmDialog`, requires `can_reboot_server`), `Quick Rotate IP` (`ConfirmDialog`), `Delete Node` (`ConfirmDialog`).
6. **Required Design System Components**
   `SubHeaderStrip`, `Tabs`, `SegmentedControl`, `Select` (Radix), `InsetMiniTile`, `ProportionalBar`, unified `TelemetryChart`, `NodeCoreForm`, `NodeCoreJsonEditor`, `CodeDiffWorkbench`, `DataTable`, `StatusBadge`, `Button`, `ConfirmDialog`, `InlineAlertBanner`.
7. **Backend Data & Exact API Operations**
   - `GET /api/v1/nodes/{id}/detail` → `NodeDetailDTO` (NOTE: there is no `GET /api/v1/nodes/{id}`)
   - `GET /api/v1/metrics/timeseries?node_id={id}&range=1h|6h|24h|7d` → `MetricsTimeseriesResponse`
   - `GET /api/v1/nodes/{id}/hostinfo` → `NodeHostInfoDTO`
   - `GET /api/v1/cores` → `ListEnvelope[CoreSpecDTO]`
   - `GET /api/v1/nodes/{id}/config?reveal_secrets=false|true` → `NodeConfigSnapshot`
   - `POST /api/v1/nodes/{id}/config/preview`, `POST /api/v1/nodes/{id}/config/validate`, `PUT /api/v1/nodes/{id}/config`, `POST /api/v1/nodes/{id}/config/reset`
   - `PATCH /api/v1/nodes/{id}`, `DELETE /api/v1/nodes/{id}`, `POST /api/v1/nodes/{id}/sync`, `POST /api/v1/nodes/{id}/restart`, `POST /api/v1/nodes/{id}/reboot`, `POST /api/v1/nodes/{id}/rotate-ip`, `POST /api/v1/nodes/reality-keygen`, `POST /api/v1/ip/checks/run`.
8. **Supported Interaction States**
   - `30s` config apply & `60s` sync in-flight states (`09 §2`); Partial degradation when `hostinfo` returns `502` or `deployed_fetch_error != ""` (`09 §5`); Detached `apply_error` (`200` with `applied: false`, `09 §10`); Dirty unsaved config guard on tab/route change (`09 §10`); Remote SSE `node_status` non-clobbering banner (`09 §11`); `404` unknown node ID (`09 §6`).
9. **FigCraft Frame Blueprint**
   - **Core Desktop:** `S05 · Node Detail — Xray Core Form` (`14366`, `1440×1020`), `S05b · Node Detail — Overview Telemetry` (`21919`, `1440×1040`), `S05c · Node Detail — HAProxy Core Form` (`22513`, `1440×1020`).
   - **Responsive Tablet (`1024×768`):** `S05 · Node Detail — Tablet` (`16564`).

---

## `S06` — Chains (`/chains`)

1. **Purpose & Mental Model**
   Provide a calm, high-signal inventory list of multi-hop (`1..16` hops) VPN routing chains with live batch connectivity checks (**`Probe All`**) and whole-row click navigation into dedicated **`S06c · Chain Detail` (`/chains/:id`)** or `Create Chain` (`/chains/new`), with zero bottom expanded preview clutter.
2. **Primary User & Auth Context**
   Authenticated Admin inside `AppShell` (`Chains` section active).
3. **Layout & Information Hierarchy**
   - **Desktop (`1440×900`):**
     - **`SubHeaderStrip`:** Clean top-level header (`Chains` `Display/24` `Space Grotesk` + plain operator subtitle `Body/14` `Quicksand`, e.g., `"Manage multi-hop routing paths and verify hop-by-hop connectivity"` — zero redundant 1-level breadcrumb, zero internal jargon, zero toggleable `Filters` header button). Right pill controls (`8px` gap): **`Probe All`** (`Button/Secondary`, runs live probes across enabled chains and updates per-chain status in place) and **`Create Chain`** (sole `Button/Primary` CTA with single `<Plus />` icon, zero leading `+ ` text, navigating to `/chains/new`).
     - **Always-Visible Inline Filter Strip:** Full-width compact search input (`w-full sm:w-56`, `#0D0D14`), status pills (`All` | `Enabled` | `Disabled`), and tokenized custom Radix `Select` egress/core filter, with `Clear Filters` in `filteredEmptyState` (no toolbar `Reset` button).
     - **Pure Chains Inventory `DataTable` (`16px` `#111118` bento container — NO bottom expanded topology/probe preview):**
       - Columns: `Name & Label` (`TwoLineEntityCell`), `Status` (`Enabled` / `Disabled`), `Hops` (`2 hops · :10443`), `Core Badges` (`haproxy` + `xray`), `Last Probe / RTT` (live per-chain status updated by `Probe All` or individual probe: `Probing…`, `42 ms ✓`, `Failed · Hop 1`, or `Not Probed`), `Linked Subscriptions`, and `Actions` (overflow menu `…` containing `Probe`, `Edit`, `Delete`).
       - **Row Navigation Rule:** Clicking or keyboard-activating any chain row navigates directly to **`/chains/:id` (`S06c · Chain Detail`)** without triggering a probe side effect.
   - **Tablet (`1024×768`):** `64px ↔ 220px` `FloatingIconRail`; full inventory table with horizontal scroll if needed and sticky `Name` column.
   - **Mobile (`390×844`):** Full-width search + `>= 44px` inline filter pills; compact 2–3 line clickable chain summary cards (`Name + Status + Hops + Core Badges + Last Probe RTT`, tapping card opens `/chains/:id`, `>= 44px` overflow menu); `Probe All` and `Create Chain` cleanly placed in header.
4. **Key Information Displayed**
   - Inventory Specimen Rows:
     - `eu-relay-exit` (`EU Relay -> Exit`) | `Enabled` | `2 hops · :10443` | `haproxy` + `xray` | `42 ms ✓` | `14 subs`
     - `us-direct` (`US Direct XHTTP`) | `Enabled` | `1 hop · :8443` | `xray` | `19 ms ✓` | `8 subs`
     - `ap-relay-test` (`AP Relay`) | `Enabled` | `3 hops · :10444` | `haproxy` + `xray` + `gateway` | `Failed · Hop 2 timeout` | `2 subs`
5. **Primary & Secondary Actions**
   - **Primary:** `Create Chain` (single `<Plus />` icon, navigates to `/chains/new` `S06c`).
   - **Secondary:** **`Probe All`** (`POST /api/v1/chains/{id}/probe` across enabled chains, updating live table status); Click any chain row → `/chains/:id` (`S06c`); Row overflow menu `…` (`Probe Chain`, `Delete Chain` with `ConfirmDialog`).
6. **Required Design System Components**
   `SubHeaderStrip`, `DataTable` (whole-row clickable + overflow menu), `Select` (Radix), `SegmentedControl`, `StatusBadge`, `Button` (`Primary`, `Secondary`, `Ghost`), `DropdownMenu`, `ConfirmDialog`, `InlineAlertBanner`.
7. **Backend Data & Exact API Operations**
   - `GET /api/v1/chains`, `GET /api/v1/nodes`, `GET /api/v1/gateways`
   - `DELETE /api/v1/chains/{id}`
   - `POST /api/v1/chains/{id}/probe` (`Probe All` and single-row `Probe`).
8. **Supported Interaction States**
   - Empty state (`0` chains, `"No traffic chains configured"` + `Create Chain` CTA, `09 §3`); `Probe All` in-flight progress (`Probing 2/3…` with live per-row updating badges); failing chain row highlights failure status and deep-links to `/chains/:id` where the broken hop/edge is localized on the diagram.
9. **FigCraft Frame Blueprint**
   - **Core Desktop (`1440×900`):** `S06 · Chains — Desktop (Pure Inventory List + Probe All)`.
   - **Responsive Mobile (`390×844`):** `S06 · Chains — Mobile`.

---

## `S06c` — Chain Detail & Interactive Canvas (`/chains/:id` & `/chains/new`)

1. **Purpose & Mental Model**
   Dedicated full-width chain engineering workbench (superseding the old `S06b` modal and `S06` bottom preview) where operators inspect, edit inline, create (`1..16` hops), drag-and-drop full hop cards, auto-fit zoom long topologies, and localize live probe failures directly on the exact broken hop/edge of the diagram.
2. **Primary User & Auth Context**
   Authenticated Admin inside `AppShell` (`Chains` section active) on `/chains/:id` (edit/inspect existing chain) or `/chains/new` (create new chain).
3. **Layout & Information Hierarchy**
   - **Desktop (`1440×1040`):**
     - **`SubHeaderStrip` (Detail Breadcrumb):** Breadcrumb `Chains / eu-relay-exit` (or `Chains / New Chain`), editable chain title (`Display/24` `Space Grotesk`), plain operator subtitle (`Body/14` `Quicksand`), right pill actions: **`Probe Chain`** (`Button/Secondary`, disabled on `/chains/new` until saved), `Delete Chain` (`Danger` outline on existing chains), and **`Save & Reconcile`** / **`Create & Reconcile`** (sole `Button/Primary` CTA).
     - **Inline Chain Settings Bar (`16px` `#111118` bento strip):** Inline editable `Name`, `Label`, `Entry Port` (`0` = auto-assign or `1..65535`), `Egress Mode` (tokenized Radix `Select`: `direct` | `gateway` | `blackhole` + conditional `Gateway` Radix `Select`), and `Enabled` toggle.
     - **Full-Width Interactive Chain Canvas (`TransitPatchbay` + `ChainPuzzleBuilder` + `ChainInlineProbe` — Flat `#0D0D14` / `#13131D` Surface):**
       - **Canvas Header Bar:** 1-line legend (`Entry Relay → Client Termination (Traffic Accounting) → Egress`) + **Zoom Controls (`− | 100% | + | Auto-Fit`)** with automatic scale-down on long chains (`5..16` hops) so all hops remain visible without clipping.
       - **Full-Card Hop Drag-and-Drop + Keyboard Reorder:** Operators grab **anywhere on a hop card** (`cursor: grab` — no tiny grip-only drag target; inner controls like `transit_family` Radix `Select` and remove/arrow buttons remain independently clickable) to reorder hops, or drag/click nodes & gateways from the compact **Resource Palette** (`Nodes | Gateways`, search, `All | Online | wg0` pills) alongside accessible `Move Up` / `Move Down` `<button>`s.
       - **Live Placement Validation Banner:** Plain operator language (`"Valid routing graph · Client traffic terminates at edge-fra-01 · Rollback ready"`), enforcing HAProxy/Xray placement, uniqueness, Hop 0 public-IP node requirement, and `gateway` `transit_family: "auto"` lock.
       - **Inline Probe Failure Visualization Directly on the Diagram:** Running **`Probe Chain`** animates stepwise edges (`probing`, `ok`, `degraded`, `fail`, `skipped-wg0`, `skipped-fail`) with RTT pills. When a hop or egress check fails, the **exact broken edge and failing hop** display a crimson break icon (`#F87171` on `#311B22`) + inline error callout right on the canvas (e.g., `"Hop 1 → Hop 2 · wg0 handshake timeout"`), static under `prefers-reduced-motion: reduce`.
     - **Stepwise Hop Probe Details Table (`16px` `#111118` below canvas):** Optional `probe_url` override input + `ProbeRow` entries (`Step`, `From → To`, `Transit Family`, `Target`, right-aligned `RTT` in `Mono/12` `tabular-nums`, `StatusBadge` `OK` / `Skipped` / `Failed`, and optional `gateway_probe` egress IP).
   - **Tablet (`1024×768`):** `64px ↔ 220px` `FloatingIconRail`; `Auto-Fit` zoom scales or wraps (`WrappingPatchbay` `2-Lane Tablet Wrap` with curved cubic Bezier connectors) cleanly; inline settings wrap into 2 rows.
   - **Mobile (`390×844`):** Detail breadcrumb `Chains / <name>`, vertical stepped hop pipeline with `>= 44px` `Move Up` / `Move Down` controls, inline broken-hop callout, and sticky `Save & Reconcile` CTA.
4. **Key Information Displayed**
   - Specimen Chain (`eu-relay-exit`): `entry_port: 10443`, `egress_mode: "gateway"` (`gw-exit-us`), `[Clients :10443]` `▸` → `Hop 0 [Entry Relay]: relay-nl-02` (`haproxy`, `198.51.100.42`) —`ipv4 · 8 ms ✓`▸→ `Hop 1 [Client Termination · Billing]: edge-fra-01` (`xray`, `10.250.0.11`) —`wg0 · Timeout ✗ [Broken Edge Callout]`▸→ `Hop 2 [Egress]: gw-exit-us` (`vless`, `auto · Skipped`).
5. **Primary & Secondary Actions**
   - **Primary:** `Save & Reconcile` (`PATCH /api/v1/chains/{id}`) or `Create & Reconcile` (`POST /api/v1/chains`).
   - **Secondary:** `Probe Chain` (`POST /api/v1/chains/{id}/probe`), Zoom controls (`−`, `100%`, `+`, `Auto-Fit`), Full-card drag-and-drop / `Move Up` / `Move Down` / `Add Hop` (single `<Plus />` icon) / `Remove Hop`, `Delete Chain` (`ConfirmDialog`).
6. **Required Design System Components**
   `SubHeaderStrip` (detail breadcrumb), `Select` (Radix), `FormField`, `TextInput`, `Tabs`, `TransitPatchbay` / `ChainPuzzleBuilder` (full-card drag + zoom toolbar), `ChainInlineProbe` (inline broken-edge failure callout), `DataTable` (`ProbeRow`), `InlineAlertBanner`, `StatusBadge`, `Button`, `ConfirmDialog`.
7. **Backend Data & Exact API Operations**
   - `GET /api/v1/chains/{id}`, `GET /api/v1/nodes`, `GET /api/v1/gateways`
   - `POST /api/v1/chains`, `PATCH /api/v1/chains/{id}`, `DELETE /api/v1/chains/{id}`
   - `POST /api/v1/chains/{id}/probe` (`probeChainRequest` → `ChainProbeResult`).
8. **Supported Interaction States**
   - Preventative graph guardrails (`haproxy` placement, Hop 0 enabled public-IP node, `gateway` `transit_family: "auto"`, uniqueness, `09 §7`); Blocking reconcile progress (`09 §2`); `409`/`502` **Rollback Confirmed** `InlineAlertBanner` preserving unsaved edits (`09 §6, §10`); Inline broken-edge probe failure localization on diagram (`09 §6`); Dirty unsaved navigation guard (`09 §10`); `404` unknown `/chains/:id` (`09 §6`).
9. **FigCraft Frame Blueprint**
   - **Core Desktop (`1440×1040`):** `S06c · Chain Detail & Live Canvas` (`23608`, Page `2262`).
   - **Responsive Tablet (`1024×768`):** `S06 · Chains — Tablet (Curved Bezier WrappingPatchbay)`.
   - **Motion Frame (`1440×900`):** `S06 · Chains — Live Transit & Hop Reorder Motion`.

---

## `S07` — External Gateways (`/gateways`)

1. **Purpose & Mental Model**
   Register, inspect, probe, and maintain encrypted third-party upstream proxy endpoints (`vless`, `vmess`, `trojan`, `shadowsocks`, `socks`, `http`, `wireguard`) used as chain egress or intermediate hops, without ever exposing stored credentials after creation.
2. **Primary User & Auth Context**
   Authenticated Admin inside `AppShell` (`Infrastructure` section active).
3. **Layout & Information Hierarchy**
   - **Desktop (`1440×900`):**
     - **Header:** Title `External Gateways`, subtitle explaining encrypted secret storage (`summary` only), CTA `Add Gateway` (single `<Plus />` icon, `#5B40DF → #6D4FF2` pill opening centered `Dialog` `size="md"`).
     - **Gateways `DataTable` (`16px` `#111118` bento container, flat `#171721` `40px` header):** Columns `Name`, `Protocol` (`#D67BE8` orchid / `#4FD1C5` teal / `#A0A4B8` pills), `Sanitized Endpoint Summary`, `Last Probe Status`, `Egress IP & RTT`, `Last Probed`, `Actions`.
     - **Add / Edit Gateway Centered `Dialog` (`size="md"`, `560px`, `#171721`):** `Name`, structured `IngressConfigForm` (or `Raw Config` multiline monospace textarea inside `#0D0D14` `12px` well accepting proxy URI `vless://`, `vmess://`, `trojan://`, `ss://`, `socks5://`, `http://`, WireGuard INI, or Xray outbound JSON), plus explicit security notice (`Stored with AES-256-GCM encryption; raw secrets cannot be viewed after saving. On edit, leave Raw Config blank to rename only.`). **Placeholder-Only Invariant (C3 Fix):** All form inputs (`host`, `uuid`, `sni`, `password`, `port`) initialize to empty `""` state and display synthetic RFC 5737 / `example.com` hints strictly as HTML `placeholder` attributes (`placeholder="198.51.100.40"`, `placeholder="up.example.com"`) — switching protocols never injects sample IPs, fixed UUIDs, or domains into form values.
     - **Probe `Dialog` (`20px` radius, `#171721`):** Select `Origin Node` (`node_id` from enabled nodes) + optional `Probe URL` → runs `POST /api/v1/gateways/{id}/probe` and displays `rtt_ms`, `egress_ip`, `status_code`, or verbatim `error`.
   - **Tablet (`1024×768`):** `64px` `FloatingIconRail`; full `DataTable` fits cleanly with centered Add/Edit `Dialog`.
   - **Mobile (`390×844`):** Compact 2–3 line gateway summary cards (`Name + Protocol + Probe badge`, `Egress IP + RTT`, `>= 44px` `Probe / Edit` + overflow menu); responsive centered Add/Edit `Dialog`.
4. **Key Information Displayed**
   - Specimen rows:
     - `gw-exit-us` | `vless` | `203.0.113.77:443 · tls · xhttp` | `OK` | `203.0.113.77 · 42 ms` | `12m ago`
     - `gw-wg-ch` | `wireguard` | `198.51.100.88:51820 · peer [REDACTED]` | `Failed` (`handshake timeout`) | `—` | `1h ago`
     - `gw-socks-new` | `socks` | `192.0.2.99:1080` | `Not Probed` (`last_probe_at: null`) | `—` | `Never`
5. **Primary & Secondary Actions**
   - **Primary:** `Add Gateway` (single `<Plus />` icon, opens centered `Dialog` → `POST /api/v1/gateways`); `Probe` (`POST /api/v1/gateways/{id}/probe`).
   - **Secondary:** `Edit` (opens centered `Dialog` → `PATCH /api/v1/gateways/{id}`, warns that updating `raw_config` reconciles all referencing enabled chains); `Delete` (`DELETE /api/v1/gateways/{id}`, `ConfirmDialog`).
6. **Required Design System Components**
   `DataTable`, `StatusBadge` (`Protocol`, `Probe`), centered `Dialog` (`md`), `FormField`, `MonoTextarea`, `ProbeModal`, `ConfirmDialog`, `Button`.
7. **Backend Data & Exact API Operations**
   - `GET /api/v1/gateways`, `POST /api/v1/gateways`, `GET /api/v1/gateways/{id}`, `PATCH /api/v1/gateways/{id}`, `DELETE /api/v1/gateways/{id}`
   - `POST /api/v1/gateways/{id}/probe` (`probeGatewayRequest` → `upstream.ProbeResult`)
   - `GET /api/v1/nodes` (to populate `node_id` picker in Probe modal).
8. **Supported Interaction States**
   - Empty state (`0` gateways, `09 §3`); Partial `last_probe_at == null` (`Not Probed`, `09 §5`); `400` SSRF rejection (loopback/RFC1918/ULA/`.local`/nested `dialerProxy` forbidden, `09 §7`); `409` delete blocked if referenced by chain (`09 §6`); `502 gateway_probe_failed` (`09 §6`).
9. **FigCraft Frame Blueprint**
   - **Core Desktop (`1440×900`):** `S07 · External Gateways & Probe Modal`.

---

## `S08` — Users Directory (`/users`)

1. **Purpose & Mental Model**
   Clean operator directory of VPN end-users (`users`) with **per-subscription IP summary (`IP — subscription`)**, aggregated traffic burn via `SegmentedQuotaBar`, a single **`New User`** CTA, and direct **whole-row click navigation to `/users/:id` (`S09`)** — with **zero inline `>` accordion rows** and **zero duplicate low-count guidance CTA**.
2. **Primary User & Auth Context**
   Authenticated Admin inside `AppShell` (`Users` section active). Supports URL query state `?status=active|disabled&search=...`.
3. **Layout & Information Hierarchy**
   - **Desktop (`1440×900`):**
     - **`SubHeaderStrip`:** Clean top-level header (`Users & Subscriptions` `Display/24` `Space Grotesk` + subtitle `Body/14` `Quicksand` `"Click a row to open user details"`) with **sole Primary CTA `New User`** (single `<Plus />` icon, zero leading `+ ` text, opening centered `Dialog`) — zero `Users | Subscriptions` sub-context bar, zero 1-level breadcrumb, zero low-count guidance card duplicate CTA, and zero toggleable `Filters` header button.
     - **Always-Visible Inline Filter Strip:** Full-width compact search input (`w-full sm:w-56`, `#0D0D14`), `SegmentedControl` status filter (`All` | `Active` | `Disabled`), with `Clear Filters` in `filteredEmptyState` (no toolbar `Reset` button).
     - **Clean Users `DataTable` (`16px` `#111118` bento container, client-sliced `25/50/100` rows per page, uniform sticky-column hover):**
       - **Zero Inline Accordions:** No `▸`/`▾` expand chevron column or inline nested subscription drawer rows. Clicking any user row navigates directly to **`/users/:id` (`S09`)**.
       - Columns: `User` (`TwoLineEntityCell` — when `display_name` is empty, render `username` cleanly without `— · —`), `Status`, `Subs` (`Active / Total`), `Total Traffic` (`SegmentedQuotaBar` for finite quotas; explicit `"Unlimited"` pill when `traffic_limit_bytes === 0`), **`IP Activity`** (per-subscription IP summary `IP — subscription`), `Actions` (`Add Subscription` and `Edit`, each stopping row-click propagation and opening a centered `Dialog`).
     - **Create / Edit User Centered `Dialog` (`size="md"`, `560px`, `#171721`):** `username` (required, safe VPN identifier), `display_name`, `telegram_id`, `status` (tokenized Radix `Select` `z-[60]`: `active` | `disabled`), `note`, plus collapsible **Create Initial Subscription** toggle (`name`, `traffic_limit_bytes`, `traffic_reset_strategy`, `expire_at`, `chain_ids[]`).
   - **Tablet (`1024×768`):** `64px ↔ 220px` `FloatingIconRail`; clean flat table with sticky `User` and `Actions` columns; centered Create/Edit `Dialog`.
   - **Mobile (`390×844`):** Full-width search + `>= 44px` inline status filter pills; **compact clickable user summary cards** (zero accordion chevrons — tapping any card navigates to `/users/:id`, with `username + status + subs count + quota + IP activity` and `>= 44px` `Add Subscription` button).
4. **Key Information Displayed**
   - Specimen User Rows:
     - `alice.ops` (`Alice Vance · @100020003`) | `Active` | `2 / 2 active` | `54.9 / 150 GiB` | `3 IPs · 2 subs` | `Add Subscription` · `Edit`
     - `bob.dev` (`Bob Chen · @100020014`) | `Active` | `1 / 1 active` | `18.4 / 50 GiB` | `1 IP · bob-mbp` | `Add Subscription` · `Edit`
     - `carol.net` (`Carol Novak · @100020048`) | `Active` | `0 / 1 active` | `100 / 100 GiB` | `No active IPs` | `Add Subscription` · `Edit`
     - `dave.qa` *(no display name — omits secondary dash)* | `Disabled` | `0 / 1 active` | `4.2 / 20 GiB` | `No active IPs` | `Add Subscription` · `Edit`
5. **Primary & Secondary Actions**
   - **Primary:** `New User` (single `<Plus />` icon, opens centered `Dialog` → `POST /api/v1/users`).
   - **Secondary:** Click any user row → `/users/:id` (`S09`); `Add Subscription` (single `<Plus />` icon, opens centered `SubscriptionForm` `Dialog` → `POST /api/v1/subscriptions`); `Edit` (opens centered `UserForm` `Dialog` → `PATCH /api/v1/users/{id}`); Quick `Disable / Enable` (`PATCH /api/v1/users/{id}`); `Delete User` (`DELETE /api/v1/users/{id}`, `ConfirmDialog` cascade warning).
6. **Required Design System Components**
   `SubHeaderStrip`, `DataTable` (whole-row clickable to `/users/:id`, uniform sticky-column hover, zero accordion), `Button`, `StatusBadge`, `SegmentedQuotaBar`, centered `Dialog` (`md`), `FormField`, `Select` (Radix `z-[60]`), `ChainMultiSelect`, `ConfirmDialog` (`z-[70]`).
7. **Backend Data & Exact API Operations**
   - `GET /api/v1/users?status=...&search=...` → `ListEnvelope[UserDTO]`
   - `GET /api/v1/subscriptions` → `ListEnvelope[SubscriptionDTO]` (for per-subscription IP activity attribution)
   - `POST /api/v1/subscriptions`, `GET /api/v1/chains`
   - `POST /api/v1/users` (`createUserRequest`) → `UserDetailDTO` (`201`)
   - `PATCH /api/v1/users/{id}`, `DELETE /api/v1/users/{id}`.
8. **Supported Interaction States**
   - Empty state (`0` users with single `New User` CTA, or `0` search matches, `09 §3`); `400` invalid VPN username (`@`/spaces, `09 §7`); `409` duplicate `username` (`09 §6`); Live `metric_tick` SSE updates on traffic & `connected_ip` (`09 §11`).
9. **FigCraft Frame Blueprint**
   - **Core Desktop (`1440×1040`):** `S08 / S10 · Users & Subscriptions` (`14793`, showing clean `/users` table without accordions + `/subscriptions` `N chains` `HoverPopover` + read-only `480px` Subscription Delivery Drawer).
   - **Responsive Mobile (`390×844`):** `S08 / S10 · Users & Delivery Sheet — Mobile` (`17078`, zero accordion chevron).

---

## `S09` — User Detail & Subscriptions (`/users/:id`)

1. **Purpose & Mental Model**
   Inspect and manage one human user's identity, account status, aggregate traffic usage, and every subscription profile (`laptop-main`, `phone-ios`, etc.) belonging to them.
2. **Primary User & Auth Context**
   Authenticated Admin inside `AppShell` (`Users` section active).
3. **Layout & Information Hierarchy**
   - **Desktop (`1440×900`):**
     - **User Header Bento (`16px` `#111118`):** Detail Breadcrumb (`Users / alice.ops`), `username` (`alice.ops`), `display_name`, `StatusBadge` (`Active` | `Disabled`), pill actions (`Edit Profile`, `Disable / Enable User`, `Delete User`).
     - **Profile, IP Activity & Aggregate Summary Row (2-column `16px` bento panels):** Left (`span 6`): `Telegram ID`, `Note`, `Created / Updated`, and **IP Activity by Subscription (`IP — subscription`)** list (`192.0.2.214 — laptop-main`, `198.51.100.74 — phone-ios`); Right (`span 6`): Split-weight `Active Subscriptions (2 / 2)` + `Total Traffic Used` (`42``.8` `GiB / 150.0 GiB`) + `SegmentedQuotaBar`.
     - **Owned Subscriptions Ledger (`16px` `#111118` `DataTable`):** Header (`Subscriptions` + `Add Subscription` single `<Plus />` `#5B40DF → #6D4FF2` pill opening centered `Dialog` `size="md"`) + flat table (`Name`, `Status`, `Chains & Client UUIDs`, `Traffic Used / Limit`, `Reset Strategy`, `Expiry`, **`Online IPs`** multi-chip list, `Actions`).
   - **Tablet (`1024×768`):** `64px ↔ 220px` `FloatingIconRail`; 2-column summary stacks cleanly (`8-col`); subscriptions table scrolls horizontally inside container with sticky `Name` column.
   - **Mobile (`390×844`):** Profile header + `12px`-rounded `#171721` subscription cards with multi-chip `Online IPs` and `44px` `Delivery / QR` and `Reset Traffic` pill buttons.
4. **Key Information Displayed**
   - User: `alice.ops` | `Alice Vance` | `telegram_id: 100020003` | `note: Primary SRE account` | `IP Activity: 192.0.2.214 — laptop-main · 198.51.100.74 — phone-ios`.
   - Owned Subscriptions:
     - `laptop-main` | `Active` | `eu-relay-exit`, `us-direct` | `31.4 / 100.0 GiB` | `Monthly (UTC 1st)` | `2027-01-15` | `[192.0.2.214]` `[203.0.113.18]`
     - `phone-ios` | `Active` | `eu-relay-exit` | `11.4 / 50.0 GiB` | `Monthly (UTC 1st)` | `Never (∞)` | `[198.51.100.74]`
5. **Primary & Secondary Actions**
   - **Primary:** `Add Subscription` (single `<Plus />` icon, opens centered `Dialog` `md` → `POST /api/v1/subscriptions` with pre-bound `user_id`); `Delivery / QR` on any owned subscription (opens `S10` `SubscriptionDeliveryCard` in read-only `480px` right `Drawer`).
   - **Secondary:** `Edit Profile` (centered `Dialog` → `PATCH /api/v1/users/{id}`), `Toggle User Status` (`ConfirmDialog` warning if disabling — removes active access from Xray and makes all owned subs unavailable on `sub_listen`), `Edit Subscription` / `Reset Traffic` (centered `Dialog` → `PATCH /api/v1/subscriptions/{id}`), `Rotate Token` (`POST /api/v1/subscriptions/{id}/rotate-token`), `Delete User` (`ConfirmDialog` cascade warning).
6. **Required Design System Components**
   `EntityDetailHeader`, `KeyValueGrid`, `DataTable`, `StatusBadge`, `SegmentedQuotaBar`, centered `Dialog` (`md`), read-only `SlideOverInspector` (`480px` `Drawer`), `ConfirmDialog`, `Button`.
7. **Backend Data & Exact API Operations**
   - `GET /api/v1/users/{id}` → `UserDetailDTO`
   - `PATCH /api/v1/users/{id}`, `DELETE /api/v1/users/{id}`
   - `GET /api/v1/chains` → `ListEnvelope[ChainDTO]`
   - `POST /api/v1/subscriptions`, `GET /api/v1/subscriptions/{id}`, `PATCH /api/v1/subscriptions/{id}`, `DELETE /api/v1/subscriptions/{id}`, `POST /api/v1/subscriptions/{id}/rotate-token`, `GET /api/v1/subscriptions/{id}/subscription`.
8. **Supported Interaction States**
   - Disabled user state `InlineAlertBanner` (*"User is disabled — all owned subscriptions are suspended in Xray and return unavailable on the public subscription listener"*, `09 §8`); Subscription `expire_at == null` / unlimited quota (`09 §5`); `404` unknown user (`09 §6`).
9. **FigCraft Frame Blueprint**
   - **Core Desktop (`1440×900`):** `S09 · User Detail & Owned Subscriptions`.

---

## `S10` — Subscriptions & `480px` Delivery Drawer (`/subscriptions` & `S09` Drawer)

1. **Purpose & Mental Model**
   Provide the read-only **`480px` Subscription Delivery `Drawer`** (opened from `Delivery / QR` on `/subscriptions` or `/users/:id`) plus the direct/filtered cross-user `/subscriptions` view (`?user_id=...&status=...&sub=:id`) with interactive **`N chains`** `HoverPopover`s to configure quotas/reset schedules/expiries and multi-chain bindings (explaining shared `client_uuid` semantics), rotate leaked `sub_token`s, and inspect or share multi-format client payloads and QR codes via `SubscriptionDeliveryCard`.
2. **Primary User & Auth Context**
   Authenticated Admin inside `AppShell` (`Users` section active). Deep-linkable `?user_id=...&status=...&sub=:id` or embedded as the read-only `480px` right drawer on `/users/:id`.
3. **Layout & Information Hierarchy**
   - **Desktop (`1440×900`):**
     - **`SubHeaderStrip` (`/subscriptions`):** Clean top-level header (`Subscriptions` `Display/24` + subtitle) with sole Primary CTA **`New Subscription`** (single `<Plus />` icon, opens centered `Dialog` `size="md"`) — zero `Users | Subscriptions` sub-context bar, zero 1-level breadcrumb, and zero toggleable `Filters (N)` header button.
     - **Always-Visible Inline Filter Strip:** Full-width compact search input (`w-full sm:w-56`, `#0D0D14`), status pills (`All` | `Active` | `Disabled` | `Expired` | `Limited`), and tokenized custom Radix `Select` User filter (`All Users` | `<username>`), with `Clear Filters` in `filteredEmptyState` (no toolbar `Reset` button).
     - **Subscriptions `DataTable` (`16px` `#12151B` bento container, uniform sticky-column hover):** Uses **`TwoLineEntityCell`** in the primary column (`laptop-main` + `alice.ops · <short_uuid>`), `Status`, `Usage` (`SegmentedQuotaBar` for finite quotas; explicit `"Unlimited"` pill when `traffic_limit_bytes === 0`), `Expiry`, **`Chains`** (`SubscriptionChainsBadge`: violet pill **`N chains`** [`1 chain` / `2 chains`] backed by tokenized Radix **`Popover`** [`HoverPopover`, `aria-expanded`, `waygate-touch-target`] opening on hover or click/tap/keyboard `Enter`/`Space` to list **`Bound Chains`** with keyboard-tabbable `/chains/:id` links and truncated 8-char `client_uuid`s; `0 chains` renders a muted non-interactive pill), **`Online IPs`** (multi-chip list supporting multiple simultaneous IPs cleanly), single-line `flex-nowrap` `Actions` (**`Delivery & QR`** button + **`⋮` `DropdownMenu`** containing `Edit`, `Rotate Token` [on User Detail], `Reset Traffic`, `Delete`).
     - **Create / Edit Subscription Centered `Dialog` (`size="md"`, `560px`, `#171721`):** User selector, subscription name, status, reset schedule, traffic limit, expiry, chain multi-select, and note.
     - **Read-Only `480px` Right Subscription Delivery `Drawer` (`SlideOverInspector`, `?sub=:id`, `#171721`):**
       - **Signature `SubscriptionDeliveryCard` (`20px` radius `radius/xl`, `--bg-hero-gradient` + `--border-hero-gradient` rim + subtle decorative `#9D86FF` SVG wave curve `aria-hidden="true"`):**
         - Header & Split-Weight Quota Readout: clickable `alice.ops / laptop-main` link to `S09`, `StatusBadge` (`Active`), split-weight usage (`31``.4` `GiB / 100.0 GiB`), `SegmentedQuotaBar`, two nested `InsetMiniTile`s (`Reset: Monthly UTC 1st` | `Expires: 2027-01-15`), `ProportionalBar` (`Used 31.4%` / `Remaining 68.6%`), and `Rotate Token` pill (`ConfirmDialog`).
         - URL & White-Backed QR Frame: Copyable `sub_url` (`https://sub.example.com/sub/wg_sub_tok_example_01` in calm `#0D0D14` `12px` well) + `Copy URL` (`Primary` pill) + crisp `160×160px` `qr_svg` inside an explicit **`#FFFFFF` container (`8px` quiet-zone padding)** for reliable dark-room scanning.
       - **Assigned Chains Card (`12px` `#111118` well):** Lists clickable chain items (`→ /chains/:id`), `chain_name`, `chain_label`, and `client_uuid` (`JetBrains Mono`), with automatic info note whenever two chains share an `(entry_node, entry_port)` and therefore share one `client_uuid`.
       - **Format Pill Tabs (`VLESS | sing-box | Clash | HTML | JSON`):** Renders syntax-formatted payload in flat `#0D0D14` `12px` code box (`Mono/12`, or `<iframe sandbox="">` for `HTML`) + `Copy Payload` pill, plus an explicit **`?format=xray` / `?format=xray-json` note & direct copyable URLs** (explaining `SubscriptionFormatsDTO` omits `xray` keys in the JSON preview response).
   - **Tablet (`1024×768`):** `64px` `FloatingIconRail`; `480px` Subscription Delivery `SlideOverInspector` overlay.
   - **Mobile (`390×844`):** `12px`-rounded `#171721` subscription cards with `44px` `Copy Link` & `Delivery / QR` pills; Delivery drawer becomes `100vw` full-screen **Delivery Sheet** (`overscroll-behavior: contain`) placing **White-Backed QR Code + Copy `sub_url` pill CTA first**, followed by scrollable `VLESS | sing-box | Clash | HTML | JSON` format pills, `?format=xray` note, and payload preview.
4. **Key Information Displayed**
   - Specimen Subscription: `alice.ops / laptop-main` (`xray_email: alice.ops+laptop-main@waygate`, `vless_uuid: 550e8400-e29b-41d4-a716-446655440000`).
   - Quota & Reset: `31.4 GiB / 100.0 GiB · Resets Monthly (Last: 2026-11-01 00:00 UTC) · Expires 2027-01-15`.
   - Shared UUID Note: `eu-relay-exit & eu-backup-exit share (relay-nl-02:10443) → shared <client_uuid>`.
5. **Primary & Secondary Actions**
   - **Primary:** `Delivery / QR` (read-only `480px` `Drawer` → `GET /api/v1/subscriptions/{id}/subscription`); `New Subscription` (single `<Plus />` icon, opens centered `Dialog` `md` → `POST /api/v1/subscriptions`).
   - **Secondary:** `Edit Quota / Chains` (centered `Dialog` `md` → `PATCH /api/v1/subscriptions/{id}` including `reset_traffic: true` checkbox and `Clear Expiry` (`null`) button); `Rotate Token` (`POST /api/v1/subscriptions/{id}/rotate-token`, `ConfirmDialog` warning old `sub_url` invalidates immediately while `vless_uuid`/`client_uuid`s stay intact); `Delete` (`DELETE /api/v1/subscriptions/{id}`).
6. **Required Design System Components**
   `SubHeaderStrip`, `DataTable` (`TwoLineEntityCell`, uniform sticky-column hover + inline quota meter), `SubscriptionChainsBadge`, `HoverPopover` (`z-[60]`), `Select` (Radix `z-[60]`), `Button`, `StatusBadge`, `SegmentedQuotaBar`, `ProportionalBar`, `InsetMiniTile`, centered `Dialog` (`md`), read-only `SlideOverInspector` (`480px` `Drawer`), `SubscriptionDeliveryCard`, `QRCodeFrame` (`#FFFFFF` backed), `Tabs`, `CodeBlockViewer` (`#0D0D14`), `ConfirmDialog` (`z-[70]`).
7. **Backend Data & Exact API Operations**
   - `GET /api/v1/subscriptions?user_id=...&status=...` → `ListEnvelope[SubscriptionDTO]`
   - `GET /api/v1/users`, `GET /api/v1/chains` (filters & editors)
   - `POST /api/v1/subscriptions`, `GET /api/v1/subscriptions/{id}` (live quota/expiry re-eval), `PATCH /api/v1/subscriptions/{id}`, `DELETE /api/v1/subscriptions/{id}`
   - `POST /api/v1/subscriptions/{id}/rotate-token` → `SubscriptionDTO`
   - `GET /api/v1/subscriptions/{id}/subscription` → `SubscriptionPreviewDTO`.
8. **Supported Interaction States**
   - `409 subscription_inactive` inside `SubscriptionDeliveryCard` replacing payload tabs with status explanation (`disabled`, `expired`, `limited`, or `user_status === "disabled"`) + quick `Enable` / `Reset Traffic` CTA (`09 §6, §8`); `422` `singbox` incompatible transport warning (`09 §6`); `409` duplicate `(user_id, name)` (`09 §7`); Unlimited quota (`0`) / No expiry (`null`) formatting (`09 §5`).
9. **FigCraft Frame Blueprint**
   - **Core Desktop (`1440×900`):** `S10 · Subscriptions Table + SubscriptionDeliveryCard QR Drawer`.
   - **Responsive Mobile (`390×844`):** `S10 · Delivery & QR Full-Screen Sheet — Mobile`.
   - **State Variant (`1440×900`):** `S10 · Inactive Subscription Preview State`.

---

## `S11` — Alerts & Incident Triage (`/alerts`)

1. **Purpose & Mental Model**
   Single incident triage console unifying live/historical alert events (`rule` and `webhook` sources), editable built-in and custom alert thresholds, active noise-suppression mutes, and external security webhook configuration status.
2. **Primary User & Auth Context**
   Authenticated Admin inside `AppShell` (`Operations` section active). Deep-linkable `?tab=events|rules|mutes|webhook` and `?state=firing|resolved&source=rule|webhook`.
3. **Layout & Information Hierarchy**
   - **Desktop (`1440×900`):**
     - **`SubHeaderStrip` & `Tabs`:** Clean top-level header (`Alerts & Incident Triage` `Display/24` + subtitle — zero 1-level breadcrumb and zero toggleable `Filters (N)` header button), sole Primary CTA **`New Rule`** (single `<Plus />` icon, zero leading `+ ` text, opening centered `RuleBuilder` `Dialog` `size="md"`), and shared `Tabs` (`role="tablist"`): `Events` (badge with dynamic unmuted firing count when `> 0`) | `Alert Rules` | `Active Mutes` | `Security Webhook`.
     - **Incident Summary Bento Strip (`4 × InsetMiniTile` + `ProportionalBar`, `16px` `#111118` bento card):** Nested `InsetMiniTile`s (`Firing` | `Critical` | `Active Mutes` | `Webhook`) paired with a `ProportionalBar` severity breakdown.
     - **Tab `events`:**
       - **Always-Visible Inline Filter Strip:** Compact search input (`w-full sm:w-56`), `State` pills (`All` | `Firing` | `Resolved`), `Source` pills (`All` | `Rule` | `Webhook`), tokenized custom Radix `Select` `Window Size` (`50` | `100` | `250` | `500`), and secondary action `Create Mute` (single mute icon, zero leading `+ ` text, opening centered `Create Alert Mute` `Dialog` `size="md"`, zero toolbar `Reset`).
       - `DataTable` (`16px` `#12151B` bento container): `State & Severity`, **`TwoLineEntityCell`** (`Rule / Event Type` + monospace `Node · IP`), `Observed Value`, `Message`, `Fired At`, `Resolved At`, single-line `flex-nowrap` `Actions` (`Mute 1h` on unmuted firing alerts; muted alerts render a `Muted until <time>` badge, `Details` opening the read-only right-side **Alert Event Inspector `Drawer`**, and compact `↗ Inspect Node` icon link).
       - Capped-window footer: `Showing up to 100 most recent entries (newest first)`.
     - **Tab `rules`:**
       - Header + CTA `New Custom Rule` (single `<Plus />` icon, `#5B40DF → #6D4FF2` pill opening centered `RuleBuilder` `Dialog`).
       - `DataTable`: `Rule Name`, `Type` (`Built-in` lock tag vs `Custom`), `Condition` (`metric operator threshold` + `for duration_sec`), `Severity`, `Enabled` switch, `Rule Mute`, `Actions` (`Edit` opening centered `RuleBuilder` `Dialog`, `Delete` disabled on built-ins).
     - **Tab `mutes`:**
       - `InlineAlertBanner`: `Active Mutes only — expired mutes are automatically cleared by the engine. Check Audit Log for historical mute actions.`
       - Header + CTA `Create Mute` (single icon, zero leading `+ ` text, opening centered `Create Alert Mute` `Dialog`).
       - `DataTable`: `Target Rule`, `Target Node`, `Mode` (`Duration` / `Until Resolved`), `Expires At`, `Reason`, `Created By`, `Actions` (`Unmute Now`).
     - **Tab `webhook`:**
       - Read-only Bento Status Panel (`16px` `#111118`, `SecurityWebhookStatusDTO`: `Enabled` `StatusBadge`, `endpoint_path`, `auth_header`, `rate_limit_per_min`, `max_body_bytes: 16384`) + copyable `curl` example inside flat `#0D0D14` `12px` code block targeting `https://admin.example.com/api/v1/alerts/webhook/security` + explicit note that the pre-shared secret is configured in server config/file and never exposed via API.
   - **Tablet (`1024×768`):** `64px` `FloatingIconRail`; pill filters wrap into 2 clean rows; `DataTable` tucks `Resolved At` into row details.
   - **Mobile (`390×844`):** Horizontally scrollable pill tabs; `12px`-rounded `#171721` event cards show `Severity + Rule + Node`, `Message + Fired At`, and `44px` `Mute 1h` / `Inspect Node` pills.
4. **Key Information Displayed**
   - Built-in Rules (7): `node_unreachable` (`node_down == 1`, 30s, critical), `xray_down` (`xray_down == 1`, 30s, critical), `cpu_high` (`cpu_pct > 90`, 120s, warning), `ram_high` (`mem_used_pct > 90`, 120s, warning), `disk_high` (`disk_used_pct > 85`, 120s, warning), `mtls_cert_expiry` (`cert_expiry_days < 14`, 0s, warning), `ip_probe_failed` (`ip_unhealthy == 1`, 60s, critical).
   - Specimen Event: `FIRING · CRITICAL · xray_down · exit-us-03 · value: 1 · "Xray process inactive for 30s" · 17:52:00 UTC`.
   - Specimen Mute: `Rule: cpu_high | Node: exit-us-03 | Mode: duration (1h) | Until 18:55:00 UTC | Reason: "Kernel upgrade" | By: ops-admin`.
5. **Primary & Secondary Actions**
   - **Primary:** `Create Mute` (single icon, opens centered `Dialog` `md` → `POST /api/v1/alerts/mutes` with `preset: 15m|1h|8h|24h|until_resolved|custom`); `New Rule` / `New Custom Rule` (single `<Plus />` icon, opens centered `Dialog` `md` → `POST /api/v1/alerts/rules`).
   - **Secondary:** `Edit Rule` (centered `Dialog` `md` → `PATCH /api/v1/alerts/rules/{id}`), `Delete Custom Rule` (`DELETE /api/v1/alerts/rules/{id}`, `ConfirmDialog`), `Unmute Now` (`DELETE /api/v1/alerts/mutes/{id}`, `ConfirmDialog`), `Details` (read-only right-side **Alert Event Inspector `Drawer`**).
6. **Required Design System Components**
   `SubHeaderStrip`, `Tabs`, `Select` (Radix `z-[60]`), `InsetMiniTile`, `ProportionalBar`, `DataTable` (`TwoLineEntityCell` + inline threshold meter), `StatusBadge` (`Alert`), `ToggleSwitch`, centered `Dialog` (`RuleBuilder`, `Mute`), read-only `SlideOverInspector` (`Alert Event Inspector Drawer`), `CodeBlockViewer` (`#0D0D14`), `WindowLimitSelector`, `ConfirmDialog` (`z-[70]`), `Button`.
7. **Backend Data & Exact API Operations**
   - `GET /api/v1/alerts/events?state=...&source=...&limit=...` → `ListEnvelope[AlertEventDTO]`
   - `GET /api/v1/alerts/rules`, `POST /api/v1/alerts/rules`, `PATCH /api/v1/alerts/rules/{id}`, `DELETE /api/v1/alerts/rules/{id}`
   - `GET /api/v1/alerts/mutes`, `POST /api/v1/alerts/mutes`, `DELETE /api/v1/alerts/mutes/{id}`
   - `GET /api/v1/alerts/webhook/security/status` → `SecurityWebhookStatusDTO`
   - SSE `alert_transition` live prepend/update.
8. **Supported Interaction States**
   - Empty states for 0 firing events (*"All clear — no alerts are currently firing"*), 0 active mutes (`09 §3`); Built-in rule immutable `metric`/`operator` & disabled `Delete` (`409` protection, `09 §8`); `custom` mute max 30d (`2592000s`) validation & requiring `rule_id` or `node_id` (`09 §7`); `503` webhook disabled banner (`09 §6`).
9. **FigCraft Frame Blueprint**
   - **Core Desktop (`1440×900`):** `S11a · Alerts Events & Quick Mute Modal`, `S11b · Alert Rules & Active Mutes`.
   - **Responsive Mobile (`390×844`):** `S11a · Mobile Incident Triage`.

---

## `S12` — IP Health & Rotations (`/ip-lifecycle`)

1. **Purpose & Mental Model**
   Monitor external IPv4/IPv6 reachability across the fleet and execute Waygate's signature **fail-closed 5-step IP rotation state machine** (`planned → gated → cutting_over → verifying → completed`, with persistent `rollback` safety), while separating it cleanly from the One-Click Rotate history/shortcut.
2. **Primary User & Auth Context**
   Authenticated Admin inside `AppShell` (`Operations` section active). Deep-linkable `?tab=checks|rotations&node_id=...`.
3. **Layout & Information Hierarchy**
   - **Desktop (`1440×900`):**
     - **`SubHeaderStrip` & `Tabs`:** Clean top-level header (`IP Health & Rotations` `Display/24` + subtitle — zero 1-level breadcrumb and zero toggleable `Filters (N)` header button), right pill controls: `Run IP Checks` (`Button/Secondary`), sole Primary CTA **`Plan Staged Rotation`** (single `<Plus />` icon, zero leading `+ ` text, opening centered `Dialog` `size="lg"`), and shared `Tabs` (`role="tablist"`): `IP Reachability Checks` | `Staged IP Rotations`.
     - **Tab `checks`:**
       - Reachability Summary Bento Strip (`16px` `#111118`): `ProportionalBar` (`Reachable 92%` `#34D399` · `Failed 8%` `#F87171`) paired with 3 nested `InsetMiniTile`s (`Checks: 100` | `Avg RTT: 18 ms` | `Failing Nodes: 1`).
       - **Always-Visible Inline Filter Strip:** Tokenized custom Radix `Select` `Node` selector (`All Nodes` or specific `node_id`), `Window Size` Radix `Select` (`50` | `100` | `250` | `500`), and `Run Check Now` (`POST /api/v1/ip/checks/run`, zero toolbar `Reset`).
       - `DataTable` (`16px` `#111118` bento container): `Checked At`, **`TwoLineEntityCell`** (`Node` + monospace `IP Address : Port`, e.g., `edge-fra-01` / `192.0.2.10:8443`), `Family` (`ipv4` | `ipv6`), `Status` (`Reachable` | `Failed`), `RTT (ms)` (with inline `4px` latency health bar), `Detail`.
       - Capped-window footer: `Showing up to 100 most recent checks`.
     - **Tab `rotations`:**
       - **Active Rotation Spotlight (`RotationStepper` inside `20px` `#111118` hero bento panel):** Appears when an active or selected rotation exists (synchronized with `TopPillNavBar`'s `ActiveRotationChip`). Displays:
         - Header: `Rotation #14 · exit-us-03`, bound provider pills (`hetzner` + `cloudflare`), and `StatusBadge` (`Verifying` `#9D86FF` on `#211C38`).
         - **5-Step Horizontal Track:** `1. Plan ✓` (`#34D399`) → `2. Gate ✓` → `3. Cutover ✓` → `4. Verify [Active]` (`--accent-cta-gradient` `#5B40DF → #6D4FF2` `#FFFFFF` glowing pill ring) → `5. Complete` (`#626780`).
         - **Old → New IP Delta Panel (`JetBrains Mono` inside calm `#0D0D14` `12px` well with subtle `45°` diagonal `--hatch-pattern-teal` transition highlight on the pending `verifying` target row):** `IPv4: 203.0.113.77 → 203.0.113.105` · `IPv6: 2001:db8:20::77 → 2001:db8:20::105` + DNS/reconcile status chips.
         - **Action Guard Bar:** Contextual primary step pill (`Run Pre-Cutover Gate` / `Execute Cutover` / `Verify New IP & Complete`) + permanently visible **`Rollback Rotation`** `Button/Danger` (`#B91C1C`, `#FFFFFF` label) whenever `state` is `gated | cutting_over | verifying | failed`.
         - Expandable `Plan & Rollback Snapshot` JSON inspector (`#0D0D14`).
       - **Plan Staged Rotation Centered `Dialog` (`size="lg"`, `740px`, `#171721`):** `node_id`, optional `provider_id` / `dns_provider_id`, `allocate_ipv4` / `allocate_ipv6` checkboxes OR manual `new_ipv4` / `new_ipv6` inputs, `domain` (One-Click Rotate also uses a centered `Dialog` `size="md"` with nested `ConfirmDialog` at `z-[70]`).
       - **Rotations History `DataTable`:** Filterable by `node_id` + `Window Size` (`50`/`100`/`200`), columns `ID`, `Node`, `State`, `Old → New IPv4/IPv6`, `Error`, `Updated`, `Inspect`.
   - **Tablet (`1024×768`):** `64px` `FloatingIconRail`; 5-step `RotationStepper` compresses spacing cleanly; IP delta panel stacks above action guard bar.
   - **Mobile (`390×844`):** 5-step track switches to **Vertical 5-Step Timeline** with sticky bottom action bar holding the current stage pill CTA and `Rollback Rotation` danger pill (`>= 44px` tall).
4. **Key Information Displayed**
   - Specimen Check: `2026-11-30 17:50:00 UTC | edge-fra-01 | 192.0.2.10 | ipv4 | :8443 | Reachable | 14 ms | "tcp+tls ok"`.
   - Specimen Rotation: `Rotation #14 | exit-us-03 | State: verifying | Old IPv4: 203.0.113.77 → New IPv4: 203.0.113.105 | Provider: hetzner-eu (#2)`.
5. **Primary & Secondary Actions**
   - **Primary:** `Plan Staged Rotation` (single `<Plus />` icon, opens centered `Dialog` `lg` → `POST /api/v1/ip/rotations/plan`); Advance stage (`gate` → `cutover` [`ConfirmDialog`] → `verify`); `Run IP Checks` (`POST /api/v1/ip/checks/run`).
   - **Secondary:** `Rollback Rotation` (`POST /api/v1/ip/rotations/{id}/rollback`, `ConfirmDialog` detailing restoration of VM IP, DNS records, node row, and cluster reconcile); `One-Click Rotate` (centered `Dialog` `md` with nested `ConfirmDialog` `z-[70]`).
6. **Required Design System Components**
   `SubHeaderStrip`, `Tabs`, `Select` (Radix `z-[60]`), `InsetMiniTile`, `ProportionalBar`, `RotationStepper`, `IPDeltaCompareBox` (`#0D0D14` + `--hatch-pattern-teal`), `RollbackGuardBar`, `DataTable` (`TwoLineEntityCell` + inline RTT health meter), centered `Dialog` (`PlanRotation` `lg`, `OneClickRotate` `md`), `ConfirmDialog` (`z-[70]`), `WindowLimitSelector`, `Button`.
7. **Backend Data & Exact API Operations**
   - `GET /api/v1/ip/checks?node_id=...&limit=...`, `POST /api/v1/ip/checks/run`
   - `GET /api/v1/ip/rotations?node_id=...&limit=...`
   - `POST /api/v1/ip/rotations/plan`, `POST /api/v1/ip/rotations/{id}/gate`, `POST /api/v1/ip/rotations/{id}/cutover`, `POST /api/v1/ip/rotations/{id}/verify`, `POST /api/v1/ip/rotations/{id}/rollback`
   - `GET /api/v1/nodes`, `GET /api/v1/providers` (for form pickers).
8. **Supported Interaction States**
   - Empty states (`0` checks / `0` rotations, `09 §3`); In-flight cutover ring (`09 §2`); `409 conflict` on invalid state transition or busy rotation (`09 §6`); `502 ip_rotation_failed` on `verify` keeping `Rollback Rotation` highlighted (`09 §6`); `TopPillNavBar` `ActiveRotationChip` synchronization (`09 §10`).
9. **FigCraft Frame Blueprint**
   - **Core Desktop (`1440×900`):** `S12 · IP Health & Staged RotationStepper — Desktop`.
   - **Responsive Tablet (`1024×768`):** `S12 · Staged RotationStepper — Tablet`.
   - **State Variant (`1440×900`):** `S12 · Rotation Verifying & 502 Verify Failed with Rollback Guard`.

---

## `S13` — Cloud & DNS Providers (`/providers`)

1. **Purpose & Mental Model**
   Configure encrypted VM/IP and DNS provider integrations (`manual`, `hetzner`, `sprintbox`, `cloudflare`, plus discovered external plugins) from schema-driven catalog descriptors, and perform safe credential rotation without an in-place `PATCH` endpoint.
2. **Primary User & Auth Context**
   Authenticated Admin inside `AppShell` (`Infrastructure` section active).
3. **Layout & Information Hierarchy**
   - **Desktop (`1440×900`):**
     - **Toolbar:** Title `Cloud & DNS Providers`, Category pill filter (`All` | `VM / IP` | `DNS`), Primary CTA `Add Provider` (single `<Plus />` icon, `#5B40DF → #6D4FF2` pill opening centered `Dialog` `size="md"`).
     - **Configured Providers `DataTable` (`16px` `#111118` bento container):** Columns `Name`, `Kind & Source` (`builtin` | `plugin`), `Category` (`vm` | `dns`), `Configured Keys` (key names only, e.g. `api_token`, `zone_id` — zero secret values), `Bound Nodes`, `Updated`, `Actions` (`Rotate Credentials`, `Delete`).
     - **Add Provider Centered `Dialog` (`size="md"`, `560px`, Schema-Driven from `/providers/catalog`, `#171721`):** Category pill tabs (`VM / IP` | `DNS`) → select descriptor bento card (shows `display_name`, `description`, capabilities pills: `Allocate IP`, `Rotate IP`, `Reboot Server`, `Manage DNS`) → dynamically renders `fields[]` (`text`, `password`, `select`, `required`) inside `#0D0D14` `12px` wells.
     - **Rotate Credentials 3-Step Guided Centered `Dialog` (`size="md"`, `560px` — workaround for missing `PATCH /providers/{id}`):**
       - Step 1: Create replacement provider (`POST /api/v1/providers` with pre-filled `kind` and suggested name `cf-main-2026-12`).
       - Step 2: Rebind affected nodes (`PATCH /api/v1/nodes/{id}` for each node referencing old ID, preserving `*_meta`).
       - Step 3: Retire old provider (`DELETE /api/v1/providers/{oldId}`).
   - **Tablet (`1024×768`):** `64px` `FloatingIconRail`; centered Add/Rotate `Dialog`.
   - **Mobile (`390×844`):** `12px`-rounded `#171721` provider cards (`Name + Category + Kind`, `Configured Keys` tags, `44px` `Rotate` / `Delete` pills); responsive centered Add/Rotate `Dialog`.
4. **Key Information Displayed**
   - Specimen Providers:
     - `hetzner-eu` | `hetzner (builtin)` | `VM / IP` | `Keys: api_token, project` | `2 nodes` | `5d ago`
     - `cf-dns-main` | `cloudflare (builtin)` | `DNS` | `Keys: api_token, zone_id` | `3 nodes` | `12d ago`
     - `manual-dc` | `manual (builtin)` | `VM / IP` | `Keys: none` | `1 node` | `30d ago`
5. **Primary & Secondary Actions**
   - **Primary:** `Add Provider` (single `<Plus />` icon, opens centered `Dialog` `md` → `POST /api/v1/providers`).
   - **Secondary:** `Rotate Credentials` (launches 3-step guided centered `Dialog` `md`); `Delete Provider` (`DELETE /api/v1/providers/{id}`, `ConfirmDialog` warning that bound nodes' `ip_provider_id`/`dns_provider_id` will become `Unbound / NULL`).
6. **Required Design System Components**
   `DataTable`, `Button`, `StatusBadge`, `CatalogDescriptorCard`, `DynamicSchemaForm`, centered `Dialog` (`md`, `AddProvider` & `3-step RotateCredentials`), `ConfirmDialog` (`z-[70]`).
7. **Backend Data & Exact API Operations**
   - `GET /api/v1/providers?category=vm|dns` → `ListEnvelope[ProviderDTO]`
   - `GET /api/v1/providers/catalog?category=vm|dns` → `ListEnvelope[ProviderDescriptorDTO]`
   - `GET /api/v1/nodes` → `ListEnvelope[NodeDTO]` (for Bound Nodes count & Step 2 rebinding)
   - `POST /api/v1/providers`, `DELETE /api/v1/providers/{id}`, `PATCH /api/v1/nodes/{id}`.
8. **Supported Interaction States**
   - Empty state (`0` providers, `09 §3`); Partial failure in Step 2 of Rotate Credentials halting Step 3 deletion and offering retry on remaining nodes (`09 §6`); `409` duplicate provider `name` (`09 §7`).
9. **FigCraft Frame Blueprint**
   - **Core Desktop (`1440×900`):** `S13 · Cloud & DNS Providers + Guided Rotate Credentials Dialog`.

---

## `S14` — Audit Log (`/audit`)

1. **Purpose & Mental Model**
   Inspect the immutable control-plane audit trail with server-side filtering (`actor`, `action`, `target_kind`, `target_id`), honest `limit+1` paging, and full JSON `meta` inspection.
2. **Primary User & Auth Context**
   Authenticated Admin inside `AppShell` (`Operations` section active). Deep-linkable `?actor=...&action=...&target_kind=...&target_id=...&limit=100&offset=0`.
3. **Layout & Information Hierarchy**
   - **Desktop (`1440×900`):**
     - **Filter Bento Bar (`16px` `#111118`):** `Actor` input, `Action` input/datalist (`node.rotate_ip`, `chain.update`, `admin.login`, etc.), `Target Kind` input (`node`, `chain`, `subscription`, `admin`), `Target ID` input (`#0D0D14` `12px` wells), `Page Size` (`50` | `100` | `250`), `Apply Filters` (`Primary` pill) & `Clear` (`Ghost` pill).
     - **Audit `DataTable` (`16px` `#111118` bento container, flat `#171721` header, `36–40px` rows):** Columns `Timestamp (UTC)`, `Actor`, `Action`, `Target`, `Metadata Summary`, `Inspect`.
     - **Pagination Footer (`44px`):** `Showing items 1–100 (Page 1)` + `Previous` / `Next` pills powered by `limit + 1` probing (requests `101`, renders `100`, enables `Next` only if `101` items returned).
     - **Meta `SlideOverInspector` (`480px`, `#171721`):** Displays formatted event header + syntax-formatted `meta` JSON (`JetBrains Mono` inside flat `#0D0D14` `12px` well) + deep link to target entity if applicable.
   - **Tablet (`1024×768`):** `64px` `FloatingIconRail`; filter inputs wrap in a `2×2` grid; `SlideOverInspector` overlays at `480px`.
   - **Mobile (`390×844`):** Collapsible filter accordion; `12px`-rounded `#171721` audit cards (`Action + Timestamp`, `Actor → Target`, tap to open `100vw` `meta` JSON sheet).
4. **Key Information Displayed**
   - Specimen Rows:
     - `2026-11-30 17:52:10` | `ops-admin` | `ip_rotation.cutover` | `node:3 (exit-us-03)` | `{"old_ipv4":"203.0.113.77","new_ipv4":"203.0.113.105"}`
     - `2026-11-30 17:40:02` | `ops-admin` | `chain.update` | `chain:1 (eu-relay-exit)` | `{"hops":2,"reconciled_nodes":2}`
     - `2026-11-30 17:15:44` | `ops-admin` | `auth.totp_enable` | `admin:1` | `{}`
5. **Primary & Secondary Actions**
   - **Primary:** Apply server filters; `Previous` / `Next` page; Click row → open `Meta Inspector`.
   - **Secondary:** `Copy Meta JSON`; `Clear Filters`. (Read-only ledger — zero edit/delete actions.)
6. **Required Design System Components**
   `FilterToolbar`, `DataTable`, `LimitPlusOnePager`, `SlideOverInspector`, `CodeBlockViewer` (`#0D0D14`), `Button`.
7. **Backend Data & Exact API Operations**
   - `GET /api/v1/audit?actor=...&action=...&target_kind=...&target_id=...&limit=101&offset=0` → `ListEnvelope[AuditDTO]`.
8. **Supported Interaction States**
   - Loading bento skeleton (`09 §1`); Empty filter match (`0` audit hits with `Clear Filters` CTA, `09 §3`); `limit+1` exact boundary state (`Next` disabled when `<= 100` returned, `09 §11`).
9. **FigCraft Frame Blueprint**
   - **Core Desktop (`1440×900`):** `S14 · Audit Log & Meta Inspector Drawer`.

---

## `S15` — Account Security & Sessions (`/account`)

1. **Purpose & Mental Model**
   Personal security workbench for the currently signed-in admin: change own password, enroll/disable 2FA TOTP with one-time recovery codes, and audit/revoke own active browser sessions.
2. **Primary User & Auth Context**
   Authenticated Admin (personal scope `ac.Admin.ID` only, `System` domain active). Deep-linkable `?tab=security|sessions`.
3. **Layout & Information Hierarchy**
   - **Desktop (`1440×900`):**
     - **Header & Pill Tab Bar:** Title `Account Security`, Username & 2FA `StatusBadge` (`ops-admin · 2FA Enabled`), Pill Tabs (`role="tablist"`): `Password & 2FA` | `Active Sessions`.
     - **Tab `security` (2-column `16px` bento grid, `span 6` + `span 6`):**
       - *Left Bento Panel — Two-Factor Authentication (TOTP):* Shows current state (`Disabled` / `Enabled`). When disabled: `Set Up 2FA` (`Primary` pill) → reveals inline/modal QR SVG (`qr_svg` inside explicit **`#FFFFFF` container with `8px` quiet-zone padding**), copyable base32 `secret` & `otpauth_uri` (`#0D0D14` `12px` well), 6-digit confirmation input, and `Enable 2FA`. When enabled: `Disable 2FA` (`Danger` outline pill opening `ConfirmDialog` requiring `password` + `code`).
       - *Mandatory Blocking `ConfirmDialog` (`20px` radius, `#171721`) after Enable:* **Save Your 8 Recovery Codes** (`REC-01..REC-08` in `JetBrains Mono` inside `#0D0D14` grid) with `Copy All`, `Download waygate-recovery-codes.txt`, and mandatory checkbox *"I have stored these one-time recovery codes in a safe place"* before `Done` enables.
       - *Right Bento Panel — Change Own Password:* `Current Password`, `New Password` (`12..1024` bytes, live strength/length rule hint), `Confirm New Password`, `Current TOTP Code` (shown only when `totp_enabled === true`), warning `InlineAlertBanner` (*"Changing your password revokes all your other active sessions"*), and `Update Password` (`Primary` pill).
     - **Tab `sessions`:**
       - Header + `Revoke All Other Sessions` (`Danger` outline pill, `POST /auth/sessions/revoke-others`).
       - `DataTable` (`16px` `#111118` bento container): `Device / User-Agent`, `Session Status` (`Current Session` `#4FD1C5` / `#8B6EFF` pill vs `Active`), `Created`, `Last Seen`, `Expires At`, `Actions` (`Revoke` hidden/disabled on `current: true`).
   - **Tablet (`1024×768`):** `64px` `FloatingIconRail`; Password and 2FA bento panels stack cleanly (`8-col`).
   - **Mobile (`390×844`):** Single-column bento panels; Sessions render as `12px`-rounded `#171721` cards (`User-Agent`, `Last Seen / Expires`, `44px` `Revoke` pill).
4. **Key Information Displayed**
   - TOTP Setup: `#FFFFFF`-backed `qr_svg` + `secret: JBSWY3DPEHPK3PXPEXAMPLE` + `otpauth://totp/Waygate:ops-admin?...`.
   - Recovery Codes (8 one-time tokens): `A1B2-C3D4`, `E5F6-G7H8`, ...
   - Session Specimen: `Mozilla/5.0 (Macintosh; Intel Mac OS X) | Current Session | Last seen Just now | Expires 2026-12-01 17:57 UTC`.
5. **Primary & Secondary Actions**
   - **Primary:** `Set Up 2FA` / `Enable 2FA` (`POST /auth/totp/setup`, `POST /auth/totp/enable`); `Update Password` (`POST /auth/change-password`); `Revoke All Other Sessions` (`POST /auth/sessions/revoke-others`, `ConfirmDialog`).
   - **Secondary:** `Disable 2FA` (`POST /auth/totp/disable`); `Revoke` single session (`DELETE /auth/sessions/{id}`).
   - **Critical Client Invariant:** `totp/enable`, `totp/disable`, and `change-password` immediately update the in-memory `csrf_token` from the response!
6. **Required Design System Components**
   `TabBar`, `QRCodeFrame` (`#FFFFFF` backed), `RecoveryCodesModal`, `SecretInput`, `PasswordStrengthInput`, `DataTable`, `StatusBadge`, `ConfirmDialog`, `Button`.
7. **Backend Data & Exact API Operations**
   - `GET /api/v1/auth/me`, `POST /api/v1/auth/totp/setup`, `POST /api/v1/auth/totp/enable`, `POST /api/v1/auth/totp/disable`, `POST /api/v1/auth/change-password`
   - `GET /api/v1/auth/sessions`, `POST /api/v1/auth/sessions/revoke-others`, `DELETE /api/v1/auth/sessions/{id}`.
8. **Supported Interaction States**
   - Blocking 8-recovery-codes modal (`09 §9`); `400` weak/short `< 12` byte password (`09 §7`); `401` wrong current password or TOTP (`09 §6`); Current session non-revocable guard (`09 §8, §12`).
9. **FigCraft Frame Blueprint**
   - **Core Desktop (`1440×900`):** `S15 · Account Security & Active Sessions`.
   - **State Variant (`1440×900`):** `S15 · Mandatory 8 Recovery Codes Acknowledgment Modal`.

---

## `S16` — Admin Accounts (`/settings/admins`)

1. **Purpose & Mental Model**
   Manage peer control-plane administrator accounts (flat admin privilege model), create new operators, perform step-up verified password resets, and enforce self-delete / last-admin invariants.
2. **Primary User & Auth Context**
   Authenticated Admin inside `AppShell` (`System` domain active).
3. **Layout & Information Hierarchy**
   - **Desktop (`1440×900`):**
     - **Header:** Detail Breadcrumb `Settings / Admin Accounts`, title `Admin Accounts`, subtitle noting flat operator role & step-up reset policy, CTA `New Admin` (single `<Plus />` icon, `#5B40DF → #6D4FF2` pill opening centered `Dialog` `size="sm"`, `440px`).
     - **Admins `DataTable` (`16px` `#111118` bento container):** Columns `ID`, `Username` (`(You)` `#9D86FF` pill on current admin), `2FA / TOTP`, `Created At`, `Updated At`, `Actions` (`Reset Password`, `Delete`).
     - **Create Admin Centered `Dialog` (`size="sm"`, `440px`, `20px` radius, `#171721`, `z-50`):** `Username` (`2..64` chars `[a-zA-Z0-9._-]`), `Password` (`12..1024` bytes), `Confirm Password`, `Create Admin`.
     - **Step-Up Reset Password Centered `Dialog` (`size="sm"`, `440px`, `20px` radius, `#171721`, `z-50`):** Target header (`Resetting password for sec-admin · Revokes all target sessions`), `New Password` for target, `Confirm Password`, `Your Current Password` (acting admin), `Your TOTP Code` (required if acting admin has 2FA enabled), `Confirm Reset`.
   - **Tablet (`1024×768`):** `64px` `FloatingIconRail`; full `DataTable` fits cleanly.
   - **Mobile (`390×844`):** `12px`-rounded `#171721` admin cards (`Username + 2FA badge`, `Created`, `44px` `Reset Password / Delete` pills).
4. **Key Information Displayed**
   - Specimen Rows:
     - `#1` | `ops-admin (You)` | `2FA Enabled` | `2026-10-01` | `Reset Password` · `Delete [Disabled: Current account]`
     - `#2` | `sec-admin` | `2FA Disabled` | `2026-11-12` | `Reset Password` · `Delete`
5. **Primary & Secondary Actions**
   - **Primary:** `New Admin` (single `<Plus />` icon, opens centered `Dialog` `sm` `440px` → `POST /api/v1/admins`); `Reset Password` (centered `Dialog` `sm` `440px` → `POST /api/v1/admins/{id}/reset-password`).
   - **Secondary:** `Delete Admin` (`DELETE /api/v1/admins/{id}`, `ConfirmDialog` `z-[70]`; disabled with tooltip on own row and when `admins.length === 1`).
6. **Required Design System Components**
   `DataTable`, `StatusBadge`, centered `Dialog` (`sm` `440px`: `CreateAdminDialog`, `StepUpResetPasswordDialog`), `ConfirmDialog` (`z-[70]`), `PasswordStrengthInput`, `FormField`, `Tooltip`, `Button`.
7. **Backend Data & Exact API Operations**
   - `GET /api/v1/admins` → `ListEnvelope[AdminDTO]`
   - `POST /api/v1/admins` (`createAdminRequest`) → `AdminDTO` (`201`)
   - `DELETE /api/v1/admins/{id}`
   - `POST /api/v1/admins/{id}/reset-password` (`resetAdminPasswordRequest`).
8. **Supported Interaction States**
   - Disabled delete button on own row and last remaining admin (`409` guard, `09 §8`); Step-up `401` keeping modal open (`09 §6, §12`); `400` weak password / invalid username (`09 §7`); `409` duplicate admin username (`09 §6`).
9. **FigCraft Frame Blueprint**
   - **Core Desktop (`1440×900`):** `S16 · Admin Accounts — Desktop`.
   - **State Variant (`1440×900`):** `S16 · Step-Up Password Reset Modal & Last-Admin Guard`.

---

## `S17` — System Settings (`/settings`)

1. **Purpose & Mental Model**
   Centralize cluster-wide configuration across 5 domains: subscription URL routing, Xray/Clash/Sing-Box core defaults & templates, public subscription landing page customization with sandboxed live preview, Telegram alerting bot, and atomic SQLite backups.
2. **Primary User & Auth Context**
   Authenticated Admin inside `AppShell` (`System` domain active). Deep-linkable `?tab=general|core|sub-page|telegram|system`.
3. **Layout & Information Hierarchy**
   - **Desktop (`1440×900`):**
     - **Header & Pill Tab Bar:** Title `System Settings`, Pill Tabs (`role="tablist"`): `General & Routing` | `Core & Templates` | `Subscription Page` | `Telegram Bot` | `System & Backup`.
     - **Tab `general` (`16px` `#12151B` bento card):** `profile_title`, `profile_update_hours` (`1..168`), `sub_base_url` (shows amber `InlineAlertBanner` if `sub_base_url_placeholder === true`: *"Subscription base URL uses a placeholder. Set your public HTTPS origin such as https://sub.example.com"*), `sub_prefix` (default `sub`), `Probe Defaults` (`default_probe_node_id` & `default_probe_url` powering 1-click Chain/Gateway probes without a modal selector), `Save General Settings` (`Primary` indigo pill, zero stale `Reset` button).
     - **Tab `core` (`16px` `#12151B` bento card — canonical home for global client export defaults after `/cores` removal):** Configures cluster-wide client transport defaults (`default_fingerprint` via tokenized Radix `Select`, `xhttp_path`, `xhttp_mode`, `x_padding_bytes`) plus 3 optional Go templates for client subscription exports (`clash_template` -> Clash YAML, `singbox_template` -> sing-box JSON, `xray_json_template` -> Xray client JSON, each with live `KiB / 256 KiB` byte budget counter — clearly documented as client export templates rather than per-node server configs), `Save Core Settings`.
     - **Tab `sub-page` (Split Side-by-Side Bento Workspace on Desktop, `span 6` + `span 6`):**
       - *Left (`50%`, `#12151B` `16px` bento):* `title`, `subtitle`, `support_url`, `announcement`, `default_lang` (`en` | `ru`), `default_theme` (`system` | `dark` | `light`), `enabled_apps` checkboxes (`happ`, `v2rayng`, `hiddify`, `streisand`, `shadowrocket`, `clash`), `custom_template_enabled` toggle + `custom_template_html` editor (`<= 256 KiB` flat `#0D0D14` `12px` well, file fallback notice if `using_template_file: true`), pill actions: `Refresh Preview`, `Reset to Defaults`, `Save Page Settings`.
       - *Right (`50%`, `#12151B` `16px` bento):* **Full-Height Sandboxed Live Preview** (`SubPagePreviewPane`, `<iframe sandbox="" srcDoc={html} className="min-h-[560px] flex-1 bg-canvas" />`) filling the vertical card beside the form with viewport pill toggle (`Desktop` | `Mobile 390px`) + returned `csp` policy readout.
     - **Tab `telegram` (`16px` `#111118` bento card):** `enabled` switch, `Bot Token` `SecretInput` (`Configured — leave blank to keep existing` badge when `bot_token_configured === true` + `Clear Stored Token` checkbox), `allowed_chat_ids` pill chip editor, `api_base_url`, pill actions: `Save Telegram Settings`, `Send Test Notification` (`POST /api/v1/notify/test`).
     - **Tab `system` (2-card bento row):** Build & Runtime card (`status`, `version`, `commit`, `web_embedded` from `GET /api/v1/health`) + **Database Snapshot Backup** card (`Download Database Snapshot` `#5B40DF → #6D4FF2` pill → `POST /api/v1/system/backup` streaming `waygate-backup.db` via atomic `VACUUM INTO`).
   - **Tablet (`1024×768`):** `64px` `FloatingIconRail`; `sub-page` preview switches to `Editor | Preview` toggle or stacks cleanly (`8-col`).
   - **Mobile (`390×844`):** Pill tabs scroll horizontally; single-column bento forms; `Download Database Snapshot` & `Send Test Notification` remain full-width `44px` pill actions.
4. **Key Information Displayed**
   - `General`: `profile_title: "Waygate"` | `profile_update_hours: 12` | `sub_base_url: "https://sub.example.com"` | `sub_prefix: "sub"`.
   - `Telegram`: `Enabled · Token Configured · Chats: [-1001234567890]`.
   - `System`: `<health.version> (<health.commit>) · Embedded SPA: <health.web_embedded>`.
5. **Primary & Secondary Actions**
   - **Primary:** `Save` per tab (`PUT /settings/general`, `PUT /settings`, `PUT /settings/subscription-page`, `PUT /settings/telegram`); `Download Database Snapshot` (`POST /api/v1/system/backup`).
   - **Secondary:** `Refresh Preview` (`POST /settings/subscription-page/preview`), `Reset to Defaults` (`POST /settings/subscription-page/reset`, `ConfirmDialog`), `Send Test Notification` (`POST /api/v1/notify/test`).
6. **Required Design System Components**
   `TabBar`, `FormField`, `CodeEditorWithByteMeter` (`#0D0D14`), `SandboxedPreviewPane`, `ChipListInput` (for `allowed_chat_ids`), `InlineAlertBanner`, `ConfirmDialog`, `Button`.
7. **Backend Data & Exact API Operations**
   - `GET/PUT /api/v1/settings/general`, `GET/PUT /api/v1/settings`, `GET/PUT /api/v1/settings/telegram`
   - `GET/PUT /api/v1/settings/subscription-page`, `POST /api/v1/settings/subscription-page/preview`, `POST /api/v1/settings/subscription-page/reset`
   - `POST /api/v1/notify/test`, `POST /api/v1/system/backup`, `GET /api/v1/health`.
8. **Supported Interaction States**
   - `400` custom HTML XSS rejection (`<script>`, `on*=`, `javascript:`, `09 §7`); `413` template `> 1 MiB` (`09 §6`); `503` `/notify/test` when Telegram unconfigured (`09 §6`); Dirty unsaved settings warning (`09 §10`); Backup stream progress & success toast (`09 §9`).
9. **FigCraft Frame Blueprint**
   - **Core Desktop (`1440×960`):** `S17 · System Settings` (`22787`).

---

## `P01` — Public Subscription Portal (`/<sub_prefix>/<sub_token>`) *(Server-Rendered — Outside SPA)*

> **Implementation Scope Boundary:** `P01` is **server-rendered directly by `waygated`** (`internal/sub/handler.go` and `internal/sub/html.go` using Go `html/template` + embedded CSS/JS) on the isolated `sub_listen` server (`127.0.0.1:8091`). **It is NOT part of `web-v2/` SPA routes.** Admin Settings (`S17?tab=sub-page`) previews it via `POST /api/v1/settings/subscription-page/preview` inside `<iframe sandbox="">`.

1. **Purpose & Mental Model**
   Provide VPN end-users with a standalone, zero-admin-overlap public landing page on the isolated `sub_listen` listener (`127.0.0.1:8091`) where they can verify their quota/expiry status, copy their subscription link, scan a `#FFFFFF`-backed QR code, and launch one-tap import deep links for supported client apps.
2. **Primary User & Auth Context**
   Public end-user holding a valid `sub_token` on `sub_listen` (`?format=html`, default for browsers sending `Accept: text/html`). Completely isolated from `admin_listen` (`/api/*` does not exist here; strict CSP `X-Frame-Options: DENY`, `Referrer-Policy: no-referrer`, zero external scripts/fonts/styles).
3. **Layout & Information Hierarchy**
   - **Mobile-First & Desktop-Clean (`390×844` primary, `1280×800` / `1440×900` centered `640px` bento container):**
     - **Header:** Brand `title` + `subtitle` (`SubscriptionPageSettingsDTO`), Theme pill switcher (`System` | `Dark` | `Light`, respecting `default_theme`), Language toggle (`EN` | `RU`, respecting `default_lang`).
     - **Announcement Banner (Conditional):** Displayed when `announcement` is non-empty.
     - **Subscription Status & Quota Bento Card (`20px` radius; in `Dark` mode uses obsidian `#111118` + subtle `--bg-hero-gradient` header accent; respects `Light` mode cleanly when `default_theme` is `light`):**
       - `username / subscription_name` (`alice.ops / laptop-main`), triple-encoded Status Pill (`Active` / `Expired` / `Limited` / `Disabled`).
       - Split-weight Traffic Readout (`31``.4` `GiB / 100.0 GiB used`) + `SegmentedQuotaBar` + Expiry date (`Expires 2027-01-15` or `No expiration`).
     - **Quick Import & Deep Links Section (Active only — omitted when `!is_active`):**
       - Primary `Copy Subscription URL` pill (`#5B40DF → #6D4FF2` in dark mode, `https://sub.example.com/sub/wg_sub_tok_example_01`) + `Show QR Code` toggle (revealing QR inside an explicit `#FFFFFF` container with `8px` quiet-zone padding).
       - 2-column grid (1-column on mobile, `>= 48px` tap targets) of enabled client app pill tiles (`enabled_apps`: `Happ`, `v2rayNG`, `Hiddify`, `Streisand`, `Shadowrocket`, `Clash`) triggering app deep links (`deep_links[]`).
       - Format Links footer (`?format=vless`, `?format=singbox`, `?format=clash`, `?format=xray`, `?format=xray-json`).
     - **Support Footer:** `Contact Support` link (`support_url`, if configured).
   - **Tablet (`1024×768`) & Desktop (`1280×800` / `1440×900`):** Centered `640px` bento card layout with 2-column app deep-link grid.
   - **Mobile (`390×844`):** Full-width `12px`-margin stacked cards, `48px` tap-friendly deep-link pills (`>= 44×44px`).
4. **Key Information Displayed**
   - Active Specimen: `Waygate VPN` | `alice.ops · laptop-main` | `Active` | `31.4 / 100.0 GiB` | `Expires 2027-01-15` | Apps: `Happ`, `v2rayNG`, `Hiddify`, `Streisand`, `Shadowrocket`, `Clash`.
   - Inactive Specimen: `Status: Expired` (or `Limited` / `Disabled`) + clear message (`Your subscription is no longer active. Contact support to renew.`) — zero `subscription_url`, `deep_links`, or `endpoints` rendered.
5. **Primary & Secondary Actions**
   - **Primary (when active):** Tap client app deep link; `Copy Subscription URL`.
   - **Secondary:** Toggle QR code; Copy format URL (`Clash`, `Sing-Box`, `VLESS`, `Xray`); `Contact Support` external link.
6. **Required Design System Components**
   Isolated standalone server-rendered/CSP-compliant components: `ConsumerPortalCard`, `ConsumerSegmentedQuotaBar`, `AppDeepLinkTile`, `ConsumerQRModal` (`#FFFFFF` backed), `ConsumerStatusBanner`. (Shares zero JS/CSS bundle with `S01`–`S17`.)
7. **Backend Data & Exact API Operations**
   - `GET /<sub_prefix>/<sub_token>?format=html` (or `?format=json` → `sub.JSONPayload` for custom template/status inspection).
   - `GET /<sub_prefix>/<sub_token>?format=vless|singbox|clash|xray|xray-json` (client import targets).
8. **Supported Interaction States**
   - Active state (`is_active: true`, `09 §12`); Inactive `200` status-only state (`expired`/`limited`/`disabled`, zero endpoints exposed, `09 §8, §12`); `422` `singbox` incompatible transport notice (`09 §6`); `429` rate limit (`60/min`, `09 §6`); `404` unknown token.
9. **FigCraft Frame Blueprint**
   - **Core Desktop (`1280×800`):** `P01 · Public Subscription Portal — Desktop (Obsidian Dark Specimen)`.
   - **Responsive Mobile (`390×844`):** `P01 · Public Subscription Portal — Mobile`.
   - **State Variant (`1280×800`):** `P01 · Inactive Subscription Status (Expired / Limited)`.
