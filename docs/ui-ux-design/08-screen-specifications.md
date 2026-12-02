# 08 — Screen Specifications

**Design Direction:** Direction D — Dark Obsidian Bento (`64px` floating `FloatingIconRail` capsule as sole primary section navigation with `20px` radius & toggleable `220px` flyout; `60px` sticky `TopPillNavBar` with compact `waygate` mark, active section/context pill, `Search ⌘K`, `ActiveRotationChip`, interactive `LiveStatusPill`, `LangSwitcher` (`EN | RU`), `Notifications` Bell with dynamic `<active_alerts_count>` badge opening `Notifications Center`, and `Admin` chip; `#07070A` canvas; `#111118`–`#171721` bento panels; `#0D0D14` flat input/diff wells; strict `0/8/12/16/20/9999px` radii; `Space Grotesk` headings + `Quicksand` UI & subtitles + `JetBrains Mono` data)  
**Localization:** Bilingual **EN / RU** via `I18nProvider` and `LangSwitcher` (examples below shown in English).  
**Synthetic Specimen Policy:** All specimen values use RFC 5737 (`192.0.2.0/24`, `198.51.100.0/24`, `203.0.113.0/24`), RFC 3849 (`2001:db8::/32`), ULA (`fd00:db8::/48`), RFC 1918 (`10.250.0.0/24`), and `example.com` only.

---

## 0. Global Authenticated Shell & FigCraft Frame Inventory

### 0.1 Global Authenticated Shell (`S03`–`S17` Shared Frame & `Notifications Center`)
- **Desktop (`1440×900`, `>= 1280px`):**
  - **`FloatingIconRail` (`64px` floating capsule, `12px` outer inset, `20px` radius, `--bg-rail` `#0E0E15`, `1px solid rgba(255,255,255,0.08)` — Sole Primary Section Navigation):**
    - Top slot: Expand/collapse toggle opening a `220px` overlay label flyout drawer (`aria-expanded`).
    - Grouped `40×40px` pill icon buttons (`9999px` radius, `20×20` vector icons, hover/focus tooltips, `aria-current="page"`) matching the **6 top-level sections** in `04-information-architecture.md`:
      1. *Overview:* `Overview` (`S03`, `/`)
      2. *Infrastructure:* `Nodes` (`S04`/`S05`, `/nodes`), `Cores & Templates` (`S04b`, `/cores`), `Gateways` (`S07`, `/gateways`), `Providers` (`S13`, `/providers`)
      3. *Chains:* `Chains` (`S06`/`S06b`, `/chains`)
      4. *Users:* `Users & Subscriptions` (`S08`/`S10`, `/users`, with `/subscriptions` filtered/direct deep-link)
      5. *Operations:* `Alerts` (`S11`, `/alerts`, live numeric dot when `active_alerts_count > 0`), `IP Lifecycle` (`S12`, `/ip-lifecycle`), `Audit Log` (`S14`, `/audit`)
      6. *System (bottom-anchored):* `System Settings` (`S17`, `/settings`), `Admin Accounts` (`S16`, `/settings/admins`), `Account Security` (`S15`, `/account`)
    - Active route capsule uses `--btn-primary-bg` (`#5B40DF → #6D4FF2`) with `#FFFFFF` icon (`5.18:1–6.47:1` WCAG AA) and `--shadow-glow-cta`.
  - **`TopPillNavBar` (`60px` sticky height, `--bg-rail` `#0E0E15`):**
    - **Left Slot:** Compact `waygate` horizontal lockup (`W-Ribbon` Brand Mark + `Space Grotesk` `waygate` wordmark) + **Active Section / Context Pill** (`--bg-pill-active-gradient` `#1E1938 → #27204A` + `1px solid rgba(157,134,255,0.35)` rim + `#F8FAFC` text).
    - **Right Quick-Action Cluster (`8px` gap):**
      - **`Search ⌘K` Pill Trigger:** Recessed `#0D0D14` pill trigger (`9999px`) with `⌘K` keycap shortcut for quick navigation across nodes, chains, users, and alerts.
      - **`ActiveRotationChip`** *(conditional)*: Pill indicator rendered whenever an `ip_rotation` is non-terminal (`gated`, `cutting_over`, `verifying`, `rolling_back`), linking directly to `/ip-lifecycle?tab=rotations`.
      - **`LiveStatusPill` (`SSE Live / Pause`):** Interactive pill toggle (`aria-pressed`) showing `Live` (`#34D399` dot + last `metric_tick` time), `Paused`, `Reconnecting…` (`#FBBF24`), or `Polling Fallback` (`#A0A4B8` + `Reconnect` trigger on `503` 64-client cap). Global `useSyncWarningToast` surfaces `X-Waygate-Sync-Warning` headers as a persistent warning toast (`id: "sync-warning"`).
      - **`LangSwitcher` (`EN | RU`):** Segmented toggle persisted in `localStorage` (`waygate.lang`), updating `I18nProvider` and `document.documentElement.lang`.
      - **Notifications Circular Trigger (`40×40px`, `9999px`, `overflow: visible`):** Bell icon + dynamic `<active_alerts_count>` badge (rendered only when `> 0`, `#F87171` on `#311B22`) toggling **`Notifications Center`**.
      - **Admin Profile Chip (`40px` height, `9999px`):** Avatar badge + `admin.username` + `2FA On/Off` status dot opening menu (`Account Security`, `Admin Accounts`, `Sign Out`), with visible `2px solid #9D86FF` `:focus-visible` ring on every menu item.
  - **`Notifications Center` Popover / Drawer (`TopPillNavBar` Bell Trigger):**
    - **Desktop/Tablet:** `380px–420px` floating popover (`16px` radius, `--bg-elevated` `#171721`, `Escape` + outside-click close + focus restoration).
    - **Mobile (`390×844`):** Modal bottom sheet (`100vw`, `16px` top radius, `aria-modal="true"`, focus trap, `>= 44×44px` tap targets).
    - **Content:** Header (`Notifications` + `<N> Active` pill when `N > 0` + `LiveStatusPill` + `Btn/Close` + shared `SegmentedControl` `All | Firing | System`), backend-grounded cards (`alert_events` / `alert_transition` SSE + `ip_rotations` / `node_status`), footer (`View all in Alerts ↗` → `S11` + `Notification Settings` → `S17?tab=telegram`), and empty state (`"All clear · No active alerts"`).
  - **Main Workspace Canvas (`flex: 1`, `max-width: 1600px`, `24px` outer padding, `16px`–`20px` bento card gap, asymmetric 12-column grid, `scroll-padding-top: 76px`).**
  - **Contextual `Drawer` (`SlideOverInspector`, `480px` default / `560px` wide) & Centered `Dialog`:** Shared primitives in `src/common/ui/` enforcing `aria-modal="true"` and focus trap.
- **Tablet (`1024×768`, `768px–1279px`):** Same `64px` `FloatingIconRail` capsule + `60px` `TopPillNavBar` + `20px` outer padding + `8-col` bento grid (`16px` gap); `Drawer` opens at `480px` overlay (`max-width: calc(100vw - 80px)`).
- **Mobile (`390×844`, `< 768px`):** `56px` compact top bar (`Menu` drawer button + concise screen title + SSE dot + `Notifications` Bell + Admin button) + `280px` slide-over nav drawer (6 sections + `LangSwitcher` + `LiveStatusPill`) + consistent 5-item quick-triage bottom bar (`Overview`, `Nodes`, `Chains`, `Alerts`, `More` for `Users`/`Settings`) with `>= 44×44px` tap targets; `1-col` bento stack (`12px` outer padding, `12px` gap); compact 2–3 line summary cards for tables (`Name + Core + Status`), full-width search (`w-full sm:w-56`); `Drawer` expands to `100vw` sheet.

### 0.2 FigCraft Artboards vs. Shared-Kit Composed Screens
- **FigCraft Doc 1 Artboards (see `README.md` for live frame IDs):**
  - *Desktop (`1440×900`–`1140`, `1280×800` for `P01`):* `S00`, `S01`, `S02`, `S03`, `S03b` (`Notifications Center`), `S04b` (`Cores & Templates`), `S05` (Xray Core Form), `S05b` (Overview Telemetry), `S05c` (HAProxy Core Form), `S06`, `S06b` (`Create Chain`), `S08/S10`, `S11`, `S12`, `S17` (`System Settings`), and `P01` *(server-rendered reference — excluded from `web-v2/` SPA routes)*.
  - *Tablet (`1024×768`):* `S05`, `S06`.
  - *Mobile (`390×844`):* `S03`, `S04` (compact summary cards), `S06`, `S08/S10`.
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
     1. **`SubHeaderStrip`:** Left: Breadcrumb `Overview > Cluster Overview` (`Meta/12`), title `Cluster Overview` (`Display/24` `Space Grotesk`), and concise subtitle (`Body/14` `Quicksand`). Right pill controls (`8px` gap): `Run IP Checks` (`Button/Secondary`) and **`+ Add Node`** (sole `Button/Primary` CTA). Omit non-functional `Filters` on Overview.
     2. **Bento Row 1 — 4-Card Decoupled `KPICard` Strip (`4 × span 3`, `16px` radius, flat `#111118`):**
        - **Card 1 (`span 3`) — `Active Nodes` (`↗` → `/nodes`):** Split-weight `<online> / <enabled>` + truthful 3-row breakdown (`Healthy`, **`Needs Attention`**, `Disabled`). Any enabled node with `!xray_up || last_error !== "" || apply_error` increments **`Needs Attention`** and flips the card/attention badge into warning/critical state (suppressing any `"All clear"` / `"All monitored services operating normally"` copy).
        - **Card 2 (`span 3`) — `Cluster Throughput` (`↗` → `/nodes`):** Aggregate cluster `RX + TX` from `MetricsSummaryResponse` + `RX` / `TX` breakdown rows. No unanchored percentage deltas and no fabricated `15m/1h/24h avg` rows.
        - **Card 3 (`span 3`) — `Active Subscriptions` (`↗` → `/subscriptions`):** Split-weight `<active_subscriptions> / <total_subscriptions>` + breakdown (`Active Users`, `Limited`, `Expired`).
        - **Card 4 (`span 3`) — `Alerts` (`↗` → `/alerts?tab=events`):** Dynamic `<active_alerts_count> Firing` + breakdown (`Critical`, `Warning`, `Recently Resolved`).
        - *Decoupling Rule:* Clicking cluster KPI cards navigates to their domain view — they do **not** secretly rebind the single-node telemetry chart below.
     3. **Bento Row 2 (`span 8 + span 4`, `20px` / `16px` radii):**
        - **Left (`span 8`) — Unified Single-Node `TelemetryChart` (`#111118`, `20px` radius, `↗` → `/nodes/:selectedId?tab=overview`):**
          - Header: `Node Telemetry` (`Heading/16` `Space Grotesk`), explicit **Node Selector** dropdown (defaults to first healthy node), metric `Tabs` (`CPU % | Net Throughput | Active Users | RAM`), and **top-right `SegmentedControl` range switcher (`1h | 6h | 24h | 7d`)**.
          - Smooth SVG area chart with honest **`Window Avg`** horizontal dashed reference line computed strictly from the returned window points (never `"24h Baseline"`), non-colliding X-axis timestamps (`HH:mm` on `1h`/`6h`, `MM-DD HH:mm` on `24h`/`7d`), and floating `#171721` tooltip comparing point value vs. `Window Avg`.
        - **Right (`span 4`) — Fleet Core Split (`RingGauge`, `#111118`, `16px` radius, `↗` → `/nodes`):**
          - SVG donut/ring counting **managed nodes only** (`Xray + HAProxy` — never adding external Gateways to the node fleet total), centered split-weight `<N> Nodes`, `ProportionalBar` strips (`Xray` / `HAProxy`), and nested `InsetMiniTile`s (`In Sync` | `Drifted / Error`).
     4. **Bento Row 3 (`5 + 4 + 3` Split, `16px` radii):**
        - **Left (`span 5`) — `Live Fleet` Bento List (`#111118`, `16px` radius, `↗` → `/nodes`):**
          - `12px`-rounded `#171721` rows using `TwoLineEntityCell` (node name + RFC 5737 IP/`wg0`), `Core` badge (`xray` / `haproxy`), `CPU %` / `RAM` / `Net`, `Sync` + `Status` badges, and consistent row action buttons (`Sync` `Secondary`, `Restart` `Secondary` or overflow, `↗` `BentoDrillButton` inline on the same row — never mixing unbordered text next to bordered buttons, and no unlabeled decorative `Xray Uptime` dot strip).
          - **Error Reason Banner (C1 Fix):** Any node with `last_error !== ""` or `apply_error` displays a high-contrast crimson inline banner directly inside its fleet row showing the verbatim error string (e.g., `agent health timed out`).
        - **Center (`span 4`) — `Recent Alert Transitions` (`#111118`, `16px` radius, `↗` → `/alerts?tab=events`):**
          - Fetches `GET /api/v1/alerts/events?limit=15` **without** `state=firing` so both firing and **recently resolved** alerts are visible (C4 Fix). Shows firing alerts first (with `Mute 1h` quick action) and recently resolved alerts below so incident history stays visible instead of an empty `"All clear"` box.
        - **Right (`span 3`) — `Recent Audit Activity` (`RecentAuditCard`, `#111118`, `16px` radius, `↗` → `/audit`):**
          - Fetches `GET /api/v1/audit?limit=5`, rendering the 5 most recent operator actions (actor, color-coded action pill, `target_kind:target_id`, relative timestamp).
   - **Tablet (`1024×768`):** `64px` `FloatingIconRail` + `60px` `TopPillNavBar` + `8-col` bento grid (`2×2` KPI strip → `span 8` `TelemetryChart` → `span 4` `RingGauge` + `span 4` `Recent Audit Activity` → `span 8` `Live Fleet` → `span 8` `Recent Alert Transitions`).
   - **Mobile (`390×844`):** `56px` compact top bar + `280px` nav drawer + 5-item quick-triage bar (`Overview`, `Nodes`, `Chains`, `Alerts`, `More`); `+ Add Node` stays cleanly positioned in the header row (never pushed under filters); `1-col` bento stack (`KPICard`s → `TelemetryChart` → `Live Fleet` compact 2–3 line summary cards with inline `↗` and verbatim `last_error` banner → `Recent Alert Transitions` → `Recent Audit Activity` → `RingGauge`), all interactive controls `>= 44×44px`.
4. **Key Information Displayed**
   - Fleet KPIs from `MetricsSummaryResponse` + `NodeDTO[]` (`total_users`, `active_users`, `total_subscriptions`, `active_subscriptions`, `active_alerts_count`, `needs_attention_count`).
   - Synthetic Specimen Node Rows (`TwoLineEntityCell`):
     - `edge-eu-01` (`192.0.2.10 · wg0 10.250.0.10`) | `haproxy` | `In Sync` | `Up`
     - `core-de-02` (`198.51.100.42 · wg0 10.250.0.11`) | `xray` | `In Sync` | `Up`
     - `exit-us-03` (`203.0.113.77 · wg0 10.250.0.12`) | `xray` | `Apply Error` | `Degraded` — Error banner: `agent health timed out`
   - Specimen Alerts: Firing + recently resolved transitions from `/api/v1/alerts/events?limit=15`.
   - Specimen Audit: Latest 5 entries from `/api/v1/audit?limit=5`.
5. **Primary & Secondary Actions**
   - **Primary:** `+ Add Node` → opens Node Onboarding `Drawer` (`S04`).
   - **Secondary:** `Run IP Checks` (`POST /api/v1/ip/checks/run`); `↗` `BentoDrillButton` / row navigation; `Mute 1h` (`POST /api/v1/alerts/mutes`); row `Sync` (`POST /nodes/{id}/sync`) and `Restart` (`POST /nodes/{id}/restart`, `ConfirmDialog`); switch `TelemetryChart` node, metric tab, or range (`1h`–`7d`).
6. **Required Design System Components**
   `AppShell`, `NotificationsCenter`, `SubHeaderStrip`, `KPICard`, `BentoDrillButton` (`↗`), `InsetMiniTile`, `ProportionalBar`, unified `TelemetryChart`, `RingGauge`, `RecentAuditCard`, `DataTable`, `StatusBadge`, `Button` (`Primary`, `Secondary`, `Ghost`, `IconOnly`), `ConfirmDialog`, `LiveStatusPill`, `LangSwitcher`.
7. **Backend Data & Exact API Operations**
   - `GET /api/v1/metrics/summary` → `MetricsSummaryResponse`
   - `GET /api/v1/nodes` → `ListEnvelope[NodeDTO]`
   - `GET /api/v1/metrics/timeseries?node_id={id}&range=1h|6h|24h|7d` → `MetricsTimeseriesResponse`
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
   Authenticated Admin inside `AppShell` (`Infrastructure` section active in `FloatingIconRail` and `TopPillNavBar` context pill).
3. **Layout & Information Hierarchy**
   - **Desktop (`1440×900`):**
     - **`SubHeaderStrip` & `InfraSubContext`:** Row 1 aligns Breadcrumb (`Infrastructure > Nodes`) on the left with `InfraSubContext` (**`Nodes | Cores & Templates | Gateways | Providers`**) on the right; Row 2 presents `Nodes` (`Display/24` `Space Grotesk`), `SegmentedControl` filter (`All` | `Enabled` | `Disabled` mapped to `?enabled=`), responsive search input (`w-full sm:w-56`, `#0D0D14`), and sole Primary CTA **`+ Add Node`**.
     - **Inventory `DataTable` (`16px` `#111118` bento container):** Columns `Node Name & Domain`, `Core`, `Agent (mTLS)`, `Public IPv4 / IPv6`, `Transport / Ports`, `Providers`, `State & Sync`, `Actions`. Nodes with `last_error` display an error indicator and tooltip/sub-line.
     - **Onboarding `Drawer` (`520px` right drawer on `+ Add Node`):**
       - Section 1: Core Driver & Identity (`core_type` selector from `/api/v1/cores`: `xray` or `haproxy`; `name`, `agent_addr`, `wg_ip`, `enabled`).
       - Section 2: Public Addressing (`public_ipv4`, `public_ipv6`, `publish_ipv6`, `public_domain`, `host_label_base`).
       - Section 3 (Xray only): REALITY & Ports (`direct_port: 8443`, `transit_port: 8444`, `cover_tls_port: 9443`, `exit_sni_mux`, `reality_mode: self_steal|external`, `reality_sni`, `reality_dest`, `client_transport: xhttp|vision` with info note for `ws/grpc/httpupgrade` via `S05?tab=config`, `transit_transport: xhttp|vision`, plus **Generate REALITY Keypair** `Secondary` CTA calling `POST /nodes/reality-keygen`).
       - Section 4: Provider Binding (`ip_provider_id`, `ip_provider_meta`, `dns_provider_id`, `dns_provider_meta`).
   - **Tablet (`1024×768`):** `64px` `FloatingIconRail`; horizontal scroll inside table frame with sticky `Node Name` and pinned `Actions` column; `480px` onboarding `Drawer`.
   - **Mobile (`390×844`):** Full-width search (`w-full`) + `>= 44px` filter pills; **compact 2–3 line summary cards** (`Name + Core + Status` on line 1, `Public IPv4 : Port` on line 2, optional error sub-line, tap card to open `/nodes/:id`, plus compact `>= 44px` `Sync` / overflow menu — never 6-row `label:value` dumps); `+ Add Node` opens `100vw` sheet.
4. **Key Information Displayed**
   - Specimen rows:
     - `edge-fra-01` (`fra01.example.com`) | `Xray (VLESS)` (`managed`) | `https://10.250.0.11:9223` | `192.0.2.10` / `2001:db8:10::10` | `xhttp · :8443 / :8444` | `Hetzner + Cloudflare` | `Enabled · Up`
     - `relay-nl-02` (`nl02.example.com`) | `HAProxy` (`template`) | `https://10.250.0.12:9223` | `198.51.100.42` | `TCP/SNI · :443` | `Manual` | `Enabled · Up`
     - `spare-jp-04` (`jp04.example.com`) | `Xray (VLESS)` (`managed`) | `https://10.250.0.14:9223` | `203.0.113.90` | `vision · :8443` | `Unbound` | `Disabled`
   - Keypair specimen in Onboarding Drawer: `reality_public_key: "X25519_PUB_KEY_EXAMPLE_BASE64"`, `reality_short_id: "a1b2c3d4e5f67890"`, `reality_private_key: "[Generated · Write-Only]"`.
5. **Primary & Secondary Actions**
   - **Primary:** `+ Add Node` (`POST /api/v1/nodes`); Click row/card → `/nodes/:id` (`S05`).
   - **Secondary:** `Generate Keypair` (`POST /api/v1/nodes/reality-keygen`); Row menu: `Sync` (`POST /nodes/{id}/sync`), `Restart` (`POST /nodes/{id}/restart`, `ConfirmDialog`), `Enable/Disable` (`PATCH /nodes/{id}`), `Delete` (`DELETE /nodes/{id}`, `ConfirmDialog` warning about chain references).
6. **Required Design System Components**
   `SubHeaderStrip`, `InfraSubContext`, `DataTable` (with mobile compact summary card slot), `Button`, `StatusBadge` (`Node`, `Sync`, `Core`), `Drawer`, `FormField`, `TextInput`, `Select`, `SecretInput`, `KeyValueMetaEditor`, `ConfirmDialog`.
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
   - **Responsive Mobile (`390×844`):** `S04 · Nodes (Mobile 390×844)` (`22985`, Page `4131`).

---

## `S04b` — Cores & Templates (`/cores`)

1. **Purpose & Mental Model**
   Provide a dedicated Infrastructure catalog of registered proxy core drivers (`xray`, `haproxy`), their runtime capabilities, which nodes run each driver/mode and whether they are in sync, and the cluster's global client template defaults (`clash`, `singbox`, `xray_json`) with direct links into per-node config workbenches (`S05?tab=config`) and template editing (`S17?tab=core`).
2. **Primary User & Auth Context**
   Authenticated Admin inside `AppShell` (`Infrastructure` section active; `InfraSubContext` active on `Cores & Templates`).
3. **Layout & Information Hierarchy**
   - **Desktop (`1440×900`):**
     - **`SubHeaderStrip` & `InfraSubContext`:** Breadcrumb `Infrastructure > Cores & Templates`, `InfraSubContext` (`Nodes | Cores & Templates | Gateways | Providers`), title `Cores & Templates` (`Display/24` `Space Grotesk`), concise subtitle (`Body/14` `Quicksand`), secondary action `Edit Global Templates` (links to `/settings?tab=core`).
     - **Row 1 — `CoreDriverCard` Grid (`2 × span 6`, `16px` `#111118` bento cards):**
       - One card per driver returned by `GET /api/v1/cores` (`Xray (VLESS)` and `HAProxy`).
       - Displays driver icon (`Icon/CoreXray` / `Icon/CoreHaproxy`), `config_format` / `template_format` pills, capability pills (`Client Termination`, `L4 Passthrough`, `Live User Sync`, `Traffic Stats`, `Graceful Reload`, `Template / Raw Mode`), bound node count, and quick-jump chips to bound nodes (`/nodes/:id?tab=config`).
     - **Row 2 — `NodeCoreMatrixCard` (`span 8`, `16px` `#111118` `DataTable`):**
       - Columns: `Node` (`TwoLineEntityCell`), `Core Driver` (`StatusBadge`), `Config Mode` (`managed` | `template` | `raw`), `Sync Status` (`In Sync` | `Drifted` | `Apply Error` | `Unknown`), `Actions` (`Configure` `Secondary` → `/nodes/:id?tab=config`).
     - **Row 3 / Side (`span 4`, `16px` `#111118`) — `CoreTemplatesSummaryCard`:**
       - Summarizes `CoreSettingsDTO` defaults (`default_fingerprint`, `xhttp_path`, `xhttp_mode`, `x_padding_bytes`) and template status (`clash_template`, `singbox_template`, `xray_json_template` — `Custom (<N> KiB)` vs `Built-in Default`) with link to `S17?tab=core`.
   - **Tablet (`1024×768`):** `2-col` driver cards above stacked `NodeCoreMatrixCard` and `CoreTemplatesSummaryCard`.
   - **Mobile (`390×844`):** `1-col` stack; matrix rows render as compact summary cards (`Name + Core + Mode + Sync`) with `>= 44px` `Configure` tap target.
4. **Key Information Displayed**
   - Driver specs from `GET /api/v1/cores` (`xray`, `haproxy` capabilities & formats).
   - Node × Core × Mode × Sync Status matrix derived from `GET /api/v1/nodes` + `GET /api/v1/metrics/summary`.
   - Global defaults & template byte usage from `GET /api/v1/settings`.
5. **Primary & Secondary Actions**
   - **Secondary / Navigation:** `Configure` on any node row → `/nodes/:id?tab=config` (`S05`); `Edit Global Templates` → `/settings?tab=core` (`S17`).
6. **Required Design System Components**
   `SubHeaderStrip`, `InfraSubContext`, `CoreDriverCard`, `DataTable`, `StatusBadge` (`Core`, `Sync`), `InsetMiniTile`, `Button` (`Secondary`), `BentoDrillButton` (`↗`).
7. **Backend Data & Exact API Operations**
   - `GET /api/v1/cores` → `ListEnvelope[CoreSpecDTO]`
   - `GET /api/v1/nodes` → `ListEnvelope[NodeDTO]`
   - `GET /api/v1/settings` → `CoreSettingsDTO`.
8. **Supported Interaction States**
   - Loading skeleton; `0` nodes bound to a driver (`"No nodes currently using HAProxy"`); error banner with `Retry`.
9. **FigCraft Frame Blueprint**
   - **Core Desktop (`1440×900`):** `S04b · Cores & Templates — Desktop` (Page `2262`).

---

## `S05` — Node Detail & Telemetry (`/nodes/:id`)

1. **Purpose & Mental Model**
   Unified single-node engineering workbench combining honest `TelemetryChart` series, mTLS certificate health, host OS diagnostics, specialized Xray/HAProxy `NodeCoreForm` + JSON editor (`Format JSON`) + `CodeDiffWorkbench` (`managed`/`template`/`raw`), referencing chains, and IP health/quick rotation.
2. **Primary User & Auth Context**
   Authenticated Admin inside `AppShell` (`Infrastructure` section active). Deep-linkable tabs: `?tab=overview|host|config|chains|ip`.
3. **Layout & Information Hierarchy**
   - **Desktop (`1440×900`):**
     - **Persistent Node `SubHeaderStrip` & `InfraSubContext` (`16px` radius `#111118`):**
       - *Row 1:* Left Breadcrumb (`Infrastructure > Nodes / core-de-02`) separated by `>= 16px` from `InfraSubContext` (`Nodes | Cores & Templates | Gateways | Providers`).
       - *Row 2:* Left: Node `H1` (`Space Grotesk` `Display/24`), Core & Mode pills (`Xray (VLESS)` · `managed`), Public IPv4 (`JetBrains Mono`), and triple-encoded `StatusBadge`. Right: aligned pill actions (**`Sync (60s)` `Secondary`**, `Restart Core` `Secondary`, `Reboot VM` `Secondary`, `Delete` `Danger` outline). `Sync` is a routine operation and never uses `Primary` gradient; `Save & Apply` inside Config Workbench is the sole `Primary` CTA when editing config.
     - **Shared `Tabs` (`role="tablist"`):** `Overview` | `Host Diagnostics` | `Core & Config` | `Referencing Chains` | `IP & Providers`.
     - **Tab `overview`:**
       - Top 3-card `16px` bento grid (`span 4` each, with `↗`): `Core & Sync Status` (`↗` → `?tab=config`, nested `InsetMiniTile`s + verbatim `last_error` banner if present), `mTLS Agent Certificate` (`↗` → `?tab=host`, `days_left` warning `< 14d`), `Bound Providers` (`↗` → `?tab=ip`).
       - **Unified `TelemetryChart` Cards (`span 6` each):** Every chart card places its **`SegmentedControl` range switcher (`1h | 6h | 24h | 7d`) in the top-right header**, plots an honest **`Window Avg`** reference line (never `"24h avg"` or `"24h Baseline"`), and formats `24h`/`7d` X-axis ticks with date+time (`MM-DD HH:mm`):
         - `CPU & Memory (%)` (compatible `%` scale)
         - `Network Throughput (RX / TX Mbps)` (`net_rx_bps` / `net_tx_bps`)
         - `Disk Utilization (%)` (disk metrics **only** — never network `rx`/`tx`)
         - `Active Users` and `Load1` rendered on **separate cards or separate Y-axes** (never combining incompatible units on one shared axis).
     - **Tab `host`:** Live `hostinfo` banner (`Fetched live via mTLS :9223` + `Refresh Host Info` `Secondary`) → OS/Kernel/Arch/Uptime/TCP Congestion (`bbr`) strip, CPU/RAM/Swap meters, Disk Mounts `DataTable`, Network Interfaces `DataTable` (`eth0`, `wg0`), Active Socket Counters (`TCP`, `UDP`, `TIME_WAIT`, `Total`).
     - **Tab `config` (Specialized `NodeCoreForm` + `NodeCoreJsonEditor` + `CodeDiffWorkbench` — flat `#0D0D14` monospace panes):**
       - `48px` Header Bar (`#171721`): `core_type` (`xray` | `haproxy`), `config_mode` (`SegmentedControl`: `managed` | `template` | `raw`), `StatusBadge` (`In Sync` vs `Drifted` vs `Apply Error`), truncated SHA hashes (`Rendered` vs `Deployed`), `Reveal Secrets` lock toggle (`reveal_secrets=false|true`), `Copy`, `Reset to Managed` (`Ghost`/`Secondary`).
       - **Single Top-Level Switcher (`Tabs`: `Form | JSON | Diff` — no nested duplicate tab bar):**
         - **`Form` (`NodeCoreForm` + optional read-only rendered preview):**
           - *Xray specialized sections:* **Transport** (`client_transport` incl. `xhttp`/`vision`/`ws`/`grpc`/`httpupgrade`, `transit_transport`, `client_fingerprint` with Chrome warning banner, `spider_x`, `xhttp_path`, `xhttp_mode`, `x_padding_bytes`, conditional WS/gRPC/HTTPUpgrade fields), **REALITY** (inline **`Generate REALITY Keypair`** calling `POST /api/v1/nodes/reality-keygen` + one-click **Apply keys to node**, `reality_mode`, `reality_sni`, `reality_dest`, `short_ids`, ports, `exit_sni_mux`), **Keepalive** (`xmux.*`, `sockopt.*`), **Routing & Sniffing** (`domain_strategy`, `sniffing.enabled`, `block_private_ips`, `dest_override` chips `http|tls|quic`, `route_only`).
           - *HAProxy specialized sections (shown on `haproxy` nodes):* **Frontends** (`bind_ipv4`/`bind_ipv6` with mutual-off warning, `default_listen_port`), **Routing** (`sni_routing_mode`, `send_proxy_v2`, `tcpka`, `splice_auto`, `dontlognull`, `tcplog`, plus **`HAProxyActiveRoutesTable`** displaying live referencing chain routes: Chain, Entry Port, Downstream SNI, Target Node + Transit Family), **Limits** (`maxconn`, `timeout_*`).
         - **`JSON` (`NodeCoreJsonEditor`):** Full `core_config` / `template` / `raw` editor on flat `#0D0D14` with **`Format JSON`**, `Copy`, live JSON syntax validity pill, `Load from Rendered`, live byte counter against `256 KiB` / `1 MiB` limits, and `[REDACTED]` reveal/mask toggle.
         - **`Diff` (`CodeDiffWorkbench`):** Synchronized side-by-side diff (*Rendered* ↔ *Live Deployed :9223*) with WCAG AA syntax highlighting and `[REDACTED]` pills.
       - Action Footer: `Preview Candidate` (`Secondary`), `Validate` (`Secondary`) + checkbox `Run live agent dry-run`, `Save Only` (`Secondary`), **`Save & Apply (30s)`** (sole `Button/Primary` CTA).
     - **Tab `chains`:** `DataTable` of referencing chains (`NodeDetailDTO.chains`) + `Edit Node Topology & Keys` form (`PATCH /api/v1/nodes/{id}` + REALITY keygen).
     - **Tab `ip`:** Latest IP checks + `Run Check on This Node`, Bound IP/DNS provider assignment & metadata editor, and **Quick Rotate IP** (`IPv4`/`IPv6` + warning `ConfirmDialog` → `POST /nodes/{id}/rotate-ip`) + link to Staged Wizard in `S12`.
   - **Tablet (`1024×768`):** `64px` `FloatingIconRail`; Overview 3-card grid stacks `2+1`; `TelemetryChart` stays `2×2`; `CodeDiffWorkbench` uses `Tabs` (`Candidate / Editor | Live Deployed | Unified Diff`).
   - **Mobile (`390×844`):** Node header collapses into `Sync` (`Secondary`) + `More (Restart / Reboot / Delete)` overflow menu (`>= 44px` hit areas); horizontal scrollable `Tabs`; `TelemetryChart` stacks `1-col`; `raw`/`template` editor shows read-friendly notice.
4. **Key Information Displayed**
   - `mTLS Cert`: `Valid · CN=edge-fra-01 · Expires 2027-02-14 (76 days left)`.
   - `Config Hashes`: `Rendered` vs `Deployed` (`In Sync` / `Drifted` / `Apply Error`).
   - `Hostinfo`: OS, kernel, vCPU, RAM, TCP congestion (`bbr`), socket counters.
5. **Primary & Secondary Actions**
   - **Primary:** `Save & Apply` (`PUT /nodes/{id}/config` `{apply: true}`) inside Config Workbench.
   - **Secondary:** `Sync` (`POST /nodes/{id}/sync`), `Format JSON`, `Preview`, `Validate` (`dry_run_agent`), `Save Only`, `Reset to Managed`, `Generate REALITY Keypair`, `Reveal Secrets`, `Restart Core` (`ConfirmDialog`), `Reboot VM` (`ConfirmDialog`, requires `can_reboot_server`), `Quick Rotate IP` (`ConfirmDialog`), `Delete Node` (`ConfirmDialog`).
6. **Required Design System Components**
   `SubHeaderStrip`, `InfraSubContext`, `Tabs`, `SegmentedControl`, `BentoDrillButton` (`↗`), `InsetMiniTile`, `ProportionalBar`, unified `TelemetryChart`, `NodeCoreForm`, `NodeCoreJsonEditor`, `CodeDiffWorkbench`, `DataTable`, `StatusBadge`, `Button`, `ConfirmDialog`, `InlineAlertBanner`.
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
   Inspect the inventory of multi-hop (`1..16` hops) VPN routing chains, view the selected chain's topology (`TransitPatchbay`), run and inspect animated inline hop-by-hop probes (`ChainInlineProbe` + `ChainProbeResult`), and launch `+ Create Chain` (`S06b`).
2. **Primary User & Auth Context**
   Authenticated Admin inside `AppShell` (`Chains` section active). Deep-link `?chain=:id`.
3. **Layout & Information Hierarchy**
   - **Desktop (`1440×900`):**
     - **`SubHeaderStrip`:** Breadcrumb `Chains > Chains`, title `Chains` (`Display/24` `Space Grotesk`), plain operator subtitle (`Body/14` `Quicksand`, e.g., `"Manage multi-hop routing paths and verify hop-by-hop connectivity"` — zero internal jargon like `"Reverse-topological egress-first reconcile"`), right pill controls: search/status filter pills + **`+ Create Chain`** (sole `Button/Primary` CTA, launching `S06b`). No duplicate `Probe` button in the page header.
     - **Chains Inventory `DataTable` (`16px` `#111118` bento container):**
       - Columns: `Name & Label` (`TwoLineEntityCell`), `Status` (`Enabled` / `Disabled`), `Hops` (`2 hops · :10443`), `Core Badges` (`haproxy` + `xray`), `Last Probe / RTT` (`42 ms ✓` / `Not Probed`), `Linked Subscriptions`, and `Actions` (`Edit` `Secondary` + overflow menu `…` containing `Delete`).
       - **Row Selection Rule:** Clicking or keyboard-activating a row selects that chain (`?chain=:id`) into the topology viewer below **without triggering a probe as a side effect**.
     - **Selected Chain Header & Actions Strip (`16px` `#111118`):** Displays chain name, `entry_port`, `egress_mode`, `StatusBadge`, and the **single** **`Probe Chain`** button (`Button/Secondary`, centered label — zero duplicate `Probe Selected` buttons in page header, empty state, or table rows), `Edit Chain` (`Secondary`), and `Delete Chain` (`Danger` outline or overflow).
     - **Topology Viewer (`TransitPatchbay` & `ChainInlineProbe` — Flat `#0D0D14` / `#13131D` Surface):**
       - Concise 1-line header legend: `Entry Relay → Client Termination (Traffic Accounting) → Egress`.
       - Hop capsules (`184×72px`, `12px` radius, uniform `1px` borders) carry explicit role tags: `Entry Relay`, `Client Termination · Billing` (paired with `#4FD1C5` dot/top accent strip on the terminating Xray hop), and `Egress`.
       - Continuous `1.5px` SVG bus lines with directional arrowheads (`▸`) pass behind opaque ping pills (`ipv4 · 8 ms ✓`, `wg0 · 4 ms ✓`, `auto · 19 ms ✓`, `Skipped`, `Timeout ✗`); multi-row wraps use smooth cubic Bezier S-curves (`WrappingPatchbay`).
       - **Animated Inline Probe (`ChainInlineProbe`):** Running `Probe Chain` animates stepwise edge states (`probing`, `ok`, `degraded`, `fail`, `skipped-wg0`, `skipped-fail`) with RTT pills and egress probe status (static under `prefers-reduced-motion: reduce`).
     - **Stepwise Hop Probe Table (`POST /chains/{id}/probe`, `#111118`):** Optional `probe_url` override input + `ProbeRow` entries (`Step`, `From → To`, `Transit Family`, `Target`, right-aligned `RTT` in `Mono/12` `tabular-nums`, `StatusBadge` `OK` / `Skipped` / `Failed`, and optional `gateway_probe` egress IP).
   - **Tablet (`1024×768`):** `64px` `FloatingIconRail`; `WrappingPatchbay` switches to `2-Lane Tablet Wrap` with curved cubic Bezier connectors; centered `Probe Chain` button.
   - **Mobile (`390×844`):** Compact 2–3 line chain summary cards (`Name + Status + Hops + Core Badges`, tap to select without probing, `>= 44px` `Edit` / overflow menu); `TransitPatchbay` renders as a vertical stepped pipeline with downward arrowheads (`▾`); Stepwise Hop Probe stacks below.
4. **Key Information Displayed**
   - Inventory Specimen Rows:
     - `eu-relay-exit` (`EU Relay -> Exit`) | `Enabled` | `2 hops · :10443` | `haproxy` + `xray` | `42 ms ✓` | `14 subs`
     - `us-direct` (`US Direct XHTTP`) | `Enabled` | `1 hop · :8443` | `xray` | `19 ms ✓` | `8 subs`
   - Selected `TransitPatchbay` Specimen (`eu-relay-exit`):
     - `[Clients :10443]` `▸` → `Hop 0 [Entry Relay]: relay-nl-02` (`haproxy`, `198.51.100.42`) —`ipv4 · 8 ms ✓`▸→ `Hop 1 [Client Termination · Billing]: edge-fra-01` (`xray`, `10.250.0.11`) —`wg0 · 4 ms ✓`▸→ `Hop 2 [Egress]: gw-exit-us` (`vless`, `auto · 19 ms ✓`, egress `203.0.113.77`).
5. **Primary & Secondary Actions**
   - **Primary:** `+ Create Chain` (opens `S06b · Create Chain`).
   - **Secondary:** Select chain row (`?chain=:id`, no side-effect probe), `Probe Chain` (`POST /api/v1/chains/{id}/probe`, single button in selected chain header), `Edit Chain` (`PATCH /api/v1/chains/{id}` via composer), `Delete Chain` (in row overflow menu `…` and selected header, `ConfirmDialog`).
6. **Required Design System Components**
   `SubHeaderStrip`, `DataTable` (keyboard-selectable rows + overflow menu), `TransitPatchbay`, `ChainInlineProbe`, `StatusBadge`, `Button`, `DropdownMenu`, `ConfirmDialog`, `InlineAlertBanner`.
7. **Backend Data & Exact API Operations**
   - `GET /api/v1/chains`, `GET /api/v1/nodes`, `GET /api/v1/gateways`
   - `GET /api/v1/chains/{id}`, `PATCH /api/v1/chains/{id}`, `DELETE /api/v1/chains/{id}`
   - `POST /api/v1/chains/{id}/probe` (`probeChainRequest` → `ChainProbeResult`).
8. **Supported Interaction States**
   - Empty state (`0` chains, `"No traffic chains configured"` + `+ Create Chain` CTA, `09 §3`); Probe in-flight animated edge sequence (`09 §2`); `502` / failing hop probe highlighted on exact bus segment & probe table row (`09 §6`); `404` unknown `?chain=:id` (`09 §6`).
9. **FigCraft Frame Blueprint**
   - **Core Desktop (`1440×900`):** `S06 · Chains — Desktop`.
   - **Responsive Tablet (`1024×768`):** `S06 · Chains — Tablet (Curved Bezier WrappingPatchbay)`.
   - **Responsive Mobile (`390×844`):** `S06 · Chains — Mobile (Vertical Pipeline)`.
   - **Motion Frame (`1440×900`):** `S06 · Chains — Live Transit & Hop Reorder Motion`.

---

## `S06b` — Create Chain (`/chains/new` or Centered Composer `Dialog`)

1. **Purpose & Mental Model**
   Provide a focused 1–16 hop composer workspace (launched from `+ Create Chain` on `S06`) with drag-and-drop hop assembly (`ChainPuzzleBuilder`) plus keyboard reordering, live Client Termination hop visualization, and plain-language HAProxy/Xray placement validation before updating live nodes.
2. **Primary User & Auth Context**
   Authenticated Admin inside `AppShell` (`Chains` section active) via `/chains/new` or centered `Dialog` (`max-w-4xl`) over `S06`.
3. **Layout & Information Hierarchy**
   - **Desktop (`1440×900`):**
     - **Composer Header:** Title `Create Chain` (`Space Grotesk`), plain operator subtitle (`Body/14` `Quicksand`: `"Compose 1–16 ordered hops; saving validates placement rules and updates affected nodes with automatic rollback on error"` — zero raw API paths like `POST /api/v1/chains` or internal jargon), strictly centered `32×32px` `Btn/Close`.
     - **Chain Metadata Bento (`16px` `#111118`, 2-column `#0D0D14` `12px` fields):** `Chain Name`, `Label`, `Entry Port` (`0` = auto-assign or `1..65535`), `Egress Mode` (`direct` | `gateway` | `blackhole` + conditional `Gateway` picker), and `Enabled on Create` toggle.
     - **Drag-and-Drop Hop Assembly (`ChainPuzzleBuilder`):**
       - Side-by-side **Resource Catalog** (Nodes/Gateways `Tabs`, search, `All | Online | wg0` filters, core badges) + **Ordered Hop Sequence** (`1..16` hops) supporting drag-to-insert and drag-to-reorder (with drag handle, lifted ghost card, dashed drop slot) alongside accessible keyboard `Move Up` / `Move Down` `<button>`s.
       - Each `Hop N` row renders full-contrast interactive `Kind` (`node` | `gateway`) selector (never disabled-looking when enabled), target picker, `transit_family` (`ipv4` | `ipv6` | `wg0` | `auto` — locked to `auto` on `gateway`), optional `transit_uuid`, and `Remove`.
     - **Live `TransitPatchbay` Preview & Plain-Language Validation Banner (Unclipped above Sticky Footer):**
       - Dynamically previews the hop chain with role tags (`Entry Relay`, `Client Termination · Billing`, `Egress`) and clear bottom clearance above the sticky footer so preview captions are never clipped.
       - Validation banner uses plain operator language (e.g., `"Valid routing graph · Client traffic terminates at edge-fra-01 · Rollback ready"` — never `"FAIL-CLOSED GRAPH VERIFIED · TerminatingHopIdx = 0"`).
     - **Sticky Composer Footer:** `Cancel` (`Button/Ghost`, dirty-edit `ConfirmDialog` guard) and full-contrast **`Create & Reconcile`** (`Button/Primary` `--btn-primary-bg`, clearly distinguishable active vs. disabled state).
   - **Tablet (`1024×768`):** `2-Lane Tablet Wrap` live preview above 1-column Hop Builder cards; sticky footer.
   - **Mobile (`390×844`):** `100vw` full-screen composer sheet with vertical preview, `>= 44px` hop controls, and sticky `Create & Reconcile` CTA.
4. **Key Information Displayed**
   - Specimen Draft: `name: "eu-relay-exit"`, `label: "EU Relay -> Exit"`, `entry_port: 0 (Auto-assign)`, `egress_mode: "gateway"` (`gw-exit-us`).
   - Specimen Hops:
     - `Hop 0 [Entry Relay]`: `node` · `relay-nl-02` (`haproxy`, `198.51.100.42`) · `transit_family: ipv4`
     - `Hop 1 [Client Termination]`: `node` · `edge-fra-01` (`xray`, `10.250.0.11`) · `transit_family: wg0`
   - Validation Preview: `Valid routing graph · Client traffic terminates at edge-fra-01 · Rollback ready.`
5. **Primary & Secondary Actions**
   - **Primary:** `Create & Reconcile` (`POST /api/v1/chains`).
   - **Secondary:** Drag/click from Resource Catalog, `+ Add Hop`, `Move Up` / `Move Down`, `Remove Hop`, `Cancel` (with unsaved draft guard).
6. **Required Design System Components**
   `Dialog`, `FormField`, `TextInput`, `Select`, `Tabs`, `ChainPuzzleBuilder`, `TransitPatchbay` (live preview mode), `InlineAlertBanner`, `StatusBadge`, `Button`, `ConfirmDialog`.
7. **Backend Data & Exact API Operations**
   - `GET /api/v1/nodes`, `GET /api/v1/gateways` (filtered hop & egress pickers)
   - `POST /api/v1/chains` (`createChainRequest` → `ChainDTO` `201 Created`, atomic node reconcile with automatic rollback on failure).
8. **Supported Interaction States**
   - Preventative graph guardrails (`haproxy` disabled after the Client Termination hop, as final hop, or immediately before `gateway`; Hop 0 restricted to enabled nodes with public IP; `gateway` hop `transit_family` locked to `auto`; duplicate nodes/gateways disabled, `09 §7`); Blocking progress (`"Validating routing graph and updating affected nodes…"`, `09 §2`); Server `400` graph/SNI collision error (`09 §7`); `409`/`502` **Rollback Confirmed** `InlineAlertBanner` preserving operator's draft (`09 §6, §10`); Dirty draft exit prompt (`09 §10`).
9. **FigCraft Frame Blueprint**
   - **Core Desktop (`1440×900`):** `S06b · Create Chain — Desktop (Drag Hop Composer + Live Preview)`.
   - **State Variant (`1440×900`):** `S06b · Rollback Confirmed & Placement Guard`.

---

## `S07` — External Gateways (`/gateways`)

1. **Purpose & Mental Model**
   Register, inspect, probe, and maintain encrypted third-party upstream proxy endpoints (`vless`, `vmess`, `trojan`, `shadowsocks`, `socks`, `http`, `wireguard`) used as chain egress or intermediate hops, without ever exposing stored credentials after creation.
2. **Primary User & Auth Context**
   Authenticated Admin inside `AppShell` (`Infrastructure` section active).
3. **Layout & Information Hierarchy**
   - **Desktop (`1440×900`):**
     - **Header:** Title `External Gateways`, subtitle explaining encrypted secret storage (`summary` only), CTA `+ Add Gateway` (`#5B40DF → #6D4FF2` pill).
     - **Gateways `DataTable` (`16px` `#111118` bento container, flat `#171721` `40px` header):** Columns `Name`, `Protocol` (`#D67BE8` orchid / `#4FD1C5` teal / `#A0A4B8` pills), `Sanitized Endpoint Summary`, `Last Probe Status`, `Egress IP & RTT`, `Last Probed`, `Actions`.
     - **Add / Edit Gateway `Drawer` (`480px`, `#171721`):** `Name`, structured `IngressConfigForm` (or `Raw Config` multiline monospace textarea inside `#0D0D14` `12px` well accepting proxy URI `vless://`, `vmess://`, `trojan://`, `ss://`, `socks5://`, `http://`, WireGuard INI, or Xray outbound JSON), plus explicit security notice (`Stored with AES-256-GCM encryption; raw secrets cannot be viewed after saving. On edit, leave Raw Config blank to rename only.`). **Placeholder-Only Invariant (C3 Fix):** All form inputs (`host`, `uuid`, `sni`, `password`, `port`) initialize to empty `""` state and display synthetic RFC 5737 / `example.com` hints strictly as HTML `placeholder` attributes (`placeholder="198.51.100.40"`, `placeholder="up.example.com"`) — switching protocols never injects sample IPs, fixed UUIDs, or domains into form values.
     - **Probe `Dialog` (`20px` radius, `#171721`):** Select `Origin Node` (`node_id` from enabled nodes) + optional `Probe URL` → runs `POST /api/v1/gateways/{id}/probe` and displays `rtt_ms`, `egress_ip`, `status_code`, or verbatim `error`.
   - **Tablet (`1024×768`):** `64px` `FloatingIconRail`; full `DataTable` fits cleanly with `480px` `Drawer` overlay.
   - **Mobile (`390×844`):** Compact 2–3 line gateway summary cards (`Name + Protocol + Probe badge`, `Egress IP + RTT`, `>= 44px` `Probe / Edit` + overflow menu); `100vw` full-screen Add/Edit sheet.
4. **Key Information Displayed**
   - Specimen rows:
     - `gw-exit-us` | `vless` | `203.0.113.77:443 · tls · xhttp` | `OK` | `203.0.113.77 · 42 ms` | `12m ago`
     - `gw-wg-ch` | `wireguard` | `198.51.100.88:51820 · peer [REDACTED]` | `Failed` (`handshake timeout`) | `—` | `1h ago`
     - `gw-socks-new` | `socks` | `192.0.2.99:1080` | `Not Probed` (`last_probe_at: null`) | `—` | `Never`
5. **Primary & Secondary Actions**
   - **Primary:** `+ Add Gateway` (`POST /api/v1/gateways`); `Probe` (`POST /api/v1/gateways/{id}/probe`).
   - **Secondary:** `Edit` (`PATCH /api/v1/gateways/{id}`, warns that updating `raw_config` reconciles all referencing enabled chains); `Delete` (`DELETE /api/v1/gateways/{id}`, `ConfirmDialog`).
6. **Required Design System Components**
   `DataTable`, `StatusBadge` (`Protocol`, `Probe`), `SlideOverInspector`, `FormField`, `MonoTextarea`, `ProbeModal`, `ConfirmDialog`, `Button`.
7. **Backend Data & Exact API Operations**
   - `GET /api/v1/gateways`, `POST /api/v1/gateways`, `GET /api/v1/gateways/{id}`, `PATCH /api/v1/gateways/{id}`, `DELETE /api/v1/gateways/{id}`
   - `POST /api/v1/gateways/{id}/probe` (`probeGatewayRequest` → `upstream.ProbeResult`)
   - `GET /api/v1/nodes` (to populate `node_id` picker in Probe modal).
8. **Supported Interaction States**
   - Empty state (`0` gateways, `09 §3`); Partial `last_probe_at == null` (`Not Probed`, `09 §5`); `400` SSRF rejection (loopback/RFC1918/ULA/`.local`/nested `dialerProxy` forbidden, `09 §7`); `409` delete blocked if referenced by chain (`09 §6`); `502 gateway_probe_failed` (`09 §6`).
9. **FigCraft Frame Blueprint**
   - **Core Desktop (`1440×900`):** `S07 · External Gateways & Probe Modal`.

---

## `S08` — Users & Subscriptions (`/users`)

1. **Purpose & Mental Model**
   Unified operator directory of VPN end-users (`users`) with **expandable nested Subscriptions** directly beneath each user row, surfacing aggregated traffic burn via `SegmentedQuotaBar`, live `connected_ip`, quick subscription provisioning, token rotation, and 1-click access to the **`480px` Subscription Delivery Drawer** (`S10`).
2. **Primary User & Auth Context**
   Authenticated Admin inside `AppShell` (`Users` section active). Supports URL query state `?status=active|disabled&search=...&expanded=:user_id&sub=:sub_id`.
3. **Layout & Information Hierarchy**
   - **Desktop (`1440×900`):**
     - **`SubHeaderStrip` & Toolbar:** Breadcrumb `Users > Users & Subscriptions`, title `Users & Subscriptions`, `SegmentedControl` status filter (`All` | `Active` | `Disabled`), responsive search input (`w-full sm:w-56`), optional `Filters` (`Button/Secondary`), sole Primary CTA **`+ New User`**.
     - **Low-Count Summary & Onboarding Hint (`users.length <= 2`):** Displays a compact summary/guidance card below the table (total users, active subscriptions, quick links to create a user or configure subscription page defaults) so sparse deployments do not leave 70% blank canvas.
     - **Users `DataTable` with Expandable Nested Subscriptions (`16px` `#111118` bento container, client-sliced `25/50/100` rows per page):**
       - User Row Columns: Expand Chevron (`▸`/`▾`, `aria-expanded`), `Username & Display Name` (`TwoLineEntityCell` — when `display_name` is empty, render `username` cleanly without `— · —`), `Telegram ID`, `Status`, `Subscriptions (Active / Total)`, `Aggregate Traffic` (`SegmentedQuotaBar` for finite quotas; explicit `"Unlimited"` pill when `traffic_limit_bytes === 0` — never an empty segmented bar), `Live Connected IP`, `Updated`, `Actions`.
       - **Expanded Nested Subscriptions Panel (`#0D0D14` recessed sub-row beneath the expanded user row):** Clicking a User row (or its `▸`/`▾` chevron) loads and expands all owned subscriptions inline:
         - Sub-panel header: `Subscriptions for <username> (<N>)` (zero raw API URLs in the subheader) + **`+ Add Subscription`** button (`Button/Secondary` — never abbreviated as `+ Sub`).
         - Nested Subscription Rows: **Subscription Name**, **`StatusBadge`** (`Active` | `Limited` | `Expired` | `Disabled`), **Quota** (`SegmentedQuotaBar` or `"Unlimited"` pill), **Expiry**, **Linked Chain Count / Chips**, and row actions: **`Delivery / QR`** (opens `480px` Subscription Delivery Drawer), **`Rotate Token`**, and **`Edit`**.
     - **Create User `Drawer` (`480px`, `#171721`):** `username` (required, safe VPN identifier), `display_name`, `telegram_id`, `status` (`active` | `disabled`), `note`, plus collapsible **Create Initial Subscription** toggle (`name`, `traffic_limit_bytes`, `traffic_reset_strategy`, `expire_at`, `chain_ids[]`).
     - **`480px` Subscription Delivery Drawer (`Drawer`, shared with `S10`):** Opens from **`Delivery / QR`** on any nested subscription row, rendering `#FFFFFF`-backed QR, `sub_url`, format `Tabs` (`VLESS | sing-box | Clash | HTML | JSON`), `?format=xray` note, and `Rotate Token`.
   - **Tablet (`1024×768`):** `64px` `FloatingIconRail`; hides `Updated` column into `S09`; expanded nested subscriptions wrap linked chain chips cleanly; `480px` `Drawer` overlays on the right.
   - **Mobile (`390×844`):** Full-width search + `>= 44px` status filter pills; **compact Accordion User Cards** with `▸`/`▾` chevron (`>= 44×44px` tap target, `username + status + subs count + quota`). Expanding reveals nested subscription mini-cards (`>= 44px` `Delivery / QR`, `Rotate Token`, `Edit`, and `+ Add Subscription`); tapping `Delivery / QR` opens `100vw` Delivery Sheet.
4. **Key Information Displayed**
   - Specimen User Rows:
     - `▾` `alice.ops` (`Alice Vance`) | `100020003` | `Active` | `2 / 2` | `42.8 GiB / 150.0 GiB` | `192.0.2.214` (online) | `2m ago`
       - *Nested:* `laptop-main` | `Active` | `31.4 / 100.0 GiB` | `2027-01-15` | `eu-relay-exit`, `us-direct` (`2 chains`) | `Delivery / QR` · `Rotate Token` · `Edit`
       - *Nested:* `phone-ios` | `Active` | `11.4 / 50.0 GiB` | `Never (∞)` | `eu-relay-exit` (`1 chain`) | `Delivery / QR` · `Rotate Token` · `Edit`
     - `▸` `bob.dev` (`Bob Chen`) | `—` | `Active` | `0 / 1` | `50.0 GiB / 50.0 GiB` | `Offline` | `1d ago`
     - `▸` `carol.tmp` *(no display name — omits secondary dash)* | `100020099` | `Disabled` | `0 / 1` | `1.2 GiB · Unlimited` | `Offline` | `6d ago`
5. **Primary & Secondary Actions**
   - **Primary:** `+ New User` (`POST /api/v1/users`).
   - **Secondary:** Expand User row; `+ Add Subscription` (`POST /api/v1/subscriptions`); `Delivery / QR` (`480px` Subscription Delivery Drawer); `Rotate Token` (`POST /api/v1/subscriptions/{id}/rotate-token`); `Edit` (`PATCH /api/v1/subscriptions/{id}`); Open dedicated User Detail (`/users/:id` `S09`) or filtered Subscriptions view (`/subscriptions` `S10`); Quick `Disable / Enable` (`PATCH /api/v1/users/{id}`); `Delete User` (`DELETE /api/v1/users/{id}`, `ConfirmDialog` cascade warning).
6. **Required Design System Components**
   `SubHeaderStrip`, `DataTable` (expandable row + nested sub-panel + `BentoPillList` accordion cards on mobile), `Button`, `StatusBadge`, `SegmentedQuotaBar`, `SlideOverInspector` (`480px` Subscription Delivery Drawer), `SubscriptionDeliveryCard`, `QRCodeFrame` (`#FFFFFF` backed), `FormField`, `ChainMultiSelect`, `ConfirmDialog`.
7. **Backend Data & Exact API Operations**
   - `GET /api/v1/users?status=...&search=...` → `ListEnvelope[UserDTO]`
   - `GET /api/v1/subscriptions?user_id={id}` → `ListEnvelope[SubscriptionDTO]` (lazy-fetched on User row expand)
   - `GET /api/v1/subscriptions/{id}/subscription` → `SubscriptionPreviewDTO` (`480px` Delivery Drawer)
   - `POST /api/v1/subscriptions`, `PATCH /api/v1/subscriptions/{id}`, `POST /api/v1/subscriptions/{id}/rotate-token`
   - `GET /api/v1/chains` → `ListEnvelope[ChainDTO]` (for chain picker)
   - `POST /api/v1/users` (`createUserRequest`) → `UserDetailDTO` (`201`)
   - `PATCH /api/v1/users/{id}`, `DELETE /api/v1/users/{id}`.
8. **Supported Interaction States**
   - Empty state (`0` users, `0` nested subscriptions for a user with `+ Add Subscription` CTA, or `0` search matches, `09 §3`); Lazy-load shimmer inside expanded nested subscription panel (`09 §2`); `400` invalid VPN username (`@`/spaces, `09 §7`); `409` duplicate `username` (`09 §6`); `409 subscription_inactive` inside `480px` Delivery Drawer (`09 §6`); Live `metric_tick` SSE updates on traffic & `connected_ip` (`09 §11`).
9. **FigCraft Frame Blueprint**
   - **Core Desktop (`1440×900`):** `S08 / S10 · Users & Subscriptions (Expanded User Row) + 480px Subscription Delivery Drawer`.
   - **Responsive Mobile (`390×844`):** `S08 / S10 · Accordion User Cards + Nested Subscriptions & Delivery Sheet — Mobile`.

---

## `S09` — User Detail & Subscriptions (`/users/:id`)

1. **Purpose & Mental Model**
   Inspect and manage one human user's identity, account status, aggregate traffic usage, and every subscription profile (`laptop-main`, `phone-ios`, etc.) belonging to them.
2. **Primary User & Auth Context**
   Authenticated Admin inside `AppShell` (`Users` section active).
3. **Layout & Information Hierarchy**
   - **Desktop (`1440×900`):**
     - **User Header Bento (`16px` `#111118`):** Breadcrumb (`Users > alice.ops`), `username` (`alice.ops`), `display_name`, `StatusBadge` (`Active` | `Disabled`), `connected_ip` (`192.0.2.214`), pill actions (`Edit Profile`, `Disable / Enable User`, `Delete User`).
     - **Profile & Aggregate Summary Row (2-column `16px` bento panels):** Left (`span 6`): `Telegram ID`, `Note`, `Created / Updated`; Right (`span 6`): Split-weight `Active Subscriptions (2 / 2)` + `Total Traffic Used` (`42``.8` `GiB / 150.0 GiB`) + `SegmentedQuotaBar`.
     - **Owned Subscriptions Ledger (`16px` `#111118` `DataTable`):** Header (`Subscriptions` + `+ Add Subscription` `#5B40DF → #6D4FF2` pill) + flat table (`Name`, `Status`, `Chains & Client UUIDs`, `Traffic Used / Limit`, `Reset Strategy`, `Expiry`, `Live IP`, `Actions`).
   - **Tablet (`1024×768`):** `64px` `FloatingIconRail`; 2-column summary stacks cleanly (`8-col`); subscriptions table scrolls horizontally inside container with sticky `Name` column.
   - **Mobile (`390×844`):** Profile header + `12px`-rounded `#171721` subscription cards with `44px` `Delivery / QR` and `Reset Traffic` pill buttons.
4. **Key Information Displayed**
   - User: `alice.ops` | `Alice Vance` | `telegram_id: 100020003` | `note: Primary SRE account`.
   - Owned Subscriptions:
     - `laptop-main` | `Active` | `eu-relay-exit`, `us-direct` | `31.4 / 100.0 GiB` | `Monthly (UTC 1st)` | `2027-01-15` | `192.0.2.214`
     - `phone-ios` | `Active` | `eu-relay-exit` | `11.4 / 50.0 GiB` | `Monthly (UTC 1st)` | `Never (∞)` | `Offline`
5. **Primary & Secondary Actions**
   - **Primary:** `+ Add Subscription` (`POST /api/v1/subscriptions` with pre-bound `user_id`); `Delivery / QR` on any owned subscription (opens `S10` `SubscriptionDeliveryCard` in `480px` `SlideOverInspector`).
   - **Secondary:** `Edit Profile` (`PATCH /api/v1/users/{id}`), `Toggle User Status` (`ConfirmDialog` warning if disabling — removes active access from Xray and makes all owned subs unavailable on `sub_listen`), `Edit Subscription` / `Reset Traffic` (`PATCH /api/v1/subscriptions/{id}`), `Rotate Token` (`POST /api/v1/subscriptions/{id}/rotate-token`), `Delete User` (`ConfirmDialog` cascade warning).
6. **Required Design System Components**
   `EntityDetailHeader`, `KeyValueGrid`, `DataTable`, `StatusBadge`, `SegmentedQuotaBar`, `SlideOverInspector` (`480px`), `ConfirmDialog`, `Button`.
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

## `S10` — Subscriptions & `480px` Delivery Drawer (`/subscriptions` & `S08` Drawer)

1. **Purpose & Mental Model**
   Provide the **`480px` Subscription Delivery Drawer** (opened directly from `Delivery / QR` inside `S08` expanded User rows or `/users/:id`) plus the direct/filtered cross-user `/subscriptions` view (`?user_id=...&status=...&sub=:id`) to configure quotas/reset schedules/expiries and multi-chain bindings (explaining shared `client_uuid` semantics), rotate leaked `sub_token`s, and inspect or share multi-format client payloads and QR codes via `SubscriptionDeliveryCard`.
2. **Primary User & Auth Context**
   Authenticated Admin inside `AppShell` (`Users` section active). Deep-linkable `?user_id=...&status=...&sub=:id` or embedded as the `480px` right drawer on `/users`.
3. **Layout & Information Hierarchy**
   - **Desktop (`1440×900`):**
     - **`SubHeaderStrip` & Toolbar (`/subscriptions` filtered/direct route):** Breadcrumb `Users > Subscriptions`, title `Subscriptions` (`Display/24`), right pill controls: `Filters (N)` (**`Button/Secondary`** for `Status`: `All` | `Active` | `Disabled` | `Expired` | `Limited` & `User` filter), responsive search input (`w-full sm:w-56`), sole Primary CTA **`+ New Subscription`**, plus `Back to Users` link.
     - **Subscriptions `DataTable` (`16px` `#111118` bento container):** Uses **`TwoLineEntityCell`** in the primary column (`laptop-main` + `alice.ops · <short_uuid>`), `Status`, `Traffic` (`SegmentedQuotaBar` for finite quotas; explicit `"Unlimited"` pill when `traffic_limit_bytes === 0`), `Expiry`, `Chains`, `Live IP`, `Actions` (`Delivery / QR`, `Edit`, `Rotate Token`, `Delete` in overflow).
     - **`480px` Right Subscription Delivery Drawer (`SlideOverInspector`, `?sub=:id`, `#171721`):**
       - **Signature `SubscriptionDeliveryCard` (`20px` radius `radius/xl`, `--bg-hero-gradient` + `--border-hero-gradient` rim + subtle decorative `#9D86FF` SVG wave curve `aria-hidden="true"` + top-right `BentoDrillButton` `↗` opening `S09` user detail):**
         - Header & Split-Weight Quota Readout: `alice.ops / laptop-main`, `StatusBadge` (`Active`), split-weight usage (`31``.4` `GiB / 100.0 GiB`), `SegmentedQuotaBar`, two nested `InsetMiniTile`s (`Reset: Monthly UTC 1st` | `Expires: 2027-01-15`), `ProportionalBar` (`Used 31.4%` / `Remaining 68.6%`), and `Rotate Token` pill (`ConfirmDialog`).
         - URL & White-Backed QR Frame: Copyable `sub_url` (`https://sub.example.com/sub/wg_sub_tok_example_01` in calm `#0D0D14` `12px` well) + `Copy URL` (`Primary` pill) + crisp `160×160px` `qr_svg` inside an explicit **`#FFFFFF` container (`8px` quiet-zone padding)** for reliable dark-room scanning.
       - **Assigned Chains Card (`12px` `#111118` well + `BentoDrillButton` `↗` → `/chains?chain=:id`):** Lists `chain_name`, `chain_label`, and `client_uuid` (`JetBrains Mono`), with automatic info note whenever two chains share an `(entry_node, entry_port)` and therefore share one `client_uuid`.
       - **Format Pill Tabs (`VLESS | sing-box | Clash | HTML | JSON`):** Renders syntax-formatted payload in flat `#0D0D14` `12px` code box (`Mono/12`, or `<iframe sandbox="">` for `HTML`) + `Copy Payload` pill, plus an explicit **`?format=xray` / `?format=xray-json` note & direct copyable URLs** (explaining `SubscriptionFormatsDTO` omits `xray` keys in the JSON preview response).
   - **Tablet (`1024×768`):** `64px` `FloatingIconRail`; `480px` Subscription Delivery `SlideOverInspector` overlay.
   - **Mobile (`390×844`):** `12px`-rounded `#171721` subscription cards with `44px` `Copy Link` & `Delivery / QR` pills; Delivery drawer becomes `100vw` full-screen **Delivery Sheet** (`overscroll-behavior: contain`) placing **White-Backed QR Code + Copy `sub_url` pill CTA first**, followed by scrollable `VLESS | sing-box | Clash | HTML | JSON` format pills, `?format=xray` note, and payload preview.
4. **Key Information Displayed**
   - Specimen Subscription: `alice.ops / laptop-main` (`xray_email: alice.ops+laptop-main@waygate`, `vless_uuid: 550e8400-e29b-41d4-a716-446655440000`).
   - Quota & Reset: `31.4 GiB / 100.0 GiB · Resets Monthly (Last: 2026-11-01 00:00 UTC) · Expires 2027-01-15`.
   - Shared UUID Note: `eu-relay-exit & eu-backup-exit share (relay-nl-02:10443) → shared <client_uuid>`.
5. **Primary & Secondary Actions**
   - **Primary:** `Delivery / QR` (`GET /api/v1/subscriptions/{id}/subscription`); `+ New Subscription` (`POST /api/v1/subscriptions`).
   - **Secondary:** `Edit Quota / Chains` (`PATCH /api/v1/subscriptions/{id}` including `reset_traffic: true` checkbox and `Clear Expiry` (`null`) button); `Rotate Token` (`POST /api/v1/subscriptions/{id}/rotate-token`, `ConfirmDialog` warning old `sub_url` invalidates immediately while `vless_uuid`/`client_uuid`s stay intact); `Delete` (`DELETE /api/v1/subscriptions/{id}`).
6. **Required Design System Components**
   `SubHeaderStrip`, `DataTable` (`TwoLineEntityCell` + inline quota meter), `Button`, `StatusBadge`, `SegmentedQuotaBar`, `ProportionalBar`, `InsetMiniTile`, `BentoDrillButton` (`↗`), `SlideOverInspector` (`480px`), `SubscriptionDeliveryCard`, `QRCodeFrame` (`#FFFFFF` backed), `TabBar`, `CodeBlockViewer` (`#0D0D14`), `ConfirmDialog`.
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
     - **`SubHeaderStrip` & `Tabs`:** Breadcrumb `Operations > Alerts & Incident Triage`, title `Alerts & Incident Triage` (`Display/24`), right pill controls: `Filters (N)` (**`Button/Secondary`**), sole Primary CTA **`+ New Rule`** (never a context-free `+ Mute Alert` primary button in the header), and shared `Tabs` (`role="tablist"`): `Events` (badge with dynamic unmuted firing count when `> 0`) | `Alert Rules` | `Active Mutes` | `Security Webhook`.
     - **Incident Summary Bento Strip (`4 × InsetMiniTile` + `ProportionalBar`, `16px` `#111118` bento card with `BentoDrillButton` `↗` → `/` Overview):** Nested `InsetMiniTile`s (`Firing` | `Critical` | `Active Mutes` | `Webhook`) paired with a `ProportionalBar` severity breakdown.
     - **Tab `events`:**
       - Pill filter bar inside `#171721` header: `State` (`All` | `Firing` | `Resolved`), `Source` (`All` | `Rule` | `Webhook`), `Window Size` (`50` | `100` | `250` | `500`), secondary action `+ Create Mute`.
       - `DataTable` (`16px` `#111118` bento container): `State & Severity`, **`TwoLineEntityCell`** (`Rule / Event Type` + monospace `Node · IP`), `Observed Value`, `Message`, `Fired At`, `Resolved At`, `Actions` (`Mute 1h` on unmuted firing alerts; muted alerts render a `Muted until <time>` badge instead of a redundant `Mute` button, `Inspect Node ↗`, `Details`).
       - Capped-window footer: `Showing up to 100 most recent entries (newest first)`.
     - **Tab `rules`:**
       - Header + CTA `+ New Custom Rule` (`#5B40DF → #6D4FF2` pill).
       - `DataTable`: `Rule Name`, `Type` (`Built-in` lock tag vs `Custom`), `Condition` (`metric operator threshold` + `for duration_sec`), `Severity`, `Enabled` switch, `Rule Mute`, `Actions` (`Edit`, `Delete` disabled on built-ins).
     - **Tab `mutes`:**
       - `InlineAlertBanner`: `Active Mutes only — expired mutes are automatically cleared by the engine. Check Audit Log for historical mute actions.`
       - Header + CTA `+ Create Mute`.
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
   - **Primary:** `+ Create Mute` (`POST /api/v1/alerts/mutes` with `preset: 15m|1h|8h|24h|until_resolved|custom`); `+ New Custom Rule` (`POST /api/v1/alerts/rules`).
   - **Secondary:** `Edit Rule` (`PATCH /api/v1/alerts/rules/{id}`), `Delete Custom Rule` (`DELETE /api/v1/alerts/rules/{id}`, `ConfirmDialog`), `Unmute Now` (`DELETE /api/v1/alerts/mutes/{id}`, `ConfirmDialog`).
6. **Required Design System Components**
   `SubHeaderStrip`, `TabBar`, `InsetMiniTile`, `ProportionalBar`, `BentoDrillButton` (`↗`), `DataTable` (`TwoLineEntityCell` + inline threshold meter), `StatusBadge` (`Alert`), `ToggleSwitch`, `QuickMuteModal`, `SlideOverInspector` (`RuleEditorDrawer`), `CodeBlockViewer` (`#0D0D14`), `WindowLimitSelector`, `ConfirmDialog`, `Button`.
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
     - **`SubHeaderStrip` & `Tabs`:** Breadcrumb `Operations > IP Health & Rotations`, title `IP Health & Rotations` (`Display/24`), right pill controls: `Filters (N)` (**`Button/Secondary`**), `Run IP Checks` (`Button/Secondary`), sole Primary CTA **`+ New Staged Rotation`**, and shared `Tabs` (`role="tablist"`): `IP Reachability Checks` | `Staged IP Rotations`.
     - **Tab `checks`:**
       - Reachability Summary Bento Strip (`16px` `#111118`): `ProportionalBar` (`Reachable 92%` `#34D399` · `Failed 8%` `#F87171`) paired with 3 nested `InsetMiniTile`s (`Checks: 100` | `Avg RTT: 18 ms` | `Failing Nodes: 1`) and `BentoDrillButton` (`↗` → `/nodes`).
       - Filter bar: `Node` selector (`All Nodes` or specific `node_id`), `Window Size` (`50` | `100` | `250` | `500`), `Run Check Now` (`POST /api/v1/ip/checks/run`).
       - `DataTable` (`16px` `#111118` bento container): `Checked At`, **`TwoLineEntityCell`** (`Node` + monospace `IP Address : Port`, e.g., `edge-fra-01` / `192.0.2.10:8443`), `Family` (`ipv4` | `ipv6`), `Status` (`Reachable` | `Failed`), `RTT (ms)` (with inline `4px` latency health bar), `Detail`.
       - Capped-window footer: `Showing up to 100 most recent checks`.
     - **Tab `rotations`:**
       - **Active Rotation Spotlight (`RotationStepper` inside `20px` `#111118` hero bento panel + top-right `BentoDrillButton` `↗` → `/nodes/:id?tab=ip`):** Appears when an active or selected rotation exists (synchronized with `TopPillNavBar`'s `ActiveRotationChip`). Displays:
         - Header: `Rotation #14 · exit-us-03`, bound provider pills (`hetzner` + `cloudflare`), and `StatusBadge` (`Verifying` `#9D86FF` on `#211C38`).
         - **5-Step Horizontal Track:** `1. Plan ✓` (`#34D399`) → `2. Gate ✓` → `3. Cutover ✓` → `4. Verify [Active]` (`--accent-cta-gradient` `#5B40DF → #6D4FF2` `#FFFFFF` glowing pill ring) → `5. Complete` (`#626780`).
         - **Old → New IP Delta Panel (`JetBrains Mono` inside calm `#0D0D14` `12px` well with subtle `45°` diagonal `--hatch-pattern-teal` transition highlight on the pending `verifying` target row):** `IPv4: 203.0.113.77 → 203.0.113.105` · `IPv6: 2001:db8:20::77 → 2001:db8:20::105` + DNS/reconcile status chips.
         - **Action Guard Bar:** Contextual primary step pill (`Run Pre-Cutover Gate` / `Execute Cutover` / `Verify New IP & Complete`) + permanently visible **`Rollback Rotation`** `Button/Danger` (`#B91C1C`, `#FFFFFF` label) whenever `state` is `gated | cutting_over | verifying | failed`.
         - Expandable `Plan & Rollback Snapshot` JSON inspector (`#0D0D14`).
       - **Plan Rotation `SlideOverInspector` (`480px`, `#171721`):** `node_id`, optional `provider_id` / `dns_provider_id`, `allocate_ipv4` / `allocate_ipv6` checkboxes OR manual `new_ipv4` / `new_ipv6` inputs, `domain`.
       - **Rotations History `DataTable`:** Filterable by `node_id` + `Window Size` (`50`/`100`/`200`), columns `ID`, `Node`, `State`, `Old → New IPv4/IPv6`, `Error`, `Updated`, `Inspect`.
   - **Tablet (`1024×768`):** `64px` `FloatingIconRail`; 5-step `RotationStepper` compresses spacing cleanly; IP delta panel stacks above action guard bar.
   - **Mobile (`390×844`):** 5-step track switches to **Vertical 5-Step Timeline** with sticky bottom action bar holding the current stage pill CTA and `Rollback Rotation` danger pill (`>= 44px` tall).
4. **Key Information Displayed**
   - Specimen Check: `2026-11-30 17:50:00 UTC | edge-fra-01 | 192.0.2.10 | ipv4 | :8443 | Reachable | 14 ms | "tcp+tls ok"`.
   - Specimen Rotation: `Rotation #14 | exit-us-03 | State: verifying | Old IPv4: 203.0.113.77 → New IPv4: 203.0.113.105 | Provider: hetzner-eu (#2)`.
5. **Primary & Secondary Actions**
   - **Primary:** `+ New Staged Rotation` (`POST /api/v1/ip/rotations/plan`); Advance stage (`gate` → `cutover` [`ConfirmDialog`] → `verify`); `Run IP Checks` (`POST /api/v1/ip/checks/run`).
   - **Secondary:** `Rollback Rotation` (`POST /api/v1/ip/rotations/{id}/rollback`, `ConfirmDialog` detailing restoration of VM IP, DNS records, node row, and cluster reconcile).
6. **Required Design System Components**
   `SubHeaderStrip`, `TabBar`, `InsetMiniTile`, `ProportionalBar`, `BentoDrillButton` (`↗`), `RotationStepper`, `IPDeltaCompareBox` (`#0D0D14` + `--hatch-pattern-teal`), `RollbackGuardBar`, `DataTable` (`TwoLineEntityCell` + inline RTT health meter), `SlideOverInspector`, `ConfirmDialog`, `WindowLimitSelector`, `Button`.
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
     - **Toolbar:** Title `Cloud & DNS Providers`, Category pill filter (`All` | `VM / IP` | `DNS`), Primary CTA `+ Add Provider` (`#5B40DF → #6D4FF2` pill).
     - **Configured Providers `DataTable` (`16px` `#111118` bento container):** Columns `Name`, `Kind & Source` (`builtin` | `plugin`), `Category` (`vm` | `dns`), `Configured Keys` (key names only, e.g. `api_token`, `zone_id` — zero secret values), `Bound Nodes`, `Updated`, `Actions` (`Rotate Credentials`, `Delete`).
     - **Add Provider `SlideOverInspector` (`480px`, Schema-Driven from `/providers/catalog`, `#171721`):** Category pill tabs (`VM / IP` | `DNS`) → select descriptor bento card (shows `display_name`, `description`, capabilities pills: `Allocate IP`, `Rotate IP`, `Reboot Server`, `Manage DNS`) → dynamically renders `fields[]` (`text`, `password`, `select`, `required`) inside `#0D0D14` `12px` wells.
     - **Rotate Credentials 3-Step Guided `SlideOverInspector` (`520px` — workaround for missing `PATCH /providers/{id}`):**
       - Step 1: Create replacement provider (`POST /api/v1/providers` with pre-filled `kind` and suggested name `cf-main-2026-12`).
       - Step 2: Rebind affected nodes (`PATCH /api/v1/nodes/{id}` for each node referencing old ID, preserving `*_meta`).
       - Step 3: Retire old provider (`DELETE /api/v1/providers/{oldId}`).
   - **Tablet (`1024×768`):** `64px` `FloatingIconRail`; `SlideOverInspector` overlays at `480px`.
   - **Mobile (`390×844`):** `12px`-rounded `#171721` provider cards (`Name + Category + Kind`, `Configured Keys` tags, `44px` `Rotate` / `Delete` pills); `100vw` full-screen Add/Rotate sheets.
4. **Key Information Displayed**
   - Specimen Providers:
     - `hetzner-eu` | `hetzner (builtin)` | `VM / IP` | `Keys: api_token, project` | `2 nodes` | `5d ago`
     - `cf-dns-main` | `cloudflare (builtin)` | `DNS` | `Keys: api_token, zone_id` | `3 nodes` | `12d ago`
     - `manual-dc` | `manual (builtin)` | `VM / IP` | `Keys: none` | `1 node` | `30d ago`
5. **Primary & Secondary Actions**
   - **Primary:** `+ Add Provider` (`POST /api/v1/providers`).
   - **Secondary:** `Rotate Credentials` (launches 3-step guided `SlideOverInspector`); `Delete Provider` (`DELETE /api/v1/providers/{id}`, `ConfirmDialog` warning that bound nodes' `ip_provider_id`/`dns_provider_id` will become `Unbound / NULL`).
6. **Required Design System Components**
   `DataTable`, `Button`, `StatusBadge`, `CatalogDescriptorCard`, `DynamicSchemaForm`, `SlideOverInspector` (`3-step wizard`), `ConfirmDialog`.
7. **Backend Data & Exact API Operations**
   - `GET /api/v1/providers?category=vm|dns` → `ListEnvelope[ProviderDTO]`
   - `GET /api/v1/providers/catalog?category=vm|dns` → `ListEnvelope[ProviderDescriptorDTO]`
   - `GET /api/v1/nodes` → `ListEnvelope[NodeDTO]` (for Bound Nodes count & Step 2 rebinding)
   - `POST /api/v1/providers`, `DELETE /api/v1/providers/{id}`, `PATCH /api/v1/nodes/{id}`.
8. **Supported Interaction States**
   - Empty state (`0` providers, `09 §3`); Partial failure in Step 2 of Rotate Credentials halting Step 3 deletion and offering retry on remaining nodes (`09 §6`); `409` duplicate provider `name` (`09 §7`).
9. **FigCraft Frame Blueprint**
   - **Core Desktop (`1440×900`):** `S13 · Cloud & DNS Providers + Guided Rotate Credentials Drawer`.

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
     - **Header:** Title `Admin Accounts`, subtitle noting flat operator role & step-up reset policy, CTA `+ New Admin` (`#5B40DF → #6D4FF2` pill).
     - **Admins `DataTable` (`16px` `#111118` bento container):** Columns `ID`, `Username` (`(You)` `#9D86FF` pill on current admin), `2FA / TOTP`, `Created At`, `Updated At`, `Actions` (`Reset Password`, `Delete`).
     - **New Admin `ConfirmDialog` / Modal (`20px` radius, `#171721`):** `Username` (`2..64` chars `[a-zA-Z0-9._-]`), `Password` (`12..1024` bytes), `Create Admin`.
     - **Step-Up Reset Password `ConfirmDialog` (`role="alertdialog"`, `20px` radius, `#171721`):** Target header (`Resetting password for sec-admin · Revokes all target sessions`), `New Password` for target, `Your Current Password` (acting admin), `Your TOTP Code` (required if acting admin has 2FA enabled), `Confirm Reset`.
   - **Tablet (`1024×768`):** `64px` `FloatingIconRail`; full `DataTable` fits cleanly.
   - **Mobile (`390×844`):** `12px`-rounded `#171721` admin cards (`Username + 2FA badge`, `Created`, `44px` `Reset Password / Delete` pills).
4. **Key Information Displayed**
   - Specimen Rows:
     - `#1` | `ops-admin (You)` | `2FA Enabled` | `2026-10-01` | `Reset Password` · `Delete [Disabled: Current account]`
     - `#2` | `sec-admin` | `2FA Disabled` | `2026-11-12` | `Reset Password` · `Delete`
5. **Primary & Secondary Actions**
   - **Primary:** `+ New Admin` (`POST /api/v1/admins`); `Reset Password` (`POST /api/v1/admins/{id}/reset-password`).
   - **Secondary:** `Delete Admin` (`DELETE /api/v1/admins/{id}`, `ConfirmDialog`; disabled with tooltip on own row and when `admins.length === 1`).
6. **Required Design System Components**
   `DataTable`, `StatusBadge`, `ConfirmDialog` (`StepUpAuthModal`), `PasswordStrengthInput`, `FormField`, `Tooltip`, `Button`.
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
     - **Tab `general` (`16px` `#111118` bento card):** `profile_title`, `profile_update_hours` (`1..168`), `sub_base_url` (shows amber `InlineAlertBanner` if `sub_base_url_placeholder === true`: *"Subscription base URL uses a placeholder. Set your public HTTPS origin such as https://sub.example.com"*), `sub_prefix` (default `sub`), `Save General Settings` (`Primary` `#5B40DF → #6D4FF2` pill).
     - **Tab `core` (`16px` `#111118` bento card):** `default_fingerprint`, `xhttp_path`, `xhttp_mode`, `x_padding_bytes`, plus 3 expandable calm flat `#0D0D14` monospace template editors (`clash_template`, `singbox_template`, `xray_json_template`, each with live `KiB / 256 KiB` byte budget counter), `Save Core Settings`.
     - **Tab `sub-page` (Split Side-by-Side Bento Workspace on Desktop, `span 6` + `span 6`):**
       - *Left (`50%`, `#111118` `16px` bento):* `title`, `subtitle`, `support_url`, `announcement`, `default_lang` (`en` | `ru`), `default_theme` (`system` | `dark` | `light`), `enabled_apps` checkboxes (`happ`, `v2rayng`, `hiddify`, `streisand`, `shadowrocket`, `clash`), `custom_template_enabled` toggle + `custom_template_html` editor (`<= 256 KiB` flat `#0D0D14` `12px` well, file fallback notice if `using_template_file: true`), pill actions: `Refresh Preview`, `Reset to Defaults`, `Save Page Settings`.
       - *Right (`50%`, `#111118` `16px` bento):* **Sandboxed Live Preview** (`<iframe sandbox="" srcDoc={html} />`) with viewport pill toggle (`Desktop` | `Mobile 390px`) + returned `csp` policy readout.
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
