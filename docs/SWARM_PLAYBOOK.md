# Parallel Development & Review Playbook (`SWARM_PLAYBOOK`)

Supplement to [`AGENTS.md`](../AGENTS.md#workflow) for coordinating multiple parallel agents. Core rules for worktrees, PR templates, review waves (up to 3 waves until 0 findings), verification gates, and merges are defined in root [`AGENTS.md`](../AGENTS.md) and domain guides [`internal/AGENTS.md`](../internal/AGENTS.md) and [`web/AGENTS.md`](../web/AGENTS.md).

## Parallel Execution Rules

1. **Disjoint file ownership:**
   - Each worker operates in its own isolated `git worktree` and modifies only files within its assigned ownership scope (zero overlap across concurrent workers).
   - Shared contracts and interfaces (`docs/openapi.yaml`, `internal/proto`, exported module types) are agreed before implementation begins.
2. **Independent review handoff:**
   - After passing all required checks (including Storybook, `verify:ui`, and `make web-e2e` for any `web/` change), the worker opens a PR using [`.github/PULL_REQUEST_TEMPLATE.md`](../.github/PULL_REQUEST_TEMPLATE.md) and hands it off for independent two-axis review (Standards + Spec) to fresh-context reviewers who never edit code.
3. **Merge coordination & next wave:**
   - Once both review axes reach 0 findings with green checks, the coordinator follows the merge policy in [`AGENTS.md`](../AGENTS.md#workflow), updates from fresh `origin/main`, and launches the next wave of tasks.
