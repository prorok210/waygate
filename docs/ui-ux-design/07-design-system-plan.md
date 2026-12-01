# 07 — Design System Plan ("Obsidian Gradient Bento")

**Status:** Phase D Deliverable — v5 Visual Refinement (Greenfield UI/UX Design Planning — Zero Code Written)  
**Selected Direction:** Direction D — **"Obsidian Gradient Bento"** (`06-art-direction.md`)  
**Ground Truth:** `backend_spec.md`, `docs/openapi.yaml`, `04-information-architecture.md`, `06-art-direction.md`, `10-backend-to-ui-mapping.md`, `figcraft_env.md`  
**Validation:** Token palette, bento geometry, smooth SVG area/ring/segmented/hatched charts, and accessibility rules validated against **Finity**, **Monty**, and **Modern CRM** visual benchmarks via `ui-ux-pro-max` and Python WCAG 2.1 AA contrast math.  
**Synthetic Data Policy:** All specimen IPs, domains, UUIDs, and identifiers use RFC 5737 (`192.0.2.0/24`, `198.51.100.0/24`, `203.0.113.0/24`), RFC 3849 (`2001:db8::/32`), ULA (`fd00:db8::/48`), RFC 1918 (`10.250.0.0/24`), and `example.com`. All UI copy is in **English**.

---

## 1. Unified Shell Geometry & Layout Reconciliation

Direction D ("Obsidian Gradient Bento") unifies all authenticated screens (`S03`–`S17`) under a compact floating-rail + top-pill-bar bento shell (`64px` / `60px` / asymmetric `12-col` grid, aligned across `04`, `06`, `07`, `11`, and `12`).

| Structural Region | Desktop (`>= 1280px`) | Tablet (`768px–1279px`) | Mobile (`< 768px`) |
|---|---|---|---|
| **Floating Left Icon Rail** *(Sole Primary Nav)* | `64px` floating capsule (`12px` outer inset, `20px` radius, `1px` rim), expandable to `220px` label flyout on hover/toggle | `64px` floating capsule (`12px` inset, `20px` radius, tooltip + flyout drawer) | Hidden; opens as `280px` slide-over drawer from top bar + optional 4-item bottom quick-triage pill bar |
| **Streamlined `TopPillNavBar`** | `60px` sticky height (compact `waygate` mark + active section/context pill + `Search ⌘K` + `ActiveRotationChip` + `SSEHealthPill` + `Notifications` Bell (`2`) + `Admin` chip — zero `DomainTrack` pills) | `60px` sticky height (compact `waygate` mark + active context pill + `Search ⌘K` + `SSEHealthPill` + `Notifications` Bell + `Admin` chip) | `56px` compact top bar (Menu button + Screen title + SSE dot + `Notifications` Bell opening bottom sheet + Admin button) |
| **Main Workspace Canvas** | Fluid (`flex: 1`), `max-width: 1600px`, `24px` outer padding, asymmetric `12-col` bento grid, `16px`–`20px` card gap | Fluid, `20px` outer padding, `8-col` bento grid, `16px` card gap | Fluid, `12px` outer padding, single-column bento stack, `12px` gap (`env(safe-area-inset-*)`) |
| **Slide-Over Inspector** | `480px` default (including Subscription Delivery Drawer) / `560px` wide (config diff), `16px` left radius rim | `480px` overlay sheet (`max-width: calc(100vw - 80px)`) | `100vw` full-viewport modal sheet (`overscroll-behavior: contain`) |
| **Base Spacing Grid** | `4px` base unit (`4, 8, 12, 16, 20, 24, 32`) | `4px` base unit | `4px` base unit (`44×44px` minimum interactive touch hit targets) |

---

## 2. Visual Foundations

### 2.1 Color & Gradient System (`Waygate / Tokens` — Dark Mode)

All admin console colors assume `color-scheme: dark` and `<meta name="theme-color" content="#07070A">`. Contrast ratios are mathematically verified against `#111118` (`--bg-surface`), `#171721` (`--bg-elevated`), `#0D0D14` (`--bg-input`), and every gradient endpoint per WCAG 2.1 AA (`>= 4.5:1` normal text, `>= 3:1` UI boundaries and graphical indicators).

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
| `--text-muted` | `text/muted` | `#8B8FA3` | KPI decimal/unit suffixes, line numbers, disabled hints | `5.87:1` on surface; `5.55:1` on elevated; `4.86:1` on hero wash |
| `--border-hairline` | `border/hairline` | `rgba(255, 255, 255, 0.08)` | Structural `1px` bento card & pill-row dividers (`~#23232C`) | Subtle non-interactive framing |
| `--border-rim` | `border/rim` | `rgba(255, 255, 255, 0.14)` | Floating overlay rims (modals, drawers, toasts, menus) | Crisp floating edge |
| `--border-control` | `border/control` | `#626780` | Interactive input, select, checkbox, secondary button borders | `3.38:1` on surface; `3.19:1` on elevated; `3.48:1` on input (`>=3:1`) |
| `--border-control-hover` | `border/controlHover` | `#8388A6` | Hover state for interactive inputs and secondary controls | `5.40:1` on surface; `5.11:1` on elevated |

#### Accent, Purposeful Gradient, Semantic Status & Diff Tokens

| CSS Variable | FigCraft Token | Hex / Gradient Value | Usage | Contrast / Notes |
|---|---|---|---|---|
| `--bg-canvas-glow` | `bg/canvasGlow` | `radial-gradient(ellipse 60% 45% at 15% 0%, rgba(123,97,255,0.10), transparent 70%), radial-gradient(ellipse 45% 40% at 88% 8%, rgba(79,209,197,0.05), transparent 65%)` | Ambient viewport wash over `#07070A` | Worst-case `#131022`: `#F8FAFC` `17.84:1`, `#A0A4B8` `7.55:1` |
| `--bg-hero-gradient` | `bg/heroGradient` | `linear-gradient(135deg, rgba(123,97,255,0.18) 0%, rgba(17,17,24,0.96) 55%, rgba(79,209,197,0.10) 100%)` | Signature `SubscriptionDeliveryCard` & `S03` Incident Hero Card | Stops `#241F42`/`#172429`: `#F8FAFC` `14.87–15.20:1`, `#8B8FA3` `4.86–4.96:1` |
| `--bg-kpi-active-gradient` | `bg/kpiActiveGradient` | `linear-gradient(135deg, #4730B8 0%, #5B40DF 100%)` | Active `IN CHART` `KPICard` surface (*Monty* chart-linked card) | `#FFFFFF` `6.47–8.81:1`, `#F8FAFC` `6.19–8.42:1`, `#EDE9FE` `5.45–7.42:1` |
| `--bg-badge-inchart` | `bg/badgeInChart` | `#18123A` (`1px solid rgba(255,255,255,0.22)`) | `IN CHART` pill badge inside active `KPICard` | `#FFFFFF` `17.70:1`, `#E9D5FF` `13.00:1` |
| `--bg-pill-active-gradient` | `bg/pillActiveGradient` | `linear-gradient(135deg, #1E1938 0%, #27204A 100%)` | Active context / sub-nav / tab pill (`Nodes`, `Events`, `1h`) | `#F8FAFC` `14.35–16.89:1`, `#9D86FF` `5.21–6.13:1` |
| `--border-hero-gradient` | `border/heroGradient` | `linear-gradient(135deg, rgba(255,255,255,0.12) 0%, rgba(139,110,255,0.34) 100%)` | `1px` hairline rim on hero bento cards (`S03`, `S10`) | Highlights key delivery & spotlight anchors |
| `--accent-primary` | `accent/primary` | `#7B61FF` | Brand electric violet base (glows, brand badge, non-text marks) | `4.47:1` on surface (`>=3:1` graphics) |
| `--accent-series-violet` | `accent/seriesViolet` | `#8B6EFF` | Primary `MetricAreaChart` stroke, active chart point, `RingGauge` slice, `ProportionalBar` fill | `5.17:1` on surface; `4.89:1` on elevated |
| `--hatch-pattern-violet` | `chart/hatchViolet` | `45°` repeating `1px` SVG pattern (`rgba(157,134,255,0.28)`, `6px` spacing) | CVD-safe diagonal hatch fill on active/divergent `MetricAreaChart` comparison band | Non-color geometric pattern encoding (WCAG 1.4.1) |
| `--hatch-pattern-teal` | `chart/hatchTeal` | `45°` repeating `1px` SVG pattern (`rgba(79,209,197,0.24)`, `6px` spacing) | Secondary series hatch overlay & IP transition diff band | Non-color geometric pattern encoding (WCAG 1.4.1) |
| `--accent-signal` | `accent/signal` | `#9D86FF` | `:focus-visible` ring (`2px`), active chain bus, text links on dark | `6.52:1` on surface; `6.17:1` on elevated; `6.98:1` on canvas |
| `--accent-cta-gradient` | `accent/ctaGradient` | `linear-gradient(135deg, #5B40DF 0%, #6D4FF2 100%)` | Primary pill CTA & active floating rail icon pill (`#FFFFFF` label) | `#FFFFFF`: `6.47:1` at `#5B40DF` → `5.18:1` at `#6D4FF2` |
| `--accent-cta-gradient-hover` | `accent/ctaGradientHover` | `linear-gradient(135deg, #6448EC 0%, #7355F5 100%)` | Primary pill CTA hover (`#FFFFFF` label) | `#FFFFFF`: `5.71:1` at `#6448EC` → `4.83:1` at `#7355F5` |
| `--accent-tint` | `accent/tint` | `rgba(123, 97, 255, 0.14)` | Selected table row tint, drag-drop target, active hover pill | Low-glare selection fill |
| `--accent-series-teal` | `accent/seriesTeal` | `#4FD1C5` | Secondary chart series (`TX`/RAM), `RingGauge` slice, `xray` transit pill | `10.08:1` on surface; `7.91:1` on `--tint-teal` (`#122C2D`) |
| `--accent-series-orchid` | `accent/seriesOrchid` | `#D67BE8` | Tertiary `RingGauge` slice, `gateway` hop distinction | `7.03:1` on surface; `5.99:1` on `--tint-orchid` (`#2B1B36`) |
| `--status-ok` | `status/ok` | `#34D399` | Healthy / `xray_up` / `In Sync` / `active` / `completed` / KPI delta | `9.78:1` on surface; `7.75:1` on `--tint-ok` (`#102C26`) |
| `--status-warn` | `status/warn` | `#FBBF24` | `Drifted` / `limited` / `Warning` / `Reconnecting` / `rolled_back` | `11.26:1` on surface; `9.07:1` on `--tint-warn` (`#2D2514`) |
| `--status-crit` | `status/crit` | `#F87171` | `Unreachable` / `Apply Error` / `Critical` / `failed` / Danger outline | `6.80:1` on surface; `5.79:1` on `--tint-crit` (`#311B22`) |
| `--danger-action` | `danger/action` | `#B91C1C` | Solid Danger pill fill (`#FFFFFF` label; hover `#991B1B`) | `6.47:1` (`#FFFFFF` on `#B91C1C`), `8.31:1` hover |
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

- **Display & Brand Wordmark Font (`--font-display`):** `'Space Grotesk', 'Quicksand', -apple-system, BlinkMacSystemFont, 'Segoe UI', sans-serif` (OFL `Space Grotesk`, weights `600` & `700`, self-hosted local `.woff2` bundled inside `go:embed`). Used for the `waygate` logo wordmark, screen headings (`H1`/`H2`), expressive display/KPI numerals, and major section titles.
- **Primary Base UI Font (`--font-sans`):** `'Quicksand', -apple-system, BlinkMacSystemFont, 'Segoe UI', sans-serif` (Fontshare / Google Fonts OFL, weights `400`, `500`, `600`, `700`, self-hosted local `.woff2` bundled inside `go:embed`). Used for all body copy, navigation labels, pill buttons, tabs, form labels, tables, and descriptions.
- **Technical Monospace Font (`--font-mono`):** `'JetBrains Mono', ui-monospace, 'SFMono-Regular', Menlo, monospace` (OFL, weights `400`, `500`, self-hosted local `.woff2`), applied to IPv4/IPv6/wg0 addresses, ports, UUIDs, SHA-256 config hashes, RTT latencies, byte quotas, timestamps, and Xray/HAProxy configs.
- **OpenType & Numeric Rules:**
  - `.mono, .num { font-variant-numeric: tabular-nums; font-feature-settings: "tnum" 1, "zero" 1; }` (slashed zero distinguishes `0` from `O` in tokens/UUIDs/keys).
  - **Expressive Split-Weight KPI Numerals:** Hero KPI cards render the primary integer in `KPI / 32` (`Space Grotesk` `#F8FAFC`) paired inline with muted decimal/unit suffixes (`Quicksand` `18px` `500` `#8B8FA3`, e.g., `54``.8 GiB`, `24``.2 Mbps`) and an emerald pill delta badge (`+100%`).
  - Headings use `text-wrap: balance`; technical identifiers (`waygate`, `Xray`, `HAProxy`, IPs, UUIDs) carry `translate="no"`; ellipsis always uses `…` (`U+2026`).

#### Fixed `Operate` Type Scale (`11px` Strict Minimum Floor)

| Style Name | Size (`rem` / `px`) | Weight | Line Height | Tracking | Font Family | Typical Usage |
|---|---|---|---|---|---|---|
| `KPI / 32` | `2rem` (`32px`) | `700` | `1.12` (`36px`) | `-0.03em` | Space Grotesk | Hero bento KPI integer numerals (`S03`, `S10`) |
| `Display / 24` | `1.5rem` (`24px`) | `700` | `1.20` (`29px`) | `-0.025em` | Space Grotesk | Screen `H1` titles (`Cluster Overview`, `Nodes`) & brand wordmark |
| `Heading / 16` | `1.0rem` (`16px`) | `600` | `1.30` (`21px`) | `-0.015em` | Space Grotesk / Quicksand | `Space Grotesk` `600` for major section/`H2` titles; `Quicksand` `600` for compact card & drawer headers |
| `Body / 14` | `0.875rem` (`14px`) | `400` / `500` | `1.5` (`21px`) | `0` | Quicksand | Form labels, top context pills, nav flyouts, prose (`65ch–72ch` max) |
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
  - `S03` Overview Row 1 (KPI Strip): `4 × span 3` `KPICard`s (`1` active `IN CHART` gradient card + `3` flat `#111118` cards, each with `↗` drill-down and 2–3 row breakdown).
  - `S03` Overview Row 2 (Telemetry & Incident Hero): `span 8` tabbed `MetricAreaChart` Hero + `span 4` Incident & Delivery Hero Card (`InsetMiniTile`s + `ProportionalBar`).
  - `S03` Overview Row 3 (Fleet & Alert Matrix): `span 5` `Live Fleet` Bento List (`TwoLineEntityCell` + inline load meter) + `span 3` `RingGauge` & `ProportionalBar` Core Split + `span 4` `Recent Alert Transitions` & `SegmentedQuotaBar`.
  - `S05?tab=config`: 2 × `span 6` synchronized calm flat `#0D0D14` monospace panes.

---

### 2.4 Borders, Radii & Elevation

- **Borders:**
  - Resting bento cards / tables: `1px solid var(--border-hairline)` (`rgba(255, 255, 255, 0.08)`).
  - Hero bento cards (`S03`, `S10`): `1px` gradient rim (`--border-hero-gradient`); `TransitPatchbay` hop capsules: **uniform, calm `1px` structural borders** (`rgba(255, 255, 255, 0.08)` / `#FFFFFF14` resting, `rgba(255, 255, 255, 0.14)` / `#FFFFFF24` hover/selected) across ALL capsules on flat `#13131D` surfaces — zero background gradient and no lone colored perimeter outline; `TerminatingHopIdx` uses an explicit `Client Termination · Billing` header tag with a small `#4FD1C5` dot/top accent strip.
  - Interactive inputs, selects, secondary pill buttons, checkboxes: `1px solid var(--border-control)` (`#626780`, `>= 3:1` WCAG 1.4.11).
  - Focus ring: `outline: 2px solid var(--accent-signal)` (`#9D86FF`); `outline-offset: 2px;` strictly on `:focus-visible`.
- **Corner Radii (`4px`-Grid Bento Hierarchy — matching `Waygate / Tokens`):**
  - `--radius-sm`: `8px` (`radius/sm`) — Compact inline code tags, square small icon chips.
  - `--radius-md`: `12px` (`radius/md`) — Inputs (`#0D0D14`), monospace diff wells, `TransitPatchbay` hop capsules, rounded pill-list rows inside bento cards.
  - `--radius-lg`: `16px` (`radius/lg`) — Standard bento cards, `DataTable` frame, `SlideOverInspector`, `ConfirmDialog`, `ToastNotification`.
  - `--radius-xl`: `20px` (`radius/xl`) — Hero bento cards (`SubscriptionDeliveryCard`, `MetricAreaChart`), `FloatingIconRail` (`64px` capsule).
  - `--radius-pill`: `9999px` (`radius/pill`) — Primary/secondary pill `Button`s, top-bar domain switcher tabs, `StatusBadge` pills, circular quick-action buttons, `SegmentedQuotaBar` tracks, chart tooltip pills.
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
  - **Horizontal Lockup:** Brand Mark (`24px`–`32px`) + `8px`–`12px` gap + `waygate` wordmark set in **`Space Grotesk`** (`#F8FAFC`) — used in `TopPillNavBar`, `S01`, and `S02`.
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
| `Icon/NavChains` | `20×20` | Two connected orthogonal bus nodes | Floating Rail: Chains (`S06`/`S06b`) |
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
| `Icon/ArrowUpRight` | `16×16` | Diagonal `45°` arrow (`↗`) | `BentoDrillButton` top-right bento card navigation action |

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
  1. **`metric_tick` (`15s` default):** Updates KPI numerals (`tabular-nums`), `MetricAreaChart` data points, and `SSEHealthPill` timestamp silently in place—zero layout jump.
  2. **`node_status`:** Applies a `600ms` hairline violet/emerald background fade (`rgba(123, 97, 255, 0.14)` → `transparent`) to the updated row; displays a non-clobbering banner if an unsaved editor is open.
  3. **`alert_transition`:** Updates `Notifications` Bell unread count immediately, inserts/updates the item in `NotificationsCenter`, and tints the incoming alert pill row for `600ms`.
- **`prefers-reduced-motion: reduce`:** Disables row tint pulses, active-point glow pulses, Bezier packet/pulse loop (`--motion-transit-pulse`), ghost card scale, SVG spinner rotations, and drawer translations (instant opacity mount); retains explicit text labels (`Live · 15s`, `Reconnecting…`, `Syncing…`, `Probing…`) and static `#9D86FF` active path highlights.

---

## 3. High-Detail Reusable Component System

In FigCraft (`figcraft_env.md §1.3D`), each component below is authored as a `component.createSet` using `Waygate / Tokens` variable bindings (`variable.bind`) and `node.create` auto-layout (`4px`-compliant spacing).

---

### Component 1: `AppShell` (`FloatingIconRail` `64px` Sole Primary Nav + Streamlined `TopPillNavBar` `60px`)

- **Backend Grounding:** `GET /api/v1/auth/me` (`admin.username`, `admin.totp_enabled`), `GET /api/v1/events/stream`, `GET /api/v1/metrics/summary` (`active_alerts_count`), `GET /api/v1/ip/rotations?limit=20`.
- **Anatomy:**
  1. **`FloatingIconRail` (`64px` desktop/tablet floating capsule, `20px` radius, `12px` outer inset, `#0E0E15`, `1px solid rgba(255,255,255,0.08)` — Sole Primary Section Navigation):**
     - Top slot: Expand/Collapse flyout toggle (`220px` temporary label drawer showing grouped text labels on click/hover).
     - Grouped `40×40px` icon buttons (`9999px` pill, `aria-label` + tooltip):
       - **Overview:** `Overview` (`/`)
       - **Infrastructure:** `Nodes` (`/nodes`), `Gateways` (`/gateways`), `Providers` (`/providers`)
       - **Chains:** `Chains` (`/chains`)
       - **Users:** `Users & Subscriptions` (`/users`, with direct/filtered `/subscriptions` deep-link support)
       - **Operations:** `Alerts` (`/alerts` + numeric dot badge when `> 0`), `IP Lifecycle` (`/ip-lifecycle`), `Audit Log` (`/audit`)
       - **System (bottom-anchored):** `System Settings` (`/settings`), `Admin Accounts` (`/settings/admins`), `Account Security` (`/account`)
     - Active icon capsule: `--accent-cta-gradient` (`#5B40DF → #6D4FF2`) with `#FFFFFF` icon (`5.18:1–6.47:1`) and soft `--shadow-glow-cta`.
  2. **Streamlined `TopPillNavBar` (`60px` sticky height — Zero Duplicate `DomainTrack` Pills):**
     - **Left:** Compact `waygate` horizontal lockup (minimalist `W-Ribbon` Brand Mark + `Space Grotesk` `waygate` wordmark) + **Active Section / Context Pill** (`#0E0E15` / `--bg-pill-active-gradient` + `1px solid rgba(157,134,255,0.35)` rim + `#F8FAFC` text, e.g., `Overview · Cluster Overview` or `Infrastructure · Nodes`).
     - **Right (`8px` gap):**
       - **`Search ⌘K` Pill Trigger:** Recessed `#0D0D14` pill trigger (`9999px`) with `⌘K` keycap shortcut for quick navigation/search across nodes, chains, users, and alerts.
       - **`ActiveRotationChip`** *(conditional)*: Pill indicator when any `ip_rotation` is non-terminal (`Rotation #14 · exit-us-03 · Verifying`), linking to `/ip-lifecycle?tab=rotations`.
       - **`SSEHealthPill`**: `Live · 15s` (`#34D399` `6px` dot), `Reconnecting…` (`#FBBF24`), or `Polling Fallback` (`#A0A4B8` + `Reconnect` button).
       - **Notifications Circular Trigger (`40×40px`, `9999px`, `overflow: visible` / `clipsContent: false` in FigCraft):** Bell icon + unclipped numeric unread badge (`active_alerts_count`, e.g., `2` in `#F87171` on `#311B22` when `> 0`) anchored cleanly at the top-right corner without clipping (all badge-bearing icon wrappers enforce `overflow: visible` / `clipsContent: false`), toggling **`NotificationsCenter`** (`Component 17`: floating `380–420px` popover on desktop/tablet; bottom sheet/drawer on mobile).
       - **Admin Profile Chip (`40px` height, `9999px`):** Avatar badge + `ops-admin` + `2FA On/Off` status dot opening menu (`Account Security`, `Admin Accounts`, `Sign Out`).
- **FigCraft Component Set Axes:** `Viewport=[Desktop, Tablet, Mobile]`, `SSEState=[Live, Reconnecting, Polling]`, `HasAlerts=[False, True]`, `ActiveRotation=[None, InProgress]`.

---

### Component 2: `Button` (Including Strict Centering & `Btn/Close` Rules)

- **Anatomy & Strict Centering Contract:** `<button type="button|submit">` with `display: inline-flex; align-items: center; justify-content: center; text-align: center; gap: 8px; border-radius: 9999px; white-space: nowrap; touch-action: manipulation; cursor: pointer`.
  - **Label Centering Invariant:** All pill button labels (e.g., `Btn/Probe Chain` `"Probe Selected"` across Desktop, Tablet `1024×768`, and Mobile) MUST use symmetric horizontal padding and centered flexbox alignment (`justify-content: center`)—never asymmetric fixed `x`-offsets that drift text to the right.
  - **`Btn/Close` (`IconOnly sm`, `32×32px` circular close button):** Used on `S06b · Create Chain`, `ConfirmDialog`, `SlideOverInspector`, and `NotificationsCenter`. Uses `display: grid; place-items: center` so the `16×16px` `Icon/Close` child sits strictly centered at **`(8, 8)`** inside the `32×32px` frame.
- **Variants:**
  - `Primary`: Fill `--accent-cta-gradient` (`#5B40DF → #6D4FF2`), hover `--accent-cta-gradient-hover` (`#6448EC → #7355F5`), text `#FFFFFF` (`>= 4.83:1`–`6.47:1` WCAG AA across all stops), `--shadow-glow-cta`.
  - `Secondary`: Fill `--bg-elevated` (`#171721`), hover `#1F1F2D`, border `1px solid var(--border-control)` (`#626780`, `3.19:1`), text `#F8FAFC`.
  - `Ghost`: Fill `transparent`, hover `rgba(123, 97, 255, 0.14)`, text `--text-secondary` (hover `--text-primary`).
  - `Danger`: Fill `--danger-action` (`#B91C1C`), hover `#991B1B`, text `#FFFFFF` (`6.47:1` / `8.31:1`) for destructive confirmation modals & Rollback actions; outline-danger variant uses `#311B22` + `1px solid #F87171` + `#F87171` text (`5.79:1`).
  - `IconOnly`: Circular `40×40px` (`md`) or `32×32px` (`sm`) desktop (`9999px` radius), expanded `>= 44×44px` hit target on `<768px` / `pointer: coarse`. **Mandatory `aria-label`**.
- **Sizes:** `sm` (`32px` height, `0 12px` padding, `12px` `500`), `md` (`40px` height, `0 18px` padding, `13px` `500`).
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

- **FigCraft Component Set Axes:** `Category=[Node, Sync, Subscription, Alert, Rotation, Core]`, `Tone=[Ok, Warn, Crit, Info, Violet, Teal, Orchid, Muted]`.

---

### Component 4: `DataTable`

- **Backend Grounding:** Supports both **full-list client-sliced endpoints** (`/nodes`, `/users`, `/subscriptions`, `/gateways`, `/chains`, `/providers`, `/admins`, `/auth/sessions`, `/alerts/rules`, `/alerts/mutes`) and **server-capped / `limit+1` offset endpoints** (`/alerts/events`, `/ip/checks`, `/ip/rotations`, `/audit`).
- **Anatomy (Calm Flat Readability Inside Bento Container):**
  - Container: `--bg-surface` (`#111118` flat — zero busy background gradient behind tabular data!), `1px solid rgba(255,255,255,0.08)`, `16px` radius (`radius/lg`).
  - Filter / Toolbar Strip (`48px` min-height, `16px` padding): pill search input (`9999px` or `12px`), status/category pill filters, **`Filters (N)`** trigger (`Button/Primary` `--accent-cta-gradient` when `N > 0`, `Button/Secondary` when `0`), bulk/refresh actions.
  - Header (`40px` height, `--bg-elevated` `#171721`, `11px` `Header/11` `#A0A4B8`): sortable `<th>` buttons with `aria-sort="ascending|descending|none"`.
  - Rows (`40px` standard / `36px` dense, `1px solid rgba(255,255,255,0.06)` divider; hover `#171721` with rounded inner highlight; compact bento card lists such as *Live Fleet* and *Recent Alert Transitions* render as `12px`-rounded `#171721` pill rows with `8px` vertical spacing): numeric & monospace cells apply `.mono` (`JetBrains Mono`, `tabular-nums`, right-aligned for numbers).
  - **`TwoLineEntityCell` & Inline Health/Load Meter (*Modern CRM* Pattern):** Primary entity column renders a crisp two-line stack (`Line 1`: entity name in `Table/13 Medium` `#F8FAFC`, e.g., `edge-eu-01`, `laptop-main`, `xray_down`; `Line 2`: monospace RFC 5737 IP / `wg0` address / UUID / timestamp in `Mono/12` `#A0A4B8`, e.g., `192.0.2.10 · wg0 10.250.0.10`), optionally paired in the telemetry/status column with a compact inline `4px`-tall pill meter (`#0D0D14` track, `#8B6EFF` / `#4FD1C5` / `#FBBF24` / `#F87171` fill + `Mono/12` `tabular-nums` value).
  - **Overlay States:** `loading` (6 shimmer rows), `empty` (`32px` padding + domain icon + clear explanation + primary CTA; distinct from `"No matching results"`), `error` (`InlineAlertBanner` + `Retry`).
  - **Pagination / Window Footer (`44px` height):** Client-side (`Showing 1–25 of 64`), Capped-window (`Showing up to 100 most recent records (server limit)`), and `limit+1` offset (`/audit` requesting `limit + 1`).
- **FigCraft Component Set Axes:** `Style=[DenseTable, BentoPillList]`, `CellMode=[SingleLine, TwoLineEntity, InlineMeter]`, `State=[Populated, Loading, Empty, FilteredEmpty, Error]`, `PaginationMode=[Client, WindowCap, LimitPlusOne]`.

---

### Component 5: `FormField` / `TextInput` / `Select` / `SecretInput`

- **Anatomy (`FormField` wrapper):**
  - `<label htmlFor={id}>` (`13px` `500` `#F8FAFC`) + required `*` (`#F87171`) or `Optional` tag (`12px` `#8B8FA3`).
  - Control slot (`40px` height desktop, `44px` on `<768px` / coarse pointer, `--bg-input` `#0D0D14`, `1px solid #626780` `>=3:1`, `12px` radius `radius/md`).
  - Helper text slot (`12px` `#A0A4B8`) + inline error slot (`12px` `#F87171` + `Icon/StatusCrit`, `aria-describedby` + `aria-invalid="true"`).
- **Control Variants:** `TextInput` (`spellCheck={false}`, never block `onPaste`), `Select` (explicit `#0D0D14` bg + `#F8FAFC` text), `SecretInput` (`type="password"` + `Icon/EyeOpen`/`EyeOff` + `Icon/Copy`).
- **FigCraft Component Set Axes:** `Control=[TextInput, Select, SecretInput, Textarea]`, `State=[Default, Focus, Filled, Error, Disabled, ReadOnly]`.

---

### Component 6: `CodeDiffWorkbench`

- **Backend Grounding:** `GET /api/v1/nodes/{id}/config` (`NodeConfigSnapshot`), `POST .../config/preview`, `POST .../config/validate`, `PUT .../config`, `POST .../config/reset`.
- **Anatomy (Calm Flat Monospace Surface Inside `16px` Bento Frame):**
  1. **Workbench Header Bar (`48px`, `--bg-elevated` `#171721`):** Mode pill selector (`managed | template | raw`), Format pill (`JSON` / `HAProxy`), `StatusBadge` (`In Sync` / `Drifted` / `Apply Error`), truncated SHA hashes (`Rendered: a91f0c4e` vs `Deployed: a91f0c4e`), plus **Reveal Secrets**, **Copy**, **Validate (Dry-Run)**, and **Reset**.
  2. **Secret-Reveal Gate Banner *(when `secrets_masked === false`)*:** Amber strip (`#2D2514` / `#FBBF24`) warning that plaintext secrets are exposed in memory.
  3. **Body Views (Flat `#0D0D14` Monospace Well, `12px` Radius — Zero Gradients, WCAG-Verified Syntax Highlighting):**
     - **Syntax Highlighting Tokens (All `>= 6.22:1` even on diff-tinted lines):** `--syntax-key` (`#A5B4FC` soft indigo-lavender for JSON keys & HAProxy directives), `--syntax-string` (`#6EE7B7` mint emerald for string literals & endpoints), `--syntax-number` (`#FCD34D` warm gold for numbers, booleans & ports), and `--syntax-punct` (`#94A3B8` cool slate for braces, colons, commas & comments).
     - **Side-by-Side Diff (`Rendered / Candidate` vs `Live Deployed :9223`):** Synchronized scroll, `40px` line-number gutter (`#8B8FA3` `Mono/12`), `--diff-add-bg` (`rgba(52,211,153,0.12)` + `2px solid #34D399` gutter) / `--diff-del-bg` (`rgba(248,113,113,0.12)` + `2px solid #F87171` gutter), and highlighted `[REDACTED]` pills (`#FBBF24` on `#272038` = `9.32:1`), keeping diff lines completely readable.
     - **Editable Pane (`template` / `raw`):** Live byte counter against `256 KiB` / `1 MiB` backend limits (`413` guard).
  4. **Action Footer:** **Preview**, **Validate (`dry_run_agent`)**, **Save Only**, **Save & Apply to Node** (`Primary` violet-gradient pill CTA).
- **FigCraft Component Set Axes:** `ViewMode=[SideBySideDiff, EditorPreview]`, `Format=[XrayJSON, HAProxy]`, `SyncState=[InSync, Drifted, ApplyError]`, `Secrets=[Masked, Revealed]`.

---

### Component 7: `TransitPatchbay` (`WrappingPatchbay` & `ProbeRow`)

- **Backend Grounding:** `ChainDTO` (`1..16` hops), `core.ResolveChainGraph` (`TerminatingHopIdx`, HAProxy placement), and `ChainProbeResult` (`POST /api/v1/chains/{id}/probe`). Used in read-only topology inspection on `S06 · Chains`, live animated hop reorder & transit preview, and live composition preview on `S06b · Create Chain`.
- **Anatomy (Calm Flat Engineering Surface + Uniform Borders + Role Header Tags + Smooth Cubic Bezier Connectors):**
  - **Container Bay (`16px` radius):** Flat `#0D0D14` calm engineering well (`1px solid rgba(255,255,255,0.08)`) with a concise **1-line legend in the Patchbay header**: `Entry Relay → Client Termination (Traffic Accounting) → Egress` — **zero gradient background fills** on container, cards, or hop capsules.
  - **Entry Terminator:** `[Clients :8443]` flat `#13131D` pill (`1px solid rgba(255,255,255,0.08)`) entering Hop `0` via directional arrowhead (`▸`).
  - **Hop Capsule (`184px × 72px`, `12px` radius — Uniform Borders Across ALL Hops):**
    - **ALL hop capsules** share calm flat `#13131D` surfaces and **uniform `1px` structural borders** (`#FFFFFF14` / `rgba(255,255,255,0.08)` resting; `#FFFFFF24` / `rgba(255,255,255,0.14)` hover/selected) — **no lone colored perimeter outline** around a single hop capsule.
    - **Explicit Top-Header Role Tags:** Each capsule renders a crisp top-header role tag:
      - **`Entry Relay`** (upstream `haproxy` / entry relay hops, `Icon/CoreHaproxy` in `#D67BE8`)
      - **`Client Termination · Billing`** (the single `TerminatingHopIdx` Xray accounting boundary: displays a small `#4FD1C5` dot and/or subtle `2px` `#4FD1C5` top accent strip inside the uniform `1px` border, paired with `Icon/CoreXray` `#4FD1C5`)
      - **`Egress`** (final/exit hop or external gateway, `Icon/GatewayHex` `#A0A4B8`).
  - **Continuous Directional Bus & Smooth Curved Cubic Bezier Connectors (`WrappingPatchbay`, `76px` min span):**
    - Continuous `1.5px` SVG bus line (`#9D86FF` active / `#626780` inactive) runs **behind** the centered opaque ping pill (`#0D0D14` / `#13131D` solid opaque fill + `1px` border: `wg0 · 4 ms ✓`, `auto · 19 ms ✓`, `Skipped`, or `Timeout ✗`) and terminates in an explicit directional arrowhead (`▸` horizontal / `▾` vertical) entering every next hop and the egress terminator.
    - **`WrappingPatchbay` (`2-Lane Tablet Wrap` `768px–1279px` & multi-row Desktop wrap):** Replaces sharp 90° orthogonal elbows (`WrapElbow_shaft`) with **smooth curved cubic Bezier connectors** (`M x1,y1 C cx1,y1 cx2,y2 x2,y2` S-curves with soft `24px–32px` curvature) linking the exit socket of row 1's last hop seamlessly into the entry socket of row 2's first hop, passing behind centered opaque ping pills and terminating in a directional arrowhead (`▸`).
    - **`Mobile` (`< 768px`):** Vertical top-to-bottom stepped pipeline with continuous vertical `1.5px` bus stems passing **behind** opaque ping pills and ending in downward arrowheads (`▾`) entering every next hop.
  - **Animated Hop Reorder & Live Transit Motion States:**
    - *Drag-Reorder Ghost Card:* Elevated `#171721` hop capsule (`opacity: 0.92`, `scale(1.02)`, `1px solid #9D86FF`, `--shadow-overlay`, `--motion-drag-lift`) paired with accessible `Move Up`/`Move Down` buttons.
    - *Destination Drop Slot Highlight:* Target bay slot renders `1.5px dashed #9D86FF` over `--accent-tint` (`rgba(123, 97, 255, 0.14)`), previewing updated `Hop N` index and `TerminatingHopIdx` validation live.
    - *Smooth Bezier Curve Reflow & Live Transit Pulse:* Cubic Bezier connectors interpolate smoothly (`--motion-bezier-reflow: 240ms cubic-bezier(0.22, 1, 0.36, 1)`); live probe/transit states animate a `6px` glowing `#4FD1C5`/`#9D86FF` packet pulse along each Bezier path (`--motion-transit-pulse: 1400ms linear infinite`, `220ms` hop stagger) — strictly disabled under `@media (prefers-reduced-motion: reduce)`.
  - **`ProbeRow` (Stepwise Hop Probe Result Row — Zero Latency Progress Bar):**
    - Each `ProbeRow` inside `S06` renders `Step`, `From → To`, `Transit Family`, `Target`, right-aligned millisecond RTT (`42 ms`, `8 ms`, `19 ms` in `Mono/12` `tabular-nums`), and triple-encoded `StatusBadge` (`OK` / `Skipped` / `Failed`). **No inline latency progress bar** is rendered beneath millisecond numbers.
  - **Egress Terminator:** Flat `#13131D` capsule with `Egress` header tag (`direct` · `gateway (<name>)` + `egress_ip` · `blackhole`).
- **FigCraft Component Set Axes:** `Orientation=[HorizontalDesktop, TwoLaneTabletWrapBezier, VerticalMobile]`, `HopRole=[EntryRelay, ClientTerminationBilling, Egress]`, `ProbeState=[Unprobed, Pass, Skipped, Failed]`, `MotionState=[Static, DragReorderGhost, LiveTransitPulse]`.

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

### Component 9: `SlideOverInspector` & `ConfirmDialog`

- **`SlideOverInspector`:** `480px` standard (including Subscription Delivery Drawer) / `560px` wide (side-by-side config diff) (`16px` top-left/bottom-left radius, `--bg-elevated` `#171721`, `1px solid rgba(255,255,255,0.14)`, `--shadow-overlay`, backdrop `rgba(4,4,8,0.72)`), `100vw` full sheet on mobile, focus trap + `Escape` + dirty guard.
- **`ConfirmDialog` (`role="alertdialog"`):** Max `460px`, `20px` radius (`radius/xl`), `--bg-elevated`, covering Standard Destructive Confirm, `409` Dependency Block (linking to blocking chains), and Step-Up Security (`current_password` + `totp_code`).
- **FigCraft Component Set Axes:** `Component=[SlideOver480, SlideOver560, ConfirmStandard, Confirm409Block, ConfirmStepUp]`.

---

### Component 10: `ToastNotification` & `InlineAlertBanner`

- **`ToastNotification`:** Fixed bottom-right stack (`24px` offset; top-center on mobile), `360px` width, `16px` radius, `--bg-elevated`, `1px solid rgba(255,255,255,0.14)`, `3px` left semantic bar; auto-dismisses `success`/`info` (`5000ms`), **persists `error`/`critical` until dismissed**.
- **`InlineAlertBanner`:** `12px` radius, semantic tint + `1px` border, rendering backend `ErrorEnvelope` (`code` pill + verbatim `error`), `429 Retry-After` countdown, `502` `last_error` + **Retry**/**Mute**, and `503 auth_busy` recovery.
- **FigCraft Component Set Axes:** `Kind=[Toast, InlineBanner]`, `Severity=[Success, Info, Warning, Error]`, `Action=[None, Retry, Countdown429]`.

---

### Component 11: `MetricAreaChart`, `SegmentedQuotaBar`, `ProportionalBar` & `RingGauge`

Validated against `ui-ux-pro-max` `--domain chart` (`Trend Over Time`, `Part-to-Whole`, `Performance vs Target`) and our Finity, Monty, and Modern CRM visual benchmarks:

- **`MetricAreaChart` (`S03` Overview & `S05?tab=overview`):**
  - Backend source: `GET /api/v1/metrics/timeseries?node_id={id}&range=1h|6h|24h|7d` (60 / 72 / 96 / 168 points).
  - Pure inline SVG (`200px`–`240px` height) inside a `20px`-rounded bento card (`#111118`) with optional top-right `BentoDrillButton` (`↗`):
    - **Metric Pill-Tab Switcher (*Monty* Pattern):** Horizontal pill strip (`CPU % | Net Throughput | Active Users | RAM`) inside the chart header; switching tabs updates the active series and synchronizes the `IN CHART` highlight on `S03`'s `KPICard` strip.
    - **Dual-Series Paths & Diagonal Hatch Band (CVD-Safe):** Primary series (`CPU %` or `Net RX`) uses smooth cubic curve (`2px` solid `#8B6EFF`, `5.17:1` on `#111118`) with vertical area gradient (`rgba(139,110,255,0.32) → rgba(139,110,255,0)`). Secondary series (`Memory %` or `Net TX`) uses `2px` **dashed (`4 3`)** `#4FD1C5` (`10.08:1` on `#111118`) with vertical area gradient (`rgba(79,209,197,0.26) → rgba(79,209,197,0)`). Active time-slices or baseline-divergence windows overlay a subtle **`45°` diagonal SVG `<pattern>` hatch** (`--hatch-pattern-violet` / `--hatch-pattern-teal`) so active vs. baseline spans remain distinguishable without color alone.
    - **Horizontal Baseline Markers (*Monty* Pattern):** `1px` dashed reference lines (`rgba(160,164,184,0.35)`) marking trailing baseline averages (e.g., `24h Baseline · 52.1 Mbps`) with crisp `Mono/12` right/left axis tags (`#A0A4B8`).
    - **Interactive Point & Comparison Tooltip (*Monty* + *Modern CRM* Pattern):** Glowing active point ring (`#9D86FF` + `#07070A` core) + vertical dashed guide + floating `#171721` comparison tooltip (`12px` radius, `1px` violet rim, `--shadow-overlay`) displaying timestamp (`17:45 UTC`), `Current` vs. `Baseline` values (`tabular-nums`), and an explicit semantic delta pill (`↑ +24.0% vs baseline` in `#34D399` on `#102C26` or `↓ -4.8%` in `#F87171` on `#311B22`) on hover or keyboard scrub (`Left/Right Arrow`).
    - **Accessible Controls & Fallback:** Pill range switcher (`1h` | `6h` | `24h` | `7d`), clickable legend toggles, `xray_up` status strip along the bottom axis, and a concise `aria-label` summary + expandable raw data table fallback (`data-table` rule).
- **`SegmentedQuotaBar` (Finity Capacity / Limit Meter):**
  - Renders `10`–`12` discrete `9999px`-rounded pill segments (`6px` height, `4px` gap) filled proportionally against `#171721` unfilled slots: `< 75%` `#8B6EFF → #4FD1C5` / `#8B6EFF`, `75–94%` `#FBBF24`, `>= 95%` or `limited` `#F87171`, paired with explicit `Mono/12` text (`42.8 GiB / 100 GiB · Resets monthly` or `Unlimited`) — never color-only.
- **`ProportionalBar` (*Modern CRM* Distribution Strip):**
  - Labeled horizontal pill-track distribution bar (`8px` track height, `9999px` radius, `#0D0D14` recessed well) inside bento cards showing category share (e.g., `Xray · 3 nodes · 75%` in `#8B6EFF`, `HAProxy · 1 node · 25%` in `#4FD1C5`, or `Active 91% / Limited 6% / Expired 3%`) with left icon/label (`Table/13` `#F8FAFC`) and right-aligned `Mono/12` `tabular-nums` percentage (`#A0A4B8`).
- **`RingGauge` (`S03` Fleet Core/Status Split & `S10` Quota Breakdown):**
  - Clean SVG donut/ring (`<= 5` categories max per `ui-ux-pro-max` `no-pie-overuse` rule) using `#8B6EFF` (`Xray`), `#4FD1C5` (`HAProxy`), `#D67BE8` (`Gateways`), `#34D399` (`Healthy`), and `#A0A4B8` (`Disabled`), with centered split-weight numeral (`4` `Nodes` or `12` `Chains`), direct `%`/count legend beside the ring, and keyboard-focusable segment values.
- **FigCraft Component Set Axes:** `ChartKind=[AreaTabbedHatched, AreaSingleSeries, SegmentedBar, ProportionalBar, RingGauge]`, `QuotaState=[Normal, NearLimit, Exceeded, Unlimited]`.

---

### Component 12: `SubscriptionDeliveryCard` (`480px` Subscription Delivery Drawer)

- **Backend Grounding:** `GET /api/v1/subscriptions/{id}/subscription` (`SubscriptionPreviewDTO`: `sub_url`, `formats: {vless, singbox, clash, html, json}`, `qr_svg`), `POST /api/v1/subscriptions/{id}/rotate-token`, and public `sub_listen` `?format=xray|xray-json`. Opened in a `480px` right `SlideOverInspector` from `Delivery / QR` inside expanded User rows (`S08`/`S10`) or `/subscriptions`.
- **Anatomy (Modeled on Finity's Hero Card with Verified WCAG Contrast):**
  1. **Hero Card Shell (`20px` radius `radius/xl`):** Uses `--bg-hero-gradient` (`rgba(123,97,255,0.18)` → `#111118` → `rgba(79,209,197,0.10)`) + `1px` `--border-hero-gradient` rim + subtle decorative SVG wave curve (`stroke: #9D86FF`, `opacity: 0.35`, `aria-hidden="true"`).
  2. **Header & Split-Weight Quota Readout:** Subscription name (`laptop-main`), `StatusBadge` (`Active`), split-weight usage readout (`42``.8` `GiB / 100 GiB`), `SegmentedQuotaBar`, and `Rotate Token` pill button (`ConfirmDialog`).
  3. **URL & White-Backed QR Frame:** Copyable `sub_url` (`https://sub.example.com/sub/…` in flat `#0D0D14` `12px` well) + `160×160px` `qr_svg` inside an explicit `#FFFFFF` card (`8px` quiet-zone padding for reliable dark-room camera scanning).
  4. **Format Pill Tabs & Payload Preview:** `VLESS` | `sing-box` | `Clash` | `HTML` | `JSON` pill tabs + explicit `?format=xray` / `?format=xray-json` direct-link note & copy pills + flat `#0D0D14` `Mono/12` code preview box (or `<iframe sandbox="">` for `HTML`).
  5. **Inactive State (`409 subscription_inactive`):** Replaces preview area with a clear status card (`Disabled` / `Expired` / `Limited`) and quick **Enable / Reset Traffic** action.
- **FigCraft Component Set Axes:** `State=[ActivePreview, Inactive409, SingBox422Warning]`, `SelectedFormat=[VLESS, sing-box, Clash, HTML, JSON]`.

---

### Component 13: `KPICard` (Default Bento vs. `IN CHART` Active Gradient Variant)

- **Backend Grounding:** `MetricsSummaryResponse` (`GET /api/v1/metrics/summary`), `NodeDTO[]` (`GET /api/v1/nodes`), `MetricsTimeseriesResponse` (`GET /api/v1/metrics/timeseries`), and `AlertEventDTO[]` (`GET /api/v1/alerts/events?state=firing`).
- **Anatomy (*Monty* + *Finity* Synthesis, `16px` radius `radius/lg`, `16px`–`20px` padding):**
  1. **Header Row:** Metric title (`Table/13 Medium`, `#A0A4B8` on Default / `#EDE9FE` on `IN CHART`), optional **`IN CHART`** pill badge (`#18123A`, `1px solid rgba(255,255,255,0.22)`, `#FFFFFF` `Header/11` `17.70:1`) when bound to `MetricAreaChart`, and top-right **`BentoDrillButton` (`↗`)** navigating to the metric's detail screen.
  2. **Expressive Split-Weight Headline + Delta Pill:** Primary integer in `KPI / 32` (`700`, `#F8FAFC` / `#FFFFFF`) paired inline with muted unit/denominator (`18px` `500`, `#8B8FA3` on Default / `#EDE9FE` on `IN CHART`, e.g., `64``.6 Mbps` or `62` `/ 68`) + semantic delta pill (`↑ +14.2%` `#34D399` on `#102C26`, or `↓ -2.1%` `#F87171` on `#311B22` — always enclosed in its high-contrast semantic tint pill so contrast holds across gradient stops).
  3. **2–3 Row Comparison Breakdown:** Subtle `1px` top divider (`rgba(255,255,255,0.10)`), followed by `2`–`3` compact rows (`Meta/12` label on left, `Mono/12` `tabular-nums` right-aligned value — e.g., `15m avg / 1h avg / 24h avg` or `Up / Degraded / Unreachable`).
- **States & Variants:**
  - `Default`: `--bg-surface` (`#111118`), `1px solid var(--border-hairline)`, interactive hover border `rgba(157,134,255,0.35)`.
  - `InChartActive`: `--bg-kpi-active-gradient` (`#4730B8 → #5B40DF`, `6.47:1–8.81:1` `#FFFFFF` and `5.45:1–7.42:1` `#EDE9FE`), `1px solid rgba(255,255,255,0.22)` rim, `--shadow-glow-cta`, and `IN CHART` pill badge.
  - Clicking the card body (separate from the `↗` drill-down button) switches the active `MetricAreaChart` metric tab.
- **FigCraft Component Set Axes:** `State=[Default, InChartActive]`, `Delta=[Positive, Negative, Neutral]`, `Breakdown=[TwoRow, ThreeRow]`.

---

### Component 14: `BentoDrillButton`, `InsetMiniTile` & `SubHeaderStrip`

- **`BentoDrillButton` (`↗` Top-Right Bento Action — *Modern CRM* Pattern):**
  - `32×32px` circular button (`9999px`, `--bg-elevated` `#171721` or `rgba(24, 18, 58, 0.72)` inside `IN CHART` gradient cards), `1px solid rgba(255,255,255,0.12)` rim, `Icon/ArrowUpRight` (`16×16`, `#F8FAFC`), hover `#222232` + `1px solid #9D86FF`.
  - On `<768px` or `pointer: coarse`, expands via transparent `44×44px` hit-area wrapper (`::after`) without bloating visual card chrome. **Mandatory `aria-label`** naming destination (e.g., `"Open Nodes inventory"`, `"Open Firing Alerts"`).
- **`InsetMiniTile` (*Modern CRM* Nested Summary Tile):**
  - Recessed `#0D0D14` container (`12px` radius `radius/md`, `1px solid rgba(255,255,255,0.06)`, `10px 12px` padding) nested inside bento cards to present paired counts/KPIs cleanly (e.g., `1 Critical · xray_down` | `1 Warning · cpu_high`, `In Sync: 3` | `Drifted: 1`, `CPU: 26.4%` | `RAM: 1.4 GiB`).
- **`SubHeaderStrip` & `InfraSubContext` (*Monty* + *Modern CRM* Header Pattern — Strict Non-Overlapping Geometry):**
  - Sits `>= 16px` below `TopPillNavBar` (`60px` height) with strict vertical flex stacking (`flex-direction: column; gap: 12px`) so **no child layer ever overlaps or uses negative `y` offsets**:
    1. **Row 1 (Context & Sub-Navigation Row):** Left-aligned Breadcrumb trail (`Meta/12` `#A0A4B8`, e.g., `Infrastructure > Nodes / core-de-02 / Core Config`) separated by `>= 16px` minimum horizontal gap (`justify-content: space-between; align-items: center`) from optional **`InfraSubContext`** sub-navigation pills (`Nodes | Gateways | Providers`, `32px` height pill track, `#0E0E15`). On Tablet/Mobile, `InfraSubContext` wraps cleanly onto its own dedicated `8px`-gapped row above `H1`.
    2. **Row 2 (Title & Action Row):** Left: `Display/24` **`Space Grotesk`** `H1` page title (`#F8FAFC`) + live freshness caption (`Updated 17:54:15 UTC · SSE Live 15s` in `Mono/12` `#8B8FA3`). Right (`8px` pill cluster): **`Filters (N)`** button (`--accent-cta-gradient` `#5B40DF → #6D4FF2` when `N > 0`, `Secondary` when `0`), time-window pill chips (`1h | 6h | 24h | 7d`), and primary screen CTA (`+ Add Node`, `+ New Subscription`, etc.).
- **FigCraft Component Set Axes:** `Element=[BentoDrillButton, InsetMiniTile, SubHeaderStrip]`, `Viewport=[Desktop, Tablet, Mobile]`, `FilterCount=[Zero, Active]`.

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
- **Anatomy (4 Unified Direction D Configuration Cards — `#111118` bento shell, `16px` radius, `1px solid rgba(255,255,255,0.08)`, `#0D0D14` `12px` input wells):**
  1. **`VLESS`** (`Confirmed Node Ingress` emerald/teal pill badge `#34D399` on `#102C26`):
     - Fields: Transport selector (`xhttp` | `vision` | `ws` | `grpc` | `httpupgrade`), REALITY mode (`self_steal` | `external`), `reality_sni`, X25519 keygen trigger (`POST /api/v1/nodes/reality-keygen`), `reality_short_id` (`Mono/13`).
  2. **`Shadowsocks (SS)`** (`Gateway / Raw Ingress` orchid/amber pill badge `#D67BE8` on `#2B1B36`):
     - Fields: Cipher (`2022-blake3-aes-256-gcm` | `chacha20-ietf-poly1305`), Port (`1..65535`), Password / PSK (`SecretInput`), UDP Relay toggle.
  3. **`VMess`** (`Gateway / Raw Ingress` orchid/amber pill badge `#D67BE8` on `#2B1B36`):
     - Fields: UUID (`Mono/13`), Security (`auto` | `aes-128-gcm`), Transport (`ws` | `grpc` | `tcp`), TLS toggle & SNI.
  4. **`Trojan`** (`Gateway / Raw Ingress` orchid/amber pill badge `#D67BE8` on `#2B1B36`):
     - Fields: Password (`SecretInput`), TLS / SNI, ALPN (`h2, http/1.1`), Fallback / Transport selector.
- **FigCraft Component Set Axes:** `Protocol=[VLESS, Shadowsocks (SS), VMess, Trojan]`, `SupportScope=[ConfirmedNodeIngress, GatewayOrRawIngress]`.

---

### Component 17: `NotificationsCenter` (Popover & Mobile Bottom Sheet/Drawer)

- **Backend Grounding:** `GET /api/v1/alerts/events?state=firing&limit=50`, SSE `alert_transition` (`SSEAlertTransitionEvent`), `POST /api/v1/alerts/mutes`, `GET /api/v1/ip/rotations?limit=20`, and SSE `node_status` (`SSENodeStatusEvent`).
- **Trigger & Surface Geometry:**
  - Triggered by the `TopPillNavBar` **Notifications** Bell button (`40×40px`, `overflow: visible`, unclipped `2` unread badge).
  - **Desktop (`1440×900`) & Tablet (`1024×768`):** Floating popover (`380px–420px` width, `max-height: 560px`, `16px` radius `radius/lg`, `--bg-elevated` `#171721`, `1px solid rgba(255,255,255,0.14)` rim, `--shadow-overlay`) anchored below the Bell button.
  - **Mobile (`390×844`):** Bottom sheet / drawer (`100vw`, `16px` top-left/top-right radius, drag handle, `overscroll-behavior: contain`, `>= 44×44px` touch targets).
- **Anatomy:**
  1. **Header (`16px` padding):** Title `Notifications` (`Space Grotesk` / `Heading/16` `#F8FAFC`) + **`2 Active`** count pill (`#F87171` on `#311B22`) + **`SSE Live`** status pill (`#34D399` dot) + strictly centered `32×32px` `Btn/Close` (`16×16` `Icon/Close` at `(8, 8)`) + segmented filter tabs (`All` | `Firing` | `System`).
  2. **Scrollable Feed (`#0D0D14` / `#111118` `12px`-radius cards, `8px` gap):**
     - *Firing Alert Card (`alert_events` / `alert_transition`):* Triple-encoded severity `StatusBadge` (`Critical` / `Warning`), rule name (`node_unreachable` / `ip_probe_failed`), node name + RFC 5737 IP (`exit-us-03 · 203.0.113.77` in `Mono/12`), relative timestamp (`2m ago`), and inline quick actions: **`Mute 1h`** (`POST /api/v1/alerts/mutes`) + **`Inspect`** (`/nodes/:id` or `/alerts`).
     - *System Activity Card (`ip_rotations` / `node_status`):* Active/completed rotation (`Rotation #14 · exit-us-03 · Verifying · 203.0.113.77 → 203.0.113.105`) or node config sync (`edge-fra-01 · Config applied · 4m ago`) with `Inspect` link (`/ip-lifecycle?tab=rotations` or `/nodes/:id?tab=config`).
  3. **Empty State:** Emerald checkmark glyph (`Icon/StatusOk`) + **`All clear · No active alerts`** (centered `#111118` well).
  4. **Footer (`1px` top hairline divider):** **`View all in Alerts ↗`** (links to `S11` `/alerts?tab=events&state=firing`) + **`Notification Settings`** (links to `S17?tab=telegram`).
- **FigCraft Component Set Axes:** `Viewport=[DesktopPopover, MobileDrawer]`, `FilterTab=[All, Firing, System]`, `State=[Populated, EmptyAllClear]`.
