import type { ReactNode } from 'react';
import { Link } from '@tanstack/react-router';
import { cn } from '@/common/cn';
import { parseRouterTarget } from '@/common/router';
import { LiveDot } from './LiveDot';
import type { LiveDotTone } from './LiveDot';
import { LiveMeterBar } from './LiveMeterBar';
import type { LiveMeterTone } from './LiveMeterBar';

export interface TwoLineEntityCellProps {
  title: string;
  subtitle: string;
  subtitleMono?: boolean;
  icon?: ReactNode;
  leadingDot?: {
    tone: LiveDotTone;
    live?: boolean;
  };
  to?: string;
  meter?: {
    label?: string;
    percent: number | null;
    tone?: 'violet' | 'teal' | LiveMeterTone;
    live?: boolean;
    autoEscalate?: boolean;
  };
  className?: string;
}

const LEGACY_METER_TONE_MAP: Record<string, LiveMeterTone> = {
  violet: 'purple',
  teal: 'info',
  info: 'info',
  purple: 'purple',
  ok: 'ok',
  warn: 'warn',
  crit: 'crit',
  accent: 'accent',
  muted: 'muted',
};

export function TwoLineEntityCell({
  title,
  subtitle,
  subtitleMono = true,
  icon,
  leadingDot,
  to,
  meter,
  className,
}: TwoLineEntityCellProps) {
  const titleNode = to ? (
    <Link
      {...parseRouterTarget(to)}
      translate="no"
      title={title}
      className="type-table truncate text-fg hover:text-accent-signal hover:underline"
    >
      {title}
    </Link>
  ) : (
    <span translate="no" title={title} className="type-table truncate text-fg">
      {title}
    </span>
  );

  const clampedPct =
    meter?.percent !== null && meter?.percent !== undefined
      ? Math.max(0, Math.min(100, meter.percent))
      : null;

  return (
    <div className={cn('flex min-w-0 items-center justify-between gap-4', className)}>
      <div className="flex min-w-0 flex-col gap-0.5">
        <div className="flex min-w-0 items-center gap-2">
          {leadingDot ? <LiveDot tone={leadingDot.tone} live={leadingDot.live} size="sm" /> : null}
          {titleNode}
        </div>
        <div className="flex min-w-0 items-center gap-1.5 text-fg-secondary">
          {icon ? (
            <span className="inline-flex shrink-0 items-center" aria-hidden="true">
              {icon}
            </span>
          ) : null}
          <span
            translate={subtitleMono ? 'no' : undefined}
            title={subtitle}
            className={cn('truncate text-fg-secondary', subtitleMono ? 'type-mono-sm' : 'type-meta')}
          >
            {subtitle}
          </span>
        </div>
      </div>

      {meter ? (
        <LiveMeterBar
          className="w-24 shrink-0"
          label={meter.label ?? 'Load'}
          valueText={clampedPct !== null ? `${Math.round(clampedPct)}%` : '—'}
          percent={clampedPct}
          tone={LEGACY_METER_TONE_MAP[meter.tone ?? 'info'] ?? 'info'}
          live={meter.live}
          autoEscalate={meter.autoEscalate}
        />
      ) : null}
    </div>
  );
}
