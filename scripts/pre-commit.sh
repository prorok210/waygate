#!/usr/bin/env sh
set -eu

branch="$(git symbolic-ref --quiet --short HEAD 2>/dev/null || true)"
if [ "$branch" = "main" ] || [ "$branch" = "master" ]; then
  echo "pre-commit: direct commits to '$branch' are forbidden; create a feature branch." >&2
  exit 1
fi

if command -v gitleaks >/dev/null 2>&1; then
  gitleaks protect --staged --redact --no-banner
else
  echo "pre-commit: gitleaks not found in PATH; install gitleaks to run secret scanning." >&2
  exit 1
fi
