#!/usr/bin/env bash
set -euo pipefail

# Deterministic LPT (Longest Processing Time) sharding for `go test`.
# Dynamically discovers all packages via `go list ./...` so newly added packages
# are automatically included without editing CI workflows.
#
# Usage:
#   bash scripts/go-test-shard.sh <shard> <total>
#   bash scripts/go-test-shard.sh --verify <total>

pkg_weight() {
  case "$1" in
    github.com/prorok210/waygate/internal/server) echo 200 ;;
    github.com/prorok210/waygate/internal/sync) echo 130 ;;
    github.com/prorok210/waygate/cmd/waygated) echo 110 ;;
    github.com/prorok210/waygate/internal/auth) echo 75 ;;
    github.com/prorok210/waygate/internal/store) echo 55 ;;
    github.com/prorok210/waygate/internal/agent) echo 40 ;;
    github.com/prorok210/waygate/internal/sub) echo 25 ;;
    github.com/prorok210/waygate/internal/service/chains) echo 25 ;;
    github.com/prorok210/waygate/internal/certs) echo 12 ;;
    github.com/prorok210/waygate/internal/proto) echo 6 ;;
    github.com/prorok210/waygate/internal/agent/supervisor) echo 6 ;;
    github.com/prorok210/waygate/internal/tunnel) echo 5 ;;
    github.com/prorok210/waygate/internal/webhooks) echo 5 ;;
    github.com/prorok210/waygate/internal/service/cluster) echo 4 ;;
    *) echo 1 ;;
  esac
}

list_sorted_weighted_pkgs() {
  local pkg
  while IFS= read -r pkg; do
    [ -z "$pkg" ] && continue
    printf '%06d\t%s\n' "$(pkg_weight "$pkg")" "$pkg"
  done < <(go list ./... | LC_ALL=C sort) | LC_ALL=C sort -t$'\t' -k1,1nr -k2,2
}

compute_shard() {
  local target_shard="$1"
  local total_shards="$2"
  awk -F'\t' -v target="$target_shard" -v total="$total_shards" '
    BEGIN {
      for (i = 1; i <= total; i++) load[i] = 0
    }
    {
      w = $1 + 0
      pkg = $2
      best = 1
      for (i = 2; i <= total; i++) {
        if (load[i] < load[best]) best = i
      }
      load[best] += w
      if (best == target) print pkg
    }
  ' | LC_ALL=C sort
}

if [ "${1:-}" = "--verify" ]; then
  total="${2:-}"
  if ! [[ "$total" =~ ^[1-9][0-9]*$ ]]; then
    echo "usage: $0 --verify <total>" >&2
    exit 1
  fi
  all_pkgs="$(go list ./... | LC_ALL=C sort)"
  weighted="$(list_sorted_weighted_pkgs)"
  combined=""
  for ((s = 1; s <= total; s++)); do
    shard_pkgs="$(printf '%s\n' "$weighted" | compute_shard "$s" "$total")"
    if [ -z "$shard_pkgs" ]; then
      echo "go-test-shard: shard ${s}/${total} is empty" >&2
      exit 1
    fi
    combined+="${shard_pkgs}"$'\n'
  done

  sorted_combined="$(printf '%s' "$combined" | LC_ALL=C sort)"
  unique_combined="$(printf '%s' "$combined" | LC_ALL=C sort -u)"
  if [ "$sorted_combined" != "$unique_combined" ]; then
    echo "go-test-shard: duplicate packages detected across ${total} shards" >&2
    exit 1
  fi
  if [ "$unique_combined" != "$all_pkgs" ]; then
    echo "go-test-shard: shard union does not match go list ./..." >&2
    diff -u <(printf '%s\n' "$all_pkgs") <(printf '%s\n' "$unique_combined") >&2 || true
    exit 1
  fi
  echo "go-test-shard: verified ${total} shards cover all $(printf '%s\n' "$all_pkgs" | wc -l | tr -d ' ') packages with zero overlap."
  exit 0
fi

shard="${1:-}"
total="${2:-}"
if ! [[ "$shard" =~ ^[1-9][0-9]*$ ]] || ! [[ "$total" =~ ^[1-9][0-9]*$ ]] || [ "$shard" -gt "$total" ]; then
  echo "usage: $0 <shard> <total> (1 <= shard <= total)" >&2
  exit 1
fi

list_sorted_weighted_pkgs | compute_shard "$shard" "$total"
