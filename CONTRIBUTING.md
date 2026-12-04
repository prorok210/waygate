# Contributing to Waygate

Thank you for contributing! This document outlines the setup, conventions, and verification expectations for the project.

## Environment & Local Hooks

- **Go:** version specified in [`go.mod`](go.mod) (`1.27+`).
- **Node.js:** `>= 22` (install frontend dependencies via `make web-install`).
- **gitleaks:** required for local secret scanning (`make gitleaks`).

After cloning, install the local `pre-commit` hook (blocks direct commits to `main` and runs `gitleaks`) and frontend dependencies:

```sh
make hooks
make web-install
```

## Workflow (Git & PRs)

The full workflow (working strictly inside an isolated `git worktree` from `origin/main`, PR-only changes, independent review waves up to 0 findings, merge rules, and reverts) is defined in [`AGENTS.md`](AGENTS.md#workflow).

Quick summary:
- Work on a dedicated feature branch (`feat/<name>`, `fix/<name>`, `docs/<name>`) and open a PR into `main` using [`.github/PULL_REQUEST_TEMPLATE.md`](.github/PULL_REQUEST_TEMPLATE.md).
- Never push directly to `main` or use `force push` / `--no-verify`; update branches via `git merge origin/main`.

## Code & Contract Conventions

Detailed technical and architectural guidelines live in:

- Shared rules & workflow: [`AGENTS.md`](AGENTS.md)
- Go backend (`cmd/`, `internal/`): [`internal/AGENTS.md`](internal/AGENTS.md)
- Frontend (`web/`): [`web/AGENTS.md`](web/AGENTS.md)
- Formatting & lint configs: [`.editorconfig`](.editorconfig), [`.golangci.yml`](.golangci.yml), [`web/.prettierrc`](web/.prettierrc), [`web/eslint.config.js`](web/eslint.config.js)

Key conventions:

- **API contract sync:** update HTTP API changes end-to-end — backend handler -> [`docs/openapi.yaml`](docs/openapi.yaml) -> `npm --prefix web run api:generate` -> frontend and tests.
- **Reserved test data only:** never commit real IPs, domains, tokens, keys, or credentials. Use only RFC 5737 (`192.0.2.0/24`, `198.51.100.0/24`, `203.0.113.0/24`), RFC 3849 (`2001:db8::/32`), ULA (`fd00:db8::/48`), RFC 1918 (`10.250.0.0/24`, `172.28.240.0/28`), and `example.com`.
- **Honest tests:** do not add placeholder tests for coverage or weaken existing assertions to make tests pass.

## Required Checks Before Opening a PR

### Baseline Gate

```sh
make check           # web-check + lint + test + gitleaks
make generate-check  # verify mockery-generated mocks have zero drift
```

### Additional Required Checks for Frontend Changes (`web/`)

Any UI change must pass Storybook, the visual UI verifier, and Playwright E2E tests covering realistic user scenarios and edge cases:

```sh
npm --prefix web run test:stories
npm --prefix web run build-storybook
npm --prefix web run verify:ui -- --base origin/main
make web-e2e
```

## License

By submitting a Pull Request, you agree that your contributions are licensed under the [MIT License](LICENSE).
