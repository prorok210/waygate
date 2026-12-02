# 04 — Information Architecture

## 1. Security Contexts & Route Gating

Waygate spans two physically isolated HTTP listeners and four distinct UI execution states:

| Context | Listener | Auth Requirement | Accessible Screens | Redirect / Boundary Behavior |
|---|---|---|---|---|
| **0. App Boot & Session Gate** | `admin_listen` (`127.0.0.1:8090`) | Public probe (`GET /api/v1/health` → `GET /api/v1/auth/me`) | `S00` App Boot & Session Loading | Displayed on initial cold load while verifying control-plane reachability and session state. Routes `200` `/auth/me` → intended `returnUrl` (or `S03`); routes `401` → `S01`; surfaces `Control plane unreachable · Retry` if `/health` fails. |
| **1. Unauthenticated Admin** | `admin_listen` (`127.0.0.1:8090`) | None (`POST /api/v1/auth/login`) | `S01` Sign In | Deep links to `/nodes`, `/chains`, etc., store intended `returnUrl` during `S00` and redirect to `/login` (`S01`) after `GET /api/v1/auth/me` returns `401`. |
| **2. TOTP Challenge** | `admin_listen` | Ephemeral in-memory `challenge_token` (5m TTL, max 5 attempts) | `S02` Two-Factor Challenge | Entered only from `S01` when `login` returns `totp_required: true`. Refreshing or token expiry returns cleanly to `S01`. |
| **3. Authenticated Admin** | `admin_listen` | Valid `waygate_session` cookie + CSRF token for mutations | `S03`–`S17` (full flat admin access) | Unknown non-`/api/` paths resolve via SPA router (404 fallback view inside authenticated shell); unknown `/api/*` paths always return JSON `404` from `waygated`. Navigating to `/login` redirects to `/` (`S03`). |
| **4. Isolated Subscription Consumer** | `sub_listen` (`127.0.0.1:8091`) | Public token (`/<sub_prefix>/<sub_token>`) | `P01` Public Subscription Landing Page *(server-rendered)* | Server-rendered HTML document & CSP served directly by `waygated` (`internal/sub/html.go`). **Excluded from `web-v2/` SPA routes** (previewed in `S17?tab=sub-page` via `<iframe sandbox="">`). Zero shared navigation, zero admin routes, zero `/api/*` access. |

> **Flat Admin Role Note**: Because `admins` has no `role` or `permissions` field, there is no role-based sidebar hiding among `S03`–`S17`. Guardrails apply strictly to personal scope (`S15` own sessions) and destructive actions (`S16` self-delete / last-admin guard and step-up password reset).

---

## 2. Primary Navigation & Complete IA Hierarchy

The authenticated Admin Console organizes **16 primary/detail screens (`S03`–`S17`, including `S06c · Chain Detail`, with standalone `S04b · Cores & Templates` removed in Round 2)** into **6 top-level sections** (`Overview`, `Infrastructure`, `Chains`, `Users`, `Operations`, `System`). **`FloatingIconRail` is the sole section navigation and the single desktop brand logo home** (`W` when collapsed at `64px`, `W waygate` when expanded at `220px`, persisted in `localStorage` under `waygate.sidebar.expanded`, with clicking the brand navigating directly to `/`). **Zero duplicate desktop logo or top navigation:** the desktop logo and active-section pill are omitted from `TopPillNavBar` (mobile `<768px` top bar retains the compact brand mark), and `InfraSubContext` and `Users | Subscriptions` sub-context bars are omitted from `SubHeaderStrip`; breadcrumbs appear **only** on detail/nested routes (`/nodes/:id`, `/chains/:id`, `/chains/new`, `/users/:id`, `/settings/admins`). `TopPillNavBar` displays the prominent top-left bordered **Expand/Collapse sidebar toggle** (`hidden md:inline-flex`, `data-testid="sidebar-toggle"`, removed from rail bottom), `Search ⌘K`, conditional `ActiveRotationChip`, `LiveStatusPill` (`Live / Pause`), `LangSwitcher` (`EN | RU`), `Notifications` Bell (opening `Notifications Center`), and `Admin` chip:

```
Waygate Admin Console (admin_listen)
├── [Boot & Unauthenticated]
│   ├── / (pre-auth boot gate)              -> S00 App Boot & Session Loading
│   ├── /login                              -> S01 Sign In
│   └── /login/totp                         -> S02 Two-Factor Challenge
│
├── [Global Shell Overlay]
│   └── [TopPillNavBar Bell Trigger]        -> Notifications Center (Popover / Mobile Drawer)
│
├── 1. OVERVIEW
│   └── /                                   -> S03 Cluster Overview
│
├── 2. INFRASTRUCTURE
│   ├── /nodes                              -> S04 Nodes Inventory
│   │   └── /nodes/:id                      -> S05 Node Detail & Telemetry
│   │       ├── ?tab=overview               ->     Telemetry Timeseries & Summary
│   │       ├── ?tab=host                   ->     Live Host & OS Diagnostics
│   │       ├── ?tab=config                 ->     Per-Node Core Switcher (xray ↔ haproxy), Core Form, JSON Editor & Diff Workbench
│   │       ├── ?tab=chains                 ->     Referencing Chains
│   │       └── ?tab=ip                     ->     IP Checks, Providers & Quick Rotate
│   ├── /gateways                           -> S07 External Gateways
│   └── /providers                          -> S13 Cloud & DNS Providers
│       (Legacy /cores redirects to /settings?tab=core; per-node core_type switching lives in S05)
│
├── 3. CHAINS
│   ├── /chains                             -> S06 Chains (Pure Inventory List + Probe All)
│   └── /chains/:id (and /chains/new)       -> S06c Chain Detail & Interactive Canvas
│
├── 4. USERS (Clean Users Directory & Subscriptions with Delivery Drawer)
│   ├── /users                              -> S08 Users Directory (Row Click -> /users/:id; Single New User CTA)
│   ├── /users/:id                          -> S09 User Detail & Owned Subscriptions
│   └── /subscriptions                      -> S10 Subscriptions & Delivery (N chains HoverCard Popover)
│       └── [Right Drawer]                  ->     Read-Only Subscription Delivery Drawer (QR, URL, formats)
│
├── 5. OPERATIONS
│   ├── /alerts                             -> S11 Alerts & Incident Triage
│   │   ├── ?tab=events                     ->     Alert Events Stream (Firing / Resolved)
│   │   ├── ?tab=rules                      ->     Alert Rules (Built-in & Custom)
│   │   ├── ?tab=mutes                      ->     Active Mutes
│   │   └── ?tab=webhook                    ->     Security Webhook Status & Setup
│   ├── /ip-lifecycle                       -> S12 IP Health & Rotations
│   │   ├── ?tab=checks                     ->     IP Reachability Checks
│   │   └── ?tab=rotations                  ->     Staged IP Rotations & History
│   └── /audit                              -> S14 Audit Log
│
└── 6. SYSTEM
    ├── /account                            -> S15 Account Security & Sessions
    │   ├── ?tab=security                   ->     Password & Two-Factor (TOTP)
    │   └── ?tab=sessions                   ->     Active Sessions
    ├── /settings/admins                    -> S16 Admin Accounts
    └── /settings                           -> S17 System Settings
        ├── ?tab=general                    ->     General & Subscription Routing
        ├── ?tab=core                       ->     Core Defaults & Client Templates
        ├── ?tab=sub-page                   ->     Subscription Landing Page & Live Preview
        ├── ?tab=telegram                   ->     Telegram Bot & Notifications
        └── ?tab=system                     ->     SQLite Backup & Build Info

Isolated Public Listener (sub_listen — Server-Rendered by waygated, NOT in web-v2/ SPA)
└── /<sub_prefix>/<sub_token>               -> P01 Public Subscription Landing Page (?format=html)
```

---

## 3. Screen Inventory & IA Mapping (`S00`–`S17`, `P01`)

| Screen ID | Screen Title (English) | URL Route | IA Group | Primary Purpose |
|---|---|---|---|---|
| `S00` | **App Boot & Session Loading** | `/` *(pre-auth boot gate)* | Boot / Auth | Control-plane health check (`GET /api/v1/health`) and session probe (`GET /api/v1/auth/me`) before redirecting to `S01` or `S03`, plus connection error retry state. |
| `S01` | **Sign In** | `/login` | Auth | Focused username/password authentication (`POST /auth/login`) with clean obsidian bento card. |
| `S02` | **Two-Factor Challenge** | `/login/totp` | Auth | 6-digit TOTP or one-time recovery code verification (`POST /auth/totp`). |
| `S03` | **Cluster Overview** | `/` | Overview | Clickable fleet KPI cards (incl. **Total Traffic** cumulative `traffic_used_bytes` across subscriptions, `Needs Attention` + node error reasons), **`Cluster Telemetry`** defaulting to **`All Nodes (Cluster)`** aggregate with responsive full-width plot (switchable to any single node), clickable `Live Fleet` rows, firing + recently resolved alerts, `Recent Audit Activity`, and live SSE updates. |
| `S04` | **Nodes Inventory** | `/nodes` | Infrastructure | Clickable node fleet rows/cards with uniform sticky-column hover, inline search + status filter pills + custom `Select`, **`Transport`** column with legacy-style pills (`client`/`transit` or `L4 · passthrough`, omitting default `managed` noise), and centered **`Add Node` `Dialog`** + REALITY keygen. |
| `S05` | **Node Detail & Telemetry** | `/nodes/:id` | Infrastructure | Single-node workbench: metrics timeseries (`Window Avg`), `hostinfo`, legacy-style `Transport` badges, per-node **`core_type` (`xray` ↔ `haproxy`) switcher**, specialized Xray/HAProxy `NodeCoreForm` + `JSON Editor (Format JSON)` + config diff workbench, chains, IP checks, sync/restart/reboot. |
| `S06` | **Chains** | `/chains` | Chains | Pure chains inventory table (row click navigates to `/chains/:id`, zero bottom expanded preview), **`Probe All`** header CTA with live per-chain probe RTT/failure status in table, inline filters, and single-icon `Create Chain` CTA. |
| `S06c` | **Chain Detail & Interactive Canvas** | `/chains/:id` & `/chains/new` | Chains | Dedicated full-width interactive 1–16 hop Chain Canvas with breadcrumbs (`Chains / <name>`), inline settings editing, full-card hop drag-and-drop + keyboard reordering, zoom toolbar (`− / 100% / + / Auto-Fit`) with automatic scale-down on long chains, HAProxy/Xray placement guardrails, and inline probe failure visualization on the exact broken hop/edge. *(Supersedes old `S06b` modal.)* |
| `S07` | **External Gateways** | `/gateways` | Infrastructure | Encrypted third-party gateway registry (`vless`, `vmess`, `trojan`, `ss`, `socks`, `http`, `wireguard`), placeholder-only ingress form in centered `Dialog`, SSRF validation feedback, node-scoped probing. |
| `S08` | **Users** | `/users` | Users | Clean VPN users directory with a single `New User` CTA (centered `Dialog`; no low-count guidance duplicate CTA, no inline `>` accordions), per-subscription IP summary (`IP — subscription`), row click navigating to `/users/:id` (`S09`), plus quick `Add Subscription` and `Edit` actions (centered `Dialog`). |
| `S09` | **User Detail & Subscriptions** | `/users/:id` | Users | Dedicated single-user profile editor/status toggle/delete + per-subscription IP activity summary + owned subscriptions management and quick add. |
| `S10` | **Subscriptions & Delivery** | `/subscriptions` & Delivery Drawer | Users | Cross-user/filtered subscriptions route (`/subscriptions?user_id=...&sub=:id`) with multi-chip `Online IPs`, **`N chains`** hover/focus popover (`Bound Chains` links + short `client_uuid`s), centered `Dialog` create/edit forms, and read-only right-side **Subscription Delivery `Drawer`** (QR, `sub_url`, `VLESS \| sing-box \| Clash \| HTML \| JSON` tabs, `?format=xray` helper, token rotation). |
| `S11` | **Alerts & Incident Triage** | `/alerts` | Operations | Firing/resolved alert events, built-in & custom rule thresholds, active mutes, security webhook status, always-visible inline filters. |
| `S12` | **IP Health & Rotations** | `/ip-lifecycle` | Operations | IPv4/IPv6 port reachability checks, manual check trigger, staged 5-step rotation wizard + rollback, one-click rotate history. |
| `S13` | **Cloud & DNS Providers** | `/providers` | Infrastructure | Built-in/plugin catalog, configured providers (`configured_keys`), create/delete, guided credential rotation workaround. |
| `S14` | **Audit Log** | `/audit` | Operations | Immutable audit event viewer with `actor`/`action`/`target_kind`/`target_id` filters, `limit+1` paging, JSON `meta` drawer. |
| `S15` | **Account Security & Sessions** | `/account` | System | Personal password change, TOTP setup/enable/disable + 8 recovery codes, own active session management. |
| `S16` | **Admin Accounts** | `/settings/admins` | System | Multi-admin list, create admin, delete admin (self/last guard), step-up password reset. |
| `S17` | **System Settings** | `/settings` | System | General/sub routing, global **Core & Templates** (`?tab=core`), subscription landing page live preview/reset, Telegram bot/test, SQLite backup download. |
| `P01` | **Subscription Portal** *(Server-Rendered)* | `/<sub_prefix>/<sub_token>` | Public Consumer (`sub_listen`) | Standalone HTML status & client deep-link page rendered by `waygated` (`internal/sub/html.go`). **Not part of `web-v2/` SPA routes.** |

---

## 4. Global Chrome, Header Status Strip & Deep Linking

### 4.1 Expandable Floating Left Sidebar (`64px` ↔ `220px` — Sole Section Nav) & Clean `TopPillNavBar` (`60px`)
Direction D (Dark Obsidian Bento) uses a zero-duplication navigation architecture spanning all **6 top-level sections**:

1. **Floating Left Sidebar (`FloatingIconRail` — `64px` collapsed icon rail ↔ `220px` expanded sidebar, `12px` inset, `20px` radius — Sole Section Navigation & Single Desktop Brand Home):**
   - **Single Desktop Brand Mark (`<Link to="/">`):** Renders `W` when collapsed (`64px`) and `W waygate` when expanded (`220px`), navigating directly to Overview (`/`). Desktop `TopPillNavBar` contains **no** duplicate logo; the rail bottom contains **no** expand/collapse toggle.
   - Grouped `40×40px` pill targets (expanding to full-width label rows at `220px`) under the **6 sections**:
     - **Overview:** `Overview` (`S03`, `/`)
     - **Infrastructure:** `Nodes` (`S04`/`S05`, `/nodes`), `Gateways` (`S07`, `/gateways`), `Providers` (`S13`, `/providers`)
     - **Chains:** `Chains` (`S06`/`S06c`, `/chains`)
     - **Users:** `Users` (`S08`/`S09`, `/users`) and `Subscriptions` (`S10`, `/subscriptions`) exposed directly in the sidebar so the rail is the sole section nav
     - **Operations:** `Alerts` (`S11` — live numeric dot when `active_alerts_count > 0`, `/alerts`), `IP Lifecycle` (`S12`, `/ip-lifecycle`), `Audit Log` (`S14`, `/audit`)
     - **System (bottom-anchored):** `System Settings` (`S17`, `/settings` — includes `Core & Templates`), `Admin Accounts` (`S16`, `/settings/admins`), `Account Security` (`S15`, `/account`)
   - Active route pill renders in a violet gradient (`#5B40DF → #6D4FF2`) with `#FFFFFF` icon/label.

2. **Top Header Bar (`TopPillNavBar`, `60px` sticky height — Global Utilities Only, Zero Duplicate Logo/Section Nav):**
   - **Left Slot:**
     - **Desktop/Tablet (`hidden md:inline-flex`):** Prominent bordered **Expand / Collapse Sidebar Toggle** (`data-testid="sidebar-toggle"`, `aria-expanded`, `PanelLeft` icon + localized `Expand` / `Collapse` label on `lg+` + directional chevron), persisting state in `localStorage` under `waygate.sidebar.expanded`. **Zero duplicate brand logo on desktop (`md+`)** and **no active-section pill**.
     - **Mobile (`md:hidden`):** Hamburger menu trigger + compact `waygate` brand lockup (`<Link to="/">`) since `FloatingIconRail` is hidden below `768px`.
   - **Right Quick-Action Cluster (`8px` gap):**
     - **`Search ⌘K` Pill Trigger:** Recessed `#0D0D14` pill input/button (`9999px`) with `⌘K` keycap shortcut for quick navigation across nodes, chains, users, and commands.
     - **`ActiveRotationChip`** *(conditional)*: Pill indicator whenever an `ip_rotation` is non-terminal (`Rotation #14 · exit-us-03 · Verifying`), linking to `/ip-lifecycle?tab=rotations`.
     - **`LiveStatusPill` (`SSE Live / Pause`):** Interactive pill toggle (`aria-pressed`) showing `Live` (emerald dot + last `metric_tick` clock), `Paused` (operator paused SSE stream), `Reconnecting…` (`retry: 3000ms`), or `Polling Fallback` (when `503` 64-client cap is reached, with manual `Reconnect` action).
     - **`LangSwitcher` (`EN | RU`):** Compact segmented toggle persisted in `localStorage` (`waygate.lang`), updating `I18nProvider` and `document.documentElement.lang`.
     - **Notifications Circular Icon Button (`40×40px`, `overflow: visible`):** Bell icon + dynamic `active_alerts_count` badge (rendered only when `> 0`) toggling the **`Notifications Center` Popover/Drawer** (`380px–420px` floating popover on desktop/tablet; bottom sheet/drawer on mobile) with `All | Firing | System` tabs, live `alert_events` / `ip_rotations` cards, `Mute 1h` / `Inspect` actions, `View all in Alerts ↗` (`S11`), `Notification Settings` (`S17`), and `"All clear · No active alerts"` empty state.
     - **Admin Profile Chip:** Displays `admin.username` + `2FA On/Off` status dot; dropdown links to `Account Security` (`S15`), `Admin Accounts` (`S16`), and `Sign Out` (`POST /api/v1/auth/logout`).

3. **`SubHeaderStrip` (Detail Breadcrumbs Only — Zero Top Sub-Nav Tabs):**
   - Top-level section pages (`/`, `/nodes`, `/gateways`, `/providers`, `/chains`, `/users`, `/subscriptions`, `/alerts`, `/ip-lifecycle`, `/audit`, `/account`, `/settings`) omit redundant sub-context bars (`InfraSubContext` and `Users | Subscriptions` removed) and omit redundant 1-level breadcrumbs.
   - Breadcrumbs appear **only** on detail/nested routes: `/nodes/:id` (`Nodes / edge-fra-01`), `/chains/:id` (`Chains / eu-relay-exit`), `/chains/new` (`Chains / New Chain`), `/users/:id` (`Users / alice.ops`), and `/settings/admins` (`Settings / Admin Accounts`).

### 4.2 Deep-Linking & URL State Discipline
- All primary tabs and table filters serialize cleanly into query parameters (`?tab=config`, `?state=firing&source=rule`, `?status=active&search=...`, `?user_id=1&sub=3`, `?node_id=3`, `?range=24h`, `?limit=100&offset=100`) so operators can bookmark or share filtered incident views inside the private admin network.
- Unsaved edits inside drawers, `S05` config editors, or `S06c` Chain Detail prompt before route navigation if dirty.

---

## 5. Responsive Navigation Shifts

| Viewport | Navigation Chrome | Secondary Tabs & Deep Views | Key Operational Trade-off |
|---|---|---|---|
| **Desktop (`>= 1280px`)** | Floating left sidebar (`64px` collapsed `W` ↔ `220px` expanded `W waygate`, single desktop brand home, persisted in `waygate.sidebar.expanded`) + clean `60px` `TopPillNavBar` (prominent top-left bordered `Expand/Collapse` toggle `hidden md:inline-flex` + `Search ⌘K` + `ActiveRotationChip` + `LiveStatusPill` + `LangSwitcher` + `Notifications` Bell popover + `Admin` chip — zero duplicate logo/section nav). | Horizontal pill tab bar inside `S05`, `S11`, `S12`, `S15`, `S17`; asymmetric 12-col clickable bento grids (`S03`); split-pane config diff (`S05`); full-width interactive Chain Canvas (`S06c`); clean `/users` → `/users/:id` + `/subscriptions` `N chains` hover popover & right-side Delivery `Drawer`; centered `Dialog` for all create/edit forms; side-by-side preview (`S17`). | Operators can run ultra-wide `64px` rail for `1..16`-hop chains & diffs or pin `220px` labels via top-left toggle without duplicate top logos/bars. |
| **Tablet (`768px–1279px`)** | Same `64px` ↔ `220px` expandable floating sidebar (single logo in rail) + clean `60px` `TopPillNavBar` (top-left bordered sidebar toggle + `Search ⌘K` + `LiveStatusPill` + `LangSwitcher` + `Notifications` Bell popover + `Admin` chip). | Scrollable horizontal pill tabs; asymmetric 8-col bento grid; centered `Dialog` create/edit forms; read-only inspection & Subscription Delivery drawers open at `480px` overlay width; `S06c` Chain Canvas auto-fits via zoom controls. | Zero shell-layout jump between `1440px` and `1024px`. |
| **Mobile (`< 768px`, tested at `390×844`)** | Compact `56px` top bar (Menu drawer button + compact `waygate` brand mark + SSE dot + `Notifications` Bell opening bottom sheet/drawer + Admin button) + `280px` slide-over nav drawer (6 sections + `LangSwitcher` + `LiveStatusPill`) + 5-item quick-triage bottom bar (`Overview`, `Nodes`, `Chains`, `Alerts`, `More` for `Users`/`Settings`). | Tabs collapse into horizontally scrollable pill strip; bento cards stack in 1 column (`12px` gutter); data tables render as compact 2–3 line clickable summary cards (`Name + Core + Status`, secondary IP/transport line); Users tap through directly to `/users/:id` (no accordion) + `100vw` Delivery Sheet; `hostinfo` and `config` stack vertically. | Prioritizes incident triage, node restart/sync, alert muting, and subscription link/QR sharing with `>= 44×44px` touch targets and full-width search inputs. |
