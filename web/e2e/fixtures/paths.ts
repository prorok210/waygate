import crypto from 'node:crypto';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const FIXTURES_DIR = path.dirname(fileURLToPath(import.meta.url));
export const WEB_ROOT = path.resolve(FIXTURES_DIR, '../..');
export const REPO_ROOT = path.resolve(WEB_ROOT, '..');

/**
 * Resolves the deepest existing ancestor of `targetPath` via `fs.realpathSync`
 * so macOS symlinks (`/var -> /private/var`, `/tmp -> /private/tmp`) are canonicalized
 * before `assertNoSymlinksOnPath` checks run.
 */
export function resolveExistingAncestorRealpath(targetPath: string): string {
  const resolved = path.resolve(targetPath);
  const missingSegments: string[] = [];
  let cursor = resolved;
  while (!fs.existsSync(cursor)) {
    const parent = path.dirname(cursor);
    if (parent === cursor) break;
    missingSegments.unshift(path.basename(cursor));
    cursor = parent;
  }
  const realBase = fs.existsSync(cursor) ? fs.realpathSync(cursor) : cursor;
  return missingSegments.length > 0 ? path.join(realBase, ...missingSegments) : realBase;
}

/**
 * Derives a short deterministic identifier for a repository checkout or git worktree
 * so concurrent E2E runs across sibling worktrees never overwrite each other's
 * cached binaries, PKI directory, or shared runtime metadata.
 */
export function resolveWorkspaceId(repoRoot: string = REPO_ROOT): string {
  return crypto
    .createHash('sha256')
    .update(resolveExistingAncestorRealpath(repoRoot))
    .digest('hex')
    .slice(0, 12);
}

export function resolveScratchTmpDir(
  env: NodeJS.ProcessEnv = process.env,
  repoRoot: string = REPO_ROOT,
): string {
  const configured = env.WAYGATE_E2E_TMP?.trim() || env.TEAMWORK_TMP?.trim();
  const rawTarget =
    configured || path.join(fs.realpathSync(os.tmpdir()), 'waygate-e2e', resolveWorkspaceId(repoRoot));
  return resolveExistingAncestorRealpath(rawTarget);
}

export function resolveRuntimeFilePath(
  env: NodeJS.ProcessEnv = process.env,
  scratchDir = resolveScratchTmpDir(env),
): string {
  const configured = env.WAYGATE_E2E_RUNTIME_FILE?.trim();
  return configured ? resolveExistingAncestorRealpath(configured) : path.join(scratchDir, 'e2e-runtime.json');
}

export function assertNoSymlinksOnPath(targetPath: string): void {
  const resolved = path.resolve(targetPath);
  const parts = resolved.split(path.sep).filter(Boolean);
  let cursor: string = path.sep;
  for (const part of parts) {
    cursor = path.join(cursor, part);
    if (!fs.existsSync(cursor)) break;
    const stat = fs.lstatSync(cursor);
    if (stat.isSymbolicLink()) {
      throw new Error(`Refusing symlink path component for waygated: ${cursor}`);
    }
  }
}

export const SCRATCH_TMP_DIR = resolveScratchTmpDir();
export const WAYGATED_BIN_PATH = path.join(SCRATCH_TMP_DIR, 'waygated');
export const WAYGATE_AGENT_BIN_PATH = path.join(SCRATCH_TMP_DIR, 'waygate-agent');
export const EXAMPLE_PROVIDER_BIN_PATH = path.join(SCRATCH_TMP_DIR, 'waygate-provider-example');
export const DEFAULT_RUNTIME_FILE_PATH = path.join(SCRATCH_TMP_DIR, 'e2e-runtime.json');
export const SCREENSHOT_DIR = path.join(SCRATCH_TMP_DIR, 'screenshots');
