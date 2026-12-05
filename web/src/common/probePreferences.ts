export interface ProbePreferences {
  nodeId: number | null;
  probeUrl: string;
}

export const PROBE_PREFERENCES_STORAGE_KEY = 'waygate.probePreferences.v1';
const PROBE_PREFERENCES_EVENT = 'waygate:probe-preferences';

export const DEFAULT_PROBE_PREFERENCES: ProbePreferences = {
  nodeId: null,
  probeUrl: '',
};

let cachedRaw: string | null | undefined;
let cachedSnapshot: ProbePreferences = DEFAULT_PROBE_PREFERENCES;

function normalizeNodeId(value: unknown): number | null {
  if (typeof value === 'number' && Number.isInteger(value) && value > 0) {
    return value;
  }
  if (typeof value === 'string') {
    const trimmed = value.trim();
    if (/^\d+$/.test(trimmed)) {
      const parsed = Number.parseInt(trimmed, 10);
      if (Number.isInteger(parsed) && parsed > 0) return parsed;
    }
  }
  return null;
}

export function normalizeProbePreferences(
  input: Partial<ProbePreferences> | null | undefined,
): ProbePreferences {
  return {
    nodeId: normalizeNodeId(input?.nodeId),
    probeUrl: typeof input?.probeUrl === 'string' ? input.probeUrl.trim() : '',
  };
}

export function readProbePreferences(): ProbePreferences {
  if (typeof window === 'undefined') {
    return DEFAULT_PROBE_PREFERENCES;
  }
  try {
    const raw = window.localStorage.getItem(PROBE_PREFERENCES_STORAGE_KEY);
    if (raw === cachedRaw) {
      return cachedSnapshot;
    }
    cachedRaw = raw;
    if (!raw) {
      cachedSnapshot = DEFAULT_PROBE_PREFERENCES;
      return cachedSnapshot;
    }
    const parsed = JSON.parse(raw) as unknown;
    if (!parsed || typeof parsed !== 'object') {
      cachedSnapshot = DEFAULT_PROBE_PREFERENCES;
      return cachedSnapshot;
    }
    cachedSnapshot = normalizeProbePreferences(parsed as Partial<ProbePreferences>);
    return cachedSnapshot;
  } catch {
    cachedRaw = null;
    cachedSnapshot = DEFAULT_PROBE_PREFERENCES;
    return cachedSnapshot;
  }
}

export function writeProbePreferences(next: Partial<ProbePreferences>): ProbePreferences {
  const normalized = normalizeProbePreferences(next);
  if (typeof window !== 'undefined') {
    try {
      const serialized = JSON.stringify(normalized);
      window.localStorage.setItem(PROBE_PREFERENCES_STORAGE_KEY, serialized);
      cachedRaw = serialized;
      cachedSnapshot = normalized;
    } catch {
      cachedRaw = undefined;
      cachedSnapshot = normalized;
    }
    window.dispatchEvent(new Event(PROBE_PREFERENCES_EVENT));
  }
  return normalized;
}

export function clearProbePreferences(): void {
  if (typeof window !== 'undefined') {
    try {
      window.localStorage.removeItem(PROBE_PREFERENCES_STORAGE_KEY);
    } catch {
      // Ignore storage access failures in restricted environments
    }
    cachedRaw = null;
    cachedSnapshot = DEFAULT_PROBE_PREFERENCES;
    window.dispatchEvent(new Event(PROBE_PREFERENCES_EVENT));
  }
}

export function subscribeProbePreferences(listener: () => void): () => void {
  if (typeof window === 'undefined') {
    return () => {};
  }
  const handleStorage = (event: StorageEvent) => {
    if (event.key === null || event.key === PROBE_PREFERENCES_STORAGE_KEY) {
      cachedRaw = undefined;
      listener();
    }
  };
  const handleLocal = () => {
    cachedRaw = undefined;
    listener();
  };
  window.addEventListener(PROBE_PREFERENCES_EVENT, handleLocal);
  window.addEventListener('storage', handleStorage);
  return () => {
    window.removeEventListener(PROBE_PREFERENCES_EVENT, handleLocal);
    window.removeEventListener('storage', handleStorage);
  };
}

export type ProbeUrlValidationError = 'controlChars' | 'invalidScheme' | 'invalidUrl';

export function validateProbeUrl(raw: string): ProbeUrlValidationError | null {
  const trimmed = raw.trim();
  if (!trimmed) return null;
  for (let i = 0; i < trimmed.length; i += 1) {
    const code = trimmed.charCodeAt(i);
    if (code < 0x20 || code === 0x7f || /\s/.test(trimmed[i] ?? '')) {
      return 'controlChars';
    }
  }
  let parsed: URL;
  try {
    parsed = new URL(trimmed);
  } catch {
    return 'invalidUrl';
  }
  if (parsed.protocol !== 'http:' && parsed.protocol !== 'https:') {
    return 'invalidScheme';
  }
  if (!parsed.hostname) {
    return 'invalidUrl';
  }
  return null;
}

export function buildProbeRequestBody(
  enabledNodes?: readonly { readonly id: number }[],
  nodesReady = true,
): { node_id?: number; probe_url?: string } {
  const prefs = readProbePreferences();
  const canUseNodeId =
    prefs.nodeId !== null &&
    (!nodesReady || !enabledNodes || enabledNodes.some((node) => node.id === prefs.nodeId));
  return {
    node_id: canUseNodeId ? (prefs.nodeId ?? undefined) : undefined,
    probe_url: prefs.probeUrl || undefined,
  };
}
