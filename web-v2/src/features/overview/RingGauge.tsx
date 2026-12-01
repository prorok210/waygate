import { useMemo, useState } from 'react';
import type { ReactNode } from 'react';
import { cn } from '../../lib/cn';

export type RingGaugeColor = 'violet' | 'teal' | 'orchid' | 'ok' | 'warn' | 'crit' | 'muted';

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
  className?: string;
}

const STROKE_HEX: Record<RingGaugeColor, string> = {
  violet: '#8B6EFF',
  teal: '#4FD1C5',
  orchid: '#D67BE8',
  ok: '#34D399',
  warn: '#FBBF24',
  crit: '#F87171',
  muted: '#8B8FA3',
};

const DOT_BG: Record<RingGaugeColor, string> = {
  violet: 'bg-[#8B6EFF]',
  teal: 'bg-[#4FD1C5]',
  orchid: 'bg-[#D67BE8]',
  ok: 'bg-[#34D399]',
  warn: 'bg-[#FBBF24]',
  crit: 'bg-[#F87171]',
  muted: 'bg-[#8B8FA3]',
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
    <div className={cn('flex flex-wrap items-center gap-4', className)}>
      <div className="relative shrink-0" style={{ width: size, height: size }}>
        <svg
          width={size}
          height={size}
          viewBox={`0 0 ${size} ${size}`}
          role="img"
          aria-label={`${centerValue} ${centerLabel}: ${normalizedSlices.map((s) => `${s.label} ${s.value}`).join(', ')}`}
        >
          <circle cx={center} cy={center} r={radius} fill="none" stroke="#171721" strokeWidth={strokeWidth} />
          <g transform={`rotate(-90 ${center} ${center})`}>
            {segments.map((seg) => {
              const isHighlighted = hoveredId === seg.id;
              const isDimmed = hoveredId !== null && hoveredId !== seg.id;
              return (
                <circle
                  key={seg.id}
                  data-testid={`ring-slice-${seg.id}`}
                  cx={center}
                  cy={center}
                  r={radius}
                  fill="none"
                  stroke={STROKE_HEX[seg.color]}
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
          <span className="type-kpi num text-[1.5rem] leading-none text-[#F8FAFC]">{centerValue}</span>
          <span className="type-meta mt-0.5 text-[#8B8FA3]">{centerLabel}</span>
        </div>
      </div>

      <ul className="flex min-w-[140px] flex-1 flex-col gap-1.5" aria-label={`${centerLabel} breakdown`}>
        {normalizedSlices.map((slice) => {
          const isHighlighted = hoveredId === slice.id;
          return (
            <li key={slice.id}>
              <button
                type="button"
                onMouseEnter={() => setHoveredId(slice.id)}
                onMouseLeave={() => setHoveredId(null)}
                onFocus={() => setHoveredId(slice.id)}
                onBlur={() => setHoveredId(null)}
                className={cn(
                  'flex w-full items-center justify-between gap-2 rounded-[8px] px-2 py-1 text-left transition-[background-color] duration-150 ease-out',
                  isHighlighted ? 'bg-white/6' : 'hover:bg-white/4',
                )}
              >
                <span className="flex min-w-0 items-center gap-2">
                  <span
                    className={cn('size-2 shrink-0 rounded-full', DOT_BG[slice.color])}
                    aria-hidden="true"
                  />
                  {slice.icon ? (
                    <span className="inline-flex shrink-0 items-center text-[#A0A4B8]" aria-hidden="true">
                      {slice.icon}
                    </span>
                  ) : null}
                  <span className="type-table truncate text-[#F8FAFC]">{slice.label}</span>
                </span>
                <span className="type-mono-sm shrink-0 text-[#A0A4B8]">{slice.value}</span>
              </button>
            </li>
          );
        })}
      </ul>
    </div>
  );
}
