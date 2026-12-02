import { cn } from '@/common/cn';

export type LiveDotTone = 'ok' | 'info' | 'purple' | 'warn' | 'crit' | 'accent' | 'muted';

export interface LiveDotProps {
  tone?: LiveDotTone;
  live?: boolean;
  size?: 'sm' | 'md';
  className?: string;
}

const DOT_TONE_CLASS: Record<LiveDotTone, string> = {
  ok: 'wg-live-dot-ok',
  info: 'wg-live-dot-info',
  purple: 'wg-live-dot-purple',
  warn: 'wg-live-dot-warn',
  crit: 'wg-live-dot-crit',
  accent: 'wg-live-dot-accent',
  muted: 'wg-live-dot-muted',
};

const DOT_SIZE_CLASS: Record<'sm' | 'md', string> = {
  sm: 'size-[7px]',
  md: 'size-2',
};

/**
 * Glowing semantic status dot matching the Obsidian Indigo indicator style,
 * with optional animated live radar pulse for active servers/streams.
 */
export function LiveDot({ tone = 'muted', live = false, size = 'sm', className }: LiveDotProps) {
  return (
    <span
      aria-hidden="true"
      data-live={live ? 'true' : undefined}
      data-tone={tone}
      className={cn(
        'wg-live-dot',
        DOT_SIZE_CLASS[size],
        DOT_TONE_CLASS[tone],
        live && 'wg-live-dot-pulse',
        className,
      )}
    />
  );
}
