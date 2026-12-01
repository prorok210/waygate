# 04 — Information Architecture

## 1. Security Contexts & Route Gating

Waygate spans two physically isolated HTTP listeners and four distinct UI execution states:

| Context | Listener | Auth Requirement | Accessible Screens | Redirect / Boundary Behavior |
|---|---|---|---|---|
| **0. App Boot & Session Gate** | `admin_listen` (`127.0.0.1:8090`) | Public probe (`GET /api/v1/health` → `GET /api/v1/auth/me`) | `S00` App Boot & Session Loading | Displayed on initial cold load while verifying control-plane reachability and session state. Routes `200` `/auth/me` → intended `returnUrl` (or `S03`); routes `401` → `S01`; surfaces `Control plane unreachable · Retry` if `/health` fails. |
| **1. Unauthenticated Admin** | `admin_listen` (`127.0.0.1:8090`) | None (`POST /api/v1/auth/login`) | `S01` Sign In | Deep links to `/nodes`, `/chains`, etc., store intended `returnUrl` during `S00` and redirect to `/login` (`S01`) after `GET /api/v1/auth/me` returns `401`. |
| **2. TOTP Challenge** | `admin_listen` | Ephemeral in-memory `challenge_token` (5m TTL, max 5 attempts) | `S02` Two-Factor Challenge | Entered only from `S01` when `login` returns `totp_required: true`. Refreshing or token expiry returns cleanly to `S01`. |
| **3. Authenticated Admin** | `admin_listen` | Valid `waygate_session` cookie + CSRF token for mutations | `S03`–`S17` (full flat admin access) | Unknown non-`/api/` paths resolve via SPA router (404 fallback view inside authenticated shell); unknown `/api/*` paths always return JSON `404` from `waygated`. Navigating to `/login` redirects to `/` (`S03`). |
| **4. Isolated Subscription Consumer** | `sub_listen` (`127.0.0.1:8091`) | Public token (`/<sub_prefix>/<sub_token>`) | `P01` Public Subscription Landing Page | Completely separate HTML document & CSP served by `waygated` (`internal/sub`). Zero shared navigation, zero admin routes, zero `/api/*` access. |

> **Flat Admin Role Note**: Because `admins` has no `role` or `permissions` field, there is no role-based sidebar hiding among `S03`–`S17`. Guardrails apply strictly to personal scope (`S15` own sessions) and destructive actions (`S16` self-delete / last-admin guard and step-up password reset).

---

## 2. Primary Navigation & Complete IA Hierarchy

The authenticated Admin Console organizes **15 primary/detail screens (`S03`–`S17`, plus dedicated `S06b · Create Chain` composer)** into **6 clear top-level sections** (`Overview`, `Infrastructure`, `Chains`, `Users`, `Operations`, `System`) matching the operator's mental model. **`FloatingIconRail` is the sole primary section navigation** (desktop/tablet `64px` floating capsule + `220px` label flyout; mobile `280px` slide-over drawer + quick-triage bar), while the streamlined `TopPillNavBar` displays only the compact brand mark, active section/context pill, `Search ⌘K`, `SSEHealthPill`, `Notifications` Bell (opening the **`Notifications Center` Popover/Drawer**), and `Admin` chip—with zero duplicate domain-navigation pills:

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
│   │       ├── ?tab=config                 ->     Core & Config Workbench (managed/template/raw)
│   │       ├── ?tab=chains                 ->     Referencing Chains
│   │       └── ?tab=ip                     ->     IP Checks, Providers & Quick Rotate
│   ├── /gateways                           -> S07 External Gateways
│   └── /providers                          -> S13 Cloud & DNS Providers
│
├── 3. CHAINS
│   └── /chains                             -> S06 Chains (Inventory & Topology Viewer)
│       ├── ?chain=:id                      ->     Selected Chain TransitPatchbay & Probe Timeline
│       └── /chains/new (or modal overlay)  -> S06b Create Chain (Dedicated Hop Composer)
│
├── 4. USERS (Unified Users & Expandable Nested Subscriptions)
│   ├── /users                              -> S08 / S10 Users & Subscriptions (Primary View)
│   │   ├── [Row Expand ▸/▾]                ->     Inline Nested Subscriptions (GET /subscriptions?user_id={id})
│   │   └── [480px Right Drawer]            ->     Subscription Delivery Drawer (QR, URL, formats, ?format=xray note)
│   ├── /users/:id                          -> S09 User Detail & Subscriptions
│   └── /subscriptions                      -> S10 Subscriptions & Delivery (Direct / Filtered Route)
│       └── ?user_id=:uid&sub=:id           ->     Filtered Cross-User Subscriptions / 480px Delivery Drawer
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

Isolated Public Listener (sub_listen)
└── /<sub_prefix>/<sub_token>               -> P01 Public Subscription Landing Page (?format=html)
```

---

## 3. Screen Inventory & IA Mapping (`S00`–`S17`, `P01`)

| Screen ID | Screen Title (English) | URL Route | IA Group | Primary Purpose |
|---|---|---|---|---|
| `S00` | **App Boot & Session Loading** | `/` *(pre-auth boot gate)* | Boot / Auth | Control-plane health check (`GET /api/v1/health`) and session probe (`GET /api/v1/auth/me`) before redirecting to `S01` or `S03`, plus connection error retry state. |
| `S01` | **Sign In** | `/login` | Auth | Focused username/password authentication (`POST /auth/login`) with clean obsidian bento card (no `HealthFooter`; health/version lives on `S00` and `S17`). |
| `S02` | **Two-Factor Challenge** | `/login/totp` | Auth | 6-digit TOTP or one-time recovery code verification (`POST /auth/totp`). |
| `S03` | **Cluster Overview** | `/` | Overview | Real-time fleet health summary, active alerts strip, active user/subscription KPIs, SSE live updates. |
| `S04` | **Nodes Inventory** | `/nodes` | Infrastructure | Node fleet list, `enabled` filter, core badges (`xray`/`haproxy`), onboarding modal + REALITY keygen. |
| `S05` | **Node Detail & Telemetry** | `/nodes/:id` | Infrastructure | Single-node workbench: metrics timeseries, `hostinfo`, multi-core config preview/validate/diff/apply, chains, IP checks, sync/restart/reboot. |
| `S06` | **Chains** | `/chains` | Chains | Existing chains inventory table (`Name`, `Status`, `Hops`, core badges, `Last Probe/RTT`, `Linked Subscriptions`, `+ Create Chain` CTA) paired with selected chain `TransitPatchbay` topology viewer & Stepwise Hop Probe table. |
| `S06b` | **Create Chain** | `/chains/new` *(or modal overlay)* | Chains | Dedicated 1–16 hop composer flow (`Name`, `Label`, `Entry Port`, `Egress Mode`, ordered hops, live `TerminatingHopIdx` role tag, HAProxy/Xray placement validation preview, and `Create & Reconcile` CTA). |
| `S07` | **External Gateways** | `/gateways` | Infrastructure | Encrypted third-party gateway registry (`vless`, `vmess`, `trojan`, `ss`, `socks`, `http`, `wireguard`), SSRF validation feedback, node-scoped probing. |
| `S08` | **Users & Subscriptions** | `/users` | Users | Unified primary view: searchable/filterable VPN users with expandable nested **Subscriptions** directly beneath each user row (`▾`/`▸` chevron → `GET /subscriptions?user_id={id}`), `+ Add Subscription`, `Rotate Token`, `Edit`, and `Delivery / QR` launching the `480px` Subscription Delivery Drawer. |
| `S09` | **User Detail & Subscriptions** | `/users/:id` | Users | Dedicated single-user profile editor/status toggle/delete + owned subscriptions management and quick add. |
| `S10` | **Subscriptions & Delivery** | `/subscriptions` *(filtered/direct link)* & `480px` Drawer | Users | Cross-user/filtered subscriptions route (`/subscriptions?user_id=...&sub=:id`) and shared `480px` **Subscription Delivery Drawer** (QR, `sub_url`, `VLESS \| sing-box \| Clash \| HTML \| JSON` tabs, `?format=xray` note, token rotation). |
| `S11` | **Alerts & Incident Triage** | `/alerts` | Operations | Firing/resolved alert events, built-in & custom rule thresholds, active mutes, security webhook status. |
| `S12` | **IP Health & Rotations** | `/ip-lifecycle` | Operations | IPv4/IPv6 port reachability checks, manual check trigger, staged 5-step rotation wizard + rollback, one-click rotate history. |
| `S13` | **Cloud & DNS Providers** | `/providers` | Infrastructure | Built-in/plugin catalog, configured providers (`configured_keys`), create/delete, guided credential rotation workaround. |
| `S14` | **Audit Log** | `/audit` | Operations | Immutable audit event viewer with `actor`/`action`/`target_kind`/`target_id` filters, `limit+1` paging, JSON `meta` drawer. |
| `S15` | **Account Security & Sessions** | `/account` | System | Personal password change, TOTP setup/enable/disable + 8 recovery codes, own active session management. |
| `S16` | **Admin Accounts** | `/settings/admins` | System | Multi-admin list, create admin, delete admin (self/last guard), step-up password reset. |
| `S17` | **System Settings** | `/settings` | System | General/sub routing, core & client templates, subscription landing page live preview/reset, Telegram bot/test, SQLite backup download. |
| `P01` | **Subscription Portal** | `/<sub_prefix>/<sub_token>` | Public Consumer (`sub_listen`) | Standalone HTML status & client deep-link page for end-users (zero admin UI overlap). |

---

## 4. Global Chrome, Header Status Strip & Deep Linking

### 4.1 Floating Left Icon Rail (`64px` Capsule — Sole Primary Nav) & Streamlined Top Header Bar (`60px`)
Direction D ("Obsidian Gradient Bento") uses a clear single-source-of-truth navigation architecture spanning all **6 top-level sections** without redundant top-bar domain pills:

1. **Floating Left Icon Rail (`64px` floating capsule, `12px` inset, `20px` radius — Sole Primary Section Navigation):**
   - Groups icon buttons (`40×40px` pill targets with accessible hover/focus tooltips and a toggleable `220px` label flyout drawer) under the **6 sections**:
     - **Overview:** `Overview` (`S03`, `/`)
     - **Infrastructure:** `Nodes` (`S04`/`S05`, `/nodes`), `Gateways` (`S07`, `/gateways`), `Providers` (`S13`, `/providers`)
     - **Chains:** `Chains` (`S06`/`S06b`, `/chains`)
     - **Users:** `Users & Subscriptions` (`S08`/`S10`, `/users`, with direct/filtered `/subscriptions` deep-link support)
     - **Operations:** `Alerts` (`S11` — live numeric dot when `active_alerts_count > 0`, `/alerts`), `IP Lifecycle` (`S12`, `/ip-lifecycle`), `Audit Log` (`S14`, `/audit`)
     - **System (bottom-anchored):** `System Settings` (`S17`, `/settings`), `Admin Accounts` (`S16`, `/settings/admins`), `Account Security` (`S15`, `/account`)
   - Active route icon renders in a violet-gradient pill (`#5B40DF → #6D4FF2`) with `#FFFFFF` icon.

2. **Streamlined `TopPillNavBar` (`60px` sticky height — Context & Global Utilities Only):**
   - **Left Slot:** Compact `waygate` logo (minimalist `W-Ribbon` Brand Mark + `Space Grotesk` wordmark) + **Active Section / Context Pill** (`#0E0E15` / `--bg-pill-active-gradient`, e.g., `Overview · Cluster Overview`, `Infrastructure · Nodes`, `Chains · Topology`) indicating the active section without duplicating the rail's 6-section switcher.
   - **Right Quick-Action Cluster (`8px` gap):**
     - **`Search ⌘K` Pill Trigger:** Recessed `#0D0D14` pill input/button (`9999px`) with `⌘K` keycap shortcut for quick navigation across nodes, chains, users, and commands.
     - **`ActiveRotationChip`** *(conditional)*: Pill indicator whenever an `ip_rotation` is non-terminal (`Rotation #14 · exit-us-03 · Verifying`), linking to `/ip-lifecycle?tab=rotations`.
     - **`SSEHealthPill`**: `Live · 15s` (emerald dot + last `metric_tick` timestamp), `Reconnecting…` (`retry: 3000ms`), or `Polling Fallback` (when `503` 64-client cap is reached, with manual `Reconnect` action).
     - **Notifications Circular Icon Button (`40×40px`, `overflow: visible`):** Bell icon + unclipped live `active_alerts_count` badge (`2`) toggling the **`Notifications Center` Popover/Drawer** (`380px–420px` floating popover on desktop/tablet; bottom sheet/drawer on mobile) with `All | Firing | System` tabs, live `alert_events` / `ip_rotations` cards, `Mute 1h` / `Inspect` actions, `View all in Alerts ↗` (`S11`), `Notification Settings` (`S17`), and `"All clear · No active alerts"` empty state.
     - **Admin Profile Chip:** Displays `admin.username` + `2FA On/Off` status dot; dropdown links to `Account Security` (`S15`), `Admin Accounts` (`S16`), and `Sign Out` (`POST /api/v1/auth/logout`).

### 4.2 Deep-Linking & URL State Discipline
- All primary tabs and table filters serialize cleanly into query parameters (`?tab=config`, `?state=firing&source=rule`, `?status=active&search=...`, `?user_id=1&sub=3`, `?node_id=3`, `?range=24h`, `?limit=100&offset=100`) so operators can bookmark or share filtered incident views inside the private admin network.
- Unsaved edits inside drawers or config editors prompt before route navigation if dirty.

---

## 5. Responsive Navigation Shifts

| Viewport | Navigation Chrome | Secondary Tabs & Deep Views | Key Operational Trade-off |
|---|---|---|---|
| **Desktop (`>= 1280px`)** | Floating `64px` left icon rail capsule (sole primary section nav, expandable to `220px` flyout) + `60px` streamlined `TopPillNavBar` (compact `waygate` logo + active section/context pill + `Search ⌘K` + `ActiveRotationChip` + `SSEHealthPill` + `Notifications` Bell opening `380–420px` popover + `Admin` chip). | Horizontal pill tab bar inside `S05`, `S11`, `S12`, `S15`, `S17`; asymmetric 12-col bento grids (`S03`); split-pane config diff (`S05`), expandable nested subscriptions under Users (`S08`/`S10`) + `480px` Delivery Drawer, and side-by-side preview (`S17`). | Eliminates duplicate top-bar domain pills while unlocking `~156px` wider workspace than a permanent `220px` sidebar and keeping all 6 sections and 15 admin screens 1-click accessible. |
| **Tablet (`768px–1279px`)** | Same `64px` floating icon rail capsule (sole primary section nav, hover/tap `220px` flyout) + `60px` streamlined `TopPillNavBar` (compact logo + active context pill + `Search ⌘K` + `SSEHealthPill` + `Notifications` Bell popover + `Admin` chip). | Scrollable horizontal pill tabs; asymmetric 8-col bento grid; inspection & Subscription Delivery drawers open at `480px` overlay width. | Zero shell-layout jump between `1440px` and `1024px`; preserves clean uncluttered top bar across all screens. |
| **Mobile (`< 768px`)** | Compact `56px` top bar (Menu drawer button + Screen title + SSE dot + `Notifications` Bell opening bottom sheet/drawer + Admin button) + `280px` slide-over nav drawer (6 sections) + optional 4-item quick-triage bottom pill bar (`Overview`, `Nodes`, `Users`, `Alerts`). | Tabs collapse into horizontally scrollable pill strip; bento cards stack in 1 column (`12px` gutter); Users render as accordion cards (`▾`/`▸`) expanding nested subscription mini-cards + `100vw` Delivery Sheet; `hostinfo` and `config` stack vertically. | Prioritizes incident reading, node restart/sync, alert muting, and subscription link/QR sharing with `>= 44×44px` tap targets. |
