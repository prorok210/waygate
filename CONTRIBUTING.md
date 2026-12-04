# Руководство по участию в разработке Waygate

Спасибо за интерес к проекту! Ниже собраны основные правила разработки, оформления изменений и проверок.

## Окружение и локальные хуки

- **Go:** версия из [`go.mod`](go.mod) (`1.27+`).
- **Node.js:** `>= 22` (зависимости фронтенда ставятся командой `make web-install`).
- **gitleaks:** требуется для локальной проверки секретов (`make gitleaks`).

После клонирования установи локальный `pre-commit` hook (блокирует прямые коммиты в `main` и запускает `gitleaks`):

```sh
make hooks
make web-install
```

## Рабочий процесс (Git & PR)

Полный регламент (работа строго в изолированном `git worktree` от `origin/main`, запрет прямых коммитов в `main`, волны независимого ревью до 0 замечаний, правила мержа и отката) задан в [`AGENTS.md`](AGENTS.md#workflow).

Кратко для участников:
- Веди работу в отдельной feature-ветке (`feat/<name>`, `fix/<name>`, `docs/<name>`) и открывай PR в `main` по шаблону [`.github/PULL_REQUEST_TEMPLATE.md`](.github/PULL_REQUEST_TEMPLATE.md).
- Не пушь напрямую в `main` и не используй `force push` / `--no-verify`; обновляй ветку через `git merge origin/main`.

## Правила кода и контрактов

Подробные технические и архитектурные правила описаны в профильных документах:

- Общие правила и workflow: [`AGENTS.md`](AGENTS.md)
- Go-бэкенд (`cmd/`, `internal/`): [`internal/AGENTS.md`](internal/AGENTS.md)
- Фронтенд (`web/`): [`web/AGENTS.md`](web/AGENTS.md)
- Форматирование файлов: [`.editorconfig`](.editorconfig), [`.golangci.yml`](.golangci.yml), [`web/.prettierrc`](web/.prettierrc), [`web/eslint.config.js`](web/eslint.config.js)

Ключевые конвенции:

- **Синхронизация API:** любые изменения HTTP API обновляются комплексно — бэкенд-хендлер → [`docs/openapi.yaml`](docs/openapi.yaml) → `npm --prefix web run api:generate` → фронтенд и тесты.
- **Тестовые адреса и данные:** в коде, примерах, тестах и документации запрещены реальные IP, домены, токены, ключи и пароли. Используй только зарезервированные диапазоны RFC 5737 (`192.0.2.0/24`, `198.51.100.0/24`, `203.0.113.0/24`), RFC 3849 (`2001:db8::/32`), ULA (`fd00:db8::/48`), RFC 1918 (`10.250.0.0/24`, `172.28.240.0/28`) и домен `example.com`.
- **Честные тесты:** не добавляй заглушки ради покрытия и не ослабляй существующие assertions ради прохождения проверок.

## Обязательные проверки перед PR

### Базовый гейт

```sh
make check           # web-check + lint + test + gitleaks
make generate-check  # проверка актуальности моков mockery
```

### Дополнительно для изменений во фронтенде (`web/`)

Любые изменения в UI обязаны проходить Storybook, визуальный верификатор и Playwright E2E-тесты с реальными пользовательскими сценариями и краевыми случаями:

```sh
npm --prefix web run test:stories
npm --prefix web run build-storybook
npm --prefix web run verify:ui -- --base origin/main
make web-e2e
```

## Лицензия

Отправляя Pull Request, ты соглашаешься, что твои изменения распространяются под лицензией [MIT](LICENSE).
