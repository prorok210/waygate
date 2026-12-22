#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT_DIR"

failures=0

fail() {
  printf 'docs-check: FAIL: %s\n' "$1" >&2
  failures=$((failures + 1))
}

# 1. Verify dead specs and superseded docs do not exist.
for forbidden_path in \
  "docs/superpowers" \
  "docs/ROADMAP.md" \
  "docs/CHAINS_ARCHITECTURE.md" \
  "docs/API_CONTRACT.md" \
  "docs/PROVIDER_PLUGINS.md"; do
  if [ -e "$forbidden_path" ]; then
    fail "forbidden obsolete documentation path exists: ${forbidden_path}"
  fi
done

# Collect all repository Markdown files (excluding git/vendor/build/local directories).
md_files=()
while IFS= read -r -d '' f; do
  md_files+=("${f#./}")
done < <(
  find . \
    \( \
      -path './.git' \
      -o -path './.local' \
      -o -path './bin' \
      -o -path './dist' \
      -o -path './web/node_modules' \
      -o -path './web/dist' \
      -o -path './web/storybook-static' \
      -o -path './web/playwright-report' \
      -o -path './web/test-results' \
      -o -path './web/coverage' \
      -o -path './web/.verify' \
    \) -prune \
    -o -type f -name '*.md' -print0 | LC_ALL=C sort -z
)

if [ "${#md_files[@]}" -eq 0 ]; then
  fail "no Markdown files discovered"
fi

# 2. Check for stale terms and legacy SQLite syntax in Markdown docs.
check_forbidden_pattern() {
  local label="$1"
  local pattern="$2"
  shift 2
  local matches
  matches="$(grep -nEi "$pattern" "$@" || true)"
  if [ -n "$matches" ]; then
    fail "${label}:"
    printf '%s\n' "$matches" >&2
  fi
}

check_forbidden_pattern "stale reference to removed documentation in Markdown docs" 'docs/superpowers|API_CONTRACT\.md|CHAINS_ARCHITECTURE\.md|ROADMAP\.md|PROVIDER_PLUGINS\.md|waygate-provider-example' "${md_files[@]}"
check_forbidden_pattern "stale 'radix-ui' reference in Markdown docs" 'radix-ui' "${md_files[@]}"
check_forbidden_pattern "stale 'agent_sni_mux' reference in Markdown docs" 'agent_sni_mux' "${md_files[@]}"
check_forbidden_pattern "stale SQLite integer-boolean 'publish_ipv6 = 0|1' syntax in Markdown docs" 'publish_ipv6[[:space:]]*=[[:space:]]*[01]([^[:alnum:]_]|$)' "${md_files[@]}"
check_forbidden_pattern "stale 'SQLite' mention in Markdown docs" '(^|[^[:alnum:]_])sqlite([^[:alnum:]_]|$)' "${md_files[@]}"

# 3. Verify all local relative Markdown links and local HTML asset paths resolve on disk.
extract_local_links() {
  local md_file="$1"
  awk '
    function emit(lineno, raw, target) {
      target = raw
      sub(/^[[:space:]]+/, "", target)
      sub(/[[:space:]]+$/, "", target)
      if (substr(target, 1, 1) == "<" && substr(target, length(target), 1) == ">") {
        target = substr(target, 2, length(target) - 2)
      } else {
        sub(/[[:space:]].*$/, "", target)
      }
      sub(/#.*$/, "", target)
      sub(/\?.*$/, "", target)
      if (target == "") return
      if (target ~ /^(https?:|mailto:|tel:|data:|javascript:)/) return
      printf "%d\t%s\n", lineno, target
    }
    BEGIN { in_fence = 0 }
    /^[[:space:]]*(```|~~~)/ {
      in_fence = !in_fence
      next
    }
    in_fence { next }
    {
      line = $0
      # Strip inline backtick code spans to avoid false positives on code examples.
      while (match(line, /`[^`]*`/)) {
        line = substr(line, 1, RSTART - 1) substr(line, RSTART + RLENGTH)
      }

      # Scan Markdown links: ](target)
      rest = line
      while (1) {
        idx = index(rest, "](")
        if (idx == 0) break
        rest = substr(rest, idx + 2)
        depth = 1
        end = 0
        for (i = 1; i <= length(rest); i++) {
          ch = substr(rest, i, 1)
          if (ch == "(") depth++
          else if (ch == ")") {
            depth--
            if (depth == 0) {
              end = i
              break
            }
          }
        }
        if (end == 0) break
        raw = substr(rest, 1, end - 1)
        emit(NR, raw)
        rest = substr(rest, end + 1)
      }

      # Scan HTML local asset attributes: src="..." and srcset="..."
      html = line
      while (match(html, /(src|srcset)="[^"]+"/)) {
        attr = substr(html, RSTART, RLENGTH)
        sub(/^(src|srcset)="/, "", attr)
        sub(/"$/, "", attr)
        emit(NR, attr)
        html = substr(html, RSTART + RLENGTH)
      }
    }
  ' "$md_file"
}

for md in "${md_files[@]}"; do
  base_dir="$(dirname "$md")"
  while IFS=$'\t' read -r lineno target; do
    [ -n "$target" ] || continue
    if [[ "$target" == /* ]]; then
      resolved="${ROOT_DIR}${target}"
    elif [ "$base_dir" = "." ]; then
      resolved="${target}"
    else
      resolved="${base_dir}/${target}"
    fi
    if [ ! -e "$resolved" ]; then
      fail "broken local link in ${md}:${lineno} -> ${target}"
    fi
  done < <(extract_local_links "$md")
done

if [ "$failures" -gt 0 ]; then
  printf 'docs-check: %d check(s) failed.\n' "$failures" >&2
  exit 1
fi

printf 'docs-check: OK (%d Markdown files verified)\n' "${#md_files[@]}"
