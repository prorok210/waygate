# План развития Waygate (`ROADMAP`)

Краткая карта реализованных этапов и дальнейших направлений развития проекта. Рабочий процесс и требования к проверкам описаны в [`AGENTS.md`](../AGENTS.md) и [`CONTRIBUTING.md`](../CONTRIBUTING.md).

---

## Фаза 0 — Базовый каркас *(выполнено)*

- Каркас Go-сервисов (`cmd/waygated`, `cmd/waygate-agent`, `internal/version`) и SPA-приложения (`web/` на React + TypeScript + Vite).
- Единый `Makefile` (`help`, `web-install`, `web-build`, `web-check`, `web-e2e`, `test`, `lint`, `generate`, `generate-check`, `coverage`, `build`, `build-linux`, `gitleaks`, `check`, `hooks`, `clean`) и `.gitleaks.toml`.
- Архитектурная документация (`docs/ARCHITECTURE.md`, `docs/API_CONTRACT.md`, `docs/openapi.yaml`).

---

## Фаза 1 — Ядро Control Plane и Node Agent *(выполнено)*

1. **Протокол, PKI и шифрование (`internal/proto`, `internal/pki`, `internal/crypto`):**
   - Контракт обмена `waygated <-> waygate-agent` (`DisallowUnknownFields`, без утечек секретов), включая `POST /agent/v1/probe/transit`.
   - Внутренний ECDSA P-256 CA, выпуск/ротация/статус mTLS-сертификатов (`waygated pki <init|issue-node|rotate-node|status>`, `SIGHUP` hot-reload, `waygated reality keygen`).
   - AES-256-GCM шифрование чувствительных столбцов SQLite (`v1:<base64>`, ключ `master.key` с правами `0600`).
2. **Хранилище, драйверы ядер и генератор Xray (`internal/store`, `internal/core`, `internal/xray`):**
   - SQLite WAL (раздельные RW/RO пулы), версионированные SQL-миграции, атомарный бэкап (`VACUUM INTO`), CRUD-репозитории.
   - Реестр драйверов ядер `CoreDriver` (`xray`, `haproxy`) и генератор Xray-конфигов (`xhttp`/`vision`, граф цепочек `1..16` хопов, `exit_sni_mux` + `acceptProxyProtocol`, `self_steal`/`external` SNI, fail-closed блокировка приватных CIDR/доменов, loopback gRPC API `127.0.0.1:10085`).
3. **Мультиформатные подписки (`internal/sub`):**
   - Форматы `VLESS base64`, `sing-box` JSON, `Clash / Mihomo` YAML, `json` и настраиваемая HTML-страница со встроенным SVG QR-кодом.
   - Изолированный read-only Subscription HTTP listener без админских маршрутов и с per-IP rate limiting.
4. **Node Agent (`internal/agent`, `cmd/waygate-agent`):**
   - mTLS HTTP/JSON-сервер (TLS 1.3, `RequireAndVerifyClientCert`).
   - Динамический контроллер ядер `CoreController` (`CoreManager`: `none` в agent-first режиме, `xray` и `haproxy`) с dry-run валидацией, атомарным применением и автооткатом на `last-good`.
   - Сбор метрик из `/proc`/`/sys`, Xray gRPC `HandlerService`/`StatsService` и изолированные пробы upstream/transit.
5. **Синхронизация и CLI (`internal/sync`, `internal/config`, `cmd/waygated`):**
   - Загрузка и валидация конфигов, синхронизация узлов, live-управление пользователями, CLI-команды и сквозные интеграционные тесты.

---

## Фаза 2 — Авторизация, Web UI, Мониторинг, Telegram и Шлюзы *(выполнено)*

1. **Авторизация и Admin API (`internal/auth`, `internal/server`, `docs/openapi.yaml`):**
   - Argon2id, сессии в SQLite (SHA-256 токены, `HttpOnly`/`SameSite=Strict`), CSRF, rate-limiting, TOTP 2FA с recovery-кодами, управление администраторами, runtime `app_settings`, SSE-стрим событий и аудит-лог.
   - Полный контракт `/api/v1/*` в `docs/openapi.yaml` с контрактными тестами и автогенерацией TypeScript-типов.
2. **Мониторинг и уведомления (`internal/metrics`, `internal/notify`):**
   - Фоновый сбор метрик и retention cleanup, пороговые алерты с `duration_sec`, дедупликацией и `mutes`, входящий security webhook и Telegram-бот с read-only командами.
3. **Внешние шлюзы (`internal/upstream`):**
   - Парсер и fail-closed валидатор URI (`vless://`, `vmess://`, `trojan://`, `ss://`, `socks5://`, `http://`) и WireGuard-конфигов, сборка Xray outbound и изолированные пробы через агент.
4. **Административная SPA-консоль (`web/`):**
   - Модульная архитектура на React 19, TypeScript, Tailwind CSS v4, TanStack (Router, Query, Table, Form) и системе дизайн-токенов (локализация EN/RU).
   - Полный цикл проверок: `make web-check`, Storybook (`test:stories` + axe-core a11y + layout-инварианты), визуальный верификатор (`verify:ui`) и Playwright Chromium E2E (`make web-e2e`).

---

## Фаза 3 — Мониторинг и ротация IP, Провайдеры и Плагины *(выполнено)*

1. **Менеджер IP и провайдеров (`internal/ipmgmt`, `cmd/waygate-provider-example`):**
   - Периодическая проверка здоровья IPv4/IPv6 узлов (`ip_checks`, алерты `ip_unhealthy`).
   - Единый интерфейс `Provider` (`vm` и `dns`), встроенные адаптеры (`manual`, `hetzner`, `sprintbox`, `cloudflare`) и загрузка внешних исполняемых плагинов из `providers_dir` по протоколу JSON-over-stdio v1 ([`docs/PROVIDER_PLUGINS.md`](PROVIDER_PLUGINS.md)).
   - Возобновляемый state-machine ротации IP (`plan` → `gate` → `cutover` → `verify` / `rollback`).
2. **UI раздела IP и провайдеров:** статус IP, история проверок, управление `vm`/`dns`-провайдерами и пошаговый мастер замены IP с откатом.

---

## Фаза 4 — Универсальные узлы, многозвенные цепочки и Multi-Core *(выполнено)*

- Универсальные узлы и многозвенные цепочки (`docs/CHAINS_ARCHITECTURE.md`): графовый компилятор `internal/xray/chains.go`, `transit_family` (`ipv4`, `ipv6`, `ipv6_prefer`, `ipv4_prefer`, `wg0`) с нативным fallback и статусом `DEGRADED`, реверсный топологический порядок reconcile и точный учёт трафика на входном хопе.
- Поддержка HAProxy (`core_type: "haproxy"`) для L4 SNI/TCP passthrough-узлов, единые эндпоинты `/agent/v1/core/*` и интеграция multi-core в Web UI и E2E-тесты.

---

## Дальнейшие направления

- Расширение экосистемы внешних VM/DNS-провайдеров и диагностических проб маршрутов.
- Развитие аналитики трафика, гибких политик квот и дополнительных форматов подписок.
- Непрерывное повышение покрытия E2E, Storybook-сценариев и визуальной регрессии UI.
