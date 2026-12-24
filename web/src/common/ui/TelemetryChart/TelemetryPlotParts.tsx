import { formatChartAxisTimestamp } from './telemetryMath';
import type { SeriesStats, TelemetryRange } from './telemetryMath';

export interface ActiveTelemetryPoint {
  ts: number;
  val: number | null;
  secVal: number | null;
  total: number | null;
  delta: number | null;
  isPeak: boolean;
  inGap: boolean;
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
  primaryLabel: string;
  secondaryLabel: string | null;
  hasSecondaryData: boolean;
  effectiveShowPrimary: boolean;
  effectiveShowSecondary: boolean;
  stats: SeriesStats | null;
  secondaryStats: SeriesStats | null;
  avgShortLabel: string;
  peakLabel: string;
  valueFormatter: (val: number) => string;
}

export function TelemetryCleanReadout({
  primaryLabel,
  secondaryLabel,
  hasSecondaryData,
  effectiveShowPrimary,
  effectiveShowSecondary,
  stats,
  secondaryStats,
  avgShortLabel,
  peakLabel,
  valueFormatter,
}: TelemetryCleanReadoutProps) {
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

export function TelemetryCrosshairLayer({
  point,
  crosshairX,
  plotTop,
  plotBottom,
  primaryStroke,
  secondaryStroke,
  effectiveShowPrimary,
  effectiveShowSecondary,
  reducedMotion,
  yScale,
}: {
  point: ActiveTelemetryPoint;
  crosshairX: number;
  plotTop: number;
  plotBottom: number;
  primaryStroke: string;
  secondaryStroke: string;
  effectiveShowPrimary: boolean;
  effectiveShowSecondary: boolean;
  reducedMotion: boolean;
  yScale: (val: number) => number;
}) {
  return (
    <>
      <line
        x1={crosshairX}
        x2={crosshairX}
        y1={plotTop}
        y2={plotBottom}
        stroke="var(--color-focus-ring)"
        strokeOpacity={0.55}
        strokeWidth={1}
        strokeDasharray="3 3"
      />
      {!point.inGap && point.secVal !== null && effectiveShowSecondary ? (
        <circle
          cx={crosshairX}
          cy={yScale(point.secVal)}
          r={4}
          fill="var(--color-canvas)"
          stroke={secondaryStroke}
          strokeWidth={2}
        />
      ) : null}
      {!point.inGap && point.val !== null && effectiveShowPrimary ? (
        <circle
          cx={crosshairX}
          cy={yScale(point.val)}
          r={reducedMotion ? 4.5 : 5}
          fill="var(--color-canvas)"
          stroke={primaryStroke}
          strokeWidth={2}
        />
      ) : null}
    </>
  );
}

export function TelemetryReferenceLine({
  plotLeft,
  plotTop,
  plotWidth,
  y,
  label,
  tone,
}: {
  plotLeft: number;
  plotTop: number;
  plotWidth: number;
  y: number;
  label: string;
  tone?: 'muted' | 'warn' | 'info';
}) {
  const stroke =
    tone === 'warn' ? 'var(--color-warn)' : tone === 'info' ? 'var(--color-info)' : 'var(--color-fg-muted)';
  return (
    <g data-testid="telemetry-chart-reference-line">
      <line
        x1={plotLeft}
        x2={plotLeft + plotWidth}
        y1={y}
        y2={y}
        stroke={stroke}
        strokeOpacity={0.75}
        strokeWidth={1}
        strokeDasharray="5 3"
      />
      <text
        x={plotLeft + plotWidth - 4}
        y={Math.max(plotTop + 10, y - 5)}
        textAnchor="end"
        fill={stroke}
        fontSize={10}
        className="mono"
      >
        {label}
      </text>
    </g>
  );
}
