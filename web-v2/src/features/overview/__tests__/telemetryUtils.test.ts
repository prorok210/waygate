import { describe, expect, it } from 'vitest';
import type { MetricPointDTO } from '../../../api/types';
import {
  buildSmoothSvgPath,
  computeSeriesStats,
  extractMetricSeries,
  formatBitsPerSec,
  formatBytesGiB,
  formatMetricValue,
  formatUtcTime,
} from '../telemetryUtils';

const SAMPLE_POINTS: MetricPointDTO[] = [
  {
    ts: 1733074800,
    cpu_pct: 22.4,
    mem_used_bytes: 1024 ** 3,
    mem_total_bytes: 4 * 1024 ** 3,
    net_rx_bps: 48_000_000,
    net_tx_bps: 32_000_000,
    disk_used_pct: 40,
    load1: 0.45,
    xray_up_ratio: 1,
    active_users: 18,
  },
  {
    ts: 1733075400,
    cpu_pct: 48.0,
    mem_used_bytes: 2 * 1024 ** 3,
    mem_total_bytes: 4 * 1024 ** 3,
    net_rx_bps: 148_200_000,
    net_tx_bps: 112_400_000,
    disk_used_pct: 42,
    load1: 1.1,
    xray_up_ratio: 1,
    active_users: 48,
  },
  {
    ts: 1733076000,
    cpu_pct: 31.0,
    mem_used_bytes: 1.5 * 1024 ** 3,
    mem_total_bytes: 4 * 1024 ** 3,
    net_rx_bps: 92_000_000,
    net_tx_bps: 74_000_000,
    disk_used_pct: 41,
    load1: 0.72,
    xray_up_ratio: 0.5,
    active_users: 34,
  },
];

describe('telemetryUtils', () => {
  it('formats bits per second across 0, bps, Kbps, Mbps, Gbps and clamps invalid inputs', () => {
    expect(formatBitsPerSec(0)).toEqual({
      value: '0.0',
      unit: 'Mbps',
      numericMbps: 0,
      formatted: '0.0 Mbps',
    });
    expect(formatBitsPerSec(-50)).toEqual({
      value: '0.0',
      unit: 'Mbps',
      numericMbps: 0,
      formatted: '0.0 Mbps',
    });
    expect(formatBitsPerSec(Number.NaN).formatted).toBe('0.0 Mbps');
    expect(formatBitsPerSec(640).formatted).toBe('640 bps');
    expect(formatBitsPerSec(12_400).formatted).toBe('12.4 Kbps');
    expect(formatBitsPerSec(148_200_000).formatted).toBe('148.2 Mbps');
    expect(formatBitsPerSec(2_450_000_000).formatted).toBe('2.45 Gbps');
  });

  it('formats GiB and deterministic UTC times', () => {
    expect(formatBytesGiB(0)).toBe('0.0 GiB');
    expect(formatBytesGiB(2 * 1024 ** 3)).toBe('2.0 GiB');
    expect(formatBytesGiB(128 * 1024 ** 3)).toBe('128 GiB');

    expect(formatUtcTime(1733074800)).toBe('17:40 UTC');
    expect(formatUtcTime(1733074805, true)).toBe('17:40:05 UTC');
    expect(formatUtcTime('2026-01-01T05:06:07Z', true)).toBe('05:06:07 UTC');
    expect(formatUtcTime('invalid')).toBe('--:-- UTC');
  });

  it('extracts all 4 metric series and guards mem_total_bytes === 0', () => {
    const throughput = extractMetricSeries(SAMPLE_POINTS, 'throughput');
    expect(throughput.primaryLabel).toBe('RX / Primary');
    expect(throughput.secondaryLabel).toBe('TX (dashed)');
    expect(throughput.primaryValues).toEqual([48, 148.2, 92]);
    expect(throughput.secondaryValues).toEqual([32, 112.4, 74]);

    const cpu = extractMetricSeries(SAMPLE_POINTS, 'cpu');
    expect(cpu.primaryValues).toEqual([22.4, 48, 31]);
    expect(cpu.secondaryValues).toEqual([25, 50, 37.5]);

    const basePoint = SAMPLE_POINTS[0]!;
    const zeroMemPoints: MetricPointDTO[] = [{ ...basePoint, mem_total_bytes: 0 }];
    const ramZero = extractMetricSeries(zeroMemPoints, 'ram');
    expect(ramZero.primaryValues).toEqual([0]);

    const users = extractMetricSeries(SAMPLE_POINTS, 'users');
    expect(users.secondaryValues).toBeNull();
    expect(users.primaryValues).toEqual([18, 48, 34]);

    expect(formatMetricValue(148.24, 'throughput')).toBe('148.2 Mbps');
    expect(formatMetricValue(26.44, 'cpu')).toBe('26.4%');
    expect(formatMetricValue(48.2, 'users')).toBe('48 users');
  });

  it('computes series stats for 0, 1, and multi-point series without division by zero', () => {
    expect(computeSeriesStats([])).toBeNull();

    expect(computeSeriesStats([42])).toEqual({
      min: 42,
      max: 42,
      avg: 42,
      latest: 42,
      peakIndex: 0,
      peakWindowStartIdx: 0,
      peakWindowEndIdx: 0,
      deltaVsBaselinePct: 0,
    });

    expect(computeSeriesStats([0, 0, 0])?.deltaVsBaselinePct).toBe(0);

    const stats = computeSeriesStats([50, 150, 100]);
    expect(stats).not.toBeNull();
    expect(stats?.min).toBe(50);
    expect(stats?.max).toBe(150);
    expect(stats?.avg).toBe(100);
    expect(stats?.latest).toBe(100);
    expect(stats?.peakIndex).toBe(1);
    expect(stats?.peakWindowStartIdx).toBeLessThan(stats!.peakWindowEndIdx);
  });

  it('builds monotone cubic Bezier paths clamped strictly inside plot bounds', () => {
    expect(buildSmoothSvgPath([], 200, 10)).toEqual({ linePath: '', areaPath: '' });
    expect(buildSmoothSvgPath([{ x: 100, y: 120 }], 200, 10)).toEqual({
      linePath: 'M100.0,120.0',
      areaPath: '',
    });

    // Steep step edge that would overshoot in naive Catmull-Rom
    const coords = [
      { x: 50, y: 200 },
      { x: 150, y: 200 },
      { x: 250, y: 20 },
      { x: 350, y: 20 },
    ];
    const { linePath, areaPath } = buildSmoothSvgPath(coords, 200, 20);
    expect(linePath.startsWith('M50.0,200.0 C')).toBe(true);
    expect(areaPath.endsWith('L350.0,200.0 L50.0,200.0 Z')).toBe(true);

    // Every Y coordinate in path must remain inside [20, 200]
    const matches = [...linePath.matchAll(/,(-?\d+\.\d+)/g)].map((m) => Number(m[1]));
    for (const y of matches) {
      expect(y).toBeGreaterThanOrEqual(20);
      expect(y).toBeLessThanOrEqual(200);
    }
  });

  it('sanitizes non-finite mem_used_bytes and mem_total_bytes in cpu and ram series', () => {
    const basePoint = SAMPLE_POINTS[0]!;
    const badPoints: MetricPointDTO[] = [
      { ...basePoint, mem_used_bytes: Number.NaN, mem_total_bytes: 4 * 1024 ** 3 },
      { ...basePoint, mem_used_bytes: Number.POSITIVE_INFINITY, mem_total_bytes: 4 * 1024 ** 3 },
      { ...basePoint, mem_used_bytes: 2 * 1024 ** 3, mem_total_bytes: Number.POSITIVE_INFINITY },
      { ...basePoint, mem_used_bytes: 2 * 1024 ** 3, mem_total_bytes: 4 * 1024 ** 3 },
    ];

    const cpuSeries = extractMetricSeries(badPoints, 'cpu');
    expect(cpuSeries.secondaryValues).toEqual([0, 0, 0, 50]);
    for (const v of cpuSeries.secondaryValues ?? []) {
      expect(Number.isFinite(v)).toBe(true);
    }

    const ramSeries = extractMetricSeries(badPoints, 'ram');
    expect(ramSeries.primaryValues).toEqual([0, 0, 0, 50]);
    for (const v of ramSeries.primaryValues) {
      expect(Number.isFinite(v)).toBe(true);
    }
  });
});
