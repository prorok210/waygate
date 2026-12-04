# Waygate Backend (`cmd/`, `internal/`) — Инструкции для агентов

Дополнение к корневому [`AGENTS.md`](../AGENTS.md) для всех задач в Go-бэкенде (`cmd/` и `internal/`).

## Project Overview

Бэкенд Waygate реализует:

- **`waygated`** — control plane с разделёнными Admin/UI и Subscription HTTP-слушателями, SQLite (WAL) хранилищем, mTLS-клиентом к агентам, генератором конфигураций Xray/HAProxy, сборщиком метрик, движком алертов, Telegram-ботом и менеджером ротации IP / провайдеров.
- **`waygate-agent`** — node-агент с mTLS HTTP/JSON API, управлением жизненным циклом Xray (включая gRPC API) и HAProxy, сбором системных метрик из `/proc`/`/sys` и изолированными пробами маршрутов.
- **`waygate-provider-example`** — эталонная реализация внешнего VM/DNS провайдер-плагина по протоколу JSON-over-stdio.

**Технологии:** Go 1.27 (`CGO_ENABLED=0`), `modernc.org/sqlite` (WAL), gRPC/Protobuf, `golang.org/x/crypto` (Argon2id), OpenAPI 3.0.3 (`kin-openapi` только в тестах), `testify` + `mockery` (только в тестах), `golangci-lint`.

## Architecture

- `cmd/waygated/` — CLI-команды (`serve`, `pki`, `reality`, `admin`, `backup`, `version`), composition root (`app.go`), адаптеры сервисов (`adapters*.go`), SSE и интеграция с Telegram.
- `cmd/waygate-agent/` — CLI и запуск node-агента (`serve`, `version`).
- `cmd/waygate-provider-example/` — пример внешнего провайдер-плагина.
- `internal/server/` — Admin/UI HTTP API (`/api/v1/*`), middleware, интерфейсы сервисов (`interfaces.go`), слушатели.
- `internal/sub/` — изолированный read-only Subscription HTTP listener, генерация подписок и per-IP rate limiting.
- `internal/auth/` — Argon2id, управление сессиями, CSRF, TOTP 2FA, rate-limiting авторизации.
- `internal/store/` — SQLite WAL (отдельные RW и RO пулы), версионированные SQL-миграции, CRUD-репозитории.
- `internal/crypto/` — AES-256-GCM шифрование чувствительных полей (`*_enc`) с `master.key`.
- `internal/pki/` — внутренний ECDSA P-256 CA, выпуск/ротация/статус mTLS-сертификатов.
- `internal/config/` — загрузка и строгая валидация конфигураций (JSON + переменные `WAYGATE_*`; приоритет CLI-флагов применяется в `cmd/`).
- `internal/agent/` — HTTP-сервер агента, динамический контроллер ядер `CoreController` (`CoreManager`: `none` в agent-first режиме, `xray`, `haproxy`) с fail-closed применением конфигов, Xray gRPC-клиент (`HandlerService`/`StatsService`) для live-синка пользователей и сбора трафика, сетевые гарды (SSRF/DNS-rebinding), сбор системных метрик и пробы.
- `internal/core/` — реестр драйверов ядер control plane (`CoreDriver`: `xray`, `haproxy`) и графовая компиляция конфигов для `waygated`.
- `internal/xray/` — генерация и валидация Xray-конфигов, графовый компилятор цепочек, REALITY keygen и сборка параметров для подписок.
- `internal/sync/` — mTLS-клиент control plane к `waygate-agent` и реконсиляция состояния узлов.
- `internal/upstream/` — парсинг URI/WireGuard и сборка outbound для внешних шлюзов (`external_gateways`).
- `internal/ipmgmt/` — мониторинг здоровья IP, ротация, встроенные адаптеры и загрузчик внешних stdio-плагинов.
- `internal/metrics/` — планировщик опроса метрик, retention, движок правил алертов.
- `internal/notify/` — уведомления и команды Telegram с защитой от SSRF.
- `internal/proto/` — общие DTO/контракты обмена между `waygated` и `waygate-agent`.
- `internal/version/` — метаданные сборки (`Version`, `Commit`, `BuildDate`).

## Development

- `make build` — сборка локальных `bin/waygated` и `bin/waygate-agent`.
- `make build-linux` — статическая Linux-сборка (`CGO_ENABLED=0`, `GOARCH=amd64|arm64`) в `dist/`.
- `make generate` — перегенерация моков через `mockery` (конфиг `.mockery.yaml`).
- `make generate-check` — проверка отсутствия незакоммиченного дрейфа в `internal/**/mock_*_test.go`.
- `make lint` — запуск `golangci-lint` (конфиг `.golangci.yml`).
- `make test` — проверка `gofmt`, `go vet ./...` и `go test -race ./...`.
- При изменении HTTP-маршрутов или схем обнови `docs/openapi.yaml` и `docs/API_CONTRACT.md`, затем перегенерируй фронтенд-типы (`npm --prefix web run api:generate`).

## Code Conventions

- **Форматирование и импорты:** `gofmt` и `goimports` с локальным префиксом `github.com/prorok210/waygate`.
- **Пороги `golangci-lint` (`.golangci.yml`):**
  - `cyclop`: макс. цикломатическая сложность функции — `15`.
  - `gocognit`: когнитивная сложность — `< 25`.
  - `funlen`: макс. `80` строк и `55` statements (без комментариев).
  - Включены `errcheck` (включая type assertions), `errorlint`, `bodyclose`, `nilerr`, `noctx`, `gosec`, `govet`, `revive`, `staticcheck`, `gocritic`, `unconvert`, `unparam`, `misspell`, `testifylint`.
- **Ошибки:** оборачивай ошибки с `%w`, проверяй через `errors.Is`/`errors.As`, не логируй и не возвращай одну и ту же ошибку дважды; в HTTP-ответах не раскрывай внутренние пути, стек или детали БД.
- **Контексты и ресурсы:** прокидывай `context.Context` во все I/O, HTTP и SQL-вызовы (`noctx`), всегда закрывай `resp.Body` (`bodyclose`) и явно задавай таймауты.
- **Моки:** интерфейсы из `.mockery.yaml` мокируются только генератором `make generate`; сгенерированные файлы `mock_*_test.go` не редактируй вручную.
- **Именование и стиль:** избегай `init()`, глобального изменяемого состояния и пакетов `utils`/`helpers`; держи интерфейсы компактными на стороне потребителя.

## Engineering Rules

- **Гигиена зависимостей бинарников:** в граф зависимостей `cmd/waygated` и `cmd/waygate-agent` строго запрещено попадание dev/test-зависимостей (`testify`, `objx`, `kin-openapi`, `gorilla/mux`, `jsonschema`, `mockery`, `golangci`).
- **SQLite WAL:** сохраняй разделение на single-writer RW-пул и read-only WAL-пул (`query_only=ON`), `foreign_keys=ON`; любые изменения схемы оформляй новой версионированной SQL-миграцией, не переписывая уже применённые миграции.
- **Шифрование и секреты:** все секреты в БД хранятся в столбцах `*_enc` (AES-256-GCM); пароли администраторов — только Argon2id; токены сессий — только в виде SHA-256 хеша.
- **Сетевая безопасность:**
  - mTLS между `waygated` и `waygate-agent` — строго TLS 1.3 с `RequireAndVerifyClientCert`, проверкой CN/SAN и поддержкой горячей перезагрузки по `SIGHUP`.
  - `admin_listen`, `sub_listen` и `listen_addr` (`waygate-agent`) по умолчанию биндятся на loopback (`127.0.0.1`) и никогда не открываются публично по умолчанию; `xray_grpc_addr` — строго loopback.
  - Все исходящие HTTP-запросы к внешним провайдерам, Telegram и probe URL обязаны проходить защиту от SSRF и DNS-rebinding.
- **Fail-closed применение конфигов:** сначала запись во временный файл с правами `0600`/`0640` (с отказом от symlinks), затем dry-run валидация (`xray run -test` / `haproxy -c -f`), затем атомарная подмена и проверка готовности; при ошибке — немедленный откат на `last-good`.
- **Внешние плагины провайдеров:** секреты передаются плагину только через `stdin` (никогда в аргументах CLI или env); перед запуском обязательна проверка отсутствия symlinks и world-writable прав.

## Testing

- Все тесты обязаны проходить с детектором гонок (`make test` → `go test -race ./...`) без доступа к реальной сети.
- Для HTTP-эндпоинтов проверяй соответствие контракту `docs/openapi.yaml` (валидация запросов и ответов), авторизацию, CSRF, rate-limiting и граничные коды ошибок.
- Для критичных путей (авторизация, mTLS, миграции БД, fail-closed откат конфигов, цепочки, ротация IP, SSRF-гарды) пиши тесты на реальные сценарии отказа и краевые случаи.
- Перед открытием PR прогоняй:
  - `make generate-check`
  - `make lint`
  - `make test`
  - проверку графа зависимостей production-бинарников (`go list -deps ./cmd/waygated ./cmd/waygate-agent`) при изменении `go.mod` или импортов.

## Workflow

Следуй общему процессу из корневого [`AGENTS.md`](../AGENTS.md#workflow) (обязательный worktree, PR по шаблону, до 3 волн независимого ревью до 0 замечаний).

Чеклист бэкенд-изменений перед PR:
1. При изменении API обновлены `docs/openapi.yaml`, `docs/API_CONTRACT.md` и сгенерированные типы в `web/src/api/schema.generated.ts`.
2. При изменении мокируемых интерфейсов выполнен `make generate` и зелёный `make generate-check`.
3. Пройдены `make lint`, `make test` и `make gitleaks` (или целиком `make check`).

## Skills

При работе с Go-кодом используй следующие скилы:

- `golang-code-style` — стиль Go-кода, длина строк, структура control flow и уместность комментариев.
- `golang-naming` — идиоматичное именование пакетов, конструкторов, интерфейсов, констант/enum, ошибок, булевых полей и тестов.
- `golang-design-patterns` — конструкторы, functional options, отказ от `init()` и глобального состояния, graceful shutdown, таймауты и ретраи.
- `golang-error-handling` — создание, оборачивание (`%w`), инспекция (`errors.Is`/`As`), sentinel/custom ошибки и структурированное логирование.
- Общие скилы из корневого `AGENTS.md`: `codebase-design`, `domain-modeling`, `tdd`, `diagnosing-bugs`, `code-review`, `pr`.
