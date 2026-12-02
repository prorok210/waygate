import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import {
  DEFAULT_PROBE_PREFERENCES,
  PROBE_PREFERENCES_STORAGE_KEY,
  clearProbePreferences,
  readProbePreferences,
  subscribeProbePreferences,
  validateProbeUrl,
  writeProbePreferences,
} from '../probePreferences';

describe('probePreferences', () => {
  beforeEach(() => {
    window.localStorage.clear();
    clearProbePreferences();
  });

  afterEach(() => {
    clearProbePreferences();
    vi.restoreAllMocks();
  });

  it('returns default preferences when empty or malformed', () => {
    expect(readProbePreferences()).toEqual(DEFAULT_PROBE_PREFERENCES);

    window.localStorage.setItem(PROBE_PREFERENCES_STORAGE_KEY, '{not-json');
    expect(readProbePreferences()).toEqual(DEFAULT_PROBE_PREFERENCES);

    window.localStorage.setItem(PROBE_PREFERENCES_STORAGE_KEY, JSON.stringify({ nodeId: -5, probeUrl: 123 }));
    expect(readProbePreferences()).toEqual(DEFAULT_PROBE_PREFERENCES);
  });

  it('persists valid preferences, notifies listeners, and returns stable snapshots', () => {
    const listener = vi.fn();
    const unsub = subscribeProbePreferences(listener);

    const saved = writeProbePreferences({ nodeId: 4, probeUrl: '  https://probe.example.com/trace  ' });
    expect(saved).toEqual({ nodeId: 4, probeUrl: 'https://probe.example.com/trace' });
    expect(listener).toHaveBeenCalledTimes(1);

    const first = readProbePreferences();
    const second = readProbePreferences();
    expect(first).toEqual({ nodeId: 4, probeUrl: 'https://probe.example.com/trace' });
    expect(first).toBe(second);

    clearProbePreferences();
    expect(readProbePreferences()).toEqual(DEFAULT_PROBE_PREFERENCES);
    expect(listener).toHaveBeenCalledTimes(2);
    unsub();
  });

  it('validates optional probe URLs', () => {
    expect(validateProbeUrl('')).toBeNull();
    expect(validateProbeUrl('   ')).toBeNull();
    expect(validateProbeUrl('https://probe.example.com/generate_204')).toBeNull();
    expect(validateProbeUrl('http://198.51.100.10/check')).toBeNull();
    expect(validateProbeUrl('ftp://example.com/file')).toBe('invalidScheme');
    expect(validateProbeUrl('not a url')).toBe('controlChars');
    expect(validateProbeUrl('https://example.com/a\nb')).toBe('controlChars');
    expect(validateProbeUrl('example.com/path')).toBe('invalidUrl');
  });
});
