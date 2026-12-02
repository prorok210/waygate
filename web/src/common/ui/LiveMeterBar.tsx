import { cn } from '@/common/cn';
import { resolveLiveMeterTone } from './liveMeterTone';
import type { LiveMeterTone } from './liveMeterTone';

export type { LiveMeterTone };

export interface LiveMeterBarProps {
  label?: string;
  valueText?: string;
  secondaryText?: string;
  percent: number | null;
  tone?: LiveMeterTone;
  autoEscalate?: boolean;
  live?: boolean;
  className?: string;
}

const METER_FILL_CLASS: Record<LiveMeterTone, string> = {
  info: 'bg-info',
  purple: 'bg-series-violet',
  ok: 'bg-ok',
  warn: 'bg-warn',
  crit: 'bg-crit',
  accent: 'bg-accent',
  muted: 'bg-fg-muted',
};

/**
 * Sleek recessed telemetry meter bar with optional live specular sheen animation.
 */
export function LiveMeterBar({
  label,
  valueText,
  secondaryText,
  percent,
  tone = 'info',
  autoEscalate = false,
  live = false,
  className,
}: LiveMeterBarProps) {
  const clampedPct =
    percent !== null && Number.isFinite(percent) ? Math.max(0, Math.min(100, percent)) : null;
  const resolvedTone = resolveLiveMeterTone(clampedPct, tone, autoEscalate);
  const showHeader = Boolean(label || valueText || secondaryText);

  return (
    <div className={cn('flex min-w-0 flex-col gap-1', className)}>
      {showHeader ? (
        <div className="flex min-w-0 items-baseline justify-between gap-2 text-[0.75rem]">
          <div className="flex min-w-0 items-baseline gap-1.5">
            {label ? <span className="type-meta truncate text-fg-muted">{label}</span> : null}
            {valueText ? <span className="type-mono-sm font-semibold text-fg">{valueText}</span> : null}
          </div>
          {secondaryText ? (
            <span className="type-mono-sm shrink-0 text-fg-muted">{secondaryText}</span>
          ) : null}
        </div>
      ) : null}

      <div className="wg-live-bar-track" data-tone={resolvedTone}>
        {clampedPct !== null ? (
          <div
            data-live={live && clampedPct > 0 ? 'true' : undefined}
            className={cn(
              'wg-live-bar-fill',
              METER_FILL_CLASS[resolvedTone],
              live && clampedPct > 0 && 'wg-live-bar-live',
            )}
            style={{ width: `${clampedPct}%` }}
          />
        ) : null}
      </div>
    </div>
  );
}
