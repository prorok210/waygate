import path from 'node:path';
import type { FullConfig, Reporter, Suite, TestCase, TestRun } from '@playwright/test/reporter';

export type SuiteMode = 'serial' | 'parallel' | 'default';

export interface ShardUnit<TNode = Suite | TestCase> {
  key: string;
  weight: number;
  node: TNode;
}

/**
 * Measured CI durations (seconds) from recent GitHub Actions E2E runs used as LPT
 * bin-packing hints. Unknown/new specs and describe blocks receive a deterministic
 * fallback weight so they are always scheduled and never omitted.
 */
export const E2E_UNIT_WEIGHT_SECONDS: Readonly<Record<string, number>> = {
  'tier4-workflows.spec.ts': 44.0,
  'singbox-core.spec.ts': 33.3,
  'cluster-live-telemetry.spec.ts': 30.7,
  'multi-transit-inbounds.spec.ts': 22.4,
  'managed-mirrors.spec.ts': 17.1,
  'routing-profiles.spec.ts': 12.7,
  'xray-tls-cdn-split.spec.ts': 12.5,
  'r2-security-pki-and-origins.spec.ts': 10.1,
  'node-acme-tls.spec.ts': 10.0,
  'passkeys-softlock.spec.ts': 9.6,
  'xray-installer.spec.ts': 9.2,
  'event-webhooks.spec.ts': 8.9,
  'visual-responsive.spec.ts': 8.6,
  'squads-hwid-portal.spec.ts': 7.6,
  'explicit-pending-apply.spec.ts': 7.5,
  'reverse-tunnel.spec.ts': 7.3,
  'ip-history.spec.ts': 6.6,
  'node-core-inbounds.spec.ts': 6.5,
  'online-ips-multi.spec.ts': 5.1,
  'readonly-detail-cards.spec.ts': 5.0,
  'security-ux-balance.spec.ts': 4.5,
  'node-dns-sync.spec.ts': 4.4,
  'xray-flexible-transit.spec.ts': 2.9,

  // Tier 1 serial blocks
  'tier1-features.spec.ts::S13 — DNS Providers': 23.5,
  'tier1-features.spec.ts::S12 — Node IP Center, 5-Step Rotation Stepper & IP Showcase': 18.9,
  'tier1-features.spec.ts::S16 — Admin Accounts & Step-Up Password Reset': 18.7,
  'tier1-features.spec.ts::S08 — Users & Expandable Subscriptions Accordion': 17.3,
  'tier1-features.spec.ts::S17 — System Settings & PostgreSQL Status': 16.4,
  'tier1-features.spec.ts::S15 — Account Security & Sessions': 15.9,
  'tier1-features.spec.ts::S05 — Node Detail & CodeDiffWorkbench': 13.9,
  'tier1-features.spec.ts::S10 — Subscriptions & Delivery Drawer / QR': 13.2,
  'tier1-features.spec.ts::S06b — Create Chain Canvas (/chains/new)': 12.6,
  'tier1-features.spec.ts::S04 — Nodes Inventory & REALITY Keygen': 10.8,
  'tier1-features.spec.ts::S07 — External Gateways (7 Protocols) & Probe': 10.4,
  'tier1-features.spec.ts::S06 — Chains Inventory, TransitPatchbay & Probe': 9.7,
  'tier1-features.spec.ts::S11 — Alerts, Rules, Mutes & Security Webhook': 8.6,
  'tier1-features.spec.ts::S09 — User Detail': 7.5,
  'tier1-features.spec.ts::AppShell — Rail, TopPillNavBar, SSE, NotificationsCenter & Search ⌘K': 7.1,
  'tier1-features.spec.ts::S03 — Cluster Overview & MetricAreaChart': 6.3,
  'tier1-features.spec.ts::S14 — Audit Log & Meta Drawer': 5.4,
  'tier1-features.spec.ts::S02 — Two-Factor Challenge': 4.7,
  'tier1-features.spec.ts::S01 — Sign In': 4.7,
  'tier1-features.spec.ts::S00 — Boot & Health Gate': 4.2,

  // Tier 2 serial blocks
  'tier2-boundaries.spec.ts::S05 — Config Apply-Deferred, Dry-Run Fail, 502 & Secret Masking Guards': 15.3,
  'tier2-boundaries.spec.ts::S13 — Providers Unbind-on-Delete, Validation, 409 Name & SSRF Guard': 14.8,
  'tier2-boundaries.spec.ts::S16 — Admin Accounts & Step-Up Boundaries': 12.1,
  'tier2-boundaries.spec.ts::S15 — Account Security & Rate-Limit Boundaries': 8.2,
  'tier2-boundaries.spec.ts::S06 — Chains Inventory, Reconcile Rollback & Probe Boundaries': 7.1,
  'tier2-boundaries.spec.ts::S07 — Gateways SSRF, Probe Fail & 409 Guard': 6.6,
  'tier2-boundaries.spec.ts::S17 — Sub-Page Iframe Sandbox XSS & Telegram Unconfigured Guard': 5.5,
  'tier2-boundaries.spec.ts::S02 — TOTP 5-Attempt Lockout & Refresh Redirect': 5.3,
  'tier2-boundaries.spec.ts::S10 — Subscriptions 409, Tri-State null & Delivery Boundaries': 5.1,
  'tier2-boundaries.spec.ts::S03 — Overview Empty State & Keyboard Dismissal': 4.2,
  'tier2-boundaries.spec.ts::S01 — Auth 401 & 429 Rate Limit': 4.0,
  'tier2-boundaries.spec.ts::S04 — Node Validation & 409 Chain Guards': 3.3,
  'tier2-boundaries.spec.ts::Core openapiClient & SSEClient Boundaries': 3.1,
  'tier2-boundaries.spec.ts::S09 — User Detail 409 & Suspension Boundaries': 2.4,
  'tier2-boundaries.spec.ts::S14 — Audit limit+1 Pagination & Meta Redaction': 2.3,
  'tier2-boundaries.spec.ts::S08 — Users List 409 & Empty Accordion Boundaries': 2.1,
  'tier2-boundaries.spec.ts::S11 — Alerts Built-In Rules 409 & Webhook 401/404/503': 1.9,
  'tier2-boundaries.spec.ts::S00 — Unreachable Control Plane & Recovery': 1.8,
  'tier2-boundaries.spec.ts::S12 — Removed IP Rotation & VM Endpoints Fail Closed (404)': 0.5,

  // Tier 3 parallel cluster blocks
  'tier3-pairwise.spec.ts::Cluster B: DNS Provider + Node -> Edit -> IP Check & Host IP Auto-Detection / Drift': 23.3,
  'tier3-pairwise.spec.ts::Cluster C: Alert Rule + Webhook -> SSE alert_transition -> NotificationsCenter -> S03': 18.3,
  'tier3-pairwise.spec.ts::Cluster D: Node Config Edit (S05) -> Drift/Apply -> Live Fleet (S03) -> Audit (S14)': 13.6,
  'tier3-pairwise.spec.ts::Cluster A: Node + Gateway -> Chain -> Probe -> Subscription -> Delivery QR & sub_listen': 11.5,
  'tier3-pairwise.spec.ts::Cluster E: Settings Persistence, Sandboxed XSS Isolation & Diagnostics (S17 -> sub_listen -> S14)': 9.1,
  'tier3-pairwise.spec.ts::Cluster F: Search ⌘K Cross-Entity Navigation & FloatingIconRail & SSE Reconnect': 6.7,
};

const DEFAULT_TEST_WEIGHT_SECONDS = 4.0;

function isSuite(entry: Suite | TestCase): entry is Suite {
  return entry.type !== 'test';
}

function suiteFileName(node: Suite | TestCase): string {
  const locFile = node.location?.file;
  if (locFile) {
    return path.basename(locFile);
  }
  let cur: Suite | undefined = isSuite(node) ? node : node.parent;
  while (cur) {
    if (cur.type === 'file') {
      return path.basename(cur.title);
    }
    cur = cur.parent;
  }
  return 'unknown.spec.ts';
}

function hasParallelDescendantSuite(suite: Suite, getMode: (s: Suite) => SuiteMode): boolean {
  for (const entry of suite.entries()) {
    if (!isSuite(entry)) continue;
    if (getMode(entry) === 'parallel' || hasParallelDescendantSuite(entry, getMode)) {
      return true;
    }
  }
  return false;
}

function splitNodeTitlePath(node: Suite | TestCase): { fileName: string; tail: string[] } {
  const fileName = suiteFileName(node);
  // Playwright titlePath: [root='', project, file, ...describes, (test)]
  const tail = node
    .titlePath()
    .slice(3)
    .filter((segment) => segment.length > 0);
  return { fileName, tail };
}

export function buildUnitKey(node: Suite | TestCase): string {
  const { fileName, tail } = splitNodeTitlePath(node);
  if (tail.length === 0) {
    return fileName;
  }
  return `${fileName}::${tail.join(' › ')}`;
}

export function resolveUnitWeight(
  node: Suite | TestCase,
  weights: Readonly<Record<string, number>> = E2E_UNIT_WEIGHT_SECONDS,
): number {
  const { fileName, tail } = splitNodeTitlePath(node);

  // 1. Exact full key match
  if (tail.length > 0) {
    const exactKey = `${fileName}::${tail.join(' › ')}`;
    if (weights[exactKey] !== undefined) {
      return weights[exactKey];
    }
    // 2. Match by immediate or ancestor describe title (e.g. "tier1-features.spec.ts::S13 — DNS Providers")
    for (let i = tail.length - 1; i >= 0; i -= 1) {
      const candidate = `${fileName}::${tail[i]}`;
      if (weights[candidate] !== undefined) {
        if (!isSuite(node) && node.parent) {
          const siblingCount = Math.max(1, node.parent.allTests().length);
          return weights[candidate] / siblingCount;
        }
        return weights[candidate];
      }
    }
  }

  // 3. File-level weight (divided proportionally when split into sub-units)
  if (weights[fileName] !== undefined) {
    if (isSuite(node) && node.type === 'file') {
      return weights[fileName];
    }
    let fileSuite: Suite | undefined = isSuite(node) ? node : node.parent;
    while (fileSuite && fileSuite.type !== 'file') {
      fileSuite = fileSuite.parent;
    }
    const fileTests = Math.max(1, fileSuite ? fileSuite.allTests().length : 1);
    const unitTests = isSuite(node) ? Math.max(1, node.allTests().length) : 1;
    return (weights[fileName] * unitTests) / fileTests;
  }

  // 4. Deterministic fallback for newly added specs/blocks
  const testCount = isSuite(node) ? Math.max(1, node.allTests().length) : 1;
  return testCount * DEFAULT_TEST_WEIGHT_SECONDS;
}

export function collectShardUnits(
  rootSuite: Suite,
  getMode: (suite: Suite) => SuiteMode,
  weights: Readonly<Record<string, number>> = E2E_UNIT_WEIGHT_SECONDS,
): ShardUnit<Suite | TestCase>[] {
  const units: ShardUnit<Suite | TestCase>[] = [];

  const visit = (suite: Suite): void => {
    const entries = suite.entries();
    if (entries.length === 0) return;

    if (suite.type === 'root' || suite.type === 'project') {
      for (const entry of entries) {
        if (isSuite(entry)) {
          visit(entry);
        }
      }
      return;
    }

    const mode = getMode(suite);
    if (mode === 'serial') {
      units.push({
        key: buildUnitKey(suite),
        weight: resolveUnitWeight(suite, weights),
        node: suite,
      });
      return;
    }

    if (mode === 'parallel') {
      for (const entry of entries) {
        if (isSuite(entry)) {
          visit(entry);
        } else {
          units.push({
            key: buildUnitKey(entry),
            weight: resolveUnitWeight(entry, weights),
            node: entry,
          });
        }
      }
      return;
    }

    // mode === 'default': descend ONLY if this suite has no direct TestCase entries
    // and wraps a parallel describe block (e.g. file suites containing a parallel top-level describe).
    const hasDirectTest = entries.some((entry) => !isSuite(entry));
    if (!hasDirectTest && hasParallelDescendantSuite(suite, getMode)) {
      for (const entry of entries) {
        if (isSuite(entry)) {
          visit(entry);
        }
      }
      return;
    }

    units.push({
      key: buildUnitKey(suite),
      weight: resolveUnitWeight(suite, weights),
      node: suite,
    });
  };

  visit(rootSuite);
  return units;
}

/**
 * Deterministic Longest Processing Time (LPT) bin-packing across `totalShards` (1-indexed).
 * Returns a map from unit index (in the original `units` array) to assigned shard number [1..totalShards].
 */
export function assignShardsLPT<TNode>(
  units: readonly ShardUnit<TNode>[],
  totalShards: number,
): Map<number, number> {
  if (!Number.isInteger(totalShards) || totalShards < 1) {
    throw new Error(`Invalid totalShards: ${totalShards}`);
  }
  const indexed = units.map((unit, index) => ({ unit, index }));
  indexed.sort((a, b) => {
    if (b.unit.weight !== a.unit.weight) {
      return b.unit.weight - a.unit.weight;
    }
    if (a.unit.key !== b.unit.key) {
      return a.unit.key < b.unit.key ? -1 : 1;
    }
    return a.index - b.index;
  });

  const loads = new Array<number>(totalShards).fill(0);
  const assignments = new Map<number, number>();

  for (const item of indexed) {
    let bestShardIdx = 0;
    for (let i = 1; i < totalShards; i += 1) {
      if ((loads[i] ?? 0) < (loads[bestShardIdx] ?? 0)) {
        bestShardIdx = i;
      }
    }
    loads[bestShardIdx] = (loads[bestShardIdx] ?? 0) + item.unit.weight;
    assignments.set(item.index, bestShardIdx + 1);
  }

  return assignments;
}

export default class BalancedShardReporter implements Reporter {
  printsToStdio(): boolean {
    return false;
  }

  async preprocess({
    config,
    suite,
    testRun,
  }: {
    config: FullConfig;
    suite: Suite;
    testRun: TestRun;
  }): Promise<void> {
    const shard = config.shard;
    if (!shard || shard.total <= 1) {
      return;
    }

    testRun.skipSharding();
    const units = collectShardUnits(suite, (s) => testRun.mode(s));
    const assignments = assignShardsLPT(units, shard.total);

    for (let i = 0; i < units.length; i += 1) {
      const assignedShard = assignments.get(i);
      const unit = units[i];
      if (unit && assignedShard !== shard.current) {
        testRun.exclude(unit.node);
      }
    }
  }
}
