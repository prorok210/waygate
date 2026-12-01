import { cn } from '@/common/cn';

export interface InsetMiniTileProps {
  label: string;
  value: string;
  secondary?: string;
  tone?: 'default' | 'ok' | 'warn' | 'crit';
  className?: string;
}

const VALUE_TONE_CLASSES: Record<'default' | 'ok' | 'warn' | 'crit', string> = {
  default: 'text-fg',
  ok: 'text-ok',
  warn: 'text-warn',
  crit: 'text-crit',
};

export function InsetMiniTile({ label, value, secondary, tone = 'default', className }: InsetMiniTileProps) {
  return (
    <div
      className={cn(
        'flex min-w-0 flex-col gap-1 rounded-md border border-line-divider bg-input px-3 py-2.5',
        className,
      )}
    >
      <span className="type-meta truncate text-fg-secondary">{label}</span>
      <div className="flex min-w-0 flex-wrap items-baseline justify-between gap-x-2 gap-y-0.5">
        <span className={cn('type-heading-display num truncate', VALUE_TONE_CLASSES[tone])}>{value}</span>
        {secondary ? (
          <span className="type-mono-sm max-w-full truncate text-fg-muted">{secondary}</span>
        ) : null}
      </div>
    </div>
  );
}
