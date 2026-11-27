import { useId, useMemo, useRef, useState, type MouseEvent, type TouchEvent } from "react";
import { useI18n } from "../i18n";
import { formatChartTooltipTime, formatShortTime } from "../utils/format";
import {
  buildSeriesSegments,
  CHART_HEIGHT,
  CHART_PAD_LEFT,
  CHART_PAD_RIGHT,
  CHART_PAD_TOP,
  CHART_PLOT_H,
  CHART_PLOT_W,
  CHART_WIDTH,
  computeChartWindow,
  computeNiceMax,
  computeSeriesStats,
  findNearestIndex,
  type ChartSeries,
  type ChartWindow,
  type SeriesPathSegments
} from "./timeSeriesHelpers";

export type { ChartSeries };

interface TimeSeriesChartProps {
  title: string;
  timestamps: number[];
  range: string;
  series: ChartSeries[];
  yFormatter: (value: number) => string;
  fixedMax?: number;
  loading?: boolean;
  nowUnixSec?: number;
}

function FloatingChartTooltip({
  timestamp,
  range,
  series,
  index,
  yFormatter,
  anchorRatioX
}: {
  timestamp: number;
  range: string;
  series: ChartSeries[];
  index: number;
  yFormatter: (v: number) => string;
  anchorRatioX: number;
}) {
  const alignRight = anchorRatioX > 0.5;
  const leftPct = Math.max(2, Math.min(98, anchorRatioX * 100));

  return (
    <div
      className={`wg-chart-popover ${alignRight ? "is-flip-left" : ""}`}
      style={{ left: `${leftPct.toFixed(1)}%` }}
    >
      <div className="wg-chart-popover-time wg-mono wg-tabular">
        {formatChartTooltipTime(timestamp, range)}
      </div>
      <div className="wg-chart-popover-rows">
        {series.map((s) => (
          <div key={s.id} className="wg-chart-popover-row">
            <span className="wg-chart-popover-label">
              <span className="wg-chart-dot" style={{ background: s.color }} />
              {s.label}
            </span>
            <strong className="wg-mono wg-tabular">{yFormatter(s.values[index] ?? 0)}</strong>
          </div>
        ))}
      </div>
    </div>
  );
}

function ChartSvgAxes({
  yTicks,
  chartWindow,
  range,
  yFormatter,
  xForTs,
  yForVal
}: {
  yTicks: number[];
  chartWindow: ChartWindow;
  range: string;
  yFormatter: (v: number) => string;
  xForTs: (ts: number) => number;
  yForVal: (v: number) => number;
}) {
  return (
    <>
      {yTicks.map((val, idx) => {
        const y = yForVal(val);
        return (
          <g key={idx}>
            <line
              x1={CHART_PAD_LEFT}
              y1={y}
              x2={CHART_WIDTH - CHART_PAD_RIGHT}
              y2={y}
              stroke="var(--border)"
              strokeDasharray={idx === 0 ? undefined : "3 4"}
              strokeOpacity={idx === 0 ? "0.9" : "0.65"}
              strokeWidth="1"
            />
            <text
              x={CHART_PAD_LEFT - 8}
              y={y + 3.5}
              textAnchor="end"
              fontSize="10"
              fill="var(--muted)"
              className="wg-tabular"
            >
              {yFormatter(val)}
            </text>
          </g>
        );
      })}
      {chartWindow.xTicks.map((tickTs, idx) => {
        const isFirst = idx === 0;
        const isLast = idx === chartWindow.xTicks.length - 1;
        return (
          <text
            key={`${tickTs}-${idx}`}
            x={xForTs(tickTs)}
            y={CHART_HEIGHT - 7}
            textAnchor={isFirst ? "start" : isLast ? "end" : "middle"}
            fontSize="10"
            fill="var(--muted)"
            className="wg-tabular"
          >
            {formatShortTime(tickTs, range)}
          </text>
        );
      })}
    </>
  );
}

function ChartSvgSeriesLayer({
  gradPrefix,
  series,
  segmentsBySeries,
  timestamps,
  hoverIndex,
  xForTs,
  yForVal
}: {
  gradPrefix: string;
  series: ChartSeries[];
  segmentsBySeries: SeriesPathSegments[];
  timestamps: number[];
  hoverIndex: number | null;
  xForTs: (ts: number) => number;
  yForVal: (v: number) => number;
}) {
  return (
    <>
      {series.map((s, sIdx) => {
        const seg = segmentsBySeries[sIdx];
        if (!seg) {
          return null;
        }
        return (
          <g key={s.id}>
            {seg.areaPaths.map((d, aIdx) => (
              <path key={`a-${aIdx}`} d={d} fill={`url(#${gradPrefix}-${sIdx})`} />
            ))}
            {seg.linePaths.map((d, lIdx) => (
              <path
                key={`l-${lIdx}`}
                d={d}
                fill="none"
                stroke={s.color}
                strokeWidth="2"
                strokeLinejoin="round"
                strokeLinecap="round"
              />
            ))}
            {seg.isolatedPoints.map((pt, pIdx) => (
              <g key={`p-${pIdx}`}>
                <circle cx={pt.x} cy={pt.y} r="7" fill={s.color} fillOpacity="0.18" />
                <circle
                  cx={pt.x}
                  cy={pt.y}
                  r="3.5"
                  fill={s.color}
                  stroke="var(--surface)"
                  strokeWidth="1.5"
                />
              </g>
            ))}
          </g>
        );
      })}
      {hoverIndex !== null && timestamps[hoverIndex] !== undefined ? (
        <g>
          <line
            x1={xForTs(timestamps[hoverIndex])}
            y1={CHART_PAD_TOP}
            x2={xForTs(timestamps[hoverIndex])}
            y2={CHART_PAD_TOP + CHART_PLOT_H}
            stroke="var(--border-strong)"
            strokeDasharray="3 3"
            strokeWidth="1"
          />
          {series.map((s) => {
            const val = s.values[hoverIndex];
            if (val === undefined || !Number.isFinite(val)) {
              return null;
            }
            return (
              <circle
                key={s.id}
                cx={xForTs(timestamps[hoverIndex])}
                cy={yForVal(val)}
                r="4.2"
                fill={s.color}
                stroke="var(--surface)"
                strokeWidth="2"
              />
            );
          })}
        </g>
      ) : null}
    </>
  );
}

interface ChartPlotProps {
  title: string;
  gradPrefix: string;
  timestamps: number[];
  range: string;
  series: ChartSeries[];
  yFormatter: (value: number) => string;
  chartWindow: ChartWindow;
  yTicks: number[];
  xForTs: (ts: number) => number;
  yForVal: (v: number) => number;
  segmentsBySeries: SeriesPathSegments[];
  hoverIndex: number | null;
  onPointerX: (svgX: number) => void;
  onLeave: () => void;
}

function ChartSvgPlot(props: ChartPlotProps) {
  const { title, gradPrefix, series, onPointerX, onLeave } = props;
  const svgRef = useRef<SVGSVGElement | null>(null);

  function extractSvgX(clientX: number): number | null {
    const rect = svgRef.current?.getBoundingClientRect();
    if (!rect || rect.width <= 0) {
      return null;
    }
    return ((clientX - rect.left) / rect.width) * CHART_WIDTH;
  }

  function handleMouseMove(event: MouseEvent<SVGSVGElement>) {
    const svgX = extractSvgX(event.clientX);
    if (svgX !== null) {
      onPointerX(svgX);
    }
  }

  function handleTouchMove(event: TouchEvent<SVGSVGElement>) {
    const touch = event.touches[0];
    if (!touch) {
      return;
    }
    const svgX = extractSvgX(touch.clientX);
    if (svgX !== null) {
      onPointerX(svgX);
    }
  }

  return (
    <svg
      ref={svgRef}
      className="wg-chart-svg"
      viewBox={`0 0 ${CHART_WIDTH} ${CHART_HEIGHT}`}
      role="img"
      aria-label={title}
      onMouseMove={handleMouseMove}
      onMouseLeave={onLeave}
      onTouchMove={handleTouchMove}
      onTouchEnd={onLeave}
      onTouchCancel={onLeave}
    >
      <defs>
        {series.map((s, idx) => (
          <linearGradient key={s.id} id={`${gradPrefix}-${idx}`} x1="0" y1="0" x2="0" y2="1">
            <stop offset="0%" stopColor={s.color} stopOpacity={idx === 0 ? "0.26" : "0.14"} />
            <stop offset="100%" stopColor={s.color} stopOpacity="0.0" />
          </linearGradient>
        ))}
      </defs>
      <ChartSvgAxes
        yTicks={props.yTicks}
        chartWindow={props.chartWindow}
        range={props.range}
        yFormatter={props.yFormatter}
        xForTs={props.xForTs}
        yForVal={props.yForVal}
      />
      <ChartSvgSeriesLayer
        gradPrefix={gradPrefix}
        series={series}
        segmentsBySeries={props.segmentsBySeries}
        timestamps={props.timestamps}
        hoverIndex={props.hoverIndex}
        xForTs={props.xForTs}
        yForVal={props.yForVal}
      />
    </svg>
  );
}

export function TimeSeriesChart({
  title,
  timestamps,
  range,
  series,
  yFormatter,
  fixedMax,
  loading = false,
  nowUnixSec
}: TimeSeriesChartProps) {
  const { t } = useI18n();
  const gradPrefix = useId().replace(/:/g, "");
  const [hoverIndex, setHoverIndex] = useState<number | null>(null);
  const count = timestamps.length;

  const { chartWindow, yTicks, xForTs, yForVal, segmentsBySeries, stats } = useMemo(() => {
    const win = computeChartWindow(timestamps, range, nowUnixSec);
    const allValues = series.flatMap((s) => s.values.filter((v) => Number.isFinite(v)));
    const rawMax = allValues.length > 0 ? Math.max(...allValues) : 0;
    const { maxVal, ticks } = computeNiceMax(rawMax, fixedMax);

    const xFn = (ts: number): number => {
      const ratio = Math.max(0, Math.min(1, (ts - win.startTs) / win.spanSec));
      return CHART_PAD_LEFT + ratio * CHART_PLOT_W;
    };
    const yFn = (value: number): number => {
      const safe = Number.isFinite(value) && value > 0 ? value : 0;
      const ratio = Math.min(1, safe / (maxVal || 1));
      return CHART_PAD_TOP + CHART_PLOT_H - ratio * CHART_PLOT_H;
    };
    const segs = series.map((s) =>
      buildSeriesSegments(timestamps, s.values, xFn, yFn, win.gapThresholdSec)
    );
    return {
      chartWindow: win,
      yTicks: ticks,
      xForTs: xFn,
      yForVal: yFn,
      segmentsBySeries: segs,
      stats: computeSeriesStats(series)
    };
  }, [timestamps, range, series, fixedMax, nowUnixSec]);

  const activeHover = hoverIndex !== null && hoverIndex < count ? hoverIndex : null;
  const hoverRatioX =
    activeHover !== null
      ? Math.max(0, Math.min(1, xForTs(timestamps[activeHover]) / CHART_WIDTH))
      : 0;

  return (
    <div className={`wg-chart-card ${loading ? "is-loading" : ""}`}>
      <div className="wg-chart-head">
        <div className="wg-chart-title-wrap">
          <strong className="wg-chart-title">{title}</strong>
          {stats.latestPrimary !== null ? (
            <span className="wg-chart-current wg-mono wg-tabular">
              {yFormatter(stats.latestPrimary)}
            </span>
          ) : null}
        </div>
        <div className="wg-chart-legend">
          {series.map((s) => (
            <span key={s.id} className="wg-chart-legend-item">
              <span className="wg-chart-dot" style={{ background: s.color }} />
              {s.label}
            </span>
          ))}
        </div>
      </div>

      {count === 0 ? (
        <div className="wg-empty wg-chart-empty">{t("monitoring.chartNoData")}</div>
      ) : (
        <>
          <div className="wg-chart-stage">
            <ChartSvgPlot
              title={title}
              gradPrefix={gradPrefix}
              timestamps={timestamps}
              range={range}
              series={series}
              yFormatter={yFormatter}
              chartWindow={chartWindow}
              yTicks={yTicks}
              xForTs={xForTs}
              yForVal={yForVal}
              segmentsBySeries={segmentsBySeries}
              hoverIndex={activeHover}
              onPointerX={(svgX) => setHoverIndex(findNearestIndex(timestamps, xForTs, svgX))}
              onLeave={() => setHoverIndex(null)}
            />
            {activeHover !== null ? (
              <FloatingChartTooltip
                timestamp={timestamps[activeHover]}
                range={range}
                series={series}
                index={activeHover}
                yFormatter={yFormatter}
                anchorRatioX={hoverRatioX}
              />
            ) : null}
          </div>

          <div className="wg-chart-footer wg-tabular">
            <span>
              {stats.avg !== null
                ? t("monitoring.statAvg", { val: yFormatter(stats.avg) })
                : ""}
              {stats.peak !== null
                ? ` · ${t("monitoring.statPeak", { val: yFormatter(stats.peak) })}`
                : ""}
            </span>
            <span className="wg-mono">
              {formatChartTooltipTime(timestamps[count - 1], range)}
            </span>
          </div>
        </>
      )}
    </div>
  );
}
