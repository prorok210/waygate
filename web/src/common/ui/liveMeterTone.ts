export type LiveMeterTone = 'info' | 'purple' | 'ok' | 'warn' | 'crit' | 'accent' | 'muted';

/** Resolves effective meter color tone, optionally escalating >=75% to warn and >=90% to crit. */
export function resolveLiveMeterTone(
  percent: number | null,
  baseTone: LiveMeterTone = 'info',
  autoEscalate = false,
): LiveMeterTone {
  if (!autoEscalate || percent === null || !Number.isFinite(percent)) {
    return baseTone;
  }
  if (percent >= 90) return 'crit';
  if (percent >= 75) return 'warn';
  return baseTone;
}
