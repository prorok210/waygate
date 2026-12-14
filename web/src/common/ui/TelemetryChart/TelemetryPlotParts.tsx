import { cn } from '@/common/cn';
import { classifySignedDelta } from '@/common/format';
import { formatChartAxisTimestamp, formatChartTooltipTimestamp } from './telemetryMath';
import type { SeriesStats, TelemetryRange } from './telemetryMath';
import type { TelemetrySecondaryColor } from './telemetryTypes';

const SECONDARY_READOUT_TEXT_CLASS: Record<TelemetrySecondaryColor, string> = {
  ok: 'text-ok',
  teal: 'text-series-teal',
  purple: 'text-series-violet',
};

export interface ActiveTelemetryPoint {
  ts: number;
  val: number | null;
  secVal: number | null;
  total: number | null;
  delta: number | null;
  isPeak: boolean;
  inGap: boolean;
}

export interface ObsidianReadoutCardProps {
  point: ActiveTelemetryPoint;
  range: TelemetryRange;
  peakLabel: string;
  vsAvgLabel: string;
  noSampleLabel: string;
  effectiveShowSecondary: boolean;
  valueFormatter: (val: number) => string;
  totalFormatter: (total: number) => string;
  deltaFormatter: (delta: number) => string;
  className?: string;
}

export function ObsidianReadoutCard({
  point,
  range,
  peakLabel,
  vsAvgLabel,
  noSampleLabel,
  effectiveShowSecondary,
  valueFormatter,
  totalFormatter,
  deltaFormatter,
  className,
}: ObsidianReadoutCardProps) {
  const { ts, val, secVal, total, delta, isPeak, inGap } = point;
  const showGap = inGap || (val === null && (!effectiveShowSecondary || secVal === null));
  const deltaSummary = classifySignedDelta(delta, deltaFormatter);

  return (
    <div
      data-testid="telemetry-chart-tooltip"
      aria-live="polite"
      className={cn(
        'pointer-events-none flex flex-wrap items-center justify-between gap-x-3 gap-y-1 rounded-sm bg-input/70 px-2.5 py-1',
        className,
      )}
    >
      <div className="flex flex-wrap items-center gap-2">
        <span className="type-mono-sm text-fg-secondary">
          {formatChartTooltipTimestamp(ts, range)}
          {!showGap && isPeak ? ` · ${peakLabel}` : ''}
        </span>
        {showGap ? (
          <span className="type-mono-sm text-fg-muted">{noSampleLabel}</span>
        ) : (
          <>
            {val !== null ? (
              <span className="type-mono-sm font-semibold text-fg">{valueFormatter(val)}</span>
            ) : null}
            {total !== null && Number.isFinite(total) && total > 0 ? (
              <span className="type-mono-sm text-fg-secondary">/ {totalFormatter(total)}</span>
            ) : null}
            {effectiveShowSecondary && secVal !== null ? (
              <span className="type-mono-sm text-series-teal">/ {valueFormatter(secVal)}</span>
            ) : null}
          </>
        )}
      </div>
      {!showGap && deltaSummary !== null ? (
        <span
          className={cn(
            'type-mono-sm shrink-0 font-medium whitespace-nowrap',
            deltaSummary.direction === 'down' ? 'text-crit' : 'text-ok',
          )}
        >
          {`${deltaSummary.direction === 'up' ? '↑ ' : deltaSummary.direction === 'down' ? '↓ ' : ''}${deltaSummary.text} ${vsAvgLabel}`}
        </span>
      ) : null}
    </div>
  );
}

export interface SvgTickProps {
  x?: number | string;
  y?: number | string;
  payload?: { value?: number | string };
}

export function XAxisTick({
  x = 0,
  y = 0,
  payload,
  xAxisTicks,
  range,
}: SvgTickProps & {
  xAxisTicks: readonly number[];
  range: TelemetryRange;
}) {
  const ts = Number(payload?.value ?? 0);
  const pos = xAxisTicks.indexOf(ts);
  const anchor =
    xAxisTicks.length <= 1
      ? 'middle'
      : pos === 0
        ? 'start'
        : pos === xAxisTicks.length - 1
          ? 'end'
          : 'middle';
  return (
    <text
      data-testid="telemetry-chart-xtick"
      x={Number(x)}
      y={Number(y) + 12}
      textAnchor={anchor}
      fill="var(--color-fg-muted)"
      fontSize={11}
      className="mono"
    >
      {formatChartAxisTimestamp(ts, range)}
    </text>
  );
}

export function YAxisTick({
  x = 0,
  y = 0,
  payload,
  axisFormatter,
}: SvgTickProps & { axisFormatter: (val: number) => string }) {
  const val = Number(payload?.value ?? 0);
  return (
    <text
      data-testid="telemetry-chart-ytick"
      x={Number(x) - 6}
      y={Number(y) + 4}
      textAnchor="end"
      fill="var(--color-fg-muted)"
      fontSize={11}
      className="mono"
    >
      {axisFormatter(val)}
    </text>
  );
}

export interface RefLineLabelViewBox {
  x?: number;
  y?: number;
  width?: number;
  height?: number;
}

export function AveragePillLabel({
  viewBox,
  text,
  pillWidth,
  alignRight = false,
}: {
  viewBox?: RefLineLabelViewBox;
  text: string;
  pillWidth: number;
  alignRight?: boolean;
}) {
  const baseX = typeof viewBox?.x === 'number' && Number.isFinite(viewBox.x) ? viewBox.x : 48;
  const baseY = typeof viewBox?.y === 'number' && Number.isFinite(viewBox.y) ? viewBox.y : 20;
  const plotWidth =
    typeof viewBox?.width === 'number' && Number.isFinite(viewBox.width) ? viewBox.width : null;
  const maxWidth = plotWidth !== null && plotWidth > 32 ? Math.min(pillWidth, plotWidth - 16) : pillWidth;
  const rectX =
    alignRight && plotWidth !== null ? Math.max(baseX + 8, baseX + plotWidth - maxWidth - 8) : baseX + 8;
  // When right-aligned near the top of the plot, place the pill below the dashed line to clear ObsidianReadoutCard.
  const rectY = alignRight && baseY - 22 < 52 ? baseY + 6 : Math.max(10, baseY - 22);

  return (
    <g data-testid="telemetry-chart-average" data-align={alignRight ? 'right' : 'left'}>
      <rect
        x={rectX}
        y={rectY}
        width={maxWidth}
        height={18}
        rx={4}
        fill="var(--color-input)"
        fillOpacity={0.88}
        stroke="none"
      />
      <text x={rectX + 8} y={rectY + 12} fill="var(--color-fg-secondary)" fontSize={10} className="mono">
        {text}
      </text>
    </g>
  );
}

export interface TelemetryCleanReadoutProps {
  range: TelemetryRange;
  primaryLabel: string;
  secondaryLabel: string | null;
  secondaryColor: TelemetrySecondaryColor;
  hasSecondaryData: boolean;
  effectiveShowPrimary: boolean;
  effectiveShowSecondary: boolean;
  stats: SeriesStats | null;
  secondaryStats: SeriesStats | null;
  displayedPoint: ActiveTelemetryPoint | null;
  isInspecting: boolean;
  avgShortLabel: string;
  peakLabel: string;
  noSampleLabel: string;
  valueFormatter: (val: number) => string;
  totalFormatter: (total: number) => string;
}

export function TelemetryCleanReadout({
  range,
  primaryLabel,
  secondaryLabel,
  secondaryColor,
  hasSecondaryData,
  effectiveShowPrimary,
  effectiveShowSecondary,
  stats,
  secondaryStats,
  displayedPoint,
  isInspecting,
  avgShortLabel,
  peakLabel,
  noSampleLabel,
  valueFormatter,
  totalFormatter,
}: TelemetryCleanReadoutProps) {
  if (isInspecting && displayedPoint) {
    const { ts, val, secVal, total, inGap } = displayedPoint;
    const showGap =
      inGap || ((!effectiveShowPrimary || val === null) && (!effectiveShowSecondary || secVal === null));
    const showPrimaryVal = effectiveShowPrimary && val !== null;
    const showSecondaryVal = hasSecondaryData && effectiveShowSecondary && secVal !== null;

    return (
      <div
        data-testid="telemetry-chart-tooltip"
        aria-live="polite"
        className="type-mono-sm num flex flex-wrap items-center justify-end gap-x-1.5 text-fg-secondary"
      >
        <span className="text-fg-muted">{formatChartTooltipTimestamp(ts, range)}</span>
        <span aria-hidden="true" className="text-fg-muted">
          {' · '}
        </span>
        {showGap ? (
          <span className="text-fg-muted">{noSampleLabel}</span>
        ) : hasSecondaryData ? (
          <>
            {showPrimaryVal ? (
              <span className="inline-flex items-baseline gap-1">
                <span className="text-fg-muted">{primaryLabel}</span>{' '}
                <span className="font-medium text-fg">{valueFormatter(val)}</span>
              </span>
            ) : null}
            {showPrimaryVal && showSecondaryVal ? (
              <span aria-hidden="true" className="text-fg-muted">
                {' · '}
              </span>
            ) : null}
            {showSecondaryVal ? (
              <span className="inline-flex items-baseline gap-1">
                <span className="text-fg-muted">{secondaryLabel}</span>{' '}
                <span className={cn('font-medium', SECONDARY_READOUT_TEXT_CLASS[secondaryColor])}>
                  {valueFormatter(secVal)}
                </span>
              </span>
            ) : null}
          </>
        ) : (
          <>
            {val !== null ? <span className="font-medium text-fg">{valueFormatter(val)}</span> : null}
            {total !== null && Number.isFinite(total) && total > 0 ? (
              <span className="text-fg-muted">{` / ${totalFormatter(total)}`}</span>
            ) : null}
          </>
        )}
      </div>
    );
  }

  if (hasSecondaryData) {
    if (effectiveShowPrimary && effectiveShowSecondary && stats && secondaryStats) {
      return (
        <div
          data-testid="telemetry-chart-summary"
          className="type-mono-sm num flex flex-wrap items-center justify-end gap-x-1.5 text-fg-muted"
        >
          <span>{avgShortLabel}</span>
          <span>
            {primaryLabel} <span className="text-fg-secondary">{valueFormatter(stats.avg)}</span>
          </span>
          <span aria-hidden="true">·</span>
          <span>
            {secondaryLabel} <span className="text-fg-secondary">{valueFormatter(secondaryStats.avg)}</span>
          </span>
        </div>
      );
    }
    if (effectiveShowPrimary && stats) {
      return (
        <div
          data-testid="telemetry-chart-summary"
          className="type-mono-sm num flex flex-wrap items-center justify-end gap-x-1.5 text-fg-muted"
        >
          <span>
            {primaryLabel} {avgShortLabel}{' '}
            <span className="text-fg-secondary">{valueFormatter(stats.avg)}</span>
          </span>
          <span aria-hidden="true">·</span>
          <span>
            {peakLabel} <span className="text-fg-secondary">{valueFormatter(stats.max)}</span>
          </span>
        </div>
      );
    }
    if (effectiveShowSecondary && secondaryStats) {
      return (
        <div
          data-testid="telemetry-chart-summary"
          className="type-mono-sm num flex flex-wrap items-center justify-end gap-x-1.5 text-fg-muted"
        >
          <span>
            {secondaryLabel} {avgShortLabel}{' '}
            <span className="text-fg-secondary">{valueFormatter(secondaryStats.avg)}</span>
          </span>
          <span aria-hidden="true">·</span>
          <span>
            {peakLabel} <span className="text-fg-secondary">{valueFormatter(secondaryStats.max)}</span>
          </span>
        </div>
      );
    }
    return null;
  }

  if (!stats) return null;

  return (
    <div
      data-testid="telemetry-chart-summary"
      className="type-mono-sm num flex flex-wrap items-center justify-end gap-x-1.5 text-fg-muted"
    >
      <span>
        {avgShortLabel} <span className="text-fg-secondary">{valueFormatter(stats.avg)}</span>
      </span>
      <span aria-hidden="true">·</span>
      <span>
        {peakLabel} <span className="text-fg-secondary">{valueFormatter(stats.max)}</span>
      </span>
    </div>
  );
}
