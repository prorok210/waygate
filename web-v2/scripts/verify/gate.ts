/**
 * Commit gate: a commit touching web-v2 UI or verifier inputs must match the exact tree that
 * `npm --prefix web-v2 run verify:ui` audited.
 */
import { accessSync, constants, existsSync, readFileSync, realpathSync, writeFileSync } from 'node:fs';
import { isAbsolute, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import {
  commitExists,
  fingerprintEntries,
  fingerprintOf,
  git,
  gitOptional,
  isAncestor,
  readStamp,
  repoRoot,
  resolveCommit,
  stagedFingerprintFiles,
  stagedUnmergedFiles,
  uiFingerprint,
  type Stamp,
} from './git.ts';

export type GateMode = 'enforce' | 'observe' | 'off';

export type GateReason =
  | 'off'
  | 'merge'
  | 'no-gated-files'
  | 'valid'
  | 'unmerged'
  | 'missing-stamp'
  | 'invalid-stamp'
  | 'tree-mismatch'
  | 'stale-stamp'
  | 'base-mismatch';

export interface GateResult {
  allow: boolean;
  verified: boolean;
  mode: GateMode;
  reason: GateReason;
  files: string[];
  detail: string;
  stamp?: Stamp;
  fingerprint?: string;
}

const HOOKS_DIR = '.githooks';
const HOOKS = ['pre-commit', 'prepare-commit-msg', 'commit-msg'] as const;
const STAMP_FILE = 'web-v2/.verify/stamp.json';
const MANAGED_TRAILER_LINE = /^Verified-(?:Fingerprint|Base|At|Change):/;

const errorText = (error: unknown): string => (error instanceof Error ? error.message : String(error));

const listFiles = (files: string[], limit = 20): string => {
  const shown = files.slice(0, limit).map((file) => `  - ${file}`);
  if (files.length > limit) shown.push(`  - ... and ${files.length - limit} more`);
  return shown.join('\n');
};

export function readGateMode(): GateMode {
  const configured = gitOptional(['config', '--get', 'verify.mode']);
  if (configured === undefined || configured === '') return 'enforce';
  const mode = configured.trim().toLowerCase();
  if (mode === 'enforce' || mode === 'observe' || mode === 'off') return mode;
  throw new Error(`verify.mode="${configured}" is invalid; expected enforce, observe, or off`);
}

export function mergeInProgress(): boolean {
  const mergeHead = git(['rev-parse', '--git-path', 'MERGE_HEAD']);
  return existsSync(resolve(repoRoot(), mergeHead));
}

function treeDifferences(
  index: ReadonlyMap<string, string>,
  worktree: ReadonlyMap<string, string>,
): string[] {
  const paths = new Set([...index.keys(), ...worktree.keys()]);
  const differences: string[] = [];
  for (const targetPath of [...paths].sort()) {
    const staged = index.get(targetPath);
    const disk = worktree.get(targetPath);
    if (staged === undefined) differences.push(`${targetPath} (not in index)`);
    else if (disk === undefined) differences.push(`${targetPath} (missing from worktree)`);
    else if (staged !== disk) differences.push(`${targetPath} (content differs)`);
  }
  return differences;
}

export function evaluateGate(mode: GateMode = readGateMode()): GateResult {
  const skip = (reason: GateReason, detail: string): GateResult => ({
    allow: true,
    verified: false,
    mode,
    reason,
    files: [],
    detail,
  });
  const problem = (
    reason: GateReason,
    detail: string,
    files: string[],
    extra: Partial<Pick<GateResult, 'stamp' | 'fingerprint'>> = {},
  ): GateResult => ({
    allow: mode !== 'enforce',
    verified: false,
    mode,
    reason,
    files,
    detail,
    ...extra,
  });

  if (mode === 'off') return skip('off', 'verification disabled (verify.mode=off)');
  if (mergeInProgress()) return skip('merge', 'merge commit — UI verification skipped');

  const unmerged = stagedUnmergedFiles();
  if (unmerged.length > 0) {
    return problem(
      'unmerged',
      `unresolved merge conflicts remain in gated files:\n${listFiles(unmerged)}`,
      unmerged,
    );
  }

  const files = stagedFingerprintFiles();
  if (files.length === 0) return skip('no-gated-files', 'no changes in UI or verifier files');

  let stamp: Stamp | undefined;
  try {
    stamp = readStamp();
  } catch (error) {
    return problem(
      'invalid-stamp',
      `${STAMP_FILE} is unreadable: ${errorText(error)}\nRe-run \`npm --prefix web-v2 run verify:ui\`.`,
      files,
    );
  }
  if (!stamp) {
    return problem(
      'missing-stamp',
      `missing ${STAMP_FILE} for modified UI/verifier files.\nRun \`npm --prefix web-v2 run verify:ui\`, accept intentional diffs, and retry.`,
      files,
    );
  }

  const indexEntries = fingerprintEntries('index');
  const worktreeEntries = fingerprintEntries('worktree');
  const indexFingerprint = fingerprintOf(indexEntries);
  const differences = treeDifferences(indexEntries, worktreeEntries);
  if (differences.length > 0) {
    return problem(
      'tree-mismatch',
      `index and worktree differ on gated files:\n${listFiles(differences)}\nStage matching files or re-run verify:ui.`,
      files,
      { stamp, fingerprint: indexFingerprint },
    );
  }

  if (stamp.fingerprint !== indexFingerprint) {
    return problem(
      'stale-stamp',
      `stamp is stale: verified ${stamp.fingerprint}, staged index is ${indexFingerprint}.\nRe-run \`npm --prefix web-v2 run verify:ui\`.`,
      files,
      { stamp, fingerprint: indexFingerprint },
    );
  }

  const resolvedBase = resolveCommit(stamp.base.ref);
  if (resolvedBase === undefined) {
    return problem(
      'base-mismatch',
      `stamp.base.ref "${stamp.base.ref}" no longer resolves to a commit.\nRe-run verify:ui.`,
      files,
      { stamp, fingerprint: indexFingerprint },
    );
  }
  if (resolvedBase !== stamp.base.sha) {
    return problem(
      'base-mismatch',
      `stamp.base.ref "${stamp.base.ref}" now points to ${resolvedBase}, expected ${stamp.base.sha}; base moved after verification.\nRe-run verify:ui.`,
      files,
      { stamp, fingerprint: indexFingerprint },
    );
  }
  if (!commitExists(stamp.base.sha)) {
    return problem(
      'base-mismatch',
      `stamp.base ${stamp.base.ref}@${stamp.base.sha} is absent in current history.\nRe-run verify:ui.`,
      files,
      { stamp, fingerprint: indexFingerprint },
    );
  }
  if (!isAncestor(stamp.base.sha)) {
    return problem(
      'base-mismatch',
      `stamp base ${stamp.base.ref}@${stamp.base.sha} is not an ancestor of HEAD.\nRe-run verify:ui.`,
      files,
      { stamp, fingerprint: indexFingerprint },
    );
  }

  return {
    allow: true,
    verified: true,
    mode,
    reason: 'valid',
    files,
    detail: `verified: ${indexFingerprint}, accepted changes: ${stamp.accepted.length}`,
    stamp,
    fingerprint: indexFingerprint,
  };
}

function describeGateResult(result: GateResult): string {
  const label = result.mode === 'observe' ? 'verify gate (observe)' : 'verify gate';
  const files = result.files.length > 0 ? `\nStaged gated files:\n${listFiles(result.files)}` : '';
  return `${label}: ${result.detail}${files}`;
}

export function runPreCommit(mode: GateMode = readGateMode()): number {
  const result = evaluateGate(mode);
  if (mode === 'observe') {
    if (result.reason !== 'off' && result.reason !== 'no-gated-files' && result.reason !== 'merge') {
      process.stderr.write(`${describeGateResult(result)}\n`);
    }
    return 0;
  }
  if (result.allow) {
    if (result.reason === 'merge')
      process.stderr.write('verify gate: merge commit — UI verification skipped.\n');
    return 0;
  }
  process.stderr.write(`${describeGateResult(result)}\n`);
  return 1;
}

const oneLine = (value: string): string =>
  value
    // eslint-disable-next-line no-control-regex
    .replace(/[\u0000-\u001f\u007f]+/g, ' ')
    .replace(/\s+/g, ' ')
    .trim();

export function verificationTrailers(stamp: Stamp): string[] {
  return [
    `Verified-Fingerprint: ${stamp.fingerprint}`,
    `Verified-Base: ${oneLine(stamp.base.ref)}@${stamp.base.sha}`,
    `Verified-At: ${oneLine(stamp.createdAt)}`,
    ...stamp.accepted.map(
      (change) =>
        `Verified-Change: ${JSON.stringify({
          id: oneLine(change.id),
          title: oneLine(change.title),
          reason: oneLine(change.reason),
        })}`,
    ),
  ];
}

export type TrailerOutcome = 'added' | 'updated' | 'unchanged' | 'skipped-empty';

export function appendVerificationTrailers(targetPath: string, stamp: Stamp): TrailerOutcome {
  const lines = readFileSync(targetPath, 'utf8').split(/\r?\n/);
  let bodyEnd = lines.length;
  while (bodyEnd > 0) {
    const line = lines[bodyEnd - 1] ?? '';
    if (line.trim() === '' || line.startsWith('#')) {
      bodyEnd -= 1;
      continue;
    }
    break;
  }
  const bodyLines = lines.slice(0, bodyEnd);
  while (bodyLines.length > 0 && (bodyLines.at(-1) ?? '').trim() === '') bodyLines.pop();
  if (bodyLines.every((line) => line.trim() === '')) return 'skipped-empty';

  const existingManaged = bodyLines.filter((line) => MANAGED_TRAILER_LINE.test(line));
  const desired = verificationTrailers(stamp);
  if (
    existingManaged.length === desired.length &&
    existingManaged.every((line, index) => line === desired[index])
  ) {
    return 'unchanged';
  }

  const cleanBody = bodyLines.filter((line) => !MANAGED_TRAILER_LINE.test(line));
  while (cleanBody.length > 0 && (cleanBody.at(-1) ?? '').trim() === '') cleanBody.pop();
  if (cleanBody.every((line) => line.trim() === '')) return 'skipped-empty';

  const comments = lines.slice(bodyEnd);
  let next = `${cleanBody.join('\n')}\n\n${desired.join('\n')}\n`;
  if (comments.length > 0) next += `\n${comments.join('\n').replace(/\s+$/, '')}\n`;
  writeFileSync(targetPath, next, 'utf8');
  return existingManaged.length > 0 ? 'updated' : 'added';
}

function syncCommitTrailers(messagePath: string, hookName: string, mode: GateMode): number {
  if (mode !== 'enforce') return 0;
  const result = evaluateGate(mode);
  if (!result.verified || !result.stamp) {
    if (result.files.length > 0) {
      process.stderr.write(`verify gate (${hookName}): trailers skipped (${result.reason}).\n`);
    }
    return 0;
  }

  const file = isAbsolute(messagePath) ? messagePath : resolve(repoRoot(), messagePath);
  appendVerificationTrailers(file, result.stamp);
  return 0;
}

export function runPrepareCommitMsg(args: string[], mode: GateMode = readGateMode()): number {
  const [messagePath, source] = args;
  if (!messagePath) throw new Error('prepare-commit-msg: missing commit message path');
  if (source === 'merge') return 0;
  return syncCommitTrailers(messagePath, 'prepare-commit-msg', mode);
}

export function runCommitMsg(args: string[], mode: GateMode = readGateMode()): number {
  const [messagePath] = args;
  if (!messagePath) throw new Error('commit-msg: missing commit message path');
  return syncCommitTrailers(messagePath, 'commit-msg', mode);
}

export function installHooks(): { changed: boolean; hooksPath: string } {
  const hooksPath = join(repoRoot(), HOOKS_DIR);
  const current = gitOptional(['config', '--get', 'core.hooksPath']);
  if (current !== undefined && current !== '' && resolve(repoRoot(), current) !== hooksPath) {
    throw new Error(`core.hooksPath is already set ("${current}"); refusing to overwrite.`);
  }
  for (const hook of HOOKS) {
    const file = join(hooksPath, hook);
    if (!existsSync(file)) throw new Error(`missing hook file ${file}`);
    try {
      accessSync(file, constants.X_OK);
    } catch {
      throw new Error(`hook ${file} is not executable`);
    }
  }
  if (current === undefined || current === '') {
    git(['config', '--local', 'core.hooksPath', HOOKS_DIR]);
    return { changed: true, hooksPath };
  }
  return { changed: false, hooksPath };
}

export function runFingerprint(args: string[]): number {
  const requested = args[0] ?? 'worktree';
  if (requested !== 'worktree' && requested !== 'index') {
    throw new Error(`fingerprint: unknown source "${requested}"; expected worktree or index`);
  }
  process.stdout.write(`${uiFingerprint(requested)}\n`);
  return 0;
}

const USAGE = `verify gate — blocks committing web-v2 UI/verifier edits without a fresh verify:ui stamp.

Commands:
  pre-commit
  prepare-commit-msg <message-file> <source> [sha]
  commit-msg <message-file>
  fingerprint [worktree|index]
  install | --install-hooks
`;

function main(argv: string[]): number {
  const [command, ...args] = argv;
  if (command === undefined) {
    process.stderr.write(USAGE);
    return 1;
  }
  if (command === 'help' || command === '--help' || command === '-h') {
    process.stdout.write(USAGE);
    return 0;
  }
  if (command === 'install' || command === 'install-hooks' || command === '--install-hooks') {
    try {
      const result = installHooks();
      const state = result.changed ? 'Installed' : 'Already installed';
      process.stdout.write(`${state}: core.hooksPath=${HOOKS_DIR}\n`);
      return 0;
    } catch (error) {
      process.stderr.write(`verify gate: ${errorText(error)}\n`);
      return 1;
    }
  }
  if (command === 'fingerprint') {
    try {
      return runFingerprint(args);
    } catch (error) {
      process.stderr.write(`verify gate: ${errorText(error)}\n`);
      return 1;
    }
  }

  let mode: GateMode;
  try {
    mode = readGateMode();
  } catch (error) {
    process.stderr.write(`verify gate: ${errorText(error)}\n`);
    return 1;
  }

  if (command === 'pre-commit') {
    try {
      return runPreCommit(mode);
    } catch (error) {
      process.stderr.write(`verify gate: error: ${errorText(error)}\n`);
      return mode === 'observe' ? 0 : 1;
    }
  }
  if (command === 'prepare-commit-msg') {
    if (args[1] === 'merge') return 0;
    try {
      return runPrepareCommitMsg(args, mode);
    } catch (error) {
      process.stderr.write(`verify gate: error: ${errorText(error)}\n`);
      return mode === 'observe' ? 0 : 1;
    }
  }
  if (command === 'commit-msg') {
    try {
      return runCommitMsg(args, mode);
    } catch (error) {
      process.stderr.write(`verify gate: error: ${errorText(error)}\n`);
      return mode === 'observe' ? 0 : 1;
    }
  }

  process.stderr.write(`verify gate: unknown command "${command}"\n\n${USAGE}`);
  return 1;
}

function invokedDirectly(): boolean {
  const entry = process.argv[1];
  if (!entry) return false;
  try {
    return realpathSync(resolve(entry)) === realpathSync(fileURLToPath(import.meta.url));
  } catch {
    return false;
  }
}

if (invokedDirectly()) process.exitCode = main(process.argv.slice(2));
