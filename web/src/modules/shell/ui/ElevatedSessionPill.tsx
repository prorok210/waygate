import { useState } from 'react';
import { Lock } from '@/common/ui';
import { useI18n } from '@/i18n';
import { useElevatedCountdown } from '../hooks/useElevatedCountdown';

export interface ElevatedSessionPillProps {
  elevatedUntil: string | null;
  onLockNow: () => Promise<void> | void;
}

export function ElevatedSessionPill({ elevatedUntil, onLockNow }: ElevatedSessionPillProps) {
  const { t } = useI18n();
  const countdown = useElevatedCountdown(elevatedUntil);
  const [isLocking, setIsLocking] = useState(false);

  if (!countdown.isElevated) {
    return null;
  }

  const handleLock = () => {
    if (isLocking) return;
    setIsLocking(true);
    Promise.resolve(onLockNow())
      .catch(() => undefined)
      .finally(() => {
        setIsLocking(false);
      });
  };

  const timeLabel =
    countdown.secondsRemaining > 0 && countdown.secondsRemaining < 60
      ? t('nav.elevatedTimeSeconds', { count: countdown.secondsRemaining })
      : t('nav.elevatedTimeMinutes', { count: countdown.minutesRemaining });

  return (
    <button
      type="button"
      data-testid="elevated-session-pill"
      disabled={isLocking}
      onClick={handleLock}
      title={t('nav.elevatedPillTitle', { time: timeLabel })}
      className="waygate-touch-target inline-flex h-9 shrink-0 items-center justify-center gap-1 rounded-full border border-warn/30 bg-warn-tint px-2 text-[0.75rem] leading-none font-medium whitespace-nowrap text-warn transition-[background-color,border-color,opacity] duration-150 ease-out hover:border-warn/50 disabled:opacity-60 sm:gap-1.5 sm:px-2.5"
    >
      <Lock size={13} className="shrink-0" />
      <span className="sr-only">{t('nav.elevatedPillAria', { time: timeLabel })}</span>
      <span aria-hidden="true" className="tabular-nums sm:hidden">
        {timeLabel}
      </span>
      <span aria-hidden="true" className="hidden items-center gap-1.5 sm:inline-flex">
        <span className="tabular-nums">{t('nav.elevatedPillLabel', { time: timeLabel })}</span>
        <span>·</span>
        <span className="underline underline-offset-2">{t('nav.elevatedLockNow')}</span>
      </span>
    </button>
  );
}
