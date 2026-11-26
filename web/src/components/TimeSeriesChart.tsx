import { useState } from "react";
import { useI18n } from "../i18n";
import { formatShortTime } from "../utils/format";

export interface ChartSeries {
  id: string;
  label: string;
  color: string;
  values: number[];
}

interface TimeSeriesChartProps {
  title: string;
  timestamps: number[];
  range: string;
  series: ChartSeries[];
  yFormatter: (value: number) => string;
  fixedMax?: number;
}

const WIDTH = 520;
const HEIGHT = 180;
const PAD_LEFT = 54;
const PAD_RIGHT = 14;
const PAD_TOP = 14;
const PAD_BOTTOM = 28;
const PLOT_W = WIDTH - PAD_LEFT - PAD_RIGHT;
const PLOT_H = HEIGHT - PAD_TOP - PAD_BOTTOM;
const Y_TICKS = [0, 0.5, 1];

interface ChartScale {
  count: number;
  maxVal: number;
  xFor: (index: number) => number;
  yFor: (value: number) => number;
  buildPolyline: (values: number[]) => string;
  buildAreaPath: (values: number[]) => string;
  xTickIndices: number[];
}

function createChartScale(
  count: number,
  series: ChartSeries[],
  fixedMax?: number
): ChartScale {
  const allValues = series.flatMap((s) => s.values.filter((v) => Number.isFinite(v)));
  const rawMax = allValues.length > 0 ? Math.max(...allValues) : 0;
  const maxVal = fixedMax ?? (rawMax > 0 ? rawMax * 1.15 : 1);

  const xFor = (index: number): number => {
    if (count <= 1) {
      return PAD_LEFT + PLOT_W / 2;
    }
    return PAD_LEFT + (index / (count - 1)) * PLOT_W;
  };

  const yFor = (value: number): number => {
    const safe = Number.isFinite(value) && value > 0 ? value : 0;
    const ratio = Math.min(1, safe / (maxVal || 1));
    return PAD_TOP + PLOT_H - ratio * PLOT_H;
  };

  const buildPolyline = (values: number[]): string =>
    values.map((v, i) => `${xFor(i).toFixed(1)},${yFor(v).toFixed(1)}`).join(" ");

  const buildAreaPath = (values: number[]): string => {
    if (values.length === 0) {
      return "";
    }
    const points = values.map((v, i) => `${xFor(i).toFixed(1)} ${yFor(v).toFixed(1)}`);
    const firstX = xFor(0).toFixed(1);
    const lastX = xFor(values.length - 1).toFixed(1);
    const baseY = (PAD_TOP + PLOT_H).toFixed(1);
    return `M ${firstX} ${baseY} L ${points.join(" L ")} L ${lastX} ${baseY} Z`;
  };

  const xTickIndices =
    count <= 1
      ? count === 1
        ? [0]
        : []
      : [0, Math.floor((count - 1) / 2), count - 1].filter(
          (v, idx, arr) => arr.indexOf(v) === idx
        );

  return { count, maxVal, xFor, yFor, buildPolyline, buildAreaPath, xTickIndices };
}

interface ChartSvgPlotProps {
  title: string;
  timestamps: number[];
  range: string;
  series: ChartSeries[];
  yFormatter: (value: number) => string;
  scale: ChartScale;
  inspected: number | null;
  onSelectIndex: (idx: number | null) => void;
}

function ChartSvgPlot({
  title,
  timestamps,
  range,
  series,
  yFormatter,
  scale,
  inspected,
  onSelectIndex
}: ChartSvgPlotProps) {
  const { count, maxVal, xFor, yFor, buildPolyline, buildAreaPath, xTickIndices } = scale;

  return (
    <svg
      className="wg-chart-svg"
      viewBox={`0 0 ${WIDTH} ${HEIGHT}`}
      role="img"
      aria-label={title}
      onMouseLeave={() => onSelectIndex(null)}
    >
      {Y_TICKS.map((ratio) => {
        const val = maxVal * ratio;
        const y = yFor(val);
        return (
          <g key={ratio}>
            <line
              x1={PAD_LEFT}
              y1={y}
              x2={WIDTH - PAD_RIGHT}
              y2={y}
              stroke="var(--border)"
              strokeDasharray={ratio === 0 ? undefined : "3 3"}
              strokeWidth="1"
            />
            <text
              x={PAD_LEFT - 6}
              y={y + 4}
              textAnchor="end"
              fontSize="10"
              fill="var(--muted)"
            >
              {yFormatter(val)}
            </text>
          </g>
        );
      })}

      {xTickIndices.map((idx) => (
        <text
          key={idx}
          x={xFor(idx)}
          y={HEIGHT - 8}
          textAnchor={idx === 0 ? "start" : idx === count - 1 ? "end" : "middle"}
          fontSize="10"
          fill="var(--muted)"
        >
          {formatShortTime(timestamps[idx], range)}
        </text>
      ))}

      {series.map((s) => (
        <g key={s.id}>
          {series.length === 1 && s.values.length > 1 ? (
            <path d={buildAreaPath(s.values)} fill={s.color} fillOpacity="0.14" />
          ) : null}
          {s.values.length > 1 ? (
            <polyline
              fill="none"
              stroke={s.color}
              strokeWidth="2"
              strokeLinejoin="round"
              strokeLinecap="round"
              points={buildPolyline(s.values)}
            />
          ) : null}
          {s.values.length === 1 ? (
            <circle cx={xFor(0)} cy={yFor(s.values[0])} r="4" fill={s.color} />
          ) : null}
        </g>
      ))}

      {inspected !== null ? (
        <g>
          <line
            x1={xFor(inspected)}
            y1={PAD_TOP}
            x2={xFor(inspected)}
            y2={PAD_TOP + PLOT_H}
            stroke="var(--border-strong)"
            strokeDasharray="2 2"
          />
          {series.map((s) => {
            const val = s.values[inspected];
            if (val === undefined) {
              return null;
            }
            return (
              <circle
                key={s.id}
                cx={xFor(inspected)}
                cy={yFor(val)}
                r="3.8"
                fill={s.color}
                stroke="var(--surface)"
                strokeWidth="1.5"
              />
            );
          })}
        </g>
      ) : null}

      {timestamps.map((ts, idx) => {
        const stepW = count > 1 ? PLOT_W / (count - 1) : PLOT_W;
        const x = Math.max(PAD_LEFT, xFor(idx) - stepW / 2);
        const w = Math.min(WIDTH - PAD_RIGHT - x, stepW);
        return (
          <rect
            key={`${ts}-${idx}`}
            x={x}
            y={PAD_TOP}
            width={Math.max(w, 4)}
            height={PLOT_H}
            fill="transparent"
            onMouseEnter={() => onSelectIndex(idx)}
          />
        );
      })}
    </svg>
  );
}

export function TimeSeriesChart({
  title,
  timestamps,
  range,
  series,
  yFormatter,
  fixedMax
}: TimeSeriesChartProps) {
  const { t } = useI18n();
  const [activeIndex, setActiveIndex] = useState<number | null>(null);
  const count = timestamps.length;
  const scale = createChartScale(count, series, fixedMax);
  const inspected =
    activeIndex !== null && activeIndex >= 0 && activeIndex < count
      ? activeIndex
      : count > 0
        ? count - 1
        : null;

  return (
    <div className="wg-chart-card">
      <div className="wg-chart-head">
        <strong>{title}</strong>
        <div className="wg-chart-legend">
          {series.map((s) => (
            <span key={s.id}>
              <span className="wg-chart-dot" style={{ background: s.color }} />
              {s.label}
            </span>
          ))}
        </div>
      </div>

      {count === 0 ? (
        <div className="wg-empty">{t("monitoring.chartNoData")}</div>
      ) : (
        <>
          <ChartSvgPlot
            title={title}
            timestamps={timestamps}
            range={range}
            series={series}
            yFormatter={yFormatter}
            scale={scale}
            inspected={inspected}
            onSelectIndex={setActiveIndex}
          />

          <div className="wg-chart-tooltip">
            <span>
              {inspected !== null ? formatShortTime(timestamps[inspected], range) : ""}
            </span>
            <span>
              {inspected !== null
                ? series
                    .map((s) => `${s.label}: ${yFormatter(s.values[inspected] ?? 0)}`)
                    .join(" · ")
                : ""}
            </span>
          </div>
        </>
      )}
    </div>
  );
}
