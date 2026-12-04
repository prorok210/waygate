# waygate

[![CI](https://github.com/prorok210/waygate/actions/workflows/ci.yml/badge.svg)](https://github.com/prorok210/waygate/actions/workflows/ci.yml)
![Go 1.27](https://img.shields.io/badge/Go-1.27-00ADD8?logo=go&logoColor=white)
![Static CGO_ENABLED=0](https://img.shields.io/badge/Static-CGO__ENABLED%3D0-2ea44f)
[![OpenAPI 3.0.3](https://img.shields.io/badge/OpenAPI-3.0.3-6BA539?logo=openapiinitiative&logoColor=white)](docs/openapi.yaml)
![Web UI React + TypeScript](https://img.shields.io/badge/Web%20UI-React%20%2B%20TypeScript-3178C6?logo=typescript&logoColor=white)
![gitleaks](https://img.shields.io/badge/gitleaks-enabled-1f6feb)

Лёгкий self-hosted control plane (`waygated`) и node-агент (`waygate-agent`) для управления универсальными Xray-узлами, многозвенными маршрутными цепочками (`1..4` хопа по IPv4 / IPv6 / `wg0`) и внешними шлюзами (`external_gateways`) со встроенной веб-панелью и локальным хранилищем SQLite (WAL).

## Основные возможности

- **Минимальные требования к ресурсам:** два статических бинарника (`waygated` и `waygate-agent`), SQLite WAL и нативный `xray` — без контейнерных оркестраторов и внешних СУБД в рантайме.
- **Безопасность по умолчанию:**
  - взаимный mTLS (TLS 1.3) между `waygated` и `waygate-agent` с проверкой SAN сертификата (по умолчанию `127.0.0.1:9223`; поддерживаются приватный оверлей `wg0`, loopback, публичные IP и DNS-имена);
  - изолированный Admin/UI listener (по умолчанию `127.0.0.1:8090`, допускает явную настройку bind-адреса и `trusted_proxies`) с Argon2id, `HttpOnly`/`SameSite=Strict` сессиями, ротацией сессий при смене TOTP, CSRF-защитой (`Origin`/`Sec-Fetch-Site` + `X-Waygate-CSRF`), rate-limiting и TOTP 2FA;
  - отдельный read-only Subscription listener без админских маршрутов;
  - fail-closed валидация Xray-конфигов (`xray run -test`) с автооткатом на агенте, защита от SSRF/DNS-rebinding для внешних провайдеров и Telegram-интеграции, отказ следовать symlinks и строгие права `0700`/`0600` для секретов и БД.
- **Единая консоль эксплуатации (EN / RU):**
  - обзор кластера, телеметрия CPU/RAM/сети/диска, правила алертов и уведомления/команды в Telegram;
  - модель пользователей и подписок 1:N (пользователь -> устройства/подписки) с квотами трафика, расписанием сброса и сроками действия;
  - мультиформатные подписки (VLESS, Sing-box 1.12+, Clash/Mihomo, настраиваемая веб-страница с QR и JSON-метаданные), транспорт `xhttp` / `vision`, маршрутные цепочки (`1–4` хопа по IPv4 / IPv6 / `wg0`), внешние шлюзы (`external_gateways` с probe → attach), управление IP-ротацией (ручной режим + Hetzner / Sprintbox + Cloudflare DNS + внешние VM/DNS-плагины), управление администраторами, бэкап БД и журнал аудита.
- **Инфраструктурный деплой:** системный hardening, WireGuard overlay, `cover_site`, `cp_proxy` и `sni_mux` на `:443` вынесены в `prorok210/vpn-stack`.

## CLI-команды

### `waygated` (Control Plane)

```sh
waygated version
waygated pki init [--config <path>] [--pki-dir <dir>] [--force]
waygated pki issue-node --name <node> [--ip <ip1,ip2>] [--dns <fqdn>] [--config <path>] [--pki-dir <dir>] [--out-dir <dir>]
waygated pki rotate-node --name <node> [--ip <ip1,ip2>] [--dns <fqdn>] [--days <0|1..3650>] [--config <path>] [--pki-dir <dir>] [--out-dir <dir>]
waygated pki status [--config <path>] [--pki-dir <dir>] [--json]
waygated reality keygen [--json]
waygated admin init --username <user> [--password-stdin | --password-file <0600-path>] [--config <path>]
waygated admin reset-password --username <user> [--password-stdin | --password-file <0600-path>] [--config <path>]
waygated backup [--config <path>] [--db <path>] --out <path>
waygated serve [--config <path>]
```

- `version` (`--version`, `-v`) — версия, коммит и дата сборки.
- `pki init` — создаёт внутренний ECDSA P-256 CA (`ca.crt`, `ca.key`) и клиентский mTLS-сертификат `waygated`.
- `pki issue-node` — выпускает серверный mTLS-сертификат и ключ (`<name>.crt`, `<name>.key`, `0600`); требуется минимум один SAN (`--ip` и/или `--dns`, оба флага можно указывать через запятую или повторять). На хосте агента сертификат и ключ размещаются как `/etc/waygate-agent/pki/node.crt` и `/etc/waygate-agent/pki/node.key`.
- `pki rotate-node` — атомарно перевыпускает сертификат узла; без `--ip`/`--dns` сохраняет существующие SAN, `--days` задаёт срок действия (`0` = 3 года по умолчанию, иначе `1..3650`).
- `pki status` — проверяет `ca.crt`, `waygated.crt` и сертификаты узлов (`NotAfter`, serial, остаток дней, SAN).
- `reality keygen` — генерирует пару ключей X25519 REALITY и 16-символьный hex `short_id`.
- `admin init` / `admin reset-password` — создаёт администратора или сбрасывает пароль с отзывом всех активных сессий (TTY-ввод без эха либо `--password-stdin` / `--password-file` с правами `<= 0600`).
- `backup` — создаёт атомарный снимок SQLite через `VACUUM INTO` (`0600`).
- `serve` — запускает разделённые `admin_listen` и `sub_listen`, сбор метрик, проверку квот/алертов/IP, сверку дрейфа конфигов и Telegram-бота; по `SIGHUP` горячо перечитывает mTLS-сертификаты и CA.

Пример первичной инициализации (RFC 1918 / ULA / `example.com`):

```sh
waygated pki init --config /etc/waygate/waygated.json
waygated pki issue-node --config /etc/waygate/waygated.json \
  --name node-1 --ip 10.250.0.1,fd00:db8::1 --dns node-1.example.com
waygated pki issue-node --config /etc/waygate/waygated.json \
  --name node-2 --ip 10.250.0.2,fd00:db8::2 --dns node-2.example.com
waygated pki status --config /etc/waygate/waygated.json
waygated reality keygen --json
waygated admin init --config /etc/waygate/waygated.json --username admin --password-file /etc/waygate/admin.pass
waygated serve --config /etc/waygate/waygated.json
```

Ротация сертификата узла и горячая перезагрузка без простоя (`SIGHUP`):

```sh
waygated pki rotate-node --config /etc/waygate/waygated.json --name node-1 --days 365
systemctl reload waygate-agent
systemctl reload waygated
```

### `waygate-agent` (Node Agent)

```sh
waygate-agent version
waygate-agent serve [--config <path>] [--listen <ip:port|:port>] [--role node] \
  --ca-cert <path> --cert <path> --key <path> \
  [--allowed-client-cn waygated] [--xray-config /etc/xray/config.json] \
  [--xray-last-good <path>] [--xray-group-readable] \
  [--xray-bin xray] [--xray-service xray] \
  [--xray-grpc-addr 127.0.0.1:10085] [--proc-root /proc] [--disk-path /] \
  [--probe-default-url https://api.ipify.org]
```

- Приоритет настроек агента: CLI-флаги > переменные `WAYGATE_AGENT_*` > JSON-файл (`--config` или `WAYGATE_AGENT_CONFIG`).
- `--role` (`role`) принимает только `node` (по умолчанию `node`).
- `listen_addr` по умолчанию `127.0.0.1:9223`; допускает `:port`, `0.0.0.0:port`, `[::]:port` и любые валидные приватные/публичные литеральные IPv4/IPv6 (хостнеймы, link-local, multicast, zoned-адреса и невалидные порты отклоняются; канал защищён строгим TLS 1.3 mTLS).
- `xray_grpc_addr` принимает только loopback (по умолчанию `127.0.0.1:10085`, так как у Xray gRPC нет встроенной аутентификации).
- `--xray-group-readable` (`xray_group_readable`) разрешает права `0750`/`0640` для каталога и файлов конфигурации Xray при разделении привилегий `root:xray` (по умолчанию `0700`/`0600`).
- По сигналу `SIGHUP` агент горячо перезагружает серверные mTLS-сертификаты и CA.

## Топологии и транспорт

- **Универсальные узлы и многозвенные цепочки (`1..4` хопа):** любой управляемый узел может выступать entry-, транзитным или egress-хопом одновременно в разных цепочках; на уровне цепочки настраиваются `entry_port`, `egress_mode` (`direct`, `gateway`, `blackhole`), ссылка на `external_gateways` и межузловой транспорт `transit_family` (`ipv4`, `ipv6`, `ipv6_prefer`, `ipv4_prefer`, `wg0` — с нативным fallback через HAProxy `backup` и Xray `balancer`/`fallbackTag` и честным статусом `DEGRADED` при отказе primary), а на уровне узла — `public_domain`, `publish_ipv6`, `wg_ip` и `behind_sni_mux` (`exit_sni_mux`). Подробнее — в [`docs/CHAINS_ARCHITECTURE.md`](docs/CHAINS_ARCHITECTURE.md).
- **Клиентский и межузловой транспорт (`client_transport`, `transit_transport`):** на каждом узле независимо выбираются `client_transport` для клиентского входа и `transit_transport` для публичного REALITY-транзита (`ipv4`/`ipv6`) — `xhttp` (VLESS + XHTTP + REALITY, по умолчанию) или `vision` (VLESS + TCP + `xtls-rprx-vision` + REALITY). Транзит поверх WireGuard (`wg0`) всегда остаётся `xhttp` без `flow`.

## Конфигурация и systemd-юниты

- [`configs/waygated.example.json`](configs/waygated.example.json) — эталонная конфигурация `waygated`.
- [`configs/waygate-agent.example.json`](configs/waygate-agent.example.json) — эталонная конфигурация `waygate-agent`.
- [`deploy/systemd/waygated.service`](deploy/systemd/waygated.service) — unit-файл для `waygated`.
- [`deploy/systemd/waygate-agent.service`](deploy/systemd/waygate-agent.service) — unit-файл для `waygate-agent`.

### `waygated` (JSON + `WAYGATE_*`)

```json
{
  "data_dir": "/var/lib/waygate",
  "providers_dir": "",
  "admin_listen": "127.0.0.1:8090",
  "sub_listen": "127.0.0.1:8091",
  "sub_base_url": "https://sub.example.com",
  "sub_prefix": "sub",
  "profile_title": "Waygate",
  "profile_update_hours": 12,
  "sub_page_template_file": "",
  "metrics_interval_sec": 15,
  "metrics_retention_days": 14,
  "ip_check_interval_sec": 60,
  "agent_timeout_sec": 15,
  "probe_url": "https://api.ipify.org",
  "session_ttl_hours": 24,
  "secure_cookies": "auto",
  "trust_proxy_client": false,
  "trusted_proxies": [
    "127.0.0.0/8",
    "::1/128"
  ],
  "telegram": {
    "enabled": false,
    "bot_token_file": "/etc/waygate/telegram.token",
    "allowed_chat_ids": [],
    "api_base_url": "https://api.telegram.org"
  }
}
```

Ключевые ограничения:
- Если `db_path`, `master_key_path` и `pki_dir` не указаны явно, используются пути по умолчанию внутри `data_dir` (`waygate.db`, `master.key`, `pki/`).
- `admin_listen` (по умолчанию `127.0.0.1:8090`) и `sub_listen` (по умолчанию `127.0.0.1:8091`) должны быть различны и не пересекаться по порту/wildcard; допускаются `:port`, `0.0.0.0:port`, `[::]:port` и любые валидные приватные/публичные литеральные IPv4/IPv6.
- `metrics_interval_sec`: `5..300`; `agent_timeout_sec`: `1..60` и `<= metrics_interval_sec`.
- `secure_cookies`: `auto`, `always` или `never`.
- `trust_proxy_client` и `trusted_proxies` (`WAYGATE_TRUSTED_PROXIES`, по умолчанию `["127.0.0.0/8", "::1/128"]`): при `trust_proxy_client: true` доверяет заголовкам `X-Real-IP` / `X-Forwarded-For` и `X-Forwarded-Proto` только от пиров из указанных канонических CIDR (поддерживаются multi-hop цепочки прокси; `/0` и неканонические CIDR с host-битами отклоняются fail-closed; явный пустой `[]` отключает доверие ко всем прокси).
- `providers_dir` (`WAYGATE_PROVIDERS_DIR`): необязательный каталог внешних VM- и DNS-провайдеров; при запуске `waygated` проверяет отсутствие symlinks и небезопасных прав (каталог и плагины не должны быть world-writable, например `0755`), опрашивает исполняемые плагины по JSON-over-stdio (`protocol_version: 1`) и динамически публикует их в разделе **IP & Providers** и мастере ротации (секреты передаются только через `stdin`). Подробнее — в [`docs/PROVIDER_PLUGINS.md`](docs/PROVIDER_PLUGINS.md) и эталонном примере [`cmd/waygate-provider-example`](cmd/waygate-provider-example/main.go).

### `waygate-agent` (JSON + `WAYGATE_AGENT_*`)

```json
{
  "listen_addr": "10.250.0.2:9223",
  "role": "node",
  "ca_cert_path": "/etc/waygate-agent/pki/ca.crt",
  "server_cert_path": "/etc/waygate-agent/pki/node.crt",
  "server_key_path": "/etc/waygate-agent/pki/node.key",
  "allowed_client_cn": "waygated",
  "xray_config_path": "/etc/xray/config.json",
  "xray_last_good_path": "/var/lib/waygate-agent/xray-last-good.json",
  "xray_group_readable": true,
  "xray_bin": "/usr/local/bin/xray",
  "xray_service": "xray",
  "xray_grpc_addr": "127.0.0.1:10085",
  "proc_root": "/proc",
  "disk_path": "/",
  "probe_default_url": "https://api.ipify.org"
}
```

Примечания к конфигурации агента:
- В [`configs/waygate-agent.example.json`](configs/waygate-agent.example.json) и бинарнике `waygate-agent` используется `"role": "node"`.
- Если `xray_last_good_path` не указан, резервный снимок сохраняется в `last-good.json` рядом с `xray_config_path`.

## Сборка и локальная проверка

```sh
make help                          # список всех команд
make web-install                   # установить зависимости web/ (npm ci)
make web-build                     # собрать production SPA в web/dist
make web-check                     # ESLint + Prettier + OpenAPI drift + tsc + Vitest + vite build
make web-e2e                       # Playwright Chromium E2E-тесты против собранного bin/waygated
make lint                          # golangci-lint (default и --build-tags embedweb при наличии web/dist)
make test                          # gofmt + go vet + go test -race (плюс -tags embedweb при наличии web/dist)
make generate                      # перегенерировать тестовые моки через mockery
make generate-check                # проверить отсутствие дрейфа сгенерированных моков
make coverage                      # покрытие Go и Web UI
make gitleaks                      # сканировать всю Git-историю на секреты
make check                         # единый гейт: web-check + lint + test + gitleaks
make build                         # собрать локальные bin/waygated и bin/waygate-agent
make build-linux GOARCH=amd64      # статическая кросс-сборка Linux amd64 + dist/SHA256SUMS
make build-linux GOARCH=arm64      # статическая кросс-сборка Linux arm64 + dist/SHA256SUMS
make clean                         # удалить bin/, dist/, web/dist/, web/coverage/, web/test-results/, web/playwright-report/, coverage.out и coverage.html
make hooks                         # установить локальный pre-commit hook
```

## Границы проверки: локальные тесты vs. живой Linux-стенд

Локальные тесты и статические проверки не заменяют проверку на живых Linux-хостах:

- **Проверяется локально (`make check`, `make web-e2e`, `make generate-check`, `make coverage`, `make build-linux`):**
  - Web UI: ESLint, Prettier, соответствие OpenAPI-типов (`api:check`), TypeScript `typecheck`, Vitest unit-тесты с покрытием, production-сборка и Playwright Chromium E2E (`make web-e2e`).
  - Go: `golangci-lint`, `gofmt`, `go vet`, `go test -race ./...` (включая `-tags embedweb`), контрактные тесты OpenAPI, проверка моков `mockery`, встроенные SQL-миграции, чистота зависимостей production-бинарников, in-process E2E-тесты с mock-двойниками Xray/gRPC, кросс-сборка Linux `amd64`/`arm64` и `gitleaks`.
- **Требует проверки на одноразовом 2-VM Linux-стенде (`prorok210/vpn-stack`):**
  - установка и управление `systemd`-сервисами на живых VM-узлах;
  - работа реального бинарника `xray`, живые gRPC-вызовы `HandlerService`/`StatsService` и счётчики трафика;
  - сбор системных метрик с `/proc` и `/sys` на Linux;
  - трафик поверх WireGuard `wg0`, интеграция с `cover_site`, `cp_proxy`, `sni_mux :443` и реальные клиентские подключения;
  - живые вызовы внешних API (Hetzner Cloud, Sprintbox, Cloudflare, Telegram Bot API).

## Документация

- [AGENTS.md](AGENTS.md) — инженерные и security-правила репозитория.
- [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) — архитектура, схема БД и модель безопасности.
- [docs/CHAINS_ARCHITECTURE.md](docs/CHAINS_ARCHITECTURE.md) — архитектура универсальных узлов, внешних шлюзов и многозвенных цепочек (`1..4` хопа).
- [docs/API_CONTRACT.md](docs/API_CONTRACT.md) — контракт Admin API (`/api/v1/*`).
- [docs/openapi.yaml](docs/openapi.yaml) — спецификация OpenAPI 3.0.3.
- [docs/PROVIDER_PLUGINS.md](docs/PROVIDER_PLUGINS.md) — протокол и требования безопасности для внешних VM/DNS-плагинов (`providers_dir`).
- [docs/ROADMAP.md](docs/ROADMAP.md) — план реализации.
- [docs/SWARM_PLAYBOOK.md](docs/SWARM_PLAYBOOK.md) — регламент разработки и ревью.
