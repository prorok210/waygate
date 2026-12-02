import { useCallback, useSyncExternalStore } from 'react';
import {
  DEFAULT_PROBE_PREFERENCES,
  readProbePreferences,
  subscribeProbePreferences,
  writeProbePreferences,
} from '@/common/probePreferences';
import type { ProbePreferences } from '@/common/probePreferences';

export function useProbePreferences() {
  const preferences = useSyncExternalStore(
    subscribeProbePreferences,
    readProbePreferences,
    () => DEFAULT_PROBE_PREFERENCES,
  );

  const savePreferences = useCallback((next: Partial<ProbePreferences>) => {
    return writeProbePreferences(next);
  }, []);

  return { preferences, savePreferences };
}
