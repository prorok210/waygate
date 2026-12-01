import type { ReactNode } from 'react';
import { Link } from 'react-router-dom';
import { cn } from '../../lib/cn';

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
  violet: 'bg-[#8B6EFF]',
  teal: 'bg-[#4FD1C5]',
  warn: 'bg-[#FBBF24]',
  crit: 'bg-[#F87171]',
};

export function TwoLineEntityCell({ title, subtitle, icon, to, meter, className }: TwoLineEntityCellProps) {
  const titleNode = to ? (
    <Link
      to={to}
      translate="no"
      className="type-table truncate text-[#F8FAFC] hover:text-[#9D86FF] hover:underline"
    >
      {title}
    </Link>
  ) : (
    <span translate="no" className="type-table truncate text-[#F8FAFC]">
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
        <div className="flex min-w-0 items-center gap-1.5 text-[#A0A4B8]">
          {icon ? (
            <span className="inline-flex shrink-0 items-center" aria-hidden="true">
              {icon}
            </span>
          ) : null}
          <span translate="no" className="type-mono-sm truncate text-[#A0A4B8]">
            {subtitle}
          </span>
        </div>
      </div>

      {meter ? (
        <div className="flex w-24 shrink-0 flex-col gap-1">
          <div className="flex items-center justify-between gap-1 text-[0.75rem]">
            <span className="type-meta text-[#8B8FA3]">{meter.label ?? 'Load'}</span>
            <span className="type-mono-sm text-[#F8FAFC]">
              {clampedPct !== null ? `${Math.round(clampedPct)}%` : '—'}
            </span>
          </div>
          <div className="h-1 w-full overflow-hidden rounded-full bg-[#0D0D14]">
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
