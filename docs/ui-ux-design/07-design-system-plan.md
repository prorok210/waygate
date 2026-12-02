# 07 — Design System Specification (Direction D)

**Selected Direction:** Direction D — Dark Obsidian Bento (`06-art-direction.md`)  
**Ground Truth:** Go backend (`internal/server/`, `internal/metrics/`, `internal/sub/`), `docs/openapi.yaml`, `04-information-architecture.md`, `06-art-direction.md`, `10-backend-to-ui-mapping.md`  
**Accessibility & Token Pipeline:** WCAG 2.1 Level AA (`>= 4.5:1` text, `>= 3.0:1` UI/graphics) across all surfaces, gradient stops, and focus states. Design tokens in `tokens.css` are bound into Tailwind v4 via `@theme` in `web-v2/src/styles/global.css` and enforced by `token-lint` (zero raw hex literals or off-scale radii in TSX).  
**Synthetic Data & Localization:** All specimen IPs, domains, UUIDs, and identifiers use RFC 5737 (`192.0.2.0/24`, `198.51.100.0/24`, `203.0.113.0/24`), RFC 3849 (`2001:db8::/32`), ULA (`fd00:db8::/48`), RFC 1918 (`10.250.0.0/24`), and `example.com`. UI supports **EN and RU** via `I18nProvider` and `LangSwitcher` (examples below shown in English).

---

## 1. Unified Shell Geometry & Layout Reconciliation

Direction D unifies all authenticated screens (`S03`–`S17`, including `S06c · Chain Detail`, with standalone `S04b` removed in Round 2) under an expandable floating sidebar + clean top utility bar bento shell (`64px ↔ 220px` / `60px` / asymmetric `12-col` grid) with **zero duplicate top navigation**.

| Structural Region | Desktop (`>= 1280px`) | Tablet (`768px–1279px`) | Mobile (`< 768px`, tested at `390×844`) |
|---|---|---|---|
| **Floating Left Sidebar (`FloatingIconRail`)** *(Sole Section Nav & Single Desktop Logo)* | `64px` collapsed icon rail (`W`) smoothly expanding on hover/focus as a `220px` overlay (`W waygate`, `12px` outer inset, `20px` radius, `1px` rim); brand navigates to `/`; zero manual toggle | `64px` ↔ `220px` hover/focus floating capsule (`12px` inset, `20px` radius, single brand home, tooltip + overlay expand) | Hidden; opens as `280px` slide-over drawer (with `LangSwitcher` + `LiveStatusPill`) + 5-item bottom quick-triage bar (`Overview`, `Nodes`, `Chains`, `Alerts`, `More`) |
| **`TopPillNavBar`** *(Global Utilities)* | `60px` sticky height aligned to `max-w-[1440px]` (**no duplicate desktop brand logo or sidebar toggle** + `Search ⌘K` + conditional `ActiveRotationChip` + `LiveStatusPill` + `LangSwitcher` + rounded `[Bell \| count]` `Notifications` pill + `Admin` chip — zero active-section pill) | `60px` sticky height (`Search ⌘K` + `LiveStatusPill` + `LangSwitcher` + `[Bell \| count]` `Notifications` pill + `Admin` chip) | `56px` compact top bar (Menu button + compact `waygate` brand lockup `md:hidden` + SSE dot + `Notifications` pill opening bottom sheet + Admin button) |
| **Main Workspace Canvas** | Fluid (`flex: 1`), `max-width: 1600px`, `24px` outer padding, asymmetric `12-col` bento grid, `16px`–`20px` card gap | Fluid, `20px` outer padding, `8-col` bento grid, `16px` card gap | Fluid, `12px` outer padding, single-column bento stack, `12px` gap (`env(safe-area-inset-*)`) |
| **`Drawer` (`SlideOverInspector`)** | `480px` default (including Subscription Delivery Drawer) / `560px` wide (config diff), `16px` left radius rim | `480px` overlay sheet (`max-width: calc(100vw - 80px)`) | `100vw` full-viewport modal sheet (`overscroll-behavior: contain`) |
| **Base Spacing Grid** | `4px` base unit (`4, 8, 12, 16, 20, 24, 32`) | `4px` base unit | `4px` base unit (`>= 44×44px` interactive touch hit targets) |

---

## 2. Visual Foundations

### 2.1 Color & Gradient System (`Waygate / Tokens` — Dark Mode)

All admin console colors use `color-scheme: dark` and `<meta name="theme-color" content="#07070A">`. All tokens are declared in `web-v2/src/styles/tokens.css`, exported into Tailwind v4 `@theme` in `web-v2/src/styles/global.css` (`--color-*`, `--radius-*`, `--font-*`, `--spacing-*`), and verified against WCAG 2.1 AA (`>= 4.5:1` normal text, `>= 3.0:1` UI boundaries and graphical indicators).

#### Surface, Text & Border Tokens

| CSS Variable | FigCraft Token | Hex / Value | Usage | Contrast / Notes |
|---|---|---|---|---|
| `--bg-canvas` | `bg/canvas` | `#07070A` | Root obsidian viewport canvas (`<html>` / `<body>`) | Base luminance plane |
| `--bg-rail` | `bg/rail` | `#0E0E15` | `64px` floating icon rail capsule & `60px` top pill track | Crisp separation from `#07070A` |
| `--bg-surface` | `bg/surface` | `#111118` | Primary bento cards, `DataTable` body | `+3%` obsidian step |
| `--bg-elevated` | `bg/elevated` | `#171721` | Table headers, pill list rows, popovers, drawers, modals, tooltips | `+5%` obsidian step |
| `--bg-input` | `bg/input` | `#0D0D14` | Text inputs, selects, flat `CodeDiffWorkbench` monospace wells, flat `TransitPatchbay` outer bay (`#13131D` hop capsules) | Recessed calm well (zero gradient clutter) |
| `--bg-backdrop` | `bg/backdrop` | `rgba(4, 4, 8, 0.72)` | Scrim behind modals and slide-over drawers | Dimming layer |
| `--text-primary` | `text/primary` | `#F8FAFC` | Headings, KPI integer numerals, primary cell identifiers | `17.97:1` on surface; `17.00:1` on elevated |
| `--text-secondary` | `text/secondary` | `#A0A4B8` | Column headers, metadata, timestamps, secondary prose | `7.61:1` on surface; `7.20:1` on elevated |
| `--text-muted` | `text/muted` | `#8B8FA3` | KPI decimal/unit suffixes, placeholders, line numbers, disabled hints | `5.87:1` on surface; `5.55:1` on elevated; `4.86:1` on hero wash |
| `--border-hairline` | `border/hairline` | `rgba(255, 255, 255, 0.08)` | Structural `1px` bento card & pill-row dividers (`~#23232C`) | Subtle non-interactive framing |
| `--border-rim` | `border/rim` | `rgba(255, 255, 255, 0.14)` | Floating overlay rims (modals, drawers, toasts, menus) | Crisp floating edge |
| `--border-control` | `border/control` | `#626780` | Interactive input, select, checkbox, secondary button borders | `3.38:1` on surface; `3.19:1` on elevated; `3.48:1` on input (`>=3:1`) |
| `--border-control-hover` | `border/controlHover` | `#8388A6` | Hover state for interactive inputs and secondary controls | `5.40:1` on surface; `5.11:1` on elevated |

#### Accent, Button-Tier, Focus, Semantic Status & Diff Tokens

| CSS Variable | FigCraft Token | Hex / Gradient Value | Usage | Contrast / Notes |
|---|---|---|---|---|
| `--bg-canvas-glow` | `bg/canvasGlow` | `radial-gradient(ellipse 60% 45% at 15% 0%, rgba(123,97,255,0.10), transparent 70%), radial-gradient(ellipse 45% 40% at 88% 8%, rgba(79,209,197,0.05), transparent 65%)` | Ambient viewport wash over `#07070A` | Worst-case `#131022`: `#F8FAFC` `17.84:1`, `#A0A4B8` `7.55:1` |
| `--bg-hero-gradient` | `bg/heroGradient` | `linear-gradient(135deg, rgba(123,97,255,0.18) 0%, rgba(17,17,24,0.96) 55%, rgba(79,209,197,0.10) 100%)` | Signature `SubscriptionDeliveryCard` (`S10`) | Stops `#241F42`/`#172429`: `#F8FAFC` `14.87–15.20:1`, `#8B8FA3` `4.86–4.96:1` |
| `--bg-pill-active-gradient` | `bg/pillActiveGradient` | `linear-gradient(135deg, #1E1938 0%, #27204A 100%)` | Active tab / segmented control / filter pill (`Events`, `1h`, `Enabled`) | `#F8FAFC` `14.35–16.89:1`, `#9D86FF` `5.21–6.13:1` |
| `--border-hero-gradient` | `border/heroGradient` | `linear-gradient(135deg, rgba(255,255,255,0.12) 0%, rgba(139,110,255,0.34) 100%)` | `1px` hairline rim on hero bento cards (`S10`) | Highlights delivery anchor |
| `--accent-primary` | `accent/primary` | `#7B61FF` | Brand electric violet base (glows, brand badge, non-text marks) | `4.47:1` on surface (`>=3:1` graphics) |
| `--accent-series-violet` | `accent/seriesViolet` | `#8B6EFF` | Primary `TelemetryChart` stroke, active chart point, `RingGauge` slice, `ProportionalBar` fill | `5.17:1` on surface; `4.89:1` on elevated |
| `--hatch-pattern-violet` | `chart/hatchViolet` | `45°` repeating `1px` SVG pattern (`rgba(157,134,255,0.28)`, `6px` spacing) | CVD-safe diagonal hatch fill on active `TelemetryChart` slice | Non-color geometric pattern encoding (WCAG 1.4.1) |
| `--hatch-pattern-teal` | `chart/hatchTeal` | `45°` repeating `1px` SVG pattern (`rgba(79,209,197,0.24)`, `6px` spacing) | Secondary series hatch overlay & IP transition diff band | Non-color geometric pattern encoding (WCAG 1.4.1) |
| `--focus-ring` / `--accent-signal` | `focus/ring` (`focus/ringGlow` `rgba(157,134,255,0.28)` 4px halo) / `accent/signal` | `#9D86FF` | `:focus-visible` `2px` ring + `4px` halo across all controls & menus, active chain bus, text links | `6.52:1` on surface; `6.17:1` on elevated; `6.98:1` on canvas |
| `--btn-primary-bg` / `--accent-cta-gradient` | `btn/primaryStart` → `btn/primaryEnd` | `linear-gradient(135deg, #5B40DF 0%, #6D4FF2 100%)` | Primary pill CTA & active rail icon pill (`#FFFFFF` label) | `#FFFFFF`: `6.47:1` at `#5B40DF` → `5.18:1` at `#6D4FF2` |
| `--btn-primary-hover` / `--accent-cta-gradient-hover` | `accent/ctaGradientHover` | `linear-gradient(135deg, #6448EC 0%, #7355F5 100%)` | Primary pill CTA hover (`#FFFFFF` label) | `#FFFFFF`: `5.71:1` at `#6448EC` → `4.83:1` at `#7355F5` |
| `--btn-secondary-bg` / `--btn-secondary-border` | `btn/secondaryBg`, `btn/secondaryBorder`, `btn/secondaryText` | `#171721` / `#626780` / `#F8FAFC` | Secondary pill buttons (`Run IP Checks`, `Probe All`, `Sync`, `Restart`, `Edit`, `Probe Chain`) | `#F8FAFC` `17.00:1`; border `3.19:1` (`>=3:1`) |
| `--btn-ghost-hover` | `btn/ghostHover`, `btn/ghostText` | `#171721` / `#A0A4B8` | Ghost buttons (`Cancel`, `Reset`, tertiary triggers) | Low-glare interactive fill |
| `--btn-danger-bg` / `--danger-action` | `btn/dangerBg` / `btn/dangerHover` | `#B91C1C` (hover `#991B1B`; outline tint `#311B22`, border `#F87171`) | Solid Danger modal/rollback CTA (`#FFFFFF` label) & Danger outline (`#F87171` label) | `6.47:1` solid (`8.31:1` hover); `5.79:1` outline |
| `--accent-tint` | `accent/tint` | `rgba(123, 97, 255, 0.14)` | Selected table row tint, drag-drop target, active hover pill | Low-glare selection fill |
| `--accent-series-teal` | `accent/seriesTeal` | `#4FD1C5` | Secondary chart series (`TX`/RAM), `RingGauge` slice, `xray` transit pill | `10.08:1` on surface; `7.91:1` on `--tint-teal` (`#122C2D`) |
| `--accent-series-orchid` | `accent/seriesOrchid` | `#D67BE8` | Tertiary `RingGauge` slice, `gateway` hop distinction | `7.03:1` on surface; `5.99:1` on `--tint-orchid` (`#2B1B36`) |
| `--status-ok` | `status/ok` | `#34D399` | Healthy / `xray_up` / `In Sync` / `active` / `completed` | `9.78:1` on surface; `7.75:1` on `--tint-ok` (`#102C26`) |
| `--status-warn` | `status/warn` | `#FBBF24` | `Drifted` / `limited` / `Warning` / `Reconnecting` / `rolled_back` | `11.26:1` on surface; `9.07:1` on `--tint-warn` (`#2D2514`) |
| `--status-crit` | `status/crit` | `#F87171` | `Unreachable` / `Apply Error` / `Critical` / `failed` / Danger outline | `6.80:1` on surface; `5.79:1` on `--tint-crit` (`#311B22`) |
| `--status-info` | `status/info` | `#60A5FA` | `gated` / `cutting_over` / `verifying` / `Info` alert / `xray` badge | `7.39:1` on surface; `5.97:1` on `--tint-info` (`#18263D`) |
| `--status-muted` | `status/muted` | `#A0A4B8` | `Disabled` / `expired` / `planned` / `Muted` / `blackhole` | `7.61:1` on surface; `6.85:1` on `--tint-muted` (`#1B1C26`) |
| `--diff-add-bg` | `diff/addBg` | `rgba(52, 211, 153, 0.12)` | Added line highlight in `CodeDiffWorkbench` (`#122524` blended) | Left gutter `2px solid #34D399` |
| `--diff-del-bg` | `diff/delBg` | `rgba(248, 113, 113, 0.12)` | Removed line highlight in `CodeDiffWorkbench` (`#29191F` blended) | Left gutter `2px solid #F87171` |
| `--diff-redact-bg` | `diff/redactBg` | `#272038` | Inline `[REDACTED]` token pill background | `#FBBF24` text = `9.32:1` |
| `--syntax-key` | `syntax/key` | `#A5B4FC` | Soft indigo-lavender for JSON keys & HAProxy directives on `#0D0D14` | `9.71:1` on `#0D0D14` (`8.01:1` add / `8.41:1` del) |
| `--syntax-string` | `syntax/string` | `#6EE7B7` | Mint emerald for string values & endpoints on `#0D0D14` | `12.70:1` on `#0D0D14` (`10.47:1` add / `10.99:1` del) |
| `--syntax-number` | `syntax/number` | `#FCD34D` | Warm gold for numeric ports, booleans & thresholds on `#0D0D14` | `13.43:1` on `#0D0D14` (`11.07:1` add / `11.62:1` del) |
| `--syntax-punct` | `syntax/punct` | `#94A3B8` | Cool slate for braces, colons, commas & comments on `#0D0D14` | `7.55:1` on `#0D0D14` (`6.22:1` add / `6.54:1` del) |

#### Browser Surface Styling
- Selection highlight: `::selection { background: rgba(123, 97, 255, 0.28); color: #F8FAFC; }`
- Caret color: `caret-color: #9D86FF`
- Scrollbars: `8px` track `#07070A`, thumb `#23232C` (hover `#626780`).

---

### 2.2 Typography System

- **Display & Headings Font (`--font-display`):** `'Space Grotesk', 'Quicksand', -apple-system, BlinkMacSystemFont, 'Segoe UI', sans-serif` (OFL, weights `600` & `700`, self-hosted `.woff2` inside `go:embed`). Used consistently for the `waygate` logo wordmark, **`H1` screen titles**, **`H2` section headings**, and KPI display numerals.
- **Primary Base UI Font (`--font-sans`):** `'Quicksand', -apple-system, BlinkMacSystemFont, 'Segoe UI', sans-serif` (OFL, weights `400`, `500`, `600`, `700`, self-hosted `.woff2` inside `go:embed`). Used for body copy, **page and section descriptive subtitles** (never `--font-mono`), navigation labels, pill buttons, tabs, form labels, tables, and descriptions.
- **Technical Monospace Font (`--font-mono`):** `'JetBrains Mono', ui-monospace, 'SFMono-Regular', Menlo, monospace` (OFL, weights `400`, `500`, self-hosted `.woff2`), applied strictly to IPv4/IPv6/wg0 addresses, ports, UUIDs, SHA-256 config hashes, RTT latencies, byte quotas, timestamps, and Xray/HAProxy configs.
- **OpenType & Numeric Rules:**
  - `.mono, .num { font-variant-numeric: tabular-nums; font-feature-settings: "tnum" 1, "zero" 1; }` (slashed zero distinguishes `0` from `O` in tokens/UUIDs/keys).
  - **Split-Weight KPI Numerals:** Hero KPI cards render the primary integer in `KPI / 32` (`Space Grotesk` `#F8FAFC`) paired inline with muted decimal/unit suffixes (`Quicksand` `18px` `500` `#8B8FA3`).
  - Headings use `text-wrap: balance`; technical identifiers (`waygate`, `Xray`, `HAProxy`, IPs, UUIDs) carry `translate="no"`; ellipsis always uses `…` (`U+2026`).

#### Fixed `Operate` Type Scale (`11px` Strict Minimum Floor)

| Style Name | Size (`rem` / `px`) | Weight | Line Height | Tracking | Font Family | Typical Usage |
|---|---|---|---|---|---|---|
| `KPI / 32` | `2rem` (`32px`) | `700` | `1.12` (`36px`) | `-0.03em` | Space Grotesk | Hero bento KPI integer numerals (`S03`, `S10`) |
| `Display / 24` | `1.5rem` (`24px`) | `700` | `1.20` (`29px`) | `-0.025em` | Space Grotesk | Screen `H1` titles (`Cluster Overview`, `Nodes`) & brand wordmark |
| `Heading / 16` | `1.0rem` (`16px`) | `600` | `1.30` (`21px`) | `-0.015em` | Space Grotesk | `H2` section and card headings consistently across all screens (do not mix `Quicksand` on `H2`) |
| `Body / 14` | `0.875rem` (`14px`) | `400` / `500` | `1.5` (`21px`) | `0` | Quicksand | Form labels, descriptive page subtitles, top context pills, nav flyouts, prose (`65ch–72ch` max) |
| `Table / 13` | `0.8125rem` (`13px`) | `400` / `500` | `1.4` (`18px`) | `0` | Quicksand | Compact `36–40px` table cells, pill button labels (`md`) |
| `Mono / 13` | `0.8125rem` (`13px`) | `400` / `500` | `1.45` (`19px`) | `0` | JetBrains Mono | Table IPs, ports, UUIDs, config/diff code lines |
| `Meta / 12` | `0.75rem` (`12px`) | `500` | `1.35` (`16px`) | `0` | Quicksand | Pill badges, timestamps, helper text, inline errors |
| `Mono / 12` | `0.75rem` (`12px`) | `500` | `1.35` (`16px`) | `0` | JetBrains Mono | Hop port pills, short hashes, line numbers, `ProbeRow` RTTs |
| `Header / 11` | `0.6875rem` (`11px`) | `600` | `1.25` (`14px`) | `+0.04em` | Quicksand | Table `<th>` headers, rail tooltip headers (`11px` strict floor) |

---

### 2.3 Spacing, Grid & Layout Tokens

All spacing values strictly follow the `4px` base grid:

| Token | Value | Usage |
|---|---|---|
| `--space-1` | `4px` | Icon-to-label gap inside pills, segmented progress cell gap, compact padding |
| `--space-2` | `8px` | Button gap, form label-to-input gap, table cell vertical padding |
| `--space-3` | `12px` | Floating rail viewport inset (`12px`), table horizontal padding, mobile outer gutter |
| `--space-4` | `16px` | Standard bento grid gap (`16px`), panel internal padding, form vertical stack |
| `--space-5` | `20px` | Bento hero card padding (`20px`), drawer/modal body padding, tablet outer gutter |
| `--space-6` | `24px` | Desktop outer workspace padding, major bento row separation |
| `--space-8` | `32px` | Empty-state vertical breathing room, login card padding |

- **Desktop Asymmetric 12-Column Bento Grid:** `grid-template-columns: repeat(12, minmax(0, 1fr)); gap: 16px; max-width: 1600px;`
  - `S03` Overview Row 1 (KPI Strip): **Clickable** decoupled cluster `KPICard`s (`Active Nodes` with honest `Needs Attention`, `Cluster Throughput`, **`Total Traffic`** cumulative `traffic_used_bytes` across subscriptions, `Active Subscriptions`, and `Alerts & Attention`) — whole card navigates cleanly without tiny `↗` arrow buttons.
  - `S03` Overview Row 2 (Telemetry & Fleet Split): `span 8` responsive full-width **`Cluster Telemetry`** `TelemetryChart` (Radix `Select` defaulting to **`All Nodes (Cluster)`** aggregate, switchable to any single node + metric tabs + top-right range switcher + `Window Avg`) + `span 4` clickable `RingGauge` & `ProportionalBar` Core Split (managed nodes only).
  - `S03` Overview Row 3 (Fleet Health, Alerts & Audit): `span 5` `Live Fleet` list (whole node rows clickable to `/nodes/:id` + verbatim `last_error` / `apply_error` banners on degraded nodes) + `span 4` `Recent Alert Transitions` (firing + recently resolved) + `span 3` `Recent Audit Activity` (`GET /api/v1/audit?limit=5`).
  - `S05?tab=config`: Per-node `core_type` (`xray` ↔ `haproxy`) switcher + specialized `NodeCoreForm` + single-level `Form | JSON | Diff` switcher (`2 × span 6` calm flat `#0D0D14` monospace diff panes).

---

### 2.4 Borders, Radii & Elevation

- **Borders:**
  - Resting bento cards / tables: `1px solid var(--border-hairline)` (`rgba(255, 255, 255, 0.08)`).
  - Hero bento cards (`S10`): `1px` gradient rim (`--border-hero-gradient`); `TransitPatchbay` hop capsules: uniform `1px` structural borders (`#FFFFFF14` resting, `#FFFFFF24` hover/selected) across all capsules on flat `#13131D` surfaces — zero background gradient and no lone colored perimeter outline; the Client Termination hop uses an explicit `Client Termination · Billing` header tag with a small `#4FD1C5` dot/top accent strip.
  - Interactive inputs, selects, secondary pill buttons, checkboxes: `1px solid var(--border-control)` (`#626780`, `>= 3:1` WCAG 1.4.11).
  - Focus ring: `outline: 2px solid var(--focus-ring)` (`#9D86FF`); `outline-offset: 2px;` strictly on `:focus-visible` across **all** interactive controls including admin dropdown menu items and radix menus (never `outline-none` without a visible focus indicator).
- **Corner Radii (Strict Scale `0 / 8 / 12 / 16 / 20 / 9999px` — forbid `6px` / `10px` off-scale radii):**
  - `--radius-sm`: `8px` (`radius/sm`) — Compact inline code tags, square small icon chips.
  - `--radius-md`: `12px` (`radius/md`) — Inputs (`#0D0D14`), monospace diff wells, `TransitPatchbay` hop capsules, rounded pill-list rows inside bento cards.
  - `--radius-lg`: `16px` (`radius/lg`) — Standard bento cards, `DataTable` frame, `Drawer` (`SlideOverInspector`), `Dialog`, `ToastNotification`.
  - `--radius-xl`: `20px` (`radius/xl`) — Hero bento cards (`SubscriptionDeliveryCard`, `TelemetryChart`), `FloatingIconRail` (`64px` capsule).
  - `--radius-pill`: `9999px` (`radius/pill`) — Pill `Button`s, `Tabs` / `SegmentedControl` pills, `StatusBadge` pills, circular quick-action buttons, `SegmentedQuotaBar` tracks, chart tooltip pills.
- **Elevation:**
  - `--shadow-none`: `none` — Resting bento cards and data tables rely on obsidian surface contrast + `1px` hairline/gradient rims.
  - `--shadow-glow-cta`: `0 8px 24px rgba(109, 79, 242, 0.32)` — Subtle ambient glow under primary `#5B40DF → #6D4FF2` pill CTAs and active rail icon capsule.
  - `--shadow-overlay`: `0 16px 40px rgba(0, 0, 0, 0.68)` — Floating dropdowns, chart tooltips, `ToastNotification`, `SlideOverInspector`, and `ConfirmDialog`, paired with `1px solid rgba(255, 255, 255, 0.14)`.

---

### 2.5 Brand Logo Spec & FigCraft Vector Iconography Inventory

#### A. Minimalist `waygate` Brand Logo Spec (`W-Ribbon`)
- **Geometric Brand Mark:** Clean architectural portal/arch split (`gate`: two balanced geometric pillars with an open center aperture) traversed by an angled directional transit beam/chevron (`way`), communicating deterministic traffic routing through a secured gateway.
- **Size Verification Matrix:** Verified pixel-crisp at **`20px`**, **`32px`**, **`64px`**, and **`128px`** in both:
  - **Monochrome (`#F4F4F8`):** Used for high-contrast compact chrome, light/forced-color exports, and single-ink contexts.
  - **Direction D Gradient (`#7B61FF → #4FD1C5`):** Primary brand expression for `S00 · App Boot & Session Loading`, `S01 · Sign In`, `S02`, `TopPillNavBar`, and favicon/app icons.
- **Lockups & Clearspace Rules:**
  - **Horizontal Lockup:** Brand Mark (`24px`–`32px`) + `8px`–`12px` gap + `waygate` wordmark set in **`Space Grotesk`** (`#F8FAFC`) — used in expanded `FloatingIconRail` (`220px`), mobile `TopPillNavBar` (`<768px` only, hidden on `md+` to prevent desktop logo duplication), `S01`, and `S02`.
  - **Stacked Lockup:** Centered Brand Mark (`48px`–`64px` gradient) + `12px`–`16px` vertical gap + `waygate` wordmark set in **`Space Grotesk`** — used in `S00 · App Boot & Session Loading` and Brand Logo Spec sheet.
  - **Favicon / Rail Compact Mark:** Standalone `20×20` / `32×32` Brand Mark inside `#0E0E15` squircle or frameless container (`FloatingIconRail` anchor & browser favicon).
  - **Clearspace:** Minimum `0.5×` mark width (`x/2`) around all sides of the mark and `0.5×` cap-height around lockups; minimum size `20×20px` (mark-only) / `24px` mark height (lockups).

#### B. Vector Iconography (`00 · Icons`)
Every UI icon is authored as a reusable `vector.create` component on a `16×16` or `20×20` viewBox using **`1.5px` stroke**, `strokeLinecap="round"`, `strokeLinejoin="round"`, and `fill="none"` (never emojis). **Brand-mark exception:** `Icon/CoreXray` renders the official Project X / Xray 4-polygon `C4` pinwheel logo using solid `fill` with zero stroke (`100×100` normalized vector grid scaled cleanly to `16×16`/`20×20`). `Icon/Close` (`16×16`) inside `32×32px` `Btn/Close` MUST be centered strictly at `(8, 8)`.

| Component Name | Size | Stroke / Geometry Spec | Primary Usage |
|---|---|---|---|
| `Icon/NavOverview` | `20×20` | 4-cell bento grid icon | Floating Rail: Overview (`S03`) |
| `Icon/NavNodes` | `20×20` | Stacked rack unit with port dot | Floating Rail: Infrastructure → Nodes (`S04`/`S05`) |
| `Icon/NavGateways` | `20×20` | Hexagon external plug with arrow | Floating Rail: Infrastructure → Gateways (`S07`) |
| `Icon/NavProviders` | `20×20` | Cloud node with API bracket | Floating Rail: Infrastructure → Providers (`S13`) |
| `Icon/NavChains` | `20×20` | Two connected orthogonal bus nodes | Floating Rail: Chains (`S06`/`S06c`) |
| `Icon/NavUsers` | `20×20` | User silhouette + nested sub badge | Floating Rail: Users & Subscriptions (`S08`/`S10`) |
| `Icon/NavAlerts` | `20×20` | Bell outline | Floating Rail & Top Bar: Operations → Alerts (`S11`) |
| `Icon/NavIPLifecycle` | `20×20` | Dual-arrow swap around globe/IP frame | Floating Rail: Operations → IP Health & Rotations (`S12`) |
| `Icon/NavAudit` | `20×20` | Clipboard list with timestamp ticks | Floating Rail: Operations → Audit Log (`S14`) |
| `Icon/NavSettings` | `20×20` | Clean symmetrical geometric gear / precision sliders (`1.5px` stroke) | Floating Rail: System Settings (`S17`) |
| `Icon/NavAdmins` | `20×20` | Shield with user silhouette | Floating Rail: Admin Accounts (`S16`) |
| `Icon/NavAccount` | `20×20` | Keyhole shield / 2FA lock | Floating Rail: Account Security (`S15`) |
| `Icon/StatusOk` | `16×16` | Circle + checkmark | `StatusBadge` (`Up`, `In Sync`, `Active`, `Resolved`) |
| `Icon/StatusWarn` | `16×16` | Triangle + exclamation mark | `StatusBadge` (`Degraded`, `Drifted`, `Limited`, `Warning`) |
| `Icon/StatusCrit` | `16×16` | Octagon/circle + cross (`X`) | `StatusBadge` (`Unreachable`, `Apply Error`, `Critical`, `Failed`) |
| `Icon/StatusInfo` | `16×16` | Circle + `i` stem or rotating arc | `StatusBadge` (`Info`, `Gated`, `Cutting Over`, `Verifying`) |
| `Icon/StatusMuted` | `16×16` | Circle + horizontal dash / pause bars | `StatusBadge` (`Disabled`, `Expired`, `Muted`, `Planned`) |
| `Icon/CoreXray` | `16×16` / `20×20` | Official Project X / Xray 4-polygon `C4` pinwheel logo (solid fill, zero stroke, `100×100` normalized grid scaled cleanly) | `TransitPatchbay`, `StatusBadge` (`xray`), `IngressProtocolCard` |
| `Icon/CoreHaproxy` | `16×16` / `20×20` | Centered `1→2` load-balancer fork strictly centered in its icon box (`1.5px` stroke, no `L4` text) | `TransitPatchbay` & `StatusBadge` (`haproxy`) |
| `Icon/GatewayHex` | `16×16` | Hexagon external endpoint plug | `TransitPatchbay` (`gateway`) |
| `Icon/EgressBlackhole` | `16×16` | Ground/null terminator symbol | `TransitPatchbay` (`blackhole`) |
| `Icon/Copy` / `Icon/Lock` | `16×16` | Overlapping rounded rects / Padlock | Copy UUID/URL, `[REDACTED]` pill, `gated`, mTLS |
| `Icon/EyeOpen` / `Icon/EyeOff` | `16×16` | Eye outline / slashed eye | `SecretInput`, `CodeDiffWorkbench` Reveal Secrets |
| `Icon/Refresh` / `Icon/Probe` / `Icon/Rollback` | `16×16` | Sync arrow / Radar arc / Undo arc | `Sync`, `Probe`, `Rollback` |
| `Icon/Menu` / `Icon/Close` / `Icon/Chevron` | `20×20` | 3-bar hamburger / `X` / `▸`/`▾` directional chevron | Mobile nav toggle, Drawer close, Flyout toggle, Expandable User rows (`S08`) |
| `Icon/ArrowUpRight` | `16×16` | Diagonal `45°` arrow (`↗`) | Explicit external/footer links (e.g., `View all in Alerts ↗` in `NotificationsCenter`) |

---

### 2.6 Motion, Bezier Transit & Live-SSE Choreography

- **Timing & Easing Tokens:**
  - `--motion-micro`: `150ms cubic-bezier(0.16, 1, 0.3, 1)` — micro-interactions (`hover`, `focus`, pill transitions).
  - `--motion-overlay`: `200ms cubic-bezier(0.16, 1, 0.3, 1)` — drawers, rail flyout, modals, `NotificationsCenter` popover.
  - `--motion-drag-lift`: `150ms cubic-bezier(0.16, 1, 0.3, 1)` — drag-reorder ghost card lift (`scale(1.02)`) and destination drop-slot highlight.
  - `--motion-bezier-reflow`: `240ms cubic-bezier(0.22, 1, 0.36, 1)` — smooth curved cubic Bezier connector interpolation when hops reorder or wrap lanes in `WrappingPatchbay`.
  - `--motion-transit-pulse`: `1400ms linear infinite` (`220ms` per-hop stagger) — live transit packet/pulse travel along cubic Bezier paths (`offset-path` / `stroke-dashoffset`) during `POST /chains/{id}/probe` or active transit preview.
  - **Explicit Properties Only:** Never `transition: all`; transition only `transform`, `opacity`, `border-color`, `background-color`, and SVG `stroke-dashoffset` / `d` path geometry.
- **SSE Pulse Rules (`GET /api/v1/events/stream`):**
  1. **`metric_tick` (`15s` default):** Updates KPI numerals (`tabular-nums`), `TelemetryChart` data points, and `LiveStatusPill` timestamp silently in place — zero layout jump.
  2. **`node_status`:** Applies a `600ms` hairline violet/emerald background fade (`rgba(123, 97, 255, 0.14)` → `transparent`) to the updated row; displays a non-clobbering banner if an unsaved editor is open.
  3. **`alert_transition`:** Updates `Notifications` Bell count immediately, inserts/updates the item in `NotificationsCenter`, and tints the incoming alert pill row for `600ms`.
- **`prefers-reduced-motion: reduce` (Global Reset):** Enforced globally in `global.css` (`*, *::before, *::after { animation-duration: 0.01ms !important; animation-iteration-count: 1 !important; transition-duration: 0.01ms !important; scroll-behavior: auto !important; }`) rather than opt-in per-class rules; retains explicit text labels (`Live`, `Paused`, `Reconnecting…`, `Syncing…`, `Probing…`) and static `#9D86FF` active path highlights.

---

## 3. High-Detail Reusable Component System

In FigCraft (`figcraft_env.md §1.3D`), each component below is authored as a `component.createSet` using `Waygate / Tokens` variable bindings (`variable.bind`) and `node.create` auto-layout (`4px`-compliant spacing).

---

### Component 1: `AppShell` (Expandable `FloatingIconRail` `64px ↔ 220px` + Clean `TopPillNavBar` `60px`)

- **Backend Grounding:** `GET /api/v1/auth/me` (`admin.username`, `admin.totp_enabled`), `GET /api/v1/events/stream`, `GET /api/v1/metrics/summary` (`active_alerts_count`), `GET /api/v1/ip/rotations?limit=20`.
- **Anatomy:**
  1. **`FloatingIconRail` (`64px` collapsed ↔ `220px` expanded floating sidebar, `20px` radius, `12px` outer inset, `#0E0E15`, `1px solid rgba(255,255,255,0.08)` — Sole Section Navigation & Single Desktop Brand Home):**
     - **Single Desktop Brand Mark (`<Link to="/">`):** Renders `W` when collapsed (`64px`) and `W waygate` when expanded (`220px`), always navigating directly to Overview (`/`). The rail bottom contains **no** expand/collapse toggle button (moved to `TopPillNavBar` top-left).
     - Grouped `40×40px` pill targets (full-width icon+label rows when expanded) under the **6 sections**:
       - **Overview:** `Overview` (`/`)
       - **Infrastructure:** `Nodes` (`/nodes`), `Gateways` (`/gateways`), `Providers` (`/providers`) *(standalone `/cores` removed; per-node core lives in `S05` and global templates live in `Settings → Core & Templates`)*
       - **Chains:** `Chains` (`/chains`)
       - **Users:** `Users` (`/users`), `Subscriptions` (`/subscriptions`)
       - **Operations:** `Alerts` (`/alerts` + numeric dot badge when `> 0`), `IP Lifecycle` (`/ip-lifecycle`), `Audit Log` (`/audit`)
       - **System (bottom-anchored):** `System Settings` (`/settings`), `Admin Accounts` (`/settings/admins`), `Account Security` (`/account`)
     - Active route pill: `--accent-cta-gradient` (`#5B40DF → #6D4FF2`) with `#FFFFFF` icon/label (`5.18:1–6.47:1`) and soft `--shadow-glow-cta`.
  2. **`TopPillNavBar` (`60px` sticky height — Global Utilities & Top-Left Sidebar Toggle, Zero Duplicate Desktop Logo/Section Nav):**
     - **Left:**
       - **Desktop/Tablet (`hidden md:inline-flex`):** Prominent bordered **Expand / Collapse Sidebar Toggle** (`data-testid="sidebar-toggle"`, `aria-expanded`, `PanelLeft` + localized `Expand`/`Collapse` label on `lg+` + directional chevron), persisting expanded state in `localStorage` (`waygate.sidebar.expanded`). **Zero duplicate brand logo on desktop (`md+`)** and **no active-section pill**.
       - **Mobile (`md:hidden`):** Menu drawer trigger + compact `waygate` horizontal lockup (`<Link to="/">`).
     - **Right (`8px` gap):**
       - **`Search ⌘K` Pill Trigger:** Recessed `#0D0D14` pill trigger (`9999px`) with `⌘K` keycap shortcut for quick navigation across nodes, chains, users, and alerts.
       - **`ActiveRotationChip`** *(conditional)*: Pill indicator when any `ip_rotation` is non-terminal (`Rotation #14 · exit-us-03 · Verifying`), linking to `/ip-lifecycle?tab=rotations`.
       - **`LiveStatusPill` (`Component 19`):** Interactive SSE toggle (`aria-pressed`) showing `Live`, `Paused`, `Reconnecting…`, or `Polling Fallback` (with `Reconnect` action).
       - **`LangSwitcher` (`Component 20`):** Compact `EN | RU` segmented toggle connected to `I18nProvider` (`localStorage` key `waygate.lang`).
       - **Notifications Circular Trigger (`40×40px`, `9999px`, `overflow: visible`):** Bell icon + dynamic `<active_alerts_count>` badge (rendered only when `> 0`, `#F87171` on `#311B22`), toggling **`NotificationsCenter`** (`Component 17`).
       - **Admin Profile Chip (`40px` height, `9999px`):** Avatar badge + `admin.username` + `2FA On/Off` status dot opening menu (`Account Security`, `Admin Accounts`, `Sign Out`), with visible `:focus-visible` ring on every menu item.
- **FigCraft Component Set Axes:** `Viewport=[Desktop, Tablet, Mobile]`, `SidebarState=[Collapsed64, Expanded220]`, `SSEState=[Live, Paused, Reconnecting, Polling]`, `HasAlerts=[False, True]`, `ActiveRotation=[None, InProgress]`.

---

### Component 2: `Button` (Strict 4-Tier Hierarchy & Centering)

- **Anatomy & Centering Contract:** `<button type="button|submit">` with `display: inline-flex; align-items: center; justify-content: center; text-align: center; gap: 8px; border-radius: 9999px; white-space: nowrap; touch-action: manipulation; cursor: pointer`.
  - **Label Centering Invariant:** All pill button labels (e.g., `Probe All`, `Probe Chain`) use symmetric horizontal padding and centered flexbox alignment (`justify-content: center`).
  - **`Btn/Close` (`IconOnly sm`, `32×32px` circular close button):** Used on `Dialog`, `Drawer`, and `NotificationsCenter`. Centers `16×16px` `Icon/Close` at `(8, 8)`.
- **Strict 4-Tier CTA Hierarchy (Variants):**
  - `Primary`: Fill `--btn-primary-bg` (`#5B40DF → #6D4FF2`), hover `--btn-primary-hover`, text `#FFFFFF` (`>= 4.83:1`–`6.47:1`), `--shadow-glow-cta`. **Rule:** At most **one** `Primary` CTA per page header or active form, using a **single `leftIcon` (`<Plus />` or domain icon) and clean label text with zero leading `"+ "` prefix** (zero double `+`): `Add Node`, `Create Chain`, `Save & Apply`, `New User`, `New Rule`, `Create Mute`, `Plan Staged Rotation`, `Add Subscription`. Never apply `Primary` to `Sync`, `Run IP Checks`, `Probe All`, or `Probe Chain`.
  - `Secondary`: Fill `--btn-secondary-bg` (`#171721`), hover `#1F1F2D`, border `1px solid var(--btn-secondary-border)` (`#626780`, `3.19:1`), text `#F8FAFC`. Used for `Run IP Checks`, `Probe All`, `Sync`, `Restart`, `Validate`, `Preview`, `Edit`, `Probe Chain`.
  - `Ghost`: Fill `transparent`, hover `--btn-ghost-hover` (`rgba(123, 97, 255, 0.14)`), text `--text-secondary` (hover `--text-primary`). Used for `Cancel`, conditional inline filter `Reset` (shown only when a filter is active), and overflow triggers (`…`). **Rule:** Never mix unbordered text buttons (`Restart`, `Disable`) beside bordered buttons in the same action row.
  - `Danger`: Fill `--btn-danger-bg` (`#B91C1C`, hover `#991B1B`, `#FFFFFF` text `6.47:1`) for destructive confirmation modals & `Rollback Rotation`; outline-danger (`#311B22`, `1px solid #F87171`, `#F87171` text `5.79:1`) for inline destructive triggers. On dense tables (`S06` Chains), move row `Delete` into the row overflow menu (`…`).
  - `IconOnly`: Circular `40×40px` (`md`) or `32×32px` (`sm`) desktop (`9999px` radius), expanded `>= 44×44px` hit target on `<768px` / `pointer: coarse`. **Mandatory `aria-label`**.
- **Sizes:** `sm` (`32px` height desktop / `44px` hit target mobile, `0 12px` padding, `12px` `500`), `md` (`40px` height desktop / `44px` mobile, `0 18px` padding, `13px` `500`).
- **States:** `default`, `hover`, `active` (`translateY(0.5px)`), `focus-visible` (`2px solid #9D86FF`, `2px` offset), `disabled` (`opacity: 0.45`, `cursor: not-allowed`), `loading` (prepends `14px` SVG spinner, preserves button width, sets `aria-busy="true"`).
- **FigCraft Component Set Axes:** `Variant=[Primary, Secondary, Ghost, Danger, IconOnly]`, `Size=[sm, md]`, `State=[Default, Hover, Focus, Disabled, Loading]`.

---

### Component 3: `StatusBadge`

- **Rule:** Triple-encoded (`Color + 14px SVG Glyph + Text Label`) inside a `24px` height pill (`9999px` radius, `0 10px` padding, `12px` `500`, `1px` subtle semantic rim).
- **Complete Domain Variant Matrix (1:1 Backend Enums):**

| Domain Category | Backend Value | Label | Color Token | Tint Token | SVG Glyph |
|---|---|---|---|---|---|
| **Node Health** | `enabled && xray_up` | `Up` | `#34D399` | `#102C26` | `Icon/StatusOk` |
| | `enabled && !xray_up && last_seen_at` | `Degraded` | `#FBBF24` | `#2D2514` | `Icon/StatusWarn` |
| | `enabled && unreachable / last_error` | `Unreachable` | `#F87171` | `#311B22` | `Icon/StatusCrit` |
| | `!enabled` | `Disabled` | `#A0A4B8` | `#1B1C26` | `Icon/StatusMuted` |
| **Config Sync** | `in_sync === true` | `In Sync` | `#34D399` | `#102C26` | `Icon/StatusOk` |
| | `in_sync === false && !deployed_fetch_error` | `Drifted` | `#FBBF24` | `#2D2514` | `Icon/StatusWarn` |
| | `apply_error \|\| deployed_fetch_error` | `Apply Error` | `#F87171` | `#311B22` | `Icon/StatusCrit` |
| | `unknown` | `Unknown` | `#A0A4B8` | `#1B1C26` | `Icon/StatusMuted` |
| **Subscription** | `active` | `Active` | `#34D399` | `#102C26` | `Icon/StatusOk` |
| | `limited` | `Limited` | `#FBBF24` | `#2D2514` | `Icon/StatusWarn` |
| | `expired` | `Expired` | `#A0A4B8` | `#1B1C26` | `Icon/StatusMuted` |
| | `disabled` | `Disabled` | `#A0A4B8` | `#1B1C26` | `Icon/StatusMuted` |
| **Alert Severity / State** | `critical` (`firing`) | `Critical` | `#F87171` | `#311B22` | `Icon/StatusCrit` |
| | `warning` (`firing`) | `Warning` | `#FBBF24` | `#2D2514` | `Icon/StatusWarn` |
| | `info` (`firing`) | `Info` | `#60A5FA` | `#18263D` | `Icon/StatusInfo` |
| | `resolved` | `Resolved` | `#34D399` | `#102C26` | `Icon/StatusOk` |
| | `muted` | `Muted` | `#A0A4B8` | `#1B1C26` | `Icon/StatusMuted` |
| **IP Rotation FSM** | `planned` | `Planned` | `#A0A4B8` | `#1B1C26` | `Icon/StatusMuted` |
| | `gated` | `Gated` | `#60A5FA` | `#18263D` | `Icon/Lock` |
| | `cutting_over` / `verifying` / `rolling_back` | `Cutting Over` / `Verifying` / `Rolling Back` | `#9D86FF` | `#211C38` | `Icon/StatusInfo` |
| | `completed` | `Completed` | `#34D399` | `#102C26` | `Icon/StatusOk` |
| | `rolled_back` | `Rolled Back` | `#FBBF24` | `#2D2514` | `Icon/Rollback` |
| | `failed` | `Failed` | `#F87171` | `#311B22` | `Icon/StatusCrit` |
| **Core Type** | `xray` | `Xray (VLESS)` | `#4FD1C5` | `#122C2D` | `Icon/CoreXray` |
| | `haproxy` | `HAProxy` | `#D67BE8` | `#2B1B36` | `Icon/CoreHaproxy` |

- **Legacy-Style Node Transport Pills (`NodeTransportBadges`):** Used in the **`Transport`** column of `S04` Nodes and in `S05` Node Detail header:
  - **Xray nodes:** Paired key-value pills — **`client xhttp`** (violet tint) / **`client vision`** (info blue tint) / extended (`ws`/`grpc`/`httpupgrade`, teal tint) + **`transit xhttp`** (neutral `#0D0D14` well) / **`transit vision`** (orchid tint).
  - **HAProxy nodes:** Single neutral pill **`L4 · passthrough`** (`border-line-hairline bg-input`).
  - **Zero `managed` / `template` Noise:** Default `Builder` mode is **never** rendered as a pill or text label; amber **`raw`** override pill (`border-warn/35 bg-warn-tint text-warn`) renders **only** when `config_mode === "raw"`.
- **FigCraft Component Set Axes:** `Category=[Node, Sync, Subscription, Alert, Rotation, Core, Transport]`, `Tone=[Ok, Warn, Crit, Info, Violet, Teal, Orchid, Muted]`.

---

### Component 4: `DataTable`

- **Backend Grounding:** Supports both **full-list client-sliced endpoints** (`/nodes`, `/users`, `/subscriptions`, `/gateways`, `/chains`, `/providers`, `/admins`, `/auth/sessions`, `/alerts/rules`, `/alerts/mutes`) and **server-capped / `limit+1` offset endpoints** (`/alerts/events`, `/ip/checks`, `/ip/rotations`, `/audit`).
- **Anatomy (Calm Flat Readability Inside Bento Container):**
  - Container: `--bg-surface` (`#12151B` flat — zero busy background gradient behind tabular data!), `1px solid rgba(255,255,255,0.08)`, `16px` radius (`radius/lg`).
  - **Always-Visible Full-Width Inline Filter Strip (`48px` min-height, `16px` padding):** Responsive search input (`w-full sm:w-56`, `#0D0D14`), compact inline status/category pill filters, and tokenized custom Radix **`Select`** dropdowns (spanning full toolbar width when `title` is omitted; **no toolbar `Reset` buttons** — reset happens via `All` filter pill or `Clear Filters` / `Show All` inside `filteredEmptyState`). **Toggleable `Filters (N)` header buttons are removed across all list screens.**
  - Header (`40px` height, `--bg-elevated` `#171721`, `11px` `Header/11` `#A0A4B8`): sortable `<th>` buttons with `aria-sort="ascending|descending|none"`.
  - Rows (`40px` standard / `36px` dense, `1px solid rgba(255,255,255,0.06)` divider; **Uniform Sticky-Column Row Hover:** every `<tr>` carries the Tailwind `group` class and sticky-first / middle / sticky-last `<td>` cells all share `group-hover:bg-elevated-hover` and `isSelected ? 'bg-accent-tint' : stickyBg` with `transition-[background-color] duration-150`, ensuring identical computed background color edge-to-edge on hover/selection without seam artifacts): navigable rows (Nodes `S04`, `Live Fleet` `S03`, Chains `S06`, Users `S08`) are **whole-row clickable** with crisp hover highlight and `:focus-visible` ring; numeric & monospace cells apply `.mono` (`JetBrains Mono`, `tabular-nums`, right-aligned for numbers).
  - **`TwoLineEntityCell` & Inline Health/Load Meter:** Primary entity column renders a two-line stack (`Line 1`: entity name in `Table/13 Medium` `#F8FAFC`; `Line 2`: monospace RFC 5737 IP / `wg0` address / UUID / timestamp in `Mono/12` `#A0A4B8`), optionally paired with a compact inline `4px`-tall pill meter.
  - **Mobile (`< 768px`, tested at `390×844`):** Tables render as **compact 2–3 line clickable summary cards** (`Name + Core + Status`, secondary IP/port line, tap card anywhere to open detail) with `>= 44×44px` hit areas on all controls — never multi-row `label:value` dumps.
  - **Overlay States:** `loading` (6 shimmer rows), `empty` (`32px` padding + domain icon + clear explanation + primary CTA; distinct from `"No matching results"`), `error` (`InlineAlertBanner` + `Retry`).
  - **Pagination / Window Footer (`44px` height):** Client-side (`Showing 1–25 of 64`), Capped-window (`Showing up to 100 most recent records (server limit)`), and `limit+1` offset (`/audit` requesting `limit + 1`).
- **FigCraft Component Set Axes:** `Style=[DenseTable, BentoPillList]`, `CellMode=[SingleLine, TwoLineEntity, InlineMeter]`, `State=[Populated, Loading, Empty, FilteredEmpty, Error]`, `PaginationMode=[Client, WindowCap, LimitPlusOne]`.

---

### Component 5: `FormField` / `TextInput` / Custom Radix `Select` / `SecretInput`

- **Anatomy (`FormField` wrapper):**
  - `<label htmlFor={id}>` (`13px` `500` `#F8FAFC`) + required `*` (`#F87171`) or `Optional` tag (`12px` `#8B8FA3`).
  - Control slot (`40px` height desktop, `44px` on `<768px` / coarse pointer, `--bg-input` `#0D0D14`, `1px solid #626780` `>=3:1`, `12px` radius `radius/md`).
  - Helper text slot (`12px` `#A0A4B8`) + inline error slot (`12px` `#F87171` + `Icon/StatusCrit`, `aria-describedby` + `aria-invalid="true"`).
- **Custom Tokenized Radix `Select` (`web-v2/src/common/ui/Select.tsx` — Zero Native `<select>`):**
  - Replaces **all** native HTML `<select>` controls across forms, filter bars, and selectors (`FormSelect` delegates to or shares the exact primitive).
  - **Trigger:** `#0D0D14` recessed input well, `1px solid #626780` border (`#8388A6` hover, `2px solid #9D86FF` `:focus-visible` ring), `#F8FAFC` text, trailing chevron indicator.
  - **Popover Menu:** Portal-mounted obsidian elevated surface (`--bg-elevated` `#171721`, `z-[60]` so Select popovers always stack cleanly above `z-50` centered `Dialog` modals without triggering dirty-discard guards, `12px` radius, `1px solid rgba(255,255,255,0.14)`, `--shadow-overlay`), keyboard arrow/typeahead navigation, active item highlight (`--accent-tint`), and emerald/violet checkmark indicator (`Icon/Check`) on the selected option.
  - **Empty-Value Sentinel Mapping:** Internally maps `""` option values (used for *"All"* / *"None"* filters) to an internal safe sentinel so Radix Select's non-empty value constraint works transparently for callers.
- **Tokenized Radix `Popover` (`HoverPopover`, `web-v2/src/common/ui/HoverPopover.tsx`):** Portal-mounted elevated popover (`#171721`, `12px` radius, `1px solid rgba(255,255,255,0.14)`, `z-[60]`, hover open/close delays `120ms`/`150ms` on non-touch pointers plus click/tap toggle, `aria-expanded`, `waygate-touch-target`, and keyboard-tabbable links) used by `SubscriptionChainsBadge` (`N chains` violet pill) on `S10` Subscriptions to display clickable bound chain links (`/chains/:id`) and truncated 8-char `client_uuid`s without opening a drawer.
- **Control Variants:** `TextInput` (`spellCheck={false}`, never block `onPaste`), Custom Radix `Select`, `SecretInput` (`type="password"` + `Icon/EyeOpen`/`EyeOff` + `Icon/Copy`).
- **FigCraft Component Set Axes:** `Control=[TextInput, RadixSelectClosed, RadixSelectOpen, SecretInput, Textarea]`, `State=[Default, Focus, Filled, Error, Disabled, ReadOnly]`.

---

### Component 6: `CodeDiffWorkbench`

- **Backend Grounding:** `GET /api/v1/nodes/{id}/config` (`NodeConfigSnapshot`), `POST .../config/preview`, `POST .../config/validate`, `PUT .../config`, `POST .../config/reset`.
- **Anatomy (Calm Flat Monospace Surface Inside `16px` Bento Frame):**
  1. **Workbench Header Bar (`48px`, `--bg-elevated` `#181C24`):** 2-mode pill selector (`Builder | Raw`), Format pill (`JSON` / `HAProxy`), `StatusBadge` (`In Sync` / `Drifted` / `Apply Error` + `Agent Dry-Run: Checked` / `Validation Failed`), truncated SHA hashes (`Rendered: a91f0c4e` vs `Deployed: a91f0c4e`), plus **Reveal Secrets** and **Copy**.
  2. **Secret-Reveal Gate Banner *(when `secrets_masked === false`)* & Human-Readable `InlineAlertBanner`:** Left-accent `border-l-[3px]` alert strips mapped through `formatApiError` (clean localized headings + details list without noisy HTTP code badges like `BAD_REQUEST`).
  3. **Body Views (Flat `#0D0D14` Monospace Well, `12px` Radius — Zero Gradients, WCAG-Verified Syntax Highlighting):**
     - **Syntax Highlighting Tokens (All `>= 6.22:1` even on diff-tinted lines):** `--syntax-key` (`#A5B4FC` soft indigo-lavender for JSON keys & HAProxy directives), `--syntax-string` (`#6EE7B7` mint emerald for string literals & endpoints), `--syntax-number` (`#FCD34D` warm gold for numbers, booleans & ports), and `--syntax-punct` (`#94A3B8` cool slate for braces, colons, commas & comments).
     - **Side-by-Side Diff (`Rendered / Candidate` vs `Live Deployed :9223`):** Synchronized scroll, `40px` line-number gutter (`#8B8FA3` `Mono/12`), `--diff-add-bg` (`rgba(52,211,153,0.12)` + `2px solid #34D399` gutter) / `--diff-del-bg` (`rgba(248,113,113,0.12)` + `2px solid #F87171` gutter), and highlighted `[REDACTED]` pills (`#FBBF24` on `#272038` = `9.32:1`), keeping diff lines completely readable.
     - **Editable Pane (`Raw`):** Live byte counter against `256 KiB` / `1 MiB` backend limits (`413` guard).
  4. **Action Footer (with descriptive hover `title` tooltips):** **Reset to Builder**, **Preview**, **Validate (Dry-Run)**, **Save Only**, **Save & Apply** (`Primary` indigo pill CTA).
- **FigCraft Component Set Axes:** `ViewMode=[SideBySideDiff, EditorPreview]`, `Format=[XrayJSON, HAProxy]`, `SyncState=[InSync, Drifted, ApplyError]`, `Secrets=[Masked, Revealed]`.

---

### Component 7: `TransitPatchbay` (Interactive Chain Canvas, Zoom Controls & Inline Probe Failure Visualization)

- **Backend Grounding:** `ChainDTO` (`1..16` hops), backend chain graph validation (`02 §3.3`), and `ChainProbeResult` (`POST /api/v1/chains/{id}/probe`). Hosted full-width on dedicated **`S06c · Chain Detail` (`/chains/:id` & `/chains/new`)**, while `S06 · Chains` remains a pure inventory list with `Probe All`.
- **Anatomy (Calm Flat Engineering Canvas + Uniform Borders + Role Header Tags + Zoom Toolbar + Full-Card Drag):**
  - **Container Bay (`16px` radius):** Flat `#0D0D14` calm engineering well (`1px solid rgba(255,255,255,0.08)`) with a concise **1-line legend in the Patchbay header** (`Entry Relay → Client Termination (Traffic Accounting) → Egress`) paired with a **Canvas Zoom Toolbar (`− | 100% | + | Auto-Fit`)**:
    - **Automatic Scale-Down (`Auto-Fit`):** Long chains (`5..16` hops) automatically scale down to fit the canvas width without horizontal clipping; operators can step zoom manually (`−` / `+`) or reset to `100%` / `Auto-Fit`.
  - **Entry Terminator:** `[Clients :8443]` flat `#13131D` pill (`1px solid rgba(255,255,255,0.08)`) entering Hop `0` via directional arrowhead (`▸`).
  - **Hop Capsule (`184px × 72px`, `12px` radius — Uniform Borders Across ALL Hops):**
    - All hop capsules share flat `#13131D` surfaces and uniform `1px` structural borders (`#FFFFFF14` resting; `#FFFFFF24` hover/selected) — no lone colored perimeter outline around a single hop capsule.
    - **Explicit Top-Header Role Tags:** Each capsule renders a crisp top-header role tag:
      - **`Entry Relay`** (upstream `haproxy` / entry relay hops, `Icon/CoreHaproxy` in `#D67BE8`)
      - **`Client Termination · Billing`** (the first terminating `xray` hop: displays a small `#4FD1C5` dot and/or subtle `2px` `#4FD1C5` top accent strip inside the uniform `1px` border, paired with `Icon/CoreXray` `#4FD1C5`)
      - **`Egress`** (final/exit hop or external gateway, `Icon/GatewayHex` `#A0A4B8`).
  - **Continuous Directional Bus & Smooth Curved Cubic Bezier Connectors (`WrappingPatchbay`, `76px` min span):**
    - Continuous `1.5px` SVG bus line (`#9D86FF` active / `#626780` inactive) runs behind the centered opaque ping pill (`#0D0D14` / `#13131D` solid fill + `1px` border: `wg0 · 4 ms ✓`, `auto · 19 ms ✓`, `Skipped`, or `Timeout ✗`) and terminates in an explicit directional arrowhead (`▸` horizontal / `▾` vertical) entering every next hop and the egress terminator.
    - **`WrappingPatchbay` (`2-Lane Tablet Wrap` `768px–1279px` & multi-row Desktop wrap):** Smooth curved cubic Bezier connectors (`24px–32px` curvature) link row 1's last hop into row 2's first hop behind centered opaque ping pills.
    - **`Mobile` (`< 768px`):** Vertical top-to-bottom stepped pipeline with continuous vertical `1.5px` bus stems and downward arrowheads (`▾`).
  - **Full-Card Hop Drag-and-Drop (`ChainPuzzleBuilder`) & Inline Probe Failure Visualization (`ChainInlineProbe`):**
    - *Full-Card Drag-Reorder:* The **entire hop capsule** is draggable (`cursor: grab` / `grabbing`, excluding inner interactive buttons/inputs — no tiny grip-only drag target). Dragging lifts an elevated `#171721` ghost capsule (`opacity: 0.92`, `scale(1.02)`, `1px solid #9D86FF`, `--shadow-overlay`) with `1.5px dashed #9D86FF` drop-slot highlight, paired with accessible keyboard `Move Up`/`Move Down` buttons and live Client Termination role recalculation.
    - *Inline Probe Failure Localization:* During and after `POST /chains/{id}/probe`, edges transition stepwise (`probing`, `ok`, `degraded`, `fail`, `skipped-wg0`, `skipped-fail`) with RTT pills. When any hop or egress probe fails, the **exact broken edge and failing hop** render a crimson break icon (`#F87171` on `#311B22`) + inline diagnostic error callout directly on the diagram (static under `prefers-reduced-motion: reduce`), synchronized with the Stepwise `ProbeRow` table below.
  - **`ProbeRow` (Stepwise Hop Probe Result Row):**
    - Each `ProbeRow` renders `Step`, `From → To`, `Transit Family`, `Target`, right-aligned millisecond RTT (`Mono/12` `tabular-nums`), and triple-encoded `StatusBadge` (`OK` / `Skipped` / `Failed`).
  - **Egress Terminator:** Flat `#13131D` capsule with `Egress` header tag (`direct` · `gateway (<name>)` + `egress_ip` · `blackhole`).
- **FigCraft Component Set Axes:** `Orientation=[HorizontalDesktop, TwoLaneTabletWrapBezier, VerticalMobile]`, `HopRole=[EntryRelay, ClientTerminationBilling, Egress]`, `ProbeState=[Unprobed, Probing, Pass, Skipped, FailedBrokenEdge]`, `MotionState=[Static, FullCardDragGhost, LiveTransitPulse]`, `ZoomMode=[AutoFit, ManualScale]`.

---

### Component 8: `RotationStepper`

- **Backend Grounding:** `IPRotationDTO` (`plan`, `gate`, `cutover`, `verify`, `rollback`) and 8-state FSM (`planned → gated → cutting_over → verifying → completed` | `rolling_back → rolled_back` | `failed`).
- **Anatomy:**
  1. **Header Strip:** Rotation ID (`#14`), target node (`edge-fra-01`), provider pills (`hetzner` + `cloudflare`), and `StatusBadge`.
  2. **5-Step Horizontal Track (`1. Plan` → `2. Gate` → `3. Cutover` → `4. Verify` → `5. Complete`; vertical on `<768px`):** Completed (`#34D399` check), Current (`--accent-cta-gradient` glowing pill ring `#FFFFFF`), Upcoming (`#626780`), Failed (`#F87171`), Rolled Back (`#FBBF24`).
  3. **Old → New IP Diff Matrix (`JetBrains Mono` inside `#0D0D14` `12px` well):** `IPv4`/`IPv6` diff + DNS/reconcile chips + collapsible JSON snapshot.
  4. **Stage Action Footer + Persistent Rollback Guard:** Single stage-appropriate primary pill CTA paired with a permanently visible **`Rollback Rotation`** danger button whenever `state` is `gated | cutting_over | verifying | failed`.
- **FigCraft Component Set Axes:** `Stage=[Planned, Gated, CuttingOver, Verifying, Completed, Failed, RolledBack]`, `Layout=[DesktopHorizontal, MobileVertical]`.

---

### Component 9: Unified Centered `Dialog` (All Create/Edit Forms & Confirmations) vs. Right `Drawer` (Read-Only Inspection & Delivery)

All overlays use shared primitives in `src/common/ui/` (never ad-hoc `Dialog.Content` implementations inside feature modules), enforcing `aria-modal="true"`, focus trap, `Escape` dismissal, dirty-discard guard, and focus restoration with deterministic z-index stacking (`Dialog` `z-50` < Radix `Select`/`HoverPopover` portals `z-[60]` < nested `ConfirmDialog` `z-[70]`):

- **`Dialog` (Centered Modal — `sm` `440px` / `md` `560px` / `lg` `740px`, `20px` radius, `--bg-elevated`, `z-50`):** Used uniformly for **ALL create/edit resource forms** across the entire console — **`AddNode` (`lg` `740px`)**, **`GatewayForm` (`md` `560px`)**, **`AddProvider` (`md`)**, **`RotateProviderCredentials` (`md`)**, **`UserForm` (`md`)**, **`SubscriptionForm` (`md`)**, **`RuleBuilder` (`md`)**, **`CreateMute` (`md`)**, **`OneClickRotate` (`md`)**, **`PlanStagedRotation` (`lg` `740px`)**, and **`CreateAdmin` (`sm` `440px`)** — as well as step-up authentication (`StepUpResetPassword`, `sm` `440px`), destructive/confirmations (`ConfirmDialog`, `role="alertdialog"`, `z-[70]`), one-time `RecoveryCodes`, core driver switch confirmation, and `GatewayProbe`. *(Chain creation & editing live on dedicated full-width page `S06c · Chain Detail` `/chains/new` and `/chains/:id`.)*
- **`Drawer` / `SlideOverInspector` (Right Side Sheet — `480px` standard, `16px` left radius, `100vw` bottom/full sheet on mobile):** Strictly reserved for **read-only inspection, alerts, and delivery surfaces** — **`Notifications Center`** (desktop popover / mobile bottom sheet), **`Subscription Delivery & QR`** (`480px`), **`Alert Event Inspector`**, **`Audit Log Detail Inspector`**, and the mobile left navigation drawer (`<768px`). **Never used for create/edit resource forms.**
- **FigCraft Component Set Axes:** `Component=[DialogFormMD, DialogFormLG, DialogConfirmZ70, Dialog409Block, DialogStepUp, DrawerReadOnly480]`.

---

### Component 10: `ToastNotification` & `InlineAlertBanner`

- **`ToastNotification`:** Fixed bottom-right stack (`24px` offset; top-center on mobile), `360px` width, `16px` radius, `--bg-elevated`, `1px solid rgba(255,255,255,0.14)`, `3px` left semantic bar; auto-dismisses `success`/`info` (`5000ms`), **persists `warning` (e.g., `useSyncWarningToast` `id: "sync-warning"`) and `error`/`critical` until dismissed**.
- **`InlineAlertBanner`:** `12px` radius, semantic tint + `1px` border, rendering backend `ErrorEnvelope` (`code` pill + verbatim `error`), `429 Retry-After` countdown, `502` `last_error` + **Retry**/**Mute**, and `503 auth_busy` recovery.
- **FigCraft Component Set Axes:** `Kind=[Toast, InlineBanner]`, `Severity=[Success, Info, Warning, Error]`, `Action=[None, Retry, Countdown429]`.

---

### Component 11: Unified `TelemetryChart`, `SegmentedQuotaBar`, `ProportionalBar` & `RingGauge`

- **Unified `TelemetryChart` (Single Shared Component for `S03` Overview & `S05?tab=overview`):**
  - Backend source: `GET /api/v1/metrics/timeseries?node_id={id}&range=1h|6h|24h|7d` (60 / 72 / 96 / 168 points per node). On **`S03` Overview**, defaults to **`All Nodes (Cluster)`** (`Cluster Telemetry`), fanning out per-node timeseries queries via `useQueries` and aggregating timestamp buckets client-side (summing RX/TX throughput, active users, and memory bytes; averaging CPU/Disk/Load1), while allowing single-node selection via Radix `Select` + `Open node` drill link.
  - **Responsive Full-Width Edge-to-Edge SVG (`ResizeObserver`):** Pure inline SVG (`200px`–`240px` height) inside a `20px`-rounded bento card (`#111118`) whose plot width tracks its container width live via `observeWidth` (`ResizeObserver`), filling `>= 90%` of the card width with zero lateral whitespace (`preserveAspectRatio` distortion avoided by dynamically recomputing SVG `viewBox` coordinates to the observed pixel width).
    - **Consistent Header Layout Across All Cards:** Left: chart title (`Cluster Telemetry` when `All Nodes` selected; `Node Telemetry` on single node) + explicit tokenized Radix `Select` target selector (`All Nodes (<N>)` default on `S03`) + metric pill tabs (`Throughput | CPU % | RAM | Active Users` on `S03`). **Top-right (always):** `SegmentedControl` range switcher (`1h | 6h | 24h | 7d`) in identical placement on every chart card (`S03` and `S05`).
    - **Dual-Series Paths & Compatible Units:** Primary series (`CPU %` or `Net RX`) uses smooth cubic curve (`2px` solid `#8B6EFF`, `5.17:1` on `#111118`) with vertical area gradient (`rgba(139,110,255,0.32) → 0`). Secondary series (`Memory %` or `Net TX`) uses `2px` **dashed (`4 3`)** `#4FD1C5` (`10.08:1`) with vertical area gradient (`rgba(79,209,197,0.26) → 0`). **Incompatible units (`Active Users` vs `Load1`) MUST render on separate cards or independent Y-axes — never sharing one axis.**
    - **Honest `Window Avg` Reference Line (Zero Fabricated `24h Baseline`):** `1px` dashed horizontal line (`rgba(160,164,184,0.35)`) labeled **`Window Avg · <mean>`** computed strictly over the returned points for the selected window (never `"24h Baseline"` or fabricated `"15m/1h/24h avg"`).
    - **Non-Colliding X-Axis Timestamps & Tooltip:** Format X-axis ticks as `HH:mm` on `1h`/`6h` and `MM-DD HH:mm` on `24h`/`7d` (preventing `19:45 … 19:45` collisions). Floating `#171721` tooltip (`12px` radius, `1px` violet rim) displays point timestamp, value (`tabular-nums`), and delta vs. `Window Avg` on hover or keyboard scrub (`Left/Right Arrow`).
    - **Accessible Controls & Fallback:** Clickable legend toggles, `aria-label` summary, and expandable raw data table fallback.
- **`SegmentedQuotaBar` (Capacity / Limit Meter):**
  - Renders `10`–`12` discrete `9999px`-rounded pill segments (`6px` height, `4px` gap) for finite quotas (`< 75%` `#8B6EFF`, `75–94%` `#FBBF24`, `>= 95%` or `limited` `#F87171`), paired with `Mono/12` text (`<used> / <limit> · Resets <cadence>`).
  - **Unlimited Quota Rule (`traffic_limit_bytes === 0`):** Render an explicit `"Unlimited"` pill/caption with current usage — **never** an empty 0-filled segmented bar.
- **`ProportionalBar` (Distribution Strip):**
  - Labeled horizontal pill-track bar (`8px` height, `9999px` radius, `#0D0D14` well) showing category share (`Xray` / `HAProxy`, etc.) with right-aligned `Mono/12` `tabular-nums` percentage.
- **`RingGauge` (`S03` Fleet Core Split & `S10` Quota Breakdown):**
  - Clean SVG donut/ring (`<= 5` categories) with centered split-weight numeral, direct count/`%` legend, and keyboard-focusable segment values. On `S03`, counts **managed nodes only** (`Xray + HAProxy`) — never adding external Gateways to the node fleet total.
- **FigCraft Component Set Axes:** `ChartKind=[TelemetryArea, SegmentedBar, ProportionalBar, RingGauge]`, `QuotaState=[Normal, NearLimit, Exceeded, Unlimited]`.

---

### Component 12: `SubscriptionDeliveryCard` (`480px` Subscription Delivery Drawer)

- **Backend Grounding:** `GET /api/v1/subscriptions/{id}/subscription` (`SubscriptionPreviewDTO`: `sub_url`, `formats: {vless, singbox, clash, html, json}`, `qr_svg`), `POST /api/v1/subscriptions/{id}/rotate-token`, and public `sub_listen` `?format=xray|xray-json`. Opened in a read-only `480px` right `Drawer` from `Delivery / QR` on `S09` (`/users/:id`) or `S10` (`/subscriptions`).
- **Anatomy:**
  1. **Hero Card Shell (`20px` radius `radius/xl`):** Uses `--bg-hero-gradient` + `1px` `--border-hero-gradient` rim + subtle decorative SVG wave curve (`aria-hidden="true"`).
  2. **Header & Split-Weight Quota Readout:** Subscription name, `StatusBadge`, split-weight usage readout + `SegmentedQuotaBar` (or `"Unlimited"` pill), and `Rotate Token` (`Secondary` button → `ConfirmDialog`).
  3. **URL & White-Backed QR Frame:** Copyable `sub_url` (`https://sub.example.com/sub/…` in flat `#0D0D14` `12px` well) + sanitized `160×160px` `qr_svg` inside an explicit `#FFFFFF` card (`8px` quiet-zone padding).
  4. **Format `Tabs` & Payload Preview:** Shared `Tabs` (`VLESS` | `sing-box` | `Clash` | `HTML` | `JSON`) + explicit `?format=xray` / `?format=xray-json` direct-link note & copy pills + flat `#0D0D14` `Mono/12` code preview box (or `<iframe sandbox="">` for `HTML`).
  5. **Inactive State (when backend returns `409 subscription_inactive`):** Replaces preview area with a plain-language status card (`Subscription inactive: Disabled / Expired / Limited`) and quick **Enable / Reset Traffic** action.
- **FigCraft Component Set Axes:** `State=[ActivePreview, Inactive, SingBoxWarning]`, `SelectedFormat=[VLESS, sing-box, Clash, HTML, JSON]`.

---

### Component 13: Clickable `KPICard` (Cluster Summary Bento Card)

- **Backend Grounding:** `MetricsSummaryResponse` (`GET /api/v1/metrics/summary`), `NodeDTO[]` (`GET /api/v1/nodes`), `SubscriptionDTO[]` (cumulative `traffic_used_bytes` for **Total Traffic**), `AlertEventDTO[]` (`GET /api/v1/alerts/events?limit=15`).
- **Anatomy (`16px` radius `radius/lg`, `16px`–`20px` padding, flat `--bg-surface` `#111118`):**
  1. **Whole-Card Clickable Navigation (`to?: string` or `onClick?: () => void`):** Entire `KPICard` renders as an interactive React Router `<Link>` (or button wrapper) with crisp hover surface/border lift (`#151520` + `#FFFFFF24` / `#9D86FF55`) and `2px solid #9D86FF` `:focus-visible` ring. **Tiny top-right `↗` buttons are omitted whenever the whole card navigates.**
  2. **Header Row:** Metric title (`Table/13 Medium`, `#A0A4B8`) + optional semantic status pill.
  3. **Split-Weight Headline:** Primary integer in `KPI / 32` (`700`, `#F8FAFC`) paired inline with muted unit/denominator (`18px` `500`, `#8B8FA3`), e.g., `1.42 TiB` used across subscriptions on **Total Traffic**. Omit percentage deltas unless backed by a real, labeled reference point.
  4. **2–3 Row Truthful Breakdown:** Subtle `1px` top divider (`rgba(255,255,255,0.10)`) followed by `2`–`3` compact rows (`Meta/12` label + `Mono/12` `tabular-nums` value — e.g., `Up / Needs Attention / Disabled`, `RX / TX`, `Used / Quota` on Total Traffic, `Firing / Resolved (recent)`).
- **Decoupling Invariant:** On `S03`, global cluster KPI cards navigate to their target section — they do **not** act as hidden metric tabs for the single-node `TelemetryChart`.
- **FigCraft Component Set Axes:** `Tone=[Default, Attention]`, `Interactive=[ClickableCard, Static]`, `Breakdown=[TwoRow, ThreeRow]`.

---

### Component 14: `InsetMiniTile` & Clean `SubHeaderStrip`

- **Whole-Card Clickability (Retiring Redundant `BentoDrillButton` `↗`):**
  - Clickable KPI cards, overview panels (`RingGauge`, `RecentAuditCard`, `RecentAlertTransitions`), and node list rows/cards are navigable across their entire surface (`<Link>` / interactive card with hover surface lift + `:focus-visible` ring), removing tiny `32×32px` `↗` arrow buttons where the whole card navigates. Inline `Icon/ArrowUpRight` remains available only for explicit external/text links (e.g., `View all in Alerts ↗` in `NotificationsCenter` footer).
- **`InsetMiniTile` (Nested Summary Tile):**
  - Recessed `#0D0D14` container (`12px` radius `radius/md`, `1px solid rgba(255,255,255,0.06)`, `10px 12px` padding) nested inside bento cards to present paired counts/KPIs cleanly.
- **`SubHeaderStrip` (Zero Sub-Context Bars — Detail Breadcrumbs Only):**
  - Sits `>= 16px` below `TopPillNavBar` (`60px` height) with vertical flex stacking (`flex-direction: column; gap: 12px`):
    1. **Row 1 (Detail Breadcrumb — Nested/Detail Routes Only):** Rendered **exclusively** on detail/nested routes (`/nodes/:id`, `/chains/:id`, `/chains/new`, `/users/:id`, `/settings/admins`) in `Meta/12` `#A0A4B8`. Top-level pages (`/`, `/nodes`, `/gateways`, `/providers`, `/chains`, `/users`, `/subscriptions`, `/alerts`, `/ip-lifecycle`, `/audit`, `/account`, `/settings`) omit redundant 1-level breadcrumbs and omit all `subContext` / `InfraSubContext` bars (`Nodes | Cores | Gateways | Providers` and `Users | Subscriptions` removed in Round 2).
    2. **Row 2 (Title & Action Row):** Left: `Display/24` **`Space Grotesk`** `H1` page title (`#F8FAFC`) + descriptive subtitle in `Body/14` **`Quicksand`** (`#A0A4B8`, never `--font-mono`). Right (`8px` pill cluster): secondary actions (`Run IP Checks`, `Probe All`) and at most **one** `Button/Primary` screen CTA with a single icon and clean label text (`Add Node`, `Create Chain`, `New User`, `New Rule`, `Plan Staged Rotation` — zero leading `"+ "` in label text). **No toggleable `Filters (N)` button in the header** — filters live in a compact always-visible inline strip above/inside the content container.
- **FigCraft Component Set Axes:** `Element=[InsetMiniTile, SubHeaderStripTopLevel, SubHeaderStripDetail]`, `Viewport=[Desktop, Tablet, Mobile]`.

---

### Component 15: `IngressProtocolBadge` (`03 · Components`)

- **Backend Grounding:** Node `xray` client termination (`VLESS`) + `external_gateways` `protocol` enum (`vless`, `vmess`, `trojan`, `shadowsocks`, `socks`, `http`, `wireguard`) + `raw` Xray JSON inbounds (`PUT /api/v1/nodes/{id}/config`).
- **Anatomy:** `24px` pill (`9999px` radius, `0 10px` padding, `12px` `500`, `1px` subtle semantic rim) combining a `14px` protocol glyph + concise protocol label:
  - `VLESS` (`#4FD1C5` on `#122C2D`, `Icon/CoreXray` or tunnel glyph)
  - `Shadowsocks (SS)` (`#8B6EFF` on `#211C38`)
  - `VMess` (`#60A5FA` on `#18263D`)
  - `Trojan` (`#D67BE8` on `#2B1B36`)
  - `WireGuard` (`#34D399` on `#102C26`)
  - `SOCKS5` (`#FBBF24` on `#2D2514`)
  - `HTTP` (`#A0A4B8` on `#1B1C26`)
- **FigCraft Component Set Axes:** `Protocol=[VLESS, Shadowsocks (SS), VMess, Trojan, WireGuard, SOCKS5, HTTP]`.

---

### Component 16: `IngressProtocolCard` / `IngressConfigForm` (`03 · Components`)

- **Backend Honesty Classification (`02 §3.4` & `13 UQ-13`):**
  - **`VLESS`** is the **only Confirmed Native Node Client Termination** (`xray` driver `managed`/`template` modes).
  - **`Shadowsocks (SS)`**, **`VMess`**, and **`Trojan`** exist natively on `external_gateways` (`POST /api/v1/gateways`) and can be authored on nodes **only** via `raw` Xray JSON (`config_mode="raw"`). Structured managed node forms require future `CoreSpec` / DB schema extension.
- **Placeholder-Only Invariant (C3 Fix):** All form inputs (`host`, `uuid`, `sni`, `password`, `port`) MUST initialize to **empty `""` state** and display synthetic RFC 5737 / `example.com` hints strictly via HTML `placeholder` attributes (`placeholder="198.51.100.40"`, `placeholder="up.example.com"`, styled in `--text-muted` `#8B8FA3`). Switching protocols NEVER pre-fills sample IP addresses, fixed UUIDs, or domains into form state.
- **Anatomy (4 Unified Direction D Configuration Cards — `#111118` bento shell, `16px` radius, `1px solid rgba(255,255,255,0.08)`, `#0D0D14` `12px` input wells):**
  1. **`VLESS`** (`Confirmed Node Ingress` emerald/teal pill badge `#34D399` on `#102C26`):
     - Fields: Transport selector (`xhttp` | `vision` | `ws` | `grpc` | `httpupgrade`), REALITY mode (`self_steal` | `external`), `reality_sni`, X25519 keygen trigger (`POST /api/v1/nodes/reality-keygen`), `reality_short_id` (`Mono/13`).
  2. **`Shadowsocks (SS)`** (`Gateway / Raw Ingress` orchid pill badge `#D67BE8` on `#2B1B36`):
     - Fields: Cipher (`2022-blake3-aes-256-gcm` | `chacha20-ietf-poly1305`), Port (`1..65535`), Password / PSK (`SecretInput`), UDP Relay toggle.
  3. **`VMess`** (`Gateway / Raw Ingress` orchid pill badge `#D67BE8` on `#2B1B36`):
     - Fields: UUID (`Mono/13`, empty initial value), Security (`auto` | `aes-128-gcm`), Transport (`ws` | `grpc` | `tcp`), TLS toggle & SNI.
  4. **`Trojan`** (`Gateway / Raw Ingress` orchid pill badge `#D67BE8` on `#2B1B36`):
     - Fields: Password (`SecretInput`), TLS / SNI, ALPN (`h2, http/1.1`), Fallback / Transport selector.
- **FigCraft Component Set Axes:** `Protocol=[VLESS, Shadowsocks (SS), VMess, Trojan]`, `SupportScope=[ConfirmedNodeIngress, GatewayOrRawIngress]`.

---

### Component 17: `NotificationsCenter` (Popover & Mobile Bottom Sheet/Drawer)

- **Backend Grounding:** `GET /api/v1/alerts/events?limit=15`, SSE `alert_transition` (`SSEAlertTransitionEvent`), `POST /api/v1/alerts/mutes`, `GET /api/v1/ip/rotations?limit=20`, and SSE `node_status` (`SSENodeStatusEvent`).
- **Trigger, Surface Geometry & Accessibility:**
  - Triggered by the `TopPillNavBar` **Notifications** Bell button (`40×40px`, `overflow: visible`, dynamic `<active_alerts_count>` badge rendered only when `> 0`).
  - **Desktop (`1440×900`) & Tablet (`1024×768`):** Floating popover (`380px–420px` width, `max-height: 560px`, `16px` radius, `--bg-elevated` `#171721`, `1px solid rgba(255,255,255,0.14)`, `--shadow-overlay`) with `Escape` + outside-click close and focus restoration to the Bell button.
  - **Mobile (`390×844`):** Modal bottom sheet (`100vw`, `16px` top radius, `aria-modal="true"`, full focus trap, `overscroll-behavior: contain`, `>= 44×44px` touch targets).
- **Anatomy:**
  1. **Header (`16px` padding):** Title `Notifications` (`Space Grotesk` / `Heading/16` `#F8FAFC`) + **`<N> Active`** count pill (`#F87171` on `#311B22` when `N > 0`) + **`LiveStatusPill`** indicator + centered `32×32px` `Btn/Close` + shared `SegmentedControl` filter tabs (`All` | `Firing` | `System`).
  2. **Scrollable Feed (`#0D0D14` / `#111118` `12px`-radius cards, `8px` gap):**
     - *Alert Card (`alert_events` / `alert_transition`):* Triple-encoded severity `StatusBadge` (`Critical` / `Warning` / `Resolved`), rule name, node name + RFC 5737 IP (`Mono/12`), relative timestamp, and quick actions (`Mute 1h` + `Inspect`).
     - *System Activity Card (`ip_rotations` / `node_status`):* Active/completed rotation or node config sync with `Inspect` link.
  3. **Empty State:** Emerald checkmark glyph (`Icon/StatusOk`) + **`All clear · No active alerts`** (shown only when `active_alerts_count === 0` and no nodes need attention).
  4. **Footer (`1px` top hairline divider):** **`View all in Alerts ↗`** (`S11`) + **`Notification Settings`** (`S17?tab=telegram`).
- **FigCraft Component Set Axes:** `Viewport=[DesktopPopover, MobileDrawer]`, `FilterTab=[All, Firing, System]`, `State=[Populated, EmptyAllClear]`.

---

### Component 18: `Tabs` & `SegmentedControl` (Shared Primitives)

- **Purpose:** Single shared accessible primitive pair in `src/common/ui/` replacing ad-hoc manual `role="tablist"` and inconsistent segmented implementations across `S05`, `S10`, `S11`, `S12`, `S15`, `S17`, `TelemetryChart`, and `NotificationsCenter`.
- **`Tabs`:** Radix-backed `role="tablist"` / `role="tab"` / `role="tabpanel"` with roving `Left/Right` arrow keyboard navigation, `aria-selected`, horizontal scroll overflow on mobile (`>= 44px` hit height), and active `--bg-pill-active-gradient` pill styling.
- **`SegmentedControl`:** Compact pill switcher (`#0E0E15` recessed track, `9999px` radius) for exclusive option toggles (`1h | 6h | 24h | 7d`, `Form | JSON Editor | Diff`, `EN | RU`, `All | Firing | System`) with consistent `role="radiogroup"` / `role="radio"` (or `tablist` when switching panels) and `2px solid #9D86FF` `:focus-visible` ring.

---

### Component 19: `LiveStatusPill` (`SSE Live / Pause`) & `useSyncWarningToast`

- **Backend Grounding:** `GET /api/v1/events/stream` + HTTP response header `X-Waygate-Sync-Warning` (`"node config sync failed"` / `"live user sync failed"`).
- **`LiveStatusPill`:** Interactive pill button (`aria-pressed`, `>= 44px` mobile hit target) in `TopPillNavBar` cycling operator SSE subscription:
  - `Live` (`#34D399` dot + last tick clock `HH:mm:ss`) — clicking pauses live SSE updates.
  - `Paused` (`#A0A4B8` pause glyph) — clicking resumes SSE immediately.
  - `Reconnecting…` (`#FBBF24` dot) / `Polling Fallback` (`#A0A4B8` + manual `Reconnect` trigger on `503` 64-client cap).
- **`useSyncWarningToast`:** Global app-level subscriber wired to the API client's `onSyncWarning` callback (`X-Waygate-Sync-Warning` / `ApiError.syncWarning`), rendering a deduplicated persistent warning toast (`id: "sync-warning"`) explaining that persisted DB state diverged from live node sync.

---

### Component 20: `LangSwitcher` (`EN | RU` Localization)

- **Purpose:** Compact `EN | RU` segmented toggle in `TopPillNavBar` (and mobile nav drawer) backed by `I18nProvider` (`en.ts`, `ru.ts`, domain dictionaries for node core & L4 chains). Persists `"en" | "ru"` in `localStorage` (`waygate.lang`) and updates `document.documentElement.lang` immediately without reload.

---

### Component 21: `RecentAuditCard` (`S03` Overview Widget)

- **Backend Grounding:** `GET /api/v1/audit?limit=5` (`AuditDTO`: `id`, `ts`, `actor`, `action`, `target_kind`, `target_id`, `meta`).
- **Anatomy:** Clickable flat `#111118` bento card (`16px` radius, hover border/surface lift navigating to `/audit` `S14` without a tiny `↗` icon button) with `Heading/16` (`Space Grotesk`) title `Recent Audit Activity`. Lists the 5 latest entries as compact `#0D0D14`/`#171721` rows showing actor, color-coded action pill, `target_kind:target_id` (`Mono/12`), and relative timestamp, plus empty state (`No audit entries yet`).
