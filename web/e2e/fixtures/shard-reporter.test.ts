import fs from 'node:fs';
import path from 'node:path';
import type { FullConfig, Suite, TestCase, TestRun } from '@playwright/test/reporter';
import { describe, expect, it } from 'vitest';
import BalancedShardReporter, {
  E2E_UNIT_WEIGHT_SECONDS,
  assignShardsLPT,
  collectShardUnits,
  type SuiteMode,
} from './shard-reporter';

interface MockTestNode {
  type: 'test';
  title: string;
  parent: MockSuiteNode;
  location: { file: string; line: number; column: number };
  titlePath(): string[];
}

interface MockSuiteNode {
  type: 'root' | 'project' | 'file' | 'describe';
  title: string;
  parent?: MockSuiteNode;
  location?: { file: string; line: number; column: number };
  mode: SuiteMode;
  children: Array<MockSuiteNode | MockTestNode>;
  entries(): Array<MockSuiteNode | MockTestNode>;
  allTests(): MockTestNode[];
  titlePath(): string[];
}

function makeSuite(
  type: MockSuiteNode['type'],
  title: string,
  mode: SuiteMode,
  parent?: MockSuiteNode,
  file?: string,
): MockSuiteNode {
  const node: MockSuiteNode = {
    type,
    title,
    parent,
    location: file ? { file, line: 1, column: 1 } : undefined,
    mode,
    children: [],
    entries() {
      return node.children;
    },
    allTests() {
      const out: MockTestNode[] = [];
      for (const child of node.children) {
        if (child.type === 'test') {
          out.push(child);
        } else {
          out.push(...child.allTests());
        }
      }
      return out;
    },
    titlePath() {
      return parent ? [...parent.titlePath(), title] : [title];
    },
  };
  if (parent) {
    parent.children.push(node);
  }
  return node;
}

function addTest(parent: MockSuiteNode, title: string, file: string): MockTestNode {
  const tc: MockTestNode = {
    type: 'test',
    title,
    parent,
    location: { file, line: 10, column: 5 },
    titlePath() {
      return [...parent.titlePath(), title];
    },
  };
  parent.children.push(tc);
  return tc;
}

function buildRealisticTree(): MockSuiteNode {
  const root = makeSuite('root', '', 'default');
  const project = makeSuite('project', 'chromium', 'default', root);

  // Parallel file containing serial blocks (like tier1-features.spec.ts)
  const tier1File = makeSuite(
    'file',
    'tier1-features.spec.ts',
    'default',
    project,
    '/repo/web/e2e/specs/tier1-features.spec.ts',
  );
  const tier1Wrap = makeSuite(
    'describe',
    'Tier 1 — Isolated Feature Happy Paths',
    'parallel',
    tier1File,
    '/repo/web/e2e/specs/tier1-features.spec.ts',
  );
  const s13 = makeSuite(
    'describe',
    'S13 — DNS Providers',
    'serial',
    tier1Wrap,
    '/repo/web/e2e/specs/tier1-features.spec.ts',
  );
  addTest(s13, 'creates provider', '/repo/web/e2e/specs/tier1-features.spec.ts');
  addTest(s13, 'deletes provider', '/repo/web/e2e/specs/tier1-features.spec.ts');

  const s08 = makeSuite(
    'describe',
    'S08 — Users & Expandable Subscriptions Accordion',
    'serial',
    tier1Wrap,
    '/repo/web/e2e/specs/tier1-features.spec.ts',
  );
  addTest(s08, 'lists users', '/repo/web/e2e/specs/tier1-features.spec.ts');

  // Parallel file with nested parallel clusters (like tier3-pairwise.spec.ts)
  const tier3File = makeSuite(
    'file',
    'tier3-pairwise.spec.ts',
    'default',
    project,
    '/repo/web/e2e/specs/tier3-pairwise.spec.ts',
  );
  const tier3Wrap = makeSuite(
    'describe',
    'Tier 3 — Cross-Feature Pairwise Matrix',
    'parallel',
    tier3File,
    '/repo/web/e2e/specs/tier3-pairwise.spec.ts',
  );
  const clusterB = makeSuite(
    'describe',
    'Cluster B: DNS Provider + Node -> Edit -> IP Check & Host IP Auto-Detection / Drift',
    'parallel',
    tier3Wrap,
    '/repo/web/e2e/specs/tier3-pairwise.spec.ts',
  );
  addTest(clusterB, 'T3-05', '/repo/web/e2e/specs/tier3-pairwise.spec.ts');
  addTest(clusterB, 'T3-06', '/repo/web/e2e/specs/tier3-pairwise.spec.ts');

  // Atomic default-mode feature spec files (including an unknown newly added spec)
  const tier4File = makeSuite(
    'file',
    'tier4-workflows.spec.ts',
    'default',
    project,
    '/repo/web/e2e/specs/tier4-workflows.spec.ts',
  );
  addTest(tier4File, 'T4-01', '/repo/web/e2e/specs/tier4-workflows.spec.ts');

  const singboxFile = makeSuite(
    'file',
    'singbox-core.spec.ts',
    'default',
    project,
    '/repo/web/e2e/specs/singbox-core.spec.ts',
  );
  addTest(singboxFile, 'singbox flow', '/repo/web/e2e/specs/singbox-core.spec.ts');

  const brandNewFile = makeSuite(
    'file',
    'brand-new-future-feature.spec.ts',
    'default',
    project,
    '/repo/web/e2e/specs/brand-new-future-feature.spec.ts',
  );
  addTest(brandNewFile, 'new spec test 1', '/repo/web/e2e/specs/brand-new-future-feature.spec.ts');
  addTest(brandNewFile, 'new spec test 2', '/repo/web/e2e/specs/brand-new-future-feature.spec.ts');

  return root;
}

describe('BalancedShardReporter & LPT sharding', () => {
  it('keeps serial suites atomic, splits parallel suites, and assigns fallback weights to unknown specs', () => {
    const root = buildRealisticTree();
    const units = collectShardUnits(root as unknown as Suite, (s) => (s as unknown as MockSuiteNode).mode);

    const keys = units.map((u) => u.key);
    expect(keys).toEqual([
      'tier1-features.spec.ts::Tier 1 — Isolated Feature Happy Paths › S13 — DNS Providers',
      'tier1-features.spec.ts::Tier 1 — Isolated Feature Happy Paths › S08 — Users & Expandable Subscriptions Accordion',
      'tier3-pairwise.spec.ts::Tier 3 — Cross-Feature Pairwise Matrix › Cluster B: DNS Provider + Node -> Edit -> IP Check & Host IP Auto-Detection / Drift › T3-05',
      'tier3-pairwise.spec.ts::Tier 3 — Cross-Feature Pairwise Matrix › Cluster B: DNS Provider + Node -> Edit -> IP Check & Host IP Auto-Detection / Drift › T3-06',
      'tier4-workflows.spec.ts',
      'singbox-core.spec.ts',
      'brand-new-future-feature.spec.ts',
    ]);

    // Serial block kept whole with its measured weight
    expect(units[0]?.weight).toBe(23.5);
    // Parallel cluster tests divide parent cluster weight across sibling tests
    expect(units[2]?.weight).toBeCloseTo(23.3 / 2, 5);
    expect(units[3]?.weight).toBeCloseTo(23.3 / 2, 5);
    // Newly added unknown spec gets deterministic positive fallback weight (2 tests * 4s)
    expect(units[6]?.weight).toBe(8.0);
  });

  it('produces exact 100% union with zero duplicates across shards for N = 2..8', () => {
    const allUnits = Object.entries(E2E_UNIT_WEIGHT_SECONDS).map(([key, weight]) => ({
      key,
      weight,
      node: key,
    }));

    for (let total = 2; total <= 8; total += 1) {
      const assignments = assignShardsLPT(allUnits, total);
      expect(assignments.size).toBe(allUnits.length);

      const seen = new Set<number>();
      const loads = new Array<number>(total).fill(0);
      for (const [idx, shard] of assignments.entries()) {
        expect(shard).toBeGreaterThanOrEqual(1);
        expect(shard).toBeLessThanOrEqual(total);
        expect(seen.has(idx)).toBe(false);
        seen.add(idx);
        loads[shard - 1] = (loads[shard - 1] ?? 0) + (allUnits[idx]?.weight ?? 0);
      }
      expect(seen.size).toBe(allUnits.length);

      // Verify tight balance at 5 and 6 shards
      const spread = Math.max(...loads) - Math.min(...loads);
      if (total === 5 || total === 6) {
        expect(spread).toBeLessThan(10);
      }
    }
  });

  it('calls skipSharding and excludes exactly out-of-shard units in preprocess()', async () => {
    const root = buildRealisticTree();
    const total = 3;
    const includedPerShard: string[][] = [];

    for (let current = 1; current <= total; current += 1) {
      let skippedBuiltIn = false;
      const excluded = new Set<Suite | TestCase>();
      const reporter = new BalancedShardReporter();
      expect(reporter.printsToStdio()).toBe(false);

      const testRun = {
        skipSharding() {
          skippedBuiltIn = true;
        },
        mode(s: Suite) {
          return (s as unknown as MockSuiteNode).mode;
        },
        exclude(target: Suite | TestCase) {
          excluded.add(target);
        },
      } as unknown as TestRun;

      await reporter.preprocess({
        config: { shard: { current, total } } as unknown as FullConfig,
        suite: root as unknown as Suite,
        testRun,
      });

      expect(skippedBuiltIn).toBe(true);
      const units = collectShardUnits(root as unknown as Suite, (s) => (s as unknown as MockSuiteNode).mode);
      const included = units.filter((u) => !excluded.has(u.node)).map((u) => u.key);
      includedPerShard.push(included);
    }

    const flattened = includedPerShard.flat();
    expect(new Set(flattened).size).toBe(flattened.length);
    expect(flattened).toHaveLength(7);
  });

  it('is a no-op when sharding is disabled', async () => {
    const root = buildRealisticTree();
    let skippedBuiltIn = false;
    let excludeCalls = 0;
    const reporter = new BalancedShardReporter();

    await reporter.preprocess({
      config: { shard: null } as unknown as FullConfig,
      suite: root as unknown as Suite,
      testRun: {
        skipSharding() {
          skippedBuiltIn = true;
        },
        mode(s: Suite) {
          return (s as unknown as MockSuiteNode).mode;
        },
        exclude() {
          excludeCalls += 1;
        },
      } as unknown as TestRun,
    });

    expect(skippedBuiltIn).toBe(false);
    expect(excludeCalls).toBe(0);
  });

  it('tracks every current e2e/specs/*.spec.ts file or its sub-blocks in E2E_UNIT_WEIGHT_SECONDS', () => {
    const specsDir = path.resolve(import.meta.dirname, '../specs');
    const specFiles = fs.readdirSync(specsDir).filter((f) => f.endsWith('.spec.ts'));
    expect(specFiles.length).toBeGreaterThan(0);
    const weightKeys = Object.keys(E2E_UNIT_WEIGHT_SECONDS);
    for (const specFile of specFiles) {
      const covered = weightKeys.some((k) => k === specFile || k.startsWith(`${specFile}::`));
      expect(covered, `Missing weight entry for ${specFile}`).toBe(true);
    }
  });
});
