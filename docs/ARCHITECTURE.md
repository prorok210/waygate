# Архитектура `waygate`

Документ фиксирует целевую архитектуру, контракты протоколов, схему хранения данных и модель безопасности `waygated` (Control Plane), `waygate-agent` (Node Agent) и встроенного Web UI (`web/`).

---

## 1. Общая топология и бинарники

Монорепозиторий собирает **два статических Linux-бинарника** (`CGO_ENABLED=0`, `amd64` и `arm64`):

1. **`waygated`** (Control Plane, работает на одном из узлов или выделенном `cp`-хосте; цель по RAM: 25–45 МБ):
   - встроенная БД **SQLite WAL** (`modernc.org/sqlite`, без CGO) + версионированные SQL-миграции (`0001`–`0007`);
   - два физически разделённых HTTP-сервера:
     - **Admin/UI HTTP (`admin_listen`, по умолчанию `127.0.0.1:8090`):** REST API `/api/v1/*` + встроенный TypeScript SPA (`web/dist` через `go:embed`);
     - **Subscription HTTP (`sub_listen`, по умолчанию `127.0.0.1:8091`):** строго read-only выдача подписок по настраиваемому префиксу `sub_prefix` (проксируется через `cp_proxy` / `sni_mux :443`);
   - mTLS-клиент к `waygate-agent` по WireGuard `wg0` / loopback;
   - генератор Xray-конфигов для универсальных узлов (`role: "node"`) и многозвенных цепочек (`1..4` хопа по `ipv4` / `ipv6` / `wg0`), а также совместимость с legacy-топологией (`relay`, `exit`, `transit`, `sni_mux`, `self_steal` и `external` SNI);
   - планировщик опроса системных метрик и трафика + движок алертов → Telegram-бот;
   - менеджер внешних шлюзов (`external_gateways`, а также compat-менеджер legacy `exit`-upstreams): парсер URI/WireGuard, изолированная проба через агент, атомарное переключение и откат;
   - менеджер IP и провайдеров (мониторинг здоровья IPv4/IPv6 + универсальная замена + встроенные `vm`/`dns`-адаптеры и внешние JSON-over-stdio плагины из `providers_dir`, см. [`docs/PROVIDER_PLUGINS.md`](PROVIDER_PLUGINS.md) и [`cmd/waygate-provider-example`](../cmd/waygate-provider-example/main.go)).

2. **`waygate-agent`** (Node Agent, работает на каждом управляемом узле `--role node|exit|relay`, по умолчанию `node`; цель по RAM: 10–15 МБ):
   - mTLS HTTP/JSON-сервер строго на `wg0` / `127.0.0.1` (по умолчанию порт `9223`);
   - управление нативным процессом `xray`:
     - запись конфига во временный `0600`/`0640`-файл → валидация `xray run -test -c <tmp>` → атомарная замена + reload/restart → health-проверка → автоматический откат на `xray-last-good.json` (или `last-good.json` рядом с `config.json`, если `xray_last_good_path` не задан) при сбое;
     - live-управление пользователями (добавление/удаление без рестарта Xray и обрыва активных соединений) и чтение счётчиков трафика через локальный **Xray gRPC API** (`127.0.0.1:10085`, `HandlerService` + `StatsService`);
   - сбор системных метрик хоста напрямую из `/proc` и `/sys` (CPU %, RAM total/used/avail, Network Rx/Tx bytes & rates, Disk usage, LoadAvg, Uptime);
   - выполнение on-demand пробы внешнего outbound (`POST /agent/v1/probe/upstream`, временный изолированный `xray` процесс на локальном SOCKS-порту → HTTP probe URL → замер RTT и выходного IP) и межузлового транзита (`POST /agent/v1/probe/transit`) без мутации боевого конфига.

```text
                        Internet
                           │
        ┌──────────────────┴──────────────────┐
        ▼                                     ▼
  [node/entry:443]                       [node/exit:443] (sni_mux)
  Xray VLESS+(XHTTP|Vision)+REALITY      ├─ SNI=sub.example.com ──► cp_proxy ──► waygated sub (127.0.0.1:8091)
  (fallback -> cover_site)               ├─ SNI=node.example.com ─► Xray direct (127.0.0.1:8443, acceptProxyProtocol)
        │                                └─ unknown/empty SNI ────► reject (ssl_reject_handshake)
        │ 1..4 hops: VLESS+XHTTP+REALITY (ipv4 / ipv6 / wg0)
        └──────────────────────────────► [next hop / egress node]
                                              ├─ direct (freedom)
                                              ├─ gateway (external_gateways / legacy upstreams)
                                              └─ blackhole (blocked, not published)

  WireGuard wg0 (management plane only):
  waygated ◄── mTLS (:9223) ──► waygate-agent (node / exit / relay) ◄── gRPC (127.0.0.1:10085) ──► xray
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
- **Аудит-лог:** все мутирующие действия (логин, создание/изменение/удаление пользователя, применение/откат upstream, смена IP, правка алертов) пишутся в `audit_log` без секретных значений.

### 2.2. mTLS между `waygated` и `waygate-agent`
- `waygated pki init` генерирует внутренний ECDSA P-256 CA (`0600`) и клиентский сертификат для `waygated`; `waygated pki issue-node` и `waygated pki rotate-node` выпускают/перевыпускают per-node сертификаты для каждого `waygate-agent` (SAN: IP на `wg0`/loopback и/или DNS-имя узла), а `waygated pki status` проверяет сроки и SAN.
- По `SIGHUP` и `waygated`, и `waygate-agent` выполняют горячую перезагрузку mTLS-сертификатов и CA без остановки слушателей.
- Агент принимает соединения строго с `tls.RequireAndVerifyClientCert`, проверяет CN/SAN клиента (`waygated`) и TLS 1.3 only.
- Конфиги и секретные ключи хранятся с правами `0600` (либо `0640` в каталоге `0750` для Xray-конфига при `xray_group_readable: true`) в каталогах `0700`; отказ следовать symlinks при чтении/записи.

### 2.3. Изоляция Subscription Listener (`127.0.0.1:8091`)
- На этом порту зарегистрированы **только** `GET`/`HEAD /<prefix>/<sub_token>` (где `<prefix>` задаётся настройкой `sub_prefix`) и `GET`/`HEAD /healthz`.
- `sub_token` — криптостойкий 128-битный URL-safe идентификатор (отдельный от VLESS UUID, можно перевыпускать независимо).
- Задействован per-IP rate-limiting (с учётом `trust_proxy_client` только от loopback), запрещены любые мутации и доступ к админским данным; утечка стека/ошибок отключена.

---

## 3. Схема SQLite (WAL)

Вся персистентность живёт в одном файле `waygate.db` (`PRAGMA journal_mode=WAL; PRAGMA foreign_keys=ON; PRAGMA busy_timeout=5000; PRAGMA synchronous=NORMAL;`) с разделением на single-writer RW-пул и read-only WAL-пул (`mode=ro`, `PRAGMA query_only=ON`). Схема включает **21 таблицу** (управляемая через миграции `0001`–`0007`):

- `schema_migrations(version INTEGER PRIMARY KEY, applied_at TEXT NOT NULL)`
- `admins(id, username UNIQUE, password_hash, totp_secret_enc, totp_enabled CHECK(0|1), totp_last_step DEFAULT -1, recovery_hashes_json, created_at, updated_at)`
- `sessions(id, admin_id FK->admins ON DELETE CASCADE, token_hash UNIQUE, csrf_token, expires_at, last_seen_at, created_at, user_agent)` + индексы `idx_sessions_admin_id`, `idx_sessions_expires_at`
- `nodes(id, name UNIQUE, role DEFAULT 'node' CHECK('node'|'exit'|'relay'), agent_addr, public_ipv4, public_ipv6, public_domain, publish_ipv6 CHECK(0|1), wg_ip, reality_mode CHECK('self_steal'|'external'), reality_sni, reality_dest, cover_tls_port CHECK(0..65535), exit_sni_mux CHECK(0|1), direct_port CHECK(0..65535), transit_port CHECK(0..65535), relay_slot_ports_json, client_transport CHECK('xhttp'|'vision'), target_exit_node_id FK->nodes ON DELETE SET NULL, reality_private_key_enc, reality_public_key, reality_short_id, host_label_base, enabled CHECK(0|1), last_seen_at, last_xray_version, last_config_hash, last_error, created_at, updated_at)` + индекс `idx_nodes_role_enabled`
- `users(id, username UNIQUE, display_name, telegram_id, status CHECK('active'|'disabled'), note, created_at, updated_at)` + индекс `idx_users_status`
- `subscriptions(id, user_id FK->users ON DELETE CASCADE, name, xray_email UNIQUE, vless_uuid UNIQUE, sub_token UNIQUE, status CHECK('active'|'disabled'|'expired'|'limited'), traffic_limit_bytes CHECK(>=0), traffic_used_bytes CHECK(>=0), traffic_reset_strategy CHECK('none'|'day'|'week'|'month'), last_reset_at, expire_at, assigned_slot CHECK(>=0), allow_direct CHECK(0|1), note, created_at, updated_at, UNIQUE(user_id, name))` + индексы `idx_subscriptions_user_id`, `idx_subscriptions_status`, `idx_subscriptions_assigned_slot`
- `app_settings(key PRIMARY KEY, value_json, secret_enc, updated_at)` — runtime-переопределения настроек (`subscription-page` и др.)
- `external_gateways(id, name UNIQUE, protocol CHECK('vless'|'vmess'|'trojan'|'shadowsocks'|'socks'|'http'|'wireguard'), config_enc, summary_json, last_probe_ok CHECK(NULL|0|1), last_probe_rtt_ms, last_probe_egress_ip, last_probe_at, last_probe_error, created_at, updated_at)`
- `chains(id, name UNIQUE, label, entry_port CHECK(0..65535), egress_mode CHECK('direct'|'gateway'|'blackhole'), gateway_id FK->external_gateways ON DELETE RESTRICT, enabled CHECK(0|1), legacy_slot NULL, created_at, updated_at)` + индексы `idx_chains_enabled`, `idx_chains_legacy_slot`
- `chain_hops(id, chain_id FK->chains ON DELETE CASCADE, hop_order CHECK(0..3), node_id FK->nodes ON DELETE RESTRICT, transit_family CHECK('ipv4'|'ipv6'|'wg0'), transit_uuid, UNIQUE(chain_id, hop_order), UNIQUE(chain_id, node_id))` + индекс `idx_chain_hops_node_id`
- `subscription_chains(subscription_id FK->subscriptions ON DELETE CASCADE, chain_id FK->chains ON DELETE CASCADE, client_uuid, created_at, PRIMARY KEY(subscription_id, chain_id))` + индекс `idx_subscription_chains_chain_id`
- `egress_slots(slot INTEGER PRIMARY KEY, mode CHECK('direct'|'upstream'|'blackhole'), active_upstream_id FK->upstreams ON DELETE SET NULL, transit_uuid UNIQUE, label, updated_at)` *(legacy Phase 1 compat)*
- `upstreams(id, slot, name, protocol CHECK('vless'|'vmess'|'trojan'|'shadowsocks'|'socks'|'http'|'wireguard'), config_enc, summary_json, last_probe_ok, last_probe_rtt_ms, last_probe_egress_ip, last_probe_at, last_probe_error, created_at)` + индекс `idx_upstreams_slot` *(legacy Phase 1 compat)*
- `upstream_history(id, slot, upstream_id FK->upstreams ON DELETE SET NULL, mode CHECK('direct'|'upstream'|'blackhole'), applied_by, applied_at)` + индекс `idx_upstream_history_slot_applied` *(legacy Phase 1 compat)*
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
| `GET /agent/v1/health` | Версия агента, версия `xray`, `xray_running`, `config_hash`, аптайм, роль, `cert_expiry_days`, список активных inbound-тегов |
| `GET /agent/v1/metrics` | Снимок `/proc` (CPU %, RAM, Net Rx/Tx counters & rates, Disk, LoadAvg) + Xray user traffic delta (`StatsService`, с `reset=true`) |
| `PUT /agent/v1/xray/config` | Передача полного Xray JSON + `expected_hash`. Агент запускает `xray run -test`, атомарно применяет, проверяет живость Xray и при сбое откатывается к `xray-last-good.json` (`last-good.json`, если `xray_last_good_path` не задан) |
| `POST /agent/v1/xray/users/sync` | Live-дифф пользователей по inbound-тегам через Xray gRPC `HandlerService` (`AddUser` / `RemoveUser`) — без перезапуска Xray и обрыва соединений |
| `POST /agent/v1/probe/upstream` | Запуск изолированной пробы кандидата outbound-конфига через временный Xray-процесс (таймаут ≤ 10с) → `{ok, rtt_ms, egress_ip, error}` |
| `POST /agent/v1/probe/transit` | Проверка доступности следующего транзитного хопа (`{target_ip, port, sni, timeout_sec}`) → `{ok, rtt_ms, error}` |
| `POST /agent/v1/xray/restart` | Принудительный контролируемый перезапуск `xray` (используется при восстановлении или ручной диагностике) |

---

## 5. Генерация Xray-конфигов (`internal/xray`)

Архитектура графовой компиляции универсальных узлов и цепочек описана в [`docs/CHAINS_ARCHITECTURE.md`](CHAINS_ARCHITECTURE.md); сохраняется полная совместимость с сетевой моделью `vpn-stack`:

- **Клиентский и межузловой транспорт (`client_transport`):**
  - `xhttp` (по умолчанию): `VLESS + XHTTP (mode: stream-one, path: /xhttp, xPaddingBytes: 100-1000) + REALITY`.
  - `vision`: `VLESS + TCP + xtls-rprx-vision + REALITY`.
  - Межузловой транзит между хопами всегда использует `VLESS + XHTTP + REALITY` поверх `transit_family` (`ipv4`, `ipv6`, `wg0`).
- **Многозвенные цепочки (`1..4` хопа, `internal/xray/chains.go`) и legacy `relay -> exit` транзит:**
  - На каждом транзитном/egress-хопе (`hop_order > 0`) предыдущий хоп аутентифицируется по уникальному `transit_uuid` (теги `transit-c<chainID>-h<hop_order>` / `egress-<slot>`), а не по пользовательским UUID; учёт трафика ведётся строго на входном хопе (`hop_order = 0`, email `<xray_email>#c<chainID>`) без двойного подсчёта.
  - Кластерный синхронизатор применяет конфиги в обратном топологическом порядке (downstream-хопы до upstream-хопов).
  - Fail-closed маршрутизация без зависимости от `geoip.dat`: явная блокировка локальных доменов (`blockedPrivateDomains`) и приватных/резервных IPv4/IPv6 CIDR (`blockedPrivateCIDRs`) → `block`, `bittorrent -> block`, далее правила цепочек/слотов (`direct` / `gateway` / `blackhole`) и catch-all `tcp,udp -> block`.
- **Единый порт `443` и адрес публикации:**
  - Вход на `entry_port = 0` публикует клиентский порт `443` (при `exit_sni_mux: true` — `127.0.0.1:8443` / `::1:8443` с `sockopt.acceptProxyProtocol: true`; иначе напрямую `443`); `entry_port > 0` открывает выделенный клиентский порт.
  - Адрес в подписке учитывает `public_domain` (приоритетно при наличии), `public_ipv4`, а `public_ipv6` публикуется только при `publish_ipv6 = 1` (что позволяет использовать IPv6 исключительно для межузлового транзита). `wg_ip` используется только для `wg0`-транзита.
- **SNI-режимы per-host:**
  - `self_steal` (по умолчанию): `dest = 127.0.0.1:<cover_tls_port>`.
  - `external` (опционально): `dest = <reality_dest>` (строгая валидация: запрещены loopback, RFC 1918, ULA, CGNAT, NAT64 `64:ff9b::/96`, собственные IP кластера).
- **Имена клиентских хостов в подписке:** задаются меткой цепочки `chains.label`, `host_label_base` узла либо legacy-именами (`Relay`, `Exit` по умолчанию с нумерацией при > 1). Неактивные (`blackhole`) цепочки и слоты никогда не публикуются.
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

## 7. Мониторинг, алерты, Upstreams/Шлюзы и IP/Провайдеры

- **Мониторинг (`internal/metrics`):** опрос всех `waygate-agent` каждые 15–30с, сохранение `metric_samples` в SQLite, агрегированные временные ряды для графиков UI (`1h`, `6h`, `24h`, `7d`).
- **Алерты и Telegram (`internal/notify`):** оценка правил по `cpu_pct`, `mem_used_pct`, `net_rx_bps`, `net_tx_bps`, `disk_used_pct`, `load1`, `node_down`, `xray_down`, `transit_down`, `ip_unhealthy` и `cert_expiry_days` → дедупликация с `duration_sec` и `muted_until` → уведомление в Telegram + read-only команды `/start`, `/help`, `/status`, `/nodes`, `/alerts`.
- **Внешние шлюзы (`external_gateways`) и legacy `exit`-upstreams (`internal/upstream`):** поддержка URI (`vless://`, `vmess://`, `trojan://`, `ss://`, `socks5://`, `http://`) и WireGuard-конфига; обязательная валидация (запрет loopback/private/вложенных цепочек) → live-проба на агенте → привязка к цепочкам (`egress_mode = gateway`) либо атомарная активация legacy-слота с историей отката.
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
- ставит `waygated` на `cp`/`exit` и `waygate-agent` + нативный `xray` на управляемые узлы (`node` / `exit` / `relay`) с проверкой SHA-256;
- использует уже существующие роли `base`, `overlay` (`wg0`), `cover_site`, `cp_proxy` (проксирует на `127.0.0.1:8091`), `sni_mux` (`:443`) и `verify`.
