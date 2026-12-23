# Waygate Web UI Verification

## Overview

`web/` enforces UI quality through 4 mandatory local verification layers backed by deterministic MSW v3 API mocks (plus live Playwright E2E):

1. **Static checks, contracts, types & unit tests (`make web-check`)**:
   - Runs `lint` (zero raw hex/color literals outside `src/styles/tokens.css`, strict module import boundaries, zero dependency cycles, file line ceilings), `format:check`, `tokens:check`, `api:check`, `typecheck`, Vitest unit suites (`unit-node` + `unit-jsdom`), `test:verify:unit`, and `build`.
2. **Storybook 11 + Vitest Browser (`npm --prefix web run test:stories`)**:
   - Runs every `*.stories.tsx` in real headless Chromium via `@vitest/browser-playwright`.
   - Enforces `@storybook/addon-a11y` (`test: 'error'`) via axe-core on every story.
   - Runs `auditPage(document.body, { only: ['icon-off-center', 'text-clipped', 'broken-image'] })` in `afterEach` on every story.
3. **UI Checker (`npm --prefix web run verify:ui`)**:
   - Launches Vite dev server with `VITE_API_MOCKS=on` (using `src/app/mocks/` deterministic RFC 5737/3849/1918/ULA fixtures and clean SSE mock).
   - Audits all Waygate routes and interactive overlays defined in `scripts/verify/scenarios.ts` across the `'dark'` theme (`desktop` 1440×900 and `mobile` 390×844), plus `'light'` theme coverage (`overview-light` and `nodes-light` on desktop and mobile; `settings-light` on desktop).
   - Compares layout geometry, computed typography/colors, `auditPage` invariants, runtime console/5xx errors, and `pixelmatch` regions against a base git ref (`HEAD` by default or `--base <ref>`).
4. **Playwright E2E (`make web-e2e`)**:
   - Exercises end-to-end operator workflows against live `bin/waygated` (`-tags embedweb`) and PostgreSQL.

## Commands

Run from repo root (or drop `--prefix web` inside `web/`):

```sh
# 1. Component stories + axe-core a11y + layout invariants in headless Chromium
npm --prefix web run test:stories

# 2. Build static Storybook documentation bundle (outputs to ignored storybook-static/)
npm --prefix web run build-storybook

# 3. Verifier unit tests (run by `make web-check`) and full verifier regression suite
npm --prefix web run test:verify:unit
npm --prefix web run test:verify

# 4. Audit current worktree across all scenarios (no base worktree required)
npm --prefix web run verify:ui -- --audit-only

# 5. Full base-vs-head visual & geometry diff (writes .verify/report.md & crops)
npm --prefix web run verify:ui
npm --prefix web run verify:ui -- --base origin/main
npm --prefix web run verify:ui -- --only overview,nodes
```

## Reading `.verify/` Output

All generated artifacts live under `web/.verify/` (gitignored):

- `.verify/report.md` — human-readable list of findings with unique short IDs, measurements, and side-by-side before/after crops (left = base, right = head).
- `.verify/report.json` — machine-readable report and accepted decisions.
- `.verify/images/` — full-page (or modal viewport) base/head/diff screenshots and zoomed crops.
- `.verify/*-server.log` — Vite dev server stdout/stderr logs.
- `.verify/stamp.json` — verification stamp written only after a complete passing or accepted run.

## Accepting Intentional Changes

Any unintended diff must be fixed in code and re-verified. Intentional changes requested by the task are accepted individually by ID with a reason (>= 10 characters):

```sh
npm --prefix web run verify:ui -- accept 'a1b2c3=Reason matching the task requirement'
```

Partial (`--only`), audit-only (`--audit-only`), stale fingerprint/base reports, unknown IDs, and blanket `all` acceptance are rejected.

## Runtime Invariants Checked by `auditPage`

- `icon-off-center`: icon-only interactive controls must center their icon within `1.5 px`.
- `text-clipped`: visible text nodes clipped by `overflow: hidden|clip` without intentional `text-overflow: ellipsis` or `line-clamp`.
- `broken-image`: loaded `<img>` elements with `naturalWidth === 0`.
- `page-overflow-x`: horizontal document overflow (`scrollWidth > clientWidth + 1`).

## MSW Mock Activation & Production Safety

- `src/main.tsx` activates MSW strictly when `import.meta.env.VITE_API_MOCKS === 'on'` via dynamic `await import('./app/mocks/browser')`.
- Production builds (`npm --prefix web run build`) tree-shake all MSW/mock code out of `web/dist/assets/`.
- All mock IPs use RFC 5737 (`192.0.2.0/24`, `198.51.100.0/24`, `203.0.113.0/24`), RFC 3849 (`2001:db8::/32`), ULA (`fd00:db8::/48`), RFC 1918 (`10.250.0.0/24`, `172.28.240.0/28`), and `example.com`.
