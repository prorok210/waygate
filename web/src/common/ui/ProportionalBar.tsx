import type { ReactNode } from 'react';
import { cn } from '@/common/cn';

export interface ProportionalBarProps {
  label: string;
  percent: number;
  countLabel?: string;
  color?: 'violet' | 'teal' | 'orchid' | 'info' | 'ok' | 'warn' | 'muted';
  live?: boolean;
  icon?: ReactNode;
  className?: string;
}

const FILL_CLASSES: Record<'violet' | 'teal' | 'orchid' | 'info' | 'ok' | 'warn' | 'muted', string> = {
  violet: 'bg-series-violet',
  teal: 'bg-series-teal',
  orchid: 'bg-series-orchid',
  info: 'bg-info',
  ok: 'bg-ok',
  warn: 'bg-warn',
  muted: 'bg-fg-secondary',
};

export function ProportionalBar({
  label,
  percent,
  countLabel,
  color = 'violet',
  live = false,
  icon,
  className,
}: ProportionalBarProps) {
  const clamped = Math.max(0, Math.min(100, Number.isFinite(percent) ? percent : 0));

  return (
    <div className={cn('flex flex-col gap-1.5', className)}>
      <div className="flex items-center justify-between gap-2">
        <span className="type-table inline-flex min-w-0 items-center gap-1.5 text-fg">
          {icon ? (
            <span className="inline-flex shrink-0 items-center text-fg-secondary" aria-hidden="true">
              {icon}
            </span>
          ) : null}
          <span title={label} className="truncate">
            {label}
          </span>
        </span>
        <span className="type-mono-sm shrink-0 text-fg-secondary">
          {countLabel ?? `${Math.round(clamped)}%`}
        </span>
      </div>
      <div className="wg-live-bar-track h-1.5">
        <div
          className={cn('wg-live-bar-fill', FILL_CLASSES[color], live && clamped > 0 && 'wg-live-bar-live')}
          style={{ width: `${clamped}%` }}
        />
      </div>
    </div>
  );
}
