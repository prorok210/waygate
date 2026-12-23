import { useEffect, useState } from 'react';

export interface ElevatedCountdownState {
  isElevated: boolean;
  secondsRemaining: number;
  minutesRemaining: number;
  compactLabel: string;
}

function computeRemainingSeconds(elevatedUntil: string | null): number {
  if (!elevatedUntil) return 0;
  const expiresMs = Date.parse(elevatedUntil);
  if (!Number.isFinite(expiresMs)) return 0;
  return Math.max(0, Math.ceil((expiresMs - Date.now()) / 1000));
}

export function useElevatedCountdown(elevatedUntil: string | null): ElevatedCountdownState {
  const [secondsRemaining, setSecondsRemaining] = useState<number>(() =>
    computeRemainingSeconds(elevatedUntil),
  );

  useEffect(() => {
    let timer: number | null = null;
    let active = true;

    const schedule = () => {
      if (!active) return;
      const remaining = computeRemainingSeconds(elevatedUntil);
      setSecondsRemaining(remaining);
      if (remaining <= 0) {
        return;
      }
      const nextMs = remaining <= 60 ? 1000 : Math.min(15_000, (remaining - 60) * 1000);
      timer = window.setTimeout(schedule, Math.max(250, nextMs));
    };

    schedule();
    return () => {
      active = false;
      if (timer !== null) {
        window.clearTimeout(timer);
      }
    };
  }, [elevatedUntil]);

  const minutesRemaining = secondsRemaining > 0 ? Math.max(1, Math.ceil(secondsRemaining / 60)) : 0;
  const compactLabel =
    secondsRemaining > 0 && secondsRemaining < 60 ? `${secondsRemaining}s` : `${minutesRemaining}m`;

  return {
    isElevated: secondsRemaining > 0,
    secondsRemaining,
    minutesRemaining,
    compactLabel,
  };
}
