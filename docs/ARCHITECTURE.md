# Архитектура `waygate`

Документ фиксирует целевую архитектуру, контракты протоколов, схему хранения данных и модель безопасности `waygated` (Control Plane), `waygate-agent` (Node Agent) и встроенного Web UI (`web/`).

---

## 1. Общая топология и бинарники

Монорепозиторий собирает **два статических Linux-бинарника** (`CGO_ENABLED=0`, `amd64` и `arm64`):

1. **`waygated`** (Control Plane, работает на `exit` или выделенном `cp`-хосте; цель по RAM: 25–45 МБ):
   - встроенная БД **SQLite WAL** (`modernc.org/sqlite`, без CGO) + версионированные SQL-миграции;
   - два физически разделённых HTTP-сервера:
     - **Admin/UI HTTP (`admin_listen`, по умолчанию `127.0.0.1:8090`):** REST API `/api/v1/*` + встроенный TypeScript SPA (`web/dist` через `go:embed`);
     - **Subscription HTTP (`sub_listen`, по умолчанию `127.0.0.1:8091`):** строго read-only выдача подписок по секретному префиксу (проксируется через `cp_proxy` / `sni_mux :443`);
   - mTLS-клиент к `waygate-agent` по WireGuard `wg0` / loopback;
   - генератор Xray-конфигов (`relay`, `exit`, `transit`, `sni_mux`, `self_steal` и `external` SNI);
   - планировщик опроса системных метрик и трафика + движок алертов → Telegram-бот;
   - менеджер `exit`-upstreams (парсер URI, проба через `exit`-агент, атомарное переключение и откат);
   - менеджер IP и провайдеров (мониторинг здоровья IPv4/IPv6 + универсальная замена + адаптеры провайдеров).

2. **`waygate-agent`** (Node Agent, работает на каждом `relay` и `exit`; цель по RAM: 10–15 МБ):
   - mTLS HTTP/JSON-сервер строго на `wg0` / `127.0.0.1` (по умолчанию порт `9223`);
   - управление нативным процессом `xray`:
     - запись конфига во временный `0600`-файл → валидация `xray run -test -c <tmp>` → атомарная замена + reload/restart → health-проверка → автоматический откат на `last-good.json` при сбое;
     - live-управление пользователями (добавление/удаление без рестарта Xray и обрыва активных соединений) и чтение счётчиков трафика через локальный **Xray gRPC API** (`127.0.0.1:10085`, `HandlerService` + `StatsService`);
   - сбор системных метрик хоста напрямую из `/proc` и `/sys` (CPU %, RAM total/used/avail, Network Rx/Tx bytes & rates, Disk usage, LoadAvg, Uptime);
   - выполнение on-demand пробы внешнего upstream-outbound (временный изолированный `xray` процесс на локальном SOCKS-порту → HTTP probe URL → замер RTT и выходного IP, без мутации боевого конфига).

```text
                        Internet
                           │
        ┌──────────────────┴──────────────────┐
        ▼                                     ▼
  [relay:443]                            [exit:443] (sni_mux)
  Xray VLESS+XHTTP+REALITY               ├─ SNI=sub.example.com ──► cp_proxy ──► waygated sub (127.0.0.1:8091)
  (fallback -> cover_site)               ├─ SNI=exit.example.com ─► Xray direct (127.0.0.1:8443, acceptProxyProtocol)
        │                                └─ unknown/empty SNI ────► reject (ssl_reject_handshake)
        │ VLESS+XHTTP+REALITY (direct)
        └──────────────────────────────► [exit:8444] (transit, ACL=relay IP only)
                                              ├─ egress-0 (freedom)
                                              └─ egress-1..N (external proxy/VPN upstreams)

  WireGuard wg0 (management plane only):
  waygated ◄── mTLS (:9223) ──► waygate-agent (exit & relay) ◄── gRPC (127.0.0.1:10085) ──► xray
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
- `waygated pki init` генерирует внутренний ECDSA P-256 CA (`0600`), серверный клиентский сертификат для `waygated` и per-node сертификаты для каждого `waygate-agent` (SAN: IP на `wg0` / `127.0.0.1` + DNS-имя узла).
- Агент принимает соединения строго с `tls.RequireAndVerifyClientCert`, проверяет CN/SAN клиента (`waygated`) и TLS 1.3 only.
- Конфиги и секретные ключи хранятся с правами `0600` в каталогах `0700`; отказ следовать symlinks при чтении/записи.

### 2.3. Изоляция Subscription Listener (`127.0.0.1:8091`)
- На этом порту зарегистрированы **только** `GET /<prefix>/<sub_token>` и `GET /healthz`.
- `sub_token` — криптостойкий 128-битный URL-safe идентификатор (отдельный от VLESS UUID, можно перевыпускать независимо).
- Запрещены любые мутации и доступ к админским данным; утечка стека/ошибок отключена.

---

## 3. Схема SQLite (WAL)

Вся персистентность живёт в одном файле `waygate.db` (`PRAGMA journal_mode=WAL; PRAGMA foreign_keys=ON; PRAGMA busy_timeout=5000;`):

- `schema_migrations(version INTEGER PRIMARY KEY, applied_at TEXT NOT NULL)`
- `admins(id, username UNIQUE, password_hash, totp_secret_enc, totp_enabled, recovery_hashes_json, created_at, updated_at)`
- `sessions(id, admin_id FK, token_hash UNIQUE, csrf_token, expires_at, last_seen_at, created_at)`
- `nodes(id, name UNIQUE, role CHECK('exit'|'relay'), agent_addr, public_ipv4, public_ipv6, reality_mode CHECK('self_steal'|'external'), reality_sni, reality_dest, cover_tls_port, exit_sni_mux, direct_port, transit_port, relay_slot_ports_json, reality_private_key_enc, reality_public_key, reality_short_id, host_label_base, enabled, last_seen_at, last_xray_version, last_config_hash, last_error, created_at, updated_at)`
- `users(id, username UNIQUE, vless_uuid UNIQUE, sub_token UNIQUE, status CHECK('active'|'disabled'|'expired'|'limited'), traffic_limit_bytes, traffic_used_bytes, traffic_reset_strategy CHECK('none'|'day'|'week'|'month'), last_reset_at, expire_at, assigned_slot INTEGER DEFAULT 0, allow_direct INTEGER DEFAULT 1, note, created_at, updated_at)`
- `egress_slots(slot INTEGER PRIMARY KEY, mode CHECK('direct'|'upstream'|'blackhole'), active_upstream_id FK NULL, transit_uuid UNIQUE, label, updated_at)`
- `upstreams(id, slot INTEGER, name, protocol CHECK('vless'|'vmess'|'trojan'|'shadowsocks'|'socks'|'http'|'wireguard'), config_enc, summary_json, last_probe_ok, last_probe_rtt_ms, last_probe_egress_ip, last_probe_at, last_probe_error, created_at)`
- `upstream_history(id, slot INTEGER, upstream_id FK NULL, mode, applied_by, applied_at)` — журнал версий для отката в 1 клик.
- `metric_samples(id, node_id FK, ts INTEGER, cpu_pct REAL, mem_used_bytes INTEGER, mem_total_bytes INTEGER, net_rx_bps INTEGER, net_tx_bps INTEGER, disk_used_pct REAL, load1 REAL, xray_up INTEGER, active_users INTEGER)` + индекс `(node_id, ts)` и retention-политика (по умолчанию 14 дней raw + чистка по расписанию).
- `alert_rules(id, name UNIQUE, metric, operator, threshold REAL, duration_sec INTEGER, severity, enabled INTEGER, muted_until TEXT NULL)`
- `alert_events(id, rule_id FK, node_id FK NULL, state CHECK('firing'|'resolved'), value REAL, message, fired_at, resolved_at)`
- `ip_checks(id, node_id FK, ip, family CHECK('ipv4'|'ipv6'), port INTEGER, ok INTEGER, rtt_ms INTEGER, detail, checked_at)`
- `providers(id, name UNIQUE, kind CHECK('manual'|'hetzner'|'sprintbox'|'cloudflare'), config_enc, created_at, updated_at)`
- `ip_rotations(id, node_id FK, provider_id FK NULL, state, old_ipv4, new_ipv4, old_ipv6, new_ipv6, plan_json, rollback_json, error, created_at, updated_at)`
- `audit_log(id, actor, action, target_kind, target_id, meta_json, created_at)`

**Шифрование чувствительных столбцов в БД (`*_enc`):** XChaCha20-Poly1305 / AES-256-GCM с 32-байтным ключом из файла `master.key` (`0600`) вне БД.

---

## 4. Контракт `waygated <-> waygate-agent` (`internal/proto`)

Все запросы идут по mTLS HTTPS (`/agent/v1/...`), JSON с `DisallowUnknownFields`, строгими таймаутами и без утечек секретов в ошибках:

| Endpoint | Назначение |
| --- | --- |
| `GET /agent/v1/health` | Версия агента, версия `xray`, `xray_running`, `config_hash`, аптайм, список активных inbound-тегов |
| `GET /agent/v1/metrics` | Снимок `/proc` (CPU %, RAM, Net Rx/Tx counters & rates, Disk, LoadAvg) + Xray user traffic delta (`StatsService`, с `reset=true`) |
| `PUT /agent/v1/xray/config` | Передача полного Xray JSON + `expected_hash`. Агент запускает `xray run -test`, атомарно применяет, проверяет живость Xray и при сбое откатывается к `last-good.json` |
| `POST /agent/v1/xray/users/sync` | Live-дифф пользователей по inbound-тегам через Xray gRPC `HandlerService` (`AddUser` / `RemoveUser`) — без перезапуска Xray и обрыва соединений |
| `POST /agent/v1/probe/upstream` | Запуск изолированной пробы кандидата outbound-конфига через временный Xray-процесс (таймаут ≤ 10с) → `{ok, rtt_ms, egress_ip, error}` |
| `POST /agent/v1/xray/restart` | Принудительный контролируемый перезапуск `xray` (используется при восстановлении или ручной диагностике) |

---

## 5. Генерация Xray-конфигов (`internal/xray`)

Полная обратная совместимость с сетевой моделью `vpn-stack`:

- **Протокол:** `VLESS + XHTTP (mode: stream-one, path: /xhttp, xPaddingBytes: 100-1000) + REALITY`.
- **Нативный `relay -> exit` транзит (без костылей Remnawave):**
  - На `exit` inbound'ы `transit-v4` (`0.0.0.0:8444`) и `transit-v6` (`[::]:8444`, `v6only: true`) содержат ровно статические `egress-<slot>` клиенты (`id = slot.transit_uuid`, `email = "egress-<slot>"`). Никто их не стирает!
  - Маршрутизация на `exit` fail-closed: `geoip:private -> block`, `bittorrent -> block`, `direct-v4/v6 -> egress-0`, `user: ["egress-<slot>"] -> egress-<slot>` (или `block` для неактивного слота), catch-all `tcp,udp -> block`.
- **Единый порт `443` для всех клиентских VLESS:**
  - `relay`: `slot-0-v4` / `slot-0-v6` на `443` (дополнительные активные слоты `1..N` на выделенных портах).
  - `exit` при `exit_sni_mux: true`: `direct-v4` на `127.0.0.1:8443` и `direct-v6` на `::1:8443` с `sockopt.acceptProxyProtocol: true` (публичный порт в подписке — **`443`**).
  - `exit` при `exit_sni_mux: false` (dedicated CP): `direct-v4` / `direct-v6` прямо на `443`.
- **SNI-режимы per-host:**
  - `self_steal` (по умолчанию): `dest = 127.0.0.1:<cover_tls_port>`.
  - `external` (опционально): `dest = <reality_dest>` (строгая валидация: запрещены loopback, RFC 1918, ULA, CGNAT, NAT64 `64:ff9b::/96`, собственные IP кластера).
- **Имена клиентских хостов в подписке:** конфигурируемые per-role базовые имена (`Relay`, `Exit` по умолчанию). Если активных хостов одного типа 1 → `"Relay"` / `"Exit"`; если > 1 → `"Relay 1"`, `"Relay 2"`, ... / `"Exit 1"`, `"Exit 2"`, ... Неактивные (`blackhole`) слоты никогда не публикуются.
- **Xray gRPC API:** встроенный loopback inbound `api` (`127.0.0.1:10085`, `dokodemo-door`) + `stats` + `policy` для live-синхронизации юзеров и учёта трафика.

---

## 6. Мультиформатные подписки (`internal/sub`)

Единая ссылка `https://<sub_domain>/<prefix>/<sub_token>`:
- Заголовки ответа: `Subscription-Userinfo: upload=...; download=...; total=...; expire=...`, `Profile-Title: base64:...`, `Profile-Update-Interval: 12`, `Cache-Control: no-store`.
- Выбор формата (явный `?format=vless|singbox|clash|html` приоритетнее автоопределения по `User-Agent` / `Accept`):
  1. **`vless` (по умолчанию для VPN-клиентов):** `base64` списка `vless://...` URI — работает в Happ, v2rayNG, v2rayN, Hiddify, Streisand, Shadowrocket, V2Box, FoxRay, Karing, Nekobox.
  2. **`singbox`:** валидный JSON-конфиг `sing-box` (VLESS + REALITY + XHTTP/HTTP outbound'ы, selector + urltest).
  3. **`clash`:** валидный YAML-конфиг Clash / Mihomo (`proxies`, `proxy-groups`, `rules`).
  4. **`html` (при `Accept: text/html` из браузера):** самодостаточная лёгкая HTML-страница (без внешних CDN/трекеров!) с отображением статуса/трафика/срока действия, встроенным SVG QR-кодом, кнопкой копирования ссылки и deep-link кнопками для популярных клиентов.

---

## 7. Мониторинг, алерты, Upstreams и IP/Провайдеры

- **Мониторинг (`internal/metrics`):** опрос всех `waygate-agent` каждые 15–30с, сохранение `metric_samples` в SQLite, агрегированные временные ряды для графиков UI (`1h`, `6h`, `24h`, `7d`).
- **Алерты и Telegram (`internal/notify`):** оценка правил по CPU %, RAM %, загрузке сети, диску, падению агента/Xray, сбою транзита и деградации IP → дедупликация с `grace` / `for` → уведомление в Telegram + read-only команды `/status`, `/nodes`, `/alerts`, `/help`.
- **Exit-upstreams (`internal/upstream`):** поддержка URI (`vless://`, `vmess://`, `trojan://`, `ss://`, `socks5://`, `http://`) и WireGuard-конфига; обязательная валидация (запрет loopback/private/цепочек) → live-проба на `exit`-агенте → атомарная активация слота + история для отката в 1 клик.
- **IP и провайдеры (`internal/ipmgmt`):**
  - периодическая проверка доступности входных и выходных IP (TCP/TLS/REALITY handshake);
  - единый интерфейс `Provider`:
    - `manual` (универсальный: оператор задаёт новый IP любого хостера, `waygated` прогоняет pre-check gate, обновляет DNS при наличии Cloudflare, регенерирует конфиги и хранит rollback-план);
    - `hetzner` (Hetzner Cloud API);
    - `cloudflare` (DNS A/AAAA записи);
    - `sprintbox` (выделенный адаптер под `cp.sprintbox.ru` — подключается по официальной спецификации из ЛК).

---

## 8. Интеграция с `vpn-stack`

`waygate` публикует артефакты релиза (`make build-linux`):
- `dist/waygated-linux-amd64` (и `arm64`)
- `dist/waygate-agent-linux-amd64` (и `arm64`)
- `dist/SHA256SUMS`

В `prorok210/vpn-stack` добавляется **дополнительная независимая Ansible-роль** (без удаления или поломки ролей Remnawave):
- ставит `waygated` на `cp`/`exit` и `waygate-agent` + нативный `xray` на `exit`/`relay` с проверкой SHA-256;
- использует уже существующие роли `base`, `overlay` (`wg0`), `cover_site`, `cp_proxy` (проксирует на `127.0.0.1:8091`), `sni_mux` (`:443`) и `verify`.
