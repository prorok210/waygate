# Contributing to Waygate

Thank you for contributing! This guide covers local setup, PR workflow, and verification gates.

## Environment & Local Setup

- **Go:** version specified in [`go.mod`](go.mod) (`1.27+`).
- **Node.js:** `>= 22` (`make web-install`).
- **PostgreSQL 17 (or Docker):** `make test-db-up` starts an ephemeral local test DB (`127.0.0.1:55432`).
- **gitleaks:** required for local secret scanning (`make gitleaks`).

Install the local pre-commit hook (blocks direct commits to `main` and runs `gitleaks`) and frontend dependencies:

```sh
make hooks
make web-install
```

## Guidelines & Workflow

All engineering rules, reserved test-data rules, and PR conventions live in:

- Shared rules & PR workflow: [`AGENTS.md`](AGENTS.md)
- Go backend (`cmd/`, `internal/`): [`internal/AGENTS.md`](internal/AGENTS.md)
- Frontend (`web/`): [`web/AGENTS.md`](web/AGENTS.md)
- Formatting & lint configs: [`.editorconfig`](.editorconfig), [`.golangci.yml`](.golangci.yml), [`web/.prettierrc`](web/.prettierrc), [`web/eslint.config.js`](web/eslint.config.js)

Open PRs from a feature branch created from `origin/main` using [`.github/PULL_REQUEST_TEMPLATE.md`](.github/PULL_REQUEST_TEMPLATE.md). Keep HTTP API changes synchronized with [`docs/openapi.yaml`](docs/openapi.yaml) and `npm --prefix web run api:generate`.

## Required Pre-PR Checks

```sh
make check           # docs-check + web-check + lint + test + gitleaks
make generate-check  # when mocked Go interfaces change
```

Frontend (`web/`) changes also require Storybook (`test:stories`, `build-storybook`), `verify:ui -- --base origin/main`, and Playwright E2E (`make web-e2e`). See [`web/AGENTS.md`](web/AGENTS.md#testing-4-mandatory-layers).

## License

By submitting a Pull Request, you agree that your contributions are licensed under the [Mozilla Public License 2.0 (MPL-2.0)](LICENSE).
