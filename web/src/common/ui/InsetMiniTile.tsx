import { cn } from '@/common/cn';
import { LiveDot } from './LiveDot';
import type { LiveDotTone } from './LiveDot';
import { LiveMeterBar } from './LiveMeterBar';
import type { LiveMeterTone } from './LiveMeterBar';

export interface InsetMiniTileProps {
  label: string;
  value: string;
  secondary?: string;
  tone?: 'default' | 'ok' | 'warn' | 'crit';
  dot?: {
    tone: LiveDotTone;
    live?: boolean;
  };
  meter?: {
    percent: number;
    tone?: LiveMeterTone;
    live?: boolean;
    autoEscalate?: boolean;
  };
  className?: string;
}

const VALUE_TONE_CLASSES: Record<'default' | 'ok' | 'warn' | 'crit', string> = {
  default: 'text-fg',
  ok: 'text-ok',
  warn: 'text-warn',
  crit: 'text-crit',
};

export function InsetMiniTile({
  label,
  value,
  secondary,
  tone = 'default',
  dot,
  meter,
  className,
}: InsetMiniTileProps) {
  return (
    <div
      className={cn(
        'flex min-w-0 flex-col gap-1.5 rounded-md border border-line-divider bg-input px-3 py-2.5',
        className,
      )}
    >
      <span className="inline-flex min-w-0 items-center gap-1.5">
        {dot ? <LiveDot tone={dot.tone} live={dot.live} size="sm" /> : null}
        <span className="type-meta truncate text-fg-secondary">{label}</span>
      </span>
      <div className="flex min-w-0 flex-wrap items-baseline justify-between gap-x-2 gap-y-0.5">
        <span className={cn('type-heading-display num truncate', VALUE_TONE_CLASSES[tone])}>{value}</span>
        {secondary ? (
          <span className="type-mono-sm max-w-full truncate text-fg-muted">{secondary}</span>
        ) : null}
      </div>
      {meter ? (
        <LiveMeterBar
          percent={meter.percent}
          tone={meter.tone}
          live={meter.live}
          autoEscalate={meter.autoEscalate}
        />
      ) : null}
    </div>
  );
}
