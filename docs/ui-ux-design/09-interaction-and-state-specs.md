# 09 — Interaction & State Specifications (Phase F — v5 Visual Refinement)

**Design Direction:** Direction D — *"Obsidian Gradient Bento"* (`64px` floating `FloatingIconRail` capsule as **sole primary section navigation** with `20px` radius & toggleable `220px` flyout; streamlined `60px` sticky `TopPillNavBar` with compact `waygate` mark, active section/context pill, `Search ⌘K`, `ActiveRotationChip`, `SSEHealthPill`, `Notifications` Bell (`2`) opening `Notifications Center`, and `Admin` chip — zero duplicate `DomainTrack`; `#07070A` canvas with `--bg-canvas-glow`; `#111118`–`#171721` bento panels with `16px`/`20px` radii; `#0D0D14` calm flat input/diff wells; `#5B40DF → #6D4FF2` CTA gradients; `#8B6EFF`/`#9D86FF` violet; `#4FD1C5` mint-teal; `#D67BE8` orchid; **`Space Grotesk`** + **`Quicksand`** + **`JetBrains Mono`**)  
**Language:** 100% English UI copy, error messages, tooltips, and banners  
**Synthetic Data Policy:** Strictly RFC 5737 (`192.0.2.0/24`, `198.51.100.0/24`, `203.0.113.0/24`), RFC 3849 (`2001:db8::/32`), ULA (`fd00:db8::/48`), RFC 1918 (`10.250.0.0/24`), and `example.com`.

This specification defines deterministic UI behavior across all **13 required interaction and state dimensions**, grounded in Waygate's real HTTP status taxonomy, SSE protocol, background collector cadence, WCAG 2.1 AA contrast & `forced-colors` / `prefers-reduced-motion` rules, and fail-closed backend invariants.

---

## 1. Initial Loading (`S00` App Boot & Route Hydration)

### 1.1 `S00 · App Boot & Session Loading` (`/api/v1/health` → `/api/v1/auth/me`)
- **Trigger:** First cold browser navigation to any `admin_listen` route (`/`, `/nodes`, `/chains`, etc.).
- **Sequential Probe:** `GET /api/v1/health` → `GET /api/v1/auth/me`.
- **Visual Presentation (`S00`):**
  - Before `/health` and `/auth/me` resolve, render **`S00 · App Boot & Session Loading`** on the `#07070A` obsidian canvas with `--bg-canvas-glow` (no `FloatingIconRail` or `TopPillNavBar` flashed to unauthenticated visitors):
    - Centered stacked `waygate` lockup (`W-Ribbon` Brand Mark + **`Space Grotesk`** `waygate` wordmark), a thin Direction D gradient progress bar (`#7B61FF → #4FD1C5`), and two-phase boot status (`"Connecting to control plane…"` → `"Verifying session…"` in `Quicksand` `#A0A4B8`).
    - Once `GET /api/v1/health` resolves, display a subtle bottom build badge (`Healthy · v1.4.2 · embedded`) on `S00`.
  - Once `/auth/me` returns `200`, hydrate `admin` + in-memory `csrf_token`, open `GET /api/v1/events/stream`, and mount the **Authenticated Bento Shell Skeleton**:
    - `64px` `FloatingIconRail` capsule (`#0E0E15`, `20px` radius, sole primary section nav, static `20×20` icons immediately interactive—no shimmer on static navigation icons).
    - `60px` streamlined sticky `TopPillNavBar` (`#0E0E15`, compact `waygate` logo + active section/context pill + `Search ⌘K` + neutral `#171721` placeholder pills for `SSEHealthPill` and `Notifications` Bell until `/metrics/summary` resolves).
    - `<main id="main-content" tabindex="-1">` configured with `scroll-padding-top: 76px` (`scroll-margin-top: 76px` on section headings) so sticky `60px` `TopPillNavBar` never obscures scrolled anchors or keyboard focus.
    - Main canvas renders **geometry-matched bento skeletons** (`#171721` subtle `1.2s` linear-fade shimmer, disabled immediately under `@media (prefers-reduced-motion: reduce)` where static `#171721` blocks display instead):
      - `S03` Overview: Row 1 asymmetric `3 + 6 + 3` `20px`-radius bento skeletons (`KPI` card + `MetricAreaChart` frame + `Hero` card); Row 2 `5 + 3 + 4` `16px`-radius bento skeletons (`4 × 12px`-rounded `Live Fleet` pill rows + `RingGauge` ring placeholder + `Recent Alert Transitions` pill rows).
      - `S04` / `S08` / `S10` / `S14` Tables: Fixed `#171721` `40px` header row immediately visible inside `16px` `#111118` bento frame + `8 × 36px` flat placeholder rows matching exact column widths.
      - `S05` Node Detail: Non-overlapping `SubHeaderStrip` + `InfraSubContext` skeleton + `2×2` `200px`-tall `MetricAreaChart` bento skeletons (or flat `#0D0D14` `CodeDiffWorkbench` dual-pane skeleton on `?tab=config`).
- **Routing Outcome:** If `/auth/me` returns `401`, store `location.pathname + location.search` in memory (`returnUrl`) and redirect cleanly to `/login` (`S01` — clean auth card with **no** `HealthFooter`).

### 1.2 `S00` Boot Connection Error State (`Control plane unreachable · Retry`)
- **Trigger:** `GET /api/v1/health` fails with a network timeout, connection refused, or `502`/`503` response.
- **Visual Presentation:** `S00` keeps the centered `#111118` obsidian bento boot card (`1px solid rgba(248,113,113,0.32)` rim), halts the gradient progress bar, displays `Icon/StatusCrit` (`#F87171`) + **`"Control plane unreachable"`** (`Space Grotesk` `Heading/16`) + concise diagnostic message (`"Unable to reach waygated at admin_listen. Verify the service is running or check your WireGuard/SSH tunnel."` in `Quicksand` `#A0A4B8`), and presents a primary **`Retry`** pill CTA (`--accent-cta-gradient`, `min-height: 44px` on mobile) that re-triggers `GET /api/v1/health` → `GET /api/v1/auth/me`.

---

## 2. Loading / Async In-Flight States

Waygate performs long-running synchronous and mTLS-proxied operations with explicit backend timeouts. Each must communicate realistic wait bounds and lock conflicting mutations without freezing unrelated navigation:

| Operation | Endpoint & Backend Bound | UI In-Flight Behavior | Timeout / Failure Recovery |
|---|---|---|---|
| **Config Save & Apply** (`S05?tab=config`) | `PUT /api/v1/nodes/{id}/config` (`apply: true`, detached `30s` timeout) | Primary pill CTA (`#5B40DF → #6D4FF2`) shifts to `"Applying to node (up to 30s)…"` with inline `16px` `#FFFFFF` spinner (static `Icon/StatusInfo` under `prefers-reduced-motion: reduce`); flat `#0D0D14` editor wells lock (`disabled`) to prevent mid-flight drift; `TopPillNavBar` status chip reads `Syncing edge-fra-01…`. | On `200` with `applied: false` and `apply_error`, transition immediately to §10 Detached Apply Error `InlineAlertBanner`. |
| **Node Sync / Core Restart** (`S04`, `S05`) | `POST /api/v1/nodes/{id}/sync` or `/restart` (blocks up to `60s`) | Row/header pill button shows inline spinner + `"Syncing…"` / `"Restarting…"`; sibling destructive actions on that node (`Delete`, `Reboot`, `Rotate IP`) disable (`opacity: 0.45`) until settled; other nodes remain actionable. | On `502 node_unreachable` or `60s` timeout, restore buttons and surface verbatim backend `error` in node `InlineAlertBanner`. |
| **Users Row Lazy Expansion (`S08` / `S10`)** | `GET /api/v1/subscriptions?user_id={id}` | Clicking a user row (`▸` → `▾`) opens the nested `#0D0D14` sub-panel immediately with 2 flat shimmer rows while fetching owned subscriptions; renders empty prompt (`+ Add Subscription`) or inline `Retry` banner on error without collapsing the row. | Expanding another user caches prior rows in memory until mutated (`POST`/`PATCH`/`rotate-token`). |
| **Chain Probe & Live Transit / Hop Reorder Motion** (`S06`) | `POST /api/v1/chains/{id}/probe` & interactive hop reorder | `Btn/Probe Chain` (`"Probe Selected"`, strictly centered label) enters `"Probing hops…"` state; `TransitPatchbay` / `WrappingPatchbay` smooth curved cubic Bezier connectors (`1.5px` behind opaque ping pills) animate a `6px` `#4FD1C5`/`#9D86FF` transit pulse/packet loop (`--motion-transit-pulse: 1400ms linear infinite`, `220ms` hop stagger). During hop reorder (`Move Up`/`Move Down` or drag-reorder), the dragged capsule renders as an elevated ghost (`opacity: 0.92`, `scale(1.02)`, `1px solid #9D86FF`), destination drop slot highlights (`1.5px dashed #9D86FF` on `--accent-tint`), and Bezier curves reflow smoothly (`--motion-bezier-reflow: 240ms cubic-bezier(0.22, 1, 0.36, 1)`). Under `prefers-reduced-motion: reduce`, renders static `#9D86FF` highlights and `"Probing…"` text. | `ProbeRow` renders `ChainProbeResult` per-hop `rtt_ms` (`Mono/12` `tabular-nums`, **no latency progress bar underneath**), `ok`, `skipped`, or failing hop `target` + `error`. |
| **Chain Create / Save & Reconcile** (`S06b`, `S06`) | `POST /api/v1/chains` (`S06b`) or `PATCH /api/v1/chains/{id}` (`S06` edit) | Blocking `InlineAlertBanner` / overlay inside composer: `"Validating graph & reconciling affected nodes (egress-first)…"` disabling composer edits until reverse-topological apply completes. | On `409`/`502`, displays **Rollback Confirmed** `InlineAlertBanner` (§6, §10) and preserves operator's draft edits in `S06b`. |
| **IP Rotation Cutover** (`S12`) | `POST /api/v1/ip/rotations/{id}/cutover` | `RotationStepper` step `3. Cutover` highlights with `#5B40DF → #6D4FF2` active pill ring (`cutting_over`), locking `Plan`/`Gate`/`Verify` buttons and displaying `"Allocating IP, updating DNS records, and reconciling cluster…"`. | Transitions to `verifying` on success, or highlights `#B91C1C` `Rollback Rotation` if cutover/reconcile fails. |
| **SQLite Backup** (`S17?tab=system`) | `POST /api/v1/system/backup` | Primary pill reads `"Creating VACUUM INTO snapshot…"` while streaming `application/octet-stream` Blob; triggers browser save as `waygate-backup.db`. | Re-enables button on download completion or shows `500` `InlineAlertBanner` if stream aborts. |

### 2.1 `Notifications Center` Popover / Drawer Interactive States (`Global Shell`)
- **Trigger & Open/Close Behavior:** Clicking the `TopPillNavBar` **Notifications** Bell button (`overflow: visible`, unclipped `2` unread badge) toggles `NotificationsCenter` (`380–420px` floating popover on Desktop/Tablet; `100vw` bottom sheet/drawer on Mobile). Pressing `Escape`, clicking outside (on Desktop/Tablet), or clicking the strictly centered `32×32px` `Btn/Close` (`16×16` `Icon/Close` at `(8, 8)`) closes the surface and restores focus to the Bell button.
- **Filter Tabs (`All | Firing | System`):**
  - `All`: Shows firing `alert_events` (`node_unreachable`, `ip_probe_failed`) sorted newest first, interleaved with active/recent `ip_rotations` (`Rotation #14 · Verifying`) and `node_status` config sync events.
  - `Firing`: Filters strictly to `alert_events` with `state === "firing"`.
  - `System`: Filters to `ip_rotations` jobs and `node_status` control-plane actions (`config_apply`, `sync`, `restart`).
- **In-Place Actions:**
  - `Mute 1h`: Opens scoped mute confirmation / fires `POST /api/v1/alerts/mutes` (`preset: "1h"`), updating card state to `Muted` without closing the popover.
  - `Inspect`: Closes popover and navigates directly to `/nodes/:id` (`S05`), `/ip-lifecycle?tab=rotations` (`S12`), or `/alerts` (`S11`).
  - Footer: `View all in Alerts ↗` (`S11`) and `Notification Settings` (`S17?tab=telegram`).
- **Live SSE Sync & Empty State:** Incoming `alert_transition` events update the Bell badge count and prepend/resolve items in place; when `0` active alerts/system items match, renders `"All clear · No active alerts"` with emerald `Icon/StatusOk`.

---

## 3. Empty States (Zero Fake Metrics, Clear Primary CTA)

Empty states occur both on fresh installations (`0` records) and when active filters match nothing. Every empty state strictly forbids fabricated metrics, fake chart curves, or placeholder sample nodes:

| Screen / Context | Empty Condition | Visual Layout & English Copy | Primary / Secondary CTA |
|---|---|---|---|
| **`S03` Cluster Overview** (Fresh Cluster) | `nodes.length === 0` | Bento KPI cards display exact zeros (`0 / 0 Nodes`, `0 Active Subs`, `0.0 / 0.0 Mbps`, `0 Alerts`), `MetricAreaChart` and `RingGauge` show clean empty grid frames with zero fabricated data points/slices. Centered `#111118` `20px` bento panel: `"No nodes registered yet"` / `"Add your first Xray or HAProxy host running waygate-agent to begin monitoring and routing traffic."` | Primary: `+ Add Node` (`#5B40DF → #6D4FF2` pill opening `S04` drawer); Secondary: `Configure Providers` (`S13`). |
| **`S04` Nodes Inventory** (Filter Empty) | `nodes.length > 0` but search/enabled filter returns `0` | `"No nodes match your current filter"` (`enabled=false` or query `"tokyo"`). | Primary: `Reset Filters`. |
| **`S06` Chains** | `chains.length === 0` | `"No traffic chains configured"` / `"Compose a 1–16 hop chain linking managed nodes and external gateways."` (If `nodes.length === 0`, warn `"Add at least one enabled node first"` and link to `S04`.) | Primary: `+ Create Chain` (opens `S06b`; disabled with helper link if 0 enabled nodes). |
| **`S07` External Gateways** | `gateways.length === 0` | `"No external gateways registered"` / `"Add VLESS, VMess, Trojan, Shadowsocks, SOCKS5, HTTP, or WireGuard upstream endpoints for chain egress."` | Primary: `+ Add Gateway`. |
| **`S08` Users Directory** | `users.length === 0` | `"No VPN users yet"` / `"Create a user account and optional initial subscription to issue client links."` | Primary: `+ New User`. |
| **`S11?tab=events`** (`state=firing`) | `0` firing alerts | Healthy emerald checkmark bento panel (`#102C26` tint + `#34D399` glyph): `"All clear — no alerts are currently firing"` (`0` firing across `N` enabled nodes). | Secondary: `View Resolved Events` or `Review Alert Rules`. |
| **`S11?tab=mutes`** | `0` active mutes | `"No active alert mutes"` / `"Muted rules or nodes appear here until their duration expires or the alert resolves. Expired mutes are not retained here; inspect Audit Log for mute history."` | Primary: `+ Create Mute`; Secondary: `Open Audit Log` (`S14`). |
| **`S14` Audit Log** (Filter Empty) | `GET /audit` returns `[]` under filter | `"No audit events matched these filters"` (echoing active `actor` / `action` / `target_kind` / `target_id`). | Primary: `Clear All Filters`. |

---

## 4. Normal / Populated State (Realistic Cluster Baseline)

- **Specimen Cluster State (`S03`–`S17`):**
  - **Nodes (`S04`, `S05`):** 4 fleet nodes (`edge-eu-01` `haproxy` `192.0.2.10` `In Sync` `Up`; `core-de-02` `xray` `198.51.100.42` `In Sync` `Up`; `exit-us-03` `xray` `203.0.113.77` `Drifted` `Unreachable`; `relay-jp-04` `xray` `198.51.100.88` `In Sync` `Degraded`), `wg0` mesh on `10.250.0.11–14:9223`.
  - **Chains (`S06`) & Gateways (`S07`):** 2 chains (`eu-relay-exit`: `relay-nl-02 [haproxy]` → `edge-fra-01 [xray · TERM]` → `gw-exit-us [vless]`; `us-direct`: `exit-us-03 [xray · TERM]` → `Direct Egress`).
  - **Users (`S08`–`S10`):** 48 active users (`34` online in last `60s`), `62` active subscriptions out of `68` total (`68 total · 48 active users`), live `connected_ip` (`192.0.2.214`) visible on online profiles, `SubscriptionDeliveryCard` serving 5 API formats + `?format=xray`/`xray-json` + `#FFFFFF`-backed `qr_svg`.
  - **Telemetry & SSE (`S03`, `AppShell`):** `TopPillNavBar` `SSEHealthPill` displays `Live · 15s` with steady `#34D399` dot; `metric_tick` updates split-weight KPIs, `MetricAreaChart` (`#8B6EFF` solid CPU + `#4FD1C5` dashed `4 3` throughput), `RingGauge` fleet split, `SegmentedQuotaBar`, and `Live Fleet` `#171721` pill rows cleanly in place via `tabular-nums` without shifting bento geometry or resetting scroll.

---

## 5. Partial Data & Graceful Degradation

The UI never crashes on `null` optional fields or partial backend/agent failures; every missing piece degrades explicitly:

| Scenario | Backend Condition | Exact UI Rendering & Mitigation |
|---|---|---|
| **Agent Unreachable for `hostinfo` (`S05?tab=host`)** | Node is `enabled: true` in SQLite, `GET /nodes/{id}/detail` succeeds, but `GET /nodes/{id}/hostinfo` returns `502 node_unreachable`. | `Overview`, `Config`, `Chains`, and `IP` tabs remain 100% functional from DB state. `Host Diagnostics` tab renders a partial-degradation `InlineAlertBanner`: `"Live host telemetry unavailable — waygate-agent at https://10.250.0.11:9223 returned 502: <error>"` + `Retry Host Info` pill button. |
| **Live Deployed Config Fetch Error (`S05?tab=config`)** | `GET /nodes/{id}/config` returns `200` with `deployed_fetch_error != ""` (`deployed_config: ""`, `in_sync: false`). | Left flat `#0D0D14` pane (*Saved / Candidate Rendered Config*) remains editable and validatable; Right `#0D0D14` pane (*Live Deployed Config*) displays warning box: `"Could not fetch live deployed config from agent: <deployed_fetch_error>. Sync status cannot be confirmed."` |
| **Unbound Cloud/DNS Providers (`S05`, `S12`)** | `ip_provider_id == null` or `dns_provider_id == null`. | Node Detail shows `IP Provider: Unbound (Manual)` and `DNS Provider: Unbound`. `Reboot VM` and automated `allocate_ipv4` in `S12` are disabled with helper text `"Requires an IP provider with allocate/reboot capability"`, while **manual IP entry** (`new_ipv4`) in `S12` Staged Rotation stays enabled. |
| **Unlimited Quota / Never-Expiring Subscription (`S08`–`S10`, `P01`)** | `traffic_limit_bytes == 0`, `expire_at == null`, `last_reset_at == null`. | Render `42.8 GiB / Unlimited` (`SegmentedQuotaBar` shows neutral `#171721` slots without a misleading `100%` warning bar), `Expires: Never`, `Last Reset: —`. |
| **Unprobed External Gateway (`S07`)** | `last_probe_at == null`, `last_probe_ok == null`. | Status column renders muted `StatusBadge` `Not Probed` (`#A0A4B8` on `#1B1C26`), RTT `—`, Egress IP `—`, and highlights `Probe` action. |
| **Empty `last_seen_at` on Newly Added Node (`S04`, `S05`)** | `last_seen_at == null` before first `15s` collector tick. | `StatusBadge` reads `Pending First Poll` (`#60A5FA` on `#18263D`) rather than `Unreachable` until first poll completes or fails. |

---

## 6. API & Network Error States

Centralized response handling across all 71 `/api/v1/*` routes ensures consistent, actionable error recovery via `InlineAlertBanner`, `ConfirmDialog`, and persistent error `ToastNotification`s (`360px`, `16px` radius, `#171721`):

| HTTP Status & `code` | Trigger Scenario | Exact UI Handling & Recovery Path |
|---|---|---|
| **`401 unauthorized`** | Session expired or revoked while using `S03`–`S17`; or wrong credentials/TOTP on `S01`/`S02`/`S15`/`S16`. | **Global Session Loss (non-auth endpoints):** Close SSE, clear in-memory `csrf_token`, save `returnUrl`, redirect to `/login` (`S01`) with info `InlineAlertBanner` `"Your session expired. Sign in again to resume."` **Auth/Step-up Modal (`S01`, `S02`, `S15`, `S16`):** Keep modal/form open, show `"Invalid username or password"` / `"Current password or TOTP code is incorrect"`. |
| **`403 csrf_failed`** | Stale `X-Waygate-CSRF` token after concurrent session rotation or tab drift. | Automatically perform **one** silent `GET /api/v1/auth/me` refresh to obtain current `csrf_token` and retry the user's mutation once; if `403` persists or `/auth/me` fails with `401`, prompt re-sign-in (`S01`). |
| **`404 not_found`** | Deep link to deleted node `/nodes/99`, user `/users/99`, or chain `?chain=99`. | Render scoped empty/not-found bento card inside main canvas (`"Node #99 was not found or has been deleted"`) with primary pill CTA `Back to Nodes`. |
| **`409 conflict` / `subscription_inactive`** | Deleting node/gateway referenced by chain (`ON DELETE RESTRICT`); deleting built-in alert rule; self-delete or last-admin delete; invalid rotation state transition; previewing inactive sub (`GET /subscriptions/{id}/subscription`). | Show contextual `#FBBF24`/`#F87171` `InlineAlertBanner` / `ConfirmDialog` preserving user state: e.g., `"Cannot delete node edge-fra-01 — referenced by 2 chains (eu-relay-exit, direct-fra). Remove it from those chains first."` On `subscription_inactive`, `SubscriptionDeliveryCard` renders status summary + `Enable Subscription` / `Reset Traffic` pill CTA. On rotation `409`, auto-refetch `GET /api/v1/ip/rotations` to sync latest state. |
| **`413 payload_too_large`** | Config/template body exceeds `1 MiB` (`1048576` bytes). | Pre-submit client byte counter blocks submission above `256 KiB` (templates) / `1 MiB` (raw); if server returns `413`, display exact byte-limit `InlineAlertBanner` without clearing `#0D0D14` editor text. |
| **`415 unsupported_media_type`** | Missing `Content-Type: application/json`. | Prevented globally by centralized API client injecting `Content-Type: application/json` on all JSON mutations; if triggered, surface persistent diagnostic error `ToastNotification`. |
| **`422 unprocessable_entity`** | `sub_listen` `?format=singbox` (or preview) hits an incompatible active endpoint transport. | Display inline warning `InlineAlertBanner` on `Sing-Box` pill tab in `S10` and `P01`: `"Sing-Box config cannot be generated for one or more active endpoint transports. Use VLESS, Clash, or Xray JSON instead."` |
| **`429 rate_limited`** | Login/TOTP (`10/min/IP`), Security Webhook (`30/min`), or Subscription listener (`60/min`) throttled. | Parse `Retry-After` response header (fallback `60s`), disable submit pill CTA, announce once in `role="alert"`, and render live 1-second countdown (`"Too many attempts. Try again in 38s."`). |
| **`502 bad_gateway` / `node_unreachable` / `gateway_probe_failed` / `ip_rotation_failed`** | Agent mTLS unreachable/timeout (`hostinfo`, `sync`, `restart`), gateway probe failure, or IP rotation `verify` failure. | Surface verbatim backend `error` in the active node/probe/rotation bento panel; keep form/state intact and offer `Retry` (or `#B91C1C` `Rollback Rotation` on `ip_rotation_failed`). |
| **`503 service_unavailable` / `auth_busy`** | Argon2id semaphore saturated (`4` slots/`2s`), SSE `64`-client cap hit, or Telegram/webhook disabled. | On `auth_busy`: preserve credentials on `S01` and show `"Authentication service is busy — please retry in a moment."` On SSE `503`: switch `TopPillNavBar` `SSEHealthPill` to `Polling Fallback` (§11). On `/notify/test` `503`: show `"Telegram notifications are disabled or missing bot token / chat IDs."` |

---

## 7. Client & Server Validation Errors

Every validated `FormField` validates early client-side (inside `12px`-radius `#0D0D14` wells with `aria-invalid="true"` + `aria-describedby` inline error `#F87171`) and maps server `400 bad_request` responses back to the offending field plus a top summary `InlineAlertBanner` when cross-field rules apply:

1. **Weak Admin Password (`S15`, `S16`):** Password `< 12` bytes, `> 1024` bytes, whitespace-only, or common weak pattern → inline error beneath field: `"Password must be 12–1024 characters and avoid common weak sequences."`
2. **`agent_addr` Public IP SSRF Rejection (`S04`, `S05`):** Entering `https://198.51.100.20:9223` or `http://10.250.0.11:9223` → inline error: `"Agent address must use https:// with a loopback, RFC 1918 private (e.g., 10.250.0.11), or ULA address — public IPs, paths, and query strings are rejected."`
3. **Gateway SSRF Private IP Rejection (`S07`):** Pasting a `vless://` or WireGuard config pointing to `127.0.0.1`, `10.250.0.11`, `100.64.0.1`, `fd00:db8::1`, or `host.internal`, or containing `dialerProxy` → inline error below `Raw Config`: `"External gateway rejected: target resolves to a private/loopback/reserved network or contains forbidden nested proxy keys."`
4. **Provider Metadata Secret-Key Guard (`S04`, `S05`):** Entering `api_token`, `token`, `secret`, `password`, or `private_key` in `ip_provider_meta` / `dns_provider_meta` → inline error: `"Secret keys (api_token, secret, password, private_key) cannot be stored in node metadata. Configure credentials in Providers instead."`
5. **Chain Graph & HAProxy Placement Rules (`S06b`, `S06`):**
   - `haproxy` placed after `TerminatingHopIdx`, as final hop, or immediately before a `kind: "gateway"` hop → prevented in `S06b` hop picker (disabled with explanatory badge) + flagged in real-time fail-closed placement validation preview and, if encountered on server `400`, highlights the exact `Hop N` row: `"HAProxy relays must sit strictly upstream of the client-terminating Xray hop and cannot precede a gateway or serve as egress."`
   - Duplicate `node_id` or `gateway_id` → prevented in picker + inline error `"Node edge-fra-01 is already used at Hop 0."`
   - Shared `(haproxy node, port)` with `sni_routing_mode: "off"` or colliding downstream SNIs → `InlineAlertBanner` linking to the conflicting chain/node config.
6. **Custom Subscription Page HTML XSS Rejection (`S17?tab=sub-page`):** Saving `custom_template_html` containing `<script>`, `onclick=`, `javascript:`, or `data:` URI → inline code-editor `InlineAlertBanner` citing verbatim sanitizer rejection reason and blocking save until corrected.
7. **Extended `client_transport` (`ws` | `grpc` | `httpupgrade`) Split (`S04` vs `S05?tab=config`):**
   - In `S04` Add Node `SlideOverInspector` (`POST /api/v1/nodes`), transport selector offers `xhttp` and `vision` natively, plus an info callout: *"Need WebSocket (`ws`), `grpc`, or `httpupgrade`? Create the node with `xhttp` or select it below to auto-apply via Core Config (`PUT /nodes/{id}/config`) after creation."*
   - In `S05?tab=config`, all 5 transports (`xhttp`, `vision`, `ws`, `grpc`, `httpupgrade`) are selectable directly via `GET /api/v1/cores` field metadata (`PUT /nodes/{id}/config`).

---

## 8. Disabled & Guarded States

Every disabled or protected state uses triple encoding (muted/lock `16×16` SVG glyph + opacity/hairline shift + explicit English tooltip or helper text—never silent unclickable controls):

| Resource / Control | Guard Condition | Visual Presentation & Behavior |
|---|---|---|
| **Disabled Node (`S04`, `S05`, `S06b`)** | `node.enabled === false` | Row renders muted `StatusBadge` (`Icon/StatusMuted` + `#A0A4B8` on `#1B1C26`). Excluded from `Hop 0` and chain hop pickers in `S06b` (listed under disabled optgroup `"Disabled — enable node before adding to chain"`). Disabling a node that is part of an enabled chain triggers `409` guardrail warning. |
| **Disabled User (`S08`, `S09`)** | `user.status === "disabled"` | `User` `StatusBadge` shows `Disabled` (`Icon/StatusMuted` + `#A0A4B8`). `S09` displays top `InlineAlertBanner`: `"User account is disabled — all owned subscriptions are suspended in Xray and unavailable on the public listener."` |
| **Expired / Limited Subscription (`S10`, `P01`)** | `status === "expired"` or `"limited"` or `"disabled"` | `Limited` uses amber badge (`#FBBF24` on `#2D2514`); `Expired` / `Disabled` use muted pill (`#A0A4B8` on `#1B1C26`). `SubscriptionDeliveryCard` (`S10`) shows `409` status explanation + `Reset Traffic` / `Extend Expiry` / `Enable` pill action rather than broken payload tabs. |
| **Built-In Alert Rule (`S11?tab=rules`)** | `rule.is_builtin === true` | Shows `Built-in` `Icon/Lock` pill badge. In Edit `SlideOverInspector`, `metric` and `operator` fields are read-only (`disabled` with lock icon `"Immutable on built-in rules"`), while `name`, `threshold`, `duration_sec`, `severity`, `enabled`, and `muted_until` remain editable. Row `Delete` pill is disabled (`opacity: 0.45`) with tooltip `"Built-in alert rules cannot be deleted"`. |
| **Self-Delete / Last-Admin Guard (`S16`)** | `admin.id === currentAdmin.id` OR `admins.length <= 1` | `Delete` action renders disabled (`opacity: 0.45`, `aria-disabled="true"`) with tooltip `"You cannot delete your own account"` or `"Cannot delete the last remaining administrator"`. |
| **Masked Secrets Lock (`S05?tab=config`)** | `secrets_masked === true` (default `reveal_secrets=false`) | Sensitive fields (`privateKey`, `shortIds`, gateway credentials) render literal `[REDACTED]` pills (`#FBBF24` on `#272038`, `9.32:1`) inside flat `#0D0D14` `Rendered` and `Deployed` config panes. `Copy Config` warns `"Secrets are masked as [REDACTED]. Reveal secrets first if you need a runnable copy."` Clicking `Reveal Secrets` re-fetches `?reveal_secrets=true` and displays an amber session-local banner (`"Unmasked secrets visible in memory — do not share screenshots"`). |

---

## 9. Success & Confirmation Feedback

High-consequence mutations require deliberate confirmation beforehand (`ConfirmDialog` `role="alertdialog"`, `20px` radius, `#171721`) and unambiguous outcome confirmation afterward:

1. **TOTP 2FA Enabled (`S15?tab=security`):**
   - Immediately upon `200` from `POST /api/v1/auth/totp/enable`, update in-memory `csrf_token`, then open a **blocking Recovery Codes `ConfirmDialog`** displaying all **8 one-time recovery codes** (`REC-01`..`REC-08` in `JetBrains Mono` inside `#0D0D14` `12px` grid), `Copy All`, `Download waygate-recovery-codes.txt`, and an unchecked acknowledgment box (`"I have saved these 8 recovery codes in a secure offline location"`). The `Done` primary pill stays disabled until checked (or `Copy All` / `Download` is clicked + acknowledged).
2. **Chain Created / Updated & Nodes Reconciled (`S06b` → `S06`):**
   - Upon `201`/`200` from `POST /api/v1/chains` (`S06b`) or `PATCH /api/v1/chains/{id}`, close `S06b`, select the chain on `S06`, and show emerald `InlineAlertBanner` (`#102C26` / `#34D399`): `"Chain eu-relay-exit saved — assigned entry port :10443 and reconciled all affected nodes in reverse topological order"` + `Probe Chain` quick pill.
3. **IP Rotation `completed` (`S12?tab=rotations`):**
   - Upon `POST /api/v1/ip/rotations/{id}/verify` returning `state: "completed"`, `RotationStepper` step `5. Complete` turns emerald (`#34D399` check), `TopPillNavBar` removes `ActiveRotationChip`, and summary bento card records `203.0.113.77 → 203.0.113.105` verified + IP failure counter reset.
4. **SQLite Backup Streamed (`S17?tab=system`):**
   - Upon `POST /api/v1/system/backup` completing Blob download of `waygate-backup.db`, `ToastNotification` confirms (`5000ms` auto-dismiss): `"Atomic SQLite snapshot (waygate-backup.db, 4.2 MiB) downloaded."`

---

## 10. Pending / Dirty / Unsaved Guard States

Operators must never silently lose raw config edits or misinterpret a DB-saved draft as live running node state:

| Pending / Dirty Condition | Trigger | Guard & Recovery Behavior |
|---|---|---|
| **Unsaved Raw JSON / HAProxy Config Edits (`S05?tab=config`)** | Local `#0D0D14` editor buffer differs from last loaded `core_config` / `config_template`. | `CodeDiffWorkbench` header displays amber `Unsaved Changes` dot; tab switching (`?tab=host`, etc.), route navigation, and `beforeunload` trigger a `ConfirmDialog` guard (`"You have unsaved configuration edits on edge-fra-01. Discard changes or stay to save?"`). |
| **Unsaved Chain Hop Reorder / Edits (`S06b`, `S06`)** | Hops added, removed, reordered, or `egress_mode` modified without `Create & Reconcile` / `Save & Reconcile`. | Composer header shows `Modified (Not Reconciled)`; closing `S06b` or leaving `/chains` opens a discard-or-stay `ConfirmDialog`. |
| **Detached `apply_error` After Config Saved (`S05?tab=config`)** | `PUT /api/v1/nodes/{id}/config` (`apply: true`) returns `200` with `applied: false` and `apply_error != ""`. | **Do NOT show a generic green "Saved" toast.** Render a high-priority amber/crimson `InlineAlertBanner`: `"Saved to control-plane database, but live apply on edge-fra-01 failed: <apply_error>. Rendered and Deployed configs are out of sync."` Keep `Drifted / Apply Error` `StatusBadge` active and offer `Retry Sync` (`POST /nodes/{id}/sync`). |
| **IP Rotation Awaiting Next Operator Step (`S12`, `AppShell`)** | Any rotation exists in `planned`, `gated`, `cutting_over`, `verifying`, or `rolling_back`. | `S12` pins the active rotation at the top of `Staged IP Rotations` inside `RotationStepper` with its current step highlighted (`Awaiting Gate` / `Awaiting Cutover` / `Awaiting Verify`). For `gated`/`cutting_over`/`verifying`/`rolling_back`, the `60px` `TopPillNavBar` renders a persistent clickable **`ActiveRotationChip`** (`Rotation #14 · exit-us-03 · Verifying`) so operators never forget an open cutover while checking another screen. |

---

## 11. Refresh & Real-Time SSE Lifecycle (`GET /api/v1/events/stream`)

### 11.1 `TopPillNavBar` `SSEHealthPill` States
1. **`Live · 15s` (Connected):**
   - `EventSource` connected to `/api/v1/events/stream` (`retry: 3000`, `: keepalive` every `25s`).
   - Steady `#34D399` `6px` dot + `Live · 15s` + relative freshness (`Updated 4s ago`, derived from last `metric_tick.ts`).
2. **Event Handling (Zero Clobbering & `aria-live` Anti-Flood):**
   - `metric_tick`: Updates `active_alerts_count` in `TopPillNavBar` / `FloatingIconRail` dot, `S03` KPI bento, `MetricAreaChart`, `RingGauge`, `SegmentedQuotaBar`, `Live Fleet` pill rows, and `S05` header stats silently in place (`tabular-nums`, `aria-live="off"` so screen readers are never spammed every `15s`). Does **not** overwrite open edit forms or reset scroll.
   - `node_status`: Updates node `xray_up`/`enabled`/`last_error` `StatusBadge`s and triggers a `600ms` hairline violet/emerald row wash (`rgba(123, 97, 255, 0.14)` → `transparent`) on the affected row (`S03`/`S04`). **Under `@media (prefers-reduced-motion: reduce)`, this tint animation is disabled cleanly** while the badge and text update immediately. If the operator currently has `S05?tab=config` open with dirty edits for that exact `node_id`, display a non-clobbering `InlineAlertBanner`: `"Remote node_status update (config_apply) received at 17:55:02 UTC — Refresh Snapshot"` rather than overwriting their `#0D0D14` buffer.
   - `alert_transition`: Updates `active_alerts_count` immediately, prepends/updates `S03` `Recent Alert Transitions` pill rows and `S11?tab=events` list, announces via `aria-live="assertive"` (`Critical`) / `"polite"` (`Warning`/`Info`, coalesced if `>3` in `2s`), and tints the incoming alert row for `600ms` (unless reduced motion).
3. **`Reconnecting…` (`retry: 3000`):**
   - On transient `EventSource` drop, `SSEHealthPill` turns amber (`#FBBF24` on `#2D2514`, `Reconnecting…`) and announces transition via `aria-live="polite"` while native `EventSource` honors server `retry: 3000` ms.
4. **`Polling Fallback` (`503` 64-client cap or repeated failure):**
   - If initial SSE probe/connect fails with `503` (hub at `MaxClients = 64`) or fails 3 consecutive reconnects, enter `Polling Fallback`:
     - `SSEHealthPill` displays muted/amber `Polling Fallback` + manual `Reconnect` pill trigger.
     - Client polls `GET /api/v1/metrics/summary` and `GET /api/v1/alerts/events?state=firing&limit=50` every `15s` (pausing when `document.hidden === true` and firing immediately on tab focus).

### 11.2 Manual Refresh & Pagination Honesty
- **Manual Refresh Triggers:** `S05?tab=host` (`Refresh Host Info` → live mTLS `hostinfo`), `S05?tab=ip` & `S12?tab=checks` (`Run IP Checks` → `POST /ip/checks/run`), `S17?tab=sub-page` (`Refresh Preview`).
- **`limit + 1` Pagination (`S14` Audit Log):** Requests `limit = pageSize + 1` (e.g., `101` for `100` rows) at `offset`. Renders `items.slice(0, pageSize)`. Enables `Next` iff `items.length > pageSize`; enables `Previous` iff `offset > 0`. Footer reads `"Showing entries 101–200 (Page 2)"`—never fabricates a `total`.
- **Capped-Window Notice (`S11?tab=events`, `S12?tab=checks`, `S12?tab=rotations`):** Because these endpoints accept `limit` (`1..500` or `1..200`) with no `offset`, render a `Window Size` selector alongside footer copy `"Showing up to 100 most recent records (newest first)"`.

---

## 12. Permissions & Security Context Transitions

1. **Unauthenticated (`admin_listen`) → `S01` → `S02` → Authenticated (`S03`–`S17`):**
   - Any deep link while unauthenticated (`GET /auth/me` → `401`) redirects to `/login` (`S01`), retaining `returnUrl`.
   - `POST /auth/login` with `totp_required: false` sets `waygate_session` HttpOnly cookie, stores `csrf_token` in memory, starts SSE, and navigates to `returnUrl` (or `/`).
   - `POST /auth/login` with `totp_required: true` navigates to `/login/totp` (`S02`) keeping `challenge_token` strictly in memory; refreshing `/login/totp` detects missing `challenge_token` and returns to `S01`.
2. **Flat Admin Privilege & Step-Up Guardrails (`S15`, `S16`):**
   - All authenticated admins have identical `S03`–`S17` route access (no hidden RBAC menus).
   - **Acting-Admin Step-Up (`S16`):** Clicking `Reset Password` on any admin opens a step-up `ConfirmDialog` requiring `new_password`, the acting admin's `current_password`, and `totp_code` (if `currentAdmin.totp_enabled === true`). Submitting `POST /api/v1/admins/{id}/reset-password` revokes all active sessions of the target admin.
   - **Own-Session vs. Other-Sessions Revocation (`S15?tab=sessions`):** `/auth/sessions` strictly scopes to the signed-in admin; `Revoke` (`DELETE /auth/sessions/{id}`) and `Revoke All Other Sessions` (`POST /auth/sessions/revoke-others`) preserve the `current: true` session.
   - **Sign Out (`AppShell`):** `POST /api/v1/auth/logout` closes SSE, wipes in-memory `csrf_token` and cached stores, and redirects to `S01`.
3. **Isolated Public Subscription Context (`sub_listen`, `P01`):**
   - Served on separate listener (`127.0.0.1:8091`) with zero `/api/*` routes, zero shared session cookies, and strict CSP (`X-Frame-Options: DENY`, `Referrer-Policy: no-referrer`).
   - **Active (`is_active: true`):** Renders full status, quota, `sub_url`, `#FFFFFF`-backed QR, and `enabled_apps` deep links.
   - **Inactive (`expired` | `limited` | `disabled`):** `?format=html` / `?format=json` returns `200` with `is_active: false` and zero endpoints/deep links; machine formats (`?format=vless|singbox|clash|xray|xray-json`) return `403 subscription_unavailable`.

---

## 13. Responsive Layout, Accessibility (`forced-colors` & `prefers-reduced-motion`) Transitions (`1440×900` → `1024×768` → `390×844`)

### 13.1 Breakpoint Layout Matrix

| Viewport Breakpoint | Shell & Navigation Chrome | Complex Workspace Transformations |
|---|---|---|
| **Desktop (`1440×900`, `>= 1280px`)** | `64px` `FloatingIconRail` capsule (**sole primary section navigation**, `12px` inset, `20px` radius, toggleable `220px` label flyout) + `60px` streamlined sticky `TopPillNavBar` (compact `waygate` logo + active section/context pill + `Search ⌘K` + `ActiveRotationChip` + `SSEHealthPill` + unclipped `overflow: visible` `Notifications` Bell triggering `380–420px` `Notifications Center` popover + `Admin` chip — zero `DomainTrack`) + `480px` (`Subscription Delivery Drawer` & standard inspector) / `560px` (`CodeDiffWorkbench`) `SlideOverInspector` + `scroll-padding-top: 76px` on `<main>`. | Asymmetric `12-col` bento grid (`S03` `3+6+3` & `5+3+4` with `MetricAreaChart`, `RingGauge`, `SegmentedQuotaBar`, `Live Fleet` pill rows); `S00` pre-auth boot gate + clean `S01` auth card (no `HealthFooter`); non-overlapping `S05` `SubHeaderStrip` & `InfraSubContext`; `36–40px` flat `#111118` `DataTable`s; `S08`/`S10` expandable nested Subscriptions under Users + `480px` Delivery Drawer; `S05?tab=config` Side-by-Side Diff on calm flat `#0D0D14` panes; `S06` horizontal `4-hop/row` calm flat `#0D0D14`/`#13131D` `TransitPatchbay` + `WrappingPatchbay` with **smooth curved cubic Bezier connectors**, clean `ProbeRow` RTTs (no latency progress bar), strictly centered button labels, and **`S06 · Chains — Live Transit & Hop Reorder Motion`**; `S06b` Create Chain composer with centered `Btn/Close` (`16×16` `Icon/Close` at `(8, 8)` inside `32×32`); `S12` horizontal 5-step `RotationStepper`; `S17?tab=sub-page` 50/50 editor + sandboxed `<iframe>`. |
| **Tablet (`1024×768`, `768px–1279px`)** | Retains exact `64px` `FloatingIconRail` capsule (sole primary section nav, zero shell jump, tooltips + `220px` overlay flyout) + streamlined `60px` `TopPillNavBar` (compact `waygate` logo + active context pill + `Search ⌘K` + `SSEHealthPill` + `Notifications` Bell popover + `Admin` chip); `SlideOverInspector` overlays at `480px` (`max-width: calc(100vw - 80px)`). | `8-col` bento reflow (`S03`: `4+4` KPI/Hero + `span 8` `MetricAreaChart` + `span 8` `Live Fleet` + `4+4` `RingGauge`/Alerts); `S05?tab=config` switches side-by-side diff to **tabbed switcher (`Candidate / Editor \| Live Deployed \| Unified Diff`)**; `S06` `WrappingPatchbay` uses **`2-Lane Tablet Wrap`** (`3` hops/row) with **smooth curved cubic Bezier connectors** linking row 1 → row 2 behind opaque ping pills and ending in directional arrowhead (`▸`), strictly centered `Btn/Probe Chain` (`"Probe Selected"`), and clean `ProbeRow` RTTs (no progress bar); secondary table timestamps tuck into detail views. |
| **Mobile (`390×844`, `< 768px`)** | `56px` compact top bar (`Menu` drawer trigger + Screen Title + SSE dot + `Notifications` Bell opening mobile bottom sheet/drawer + Admin button) + `280px` **Slide-Over Nav Drawer** (6 sections) + optional 4-item quick-triage bottom pill bar (`Overview`, `Nodes`, `Users`, `Alerts`) with `>= 44×44px` tap targets (`env(safe-area-inset-*)`). | `1-col` bento stack (`12px` padding/gap); `S00` centered boot screen; `Notifications Center` bottom sheet/drawer (`All \| Firing \| System`, `"All clear · No active alerts"` empty state); dense tables transform into **`12px`-rounded `#171721` pill-row cards** (`S08`/`S10` Users render as accordion cards `▸`/`▾` expanding nested subscription mini-cards with `Delivery / QR`, `Rotate Token`, `Edit`, `+ Add Subscription`); `S06` `TransitPatchbay` converts to **Vertical Stepped Pipeline** (`Hop 0 ↓ Hop 1 ↓ Egress`) with continuous top-to-bottom `1.5px` bus stems passing **behind** opaque ping pills and ending in downward arrowheads (`▾`); `S06b` opens as `100vw` full-screen composer sheet; `S12` `RotationStepper` becomes a vertical 5-step timeline with pinned `Rollback`; `SlideOverInspector` (including Delivery Drawer) expands to **`100vw` full-screen Delivery Sheet** (`overscroll-behavior: contain`); `S05` `#0D0D14` code viewers scroll horizontally inside the code container only with desktop-editing advisory banner; `P01` renders native mobile-first `12px`-margin bento cards with `>= 48px` client app pills. |

### 13.2 `@media (prefers-reduced-motion: reduce)` & `@media (forced-colors: active)` Contracts
- **`@media (prefers-reduced-motion: reduce)`:**
  - Disables `600ms` SSE `node_status` / `alert_transition` background tint pulse, `MetricAreaChart` active-point glow pulse, `WrappingPatchbay` live transit packet/pulse loop (`--motion-transit-pulse`), hop reorder ghost-card scale (`--motion-drag-lift`), Bezier reflow interpolation (`--motion-bezier-reflow`), `1.2s` loading skeleton shimmer (renders static `#171721` blocks), SVG spinner rotation (renders static `Icon/StatusInfo` + explicit `"Syncing…"` / `"Applying…"` text), and `SlideOverInspector` / `NotificationsCenter` / flyout slide translation (`transform: none`, instant opacity mount).
  - Keyboard scrubbing (`Left`/`Right Arrow`) on `MetricAreaChart`, `Move Up`/`Move Down` buttons in `S06`/`S06b`, static `#9D86FF` transit path highlights, and `SSEHealthPill` status labels remain 100% functional.
- **`@media (forced-colors: active)` (Windows High Contrast / OS Forced Colors):**
  - Decorative ambient washes and gradient surfaces (`--bg-canvas-glow`, `--bg-hero-gradient`, `--bg-pill-active-gradient`, `--accent-cta-gradient`) flatten cleanly to system `Canvas` / `ButtonFace` / `Highlight` with explicit `1px solid ButtonText` (inactive pills, bento cards, table containers, Patchbay hop capsules) or `2px solid Highlight` (active `FloatingIconRail` icon, active top-bar section pill, primary CTA, active `RotationStepper` step, and `Client Termination · Billing` header tag indicator).
  - `:focus-visible` outlines (`2px solid Highlight; outline-offset: 2px;`), `CodeDiffWorkbench` `+`/`-` line gutter markers, and triple-encoded `StatusBadge` icons/text remain fully legible without relying on subtle rgba hairlines or shadow glows.
