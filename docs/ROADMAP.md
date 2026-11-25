# План реализации `waygate` (`ROADMAP`)

Разработка ведётся пофазно через swarm: каждый кодер работает в изолированном `workspace: "share"` на собственной feature-ветке от `origin/main` со строго непересекающимся списком файлов, каждый PR проходит независимое двухстороннее ревью (`r-spec` + `r-security`) до **0 замечаний** + зелёный `make check` в чистом worktree → squash merge в `main`.

---

## Фаза 0 — Bootstrap репозитория *(выполнено)*

- Приватный репозиторий `prorok210/waygate`, ветка `main`.
- `AGENTS.md`, `README.md`, `docs/ARCHITECTURE.md`, `docs/ROADMAP.md`, `docs/SWARM_PLAYBOOK.md`.
- Базовый компилируемый каркас Go (`cmd/waygated`, `cmd/waygate-agent`, `internal/version`) и TypeScript SPA (`web/` на React + TypeScript + Vite + `go:embed`).
- Рабочий `Makefile` (`test`, `web-install`, `web-check`, `build`, `build-linux`, `gitleaks`, `check`, `hooks`) и `.gitleaks.toml`.

---

## Фаза 1 — Ядро Control Plane и Node Agent (замена Remnawave)

**Цель:** полностью работающий backend + mTLS node-agent + нативная генерация Xray-конфигов + мультиформатные подписки (проверяется in-memory e2e-тестами `waygated <-> waygate-agent`).

### Параллельные workstreams (нулевое пересечение файлов)

1. **`w1-proto-pki`** — `internal/proto/**`, `internal/pki/**`, `internal/crypto/**`
   - Общие типы JSON-контракта `waygated <-> waygate-agent` (строгий `DisallowUnknownFields`, без утечек секретов).
   - Внутренний ECDSA P-256 CA + выпуск/валидация mTLS-сертификатов (`waygated pki init`, генерация node cert с SAN `wg0`/loopback).
   - Симметричное шифрование секретных столбцов SQLite (`XChaCha20-Poly1305` / `AES-256-GCM` + `0600` key file).
   - Unit-тесты + `-race`.

2. **`w1-store-xray`** — `internal/store/**`, `internal/xray/**`
   - SQLite WAL (`modernc.org/sqlite`) + версионированные миграции для всех таблиц из `docs/ARCHITECTURE.md` + атомарный бэкап (`VACUUM INTO`) + CRUD-репозитории (admins, sessions, nodes, users, slots, upstreams, metrics, alerts, ip_checks, providers, rotations, audit).
   - Нативный генератор Xray-конфигов (`relay`, `exit` с `transit-v4/v6`, `exit_sni_mux` + `acceptProxyProtocol`, `self_steal` + `external` SNI с полной валидацией, конфигурируемые имена `Relay`/`Exit` + нумерация `1..N`, loopback gRPC API `127.0.0.1:10085`).
   - Unit-тесты + `-race` (проверка fail-closed маршрутизации, запрета `blackhole` в подписках, валидации `external` dest, миграций и CRUD).

3. **`w1-sub-formats`** — `internal/sub/**`
   - Генератор подписок: `VLESS base64` (+ `Subscription-Userinfo`, `Profile-Title`, `Profile-Update-Interval`), `sing-box` JSON, `Clash / Mihomo` YAML, HTML-страница с встроенным SVG QR-кодом и кнопками импорта (Happ, v2rayNG, Hiddify, Streisand — без внешних ресурсов!).
   - Автоопределение формата по `User-Agent` / `Accept` + явный `?format=...`, обработка статусов (`disabled`, `expired`, `limited`).
   - Изолированный HTTP handler для Subscription listener (`127.0.0.1:8091`, zero admin routes).
   - Unit-тесты всех форматов и security-границ.

4. **`w1-agent`** — `internal/agent/**`, `cmd/waygate-agent/**`
   - mTLS HTTP-сервер на `wg0`/loopback (TLS 1.3, `RequireAndVerifyClientCert`).
   - Менеджер `xray`: `xray run -test`, атомарная подмена конфига, автооткат на `last-good.json`, клиент к Xray gRPC (`HandlerService` live add/remove users + `StatsService` трафик) с mockable интерфейсом для unit-тестов.
   - Сборщик системных метрик из `/proc` и `/sys` (CPU %, RAM, Net Rx/Tx, Disk, LoadAvg, Uptime) с unit-тестами на фикстурах `/proc`.
   - On-demand upstream prober в изолированном временном процессе.

5. **Интеграция Фазы 1 (`w1-server-core`, после мержа #1–#4):** `internal/sync/**`, `internal/config/**`, `cmd/waygated/**`
   - Связка `waygated`: загрузка конфига, синхронизатор с агентами (push config + live user sync + опрос трафика и сброс квот), запуск изолированного Subscription listener'а, CLI `waygated pki init` / `admin init` / `serve`.
   - Сквозной in-memory интеграционный тест `waygated <-> mTLS waygate-agent` (с mock Xray runner).

---

## Фаза 2 — Безопасная авторизация, TypeScript Web UI, Мониторинг, Telegram и Upstreams

**Цель:** полноценный единый приватный Web UI (`go:embed`) со всеми повседневными операциями + системный мониторинг и Telegram-алерты + управление `exit`-upstreams.

### Параллельные workstreams

1. **`w2-auth-api`** — `internal/auth/**`, `internal/server/**`
   - Argon2id пароли, сессии в SQLite (SHA-256 токены, `HttpOnly`/`SameSite=Strict`), CSRF-защита, rate-limiter логина, TOTP 2FA (RFC 6238 + recovery-коды), аудит-лог.
   - Полный Admin REST API `/api/v1/*`: auth/2FA, nodes, users/subscriptions, metrics/timeseries, alert rules/events, upstreams/slots (probe/apply/rollback), audit log, health.
   - Интеграция `web.DistFS` (`go:embed`) на Admin listener (`127.0.0.1:8090`).

2. **`w2-metrics-notify`** — `internal/metrics/**`, `internal/notify/**`
   - Фоновый коллектор системных метрик с агентов в `metric_samples` + retention cleanup.
   - Движок пороговых алертов (CPU, RAM, сеть, диск, недоступность ноды/Xray, сбой транзита) с `duration_sec`, дедупликацией и mute.
   - Telegram-бот (корректный парсинг Unix timestamp `int64`, алерты firing/resolved, read-only команды `/start`, `/help`, `/status`, `/nodes`, `/alerts`).

3. **`w2-upstreams`** — `internal/upstream/**`
   - Парсер и fail-closed валидатор URI (`vless://`, `vmess://`, `trojan://`, `ss://`, `socks5://`, `http://`) и WireGuard-конфига (запрет loopback/private/вложенных цепочек).
   - Оркестрация live-пробы через `exit`-агент, атомарное переключение слота `egress-1..N` с пересборкой `exit`/`relay` конфигов и откатом к предыдущей версии в 1 клик.

4. **`w2-web-ui`** — `web/**`
   - Чистый, быстрый TypeScript SPA (React + TypeScript + Vite) с тёмной/светлой темой, адаптивной версткой (удобно и с десктопа, и с телефона через VPN), без тяжёлых внешних зависимостей:
     - Login + TOTP 2FA + настройка 2FA;
     - **Dashboard / Мониторинг:** карточки узлов + графики CPU / RAM / Network Rx-Tx / Disk (`1h`/`6h`/`24h`/`7d`) + активные алерты и редактирование порогов;
     - **Пользователи и подписки:** таблица, быстрое создание/продление/лимит/отключение, мгновенная копия ссылки + QR-код + превью форматов;
     - **Выходы / Upstreams:** список слотов, вставка URI или форма, кнопка «Проверить (probe)», «Применить», «Откатить»;
     - **Узлы и аудит:** статус узлов, версия Xray, принудительный sync/restart, журнал действий.
   - Unit/component тесты (`vitest`) + `tsc --noEmit` + `vite build`.

---

## Фаза 3 — Мониторинг и замена IP, Провайдеры и интеграция с `vpn-stack`

**Цель:** универсальный мастер мониторинга и замены IP + адаптеры провайдеров + дополнительная Ansible-роль в `prorok210/vpn-stack` + живая обкатка на 2-VM стенде.

### Workstreams

1. **`w3-ipmgmt-providers`** — `internal/ipmgmt/**`
   - Мониторинг здоровья IPv4/IPv6 узлов (TCP/TLS/REALITY пробы, история в `ip_checks`, алерты при деградации).
   - Единый интерфейс `Provider` + реализации:
     - `manual` (универсальный режим для любого VPS-хостера);
     - `hetzner` (Hetzner Cloud API);
     - `cloudflare` (Cloudflare DNS A/AAAA);
     - `sprintbox` (по официальной API-спецификации из `cp.sprintbox.ru`).
   - Возобновляемый state-machine замены IP (`plan` → `gate` → `cutover` → `verify` / `rollback`) с персистенцией в `ip_rotations`.
2. **`w3-web-ip-ui`** — `web/src/pages/IpManagement*`, `internal/server/ip_*`
   - Вкладка «IP и провайдеры» в Web UI: статус каждого IP, история проверок, пошаговый мастер замены IP с предпросмотром плана и кнопкой отката.
3. **`w3-vpn-stack-role`** *(в репозитории `prorok210/vpn-stack`, отдельный PR)*
   - Дополнительная Ansible-роль `ansible/roles/waygate/` + `playbooks/waygate.yml` (деплой `waygated` + `waygate-agent` + нативный `xray` по `SHA256SUMS`, systemd hardening, стыковка с `base`, `overlay`, `cover_site`, `cp_proxy`, `sni_mux` и `verify`, без поломки существующего Remnawave-стека).
   - Живая runtime-обкатка на одноразовом 2-VM стенде.
