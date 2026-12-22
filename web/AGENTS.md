# Waygate Frontend (`web/`) — Agent Instructions

Frontend supplement to the root [`AGENTS.md`](../AGENTS.md) for all React/TypeScript work under `web/`.

## Project Overview

`web/` is the Waygate administrative SPA console (EN / RU) covering cluster overview and telemetry, nodes (with host-native IP detection & drift remediation), multi-hop chains, external gateways, users and subscriptions, managed subscription mirrors, alerts, DNS providers, settings, administrators, and audit logs.

**Tech Stack:** React 19, TypeScript 5.9, Vite, Tailwind CSS v4, `@base-ui/react`, `openapi-fetch`, TanStack Router / Query / Form, `zod/mini`, custom SVG telemetry charts, Lucide, `@dnd-kit`, Storybook 11, Vitest (jsdom + Browser Playwright), Playwright E2E, MSW v3.

## Architecture

Layered modular layout under `web/src/`:

- `src/api/` — typed `openapi-fetch` HTTP transport (`client.ts`), centralized query key factories (`queryKeys.ts`), SSE + fallback client (`sseClient.ts`, `dirtyGuards.ts`), and generated OpenAPI types (`schema.generated.ts`). Zero React or UI imports.
- `src/common/` — domain-agnostic utilities, formatters, and shared hooks (`hooks/`).
- `src/common/ui/` — design-system UI primitives (including custom SVG `TelemetryChart` and `DataTable`). The sole layer permitted to import restricted UI vendor packages (`@base-ui/react`, `lucide-react`).
- `src/i18n/` — EN / RU localization (`locales/en/`, `locales/ru/`) and language switcher (`LangSwitcher.tsx`).
- `src/modules/<name>/` — 21 domain feature modules (`account`, `admins`, `alerts`, `audit`, `auth`, `chains`, `cluster`, `cores`, `gateways`, `ip`, `live`, `mirrors`, `node-config`, `node-enrollment`, `nodes`, `overview`, `providers`, `settings`, `shell`, `subscriptions`, `users`), each structured as:
  - `model/` — pure domain logic, Zod validation schemas, and types (no React/TanStack/UI).
  - `api/` — API request functions (no React/UI).
  - `hooks/` — React Query/Form hooks and side effects.
  - `ui/` — presentational module components (no effects or direct `@/api/client`).
  - `index.ts` — mandatory public barrel.
- `src/pages/` — screen composition from modules (no effects or direct `@/api/client`).
- `src/app/` — app bootstrap, router, providers, and deterministic MSW mocks (`src/app/mocks/`).
- `src/styles/` — source design tokens (`tokens.json`), generated `tokens.css`, and `global.css`.
- `e2e/` — Playwright E2E specs (`e2e/specs/`) and fixtures running against live `waygated`.
- `scripts/` — token linter (`token-lint.mjs`, `build-tokens.mjs`), architecture checker (`arch-check.mjs`), OpenAPI drift checker (`api-check.mjs`), and visual UI verifier (`verify/`).

Storybook, visual diff (`verify:ui`), `auditPage`, and MSW details live in [`web/docs/VERIFY.md`](docs/VERIFY.md).

## Development

Run from repo root with `npm --prefix web run <script>` (or directly inside `web/`):

- `make web-install` — install dependencies (`npm --prefix web ci`).
- `npm --prefix web run dev` — start Vite dev server (use `VITE_API_MOCKS=on` for deterministic MSW mocks).
- `npm --prefix web run storybook` — start Storybook dev server on port `6006`.
- `npm --prefix web run api:generate` — regenerate `src/api/schema.generated.ts` from [`docs/openapi.yaml`](../docs/openapi.yaml).
- `npm --prefix web run tokens:build` — regenerate `src/styles/tokens.css` from `src/styles/tokens.json`.
- `npm --prefix web run format` — format files with Prettier.
- `npm --prefix web run build` — production build to `web/dist/`.

## Code Conventions & Engineering Rules

Enforced automatically by `eslint` (`--max-warnings 0`), Prettier, `token-lint.mjs`, and `arch-check.mjs`:

- Use `import type` for type-only imports (`@typescript-eslint/consistent-type-imports`); unused vars/params must be prefixed with `_`.
- Add all user-facing strings to both `src/i18n/locales/en/` and `src/i18n/locales/ru/` — never hardcode UI copy.
- Accompany new or modified UI components and screens with updated `*.stories.tsx` and tests.
- **UI vendor confinement:** `@base-ui/react` and `lucide-react` may be imported **only** in `src/common/ui/` (and tests/stories); `@dnd-kit/*` is permitted in interactive modules such as `chains`.
- **Module boundaries & zero cycles:** every `src/modules/<name>/` directory exposes its public API via `index.ts`; cross-module imports must use `@/modules/<name>` (deep imports forbidden); zero circular dependencies.
- **Layer dependency direction:**
  - `src/api/` cannot import React, TanStack, `common/`, `i18n/`, `modules/`, `pages/`, or `app/`.
  - `src/common/` and `src/common/ui/` must remain domain-agnostic (no `api/`, `i18n/`, `modules/`, `pages/`, or `app/`).
  - `src/modules/*/model/` cannot import React, TanStack, `@/api/client`, `common/ui/`, `pages/`, or `app/`.
  - `src/modules/*/api/` cannot import React, `common/ui/`, `pages/`, or `app/`.
  - `src/common/ui/`, `src/i18n/LangSwitcher.tsx`, `src/modules/*/ui/`, and `src/pages/` cannot call `useEffect`/`useLayoutEffect`; `modules/*/ui/` and `pages/` also cannot import `@/api/client` directly.
- **File size ceiling:** no source `.ts`/`.tsx` file in `src/` (excluding tests, stories, and `*.generated.ts`) may exceed **450 lines**.
- **Design tokens:** raw color literals and arbitrary `rounded-[...]` / `shadow-[...]` classes are forbidden outside `src/styles/tokens.css`. Edit tokens only in `src/styles/tokens.json` and run `tokens:build`.

## Testing (4 Mandatory Layers)

Keep each layer focused on its own contract — never duplicate checks across layers:

1. **Static checks, contracts, types & unit tests (`make web-check`):** runs `lint`, `format:check`, `tokens:check`, `api:check`, `typecheck`, `test` (`unit-node` + `unit-jsdom`), `test:verify:unit`, and `build`.
   - Prefer `createUser()` from `src/test/testUtils.tsx`, set `gcTime: 0` on test `QueryClient` instances, and restore spies with `vi.restoreAllMocks()`. Pure client-side form validation belongs here.
2. **Storybook (mandatory):** `npm --prefix web run test:stories` and `npm --prefix web run build-storybook`. Cover realistic data and edge cases (empty, loading, API/validation errors, long strings/overflow, mobile viewport, EN/RU). Place `...handlers` _after_ custom `http.*` overrides in `parameters.msw.handlers`; never use blind `setTimeout` sleeps. See [`web/docs/VERIFY.md`](docs/VERIFY.md).
3. **Visual & geometric UI verification (`verify:ui`):** `npm --prefix web run verify:ui -- --base origin/main` (and `--audit-only` for quick audits). Fix unintended diffs in code; accept intentional diffs individually by ID. See [`web/docs/VERIFY.md`](docs/VERIFY.md).
4. **Playwright E2E tests (mandatory):** `make web-e2e` against live `bin/waygated` (`-tags embedweb`) and PostgreSQL.
   - Default to the shared worker `harness` + `resetState()` (and `resetRuntimeSettings(api)` when mutating runtime settings). Reserve `startIsolated()` / `startIsolatedHarness()` for unreachable-API boot, reverse-tunnel, intentional `429` lockout, or primary-admin password/2FA mutations.
   - Assert toasts via `expectToast(page, ...)` (clear stacked toasts with `dismissAllToasts(page)`). Guard TOTP flows with `waitForSafeTotpWindow()` and `generateInvalidTotpCode()`.
   - Never bypass the UI under test with direct `api.post`/`api.patch` calls for the entity being verified (use `apiSeed` only for prerequisite setup). Exercise non-ideal operator orderings (swapping hops, editing earlier fields after later ones, selecting secondary inbounds).
   - Note: `MockAgentServer` simulates mTLS quickly in E2E and does not execute host-level `sing-box check`, port-bind checks, or firewall rules — cover host runtime invariants in Go agent tests.

## Pre-PR Checklist

Follow the root [`AGENTS.md`](../AGENTS.md#workflow) PR workflow and verify:

1. `make web-check` passes.
2. `npm --prefix web run test:stories` and `npm --prefix web run build-storybook` pass.
3. `npm --prefix web run verify:ui -- --base origin/main` passes with all unintended diffs resolved.
4. `make web-e2e` passes with coverage of realistic scenarios and edge cases.
5. Attach verification outputs and visual evidence in the PR `Evidence` section.
