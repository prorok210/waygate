import { execFileSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import { existsSync, mkdirSync, readFileSync, writeFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { z } from 'zod';

/** Files that change what the user sees. Tests and stories do not reach production pages. */
export const UI_PATHS = ['web-v2/src', 'web-v2/public', 'web-v2/index.html'];

/**
 * Verifier inputs: changing any of them changes what `verify:ui` checks, so a stamp made by
 * older checks must not authorize a commit made with newer ones.
 */
export const VERIFY_PATHS = [
  '.githooks',
  'web-v2/scripts/verify',
  'web-v2/.storybook',
  'web-v2/vite.config.ts',
  'web-v2/vitest.config.ts',
  'web-v2/tsconfig.json',
  'web-v2/package.json',
  'web-v2/package-lock.json',
];

export const FINGERPRINT_PATHS = [...UI_PATHS, ...VERIFY_PATHS];

/** Tests and stories are deliberately outside the fingerprint. */
const NOT_FINGERPRINTED = /(\.test\.(?:ts|tsx)|\.stories\.(?:ts|tsx)|\.spec\.(?:ts|tsx))$/;

interface GitOptions {
  cwd?: string;
  input?: string;
  /** Keep whitespace and NUL separators exactly as git wrote them. */
  raw?: boolean;
}

const exitStatus = (error: unknown): unknown => {
  if (typeof error !== 'object' || error === null || !('status' in error)) return undefined;
  return error.status;
};

let root: string | undefined;
export function repoRoot(): string {
  root ??= execFileSync('git', ['rev-parse', '--show-toplevel'], { encoding: 'utf8' }).replace(/\r?\n$/, '');
  return root;
}

export const git = (args: string[], options: GitOptions = {}): string => {
  const output = execFileSync('git', args, {
    cwd: options.cwd ?? repoRoot(),
    input: options.input,
    encoding: 'utf8',
    maxBuffer: 64 << 20,
  });
  return options.raw ? output : output.trim();
};

/** Like `git`, but exit status 1 (config key or revision absent) becomes `undefined`. */
export function gitOptional(args: string[], options: GitOptions = {}): string | undefined {
  try {
    return git(args, options);
  } catch (error) {
    if (exitStatus(error) === 1) return undefined;
    throw error;
  }
}

/** NUL-separated output from `git ... -z`, preserving legal leading/trailing spaces. */
export const gitPaths = (args: string[], options: GitOptions = {}): string[] =>
  git(args, { ...options, raw: true })
    .split('\0')
    .filter((value) => value.length > 0);

export const verifyDir = (): string => join(repoRoot(), 'web-v2', '.verify');
export const stampPath = (): string => join(verifyDir(), 'stamp.json');

const under = (targetPath: string, roots: readonly string[]) =>
  roots.some((directory) => targetPath === directory || targetPath.startsWith(`${directory}/`));

export const isFingerprintFile = (targetPath: string): boolean =>
  under(targetPath, FINGERPRINT_PATHS) && !NOT_FINGERPRINTED.test(targetPath);

export type FingerprintSource = 'worktree' | 'index';

/**
 * Content hash of every UI and verifier file, either on disk (`worktree`) or staged (`index`).
 * Worktree reads include untracked files so a new un-staged file causes tree mismatch instead
 * of silently escaping the gate.
 */
export function fingerprintEntries(source: FingerprintSource): Map<string, string> {
  const entries = new Map<string, string>();
  if (source === 'index') {
    for (const record of gitPaths(['ls-files', '-s', '-z', '--', ...FINGERPRINT_PATHS])) {
      const tab = record.indexOf('\t');
      if (tab < 0) throw new Error(`git ls-files returned record without path: "${record}"`);
      const fields = record.slice(0, tab).split(' ');
      const hash = fields[1];
      const stage = fields[2];
      const filePath = record.slice(tab + 1);
      if (!filePath || !isFingerprintFile(filePath) || stage !== '0') continue;
      if (!hash) throw new Error(`git ls-files returned record without object hash: "${record}"`);
      entries.set(filePath, hash);
    }
    return entries;
  }

  const files = [
    ...new Set(gitPaths(['ls-files', '-c', '-o', '--exclude-standard', '-z', '--', ...FINGERPRINT_PATHS])),
  ]
    .filter(
      (filePath) =>
        filePath.length > 0 && isFingerprintFile(filePath) && existsSync(join(repoRoot(), filePath)),
    )
    .sort();

  for (let start = 0; start < files.length; start += 128) {
    const batch = files.slice(start, start + 128);
    const hashes = git(['hash-object', '--', ...batch], { raw: true })
      .split('\n')
      .filter((line) => line.length > 0);
    if (hashes.length !== batch.length) {
      throw new Error(`git hash-object returned ${hashes.length} hashes for ${batch.length} files`);
    }
    batch.forEach((filePath, index) => entries.set(filePath, hashes[index]!));
  }
  return entries;
}

export function fingerprintOf(entries: ReadonlyMap<string, string>): string {
  const body = [...entries]
    .sort(([left], [right]) => (left < right ? -1 : left > right ? 1 : 0))
    .map(([filePath, hash]) => `${filePath}\0${hash}`)
    .join('\n');
  return createHash('sha256').update(`verify-fingerprint-v1\n${body}`).digest('hex').slice(0, 16);
}

export const uiFingerprint = (source: FingerprintSource = 'worktree'): string =>
  fingerprintOf(fingerprintEntries(source));

const pathFromRecord = (record: string): string => {
  const tab = record.indexOf('\t');
  return tab < 0 ? '' : record.slice(tab + 1);
};

export const stagedFingerprintFiles = (): string[] =>
  [
    ...new Set(
      gitPaths(['diff', '--cached', '--name-only', '--no-renames', '-z', '--', ...FINGERPRINT_PATHS]),
    ),
  ]
    .filter(isFingerprintFile)
    .sort();

export const stagedUnmergedFiles = (): string[] =>
  [...new Set(gitPaths(['ls-files', '-u', '-z', '--', ...FINGERPRINT_PATHS]).map(pathFromRecord))]
    .filter(isFingerprintFile)
    .sort();

const stampSchema = z.object({
  fingerprint: z.string().regex(/^[0-9a-f]{16}$/, 'must be 16 lowercase hex chars'),
  base: z.object({
    ref: z.string().trim().min(1),
    sha: z.string().regex(/^[0-9a-f]{7,64}$/, 'must be a git SHA'),
  }),
  accepted: z
    .array(
      z.object({
        id: z.string().trim().min(1),
        title: z.string().trim().min(1),
        reason: z.string().trim().min(1),
      }),
    )
    .refine((accepted) => new Set(accepted.map((entry) => entry.id)).size === accepted.length, {
      message: 'contains duplicate id',
    }),
  createdAt: z.string().refine((value) => !Number.isNaN(Date.parse(value)), 'must be an ISO date'),
});

export type Stamp = z.infer<typeof stampSchema>;

/** Parses the stamp-file boundary: malformed JSON/schema is an error, never a missing stamp. */
export function validateStamp(value: unknown): Stamp {
  const parsed = stampSchema.safeParse(value);
  if (!parsed.success) {
    const issues = parsed.error.issues
      .map((issue) => `${issue.path.join('.') || 'stamp'}: ${issue.message}`)
      .join('; ');
    throw new Error(`stamp: ${issues}`);
  }
  return parsed.data;
}

/** Reads and validates the stamp; throws on malformed JSON/schema instead of treating it as absent. */
export function readStamp(targetPath = stampPath()): Stamp | undefined {
  if (!existsSync(targetPath)) return undefined;
  return validateStamp(JSON.parse(readFileSync(targetPath, 'utf8')) as unknown);
}

export function writeStamp(stamp: Stamp, targetPath = stampPath()): void {
  const checked = validateStamp(stamp);
  mkdirSync(dirname(targetPath), { recursive: true });
  writeFileSync(targetPath, `${JSON.stringify(checked, null, 2)}\n`, 'utf8');
}

/** Resolves a ref/HEAD/abbreviated SHA to the full commit id it points at now. */
export function resolveCommit(ref: string): string | undefined {
  const sha = gitOptional(['rev-parse', '--verify', '--quiet', `${ref}^{commit}`]);
  return sha === undefined || sha === '' ? undefined : sha;
}

export function commitExists(sha: string): boolean {
  try {
    execFileSync('git', ['cat-file', '-e', `${sha}^{commit}`], { cwd: repoRoot(), stdio: 'ignore' });
    return true;
  } catch {
    return false;
  }
}

export function isAncestor(ancestor: string, descendant = 'HEAD'): boolean {
  try {
    execFileSync('git', ['merge-base', '--is-ancestor', ancestor, descendant], {
      cwd: repoRoot(),
      stdio: 'ignore',
    });
    return true;
  } catch (error) {
    if (exitStatus(error) === 1) return false;
    throw error;
  }
}
