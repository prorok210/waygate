# Архитектура `waygate`

Документ фиксирует целевую архитектуру, контракты протоколов, схему хранения данных и модель безопасности `waygated` (Control Plane), `waygate-agent` (Node Agent) и встроенного Web UI (`web/`).

---

## 1. Общая топология и бинарники

Монорепозиторий собирает **два статических Linux-бинарника** (`CGO_ENABLED=0`, `amd64` и `arm64`):

1. **`waygated`** (Control Plane, работает на одном из узлов или выделенном `cp`-хосте; цель по RAM: 25–45 МБ):
   - встроенная БД **SQLite WAL** (`modernc.org/sqlite`, без CGO) + версионированные SQL-миграции (`0001_init.sql`, `0002_node_transit_transport.sql`);
   - два физически разделённых HTTP-сервера:
     - **Admin/UI HTTP (`admin_listen`, по умолчанию `127.0.0.1:8090`):** REST API `/api/v1/*` + встроенный TypeScript SPA (`web/dist` через `go:embed`);
     - **Subscription HTTP (`sub_listen`, по умолчанию `127.0.0.1:8091`):** строго read-only выдача подписок по настраиваемому префиксу `sub_prefix` (проксируется через `cp_proxy` / `sni_mux :443`);
   - mTLS-клиент к `waygate-agent` по WireGuard `wg0` / loopback;
   - генератор Xray-конфигов для универсальных узлов и многозвенных цепочек (`1..4` хопа по `ipv4` / `ipv6` / `wg0`, `sni_mux`, `self_steal` и `external` SNI);
   - планировщик опроса системных метрик и трафика + движок алертов → Telegram-бот;
   - менеджер внешних шлюзов (`external_gateways`): парсер URI/WireGuard, изолированная проба через агент и сборка Xray outbound для цепочек;
   - менеджер IP и провайдеров (мониторинг здоровья IPv4/IPv6 + универсальная замена + встроенные `vm`/`dns`-адаптеры и внешние JSON-over-stdio плагины из `providers_dir`, см. [`docs/PROVIDER_PLUGINS.md`](PROVIDER_PLUGINS.md) и [`cmd/waygate-provider-example`](../cmd/waygate-provider-example/main.go)).

2. **`waygate-agent`** (Node Agent, работает на каждом управляемом узле `--role node`; цель по RAM: 10–15 МБ):
   - mTLS HTTP/JSON-сервер строго на `wg0` / `127.0.0.1` (по умолчанию порт `9223`);
   - **Agent-First архитектура и динамический мультикорный контроллер (`CoreController`, Этап 1):** агент способен стартовать и обслуживать телеметрию хоста (`/agent/v1/health`, `/agent/v1/metrics`, `/agent/v1/hostinfo`) без установленного или активного прокси-ядра (`core_type: "none"`), детектирует доступные ядра (`installed_cores`: `xray`, `haproxy`, путь и признак `managed`) и поддерживает динамическое переключение активного ядра без рестарта агента (`POST /agent/v1/core/activate`, `POST /agent/v1/core/stop`);
   - мультикорная абстракция `CoreManager` (`core_type`: `none`, `xray` или `haproxy` для L4 SNI/TCP passthrough-ретрансляторов) с опциональными интерфейсами `LiveUserSyncer` и `TrafficCollector`:
     - **`XrayManager` (`core_type: "xray"`):** запись конфига во временный `0600`/`0640`-файл → валидация `xray run -test -c <tmp>` → атомарная замена + restart → gRPC readiness-проверка → автоматический откат на `xray-last-good.json` (или `last-good.json`, если `xray_last_good_path` не задан) при сбое; live-управление пользователями и чтение счётчиков трафика через локальный **Xray gRPC API** (`127.0.0.1:10085`, `HandlerService` + `StatsService`);
     - **`HAProxyManager` (`core_type: "haproxy"`):** dry-run валидация кандидата в `0600` временном файле (`haproxy -c -f <tmp>`, обязательное удаление temp-файла) → отказ от symlinks → бэкап текущего конфига в `last-good.cfg` → атомарная запись `/etc/haproxy/haproxy.cfg` с правами `0640` → плавный `systemctl reload <service>` (когда `haproxy.service` активен, иначе `systemctl restart <service>`) → немедленный откат на `last-good.cfg` + reload/restart при сбое; инспекция версии (`haproxy -v`), `systemctl is-active` и `InvocationID`/`MainPID` для детекта внешних рестартов;
   - **Непривилегированный установщик бинарника Xray (`CoreInstaller`, Этап 2):** хранение версий внутри `cores_dir` (`/var/lib/waygate-agent/cores/xray/versions/<version>/xray`, `0750`) с атомарными симлинками `/var/lib/waygate-agent/cores/xray/current` и `previous` (без `root`, `apt`/`dnf` и `setcap`; `xray.service` получает право бинда `:443` через `AmbientCapabilities=CAP_NET_BIND_SERVICE` в systemd-юните). Поддерживаются два режима доставки:
     - **`direct`:** агент сам скачивает релиз по allowlist HTTPS URL (`https://github.com/XTLS/Xray-core/releases/download/...`, SSRF-safe dialer, TLS ≥ 1.2, не более 5 редиректов, лимит 64 MiB);
     - **`proxy_via_cp`:** `waygated` сам скачивает и проверяет `SHA-256` артефакта во временном `0600`-файле (в `0700`-каталоге с гарантированной очисткой) через SSRF-safe HTTPS-клиент и передаёт верифицированный поток агенту по mTLS (`POST /agent/v1/core/install/upload`), позволяя обновлять ноды в изолированных сетях без выхода на GitHub.
     - Пайплайн на агенте выполняется fail-closed и асинхронно (`202 Accepted` + опрос `GET /agent/v1/core/install/status`): constant-time проверка `SHA-256` → безопасная распаковка `.zip` с защитой от ZipSlip и лимитом 128 MiB → pre-swap проверка `xray version` и `xray run -test` → атомарная подмена `current`/`previous` под блокировкой → рестарт и проверка readiness с автоматическим откатом на `previous` (или бэкап при `reinstall: true`) при сбое;
   - сбор системных метрик хоста напрямую из `/proc` и `/sys` (CPU %, RAM total/used/avail, Network Rx/Tx bytes & rates, Disk usage, LoadAvg, Uptime), полностью независимый от наличия активного ядра;
   - выполнение on-demand пробы внешнего outbound (`POST /agent/v1/probe/upstream`, временный изолированный `xray` процесс на локальном SOCKS-порту → HTTP probe URL → замер RTT и выходного IP) и межузлового транзита (`POST /agent/v1/probe/transit`) без мутации боевого конфига.

```text
                        Internet
                           │
        ┌──────────────────┴──────────────────┐
        ▼                                     ▼
  [entry node:443]                      [egress node:443] (sni_mux)
  Xray VLESS+(XHTTP|Vision)+REALITY      ├─ SNI=sub.example.com ──► cp_proxy ──► waygated sub (127.0.0.1:8091)
  (fallback -> cover_site)               ├─ SNI=node.example.com ─► Xray direct (127.0.0.1:8443, acceptProxyProtocol)
        │                                └─ unknown/empty SNI ────► reject (ssl_reject_handshake)
        │ 1..4 hops: VLESS+(XHTTP|Vision)+REALITY (ipv4/ipv6) | VLESS+XHTTP (wg0)
        └──────────────────────────────► [next hop / egress node]
                                              ├─ direct (freedom)
                                              ├─ gateway (external_gateways)
                                              └─ blackhole (blocked, not published)

  WireGuard wg0 (management plane only):
  waygated ◄── mTLS (:9223) ──► waygate-agent ◄── gRPC (127.0.0.1:10085) ──► xray
  Operator ◄── SSH tunnel / wg0 ──► waygated Admin UI (127.0.0.1:8090)
```

---

## 2. Безопасность и аутентификация

### 2.1. Admin/UI доступ (`127.0.0.1:8090` / `wg0`)
- **Пароли:** Argon2id (`time=3, memory=64 MiB, threads=2, keyLen=32`, криптостойкая 16-байтная соль). Никаких паролей по умолчанию — первичная учётная запись создаётся явной CLI-командой `waygated admin init` (или `waygated admin reset-password`).
- **Сессии:** случайный 32-байтный токен в `HttpOnly; SameSite=Strict; Path=/` cookie (`Secure` при HTTPS/proxy-заголовке); в SQLite хранится только `SHA-256(token)` + `expires_at` + `last_seen_at` + `user_agent`.
- **CSRF:** обязательная проверка `Origin`/`Sec-Fetch-Site` + заголовок `X-Waygate-CSRF` (double-submit cookie или per-session token) на всех небезопасных HTTP-методах (`POST`, `PUT`, `PATCH`, `DELETE`).
- **Rate-limiting:** token-bucket / sliding-window лимит на `/api/v1/auth/login` и `/api/v1/auth/totp` (защита от перебора).
- **TOTP 2FA (RFC 6238):** опциональная активация в UI (секрет шифруется локальным master-ключом в БД, показ QR + одноразовые recovery-коды).
- **Аудит-лог:** все мутирующие действия (логин, создание/изменение/удаление пользователя, управление шлюзами и цепочками, смена IP, правка алертов) пишутся в `audit_log` без секретных значений.

### 2.2. mTLS между `waygated` и `waygate-agent`
- `waygated pki init` генерирует внутренний ECDSA P-256 CA (`0600`) и клиентский сертификат для `waygated`; `waygated pki issue-node` и `waygated pki rotate-node` выпускают/перевыпускают per-node сертификаты для каждого `waygate-agent` (SAN: IP на `wg0`/loopback и/или DNS-имя узла), а `waygated pki status` проверяет сроки и SAN.
- По `SIGHUP` и `waygated`, и `waygate-agent` выполняют горячую перезагрузку mTLS-сертификатов и CA без остановки слушателей.
- Агент принимает соединения строго с `tls.RequireAndVerifyClientCert`, проверяет CN/SAN клиента (`waygated`) и TLS 1.3 only.
- Конфиги и секретные ключи хранятся с правами `0600` (либо `0640` в каталоге `0750` для Xray-конфига при `xray_group_readable: true` и для `/etc/haproxy/haproxy.cfg` на HAProxy-узлах) в каталогах `0700`/`0750`; отказ следовать symlinks при чтении/записи.
- **Systemd и узкое polkit-правило для `xray.service` и `haproxy.service` (`vpn-stack`):** при сохранении полного hardening юнита `waygate-agent.service` (`NoNewPrivileges=yes`, `RestrictSUIDSGID=yes`, без `sudo` и без `root`) агенту выдаётся узкое правило Polkit на `org.freedesktop.systemd1.manage-units`, разрешающее `subject.user == "waygate-agent"` выполнять только `start`, `stop`, `restart`, `reload` исключительно для юнитов `xray.service` и `haproxy.service`. Для управляемого бинарника Xray юнит `xray.service` указывает `ExecStart=/var/lib/waygate-agent/cores/xray/current run -c /etc/xray/config.json`, имеет групповой доступ на чтение/выполнение к `0750`-каталогу `/var/lib/waygate-agent/cores/xray` и получает `AmbientCapabilities=CAP_NET_BIND_SERVICE` + `CapabilityBoundingSet=CAP_NET_BIND_SERVICE` вместо `setcap` на файле бинарника. Для HAProxy-узлов systemd drop-in / роль `vpn-stack` также обеспечивает запись в `/etc/haproxy` (`0750`, файл `haproxy.cfg` `0640`) через `ReadWritePaths=/etc/haproxy /var/lib/waygate-agent` и групповой доступ (`haproxy`).

### 2.3. Изоляция Subscription Listener (`127.0.0.1:8091`)
- На этом порту зарегистрированы **только** `GET`/`HEAD /<prefix>/<sub_token>` (где `<prefix>` задаётся настройкой `sub_prefix`) и `GET`/`HEAD /healthz`.
- `sub_token` — криптостойкий 128-битный URL-safe идентификатор (отдельный от VLESS UUID, можно перевыпускать независимо).
- Задействован per-IP rate-limiting (с учётом `trust_proxy_client` только от loopback), запрещены любые мутации и доступ к админским данным; утечка стека/ошибок отключена.

---

## 3. Схема SQLite (WAL)

Вся персистентность живёт в одном файле `waygate.db` (`PRAGMA journal_mode=WAL; PRAGMA foreign_keys=ON; PRAGMA busy_timeout=5000; PRAGMA synchronous=NORMAL;`) с разделением на single-writer RW-пул и read-only WAL-пул (`mode=ro`, `PRAGMA query_only=ON`). Схема включает **17 пользовательских таблиц** (плюс системную `schema_migrations`, управляемую версионированными миграциями `0001_init.sql`, `0002_node_transit_transport.sql`):

- `schema_migrations(version INTEGER PRIMARY KEY, applied_at TEXT NOT NULL)`
- `admins(id, username UNIQUE, password_hash, totp_secret_enc, totp_enabled CHECK(0|1), totp_last_step DEFAULT -1, recovery_hashes_json, created_at, updated_at)`
- `sessions(id, admin_id FK->admins ON DELETE CASCADE, token_hash UNIQUE, csrf_token, user_agent, expires_at, last_seen_at, created_at)` + индексы `idx_sessions_admin_id`, `idx_sessions_expires_at`
- `nodes(id, name UNIQUE, agent_addr, public_ipv4, public_ipv6, public_domain, publish_ipv6 CHECK(0|1), wg_ip, reality_mode CHECK('self_steal'|'external'), reality_sni, reality_dest, cover_tls_port CHECK(0..65535), exit_sni_mux CHECK(0|1), direct_port CHECK(0..65535), transit_port CHECK(0..65535), client_transport CHECK('xhttp'|'vision'), transit_transport CHECK('xhttp'|'vision'), reality_private_key_enc, reality_public_key, reality_short_id, host_label_base, enabled CHECK(0|1), last_seen_at, last_xray_version, last_config_hash, last_error, created_at, updated_at)`
- `users(id, username UNIQUE, display_name, telegram_id, status CHECK('active'|'disabled'), note, created_at, updated_at)` + индекс `idx_users_status`
- `subscriptions(id, user_id FK->users ON DELETE CASCADE, name, xray_email UNIQUE, vless_uuid UNIQUE, sub_token UNIQUE, status CHECK('active'|'disabled'|'expired'|'limited'), traffic_limit_bytes CHECK(>=0), traffic_used_bytes CHECK(>=0), traffic_reset_strategy CHECK('none'|'day'|'week'|'month'), last_reset_at, expire_at, note, created_at, updated_at, UNIQUE(user_id, name))` + индексы `idx_subscriptions_user_id`, `idx_subscriptions_status`
- `app_settings(key PRIMARY KEY, value_json, secret_enc, updated_at)` — runtime-переопределения настроек (`subscription-page` и др.)
- `external_gateways(id, name UNIQUE, protocol CHECK('vless'|'vmess'|'trojan'|'shadowsocks'|'socks'|'http'|'wireguard'), config_enc, summary_json, last_probe_ok CHECK(NULL|0|1), last_probe_rtt_ms, last_probe_egress_ip, last_probe_at, last_probe_error, created_at, updated_at)`
- `chains(id, name UNIQUE, label, entry_port CHECK(0..65535), egress_mode CHECK('direct'|'gateway'|'blackhole'), gateway_id FK->external_gateways ON DELETE RESTRICT, enabled CHECK(0|1), created_at, updated_at)` + индекс `idx_chains_enabled`
- `chain_hops(id, chain_id FK->chains ON DELETE CASCADE, hop_order CHECK(0..3), node_id FK->nodes ON DELETE RESTRICT, transit_family CHECK('ipv4'|'ipv6'|'wg0'), transit_uuid, UNIQUE(chain_id, hop_order), UNIQUE(chain_id, node_id))` + индекс `idx_chain_hops_node_id`
- `subscription_chains(subscription_id FK->subscriptions ON DELETE CASCADE, chain_id FK->chains ON DELETE CASCADE, client_uuid, created_at, PRIMARY KEY(subscription_id, chain_id))` + индекс `idx_subscription_chains_chain_id`
- `metric_samples(id, node_id FK->nodes ON DELETE CASCADE, ts INTEGER, cpu_pct REAL, mem_used_bytes INTEGER, mem_total_bytes INTEGER, net_rx_bps INTEGER, net_tx_bps INTEGER, disk_used_pct REAL, load1 REAL, xray_up INTEGER CHECK(0|1), active_users INTEGER)` + индексы `idx_metric_samples_node_ts`, `idx_metric_samples_ts` и retention-политика (по умолчанию 14 дней raw + чистка по расписанию).
- `alert_rules(id, name UNIQUE, metric, operator CHECK('>'|'>='|'<'|'<='|'=='), threshold REAL, duration_sec INTEGER, severity CHECK('info'|'warning'|'critical'), enabled INTEGER CHECK(0|1), muted_until TEXT NULL)`
- `alert_events(id, rule_id FK->alert_rules ON DELETE CASCADE, node_id FK->nodes ON DELETE CASCADE NULL, state CHECK('firing'|'resolved'), value REAL, message, fired_at, resolved_at)` + индексы `idx_alert_events_rule_node_state`, `idx_alert_events_fired_at`
- `ip_checks(id, node_id FK->nodes ON DELETE CASCADE, ip, family CHECK('ipv4'|'ipv6'), port CHECK(1..65535), ok CHECK(0|1), rtt_ms INTEGER, detail, checked_at)` + индексы `idx_ip_checks_node_checked`, `idx_ip_checks_node_ip_family_time`, `idx_ip_checks_checked_at`
- `providers(id, name UNIQUE, kind CHECK(2..32 символов, ^[a-z][a-z0-9_-]*$), category CHECK('vm'|'dns'), config_enc, created_at, updated_at)`
- `ip_rotations(id, node_id FK->nodes ON DELETE CASCADE, provider_id FK->providers ON DELETE SET NULL, state CHECK('planned'|'gated'|'cutting_over'|'verifying'|'completed'|'rolling_back'|'rolled_back'|'failed'), old_ipv4, new_ipv4, old_ipv6, new_ipv6, plan_json, rollback_json, error, created_at, updated_at)` + индексы `idx_ip_rotations_node_state`, `idx_ip_rotations_created_at`
- `audit_log(id, actor, action, target_kind, target_id, meta_json, created_at)` + индексы `idx_audit_log_created_at`, `idx_audit_log_target`

**Шифрование чувствительных столбцов в БД (`*_enc`):** **AES-256-GCM** (формат `v1:<base64>`) с 32-байтным ключом из файла `master.key` (`0600`) вне БД.

---

## 4. Контракт `waygated <-> waygate-agent` (`internal/proto`)

Все запросы идут по mTLS HTTPS (`/agent/v1/...`), JSON с `DisallowUnknownFields`, строгими таймаутами и без утечек секретов в ошибках:

| Endpoint | Назначение |
| --- | --- |
| `GET /agent/v1/health` | Версия агента, `core_type`, `core_version`, `core_running`, `capabilities` (`CoreCapabilities`), `config_hash`, аптайм, роль, `cert_expiry_days`, активные inbound/frontend-теги; также заполняет `xray_version` и `xray_running` для совместимости при rolling-upgrade |
| `GET /agent/v1/metrics` | Снимок `/proc` (CPU %, RAM, Net Rx/Tx counters & rates, Disk, LoadAvg) + user traffic delta (`TrafficCollector`, на Xray-узлах — `StatsService` с `reset=false`; на HAProxy-узлах возвращает пустой `user_traffic: []`) |
| `GET /agent/v1/hostinfo` | Подробная телеметрия хоста (OS, kernel, arch, CPU, RAM/swap, disks, network interfaces, TCP congestion, socket counts) |
| `GET /agent/v1/core/config` | Безопасное чтение активного конфига текущего ядра (без symlinks) + SHA-256, `last_good_hash`, `active_inbounds` и статуса |
| `PUT /agent/v1/core/config` | Универсальное атомарное применение конфига активного ядра (`xray` или `haproxy`) + `expected_hash`, проверка (`xray run -test` или `haproxy -c -f <tmp>`), graceful reload (для HAProxy) или restart, верификация и автооткат |
| `POST /agent/v1/core/validate` | Dry-run валидация кандидата конфига во временном `0600`-файле (`xray run -test` или `haproxy -c -f <tmp>`) с обязательным удалением temp-файла |
| `POST /agent/v1/core/restart` | Контролируемый перезапуск/перезагрузка активного ядра (`{"graceful_reload": true\|false}`) |
| `POST /agent/v1/core/activate` | Динамическое переключение активного ядра (`none` / `xray` / `haproxy`) с остановкой предыдущего сервиса и сохранением состояния |
| `POST /agent/v1/core/stop` | Остановка активного прокси-ядра без остановки агента |
| `POST /agent/v1/core/install` | Запуск асинхронной установки/переустановки бинарника Xray по allowlist HTTPS URL (`202 Accepted` + `job_id`, SHA-256, `run -test`, атомарная подмена `cores/xray/current` + автооткат) |
| `POST /agent/v1/core/install/upload` | Потоковая mTLS-загрузка артефакта Xray (`application/octet-stream`, `<= 64 MiB`, заголовки `X-Waygate-Core-*`) для режима `proxy_via_cp` |
| `GET /agent/v1/core/install/status` | Статус и прогресс текущей/последней установки бинарника Xray (`idle` … `succeeded` / `rolled_back` / `failed`) |
| `PUT /agent/v1/xray/config` | Legacy Xray-маршрут: проксирует на `CoreManager` при `core_type == "xray"`, на `haproxy`/`none`-узлах возвращает `409 Conflict` (`core_type_mismatch`) |
| `POST /agent/v1/xray/users/sync` | Live-дифф пользователей по inbound-тегам через Xray gRPC `HandlerService` (`AddUser` / `RemoveUser`); на `haproxy`-узлах возвращает `409 Conflict` |
| `POST /agent/v1/probe/upstream` | Запуск изолированной пробы кандидата outbound-конфига через временный Xray-процесс (таймаут ≤ 10с) → `{ok, rtt_ms, egress_ip, error}` |
| `POST /agent/v1/probe/transit` | Проверка доступности следующего транзитного хопа (`{target_ip, port, sni, timeout_sec}`) → `{ok, rtt_ms, error}` |
| `POST /agent/v1/xray/restart` | Legacy Xray-маршрут перезапуска `xray`; на `haproxy`-узлах возвращает `409 Conflict` (`core_type_mismatch`) |

---

## 5. Генерация Xray-конфигов (`internal/xray`)

Архитектура графовой компиляции универсальных узлов и цепочек описана в [`docs/CHAINS_ARCHITECTURE.md`](CHAINS_ARCHITECTURE.md); сохраняется полная совместимость с сетевой моделью `vpn-stack`:

- **Клиентский и межузловой транспорт (`client_transport`, `transit_transport`):**
  - `xhttp` (по умолчанию): `VLESS + XHTTP (mode: stream-one, path: /xhttp, xPaddingBytes: 100-1000) + REALITY`.
  - `vision`: `VLESS + TCP + xtls-rprx-vision + REALITY`.
  - Публичный межузловой REALITY-транзит (`transit_family` = `ipv4` | `ipv6`) использует `transit_transport` целевого узла (`xhttp` или `vision`); транзит поверх WireGuard (`wg0`, `transit-wg` с `security: "none"`) всегда остаётся `VLESS + XHTTP` без `flow`.
- **Многозвенные цепочки (`1..4` хопа, `internal/xray/chains.go`):**
  - На каждом транзитном/egress-хопе (`hop_order > 0`) предыдущий хоп аутентифицируется по уникальному `transit_uuid` (теги `transit-c<chainID>-h<hop_order>`), а не по пользовательским UUID; учёт трафика ведётся строго на входном хопе (`hop_order = 0`, email `<xray_email>#c<chainID>`) без двойного подсчёта.
  - Кластерный синхронизатор применяет конфиги в обратном топологическом порядке (downstream-хопы до upstream-хопов).
  - Fail-closed маршрутизация без зависимости от `geoip.dat`: явная блокировка локальных доменов (`blockedPrivateDomains`) и приватных/резервных IPv4/IPv6 CIDR (`blockedPrivateCIDRs`) → `block`, `bittorrent -> block`, далее правила цепочек (`direct` / `gateway` / `blackhole`) и catch-all `tcp,udp -> block`.
- **Единый порт `443` и адрес публикации:**
  - Вход на `entry_port = 0` публикует клиентский порт `443` (при `exit_sni_mux: true` — `127.0.0.1:8443` / `::1:8443` с `sockopt.acceptProxyProtocol: true`; иначе напрямую `443`); `entry_port > 0` открывает выделенный клиентский порт.
  - Адрес в подписке учитывает `public_domain` (приоритетно при наличии), `public_ipv4`, а `public_ipv6` публикуется только при `publish_ipv6 = 1` (что позволяет использовать IPv6 исключительно для межузлового транзита). `wg_ip` используется только для `wg0`-транзита.
- **SNI-режимы per-host:**
  - `self_steal` (по умолчанию): `dest = 127.0.0.1:<cover_tls_port>`.
  - `external` (опционально): `dest = <reality_dest>` (строгая валидация: запрещены loopback, RFC 1918, ULA, CGNAT, NAT64 `64:ff9b::/96`, собственные IP кластера).
- **Имена клиентских хостов в подписке:** задаются меткой цепочки `chains.label` либо `host_label_base` / именем узла. Отключённые и `blackhole`-цепочки никогда не публикуются.
- **Xray gRPC API:** встроенный loopback inbound `api` (`127.0.0.1:10085`, `dokodemo-door`) + `stats` + `policy` для live-синхронизации юзеров и учёта трафика.

---

## 6. Мультиформатные подписки (`internal/sub`)

Единая ссылка `https://<sub_domain>/<prefix>/<sub_token>`:
- Заголовки ответа: `Subscription-Userinfo: upload=...; download=...; total=...; expire=...`, `Profile-Title: base64:...`, `Profile-Update-Interval: 12`, `Cache-Control: no-store`.
- Выбор формата (явный `?format=vless|singbox|clash|html|json` приоритетнее автоопределения по `User-Agent` / `Accept`):
  1. **`vless` (по умолчанию для VPN-клиентов):** `base64` списка `vless://...` URI — работает в Happ, v2rayNG, v2rayN, Hiddify, Streisand, Shadowrocket, V2Box, FoxRay, Karing, Nekobox.
  2. **`singbox`:** валидный JSON-конфиг `sing-box` (`1.12+`, VLESS + REALITY + XHTTP/HTTP outbound'ы, selector + urltest). При автоопределении `sing-box` по `User-Agent` для профиля с XHTTP-эндпоинтами автоматически отдаётся `vless` (так как upstream `sing-box` не поддерживает XHTTP), а при явном `?format=singbox` выставляется предупреждающий заголовок `X-Waygate-Format-Warning: xhttp-transport-unsupported-by-upstream-sing-box`.
  3. **`clash`:** валидный YAML-конфиг Clash / Mihomo (`proxies`, `proxy-groups`, `rules`).
  4. **`html` (при `Accept: text/html` из браузера):** самодостаточная лёгкая HTML-страница (без внешних CDN/трекеров!) с отображением статуса/трафика/срока действия, встроенным SVG QR-кодом, кнопкой копирования ссылки и deep-link кнопками для популярных клиентов; внешний вид и шаблон настраиваются через `sub_page_template_file` или runtime-настройки `subscription-page` в `app_settings`.
  5. **`json` (при явном `?format=json` или `Accept: application/json`):** структурированный JSON с метаданными подписки, статусом, квотами и списком эндпоинтов.

---

## 7. Мониторинг, алерты, Шлюзы и IP/Провайдеры

- **Мониторинг (`internal/metrics`):** опрос всех `waygate-agent` каждые 15–30с, сохранение `metric_samples` в SQLite, агрегированные временные ряды для графиков UI (`1h`, `6h`, `24h`, `7d`).
- **Алерты и Telegram (`internal/notify`):** оценка правил по `cpu_pct`, `mem_used_pct`, `net_rx_bps`, `net_tx_bps`, `disk_used_pct`, `load1`, `node_down`, `xray_down`, `transit_down`, `ip_unhealthy` и `cert_expiry_days` → дедупликация с `duration_sec` и `muted_until` → уведомление в Telegram + read-only команды `/start`, `/help`, `/status`, `/nodes`, `/alerts`.
- **Внешние шлюзы (`external_gateways`, `internal/upstream`):** поддержка URI (`vless://`, `vmess://`, `trojan://`, `ss://`, `socks5://`, `http://`) и WireGuard-конфига; обязательная валидация (запрет loopback/private/вложенных цепочек) → live-проба на агенте → привязка к цепочкам (`egress_mode = gateway`).
- **IP и провайдеры (`internal/ipmgmt`):**
  - периодическая проверка доступности входных и выходных IP (TCP/TLS/REALITY handshake);
  - единый интерфейс `Provider` с разделением категорий `vm` и `dns`:
    - `manual` (`vm`, универсальный: оператор задаёт новый IP любого хостера, `waygated` прогоняет pre-check gate, обновляет DNS при наличии DNS-провайдера, регенерирует конфиги и хранит rollback-план);
    - `hetzner` (`vm`, Hetzner Cloud API);
    - `sprintbox` (`vm`, адаптер под `cp.sprintbox.ru` с настраиваемыми путями эндпоинтов);
    - `cloudflare` (`dns`, DNS A/AAAA записи);
    - внешние исполняемые плагины из `providers_dir` по протоколу JSON-over-stdio (`protocol_version: 1`, без symlinks и world-writable прав, секреты только через `stdin`, см. [`docs/PROVIDER_PLUGINS.md`](PROVIDER_PLUGINS.md)).

---

## 8. Интеграция с `vpn-stack`

`waygate` публикует артефакты релиза (`make build-linux`):
- `dist/waygated-linux-amd64` (и `arm64`)
- `dist/waygate-agent-linux-amd64` (и `arm64`)
- `dist/SHA256SUMS`

В `prorok210/vpn-stack` добавляется **дополнительная независимая Ansible-роль** (без удаления или поломки ролей Remnawave):
- ставит `waygated` на `cp`-хост и `waygate-agent` + нативный `xray` на управляемые узлы с проверкой SHA-256;
- использует уже существующие роли `base`, `overlay` (`wg0`), `cover_site`, `cp_proxy` (проксирует на `127.0.0.1:8091`), `sni_mux` (`:443`) и `verify`.
