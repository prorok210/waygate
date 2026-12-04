# Правила для автоматизированных помощников (`prorok210/waygate`)

## Назначение и границы проекта

- `waygate` — монорепозиторий лёгкого control plane (`waygated`), Xray node-агента (`waygate-agent`) и встроенного TypeScript Web UI (`web/` через `go:embed`).
- В рантайме на серверах **нет Node.js, Docker, PostgreSQL или Redis** — только статические Go-бинарники (`CGO_ENABLED=0`), SQLite (WAL) и нативный `xray`.
- Инфраструктурный деплой (Ansible-роли `base`, `overlay`, `cover_site`, `cp_proxy`, `sni_mux` и дополнительная роль `waygate`) живёт в отдельном репозитории `prorok210/vpn-stack`.
- Статические проверки и unit-тесты не доказывают runtime-готовность на живых Linux-хостах. Всегда явно отделяйте проверенное локально от того, что требует проверки на одноразовом стенде.
- Не добавляйте фиктивные тесты, заглушки или пустые пакеты ради видимости готовности. Никогда не ослабляйте и не удаляйте существующие test assertions ради прохождения тестов.

## Реальные команды репозитория

- `make help` — список доступных команд.
- `make web-install` — установка npm-зависимостей `web/` (`npm ci`).
- `make web-build` — сборка production TypeScript SPA в `web/dist` (при отсутствии `web/node_modules` предварительно запускает `npm --prefix web ci`).
- `make web-check` — при отсутствии `web/node_modules` запускает `npm --prefix web ci`, затем последовательно выполняет `lint`, `format:check`, `tokens:check`, `api:check`, `typecheck` (включая `e2e/tsconfig.json`), `test` (Vitest) и `build` (собирает `web/dist` для `go:embed`).
- `make web-e2e` — Playwright Chromium UI/UX E2E-тесты против собранного `bin/waygated` (зависит от `build`).
- `make lint` — `golangci-lint run ./...` (через `tools/go.mod`) и дополнительно `golangci-lint run --build-tags embedweb ./...` при наличии `web/dist/index.html`.
- `make test` — `gofmt`, `go vet ./...` и `go test -race ./...` (без сети), а при наличии `web/dist/index.html` — дополнительно `go vet -tags embedweb` и `go test -tags embedweb -race` для `./web`, `./internal/server` и `./cmd/waygated`.
- `make generate` / `make generate-check` — перегенерация тестовых моков через `mockery` и проверка отсутствия незакоммиченного дрейфа (`internal/**/mock_*_test.go`).
- `make coverage` — покрытие Go (`-race -covermode=atomic`) и Web UI (`vitest run --coverage`).
- `make build` — локальная сборка `bin/waygated` (с `-tags embedweb`) и `bin/waygate-agent` (зависит от `web-build`).
- `make build-linux` — статическая кросс-сборка (`CGO_ENABLED=0 GOOS=linux GOARCH=$(GOARCH)`, по умолчанию `amd64`) в `dist/` + `dist/SHA256SUMS` (зависит от `web-build`).
- `make gitleaks` — сканирование всей Git-истории (`gitleaks git --log-opts=--all --redact --no-banner .`).
- `make check` — единый локальный гейт (`web-check` + `lint` + `test` + `gitleaks`).
- `make hooks` — установка локального `pre-commit` hook (запрещает прямые коммиты в `main` и прогоняет `gitleaks protect --staged`).
- `make clean` — удаление `bin/`, `dist/`, `web/dist/`, `web/coverage/`, `web/test-results/`, `web/playwright-report/`, `web/.verify/`, `web/storybook-static/`, `coverage.out` и `coverage.html`.

## Ветки, PR и ревью

- Репозиторий — `prorok210/waygate` (приватный), владелец — `@prorok210`.
- Перед операциями с GitHub проверяйте `gh api user --jq .login` и целевой `origin` remote.
- Не коммитьте и не пушьте напрямую в `main` (после первичного bootstrap). Создавайте feature-ветку от актуальной `origin/main`, отправляйте в `origin` и открывайте PR в `main`.
- Запрещены `force push`, удаление `main`, обход hooks (`--no-verify`) и административный bypass. Для обновления feature-ветки используйте `git merge origin/main`.
- Каждый PR перед мержем проходит **независимое ревью** (проверка соответствия спецификации/тестам и проверка безопасности/стандартов) до **0 замечаний** + зелёный локальный `make check` в чистом worktree.
- Squash merge выполняет владелец (либо агент по отдельному явному поручению).

## Секреты, безопасность и тестовые данные

- Никогда не включайте секреты, реальные IP, домены, токены, ключи, пароли, TOTP-сиды, mTLS-сертификаты или живые дампы в Git, коммиты, PR, issues, логи и ответы.
- В примерах, документации и тестах используйте исключительно RFC 5737 (`192.0.2.0/24`, `198.51.100.0/24`, `203.0.113.0/24`), RFC 3849 (`2001:db8::/32`), ULA (`fd00:db8::/48`), RFC 1918 (`10.250.0.0/24`, `172.28.240.0/28`) и `example.com`.
- Все файлы секретов, БД и ключей создаются атомарно с правами `0600`, каталоги — `0700`, с отказом следовать symlinks.
- Admin/UI listener никогда не должен биндиться на публичный адрес по умолчанию (дефолт `127.0.0.1:8090`; явный wildcard/IP bind и `trusted_proxies` задаются конфигурацией), а внутренний Xray gRPC API всегда остаётся строго на loopback (`127.0.0.1:10085`).
- Подписочный listener строго изолирован от Admin API и не содержит ни одного админского маршрута.
- Все мутирующие операции (смена IP, применение upstream, перезапуск Xray) работают по схеме fail-closed с валидацией до применения и явным откатом при сбое.

## Отчёт и откат

- В отчёте указывайте только реально изменённые файлы и фактически выполненные проверки.
- Откат изменений в репозитории — отдельный revert-PR без переписывания истории `main`.
