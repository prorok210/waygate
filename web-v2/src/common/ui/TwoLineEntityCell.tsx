import type { ReactNode } from 'react';
import { Link } from '@tanstack/react-router';
import { cn } from '@/common/cn';
import { parseRouterTarget } from '@/common/router';

export interface TwoLineEntityCellProps {
  title: string;
  subtitle: string;
  icon?: ReactNode;
  to?: string;
  meter?: {
    label?: string;
    percent: number | null;
    tone?: 'violet' | 'teal' | 'warn' | 'crit';
  };
  className?: string;
}

const METER_FILL: Record<'violet' | 'teal' | 'warn' | 'crit', string> = {
  violet: 'bg-series-violet',
  teal: 'bg-series-teal',
  warn: 'bg-warn',
  crit: 'bg-crit',
};

export function TwoLineEntityCell({ title, subtitle, icon, to, meter, className }: TwoLineEntityCellProps) {
  const titleNode = to ? (
    <Link
      {...parseRouterTarget(to)}
      translate="no"
      className="type-table truncate text-fg hover:text-accent-signal hover:underline"
    >
      {title}
    </Link>
  ) : (
    <span translate="no" className="type-table truncate text-fg">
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
        {titleNode}
        <div className="flex min-w-0 items-center gap-1.5 text-fg-secondary">
          {icon ? (
            <span className="inline-flex shrink-0 items-center" aria-hidden="true">
              {icon}
            </span>
          ) : null}
          <span translate="no" className="type-mono-sm truncate text-fg-secondary">
            {subtitle}
          </span>
        </div>
      </div>

      {meter ? (
        <div className="flex w-24 shrink-0 flex-col gap-1">
          <div className="flex items-center justify-between gap-1 text-[0.75rem]">
            <span className="type-meta text-fg-muted">{meter.label ?? 'Load'}</span>
            <span className="type-mono-sm text-fg">
              {clampedPct !== null ? `${Math.round(clampedPct)}%` : '—'}
            </span>
          </div>
          <div className="h-1 w-full overflow-hidden rounded-full bg-input">
            {clampedPct !== null ? (
              <div
                className={cn('h-full rounded-full', METER_FILL[meter.tone ?? 'teal'])}
                style={{ width: `${clampedPct}%` }}
              />
            ) : null}
          </div>
        </div>
      ) : null}
    </div>
  );
}
