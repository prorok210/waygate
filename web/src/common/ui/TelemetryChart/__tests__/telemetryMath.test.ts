import { describe, expect, it } from 'vitest';
import {
  niceBinaryBytesMax,
  niceDecimalMax,
  niceIntegerMax,
  resolveTelemetryAxisScale,
} from '@/common/telemetryScale';
import { buildPlotSeries, interpolateSeriesAtTs, selectXAxisTickTimestamps } from '../telemetryMath';

describe('telemetryMath: buildPlotSeries & gap detection', () => {
  it('sorts points ascending by ts, drops non-finite ts, and deduplicates identical timestamps', () => {
    const built = buildPlotSeries([
      { ts: 1200, primary: 30 },
      { ts: Number.NaN, primary: 99 },
      { ts: 1000, primary: 10 },
      { ts: 1100, primary: 20 },
      { ts: 1100, primary: 25 },
    ]);

    expect(built.sourcePoints.map((p) => [p.ts, p.primary])).toEqual([
      [1000, 10],
      [1100, 25],
      [1200, 30],
    ]);
    expect(built.minTs).toBe(1000);
    expect(built.maxTs).toBe(1200);
    expect(built.plotPoints.some((p) => p.isGap)).toBe(false);
  });

  it('inserts a synthetic gap marker when a timestamp jump exceeds 2.5x median step', () => {
    const built = buildPlotSeries([
      { ts: 1000, primary: 10 },
      { ts: 1060, primary: 20 },
      { ts: 1120, primary: 30 },
      { ts: 1720, primary: 40 },
      { ts: 1780, primary: 50 },
    ]);

    expect(built.plotPoints).toHaveLength(6);
    const gapPoint = built.plotPoints.find((p) => p.isGap);
    expect(gapPoint).toBeDefined();
    expect(gapPoint).toMatchObject({
      ts: 1420,
      primary: null,
      secondary: null,
      isGap: true,
    });
  });

  it('detects gaps in 3-point series where delta array has even length', () => {
    const built = buildPlotSeries([
      { ts: 1000, primary: 15 },
      { ts: 1060, primary: 35 },
      { ts: 1660, primary: 55 },
    ]);

    expect(built.plotPoints).toHaveLength(4);
    expect(built.plotPoints.some((p) => p.isGap)).toBe(true);
    const inGap = interpolateSeriesAtTs(built, 1360);
    expect(inGap).toMatchObject({ inGap: true, val: null, snappedSourceIndex: null });
  });

  it('does not insert gap breaks for 2-point sparse fixtures', () => {
    const built = buildPlotSeries([
      { ts: 1733072400, primary: 40 },
      { ts: 1733074200, primary: 80 },
    ]);

    expect(built.plotPoints).toHaveLength(2);
    expect(built.plotPoints.every((p) => !p.isGap)).toBe(true);
  });
});

describe('telemetryMath: monotoneX interpolation', () => {
  it('returns exact values at sample timestamps and smooth monotonic intermediate values', () => {
    const built = buildPlotSeries([
      { ts: 1000, primary: 10, secondary: 20, total: 4096 },
      { ts: 1060, primary: 50, secondary: 40, total: 4096 },
      { ts: 1120, primary: 30, secondary: 60, total: 4096 },
    ]);

    const atStart = interpolateSeriesAtTs(built, 1000);
    expect(atStart).toMatchObject({
      ts: 1000,
      val: 10,
      secVal: 20,
      total: 4096,
      inGap: false,
      snappedSourceIndex: 0,
    });

    const atMidFirst = interpolateSeriesAtTs(built, 1030);
    expect(atMidFirst).not.toBeNull();
    expect(atMidFirst!.inGap).toBe(false);
    expect(atMidFirst!.snappedSourceIndex).toBeNull();
    expect(atMidFirst!.val).toBeGreaterThan(10);
    expect(atMidFirst!.val).toBeLessThan(50);
    expect(atMidFirst!.secVal).toBeCloseTo(30, 5);
    expect(atMidFirst!.total).toBe(4096);

    const atPeak = interpolateSeriesAtTs(built, 1060);
    expect(atPeak?.val).toBeCloseTo(50, 6);
    expect(atPeak?.snappedSourceIndex).toBe(1);
  });

  it('reports inGap=true inside missing telemetry windows without fabricating values', () => {
    const built = buildPlotSeries([
      { ts: 1000, primary: 10 },
      { ts: 1060, primary: 20 },
      { ts: 1120, primary: 30 },
      { ts: 1720, primary: 40 },
      { ts: 1780, primary: 50 },
    ]);

    const inGap = interpolateSeriesAtTs(built, 1400);
    expect(inGap).toMatchObject({
      ts: 1400,
      val: null,
      secVal: null,
      inGap: true,
    });

    const rightSegment = interpolateSeriesAtTs(built, 1750);
    expect(rightSegment?.inGap).toBe(false);
    expect(rightSegment?.val).toBeCloseTo(45, 5);
  });

  it('keeps continuous interpolation across dense 7d hourly series without snapping segments flat', () => {
    const startTs = 1_733_000_000;
    const sevenDayPoints = Array.from({ length: 169 }, (_, idx) => ({
      ts: startTs + idx * 3600,
      primary: idx % 2 === 0 ? 100 : 200,
    }));
    const built = buildPlotSeries(sevenDayPoints);

    // 10 minutes into a 1h step on a 7d window (would previously snap to startTs because span*0.004 > 2400s)
    const sample10m = interpolateSeriesAtTs(built, startTs + 600);
    expect(sample10m).not.toBeNull();
    expect(sample10m!.inGap).toBe(false);
    expect(sample10m!.snappedSourceIndex).toBeNull();
    expect(sample10m!.val!).toBeGreaterThan(100);
    expect(sample10m!.val!).toBeLessThan(150);

    // Midpoint between idx 0 (100) and idx 1 (200) progresses strictly smoothly
    const sampleMid = interpolateSeriesAtTs(built, startTs + 1800);
    expect(sampleMid?.val).toBeGreaterThan(sample10m!.val!);
    expect(sampleMid?.val).toBeLessThan(200);
    expect(sampleMid?.snappedSourceIndex).toBeNull();

    // Hovering right on vertex sets snappedSourceIndex cleanly
    const sampleAtPeak = interpolateSeriesAtTs(built, startTs + 3600);
    expect(sampleAtPeak?.snappedSourceIndex).toBe(1);
    expect(sampleAtPeak?.val).toBeCloseTo(200, 6);
  });
});

describe('telemetryMath: tick selection & nice axis bounds', () => {
  it('selects evenly spaced X-axis timestamps without collisions', () => {
    expect(selectXAxisTickTimestamps(1000, 1000, 4)).toEqual([1000]);
    expect(selectXAxisTickTimestamps(1733082300, 1733168700, 4)).toEqual([
      1733082300, 1733111100, 1733139900, 1733168700,
    ]);
  });

  it('computes clean integer, decimal, and binary-byte axis bounds', () => {
    expect(niceIntegerMax(0)).toBe(2);
    expect(niceIntegerMax(3)).toBe(4);
    expect(niceIntegerMax(17)).toBe(20);
    expect(niceIntegerMax(17) % 2).toBe(0);

    expect(niceDecimalMax(0)).toBe(1);
    expect(niceDecimalMax(0.42)).toBeCloseTo(0.5, 5);
    expect(niceDecimalMax(148)).toBe(200);

    const gib = 1024 ** 3;
    expect(niceBinaryBytesMax(2.2 * gib, 4 * gib)).toBe(4 * gib);
    expect(niceBinaryBytesMax(256 * 1024 ** 2, 16 * gib)).toBe(512 * 1024 ** 2);
  });

  it('resolves consistent axis bounds and unit tick formatters across metric kinds', () => {
    const gib = 1024 ** 3;
    const ramScale = resolveTelemetryAxisScale('bytes', [{ ts: 1000, primary: 2.1 * gib, total: 4 * gib }], {
      initialMaxTotal: 4 * gib,
    });
    expect(ramScale.yAxisMax).toBe(4 * gib);
    expect(ramScale.formatAxisTick(2 * gib)).toBe('2.0 GiB');
    expect(ramScale.formatTotal?.(4 * gib)).toBe('4.0 GiB');

    const netScale = resolveTelemetryAxisScale('throughput', [{ ts: 1000, primary: 148_000_000 }]);
    expect(netScale.yAxisMax).toBe(200_000_000);
    expect(netScale.formatAxisTick(100_000_000)).toBe('100 Mbps');

    const usersScale = resolveTelemetryAxisScale('integer', [{ ts: 1000, primary: 17 }], {
      unitLabel: 'польз.',
    });
    expect(usersScale.yAxisMax).toBe(20);
    expect(usersScale.formatAxisTick(10)).toBe('10 польз.');

    const loadScale = resolveTelemetryAxisScale('decimal', [{ ts: 1000, primary: 0.42 }], {
      unitLabel: 'load1',
      decimals: 2,
    });
    expect(loadScale.yAxisMax).toBeCloseTo(0.5, 5);
    expect(loadScale.formatAxisTick(0.25)).toBe('0.25 load1');

    const idleNetScale = resolveTelemetryAxisScale('throughput', [
      { ts: 1000, primary: 0, secondary: 0 },
      { ts: 1060, primary: 0, secondary: 0 },
    ]);
    expect(idleNetScale.yAxisMax).toBe(2);
    expect([
      idleNetScale.formatAxisTick(2),
      idleNetScale.formatAxisTick(1),
      idleNetScale.formatAxisTick(0),
    ]).toEqual(['2 bps', '1 bps', '0']);

    const cpuScale = resolveTelemetryAxisScale('percent', [{ ts: 1000, primary: 42 }]);
    expect(cpuScale.yAxisMax).toBe(100);
    expect(cpuScale.formatAxisTick(50)).toBe('50%');
  });
});
