# Contributing to Waygate

Thank you for contributing to Waygate! This guide covers local prerequisites, running the project, verification gates, and our pull request checklist.

## Prerequisites

- **Go:** version declared in [`go.mod`](go.mod) (`1.27+`)
- **Node.js:** `22+` with `npm` (Node 24 LTS matches CI)
- **PostgreSQL 16+ (or Docker):** `make test-db-up` starts an ephemeral local PostgreSQL 17 test container
- **gitleaks:** used by the pre-commit hook and `make check` for secret scanning

## Local Setup

Install the pre-commit hook (blocks commits to `main` and runs `gitleaks`), frontend packages, and local test database:

```sh
make hooks
make web-install
make test-db-up
```

## Running Locally

- **Backend & embedded Web UI:** run `make build` to compile `bin/waygated` (with embedded SPA) and `bin/waygate-agent`, or `make build-go` to rebuild Go binaries quickly reusing an existing `web/dist`.
- **Frontend dev server (mocked or live):** run `VITE_API_MOCKS=on npm --prefix web run dev` for deterministic MSW mocks without a database, or omit `VITE_API_MOCKS` while `waygated serve` listens on `127.0.0.1:8090` (Vite proxies `/api` to `WAYGATE_API_URL`, defaulting to `http://127.0.0.1:8090`).
- **Storybook:** run `npm --prefix web run storybook` to inspect UI components in isolation.

Run `make help` to see all available build, test, and cleanup targets.

## Running Tests & Verification

Before opening or updating a pull request, run the full baseline gate:

```sh
make check           # docs-check + web-check + lint + test + gitleaks
make generate-check  # required whenever mocked Go interfaces change
```

For any change touching `web/` or HTML templates, also run the UI verification suite:

```sh
npm --prefix web run test:stories
npm --prefix web run build-storybook
npm --prefix web run verify:ui -- --base origin/main
make web-e2e
```

## Pull Request Checklist

1. **Branch from latest `origin/main`:** never commit directly to `main`, force-push, or bypass hooks (`--no-verify`).
2. **Use reserved test data only:** never commit real IPs, real domains, keys, or secrets. Use RFC 5737 (`192.0.2.0/24`, `198.51.100.0/24`, `203.0.113.0/24`), RFC 3849 (`2001:db8::/32`), ULA (`fd00:db8::/48`), RFC 1918 (`10.250.0.0/24`, `172.28.240.0/28`), and `example.com`.
3. **Keep HTTP contracts synced:** for `/api/v1/*` changes, update [`docs/openapi.yaml`](docs/openapi.yaml), run `npm --prefix web run api:generate`, and update tests.
4. **Keep documentation synced:** update relevant docs and run `make docs-check` so links, anchors, and examples stay accurate.
5. **Fill out the PR template:** include clear `Summary`, `Evidence`, and `Merge Danger` sections from [`.github/PULL_REQUEST_TEMPLATE.md`](.github/PULL_REQUEST_TEMPLATE.md).

For deeper module-specific conventions and architectural rules, see [`AGENTS.md`](AGENTS.md), [`internal/AGENTS.md`](internal/AGENTS.md), [`web/AGENTS.md`](web/AGENTS.md), and [`web/docs/VERIFY.md`](web/docs/VERIFY.md).

## License

By submitting a pull request, you agree that your contributions are licensed under the [Mozilla Public License 2.0 (MPL-2.0)](LICENSE).
