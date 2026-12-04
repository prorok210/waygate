# Waygate Frontend (`web/`) — Инструкции для агентов

Дополнение к корневому [`AGENTS.md`](../AGENTS.md) для всех задач во фронтенде (`web/`).

## Project Overview

`web/` — административная SPA-консоль Waygate с поддержкой локализации EN / RU. Покрывает обзор кластера и телеметрию, управление узлами, многозвенными цепочками, внешними шлюзами, пользователями и подписками, алертами, IP-ротацией и провайдерами, настройками, администраторами и журналом аудита.

**Технологии:** React 19, TypeScript 5.9, Vite, Tailwind CSS v4, `@ui-sdk/react`, TanStack Router / Query / Table / Form, Zod, Recharts, Lucide, `@dnd-kit`, Storybook 11, Vitest (jsdom + Browser Playwright), Playwright E2E, MSW v3.

## Architecture

Строгая слоёная модульная архитектура внутри `web/src/`:

- `src/api/` — чистый HTTP-клиент (`client.ts`) и автогенерируемые OpenAPI-типы (`schema.generated.ts`). Без React и UI.
- `src/common/` — доменно-независимые утилиты, форматирование, хуки (`hooks/`).
- `src/common/ui/` — библиотека UI-примитивов и дизайн-системы. Единственный слой, которому разрешено импортировать ограниченные UI-вендорные пакеты (`radix-ui`, `@ui-sdk/*`, `lucide-react`, `recharts`, `@tanstack/react-table`).
- `src/i18n/` — локализация EN / RU (`locales/en/`, `locales/ru/`) и переключатель языка (`LangSwitcher.tsx`).
- `src/modules/<name>/` — доменные фича-модули (`account`, `admins`, `alerts`, `audit`, `auth`, `chains`, `cores`, `gateways`, `ip`, `live`, `nodes`, `overview`, `providers`, `settings`, `shell`, `subscriptions`, `users`), каждый со структурой:
  - `model/` — чистая доменная логика, схемы валидации (Zod), типы (без React/TanStack/UI).
  - `api/` — функции запросов к API-клиенту (без React/UI).
  - `hooks/` — React Query/Form хуки и сайд-эффекты.
  - `ui/` — презентационные компоненты модуля (без эффектов и прямого `apiClient`).
  - `index.ts` — обязательный публичный barrel модуля.
- `src/pages/` — композиция экранов из модулей (без эффектов и прямого `apiClient`).
- `src/app/` — инициализация приложения, роутер, провайдеры и детерминированные MSW-моки (`src/app/mocks/`).
- `src/styles/` — исходные дизайн-токены (`tokens.json`), генерируемый `tokens.css` и `global.css`.
- `e2e/` — Playwright E2E-тесты (`e2e/specs/`) и фикстуры против живого `waygated`.
- `scripts/` — проверки токенов (`token-lint.mjs`, `build-tokens.mjs`), архитектуры (`arch-check.mjs`), OpenAPI (`api-check.mjs`) и визуальной UI-верификации (`verify/`).

UI/UX-спецификации и документация верификации находятся в `docs/ui-ux-design/` и `web/docs/VERIFY.md`.

## Development

Все команды можно запускать из корня с `npm --prefix web run <script>` или напрямую из `web/`:

- `make web-install` — установка зависимостей (`npm --prefix web ci`).
- `npm --prefix web run dev` — запуск Vite dev-сервера (с `VITE_API_MOCKS=on` работает на детерминированных MSW-моках).
- `npm --prefix web run storybook` — запуск Storybook dev-сервера на порту `6006`.
- `npm --prefix web run api:generate` — перегенерация `src/api/schema.generated.ts` из `docs/openapi.yaml`.
- `npm --prefix web run tokens:build` — генерация `src/styles/tokens.css` из `src/styles/tokens.json`.
- `npm --prefix web run format` — автоформатирование Prettier.
- `npm --prefix web run build` — production-сборка в `web/dist/`.

## Code Conventions

- Строгий ESLint (`--max-warnings 0`), Prettier и TypeScript (`tsconfig.json` и `e2e/tsconfig.json`).
- Используй `import type` для импорта типов (`@typescript-eslint/consistent-type-imports`).
- Неиспользуемые аргументы/переменные допускаются только с префиксом `_`.
- Все пользовательские строки выноси в `src/i18n/locales/en/` и `src/i18n/locales/ru/` синхронно — никакого хардкода текстов в компонентах.
- Компоненты в `src/common/ui/`, `src/modules/*/ui/` и `src/pages/` держи чистыми и презентационными; всю работу с запросами, подписками и эффектами выноси в `hooks/`.
- Новые и изменённые UI-компоненты и экраны сопровождай актуальными `*.stories.tsx` и тестами.

## Engineering Rules

Эти архитектурные ограничения проверяются автоматически (`eslint`, `token-lint.mjs`, `arch-check.mjs`) и не могут быть обойдены:

- **Инкапсуляция UI-вендоров:** `radix-ui`, `@ui-sdk/*`, `lucide-react`, `recharts` и `@tanstack/react-table` разрешено импортировать **только** в `src/common/ui/` (и в тестах/stories); drag-and-drop (`@dnd-kit/*`) допускается в интерактивных модулях (например, `chains`).
- **Границы модулей и отсутствие циклов:**
  - Каждый каталог в `src/modules/<name>/` обязан экспортировать публичный API через `index.ts`.
  - Импорт из другого модуля разрешён только через barrel (`@/modules/<name>`), глубокие импорты (`@/modules/<name>/*`) запрещены.
  - Циклические зависимости между модулями запрещены.
- **Направление зависимостей слоёв:**
  - `src/api/` не импортирует React, TanStack, `common/`, `i18n/`, `modules/`, `pages/`, `app/`.
  - `src/common/` и `src/common/ui/` не зависят от доменных слоёв (`api/`, `i18n/`, `modules/`, `pages/`, `app/`).
  - `src/modules/*/model/` не зависит от React, TanStack, `apiClient`, `common/ui/`, `pages/`, `app/`.
  - `src/modules/*/api/` не зависит от React, `common/ui/`, `pages/`, `app/`.
  - `src/common/ui/`, `src/i18n/LangSwitcher.tsx`, `src/modules/*/ui/` и `src/pages/` не вызывают `useEffect`/`useLayoutEffect`; `modules/*/ui/` и `pages/` также не импортируют `@/api/client` напрямую.
- **Лимит размера файла:** любой исходный `.ts`/`.tsx` файл в `src/` (кроме тестов, stories и `*.generated.ts`) не должен превышать **450 строк**.
- **Дизайн-токены:** сырые hex/rgb/hsl/oklch цвета, произвольные `rounded-[...]` и `shadow-[...]` запрещены вне `src/styles/tokens.css`. Изменяй токены только в `src/styles/tokens.json` с последующим `tokens:build`.
- **Безопасность MSW-моков:** MSW активируется строго при `VITE_API_MOCKS=on` через динамический импорт и не попадает в production-бандл; в фикстурах используются только RFC 5737 / RFC 3849 / RFC 1918 адреса и `example.com`.

## Testing

Фронтенд-изменения обязаны проходить **все четыре уровня проверок**:

1. **Статика, контракты, типы и unit-тесты (`make web-check`):**
   - `npm --prefix web run lint` (ESLint + `token-lint` + `arch-check`)
   - `npm --prefix web run format:check`
   - `npm --prefix web run tokens:check`
   - `npm --prefix web run api:check` (отсутствие дрейфа с `docs/openapi.yaml`)
   - `npm --prefix web run typecheck`
   - `npm --prefix web run test` (Vitest unit-тесты)
   - `npm --prefix web run build`
2. **Storybook (обязательно):**
   - `npm --prefix web run test:stories` — запуск всех `*.stories.tsx` в headless Chromium через Vitest Browser с проверкой доступности `@storybook/addon-a11y` (`axe-core`, ошибки валят прогон) и layout-инвариантов (`icon-off-center`, `text-clipped`, `broken-image`).
   - `npm --prefix web run build-storybook` — проверка чистой сборки статического Storybook.
   - Для новых и изменённых компонентов обязательно добавляй/обновляй stories с реальными данными и краевыми состояниями (пустое состояние, загрузка, ошибки API/валидации, длинные строки/переполнение, мобильный viewport, локали EN/RU).
3. **Визуальная и геометрическая UI-верификация (`verify:ui`):**
   - `npm --prefix web run verify:ui -- --audit-only` — аудит всех маршрутов и оверлеев на desktop (`1440×900`) и mobile (`390×844`) с проверкой отсутствия console/5xx ошибок и горизонтального переполнения (`page-overflow-x`).
   - `npm --prefix web run verify:ui -- --base origin/main` — сравнение визуального и геометрического диффа с базовой веткой (артефакты в `web/.verify/report.md` и `web/.verify/images/`). Непреднамеренные диффы исправляй в коде; намеренные принимай точечно по ID (`verify:ui -- accept '<id>=<reason>'`).
   - `npm --prefix web run test:verify` — при правках в `scripts/verify/`.
4. **UI E2E-тесты Playwright (обязательно):**
   - `make web-e2e` (или `npm --prefix web run test:e2e` после `make build`) — прогон `web/e2e/specs/` в Chromium против собранного `bin/waygated`.
   - Покрывай реальные пользовательские потоки (создание, редактирование, удаление, фильтрация, навигация, сохранение состояния после reload) и краевые случаи (граничные значения и невалидный ввод, ошибки сервера, пустые данные, конфликты, мобильная/узкая вёрстка, парные комбинации настроек).

## Workflow

Следуй общему процессу из корневого [`AGENTS.md`](../AGENTS.md#workflow) (обязательный worktree, PR по шаблону, до 3 волн независимого ревью до 0 замечаний).

Чеклист фронтенд-изменений перед PR:

1. Пройден `make web-check`.
2. Пройдены `npm --prefix web run test:stories` и `npm --prefix web run build-storybook`.
3. Пройден `npm --prefix web run verify:ui -- --base origin/main` (все непреднамеренные диффы устранены).
4. Пройдены Playwright E2E-тесты `make web-e2e` с проверкой реальных сценариев и краевых случаев.
5. В секцию `Evidence` описания PR приложены результаты проверок и визуальные подтверждения (скриншоты/диффы для UI-изменений).

## Skills

При работе с фронтендом и UI/UX используй следующие скилы:

- **Дизайн, UX и качество UI:**
  - `frontend-design` — визуальное проектирование, композиция, типографика и проработка новых интерфейсов.
  - `impeccable` — аудит, полировка, упрощение, анимация, UX-копирайтинг, доступность и работа с дизайн-токенами.
  - `ui-ux-pro-max` — паттерны дизайн-систем, доступности, адаптивной вёрстки, графиков и интерактивных сценариев.
  - `web-design-guidelines` — аудит UI-кода на соответствие Web Interface Guidelines и стандартам доступности.
- **React-инженерия:**
  - `vercel-react-best-practices` — оптимизация рендеринга, размера бандла и работы с данными в React/TypeScript.
- **UI-тестирование и браузерная проверка:**
  - `webapp-testing` — тестирование и отладка локального веб-приложения с Playwright, скриншоты и разбор логов браузера.
  - `playwright-cli` — автоматизация браузерных сценариев и написание/отладка Playwright E2E-тестов.
  - `agent-browser` — интерактивное исследовательское QA, проверка живого UI и снятие скриншотов.
- **Общие скилы из корневого `AGENTS.md`:** `brainstorming`, `prototype`, `tdd`, `diagnosing-bugs`, `code-review`, `pr`.
