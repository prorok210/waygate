import assert from 'node:assert/strict';
import { execFileSync, spawnSync } from 'node:child_process';
import { existsSync, mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join, resolve } from 'node:path';
import { test } from 'node:test';
import type { PageAudit } from './audit.ts';
import { diffLayout, diffViolations, mergeFindings, pixelFindings } from './diff.ts';
import { readBaseScenarioNames } from './run.ts';

const runner = resolve(import.meta.dirname, 'run.ts');
const nullDevice = process.platform === 'win32' ? 'NUL' : '/dev/null';

function isolatedGitEnv(root: string): NodeJS.ProcessEnv {
  const env: NodeJS.ProcessEnv = { ...process.env };
  for (const key of [
    'GIT_DIR',
    'GIT_WORK_TREE',
    'GIT_INDEX_FILE',
    'GIT_OBJECT_DIRECTORY',
    'GIT_ALTERNATE_OBJECT_DIRECTORIES',
    'GIT_NAMESPACE',
    'GIT_COMMON_DIR',
    'GIT_CEILING_DIRECTORIES',
    'GIT_CONFIG_COUNT',
    'GIT_CONFIG_PARAMETERS',
    'GIT_DISCOVERY_ACROSS_FILESYSTEM',
  ]) {
    delete env[key];
  }
  env['HOME'] = root;
  env['GIT_CONFIG_GLOBAL'] = nullDevice;
  env['GIT_CONFIG_SYSTEM'] = nullDevice;
  env['GIT_CONFIG_NOSYSTEM'] = '1';
  env['GIT_ATTR_NOSYSTEM'] = '1';
  return env;
}

test('worsened violations are reported as introduced rather than hidden as preexisting', () => {
  const base: PageAudit = {
    elements: [],
    docWidth: 410,
    docHeight: 844,
    violations: [{ rule: 'page-overflow-x', key: 'document', message: 'horizontal overflow: 410 > 390 px' }],
  };
  const head: PageAudit = {
    elements: [],
    docWidth: 620,
    docHeight: 844,
    violations: [{ rule: 'page-overflow-x', key: 'document', message: 'horizontal overflow: 620 > 390 px' }],
  };
  const diff = diffViolations(base, head);
  assert.equal(diff.introduced.length, 1);
  assert.match(diff.introduced[0]!.title, /620 > 390/);
  assert.equal(diff.preexisting.length, 0);
  assert.equal(diff.fixed.length, 0);
});

test('diffLayout detects moves, restyles, page-size changes, and mergeFindings groups identical ids', () => {
  const base: PageAudit = {
    docWidth: 1440,
    docHeight: 900,
    violations: [],
    elements: [
      {
        key: 'main › button "Add Node"',
        x: 100,
        y: 20,
        w: 120,
        h: 40,
        color: 'rgb(255, 255, 255)',
        bg: 'rgb(10, 10, 10)',
        font: '14px/20px 600',
      },
    ],
  };
  const head: PageAudit = {
    docWidth: 1440,
    docHeight: 940,
    violations: [],
    elements: [
      {
        key: 'main › button "Add Node"',
        x: 112,
        y: 20,
        w: 120,
        h: 40,
        color: 'rgb(240, 240, 240)',
        bg: 'rgb(10, 10, 10)',
        font: '14px/20px 600',
      },
    ],
  };
  const findings = diffLayout(base, head);
  assert.ok(findings.some((f) => f.kind === 'moved'));
  assert.ok(findings.some((f) => f.kind === 'restyled'));
  assert.ok(findings.some((f) => f.title.includes('PAGE SIZE')));

  const merged = mergeFindings([
    { scenario: 'nodes-desktop-dark', findings },
    { scenario: 'overview-desktop-dark', findings },
  ]);
  assert.equal(merged.length, findings.length);
  assert.equal(merged[0]!.scenarios.length, 2);

  const px = pixelFindings('nodes-desktop-dark', head, [{ x: 110, y: 18, w: 40, h: 40 }]);
  assert.equal(px.length, 1);
  assert.match(px[0]!.detail, /Add Node/);
});

test('readBaseScenarioNames extracts scenario names from base worktree or returns undefined when absent', () => {
  const dir = mkdtempSync(join(tmpdir(), 'waygate-verify-scenarios-'));
  try {
    assert.equal(readBaseScenarioNames(dir), undefined);
    const scenariosFile = join(dir, 'web-v2', 'scripts', 'verify', 'scenarios.ts');
    mkdirSync(join(dir, 'web-v2', 'scripts', 'verify'), { recursive: true });
    writeFileSync(
      scenariosFile,
      `export const scenarios = [{ name: 'overview', path: '/' }, { name: "mobile-drawer", path: '/' }]\n`,
    );
    const names = readBaseScenarioNames(dir);
    assert.deepEqual([...(names ?? [])].sort(), ['mobile-drawer', 'overview']);
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
});

test('partial, audit-only, or stale reports cannot authorize a commit, and blanket acceptance is rejected', () => {
  const root = mkdtempSync(join(tmpdir(), 'waygate-ui-accept-'));
  try {
    const env = isolatedGitEnv(root);
    const git = (...args: string[]) =>
      execFileSync('git', args, {
        cwd: root,
        env,
        encoding: 'utf8',
        stdio: ['ignore', 'pipe', 'pipe'],
      }).trim();
    git('init', '-q');
    git(
      '-c',
      'user.name=Verifier',
      '-c',
      'user.email=verifier@example.com',
      '-c',
      'commit.gpgsign=false',
      'commit',
      '--allow-empty',
      '-m',
      'base',
    );
    mkdirSync(join(root, 'web-v2', '.verify'), { recursive: true });
    const reportFile = join(root, 'web-v2', '.verify', 'report.json');
    const stamp = join(root, 'web-v2', '.verify', 'stamp.json');
    const base = { ref: 'HEAD', sha: git('rev-parse', 'HEAD') };
    const run = (...args: string[]) =>
      spawnSync(process.execPath, [runner, 'accept', ...args], { cwd: root, env, encoding: 'utf8' });

    writeFileSync(reportFile, JSON.stringify({ complete: false, base }));
    const partial = run();
    assert.notEqual(partial.status, 0);
    assert.match(partial.stderr, /Partial/);
    assert.equal(existsSync(stamp), false);

    writeFileSync(reportFile, JSON.stringify({ complete: true, base, fingerprint: 'old' }));
    const stale = run('all=accept everything now');
    assert.notEqual(stale.status, 0);
    assert.match(stale.stderr, /changed after verification/);
    assert.equal(existsSync(stamp), false);

    const gitModule = resolve(import.meta.dirname, 'git.ts');
    const fingerprint = execFileSync(
      process.execPath,
      [
        '--input-type=module',
        '-e',
        `import {uiFingerprint} from ${JSON.stringify(gitModule)};console.log(uiFingerprint('worktree'))`,
      ],
      { cwd: root, env, encoding: 'utf8' },
    ).trim();

    writeFileSync(
      reportFile,
      JSON.stringify({
        complete: true,
        base,
        fingerprint,
        createdAt: new Date().toISOString(),
        changes: [{ id: 'abc123', title: 'Resize requested control', details: [], scenarios: [], crops: [] }],
        accepted: [],
        preexisting: [],
        fixed: [],
      }),
    );

    const blanket = run('all=all changes are intended');
    assert.notEqual(blanket.status, 0);
    assert.match(blanket.stderr, /unknown ID or 'all'/);
    assert.equal(existsSync(stamp), false);

    const intended = run('abc123=Round 4 task explicitly requires this control size');
    assert.equal(intended.status, 0, intended.stderr);
    assert.equal(existsSync(stamp), true);
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
});
