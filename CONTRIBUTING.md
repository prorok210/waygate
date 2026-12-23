# Contributing to Waygate

Thanks for contributing! Everything you need to build, run, test, and submit a pull request lives below.

## Prerequisites

- **Go:** version listed in [`go.mod`](go.mod) (`1.27+`)
- **Node.js:** `22+` with `npm` (Node 24 LTS matches CI)
- **PostgreSQL 16+ or Docker:** `make test-db-up` starts a local PostgreSQL 17 test container on `127.0.0.1:55432`
- **gitleaks:** used by the pre-commit hook and `make check`

## Local Setup

```sh
make hooks
make web-install
make test-db-up
```

`make hooks` installs a pre-commit hook that blocks direct commits to `main` and scans staged changes with `gitleaks`.

## Running Locally

- **Backend + embedded UI:** `make build` builds `bin/waygated` (with embedded SPA) and `bin/waygate-agent`. Use `make build-go` to skip rebuilding `web/dist` when only Go files changed.
- **Frontend with mocked API:** `VITE_API_MOCKS=on npm --prefix web run dev` runs the UI against deterministic MSW mocks with no database needed.
- **Frontend against live `waygated`:** omit `VITE_API_MOCKS` while `waygated serve` listens on `127.0.0.1:8090` (Vite proxies `/api` to `WAYGATE_API_URL`, defaulting to `http://127.0.0.1:8090`).
- **Storybook:** `npm --prefix web run storybook` launches isolated component stories.

Run `make help` for the full list of build, test, and cleanup targets.

## Verification

Before opening or updating a pull request, run:

```sh
make check           # docs-check + web-check + lint + test + gitleaks
make generate-check  # required whenever mocked Go interfaces or docs/openapi.yaml change
```

When your change touches `web/` or HTML templates, also run the UI suite:

```sh
npm --prefix web run test:stories
npm --prefix web run build-storybook
npm --prefix web run verify:ui -- --base origin/main
make web-e2e
```

## Opening a Pull Request

1. Branch from the latest `origin/main`. Never commit directly to `main`, force-push, or pass `--no-verify`.
2. Use reserved test addresses only — RFC 5737 (`192.0.2.0/24`, `198.51.100.0/24`, `203.0.113.0/24`), RFC 3849 (`2001:db8::/32`), ULA (`fd00:db8::/48`), RFC 1918 (`10.250.0.0/24`, `172.28.240.0/28`), and `example.com`. Never commit real IPs, domains, keys, or tokens.
3. For `/api/v1/*` changes, update [`docs/openapi.yaml`](docs/openapi.yaml), run `make generate` (for `oapi-codegen` strict-server output) and `npm --prefix web run api:generate`, and update tests.
4. For docs changes, run `make docs-check` so links, anchors, and examples stay valid.
5. Fill out `Summary`, `Evidence`, and `Merge Danger` from [`.github/PULL_REQUEST_TEMPLATE.md`](.github/PULL_REQUEST_TEMPLATE.md).

## Deeper References

- Repository-wide conventions: [`AGENTS.md`](AGENTS.md)
- Go backend conventions: [`internal/AGENTS.md`](internal/AGENTS.md)
- React/TypeScript conventions and testing layers: [`web/AGENTS.md`](web/AGENTS.md) and [`web/docs/VERIFY.md`](web/docs/VERIFY.md)

## License

By submitting a pull request, you agree that your contributions are licensed under the [Mozilla Public License 2.0 (MPL-2.0)](LICENSE).
