import { useMemo, useState } from 'react';
import type { ReactNode } from 'react';
import { cn } from '@/common/cn';

export type RingGaugeColor = 'violet' | 'teal' | 'orchid' | 'info' | 'ok' | 'warn' | 'crit' | 'muted';

export type RingGaugeSize = 'sm' | 'md' | 'lg';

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
  subtitle?: string;
  slices?: RingGaugeSlice[];
  percent?: number;
  tone?: RingGaugeColor;
  autoEscalate?: boolean;
  sizeVariant?: RingGaugeSize;
  size?: number;
  strokeWidth?: number;
  compact?: boolean;
  showLegend?: boolean;
  layout?: 'row' | 'column';
  interactive?: boolean;
  onSliceClick?: (slice: RingGaugeSlice) => void;
  className?: string;
}

const SIZE_PRESETS: Record<RingGaugeSize, { size: number; strokeWidth: number }> = {
  sm: { size: 84, strokeWidth: 8 },
  md: { size: 116, strokeWidth: 10 },
  lg: { size: 140, strokeWidth: 12 },
};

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

function resolveDialTone(percent: number, baseTone: RingGaugeColor, autoEscalate: boolean): RingGaugeColor {
  if (!autoEscalate) return baseTone;
  if (percent >= 90) return 'crit';
  if (percent >= 75) return 'warn';
  return baseTone;
}

function getCenterValueSizeClass(resolvedSize: number, compact: boolean): string {
  if (compact || resolvedSize <= 88) {
    return 'font-display text-[0.9375rem] font-bold';
  }
  if (resolvedSize <= 124) {
    return 'font-display text-[1.25rem] font-bold tracking-[-0.02em]';
  }
  return 'font-display text-[1.5rem] font-bold tracking-[-0.025em]';
}

export function RingGauge({
  centerValue,
  centerLabel,
  subtitle,
  slices = [],
  percent,
  tone = 'teal',
  autoEscalate = false,
  sizeVariant,
  size,
  strokeWidth,
  compact = false,
  showLegend,
  layout,
  interactive = true,
  onSliceClick,
  className,
}: RingGaugeProps) {
  const [hoveredId, setHoveredId] = useState<string | null>(null);

  const isDialMode = percent !== undefined;
  const preset = sizeVariant ? SIZE_PRESETS[sizeVariant] : undefined;
  const resolvedSize = size ?? preset?.size ?? (isDialMode ? 128 : 120);
  const resolvedStrokeWidth = strokeWidth ?? preset?.strokeWidth ?? (isDialMode ? 11 : 12);

  const normalizedSlices = useMemo(() => normalizeSlices(slices), [slices]);

  const total = useMemo(
    () => normalizedSlices.reduce((sum, slice) => sum + slice.value, 0),
    [normalizedSlices],
  );

  const clampedPercent = isDialMode ? Math.max(0, Math.min(100, Number.isFinite(percent) ? percent : 0)) : 0;
  const resolvedDialTone = isDialMode ? resolveDialTone(clampedPercent, tone, autoEscalate) : tone;

  const center = resolvedSize / 2;
  const radius = Math.max(12, center - resolvedStrokeWidth / 2 - 4);
  const circumference = 2 * Math.PI * radius;

  const dialDrawLength = isDialMode ? (clampedPercent / 100) * circumference : 0;
  const dialDasharray = `${dialDrawLength.toFixed(2)} ${(circumference - dialDrawLength).toFixed(2)}`;

  const nonZeroSlices = normalizedSlices.filter((slice) => slice.value > 0);
  const gapPx = nonZeroSlices.length > 1 ? 3 : 0;

  const segments = useMemo(() => {
    if (isDialMode || total <= 0) return [];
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
  }, [circumference, gapPx, isDialMode, nonZeroSlices, total]);

  const shouldShowLegend = showLegend ?? (!isDialMode && normalizedSlices.length > 0);
  const resolvedLayout = layout ?? (shouldShowLegend ? 'row' : 'column');

  const ariaLabel = isDialMode
    ? `${centerLabel}: ${centerValue}${subtitle ? `, ${subtitle}` : ''}`
    : `${centerValue} ${centerLabel}: ${normalizedSlices.map((s) => `${s.label} ${s.value}`).join(', ')}`;

  const innerBezelRadius = Math.max(2, radius - resolvedStrokeWidth / 2);
  const outerBezelRadius = radius + resolvedStrokeWidth / 2;

  return (
    <div
      className={cn(
        'flex items-center',
        resolvedLayout === 'column'
          ? 'flex-col justify-center gap-2 text-center'
          : compact
            ? 'gap-3'
            : 'flex-wrap gap-4',
        className,
      )}
    >
      <div className="relative shrink-0" style={{ width: resolvedSize, height: resolvedSize }}>
        <svg
          width={resolvedSize}
          height={resolvedSize}
          viewBox={`0 0 ${resolvedSize} ${resolvedSize}`}
          role="img"
          aria-label={ariaLabel}
        >
          <circle
            cx={center}
            cy={center}
            r={radius}
            fill="none"
            stroke="var(--color-input)"
            strokeWidth={resolvedStrokeWidth}
          />
          <circle
            cx={center}
            cy={center}
            r={outerBezelRadius}
            fill="none"
            stroke="var(--color-line-hairline)"
            strokeWidth={1}
          />
          <circle
            cx={center}
            cy={center}
            r={innerBezelRadius}
            fill="none"
            stroke="var(--color-line-divider)"
            strokeWidth={1}
          />
          <g transform={`rotate(-90 ${center} ${center})`}>
            {isDialMode ? (
              clampedPercent > 0 ? (
                <>
                  <circle
                    cx={center}
                    cy={center}
                    r={radius}
                    fill="none"
                    stroke={STROKE_VAR[resolvedDialTone]}
                    strokeWidth={resolvedStrokeWidth + 5}
                    strokeDasharray={dialDasharray}
                    strokeLinecap="round"
                    opacity={0.14}
                  />
                  <circle
                    data-testid="ring-dial-arc"
                    data-tone={resolvedDialTone}
                    cx={center}
                    cy={center}
                    r={radius}
                    fill="none"
                    stroke={STROKE_VAR[resolvedDialTone]}
                    strokeWidth={resolvedStrokeWidth}
                    strokeDasharray={dialDasharray}
                    strokeLinecap="round"
                    className="transition-[stroke-dasharray,opacity] duration-300 ease-out"
                  />
                </>
              ) : null
            ) : (
              segments.map((seg) => {
                const isHighlighted = interactive && hoveredId === seg.id;
                const isDimmed = interactive && hoveredId !== null && hoveredId !== seg.id;
                const isSingleArc = segments.length === 1;
                return (
                  <circle
                    key={seg.id}
                    data-testid={`ring-slice-${seg.id}`}
                    cx={center}
                    cy={center}
                    r={radius}
                    fill="none"
                    stroke={STROKE_VAR[seg.color]}
                    strokeWidth={isHighlighted ? resolvedStrokeWidth + 2 : resolvedStrokeWidth}
                    strokeDasharray={seg.dasharray}
                    strokeDashoffset={seg.dashoffset}
                    strokeLinecap={isSingleArc ? 'round' : 'butt'}
                    opacity={isDimmed ? 0.35 : 1}
                    className="transition-[stroke-width,opacity] duration-150 ease-out"
                  />
                );
              })
            )}
          </g>
        </svg>

        <div className="pointer-events-none absolute inset-0 flex flex-col items-center justify-center px-2 text-center">
          <span className={cn('num leading-none text-fg', getCenterValueSizeClass(resolvedSize, compact))}>
            {centerValue}
          </span>
          {!compact || isDialMode ? (
            <span
              className={cn(
                'mt-1 max-w-full truncate leading-tight',
                isDialMode
                  ? 'text-[0.6875rem] font-semibold uppercase tracking-[0.04em] text-fg-secondary'
                  : 'type-meta text-fg-muted',
              )}
            >
              {centerLabel}
            </span>
          ) : null}
        </div>
      </div>

      {subtitle && resolvedLayout === 'column' ? (
        <span className="type-meta max-w-full truncate text-fg-secondary">{subtitle}</span>
      ) : null}

      {shouldShowLegend ? (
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
                      isHighlighted ? 'bg-elevated' : 'hover:bg-elevated/60',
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
      ) : null}
    </div>
  );
}
