# 11 — Accessibility & Responsive Design Specification

**Status:** Phase F Deliverable — v5 Visual Refinement (Greenfield UI/UX Planning — Zero Code Written)  
**Standards Baseline:** WCAG 2.1 Level AA + `ui-ux-pro-max` Accessibility & Responsive Guidelines + Web Interface Guidelines (`web-design-guidelines`)  
**Scope:** Admin Console (`S00`–`S17` & `Notifications Center` on `admin_listen`) and Public Subscription Portal (`P01` on `sub_listen`)  
**Synthetic Data Policy:** All examples use RFC 5737, RFC 3849, ULA, RFC 1918, and `example.com` data. All UI copy and ARIA labels are in **English**.

---

## 1. Accessibility Architecture (WCAG 2.1 AA)

### 1.1 Contrast Compliance Matrix (Obsidian Gradient Bento — Mathematically Verified)

Every foreground/background pairing in Direction D ("Obsidian Gradient Bento")—including every gradient endpoint—is verified in Python to meet or exceed WCAG 2.1 AA (`4.5:1` normal text, `3.0:1` large text `>= 18px` / `>= 14px` bold and UI component boundaries / graphical indicators).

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
1. **Status Badges (`StatusBadge`):** Every status pairs **semantic color** + **distinct geometric `16×16` SVG glyph** (`check-circle`, `alert-triangle`, `x-circle`, `info/lock`, `dash/pause`) + **explicit English text label**.
2. **Chart Series & Ring Gauges (`MetricAreaChart`, `RingGauge`, `SegmentedQuotaBar`):** Multi-series area charts pair distinct colors (`#8B6EFF` vs `#4FD1C5`) with distinct stroke dash patterns (solid `CPU/RX` vs dashed `4 3` `RAM/TX`), interactive point markers, and an accessible data table fallback (`ui-ux-pro-max` `data-table` rule). `RingGauge` stays `<= 5` segments with direct count/`%` labels, and `SegmentedQuotaBar` pairs filled pill segments with explicit numeric labels (`42.8 GiB / 100 GiB`).
3. **Config Diffs (`CodeDiffWorkbench`):** Rendered on flat, zero-gradient `#0D0D14` panes using WCAG-verified syntax tokens (`--syntax-key` `#A5B4FC`, `--syntax-string` `#6EE7B7`, `--syntax-number` `#FCD34D`, `--syntax-punct` `#94A3B8`, all `>= 6.22:1` even over diff tints); added/removed lines pair background tint (`--diff-add-bg` / `--diff-del-bg`) with explicit `+` / `-` gutter symbols and `2px` border markers.
4. **Transit Patchbay (`TransitPatchbay` & `WrappingPatchbay`):** Rendered on a calm flat `#0D0D14`/`#13131D` engineering surface (zero gradient background fills) with **uniform `1px` structural borders** (`#FFFFFF14` / `#FFFFFF24`) across all hop capsules and a 1-line header legend (`Entry Relay → Client Termination (Traffic Accounting) → Egress`). Hop types distinguish `xray` (official Project X / Xray 4-polygon `C4` pinwheel logo + `#4FD1C5` + explicit `Client Termination · Billing` top-header tag with `#4FD1C5` dot/top strip on `TerminatingHopIdx`), `haproxy` (centered `1→2` load-balancer fork + `#D67BE8` + `Entry Relay` tag), and `gateway` (hexagon + `#A0A4B8` + `Egress` tag) by shape AND explicit text (`xray`, `haproxy`, `gateway`), while continuous `1.5px` directional arrows (`▸`/`▾`) and smooth curved cubic Bezier connectors (`WrappingPatchbay`) pass behind opaque ping pills showing `wg0 · 4 ms ✓` vs `Skipped` vs `Timeout ✗`. `ProbeRow` RTTs render cleanly without decorative latency bars.

---

### 1.3 Keyboard Navigation, Tab Order & Focus Management

#### Global Landmarks & Skip Link
- Every authenticated view (`S03`–`S17`) exposes semantic HTML landmarks:
  - Skip Link as the very first focusable element (`<a href="#main-content" class="skip-link">Skip to main content</a>`), visually hidden until `:focus-visible`, jumping directly past `FloatingIconRail` and `TopPillNavBar`.
  - `<nav aria-label="Primary rail navigation">` for the `64px` `FloatingIconRail` (**sole primary section navigation**; every icon button carries an explicit `aria-label`, tooltip, and `aria-current="page"` on the active route; the expand button toggles `aria-expanded` on the `220px` label flyout).
  - `<header>` containing the streamlined `TopPillNavBar` (compact `waygate` mark + active section/context pill, `Search ⌘K` command trigger, `ActiveRotationChip`, `SSEHealthPill`, `Notifications` Bell button with `aria-expanded`, `aria-controls="notifications-center"`, and `aria-label="Notifications: N active"`, plus `AdminMenu` — zero duplicate 6-section `DomainTrack`).
  - `<main id="main-content" tabindex="-1">` with `scroll-padding-top: 76px` (`scroll-margin-top: 76px` on section headings) so the sticky `60px` `TopPillNavBar` never obscures scrolled anchors or keyboard focus (`ui-ux-pro-max` `focus-not-obscured`).

#### Focus Ring Policy
- Global `:focus-visible` rule: `outline: 2px solid #9D86FF; outline-offset: 2px;` (`6.52:1` on `#111118`, `6.17:1` on `#171721`, `6.98:1` on `#07070A`).
- NEVER use `outline: none` without a visible `:focus-visible` replacement.
- Compound input wrappers (e.g., `SecretInput` with reveal/copy buttons inside a `12px`-rounded `#0D0D14` input well) use `:focus-within` on the container border (`#9D86FF`) while preserving individual inner button `:focus-visible` rings.

#### Composite Widget Keyboard Contracts
| Component | Keyboard Behavior |
|---|---|
| **`DataTable` Headers, Expandable User Rows & Actions** | Column sort buttons inside `<th>` respond to `Enter`/`Space` (`aria-sort`). In `S08`/`S10`, expandable User row chevrons (`▸`/`▾`) are native `<button aria-expanded="true|false" aria-controls="...">` controls toggling nested Subscriptions cleanly via `Enter`/`Space`. Row primary links use native `<a href>` (preserving Cmd/Ctrl+click and middle-click); row action buttons are native `<button>`s. |
| **Tab Lists (`S05`, `S11`, `S12`, `S15`, `S17`) & Domain Pills** | `role="tablist"` with Left/Right Arrow roving `tabindex` (`0` on active tab, `-1` on inactive tabs), `Home`/`End` jump, and URL `?tab=...` synchronization. |
| **`MetricAreaChart` (`S03`, `S05`)** | Chart SVG exposes focusable scrubber (`tabindex="0"`, `role="img"` + `aria-label` trend summary + `Left`/`Right Arrow` keyboard point scrub announcing timestamp and value via tooltip, plus visible table toggle). |
| **`TransitPatchbay` (`S06`)** | Each Hop Capsule and Egress Terminator is focusable in hop order (`Tab` or Left/Right Arrow across the chain). Inside the Chain Composer, reordering hops provides explicit **Move Up / Move Down** `<button>` controls alongside drag-and-drop (never drag-only). |
| **`SlideOverInspector`, `ConfirmDialog` & `NotificationsCenter`** | `role="dialog"` (`aria-modal="true"` on modal/mobile sheets; non-blocking popover `Escape` + outside-click close on desktop `NotificationsCenter`) or `role="alertdialog"` for destructive confirms. On open: focus moves to the dialog heading or first safe input (never auto-focusing a destructive Delete button!). Traps `Tab`/`Shift+Tab` inside modals/drawers, marks background `#app-shell` as `inert`, closes on `Escape` (prompting if form is dirty), and restores focus cleanly to the triggering element (`Btn/Close` `32×32px` centers `16×16` `Icon/Close` at `(8, 8)` with `>= 44×44px` hit area on mobile). Inside `NotificationsCenter`, `All \| Firing \| System` uses `role="tablist"` keyboard semantics. |
| **`CodeDiffWorkbench` (`S05`)** | Inside raw/template `<textarea>` or editor, `Escape` or a documented toolbar shortcut exits editor focus traps (`Tab` preserves standard focus movement by default so keyboard-only operators are never trapped). |

---

### 1.4 Screen Reader Live Regions (`aria-live`) & Anti-Flood Rules

Because `waygated` emits `metric_tick` SSE events every `15s` (and potentially rapid `alert_transition` events), naive `aria-live` wiring would spam screen-reader users continuously.

| Event / UI Feedback | `aria-live` Politeness | Behavior & Debounce Rule |
|---|---|---|
| **SSE `metric_tick` (`15s` periodic)** | **NONE (`off`)** | Updates DOM text/cells silently. Never attach `aria-live` to `15s` numeric counters, sparklines, or the `Live · 15s` clock so NVDA/VoiceOver are never interrupted every 15 seconds. |
| **SSE `SSEHealthPill` State Change** | `aria-live="polite"` | Announces ONLY connection state transitions (`"Live stream disconnected. Reconnecting…"` / `"Switched to 15-second polling fallback."` / `"Live stream connected."`). |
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
- **Reduced Motion (`@media (prefers-reduced-motion: reduce)`):**
  - Disables SSE `600ms` row highlight pulse, active chart node glow animation, `WrappingPatchbay` live transit pulse/packet loop (`--motion-transit-pulse`), hop reorder ghost scale (`--motion-drag-lift`) and Bezier reflow (`--motion-bezier-reflow`), SVG spinner rotation (shows static `Icon/StatusInfo` + `"Syncing…"` text), and slide-over translation (`transform: none`, instant `opacity` fade or immediate mount).

---

## 2. Responsive Breakpoint Matrix (`1440×900` → `1024×768` → `390×844`)

Waygate prioritizes desktop bento telemetry density while guaranteeing full operational triage, node recovery (`sync`/`restart`/`mute`), and subscription QR/link sharing on tablet and mobile without horizontal page overflow.

### 2.1 Breakpoint Overview

| Aspect | Desktop (`>= 1280px`, Ref: `1440×900`) | Tablet (`768px–1279px`, Ref: `1024×768`) | Mobile (`< 768px`, Ref: `390×844`) |
|---|---|---|---|
| **Navigation Chrome** | `64px` floating `FloatingIconRail` capsule (**sole primary section nav**, `12px` inset, `20px` radius, toggleable `220px` flyout) + `60px` streamlined `TopPillNavBar` (compact `waygate` logo + active context pill + `Search ⌘K` + `SSEHealthPill` + `Notifications` Bell popover + `Admin` chip) | `64px` floating `FloatingIconRail` (sole primary section nav, tooltip + `220px` overlay flyout) + `60px` streamlined `TopPillNavBar` (compact logo + active context pill + `Search ⌘K` + `SSEHealthPill` + `Notifications` Bell popover + `Admin` chip) | `56px` compact top bar (Menu button + screen title + SSE dot + `Notifications` Bell opening bottom sheet/drawer + Admin icon) + `280px` slide-over nav drawer (6 sections) + optional 4-item quick-triage bottom pill bar (`Overview`, `Nodes`, `Users`, `Alerts`) |
| **Outer Gutter & Grid** | `24px` padding, asymmetric `12-col` bento grid, `16px`–`20px` gap, `max-width: 1600px` | `20px` padding, `8-col` bento grid, `16px` gap | `12px` padding, `1-col` bento stack, `12px` gap, `env(safe-area-inset-*)` |
| **Touch & Hit Targets** | Standard `32–40px` pill controls (`pointer: fine`) | `40px` controls; `>= 44×44px` on `pointer: coarse` | **Strict `44×44px` minimum hit target** on all pill buttons, links, tabs, checkboxes, and copy triggers; `touch-action: manipulation` |
| **Overlay Drawers** | `480px` (including Subscription Delivery Drawer) / `560px` (`CodeDiffWorkbench`) right `SlideOverInspector` (`16px` rim) | `480px` right overlay sheet | `100vw` full-screen sheet (`overscroll-behavior: contain`) |

### 2.2 Per-Pattern Responsive Transformations

| UI Pattern / Screen Area | Desktop (`1440×900`) | Tablet (`1024×768`) | Mobile (`390×844`) |
|---|---|---|---|
| **Asymmetric Bento Grid (`S03`)** | 2-row asymmetric bento (`3 + 6 + 3` top row; `5 + 3 + 4` bottom row) with `MetricAreaChart`, `RingGauge`, `SegmentedQuotaBar`, and `SubscriptionDeliveryCard`. | 8-col reflow (`4 + 4` KPI/Ring + full-width `span 8` `MetricAreaChart` + `span 8` `Live Fleet` bento list). | 1-col vertical stack: Active Alerts banner -> KPI summary bento -> `MetricAreaChart` -> `Live Fleet` pill rows -> `RingGauge`. |
| **`DataTable` & Expandable Users (`S04`, `S08`, `S10`, `S11`, `S12`, `S14`)** | Full multi-column `36–40px` flat table inside `16px` bento container (`Name`, `Core`, `IPv4/IPv6`, `Sync`, `CPU/RAM`, `RTT`, `Actions`); `S08` rows expand inline nested Subscriptions panel (`+ Add Subscription`, `Delivery / QR`, `Rotate Token`, `Edit`). | Horizontal scroll wrapper inside table frame with sticky first identifier column (`Name` / `Username`) and pinned trailing `Actions` column (`min-width` preserved). | **Bento Pill-Row & Accordion Cards (`div`/`li` list):** `12px`-radius `#171721` rows (`S08` renders as **Accordion User Cards** with `44×44px` `▸`/`▾` expand toggle revealing stacked nested subscription mini-cards with `Delivery / QR`, `Rotate Token`, `Edit`, and `+ Add Subscription` pill actions). |
| **`TransitPatchbay` & `WrappingPatchbay` (`S06`, `S06b`)** | Flat `#0D0D14`/`#13131D` horizontal bus (`184px` Hop Capsules with uniform `1px` structural borders `#FFFFFF14`/`#FFFFFF24`, top-header role tags `Entry Relay` / `Client Termination · Billing` with `#4FD1C5` dot & top accent strip / `Egress`, 1-line header legend, continuous `1.5px` directional arrowheads `▸` & smooth curved cubic Bezier connectors behind opaque ping pills, animated hop reorder & live transit pulse). | **`2-Lane Tablet Wrap`** (`3` hops per row, `gap: 16px`) with **smooth curved cubic Bezier connectors** linking row 1 → row 2 behind opaque ping pills and ending in directional arrowhead (`▸`) entering row 2's first hop, strictly centered `Btn/Probe Chain` (`"Probe Selected"`), and clean `ProbeRow` RTTs (no progress bar). | **Vertical Stepped Pipeline:** Full-width flat `#13131D` Hop Capsules (`100%` width, uniform `1px` borders & role tags) stacked vertically with continuous top-to-bottom `1.5px` bus stems passing **behind** opaque ping pills and ending in downward arrowheads (`▾`) entering every next hop. |
| **`CodeDiffWorkbench` (`S05?tab=config`)** | Side-by-side 2-column flat `#0D0D14` diff (`Deployed` left, `Rendered` right) with synchronized vertical scroll. | **Tabbed Switcher** (`Candidate / Editor` \| `Live Deployed` \| `Unified Diff`) to preserve readable 80-char monospace line width. | **Tabbed Read/Sync View** + prominent banner on `raw`/`template` mode: *"Full raw config editing is best suited for desktop viewports; horizontal scroll enabled inside editor."* |
| **`RotationStepper` (`S12`)** | Horizontal 5-node stepper (`Plan → Gate → Cutover → Verify → Complete`) + side-by-side IP diff + persistent `Rollback` guard. | Horizontal 5-node stepper with compact step labels; IP diff stacks cleanly below. | **Vertical 5-step timeline** with sticky bottom action bar holding the current stage pill CTA and `Rollback Rotation` guard (`>= 44px` tall). |
| **`SubscriptionDeliveryCard` (`S08` / `S10`, `P01`)** | `480px` right Subscription Delivery Drawer (`SlideOverInspector`): `#FFFFFF`-backed QR + copyable `sub_url` + `VLESS \| sing-box \| Clash \| HTML \| JSON` format tabs + `?format=xray` note. | `480px` right overlay drawer (`max-width: calc(100vw - 80px)`). | **`100vw` Full-Screen Delivery Sheet** (`overscroll-behavior: contain`): **QR Code + Copy `sub_url` pill CTA first**, followed by scrollable `VLESS \| sing-box \| Clash \| HTML \| JSON` pills, `?format=xray` note, and payload preview. |
| **`FormField` Layouts (Create Node, Chain, User, Settings)** | 2-column field grids (`span 6` pairs inside `480px`/`560px` drawers or full forms). | 2-column on wide pages, 1-column inside `480px` drawers. | Strictly **1-column vertical stack** (`font-size: 16px` minimum on mobile inputs to prevent iOS auto-zoom; never disable pinch-zoom). |
| **`MetricAreaChart` (`S03`, `S05?tab=overview`)** | `span 6` hero (`S03`) or `2×2` grid (`S05`: `CPU`, `Memory`, `Network RX/TX`, `Disk & Load`). | `span 8` (`S03`) or `2×2` (`span 4` each in 8-col grid). | 1-column stack (`180px` chart height, touch-friendly scrubber tooltip + collapsible data table). |

---

## 3. Public Subscription Portal (`P01` on `sub_listen`) Accessibility & Responsive Rules

- Served independently by `waygated` (`internal/sub/handler.go`) with strict `Content-Security-Policy` (no external fonts/scripts/styles) and `X-Frame-Options: DENY`.
- **Mobile-First:** End-users primarily open `https://sub.example.com/sub/<token>` on iOS/Android phones. All app deep-link buttons (`Happ`, `v2rayNG`, `Hiddify`, `Streisand`, `Shadowrocket`, `Clash`), copy-URL button, and format links (`vless`, `singbox`, `clash`, `xray`, `xray-json`) must have `>= 44×44px` tap targets and clear contrast in both `dark` and `light` themes (`default_theme: system | dark | light`).
- **Inactive Status (`disabled` / `expired` / `limited`):** Renders semantic status badge (glyph + color + clear explanation) and `support_url` link without dead or broken action buttons.
- **Custom HTML Safety (`custom_template_html`):** `S17?tab=sub-page` preview renders inside `<iframe sandbox="">` so custom templates cannot execute scripts or affect the Admin Console DOM.
