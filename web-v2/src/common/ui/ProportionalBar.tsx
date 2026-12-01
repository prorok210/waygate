import type { ReactNode } from 'react';
import { cn } from '@/common/cn';

export interface ProportionalBarProps {
  label: string;
  percent: number;
  countLabel?: string;
  color?: 'violet' | 'teal' | 'orchid' | 'warn' | 'muted';
  icon?: ReactNode;
  className?: string;
}

const FILL_CLASSES: Record<'violet' | 'teal' | 'orchid' | 'warn' | 'muted', string> = {
  violet: 'bg-series-violet',
  teal: 'bg-series-teal',
  orchid: 'bg-series-orchid',
  warn: 'bg-warn',
  muted: 'bg-fg-secondary',
};

export function ProportionalBar({
  label,
  percent,
  countLabel,
  color = 'violet',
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
          <span className="truncate">{label}</span>
        </span>
        <span className="type-mono-sm shrink-0 text-fg-secondary">
          {countLabel ?? `${Math.round(clamped)}%`}
        </span>
      </div>
      <div className="h-2 w-full overflow-hidden rounded-full bg-input">
        <div
          className={cn('h-full rounded-full transition-[width] duration-200 ease-out', FILL_CLASSES[color])}
          style={{ width: `${clamped}%` }}
        />
      </div>
    </div>
  );
}
