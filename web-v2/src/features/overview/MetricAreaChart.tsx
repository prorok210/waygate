import { useId, useMemo, useRef, useState } from 'react';
import type { KeyboardEvent, PointerEvent, ReactNode } from 'react';
import type { MetricPointDTO, TimeseriesRange } from '../../api/types';
import { BentoDrillButton, Button, InlineAlertBanner, Skeleton } from '../../components/ui';
import { useReducedMotion } from '../../hooks/useReducedMotion';
import { cn } from '../../lib/cn';
import {
  buildSmoothSvgPath,
  computeSeriesStats,
  extractMetricSeries,
  formatMetricValue,
  formatUtcTime,
} from './telemetryUtils';
import type { TelemetryMetricKey } from './telemetryUtils';

export interface MetricAreaChartTab {
  id: TelemetryMetricKey;
  label: string;
}

export interface MetricAreaChartProps {
  title?: string;
  nodeName?: string;
  nodeSelector?: ReactNode;
  points: MetricPointDTO[];
  metric?: TelemetryMetricKey;
  defaultMetric?: TelemetryMetricKey;
  onMetricChange?: (metric: TelemetryMetricKey) => void;
  tabs?: MetricAreaChartTab[];
  range?: TimeseriesRange;
  onRangeChange?: (range: TimeseriesRange) => void;
  headlineValue?: string;
  headlineUnit?: string;
  baselineLabel?: string;
  baselineValue?: number;
  drillTo?: string;
  drillLabel?: string;
  showXrayStrip?: boolean;
  height?: number;
  loading?: boolean;
  error?: string | null;
  onRetry?: () => void;
  className?: string;
}

const DEFAULT_TABS: MetricAreaChartTab[] = [
  { id: 'throughput', label: 'Throughput' },
  { id: 'cpu', label: 'CPU %' },
  { id: 'ram', label: 'RAM' },
  { id: 'users', label: 'Active Users' },
];

const RANGE_OPTIONS: TimeseriesRange[] = ['1h', '6h', '24h', '7d'];

const SVG_WIDTH = 640;
const PAD_LEFT = 46;
const PAD_RIGHT = 14;
const PAD_TOP = 16;
const PAD_BOTTOM = 26;

export function MetricAreaChart({
  title = 'Cluster Telemetry',
  nodeName,
  nodeSelector,
  points,
  metric: controlledMetric,
  defaultMetric = 'throughput',
  onMetricChange,
  tabs = DEFAULT_TABS,
  range,
  onRangeChange,
  headlineValue,
  headlineUnit,
  baselineLabel = '24h Baseline',
  baselineValue: baselineOverride,
  drillTo,
  drillLabel = 'Inspect telemetry detail',
  showXrayStrip = true,
  height = 220,
  loading = false,
  error = null,
  onRetry,
  className,
}: MetricAreaChartProps) {
  const uid = useId().replace(/:/g, '');
  const reducedMotion = useReducedMotion();

  const [internalMetric, setInternalMetric] = useState<TelemetryMetricKey>(defaultMetric);
  const activeMetric = controlledMetric ?? internalMetric;
  const [prevMetric, setPrevMetric] = useState<TelemetryMetricKey>(activeMetric);

  const [showPrimary, setShowPrimary] = useState(true);
  const [showSecondary, setShowSecondary] = useState(true);
  const [scrubIndex, setScrubIndex] = useState<number | null>(null);
  const [showTable, setShowTable] = useState(false);

  const tabRefs = useRef<(HTMLButtonElement | null)[]>([]);

  if (prevMetric !== activeMetric) {
    setPrevMetric(activeMetric);
    setShowPrimary(true);
    setShowSecondary(true);
    setScrubIndex(null);
  }

  const primaryGradId = `wg-area-primary-${uid}`;
  const secondaryGradId = `wg-area-secondary-${uid}`;
  const hatchPatternId = `wg-peak-hatch-${uid}`;
  const plotClipId = `wg-plot-clip-${uid}`;

  const handleSelectMetric = (next: TelemetryMetricKey) => {
    setScrubIndex(null);
    setShowPrimary(true);
    setShowSecondary(true);
    if (controlledMetric === undefined) {
      setInternalMetric(next);
    }
    onMetricChange?.(next);
  };

  const series = useMemo(() => extractMetricSeries(points, activeMetric), [points, activeMetric]);
  const primaryStats = useMemo(() => computeSeriesStats(series.primaryValues), [series.primaryValues]);
  const hasSecondarySeries = series.secondaryValues !== null;
  const effectiveShowPrimary = hasSecondarySeries ? showPrimary : true;
  const effectiveShowSecondary = hasSecondarySeries ? showSecondary : false;

  const effectiveBaseline =
    baselineOverride !== undefined && Number.isFinite(baselineOverride)
      ? baselineOverride
      : (primaryStats?.avg ?? 0);

  const plotWidth = SVG_WIDTH - PAD_LEFT - PAD_RIGHT;
  const svgHeight = Math.max(160, height);
  const plotBottom = svgHeight - PAD_BOTTOM;
  const plotHeight = plotBottom - PAD_TOP;

  const yMax = useMemo(() => {
    let maxVal = 0;
    for (let i = 0; i < series.primaryValues.length; i += 1) {
      const pVal = series.primaryValues[i] ?? 0;
      if (effectiveShowPrimary && pVal > maxVal) {
        maxVal = pVal;
      }
      const sVal = series.secondaryValues?.[i] ?? 0;
      if (effectiveShowSecondary && series.secondaryValues && sVal > maxVal) {
        maxVal = sVal;
      }
    }
    if (effectiveBaseline > maxVal) {
      maxVal = effectiveBaseline;
    }
    if (activeMetric === 'cpu' || activeMetric === 'ram') {
      return Math.max(100, Math.ceil(maxVal / 25) * 25);
    }
    if (maxVal <= 0) return 10;
    return maxVal * 1.18;
  }, [
    activeMetric,
    effectiveBaseline,
    effectiveShowPrimary,
    effectiveShowSecondary,
    series.primaryValues,
    series.secondaryValues,
  ]);

  const chartGeometry = useMemo(() => {
    const n = series.primaryValues.length;
    if (n === 0) {
      return null;
    }

    const toX = (idx: number): number => {
      if (n === 1) return PAD_LEFT + plotWidth / 2;
      return PAD_LEFT + (idx / (n - 1)) * plotWidth;
    };

    const toY = (val: number): number => {
      const ratio = yMax > 0 ? Math.max(0, Math.min(1, val / yMax)) : 0;
      return plotBottom - ratio * plotHeight;
    };

    const primaryCoords = series.primaryValues.map((val, idx) => ({ x: toX(idx), y: toY(val) }));
    const secondaryCoords = series.secondaryValues
      ? series.secondaryValues.map((val, idx) => ({ x: toX(idx), y: toY(val) }))
      : null;

    const primaryPaths = buildSmoothSvgPath(primaryCoords, plotBottom, PAD_TOP);
    const secondaryPaths = secondaryCoords
      ? buildSmoothSvgPath(secondaryCoords, plotBottom, PAD_TOP)
      : { linePath: '', areaPath: '' };

    const baselineY = toY(effectiveBaseline);

    return {
      toX,
      toY,
      primaryCoords,
      secondaryCoords,
      primaryPaths,
      secondaryPaths,
      baselineY,
    };
  }, [
    effectiveBaseline,
    plotBottom,
    plotHeight,
    plotWidth,
    series.primaryValues,
    series.secondaryValues,
    yMax,
  ]);

  const activePointIndex = useMemo(() => {
    const n = series.primaryValues.length;
    if (n === 0) return null;
    if (scrubIndex !== null && scrubIndex >= 0 && scrubIndex < n) {
      return scrubIndex;
    }
    return primaryStats?.peakIndex ?? n - 1;
  }, [primaryStats?.peakIndex, scrubIndex, series.primaryValues.length]);

  const activePointDetails = useMemo(() => {
    if (activePointIndex === null || !primaryStats || !chartGeometry) return null;
    const val = series.primaryValues[activePointIndex] ?? 0;
    const secVal = series.secondaryValues ? (series.secondaryValues[activePointIndex] ?? null) : null;
    const ts = series.timestamps[activePointIndex] ?? 0;
    const deltaPct = effectiveBaseline > 0 ? ((val - effectiveBaseline) / effectiveBaseline) * 100 : 0;
    const coord = chartGeometry.primaryCoords[activePointIndex];
    if (!coord) return null;
    const isPeak = activePointIndex === primaryStats.peakIndex;

    return {
      index: activePointIndex,
      val,
      secVal,
      ts,
      deltaPct,
      coord,
      isPeak,
    };
  }, [
    activePointIndex,
    chartGeometry,
    effectiveBaseline,
    primaryStats,
    series.primaryValues,
    series.secondaryValues,
    series.timestamps,
  ]);

  const handleToggleSeries = (which: 'primary' | 'secondary') => {
    if (!hasSecondarySeries) return;
    if (which === 'primary') {
      if (showPrimary && !showSecondary) return;
      setShowPrimary((prev) => !prev);
    } else {
      if (showSecondary && !showPrimary) return;
      setShowSecondary((prev) => !prev);
    }
  };

  const handlePointerScrub = (event: PointerEvent<SVGSVGElement>) => {
    const n = series.primaryValues.length;
    if (n === 0) return;
    const rect = event.currentTarget.getBoundingClientRect();
    if (rect.width <= 0) return;
    const relX = ((event.clientX - rect.left) / rect.width) * SVG_WIDTH;
    const normalized = Math.max(0, Math.min(1, (relX - PAD_LEFT) / plotWidth));
    const idx = n === 1 ? 0 : Math.round(normalized * (n - 1));
    setScrubIndex(idx);
  };

  const handleSvgKeyDown = (event: KeyboardEvent<SVGSVGElement>) => {
    const n = series.primaryValues.length;
    if (n === 0) return;
    const current = activePointIndex ?? 0;
    if (event.key === 'ArrowRight') {
      event.preventDefault();
      setScrubIndex(Math.min(n - 1, current + 1));
    } else if (event.key === 'ArrowLeft') {
      event.preventDefault();
      setScrubIndex(Math.max(0, current - 1));
    } else if (event.key === 'Home') {
      event.preventDefault();
      setScrubIndex(0);
    } else if (event.key === 'End') {
      event.preventDefault();
      setScrubIndex(n - 1);
    }
  };

  const handleTabKeyDown = (event: KeyboardEvent<HTMLButtonElement>, currentIndex: number) => {
    if (tabs.length <= 1) return;
    let targetIndex: number | null = null;
    if (event.key === 'ArrowRight') {
      targetIndex = (currentIndex + 1) % tabs.length;
    } else if (event.key === 'ArrowLeft') {
      targetIndex = (currentIndex - 1 + tabs.length) % tabs.length;
    } else if (event.key === 'Home') {
      targetIndex = 0;
    } else if (event.key === 'End') {
      targetIndex = tabs.length - 1;
    }
    if (targetIndex === null) return;
    event.preventDefault();
    const targetTab = tabs[targetIndex];
    if (targetTab) {
      handleSelectMetric(targetTab.id);
      tabRefs.current[targetIndex]?.focus();
    }
  };

  const baselineText = `${baselineLabel} · ${formatMetricValue(effectiveBaseline, activeMetric)}`;
  const baselinePillWidth = Math.min(
    plotWidth - 16,
    Math.max(186, Math.ceil(baselineText.length * 6.8 + 20)),
  );

  const summaryAriaLabel = useMemo(() => {
    if (!primaryStats) {
      return `${title}: no telemetry points recorded.`;
    }
    return `${title} (${series.primaryLabel}): latest ${formatMetricValue(primaryStats.latest, activeMetric)}, minimum ${formatMetricValue(primaryStats.min, activeMetric)}, maximum ${formatMetricValue(primaryStats.max, activeMetric)}, ${baselineLabel} ${formatMetricValue(effectiveBaseline, activeMetric)}. Use left and right arrow keys to inspect samples.`;
  }, [activeMetric, baselineLabel, effectiveBaseline, primaryStats, series.primaryLabel, title]);

  const xTickIndices = useMemo(() => {
    const n = series.timestamps.length;
    if (n === 0) return [];
    if (n === 1) return [0];
    if (n <= 4) return Array.from({ length: n }, (_, i) => i);
    return [0, Math.floor((n - 1) / 3), Math.floor(((n - 1) * 2) / 3), n - 1];
  }, [series.timestamps.length]);

  const yTicks = useMemo(() => {
    const mid = yMax / 2;
    return [yMax, mid, 0];
  }, [yMax]);

  const formatAxisTick = (val: number): string => {
    if (activeMetric === 'throughput') {
      return val >= 100 ? `${Math.round(val)}M` : `${val.toFixed(0)}M`;
    }
    if (activeMetric === 'cpu' || activeMetric === 'ram') {
      return `${Math.round(val)}%`;
    }
    return `${Math.round(val)}`;
  };

  return (
    <section
      aria-label={title}
      className={cn(
        'waygate-card flex flex-col gap-3.5 rounded-[20px] border border-white/8 bg-[#111118] p-4 sm:p-5',
        className,
      )}
    >
      {/* Header Row */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex min-w-0 flex-wrap items-center gap-2.5">
          <h2 className="type-heading text-[#F8FAFC]">{title}</h2>
          {nodeName ? (
            <span
              translate="no"
              className="type-mono-sm rounded-full border border-white/10 bg-[#0D0D14] px-2.5 py-0.5 text-[#A0A4B8]"
            >
              {nodeName}
            </span>
          ) : null}
          {nodeSelector}
        </div>

        <div className="flex flex-wrap items-center gap-2">
          {onRangeChange && range ? (
            <div
              role="group"
              aria-label="Chart time range"
              className="inline-flex items-center gap-0.5 rounded-full border border-white/8 bg-[#0D0D14] p-0.5"
            >
              {RANGE_OPTIONS.map((opt) => (
                <button
                  key={opt}
                  type="button"
                  aria-pressed={range === opt}
                  onClick={() => onRangeChange(opt)}
                  className={cn(
                    'type-mono-sm rounded-full px-2.5 py-1 transition-[background-color,color] duration-150 ease-out',
                    range === opt
                      ? 'waygate-pill-active border border-[#9D86FF]/35 text-[#F8FAFC]'
                      : 'border border-transparent text-[#8B8FA3] hover:text-[#F8FAFC]',
                  )}
                >
                  {opt}
                </button>
              ))}
            </div>
          ) : null}

          <Button
            variant="ghost"
            size="sm"
            aria-pressed={showTable}
            onClick={() => setShowTable((prev) => !prev)}
          >
            {showTable ? 'Chart View' : 'Table View'}
          </Button>

          {drillTo ? <BentoDrillButton to={drillTo} aria-label={drillLabel} /> : null}
        </div>
      </div>

      {/* Headline / Tabs & Legend Row */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        {headlineValue ? (
          <div className="flex items-baseline gap-2">
            <span className="type-kpi num text-[#F8FAFC]">{headlineValue}</span>
            {headlineUnit ? <span className="type-kpi-unit text-[#8B8FA3]">{headlineUnit}</span> : null}
          </div>
        ) : tabs.length > 1 ? (
          <div
            role="tablist"
            aria-label="Telemetry metric"
            className="inline-flex flex-wrap items-center gap-1 rounded-full border border-white/8 bg-[#0D0D14] p-1"
          >
            {tabs.map((tab, idx) => {
              const selected = tab.id === activeMetric;
              return (
                <button
                  key={tab.id}
                  ref={(el) => {
                    tabRefs.current[idx] = el;
                  }}
                  role="tab"
                  type="button"
                  aria-selected={selected}
                  tabIndex={selected ? 0 : -1}
                  onClick={() => handleSelectMetric(tab.id)}
                  onKeyDown={(e) => handleTabKeyDown(e, idx)}
                  className={cn(
                    'rounded-full px-3 py-1 text-[0.75rem] font-medium whitespace-nowrap transition-[background-color,color,border-color] duration-150 ease-out',
                    selected
                      ? 'waygate-pill-active border border-[#9D86FF]/35 text-[#F8FAFC]'
                      : 'border border-transparent text-[#A0A4B8] hover:text-[#F8FAFC]',
                  )}
                >
                  {tab.label}
                </button>
              );
            })}
          </div>
        ) : (
          <span className="type-meta text-[#A0A4B8]">{series.primaryLabel}</span>
        )}

        {/* Clickable Series Legend */}
        <div className="flex flex-wrap items-center gap-2">
          <button
            type="button"
            aria-pressed={effectiveShowPrimary}
            onClick={() => handleToggleSeries('primary')}
            className={cn(
              'inline-flex items-center gap-1.5 rounded-full border px-2.5 py-1 text-[0.75rem] transition-[opacity,border-color] duration-150 ease-out',
              effectiveShowPrimary
                ? 'border-white/12 bg-[#171721] text-[#F8FAFC]'
                : 'border-white/6 bg-[#0D0D14] text-[#8B8FA3] opacity-55',
            )}
          >
            <span className="size-2 rounded-full bg-[#8B6EFF]" aria-hidden="true" />
            <span>{series.primaryLabel}</span>
          </button>

          {series.secondaryLabel ? (
            <button
              type="button"
              aria-pressed={effectiveShowSecondary}
              onClick={() => handleToggleSeries('secondary')}
              className={cn(
                'inline-flex items-center gap-1.5 rounded-full border px-2.5 py-1 text-[0.75rem] transition-[opacity,border-color] duration-150 ease-out',
                effectiveShowSecondary
                  ? 'border-white/12 bg-[#171721] text-[#F8FAFC]'
                  : 'border-white/6 bg-[#0D0D14] text-[#8B8FA3] opacity-55',
              )}
            >
              <span className="size-2 rounded-full bg-[#4FD1C5]" aria-hidden="true" />
              <span>{series.secondaryLabel}</span>
            </button>
          ) : null}
        </div>
      </div>

      {/* Main Plot / Loading / Error / Empty / Table */}
      {loading ? (
        <Skeleton variant="chart" height={`${svgHeight}px`} />
      ) : error ? (
        <InlineAlertBanner
          severity="error"
          code="TELEMETRY ERROR"
          message={error}
          action={onRetry ? { label: 'Retry', onClick: onRetry } : undefined}
        />
      ) : points.length === 0 || !chartGeometry || !primaryStats ? (
        <div className="flex min-h-[180px] flex-col items-center justify-center gap-1 rounded-[12px] border border-white/6 bg-[#0D0D14] p-6 text-center">
          <p className="type-table text-[#F8FAFC]">No telemetry points recorded for this window</p>
          <p className="type-meta text-[#8B8FA3]">
            Samples appear after the 15s collector receives live node telemetry.
          </p>
        </div>
      ) : showTable ? (
        <div className="max-h-[260px] overflow-auto rounded-[12px] border border-white/8 bg-[#0D0D14]">
          <table className="w-full border-collapse text-left">
            <thead className="sticky top-0 bg-[#171721]">
              <tr className="border-b border-white/8 text-[0.6875rem] font-semibold tracking-[0.04em] text-[#A0A4B8] uppercase">
                <th className="px-3 py-2">Time (UTC)</th>
                <th className="px-3 py-2 text-right">{series.primaryLabel}</th>
                {series.secondaryLabel ? (
                  <th className="px-3 py-2 text-right">{series.secondaryLabel}</th>
                ) : null}
                <th className="px-3 py-2 text-right">vs {baselineLabel}</th>
                <th className="px-3 py-2 text-right">Xray Up</th>
              </tr>
            </thead>
            <tbody>
              {series.timestamps.map((ts, idx) => {
                const pVal = series.primaryValues[idx] ?? 0;
                const sVal = series.secondaryValues ? (series.secondaryValues[idx] ?? 0) : null;
                const delta =
                  effectiveBaseline > 0 ? ((pVal - effectiveBaseline) / effectiveBaseline) * 100 : 0;
                const xrayPct = Math.round((series.xrayRatios[idx] ?? 0) * 100);
                return (
                  <tr key={`${ts}-${idx}`} className="border-b border-white/6 text-[0.75rem]">
                    <td className="type-mono-sm px-3 py-2 text-[#A0A4B8]">{formatUtcTime(ts)}</td>
                    <td className="type-mono-sm px-3 py-2 text-right text-[#F8FAFC]">
                      {formatMetricValue(pVal, activeMetric)}
                    </td>
                    {series.secondaryLabel ? (
                      <td className="type-mono-sm px-3 py-2 text-right text-[#4FD1C5]">
                        {sVal !== null ? formatMetricValue(sVal, activeMetric) : '—'}
                      </td>
                    ) : null}
                    <td
                      className={cn(
                        'type-mono-sm px-3 py-2 text-right',
                        delta >= 0 ? 'text-[#34D399]' : 'text-[#F87171]',
                      )}
                    >
                      {delta >= 0 ? `+${delta.toFixed(1)}%` : `${delta.toFixed(1)}%`}
                    </td>
                    <td className="type-mono-sm px-3 py-2 text-right text-[#A0A4B8]">{xrayPct}%</td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      ) : (
        <div className="flex flex-col gap-2">
          <div className="relative w-full">
            {/* Floating Comparison Tooltip */}
            {activePointDetails ? (
              <div
                data-testid="metric-chart-tooltip"
                aria-live="polite"
                className="pointer-events-none z-10 mb-2 flex flex-wrap items-center justify-between gap-x-3 gap-y-1 rounded-[12px] border border-white/14 bg-[#171721] px-3 py-2 shadow-[0_8px_24px_rgba(0,0,0,0.45)] sm:absolute sm:top-1 sm:right-2 sm:mb-0"
              >
                <div className="flex items-center gap-2">
                  <span className="type-mono-sm text-[#A0A4B8]">
                    {formatUtcTime(activePointDetails.ts)}
                    {activePointDetails.isPeak ? ' · Peak' : ''}
                  </span>
                  <span className="type-mono-sm font-semibold text-[#F8FAFC]">
                    {formatMetricValue(activePointDetails.val, activeMetric)}
                  </span>
                  {effectiveShowSecondary && activePointDetails.secVal !== null ? (
                    <span className="type-mono-sm text-[#4FD1C5]">
                      / {formatMetricValue(activePointDetails.secVal, activeMetric)}
                    </span>
                  ) : null}
                </div>
                <span
                  className={cn(
                    'type-mono-sm rounded-full border px-2 py-0.5',
                    activePointDetails.deltaPct >= 0
                      ? 'border-[#34D399]/35 bg-[#102C26] text-[#34D399]'
                      : 'border-[#F87171]/35 bg-[#311B22] text-[#F87171]',
                  )}
                >
                  {activePointDetails.deltaPct >= 0 ? '↑ +' : '↓ '}
                  {activePointDetails.deltaPct.toFixed(1)}% vs avg
                </span>
              </div>
            ) : null}

            <svg
              role="img"
              tabIndex={0}
              aria-label={summaryAriaLabel}
              viewBox={`0 0 ${SVG_WIDTH} ${svgHeight}`}
              className="block h-[180px] w-full cursor-crosshair overflow-visible select-none focus-visible:outline-2 focus-visible:outline-[#9D86FF] sm:h-[220px]"
              onPointerDown={handlePointerScrub}
              onPointerMove={handlePointerScrub}
              onPointerLeave={() => setScrubIndex(null)}
              onKeyDown={handleSvgKeyDown}
            >
              <defs>
                <linearGradient id={primaryGradId} x1="0" y1="0" x2="0" y2="1">
                  <stop offset="0%" stopColor="#8B6EFF" stopOpacity="0.32" />
                  <stop offset="100%" stopColor="#8B6EFF" stopOpacity="0" />
                </linearGradient>

                <linearGradient id={secondaryGradId} x1="0" y1="0" x2="0" y2="1">
                  <stop offset="0%" stopColor="#4FD1C5" stopOpacity="0.26" />
                  <stop offset="100%" stopColor="#4FD1C5" stopOpacity="0" />
                </linearGradient>

                <pattern
                  id={hatchPatternId}
                  width="6"
                  height="6"
                  patternUnits="userSpaceOnUse"
                  patternTransform="rotate(45)"
                >
                  <line x1="0" y1="0" x2="0" y2="6" stroke="rgba(157, 134, 255, 0.28)" strokeWidth="1" />
                </pattern>

                <clipPath id={plotClipId}>
                  <rect x={PAD_LEFT} y={PAD_TOP} width={plotWidth} height={plotHeight} />
                </clipPath>
              </defs>

              {/* Y-Axis Gridlines & Labels */}
              {yTicks.map((tickVal, idx) => {
                const yPos = chartGeometry.toY(tickVal);
                return (
                  <g key={`ytick-${idx}`}>
                    <line
                      x1={PAD_LEFT}
                      y1={yPos}
                      x2={SVG_WIDTH - PAD_RIGHT}
                      y2={yPos}
                      stroke="rgba(255,255,255,0.06)"
                      strokeWidth="1"
                    />
                    <text
                      x={PAD_LEFT - 8}
                      y={yPos + 4}
                      textAnchor="end"
                      fill="#8B8FA3"
                      fontSize="11"
                      className="mono"
                    >
                      {formatAxisTick(tickVal)}
                    </text>
                  </g>
                );
              })}

              {/* 45deg Peak Comparison Hatch Band */}
              {primaryStats.peakWindowEndIdx > primaryStats.peakWindowStartIdx ? (
                <rect
                  data-testid="metric-chart-peak-hatch"
                  x={chartGeometry.toX(primaryStats.peakWindowStartIdx)}
                  y={PAD_TOP}
                  width={Math.max(
                    8,
                    chartGeometry.toX(primaryStats.peakWindowEndIdx) -
                      chartGeometry.toX(primaryStats.peakWindowStartIdx),
                  )}
                  height={plotHeight}
                  fill={`url(#${hatchPatternId})`}
                  stroke="rgba(157, 134, 255, 0.22)"
                  strokeWidth="1"
                  clipPath={`url(#${plotClipId})`}
                />
              ) : null}

              {/* Horizontal Dashed Baseline Reference */}
              <g data-testid="metric-chart-baseline">
                <line
                  x1={PAD_LEFT}
                  y1={chartGeometry.baselineY}
                  x2={SVG_WIDTH - PAD_RIGHT}
                  y2={chartGeometry.baselineY}
                  stroke="#8B8FA3"
                  strokeOpacity="0.6"
                  strokeWidth="1"
                  strokeDasharray="4 4"
                />
                <rect
                  x={PAD_LEFT + 8}
                  y={Math.max(PAD_TOP + 2, chartGeometry.baselineY - 22)}
                  width={baselinePillWidth}
                  height={18}
                  rx={9}
                  fill="#171721"
                  stroke="rgba(255,255,255,0.12)"
                />
                <text
                  x={PAD_LEFT + 16}
                  y={Math.max(PAD_TOP + 14, chartGeometry.baselineY - 10)}
                  fill="#A0A4B8"
                  fontSize="10"
                  className="mono"
                >
                  {baselineText}
                </text>
              </g>

              {/* Secondary Series (TX / RAM / Disk) */}
              {effectiveShowSecondary && chartGeometry.secondaryCoords ? (
                <g clipPath={`url(#${plotClipId})`}>
                  {chartGeometry.secondaryPaths.areaPath ? (
                    <path d={chartGeometry.secondaryPaths.areaPath} fill={`url(#${secondaryGradId})`} />
                  ) : null}
                  {chartGeometry.secondaryPaths.linePath ? (
                    <path
                      data-testid="metric-chart-secondary-line"
                      d={chartGeometry.secondaryPaths.linePath}
                      fill="none"
                      stroke="#4FD1C5"
                      strokeWidth="1.75"
                      strokeDasharray="4 3"
                      strokeLinecap="round"
                    />
                  ) : null}
                </g>
              ) : null}

              {/* Primary Series */}
              {effectiveShowPrimary ? (
                <g clipPath={`url(#${plotClipId})`}>
                  {chartGeometry.primaryPaths.areaPath ? (
                    <path d={chartGeometry.primaryPaths.areaPath} fill={`url(#${primaryGradId})`} />
                  ) : null}
                  {chartGeometry.primaryPaths.linePath ? (
                    <path
                      data-testid="metric-chart-primary-line"
                      d={chartGeometry.primaryPaths.linePath}
                      fill="none"
                      stroke="#8B6EFF"
                      strokeWidth="2.25"
                      strokeLinecap="round"
                    />
                  ) : null}
                </g>
              ) : null}

              {/* Active Point Crosshair & Marker */}
              {activePointDetails ? (
                <g>
                  <line
                    x1={activePointDetails.coord.x}
                    y1={PAD_TOP}
                    x2={activePointDetails.coord.x}
                    y2={plotBottom}
                    stroke="#9D86FF"
                    strokeOpacity="0.45"
                    strokeWidth="1"
                    strokeDasharray="3 3"
                  />
                  {!reducedMotion ? (
                    <circle
                      cx={activePointDetails.coord.x}
                      cy={activePointDetails.coord.y}
                      r="8"
                      fill="#9D86FF"
                      fillOpacity="0.22"
                    />
                  ) : null}
                  <circle
                    cx={activePointDetails.coord.x}
                    cy={activePointDetails.coord.y}
                    r="4.5"
                    fill="#07070A"
                    stroke="#9D86FF"
                    strokeWidth="2"
                  />
                </g>
              ) : null}

              {/* X-Axis Timestamps */}
              {xTickIndices.map((idx, pos) => {
                const xPos = chartGeometry.toX(idx);
                const anchor = pos === 0 ? 'start' : pos === xTickIndices.length - 1 ? 'end' : 'middle';
                const ts = series.timestamps[idx] ?? 0;
                return (
                  <text
                    key={`xtick-${idx}`}
                    x={xPos}
                    y={svgHeight - 6}
                    textAnchor={anchor}
                    fill="#8B8FA3"
                    fontSize="11"
                    className="mono"
                  >
                    {formatUtcTime(ts)}
                  </text>
                );
              })}
            </svg>
          </div>

          {/* Bottom Xray Uptime Strip */}
          {showXrayStrip ? (
            <div className="flex items-center gap-3 pt-1">
              <span className="type-meta shrink-0 text-[#8B8FA3]">Xray Uptime</span>
              <div
                aria-label="Xray uptime across sample window"
                className="grid flex-1 gap-0.5"
                style={{ gridTemplateColumns: `repeat(${series.xrayRatios.length}, minmax(0, 1fr))` }}
              >
                {series.xrayRatios.map((ratio, idx) => (
                  <span
                    key={`xray-${idx}`}
                    title={`${formatUtcTime(series.timestamps[idx] ?? 0)}: ${Math.round(ratio * 100)}% up`}
                    className={cn(
                      'h-1.5 rounded-full',
                      ratio >= 0.99 ? 'bg-[#34D399]' : ratio > 0 ? 'bg-[#FBBF24]' : 'bg-[#F87171]',
                    )}
                  />
                ))}
              </div>
            </div>
          ) : null}
        </div>
      )}
    </section>
  );
}
