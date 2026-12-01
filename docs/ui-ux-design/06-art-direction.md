# 06 · Art Direction & Visual Direction Exploration

**Status:** Phase C Deliverable — v5 Visual Refinement (Greenfield UI/UX Planning)  
**Product Mode:** `Operate` (High-consequence network control plane; precision, scanability, and deterministic state clarity paired with purposeful obsidian-bento atmosphere)  
**Ground Truth:** Extracted solely from `backend_spec.md`, `figcraft_env.md`, `docs/*.md`, and `docs/openapi.yaml` (`web/` strictly ignored).  
**Visual Reference & Validation:** Anchored on **Finity — Crypto Dashboard** (`final_step_8.png`) enriched with targeted telemetry, drill-down, and KPI patterns from **Monty — Simplifying Affiliate Management** (`final_step_37.png`) and **Modern CRM Analytics Platform** (`final_step_52.png`), and validated via `ui-ux-pro-max` (`--design-system`, `style`, `color`, `typography`, `chart`, `ux`) with mathematical WCAG 2.1 AA contrast verification across every gradient stop.  
**Synthetic Data Policy:** All specimen IPs, domains, and identifiers in this document follow RFC 5737 (`192.0.2.0/24`, `198.51.100.0/24`, `203.0.113.0/24`), RFC 3849 (`2001:db8::/32`), ULA (`fd00:db8::/48`), RFC 1918 (`10.250.0.0/24`), and `example.com`. All UI copy is in **English**.

---

## 1. Design Tension & Domain Character

### 1.1 What Makes `waygate` Unique
`waygate` is not a general-purpose cloud SaaS dashboard or a consumer VPN marketing portal. It is a **self-contained, single-binary VPN cluster control plane** (`waygated`) paired with privileged mTLS host agents (`waygate-agent`) running over WireGuard or loopback (`:9223`) with SQLite (WAL) persistence and zero server-side runtime dependencies (no Node.js, Docker, PostgreSQL, or Redis).

Every visual choice must serve the actual mechanics operators inspect and mutate:
- **Multi-core & Multi-hop Routing (`1..16` hops):** Operators compose ordered chains across `xray` (VLESS+REALITY/XHTTP/Vision/WS/gRPC/HTTPUpgrade client termination + `dialerProxy` transit) and `haproxy` (TCP/SNI passthrough relays) terminating in `direct`, `gateway` (VLESS/VMess/Trojan/SS/SOCKS/HTTP/WireGuard), or `blackhole` egress, and verify them with **stepwise hop-by-hop probes** (`POST /api/v1/chains/{id}/probe`).
- **Truthful 15s SSE Telemetry:** Live updates arrive over `GET /api/v1/events/stream` on a `15s` collector tick (`metric_tick`), on discrete control actions (`node_status`), and on threshold crossings (`alert_transition`) — with no WebSocket log tail or streaming terminal.
- **Cryptographic & Secret-Sensitive Surfaces:** X25519 REALITY keypairs, AES-256-GCM encrypted node/gateway/provider secrets (`[REDACTED]` unless `reveal_secrets=true`), mTLS certificate expiry countdowns, and TOTP 2FA / step-up password resets.
- **Raw Config Diffs & Dry-Run Validation:** Operators inspect and edit `managed`, `template`, and `raw` configs (JSON for Xray, HAProxy config text for HAProxy) and compare `rendered_hash` vs `deployed_hash` against live agent state.
- **Fail-Closed Staged IP Rotation:** A 5-step audited state machine (`planned → gated → cutting_over → verifying → completed` with explicit `rollback` transitions from `gated`/`cutting_over`/`verifying`/`failed`) where partial failure can drop user traffic if state and recovery paths are ambiguous.
- **Isolated Listener Boundary:** The Admin UI (`:8090`, loopback/`wg0` only) is strictly separated from the public Subscription Listener (`:8091`, serving `vless`, `singbox`, `clash`, `xray`, `html`, `json`). The admin console therefore optimizes exclusively for **authenticated operators** (single flat admin role), while public client aesthetics remain scoped to `SubscriptionPageSettingsDTO`.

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
- **Iconography & Diagram Language (Signature Move):** **Deterministic Transit Patchbay** — orthogonal 90° SVG bus diagram where nodes render as compact rectangular modules with left/right port sockets, `xray` (filled diamond socket) vs `haproxy` (hollow square passthrough socket) vs `gateway` (hex external plug), `transit_family` pills (`ipv4`/`ipv6`/`wg0`) centered on bus segments, and a dashed vertical boundary marking `TerminatingHopIdx` (the single Xray accounting boundary).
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

### Direction D — "Obsidian Gradient Bento" (Finity-Inspired Violet/Teal Telemetry Deck)

- **Aesthetic Thesis:** Anchored on the **Finity — Crypto Dashboard** visual reference (`final_step_8.png`) and adapted specifically for high-consequence VPN cluster operations. Deep obsidian void surfaces (`#07070A`) frame crisp, generous rounded bento panels (`#111118`–`#171721`) with **purposeful, contrast-verified gradients**, a compact floating `64px` left icon rail capsule, and a `60px` horizontal pill-tab top bar—delivering modern telemetry polish without compromising monospace legibility on tables, config diffs, or SHA hashes.
- **Surface & Color Philosophy (Obsidian Dark + Calibrated Violet/Teal):**
  - Deep obsidian luminance base (`#07070A` canvas → `#0E0E15` floating rail/bar → `#111118` primary bento cards → `#171721` elevated popovers/headers, plus `#0D0D14` calm flat input/diff wells).
  - **Primary Accent & Gradient Family:** Electric Violet / Lavender (`#7B61FF` / `#8B6EFF` / `#9D86FF`), with deep-to-rich `#5B40DF → #6D4FF2` CTA pill gradients verified at `5.18:1–6.47:1` against `#FFFFFF`.
  - **Secondary Telemetry Accents:** Mint-Teal (`#4FD1C5`) and Soft Orchid (`#D67BE8`) for dual-series area charts, ring gauges, and multi-hop protocol differentiation, plus Emerald (`#34D399`), Amber (`#FBBF24`), Coral-Crimson (`#F87171`), and Info Blue (`#60A5FA`).
- **Spatial Architecture & Layout Grammar:**
  - **Floating `64px` Left Icon Rail Capsule (Sole Primary Section Navigation)** (`20px` radius, subtle `rgba(255,255,255,0.08)` rim, 6-section icon groups + violet-gradient active icon pill, hover/focus tooltips + toggleable `220px` label flyout) + **Streamlined Top Header Bar (`60px` `TopPillNavBar`)** (compact `waygate` Brand Mark + `Space Grotesk` wordmark + active section/context pill + `Search ⌘K` + `ActiveRotationChip` + `SSEHealthPill` + `Notifications` Bell triggering `Notifications Center` + `Admin` chip — zero redundant domain-navigation pills) + **Asymmetric 12-Column Bento Grid** (`16px`–`20px` gutters, `max-width: 1600px`).

```text
+------+-----------------------------------------------------------------------+
|      | [WG] waygate  (Overview · Cluster Overview)                           |
| (Ov) |                       [Search ⌘K] [Live 15s] [Bell 2] [ops-admin]   |
+------+-----------------------------------------------------------------------+
| [Nd] | Cluster Overview                                    [+ Add Node]     |
| [Gw] | +-------------------------+-------------------------+-----------------+ |
| [Pr] | | Active Nodes  6  [+100%]| Telemetry Timeseries    | Sub Delivery    | |
| ---- | |  Xray: 4  HAProxy: 2    |   24.2 Mbps   [1h|24h]  |  vless / qr_svg | |
| [Ch] | | [Sync] [Run IP Check]   |   ~~~violet/teal area~~~|  ~gradient hero~ | |
| ---- | +-------------------------+-------------------------+-----------------+ |
| [Us] | | Live Fleet Matrix (flat #111118 rows)   | Fleet Split Ring (<=5)    | |
| ---- | |  edge-eu-01  192.0.2.10   In Sync  12ms |  (o) 4 Xray / 2 HAProxy   | |
| [Al] | |  relay-nl-02 198.51.100.42 In Sync  8ms |  Recent Alert Transitions | |
+------+-----------------------------------------------------------------------+
```

- **Typography Pairing:** **`Space Grotesk`** (OFL, `600` / `700`) for the `waygate` logo wordmark, screen headings (`H1`/`H2`), expressive split-weight KPI/display numerals (`#F8FAFC` integer + `#8B8FA3` unit/decimal + emerald pill delta), and major section titles; **`Quicksand`** (Fontshare / Google Fonts OFL, `400`, `500`, `600`, `700`) for base UI text (body, navigation, buttons, tabs, form labels, tables, descriptions); **`JetBrains Mono`** (OFL, `400`, `500`, `tabular-nums`, `zero` slashed zero) strictly for IPv4/IPv6/wg0 addresses, ports, UUIDs, SHA-256 hashes, RTTs, byte counters, and Xray/HAProxy configs.
- **Purposeful Gradient Grammar (5 Scoped Layers Only):**
  1. *Ambient Atmospheric Canvas Wash:* Soft top-left violet (`rgba(123,97,255,0.10)`) and top-right teal (`rgba(79,209,197,0.05)`) radial washes on `#07070A`.
  2. *Hairline Rim Gradients:* Subtle `rgba(255,255,255,0.12) → rgba(139,110,255,0.34)` 1px borders on hero cards and active capsules.
  3. *Primary CTA & Active Pill Gradients:* `linear-gradient(135deg, #5B40DF 0%, #6D4FF2 100%)` with `#FFFFFF` label (`>= 5.18:1` WCAG AA) and `#1E1938 → #27204A` dark violet gradient on active context/tab pills (`>= 14.35:1` with `#F8FAFC`).
  4. *Smooth SVG Area Chart Fills:* `#8B6EFF` (`32% → 0%`) and `#4FD1C5` (`26% → 0%`) vertical fades beneath solid/dashed strokes with glowing active data node + floating tooltip pill.
  5. *Signature Hero Treatments:* **Subscription Delivery Hero Card** (`S10`/`P01`) and **Incident & Delivery Spotlight** (`S03`). *Tables, code diffs, UUIDs, logs, and `TransitPatchbay` containers/hop capsules remain strictly on calm flat `#0D0D14` / `#13131D` surfaces with uniform `1px` structural borders (`#FFFFFF14` / `#FFFFFF24`) and explicit top-header role tags (`Entry Relay`, `Client Termination · Billing` with `#4FD1C5` dot/top accent strip, `Egress`) — zero gradient background fills and no lone colored outline around a single hop.*
- **Data-Density & Telemetry Grammar:** Generous `16px`/`20px` bento cards with `9999px` pill controls, `12px` inner wells, smooth SVG area charts (`MetricAreaChart`), segmented capacity bars (`SegmentedQuotaBar`), donut/ring gauges (`RingGauge`), and rounded pill-style list rows (`Live Fleet`, `Recent Alert Transitions`), plus curved cubic Bezier connectors in multi-lane `WrappingPatchbay`.
- **Motion & Live-SSE Posture:** `150ms–200ms` `cubic-bezier(0.16, 1, 0.3, 1)` transitions on `transform`/`opacity` only; `240ms cubic-bezier(0.22, 1, 0.36, 1)` smooth Bezier connector reflow on hop reorder + `1400ms linear infinite` live transit packet/pulse keyframes; quiet `15s` SSE freshness badge (`Live · 15s`); `600ms` hairline row highlight on `node_status`/`alert_transition` disabled cleanly under `prefers-reduced-motion: reduce`.
- **Pros, Cons & Risks:**
  - *Pros:* Combines the visual polish, dark obsidian contrast, and asymmetric bento clarity of Finity with `waygate`'s full engineering rigor; `64px` floating rail (sole primary section nav) + streamlined `60px` top bar frees `~156px` more horizontal canvas width than v1's fixed `220px` rail (`~1310px` workspace at `1440px`) for `1..16`-hop chains and side-by-side diffs while eliminating redundant top-bar section pills; mathematically verified WCAG AA across every gradient stop.
  - *Cons/Risks:* Unchecked gradients can hurt contrast or clutter dense code/table panes if over-applied; mitigated strictly by isolating flat `#0D0D14`/`#111118` wells for all tables, diffs, and logs and enforcing `>= 4.5:1` gradient stop contrast.

---

## 3. Structured Comparative Evaluation Matrix

Scores run from **1 (Poor)** to **5 (Excellent)** against `waygate`'s concrete backend capabilities and operator constraints:

| Evaluation Criterion | Weight | Dir A: Slate Patchbay | Dir B: Swiss Schematic | Dir C: Graphite Workbench | Dir D: Obsidian Gradient Bento | Key Differentiating Reason |
|---|---:|---:|---:|---:|---:|---|
| **1. Telemetry & Dense Table Readability** (nodes, users, subscriptions, audit log) | 20% | **5** | **5** | **3** | **5** | D retains full-width scannable tables on flat `#111118` surfaces while gaining `~156px` extra horizontal width over A's fixed `220px` rail; C's 38% split pane truncates columns. |
| **2. Multi-Hop Chain Graph Clarity** (`1..16` hops, `xray`/`haproxy`, `TerminatingHopIdx`, probes) | 20% | **5** | **5** | **4** | **5** | D's wider workspace + `#8B6EFF`/`#4FD1C5`/`#D67BE8` protocol distinction + calm flat `#0D0D14`/`#13131D` `TransitPatchbay` with uniform `1px` borders, explicit role header tags (`Entry Relay` / `Client Termination · Billing` / `Egress`), 1-line legend, and continuous directional arrows maximizes clarity for `1..16` hops. |
| **3. Raw Config / Diff & Monospace Ergonomics** (`managed`/`template`/`raw`, JSON + HAProxy, `[REDACTED]`) | 15% | **5** | **4** | **4** | **5** | D keeps `CodeDiffWorkbench` on calm, zero-gradient `#0D0D14` wells with `18.50:1` primary contrast; B is bright for long night sessions; C squeezes panes. |
| **4. Alert Contrast & Long-Session Ergonomics** (03:00 outage triage, CVD safety, visual polish) | 15% | **4** | **3** | **4** | **5** | D's deep `#07070A` → `#111118` obsidian contrast + WCAG-verified violet/teal telemetry + expressive split-weight KPIs delivers higher hierarchy clarity and lower fatigue than v1 A. |
| **5. Responsive Desktop-to-Mobile Adaptability** (`1440px → 1024px → 390px`) | 15% | **5** | **4** | **2** | **5** | D's `64px` floating rail already matches tablet compactness (`1024px`) with zero shell jump, collapses cleanly to mobile drawer/bottom bar (`390px`), and stacks bento tiles cleanly. |
| **6. Embedded Maintainability (`go:embed` / Low Bloat)** | 10% | **5** | **5** | **3** | **5** | D uses pure CSS custom properties, CSS Grid bento spans, and inline SVG charts/rings/icons (`MetricAreaChart`, `RingGauge`) with zero heavy charting libraries. |
| **7. Fail-Closed Operational Safety** (5-step IP rotation, `409` delete blocks, TOTP step-up) | 5% | **4** | **4** | **5** | **4** | C's persistent bottom tray keeps rotations visible globally; D matches A with a top-bar `ActiveRotationChip` + dedicated `RotationStepper` with unmistakable Rollback guard. |
| **Weighted Total (out of 5.00)** | **100%** | **4.80** | **4.40** | **3.45** | **4.95** | **Direction D wins on visual hierarchy, wider operational canvas, responsive continuity, and WCAG-safe craft.** |

---

## 4. Selected Direction & Art Direction North Star

### 4.1 Decision: **Direction D — "Obsidian Gradient Bento"**

Following the user's v2 redesign review of v1 ("Slate Patchbay") and independent validation against **`ui-ux-pro-max`** (`Bento Box Grid`, `Dark Mode`, `Trend Over Time`, `Part-to-Whole`, and WCAG `ux` checklists), **Direction D ("Obsidian Gradient Bento")** is selected as the cohesive visual world for the `waygate` Admin Console.

#### Why Direction D Wins
1. **Wider Telemetry Canvas + Modern Bento Hierarchy:** Replacing the permanent `220px` left sidebar with a floating `64px` icon rail capsule (as the sole primary section navigation) + streamlined `60px` `TopPillNavBar` (with zero redundant domain pills) unlocks `~156px` of extra horizontal width at `1440px` for `1..16`-hop `TransitPatchbay` topologies and side-by-side `CodeDiffWorkbench` diffs, while asymmetric bento cards (`16px`/`20px` radii) organize KPIs, dual-series area charts, fleet rings, and pill-row lists with immediate visual hierarchy.
2. **Purposeful, Mathematically Verified Gradients:** Gradients are never applied blindly. Every surface, CTA pill, border rim, and chart wash has been mathematically checked in Python for WCAG 2.1 AA (`>= 4.5:1` normal text, `>= 3.0:1` UI borders/graphics) across all gradient stops—while dense tables, monospace identifiers, and JSON/HAProxy diffs stay strictly on flat `#0D0D14`/`#111118` surfaces.
3. **Zero-Bloat `go:embed` Craft (`ui-ux-pro-max` Validated):** **`Space Grotesk`** (logo wordmark, display headings & KPI numerals) + **`Quicksand`** (base UI text) + **`JetBrains Mono`** (`tabular-nums`, slashed zero) self-hosted local `.woff2` + pure CSS Grid bento + inline SVG `MetricAreaChart` / `SegmentedQuotaBar` / `RingGauge` preserves a minimal embedded footprint inside `waygated` with zero runtime CDN requests.

#### What Is Intentionally Rejected or Bounded from Runners-Up
- **From Direction A (v1 Slate Patchbay) — Evolved:** Replaces cool `#0B0F15` slate and fixed `220px` sidebar + sharp `4px/8px` corners with deeper `#07070A` obsidian, `#111118`–`#171721` bento panels (`16px`/`20px` + `9999px` pills), `#7B61FF`/`#4FD1C5`/`#D67BE8` accents, and the floating `64px` rail + streamlined top bar, while **retaining** 100% of Direction A's triple-encoded semantic status discipline, `15s` SSE truthfulness, and `CodeDiffWorkbench` clarity.
- **From Direction C (Graphite Workbench) — Rejected:** Resizable 3-pane split windows and persistent bottom terminal tray (responsive friction on `1024px`/`390px`). *Bounded adoption:* Active `ip_rotation` state surfaces globally via `ActiveRotationChip` in the `60px` top bar.
- **From Direction B (Swiss Schematic) — Rejected:** Light-first paper-white surfaces (glare during off-hours outage response). *Bounded adoption:* Precision orthogonal 90° bus-line topology grammar inside `TransitPatchbay`.

---

### 4.2 Art Direction North Star Specification

#### A. Palette & Gradient Tokens (Mathematically Verified WCAG 2.1 Contrast)
All colors use `color-scheme: dark`. Every stop of every gradient over which text or interactive UI sits has been verified against WCAG 2.1 AA (`>= 4.5:1` text, `>= 3.0:1` UI boundaries/chart strokes):

| Token Role | CSS / Token Value | Usage | Verified Contrast (Exact Math) |
|---|---|---|---|
| `--bg-canvas` | `#07070A` | App viewport base canvas | Base luminance plane |
| `--bg-canvas-glow` | `radial-gradient(ellipse 60% 45% at 15% 0%, rgba(123,97,255,0.10), transparent 70%), radial-gradient(ellipse 45% 40% at 88% 8%, rgba(79,209,197,0.05), transparent 65%)` | Subtle ambient atmospheric viewport wash | Worst-case blended stop `#131022`: `#F8FAFC` `17.84:1`, `#A0A4B8` `7.55:1`, `#8B8FA3` `5.65:1` |
| `--bg-rail` | `#0E0E15` | Floating `64px` left icon rail capsule & `60px` top pill track | Crisp separation above `#07070A` |
| `--bg-surface` | `#111118` | Primary bento cards, `DataTable` body | `+3%` obsidian step |
| `--bg-elevated` | `#171721` | Table headers, hover/pill rows, drawers, modals, tooltip pills | `+5%` obsidian step |
| `--bg-input` | `#0D0D14` | Form inputs, `CodeDiffWorkbench` flat monospace editor wells, flat `TransitPatchbay` outer bay (`#0D0D14` / `#13131D` calm capsules) | Recessed calm well (zero gradient clutter) |
| `--bg-hero-gradient` | `linear-gradient(135deg, rgba(123,97,255,0.18) 0%, rgba(17,17,24,0.96) 55%, rgba(79,209,197,0.10) 100%)` over `#111118` | Signature `SubscriptionDeliveryCard` (`S10`) & Incident Hero Card (`S03`) | Stops `#241F42` / `#172429`: `#F8FAFC` `14.87:1–15.20:1`, `#A0A4B8` `6.30:1–6.43:1`, `#8B8FA3` `4.86:1–4.96:1` |
| `--bg-kpi-active-gradient` | `linear-gradient(135deg, #4730B8 0%, #5B40DF 100%)` | Active `IN CHART` KPI card on `S03` (*Monty*-inspired chart-linked highlight) | `#FFFFFF` `6.47:1–8.81:1`, `#F8FAFC` `6.19:1–8.42:1`, `#EDE9FE` breakdown rows `5.45:1–7.42:1` |
| `--bg-badge-inchart` | `#18123A` (with `1px solid rgba(255,255,255,0.22)`) | `IN CHART` pill badge inside the active gradient KPI card | `#FFFFFF` `17.70:1`, `#E9D5FF` `13.00:1` |
| `--bg-pill-active-gradient` | `linear-gradient(135deg, #1E1938 0%, #27204A 100%)` | Active sub-context / tab pill (`Nodes`, `Events`, `1h`) | `#F8FAFC` `14.35:1–16.89:1`, `#9D86FF` `5.21:1–6.13:1` |
| `--text-primary` | `#F8FAFC` | Headings, KPI integer numerals, active identifiers | `17.97:1` on surface / `17.00:1` on elevated |
| `--text-secondary` | `#A0A4B8` | Column headers, secondary metadata, descriptions, timestamps | `7.61:1` on surface / `7.20:1` on elevated |
| `--text-muted` | `#8B8FA3` | KPI decimal/unit suffixes, line numbers, disabled hints | `5.87:1` on surface / `5.55:1` on elevated / `4.86:1` on hero wash |
| `--border-hairline` | `rgba(255, 255, 255, 0.08)` | Structural `1px` bento card & pill-row dividers (`~#23232C`) | Subtle low-glare bento framing |
| `--border-hero-gradient` | `linear-gradient(135deg, rgba(255,255,255,0.12) 0%, rgba(139,110,255,0.34) 100%)` | `1px` rim on hero bento cards (`S03`, `S10`) | Highlights key delivery & spotlight anchors |
| `--border-control` | `#626780` | Interactive input/select/checkbox/secondary button borders | `3.38:1` on surface / `3.19:1` on elevated / `3.48:1` on input (`>=3:1` WCAG 1.4.11) |
| `--accent-primary` | `#7B61FF` | Brand electric violet base (glows, brand mark, graphical fills) | `4.47:1` on surface (`>=3:1` non-text graphics) |
| `--accent-series-violet` | `#8B6EFF` | Primary `MetricAreaChart` stroke, active data node, ring slice, `ProportionalBar` primary fill | `5.17:1` on surface / `4.89:1` on elevated |
| `--hatch-pattern-violet` / `--hatch-pattern-teal` | `45°` `1px` SVG pattern (`rgba(157,134,255,0.28)` / `rgba(79,209,197,0.24)` on `6px` repeat) | CVD-safe diagonal hatch on active/divergent `MetricAreaChart` band & IP diff highlight | Provides non-color pattern differentiation (WCAG 1.4.1) |
| `--accent-signal` | `#9D86FF` | `:focus-visible` `2px` ring, active chain bus, text links on dark | `6.52:1` on surface / `6.17:1` on elevated / `6.98:1` canvas |
| `--accent-cta-gradient` | `linear-gradient(135deg, #5B40DF 0%, #6D4FF2 100%)` | Primary pill CTA & active rail icon pill (`#FFFFFF` label) | `#FFFFFF`: `6.47:1` at `#5B40DF` → `5.18:1` at `#6D4FF2` (100% WCAG AA!) |
| `--accent-cta-gradient-hover` | `linear-gradient(135deg, #6448EC 0%, #7355F5 100%)` | Primary pill CTA hover (`#FFFFFF` label) | `#FFFFFF`: `5.71:1` at `#6448EC` → `4.83:1` at `#7355F5` |
| `--accent-series-teal` | `#4FD1C5` | Secondary chart series (`TX`/RAM), `RingGauge` segment, `xray` transit pill | `10.08:1` on surface / `10.79:1` `#07070A` ink |
| `--accent-series-orchid` | `#D67BE8` | Tertiary `RingGauge` segment, `gateway` hop distinction | `7.03:1` on surface / `6.65:1` on elevated |
| `--status-ok` | `#34D399` | Healthy node / `In Sync` / `active` / positive KPI pill delta (tint `#102C26`) | `9.78:1` on surface / `7.75:1` on badge tint |
| `--status-warn` | `#FBBF24` | `Drifted` / expiring cert / `limited` / warning alert (tint `#2D2514`) | `11.26:1` on surface / `9.07:1` on badge tint |
| `--status-crit` | `#F87171` | `Unreachable` / `Apply Error` / `Critical` / `failed` (tint `#311B22`) | `6.80:1` on surface / `5.79:1` on badge tint |
| `--status-info` | `#60A5FA` | In-progress rotation (`gated`/`cutting_over`/`verifying`), info alert (tint `#18263D`) | `7.39:1` on surface / `5.97:1` on badge tint |
| `--status-muted` | `#A0A4B8` | `Disabled` / `Expired` / `Muted` / `Blackhole` (tint `#1B1C26`) | `7.61:1` on surface / `6.85:1` on badge tint |
| `--syntax-key` | `#A5B4FC` | `CodeDiffWorkbench` JSON keys & HAProxy directives on flat `#0D0D14` | `9.71:1` on `#0D0D14` (`8.01:1` add / `8.41:1` del) |
| `--syntax-string` | `#6EE7B7` | `CodeDiffWorkbench` string literals & endpoints on flat `#0D0D14` | `12.70:1` on `#0D0D14` (`10.47:1` add / `10.99:1` del) |
| `--syntax-number` | `#FCD34D` | `CodeDiffWorkbench` numeric ports, booleans & thresholds on flat `#0D0D14` | `13.43:1` on `#0D0D14` (`11.07:1` add / `11.62:1` del) |
| `--syntax-punct` | `#94A3B8` | `CodeDiffWorkbench` braces, colons, commas & comments on flat `#0D0D14` | `7.55:1` on `#0D0D14` (`6.22:1` add / `6.54:1` del) |

> **Critical Contrast Guardrail (`ui-ux-pro-max` + Python Verified):** Raw white `#FFFFFF` text on un-darkened `#7B61FF` (`4.20:1`) or `#8B6EFF` (`3.64:1`) fails WCAG 2.1 AA normal text (`4.5:1`). Therefore, solid primary pill CTAs with `#FFFFFF` labels strictly use `--accent-cta-gradient` (`#5B40DF → #6D4FF2`, **`5.18:1–6.47:1`**), while bright `#8B6EFF` / `#9D86FF` / `#4FD1C5` are reserved for SVG strokes, focus rings, glowing nodes, dark-on-light `#07070A` highlight badges (`5.53:1–10.79:1`), and translucent area washes.

#### B. Typography Stack & Expressive Bento Telemetry Scale
- **Display & Brand Wordmark (`--font-display`):** `'Space Grotesk', 'Quicksand', -apple-system, BlinkMacSystemFont, 'Segoe UI', sans-serif` (OFL `Space Grotesk`, weights `600` & `700`, bundled locally as `.woff2` inside `go:embed`). Used exclusively for the `waygate` logo wordmark, screen headings (`H1`/`H2`), expressive display/KPI numerals, and major section titles.
- **Base UI Sans (`--font-sans`):** `'Quicksand', -apple-system, BlinkMacSystemFont, 'Segoe UI', sans-serif` (Fontshare / Google Fonts OFL, weights `400`, `500`, `600`, `700`, bundled locally as `.woff2` inside `go:embed`). Used across all body copy, navigation labels, pill buttons, tabs, form labels, tables, and helper descriptions.
- **Technical Monospace (`--font-mono`):** `'JetBrains Mono', ui-monospace, 'SFMono-Regular', Menlo, monospace` (OFL, weights `400`, `500`, bundled locally as `.woff2`) with `font-variant-numeric: tabular-nums` and OpenType `zero` (slashed zero) enabled globally for `.mono` / `.num` (IPv4/IPv6/wg0 addresses, ports, UUIDs, SHA-256 hashes, RTTs, and Xray/HAProxy configs).
- **Expressive Split-Weight KPI Numerals (Finity Signature):** Hero KPIs render integer quantities in `28px`/`32px` `Space Grotesk` `700` (`#F8FAFC`) paired inline with muted decimal/unit suffixes (`Quicksand` `#8B8FA3`, `18px` `500`, e.g., `24``.8 Mbps` or `42.8` `GiB`) and an emerald pill delta badge (`+100%` on `#102C26`).
- **Fixed `Operate` Scale (`11px` Strict Floor):**
  - `KPI / 32`: `2rem` (`32px`, `Space Grotesk`, `-0.03em`) — Hero telemetry KPI integers (`S03`, `S10`)
  - `Display / 24`: `1.5rem` (`24px`, `Space Grotesk`, `-0.02em`) — Screen `H1` titles & brand wordmark lockups
  - `Heading / 16`: `1.0rem` (`16px`, `Space Grotesk` `600` for major section/`H2` titles; `Quicksand` `600` for compact card/drawer sub-headers, `-0.01em`)
  - `Body / 14`: `0.875rem` (`14px`, `Quicksand` `400/500`, `1.5`) — Form labels, nav flyouts, prose (`65ch–72ch` max)
  - `Table / 13` & `Mono / 13`: `0.8125rem` (`13px`, `Quicksand` `400/500` / `JetBrains Mono`, `1.45`) — Table cells, monospace IPs/UUIDs/diffs
  - `Meta / 12` & `Mono / 12`: `0.75rem` (`12px`, `Quicksand` `500` / `JetBrains Mono`, `1.35`) — Pill badges, timestamps, helper text, hop ports
  - `Header / 11`: `0.6875rem` (`11px`, `Quicksand` `600`, `+0.04em`) — Table column headers, rail group micro-labels (`11px` strict floor).

#### C. Spacing, Radii, Elevation & Responsive Shell (`4px` Grid)
- **Base Unit:** `4px` (`4, 8, 12, 16, 20, 24, 32` spacing tokens — 100% `4px`-grid compliant).
- **Radii Hierarchy (Finity Bento Geometry):**
  - `8px` (`--radius-sm`): Compact tags, small square/code chips (`Button/sm` uses `9999px` pill or `8px` icon button).
  - `12px` (`--radius-md`): Inner input/editor wells (`#0D0D14`), `TransitPatchbay` hop capsules, pill-list inner rows (`Live Fleet`, `Recent Alert Transitions`).
  - `16px` (`--radius-lg`): Standard bento cards, `DataTable` containers, `SlideOverInspector`, `ConfirmDialog`, `ToastNotification`.
  - `20px` (`--radius-xl`): Hero bento cards (`SubscriptionDeliveryCard`, `MetricAreaChart` hero) and the `64px` floating left icon rail capsule.
  - `9999px` (`--radius-pill`): Pill buttons, top-bar domain switcher tabs, `StatusBadge` pills, circular quick-action buttons, segmented progress bars, chart value tooltip pills.
- **Shell Geometry (`>= 1280px` Desktop):**
  - **Floating Left Icon Rail (`64px` wide — Sole Primary Section Nav):** `12px` inset from left/top/bottom (`20px` radius, `#0E0E15`, `1px solid rgba(255,255,255,0.08)`), expandable to `220px` overlay flyout on toggle/hover.
  - **Streamlined `TopPillNavBar` (`60px` height):** Compact `waygate` mark + active section/context pill (`Overview · Cluster Overview`) + `Search ⌘K` trigger pill + `ActiveRotationChip` + `SSEHealthPill` + `Notifications` Bell circle (`2` badge opening `Notifications Center`) + `Admin` profile pill (zero duplicate domain-nav pills).
  - **Asymmetric 12-Col Bento Grid:** `16px`–`20px` gutters, `24px` outer workspace padding (`max-width: 1600px`).
- **Elevation & Browser Surfaces:** Resting bento cards use surface contrast + `1px` hairline/gradient rims (`--shadow-none`); floating overlays (`SlideOverInspector`, `ConfirmDialog`, chart tooltip pill) use `0 16px 40px rgba(0, 0, 0, 0.68)` + `1px solid rgba(255,255,255,0.14)`. Custom dark scrollbars (`#23232C` thumb on `#07070A`), violet selection (`rgba(123, 97, 255, 0.28)`), `#9D86FF` caret and `2px solid #9D86FF` (`2px` offset) `:focus-visible` rings.

#### D. Minimalist `waygate` Brand Logo Spec, Semantic Status & Iconography Grammar
- **Brand Logo Spec (`W-Ribbon` Monogram Mark + `Space Grotesk` Wordmark):**
  - **Geometric Mark Concept (`W-Ribbon`):** A 4-facet interlocking geometric `W` ribbon (`W-Ribbon` monogram: four clean angled facets forming a continuous multi-hop route in negative and positive space with `#5B40DF → #7B61FF` and `#4FD1C5 → #7B61FF` gradient depth), conveying deterministic routing without literal arch metaphors.
  - **Size & Color Verification Matrix:** Verified crisp on-grid at **`20px`**, **`32px`**, **`64px`**, and **`128px`** in both **Monochrome (`#F4F4F8`)** and **Direction D Gradient (`#7B61FF → #4FD1C5`)**.
  - **Lockups & Clearspace:**
    - *Horizontal Lockup:* Brand Mark + `waygate` set in **`Space Grotesk`** (`TopPillNavBar`, `S01` Sign In, `S02` Two-Factor Challenge).
    - *Stacked Lockup:* Centered Brand Mark (`48px`/`64px` gradient) above `waygate` in **`Space Grotesk`** (`S00 · App Boot & Session Loading`, Brand Spec sheet).
    - *Favicon / Rail Compact Mark:* `20×20` / `32×32` mark inside `#0E0E15` or transparent squircle.
    - *Clearspace:* Minimum `0.5×` mark width on all four sides; minimum `20px` rendered size for mark-only, `24px` mark height for wordmark lockups.
- **Icon System:** Unified `1.5px` stroke geometric SVG icons (`16×16` inline/badge, `20×20` floating rail/top-bar), never emojis. (`Icon/CoreXray` renders the official solid Project X `C4` pinwheel; `Icon/CoreHaproxy` renders a strictly centered `1→2` fork without `L4`.)
- **Mandatory Triple Encoding (Color + SVG Glyph + Text Label):**

| Domain Entity | States (Backend Enum) | Visual Encoding |
|---|---|---|
| **Node Health** | `Up` / `Degraded` / `Unreachable` / `Disabled` | Emerald check-circle + `Up` · Amber alert-triangle + `Degraded` · Crimson x-circle + `Unreachable` · Muted pause-circle + `Disabled` |
| **Node Config Sync** | `In Sync` / `Drifted` / `Apply Error` / `Unknown` | Emerald link-check + `In Sync` · Amber diff-icon + `Drifted` · Crimson x-octagon + `Apply Error` · Muted dash + `Unknown` |
| **Subscription Status** | `active` / `limited` / `expired` / `disabled` | Emerald dot-ring + `Active` · Amber gauge-stop + `Limited` · Muted clock-x + `Expired` · Muted slash + `Disabled` |
| **Alert Event** | `firing (critical|warning|info)` / `resolved` / `muted` | Crimson bell (`Critical`) · Amber triangle (`Warning`) · Blue info (`Info`) · Emerald check (`Resolved`) · Muted bell-off (`Muted`) |
| **IP Rotation FSM** | `planned` → `gated` → `cutting_over` → `verifying` → `completed` / `rolling_back` / `rolled_back` / `failed` | Muted circle (`planned`) → Blue lock (`gated`) → Lavender spinner/arc (`cutting_over`/`verifying`/`rolling_back`) → Emerald check (`completed`) · Amber undo (`rolled_back`) · Crimson x (`failed`) |

#### E. Theme Policy & Live-SSE Posture
- **Admin Console (`:8090`):** Committed **Dark-First Obsidian Gradient Bento** (`color-scheme: dark`).
- **Public Subscription Page (`:8091`):** Independent scope configured via `SubscriptionPageSettingsDTO.default_theme` (`system` | `dark` | `light`) and `custom_template_html`.
- **SSE Truthfulness (`GET /api/v1/events/stream`):** `15s` `metric_tick` updates `tabular-nums` cells and `MetricAreaChart` smoothly in place; `node_status` / `alert_transition` triggers a `600ms` hairline violet/emerald row wash (disabled under `prefers-reduced-motion: reduce`).

#### F. Signature Visualizations (Finity, Monty & Modern CRM Domain Patterns)
1. **Chart-Linked KPI Strip + Smooth Tabbed Telemetry (`KPICard`, `MetricAreaChart`, `SegmentedQuotaBar`, `ProportionalBar`, `RingGauge`):**
   - `KPICard` (`IN CHART` Active Variant): On `S03`, the KPI card corresponding to the metric plotted in `MetricAreaChart` elevates with `--bg-kpi-active-gradient` (`#4730B8 → #5B40DF`), an `IN CHART` pill (`#18123A`), split-weight numeral, semantic delta pill (`#102C26`/`#311B22`), 2–3 row historical breakdown, and top-right `↗` `BentoDrillButton`.
   - `MetricAreaChart`: Pill-tab metric switcher (`CPU % | Net Throughput | Active Users | RAM`), smooth cubic-bezier SVG paths (`#8B6EFF` solid with `32% → 0%` gradient fill; `#4FD1C5` dashed `4 3` with `26% → 0%` fill), subtle `45°` diagonal SVG hatch on the active/divergent comparison band (non-color CVD pattern cue), crisp horizontal dashed baseline markers, glowing active point (`#9D86FF`), and floating comparison tooltip (`#171721` + `1px` violet rim + current vs. baseline delta badge).
   - `SegmentedQuotaBar` & `ProportionalBar`: Multi-segment horizontal pill meter (`10` discrete pill cells) for quotas, paired with labeled `ProportionalBar` distribution strips (`Xray 75%` / `HAProxy 25%`) and recessed `#0D0D14` `InsetMiniTile`s inside bento cards.
   - `RingGauge`: Clean SVG donut/ring indicator (`<= 5` segments in `#8B6EFF`, `#4FD1C5`, `#D67BE8`, `#34D399`, `#A0A4B8` with centered split-weight numeral + accessible legend & table fallback) for Fleet Core Split (`S03`) and Quota Overview (`S10`).
2. **Deterministic Transit Patchbay (Multi-Hop Chain Topology):**
   - Renders `1..16` ordered hops (`184px × 72px`, `12px` radius) inside a **flat calm engineering surface** (`#0D0D14` outer bay / `#13131D` hop capsules with **uniform `1px` structural borders** `#FFFFFF14` / `#FFFFFF24` across ALL capsules — **zero gradient background fills** and **no lone colored perimeter outline** around one node).
   - **Header Legend & Explicit Top-Header Role Tags:** Patchbay header shows a concise 1-line legend (`Entry Relay → Client Termination (Traffic Accounting) → Egress`). Each hop capsule carries an unmistakable top-header role tag: `Entry Relay`, `Client Termination · Billing` (paired with a small `#4FD1C5` dot/top accent strip on `TerminatingHopIdx`), or `Egress`.
   - **Continuous Directional Arrows & Smooth Cubic Bezier Curves Behind Ping Pills:** Continuous `1.5px` SVG bus lines pass **behind** opaque ping pills (`wg0 · 4 ms ✓`, `auto · 19 ms ✓`, `Skipped`, `Timeout ✗`) and terminate in explicit directional arrowheads (`▸` / `▾`) entering every next hop and the final egress terminator — horizontal on Desktop, **smooth curved cubic Bezier connectors** (replacing sharp 90° orthogonal elbows) across row-1 → row-2 lane transitions in `WrappingPatchbay` (`2-Lane Tablet Wrap` & multi-row desktop), and top-to-bottom vertical arrows on Mobile.
   - **Animated Hop Reorder & Live Transit Motion (`S06`):** Reordering hops uses an elevated drag-reorder ghost card (`#171721`, `1px solid #9D86FF`, `--motion-drag-lift: 150ms cubic-bezier(0.16, 1, 0.3, 1)`), a dashed `#9D86FF` destination drop-slot highlight, smooth cubic Bezier curve reflow (`--motion-bezier-reflow: 240ms cubic-bezier(0.22, 1, 0.36, 1)`), and animated transit pulse/packet keyframes (`--motion-transit-pulse: 1400ms linear infinite`, `220ms` hop stagger) along the Bezier connectors (instant static fallback under `prefers-reduced-motion: reduce`).
3. **Subscription Delivery Hero Card (`S10` / `P01`) & 5-Step IP Rotation Track (`S12`):**
   - `SubscriptionDeliveryCard` mirrors Finity's signature hero card using `--bg-hero-gradient` + `--border-hero-gradient`, split-weight traffic quota readout, white-backed `160×160` QR frame (`480px` right Subscription Delivery Drawer), and pill format switcher (`VLESS | sing-box | Clash | HTML | JSON` + `?format=xray`/`xray-json` note/links).
   - `RotationStepper` highlights the active stage in `#5B40DF → #6D4FF2` with `old → new` `JetBrains Mono` IP diff and persistent `Rollback Rotation` guard.

---

### 4.3 FigCraft v5 Blueprint (`01 · Art Direction` through `05 · Responsive & States`)

In FigCraft (`--control 47911`), the v5 design system tokens, Brand Logo Spec, typography (`Space Grotesk` + `Quicksand` + `JetBrains Mono`), vector icons, components, and Phase C–F screens use the updated `Waygate / Tokens` collection across five structured pages:

#### FigCraft Page & Token Setup (v5)
- **Variable Collection (`Waygate / Tokens` — `VariableCollectionId:1`):** `Dark` mode bound variables covering all obsidian surfaces (`#07070A` → `#171721`, `#0D0D14`), accessible text (`#F8FAFC`, `#A0A4B8`, `#8B8FA3`), borders (`rgba(255,255,255,0.08)`, `#626780`), electric violet / mint-teal / soft-orchid accents (`#7B61FF`, `#8B6EFF`, `#9D86FF`, `#4730B8`, `#5B40DF`, `#6D4FF2`, `#18123A`, `#4FD1C5`, `#D67BE8`), semantic status & tints, diagonal hatch strokes, diff/syntax highlights, and motion tokens.
- **Number Variables (100% `4px`-grid compliant):** `space/1` (`4`), `space/2` (`8`), `space/3` (`12`), `space/4` (`16`), `space/5` (`20`), `space/6` (`24`), `space/8` (`32`), `radius/sm` (`8`), `radius/md` (`12`), `radius/lg` (`16`), `radius/xl` (`20`), `radius/pill` (`9999`).
- **Text Styles:** **`Space Grotesk`** (`KPI/32`, `Display/24`, `Heading/16 Display`) + **`Quicksand`** (`Heading/16`, `Body/14`, `Body/14 Medium`, `Table/13`, `Table/13 Medium`, `Meta/12`, `Header/11`) + **`JetBrains Mono`** (`Mono/13`, `Mono/12`, `Code/13`).
- **Brand Logo & Icons (`vector.create`):** Minimalist `W-Ribbon` **Brand Logo Spec** (`20px`, `32px`, `64px`, `128px` in `#F4F4F8` monochrome & `#7B61FF → #4FD1C5` gradient + horizontal/stacked `Space Grotesk` lockups + favicon + clearspace) alongside `37+` reusable `16×16` and `20×20` vector icon components inside `00 · Icons` (including `Icon/Nav*`, `Icon/Status*`, `Icon/CoreXray` solid Project X `C4` pinwheel, `Icon/CoreHaproxy` centered `1→2` fork without `L4`, `Icon/Probe`, `Icon/Rollback`, `Icon/ArrowUpRight`).

#### Delivered Artboards (`Page 01: 01 · Art Direction` through `Page 05: 05 · Responsive & States`)
1. **`Page 01 · 01 · Art Direction`:**
   - **`Phase C · Visual Direction Comparison (A / B / C / D)`:** Side-by-side visual specimens for Direction A (*Slate Patchbay*), Direction B (*Swiss Schematic*), Direction C (*Graphite Workbench*), and Direction D (*Obsidian Gradient Bento*) paired with the 4-way weighted evaluation matrix (`4.80` vs `4.40` vs `3.45` vs **`4.95`**).
   - **`Phase C · Obsidian Gradient Bento Moodboard (Direction D)`:** Surface ladder (`#07070A` → `#171721`), 5 purposeful gradient swatches + `--bg-kpi-active-gradient` (`#4730B8 → #5B40DF`) & `IN CHART` pill (`#18123A`), `45°` SVG hatch swatches, **`Space Grotesk` + `Quicksand` + `JetBrains Mono`** (`192.0.2.10`, `2001:db8:10::1`, `fd00:db8::2`), `waygate` Brand Logo Spec, and signature component specimens (`KPICard` `IN CHART`, `MetricAreaChart` with diagonal hatch/baseline/comparison tooltip, `BentoDrillButton ↗`, `InsetMiniTile`, `ProportionalBar`, curved Bezier `TransitPatchbay`, `RotationStepper`).
2. **`Page 02 · 02 · Foundations & Icons` & `Page 03 · 03 · Components`:**
   - `02 · Foundations & Icons`: Bound variable matrix, gradient paint styles, `Space Grotesk` + `Quicksand` + `JetBrains Mono` type scale, Brand Logo Spec (`20/32/64/128px` monochrome + gradient + lockups + clearspace), `1440 → 1024 → 390` shells, and `37` reusable vector icon components in `00 · Icons`.
   - `03 · Components`: `component.createSet` library covering `AppShell` (`FloatingIconRail` as sole primary section nav + streamlined `TopPillNavBar` with compact `waygate` mark, active context pill, `Search ⌘K`, `SSEHealthPill`, unclipped Bell `2`, `Admin` chip — zero `DomainTrack`), `NotificationsCenter` (desktop `380–420px` popover + mobile bottom sheet + empty state), strictly centered `Button` & `32×32` `Btn/Close` (`16×16` `Icon/Close` at `(8,8)`), `StatusBadge`, `IngressProtocolBadge` & `IngressConfigForm`, `DataTable` (`TwoLineEntityCell` + inline load meter + expandable User rows), `KPICard`, `BentoDrillButton`, `InsetMiniTile`, `ProportionalBar`, non-overlapping `SubHeaderStrip`, `MetricAreaChart`, `SegmentedQuotaBar`, `RingGauge`, `CodeDiffWorkbench`, `TransitPatchbay` / `WrappingPatchbay` (smooth curved cubic Bezier connectors + `ProbeRow` without latency bar), `RotationStepper`, and `SubscriptionDeliveryCard` (`480px` drawer).
3. **`Page 04 · 04 · Core Screens (Desktop)` & `Page 05 · 05 · Responsive & States`:**
   - **`S00 · App Boot & Session Loading` (`1440×900` + Mobile/Error variant):** Obsidian canvas with subtle violet/teal glow, centered `waygate` Brand Mark + `Space Grotesk` wordmark, thin gradient progress bar, boot status (`Connecting to control plane…` → `Verifying session…`), `GET /api/v1/health` → `GET /api/v1/auth/me` gate, plus `Control plane unreachable · Retry` error state.
   - **`S01 · Sign In` (`1440×900`):** Focused obsidian auth card (`W-Ribbon` mark + `Space Grotesk` wordmark, zero `HealthFooter`).
   - **`S03 · Cluster Overview` (`1440×900`):** Streamlined `TopPillNavBar` (no `DomainTrack`), `SubHeaderStrip`, 4-card KPI strip (`IN CHART`), tabbed `MetricAreaChart`, `Live Fleet`, `RingGauge`, `Notifications Center` Popover/Drawer showcase (`All | Firing | System`).
   - **`S05 · Node Detail & Core Config Workbench` (`1440×1040`):** Clean non-overlapping `SubHeaderStrip` & `InfraSubContext` (`Nodes | Gateways | Providers`), `InsetMiniTile` status strip, `MetricAreaChart`, and calm flat `#0D0D14` `CodeDiffWorkbench` (`[REDACTED]`).
   - **`S06 · Chains` (`1440×900`, Tablet `1024×768`, Mobile `390×844` + `Live Transit & Hop Reorder Motion`):** Inventory `DataTable`, flat `TransitPatchbay`, `ProbeRow` RTTs without latency progress bars, strictly centered `Btn/Probe Chain` (`"Probe Selected"`), smooth curved cubic Bezier connectors in `WrappingPatchbay`, and dedicated **`S06 · Chains — Live Transit & Hop Reorder Motion`** state (drag-reorder ghost card, destination drop-slot highlight, smooth Bezier curve reflow, animated pulse/packet keyframes).
   - **`S06b · Create Chain` (`1440×900`):** Centered `16×16` `Icon/Close` inside `32×32` `Btn/Close` + 1–16 hop composer.
   - **`S08 / S10 · Users & Subscriptions + 480px Delivery Drawer` (`1440×900`):** Expandable `▾`/`▸` nested Subscriptions + `480px` right **Subscription Delivery Drawer** (mobile accordion + `100vw` sheet).
   - **`S11 · Alerts & Incident Triage` (`1440×900`)** & **`S12 · IP Health & Staged Rotation` (`1440×960`)** & **`P01 · Public Subscription Portal` (`1280×800`)**.

---

## 5. References & Adopted Patterns

Direction D ("Obsidian Gradient Bento") synthesizes three concrete visual benchmarks while preserving `waygate`'s strict dark-first WCAG 2.1 AA contrast ratios (`>= 4.5:1` text, `>= 3.0:1` UI/graphics) and truthful SQLite/SSE/Xray/HAProxy backend semantics:

### 5.1 Reference Benchmark Matrix

| Reference | Source | Primary Strengths Adopted | Conscious Exclusions / Adaptations for `waygate` |
|---|---|---|---|
| **1. Finity — Crypto Dashboard** | Dribbble (`final_step_8.png`) | `#07070A` obsidian canvas, `#111118`–`#171721` bento geometry (`16px`/`20px` + `9999px` pills), `64px` floating icon rail + `60px` streamlined top bar, `#7B61FF`/`#4FD1C5`/`#D67BE8` palette, split-weight KPI numerals, `SegmentedQuotaBar`, `RingGauge`, hero gradient delivery card. | Rejects decorative `Orbitron` display fonts (uses `Space Grotesk` + `Quicksand` + `JetBrains Mono`), removes duplicate top-bar domain pills in favor of `FloatingIconRail`, rejects gradients behind tables/code diffs (`#0D0D14`/`#111118` flat wells), and shifts solid white-text CTA stops to `#5B40DF → #6D4FF2` (`5.18:1–6.47:1`). |
| **2. Monty — Simplifying Affiliate Management** | Behance (`final_step_37.png`) | Active chart-linked gradient KPI card with `IN CHART` pill and 2–3 row breakdown; tabbed `MetricAreaChart` with diagonal hatch on active comparison slice, horizontal baseline markers, and comparison tooltip with delta pill; clean sub-header with freshness timestamp and violet-gradient `Filters (N)` pill. | Adapts Monty's light-mode `#FFFFFF` shell into Direction D's dark obsidian ladder; darkens the active KPI gradient stops to `#4730B8 → #5B40DF` (`5.45:1–8.81:1`) and places `IN CHART` on `#18123A` (`17.70:1`) so breakdown rows never fail WCAG AA; binds breakdowns strictly to live `MetricsSummaryResponse` / `MetricsTimeseriesResponse` windows (never fabricated financial figures). |
| **3. Modern CRM Analytics Platform** | Behance (`final_step_52.png`) | Uniform circular `32×32px` `↗` top-right bento drill-down buttons; breadcrumb + title sub-header; subtle diagonal SVG hatch comparison band; compact inset summary mini-tiles and proportional horizontal bars inside bento cards; two-line entity cells with inline meters. | Adapts daylight `#F4F5F7` cards + neon lime accents into Direction D's dark `#111118`/`#0D0D14` + `#8B6EFF`/`#4FD1C5` palette; wraps `32×32px` `↗` buttons in `44×44px` hit areas on `<768px` touch screens; omits ornamental 3D sphere illustrations (`Pro Version`) in favor of real cluster diagnostics. |

### 5.2 Four Adopted Behance Patterns in Direction D

1. **Chart-Linked Gradient KPI Card (`IN CHART` — *Monty*):**
   - On `S03` Cluster Overview, the 4-card KPI bento strip marks whichever metric is currently plotted in `MetricAreaChart` (default: `Throughput` `64.6 Mbps`) with `--bg-kpi-active-gradient` (`linear-gradient(135deg, #4730B8 0%, #5B40DF 100%)`), a crisp top-right `IN CHART` pill (`#18123A`, `#FFFFFF` `17.70:1`), split-weight integer/unit typography, semantic delta pill (`↑ +14.2%` `#34D399` on `#102C26`), and a 3-row historical/status breakdown (`15m avg / 1h avg / 24h avg` in `#EDE9FE`, `5.45:1–7.42:1`). Clicking any KPI card or chart metric tab dynamically shifts the `IN CHART` state and rebinds the chart series.
2. **Tabbed Telemetry Chart with Diagonal Hatch, Baseline Markers & Comparison Tooltip (*Monty* + *Modern CRM*):**
   - `MetricAreaChart` embeds pill-tab metric selectors (`CPU % | Net Throughput | Active Users | RAM`) inside the chart header. The active or divergent comparison window (`e.g., 17:30–17:54 UTC` vs. trailing `24h` baseline) uses a subtle `45°` diagonal SVG `<pattern>` hatch (`--hatch-pattern-violet` / `--hatch-pattern-teal`) paired with horizontal dashed baseline rules (`1px dashed rgba(160,164,184,0.35)` + `Mono/12` label) and a floating `#171721` comparison tooltip displaying current vs. baseline values and a semantic delta pill (`↑ +24.0% vs baseline`). Because the hatch encodes active/divergent regions via geometry rather than hue alone, it improves WCAG 1.4.1 color-vision deficiency (CVD) safety.
3. **Uniform Top-Right `↗` Bento Drill-Down Controls & Clean Sub-Header Strip (*Modern CRM* + *Monty*):**
   - Every navigable bento card mounts a uniform `32×32px` circular `BentoDrillButton` (`↗`, `Icon/ArrowUpRight`, expanded to `44×44px` touch target on mobile) in its top-right header (`Nodes ↗`, `Chains ↗`, `Alerts ↗`, `IP Lifecycle ↗`, `Subscriptions ↗`) with an explicit `aria-label` describing the destination route.
   - Above the bento grid, screens open with a quiet `SubHeaderStrip`: breadcrumb (`Overview > Cluster Overview`), `Display/24` page title, live freshness caption (`Updated 17:54:15 UTC · SSE Live 15s`), and right-aligned pill controls featuring the violet-gradient `Filters (N)` trigger (`--accent-cta-gradient` when filters are active), time-window chips (`1h | 6h | 24h | 7d`), and primary CTA (`+ Add Node`).
4. **Inset Mini-Tiles, Proportional Horizontal Bars & Two-Line Entity Cells (*Modern CRM* + *Monty*):**
   - Complex bento cards nest recessed `#0D0D14` `12px`-radius **`InsetMiniTile`** summaries (e.g., `In Sync: 3` | `Drifted: 1`, or `1 Critical` | `1 Warning`) and **`ProportionalBar`** horizontal ratio tracks (`Xray 75%` / `HAProxy 25%`, `Reachable 92%` / `Failed 8%`) with right-aligned `tabular-nums` percentages.
   - `Live Fleet`, `Nodes`, `Subscriptions`, `Alerts`, and `IP Health` lists/tables use **`TwoLineEntityCell`** (line 1: primary entity name in `Table/13 Medium` `#F8FAFC`; line 2: monospace RFC 5737 IPv4/wg0 or UUID in `Mono/12` `#A0A4B8`, e.g., `edge-eu-01` / `192.0.2.10 · wg0 10.250.0.10`) alongside compact `4px` inline health/load meters—keeping dense tables calm and flat on `#111118`.
