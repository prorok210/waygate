import { finiteOrNull } from '@/common/numbers';
import type { BuiltPlotSeries, InterpolatedTelemetrySample, PlotSeriesDatum } from './telemetryMath';

function steffenSlope3(x0: number, y0: number, x1: number, y1: number, x2: number, y2: number): number {
  const h0 = x1 - x0;
  const h1 = x2 - x1;
  if (h0 <= 0 || h1 <= 0) return 0;
  const s0 = (y1 - y0) / h0;
  const s1 = (y2 - y1) / h1;
  const p = (s0 * h1 + s1 * h0) / (h0 + h1);
  const signSum = (s0 < 0 ? -1 : 1) + (s1 < 0 ? -1 : 1);
  return signSum * Math.min(Math.abs(s0), Math.abs(s1), 0.5 * Math.abs(p)) || 0;
}

function steffenEndpointSlope(x0: number, y0: number, x1: number, y1: number, interiorSlope: number): number {
  const h = x1 - x0;
  return h > 0 ? ((3 * (y1 - y0)) / h - interiorSlope) / 2 : interiorSlope;
}

function evalMonotoneSegment(segment: readonly { ts: number; val: number }[], targetTs: number): number {
  const n = segment.length;
  if (n === 1) return segment[0]!.val;
  if (targetTs <= segment[0]!.ts) return segment[0]!.val;
  if (targetTs >= segment[n - 1]!.ts) return segment[n - 1]!.val;

  let segIdx = 0;
  for (let i = 0; i < n - 1; i += 1) {
    if (targetTs >= segment[i]!.ts && targetTs <= segment[i + 1]!.ts) {
      segIdx = i;
      break;
    }
  }

  const p0 = segment[segIdx]!;
  const p1 = segment[segIdx + 1]!;
  const h = p1.ts - p0.ts;
  if (h <= 0) return p0.val;
  if (n === 2) {
    const u = (targetTs - p0.ts) / h;
    return p0.val + u * (p1.val - p0.val);
  }

  const slopes = new Array<number>(n).fill(0);
  for (let i = 1; i < n - 1; i += 1) {
    slopes[i] = steffenSlope3(
      segment[i - 1]!.ts,
      segment[i - 1]!.val,
      segment[i]!.ts,
      segment[i]!.val,
      segment[i + 1]!.ts,
      segment[i + 1]!.val,
    );
  }
  slopes[0] = steffenEndpointSlope(
    segment[0]!.ts,
    segment[0]!.val,
    segment[1]!.ts,
    segment[1]!.val,
    slopes[1]!,
  );
  slopes[n - 1] = steffenEndpointSlope(
    segment[n - 2]!.ts,
    segment[n - 2]!.val,
    segment[n - 1]!.ts,
    segment[n - 1]!.val,
    slopes[n - 2]!,
  );

  const u = (targetTs - p0.ts) / h;
  const u2 = u * u;
  const u3 = u2 * u;
  const h00 = 2 * u3 - 3 * u2 + 1;
  const h10 = u3 - 2 * u2 + u;
  const h01 = -2 * u3 + 3 * u2;
  const h11 = u3 - u2;
  const raw = h00 * p0.val + h10 * h * slopes[segIdx]! + h01 * p1.val + h11 * h * slopes[segIdx + 1]!;
  const minVal = Math.min(p0.val, p1.val);
  const maxVal = Math.max(p0.val, p1.val);
  return Math.max(minVal, Math.min(maxVal, raw));
}

function localSegmentSnapTolerance(leftTs: number, rightTs: number): number {
  const segSpan = Math.max(0, rightTs - leftTs);
  return segSpan > 0 ? Math.min(segSpan * 0.02, 1.5) : 0;
}

function interpolateFieldAtTs(
  plotPoints: readonly PlotSeriesDatum[],
  field: 'primary' | 'secondary',
  targetTs: number,
  snapTolerance: number,
): number | null {
  let leftIdx = -1;
  for (let i = 0; i < plotPoints.length; i += 1) {
    if (plotPoints[i]!.ts <= targetTs) leftIdx = i;
    else break;
  }
  if (leftIdx === -1) leftIdx = 0;
  const rightIdx = Math.min(plotPoints.length - 1, leftIdx + 1);
  const left = plotPoints[leftIdx]!;
  const right = plotPoints[rightIdx]!;

  if (Math.abs(targetTs - left.ts) <= snapTolerance && left[field] !== null) {
    return left[field];
  }
  if (Math.abs(targetTs - right.ts) <= snapTolerance && right[field] !== null) {
    return right[field];
  }

  if (left[field] === null || right[field] === null || left.isGap || right.isGap) {
    return null;
  }

  let segStart = leftIdx;
  while (segStart > 0 && plotPoints[segStart - 1]![field] !== null && !plotPoints[segStart - 1]!.isGap) {
    segStart -= 1;
  }
  let segEnd = rightIdx;
  while (
    segEnd < plotPoints.length - 1 &&
    plotPoints[segEnd + 1]![field] !== null &&
    !plotPoints[segEnd + 1]!.isGap
  ) {
    segEnd += 1;
  }

  const segment = plotPoints.slice(segStart, segEnd + 1).map((p) => ({ ts: p.ts, val: p[field]! }));
  return evalMonotoneSegment(segment, targetTs);
}

export function interpolateSeriesAtTs(
  series: BuiltPlotSeries,
  rawTs: number,
): InterpolatedTelemetrySample | null {
  const { sourcePoints, plotPoints, minTs, maxTs } = series;
  if (sourcePoints.length === 0 || !Number.isFinite(rawTs)) return null;

  const ts = Math.max(minTs, Math.min(maxTs, rawTs));
  let nearestSourceIndex = 0;
  let nearestDist = Number.POSITIVE_INFINITY;
  for (let i = 0; i < sourcePoints.length; i += 1) {
    const dist = Math.abs(sourcePoints[i]!.ts - ts);
    if (dist < nearestDist) {
      nearestDist = dist;
      nearestSourceIndex = i;
    }
  }

  if (sourcePoints.length === 1) {
    const only = sourcePoints[0]!;
    const val = finiteOrNull(only.primary);
    const secVal = finiteOrNull(only.secondary);
    return {
      ts: only.ts,
      val,
      secVal,
      total: finiteOrNull(only.total),
      inGap: val === null && secVal === null,
      nearestSourceIndex: 0,
      snappedSourceIndex: 0,
    };
  }

  let leftSourceIdx = 0;
  for (let i = 0; i < sourcePoints.length; i += 1) {
    if (sourcePoints[i]!.ts <= ts) leftSourceIdx = i;
    else break;
  }
  const rightSourceIdx = Math.min(sourcePoints.length - 1, leftSourceIdx + 1);
  const snapTolerance = localSegmentSnapTolerance(
    sourcePoints[leftSourceIdx]!.ts,
    sourcePoints[rightSourceIdx]!.ts,
  );
  const val = interpolateFieldAtTs(plotPoints, 'primary', ts, snapTolerance);
  const secVal = interpolateFieldAtTs(plotPoints, 'secondary', ts, snapTolerance);
  const inGap = val === null && secVal === null;
  const nearestTotal = inGap ? null : finiteOrNull(sourcePoints[nearestSourceIndex]!.total);
  const snappedSourceIndex = !inGap && nearestDist <= snapTolerance ? nearestSourceIndex : null;

  return {
    ts,
    val,
    secVal,
    total: nearestTotal,
    inGap,
    nearestSourceIndex,
    snappedSourceIndex,
  };
}
