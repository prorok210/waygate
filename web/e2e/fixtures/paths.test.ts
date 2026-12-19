import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { describe, expect, it } from 'vitest';
import {
  assertNoSymlinksOnPath,
  DEFAULT_RUNTIME_FILE_PATH,
  REPO_ROOT,
  resolveRuntimeFilePath,
  resolveScratchTmpDir,
  resolveWorkspaceId,
  SCRATCH_TMP_DIR,
  SCREENSHOT_DIR,
  WAYGATED_BIN_PATH,
} from './paths';

describe('E2E portable temp directory resolution (H-02)', () => {
  it('never hardcodes agent scratch directories in exported paths', () => {
    const forbiddenPrefix = ['3c49', '571d'].join('');
    const forbiddenDir = ['teamwork', 'tmp'].join('_');
    for (const p of [SCRATCH_TMP_DIR, WAYGATED_BIN_PATH, DEFAULT_RUNTIME_FILE_PATH, SCREENSHOT_DIR]) {
      expect(p).not.toContain(forbiddenPrefix);
      expect(p).not.toContain(forbiddenDir);
    }
  });

  it('honors WAYGATE_E2E_TMP and TEAMWORK_TMP overrides and resolves symlinks for waygated', () => {
    const realTmpRoot = fs.realpathSync(os.tmpdir());
    const probeDir = fs.mkdtempSync(path.join(realTmpRoot, 'wg-path-probe-'));
    try {
      const nestedViaWaygate = path.join(probeDir, 'custom-e2e', 'nested');
      const resolvedWaygate = resolveScratchTmpDir({ WAYGATE_E2E_TMP: nestedViaWaygate });
      expect(resolvedWaygate).toBe(nestedViaWaygate);
      expect(() => assertNoSymlinksOnPath(resolvedWaygate)).not.toThrow();

      const resolvedTeamwork = resolveScratchTmpDir({ TEAMWORK_TMP: path.join(probeDir, 'tw') });
      expect(resolvedTeamwork).toBe(path.join(probeDir, 'tw'));
      expect(() => assertNoSymlinksOnPath(resolvedTeamwork)).not.toThrow();

      const resolvedDefault = resolveScratchTmpDir({});
      expect(resolvedDefault).toBe(path.join(realTmpRoot, 'waygate-e2e', resolveWorkspaceId(REPO_ROOT)));
      expect(() => assertNoSymlinksOnPath(resolvedDefault)).not.toThrow();

      // Sibling git worktrees must resolve to distinct scratch roots so concurrent runs never collide.
      const worktreeA = resolveScratchTmpDir({}, path.join(probeDir, 'wt-a'));
      const worktreeB = resolveScratchTmpDir({}, path.join(probeDir, 'wt-b'));
      expect(worktreeA).not.toBe(worktreeB);
      expect(worktreeA.startsWith(path.join(realTmpRoot, 'waygate-e2e') + path.sep)).toBe(true);
      expect(worktreeB.startsWith(path.join(realTmpRoot, 'waygate-e2e') + path.sep)).toBe(true);

      expect(resolveRuntimeFilePath({}, resolvedDefault)).toBe(
        path.join(resolvedDefault, 'e2e-runtime.json'),
      );
      expect(
        resolveRuntimeFilePath({ WAYGATE_E2E_RUNTIME_FILE: path.join(probeDir, 'rt.json') }, resolvedDefault),
      ).toBe(path.join(probeDir, 'rt.json'));

      const symlinkDir = path.join(probeDir, 'sym-link');
      const targetDir = path.join(probeDir, 'real-dir');
      fs.mkdirSync(targetDir, { recursive: true });
      fs.symlinkSync(targetDir, symlinkDir);
      expect(
        resolveRuntimeFilePath(
          { WAYGATE_E2E_RUNTIME_FILE: path.join(symlinkDir, 'nested', 'rt.json') },
          resolvedDefault,
        ),
      ).toBe(path.join(targetDir, 'nested', 'rt.json'));
    } finally {
      fs.rmSync(probeDir, { recursive: true, force: true });
    }
  });
});
