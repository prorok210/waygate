# 08 — Screen Specifications (Phase E — v5 Visual Refinement)

**Design Direction:** Direction D — *"Obsidian Gradient Bento"* (`64px` floating `FloatingIconRail` capsule as **sole primary section navigation** with `20px` radius & toggleable `220px` flyout; streamlined `60px` sticky `TopPillNavBar` with compact `waygate` mark, active section/context pill, `Search ⌘K`, `ActiveRotationChip`, `SSEHealthPill`, `Notifications` Bell (`2`) opening `Notifications Center`, and `Admin` chip — zero duplicate `DomainTrack`; `#07070A` obsidian canvas with `--bg-canvas-glow`; `#111118`–`#171721` bento panels with `16px`/`20px` radii; `#0D0D14` calm flat input/diff wells; `#5B40DF → #6D4FF2` CTA gradients; `#8B6EFF`/`#9D86FF` electric violet; `#4FD1C5` mint-teal; `#D67BE8` soft orchid; **`Space Grotesk`** display/wordmark/headings + **`Quicksand`** base UI + **`JetBrains Mono`** `tabular-nums` data)  
**Language:** 100% English UI copy, labels, statuses, and specimen data  
**Synthetic Specimen Policy:** All specimen values use RFC 5737 (`192.0.2.0/24`, `198.51.100.0/24`, `203.0.113.0/24`), RFC 3849 (`2001:db8::/32`), ULA (`fd00:db8::/48`), RFC 1918 (`10.250.0.0/24`), and `example.com` only.

---

## 0. Global Authenticated Shell & FigCraft Frame Inventory

### 0.1 Global Authenticated Shell (`S03`–`S17` Shared Frame & `Notifications Center`)
- **Desktop (`1440×900`, `>= 1280px`):**
  - **`FloatingIconRail` (`64px` floating capsule, `12px` outer inset, `20px` radius, `--bg-rail` `#0E0E15`, `1px solid rgba(255,255,255,0.08)` — Sole Primary Section Navigation):**
    - Top slot: Expand/collapse toggle opening a `220px` overlay label flyout drawer (`aria-expanded`).
    - Grouped `40×40px` pill icon buttons (`9999px` radius, `20×20` vector icons, hover/focus tooltips, `aria-current="page"`) matching the **6 top-level sections** in `04-information-architecture.md`:
      1. *Overview:* `Overview` (`S03`, `/`)
      2. *Infrastructure:* `Nodes` (`S04`/`S05`, `/nodes`), `Gateways` (`S07`, `/gateways`), `Providers` (`S13`, `/providers`)
      3. *Chains:* `Chains` (`S06`/`S06b`, `/chains`)
      4. *Users:* `Users & Subscriptions` (`S08`/`S10`, `/users`, with `/subscriptions` filtered/direct deep-link)
      5. *Operations:* `Alerts` (`S11`, `/alerts`, live numeric dot when `active_alerts_count > 0`), `IP Lifecycle` (`S12`, `/ip-lifecycle`), `Audit Log` (`S14`, `/audit`)
      6. *System (bottom-anchored):* `System Settings` (`S17`, `/settings`), `Admin Accounts` (`S16`, `/settings/admins`), `Account Security` (`S15`, `/account`)
    - Active route capsule uses `--accent-cta-gradient` (`#5B40DF → #6D4FF2`) with `#FFFFFF` icon (`5.18:1–6.47:1` WCAG AA) and `--shadow-glow-cta`.
  - **Streamlined `TopPillNavBar` (`60px` sticky height, `--bg-rail` `#0E0E15` — Zero Duplicate `DomainTrack` Pills):**
    - **Left Slot:** Compact `waygate` horizontal lockup (minimalist `W-Ribbon` Brand Mark + **`Space Grotesk`** `waygate` wordmark) + **Active Section / Context Pill** (`--bg-pill-active-gradient` `#1E1938 → #27204A` + `1px solid rgba(157,134,255,0.35)` rim + `#F8FAFC` text, e.g., `Overview · Cluster Overview`, `Infrastructure · Nodes`) — zero 6-tab domain switcher.
    - **Right Quick-Action Cluster (`8px` gap):**
      - **`Search ⌘K` Pill Trigger:** Recessed `#0D0D14` pill trigger (`9999px`) with `⌘K` keycap shortcut for quick navigation across nodes, chains, users, and alerts.
      - **`ActiveRotationChip`** *(conditional)*: Pill indicator rendered whenever an `ip_rotation` is non-terminal (`gated`, `cutting_over`, `verifying`, `rolling_back`, e.g., `Rotation #14 · exit-us-03 · Verifying`), linking directly to `/ip-lifecycle?tab=rotations`.
      - **`SSEHealthPill`**: `Live · 15s` (`#34D399` `6px` dot + freshness timestamp), `Reconnecting…` (`#FBBF24`, `retry: 3000`), or `Polling Fallback` (`#A0A4B8` + `Reconnect` trigger on `503` 64-client cap).
      - **Notifications Circular Trigger (`40×40px`, `9999px`, `overflow: visible` / `clipsContent: false` in FigCraft):** Bell icon + unclipped numeric unread `active_alerts_count` badge (e.g., `2` in `#F87171` on `#311B22` when `> 0`) positioned cleanly at the top-right corner without clipping; toggles **`Notifications Center`** popover/drawer.
      - **Admin Profile Chip (`40px` height, `9999px`):** Avatar badge + `ops-admin` + `2FA On/Off` status dot opening menu (`Account Security`, `Admin Accounts`, `Sign Out`).
  - **`Notifications Center` Popover / Drawer (`TopPillNavBar` Bell Trigger):**
    - **Desktop/Tablet:** `380px–420px` floating popover (`16px` radius, `--bg-elevated` `#171721`, `1px solid rgba(255,255,255,0.14)`, `--shadow-overlay`).
    - **Mobile (`390×844`):** Bottom sheet / drawer (`100vw`, `16px` top radius, drag handle, `>= 44×44px` tap targets).
    - **Content:** Header (`Notifications` in `Space Grotesk` + `2 Active` pill + `SSE Live` badge + strictly centered `32×32px` `Btn/Close` + filter tabs `All | Firing | System`), backend-grounded cards (`alert_events` / `alert_transition` SSE such as firing `node_unreachable` / `ip_probe_failed` with severity, node name, RFC 5737 IP, relative timestamp, `Mute 1h` / `Inspect` quick actions, plus active/completed `ip_rotations` or node config sync cards), footer (`View all in Alerts ↗` → `S11` + `Notification Settings` → `S17?tab=telegram`), and empty state (`"All clear · No active alerts"`).
  - **Main Workspace Canvas (`flex: 1`, `~1310px` workspace at `1440px`, `max-width: 1600px`, `24px` outer padding, `16px`–`20px` bento card gap, asymmetric 12-column grid, `scroll-padding-top: 76px`).**
  - **Contextual `SlideOverInspector` (`480px` default including Subscription Delivery Drawer, or `560px` wide right overlay for config diff, `16px` left radius, `--bg-elevated` `#171721`, `1px solid rgba(255,255,255,0.14)` rim, `--shadow-overlay`, `rgba(4,4,8,0.72)` scrim):** Used for non-blocking inspection (`S06` probe timeline, `S08`/`S10` `480px` Subscription Delivery Drawer, `S13` credential rotation, `S14` audit `meta` JSON).
- **Tablet (`1024×768`, `768px–1279px`):** Retains the exact `64px` `FloatingIconRail` capsule (sole primary section nav, zero shell jump, hover/tap `220px` overlay flyout) + streamlined `60px` `TopPillNavBar` (compact `waygate` logo + active context pill + `Search ⌘K` + `SSEHealthPill` + `Notifications` Bell popover + `Admin` chip) + `20px` outer padding + `8-col` bento grid (`16px` gap); `SlideOverInspector` opens at `480px` overlay (`max-width: calc(100vw - 80px)`).
- **Mobile (`390×844`, `< 768px`):** `56px` compact top bar (`Menu` drawer button + concise screen title + SSE status dot + `Notifications` Bell opening bottom sheet/drawer + Admin button) + `280px` slide-over nav drawer (6 sections) + optional 4-item quick-triage bottom pill bar (`Overview`, `Nodes`, `Users`, `Alerts`) with `>= 44×44px` tap targets (`env(safe-area-inset-*)`); `1-col` bento stack (`12px` outer padding, `12px` gap); `SlideOverInspector` expands to `100vw` full-screen sheet (`overscroll-behavior: contain`).

### 0.2 FigCraft Frame Blueprint Matrix (v5)
Every screen maps to concrete FigCraft artboards organized into three tiers (`06 §4.3`, `07 §3`, `11 §2`):
1. **Core High-Detail Desktop Frames (`1440×900`, `1280×800` for `P01`):** `S00` (`App Boot & Session Loading`), `S01` (clean auth card, no `HealthFooter`), `S02`, `S03` (streamlined `TopPillNavBar` + asymmetric bento + open `Notifications Center` Popover showcase), `S04`, `S05` (non-overlapping `SubHeaderStrip` & `InfraSubContext`, `2×2` `MetricAreaChart`, `CodeDiffWorkbench` with WCAG AA syntax highlighting), `S06` (Chains inventory `DataTable` + selected flat `TransitPatchbay` + `ProbeRow` without latency bar + centered buttons), `S06b` (`Create Chain` dedicated hop-composer modal/overlay with centered `16×16` `Icon/Close` inside `32×32` `Btn/Close`), `S07`, `S08`/`S10` (unified Users & Subscriptions with expandable nested subscriptions beneath user row + `480px` right Subscription Delivery Drawer), `S09`, `S11` (`S11a` Events & `S11b` Rules/Mutes), `S12` (`RotationStepper` & Checks), `S13`, `S14`, `S15`, `S16`, `S17` (`S17a` General/Core & `S17b` Sub-Page Live Preview), `P01`.
2. **Responsive Tablet & Mobile Frames:**
   - **Tablet (`1024×768`):** `S03` Cluster Overview (`8-col` bento), `S05` Node Config Workbench (tabbed `Candidate / Editor | Live Deployed | Unified Diff` with syntax highlighting), `S06` Chains (`WrappingPatchbay` `2-Lane Tablet Wrap` with **smooth curved cubic Bezier connectors**, directional arrowheads behind opaque ping pills, `ProbeRow` without latency bar, and strictly centered `Btn/Probe Chain` `"Probe Selected"`), `S12` IP Rotations Stepper.
   - **Mobile (`390×844`):** `S00` App Boot, `S01` Sign In, `S03` Cluster Overview (`56px` bar + `1-col` bento stack + `Live Fleet` pill rows) + `Notifications Center` Mobile Bottom Sheet/Drawer, `S04` Nodes Pill-Row Cards, `S05` Node Detail & Quick Actions, `S06` Vertical Stepped Pipeline (top-to-bottom continuous arrows behind opaque ping pills), `S08`/`S10` Accordion User Cards (expanding nested subscription mini-cards) + `100vw` Delivery & QR Full-Screen Sheet, `S11` Mobile Incident Triage, `P01` Mobile Subscription Portal (`390×844` primary end-user viewport).
3. **State & Motion Variant Frames (`1440×900`):**
   - `S00`: Boot Connection Error (`Control plane unreachable · Retry`).
   - `S01`: Rate-limited `429` countdown + `503 auth_busy` state.
   - `S03`: Initial loading bento skeleton + fresh-cluster empty state (`0` nodes, zero fake curves) + SSE `Polling Fallback` banner + `Notifications Center` Empty State (`All clear · No active alerts`).
   - `S05`: `apply_error` detached failure banner + `reveal_secrets=true` unmasked lock banner + `hostinfo` `502` degraded state.
   - `S06`: **`S06 · Chains — Live Transit & Hop Reorder Motion`** (drag-reorder ghost card, destination drop slot highlight, smooth Bezier curve reflow, animated transit pulse/packet keyframes).
   - `S06b`: Chain reconcile rollback-confirmed alert + HAProxy invalid placement validation highlight.
   - `S10`: `409 subscription_inactive` preview card inside `SubscriptionDeliveryCard`.
   - `S12`: IP Rotation `verifying` with Rollback armed + `502` failed verify state.
   - `S15`: Mandatory 8 Recovery Codes acknowledgment modal.
   - `S16`: Step-Up Password Reset modal + Last-Admin disabled delete tooltip.
   - `P01`: Inactive (`expired`/`limited`) consumer status page.

---

## Screen Specifications (`S00`–`S17`, `P01`)

---

## `S00` — App Boot & Session Loading (`/` Pre-Auth Boot Gate)

1. **Purpose & Mental Model**
   Verify control-plane reachability (`GET /api/v1/health`) and existing session validity (`GET /api/v1/auth/me`) during cold app startup before rendering either `S01 · Sign In` or `S03 · Cluster Overview`, preventing authenticated chrome (`FloatingIconRail` / `TopPillNavBar`) from flashing to unauthenticated visitors.
2. **Primary User & Auth Context**
   Cold-load visitor on `admin_listen` (`127.0.0.1:8090` or private `wg0` proxy) before auth resolution completes. Preserves deep-link target (`returnUrl`) in memory.
3. **Layout & Information Hierarchy**
   - **Desktop (`1440×900`):** Deep obsidian `#07070A` canvas with subtle ambient violet/teal atmospheric glow (`--bg-canvas-glow`, zero `FloatingIconRail` or `TopPillNavBar`). Centered stacked brand lockup: minimalist `W-Ribbon` Brand Mark (`64px`, `#7B61FF → #4FD1C5` gradient) + `waygate` wordmark set in **`Space Grotesk`**, a thin Direction D gradient progress bar (`220px × 3px`, `#7B61FF → #4FD1C5` fill over `#171721` track), concise two-phase boot status (`"Connecting to control plane…"` → `"Verifying session…"` in `Quicksand` `#A0A4B8`), and subtle bottom version/health status pill (`v1.4.2 · embedded`) populated from `GET /api/v1/health`.
   - **Tablet (`1024×768`) & Mobile (`390×844`):** Identical centered stacked lockup, `200px` gradient progress bar, and concise status text inside safe viewport insets (`44×44px` minimum `Retry` CTA on error).
4. **Key Information Displayed**
   - Brand stacked lockup (`W-Ribbon` Brand Mark + `Space Grotesk` `waygate` wordmark).
   - Boot step message: `Connecting to control plane…` → `Verifying session…`.
   - Subtle bottom health/build indicator (once `/api/v1/health` responds): `Healthy · v1.4.2 · embedded`.
5. **Primary & Secondary Actions**
   - **Automatic (Normal Boot):** Sequential `GET /api/v1/health` → `GET /api/v1/auth/me` → redirect to `returnUrl` / `S03` (`200`) or `S01` (`401`).
   - **Error State Action (`Control plane unreachable`):** Primary **`Retry`** pill CTA (`--accent-cta-gradient` `#5B40DF → #6D4FF2`) re-running the health + session probe.
6. **Required Design System Components**
   `BrandLogoStacked` (`W-Ribbon` + `Space Grotesk`), `GradientProgressBar`, `InlineAlertBanner` (error mode), `Button` (`Primary` `Retry`).
7. **Backend Data & Exact API Operations**
   - `GET /api/v1/health` → `HealthResponse` (`status`, `version`, `commit`, `web_embedded`)
   - `GET /api/v1/auth/me` → `MeResponse` (`200` → hydrate `admin` + `csrf_token`, open SSE, enter `S03`; `401` → save `returnUrl` and route to `S01`).
8. **Supported Interaction States**
   - Phase 1 (`Connecting to control plane…`); Phase 2 (`Verifying session…`); **Boot Connection Error** (`Control plane unreachable · Retry` when `/api/v1/health` times out or returns `502`/`503`, `09 §1.2`); Reduced-motion static indicator (`@media (prefers-reduced-motion: reduce)`).
9. **FigCraft Frame Blueprint**
   - **Core Desktop (`1440×900`):** `S00 · App Boot & Session Loading — Desktop`.
   - **Responsive & State Variant:** `S00 · Boot Connection Error & Mobile Adaptation`.

---

## `S01` — Sign In (`/login`)

1. **Purpose & Mental Model**
   Provide a fast, distraction-free, hardened authentication gate into the isolated Admin Console (`admin_listen`) with transparent rate-limit or Argon2id saturation feedback (control-plane health/version having already been verified in `S00`).
2. **Primary User & Auth Context**
   Unauthenticated operator on `admin_listen` (`127.0.0.1:8090` or private `wg0` proxy). Entered from `S00` when `GET /api/v1/auth/me` returns `401` (preserving intended `returnUrl`).
3. **Layout & Information Hierarchy**
   - **Desktop (`1440×900`):** Centered single-column obsidian bento auth card (`420px` wide, `20px` radius `radius/xl`, `--bg-surface` `#111118`, `1px` `--border-hero-gradient` rim, `32px` padding) on `--bg-canvas` `#07070A` with `--bg-canvas-glow` ambient wash (no `FloatingIconRail`, no `TopPillNavBar`, and **no `HealthFooter`**). Top: horizontal `waygate` brand lockup (`W-Ribbon` Brand Mark + **`Space Grotesk`** `waygate` wordmark) + `Control Plane Console` subtitle + `admin.example.com` pill. Body: `Username` input (`#0D0D14` `12px` well, `#626780` border), `Password` `SecretInput` (show/hide toggle), `InlineAlertBanner` slot, and full-width `Sign In` pill CTA (`--accent-cta-gradient` `#5B40DF → #6D4FF2`, `#FFFFFF` label).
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
   - **Core Desktop (`1440×900`):** `S01 · Sign In — Desktop (Clean Auth Card, No HealthFooter)`.
   - **Responsive Mobile (`390×844`):** `S01 · Sign In — Mobile`.
   - **State Variant (`1440×900`):** `S01 · Rate Limited (429) & Auth Busy (503)`.

---

## `S02` — Two-Factor Challenge (`/login/totp`)

1. **Purpose & Mental Model**
   Complete the second authentication factor (`6-digit TOTP` or one-time `recovery code`) using the ephemeral 5-minute in-memory `challenge_token` issued by `S01`.
2. **Primary User & Auth Context**
   Operator in **TOTP Challenge** context (ephemeral `challenge_token` in memory only; never persisted to `localStorage`/`sessionStorage`). If `challenge_token` is absent (e.g., page refresh), immediately redirect to `S01`.
3. **Layout & Information Hierarchy**
   - **Desktop (`1440×900`):** Centered `400px` obsidian bento card (`20px` radius, `#111118`, `1px` `--border-hero-gradient` rim) matching `S01` shell. Header (`Two-Factor Verification` + username pill `ops-admin`), `6-digit code` monospace input inside `#0D0D14` `12px` well (autofocused, `autocomplete="one-time-code"`), mode switch link (`Use a recovery code instead` ↔ `Use authenticator code`), primary `#5B40DF → #6D4FF2` pill CTA, and `Back to Sign In` ghost pill.
   - **Tablet (`1024×768`):** Identical `400px` centered bento card.
   - **Mobile (`390×844`):** `366px` full-width card with `inputMode="numeric"` for TOTP mode and `inputMode="text"` for recovery-code mode (`44px` tap targets).
4. **Key Information Displayed**
   - Challenge context: `Verifying session for ops-admin`.
   - Code input: `482910` (TOTP mode, `JetBrains Mono` spaced digits) or `ABCD-EFGH` (Recovery mode).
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
   - **Core Desktop (`1440×900`):** `S02 · Two-Factor Challenge — Desktop` (showing TOTP mode + recovery toggle).

---

## `S03` — Cluster Overview (`/`)

1. **Purpose & Mental Model**
   Provide an immediate Finity + Monty + Modern CRM-inspired asymmetric bento command center for the VPN fleet: *"Are my nodes and proxy cores healthy, are any alerts firing right now, and how much live user traffic is flowing compared to trailing baselines?"*
2. **Primary User & Auth Context**
   Authenticated Admin (`S03`–`S17` flat admin access) inside `AppShell` (`64px` `FloatingIconRail` + `60px` `TopPillNavBar`).
3. **Layout & Information Hierarchy (Asymmetric 12-Col Bento Grid, `16px` gap)**
   - **Desktop (`1440×900`):**
     1. **`SubHeaderStrip`:** Left: Breadcrumb `Overview > Cluster Overview` (`Meta/12`), title `Cluster Overview` (`Display/24`), and freshness timestamp `Updated 17:54:15 UTC · SSE Live 15s` (`Mono/12` `#8B8FA3`). Right pill controls (`8px` gap): `Filters (2)` (`Button/Primary` `--accent-cta-gradient` pill filtering fleet status/core), time-range pill chips (`1h` | `6h` | `24h` | `7d`), `Run IP Checks` (`Button/Secondary` pill), and `+ Add Node` (`Button/Primary` `#5B40DF → #6D4FF2` pill).
     2. **Bento Row 1 — 4-Card `KPICard` Strip (`4 × span 3`, `16px` radius):**
        - **Card 1 (`span 3`) — `Active Nodes` (Default `#111118` + `BentoDrillButton` `↗` → `/nodes`):** Split-weight **`3`** `/ 4` (`↑ 75% online` `#34D399` on `#102C26`) + 3-row breakdown (`Xray Up: 2` · `HAProxy Up: 1` · `Degraded/Down: 1`).
        - **Card 2 (`span 3`) — `Net Throughput` (Active `IN CHART` Gradient Card `--bg-kpi-active-gradient` `#4730B8 → #5B40DF` + top-right `IN CHART` pill `#18123A` + `BentoDrillButton` `↗` → `/nodes/2?tab=overview`):** Split-weight **`64.6`** `Mbps` (`↑ +14.2%` `#34D399` on `#102C26`) + 3-row breakdown (`15m avg: 61.4 Mbps` · `1h avg: 56.6 Mbps` · `24h avg: 52.1 Mbps` in `#EDE9FE`). *Clicking any KPI card switches which metric drives `MetricAreaChart` below.*
        - **Card 3 (`span 3`) — `Active Subscriptions` (Default `#111118` + `BentoDrillButton` `↗` → `/subscriptions`):** Split-weight **`62`** `/ 68` (`+91% active` `#34D399` on `#102C26`) + 3-row breakdown (`Active Users: 34 / 48` · `Limited: 4` · `Expired: 2`).
        - **Card 4 (`span 3`) — `Firing Alerts` (Default `#111118` + `BentoDrillButton` `↗` → `/alerts?tab=events&state=firing`):** Split-weight **`2`** `Firing` (`1 Critical` `#F87171` on `#311B22`) + 3-row breakdown (`Critical: 1` · `Warning: 1` · `Active Mutes: 1`).
     3. **Bento Row 2 (`span 8 + span 4`, `20px` hero radii):**
        - **Left (`span 8`) — Tabbed `MetricAreaChart` Hero (`#111118`, `20px` radius, `BentoDrillButton` `↗` → `/nodes/2?tab=overview`):**
          - Header: `Telemetry Dynamics` (`Heading/16`), node context chip (`core-de-02`), **pill-tab metric switcher** (`CPU %` | `Net Throughput` *(active, synced with `IN CHART` KPI)* | `Active Users` | `RAM`), and clickable series legend (`#8B6EFF` solid `RX / Primary` | `#4FD1C5` dashed `4 3` `TX / Secondary`).
          - Smooth cubic-bezier dual-series inline SVG area chart (`#8B6EFF` `32% → 0%` vertical gradient fill; `#4FD1C5` dashed `4 3` `26% → 0%` fill) with subtle **`45°` diagonal SVG hatch** (`--hatch-pattern-violet`) on the active/divergent comparison window (`17:30–17:54 UTC`), crisp **horizontal dashed baseline markers** (`24h Baseline · 52.1 Mbps` in `Mono/12`), glowing active point (`#9D86FF` + `#07070A` core) with vertical dashed crosshair, and floating `#171721` **comparison tooltip** (`17:45 UTC · Current: 64.6 Mbps · Baseline: 52.1 Mbps · ↑ +24.0% vs baseline`), plus `xray_up` bottom status strip and accessible data-table toggle.
        - **Right (`span 4`) — Incident & Delivery Spotlight (`--bg-hero-gradient` + `--border-hero-gradient`, `20px` radius, `BentoDrillButton` `↗` → `/alerts`):**
          - Header (`Cluster Health & Delivery`) + two nested **`InsetMiniTile`s** (`1 Critical · xray_down` | `1 Warning · cpu_high`), decorative `#9D86FF` arc (`aria-hidden="true"`), `Triage Firing Alerts` pill CTA, and `ProportionalBar` subscription status breakdown (`Active · 91%` `#8B6EFF`, `Limited · 6%` `#FBBF24`, `Expired · 3%` `#A0A4B8`).
     4. **Bento Row 3 (Asymmetric `5 + 3 + 4` Split, `16px` radii):**
        - **Left (`span 5`) — `Live Fleet` Bento List (`#111118`, `16px` radius, `BentoDrillButton` `↗` → `/nodes`):**
          - Header (`Live Fleet`, filter pills `All Nodes (4)` | `Enabled (4)`).
          - `12px`-rounded `#171721` pill rows (`8px` gap) using **`TwoLineEntityCell`** (Line 1: `edge-eu-01` `#F8FAFC`; Line 2: `192.0.2.10 · wg0 10.250.0.10` `Mono/12` `#A0A4B8`), `Core` badge (`Icon/CoreXray` `#4FD1C5` / `Icon/CoreHaproxy` `#D67BE8`), **inline `4px` horizontal CPU/load meter** + `tabular-nums` `CPU %` / `Net RX-TX`, `Sync` + `Status` badges, and quick `Sync` / `Restart` pill icon buttons.
        - **Center (`span 3`) — Fleet Core & Status Split (`RingGauge`, `#111118`, `16px` radius, `BentoDrillButton` `↗` → `/nodes`):**
          - SVG donut/ring (`<= 5` segments: `#8B6EFF` `Xray (3)`, `#4FD1C5` `HAProxy (1)`), centered split-weight numeral (`4` `Nodes`), `ProportionalBar` strips (`Xray 75%` / `HAProxy 25%`), and two nested `InsetMiniTile`s (`In Sync: 3` | `Drifted: 1`).
        - **Right (`span 4`) — `Recent Alert Transitions (SSE)` Bento (`#111118`, `16px` radius, `BentoDrillButton` `↗` → `/alerts?tab=events`):**
          - `12px`-rounded `#171721` pill rows using `TwoLineEntityCell` (`xray_down` + `exit-us-03 · 203.0.113.77 · 17:52:00 UTC`), inline `Mute 1h` pill CTA, and `SegmentedQuotaBar` cluster CPU/headroom bar.
   - **Tablet (`1024×768`):** `64px` `FloatingIconRail` + `60px` `TopPillNavBar` + `SubHeaderStrip` + `8-col` bento grid (`16px` gap): Row 1 arranges `4 × span 4` (`2×2` KPI strip preserving the `IN CHART` gradient card + `↗` buttons); Row 2 shows full-width `span 8` tabbed `MetricAreaChart` above `span 4` Incident/Delivery Hero Card + `span 4` `RingGauge`; Row 3 shows `span 8` `Live Fleet` pill list above `span 8` `Recent Alert Transitions`.
   - **Mobile (`390×844`):** `56px` compact top bar + `280px` slide-over nav drawer + 4-item quick-triage bottom pill bar; compact `SubHeaderStrip`; `1-col` bento stack (`12px` gap): Incident Hero Card (if firing alerts `> 0`) → `2×2` or stacked `KPICard`s (`IN CHART` card first, `44×44px` hit wrappers on `↗`) → tabbed `MetricAreaChart` (`180px` height) → `Live Fleet` `12px`-rounded `#171721` pill cards (`TwoLineEntityCell` + inline meter + `44×44px` `Sync`/`Inspect` pills) → `RingGauge`.
4. **Key Information Displayed**
   - Fleet KPIs from `MetricsSummaryResponse`: `total_users: 48`, `active_users: 34`, `total_subscriptions: 68`, `active_subscriptions: 62`, `active_alerts_count: 2`.
   - Specimen Node Rows (`TwoLineEntityCell`):
     - `edge-eu-01` (`192.0.2.10 · wg0 10.250.0.10`) | `haproxy` | `14.2%` | `0.6 / 2.0 GiB` | `48.1 / 48.3 Mbps` | `Relay` | `In Sync` | `Up`
     - `core-de-02` (`198.51.100.42 · wg0 10.250.0.11`) | `xray` | `26.4%` | `1.4 / 4.0 GiB` | `64.2 / 65.0 Mbps` | `31` | `In Sync` | `Up`
     - `exit-us-03` (`203.0.113.77 · wg0 10.250.0.12`) | `xray` | `—` | `—` | `—` | `0` | `Drifted` | `Unreachable`
     - `relay-jp-04` (`198.51.100.88 · wg0 10.250.0.13`) | `xray` | `91.8%` | `3.1 / 4.0 GiB` | `35.9 / 38.6 Mbps` | `17` | `In Sync` | `Degraded`
   - Specimen Alert Transitions: `Critical · xray_down · exit-us-03 (203.0.113.77) · Fired 17:52:00 UTC`, `Warning · cpu_high · relay-jp-04 (198.51.100.88) · Fired 17:50:15 UTC`.
5. **Primary & Secondary Actions**
   - **Primary:** Click KPI card body to switch `IN CHART` metric; click any `↗` `BentoDrillButton` or node pill row → target screen (`/nodes/:id`, `/subscriptions`, `/alerts`); `+ Add Node` → opens Node Onboarding `SlideOverInspector` (`S04`).
   - **Secondary:** `Filters (N)` popover (filter fleet/alerts by core/status); `Mute 1h` on `Recent Alert Transitions` → opens Quick Mute `ConfirmDialog` (`POST /api/v1/alerts/mutes`); `Sync All` / row quick actions `Sync` (`POST /nodes/{id}/sync`) and `Restart` (`POST /nodes/{id}/restart`, requires `ConfirmDialog`); `Run IP Checks` (`POST /api/v1/ip/checks/run`); switch `MetricAreaChart` metric tabs or range (`1h`–`7d`).
6. **Required Design System Components**
   `AppShell` (`FloatingIconRail` + streamlined `TopPillNavBar`), `NotificationsCenter` (Bell popover/drawer), `SubHeaderStrip`, `KPICard` (`Default` + `InChartActive`), `BentoDrillButton` (`↗`), `InsetMiniTile`, `ProportionalBar`, `MetricAreaChart` (tabbed + hatched + baseline + comparison tooltip), `RingGauge`, `SegmentedQuotaBar`, `DataTable` (`BentoPillList` + `TwoLineEntityCell` + inline load meter), `StatusBadge` (triple-encoded), `Button` (`Primary`, `Secondary`, `IconOnly`), `ConfirmDialog`, `QuickMuteModal`.
7. **Backend Data & Exact API Operations**
   - `GET /api/v1/metrics/summary` → `MetricsSummaryResponse`
   - `GET /api/v1/nodes` → `ListEnvelope[NodeDTO]`
   - `GET /api/v1/metrics/timeseries?node_id={id}&range=1h|6h|24h|7d` → `MetricsTimeseriesResponse` (for default-selected node `core-de-02`)
   - `GET /api/v1/alerts/events?state=firing&limit=50` → `ListEnvelope[AlertEventDTO]`
   - `GET /api/v1/events/stream` (`metric_tick`, `node_status`, `alert_transition`)
   - `POST /api/v1/alerts/mutes`, `POST /api/v1/nodes/{id}/sync`, `POST /api/v1/nodes/{id}/restart`, `POST /api/v1/ip/checks/run`.
8. **Supported Interaction States**
   - Initial bento skeleton (`09 §1`); Fresh cluster empty state (`0` nodes CTA, `0` fake metrics/charts, `09 §3`); `Notifications Center` Popover/Drawer (`All | Firing | System` + `"All clear · No active alerts"` empty state, `09 §2.1`); `600ms` hairline violet/emerald row wash on SSE `node_status`/`alert_transition` (`09 §11`); `Polling Fallback` banner in `TopPillNavBar` when SSE hits `503` 64-client cap (`09 §6, §11`); `502 node_unreachable` inline error on row Sync/Restart (`09 §6`).
9. **FigCraft Frame Blueprint**
   - **Core Desktop (`1440×900`):** `S03 · Cluster Overview — Desktop (Streamlined TopBar + IN CHART KPI + Hatched MetricAreaChart + ↗ Bento)` + `Notifications Center — Desktop Popover (380–420px)`.
   - **Responsive Tablet (`1024×768`):** `S03 · Cluster Overview — Tablet (8-Col Bento)`.
   - **Responsive Mobile (`390×844`):** `S03 · Cluster Overview — Mobile (1-Col Stack)` + `Notifications Center — Mobile Bottom Sheet/Drawer`.
   - **State Variant (`1440×900`):** `S03 · Empty Cluster (0 Nodes), Notifications Empty State & SSE Polling Fallback`.

---

## `S04` — Nodes Inventory (`/nodes`)

1. **Purpose & Mental Model**
   Maintain the complete registry of managed Linux hosts (`xray` and `haproxy`), inspect onboarding readiness (`agent_addr`, public IPs, mTLS/sync status, bound providers), filter enabled/disabled nodes, and onboard new nodes with generated X25519 REALITY keys.
2. **Primary User & Auth Context**
   Authenticated Admin inside `AppShell` (`Infrastructure` section active in `FloatingIconRail` and `TopPillNavBar` context pill).
3. **Layout & Information Hierarchy**
   - **Desktop (`1440×900`):**
     - **`SubHeaderStrip` & `InfraSubContext` (Strict Non-Overlapping Layout):** `>= 16px` below `TopPillNavBar`; Row 1 aligns Breadcrumb (`Infrastructure > Nodes`) on the left with `InfraSubContext` (`Nodes | Gateways | Providers`) on the right (`>= 16px` gap, zero collision); Row 2 presents `Nodes` (`Display/24` `Space Grotesk`), Pill Filter (`All` | `Enabled` | `Disabled` mapped to `?enabled=`), Pill Search input (`#0D0D14` `12px` well, client-side filter by name/IP/domain), and Primary CTA `+ Add Node` (`#5B40DF → #6D4FF2` pill).
     - **Inventory `DataTable` (`16px` `#111118` bento container, flat `#171721` `40px` header, `36–40px` crisp rows — zero background gradient):** Columns `Node Name & Domain`, `Core`, `Agent (mTLS)`, `Public IPv4 / IPv6`, `Transport / Ports`, `Providers`, `State & Sync`, `Actions`.
     - **Onboarding `SlideOverInspector` (`520px` right drawer on `+ Add Node`, `#171721`, `16px` left radius, `#0D0D14` `12px` inputs):**
       - Section 1: Core Driver & Identity (`core_type` selector from `/api/v1/cores`: `xray` or `haproxy`; `name`, `agent_addr`, `wg_ip`, `enabled`).
       - Section 2: Public Addressing (`public_ipv4`, `public_ipv6`, `publish_ipv6`, `public_domain`, `host_label_base`).
       - Section 3 (Xray only): REALITY & Ports (`direct_port: 8443`, `transit_port: 8444`, `cover_tls_port: 9443`, `exit_sni_mux`, `reality_mode: self_steal|external`, `reality_sni`, `reality_dest`, `client_transport: xhttp|vision` with explicit info note for `ws/grpc/httpupgrade` via `S05?tab=config`, `transit_transport: xhttp|vision`, plus **Generate REALITY Keypair** secondary pill CTA calling `POST /nodes/reality-keygen`).
       - Section 4: Provider Binding (`ip_provider_id`, `ip_provider_meta`, `dns_provider_id`, `dns_provider_meta`).
   - **Tablet (`1024×768`):** `64px` `FloatingIconRail`; horizontal scroll inside table frame with sticky `Node Name` and pinned `Actions` column; `480px` onboarding `SlideOverInspector`.
   - **Mobile (`390×844`):** Pill filters + search stacked; Node `12px`-rounded `#171721` cards (`Name + Core + Status`, `Public IPv4 + Ports`, and `44px` `Inspect / Sync / Restart` pills); `+ Add Node` opens `100vw` full-screen sheet.
4. **Key Information Displayed**
   - Specimen rows:
     - `edge-fra-01` (`fra01.example.com`) | `Xray (VLESS)` (`managed`) | `https://10.250.0.11:9223` | `192.0.2.10` / `2001:db8:10::10` | `xhttp · :8443 / :8444` | `Hetzner + Cloudflare` | `Enabled · Up`
     - `relay-nl-02` (`nl02.example.com`) | `HAProxy` (`template`) | `https://10.250.0.12:9223` | `198.51.100.42` | `TCP/SNI · :443` | `Manual` | `Enabled · Up`
     - `spare-jp-04` (`jp04.example.com`) | `Xray (VLESS)` (`managed`) | `https://10.250.0.14:9223` | `203.0.113.90` | `vision · :8443` | `Unbound` | `Disabled`
   - Keypair specimen in Onboarding Drawer: `reality_public_key: "X25519_PUB_KEY_EXAMPLE_BASE64"`, `reality_short_id: "a1b2c3d4e5f67890"`, `reality_private_key: "[Generated · Write-Only]"`.
5. **Primary & Secondary Actions**
   - **Primary:** `+ Add Node` (`POST /api/v1/nodes`); Click row → `/nodes/:id` (`S05`).
   - **Secondary:** `Generate Keypair` (`POST /api/v1/nodes/reality-keygen`); Row menu: `Sync` (`POST /nodes/{id}/sync`), `Restart` (`POST /nodes/{id}/restart`, `ConfirmDialog`), `Enable/Disable` (`PATCH /nodes/{id}`), `Delete` (`DELETE /nodes/{id}`, `ConfirmDialog` warning about chain references).
6. **Required Design System Components**
   `DataTable` (`DenseTable` & `BentoPillList`), `Button`, `StatusBadge` (`Node`, `Sync`, `Core`), `SlideOverInspector`, `FormField`, `TextInput`, `Select`, `SecretInput`, `KeyValueMetaEditor` (with secret-key guard), `ConfirmDialog`.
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
   - **Core Desktop (`1440×900`):** `S04 · Nodes Inventory & Add Node Drawer`.
   - **Responsive Mobile (`390×844`):** `S04 · Nodes Pill-Row Cards — Mobile`.

---

## `S05` — Node Detail & Telemetry (`/nodes/:id`)

1. **Purpose & Mental Model**
   Unified single-node engineering workbench combining live `MetricAreaChart` telemetry, mTLS certificate health, host OS diagnostics, multi-core config authoring (`managed`/`template`/`raw`) on calm flat `#0D0D14` `CodeDiffWorkbench` panes, referencing chains, and IP health/quick rotation.
2. **Primary User & Auth Context**
   Authenticated Admin inside `AppShell` (`Infrastructure` section active in `FloatingIconRail` and `TopPillNavBar` context pill). Deep-linkable tabs: `?tab=overview|host|config|chains|ip`.
3. **Layout & Information Hierarchy**
   - **Desktop (`1440×900`):**
     - **Persistent Node `SubHeaderStrip` & `InfraSubContext` (Strict Non-Overlapping Vertical/Horizontal Geometry, `16px` radius `#111118`):**
       - Sits `>= 16px` below `TopPillNavBar` (`60px`) with strict vertical stacking (`gap: 12px`, zero negative `y` offsets or overlapping text):
       - *Row 1 (Context & Sub-Navigation):* Left Breadcrumb (`Infrastructure > Nodes / core-de-02 / Core Config`) separated by `>= 16px` horizontal gap from **`InfraSubContext`** pill track (`Nodes | Gateways | Providers`) — never colliding with `TopPillNavBar` or the node `H1`.
       - *Row 2 (Title & Header Actions):* Left: Node `H1` (`core-de-02` / `edge-fra-01` in **`Space Grotesk`** `Display/24`), freshness caption (`Updated 17:54:15 UTC · SSE Live 15s`), Core & Mode pills (`Xray (VLESS)` `#4FD1C5` · `managed`), Public IPv4 (`192.0.2.10` `JetBrains Mono`), and triple-encoded `StatusBadge`. Right: aligned pill actions (`Sync (60s)` `Primary`, `Restart Core` `Secondary`, `Reboot VM` `Secondary`, `Delete` `Danger` outline).
     - **Horizontal Pill Tab Bar (`role="tablist"`):** `Overview` | `Host Diagnostics` | `Core & Config` | `Referencing Chains (2)` | `IP & Providers`.
     - **Tab `overview`:**
       - Top 3-card `16px` bento grid (`span 4` each, each with top-right `BentoDrillButton` `↗`): `Core & Sync Status` (`↗` → `?tab=config`, featuring 4 nested **`InsetMiniTile`s** for `CPU 26.4%`, `RAM 1.4/4.0 GiB`, `Users 31`, `Hash 8f3a9c12`), `mTLS Agent Certificate` (`↗` → `?tab=host`, `status`, `subject_cn`, `serial`, `not_after`, `days_left` warning `< 14d` + `ProportionalBar` validity meter), `Bound Providers` (`↗` → `?tab=ip`, `ip_provider`, `dns_provider` + metadata).
       - Time-Range Pill Switcher (`1h` | `6h` | `24h` | `7d`) + `2×2` grid (`span 6` each) of tabbed `MetricAreaChart` bento cards (`CPU %` `#8B6EFF`, `Memory GiB` `#4FD1C5`, `Network RX/TX Mbps` dual-series `#8B6EFF` solid + `#4FD1C5` dashed `4 3`, `Active Users & Load1`), each featuring `45°` diagonal SVG hatch on active/divergent comparison windows, horizontal dashed baseline markers (`24h avg`), and floating comparison tooltips with semantic delta pills.
     - **Tab `host`:** Live `hostinfo` banner (`Fetched live via mTLS :9223` + `Refresh Host Info` pill) → OS/Kernel/Arch/Uptime/TCP Congestion (`bbr`) bento strip, `SegmentedQuotaBar`s & `ProportionalBar`s for CPU/RAM/Swap, Disk Mounts flat `DataTable`, Network Interfaces flat `DataTable` (`eth0`, `wg0` with `TwoLineEntityCell`), Active Socket Counters (`InsetMiniTile`s for `TCP`, `UDP`, `TIME_WAIT`, `Total`).
     - **Tab `config` (`CodeDiffWorkbench` inside `16px` `#111118` bento frame — ZERO gradients on code/diff panes):**
       - `48px` Header Bar (`--bg-elevated` `#171721`): `core_type` (`xray` | `haproxy`), `config_mode` pill selector (`managed` | `template` | `raw`), `StatusBadge` (`In Sync` vs `Drifted`), truncated SHA hashes (`Rendered: 8f3a9c12` vs `Deployed: 8f3a9c12`), `Reveal Secrets` lock toggle (`reveal_secrets=false|true`), `Copy`, `Validate`, and `Reset to Managed` pill.
       - Editor & Diff Wells (calm flat `#0D0D14` `12px`-radius monospace wells with WCAG AA syntax highlighting): Structured core driver fields from `GET /api/v1/cores` (including extended `client_transport`: `xhttp`, `vision`, `ws`, `grpc`, `httpupgrade`) + syntax-highlighted JSON/HAProxy editor (`JetBrains Mono`, `40px` `#8B8FA3` gutter, `--syntax-key` `#A5B4FC`, `--syntax-string` `#6EE7B7`, `--syntax-number` `#FCD34D`, `--syntax-punct` `#94A3B8`, live byte counter against `256 KiB` / `1 MiB` limits).
       - Action Footer: `Preview Candidate`, `Validate` + checkbox `Run live agent dry-run`, `Save Only`, `Save & Apply (30s)` (`Primary` `#5B40DF → #6D4FF2` pill).
       - Validation & Side-by-Side Diff (`span 6` + `span 6`): Inline `errors[]` / `warnings[]` / `agent_error` `InlineAlertBanner` + synchronized **Side-by-Side Diff** (*Live Deployed :9223* vs. *Candidate / Rendered* preserving full syntax highlighting across `--diff-add-bg` / `--diff-del-bg` lines at `>= 6.22:1` contrast and `[REDACTED]` pills `#FBBF24` on `#272038`).
     - **Tab `chains`:** Bento `DataTable` of referencing chains (`ChainDTO` from `NodeDetailDTO.chains`) showing chain name, `entry_port`, `egress_mode`, hop role, and link to `/chains?chain=:id`, plus `Edit Node Topology & Keys` form (`PATCH /api/v1/nodes/{id}` + REALITY keygen).
     - **Tab `ip`:** Latest IP checks (`latest_ip_checks`) + `Run Check on This Node`, Bound IP/DNS provider assignment & metadata editor (`PATCH /nodes/{id}`), and **Quick Rotate IP** (`IPv4` / `IPv6` selector + warning `ConfirmDialog` → `POST /nodes/{id}/rotate-ip`) + link to Staged Wizard in `S12`.
   - **Tablet (`1024×768`):** `64px` `FloatingIconRail`; Overview 3-card grid stacks `2+1` (`8-col` bento); `MetricAreaChart` stays `2×2` (`span 4` each); `CodeDiffWorkbench` switches Side-by-Side Diff to tabbed pill switcher (`Candidate / Editor` | `Live Deployed` | `Unified Diff`) to preserve readable 80-char monospace lines.
   - **Mobile (`390×844`):** Node header actions collapse into `Sync` primary pill + `More (Restart / Reboot / Delete)` menu; pill tabs scroll horizontally; `MetricAreaChart` stacks `1-col`; `raw`/`template` editor displays tabbed read/sync view + caution banner (*"Full raw config editing is best suited for desktop viewports; horizontal scroll enabled inside editor."*).
4. **Key Information Displayed**
   - `mTLS Cert`: `Valid · CN=edge-fra-01 · Expires 2027-02-14 (76 days left)`.
   - `Config Hashes`: `Rendered: 8f3a9c12...` vs `Deployed: 8f3a9c12...` (`In Sync`).
   - `Hostinfo`: `Debian 12 (bookworm) · Linux 6.1.0-28-amd64 · 4 vCPU · 1.42 / 4.00 GiB RAM · bbr · TCP 142 / UDP 38`.
5. **Primary & Secondary Actions**
   - **Primary:** `Save & Apply` (`PUT /nodes/{id}/config` `{apply: true}`); `Sync` (`POST /nodes/{id}/sync`).
   - **Secondary:** `Preview`, `Validate` (`dry_run_agent`), `Save Only` (`apply: false`), `Reset to Managed` (`POST /nodes/{id}/config/reset`, `ConfirmDialog`), `Reveal Secrets` (session-local amber warning), `Restart Core` (`ConfirmDialog`), `Reboot VM` (`ConfirmDialog`, requires `can_reboot_server`), `Quick Rotate IP` (`ConfirmDialog` warning it skips Gate/Verify), `Delete Node` (`ConfirmDialog`).
6. **Required Design System Components**
   `SubHeaderStrip`, `EntityDetailHeader`, `TabBar` (`role="tablist"`), `BentoDrillButton` (`↗`), `InsetMiniTile`, `ProportionalBar`, `MetricAreaChart` (hatched + baseline + comparison tooltip), `SegmentedQuotaBar`, `CodeDiffWorkbench` (`JetBrains Mono` on `#0D0D14`), `SecretRevealBanner`, `DataTable` (`TwoLineEntityCell`), `StatusBadge`, `Button`, `ConfirmDialog`, `InlineAlertBanner`.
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
   - **Core Desktop (`1440×900`):** `S05a · Node Detail — Overview & 2×2 MetricAreaChart`, `S05b · Node Detail — Core Config & CodeDiffWorkbench`.
   - **Responsive Tablet (`1024×768`):** `S05b · Core Config (Tabbed Diff Switcher) — Tablet`.
   - **Responsive Mobile (`390×844`):** `S05a · Node Detail — Mobile`.
   - **State Variant (`1440×900`):** `S05b · Apply Error, Secrets Revealed & 502 Hostinfo Degraded`.

---

## `S06` — Chains (`/chains`)

1. **Purpose & Mental Model**
   Inspect the complete inventory of multi-hop (`1..16` hops) VPN routing chains, view the selected chain's deterministic topology (`TransitPatchbay`), run and inspect stepwise hop-by-hop probes (`ChainProbeResult`), and launch `+ Create Chain` (`S06b`) or edit/delete existing chains without cluttering the list workspace with an inline creation form.
2. **Primary User & Auth Context**
   Authenticated Admin inside `AppShell` (`Chains` section active). Deep-link `?chain=:id`.
3. **Layout & Information Hierarchy**
   - **Desktop (`1440×900`, benefiting from `~156px` wider canvas unlocked by `64px` `FloatingIconRail`):**
     - **`SubHeaderStrip`:** Breadcrumb `Chains > Chains`, title `Chains` (`Display/24`), freshness caption (`Updated 17:54:15 UTC · 2 configured chains`), right pill controls: search/status filter pills + **`+ Create Chain`** primary CTA (`--accent-cta-gradient` `#5B40DF → #6D4FF2`, launching `S06b`).
     - **Existing Chains Inventory `DataTable` (`16px` `#111118` bento container, flat `#171721` `40px` header, zero inline creation form):**
       - Columns: `Name & Label` (`TwoLineEntityCell`, e.g., `eu-relay-exit` / `EU Relay -> Exit`), `Status` (`Enabled` / `Disabled` `StatusBadge`), `Hops` (`2 hops · :10443`), `Core Badges` (`Icon/CoreHaproxy` `haproxy` + `Icon/CoreXray` `xray`), `Last Probe / RTT` (`42 ms ✓` / `Not Probed`), `Linked Subscriptions` (`14 subs`), and `Actions` (`Inspect`, `Probe`, `Edit`, `Delete`).
       - Clicking a row selects that chain (`?chain=:id`) into the topology viewer below.
     - **Selected Chain Header & Actions Strip (`16px` `#111118`):** Displays `eu-relay-exit`, `entry_port: 10443`, `egress_mode: gateway (gw-exit-us)`, `StatusBadge` (`Enabled`), and strictly centered pill actions (`justify-content: center`, symmetric padding): `Btn/Probe Chain` (`"Probe Selected"` / `"Probe Chain"`), `Edit Chain` (`Secondary` pill, opens composer pre-populated with current chain for `PATCH /api/v1/chains/{id}`), `Delete Chain` (`Danger` outline).
     - **Signature Visualization — `Deterministic Transit Patchbay` & `WrappingPatchbay` (Flat Calm `#0D0D14` / `#13131D` Surface — Uniform `1px` Borders + Role Tags + Smooth Cubic Bezier Curves):**
       - Outer bay uses flat `#0D0D14` (`16px` radius, `1px solid rgba(255,255,255,0.08)`), with a concise **1-line header legend**: `Entry Relay → Client Termination (Traffic Accounting) → Egress`.
       - Entry `[Clients :10443]` pill → continuous `1.5px` SVG bus (`#9D86FF` active / `#626780` inactive) → `184×72px` `12px`-radius **Hop Capsules** (`#13131D` flat calm surface with **uniform `1px` structural borders** `#FFFFFF14` / `#FFFFFF24` across ALL hops, wrapping cleanly up to `16` hops) → `Egress Terminator` (`direct` | `gateway` | `blackhole`).
       - **Continuous Directional Arrows & Smooth Curved Cubic Bezier Connectors Behind Ping Pills:** Every segment renders a continuous `1.5px` bus line passing **behind** the centered opaque ping pill (`#0D0D14` / `#13131D` solid fill + `1px` border, e.g., `ipv4 · 8 ms ✓`, `wg0 · 4 ms ✓`, `auto · 19 ms ✓`, `Skipped`, or `Timeout ✗`) and terminating in an explicit directional arrowhead (`▸`) entering the left socket of every next hop and the final egress terminator. Multi-row wrapping in `WrappingPatchbay` uses **smooth curved cubic Bezier S-curve connectors** (replacing sharp 90° orthogonal elbows).
       - **Explicit Top-Header Role Tags (No Lone Colored Perimeter Outline):** Each hop capsule displays a clear top-header role tag: `Entry Relay` (upstream `haproxy` relay with `Icon/CoreHaproxy` `#D67BE8`), **`Client Termination · Billing`** (the single `TerminatingHopIdx` Xray hop, accented only via a small `#4FD1C5` dot / subtle `2px` `#4FD1C5` top accent strip inside its uniform `1px` structural border + `Icon/CoreXray` `#4FD1C5`), and `Egress` (`Icon/GatewayHex` `#A0A4B8` / `#D67BE8`).
     - **Stepwise Hop Probe Table (`POST /chains/{id}/probe`, flat `#111118` `16px` bento container):** Optional `probe_url` input (`https://probe.example.com/trace` override) + `ProbeRow` entries showing `Step`, `From → To`, `Transit Family`, `Target`, right-aligned millisecond `RTT` (`42 ms` in `JetBrains Mono` `tabular-nums` — **zero inline latency progress bar** underneath), `StatusBadge` (`OK` / `Skipped` / `Failed`), and final `gateway_probe` egress IP (`203.0.113.77`).
   - **Tablet (`1024×768`):** `64px` `FloatingIconRail`; Inventory `DataTable` tucks `Linked Subscriptions` into details; `Btn/Probe Chain` (`"Probe Selected"`) keeps text strictly centered horizontally and vertically; `WrappingPatchbay` switches to **`2-Lane Tablet Wrap`** (`3` hops per row) featuring **smooth curved cubic Bezier connectors** linking row 1's exit socket smoothly to row 2's first hop entry socket behind centered opaque ping pills and ending in a directional arrowhead (`▸`).
   - **Mobile (`390×844`):** Inventory renders as `12px`-rounded `#171721` chain cards (`Name + Status + Hops + Core Badges`, `Last Probe`, `44px` `Inspect / Probe` pills); `TransitPatchbay` transforms into a **Vertical Stepped Pipeline** (`100%`-width flat `#13131D` Hop Capsules with uniform `1px` borders and role header tags stacked vertically with continuous top-to-bottom `1.5px` bus stems passing **behind** opaque ping pills `wg0 · 4 ms ✓` / `auto · 19 ms ✓` and ending in downward arrowheads `▾` entering every next hop); Stepwise Hop Probe table (`ProbeRow` without latency bars) stacks below.
   - **Animated Hop Reorder & Live Transit Motion State (`S06 · Chains — Live Transit & Hop Reorder Motion`):** Dedicated state/screen view demonstrating interactive hop reordering and live transit probing: elevated drag-reorder ghost card (`#171721`, `opacity: 0.92`, `scale(1.02)`, `1px solid #9D86FF`, `--shadow-overlay`, `--motion-drag-lift`) paired with keyboard `Move Up`/`Move Down`, dashed `#9D86FF` destination drop-slot highlight (`--accent-tint`), smooth cubic Bezier curve reflow (`--motion-bezier-reflow: 240ms cubic-bezier(0.22, 1, 0.36, 1)`), and animated `6px` glowing `#4FD1C5`/`#9D86FF` transit pulse/packet keyframes along the Bezier connectors (`--motion-transit-pulse: 1400ms linear infinite`, disabled cleanly under `@media (prefers-reduced-motion: reduce)`).
4. **Key Information Displayed**
   - Inventory Specimen Rows:
     - `eu-relay-exit` (`EU Relay -> Exit`) | `Enabled` | `2 hops · :10443` | `haproxy` + `xray` | `42 ms ✓` | `14 subs`
     - `us-direct` (`US Direct XHTTP`) | `Enabled` | `1 hop · :8443` | `xray` | `19 ms ✓` | `8 subs`
   - Selected `TransitPatchbay` Specimen (`eu-relay-exit`):
     - `[Clients :10443]` `▸` → `Hop 0 [Entry Relay]: relay-nl-02` (`haproxy`, `198.51.100.42`) —`ipv4 · 8 ms ✓`▸→ `Hop 1 [Client Termination · Billing]: edge-fra-01` (`xray`, `10.250.0.11`, `#4FD1C5` dot/top strip inside uniform `1px` border) —`wg0 · 4 ms ✓`▸→ `Hop 2 [Egress]: gw-exit-us` (`vless`, `auto · 19 ms ✓`, egress `203.0.113.77`).
5. **Primary & Secondary Actions**
   - **Primary:** `+ Create Chain` (navigates/opens `S06b · Create Chain`); `Probe Chain` (`POST /api/v1/chains/{id}/probe`).
   - **Secondary:** Select chain row (`?chain=:id`), `Edit Chain` (`PATCH /api/v1/chains/{id}` via composer), `Delete Chain` (`DELETE /api/v1/chains/{id}`, `ConfirmDialog` warning that affected nodes will reconcile and linked subscriptions lose this route).
6. **Required Design System Components**
   `SubHeaderStrip`, `DataTable` (`TwoLineEntityCell`), `TransitPatchbay` (flat `#0D0D14`/`#13131D` + continuous directional arrows behind opaque ping pills), `ChainProbeTimeline`, `StatusBadge` (`Core`, `Probe`), `Button`, `ConfirmDialog`, `InlineAlertBanner`.
7. **Backend Data & Exact API Operations**
   - `GET /api/v1/chains`, `GET /api/v1/nodes`, `GET /api/v1/gateways`
   - `GET /api/v1/chains/{id}`, `PATCH /api/v1/chains/{id}`, `DELETE /api/v1/chains/{id}`
   - `POST /api/v1/chains/{id}/probe` (`probeChainRequest` → `ChainProbeResult`).
8. **Supported Interaction States**
   - Empty state (`0` chains, `"No traffic chains configured"` + `+ Create Chain` CTA, `09 §3`); Probe in-flight sequential bus pulse (`09 §2`); `502` / failing hop probe error highlighted on the exact bus segment & probe table row (`09 §6`); `404` unknown `?chain=:id` (`09 §6`).
9. **FigCraft Frame Blueprint**
   - **Core Desktop (`1440×900`):** `S06 · Chains — Desktop (Inventory Table + Flat TransitPatchbay + Clean ProbeRows)`.
   - **Responsive Tablet (`1024×768`):** `S06 · Chains — Tablet (Curved Bezier WrappingPatchbay + Centered Probe Selected + Clean ProbeRows)`.
   - **Responsive Mobile (`390×844`):** `S06 · Chains Vertical Pipeline — Mobile (Top-to-Bottom Arrows)`.
   - **Motion & Interaction Frame (`1440×900`):** `S06 · Chains — Live Transit & Hop Reorder Motion (Drag Ghost + Drop Slot + Bezier Reflow + Pulse Keyframes)`.

---

## `S06b` — Create Chain (`/chains/new` or Dedicated Composer Modal)

1. **Purpose & Mental Model**
   Provide a dedicated, focused 1–16 hop composer workspace (launched from `+ Create Chain` on `S06`) where operators configure chain identity, entry port, egress target, and ordered hops with real-time `TerminatingHopIdx` visualization and fail-closed HAProxy/Xray placement validation before reconciling live nodes.
2. **Primary User & Auth Context**
   Authenticated Admin inside `AppShell` (`Chains` section active) via `/chains/new` or dedicated `760px`–`960px` composer modal/workspace overlay over `S06`.
3. **Layout & Information Hierarchy**
   - **Desktop (`1440×900`):**
     - **Composer Header:** Title `Create Chain` (`Space Grotesk`), subtitle `Compose 1–16 ordered hops; saving validates graph placement and reconciles nodes egress-first with automatic rollback on failure`, strictly centered `32×32px` `Btn/Close` (`16×16px` `Icon/Close` centered at `(8, 8)`) + `Back to Chains` ghost action.
     - **Chain Metadata Bento (`16px` `#111118`, 2-column `#0D0D14` `12px` fields):** `Chain Name` (`eu-relay-exit`), `Label` (`EU Relay -> Exit`), `Entry Port` (`0` = auto-assign or `1..65535`), `Egress Mode` (`direct` | `gateway` | `blackhole` + conditional `Gateway` picker when `gateway`), and `Enabled on Create` toggle.
     - **Live `TransitPatchbay` Preview (`#0D0D14` flat calm surface):** Updates dynamically as hops are added/reordered, showing the 1-line legend (`Entry Relay → Client Termination (Traffic Accounting) → Egress`), uniform `1px` structural borders (`#FFFFFF14`) on all hop capsules, continuous directional arrows (`▸`), `transit_family` pills (`ipv4` | `ipv6` | `wg0` | `auto`), and explicit top-header role tags (`Entry Relay`, `Client Termination · Billing` with `#4FD1C5` dot/top accent strip on `TerminatingHopIdx`, `Egress`).
     - **Fail-Closed Placement Validation Preview Banner:** Inline real-time graph check summary (`"Valid graph: 1 HAProxy entry relay → Terminating Xray hop (edge-fra-01) → Gateway egress (gw-exit-us)"` in emerald `#102C26`, or immediate amber/crimson warning pointing to the exact offending hop if invalid).
     - **Ordered Hop Builder (`1..16` hops, `#111118` bento container):** Each `Hop N` row contains `Kind` (`node` | `gateway`), pre-filtered target picker (disabling ineligible nodes with explanatory reason), `transit_family` (`ipv4` | `ipv6` | `wg0` | `auto` — locked to `auto` on `gateway` hops), optional `transit_uuid` (blank = server-generated), explicit keyboard `Move Up` / `Move Down` `<button>`s + drag handle, and `Remove Hop`; `+ Add Hop` pill button (`max 16`).
     - **Sticky Composer Footer:** `Cancel` (`Ghost`, dirty-edit `ConfirmDialog` guard) and **`Create & Reconcile`** primary pill CTA (`--accent-cta-gradient` `#5B40DF → #6D4FF2`).
   - **Tablet (`1024×768`):** `2-Lane Tablet Wrap` live `TransitPatchbay` preview above 1-column Hop Builder cards; sticky bottom action bar.
   - **Mobile (`390×844`):** `100vw` full-screen composer sheet (`overscroll-behavior: contain`) with vertical top-to-bottom `TransitPatchbay` preview, `44px` hop Move Up/Down & Add controls, and sticky `Create & Reconcile` CTA.
4. **Key Information Displayed**
   - Specimen Draft: `name: "eu-relay-exit"`, `label: "EU Relay -> Exit"`, `entry_port: 0 (Auto-assign)`, `egress_mode: "gateway"` (`gw-exit-us`).
   - Specimen Hops:
     - `Hop 0`: `node` · `relay-nl-02` (`haproxy`, `198.51.100.42`) · `transit_family: ipv4`
     - `Hop 1 [TerminatingHopIdx]`: `node` · `edge-fra-01` (`xray`, `10.250.0.11`) · `transit_family: wg0`
   - Validation Preview: `Client termination verified at Hop 1 (edge-fra-01). No HAProxy placement or SNI collisions detected.`
5. **Primary & Secondary Actions**
   - **Primary:** `Create & Reconcile` (`POST /api/v1/chains`).
   - **Secondary:** `+ Add Hop`, `Move Up` / `Move Down`, `Remove Hop`, `Cancel` (with unsaved draft guard).
6. **Required Design System Components**
   `SlideOverInspector` / `ComposerModal`, `FormField`, `TextInput`, `Select`, `TransitPatchbay` (live preview mode), `HopBuilderRow`, `InlineAlertBanner`, `StatusBadge`, `Button`, `ConfirmDialog`.
7. **Backend Data & Exact API Operations**
   - `GET /api/v1/nodes`, `GET /api/v1/gateways` (filtered hop & egress pickers)
   - `POST /api/v1/chains` (`createChainRequest` → `ChainDTO` `201 Created`, reverse-topological reconcile + automatic rollback on failure).
8. **Supported Interaction States**
   - Client-side preventative graph guardrails (`haproxy` disabled after `TerminatingHopIdx`, as final hop, or immediately before `gateway`; Hop 0 restricted to enabled nodes with public IP; `gateway` hop `transit_family` locked to `auto`; duplicate `node_id`/`gateway_id` disabled, `09 §7`); Blocking reconcile progress (`"Validating graph & reconciling affected nodes (egress-first)…"`, `09 §2`); Server `400` graph/SNI collision error (`09 §7`); Fail-closed `409`/`502` **Rollback Confirmed** `InlineAlertBanner` preserving operator's draft (`09 §6, §10`); Dirty draft exit prompt (`09 §10`).
9. **FigCraft Frame Blueprint**
   - **Core Desktop (`1440×900`):** `S06b · Create Chain — Desktop (Hop Composer + Live TerminatingHopIdx Preview)`.
   - **State Variant (`1440×900`):** `S06b · Reconcile Rollback Confirmed & HAProxy Placement Validation Guard`.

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
     - **Add / Edit Gateway `SlideOverInspector` (`480px`, `#171721`):** `Name`, `Raw Config` multiline monospace textarea inside `#0D0D14` `12px` well accepting proxy URI (`vless://`, `vmess://`, `trojan://`, `ss://`, `socks5://`, `http://`), WireGuard INI, or Xray outbound JSON, plus explicit security notice (`Stored with AES-256-GCM encryption; raw secrets cannot be viewed after saving. On edit, leave Raw Config blank to rename only.`).
     - **Probe `ConfirmDialog` / Modal (`20px` radius, `#171721`):** Select `Origin Node` (`node_id` from enabled nodes) + optional `Probe URL` → runs `POST /api/v1/gateways/{id}/probe` and displays `rtt_ms`, `egress_ip`, `status_code`, or verbatim `error`.
   - **Tablet (`1024×768`):** `64px` `FloatingIconRail`; full `DataTable` fits cleanly with `480px` `SlideOverInspector` overlay.
   - **Mobile (`390×844`):** `12px`-rounded `#171721` gateway cards (`Name + Protocol + Probe badge`, `Egress IP + RTT`, `44px` `Probe / Edit / Delete` pills); `100vw` full-screen Add/Edit sheet.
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
   Unified operator directory of VPN end-users (`users`) with **expandable nested Subscriptions** directly beneath each user row (`GET /api/v1/subscriptions?user_id={id}`), surfacing aggregated traffic burn via `SegmentedQuotaBar`, live `connected_ip`, quick subscription provisioning, token rotation, and 1-click access to the **`480px` Subscription Delivery Drawer** (`S10`).
2. **Primary User & Auth Context**
   Authenticated Admin inside `AppShell` (`Users` section active). Supports URL query state `?status=active|disabled&search=...&expanded=:user_id&sub=:sub_id`.
3. **Layout & Information Hierarchy**
   - **Desktop (`1440×900`):**
     - **`SubHeaderStrip` & Toolbar:** Breadcrumb `Users > Users & Subscriptions`, title `Users & Subscriptions`, freshness caption (`Updated 17:54:15 UTC · SSE Live 15s`), Status pill filter (`All` | `Active` | `Disabled`), Search pill input (`username`, `display_name`, or `telegram_id`), Primary CTA `+ New User` (`#5B40DF → #6D4FF2` pill).
     - **Users `DataTable` with Expandable Nested Subscriptions (`16px` `#111118` bento container, client-sliced `25/50/100` rows per page):**
       - User Row Columns: Expand Chevron (`▸`/`▾`, `aria-expanded`), `Username & Display Name` (`TwoLineEntityCell`), `Telegram ID`, `Status`, `Subscriptions (Active / Total)`, `Aggregate Traffic (SegmentedQuotaBar + Used / Limit)`, `Live Connected IP`, `Updated`, `Actions`.
       - **Expanded Nested Subscriptions Panel (`#0D0D14` recessed sub-row beneath the expanded user row):** Clicking a User row (or its `▸`/`▾` chevron) fetches `GET /api/v1/subscriptions?user_id={id}` and expands all owned subscriptions inline:
         - Sub-panel header: `Subscriptions for alice.ops (2)` + **`+ Add Subscription`** pill CTA (`POST /api/v1/subscriptions` pre-bound to `user_id`).
         - Nested Subscription Rows: **Subscription Name** (`laptop-main`), **`StatusBadge`** (`Active` | `Limited` | `Expired` | `Disabled`), **Quota & `SegmentedQuotaBar`** (`31.4 GiB / 100.0 GiB · Monthly`), **Expiry** (`2027-01-15` or `Never`), **Linked Chain Count / Chips** (`2 chains: eu-relay-exit, us-direct`), and row actions: **`Delivery / QR`** (opens the `480px` right Subscription Delivery Drawer), **`Rotate Token`**, and **`Edit`** (opens edit drawer for limits/expiry/`reset_traffic: true`/chains).
     - **Create User `SlideOverInspector` (`480px`, `#171721`):** `username` (required, safe VPN identifier), `display_name`, `telegram_id`, `status` (`active` | `disabled`), `note`, plus collapsible **Create Initial Subscription** toggle (`name`, `traffic_limit_bytes`, `traffic_reset_strategy`, `expire_at`, `chain_ids[]`).
     - **`480px` Subscription Delivery Drawer (`SlideOverInspector`, shared with `S10`):** Opens from **`Delivery / QR`** on any nested subscription row, rendering `#FFFFFF`-backed QR, `sub_url`, format tabs (`VLESS | sing-box | Clash | HTML | JSON`), `?format=xray` note, and `Rotate Token`.
   - **Tablet (`1024×768`):** `64px` `FloatingIconRail`; hides `Updated` column into `S09`; expanded nested subscriptions wrap linked chain chips cleanly; `SlideOverInspector` (`480px` Delivery / Create User Drawer) overlays on the right.
   - **Mobile (`390×844`):** Stacked search + status filter pills; **`12px`-rounded `#171721` Accordion User Cards** with `▸`/`▾` expand chevron (`>= 44×44px` tap target, `username + status + subs count + SegmentedQuotaBar + connected_ip`). Expanding an accordion card reveals stacked **Nested Subscription Mini-Cards** (`name`, `StatusBadge`, `SegmentedQuotaBar`, expiry, chain chips, `44px` `Delivery / QR`, `Rotate Token`, `Edit`, and `+ Add Subscription`); tapping `Delivery / QR` opens the **`100vw` full-screen Delivery Sheet** (`overscroll-behavior: contain`); `+ New User` opens `100vw` sheet.
4. **Key Information Displayed**
   - Specimen User Rows:
     - `▾` `alice.ops` (`Alice Vance`) | `100020003` | `Active` | `2 / 2` | `42.8 GiB / 150.0 GiB` | `192.0.2.214` (online) | `2m ago`
       - *Nested:* `laptop-main` | `Active` | `31.4 / 100.0 GiB` | `2027-01-15` | `eu-relay-exit`, `us-direct` (`2 chains`) | `Delivery / QR` · `Rotate Token` · `Edit`
       - *Nested:* `phone-ios` | `Active` | `11.4 / 50.0 GiB` | `Never (∞)` | `eu-relay-exit` (`1 chain`) | `Delivery / QR` · `Rotate Token` · `Edit`
     - `▸` `bob.dev` (`Bob Chen`) | `—` | `Active` | `0 / 1` | `50.0 GiB / 50.0 GiB` | `Offline` | `1d ago`
     - `▸` `carol.tmp` (`Carol`) | `100020099` | `Disabled` | `0 / 1` | `1.2 GiB / Unlimited` | `Offline` | `6d ago`
5. **Primary & Secondary Actions**
   - **Primary:** Expand User row (`GET /api/v1/subscriptions?user_id={id}`); `Delivery / QR` (`480px` Subscription Delivery Drawer); `+ New User` (`POST /api/v1/users`); `+ Add Subscription` (`POST /api/v1/subscriptions`).
   - **Secondary:** `Rotate Token` (`POST /api/v1/subscriptions/{id}/rotate-token`), `Edit` (`PATCH /api/v1/subscriptions/{id}`), Open dedicated User Detail (`/users/:id` `S09`) or filtered Subscriptions view (`/subscriptions` `S10`), Quick `Disable / Enable` (`PATCH /api/v1/users/{id}` — notes cluster Xray sync), `Delete User` (`DELETE /api/v1/users/{id}`, `ConfirmDialog` cascade warning).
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
     - **`SubHeaderStrip` & Toolbar (`/subscriptions` filtered/direct route):** Breadcrumb `Users > Subscriptions`, title `Subscriptions` (`Display/24`), freshness caption (`Updated 17:54:15 UTC · SSE Live 15s`), right pill controls: `Filters (2)` (`--accent-cta-gradient` pill for `Status`: `All` | `Active` | `Disabled` | `Expired` | `Limited` & `User` filter), client search pill, CTA `+ New Subscription` (`#5B40DF → #6D4FF2` pill), plus `Back to Users` link.
     - **Subscriptions `DataTable` (`16px` `#111118` bento container):** Uses **`TwoLineEntityCell`** in the primary column (`laptop-main` in `Table/13 Medium` + `alice.ops · 550e8400…` in `Mono/12`), `Status`, `Traffic` (`SegmentedQuotaBar` + `Used / Limit` + inline `4px` quota meter), `Expiry`, `Chains`, `Live IP` (`192.0.2.214`), `Actions` (`Delivery / QR`, `Edit`, `Rotate Token`, `Delete`).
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
   - Shared UUID Note: `eu-relay-exit & eu-backup-exit share (relay-nl-02:10443) → client_uuid 11111111-2222-4333-8444-555555555555`.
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
   - **State Variant (`1440×900`):** `S10 · 409 Subscription Inactive Preview State`.

---

## `S11` — Alerts & Incident Triage (`/alerts`)

1. **Purpose & Mental Model**
   Single incident triage console unifying live/historical alert events (`rule` and `webhook` sources), editable built-in and custom alert thresholds, active noise-suppression mutes, and external security webhook configuration status.
2. **Primary User & Auth Context**
   Authenticated Admin inside `AppShell` (`Operations` section active). Deep-linkable `?tab=events|rules|mutes|webhook` and `?state=firing|resolved&source=rule|webhook`.
3. **Layout & Information Hierarchy**
   - **Desktop (`1440×900`):**
     - **`SubHeaderStrip` & Pill Tab Bar:** Breadcrumb `Operations > Alerts & Incident Triage`, title `Alerts & Incident Triage` (`Display/24`), freshness caption (`Updated 17:54:15 UTC · SSE Live 15s`), right pill controls: `Filters (2)` (`--accent-cta-gradient` pill when state/source filters active), `+ Mute Alert` (`#5B40DF → #6D4FF2` pill), and Pill Tabs (`role="tablist"`): `Events` (badge with firing count `#F87171` on `#311B22`) | `Alert Rules` | `Active Mutes` | `Security Webhook`.
     - **Incident Summary Bento Strip (`4 × InsetMiniTile` + `ProportionalBar`, `16px` `#111118` bento card with `BentoDrillButton` `↗` → `/` Overview):** Nested `InsetMiniTile`s (`Firing: 2` | `Critical: 1` | `Active Mutes: 1` | `Webhook: Enabled`) paired with a `ProportionalBar` severity breakdown (`Critical 50%` `#F87171` · `Warning 50%` `#FBBF24`).
     - **Tab `events`:**
       - Pill filter bar inside `#171721` header: `State` (`All` | `Firing` | `Resolved`), `Source` (`All` | `Rule` | `Webhook`), `Window Size` (`50` | `100` | `250` | `500`), CTA `+ Mute Alert` (`#5B40DF → #6D4FF2` pill).
       - `DataTable` (`16px` `#111118` bento container): `State & Severity`, **`TwoLineEntityCell`** (`Rule / Event Type` + monospace `Node · IP` e.g. `xray_down` / `exit-us-03 · 203.0.113.77`), `Observed Value` (with inline `4px` threshold/severity bar), `Message`, `Fired At`, `Resolved At`, `Actions` (`Mute`, `Inspect Node ↗` circular `BentoDrillButton`, `Details`).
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
     - **`SubHeaderStrip` & Pill Tab Bar:** Breadcrumb `Operations > IP Health & Rotations`, title `IP Health & Rotations` (`Display/24`), freshness caption (`Updated 17:54:15 UTC · Last probe window`), right pill controls: `Filters (1)` (`--accent-cta-gradient` pill when `node_id` filter active), `Run IP Checks` (`Secondary` pill), `+ New Staged Rotation` (`Primary` `#5B40DF → #6D4FF2` pill), and Pill Tabs (`role="tablist"`): `IP Reachability Checks` | `Staged IP Rotations`.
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
   - `System`: `v1.4.2 (a91f0c4) · Embedded SPA: true`.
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
   - **Core Desktop (`1440×900`):** `S17a · System Settings — General & Core`, `S17b · System Settings — Subscription Page & Sandboxed Preview`.

---

## `P01` — Public Subscription Portal (`/<sub_prefix>/<sub_token>`)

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
