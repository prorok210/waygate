import fs from 'node:fs';
import path from 'node:path';
import {
  cleanupRuntimeFile,
  DEFAULT_RUNTIME_FILE_PATH,
  ensureWaygatedBinary,
  startHarness,
  type HarnessInstance,
} from './fixtures/waygated-harness';

interface GlobalWithHarness {
  __waygateSharedE2eHarness?: HarnessInstance;
}

export default async function globalSetup(): Promise<void> {
  const forceRebuild = process.env.WAYGATE_E2E_REBUILD === '1';
  await ensureWaygatedBinary(forceRebuild);

  const runtimeFile = process.env.WAYGATE_E2E_RUNTIME_FILE?.trim() || DEFAULT_RUNTIME_FILE_PATH;
  await cleanupRuntimeFile(runtimeFile, 'e2e-shared');

  const harness = await startHarness({
    runId: 'e2e-shared',
    cleanExisting: true,
    withVite: true,
    withAgentControlServer: true,
  });

  fs.mkdirSync(path.dirname(runtimeFile), { recursive: true, mode: 0o700 });
  fs.writeFileSync(runtimeFile, `${JSON.stringify(harness.metadata, null, 2)}\n`, {
    encoding: 'utf8',
    mode: 0o600,
  });

  process.env.WAYGATE_E2E_URL = harness.baseURL;
  process.env.WAYGATE_E2E_RUNTIME_FILE = runtimeFile;
  (globalThis as GlobalWithHarness).__waygateSharedE2eHarness = harness;
}
