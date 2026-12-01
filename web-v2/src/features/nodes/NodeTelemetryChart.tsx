import { useId, useMemo, useState } from 'react';
import type { KeyboardEvent, MouseEvent } from 'react';
import type { TimeseriesRange } from '../../api/types';
import { cn } from '../../lib/cn';
import { Button, Skeleton } from '../../components/ui';

export interface TelemetrySeriesPoint {
  ts: number;
  primary: number;
  secondary?: number;
}

export interface NodeTelemetryChartProps {
  title: string;
  unit: string;
  points: TelemetrySeriesPoint[];
  range: TimeseriesRange;
  onRangeChange: (next: TimeseriesRange) => void;
  primaryLabel: string;
  secondaryLabel?: string;
  formatValue?: (val: number) => string;
  loading?: boolean;
  className?: string;
}

const RANGES: ReadonlyArray<TimeseriesRange> = ['1h', '6h', '24h', '7d'];
const SVG_W = 600;
const SVG_H = 210;
const PAD_L = 44;
const PAD_R = 16;
const PAD_T = 20;
const PAD_B = 28;
const PLOT_W = SVG_W - PAD_L - PAD_R;
const PLOT_H = SVG_H - PAD_T - PAD_B;

function formatTimeLabel(tsSec: number, range: TimeseriesRange): string {
  const d = new Date(tsSec * 1000);
  if (Number.isNaN(d.getTime())) return '—';
  const hh = String(d.getUTCHours()).padStart(2, '0');
  const mm = String(d.getUTCMinutes()).padStart(2, '0');
  if (range === '7d') {
    const mon = String(d.getUTCMonth() + 1).padStart(2, '0');
    const day = String(d.getUTCDate()).padStart(2, '0');
    return `${mon}-${day} ${hh}:${mm}`;
  }
  return `${hh}:${mm}`;
}

interface Coord {
  x: number;
  y: number;
}

function buildSmoothPath(coords: Coord[]): string {
  if (coords.length === 0) return '';
  if (coords.length === 1) {
    const p = coords[0]!;
    return `M ${p.x.toFixed(1)} ${p.y.toFixed(1)}`;
  }
  let d = `M ${coords[0]!.x.toFixed(1)} ${coords[0]!.y.toFixed(1)}`;
  for (let i = 0; i < coords.length - 1; i += 1) {
    const curr = coords[i]!;
    const next = coords[i + 1]!;
    const mx = ((curr.x + next.x) / 2).toFixed(1);
    d += ` C ${mx} ${curr.y.toFixed(1)}, ${mx} ${next.y.toFixed(1)}, ${next.x.toFixed(1)} ${next.y.toFixed(1)}`;
  }
  return d;
}

export function NodeTelemetryChart({
  title,
  unit,
  points,
  range,
  onRangeChange,
  primaryLabel,
  secondaryLabel,
  formatValue = (v) => v.toFixed(1),
  loading = false,
  className,
}: NodeTelemetryChartProps) {
  const uid = useId().replaceAll(':', '');
  const hatchId = `hatch-${uid}`;
  const areaGradId = `area-${uid}`;
  const peakClipId = `peak-clip-${uid}`;

  const [showTable, setShowTable] = useState(false);
  const [activeIdx, setActiveIdx] = useState<number | null>(null);

  const computed = useMemo(() => {
    if (points.length === 0) {
      return {
        primaryCoords: [] as Coord[],
        primaryCoordsByIdx: [] as Array<Coord | null>,
        secondaryCoords: [] as Coord[],
        baselineVal: 0,
        baselineY: PAD_T + PLOT_H / 2,
        minVal: 0,
        maxVal: 100,
        latestVal: null as number | null,
        deltaPct: 0,
        peakStartX: PAD_L + PLOT_W * 0.65,
        peakWidth: PLOT_W * 0.35,
      };
    }

    let minVal = Number.POSITIVE_INFINITY;
    let maxVal = Number.NEGATIVE_INFINITY;
    let sum = 0;
    let finitePrimaryCount = 0;

    for (const pt of points) {
      if (Number.isFinite(pt.primary)) {
        sum += pt.primary;
        finitePrimaryCount += 1;
        if (pt.primary < minVal) minVal = pt.primary;
        if (pt.primary > maxVal) maxVal = pt.primary;
      }
      if (pt.secondary !== undefined && Number.isFinite(pt.secondary)) {
        if (pt.secondary < minVal) minVal = pt.secondary;
        if (pt.secondary > maxVal) maxVal = pt.secondary;
      }
    }

    if (!Number.isFinite(minVal) || !Number.isFinite(maxVal)) {
      minVal = 0;
      maxVal = 100;
    }

    const baselineVal = finitePrimaryCount > 0 ? sum / finitePrimaryCount : 0;
    const rawMin = Math.min(0, minVal);
    const span = Math.max(1, (maxVal - rawMin) * 1.15);
    const topMax = rawMin + span;

    const toY = (val: number) => PAD_T + PLOT_H - ((val - rawMin) / span) * PLOT_H;
    const toX = (idx: number) =>
      points.length === 1 ? PAD_L + PLOT_W / 2 : PAD_L + (idx / (points.length - 1)) * PLOT_W;

    const primaryCoordsByIdx: Array<Coord | null> = points.map((pt, idx) =>
      Number.isFinite(pt.primary) ? { x: toX(idx), y: toY(pt.primary) } : null,
    );
    const primaryCoords = primaryCoordsByIdx.filter((c): c is Coord => c !== null);
    const secondaryCoords = points
      .map((pt, idx) => ({ pt, idx }))
      .filter(({ pt }) => pt.secondary !== undefined && Number.isFinite(pt.secondary))
      .map(({ pt, idx }) => ({ x: toX(idx), y: toY(pt.secondary!) }));

    // Identify peak window around maximum finite value for 45-deg diagonal hatch band
    let peakIdx = -1;
    for (let i = 0; i < points.length; i += 1) {
      const val = points[i]!.primary;
      if (Number.isFinite(val) && (peakIdx === -1 || val >= points[peakIdx]!.primary)) {
        peakIdx = i;
      }
    }
    const effectivePeakIdx = peakIdx === -1 ? 0 : peakIdx;
    const halfWin = Math.max(1, Math.floor(points.length * 0.15));
    const winStart = Math.max(0, effectivePeakIdx - halfWin);
    const winEnd = Math.min(points.length - 1, effectivePeakIdx + halfWin);
    const peakStartX = toX(winStart);
    const peakEndX = toX(winEnd);
    const peakWidth = Math.max(24, peakEndX - peakStartX);

    let latestVal: number | null = null;
    for (let i = points.length - 1; i >= 0; i -= 1) {
      if (Number.isFinite(points[i]!.primary)) {
        latestVal = points[i]!.primary;
        break;
      }
    }
    const deltaPct =
      latestVal !== null && baselineVal > 0 ? ((latestVal - baselineVal) / baselineVal) * 100 : 0;

    return {
      primaryCoords,
      primaryCoordsByIdx,
      secondaryCoords,
      baselineVal,
      baselineY: toY(baselineVal),
      minVal: rawMin,
      maxVal: topMax,
      latestVal,
      deltaPct,
      peakStartX,
      peakWidth,
    };
  }, [points]);

  const primaryLinePath = useMemo(() => buildSmoothPath(computed.primaryCoords), [computed.primaryCoords]);
  const secondaryLinePath = useMemo(
    () => buildSmoothPath(computed.secondaryCoords),
    [computed.secondaryCoords],
  );
  const areaPath = useMemo(() => {
    if (computed.primaryCoords.length === 0) return '';
    const first = computed.primaryCoords[0]!;
    const last = computed.primaryCoords[computed.primaryCoords.length - 1]!;
    const bottomY = (PAD_T + PLOT_H).toFixed(1);
    return `${primaryLinePath} L ${last.x.toFixed(1)} ${bottomY} L ${first.x.toFixed(1)} ${bottomY} Z`;
  }, [computed.primaryCoords, primaryLinePath]);

  const scrubbedIdx =
    activeIdx !== null && activeIdx >= 0 && activeIdx < points.length
      ? activeIdx
      : points.length > 0
        ? points.length - 1
        : null;
  const scrubbedPoint = scrubbedIdx !== null ? points[scrubbedIdx] : undefined;
  const scrubbedCoord =
    scrubbedIdx !== null ? (computed.primaryCoordsByIdx[scrubbedIdx] ?? undefined) : undefined;

  const scrubbedDeltaPct =
    scrubbedPoint && Number.isFinite(scrubbedPoint.primary) && computed.baselineVal > 0
      ? ((scrubbedPoint.primary - computed.baselineVal) / computed.baselineVal) * 100
      : 0;

  const handleSvgMouseMove = (event: MouseEvent<SVGSVGElement>) => {
    if (points.length === 0) return;
    const rect = event.currentTarget.getBoundingClientRect();
    if (rect.width <= 0) return;
    const relX = ((event.clientX - rect.left) / rect.width) * SVG_W;
    const clamped = Math.max(PAD_L, Math.min(PAD_L + PLOT_W, relX));
    const ratio = (clamped - PAD_L) / PLOT_W;
    const idx = Math.round(ratio * (points.length - 1));
    setActiveIdx(Math.max(0, Math.min(points.length - 1, idx)));
  };

  const handleKeyDown = (event: KeyboardEvent<HTMLDivElement>) => {
    if (points.length === 0) return;
    if (event.key === 'ArrowRight') {
      event.preventDefault();
      setActiveIdx((prev) => Math.min(points.length - 1, (prev ?? points.length - 1) + 1));
    } else if (event.key === 'ArrowLeft') {
      event.preventDefault();
      setActiveIdx((prev) => Math.max(0, (prev ?? points.length - 1) - 1));
    } else if (event.key === 'Home') {
      event.preventDefault();
      setActiveIdx(0);
    } else if (event.key === 'End') {
      event.preventDefault();
      setActiveIdx(points.length - 1);
    }
  };

  return (
    <section
      aria-label={`${title} telemetry chart`}
      className={cn(
        'waygate-card flex flex-col gap-3 rounded-[20px] border border-white/8 bg-[#111118] p-5',
        className,
      )}
    >
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="flex flex-col gap-1">
          <h3 className="type-heading text-[#F8FAFC]">{title}</h3>
          <div className="flex flex-wrap items-baseline gap-2">
            <span className="type-kpi text-[#F8FAFC]">
              {computed.latestVal !== null ? formatValue(computed.latestVal) : '—'}
            </span>
            <span className="type-kpi-unit text-[#A0A4B8]">{unit}</span>
            {computed.latestVal !== null ? (
              <span
                className={cn(
                  'type-mono-sm rounded-full border px-2 py-0.5',
                  computed.deltaPct >= 0
                    ? 'border-[#34D399]/35 bg-[#102C26] text-[#34D399]'
                    : 'border-[#60A5FA]/35 bg-[#18263D] text-[#60A5FA]',
                )}
              >
                {computed.deltaPct >= 0 ? '+' : ''}
                {computed.deltaPct.toFixed(1)}% vs 24h baseline
              </span>
            ) : null}
          </div>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <div
            role="group"
            aria-label={`${title} time range`}
            className="inline-flex items-center gap-0.5 rounded-full border border-white/8 bg-[#0D0D14] p-0.5"
          >
            {RANGES.map((r) => (
              <button
                key={r}
                type="button"
                aria-pressed={range === r}
                onClick={() => onRangeChange(r)}
                className={cn(
                  'h-7 rounded-full px-2.5 text-[0.75rem] font-medium transition-[background-color,color] duration-150',
                  range === r
                    ? 'waygate-pill-active border border-[#9D86FF]/35 text-[#F8FAFC]'
                    : 'text-[#A0A4B8] hover:text-[#F8FAFC]',
                )}
              >
                {r}
              </button>
            ))}
          </div>

          <Button
            variant="ghost"
            size="sm"
            aria-pressed={showTable}
            onClick={() => setShowTable((prev) => !prev)}
          >
            {showTable ? 'View Chart' : 'View Data Table'}
          </Button>
        </div>
      </div>

      {loading ? (
        <Skeleton variant="chart" />
      ) : points.length === 0 ? (
        <div className="grid h-[210px] place-items-center rounded-[12px] border border-white/6 bg-[#0D0D14]">
          <span className="type-body text-[#8B8FA3]">No telemetry points recorded for this window.</span>
        </div>
      ) : showTable ? (
        <div className="max-h-[240px] overflow-auto rounded-[12px] border border-white/8 bg-[#0D0D14]">
          <table className="w-full border-collapse text-left">
            <thead>
              <tr className="border-b border-white/8 bg-[#171721]">
                <th scope="col" className="type-header px-3 py-2 text-[#A0A4B8]">
                  Timestamp (UTC)
                </th>
                <th scope="col" className="type-header px-3 py-2 text-right text-[#A0A4B8]">
                  {primaryLabel} ({unit})
                </th>
                {secondaryLabel ? (
                  <th scope="col" className="type-header px-3 py-2 text-right text-[#A0A4B8]">
                    {secondaryLabel}
                  </th>
                ) : null}
                <th scope="col" className="type-header px-3 py-2 text-right text-[#A0A4B8]">
                  vs Baseline
                </th>
              </tr>
            </thead>
            <tbody>
              {points.map((pt, idx) => {
                const primaryFinite = Number.isFinite(pt.primary);
                const secondaryFinite = pt.secondary !== undefined && Number.isFinite(pt.secondary);
                const diff =
                  primaryFinite && computed.baselineVal > 0
                    ? ((pt.primary - computed.baselineVal) / computed.baselineVal) * 100
                    : null;
                return (
                  <tr key={`${pt.ts}-${idx}`} className="border-t border-white/6">
                    <td className="type-mono-sm px-3 py-1.5 text-[#A0A4B8]">
                      {formatTimeLabel(pt.ts, range)}
                    </td>
                    <td className="type-mono-sm px-3 py-1.5 text-right text-[#F8FAFC]">
                      {primaryFinite ? formatValue(pt.primary) : '—'}
                    </td>
                    {secondaryLabel ? (
                      <td className="type-mono-sm px-3 py-1.5 text-right text-[#4FD1C5]">
                        {secondaryFinite ? formatValue(pt.secondary!) : '—'}
                      </td>
                    ) : null}
                    <td className="type-mono-sm px-3 py-1.5 text-right text-[#A0A4B8]">
                      {diff !== null ? `${diff >= 0 ? '+' : ''}${diff.toFixed(1)}%` : '—'}
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      ) : (
        <div
          tabIndex={0}
          role="region"
          aria-label={`${title} interactive area chart. Use Left and Right arrow keys to scrub data points.`}
          onKeyDown={handleKeyDown}
          className="relative rounded-[12px] border border-white/6 bg-[#0D0D14] p-2 focus-visible:outline-2 focus-visible:outline-[#9D86FF]"
        >
          <svg
            viewBox={`0 0 ${SVG_W} ${SVG_H}`}
            className="h-[210px] w-full overflow-visible select-none"
            role="img"
            aria-label={`${title} over ${range}`}
            onMouseMove={handleSvgMouseMove}
            onMouseLeave={() => setActiveIdx(null)}
          >
            <defs>
              <linearGradient id={areaGradId} x1="0" y1="0" x2="0" y2="1">
                <stop offset="0%" stopColor="#8B6EFF" stopOpacity="0.28" />
                <stop offset="100%" stopColor="#8B6EFF" stopOpacity="0.02" />
              </linearGradient>

              <pattern
                id={hatchId}
                width="8"
                height="8"
                patternUnits="userSpaceOnUse"
                patternTransform="rotate(45)"
              >
                <line x1="0" y1="0" x2="0" y2="8" stroke="var(--hatch-stroke-violet)" strokeWidth="1.5" />
              </pattern>

              <clipPath id={peakClipId}>
                <rect
                  x={computed.peakStartX.toFixed(1)}
                  y={PAD_T}
                  width={computed.peakWidth.toFixed(1)}
                  height={PLOT_H}
                />
              </clipPath>
            </defs>

            {/* Horizontal grid lines */}
            {[0, 0.5, 1].map((frac) => {
              const y = PAD_T + PLOT_H * frac;
              const val = computed.maxVal - (computed.maxVal - computed.minVal) * frac;
              return (
                <g key={frac}>
                  <line
                    x1={PAD_L}
                    y1={y.toFixed(1)}
                    x2={PAD_L + PLOT_W}
                    y2={y.toFixed(1)}
                    stroke="rgba(255,255,255,0.06)"
                    strokeWidth="1"
                  />
                  <text
                    x={PAD_L - 6}
                    y={(y + 3).toFixed(1)}
                    textAnchor="end"
                    fill="#8B8FA3"
                    fontSize="10"
                    fontFamily="var(--font-mono)"
                  >
                    {formatValue(val)}
                  </text>
                </g>
              );
            })}

            {/* 24h Baseline dashed line + pill tag */}
            <line
              x1={PAD_L}
              y1={computed.baselineY.toFixed(1)}
              x2={PAD_L + PLOT_W}
              y2={computed.baselineY.toFixed(1)}
              stroke="#9D86FF"
              strokeOpacity="0.45"
              strokeWidth="1"
              strokeDasharray="4 4"
            />
            <rect
              x={PAD_L + 6}
              y={Math.max(4, computed.baselineY - 17).toFixed(1)}
              width="78"
              height="15"
              rx="7.5"
              fill="#171721"
              stroke="rgba(157,134,255,0.35)"
            />
            <text
              x={PAD_L + 45}
              y={Math.max(14, computed.baselineY - 7).toFixed(1)}
              textAnchor="middle"
              fill="#A5B4FC"
              fontSize="9"
              fontFamily="var(--font-mono)"
            >
              24h Baseline
            </text>

            {/* Primary gradient area fill */}
            {areaPath ? <path d={areaPath} fill={`url(#${areaGradId})`} /> : null}

            {/* 45-deg diagonal hatch over peak comparison band */}
            {areaPath ? (
              <path d={areaPath} fill={`url(#${hatchId})`} clipPath={`url(#${peakClipId})`} />
            ) : null}

            {/* Primary smooth line */}
            {primaryLinePath ? (
              <path d={primaryLinePath} fill="none" stroke="#8B6EFF" strokeWidth="2" strokeLinecap="round" />
            ) : null}

            {/* Secondary dashed line */}
            {secondaryLinePath ? (
              <path
                d={secondaryLinePath}
                fill="none"
                stroke="#4FD1C5"
                strokeWidth="1.75"
                strokeDasharray="4 3"
                strokeLinecap="round"
              />
            ) : null}

            {/* X-axis edge timestamps */}
            <text
              x={PAD_L}
              y={SVG_H - 6}
              textAnchor="start"
              fill="#8B8FA3"
              fontSize="10"
              fontFamily="var(--font-mono)"
            >
              {formatTimeLabel(points[0]!.ts, range)}
            </text>
            <text
              x={PAD_L + PLOT_W}
              y={SVG_H - 6}
              textAnchor="end"
              fill="#8B8FA3"
              fontSize="10"
              fontFamily="var(--font-mono)"
            >
              {formatTimeLabel(points[points.length - 1]!.ts, range)}
            </text>

            {/* Active scrub vertical guide + glowing point ring */}
            {scrubbedCoord ? (
              <g>
                <line
                  x1={scrubbedCoord.x.toFixed(1)}
                  y1={PAD_T}
                  x2={scrubbedCoord.x.toFixed(1)}
                  y2={PAD_T + PLOT_H}
                  stroke="#9D86FF"
                  strokeOpacity="0.65"
                  strokeWidth="1"
                />
                <circle
                  cx={scrubbedCoord.x.toFixed(1)}
                  cy={scrubbedCoord.y.toFixed(1)}
                  r="7"
                  fill="#8B6EFF"
                  fillOpacity="0.28"
                />
                <circle
                  cx={scrubbedCoord.x.toFixed(1)}
                  cy={scrubbedCoord.y.toFixed(1)}
                  r="4"
                  fill="#8B6EFF"
                  stroke="#F8FAFC"
                  strokeWidth="1.5"
                />
              </g>
            ) : null}
          </svg>

          {/* Comparison tooltip & legend strip */}
          <div className="mt-1 flex flex-wrap items-center justify-between gap-2 border-t border-white/6 px-2 pt-2">
            <div className="flex flex-wrap items-center gap-3">
              <span className="type-meta inline-flex items-center gap-1.5 text-[#A0A4B8]">
                <span className="inline-block h-0.5 w-3 rounded-full bg-[#8B6EFF]" />
                {primaryLabel}
              </span>
              {secondaryLabel ? (
                <span className="type-meta inline-flex items-center gap-1.5 text-[#A0A4B8]">
                  <span className="inline-block h-0.5 w-3 border-t border-dashed border-[#4FD1C5]" />
                  {secondaryLabel}
                </span>
              ) : null}
            </div>

            {scrubbedPoint ? (
              <div
                aria-live="polite"
                className="flex flex-wrap items-center gap-2 rounded-[10px] border border-white/12 bg-[#171721] px-2.5 py-1"
              >
                <span className="type-mono-sm text-[#8B8FA3]">
                  {formatTimeLabel(scrubbedPoint.ts, range)}
                </span>
                <span className="type-mono-sm text-[#F8FAFC]">
                  {Number.isFinite(scrubbedPoint.primary)
                    ? `${formatValue(scrubbedPoint.primary)} ${unit}`
                    : '—'}
                </span>
                {secondaryLabel &&
                scrubbedPoint.secondary !== undefined &&
                Number.isFinite(scrubbedPoint.secondary) ? (
                  <span className="type-mono-sm text-[#4FD1C5]">
                    {secondaryLabel}: {formatValue(scrubbedPoint.secondary)}
                  </span>
                ) : null}
                {Number.isFinite(scrubbedPoint.primary) ? (
                  <span
                    className={cn(
                      'type-mono-sm',
                      scrubbedDeltaPct >= 0 ? 'text-[#34D399]' : 'text-[#60A5FA]',
                    )}
                  >
                    ({scrubbedDeltaPct >= 0 ? '+' : ''}
                    {scrubbedDeltaPct.toFixed(1)}%)
                  </span>
                ) : null}
              </div>
            ) : null}
          </div>
        </div>
      )}
    </section>
  );
}
