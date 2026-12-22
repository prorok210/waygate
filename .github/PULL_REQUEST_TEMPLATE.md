## Summary

<!-- Concise diagram, diff-sketch, call tree, or component/file tree showing the essence of the change -->

## Evidence

- **Before:** <!-- behavior / error / screenshot / failing test before the change -->
- **After:** <!-- result after the change, test output, UI screenshots/diffs -->

### Checks

- [ ] `make check` (`docs-check` + `web-check` + `lint` + `test` + `gitleaks`)
- [ ] `make docs-check` (`bash scripts/docs-check.sh` — docs synced with zero broken links/anchors or stale terms)
- [ ] `make generate-check` (if mocked Go interfaces changed)
- [ ] Storybook (`npm --prefix web run test:stories` and `build-storybook`) — required for UI changes
- [ ] UI verification (`npm --prefix web run verify:ui -- --base origin/main`) — required for UI changes
- [ ] Playwright E2E (`make web-e2e`) with realistic scenarios and edge cases — required for UI changes

## Merge Danger

**Door:** <!-- one-way or two-way -->

<!-- Optional: why rollback is trivial or requires extra care (e.g., DB migration) -->

**Blast Radius:** <!-- local / module / API / DB schema / cluster -->

<!-- Potential impact on operators, API consumers, configs, or responsive UI -->
