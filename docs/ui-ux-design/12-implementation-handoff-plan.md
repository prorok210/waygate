# 12 — Implementation Handoff Plan

**Important Scope Notice:** **Design planning only — zero frontend or backend code has been written in this phase.** This document provides the implementation blueprint for engineers once the v5 Direction D ("Obsidian Gradient Bento") design plan and FigCraft visual artifacts are reviewed and approved.

**Ground Truth:** `AGENTS.md`, `backend_spec.md`, `figcraft_env.md`, `04-information-architecture.md`, `06-art-direction.md`, `07-design-system-plan.md`, `10-backend-to-ui-mapping.md`, `11-accessibility-and-responsive.md`.

---

## 1. Architecture & Embedded Footprint Constraints

1. **Zero Server-Side Runtime Dependencies (`AGENTS.md`):**
   - Production servers run **only** static Go binaries (`waygated`, `waygate-agent`, `CGO_ENABLED=0`), SQLite (WAL), and native `xray` / `haproxy`. There is **no Node.js, Docker, PostgreSQL, or Redis** in runtime.
   - The frontend compiles during build (`make web-build`) into static assets embedded inside `waygated` (`go:embed` with `-tags embedweb`).
2. **Self-Hosted Local `.woff2` Fonts & Air-Gap Safety:**
   - Bundle **local `.woff2` font files** directly inside the SPA asset pipeline (`@font-face` declarations + clean system fallback stacks, `font-display: swap`) for embedding in `waygated` via `go:embed`—**zero runtime CDN requests** (e.g. no Google Fonts or Fontshare `<link>` tags at runtime, preventing CSP violations and external leaks on loopback/`wg0` admin listeners):
     - **`Space Grotesk`** (OFL, weights `600` & `700`, `--font-display`, fallback `'Quicksand', -apple-system, BlinkMacSystemFont, 'Segoe UI', sans-serif`) for the `waygate` logo wordmark, screen headings (`H1`/`H2`), expressive display/KPI numerals, and major section titles.
     - **`Quicksand`** (Fontshare / Google Fonts OFL, weights `400`, `500`, `600`, `700`, `--font-sans`, fallback `-apple-system, BlinkMacSystemFont, 'Segoe UI', sans-serif`) for all base UI text (body copy, navigation, pill buttons, tabs, form labels, tables, descriptions).
     - **`JetBrains Mono`** (OFL, weights `400`, `500`, `--font-mono`, fallback `ui-monospace, 'SFMono-Regular', Menlo, monospace` with `font-variant-numeric: tabular-nums` and OpenType `zero` slashed zero) for code, JSON/HAProxy diffs, IP addresses, UUIDs, SHA-256 hashes, and numeric telemetry readouts.
   - Author the minimalist `W-Ribbon` Brand Mark (`20/32/64/128px` monochrome & gradient), all icons (`Icon/*` from `07-design-system-plan.md §2.5`), and data visualizations (`MetricAreaChart`, `SegmentedQuotaBar`, `RingGauge`) as tree-shakeable inline SVG components—no multi-megabyte charting bundles inside `go:embed`.
3. **Token Pipeline (`tokens.css` + W3C DTCG JSON):**
   - Export the updated `Waygate / Tokens` collection from FigCraft (`variable.export` `format: "dtcg"` and `format: "css"`) and align semantic custom properties with `ui-ux-pro-max` DTCG naming (`tokens.json` -> `tokens.css`), adding CSS gradient custom properties (`--bg-canvas-glow`, `--bg-hero-gradient`, `--bg-pill-active-gradient`, `--border-hero-gradient`, `--accent-cta-gradient`, `--accent-cta-gradient-hover`) and `@media (forced-colors: active)` flat fallbacks.
   - Keep `color-scheme: dark` on `:root` and `<meta name="theme-color" content="#07070A">`.
   - Maintain strict isolation of calm flat `#0D0D14` / `#111118` surfaces for `DataTable` and `CodeDiffWorkbench` (never apply background blurs or gradients behind dense tabular/monospace content).
4. **TypeScript API Contract Discipline:**
   - Generate or cross-validate request/response TypeScript interfaces directly against `docs/openapi.yaml` (`make web-check` runs `api:check` + `typecheck`).

---

## 2. Recommended Phased Frontend Build Order

Execute implementation in **6 incremental, independently verifiable phases**:

| Phase | Scope & Screens | Key Components & Infrastructure | Verification Gate |
|---|---|---|---|
| **Phase 1: Tokens, Primitive System & AppShell** | `tokens.css` + `tokens.json` (Direction D obsidian/gradient/motion tokens + DTCG export), local `.woff2` `@font-face` (`Space Grotesk` + `Quicksand` + `JetBrains Mono`), minimalist `waygate` Brand Mark + SVG `Icon/*`, `AppShell` (`64px` `FloatingIconRail` as **sole primary section nav** + streamlined `60px` `TopPillNavBar` with active context pill, `Search ⌘K`, `Notifications` Bell, zero `DomainTrack`), `NotificationsCenter` popover/mobile drawer, strictly centered pill `Button` & `32×32` `Btn/Close` (`16×16` `Icon/Close` at `(8, 8)`), non-overlapping `SubHeaderStrip` / `InfraSubContext`, `StatusBadge`, `FormField`, `DataTable`, `SlideOverInspector`, `ConfirmDialog`, `ToastNotification`, `InlineAlertBanner`. | Routing skeleton (`S00`–`S17`), skip link, `#9D86FF` `:focus-visible` ring, `scroll-padding-top: 76px`, `prefers-reduced-motion` + `forced-colors` rules, mobile nav drawer. | Vitest component tests (ARIA, WCAG gradient/triple-encoding, focus trap, keyboard nav, button/`Btn/Close` centering). |
| **Phase 2: App Boot (`S00`), Auth, CSRF, TOTP & SSE Client** | `S00` App Boot & Session Loading (`/api/v1/health` → `/api/v1/auth/me` + `Control plane unreachable · Retry` error state), `S01` Sign In (clean auth card, no `HealthFooter`), `S02` Two-Factor Challenge, `S15` Account Security & Sessions, `S16` Admin Accounts. | Centralized `apiClient` (`X-Waygate-CSRF` injection, CSRF rotation sync, `ErrorEnvelope` parser, `429 Retry-After` countdown) + `sseClient` (`EventSource` `3000ms` backoff + `503` polling fallback) + `NotificationsCenter` SSE `alert_transition` wiring. | Integration tests for `S00` boot & error retry, `401` deep-link redirect, TOTP + recovery login, CSRF rotation on `change-password`/`totp/enable`, SSE `503` fallback. |
| **Phase 3: Cluster, Nodes & Config Workbench** | `S03` Cluster Overview (asymmetric bento), `S04` Nodes Inventory, `S05` Node Detail & Telemetry (`overview`, `host`, `config`, `chains`, `ip`). | `MetricAreaChart` (`1h`/`6h`/`24h`/`7d` inline SVG with `#8B6EFF`/`#4FD1C5` gradient fills + keyboard scrub + table fallback), `RingGauge`, `SegmentedQuotaBar`, `CodeDiffWorkbench` (`managed`/`template`/`raw` on flat `#0D0D14`, `[REDACTED]` gate, `dry_run_agent`, `200` `apply_error` warning, `256 KiB`/`1 MiB` byte guard), `POST /nodes/reality-keygen`. | E2E tests for node creation, REALITY keygen, config diff/validate/apply, detached `apply_error` recovery, `409` delete block. |
| **Phase 4: External Gateways & Multi-Hop Chains** | `S06` Chains & Topology Viewer, `S06b` Create Chain Composer, `S07` External Gateways. | `TransitPatchbay` & `WrappingPatchbay` (`1..16` hops, `TerminatingHopIdx` marker, **smooth curved cubic Bezier connectors**, animated hop reorder ghost + drop slot + Bezier reflow + transit pulse keyframes with `prefers-reduced-motion` fallback, `ProbeRow` without inline latency progress bar), preventative `core.ResolveChainGraph` hop-picker rules (`haproxy` placement, unique nodes/gateways, `transit_family` lock), stepwise `ChainProbeResult` timeline, fail-closed reconcile rollback banner. | Unit tests for hop placement guardrails; E2E tests for chain creation, animated hop reorder, gateway SSRF `400` surfacing, `409` gateway delete block, chain probe. |
| **Phase 5: Users, Subscriptions & Delivery** | `S08` Users Directory, `S09` User Detail & Subscriptions, `S10` Subscriptions & Delivery. | `SegmentedQuotaBar`, shared `(entry_node, entry_port)` `client_uuid` annotation, `SubscriptionDeliveryCard` (gradient hero card + white-backed QR frame, 5 formats + `?format=xray`/`xray-json` links, `409 subscription_inactive`, `422` `singbox` warning, `rotate-token` confirmation). | E2E tests for user + initial sub creation, quota reset (`reset_traffic: true`), `OptionalTime` `null` clearing `expire_at`, token rotation, `409` inactive preview. |
| **Phase 6: Alerts, IP Lifecycle, Providers, Audit & Settings** | `S11` Alerts & Incident Triage, `S12` IP Health & Rotations, `S13` Providers, `S14` Audit Log, `S17` System Settings (`general`, `core`, `sub-page`, `telegram`, `system`). | `RotationStepper` (5-step FSM + persistent `Rollback` guard), `S13` 3-step Provider Credential Rotation wizard, `limit+1` `useOffsetPagination` hook for `/audit`, capped-window footers (`/alerts/events`, `/ip/checks`, `/ip/rotations`), sandboxed `<iframe>` (`sandbox=""`) for `sub-page` preview, Blob download for `POST /system/backup`. | Full `make check` + `make web-e2e` regression across Desktop (`1440×900`), Tablet (`1024×768`), and Mobile (`390×844`). |

---

## 3. Mandatory API Client & State Contract Rules

Every frontend module MUST enforce these exact backend invariants (`backend_spec.md` & `10-backend-to-ui-mapping.md`):

1. **Session & CSRF Injection:**
   - Never store session tokens in `localStorage`/`sessionStorage` (cookie `waygate_session` is `HttpOnly`, `SameSite=Lax`).
   - Store `csrf_token` strictly **in memory** from `GET /api/v1/auth/me` or `POST /api/v1/auth/login|totp`.
   - Attach `X-Waygate-CSRF: <token>` and `Content-Type: application/json` on every `POST`, `PUT`, `PATCH`, and `DELETE` JSON call.
   - Immediately overwrite in-memory `csrf_token` whenever `POST /auth/totp/enable`, `POST /auth/totp/disable`, or `POST /auth/change-password` returns a new `csrf_token`.
   - On `403 csrf_failed`, refresh `GET /api/v1/auth/me` once; if `401`, preserve target route and redirect to `/login` (`S01`).
2. **SSE (`GET /api/v1/events/stream`) & Non-Clobbering Updates:**
   - Use browser `EventSource('/api/v1/events/stream')` respecting the server's `retry: 3000` preamble.
   - Listen strictly for `metric_tick`, `node_status`, and `alert_transition` events.
   - If the stream closes with HTTP `503` (64-client cap) or fails `>= 3` consecutive reconnects, switch `SSEHealthPill` to `Polling Fallback` polling `GET /api/v1/metrics/summary` + `GET /api/v1/alerts/events?state=firing&limit=50` every `15s`, with a manual **Reconnect** button.
   - Isolate dirty form/editor drafts from live SSE updates; display a non-clobbering *"Updated remotely at HH:MM:SS — Refresh"* banner instead of mutating active inputs.
3. **Tri-State `PATCH` Serialization (`OptionalTime`, `OptionalInt64`, `OptionalStringMap`):**
   - Untouched field → **omit key** from JSON payload.
   - Explicitly cleared field (e.g., removing `expire_at`, `ip_provider_id`, `dns_provider_id`, or `muted_until`) → serialize explicit `null`.
   - Updated value → serialize RFC3339 string / positive integer / map.
   - Never strip unknown fields silently; strictly avoid sending extra properties because `waygated` enables `DisallowUnknownFields()`.
4. **Byte-Budget Pre-Validation (`413 payload_too_large` Guard):**
   - Enforce `new Blob([payload]).size <= 262144` (`256 KiB`) on `template` configs, `clash_template`, `singbox_template`, `xray_json_template`, and `custom_template_html`.
   - Enforce total request body `<= 1048576` (`1 MiB`) on `raw` configs before issuing `POST`/`PUT`.
5. **Detached `PUT /nodes/{id}/config` Apply Handling:**
   - Do NOT assume HTTP `200` means live node application succeeded. Always inspect `response.applied` and `response.apply_error`: if `applied === false`, display a warning banner (`"Saved to database, but live node apply failed: <apply_error>"`) with **Retry Sync** (`POST /nodes/{id}/sync`).
6. **Pagination Hooks:**
   - **`useLimitPlusOnePagination`** (for `GET /api/v1/audit`): fetch `limit = pageSize + 1` (clamped `<= 500`); render `items.slice(0, pageSize)`; set `hasNext = items.length > pageSize`.
   - **`useCappedWindow`** (for `/alerts/events`, `/ip/checks`, `/ip/rotations`): pass `limit` (`50|100|250|500`, max `200` for rotations) and display `"Showing up to N most recent records (server cap)"`.
7. **Error Envelope Mapping (`{"code": string, "error": string}`):**
   - Render both `code` badge and verbatim `error` message. Handle `429` (`Retry-After` countdown), `409` (dependency links / inactive sub / self-admin guard), `502` (agent/probe/rotation failure + rollback trigger), and `503` (`auth_busy`, SSE cap, disabled Telegram/webhook).

---

## 4. Verification & Acceptance Checklist for Future Implementation

Before any implementation PR merges to `main`, it must pass the repository's real gates (`AGENTS.md`):
- [ ] **`make web-check`**: `eslint`, `prettier --check`, OpenAPI/DTO sync (`api:check`), TypeScript `typecheck` (including `e2e/tsconfig.json`), Vitest unit/component tests, and production SPA bundle build into `web/dist`.
- [ ] **`make check`**: `web-check` + `golangci-lint` (including `--build-tags embedweb`) + `go test -race` + `gitleaks`.
- [ ] **`make web-e2e` (Playwright Chromium against compiled `bin/waygated`)**:
  - App boot & auth flow (`S00` boot gate & `Control plane unreachable · Retry` error state -> `S01` clean auth card -> `S02` TOTP + recovery code + `429` countdown + `503 auth_busy`).
  - Global shell & `Notifications Center` (`FloatingIconRail` sole nav, streamlined `TopPillNavBar` with `Search ⌘K` & Bell popover/mobile sheet, `All | Firing | System` tabs, `Mute 1h`, empty state).
  - CSRF rotation continuity after `change-password` and `totp/enable`.
  - Node onboarding + REALITY keygen + `CodeDiffWorkbench` preview/validate/apply/reset (`S04`/`S05`).
  - Chain hop rules (`haproxy` placement error prevention, `TerminatingHopIdx`, probe timeline, `409` delete block) (`S06`/`S07`).
  - User + Subscription creation, quota reset, `409` inactive preview, `rotate-token`, QR render (`S08`–`S10`).
  - 5-step IP Rotation (`plan` -> `gate` -> `cutover` -> `verify` & `rollback`), Provider 3-step rotation, Alert rule/mute creation, Audit `limit+1` paging, Settings preview `<iframe sandbox="">` & backup download (`S11`–`S17`).
  - Automated accessibility audit (`axe-core` / keyboard Tab-only smoke check + `prefers-reduced-motion` + zero console errors) across `1440×900`, `1024×768`, and `390×844` with zero unintended horizontal overflow.
  - Synthetic data audit: zero non-RFC IPs, real domains, or leaked secrets anywhere in fixtures or tests.
