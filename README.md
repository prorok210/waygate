# waygate

[![CI](https://github.com/prorok210/waygate/actions/workflows/ci.yml/badge.svg)](https://github.com/prorok210/waygate/actions/workflows/ci.yml)
![Go 1.27](https://img.shields.io/badge/Go-1.27-00ADD8?logo=go&logoColor=white)
![Static CGO_ENABLED=0](https://img.shields.io/badge/Static-CGO__ENABLED%3D0-2ea44f)
[![OpenAPI 3.0.3](https://img.shields.io/badge/OpenAPI-3.0.3-6BA539?logo=openapiinitiative&logoColor=white)](docs/openapi.yaml)
![Web UI React + TypeScript](https://img.shields.io/badge/Web%20UI-React%20%2B%20TypeScript-3178C6?logo=typescript&logoColor=white)
![gitleaks](https://img.shields.io/badge/gitleaks-enabled-1f6feb)

Лёгкий self-hosted control plane (`waygated`) и node-агент (`waygate-agent`) на Go для управления двухзвенным Xray-стеком (`client -> relay -> exit -> egress/upstreams`) со встроенным TypeScript Web UI (`go:embed`) и SQLite (WAL).

## Ключевые принципы

- **Минимум RAM и зависимостей:** два статических бинарника (`CGO_ENABLED=0`), SQLite WAL и нативный `xray`. Без Docker, Node.js, PostgreSQL и Redis в рантайме (~25–45 МБ RAM на control plane, ~10–15 МБ RAM на node-агент).
- **Безопасность по умолчанию:**
  - взаимный mTLS (TLS 1.3) между `waygated` и `waygate-agent` строго по приватному оверлею (`wg0`) / loopback;
  - изолированный Admin/UI listener (`127.0.0.1` / `wg0`) с Argon2id, `HttpOnly`/`SameSite=Strict` сессиями, ротацией сессий при смене TOTP, настраиваемым `secure_cookies`, CSRF-защитой (`Origin`/`Sec-Fetch-Site` + `X-Waygate-CSRF`), rate-limiting и TOTP 2FA;
  - отдельный read-only Subscription listener за `cp_proxy` / `sni_mux :443` без админских маршрутов;
  - fail-closed валидация Xray-конфигов (`xray run -test`) с автооткатом на агенте, SSRF/DNS-rebinding защита внешних провайдеров и Telegram-клиента, запрет symlinks и права `0700`/`0600` для секретов и БД.
- **Один UI для всей эксплуатации:** мониторинг CPU/RAM/сети/трафика + квоты/автосброс/истечение + активные проверки транзита `relay -> exit` (`transit_down`) и сроков действия mTLS-сертификатов (`cert_expiry_days`) + алерты, тестовая отправка и read-only команды в Telegram, управление сессиями администратора и смена пароля, онлайн-скачивание SQLite-бэкапа, генерация REALITY X25519 ключей, мультиформатные подписки (VLESS base64, Sing-box 1.12+, Clash/Mihomo, HTML+QR), выбор клиентского транспорта (`xhttp` / `vision`), маршрутизация слотов на standalone `exit` и привязка `relay` к конкретному `exit`, управление `exit`-upstreams (probe → apply → rollback), мониторинг и замена IP (универсальный режим + Hetzner/Sprintbox + Cloudflare DNS).
- **Инфраструктура отдельно:** системный hardening, WireGuard overlay, `cover_site`, `sni_mux` на `:443` и Ansible-деплой остаются в `prorok210/vpn-stack` (через дополнительную роль).

## CLI-команды

### `waygated` (Control Plane)

```sh
waygated version
waygated pki init [--config <path>] [--pki-dir <dir>] [--force]
waygated pki issue-node --name <node> --ip <ip1,ip2> [--dns <fqdn>] [--config <path>] [--pki-dir <dir>] [--out-dir <dir>]
waygated pki rotate-node --name <node> [--ip <ip1,ip2>] [--dns <fqdn>] [--days <0|1..3650>] [--config <path>] [--pki-dir <dir>] [--out-dir <dir>]
waygated pki status [--config <path>] [--pki-dir <dir>] [--json]
waygated reality keygen [--json]
waygated admin init --username <user> [--password-stdin | --password-file <0600-path>] [--config <path>]
waygated admin reset-password --username <user> [--password-stdin | --password-file <0600-path>] [--config <path>]
waygated backup [--config <path>] [--db <path>] --out <path>
waygated serve [--config <path>]
```

- `version` (`--version`, `-v`) — версия, коммит, дата сборки и флаг `web_embedded=true|false`.
- `pki init` — создаёт внутренний ECDSA P-256 CA (`ca.crt`, `ca.key`) и клиентский mTLS-сертификат `waygated` (`0700`/`0600`, отказ от перезаписи без `--force`, отказ следовать symlinks).
- `pki issue-node` — выпускает серверный mTLS-сертификат и ключ (`<name>.crt`, `<name>.key`, `0600`) с IP SAN (`wg0` / loopback) и опциональными DNS SAN.
- `pki rotate-node` — атомарно перевыпускает серверный mTLS-сертификат и ключ (`0600`, с занулением ключевого материала после записи) и печатает путь, новый serial и дату истечения. Если `--ip` и `--dns` не переданы, а `<out-dir>/<name>.crt` уже существует, существующие IP/DNS SAN сохраняются автоматически; `--days` задаёт срок действия (`0` = 3 года по умолчанию, иначе `1..3650`).
- `pki status` — symlink-безопасно инспектирует `ca.crt`, `waygated.crt` и все `*.crt` в `<pki-dir>/nodes/` (в отсортированном порядке) и выводит роль/имя, CN, serial, `NotAfter` (RFC 3339), остаток дней и SAN (текстом или в JSON при `--json`).
- `reality keygen` — генерирует пару ключей X25519 REALITY (43-символьный raw base64url) и 16-символьный hex `short_id` на чистом Go (`crypto/ecdh`) без вызова бинарника `xray`; печатает `private_key`/`public_key`/`short_id` в `stdout` (или JSON при `--json`) и никогда не логирует `private_key` в `stderr`/логи.
- `admin init` / `admin reset-password` — создаёт администратора или меняет пароль с немедленным отзывом всех активных сессий (интерактивный TTY-ввод без эха либо `--password-stdin` / `--password-file` с правами `<= 0600`; небезопасный флаг `--password` намеренно отсутствует).
- `backup` — создаёт атомарный консистентный снимок SQLite через `VACUUM INTO` (`0600` в каталоге `0700`, с отказом следовать symlinks и проверкой отличия `--out` от живой БД).
- `serve` — запускает два физически разделённых HTTP-сервера (`admin_listen` и `sub_listen`), фоновый сбор метрик/квот/алертов (включая активные проверки транзита `relay -> exit` и `cert_expiry_days`), периодическую сверку дрейфа конфигов и пользователей, мониторинг IP, очистку истёкших сессий и старых IP-проверок, а также (при включении) Telegram-бота. По сигналу `SIGHUP` (`systemctl reload waygated`) выполняется горячая перезагрузка клиентских mTLS-сертификатов и CA без разрыва активных HTTP-слушателей; при ошибке перезагрузки сохраняются предыдущие валидные учётные данные.

Пример первичной инициализации (RFC 1918 / ULA / `example.com`):

```sh
waygated pki init --config /etc/waygate/waygated.json
waygated pki issue-node --config /etc/waygate/waygated.json \
  --name exit-1 --ip 10.250.0.1,fd00:db8::1 --dns exit-1.example.com
waygated pki issue-node --config /etc/waygate/waygated.json \
  --name relay-1 --ip 10.250.0.2,fd00:db8::2 --dns relay-1.example.com
waygated pki status --config /etc/waygate/waygated.json
waygated reality keygen --json
waygated admin init --config /etc/waygate/waygated.json --username admin --password-file /etc/waygate/admin.pass
waygated serve --config /etc/waygate/waygated.json
```

Ротация сертификата узла и горячая перезагрузка без простоя (`SIGHUP`):

```sh
waygated pki rotate-node --config /etc/waygate/waygated.json --name exit-1 --days 365
# после доставки новых exit-1.crt / exit-1.key (0600) на узел:
systemctl reload waygate-agent   # отправляет SIGHUP агенту
systemctl reload waygated        # отправляет SIGHUP control plane (при ротации CA / waygated.crt)
```

### `waygate-agent` (Node Agent)

```sh
waygate-agent version
waygate-agent serve [--config <path>] [--listen <ip:port>] [--role exit|relay] \
  --ca-cert <path> --cert <path> --key <path> \
  [--allowed-client-cn waygated] [--xray-config /etc/xray/config.json] \
  [--xray-last-good <path>] [--xray-group-readable] \
  [--xray-bin xray] [--xray-service xray] \
  [--xray-grpc-addr 127.0.0.1:10085] [--proc-root /proc] [--disk-path /] \
  [--probe-default-url https://api.ipify.org]
```

- Приоритет настроек агента: CLI-флаги > переменные `WAYGATE_AGENT_*` > JSON-файл (`--config` или `WAYGATE_AGENT_CONFIG`, строгий парсинг `DisallowUnknownFields`).
- `listen_addr` принимает только loopback (`127.0.0.0/8`, `::1`) или приватный оверлей (RFC 1918 / ULA `fc00::/7`, по умолчанию `127.0.0.1:9223`).
- `xray_grpc_addr` принимает только loopback (по умолчанию `127.0.0.1:10085`).
- `--xray-group-readable` (`xray_group_readable` / `WAYGATE_AGENT_XRAY_GROUP_READABLE`, по умолчанию `false`) — разрешает права `0750`/`0640` для каталога и файлов конфигурации Xray при разделении привилегий `root:xray` (по умолчанию строго `0700`/`0600`).
- По сигналу `SIGHUP` (`systemctl reload waygate-agent`) агент горячо перезагружает серверные mTLS-сертификаты и CA без разрыва активного слушателя и сообщает актуальный `cert_expiry_days` через `/agent/v1/health`.

## Клиентский транспорт, standalone `exit` и мульти-`exit` топологии

- **Клиентский транспорт (`client_transport`):** на каждом узле можно выбрать `xhttp` (по умолчанию — VLESS + XHTTP + REALITY) или `vision` (VLESS + TCP + `xtls-rprx-vision` + REALITY). В режиме `vision` подписки отдают нативный `sing-box 1.12+` JSON (`flow: "xtls-rprx-vision"` без предупреждения `X-Waygate-Format-Warning`), VLESS URI (`flow=xtls-rprx-vision&type=tcp`) и Clash/Mihomo YAML (`network: "tcp"`, `flow: "xtls-rprx-vision"`). Межузловой транзит `relay -> exit` всегда остаётся строго на XHTTP + REALITY.
- **Standalone `exit` (без `relay`):** если в кластере нет ни одного `relay`, можно работать на одиночном `exit`-узле. Пользователи с `allow_direct: true` и `assigned_slot >= 1` маршрутизируются на `direct-v4`/`direct-v6` напрямую в соответствующий outbound `egress-<slot>` (либо `block` для слота в режиме `blackhole`), а подписка отдаёт прямой endpoint `exit`-узла.
- **Привязка `relay` к конкретному `exit` (`target_exit_node_id`):** при наличии нескольких `exit`-узлов для каждого `relay` можно явно указать `target_exit_node_id` (через Admin API / Web UI); генератор конфигов и активная проверка транзита `relay -> exit` будут использовать выбранный `exit` вместо выбора первого доступного `exit` по умолчанию.

## Конфигурация, примеры и systemd-юниты

В репозитории поставляются готовые проверенные шаблоны конфигураций и hardened `systemd`-юнитов (с использованием RFC 1918 / RFC 5737 / `example.com`):

- [`configs/waygated.example.json`](configs/waygated.example.json) — эталонная конфигурация `waygated`.
- [`configs/waygate-agent.example.json`](configs/waygate-agent.example.json) — эталонная конфигурация `waygate-agent`.
- [`deploy/systemd/waygated.service`](deploy/systemd/waygated.service) — hardened unit для `waygated` (`UMask=0077`, `ProtectSystem=strict`, `NoNewPrivileges=yes`, `ReadWritePaths=/var/lib/waygate`, `ExecReload=/bin/kill -HUP $MAINPID`).
- [`deploy/systemd/waygate-agent.service`](deploy/systemd/waygate-agent.service) — hardened unit для `waygate-agent` (`User=waygate-agent`, `Group=xray`, `ReadWritePaths=/etc/xray /var/lib/waygate-agent`, `ExecReload=/bin/kill -HUP $MAINPID`, перезапуск `xray.service` через узко ограниченное правило polkit).

### `waygated` (JSON + `WAYGATE_*`)

Путь к файлу задаётся флагом `--config` или переменной `WAYGATE_CONFIG`. Декодер работает в режиме `DisallowUnknownFields` и отказывается следовать symlinks; любые параметры могут переопределяться через `WAYGATE_*` (например, `WAYGATE_ADMIN_LISTEN`, `WAYGATE_SUB_LISTEN`, `WAYGATE_SECURE_COOKIES`, `WAYGATE_TRUST_PROXY_CLIENT`, `WAYGATE_TELEGRAM_ENABLED`).

```json
{
  "data_dir": "/var/lib/waygate",
  "admin_listen": "127.0.0.1:8090",
  "sub_listen": "127.0.0.1:8091",
  "sub_base_url": "https://sub.example.com",
  "sub_prefix": "edge-sub",
  "profile_title": "Waygate",
  "profile_update_hours": 12,
  "metrics_interval_sec": 15,
  "metrics_retention_days": 14,
  "ip_check_interval_sec": 60,
  "agent_timeout_sec": 15,
  "probe_url": "https://api.ipify.org",
  "session_ttl_hours": 24,
  "secure_cookies": "auto",
  "trust_proxy_client": false,
  "default_relay_label": "Relay",
  "default_exit_label": "Exit",
  "telegram": {
    "enabled": false,
    "bot_token_file": "/etc/waygate/telegram.token",
    "allowed_chat_ids": [123456789]
  }
}
```

Ключевые ограничения (fail-closed):
- `admin_listen` и `sub_listen` должны быть различны и привязаны строго к loopback или RFC 1918 / ULA.
- `metrics_interval_sec`: `5..300`; `agent_timeout_sec`: `1..60` и обязательно `<= metrics_interval_sec`.
- `secure_cookies`: `auto` (по умолчанию), `always` или `never`.
- `trust_proxy_client` (по умолчанию `false`): при `true` доверяет заголовкам `X-Real-IP` (приоритетно) / `X-Forwarded-For` и `X-Forwarded-Proto` для rate-limiting (включая подписочный listener), проверки `Origin` и `Secure`-cookie строго при подключениях с loopback (за `cp_proxy`).
- При `telegram.enabled: true` обязательны непустой `allowed_chat_ids` и регулярный файл `bot_token_file` с правами `<= 0600`.

### `waygate-agent` (JSON + `WAYGATE_AGENT_*`)

```json
{
  "listen_addr": "10.250.0.1:9223",
  "role": "exit",
  "ca_cert_path": "/etc/waygate-agent/ca.crt",
  "server_cert_path": "/etc/waygate-agent/exit-1.crt",
  "server_key_path": "/etc/waygate-agent/exit-1.key",
  "allowed_client_cn": "waygated",
  "xray_config_path": "/etc/xray/config.json",
  "xray_last_good_path": "/var/lib/waygate-agent/last-good.json",
  "xray_group_readable": false,
  "xray_bin": "/usr/local/bin/xray",
  "xray_service": "xray",
  "xray_grpc_addr": "127.0.0.1:10085"
}
```

## Сборка и локальная проверка

```sh
make help                          # список всех команд
make web-install                   # установить зависимости web/ (npm ci)
make web-check                     # ESLint + Prettier + OpenAPI drift + tsc + Vitest + vite build
make lint                          # golangci-lint (default и --build-tags embedweb)
make test                          # gofmt + go vet + go test -race (и -tags embedweb на web/server/waygated)
make generate                      # перегенерировать тестовые моки через mockery (tools/go.mod)
make generate-check                # проверить отсутствие дрейфа сгенерированных моков
make coverage                      # Go atomic race coverage (coverage.out) + Web UI Vitest coverage
make check                         # единый гейт: web-check + lint + test + gitleaks
make build                         # собрать локальные bin/waygated (с embedded SPA) и bin/waygate-agent
make build-linux GOARCH=amd64      # статическая кросс-сборка Linux amd64 + dist/SHA256SUMS
make build-linux GOARCH=arm64      # статическая кросс-сборка Linux arm64 + dist/SHA256SUMS
make clean                         # удалить bin/, dist/, web/dist/, web/coverage/ и coverage.out
make hooks                         # установить локальный pre-commit hook (защита main + gitleaks)
```

Инженерный тулчейн репозитория изолирован от production-бинарников:

- **Go-инструменты (`tools/go.mod`):** `golangci-lint` и `mockery` подключаются через директиву `tool` в отдельном модуле `tools/go.mod`, не попадая в граф зависимостей `waygated` и `waygate-agent`.
- **Spec-first OpenAPI 3.0.3 ([`docs/openapi.yaml`](docs/openapi.yaml)):** единый источник истины для Admin API; фронтенд генерирует и проверяет типы через `openapi-typescript` (`npm --prefix web run api:check`), а Go-контрактные тесты на `kin-openapi` проверяют 100% соответствие маршрутов, методов и схем.
- **Встроенные SQL-миграции:** схема SQLite хранится в версионированных `.sql`-файлах `internal/store/migrations/` и встраивается в бинарник через `go:embed`.
- **Фронтенд-гейты (`web/`):** ESLint 9, Prettier, TypeScript `tsc --noEmit`, Vitest с отчётами покрытия (`@vitest/coverage-v8` в `web/coverage/`) и сборка `vite build`.

В репозитории настроен CI-workflow [`.github/workflows/ci.yml`](.github/workflows/ci.yml): на PR и push в `main` он прогоняет `make check`, `make generate-check`, проверяет чистоту графа зависимостей production-бинарников (`go list -deps` без `testify`/`objx`/`kin-openapi`/`mockery`/`golangci`), собирает метрики покрытия `make coverage` в GitHub Actions Step Summary и выполняет статическую кросс-сборку `make build-linux` для `amd64`/`arm64` с проверкой `dist/SHA256SUMS`, а на тегах `v*` публикует артефакты в GitHub Releases. Динамический бейдж покрытия (например, через Codecov) будет включён после перевода репозитория в публичный режим. Локально те же проверки выполняются командами `make check`, `make generate-check`, `make coverage` и `make build-linux`.

## Границы проверки: локальные тесты vs. живой Linux-стенд

Статические проверки и автоматические тесты репозитория **не заменяют** проверку на живых Linux-хостах:

- **Проверяется локально (`make check`, `make generate-check`, `make coverage`, `make build-linux`):**
  - Web UI (`web/`): ESLint, Prettier (`format:check`), проверка отсутствия дрейфа OpenAPI-типов (`api:check` против `docs/openapi.yaml`), TypeScript `typecheck`, Vitest unit-тесты с покрытием (`test:coverage`) и production-сборка встроенного SPA;
  - Go-качество и контракты: `golangci-lint` (по умолчанию и с `--build-tags embedweb`), `gofmt`, `go vet`, `go test -race ./...`, повторный `-tags embedweb -race` по затронутым пакетам (`./web`, `./internal/server`, `./cmd/waygated`), `kin-openapi` контрактные тесты `docs/openapi.yaml`, проверка отсутствия дрейфа `mockery`-моков (`make generate-check`), встроенные `.sql` миграции SQLite и проверка чистоты зависимостей production-бинарников;
  - in-process E2E (`cmd/waygated/e2e_test.go`) с реальным `waygated` (SQLite WAL, разделённые Admin и Sub HTTP-серверы, Argon2id/TOTP/CSRF/SecureCookies, управление сессиями и смена пароля, REALITY keygen, live user sync, квоты и истечение при нулевых дельтах, активные проверки транзита `relay -> exit` и `cert_expiry_days` с горячей ротацией, тестовая отправка в Telegram и онлайн-скачивание SQLite-бэкапа, транспорт `vision` для `sing-box 1.12+`/VLESS/Clash, маршрутизация слотов на standalone `exit` и привязка `relay` к конкретному `exit`, проба/применение/откат upstream, планирование/cutover/rollback IP-ротации) и реальными TLS 1.3 mTLS серверами `waygate-agent` (с тестовыми двойниками `XrayRunner`, `GRPCClient`, SOCKS5-пробы и локальными mock HTTP/TLS-серверами);
  - статическая кросс-сборка `CGO_ENABLED=0` под Linux `amd64` и `arm64`, а также `gitleaks` по всей Git-истории.
- **Требует проверки на одноразовом 2-VM Linux-стенде с `prorok210/vpn-stack`:**
  - установка и управление через `systemd` на живых `relay` + `exit` VM;
  - валидация и перезагрузка реального бинарника `xray`, live `HandlerService`/`StatsService` gRPC-вызовы и счётчики трафика;
  - сбор системных метрик с реальных `/proc` и `/sys`;
  - работа поверх реального WireGuard `wg0`, интеграция с `cover_site`, `cp_proxy` и `sni_mux :443`, а также живые клиентские подключения VLESS+XHTTP+REALITY;
  - живые вызовы внешних API (Hetzner Cloud, Sprintbox, Cloudflare, Telegram Bot API).

## Документация

- [AGENTS.md](AGENTS.md) — инженерные и security-правила репозитория.
- [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) — архитектура, схема БД, протокол `waygated <-> waygate-agent` и модель безопасности.
- [docs/API_CONTRACT.md](docs/API_CONTRACT.md) — HTTP/JSON-контракт Admin API (`/api/v1/*`) и встроенного SPA.
- [docs/openapi.yaml](docs/openapi.yaml) — спецификация Admin API в формате OpenAPI 3.0.3 (единый источник истины для `openapi-typescript` и контрактных тестов `kin-openapi`).
- [docs/ROADMAP.md](docs/ROADMAP.md) — пофазный план реализации.
- [docs/SWARM_PLAYBOOK.md](docs/SWARM_PLAYBOOK.md) — регламент параллельной разработки и независимого двухстороннего ревью.
