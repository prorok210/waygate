import {
  cleanupRuntimeFile,
  DEFAULT_RUNTIME_FILE_PATH,
  type HarnessInstance,
} from './fixtures/waygated-harness';

interface GlobalWithHarness {
  __waygateSharedE2eHarness?: HarnessInstance;
}

export default async function globalTeardown(): Promise<void> {
  const globalStore = globalThis as GlobalWithHarness;
  const activeHarness = globalStore.__waygateSharedE2eHarness;
  globalStore.__waygateSharedE2eHarness = undefined;

  const fallbackRunId = activeHarness?.metadata.runId ?? 'e2e-shared';

  if (activeHarness) {
    await activeHarness.stop();
  }

  const runtimeFile = process.env.WAYGATE_E2E_RUNTIME_FILE?.trim() || DEFAULT_RUNTIME_FILE_PATH;
  await cleanupRuntimeFile(runtimeFile, fallbackRunId);
}
