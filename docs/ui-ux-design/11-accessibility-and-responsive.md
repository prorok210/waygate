# 11 — Accessibility & Responsive Design Specification

**Standards Baseline:** WCAG 2.1 Level AA + Web Interface Guidelines  
**Scope:** Admin Console (`S00`–`S17`, including `S06c · Chain Detail`, & `Notifications Center` on `admin_listen`) and Public Subscription Portal (`P01`, server-rendered by `waygated` on `sub_listen`)  
**Synthetic Data & Localization Policy:** All examples use RFC 5737, RFC 3849, ULA, RFC 1918, and `example.com` data. All UI copy and ARIA labels support **EN and RU** via `I18nProvider` (examples below shown in English).

---

## 1. Accessibility Architecture (WCAG 2.1 AA)

### 1.1 Contrast Compliance Matrix (Direction D)

Every foreground/background pairing in Direction D — including every gradient endpoint — meets or exceeds WCAG 2.1 AA (`4.5:1` normal text, `3.0:1` large text `>= 18px` / `>= 14px` bold and UI component boundaries / graphical indicators).

| Element / Token Pair | Foreground | Background / Gradient Stop | Verified Ratio | Threshold & Criterion |
|---|---|---|---|---|
| Primary text on primary bento panel | `#F8FAFC` (`--text-primary`) | `#111118` (`--bg-surface`) | `17.97:1` | `>= 4.5:1` (1.4.3) |
| Primary text on elevated row/drawer | `#F8FAFC` (`--text-primary`) | `#171721` (`--bg-elevated`) | `17.00:1` | `>= 4.5:1` (1.4.3) |
| Secondary metadata on bento panel | `#A0A4B8` (`--text-secondary`) | `#111118` (`--bg-surface`) | `7.61:1` | `>= 4.5:1` (1.4.3) |
| Muted text / KPI decimals / line numbers | `#8B8FA3` (`--text-muted`) | `#111118` (`--bg-surface`) / `#171721` | `5.87:1` / `5.55:1` | `>= 4.5:1` (1.4.3) |
| Text on Hero Gradient Card (`SubscriptionDeliveryCard`) | `#F8FAFC` / `#A0A4B8` / `#8B8FA3` | `#241F42` (top-left wash) → `#172429` (bottom-right) | `14.87:1` / `6.30:1` / `4.86:1` | `>= 4.5:1` across all gradient stops (1.4.3) |
| Text on Ambient Canvas Glow (`--bg-canvas-glow`) | `#F8FAFC` / `#A0A4B8` / `#8B8FA3` | `#131022` (worst-case blended wash) | `17.84:1` / `7.55:1` / `5.65:1` | `>= 4.5:1` (1.4.3) |
| Active top-bar domain pill (`--bg-pill-active-gradient`) | `#F8FAFC` / `#9D86FF` | `#1E1938` → `#27204A` | `14.35–16.89:1` / `5.21–6.13:1` | `>= 4.5:1` (1.4.3) |
| Primary CTA pill gradient (`Button/Primary`) | `#FFFFFF` | `#5B40DF` → `#6D4FF2` (`--accent-cta-gradient`) | `6.47:1` → `5.18:1` | `>= 4.5:1` across 100% of pill (1.4.3) |
| Primary CTA hover gradient | `#FFFFFF` | `#6448EC` → `#7355F5` | `5.71:1` → `4.83:1` | `>= 4.5:1` (1.4.3) |
| Danger CTA button (`Button/Danger`) | `#FFFFFF` | `#B91C1C` (`--danger-action`, hover `#991B1B`) | `6.47:1` / `8.31:1` | `>= 4.5:1` (1.4.3) |
| Interactive control border | `#626780` (`--border-control`) | `#0D0D14` / `#111118` / `#171721` | `3.48:1` / `3.38:1` / `3.19:1` | `>= 3.0:1` (1.4.11) |
| Focus ring (`:focus-visible`) | `#9D86FF` (`--accent-signal`) | `#07070A` / `#111118` / `#171721` | `6.98:1` / `6.52:1` / `6.17:1` | `>= 3.0:1` (1.4.11 & 2.4.7) |
| Chart & Topology series strokes | `#8B6EFF` / `#4FD1C5` / `#D67BE8` | `#111118` (`--bg-surface`) | `5.17:1` / `10.08:1` / `7.03:1` | `>= 3.0:1` graphical (1.4.11) & `>= 4.5:1` labels |
| `StatusBadge` — OK (`Up` / `In Sync`) | `#34D399` | `#102C26` (`--tint-ok`) | `7.75:1` | `>= 4.5:1` (1.4.3) |
| `StatusBadge` — Warn (`Drifted` / `Limited`) | `#FBBF24` | `#2D2514` (`--tint-warn`) | `9.07:1` | `>= 4.5:1` (1.4.3) |
| `StatusBadge` — Crit (`Unreachable` / `Critical`) | `#F87171` | `#311B22` (`--tint-crit`) | `5.79:1` | `>= 4.5:1` (1.4.3) |
| `StatusBadge` — Info (`Gated` / `Info`) | `#60A5FA` | `#18263D` (`--tint-info`) | `5.97:1` | `>= 4.5:1` (1.4.3) |
| `StatusBadge` — Rotation Active (`Verifying`) | `#9D86FF` | `#211C38` (`--tint-violet`) | `5.66:1` | `>= 4.5:1` (1.4.3) |
| `StatusBadge` — Core (`Xray` / `HAProxy`) | `#4FD1C5` / `#D67BE8` | `#122C2D` / `#2B1B36` | `7.91:1` / `5.99:1` | `>= 4.5:1` (1.4.3) |
| `[REDACTED]` secret placeholder pill | `#FBBF24` | `#272038` (`--diff-redact-bg`) | `9.32:1` | `>= 4.5:1` (1.4.3) |
| `CodeDiffWorkbench` syntax key / directive | `#A5B4FC` (`--syntax-key`) | `#0D0D14` (`--bg-input`) / `#122524` (`add`) / `#29191F` (`del`) | `9.71:1` / `8.01:1` / `8.41:1` | `>= 4.5:1` (1.4.3) |
| `CodeDiffWorkbench` syntax string literal | `#6EE7B7` (`--syntax-string`) | `#0D0D14` / `#122524` / `#29191F` | `12.70:1` / `10.47:1` / `10.99:1` | `>= 4.5:1` (1.4.3) |
| `CodeDiffWorkbench` syntax number / boolean / port | `#FCD34D` (`--syntax-number`) | `#0D0D14` / `#122524` / `#29191F` | `13.43:1` / `11.07:1` / `11.62:1` | `>= 4.5:1` (1.4.3) |
| `CodeDiffWorkbench` syntax punctuation / comment | `#94A3B8` (`--syntax-punct`) | `#0D0D14` / `#122524` / `#29191F` | `7.55:1` / `6.22:1` / `6.54:1` | `>= 4.5:1` (1.4.3) |

> **Why White `#FFFFFF` on Raw `#7B61FF` / `#8B6EFF` Is Prohibited:** Pure `#FFFFFF` on `#7B61FF` (`4.20:1`) and `#8B6EFF` (`3.64:1`) fails WCAG 2.1 AA normal text (`4.5:1`). Direction D solves this by anchoring solid white-text pill CTAs strictly on `#5B40DF → #6D4FF2` (`5.18:1–6.47:1`), using `#9D86FF` (`6.52:1`) for dark-surface text/links/focus rings, and reserving `#7B61FF`/`#8B6EFF` for graphical arcs, glowing points, and translucent washes.
> **High-Contrast Mode (`@media (forced-colors: active)`) & Gradient Fallback:** Under Windows High Contrast / `forced-colors: active`, decorative ambient gradients (`--bg-canvas-glow`, `--bg-hero-gradient`) flatten cleanly to solid `Canvas` with `1px solid ButtonText` / `Highlight` rims so active pills, cards, and focus states never disappear.
> **QR Code Scanning Exception (Dark Theme):** QR SVGs (`TOTPSetupResponse.qr_svg` in `S15`, `SubscriptionPreviewDTO.qr_svg` in `S10`, and `P01`) MUST always render inside an explicit `#FFFFFF` container with `8px` (`--space-2`) quiet-zone padding so smartphone cameras never fail inverted dark-module recognition.

---

### 1.2 Non-Color-Only Triple Encoding (WCAG 1.4.1)

Color alone NEVER conveys operational state:
1. **Status Badges (`StatusBadge`):** Every status pairs **semantic color** + **distinct geometric `16×16` SVG glyph** (`check-circle`, `alert-triangle`, `x-circle`, `info/lock`, `dash/pause`) + **explicit localized text label**.
2. **Chart Series & Ring Gauges (`TelemetryChart`, `RingGauge`, `SegmentedQuotaBar`):** Multi-series area charts pair distinct colors (`#8B6EFF` vs `#4FD1C5`) with distinct stroke dash patterns (solid vs dashed `4 3`), interactive point markers, and an accessible data table fallback. `RingGauge` stays `<= 5` segments with direct count/`%` labels, and `SegmentedQuotaBar` pairs filled pill segments with explicit numeric labels (or explicit `"Unlimited"` pill when `traffic_limit_bytes === 0`).
3. **Config Diffs (`CodeDiffWorkbench`):** Rendered on flat, zero-gradient `#0D0D14` panes using contrast-checked syntax tokens (`--syntax-key` `#A5B4FC`, `--syntax-string` `#6EE7B7`, `--syntax-number` `#FCD34D`, `--syntax-punct` `#94A3B8`, all `>= 6.22:1` even over diff tints); added/removed lines pair background tint (`--diff-add-bg` / `--diff-del-bg`) with explicit `+` / `-` gutter symbols and `2px` border markers.
4. **Transit Patchbay (`TransitPatchbay` & `WrappingPatchbay`):** Rendered on a flat `#0D0D14`/`#13131D` surface with uniform `1px` structural borders (`#FFFFFF14` / `#FFFFFF24`) across all hop capsules and a 1-line header legend (`Entry Relay → Client Termination (Traffic Accounting) → Egress`). Hop types distinguish `xray` (pinwheel + `#4FD1C5` + `Client Termination · Billing` header tag with `#4FD1C5` dot/top strip on the Client Termination hop), `haproxy` (`1→2` fork + `#D67BE8` + `Entry Relay` tag), and `gateway` (hexagon + `#A0A4B8` + `Egress` tag) by shape and explicit text, while continuous `1.5px` directional arrows (`▸`/`▾`) and smooth curved cubic Bezier connectors pass behind opaque ping pills.

---

### 1.3 Keyboard Navigation, Tab Order & Focus Management

#### Global Landmarks & Skip Link
- Every authenticated view (`S03`–`S17`) exposes semantic HTML landmarks:
  - Skip Link as the very first focusable element (`<a href="#main-content" class="skip-link">Skip to main content</a>`), visually hidden until `:focus-visible`, jumping directly past `FloatingIconRail` and `TopPillNavBar`.
  - `<nav aria-label="Primary rail navigation">` for the expandable `FloatingIconRail` (`64px ↔ 220px`, persisted in `localStorage` `waygate.sidebar.expanded`): owns the **sole desktop/tablet brand lockup** (`W` collapsed / `W waygate` expanded as `<Link to="/">`, bottom expand toggle removed); every nav item carries an explicit `aria-label` (tooltip when collapsed) and `aria-current="page"` on the active route.
  - `<header>` containing `TopPillNavBar`: prominent bordered top-left Expand/Collapse sidebar toggle (`hidden md:inline-flex`, `data-testid="sidebar-toggle"`, `aria-expanded="true|false"`, localized `Expand sidebar` / `Collapse sidebar`), mobile-only `md:hidden` compact brand `<Link to="/">` (zero duplicate logo on desktop/tablet), `Search ⌘K`, `ActiveRotationChip`, interactive `LiveStatusPill`, `LangSwitcher` (`EN | RU`), `Notifications` Bell button with `aria-expanded`, `aria-controls="notifications-center"`, and `aria-label`, plus `AdminMenu` — zero duplicate active-section pill.
  - `<main id="main-content" tabindex="-1">` with `scroll-padding-top: 76px` (`scroll-margin-top: 76px` on section headings) so the sticky `60px` `TopPillNavBar` never obscures scrolled anchors or keyboard focus.

#### Focus Ring Policy
- Global `:focus-visible` rule: `outline: 2px solid #9D86FF; outline-offset: 2px;` paired with `4px` `focus/ringGlow` (`rgba(157, 134, 255, 0.28)`) halo (`6.52:1` on `#111118`, `6.17:1` on `#171721`, `6.98:1` on `#07070A`).
- **Strictly enforced across ALL interactive elements including admin dropdown menu items, row overflow menus, tabs, and radix primitives** — NEVER use bare `outline-none` without a visible `:focus-visible` indicator.
- Compound input wrappers (e.g., `SecretInput` inside a `12px`-rounded `#0D0D14` input well) use `:focus-within` on the container border (`#9D86FF`) while preserving individual inner button `:focus-visible` rings.

#### Composite Widget Keyboard Contracts
| Component | Keyboard Behavior |
|---|---|
| **`DataTable` Headers, Uniform Row Hover & Clickable Rows/Cards** | Column sort buttons inside `<th>` respond to `Enter`/`Space` (`aria-sort`). Table rows use `tr.group` so sticky first, middle, and sticky last columns highlight uniformly (`group-hover:bg-elevated-hover`). Clickable `KPICard`s, overview panels, and node/chain/user rows use semantic `<Link>` or keyboard-activatable row navigation (`Enter`/`Space`, stopping propagation on nested buttons) with visible `2px solid #9D86FF` `:focus-visible` rings. In `S08`, clicking/activating a user row navigates directly to `/users/:id` (zero inline accordion rows). In `S06`, activating a chain row navigates to `/chains/:id` **without** triggering a probe side effect. |
| **Custom Radix `Select` & `HoverPopover` (`common/ui/Select.tsx`, `common/ui/HoverPopover.tsx`)** | Replaces all native HTML `<select>` controls and renders interactive popovers (e.g., `SubscriptionChainsBadge` `N chains` popover backed by Radix `Popover`, never `HoverCard`) at `z-[60]` (above centered `Dialog` `z-50` and below `ConfirmDialog` `z-[70]`). `Select` supports `Space`/`Enter`/`ArrowDown` open, `ArrowUp`/`ArrowDown` navigation, typeahead, `Escape` close with focus return, and `2px solid #9D86FF` `:focus-visible` ring. `HoverPopover` opens on hover (fine/mouse pointer with `120ms`/`150ms` delays) or click/touch tap/`Enter`/`Space` toggle (`aria-expanded`, `waygate-touch-target`), exposes keyboard-tabbable `/chains/:id` links inside the popover, and closes on `Escape` or outside click with focus restoration. |
| **Shared `Tabs` & `SegmentedControl` (`S05`, `S10`, `S11`, `S12`, `S15`, `S17`, `TelemetryChart`, `NotificationsCenter`)** | Radix-backed `role="tablist"` / `role="radiogroup"` with Left/Right Arrow roving `tabindex` (`0` on active, `-1` on inactive), `Home`/`End` jump, and URL `?tab=...` synchronization. |
| **`TelemetryChart` (`S03`, `S05`)** | Chart SVG exposes focusable scrubber (`tabindex="0"`, `role="img"` + `aria-label` trend summary + `Left`/`Right Arrow` keyboard point scrub announcing timestamp and value via tooltip, plus visible table toggle). |
| **`TransitPatchbay` & Interactive Chain Canvas (`S06c`)** | Each Hop Capsule and Egress Terminator is focusable in hop order (`Tab` or Left/Right Arrow across the chain). Full-card hop drag-and-drop is paired with explicit keyboard **Move Up / Move Down** `<button>` controls (never drag-only), zoom toolbar buttons (`− / 100% / + / Auto-Fit`) carry explicit `aria-label`s, and inline broken-hop probe failure callouts expose accessible error text alongside crimson visual markers. |
| **`Dialog`, `Drawer`, `ConfirmDialog` & `NotificationsCenter`** | Shared `src/common/ui/` primitives enforce `role="dialog"` (`aria-modal="true"` on all modals, drawers, and mobile `NotificationsCenter` bottom sheets; `Escape` + outside-click close + focus restoration on desktop `NotificationsCenter` popover) or `role="alertdialog"` for destructive confirms. On open: focus moves to the dialog heading or first safe input (never auto-focusing Delete). Traps `Tab`/`Shift+Tab` inside modals/drawers, marks background inert, closes on `Escape` (prompting if dirty), and restores focus cleanly. |
| **`CodeDiffWorkbench` & `NodeCoreJsonEditor` (`S05`)** | Inside raw/template `<textarea>` or JSON editor, `Escape` exits editor focus traps (`Tab` preserves standard focus movement by default). |

---

### 1.4 Screen Reader Live Regions (`aria-live`) & Anti-Flood Rules

Because `waygated` emits `metric_tick` SSE events every `15s` (and potentially rapid `alert_transition` events), naive `aria-live` wiring would spam screen-reader users continuously.

| Event / UI Feedback | `aria-live` Politeness | Behavior & Debounce Rule |
|---|---|---|
| **SSE `metric_tick` (`15s` periodic)** | **NONE (`off`)** | Updates DOM text/cells silently. Never attach `aria-live` to `15s` numeric counters, sparklines, or the `LiveStatusPill` clock so screen readers are never interrupted every 15 seconds. |
| **SSE `LiveStatusPill` State Change** | `aria-live="polite"` | Announces ONLY connection/pause state transitions (`"Live updates paused."` / `"Live stream disconnected. Reconnecting…"` / `"Switched to 15-second polling fallback."` / `"Live stream connected."`). |
| **SSE `alert_transition` (`firing`)** | `aria-live="assertive"` (Critical) / `"polite"` (Warning/Info) | Announces concise summary once per transition: `"Critical alert firing: xray_down on edge-fra-01."` Coalesces burst arrivals (>3 events within 2s) into `"3 new alerts firing. Open Alerts to inspect."` |
| **SSE `node_status` (`sync` / `restart` / `config_apply`)** | `aria-live="polite"` | Announces only if the operator is viewing that node or triggered the action (`"Node edge-fra-01 configuration applied."`). If editing, announces `"Remote update received for edge-fra-01; review refresh banner."` |
| **Form Validation & `429 Retry-After`** | `role="alert"` (`assertive`) on submit error; `aria-describedby` per field | Moves focus to the first invalid field on failed form submission. During `429` countdown, announces `"Rate limited. Retry available in 42 seconds"` **once** (not every second tick!). |
| **Copy-to-Clipboard Feedback** | `aria-live="polite"` | Dedicated status announcement: `"Copied IPv4 address 192.0.2.10 for edge-fra-01 to clipboard."` |

---

### 1.5 Accessible Label Patterns for Monospace Identifiers & Icon Buttons

Icon-only buttons (`Copy`, `Reveal`, `Sync`, `Restart`, `Delete`, `Revoke`) MUST include entity-scoped `aria-label` attributes so screen-reader rotor/element lists are unambiguous:

- Copy node IP: `aria-label="Copy IPv4 address 192.0.2.10 for edge-fra-01"`
- Copy subscription URL: `aria-label="Copy subscription URL for alice.ops laptop-main"`
- Copy `client_uuid`: `aria-label="Copy client UUID for chain eu-relay-exit"`
- Reveal secret toggle: `aria-label="Reveal REALITY private key"`, `aria-pressed="false|true"`
- Row quick actions (`S04`): `aria-label="Sync node edge-fra-01"`, `aria-label="Restart core on edge-fra-01"`
- Session revoke (`S15`): `aria-label="Revoke session created Nov 30, 17:42"`
- Decorative icons inside labeled buttons or `StatusBadge`s carry `aria-hidden="true"`.

---

### 1.6 Typography, Forms, Locale & Reduced Motion Compliance

- **Typography Accessibility:**
  - `Space Grotesk` (wordmark, `H1`/`H2` headings, display numerals), `Quicksand` (all UI body/nav/buttons/tabs/tables/forms, strict `>= 11px` floor), and `JetBrains Mono` (`tabular-nums` + slashed zero `zero` for IPs/UUIDs/hashes/configs) bundle locally as `.woff2` with clean system fallback stacks (`font-display: swap`), avoiding invisible text (`FOIT`) and runtime CDN leaks.
- **Forms:**
  - Every input has an explicit `<label htmlFor>` (or `aria-label` in compact filter bars), meaningful `name`, appropriate `type` (`password`, `number`, `url`, `text`), `inputMode="numeric"` on 6-digit TOTP and port fields, `spellCheck={false}` on hostnames/IPs/tokens/UUIDs/usernames, and `autocomplete` (`username`, `current-password`, `new-password`, `one-time-code`, or `off` on technical infra inputs).
  - Never block paste (`onPaste` + `preventDefault` is strictly forbidden on passwords, TOTP codes, and raw configs).
  - Unsaved changes in `S05?tab=config`, `S06`, `S17`, or open drawers trigger a router navigation guard + `beforeunload` confirmation.
- **Locale-Safe Formatting:**
  - Timestamps use `Intl.DateTimeFormat` (displaying local timezone with UTC tooltip for `day`/`week`/`month` quota reset clarity).
  - Byte counters and RTTs use `Intl.NumberFormat` with `tabular-nums`.
- **Reduced Motion (`@media (prefers-reduced-motion: reduce)` — Global Reset):**
  - Enforced globally in `web-v2/src/styles/global.css` (`*, *::before, *::after { animation-duration: 0.01ms !important; animation-iteration-count: 1 !important; transition-duration: 0.01ms !important; scroll-behavior: auto !important; }`) rather than opt-in per-class rules, keeping status text labels (`Live`, `Paused`, `Syncing…`, `Probing…`) and static `#9D86FF` active path highlights visible.

---

## 2. Responsive Breakpoint Matrix (`1440×900` → `1024×768` → `390×844`)

Waygate prioritizes desktop bento telemetry density while guaranteeing full operational triage, node recovery (`sync`/`restart`/`mute`), and subscription QR/link sharing on tablet and mobile without horizontal page overflow.

### 2.1 Breakpoint Overview

| Aspect | Desktop (`>= 1280px`, Ref: `1440×900`) | Tablet (`768px–1279px`, Ref: `1024×768`) | Mobile (`< 768px`, Ref: `390×844`) |
|---|---|---|---|
| **Navigation Chrome** | Expandable `FloatingIconRail` (`64px` collapsed ↔ `220px` expanded, persisted in `waygate.sidebar.expanded`, sole desktop brand lockup `W` / `W waygate` → `/`, bottom toggle removed) + clean `60px` `TopPillNavBar` (prominent bordered top-left Expand/Collapse toggle `hidden md:inline-flex` + `Search ⌘K` + `LiveStatusPill` + `LangSwitcher` + `Notifications` Bell popover + `Admin` chip — zero duplicate desktop logo or section nav) | Same `64px ↔ 220px` expandable `FloatingIconRail` (sole brand lockup) + clean `60px` `TopPillNavBar` (top-left Expand/Collapse toggle) | `56px` compact top bar (Menu button + compact `md:hidden` Brand mark + screen title + SSE dot + `Notifications` Bell bottom sheet + Admin icon) + `280px` nav drawer (6 sections + `LangSwitcher` + `LiveStatusPill`) + consistent 5-item quick-triage bottom bar (`Overview`, `Nodes`, `Chains`, `Alerts`, `More` for `Users`/`Settings`) |
| **Outer Gutter & Grid** | `24px` padding, asymmetric `12-col` bento grid, `16px`–`20px` gap, `max-width: 1600px` | `20px` padding, `8-col` bento grid, `16px` gap | `12px` padding, `1-col` bento stack, `12px` gap, `env(safe-area-inset-*)` |
| **Touch & Hit Targets** | Standard `32–40px` pill controls (`pointer: fine`); whole KPI cards and node/chain/user rows clickable | `40px` controls; `>= 44×44px` on `pointer: coarse` | **Strict `44×44px` minimum hit target** on all filter pills, buttons, links, tabs, checkboxes, and clickable summary cards; full-width responsive search (`w-full sm:w-56`); `touch-action: manipulation` |
| **Dialogs & Drawers** | **All create/edit resource forms** use centered `Dialog` (`z-50`, `sm` `440px` / `md` `560px` / `lg` `740px`; `Select`/`HoverPopover` `z-[60]`; `ConfirmDialog` `z-[70]`); **read-only/inspection surfaces** (Notifications, Subscription Delivery, Alert Event Inspector, Audit Detail) use `480px`/`560px` right `Drawer` | Centered `Dialog` forms (`max-w-[calc(100vw-32px)]`); `480px` right `Drawer` for read-only inspection/delivery | Responsive centered `Dialog` forms (`max-h-[90dvh]`) & `100vw` full-screen read-only sheets (`overscroll-behavior: contain`) |

### 2.2 Per-Pattern Responsive Transformations

| UI Pattern / Screen Area | Desktop (`1440×900`) | Tablet (`1024×768`) | Mobile (`390×844`) |
|---|---|---|---|
| **Asymmetric Bento Grid (`S03`)** | 3-row bento (clickable decoupled KPIs incl. **Total Traffic**; `span 8` full-width `Cluster Telemetry` defaulting to `All Nodes (Cluster)` + `span 4` clickable nodes-only `RingGauge`; `span 5` clickable `Live Fleet` rows with verbatim `last_error` + `span 4` firing/resolved alerts + `span 3` clickable `Recent Audit Activity`). | 8-col reflow (clickable KPI grid + `span 8` full-width `Cluster Telemetry` + `4+4` `RingGauge`/Audit + `span 8` `Live Fleet` + `span 8` Alerts). | 1-col stack: clickable KPIs (incl. Total Traffic) → full-width `Cluster Telemetry` (`All Nodes`) → compact clickable `Live Fleet` summary cards (with verbatim `last_error` banner) → Alerts → Audit → `RingGauge`; `Add Node` (single `<Plus />` icon) stays in header row. |
| **`DataTable`, `Transport` Pills & Clean Users (`S04`, `S06`, `S08`, `S10`, `S11`, `S12`, `S14`)** | Always-visible inline filter strip (search + status pills + Radix `Select` + conditional `Reset`); full multi-column `36–40px` flat table with **uniform sticky-column row hover** (`tr.group`); `S04` `Transport` column renders `NodeTransportBadges` (`client xhttp`/`vision`, `L4 · passthrough`, zero `managed` noise); `S08` renders clean flat rows (single `New User` CTA, zero inline accordions, row click → `/users/:id`); `S10` renders **`N chains`** `HoverPopover` + multi-chip `Online IPs`. | Horizontal scroll wrapper inside table frame with sticky first identifier column and pinned trailing `Actions` column sharing uniform row hover (`group-hover:bg-elevated-hover`). | **Compact 2–3 Line Clickable Summary Cards (`Name + Core + Status`, secondary IP/transport line — zero `managed` noise, never 6-row `label:value` dumps):** `S08` renders clean clickable User cards navigating directly to `/users/:id` (zero accordion chevrons). |
| **`TransitPatchbay` & Interactive Chain Canvas (`S06c`)** | Full-width flat `#0D0D14`/`#13131D` horizontal Canvas (`184px` full-card draggable Hop Capsules, uniform `1px` borders, role header tags, zoom toolbar `−/100%/+/Auto-Fit` with auto scale-down on long chains, continuous directional arrowheads `▸`, inline broken-edge probe failure callout). | `Auto-Fit` zoom or **`2-Lane Tablet Wrap`** (`3` hops per row) with smooth curved cubic Bezier connectors behind opaque ping pills. | **Vertical Stepped Pipeline:** Full-width flat `#13131D` Hop Capsules stacked vertically with downward arrowheads (`▾`), `>= 44px` `Move Up`/`Move Down`, and inline failure callout. |
| **`CodeDiffWorkbench` & `NodeCoreForm` (`S05?tab=config`)** | Specialized Xray/HAProxy `NodeCoreForm` + `Form \| JSON Editor \| Diff` tabs (`Format JSON`, side-by-side flat `#0D0D14` diff). | **Tabbed Switcher** (`Candidate / Editor \| Live Deployed \| Unified Diff`) to preserve readable 80-char monospace lines. | **Tabbed Read/Sync View** + advisory banner on `raw`/`template` mode. |
| **`RotationStepper` (`S12`)** | Horizontal 5-node stepper (`Plan → Gate → Cutover → Verify → Complete`) + side-by-side IP diff + persistent `Rollback` guard. | Horizontal 5-node stepper; IP diff stacks cleanly below. | **Vertical 5-step timeline** with sticky bottom action bar holding the current stage CTA and `Rollback Rotation` (`>= 44px`). |
| **`SubscriptionDeliveryCard` (`S09` / `S10`, `P01`)** | Read-only `480px` right Subscription Delivery `Drawer`: `#FFFFFF`-backed QR + copyable `sub_url` + `VLESS \| sing-box \| Clash \| HTML \| JSON` `Tabs` + `?format=xray` note. | Read-only `480px` right overlay drawer (`max-width: calc(100vw - 80px)`). | **`100vw` Full-Screen Delivery Sheet** (`overscroll-behavior: contain`): QR Code + Copy `sub_url` first, followed by format pills and payload preview. |
| **`FormField` Layouts (All Create/Edit Resource Forms)** | 2-column field grids inside centered **`Dialog`** (`sm` `440px` / `md` `560px` / `lg` `740px`, `z-50`; `Select` portals `z-[60]`; nested `ConfirmDialog` `z-[70]`). | 2-column inside centered `Dialog` (`lg`) or 1-column inside `sm`/`md` `Dialog`. | Strictly **1-column vertical stack** inside responsive centered `Dialog` (`font-size: 16px` minimum on mobile inputs to prevent iOS auto-zoom; never disable pinch-zoom). |
| **Unified `TelemetryChart` (`S03`, `S05?tab=overview`)** | Responsive `ResizeObserver`-driven full-width edge-to-edge SVG plot (zero lateral whitespace); top-right `1h \| 6h \| 24h \| 7d` range switcher; `Window Avg` reference line; `S03` defaults to **`All Nodes (Cluster)`** aggregate; `S05` renders `CPU & Memory`, `Network RX/TX`, `Disk Utilization` (disk metrics only), and separate `Active Users` vs `Load1` axes/cards. | `span 8` (`S03`) or `2×2` (`S05`), full-width edge-to-edge plot. | 1-column stack (`180px` chart height, full-width edge-to-edge plot, touch-friendly scrubber tooltip + collapsible data table). |

---

## 3. Public Subscription Portal (`P01` on `sub_listen`) Accessibility & Responsive Rules

- **Server-Rendered Boundary:** Served independently by `waygated` (`internal/sub/handler.go` and `internal/sub/html.go`) — **excluded from `web-v2/` SPA routes** — with strict `Content-Security-Policy` (no external fonts/scripts/styles) and `X-Frame-Options: DENY`.
- **Mobile-First:** End-users primarily open `https://sub.example.com/sub/<token>` on iOS/Android phones. All app deep-link buttons (`Happ`, `v2rayNG`, `Hiddify`, `Streisand`, `Shadowrocket`, `Clash`), copy-URL button, and format links (`vless`, `singbox`, `clash`, `xray`, `xray-json`) must have `>= 44×44px` tap targets and clear contrast in both `dark` and `light` themes (`default_theme: system | dark | light`).
- **Inactive Status (`disabled` / `expired` / `limited`):** Renders semantic status badge (glyph + color + clear explanation) and `support_url` link without dead or broken action buttons.
- **Custom HTML Safety (`custom_template_html`):** `S17?tab=sub-page` preview renders inside `<iframe sandbox="">` so custom templates cannot execute scripts or affect the Admin Console DOM.
