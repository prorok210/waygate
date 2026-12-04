# 06 · Art Direction & Visual Direction Specification

**Product Mode:** `Operate` (Dark ops console for a VPN control plane; operator triage, scanability, and state clarity over decoration)  
**Ground Truth:** Go backend contracts (`internal/server/`, `internal/metrics/`, `internal/sub/`), `docs/openapi.yaml`, and legacy `web/` feature parity requirements.  
**Accessibility Standard:** WCAG 2.1 Level AA (`>= 4.5:1` normal text, `>= 3.0:1` UI/graphics) across all surfaces, gradient stops, and focus states.  
**Synthetic Data & Localization Policy:** All specimen IPs, domains, and identifiers follow RFC 5737 (`192.0.2.0/24`, `198.51.100.0/24`, `203.0.113.0/24`), RFC 3849 (`2001:db8::/32`), ULA (`fd00:db8::/48`), RFC 1918 (`10.250.0.0/24`), and `example.com`. UI copy supports **EN and RU** via `I18nProvider` (examples below shown in English).

---

## 1. Design Tension & Domain Character

### 1.1 What Makes `waygate` Unique
`waygate` is not a general-purpose cloud SaaS dashboard or a consumer VPN marketing portal. It is a **self-contained, single-binary VPN cluster control plane** (`waygated`) paired with privileged mTLS host agents (`waygate-agent`, default `127.0.0.1:9223`, configurable over WireGuard, loopback, or public IP/DNS with strict mTLS SAN verification) with SQLite (WAL) persistence and zero server-side runtime dependencies (no Node.js, Docker, PostgreSQL, or Redis).

Every visual choice must serve the actual mechanics operators inspect and mutate:
- **Multi-core & Multi-hop Routing (`1..16` hops):** Operators compose ordered chains across `xray` (VLESS+REALITY/XHTTP/Vision/WS/gRPC/HTTPUpgrade client termination + `dialerProxy` transit) and `haproxy` (TCP/SNI passthrough relays) terminating in `direct`, `gateway` (VLESS/VMess/Trojan/SS/SOCKS/HTTP/WireGuard), or `blackhole` egress, and verify them with **stepwise hop-by-hop probes** (`POST /api/v1/chains/{id}/probe`).
- **Truthful 15s SSE Telemetry:** Live updates arrive over `GET /api/v1/events/stream` on a `15s` collector tick (`metric_tick`), on discrete control actions (`node_status`), and on threshold crossings (`alert_transition`) — with no WebSocket log tail or streaming terminal.
- **Cryptographic & Secret-Sensitive Surfaces:** X25519 REALITY keypairs, AES-256-GCM encrypted node/gateway/provider secrets (`[REDACTED]` unless `reveal_secrets=true`), mTLS certificate expiry countdowns, and TOTP 2FA / step-up password resets.
- **Raw Config Diffs & Dry-Run Validation:** Operators inspect and edit `managed`, `template`, and `raw` configs (JSON for Xray, HAProxy config text for HAProxy) and compare `rendered_hash` vs `deployed_hash` against live agent state.
- **Fail-Closed Staged IP Rotation:** A 5-step audited state machine (`planned → gated → cutting_over → verifying → completed` with explicit `rollback` transitions from `gated`/`cutting_over`/`verifying`/`failed`) where partial failure can drop user traffic if state and recovery paths are ambiguous.
- **Isolated Listener Boundary:** The Admin UI (`admin_listen`, default `127.0.0.1:8090`, distinct from `sub_listen`) is strictly separated from the public Subscription Listener (`sub_listen`, default `127.0.0.1:8091`, serving `vless`, `singbox`, `clash`, `xray`, `html`, `json`). The admin console therefore optimizes exclusively for **authenticated operators** (single flat admin role), while public client aesthetics remain scoped to `SubscriptionPageSettingsDTO`.

### 1.2 Core Design Tensions
1. **Extreme Identifier Density vs. Visual Calm:** Screens routinely display IPv4/IPv6/wg0 addresses, ports, UUIDs, SHA hashes, RTT latencies, byte quotas, and cron-like reset windows side by side. Without disciplined typographic alignment and quiet structural borders, tables turn into visual static.
2. **High-Consequence Mutations vs. Everyday Fluency:** Viewing nodes and checking metrics must feel effortless, whereas destructive or disruptive actions (`rotate-ip`, `PUT /nodes/{id}/config` with `apply`, `DELETE` blocked by `409` chain references, `reveal_secrets`) must visually signal scope, validation status, and rollback safety without resorting to modal fatigue on routine tasks.
3. **Zero-Bloat Embedded Footprint vs. Expressive Diagnostics:** The compiled SPA ships inside `waygated` via `go:embed`. Visual sophistication must come from disciplined color, typography, CSS grid/hairlines, and crisp inline SVG geometry — never heavy animation libraries, background textures, or multi-megabyte charting frameworks.
4. **Honest Cadence vs. Theatrical "Real-Time" Chrome:** Telemetry updates every `15s` by default. Visual feedback should communicate stream health and data freshness accurately (`Live · 15s` / `Stale` / `Reconnecting`) rather than faking sub-second oscilloscope motion.

### 1.3 Rejected Clichés (Anti-Reference Baseline)
All four directions explicitly reject generic AI dashboard defaults:
- No uncalibrated, muddy neon-purple/pink background washes behind code blocks, JSON diffs, or data tables (gradients are strictly scoped and contrast-verified).
- No "hacker movie" `#000000` + `#00FF41` Matrix green terminal cosplay or faux CRT scanlines.
- No bloated marketing hero strips with fake percentages or decorative sparklines detached from real backend DTOs.
- No tracked-out ALL-CAPS kicker/eyebrow labels above every heading.
- No status encoded by color alone (every status cue pairs color + shape/icon + text label for color-vision safety).

---

## 2. Four Distinct Visual Directions

To avoid picking the first plausible dark dashboard—and to respond directly to the v2 user redesign mandate evaluating a modern obsidian bento paradigm against our v1 explorations—we evaluate **four** distinct visual directions across **surface polarity**, **navigation & spatial architecture**, **typography superfamily**, **elevation & gradient mechanics**, **topology grammar**, and **SSE/async posture**.

---

### Direction A — "Slate Patchbay" (Cool Obsidian & Hairline Telemetry Deck)

- **Aesthetic Thesis:** Inspired by broadcast routing patchbays and precision rackmount packet analyzers (modern NOC telemetry meets disciplined single-pane engineering consoles). Deep cool slate-obsidian surfaces recede so crisp white typography, aligned monospace identifiers, and calibrated cyan/semantic signals read effortlessly without harsh glare.
- **Surface & Color Philosophy (Dark-First):**
  - Layered cool slate luminance ladder (`#0B0F15` canvas → `#0F141D` navigation rail → `#131924` primary panel/table → `#1A2230` elevated row/control) — avoiding pure `#000000` halation.
  - **Primary Signal Accent:** Crisp Cyan-Teal (`#22D3EE` for interactive focus/active route paths; `#0891B2` / `#06B6D4` for primary action fills).
  - **Semantic Status:** Emerald (`#34D399`), Amber (`#FBBF24`), Coral-Crimson (`#F87171`), Info Steel (`#60A5FA`) — always paired with a drawn SVG glyph and explicit text label.
- **Spatial Architecture & Layout Grammar:**
  - **220px Fixed Left Rail** (grouping Cluster, Routing, Access, Observability, Infrastructure, System) + **48px Sticky Top Pulse Bar** (breadcrumb context, SSE stream status + 15s tick indicator, active firing alert pill, admin TOTP/session menu) + **Fluid 12-Column Main Canvas**.
  - **Contextual Right Slide-Over Inspector (440px–560px):** Used for quick node hostinfo, alert mute creation, or subscription preview without losing list context; heavy workflows (node config diffing, 5-step IP rotation, chain builder) expand to dedicated full-canvas detail views.

```text
+----------------+----------------------------------------------------------+
| waygate  [v1]  | Cluster > Nodes              [Live · 15s] [2 Alerts] [A] |
+----------------+----------------------------------------------------------+
| OVERVIEW       | Nodes (6)                     [+ Add Node] [Run IP Check]|
|  Cluster       |----------------------------------------------------------+
| INFRASTRUCTURE | Name          Core     Public IPv4    Sync     CPU   RTT |
|  Nodes       * | edge-eu-01    xray     192.0.2.10     In Sync  24%   12ms|
|  Chains        | relay-nl-02   haproxy  198.51.100.42  In Sync  11%    8ms|
|  Gateways      | exit-us-03    xray     203.0.113.77   Drifted  68%   41ms|
| ACCESS         |                                                          |
|  Users & Subs  | +--- Selected Chain Topology: eu-direct-xhttp ---------+ |
| OBSERVABILITY  | | [Client] --443/xhttp--> (edge-eu-01:xray) --wg0-->   | |
|  Alerts        | |   --> (exit-us-03:xray [TERM]) ==> [Direct Egress]   | |
|  IP Health     | +------------------------------------------------------+ |
| SYSTEM         |                                                          |
|  Settings/Audit|                                                          |
+----------------+----------------------------------------------------------+
```

- **Typography Pairing:** **Inter** (`400`, `500`, `600`) for UI labels, navigation, and headings + **JetBrains Mono** (`400`, `500`, `tabular-nums`, `zero` slashed zero) strictly for IPv4/IPv6/wg0 addresses, ports, UUIDs, SHA hashes, RTTs, byte counters, and Xray/HAProxy configs.
- **Elevation & Border Mechanics:** Flat resting surfaces separated by **1px cool hairlines** (`rgba(148, 163, 184, 0.14)` structural; `#5E7088` `>=3:1` interactive input borders). Zero drop shadows on cards or tables; deep soft elevation shadow reserved exclusively for floating popovers, modals, and the slide-over inspector edge. Tight `4px`-grid radii (`4px` badges/inputs, `8px` panels/tables, `12px` drawers/modals).
- **Data-Density & Telemetry Grammar:** `36px`–`40px` compact table row height, right-aligned numeric columns (`CPU`, `RAM`, `RTT`, `Traffic`), subtle inline progress tracks (not hero progress rings), and high-contrast side-by-side monospace config diff panes (`Rendered` vs `Deployed`) with clear `[REDACTED]` lock pills.
- **Iconography & Diagram Language (Signature Move):** **Deterministic Transit Patchbay** — orthogonal 90° SVG bus diagram where nodes render as compact rectangular modules with left/right port sockets, `xray` (filled diamond socket) vs `haproxy` (hollow square passthrough socket) vs `gateway` (hex external plug), `transit_family` pills (`ipv4`/`ipv6`/`wg0`) centered on bus segments, and a dashed vertical boundary marking the Client Termination hop (the single Xray accounting boundary).
- **Motion & Live-SSE Posture:** `150ms–200ms` exponential ease-out (`cubic-bezier(0.16, 1, 0.3, 1)`). The top pulse bar holds a quiet `15s` sync badge that ticks cleanly on `metric_tick` and highlights changed rows for `600ms` on `node_status` or `alert_transition` events without shifting layout.
- **Pros, Cons & Risks:**
  - *Pros:* Low eye fatigue during night triage; highest contrast for JSON/config diffs and semantic alert colors; left rail scales cleanly across all ~12 Waygate operational areas; clean responsive collapse to mobile drawer.
  - *Cons/Risks:* If hairline borders are too faint or card padding balloons, it risks slipping into generic dark SaaS aesthetics; requires strict contrast testing in bright daylight environments.

---

### Direction B — "Swiss Schematic" (Daylight Architectural Ledger & Blueprint)

- **Aesthetic Thesis:** Grounded in mid-century Swiss technical manuals, Braun/Dieter Rams instrument plates, and electrical wiring schematics. An unapologetically crisp daylight canvas where ink hierarchy, razor-sharp 1px grid rules, and generous horizontal breathing room make complex 16-hop topologies and raw configs read like printed engineering blueprints.
- **Surface & Color Philosophy (Light-First):**
  - Architectural paper palette (`#F4F6F8` outer canvas, `#FFFFFF` primary sheet, `#E9EDF2` recessed column headers/toolbars, `#0F172A` deep carbon ink).
  - **Primary Accent:** **International Signal Cobalt (`#1D4ED8`)** for active routes, primary CTAs, and selected hop segments.
  - **Semantic Status:** **Precision Vermilion (`#B91C1C`)** for critical alerts/errors/destructive boundaries, **Burnished Ochre (`#B45309`)** for warnings/drift, **Technical Forest (`#047857`)** for verified healthy states — all verified `>= 4.5:1` on `#FFFFFF`.
- **Spatial Architecture & Layout Grammar:**
  - **52px Top Utility Bar** (Brand wordmark + primary 6-domain horizontal tabs + SSE status pill + Admin session) + **40px Contextual Sub-Nav Strip** (e.g., inside `Infrastructure`: `Nodes | Chains | Gateways | IP Rotations`) + **Full-Width 12-Column Swiss Ledger Grid**.
  - Eliminates the permanent 220px left rail to maximize horizontal width for `1..16` hop chain diagrams and wide side-by-side config diffs.

```text
+----------------------------------------------------------------------------+
| waygate   [Overview] [Nodes] [Chains] [Users] [Alerts] [System]  ● Live    |
+----------------------------------------------------------------------------+
| Nodes / edge-eu-01  >  Overview | Host Info | Config & Diff | IP Rotation  |
+----------------------------------------------------------------------------+
| CONFIG & DIFF   Mode: [template v]   Hash: a91f0c... == a91f0c... [IN SYNC]|
+----------------------------------+-----------------------------------------+
| RENDERED CONFIG (Xray JSON)      | LIVE DEPLOYED (Agent :9223)             |
|----------------------------------+-----------------------------------------|
| 01  {                            | 01  {                                   |
| 02    "inbounds": [              | 02    "inbounds": [                     |
| 03      { "tag": "#c4",          | 03      { "tag": "#c4",                 |
| 04        "port": 8443,          | 04        "port": 8443,                 |
| 05        "privateKey": "[RED]"  | 05        "privateKey": "[RED]"         |
+----------------------------------+-----------------------------------------+
| [Validate (Dry-Run)]  [Preview Unmasked]             [Save & Apply (30s)]  |
+----------------------------------------------------------------------------+
```

- **Typography Pairing:** **IBM Plex Sans** (`400`, `500`, `600`) paired with **IBM Plex Mono** (`400`, `500`, `tabular-nums`) — unified IBM Plex engineering superfamily providing architectural rigor and crisp zero/one distinction.
- **Elevation & Border Mechanics:** Zero shadows (`box-shadow: none` everywhere except command/dropdown overlays). Planes separated strictly by **1px crisp rules (`#CBD5E1` / `#E2E8F0`)** and `2px`–`4px` near-sharp corner radii (`2px` badges, `4px` buttons/containers), with `2px solid #1D4ED8` active tab underlines.
- **Data-Density & Telemetry Grammar:** Ledger tables with explicit unit headers (`RTT (ms)`, `RX / TX (Mbps)`, `Quota`), zero zebra striping (relying purely on subtle `#CBD5E1` horizontal rules and `4px` vertical breathing room), and print-clean diff gutters (`+` / `-` tinted pale emerald/vermilion bands).
- **Iconography & Diagram Language (Signature Move):** **Engineering Wiring Schematic** — strict left-to-right CAD-style schematic with orthogonal 90° bus lines, hollow geometric node symbols (`□` HAProxy relay, `●` Xray terminating hop, `◇` External Gateway, `⏚` Blackhole egress), and dimensioned callout ticks for ports and RTTs.
- **Motion & Live-SSE Posture:** Instantaneous mechanical snap (`120ms ease-out`), zero pulse glow; SSE ticks update numeric cells in place with `tabular-nums` and log delta timestamps in the top status strip.
- **Pros, Cons & Risks:**
  - *Pros:* Exceptional daylight readability; widest horizontal real estate for 16-hop schematics and config diffs; unmistakably distinct from generic dark dashboards.
  - *Cons/Risks:* High-luminance white sheets cause glare and eye strain during late-night outage response (a common scenario for VPN operators handling sudden IP blocks); horizontal 2-tier top nav can wrap or crowd on `1024px` tablets and needs complete rework for mobile.

---

### Direction C — "Graphite Workbench" (Warm Tactical Split-Pane IDE & Console)

- **Aesthetic Thesis:** Inspired by hardware RF/audio test benches and modern split-pane engineering IDEs (Zed, logic analyzers). Warm neutral graphite surfaces pair with a persistent **Master–Detail Split Workspace** and an **Always-Accessible Bottom Operations Tray** so long-running cluster syncs (`60s`), `config/apply` (`30s`), stepwise chain probes, and 5-step IP rotations stay visible while the operator navigates across views.
- **Surface & Color Philosophy (Warm Neutral Charcoal):**
  - Un-tinted warm charcoal ladder (`#141417` outer shell → `#1A1A1F` split panes → `#222228` elevated tabs/cards) with neutral zinc borders (`#2E2E36`).
  - **Primary Accent:** **Crisp Cerulean-Sky (`#38BDF8`)** reserved strictly for active pane focus, selected tree items, and primary actions (deliberately avoiding amber as a brand accent so warning states remain unambiguous).
  - **Semantic Status:** Emerald (`#4ADE80`), Warm Yellow-Amber (`#FACC15`), Rose-Crimson (`#FB7185`) — keeping warning/critical states unmistakable against warm charcoal.
- **Spatial Architecture & Layout Grammar:**
  - **56px Icon-First Collapsible Rail** (expands on toggle to `200px`) + **Resizable 2-Pane Split Workspace** (Left Master Table/List `38%` | Right Live Detail Inspector `62%`) + **Collapsible Bottom Operations & Live Event Tray (`160px` open / `32px` status bar)** pinning active IP rotation steppers, `chain/probe` traces, and live SSE `alert_transition` events.

```text
+----+-----------------------------+-----------------------------------------+
| WG | NODES                       | edge-eu-01 (xray · managed)     [Sync]  |
| [] | [Filter: All v] [+ New]     |-----------------------------------------|
| [] | > edge-eu-01   192.0.2.10   | [Summary] [Hostinfo] [Config] [IP Ops]  |
| [] |   relay-nl-02  198.51.100.42| Public IPv4: 192.0.2.10   wg0: 10.250.0.2
| [] |   exit-us-03   203.0.113.77 | mTLS Cert:   Valid (74d remaining)      |
|    |                             | CPU 24% | RAM 1.4/4.0 GiB | 42 conns    |
+----+-----------------------------+-----------------------------------------+
| OPS TRAY: [IP Rotation #14: exit-us-03] 1.Plan ✓ > 2.Gate ✓ > 3.Cutover [>]|
| SSE: 17:54:15 metric_tick (3 nodes up) | 17:53:40 alert_transition resolved|
+----------------------------------------------------------------------------+
```

- **Typography Pairing:** **Fira Sans** (`400`, `500`, `600`) + **Fira Code** (`400`, `500`, `tabular-nums`) — cohesive Mozilla Fira family engineered for dense technical interfaces and legible code/terminal inspection.
- **Elevation & Border Mechanics:** Split-pane dividers (`1px solid #2E2E36` with `4px` hover-highlighted resize gutters), `6px` structured panel radius, and a crisp `1px` cerulean focus ring (`rgba(56, 189, 248, 0.45)`) indicating which workbench pane holds keyboard/scroll focus.
- **Data-Density & Telemetry Grammar:** Ultra-dense master lists (node name + IP + status glyph in 2 lines) paired with tabbed inspector panes; inline step-track timelines for multi-stage operations.
- **Iconography & Diagram Language (Signature Move):** **Step-Track Sequence & Hop Pipeline** — linear horizontal/vertical pipeline cards showing per-hop RTT bar gauges alongside a persistent 5-stage Fail-Closed Rotation Stepper (`Plan → Gate → Cutover → Verify → Complete` + `Rollback` gate).
- **Motion & Live-SSE Posture:** Tactile `160ms` drawer/splitter transitions; bottom tray acts as a non-intrusive live event log for `metric_tick`, `node_status`, and `alert_transition` without modal toast spam.
- **Pros, Cons & Risks:**
  - *Pros:* Maximum power-user efficiency when cross-referencing lists with details or monitoring `30s`/`60s` blocking operations across pages; persistent 5-step IP rotation visibility reduces context-loss risk.
  - *Cons/Risks:* **Severe responsive friction** — 3-region split + bottom tray crowds `1280px` laptops, collapses awkwardly on tablets (`1024px`), and must be completely dismantled on mobile (`390px`). Split-pane resize state and persistent bottom drawer also increase frontend CSS/JS complexity for a single-binary embedded UI.

---

### Direction D — "Dark Obsidian Bento" (Violet/Teal Telemetry Deck)

- **Aesthetic Thesis:** Deep v1 obsidian surfaces (`#0A0B0D` canvas → `#0E1014` floating rail/bar → `#12151B` bento panels → `#181C24` elevated) pair with indigo accents (`#5E6AD2` / `#4F46E5` / `#7C86E8`), a hover-expand floating `64px ↔ 220px` left icon rail capsule, and a clean `60px` top utility bar — prioritizing operator triage clarity, live status cues, and monospace legibility on tables, config diffs, and SHA hashes.
- **Surface & Color Philosophy (Obsidian Dark + Calibrated Indigo/Sky):**
  - Deep obsidian luminance base (`#0A0B0D` canvas → `#0E1014` floating rail/bar → `#12151B` primary bento cards → `#181C24` elevated popovers/headers, plus `#0D0D14` calm flat input/diff wells).
  - **Primary Accent & Gradient Family:** Indigo / Violet (`#5E6AD2` / `#4F46E5` / `#7C86E8`), with `#4F46E5 → #5E6AD2` primary CTA pills.
  - **Secondary Telemetry Accents:** Sky Blue (`#38BDF8`), Emerald (`#34D399`), Amber (`#FBBF24`), Coral-Crimson (`#F87171`), and Info Blue (`#60A5FA`).
- **Spatial Architecture & Layout Grammar:**
  - **Full-Width Static Header + Below-Header Hover-Expand Rail (`TopPillNavBar` + `FloatingIconRail`):** Sticky `60px` full-width `TopPillNavBar` (`px-3 pt-3`) holds the **single `W waygate` brand logo** (→ `/`), vertical divider, static `Search ⌘K`, conditional `ActiveRotationChip`, interactive `LiveStatusPill` (`Live / Pause` with animated indicator), `LangSwitcher` (`EN | RU`), rounded `[Bell | count]` `Notifications` trigger opening `Notifications Center`, and `Admin` chip; strictly below it (`top-[84px]`), `FloatingIconRail` (`64px` collapsed `20px` radius capsule) smoothly expands on hover/focus as a `220px` overlay without covering `Search ⌘K` or shifting `<main>` + **Asymmetric 12-Column Clickable Bento Grid** (`16px`–`20px` gutters, `max-width: 1440px`).

```text
+-------------------------------------------------------------------------------+
| [W waygate] | [Search ⌘K]                     [Live | Pause] [EN|RU] [Bell|1] [admin]|
+-------------------------------------------------------------------------------+
| (Ov) | Cluster Overview                   [Run IP Checks]  [Add Node]        |
| ---- | +------------------+------------------+--------------+--------------+ |
| [Nd] | | Active Nodes     | Cluster Thruput  | Total Traffic| Active Subs  | |
| [Gw] | |  Needs Attention |  RX / TX Mbps    |  1.42 TiB    |  Alerts (1)  | |
| [Pr] | +------------------+------------------+--------------+--------------+ |
| ---- | | Cluster Telemetry [All Nodes v] [1h|6h|24h|7d] | Fleet Core Split   | |
| [Ch] | |  Full-Width Edge-to-Edge Plot + Window Avg     |  Nodes Only Ring   | |
| ---- | +------------------------------------------------+--------------------+ |
| [Us] | | Live Fleet (clickable rows + last_error) | Recent Alerts & Audit    | |
| ---- | |  edge-eu-01  192.0.2.10   In Sync  12ms  |  Firing + Resolved       | |
| [Al] | |  exit-us-03  203.0.113.77 Error: timeout |  Recent Audit Activity   | |
+------+--------------------------------------------+--------------------------+
```

- **Typography Pairing:** **`Space Grotesk`** (OFL, `600` / `700`) for the `waygate` logo wordmark, `H1` & `H2` headings, and split-weight KPI numerals (`#F8FAFC` integer + `#8B8FA3` unit/decimal); **`Quicksand`** (OFL, `400`, `500`, `600`, `700`) for body copy, page/section subtitles, navigation, buttons, tabs, form labels, and tables (never use `--font-mono` for descriptive page subtitles); **`JetBrains Mono`** (OFL, `400`, `500`, `tabular-nums`, `zero` slashed zero) strictly for IPv4/IPv6/wg0 addresses, ports, UUIDs, SHA-256 hashes, RTTs, byte counters, and Xray/HAProxy configs.
- **Purposeful Gradient Grammar (5 Scoped Layers Only):**
  1. *Ambient Atmospheric Canvas Wash:* Soft top-left violet (`rgba(123,97,255,0.10)`) and top-right teal (`rgba(79,209,197,0.05)`) radial washes on `#07070A`.
  2. *Hairline Rim Gradients:* Subtle `rgba(255,255,255,0.12) → rgba(139,110,255,0.34)` 1px borders on hero cards and active capsules.
  3. *Primary CTA & Active Pill Gradients:* `linear-gradient(135deg, #5B40DF 0%, #6D4FF2 100%)` with `#FFFFFF` label (`>= 5.18:1` WCAG AA, reserved strictly for the single primary CTA per page/form) and `#1E1938 → #27204A` dark violet gradient on active context/tab pills (`>= 14.35:1` with `#F8FAFC`).
  4. *Smooth SVG Area Chart Fills:* `#8B6EFF` (`32% → 0%`) and `#4FD1C5` (`26% → 0%`) vertical fades beneath solid/dashed strokes with glowing active data node + floating tooltip pill.
  5. *Signature Hero Treatments:* **Subscription Delivery Hero Card** (`S10`/`P01`). *Tables, code diffs, UUIDs, logs, and `TransitPatchbay` containers/hop capsules remain strictly on calm flat `#0D0D14` / `#13131D` surfaces with uniform `1px` structural borders (`#FFFFFF14` / `#FFFFFF24`) and explicit top-header role tags (`Entry Relay`, `Client Termination · Billing` with `#4FD1C5` dot/top accent strip, `Egress`) — zero gradient background fills and no lone colored outline around a single hop.*
- **Data-Density & Telemetry Grammar:** `16px`/`20px` bento cards with `9999px` pill controls, `12px` inner wells, unified `TelemetryChart` (honest `Window Avg` reference line, top-right range switcher `1h | 6h | 24h | 7d`), `SegmentedQuotaBar`, `RingGauge` (counting nodes only), and rounded list rows (`Live Fleet`, `Recent Alert Transitions`, `Recent Audit Activity`), plus curved cubic Bezier connectors in multi-lane `WrappingPatchbay`.
- **Motion & Live-SSE Posture:** `150ms–200ms` `cubic-bezier(0.16, 1, 0.3, 1)` transitions on `transform`/`opacity` only; `240ms cubic-bezier(0.22, 1, 0.36, 1)` smooth Bezier connector reflow on hop reorder + `1400ms linear infinite` live transit pulse keyframes; interactive `LiveStatusPill` (`Live / Pause`); `600ms` hairline row highlight on `node_status`/`alert_transition` disabled globally under `prefers-reduced-motion: reduce`.
- **Pros, Cons & Risks:**
  - *Pros:* Dark obsidian contrast with asymmetric bento clarity; `64px` floating rail + `60px` top bar frees `~156px` more horizontal canvas width than a fixed `220px` rail (`~1310px` workspace at `1440px`) for `1..16`-hop chains and side-by-side diffs; WCAG 2.1 AA contrast across every gradient stop.
  - *Cons/Risks:* Unchecked gradients can hurt contrast or clutter dense code/table panes if over-applied; mitigated by isolating flat `#0D0D14`/`#111118` wells for all tables, diffs, and logs and enforcing `>= 4.5:1` gradient stop contrast.

---

## 3. Structured Comparative Evaluation Matrix

Scores run from **1 (Poor)** to **5 (Excellent)** against `waygate`'s concrete backend capabilities and operator constraints:

| Evaluation Criterion | Weight | Dir A: Slate Patchbay | Dir B: Swiss Schematic | Dir C: Graphite Workbench | Dir D: Dark Obsidian Bento | Key Differentiating Reason |
|---|---:|---:|---:|---:|---:|---|
| **1. Telemetry & Dense Table Readability** (nodes, users, subscriptions, audit log) | 20% | **5** | **5** | **3** | **5** | D retains full-width scannable tables on flat `#111118` surfaces while gaining `~156px` extra horizontal width over A's fixed `220px` rail; C's 38% split pane truncates columns. |
| **2. Multi-Hop Chain Graph Clarity** (`1..16` hops, `xray`/`haproxy`, Client Termination hop, probes) | 20% | **5** | **5** | **4** | **5** | D's wider workspace + `#8B6EFF`/`#4FD1C5`/`#D67BE8` protocol distinction + calm flat `#0D0D14`/`#13131D` `TransitPatchbay` with uniform `1px` borders, explicit role header tags (`Entry Relay` / `Client Termination · Billing` / `Egress`), 1-line legend, and continuous directional arrows maximizes clarity for `1..16` hops. |
| **3. Raw Config / Diff & Monospace Ergonomics** (`managed`/`template`/`raw`, JSON + HAProxy, `[REDACTED]`) | 15% | **5** | **4** | **4** | **5** | D keeps `CodeDiffWorkbench` on calm, zero-gradient `#0D0D14` wells with `18.50:1` primary contrast; B is bright for long night sessions; C squeezes panes. |
| **4. Alert Contrast & Long-Session Ergonomics** (03:00 outage triage, CVD safety, visual clarity) | 15% | **4** | **3** | **4** | **5** | D's deep `#07070A` → `#111118` obsidian contrast + WCAG-checked violet/teal telemetry + split-weight KPIs delivers clear hierarchy and low fatigue. |
| **5. Responsive Desktop-to-Mobile Adaptability** (`1440px → 1024px → 390px`) | 15% | **5** | **4** | **2** | **5** | D's `64px` floating rail already matches tablet compactness (`1024px`) with zero shell jump, collapses cleanly to mobile drawer/bottom bar (`390px`), and stacks bento tiles cleanly. |
| **6. Embedded Maintainability (`go:embed` / Low Bloat)** | 10% | **5** | **5** | **3** | **5** | D uses CSS custom properties (`@theme`), CSS Grid bento spans, and inline SVG charts/rings/icons (`TelemetryChart`, `RingGauge`) with zero heavy charting libraries. |
| **7. Fail-Closed Operational Safety** (5-step IP rotation, `409` delete blocks, TOTP step-up) | 5% | **4** | **4** | **5** | **4** | C's persistent bottom tray keeps rotations visible globally; D matches A with a top-bar `ActiveRotationChip` + dedicated `RotationStepper` with unmistakable Rollback guard. |
| **Weighted Total (out of 5.00)** | **100%** | **4.80** | **4.40** | **3.45** | **4.95** | **Direction D wins on visual hierarchy, wider operational canvas, responsive continuity, and WCAG-safe craft.** |

---

## 4. Selected Direction & Art Direction Specification

### 4.1 Decision: **Direction D — Dark Obsidian Bento**

**Direction D (Dark Obsidian Bento)** is the visual system for the `waygate` Admin Console.

#### Why Direction D Wins
1. **Wider Telemetry Canvas + Clear Bento Hierarchy:** A floating `64px` icon rail capsule (sole primary section navigation) + `60px` `TopPillNavBar` unlocks `~156px` of extra horizontal width at `1440px` for `1..16`-hop `TransitPatchbay` topologies and side-by-side `CodeDiffWorkbench` diffs, while asymmetric bento cards (`16px`/`20px` radii) organize KPIs, area charts, fleet rings, and operational feeds.
2. **Scoped, Contrast-Checked Gradients:** Every surface, CTA pill, border rim, and chart wash meets WCAG 2.1 AA (`>= 4.5:1` normal text, `>= 3.0:1` UI borders/graphics) across all gradient stops, while dense tables, monospace identifiers, and JSON/HAProxy diffs stay strictly on flat `#0D0D14`/`#111118` surfaces.
3. **Zero-Bloat `go:embed` Footprint:** **`Space Grotesk`** (wordmark, `H1`/`H2` headings, KPI numerals) + **`Quicksand`** (body copy, subtitles, controls) + **`JetBrains Mono`** (`tabular-nums`, slashed zero) self-hosted as local `.woff2` assets with pure CSS Grid bento and inline SVG charts preserves a minimal embedded binary with zero runtime CDN requests.

#### Bounded Decisions from Other Directions
- **From Direction A (Slate Patchbay):** Retains triple-encoded semantic status discipline, truthful `15s` SSE cadence, and flat `CodeDiffWorkbench` readability while moving to `#07070A`/`#111118` obsidian bento surfaces and the `64px` floating rail.
- **From Direction C (Graphite Workbench):** Rejects resizable 3-pane splits and persistent bottom trays; adopts `ActiveRotationChip` in the `60px` top bar for active `ip_rotation` visibility.
- **From Direction B (Swiss Schematic):** Rejects light-first daylight sheets for the default ops console; adopts clean bus-line topology grammar inside `TransitPatchbay`.

---

### 4.2 Visual Tokens & Typography Specification

#### A. Palette & Gradient Tokens (WCAG 2.1 AA Contrast)
All colors use `color-scheme: dark` and are exposed to Tailwind v4 via `@theme` in `web/src/styles/global.css`. Every stop of every gradient over which text or interactive UI sits meets WCAG 2.1 AA (`>= 4.5:1` text, `>= 3.0:1` UI boundaries/chart strokes):

| Token Role | CSS / Token Value | Usage | Contrast Ratio |
|---|---|---|---|
| `--bg-canvas` | `#07070A` | App viewport base canvas | Base luminance plane |
| `--bg-canvas-glow` | `radial-gradient(ellipse 60% 45% at 15% 0%, rgba(123,97,255,0.10), transparent 70%), radial-gradient(ellipse 45% 40% at 88% 8%, rgba(79,209,197,0.05), transparent 65%)` | Subtle ambient atmospheric viewport wash | Worst-case blended stop `#131022`: `#F8FAFC` `17.84:1`, `#A0A4B8` `7.55:1`, `#8B8FA3` `5.65:1` |
| `--bg-rail` | `#0E0E15` | Floating `64px` left icon rail capsule & `60px` top pill track | Crisp separation above `#07070A` |
| `--bg-surface` | `#111118` | Primary bento cards, `DataTable` body | `+3%` obsidian step |
| `--bg-elevated` | `#171721` | Table headers, hover/pill rows, drawers, modals, tooltip pills | `+5%` obsidian step |
| `--bg-input` | `#0D0D14` | Form inputs, `CodeDiffWorkbench` flat monospace editor wells, flat `TransitPatchbay` outer bay (`#0D0D14` / `#13131D` calm capsules) | Recessed calm well (zero gradient clutter) |
| `--bg-hero-gradient` | `linear-gradient(135deg, rgba(123,97,255,0.18) 0%, rgba(17,17,24,0.96) 55%, rgba(79,209,197,0.10) 100%)` over `#111118` | Signature `SubscriptionDeliveryCard` (`S10`) | Stops `#241F42` / `#172429`: `#F8FAFC` `14.87:1–15.20:1`, `#A0A4B8` `6.30:1–6.43:1`, `#8B8FA3` `4.86:1–4.96:1` |
| `--bg-pill-active-gradient` | `linear-gradient(135deg, #1E1938 0%, #27204A 100%)` | Active sub-context / tab / range pill (`Nodes`, `Events`, `1h`) | `#F8FAFC` `14.35:1–16.89:1`, `#9D86FF` `5.21:1–6.13:1` |
| `--text-primary` | `#F8FAFC` | Headings, KPI integer numerals, active identifiers | `17.97:1` on surface / `17.00:1` on elevated |
| `--text-secondary` | `#A0A4B8` | Column headers, secondary metadata, descriptions, timestamps | `7.61:1` on surface / `7.20:1` on elevated |
| `--text-muted` | `#8B8FA3` | KPI decimal/unit suffixes, line numbers, placeholders, disabled hints | `5.87:1` on surface / `5.55:1` on elevated / `4.86:1` on hero wash |
| `--border-hairline` | `rgba(255, 255, 255, 0.08)` | Structural `1px` bento card & pill-row dividers (`~#23232C`) | Subtle low-glare bento framing |
| `--border-hero-gradient` | `linear-gradient(135deg, rgba(255,255,255,0.12) 0%, rgba(139,110,255,0.34) 100%)` | `1px` rim on hero bento cards (`S10`) | Highlights delivery card anchor |
| `--border-control` | `#626780` | Interactive input/select/checkbox/secondary button borders | `3.38:1` on surface / `3.19:1` on elevated / `3.48:1` on input (`>=3:1` WCAG 1.4.11) |
| `--accent-primary` | `#7B61FF` | Brand electric violet base (glows, brand mark, graphical fills) | `4.47:1` on surface (`>=3:1` non-text graphics) |
| `--accent-series-violet` | `#8B6EFF` | Primary `TelemetryChart` stroke, active data node, ring slice, `ProportionalBar` primary fill | `5.17:1` on surface / `4.89:1` on elevated |
| `--hatch-pattern-violet` / `--hatch-pattern-teal` | `45°` `1px` SVG pattern (`rgba(157,134,255,0.28)` / `rgba(79,209,197,0.24)` on `6px` repeat) | CVD-safe diagonal hatch on active chart range / IP diff highlight | Non-color pattern differentiation (WCAG 1.4.1) |
| `--focus-ring` / `--accent-signal` | `#9D86FF` | `:focus-visible` `2px` ring across all controls/menus, active chain bus, text links on dark | `6.52:1` on surface / `6.17:1` on elevated / `6.98:1` canvas |
| `--accent-cta-gradient` | `linear-gradient(135deg, #5B40DF 0%, #6D4FF2 100%)` | Primary pill CTA & active rail icon pill (`#FFFFFF` label) | `#FFFFFF`: `6.47:1` at `#5B40DF` → `5.18:1` at `#6D4FF2` |
| `--accent-cta-gradient-hover` | `linear-gradient(135deg, #6448EC 0%, #7355F5 100%)` | Primary pill CTA hover (`#FFFFFF` label) | `#FFFFFF`: `5.71:1` at `#6448EC` → `4.83:1` at `#7355F5` |
| `--accent-series-teal` | `#4FD1C5` | Secondary chart series (`TX`/RAM), `RingGauge` segment, `xray` transit pill | `10.08:1` on surface / `10.79:1` `#07070A` ink |
| `--accent-series-orchid` | `#D67BE8` | Tertiary `RingGauge` segment, `gateway` hop distinction | `7.03:1` on surface / `6.65:1` on elevated |
| `--status-ok` | `#34D399` | Healthy node / `In Sync` / `active` (tint `#102C26`) | `9.78:1` on surface / `7.75:1` on badge tint |
| `--status-warn` | `#FBBF24` | `Drifted` / expiring cert / `limited` / warning alert (tint `#2D2514`) | `11.26:1` on surface / `9.07:1` on badge tint |
| `--status-crit` | `#F87171` | `Unreachable` / `Apply Error` / `Critical` / `failed` (tint `#311B22`) | `6.80:1` on surface / `5.79:1` on badge tint |
| `--status-info` | `#60A5FA` | In-progress rotation (`gated`/`cutting_over`/`verifying`), info alert (tint `#18263D`) | `7.39:1` on surface / `5.97:1` on badge tint |
| `--status-muted` | `#A0A4B8` | `Disabled` / `Expired` / `Muted` / `Blackhole` (tint `#1B1C26`) | `7.61:1` on surface / `6.85:1` on badge tint |
| `--syntax-key` | `#A5B4FC` | `CodeDiffWorkbench` JSON keys & HAProxy directives on flat `#0D0D14` | `9.71:1` on `#0D0D14` (`8.01:1` add / `8.41:1` del) |
| `--syntax-string` | `#6EE7B7` | `CodeDiffWorkbench` string literals & endpoints on flat `#0D0D14` | `12.70:1` on `#0D0D14` (`10.47:1` add / `10.99:1` del) |
| `--syntax-number` | `#FCD34D` | `CodeDiffWorkbench` numeric ports, booleans & thresholds on flat `#0D0D14` | `13.43:1` on `#0D0D14` (`11.07:1` add / `11.62:1` del) |
| `--syntax-punct` | `#94A3B8` | `CodeDiffWorkbench` braces, colons, commas & comments on flat `#0D0D14` | `7.55:1` on `#0D0D14` (`6.22:1` add / `6.54:1` del) |

> **Contrast Guardrail:** White `#FFFFFF` text on un-darkened `#7B61FF` (`4.20:1`) or `#8B6EFF` (`3.64:1`) fails WCAG 2.1 AA normal text (`4.5:1`). Solid primary pill CTAs with `#FFFFFF` labels therefore use `--accent-cta-gradient` (`#5B40DF → #6D4FF2`, `5.18:1–6.47:1`), while `#8B6EFF` / `#9D86FF` / `#4FD1C5` are reserved for SVG strokes, focus rings, active points, `#07070A` dark-ink badges (`5.53:1–10.79:1`), and translucent area washes.

#### B. Typography Stack & Scale
- **Display & Headings (`--font-display`):** `'Space Grotesk', 'Quicksand', -apple-system, BlinkMacSystemFont, 'Segoe UI', sans-serif` (OFL, weights `600` & `700`, self-hosted `.woff2`). Used consistently for the `waygate` logo wordmark, `H1` screen titles, **`H2` section headings**, and KPI display integers.
- **Base UI Sans (`--font-sans`):** `'Quicksand', -apple-system, BlinkMacSystemFont, 'Segoe UI', sans-serif` (OFL, weights `400`, `500`, `600`, `700`, self-hosted `.woff2`). Used across body copy, **page/section descriptive subtitles** (never `--font-mono`), navigation labels, buttons, tabs, form labels, tables, and helper text.
- **Technical Monospace (`--font-mono`):** `'JetBrains Mono', ui-monospace, 'SFMono-Regular', Menlo, monospace` (OFL, weights `400`, `500`, self-hosted `.woff2`) with `font-variant-numeric: tabular-nums` and OpenType `zero` (slashed zero) strictly for IPv4/IPv6/wg0 addresses, ports, UUIDs, SHA-256 hashes, RTTs, byte counters, and Xray/HAProxy configs.
- **Split-Weight KPI Numerals:** Hero KPIs render integer quantities in `28px`/`32px` `Space Grotesk` `700` (`#F8FAFC`) paired inline with muted decimal/unit suffixes (`Quicksand` `#8B8FA3`, `18px` `500`).
- **Fixed `Operate` Scale (`11px` Floor):**
  - `KPI / 32`: `2rem` (`32px`, `Space Grotesk` `700`, `-0.03em`) — Hero telemetry KPI integers (`S03`, `S10`)
  - `Display / 24`: `1.5rem` (`24px`, `Space Grotesk` `700`, `-0.02em`) — Screen `H1` titles & brand wordmark lockups
  - `Heading / 16`: `1.0rem` (`16px`, `Space Grotesk` `600`, `-0.01em`) — `H2` section and card headings (consistent across all pages; do not mix `Quicksand` on `H2`)
  - `Body / 14`: `0.875rem` (`14px`, `Quicksand` `400/500`, `1.5`) — Form labels, page subtitles, nav flyouts, prose (`65ch–72ch` max)
  - `Table / 13` & `Mono / 13`: `0.8125rem` (`13px`, `Quicksand` `400/500` / `JetBrains Mono`, `1.45`) — Table cells, monospace IPs/UUIDs/diffs
  - `Meta / 12` & `Mono / 12`: `0.75rem` (`12px`, `Quicksand` `500` / `JetBrains Mono`, `1.35`) — Pill badges, timestamps, helper text, hop ports
  - `Header / 11`: `0.6875rem` (`11px`, `Quicksand` `600`, `+0.04em`) — Table column headers, rail group micro-labels (`11px` strict floor).

#### C. Spacing, Radii, Elevation & Responsive Shell (`4px` Grid)
- **Base Unit:** `4px` (`4, 8, 12, 16, 20, 24, 32` spacing tokens).
- **Strict Radii Scale (`0 / 8 / 12 / 16 / 20 / 9999px` only — no `6px` or `10px` off-scale radii):**
  - `8px` (`--radius-sm`): Compact tags, square/code chips, icon buttons.
  - `12px` (`--radius-md`): Inner input/editor wells (`#0D0D14`), `TransitPatchbay` hop capsules, pill-list inner rows (`Live Fleet`, `Recent Alert Transitions`, `Recent Audit Activity`).
  - `16px` (`--radius-lg`): Standard bento cards, `DataTable` containers, `Drawer` (`SlideOverInspector`), `Dialog`, `ToastNotification`.
  - `20px` (`--radius-xl`): Hero bento cards (`SubscriptionDeliveryCard`, `TelemetryChart` hero) and the `64px` floating left icon rail capsule.
  - `9999px` (`--radius-pill`): Pill buttons, tab/segmented pills, `StatusBadge` pills, circular quick-action buttons, segmented progress bars, chart tooltip pills.
- **Shell Geometry (`>= 1280px` Desktop):**
  - **Full-Width Top Header Bar (`TopPillNavBar`, `60px` height):** Sticky full-width pill bar (`px-3 pt-3`) owning the single `W waygate` brand lockup → `/`, vertical hairline divider, static `Search ⌘K` + conditional `ActiveRotationChip` + `LiveStatusPill` (`Live / Pause`) + `LangSwitcher` (`EN | RU`) + rounded `[Bell | count]` `Notifications` pill + `Admin` profile pill.
  - **Below-Header Hover-Expand Left Sidebar (`FloatingIconRail`, `top-[84px]`, `64px` collapsed ↔ `220px` hover/focus overlay):** `12px` left/bottom inset (`20px` radius, `#0E1014`, `1px solid rgba(255,255,255,0.08)`), strictly below `TopPillNavBar` so expansion never touches `Search ⌘K`, with no duplicate logo or manual toggle clutter.
  - **Asymmetric 12-Col Bento Grid:** `16px`–`20px` gutters, `24px` outer workspace padding (`max-width: 1440px`).
- **Elevation & Focus:** Resting bento cards use surface contrast + `1px` hairline/gradient rims (`--shadow-none`); floating overlays (`Drawer`, `Dialog`, chart tooltip pill) use `0 16px 40px rgba(0, 0, 0, 0.68)` + `1px solid rgba(255,255,255,0.14)`. All interactive controls — including dropdown and radix menu items — display a visible `2px solid #9D86FF` (`2px` offset) `:focus-visible` ring.

#### D. Minimalist `waygate` Brand Logo Spec, Semantic Status & Iconography Grammar
- **Brand Logo Spec (`W-Ribbon` Monogram Mark + `Space Grotesk` Wordmark):**
  - **Geometric Mark Concept (`W-Ribbon`):** A 4-facet interlocking geometric `W` ribbon (`#5B40DF → #7B61FF` and `#4FD1C5 → #7B61FF`), conveying deterministic routing without literal arch metaphors.
  - **Size & Color Matrix:** Crisp on-grid at `20px`, `32px`, `64px`, and `128px` in Monochrome (`#F4F4F8`) and Direction D Gradient (`#7B61FF → #4FD1C5`).
  - **Lockups & Clearspace:** Horizontal lockup (`TopPillNavBar`, `S01`, `S02`), stacked lockup (`S00`), compact favicon (`20×20` / `32×32`), minimum `0.5×` clearspace on all four sides.
- **Icon System:** Unified `1.5px` stroke geometric SVG icons (`16×16` inline/badge, `20×20` rail/top-bar), never emojis (`Icon/CoreXray` renders the Project X pinwheel; `Icon/CoreHaproxy` renders a centered `1→2` fork).
- **Mandatory Triple Encoding (Color + SVG Glyph + Text Label):**

| Domain Entity | States (Backend Enum) | Visual Encoding |
|---|---|---|
| **Node Health** | `Up` / `Degraded` / `Unreachable` / `Disabled` | Emerald check-circle + `Up` · Amber alert-triangle + `Degraded` · Crimson x-circle + `Unreachable` · Muted pause-circle + `Disabled` |
| **Node Config Sync** | `In Sync` / `Drifted` / `Apply Error` / `Unknown` | Emerald link-check + `In Sync` · Amber diff-icon + `Drifted` · Crimson x-octagon + `Apply Error` · Muted dash + `Unknown` |
| **Subscription Status** | `active` / `limited` / `expired` / `disabled` | Emerald dot-ring + `Active` · Amber gauge-stop + `Limited` · Muted clock-x + `Expired` · Muted slash + `Disabled` |
| **Alert Event** | `firing (critical|warning|info)` / `resolved` / `muted` | Crimson bell (`Critical`) · Amber triangle (`Warning`) · Blue info (`Info`) · Emerald check (`Resolved`) · Muted bell-off (`Muted`) |
| **IP Rotation FSM** | `planned` → `gated` → `cutting_over` → `verifying` → `completed` / `rolling_back` / `rolled_back` / `failed` | Muted circle (`planned`) → Blue lock (`gated`) → Lavender spinner/arc (`cutting_over`/`verifying`/`rolling_back`) → Emerald check (`completed`) · Amber undo (`rolled_back`) · Crimson x (`failed`) |

#### E. Theme Policy & Live-SSE Posture
- **Admin Console (`:8090`):** Dark-first Direction D (`color-scheme: dark`).
- **Public Subscription Page (`:8091`, `P01`):** Server-rendered by `waygated` (`internal/sub/html.go`), configured via `SubscriptionPageSettingsDTO.default_theme` (`system` | `dark` | `light`) and `custom_template_html` (outside `web/` SPA routes).
- **SSE Truthfulness (`GET /api/v1/events/stream`):** `15s` `metric_tick` updates `tabular-nums` cells and `TelemetryChart` in place; operators can pause/resume live updates via `LiveStatusPill`; `X-Waygate-Sync-Warning` triggers a persistent sync-divergence warning toast (`useSyncWarningToast`).

#### F. Core Data Visualizations
1. **Unified `TelemetryChart`, Clickable `KPICard` (+ Total Traffic), `SegmentedQuotaBar`, `ProportionalBar`, `RingGauge`:**
   - **Clickable `KPICard`:** Displays cluster-level totals on `S03` (`Active Nodes` with honest `Needs Attention`, `Cluster Throughput`, **`Total Traffic`** cumulative `traffic_used_bytes` across subscriptions, `Active Subscriptions`, and `Alerts & Attention`) with split-weight numerals. **Whole KPI cards and overview panels are clickable** with subtle border/surface hover lift and `:focus-visible` ring (removing tiny `↗` arrow buttons where the whole card navigates). Global cluster KPI cards remain **decoupled** from the single-node telemetry chart (clicking a cluster KPI navigates to its view and never secretly switches a single node's CPU/RAM series).
   - **`TelemetryChart`:** Single shared chart component across `S03` and `S05` with an explicit tokenized Radix `Select` node selector (on `S03`), metric tabs (`CPU % | Net Throughput | Active Users | RAM` on `S03`; dedicated single-metric or separate-axis cards on `S05`), **top-right range switcher (`1h | 6h | 24h | 7d`)** consistently positioned across every chart card, smooth SVG area paths (`#8B6EFF` / `#4FD1C5`), an honest **`Window Avg`** horizontal dashed reference line computed strictly over the returned window points (never a fabricated `"24h Baseline"`), non-colliding X-axis timestamps (`HH:mm` for `1h`/`6h`, `MM-DD HH:mm` for `24h`/`7d`), and a floating `#171721` tooltip comparing point value vs. `Window Avg`.
   - **`SegmentedQuotaBar` & `ProportionalBar`:** `10`-cell horizontal pill meter for finite quotas (explicit `"Unlimited"` pill when `traffic_limit_bytes === 0` — never an empty bar), paired with `ProportionalBar` ratio strips and recessed `#0D0D14` `InsetMiniTile`s.
   - **`RingGauge`:** SVG donut (`<= 5` segments) with centered split-weight numeral + accessible legend. On `S03`, counts **managed nodes only** (`Xray + HAProxy`, excluding Gateways).
2. **Deterministic Transit Patchbay & Interactive Chain Canvas (`S06c`):**
   - Renders `1..16` ordered hops (`184px × 72px`, `12px` radius) inside a flat `#0D0D14` outer bay / `#13131D` hop capsules with uniform `1px` structural borders (`#FFFFFF14` / `#FFFFFF24`), hosted full-width on dedicated `S06c · Chain Detail` (`/chains/:id` & `/chains/new`).
   - Header shows a 1-line legend (`Entry Relay → Client Termination (Traffic Accounting) → Egress`) paired with a **zoom toolbar (`− | 100% | + | Auto-Fit`)** that automatically scales down long chains (`5..16` hops) to keep the full graph visible.
   - Each hop capsule carries an explicit top-header role tag: `Entry Relay`, `Client Termination · Billing` (paired with a small `#4FD1C5` dot/top accent strip on the first `xray` terminating hop), or `Egress`.
   - **Full-card hop drag-and-drop** allows dragging anywhere on a hop capsule (not a tiny drag grip), paired with keyboard `Move Up`/`Move Down` controls. Continuous `1.5px` SVG bus lines pass behind opaque ping pills (`wg0 · 4 ms ✓`, `auto · 19 ms ✓`, `Skipped`, `Timeout ✗`) with directional arrowheads (`▸` / `▾`), smooth cubic Bezier connectors (`WrappingPatchbay`), and **inline probe failure visualization** highlighting the exact broken hop/edge directly on the diagram with a crimson break icon and error callout (static under `prefers-reduced-motion`).
3. **Subscription Delivery Hero Card (`S10` / `P01`) & 5-Step IP Rotation Track (`S12`):**
   - `SubscriptionDeliveryCard` uses `--bg-hero-gradient` + `--border-hero-gradient`, split-weight quota readout, white-backed `160×160` QR frame inside the `480px` Subscription Delivery Drawer, and pill format switcher (`VLESS | sing-box | Clash | HTML | JSON` + `?format=xray`/`xray-json` direct links).
   - `RotationStepper` highlights the active stage in `#5B40DF → #6D4FF2` with `old → new` `JetBrains Mono` IP diff and persistent `Rollback Rotation` guard.

---

### 4.3 FigCraft Design File Structure (`01 · Art Direction` through `05 · Responsive & States`)

The FigCraft Doc 1 (`waygate-redesign`) tokens, Brand Logo Spec, typography, vector icons, components, and desktop/mobile screens are organized across five pages:
- **`Page 01 · 01 · Art Direction`:** 4-direction comparison (`A/B/C/D`) + Direction D Moodboard.
- **`Page 02 · 02 · Foundations & Icons`:** `Waygate / Tokens` (`VariableCollectionId:1` including 4-tier button tokens and `--focus-ring`), text styles (`Space Grotesk` + `Quicksand` + `JetBrains Mono`), Brand Logo Spec, responsive shells (`1440 → 1024 → 390`), and `00 · Icons` vector library.
- **`Page 03 · 03 · Components`:** Reusable component sets for `AppShell` (expandable `FloatingIconRail` `64px ↔ 220px` + clean `TopPillNavBar` with `LiveStatusPill`, `LangSwitcher`, dynamic Bell badge), `NotificationsCenter`, 4-tier `Button`, custom tokenized Radix **`Select`**, `Tabs`, `SegmentedControl`, `Dialog` vs `Drawer`, `StatusBadge`, placeholder-only `IngressConfigForm`, `DataTable`, clickable `KPICard`, `InsetMiniTile`, `ProportionalBar`, clean `SubHeaderStrip` (detail breadcrumbs only), unified `TelemetryChart` (`Window Avg`), `SegmentedQuotaBar`, `RingGauge`, `RecentAuditCard`, `CodeDiffWorkbench`, `TransitPatchbay` / `WrappingPatchbay`, `RotationStepper`, and `SubscriptionDeliveryCard`.
- **`Page 04 · 04 · Core Screens (Desktop)`:** Desktop artboards for `S00`, `S01`, `S02`, `S03` (with Total Traffic + clickable panels), `S03b`, `S05` (Xray Core Form + Core Driver switcher), `S05b` (Overview Telemetry), `S05c` (HAProxy Core Form), `S06` (pure Chains list + `Probe All`), **`S06c · Chain Detail & Live Canvas`**, `S08 / S10` (per-sub IP summary + multi-chip `Online IPs`), `S11`, `S12`, `S17`, and `P01` (annotated as server-rendered reference). *(Standalone `S04b · Cores & Templates` removed in Round 2.)*
- **`Page 05 · 05 · Responsive & States`:** Tablet (`1024px`) frames (`S05`, `S06`), Mobile (`390×844`) compact summary-card frames (`S03`, `S04`, `S06`, `S08/S10`), and state frames (Loading/Empty, Errors/Guards, `S06` Motion, `S00` Error/Mobile, `S03` Notifications Mobile/Empty).

---

## 5. Core Visual & Interaction Patterns

1. **Honest `Window Avg` Telemetry (`TelemetryChart`):**
   - Range switcher (`1h | 6h | 24h | 7d`) sits consistently in the **top-right** of every chart header.
   - Reference line and tooltip deltas compare against **`Window Avg`** (mean of the points returned for the selected range) rather than a fabricated historical baseline.
   - `24h` and `7d` X-axis labels include dates (`MM-DD HH:mm`) so start and end ticks never collide.
2. **Single Primary CTA, Whole-Card Clickability & Always-Visible Inline Filters (`SubHeaderStrip`, `KPICard`, `Select`):**
   - Each page header and active form allows **at most one `Primary` gradient CTA** (`Add Node`, `Create Chain`, `Save & Apply` — single `<Plus />` or action icon, zero leading `+ ` text). `Run IP Checks`, `Probe All`, `Sync`, `Restart`, `Edit`, and `Probe Chain` use `Secondary` or `Ghost` tiers.
   - **Whole-card clickability:** Navigable KPI cards, overview panels, and node rows/cards are directly clickable (subtle border/surface hover lift + `:focus-visible` ring), removing tiny `↗` arrow buttons where the whole card navigates.
   - **Clean inline filters & custom `Select`:** Toggleable `Filters (N)` header buttons and redundant toolbar `Reset` buttons are removed across all list screens; full-width inline filter toolbars (`DataTable` `w-full` when untitled) combine search + status pills + tokenized Radix `Select`, with `Clear Filters` / `Show All` rendered inside `filteredEmptyState`.
   - **Single-line row actions (`flex-nowrap`):** Dense tables (`Nodes`, `Subscriptions`, `User Detail`) group `[Primary Action]` + `[⋮ DropdownMenu]` on one horizontal line without wrapping buttons onto multiple rows.
3. **Structured Bento Density (`InsetMiniTile`, `ProportionalBar`, `TwoLineEntityCell`):**
   - Recessed `#0D0D14` `12px`-radius `InsetMiniTile` summaries and `ProportionalBar` ratio strips group related stats cleanly without decorative dot strips.
   - Tables use `TwoLineEntityCell` (line 1: primary entity name in `Table/13 Medium` `#F8FAFC`; line 2: monospace RFC 5737 IPv4/wg0 or UUID in `Mono/12` `#A0A4B8`), collapsing on mobile `390×844` into compact 2–3 line clickable summary cards (`Name + Core + Status` + IP/port) with `>= 44×44px` hit areas.
