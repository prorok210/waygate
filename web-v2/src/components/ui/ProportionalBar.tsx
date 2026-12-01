import type { ReactNode } from 'react';
import { cn } from '../../lib/cn';

export interface ProportionalBarProps {
  label: string;
  percent: number;
  countLabel?: string;
  color?: 'violet' | 'teal' | 'orchid' | 'warn' | 'muted';
  icon?: ReactNode;
  className?: string;
}

const FILL_CLASSES: Record<'violet' | 'teal' | 'orchid' | 'warn' | 'muted', string> = {
  violet: 'bg-[#8B6EFF]',
  teal: 'bg-[#4FD1C5]',
  orchid: 'bg-[#D67BE8]',
  warn: 'bg-[#FBBF24]',
  muted: 'bg-[#A0A4B8]',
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
        <span className="type-table inline-flex min-w-0 items-center gap-1.5 text-[#F8FAFC]">
          {icon ? (
            <span className="inline-flex shrink-0 items-center text-[#A0A4B8]" aria-hidden="true">
              {icon}
            </span>
          ) : null}
          <span className="truncate">{label}</span>
        </span>
        <span className="type-mono-sm shrink-0 text-[#A0A4B8]">
          {countLabel ?? `${Math.round(clamped)}%`}
        </span>
      </div>
      <div className="h-2 w-full overflow-hidden rounded-full bg-[#0D0D14]">
        <div
          className={cn('h-full rounded-full transition-[width] duration-200 ease-out', FILL_CLASSES[color])}
          style={{ width: `${clamped}%` }}
        />
      </div>
    </div>
  );
}
