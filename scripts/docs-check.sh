#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd -P "$(dirname "${BASH_SOURCE[0]}")/.." && pwd -P)"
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
      -o -path './test-results' \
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

# Guard against multiline raw-SQL TOTP-reset guidance in Markdown docs.
for md in "${md_files[@]}"; do
  if LC_ALL=C awk '
    BEGIN { RS=""; hit=0 }
    {
      norm = tolower($0)
      gsub(/[[:space:]]+/, " ", norm)
      if (norm ~ /update (public\.)?admins set [^;]*(totp_enabled|totp_secret_enc|recovery_hashes_json)/) {
        printf "%s\n", FILENAME
        hit = 1
        exit 0
      }
    }
  ' "$md" | grep -q .; then
    fail "banned raw-SQL TOTP-reset guidance in ${md}"
  fi
done

checked_release_docs=("${md_files[@]}")
for extra_file in \
  "deploy/docker/.env.example" \
  "deploy/cloud-init/waygate-agent.yaml" \
  "configs/waygate-agent.example.json" \
  "deploy/packaging/waygate-agent.postinst"; do
  if [ -f "$extra_file" ]; then
    checked_release_docs+=("$extra_file")
  fi
done
check_forbidden_pattern "stale hardcoded 'v0.12.0' disclaimer in docs and deploy templates" 'v0\.12\.0' "${checked_release_docs[@]}"

checked_agent_pki_paths=()
for extra_file in \
  "configs/waygate-agent.example.json" \
  "deploy/packaging/waygate-agent.postinst" \
  "deploy/cloud-init/waygate-agent.yaml"; do
  if [ -f "$extra_file" ]; then
    checked_agent_pki_paths+=("$extra_file")
  fi
done
if [ "${#checked_agent_pki_paths[@]}" -gt 0 ]; then
  check_forbidden_pattern "stale '/etc/waygate-agent/pki' path in agent configs/packaging (use /var/lib/waygate-agent/pki)" '/etc/waygate-agent/pki' "${checked_agent_pki_paths[@]}"
fi

# 3. Verify all local relative Markdown links, #anchor fragments, and local HTML asset paths resolve inside ROOT_DIR.
extract_md_anchors() {
  local md_file="$1"
  LC_ALL=C awk '
    function update_fence(line,    trimmed, ch, i, len, rest) {
      trimmed = line
      sub(/^[[:space:]]+/, "", trimmed)
      ch = substr(trimmed, 1, 1)
      if (ch != "`" && ch != "~") return 0
      len = 0
      for (i = 1; i <= length(trimmed); i++) {
        if (substr(trimmed, i, 1) != ch) break
        len++
      }
      if (len < 3) return 0
      rest = substr(trimmed, len + 1)
      if (!in_fence) {
        if (ch == "`" && index(rest, "`") > 0) return 0
        in_fence = 1
        fence_char = ch
        fence_len = len
        return 1
      }
      if (ch == fence_char && len >= fence_len && rest ~ /^[[:space:]]*$/) {
        in_fence = 0
        fence_char = ""
        fence_len = 0
        return 1
      }
      return 0
    }
    BEGIN { in_fence = 0; fence_char = ""; fence_len = 0 }
    {
      if (update_fence($0)) next
      if (in_fence) next

      # Explicit HTML anchors: id="..." or name="..."
      html = $0
      while (match(html, /(id|name)="[^"]+"/)) {
        a = substr(html, RSTART, RLENGTH)
        sub(/^(id|name)="/, "", a)
        sub(/"$/, "", a)
        a = tolower(a)
        if (a != "") print a
        html = substr(html, RSTART + RLENGTH)
      }
    }
    /^[[:space:]]*#{1,6}[[:space:]]+/ {
      line = $0
      sub(/^[[:space:]]*#{1,6}[[:space:]]+/, "", line)
      sub(/[[:space:]]+#+[[:space:]]*$/, "", line)
      gsub(/<[^>]*>/, "", line)
      while (match(line, /\[[^\]]+\]\([^)]*\)/)) {
        seg = substr(line, RSTART, RLENGTH)
        sub(/^\[/, "", seg)
        sub(/\]\([^)]*\)$/, "", seg)
        line = substr(line, 1, RSTART - 1) seg substr(line, RSTART + RLENGTH)
      }
      line = tolower(line)
      gsub(/[^a-z0-9 _-]/, "", line)
      sub(/^[[:space:]]+/, "", line)
      sub(/[[:space:]]+$/, "", line)
      gsub(/ /, "-", line)
      if (line == "") next
      if (line in seen) {
        seen[line]++
        print line "-" seen[line]
      } else {
        seen[line] = 0
        print line
      }
    }
  ' "$md_file"
}

extract_local_links() {
  local md_file="$1"
  LC_ALL=C awk '
    function update_fence(line,    trimmed, ch, i, len, rest) {
      trimmed = line
      sub(/^[[:space:]]+/, "", trimmed)
      ch = substr(trimmed, 1, 1)
      if (ch != "`" && ch != "~") return 0
      len = 0
      for (i = 1; i <= length(trimmed); i++) {
        if (substr(trimmed, i, 1) != ch) break
        len++
      }
      if (len < 3) return 0
      rest = substr(trimmed, len + 1)
      if (!in_fence) {
        if (ch == "`" && index(rest, "`") > 0) return 0
        in_fence = 1
        fence_char = ch
        fence_len = len
        return 1
      }
      if (ch == fence_char && len >= fence_len && rest ~ /^[[:space:]]*$/) {
        in_fence = 0
        fence_char = ""
        fence_len = 0
        return 1
      }
      return 0
    }
    function emit(lineno, raw,    target, anchor, hash_idx) {
      target = raw
      sub(/^[[:space:]]+/, "", target)
      sub(/[[:space:]]+$/, "", target)
      if (substr(target, 1, 1) == "<" && substr(target, length(target), 1) == ">") {
        target = substr(target, 2, length(target) - 2)
      } else {
        sub(/[[:space:]].*$/, "", target)
      }
      if (target == "") return
      if (target ~ /^(https?:|mailto:|tel:|data:|javascript:)/) return
      anchor = ""
      hash_idx = index(target, "#")
      if (hash_idx > 0) {
        anchor = tolower(substr(target, hash_idx + 1))
        target = substr(target, 1, hash_idx - 1)
      }
      sub(/\?.*$/, "", target)
      if (target == "" && anchor == "") return
      if (target == "") target = "."
      printf "%d\t%s\t%s\n", lineno, target, anchor
    }
    BEGIN { in_fence = 0; fence_char = ""; fence_len = 0 }
    {
      if (update_fence($0)) next
      if (in_fence) next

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
  while IFS=$'\t' read -r lineno target anchor; do
    [ -n "$target" ] || continue
    if [ "$target" = "." ]; then
      resolved="$md"
      display_ref="#${anchor}"
    else
      if [[ "$target" == /* ]]; then
        resolved="${ROOT_DIR}${target}"
      elif [ "$base_dir" = "." ]; then
        resolved="${target}"
      else
        resolved="${base_dir}/${target}"
      fi
      if [ -n "$anchor" ]; then
        display_ref="${target}#${anchor}"
      else
        display_ref="${target}"
      fi
    fi

    if [ ! -e "$resolved" ]; then
      fail "broken local link in ${md}:${lineno} -> ${display_ref}"
      continue
    fi

    if [ "$target" != "." ]; then
      if [ -d "$resolved" ]; then
        canon_path="$(cd -P "$resolved" && pwd -P)"
      else
        abs_dir="$(cd -P "$(dirname "$resolved")" && pwd -P)"
        canon_path="${abs_dir}/$(basename "$resolved")"
      fi
      case "$canon_path" in
        "$ROOT_DIR"|"$ROOT_DIR"/*) ;;
        *)
          fail "local link escapes repository root in ${md}:${lineno} -> ${display_ref}"
          continue
          ;;
      esac
    fi

    if [ -n "$anchor" ] && [[ "$resolved" == *.md ]]; then
      if ! extract_md_anchors "$resolved" | grep -Fx -- "$anchor" >/dev/null; then
        fail "broken anchor link in ${md}:${lineno} -> ${display_ref}"
      fi
    fi
  done < <(extract_local_links "$md")
done

# 4. Verify every operation tag in docs/openapi.yaml is declared in the top-level tags list.
if [ -f "docs/openapi.yaml" ]; then
  undeclared_tags="$(LC_ALL=C awk '
    /^tags:/ { in_tags = 1; in_paths = 0; next }
    /^paths:/ { in_tags = 0; in_paths = 1; next }
    /^[a-zA-Z]/ { in_tags = 0; in_paths = 0; next }
    in_tags && /^  - name:[[:space:]]*/ {
      t = $0
      sub(/^  - name:[[:space:]]*/, "", t)
      gsub(/^["'\'']|["'\'']$/, "", t)
      sub(/[[:space:]]+$/, "", t)
      declared[t] = 1
      next
    }
    in_paths && /^      tags:[[:space:]]*\[/ {
      line = $0
      sub(/^      tags:[[:space:]]*\[/, "", line)
      sub(/\].*$/, "", line)
      n = split(line, arr, ",")
      for (i = 1; i <= n; i++) {
        t = arr[i]
        gsub(/^[[:space:]]+|[[:space:]]+$/, "", t)
        gsub(/^["'\'']|["'\'']$/, "", t)
        if (t != "" && !(t in declared)) {
          missing[t] = 1
        }
      }
      in_op_tags = 0
      next
    }
    in_paths && /^      tags:[[:space:]]*$/ {
      in_op_tags = 1
      next
    }
    in_paths && in_op_tags && /^        - / {
      t = $0
      sub(/^        - /, "", t)
      gsub(/^[[:space:]]+|[[:space:]]+$/, "", t)
      gsub(/^["'\'']|["'\'']$/, "", t)
      if (t != "" && !(t in declared)) {
        missing[t] = 1
      }
      next
    }
    in_paths && in_op_tags {
      in_op_tags = 0
    }
    END {
      for (t in missing) print t
    }
  ' docs/openapi.yaml | LC_ALL=C sort)"
  if [ -n "$undeclared_tags" ]; then
    fail "undeclared OpenAPI tag(s) used in docs/openapi.yaml: $(printf '%s' "$undeclared_tags" | tr '\n' ' ')"
  fi
fi

if [ "$failures" -gt 0 ]; then
  printf 'docs-check: %d check(s) failed.\n' "$failures" >&2
  exit 1
fi

printf 'docs-check: OK (%d Markdown files verified)\n' "${#md_files[@]}"
