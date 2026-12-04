# Waygate Frontend (`web/`) — Agent Instructions

Frontend supplement to the root [`AGENTS.md`](../AGENTS.md) for all React/TypeScript work under `web/`.

## Project Overview

`web/` is the Waygate administrative SPA console with EN / RU localization. It covers cluster overview and telemetry, nodes, multi-hop chains, external gateways, users and subscriptions, alerts, IP rotation and providers, settings, administrators, and audit logs.

**Tech Stack:** React 19, TypeScript 5.9, Vite, Tailwind CSS v4, `@ui-sdk/react`, TanStack Router / Query / Table / Form, Zod, Recharts, Lucide, `@dnd-kit`, Storybook 11, Vitest (jsdom + Browser Playwright), Playwright E2E, MSW v3.

## Architecture

Strict layered modular architecture under `web/src/`:

- `src/api/` — pure HTTP client (`client.ts`) and generated OpenAPI types (`schema.generated.ts`). Zero React or UI imports.
- `src/common/` — domain-agnostic utilities, formatters, and shared hooks (`hooks/`).
- `src/common/ui/` — design-system UI primitives. The sole layer permitted to import restricted UI vendor packages (`radix-ui`, `@ui-sdk/*`, `lucide-react`, `recharts`, `@tanstack/react-table`).
- `src/i18n/` — EN / RU localization (`locales/en/`, `locales/ru/`) and language switcher (`LangSwitcher.tsx`).
- `src/modules/<name>/` — domain feature modules (`account`, `admins`, `alerts`, `audit`, `auth`, `chains`, `cores`, `gateways`, `ip`, `live`, `nodes`, `overview`, `providers`, `settings`, `shell`, `subscriptions`, `users`), each structured as:
  - `model/` — pure domain logic, Zod validation schemas, and types (no React/TanStack/UI).
  - `api/` — API request functions (no React/UI).
  - `hooks/` — React Query/Form hooks and side effects.
  - `ui/` — presentational module components (no effects or direct `apiClient`).
  - `index.ts` — mandatory public barrel.
- `src/pages/` — screen composition from modules (no effects or direct `apiClient`).
- `src/app/` — app bootstrap, router, providers, and deterministic MSW mocks (`src/app/mocks/`).
- `src/styles/` — source design tokens (`tokens.json`), generated `tokens.css`, and `global.css`.
- `e2e/` — Playwright E2E specs (`e2e/specs/`) and fixtures running against live `waygated`.
- `scripts/` — token linter (`token-lint.mjs`, `build-tokens.mjs`), architecture checker (`arch-check.mjs`), OpenAPI drift checker (`api-check.mjs`), and visual UI verifier (`verify/`).

UI/UX specs and verification docs live in `docs/ui-ux-design/` and `web/docs/VERIFY.md`.

## Development

Run from repo root with `npm --prefix web run <script>` (or directly inside `web/`):

- `make web-install` — install dependencies (`npm --prefix web ci`).
- `npm --prefix web run dev` — start Vite dev server (use `VITE_API_MOCKS=on` for deterministic MSW mocks).
- `npm --prefix web run storybook` — start Storybook dev server on port `6006`.
- `npm --prefix web run api:generate` — regenerate `src/api/schema.generated.ts` from `docs/openapi.yaml`.
- `npm --prefix web run tokens:build` — regenerate `src/styles/tokens.css` from `src/styles/tokens.json`.
- `npm --prefix web run format` — format files with Prettier.
- `npm --prefix web run build` — production build to `web/dist/`.

## Code Conventions

- Strict ESLint (`--max-warnings 0`), Prettier, and TypeScript (`tsconfig.json` and `e2e/tsconfig.json`).
- Use `import type` for type-only imports (`@typescript-eslint/consistent-type-imports`).
- Unused variables/parameters are allowed only when prefixed with `_`.
- Add all user-facing strings to both `src/i18n/locales/en/` and `src/i18n/locales/ru/` — never hardcode UI copy.
- Keep `src/common/ui/`, `src/modules/*/ui/`, and `src/pages/` presentational; move data fetching, subscriptions, and side effects into `hooks/`.
- Accompany new or modified UI components and screens with updated `*.stories.tsx` and tests.

## Engineering Rules

Enforced automatically by `eslint`, `token-lint.mjs`, and `arch-check.mjs`:

- **UI vendor confinement:** `radix-ui`, `@ui-sdk/*`, `lucide-react`, `recharts`, and `@tanstack/react-table` may be imported **only** in `src/common/ui/` (and tests/stories); drag-and-drop (`@dnd-kit/*`) is permitted in interactive modules such as `chains`.
- **Module boundaries & zero cycles:**
  - Every directory under `src/modules/<name>/` must expose its public API via `index.ts`.
  - Cross-module imports must use the barrel (`@/modules/<name>`); deep imports (`@/modules/<name>/*`) are forbidden.
  - Circular dependencies between modules are forbidden.
- **Layer dependency direction:**
  - `src/api/` cannot import React, TanStack, `common/`, `i18n/`, `modules/`, `pages/`, or `app/`.
  - `src/common/` and `src/common/ui/` must remain domain-agnostic (no `api/`, `i18n/`, `modules/`, `pages/`, or `app/`).
  - `src/modules/*/model/` cannot import React, TanStack, `apiClient`, `common/ui/`, `pages/`, or `app/`.
  - `src/modules/*/api/` cannot import React, `common/ui/`, `pages/`, or `app/`.
  - `src/common/ui/`, `src/i18n/LangSwitcher.tsx`, `src/modules/*/ui/`, and `src/pages/` cannot call `useEffect`/`useLayoutEffect`; `modules/*/ui/` and `pages/` also cannot import `@/api/client` directly.
- **File size ceiling:** no source `.ts`/`.tsx` file in `src/` (excluding tests, stories, and `*.generated.ts`) may exceed **450 lines**.
- **Design tokens:** raw hex/rgb/hsl/oklch color literals and arbitrary `rounded-[...]` / `shadow-[...]` classes are forbidden outside `src/styles/tokens.css`. Edit tokens only in `src/styles/tokens.json` and run `tokens:build`.
- **MSW mock safety:** MSW activates strictly when `VITE_API_MOCKS=on` via dynamic import and is tree-shaken out of production builds; fixtures must use only RFC 5737 / RFC 3849 / RFC 1918 addresses and `example.com`.

## Testing

Frontend changes must pass **all four verification layers**:

1. **Static checks, contracts, types & unit tests (`make web-check`):**
   - `npm --prefix web run lint` (ESLint + `token-lint` + `arch-check`)
   - `npm --prefix web run format:check`
   - `npm --prefix web run tokens:check`
   - `npm --prefix web run api:check` (zero drift against `docs/openapi.yaml`)
   - `npm --prefix web run typecheck`
   - `npm --prefix web run test` (Vitest unit suite)
   - `npm --prefix web run build`
2. **Storybook (mandatory):**
   - `npm --prefix web run test:stories` — runs every `*.stories.tsx` in headless Chromium via Vitest Browser with `@storybook/addon-a11y` (`axe-core`, errors fail the run) and layout invariants (`icon-off-center`, `text-clipped`, `broken-image`).
   - `npm --prefix web run build-storybook` — verifies a clean static Storybook build.
   - New and updated components must include stories covering realistic data and edge cases (empty state, loading, API/validation errors, long strings/overflow, mobile viewport, EN/RU locales).
3. **Visual & geometric UI verification (`verify:ui`):**
   - `npm --prefix web run verify:ui -- --audit-only` — audits all routes and overlays at desktop (`1440×900`) and mobile (`390×844`) with zero console/5xx errors and zero horizontal overflow (`page-overflow-x`).
   - `npm --prefix web run verify:ui -- --base origin/main` — full visual and geometry diff against the base branch (`web/.verify/report.md`, `web/.verify/images/`). Fix unintended diffs in code; accept intentional task-driven diffs individually by ID (`verify:ui -- accept '<id>=<reason>'`).
   - `npm --prefix web run test:verify` — required when modifying `scripts/verify/`.
4. **Playwright UI E2E tests (mandatory):**
   - `make web-e2e` (or `npm --prefix web run test:e2e` after `make build`) — executes `web/e2e/specs/` in Chromium against live `bin/waygated`.
   - Cover realistic end-to-end user flows (create, edit, delete, filter, navigate, reload persistence) and edge cases (boundary values, invalid input, API failures, empty states, conflicts, narrow/mobile viewports, pairwise option combinations).

## Workflow

Follow the root [`AGENTS.md`](../AGENTS.md#workflow) process (mandatory worktree, PR template, up to 3 independent review waves until 0 findings).

Frontend pre-PR checklist:

1. `make web-check` passes.
2. `npm --prefix web run test:stories` and `npm --prefix web run build-storybook` pass.
3. `npm --prefix web run verify:ui -- --base origin/main` passes with all unintended diffs resolved.
4. `make web-e2e` passes with coverage of realistic scenarios and edge cases.
5. Attach verification outputs and visual evidence (screenshots/diffs) in the PR `Evidence` section.

## Skills

Use these skills for frontend, UI/UX, and browser verification tasks:

- **Design, UX & UI Quality:**
  - `frontend-design` — visual design direction, layout composition, and typography.
  - `impeccable` — UI critique, polish, simplification, animation, UX copy, accessibility, and design-token hygiene.
  - `ui-ux-pro-max` — design systems, accessibility, responsive layout, charts, and interaction patterns.
  - `web-design-guidelines` — auditing UI code against Web Interface Guidelines and accessibility standards.
- **React & API Integration:**
  - `vercel-react-best-practices` — React/TypeScript rendering performance, bundle optimization, and data-fetching patterns.
  - `openapi-spec-generation` & `rest-api-design` — when coordinating OpenAPI schema or REST contract changes with the backend.
- **UI Testing & Browser Verification:**
  - `webapp-testing` — testing and debugging local web apps with Playwright, screenshots, and browser console logs.
  - `playwright-cli` — automating browser flows and writing/debugging Playwright E2E specs.
  - `agent-browser` — interactive exploratory QA, live UI inspection, and screenshot capture.
- **Shared skills from root `AGENTS.md`:** `brainstorming`, `prototype`, `tdd`, `diagnosing-bugs`, `code-review`, `pr`.
