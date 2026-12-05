#!/usr/bin/env bash
set -euo pipefail

mode="${1:-}"
if [ "${mode}" != "deploy" ] && [ "${mode}" != "cleanup" ]; then
  echo "Usage: $0 <deploy|cleanup>" >&2
  exit 1
fi

: "${GH_TOKEN:?GH_TOKEN is required}"
: "${PREVIEW_DIR:?PREVIEW_DIR is required}"
: "${REPO_FULL:?REPO_FULL is required}"

if [[ ! "${PREVIEW_DIR}" =~ ^(latest|pr-[0-9]+)$ ]]; then
  echo "Refusing unexpected PREVIEW_DIR: ${PREVIEW_DIR}" >&2
  exit 1
fi

auth_b64="$(printf 'x-access-token:%s' "${GH_TOKEN}" | base64 -w0)"
echo "::add-mask::${auth_b64}"

export GIT_CONFIG_COUNT=1
export GIT_CONFIG_KEY_0="http.https://github.com/.extraheader"
export GIT_CONFIG_VALUE_0="AUTHORIZATION: basic ${auth_b64}"

remote_url="https://github.com/${REPO_FULL}.git"
workdir="$(mktemp -d)"
trap 'rm -rf "${workdir}"' EXIT

branch_exists=0
ls_rc=0
git ls-remote --exit-code --heads "${remote_url}" gh-pages >/dev/null 2>&1 || ls_rc=$?
if [ "${ls_rc}" -eq 0 ]; then
  branch_exists=1
elif [ "${ls_rc}" -eq 2 ]; then
  branch_exists=0
else
  echo "Failed to query gh-pages remote ref (exit code ${ls_rc})" >&2
  exit "${ls_rc}"
fi

if [ "${mode}" = "cleanup" ] && [ "${branch_exists}" -eq 0 ]; then
  echo "gh-pages branch does not exist; nothing to clean up."
  exit 0
fi

git init -q "${workdir}"
git -C "${workdir}" config user.name "github-actions[bot]"
git -C "${workdir}" config user.email "41898282+github-actions[bot]@users.noreply.github.com"

if [ "${branch_exists}" -eq 1 ]; then
  git -C "${workdir}" fetch --depth=1 "${remote_url}" gh-pages
  git -C "${workdir}" checkout -q -B gh-pages FETCH_HEAD
else
  git -C "${workdir}" checkout -q --orphan gh-pages
fi

if [ "${mode}" = "deploy" ]; then
  : "${SOURCE_SHA:?SOURCE_SHA is required for deploy}"
  touch "${workdir}/.nojekyll"

  if [ ! -f "${workdir}/index.html" ] || [ "${PREVIEW_DIR}" = "latest" ]; then
    cat > "${workdir}/index.html" <<'HTML'
<!doctype html>
<html lang="en">
  <head>
    <meta charset="utf-8" />
    <meta name="viewport" content="width=device-width, initial-scale=1" />
    <title>Waygate UI Preview</title>
    <style>
      body { font-family: system-ui, sans-serif; background: #0a0b0d; color: #f8fafc; display: grid; place-items: center; min-height: 100vh; margin: 0; }
      main { max-width: 480px; padding: 2rem; background: #12151b; border: 1px solid #262b38; border-radius: 16px; }
      h1 { margin: 0 0 0.75rem; font-size: 1.5rem; }
      p { color: #94a3b8; line-height: 1.5; }
      ul { padding: 0; list-style: none; display: grid; gap: 0.75rem; margin-top: 1.25rem; }
      a { display: block; padding: 0.75rem 1rem; border-radius: 10px; background: #1c2230; color: #c4b5fd; text-decoration: none; font-weight: 600; }
      a:hover { background: #262e42; }
    </style>
  </head>
  <body>
    <main>
      <h1>Waygate UI Preview</h1>
      <p>Interactive Web UI running on deterministic RFC 5737 MSW mocks (no backend required) and component Storybook.</p>
      <ul>
        <li><a href="./latest/app/">Open Live Mock UI (latest) &rarr;</a></li>
        <li><a href="./latest/storybook/">Open Storybook (latest) &rarr;</a></li>
      </ul>
    </main>
  </body>
</html>
HTML
  fi

  rm -rf "${workdir:?}/${PREVIEW_DIR}"
  mkdir -p "${workdir}/${PREVIEW_DIR}/app" "${workdir}/${PREVIEW_DIR}/storybook"
  cp -R web/dist/. "${workdir}/${PREVIEW_DIR}/app/"
  cp -R web/storybook-static/. "${workdir}/${PREVIEW_DIR}/storybook/"

  commit_msg="deploy(ui-preview): update ${PREVIEW_DIR} (${SOURCE_SHA:0:12})"
else
  if [ ! -d "${workdir}/${PREVIEW_DIR}" ]; then
    echo "${PREVIEW_DIR} already absent on gh-pages."
    exit 0
  fi
  rm -rf "${workdir:?}/${PREVIEW_DIR}"
  commit_msg="cleanup(ui-preview): remove ${PREVIEW_DIR}"
fi

git -C "${workdir}" add -A
if ! git -C "${workdir}" diff --cached --quiet; then
  git -C "${workdir}" commit -q -m "${commit_msg}"
  git -C "${workdir}" push "${remote_url}" HEAD:refs/heads/gh-pages
fi
