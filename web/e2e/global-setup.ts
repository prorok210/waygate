import crypto from 'node:crypto';
import fs from 'node:fs';
import path from 'node:path';
import {
  assertNoSymlinksOnPath,
  cleanupRuntimeFile,
  cleanupStaleRuntimeFiles,
  ensureWaygatedBinary,
  resolveRuntimeFilePath,
  SCRATCH_TMP_DIR,
  startHarness,
  type HarnessInstance,
} from './fixtures/waygated-harness';

interface GlobalWithHarness {
  __waygateSharedE2eHarness?: HarnessInstance;
}

export default async function globalSetup(): Promise<void> {
  const forceRebuild = process.env.WAYGATE_E2E_REBUILD === '1';
  await ensureWaygatedBinary(forceRebuild);

  const hasExplicitRuntimeFile = Boolean(process.env.WAYGATE_E2E_RUNTIME_FILE?.trim());
  const runId = hasExplicitRuntimeFile
    ? 'e2e-shared'
    : `e2e-shared-${process.pid}-${crypto.randomBytes(3).toString('hex')}`;
  const runtimeFile = hasExplicitRuntimeFile
    ? resolveRuntimeFilePath(process.env, SCRATCH_TMP_DIR)
    : path.join(SCRATCH_TMP_DIR, `${runId}.runtime.json`);

  if (hasExplicitRuntimeFile) {
    await cleanupRuntimeFile(runtimeFile, runId);
  } else {
    await cleanupStaleRuntimeFiles(SCRATCH_TMP_DIR);
  }

  const harness = await startHarness({
    runId,
    cleanExisting: true,
    withAgentControlServer: true,
  });

  const runtimeDir = path.dirname(runtimeFile);
  fs.mkdirSync(runtimeDir, { recursive: true, mode: 0o700 });
  fs.chmodSync(runtimeDir, 0o700);
  assertNoSymlinksOnPath(runtimeDir);

  const tmpRuntimeFile = `${runtimeFile}.${process.pid}.tmp`;
  fs.rmSync(tmpRuntimeFile, { force: true });
  assertNoSymlinksOnPath(tmpRuntimeFile);
  const payload = {
    ...harness.metadata,
    ownerPid: process.pid,
  };
  fs.writeFileSync(tmpRuntimeFile, `${JSON.stringify(payload, null, 2)}\n`, {
    encoding: 'utf8',
    mode: 0o600,
    flag: 'wx',
  });
  fs.chmodSync(tmpRuntimeFile, 0o600);
  fs.renameSync(tmpRuntimeFile, runtimeFile);

  process.env.WAYGATE_E2E_URL = harness.baseURL;
  process.env.WAYGATE_E2E_RUNTIME_FILE = runtimeFile;
  (globalThis as GlobalWithHarness).__waygateSharedE2eHarness = harness;
}
