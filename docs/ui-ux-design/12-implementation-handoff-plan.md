# 12 — Implementation & Frontend Architecture Contract (`web-v2/`)

**Scope Boundary:** On branch `feat/web-v2-ui-design`, all frontend implementation lives in `web-v2/` while legacy `web/`, `Makefile`, `web/embed.go`, Go packages, and CI workflows remain untouched until explicit cutover. `P01` (Public Subscription Portal) is **server-rendered by `waygated` (`internal/sub/html.go`)** and is **excluded from `web-v2/` SPA routes** (previewed only in `S17?tab=sub-page` via `<iframe sandbox="">`).

**Ground Truth:** `AGENTS.md`, `docs/openapi.yaml`, `04-information-architecture.md`, `06-art-direction.md`, `07-design-system-plan.md`, `10-backend-to-ui-mapping.md`, `11-accessibility-and-responsive.md`.

---

## 1. Embedded Footprint, Token Pipeline & Layered Frontend Architecture

### 1.1 Zero-Runtime Embedded Constraints (`AGENTS.md`)
- Production servers run **only** static Go binaries (`waygated`, `waygate-agent`, `CGO_ENABLED=0`), SQLite (WAL), and native `xray` / `haproxy` — no Node.js, Docker, PostgreSQL, or Redis.
- Self-host `.woff2` fonts (`Space Grotesk` `600/700` for logo/`H1`/`H2`/KPI integers, `Quicksand` `400–700` for body/subtitles/controls — never `--font-mono` for descriptive page subtitles, `JetBrains Mono` `400/500` `tabular-nums`/`zero` for IPs/UUIDs/hashes/code) with zero runtime CDN requests.
- Keep brand mark, icons (`src/common/ui/icons/`), and charts (`TelemetryChart`, `RingGauge`, `SegmentedQuotaBar`) as lightweight inline SVG.

### 1.2 Tailwind v4 `@theme` Token Pipeline & `token-lint`
- **Single Source of Truth:** `web-v2/src/styles/tokens.json` (synced with FigCraft `Waygate / Tokens`, `VariableCollectionId:1`, 72 variables) compiles via `scripts/build-tokens.mjs` into generated `web-v2/src/styles/tokens.css` containing a **Tailwind v4 `@theme` block** (`--color-*`, `--radius-*`, `--font-*`, `--spacing-*`) plus compound `:root` gradients/motion tokens.
- **Static Enforcement (`tokens:check` + `scripts/token-lint.mjs`):** Forbids raw hex/rgb/hsl color literals and off-scale arbitrary radii (`rounded-[6px]`, `rounded-[10px]`) or shadows outside `src/styles/tokens.*`.
- **Global Reduced Motion & Focus Ring (`web-v2/src/styles/global.css`):** Global `@media (prefers-reduced-motion: reduce)` reset (`*, *::before, *::after { animation-duration: 0.01ms !important; transition-duration: 0.01ms !important; }`), `@media (forced-colors: active)` flat fallbacks, and `2px solid #9D86FF` + `4px` `focus/ringGlow` `:focus-visible` ring across all interactive elements and radix menus.

### 1.3 Layered Modular Architecture (`web-v2/src/`)
- **Strict Downward Dependency Layers** (enforced by ESLint `no-restricted-imports` + `scripts/arch-check.mjs`):
  - `src/app/` → `src/pages/` → `src/modules/<domain>/` → `src/common/`, `src/i18n/`, `src/api/`.
  - `src/api/`: Pure transport + generated OpenAPI contract (`schema.generated.ts`, `types.ts`, `client.ts`, `sseClient.ts`) with zero React/UI imports.
  - `src/common/ui/`: Domain-agnostic shared primitives — **`Button`** (4 tiers: `primary`, `secondary`, `ghost`, `danger` + `iconOnly`), **`Tabs`**, **`SegmentedControl`**, **`Dialog`** (centered modals), **`Drawer`** (right side sheets with dirty guard), **`ConfirmDialog`**, **`DropdownMenu`**, unified **`TelemetryChart`** (`Window Avg`, top-right range switcher, non-colliding X-axis timestamps), **`RingGauge`**, **`DataTable`** (keyboard-selectable rows + mobile 2–3 line summary-card slot), **`StatusBadge`**, **`KPICard`**, **`FormField`**, **`SecretInput`**, **`ToastProvider`** (supporting deduplicated `id` for sync warnings), **`EmptyState`**, **`Skeleton`**. **Confine all `radix-ui` imports strictly to `src/common/ui/`.**
  - `src/i18n/`: `I18nProvider` (`localStorage` key `waygate.lang`, updates `document.documentElement.lang`), typed domain-split `en` / `ru` dictionaries (default `en`), `LangSwitcher`.
  - `src/modules/<domain>/` (`live`, `auth`, `shell`, `overview`, `nodes`, `cores`, `gateways`, `providers`, `chains`, `users`, `subscriptions`, `alerts`, `ip`, `audit`, `settings`, `admins`, `account`): structured as `api/` (`createQueryKeys` + `queryOptions`/`mutationOptions`), `model/` (pure functions + unit tests), `hooks/` (side effects / SSE / timers — `useEffect` banned in `common/ui/`, `modules/*/ui/`, `pages/`), `ui/` (presentational components), and `index.ts` barrel.

---

## 2. Work Package Delivery Structure

| Package | Scope & Screens | Key Components & Legacy Parity | Verification Gate |
|---|---|---|---|
| **WP1: Foundation** | `tokens.json` → `tokens.css` (`@theme`), `token-lint`, `arch-check`, ESLint boundaries, `src/common/ui/` primitives, `src/i18n/` EN/RU, `src/modules/live/` (`LiveStatusPill` + `useSyncWarningToast`), domain query factories. | 4-tier `Button`, `Tabs`, `SegmentedControl`, `Dialog`, `Drawer`, `DropdownMenu`, unified `TelemetryChart` (`Window Avg`), `RingGauge`, `DataTable` mobile summary-card slot, `LangSwitcher`, `LiveStatusPill`. | `lint`, `format:check`, `api:check`, `tokens:check`, `typecheck`, `test`, `build`, `test:e2e`. |
| **WP2: Shell & Operations** | `AppShell` (`FloatingIconRail`, `TopPillNavBar`, `NotificationsCenter`), `S03` Cluster Overview, `S11` Alerts, `S12` IP Health & Rotations, `S14` Audit Log. | Honest `Needs Attention` + verbatim `last_error` banners (C1), decoupled cluster KPIs, nodes-only `RingGauge`, firing+resolved `Recent Alert Transitions` (C4), `Recent Audit Activity`, `Secondary` `Filters`, mobile `390px` summary cards. | Domain Vitest suites + `web-v2` checks. |
| **WP3: Nodes & Cores** | `S04` Nodes Inventory, **`S04b` Cores & Templates (`/cores`)**, `S05` Node Detail & Telemetry (`overview`, `host`, `config`, `chains`, `ip`). | Fix `Disk Utilization` vs `Net RX/TX` and split `Active Users` / `Load1` (C2), demote `Sync` to `Secondary`, specialized Xray/HAProxy **`NodeCoreForm`** (inline Reality keygen, xhttp/keepalive/sniffing, HAProxy active routes table) + **`NodeCoreJsonEditor`** (`Form \| JSON Editor \| Diff` + **`Format JSON`**), mobile `390px` summary cards. | Domain Vitest suites + `web-v2` checks. |
| **WP4: Transit & Edge** | `S06` Chains, `S06b` Create Chain, `S07` External Gateways, `S13` Providers. | Placeholder-only `IngressConfigForm` (C3), single `Probe Chain` action, row select without side-effect probe, row `Delete` in overflow menu, purge dev jargon, drag-and-drop **`ChainPuzzleBuilder`** + keyboard move, animated **`ChainInlineProbe`**. | Domain Vitest suites + `web-v2` checks. |
| **WP5: Identity & System** | `S00` Boot, `S01` Sign In, `S02` TOTP, `S08`/`S09`/`S10` Users & Subscriptions, `S15` Account, `S16` Admins, `S17` System Settings. | Fix empty `display_name` (`— · —`), `"Unlimited"` pill, `+ Add Subscription`, low-count guidance, `Dialog`/`Drawer`/`Tabs` alignment, dynamic `<health.version>`. | Domain Vitest suites + `web-v2` checks. |
| **WP6: Integration & QA** | Final `App`/`routes` wiring (`/cores`), remove compatibility shims, enable global strict lint/token/cycle gates, full desktop (`1440×900`) & mobile (`390×844`) Playwright E2E + root `make check`. | Full EN/RU + SSE Live/Pause + synthetic RFC 5737 verification. | `web-v2` full suite + root `make check`. |

---

## 3. Mandatory API Client & State Contract Rules

Every frontend module MUST enforce these backend invariants (`02-backend-capability-analysis.md` & `10-backend-to-ui-mapping.md`):

1. **Session & CSRF Injection:** Never store session tokens in `localStorage`/`sessionStorage` (`waygate_session` is `HttpOnly`). Store `csrf_token` in memory, attach `X-Waygate-CSRF` + `Content-Type: application/json` on mutations, immediately overwrite `csrf_token` after `totp/enable`, `totp/disable`, and `change-password`, and silently refresh `/auth/me` once on `403 csrf_failed`.
2. **SSE (`GET /api/v1/events/stream`) & Non-Clobbering Updates:** Listen for `metric_tick`, `node_status`, and `alert_transition`. Support operator `Live / Pause` toggle via `LiveStatusPill`; fall back to 15s polling (`/metrics/summary`, `/alerts/events?limit=15`, `/audit?limit=5`) on `503` or `>= 3` drops; isolate dirty form/editor drafts from incoming SSE ticks.
3. **Tri-State `PATCH` Serialization:** Untouched → omit; cleared → explicit `null`; updated → concrete value. Never send unknown keys (`DisallowUnknownFields()`).
4. **Byte-Budget Pre-Validation (`413` Guard):** Enforce `<= 256 KiB` on templates and `custom_template_html`, `<= 1 MiB` on `raw` configs.
5. **Detached `PUT /nodes/{id}/config` Apply Handling:** Always inspect `applied` and `apply_error` on HTTP `200`; warn prominently and offer `Retry Sync` if `applied === false`.
6. **Pagination Hooks:** `useLimitPlusOnePagination` for `/audit`; `useCappedWindow` for `/alerts/events`, `/ip/checks`, `/ip/rotations`.
7. **Error Envelope Mapping (`{"code", "error"}`):** Handle `429` (`Retry-After` countdown), `409` (dependency links / inactive sub / self-admin guard), `502` (agent/probe/rotation failure + rollback trigger), and `503` (`auth_busy`, SSE cap, disabled integrations).
8. **Sync Warning Header (`X-Waygate-Sync-Warning`):** Wire `apiClient` `onSyncWarning` globally to `useSyncWarningToast` (`id: "sync-warning"` persistent warning toast).
9. **Honest Timeseries Windows & Decoupled KPIs:** Compute and label `Window Avg` over returned points; format `24h`/`7d` X-axis labels with dates (`MM-DD HH:mm`); never fabricate `24h Baseline` or couple cluster KPIs to single-node charts.

---

## 4. Verification & Acceptance Checklist

- [ ] **`web-v2` static & unit gates:** `npm --prefix web-v2 run lint`, `format:check`, `api:check`, `tokens:check`, `typecheck`, `test`, `build`.
- [ ] **`web-v2` Playwright E2E (`1440×900` & `390×844`):** Boot/auth/TOTP/CSRF rotation; Overview honest `Needs Attention` + `last_error` + firing/resolved alerts + `Recent Audit Activity`; `Cores & Templates` (`/cores`); Node Detail specialized Xray/HAProxy `NodeCoreForm` + `Format JSON` + diff/apply; Gateways placeholder-only form; Chains drag-and-drop `ChainPuzzleBuilder` + `ChainInlineProbe` + single `Probe Chain` + row overflow `Delete`; Users & Subscriptions delivery/QR; Alerts/IP Rotation/Audit/Settings; EN/RU toggle; SSE `Live/Pause` + sync warning toast; mobile `390px` compact summary cards + `>= 44×44px` hit targets + zero horizontal overflow.
- [ ] **Root repository gate (`make check`):** `web-check` (legacy `web/` untouched), `golangci-lint`, `go test -race ./...`, `gitleaks`.
- [ ] **Synthetic data & security audit:** Strictly RFC 5737 / RFC 3849 / ULA / RFC 1918 / `example.com`; zero real IPs, domains, or secrets; `P01` confirmed server-rendered (`internal/sub/html.go`) and excluded from `web-v2/` SPA routes.
