import { cn } from '../../lib/cn';

export interface InsetMiniTileProps {
  label: string;
  value: string;
  secondary?: string;
  tone?: 'default' | 'ok' | 'warn' | 'crit';
  className?: string;
}

const VALUE_TONE_CLASSES: Record<'default' | 'ok' | 'warn' | 'crit', string> = {
  default: 'text-[#F8FAFC]',
  ok: 'text-[#34D399]',
  warn: 'text-[#FBBF24]',
  crit: 'text-[#F87171]',
};

export function InsetMiniTile({ label, value, secondary, tone = 'default', className }: InsetMiniTileProps) {
  return (
    <div
      className={cn(
        'flex min-w-0 flex-col gap-1 rounded-[12px] border border-white/6 bg-[#0D0D14] px-3 py-2.5',
        className,
      )}
    >
      <span className="type-meta truncate text-[#A0A4B8]">{label}</span>
      <div className="flex min-w-0 flex-wrap items-baseline justify-between gap-x-2 gap-y-0.5">
        <span className={cn('type-heading-display num truncate', VALUE_TONE_CLASSES[tone])}>{value}</span>
        {secondary ? (
          <span className="type-mono-sm max-w-full truncate text-[#8B8FA3]">{secondary}</span>
        ) : null}
      </div>
    </div>
  );
}
