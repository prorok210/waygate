import type { PlotSeriesDatum } from './telemetryMath';

export interface SvgPoint {
  x: number;
  y: number;
  key: string;
}

export interface SeriesGeometry {
  linePath: string;
  areaPath: string;
  isolatedDots: SvgPoint[];
}

export function fmtSvgCoord(n: number): string {
  const rounded = Math.round(n * 100) / 100;
  return Object.is(rounded, -0) ? '0' : String(rounded);
}

/**
 * Fritsch-Carlson monotone cubic Hermite spline (same shape guarantees as d3.curveMonotoneX):
 * smooth curve that never overshoots local extrema or drops below baseline.
 */
export function buildMonotonePath(pts: readonly SvgPoint[]): string {
  const n = pts.length;
  if (n < 2) return '';
  if (n === 2) {
    return `M${fmtSvgCoord(pts[0]!.x)},${fmtSvgCoord(pts[0]!.y)}L${fmtSvgCoord(pts[1]!.x)},${fmtSvgCoord(pts[1]!.y)}`;
  }

  const dx: number[] = [];
  const slopes: number[] = [];
  for (let i = 0; i < n - 1; i += 1) {
    const d = pts[i + 1]!.x - pts[i]!.x;
    dx.push(d);
    slopes.push(d === 0 ? 0 : (pts[i + 1]!.y - pts[i]!.y) / d);
  }

  const tangents = new Array<number>(n).fill(0);
  tangents[0] = slopes[0]!;
  tangents[n - 1] = slopes[n - 2]!;
  for (let i = 1; i < n - 1; i += 1) {
    const sPrev = slopes[i - 1]!;
    const sNext = slopes[i]!;
    if (sPrev * sNext <= 0) {
      tangents[i] = 0;
    } else {
      const dPrev = dx[i - 1]!;
      const dNext = dx[i]!;
      const common = dPrev + dNext;
      tangents[i] = (3 * common) / ((common + dNext) / sPrev + (common + dPrev) / sNext);
    }
  }

  let d = `M${fmtSvgCoord(pts[0]!.x)},${fmtSvgCoord(pts[0]!.y)}`;
  for (let i = 0; i < n - 1; i += 1) {
    const p0 = pts[i]!;
    const p1 = pts[i + 1]!;
    const h = dx[i]! / 3;
    const c1x = p0.x + h;
    const c1y = p0.y + tangents[i]! * h;
    const c2x = p1.x - h;
    const c2y = p1.y - tangents[i + 1]! * h;
    d += `C${fmtSvgCoord(c1x)},${fmtSvgCoord(c1y)},${fmtSvgCoord(c2x)},${fmtSvgCoord(c2y)},${fmtSvgCoord(p1.x)},${fmtSvgCoord(p1.y)}`;
  }
  return d;
}

export function buildSeriesGeometry(
  plotPoints: readonly PlotSeriesDatum[],
  field: 'primary' | 'secondary',
  xScale: (ts: number) => number,
  yScale: (val: number) => number,
  baselineY: number,
): SeriesGeometry {
  const segments: SvgPoint[][] = [];
  let current: SvgPoint[] = [];

  for (let i = 0; i < plotPoints.length; i += 1) {
    const pt = plotPoints[i]!;
    const val = pt[field];
    if (pt.isGap || val === null || !Number.isFinite(val)) {
      if (current.length > 0) {
        segments.push(current);
        current = [];
      }
      continue;
    }
    const x = xScale(pt.ts);
    const y = yScale(val);
    if (!Number.isFinite(x) || !Number.isFinite(y)) continue;
    current.push({ x, y, key: `${field}-dot-${i}` });
  }
  if (current.length > 0) {
    segments.push(current);
  }

  const lineParts: string[] = [];
  const areaParts: string[] = [];
  const isolatedDots: SvgPoint[] = [];
  const baseStr = fmtSvgCoord(baselineY);

  for (const seg of segments) {
    if (seg.length === 1) {
      isolatedDots.push(seg[0]!);
      continue;
    }
    const segLine = buildMonotonePath(seg);
    lineParts.push(segLine);
    const first = seg[0]!;
    const last = seg[seg.length - 1]!;
    areaParts.push(`${segLine}L${fmtSvgCoord(last.x)},${baseStr}L${fmtSvgCoord(first.x)},${baseStr}Z`);
  }

  return {
    linePath: lineParts.join(' '),
    areaPath: areaParts.join(' '),
    isolatedDots,
  };
}
