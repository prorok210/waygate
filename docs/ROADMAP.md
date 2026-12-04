# План реализации `waygate` (`ROADMAP`)

Разработка ведётся пофазно через swarm: каждый кодер работает в изолированном `workspace: "share"` на собственной feature-ветке от `origin/main` со строго непересекающимся списком файлов, каждый PR проходит независимое двухстороннее ревью (`r-spec` + `r-security`) до **0 замечаний** + зелёный `make check` в чистом worktree → squash merge в `main`.

---

## Фаза 0 — Bootstrap репозитория *(выполнено)*

- Приватный репозиторий `prorok210/waygate`, ветка `main`.
- `AGENTS.md`, `README.md`, `docs/ARCHITECTURE.md`, `docs/ROADMAP.md`, `docs/SWARM_PLAYBOOK.md`.
- Базовый компилируемый каркас Go (`cmd/waygated`, `cmd/waygate-agent`, `internal/version`) и TypeScript SPA (`web/` на React + TypeScript + Vite + `go:embed`).
- Рабочий `Makefile` (`help`, `web-install`, `web-build`, `web-check`, `web-e2e`, `test`, `lint`, `generate`, `generate-check`, `coverage`, `build`, `build-linux`, `gitleaks`, `check`, `hooks`, `clean`) и `.gitleaks.toml`.

---

## Фаза 1 — Ядро Control Plane и Node Agent *(выполнено — локально и в in-memory E2E)*

**Цель:** полностью работающий backend + mTLS node-agent + нативная генерация Xray-конфигов + мультиформатные подписки (проверяется in-memory e2e-тестами `waygated <-> waygate-agent`).

### Параллельные workstreams (нулевое пересечение файлов)

1. **`w1-proto-pki`** — `internal/proto/**`, `internal/pki/**`, `internal/crypto/**` *(выполнено)*
   - Общие типы JSON-контракта `waygated <-> waygate-agent` (строгий `DisallowUnknownFields`, без утечек секретов), включая `POST /agent/v1/probe/transit`.
   - Внутренний ECDSA P-256 CA + выпуск/ротация/проверка mTLS-сертификатов (`waygated pki <init|issue-node|rotate-node|status>`, `SIGHUP` reload, `waygated reality keygen`).
   - Симметричное шифрование секретных столбцов SQLite (`AES-256-GCM`, `v1:<base64>` + `0600` key file).
   - Unit-тесты + `-race`.

2. **`w1-store-xray`** — `internal/store/**`, `internal/xray/**` *(выполнено)*
   - SQLite WAL (`modernc.org/sqlite`) + squashed-схема `0001_init.sql` (17 активных пользовательских таблиц + `schema_migrations`, после удаления legacy-таблиц/слотов в `#120`) + атомарный бэкап (`VACUUM INTO`) + CRUD-репозитории (admins, sessions, users/subscriptions 1:N, app_settings, nodes, external_gateways, chains/chain_hops/subscription_chains, metrics, alerts, ip_checks, providers, rotations, audit).
   - Нативный генератор Xray-конфигов (универсальные узлы, `xhttp` и `vision`, `transit-v4/v6` и граф цепочек, `exit_sni_mux` + `acceptProxyProtocol`, `self_steal` + `external` SNI с полной валидацией, явная блокировка приватных CIDR/доменов без `geoip.dat`, loopback gRPC API `127.0.0.1:10085`).
   - Unit-тесты + `-race` (проверка fail-closed маршрутизации, запрета `blackhole` в подписках, валидации `external` dest, миграций и CRUD).

3. **`w1-sub-formats`** — `internal/sub/**` *(выполнено)*
   - Генератор подписок: `VLESS base64` (+ `Subscription-Userinfo`, `Profile-Title`, `Profile-Update-Interval`), `sing-box` JSON (с авто-fallback в `vless` для XHTTP и заголовком `X-Waygate-Format-Warning` при явном `?format=singbox`), `Clash / Mihomo` YAML, `json` и настраиваемая HTML-страница (`sub_page_template_file`, встроенный SVG QR-код и кнопки импорта без внешних ресурсов).
   - Автоопределение формата по `User-Agent` / `Accept` + явный `?format=...`, обработка статусов (`disabled`, `expired`, `limited`).
   - Изолированный HTTP handler для Subscription listener (`127.0.0.1:8091`, zero admin routes, `GET`/`HEAD`, per-IP rate limit).
   - Unit-тесты всех форматов и security-границ.

4. **`w1-agent`** — `internal/agent/**`, `cmd/waygate-agent/**` *(выполнено)*
   - mTLS HTTP-сервер на `wg0`/loopback (TLS 1.3, `RequireAndVerifyClientCert`, `--role node` после `#120`).
   - Менеджер `xray`: `xray run -test`, атомарная подмена конфига, автооткат на `xray-last-good.json` (fallback `last-good.json`, если `xray_last_good_path` не задан), клиент к Xray gRPC (`HandlerService` live add/remove users + `StatsService` трафик) с mockable интерфейсом для unit-тестов.
   - Сборщик системных метрик из `/proc` и `/sys` (CPU %, RAM, Net Rx/Tx, Disk, LoadAvg, Uptime) с unit-тестами на фикстурах `/proc`.
   - On-demand upstream prober и межузловой transit prober (`POST /agent/v1/probe/transit`) в изолированном режиме.

5. **Интеграция Фазы 1 (`w1-server-core`, после мержа #1–#4):** `internal/sync/**`, `internal/config/**`, `cmd/waygated/**` *(выполнено)*
   - Связка `waygated`: загрузка конфига, синхронизатор с агентами (push config + live user sync + опрос трафика и сброс квот), запуск изолированного Subscription listener'а, CLI `waygated pki` / `reality` / `admin <init|reset-password>` / `backup` / `serve` + `SIGHUP` hot-reload.
   - Сквозной in-memory интеграционный тест `waygated <-> mTLS waygate-agent` (с mock Xray runner).

---

## Фаза 2 — Безопасная авторизация, TypeScript Web UI, Мониторинг, Telegram и Шлюзы *(выполнено — локально и в Playwright E2E)*

**Цель:** полноценный единый приватный Web UI (`go:embed`) со всеми повседневными операциями + системный мониторинг и Telegram-алерты + управление внешними шлюзами (`external_gateways`).

### Параллельные workstreams

1. **`w2-auth-api`** — `internal/auth/**`, `internal/server/**`, `docs/openapi.yaml` *(выполнено)*
   - Argon2id пароли, сессии в SQLite (SHA-256 токены, `HttpOnly`/`SameSite=Strict`), CSRF-защита, rate-limiter логина, TOTP 2FA (RFC 6238 + recovery-коды), управление администраторами, runtime `app_settings`, аудит-лог.
   - Полный Admin REST API `/api/v1/*` (56 путей в `docs/openapi.yaml` после `#120` с контрактными тестами `kin-openapi` и проверкой типов `openapi-typescript`).
   - Интеграция `web.DistFS` (`go:embed`) на Admin listener (`127.0.0.1:8090`).

2. **`w2-metrics-notify`** — `internal/metrics/**`, `internal/notify/**` *(выполнено)*
   - Фоновый коллектор системных метрик с агентов в `metric_samples` + retention cleanup.
   - Движок пороговых алертов (CPU, RAM, сеть, диск, `node_down`, `xray_down`, `transit_down`, `ip_unhealthy`, `cert_expiry_days`) с `duration_sec`, дедупликацией и `muted_until`.
   - Telegram-бот (корректный парсинг Unix timestamp `int64`, алерты firing/resolved, read-only команды `/start`, `/help`, `/status`, `/nodes`, `/alerts`).

3. **`w2-upstreams`** — `internal/upstream/**` *(выполнено; после `#120` используется только для External Gateways)*
   - Парсер и fail-closed валидатор URI (`vless://`, `vmess://`, `trojan://`, `ss://`, `socks5://`, `http://`) и WireGuard-конфига (запрет loopback/private/вложенных цепочек).
   - Сборка Xray outbound и live-проба внешних шлюзов через агент.

4. **`w2-web-ui`** — `web/**` *(выполнено)*
   - Чистый, быстрый TypeScript SPA (React + TypeScript + Vite) с тёмной/светлой темой, адаптивной версткой (EN/RU), без тяжёлых внешних runtime-зависимостей (`react`, `react-dom`):
     - Login + TOTP 2FA + настройка 2FA;
     - **Dashboard / Мониторинг:** карточки узлов + графики CPU / RAM / Network Rx-Tx / Disk (`1h`/`6h`/`24h`/`7d`) + активные алерты и редактирование порогов;
     - **Пользователи и подписки:** модель 1:N, быстрое создание/продление/лимит/отключение, мгновенная копия ссылки + QR-код + превью форматов;
     - **Шлюзы / Цепочки:** управление внешними шлюзами и визуальный конструктор многохоповых цепочек;
     - **Узлы, Настройки и Аудит:** статус узлов, версия Xray, принудительный sync/restart, настройки страницы подписок/Telegram/админов/бэкапов, журнал действий.
   - Unit/component тесты (`vitest`) + `tsc --noEmit` + `vite build` + Playwright Chromium E2E (`web/e2e/waygate.spec.ts`, 15 сценариев против собранного `bin/waygated`).

---

## Фаза 3 — Мониторинг и замена IP, Провайдеры и интеграция с `vpn-stack`

**Цель:** универсальный мастер мониторинга и замены IP + адаптеры провайдеров + дополнительная Ansible-роль в `prorok210/vpn-stack` + живая обкатка на 2-VM стенде.

### Workstreams

1. **`w3-ipmgmt-providers`** — `internal/ipmgmt/**`, `cmd/waygate-provider-example/**` *(выполнено в репозитории; живые вызовы внешних API требуют проверки на стенде)*
   - Мониторинг здоровья IPv4/IPv6 узлов (TCP/TLS/REALITY пробы, история в `ip_checks`, алерты `ip_unhealthy`).
   - Единый интерфейс `Provider` (категории `vm` и `dns`) + встроенные реализации (`manual`, `hetzner`, `cloudflare`, `sprintbox` с настраиваемыми эндпоинтами) + загрузка внешних исполняемых плагинов из `providers_dir` по протоколу JSON-over-stdio v1 ([`docs/PROVIDER_PLUGINS.md`](PROVIDER_PLUGINS.md), пример `cmd/waygate-provider-example/main.go`).
   - Возобновляемый state-machine замены IP (`plan` → `gate` → `cutover` → `verify` / `rollback`) с персистенцией в `ip_rotations`.
2. **`w3-web-ip-ui`** — `web/src/pages/IpProvidersPage.tsx`, `web/src/pages/IpProvidersSections.tsx`, `internal/server/handlers_ops.go` *(выполнено в репозитории)*
   - Вкладка «IP и провайдеры» в Web UI: статус каждого IP, история проверок, управление `vm`/`dns`-провайдерами (включая плагины), пошаговый мастер замены IP с предпросмотром плана и кнопкой отката.
3. **`w3-vpn-stack-role`** *(в процессе / во внешнем репозитории `prorok210/vpn-stack` и на 2-VM стенде)*
   - Дополнительная Ansible-роль `ansible/roles/waygate/` + `playbooks/waygate.yml` (деплой `waygated` + `waygate-agent` + нативный `xray` по `SHA256SUMS`, systemd hardening, стыковка с `base`, `overlay`, `cover_site`, `cp_proxy`, `sni_mux` и `verify`, без поломки существующего Remnawave-стека).
   - Живая runtime-обкатка на одноразовом 2-VM стенде.

---

## Фаза 4 — Универсальные узлы, многозвенные цепочки и дальнейшие шаги

1. **Универсальные узлы, внешние шлюзы и многозвенные цепочки (`docs/CHAINS_ARCHITECTURE.md`)** *(выполнено в репозитории)*
   - Единая squashed-миграция `0001_init.sql` (`publish_ipv6`, `wg_ip`, `external_gateways`, `chains`, `chain_hops`, `subscription_chains`).
   - Графовый генератор `internal/xray/chains.go` (`1..4` хопа, `transit_family`: `ipv4`/`ipv6`/`wg0`, реверсный топологический порядок reconcile, учёт `#c<chainID>` строго на `hop_order = 0`).
   - API `/api/v1/gateways*`, `/api/v1/chains*`, UI (`GatewaysPage.tsx`, `ChainsPage.tsx`) и Playwright E2E.
2. **Зачистка legacy и дальнейшие шаги:**
   - **Удаление legacy и сквош миграций (`#120`):** *(выполнено в репозитории)* удалены роли узлов, legacy-слоты/upstreams, `Direct Exit` compat-слой, а миграции объединены в `0001_init.sql`.
   - **Этап 1 — Agent-First ноды и динамическое переключение ядер (`#176`, `#177`):** *(выполнено в репозитории)* агент поддерживает режим `core_type: "none"` (телеметрия и хост-метрики работают без активного прокси-ядра), детект `installed_cores` и динамический `CoreController` (`POST /agent/v1/core/activate`, `/stop`); Control Plane поддерживает `POST /api/v1/nodes/probe-agent` (pre-add автоопределение IP/WG/ОС/ядер без записи в БД) и fail-closed `POST /api/v1/nodes/{id}/core/switch`.
   - **Этап 2 — Непривилегированный установщик бинарника Xray (`#179`):** *(выполнено в репозитории)* безопасная установка, обновление и переустановка бинарника Xray силами `waygate-agent` без `root` и без `apt`/`dnf` в `/var/lib/waygate-agent/cores/xray/versions/<version>/xray` с атомарным симлинком `/var/lib/waygate-agent/cores/xray/current` (`AmbientCapabilities=CAP_NET_BIND_SERVICE` на `xray.service`), проверкой `SHA-256`, `xray run -test` и автооткатом на `previous`; в Control Plane добавлены `POST /api/v1/nodes/{id}/core/install` (`direct` и `proxy_via_cp` с SSRF-safe загрузкой и mTLS-потоком), `GET /api/v1/nodes/{id}/core/install/status`, аудит и SSE-уведомления.
   - **Внешний деплой и runtime-проверка на 2-VM стенде:** публикация роли в `prorok210/vpn-stack` и сквозная проверка с реальным `systemd`, бинарником `xray` + gRPC, `/proc`/`/sys`, `wg0`, `sni_mux :443` и живыми внешними API.
