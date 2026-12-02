import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import test, { type TestContext } from 'node:test';
import { fileURLToPath } from 'node:url';
import { appendVerificationTrailers, verificationTrailers } from './gate.ts';
import type { Stamp } from './git.ts';

const verifyDir = dirname(fileURLToPath(import.meta.url));
const gatePath = join(verifyDir, 'gate.ts');
const node = process.execPath;
const nullDevice = process.platform === 'win32' ? 'NUL' : '/dev/null';

const UI = 'web-v2/src/Button.tsx';
const STORIES = 'web-v2/src/Button.stories.tsx';
const SCENARIOS = 'web-v2/scripts/verify/scenarios.ts';
const SCENARIOS_TEST = 'web-v2/scripts/verify/scenarios.test.ts';
const PACKAGE = 'web-v2/package.json';
const LOCKFILE = 'web-v2/package-lock.json';
const DOC = 'docs/readme.md';
const STAMP = 'web-v2/.verify/stamp.json';

const ACCEPTED = [{ id: 'change-1', title: 'Button height', reason: 'reviewed in PR' }];

type Env = NodeJS.ProcessEnv;

function testEnv(repo: string): Env {
  const env: Env = { ...process.env };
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
    'NODE_TEST_CONTEXT',
  ]) {
    delete env[key];
  }
  env['HOME'] = repo;
  env['GIT_CONFIG_GLOBAL'] = nullDevice;
  env['GIT_CONFIG_SYSTEM'] = nullDevice;
  env['GIT_CONFIG_NOSYSTEM'] = '1';
  env['GIT_ATTR_NOSYSTEM'] = '1';
  env['GIT_AUTHOR_NAME'] = 'Verify Test';
  env['GIT_AUTHOR_EMAIL'] = 'verify@example.com';
  env['GIT_COMMITTER_NAME'] = 'Verify Test';
  env['GIT_COMMITTER_EMAIL'] = 'verify@example.com';
  env['GIT_AUTHOR_DATE'] = '2026-12-02T15:00:00Z';
  env['GIT_COMMITTER_DATE'] = '2026-12-02T15:00:00Z';
  return env;
}

interface TestRepo {
  dir: string;
  write: (path: string, content: string) => void;
  read: (path: string) => string;
  git: (...args: string[]) => string;
  stage: (...paths: string[]) => void;
  head: () => string;
  runGate: (...args: string[]) => { status: number | null; stdout: string; stderr: string };
  fingerprint: (source: 'worktree' | 'index') => string;
  writeStamp: (accepted?: Stamp['accepted'], fingerprintValue?: string, createdAt?: string) => Stamp;
}

function makeRepo(t: TestContext): TestRepo {
  const dir = mkdtempSync(join(tmpdir(), 'waygate-verify-gate-'));
  t.after(() => rmSync(dir, { recursive: true, force: true }));
  const env = testEnv(dir);

  const write = (targetPath: string, content: string): void => {
    const file = join(dir, targetPath);
    mkdirSync(dirname(file), { recursive: true });
    writeFileSync(file, content, 'utf8');
  };
  const read = (targetPath: string): string => readFileSync(join(dir, targetPath), 'utf8');
  const git = (...args: string[]): string => {
    const result = spawnSync('git', args, { cwd: dir, env, encoding: 'utf8' });
    assert.equal(result.status, 0, `git ${args.join(' ')}\n${String(result.stderr ?? '')}`);
    return String(result.stdout ?? '').trim();
  };
  const stage = (...paths: string[]): void => {
    git('add', '--', ...paths);
  };
  const head = (): string => git('rev-parse', 'HEAD');
  const runGate = (...args: string[]) => {
    const result = spawnSync(node, [gatePath, ...args], { cwd: dir, env, encoding: 'utf8' });
    return {
      status: result.status,
      stdout: String(result.stdout ?? ''),
      stderr: String(result.stderr ?? ''),
    };
  };
  const fingerprint = (source: 'worktree' | 'index'): string => {
    const result = runGate('fingerprint', source);
    assert.equal(result.status, 0, result.stderr);
    return result.stdout.trim();
  };
  const writeStamp = (
    accepted: Stamp['accepted'] = ACCEPTED,
    fingerprintValue = fingerprint('worktree'),
    createdAt = '2026-12-02T15:00:00.000Z',
  ): Stamp => {
    const stamp: Stamp = {
      fingerprint: fingerprintValue,
      base: { ref: 'main', sha: head() },
      accepted,
      createdAt,
    };
    write(STAMP, `${JSON.stringify(stamp, null, 2)}\n`);
    return stamp;
  };

  git('init', '-q', '-b', 'main');
  git('config', 'user.name', 'Verify Test');
  git('config', 'user.email', 'verify@example.com');
  git('config', 'commit.gpgsign', 'false');
  write(UI, 'export const Button = () => <button>Base</button>\n');
  write(STORIES, "import { Button } from './Button'\nexport default { component: Button }\n");
  write(SCENARIOS, "export const scenarios = ['overview']\n");
  write(SCENARIOS_TEST, "import test from 'node:test'\ntest('fixture', () => {})\n");
  write(PACKAGE, '{"name":"verify-fixture","private":true}\n');
  write(LOCKFILE, '{"lockfileVersion":3}\n');
  write(DOC, '# Fixture\n');
  git('add', '-A');
  git('commit', '-q', '-m', 'initial');
  return { dir, write, read, git, stage, head, runGate, fingerprint, writeStamp };
}

test('missing stamp blocks a staged UI change', (t) => {
  const repo = makeRepo(t);
  repo.write(UI, 'export const Button = () => <button>Changed</button>\n');
  repo.stage(UI);

  const result = repo.runGate('pre-commit');
  assert.equal(result.status, 1);
  assert.match(result.stderr, /missing web-v2\/\.verify\/stamp\.json/);
});

test('stale stamp blocks a staged UI change', (t) => {
  const repo = makeRepo(t);
  const old = repo.writeStamp();

  repo.write(UI, 'export const Button = () => <button>Changed</button>\n');
  repo.stage(UI);

  const result = repo.runGate('pre-commit');
  assert.equal(result.status, 1);
  assert.match(result.stderr, /stamp is stale/);
  assert.match(result.stderr, new RegExp(old.fingerprint));
});

test('matching worktree and index pass', (t) => {
  const repo = makeRepo(t);
  repo.write(UI, 'export const Button = () => <button>Changed</button>\n');
  repo.stage(UI);
  repo.writeStamp();

  const result = repo.runGate('pre-commit');
  assert.equal(result.status, 0, result.stderr);
  assert.equal(result.stdout, '');
});

test('later staged verifier, package, or lockfile edits invalidate a previously valid stamp', (t) => {
  for (const targetPath of [SCENARIOS, PACKAGE, LOCKFILE]) {
    const repo = makeRepo(t);
    repo.write(UI, 'export const Button = () => <button>Changed</button>\n');
    repo.stage(UI);
    repo.writeStamp();

    const content =
      targetPath === SCENARIOS
        ? "export const scenarios = ['overview', 'nodes']\n"
        : targetPath === PACKAGE
          ? '{"name":"verify-fixture","private":true,"sideEffects":false}\n'
          : '{"lockfileVersion":3,"packages":{}}\n';
    repo.write(targetPath, content);
    repo.stage(targetPath);

    const result = repo.runGate('pre-commit');
    assert.equal(result.status, 1, `${targetPath}: ${result.stderr}`);
    assert.match(result.stderr, /stamp is stale/);
  }
});

test('moved base ref and partial staging are blocked', (t) => {
  const repo = makeRepo(t);
  repo.write(UI, 'export const Button = () => <button>Staged</button>\n');
  repo.stage(UI);
  const stamp = repo.writeStamp();

  repo.write(UI, 'export const Button = () => <button>Unstaged</button>\n');
  const partial = repo.runGate('pre-commit');
  assert.equal(partial.status, 1);
  assert.match(partial.stderr, /index and worktree differ/);

  repo.write(UI, 'export const Button = () => <button>Staged</button>\n');
  repo.git('reset');
  repo.git('commit', '-q', '--allow-empty', '-m', 'move base');
  repo.stage(UI);
  const moved = repo.runGate('pre-commit');
  assert.equal(moved.status, 1);
  assert.match(moved.stderr, /base moved after verification/);
  assert.match(moved.stderr, new RegExp(stamp.base.sha));
});

test('tests, stories, and merge commits are exempt', (t) => {
  const repo = makeRepo(t);
  repo.write(STORIES, "import { Button } from './Button'\nexport default { title: 'Changed' }\n");
  repo.write(SCENARIOS_TEST, "import test from 'node:test'\ntest('updated', () => {})\n");
  repo.stage(STORIES, SCENARIOS_TEST);
  assert.equal(repo.runGate('pre-commit').status, 0);

  repo.write(UI, 'export const Button = () => <button>Merge</button>\n');
  repo.stage(UI);
  repo.write('.git/MERGE_HEAD', `${repo.head()}\n`);
  const mergeRes = repo.runGate('pre-commit');
  assert.equal(mergeRes.status, 0);
  assert.match(mergeRes.stderr, /merge commit/);
});

test('trailers are appended idempotently, updated on amend, and skipped on empty/unrelated messages', (t) => {
  const repo = makeRepo(t);
  repo.write(UI, 'export const Button = () => <button>Changed</button>\n');
  repo.stage(UI);
  const stamp = repo.writeStamp();
  const message = 'feat(web-v2): update button\n\nBody line.\n\n# comment\n';
  repo.write('message.txt', message);

  assert.equal(repo.runGate('prepare-commit-msg', 'message.txt', 'message').status, 0);
  const saved = repo.read('message.txt');
  assert.match(saved, new RegExp(`^Verified-Fingerprint: ${stamp.fingerprint}$`, 'm'));
  assert.ok(saved.indexOf('Verified-Fingerprint') < saved.indexOf('# comment'));

  assert.equal(repo.runGate('commit-msg', 'message.txt').status, 0);
  assert.equal(repo.read('message.txt'), saved);

  const synthetic: Stamp = {
    fingerprint: '0123456789abcdef',
    base: { ref: 'main', sha: 'a'.repeat(40) },
    accepted: ACCEPTED,
    createdAt: '2026-12-02T15:00:00.000Z',
  };
  assert.equal(verificationTrailers(synthetic).length, 4);

  const tmp = mkdtempSync(join(tmpdir(), 'waygate-verify-msg-'));
  t.after(() => rmSync(tmp, { recursive: true, force: true }));
  const msgFile = join(tmp, 'msg.txt');
  writeFileSync(msgFile, 'Subject\n', 'utf8');
  assert.equal(appendVerificationTrailers(msgFile, synthetic), 'added');
  assert.equal(appendVerificationTrailers(msgFile, synthetic), 'unchanged');
  assert.equal(
    appendVerificationTrailers(msgFile, { ...synthetic, fingerprint: 'fedcba9876543210' }),
    'updated',
  );

  const emptyFile = join(tmp, 'empty.txt');
  writeFileSync(emptyFile, '# Only comments\n', 'utf8');
  assert.equal(appendVerificationTrailers(emptyFile, synthetic), 'skipped-empty');
  assert.equal(readFileSync(emptyFile, 'utf8'), '# Only comments\n');
});
