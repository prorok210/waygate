# waygate

Лёгкий self-hosted control plane (`waygated`) и node-агент (`waygate-agent`) на Go для управления двухзвенным Xray-стеком (`client -> relay -> exit -> egress/upstreams`) со встроенным TypeScript Web UI (`go:embed`) и SQLite (WAL).

## Ключевые принципы

- **Минимум RAM и зависимостей:** два статических бинарника (`CGO_ENABLED=0`), SQLite WAL и нативный `xray`. Без Docker, Node.js, PostgreSQL и Redis в рантайме (~25–45 МБ RAM на control plane, ~10–15 МБ RAM на node-агент).
- **Безопасность по умолчанию:**
  - взаимный mTLS между `waygated` и `waygate-agent` строго по приватному оверлею (`wg0`) / loopback;
  - изолированный Admin/UI listener (`127.0.0.1` / `wg0`) с Argon2id, `HttpOnly`/`SameSite=Strict` сессиями, CSRF-защитой, rate-limiting и TOTP 2FA;
  - отдельный read-only Subscription listener за `cp_proxy` / `sni_mux :443` без админских маршрутов;
  - fail-closed валидация Xray-конфигов (`xray run -test`) с автооткатом на агенте.
- **Один UI для всей эксплуатации:** мониторинг CPU/RAM/сети/трафика + алерты в Telegram, мультиформатные подписки (VLESS base64, Sing-box, Clash/Mihomo, HTML+QR), управление `exit`-upstreams (probe → apply → rollback), мониторинг и замена IP (универсальный режим + провайдеры).
- **Инфраструктура отдельно:** системный hardening, WireGuard overlay, `cover_site`, `sni_mux` на `:443` и Ansible-деплой остаются в `prorok210/vpn-stack` (через дополнительную роль).

## Документация

- [AGENTS.md](AGENTS.md) — инженерные и security-правила репозитория.
- [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) — архитектура, схема БД, протокол `waygated <-> waygate-agent`, API и модель безопасности.
- [docs/ROADMAP.md](docs/ROADMAP.md) — пофазный план реализации и нарезка задач для параллельного swarm.
- [docs/SWARM_PLAYBOOK.md](docs/SWARM_PLAYBOOK.md) — процесс разработки через swarm с независимым двухсторонним ревью.

## Команды разработки

```sh
make web-install   # установить зависимости web/ (npm ci)
make check         # typecheck + web tests + vite build + gofmt/vet/test -race + gitleaks
make build         # собрать локальные bin/waygated и bin/waygate-agent
make build-linux   # кросс-сборка Linux amd64/arm64 + dist/SHA256SUMS
make hooks         # установить локальный pre-commit hook (защита main + gitleaks)
```
