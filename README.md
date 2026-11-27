# waygate

[![CI](https://github.com/prorok210/waygate/actions/workflows/ci.yml/badge.svg)](https://github.com/prorok210/waygate/actions/workflows/ci.yml)
![Go 1.27](https://img.shields.io/badge/Go-1.27-00ADD8?logo=go&logoColor=white)
![Static CGO_ENABLED=0](https://img.shields.io/badge/Static-CGO__ENABLED%3D0-2ea44f)
[![OpenAPI 3.0.3](https://img.shields.io/badge/OpenAPI-3.0.3-6BA539?logo=openapiinitiative&logoColor=white)](docs/openapi.yaml)
![Web UI React + TypeScript](https://img.shields.io/badge/Web%20UI-React%20%2B%20TypeScript-3178C6?logo=typescript&logoColor=white)
![gitleaks](https://img.shields.io/badge/gitleaks-enabled-1f6feb)

Лёгкий self-hosted control plane (`waygated`) и node-агент (`waygate-agent`) для управления двухзвенным Xray-стеком (`client -> relay -> exit -> egress/upstreams`) со встроенной веб-панелью и локальным хранилищем SQLite (WAL).

## Основные возможности

- **Минимальные требования к ресурсам:** два статических бинарника (`waygated` и `waygate-agent`), SQLite WAL и нативный `xray` — без контейнерных оркестраторов и внешних СУБД в рантайме.
- **Безопасность по умолчанию:**
  - взаимный mTLS (TLS 1.3) между `waygated` и `waygate-agent` строго по приватному оверлею (`wg0`) или loopback;
  - изолированный Admin/UI listener (`127.0.0.1` / `wg0`) с Argon2id, `HttpOnly`/`SameSite=Strict` сессиями, ротацией сессий при смене TOTP, CSRF-защитой (`Origin`/`Sec-Fetch-Site` + `X-Waygate-CSRF`), rate-limiting и TOTP 2FA;
  - отдельный read-only Subscription listener без админских маршрутов;
  - fail-closed валидация Xray-конфигов (`xray run -test`) с автооткатом на агенте, защита от SSRF/DNS-rebinding для внешних провайдеров и Telegram-интеграции, отказ следовать symlinks и строгие права `0700`/`0600` для секретов и БД.
- **Единая консоль эксплуатации (EN / RU):**
  - обзор кластера, телеметрия CPU/RAM/сети/диска, правила алертов и уведомления/команды в Telegram;
  - модель пользователей и подписок 1:N (пользователь -> устройства/подписки) с квотами трафика, расписанием сброса и сроками действия;
  - мультиформатные подписки (VLESS, Sing-box 1.12+, Clash/Mihomo, настраиваемая веб-страница с QR и JSON-метаданные), транспорт `xhttp` / `vision`, именованные маршруты выхода (`egress` / upstreams с probe → apply → rollback), управление IP-ротацией (ручной режим + Hetzner / Sprintbox + Cloudflare DNS + внешние VM/DNS-плагины), управление администраторами, бэкап БД и журнал аудита.
- **Инфраструктурный деплой:** системный hardening, WireGuard overlay, `cover_site`, `cp_proxy` и `sni_mux` на `:443` вынесены в `prorok210/vpn-stack`.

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

- `version` (`--version`, `-v`) — версия, коммит и дата сборки.
- `pki init` — создаёт внутренний ECDSA P-256 CA (`ca.crt`, `ca.key`) и клиентский mTLS-сертификат `waygated`.
- `pki issue-node` — выпускает серверный mTLS-сертификат и ключ (`<name>.crt`, `<name>.key`, `0600`) с IP SAN и опциональными DNS SAN.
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
systemctl reload waygate-agent
systemctl reload waygated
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

- Приоритет настроек агента: CLI-флаги > переменные `WAYGATE_AGENT_*` > JSON-файл (`--config` или `WAYGATE_AGENT_CONFIG`).
- `listen_addr` принимает только loopback или приватный оверлей (RFC 1918 / ULA, по умолчанию `127.0.0.1:9223`).
- `xray_grpc_addr` принимает только loopback (по умолчанию `127.0.0.1:10085`).
- `--xray-group-readable` (`xray_group_readable`) разрешает права `0750`/`0640` для каталога и файлов конфигурации Xray при разделении привилегий `root:xray` (по умолчанию `0700`/`0600`).
- По сигналу `SIGHUP` агент горячо перезагружает серверные mTLS-сертификаты и CA.

## Топологии и транспорт

- **Клиентский транспорт (`client_transport`):** на каждом узле можно выбрать `xhttp` (VLESS + XHTTP + REALITY) или `vision` (VLESS + TCP + `xtls-rprx-vision` + REALITY). Межузловой транзит `relay -> exit` всегда работает по XHTTP + REALITY.
- **Standalone `exit`:** при отсутствии `relay`-узлов подписки отдают прямой endpoint `exit`-узла, а маршрутизация выполняется напрямую в выбранный egress-профиль.
- **Привязка `relay` к `exit` (`target_exit_node_id`):** позволяет привязать каждый `relay` к конкретному `exit`-узлу в мульти-`exit` кластере.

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

Ключевые ограничения:
- `admin_listen` и `sub_listen` должны быть различны и привязаны к loopback или RFC 1918 / ULA.
- `metrics_interval_sec`: `5..300`; `agent_timeout_sec`: `1..60` и `<= metrics_interval_sec`.
- `secure_cookies`: `auto`, `always` или `never`.
- `trust_proxy_client`: при `true` доверяет заголовкам `X-Real-IP` / `X-Forwarded-For` и `X-Forwarded-Proto` только от loopback-подключений.
- `providers_dir` (`WAYGATE_PROVIDERS_DIR`): необязательный каталог внешних VM- и DNS-провайдеров; при запуске `waygated` проверяет отсутствие symlinks и небезопасных прав (`<= 0755`, не world-writable), опрашивает исполняемые плагины по JSON-over-stdio (`protocol_version: 1`) и динамически публикует их в разделе **IP & Providers** и мастере ротации (секреты передаются только через `stdin`). Подробнее — в [`docs/PROVIDER_PLUGINS.md`](docs/PROVIDER_PLUGINS.md) и эталонном примере [`cmd/waygate-provider-example`](cmd/waygate-provider-example/main.go).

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
make test                          # gofmt + go vet + go test -race
make generate                      # перегенерировать тестовые моки через mockery
make generate-check                # проверить отсутствие дрейфа сгенерированных моков
make coverage                      # покрытие Go и Web UI
make check                         # единый гейт: web-check + lint + test + gitleaks
make build                         # собрать локальные bin/waygated и bin/waygate-agent
make build-linux GOARCH=amd64      # статическая кросс-сборка Linux amd64 + dist/SHA256SUMS
make build-linux GOARCH=arm64      # статическая кросс-сборка Linux arm64 + dist/SHA256SUMS
make clean                         # удалить bin/, dist/, web/dist/, web/coverage/ и coverage.out
make hooks                         # установить локальный pre-commit hook
```

## Границы проверки: локальные тесты vs. живой Linux-стенд

Локальные тесты и статические проверки не заменяют проверку на живых Linux-хостах:

- **Проверяется локально (`make check`, `make generate-check`, `make coverage`, `make build-linux`):**
  - Web UI: ESLint, Prettier, соответствие OpenAPI-типов (`api:check`), TypeScript `typecheck`, Vitest unit-тесты с покрытием и production-сборка.
  - Go: `golangci-lint`, `gofmt`, `go vet`, `go test -race ./...`, контрактные тесты OpenAPI, проверка моков `mockery`, встроенные SQL-миграции, чистота зависимостей production-бинарников, in-process E2E-тесты с mock-двойниками Xray/gRPC, кросс-сборка Linux `amd64`/`arm64` и `gitleaks`.
- **Требует проверки на одноразовом 2-VM Linux-стенде (`prorok210/vpn-stack`):**
  - установка и управление `systemd`-сервисами на живых `relay` + `exit` VM;
  - работа реального бинарника `xray`, живые gRPC-вызовы `HandlerService`/`StatsService` и счётчики трафика;
  - сбор системных метрик с `/proc` и `/sys` на Linux;
  - трафик поверх WireGuard `wg0`, интеграция с `cover_site`, `cp_proxy`, `sni_mux :443` и реальные клиентские подключения;
  - живые вызовы внешних API (Hetzner Cloud, Sprintbox, Cloudflare, Telegram Bot API).

## Документация

- [AGENTS.md](AGENTS.md) — инженерные и security-правила репозитория.
- [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) — архитектура, схема БД и модель безопасности.
- [docs/API_CONTRACT.md](docs/API_CONTRACT.md) — контракт Admin API (`/api/v1/*`).
- [docs/openapi.yaml](docs/openapi.yaml) — спецификация OpenAPI 3.0.3.
- [docs/PROVIDER_PLUGINS.md](docs/PROVIDER_PLUGINS.md) — протокол и требования безопасности для внешних VM/DNS-плагинов (`providers_dir`).
- [docs/ROADMAP.md](docs/ROADMAP.md) — план реализации.
- [docs/SWARM_PLAYBOOK.md](docs/SWARM_PLAYBOOK.md) — регламент разработки и ревью.
