import { useMemo, useState } from 'react';
import type { ReactNode } from 'react';
import { cn } from '@/common/cn';

export type RingGaugeColor = 'violet' | 'teal' | 'orchid' | 'info' | 'ok' | 'warn' | 'crit' | 'muted';

export interface RingGaugeSlice {
  id: string;
  label: string;
  value: number;
  color: RingGaugeColor;
  icon?: ReactNode;
}

export interface RingGaugeProps {
  centerValue: string | number;
  centerLabel: string;
  slices: RingGaugeSlice[];
  size?: number;
  strokeWidth?: number;
  compact?: boolean;
  interactive?: boolean;
  onSliceClick?: (slice: RingGaugeSlice) => void;
  className?: string;
}

const STROKE_VAR: Record<RingGaugeColor, string> = {
  violet: 'var(--color-series-violet)',
  teal: 'var(--color-series-teal)',
  orchid: 'var(--color-series-orchid)',
  info: 'var(--color-info)',
  ok: 'var(--color-ok)',
  warn: 'var(--color-warn)',
  crit: 'var(--color-crit)',
  muted: 'var(--color-fg-muted)',
};

const DOT_BG: Record<RingGaugeColor, string> = {
  violet: 'bg-series-violet',
  teal: 'bg-series-teal',
  orchid: 'bg-series-orchid',
  info: 'bg-info',
  ok: 'bg-ok',
  warn: 'bg-warn',
  crit: 'bg-crit',
  muted: 'bg-fg-muted',
};

const ICON_TONE: Record<RingGaugeColor, string> = {
  violet: 'text-series-violet',
  teal: 'text-series-teal',
  orchid: 'text-series-orchid',
  info: 'text-info',
  ok: 'text-ok',
  warn: 'text-warn',
  crit: 'text-crit',
  muted: 'text-fg-muted',
};

const MAX_RING_SLICES = 5;

function normalizeSlices(slices: RingGaugeSlice[]): RingGaugeSlice[] {
  const sanitized = slices.map((slice) => ({
    ...slice,
    value: Number.isFinite(slice.value) ? Math.max(0, slice.value) : 0,
  }));

  if (sanitized.length <= MAX_RING_SLICES) {
    return sanitized;
  }

  const sorted = [...sanitized].sort((a, b) => b.value - a.value);
  const topFour = sorted.slice(0, MAX_RING_SLICES - 1);
  const otherValue = sorted.slice(MAX_RING_SLICES - 1).reduce((sum, s) => sum + s.value, 0);

  return [
    ...topFour,
    {
      id: 'other',
      label: 'Other',
      value: otherValue,
      color: 'muted',
    },
  ];
}

export function RingGauge({
  centerValue,
  centerLabel,
  slices,
  size = 128,
  strokeWidth = 15,
  compact = false,
  interactive = true,
  onSliceClick,
  className,
}: RingGaugeProps) {
  const [hoveredId, setHoveredId] = useState<string | null>(null);

  const normalizedSlices = useMemo(() => normalizeSlices(slices), [slices]);

  const total = useMemo(
    () => normalizedSlices.reduce((sum, slice) => sum + slice.value, 0),
    [normalizedSlices],
  );

  const center = size / 2;
  const radius = Math.max(12, center - strokeWidth / 2 - 4);
  const circumference = 2 * Math.PI * radius;

  const nonZeroSlices = normalizedSlices.filter((slice) => slice.value > 0);
  const gapPx = nonZeroSlices.length > 1 ? 3 : 0;

  const segments = useMemo(() => {
    if (total <= 0) return [];
    let offset = 0;
    return nonZeroSlices.map((slice) => {
      const rawLength = (slice.value / total) * circumference;
      const drawLength = Math.max(0, rawLength - gapPx);
      const seg = {
        ...slice,
        dasharray: `${drawLength.toFixed(2)} ${(circumference - drawLength).toFixed(2)}`,
        dashoffset: -offset,
      };
      offset += rawLength;
      return seg;
    });
  }, [circumference, gapPx, nonZeroSlices, total]);

  return (
    <div className={cn('flex items-center', compact ? 'gap-3' : 'flex-wrap gap-4', className)}>
      <div className="relative shrink-0" style={{ width: size, height: size }}>
        <svg
          width={size}
          height={size}
          viewBox={`0 0 ${size} ${size}`}
          role="img"
          aria-label={`${centerValue} ${centerLabel}: ${normalizedSlices.map((s) => `${s.label} ${s.value}`).join(', ')}`}
        >
          <circle
            cx={center}
            cy={center}
            r={radius}
            fill="none"
            stroke="var(--color-elevated)"
            strokeWidth={strokeWidth}
          />
          <g transform={`rotate(-90 ${center} ${center})`}>
            {segments.map((seg) => {
              const isHighlighted = interactive && hoveredId === seg.id;
              const isDimmed = interactive && hoveredId !== null && hoveredId !== seg.id;
              return (
                <circle
                  key={seg.id}
                  data-testid={`ring-slice-${seg.id}`}
                  cx={center}
                  cy={center}
                  r={radius}
                  fill="none"
                  stroke={STROKE_VAR[seg.color]}
                  strokeWidth={isHighlighted ? strokeWidth + 2 : strokeWidth}
                  strokeDasharray={seg.dasharray}
                  strokeDashoffset={seg.dashoffset}
                  strokeLinecap="butt"
                  opacity={isDimmed ? 0.35 : 1}
                />
              );
            })}
          </g>
        </svg>

        <div className="pointer-events-none absolute inset-0 flex flex-col items-center justify-center text-center">
          <span
            className={cn(
              'num leading-none text-fg',
              compact ? 'font-display text-[0.875rem] font-bold' : 'type-kpi text-[1.5rem]',
            )}
          >
            {centerValue}
          </span>
          {!compact ? <span className="type-meta mt-0.5 text-fg-muted">{centerLabel}</span> : null}
        </div>
      </div>

      <ul
        className={cn('flex flex-1 flex-col', compact ? 'min-w-0 gap-1' : 'min-w-[140px] gap-1.5')}
        aria-label={`${centerLabel} breakdown`}
      >
        {normalizedSlices.map((slice) => {
          const isHighlighted = interactive && hoveredId === slice.id;
          const rowContent = (
            <>
              <span className="flex min-w-0 items-center gap-1.5">
                {slice.icon ? (
                  <span
                    className={cn('inline-flex shrink-0 items-center', ICON_TONE[slice.color])}
                    aria-hidden="true"
                  >
                    {slice.icon}
                  </span>
                ) : (
                  <span
                    className={cn('size-2 shrink-0 rounded-full', DOT_BG[slice.color])}
                    aria-hidden="true"
                  />
                )}
                <span
                  title={slice.label}
                  className={cn(
                    'truncate',
                    compact ? 'text-[0.75rem] text-fg-secondary' : 'type-table text-fg',
                  )}
                >
                  {slice.label}
                </span>
              </span>
              <span className="type-mono-sm shrink-0 whitespace-nowrap text-fg">{slice.value}</span>
            </>
          );

          return (
            <li key={slice.id}>
              {interactive ? (
                <button
                  type="button"
                  onClick={onSliceClick ? () => onSliceClick(slice) : undefined}
                  onMouseEnter={() => setHoveredId(slice.id)}
                  onMouseLeave={() => setHoveredId(null)}
                  onFocus={() => setHoveredId(slice.id)}
                  onBlur={() => setHoveredId(null)}
                  className={cn(
                    'waygate-touch-target flex w-full items-center justify-between gap-2 rounded-sm px-1.5 py-1 text-left transition-[background-color] duration-150 ease-out',
                    onSliceClick && 'cursor-pointer',
                    isHighlighted ? 'bg-white/6' : 'hover:bg-white/4',
                  )}
                >
                  {rowContent}
                </button>
              ) : (
                <div className="flex w-full items-center justify-between gap-2 text-left">{rowContent}</div>
              )}
            </li>
          );
        })}
      </ul>
    </div>
  );
}
