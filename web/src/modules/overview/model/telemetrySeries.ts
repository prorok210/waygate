import type { Schemas } from '@/api/types';
import { formatBytes, formatThroughputBitsPerSec } from '@/common/format';
import { clampPercent, safeNonNegative } from '@/common/numbers';
import {
  resolveTelemetryAxisScale,
  type TelemetryAxisScale,
  type TelemetryPoint,
} from '@/common/telemetryScale';

export type TelemetryMetricKey = 'throughput' | 'cpu' | 'ram' | 'users';

export type OverviewChartPoint = TelemetryPoint;

export interface OverviewChartSeries {
  metric: TelemetryMetricKey;
  unit: string;
  yAxisMax?: number;
  maxTotalBytes?: number;
  points: OverviewChartPoint[];
  hasSecondary: boolean;
}

const BUCKET_SECONDS_BY_RANGE: Record<Schemas['TimeseriesRange'], number> = {
  '1h': 60,
  '6h': 300,
  '24h': 900,
  '7d': 3600,
};

function resolveBucketSeconds(rangeOrBucketSec?: Schemas['TimeseriesRange'] | number): number {
  if (typeof rangeOrBucketSec === 'number' && Number.isFinite(rangeOrBucketSec) && rangeOrBucketSec > 0) {
    return Math.round(rangeOrBucketSec);
  }
  if (typeof rangeOrBucketSec === 'string' && rangeOrBucketSec in BUCKET_SECONDS_BY_RANGE) {
    return BUCKET_SECONDS_BY_RANGE[rangeOrBucketSec];
  }
  return 60;
}

interface NodeBucketAcc {
  ts: number;
  netRxSum: number;
  netTxSum: number;
  memUsedSum: number;
  memTotalMax: number;
  activeUsersMax: number;
  sampleCount: number;
  cpuSum: number;
  cpuCount: number;
  diskSum: number;
  diskCount: number;
  load1Sum: number;
  load1Count: number;
  xrayUpSum: number;
  xrayUpCount: number;
}

interface ClusterBucketAcc {
  ts: number;
  netRxBps: number;
  netTxBps: number;
  activeUsers: number;
  memUsedBytes: number;
  memTotalBytes: number;
  cpuSum: number;
  cpuCount: number;
  diskSum: number;
  diskCount: number;
  load1Sum: number;
  load1Count: number;
  xrayUpSum: number;
  xrayUpCount: number;
}

function bucketSingleNodeSeries(
  series: readonly Schemas['MetricPointDTO'][],
  bucketSec: number,
): Map<number, NodeBucketAcc> {
  const nodeBuckets = new Map<number, NodeBucketAcc>();

  for (const pt of series) {
    if (!Number.isFinite(pt.ts)) continue;
    const bucketTs = Math.floor(pt.ts / bucketSec) * bucketSec;
    let acc = nodeBuckets.get(bucketTs);
    if (!acc) {
      acc = {
        ts: bucketTs,
        netRxSum: 0,
        netTxSum: 0,
        memUsedSum: 0,
        memTotalMax: 0,
        activeUsersMax: 0,
        sampleCount: 0,
        cpuSum: 0,
        cpuCount: 0,
        diskSum: 0,
        diskCount: 0,
        load1Sum: 0,
        load1Count: 0,
        xrayUpSum: 0,
        xrayUpCount: 0,
      };
      nodeBuckets.set(bucketTs, acc);
    }

    acc.sampleCount += 1;
    acc.netRxSum += safeNonNegative(pt.net_rx_bps);
    acc.netTxSum += safeNonNegative(pt.net_tx_bps);
    acc.memUsedSum += safeNonNegative(pt.mem_used_bytes);
    acc.memTotalMax = Math.max(acc.memTotalMax, safeNonNegative(pt.mem_total_bytes));
    acc.activeUsersMax = Math.max(acc.activeUsersMax, safeNonNegative(pt.active_users));

    if (Number.isFinite(pt.cpu_pct)) {
      acc.cpuSum += clampPercent(pt.cpu_pct);
      acc.cpuCount += 1;
    }
    if (Number.isFinite(pt.disk_used_pct)) {
      acc.diskSum += clampPercent(pt.disk_used_pct);
      acc.diskCount += 1;
    }
    if (Number.isFinite(pt.load1)) {
      acc.load1Sum += safeNonNegative(pt.load1);
      acc.load1Count += 1;
    }
    if (Number.isFinite(pt.xray_up_ratio)) {
      acc.xrayUpSum += Math.max(0, Math.min(1, pt.xray_up_ratio));
      acc.xrayUpCount += 1;
    }
  }

  return nodeBuckets;
}

export function aggregateClusterTimeseries(
  perNodeSeries: readonly (readonly Schemas['MetricPointDTO'][])[],
  rangeOrBucketSec?: Schemas['TimeseriesRange'] | number,
): Schemas['MetricPointDTO'][] {
  const bucketSec = resolveBucketSeconds(rangeOrBucketSec);
  const buckets = new Map<number, ClusterBucketAcc>();

  for (const series of perNodeSeries) {
    const nodeBuckets = bucketSingleNodeSeries(series, bucketSec);
    for (const nodeAcc of nodeBuckets.values()) {
      let acc = buckets.get(nodeAcc.ts);
      if (!acc) {
        acc = {
          ts: nodeAcc.ts,
          netRxBps: 0,
          netTxBps: 0,
          activeUsers: 0,
          memUsedBytes: 0,
          memTotalBytes: 0,
          cpuSum: 0,
          cpuCount: 0,
          diskSum: 0,
          diskCount: 0,
          load1Sum: 0,
          load1Count: 0,
          xrayUpSum: 0,
          xrayUpCount: 0,
        };
        buckets.set(nodeAcc.ts, acc);
      }

      const n = nodeAcc.sampleCount;
      acc.netRxBps += nodeAcc.netRxSum / n;
      acc.netTxBps += nodeAcc.netTxSum / n;
      acc.memUsedBytes += nodeAcc.memUsedSum / n;
      acc.memTotalBytes += nodeAcc.memTotalMax;
      acc.activeUsers += nodeAcc.activeUsersMax;

      if (nodeAcc.cpuCount > 0) {
        acc.cpuSum += nodeAcc.cpuSum / nodeAcc.cpuCount;
        acc.cpuCount += 1;
      }
      if (nodeAcc.diskCount > 0) {
        acc.diskSum += nodeAcc.diskSum / nodeAcc.diskCount;
        acc.diskCount += 1;
      }
      if (nodeAcc.load1Count > 0) {
        acc.load1Sum += nodeAcc.load1Sum / nodeAcc.load1Count;
        acc.load1Count += 1;
      }
      if (nodeAcc.xrayUpCount > 0) {
        acc.xrayUpSum += nodeAcc.xrayUpSum / nodeAcc.xrayUpCount;
        acc.xrayUpCount += 1;
      }
    }
  }

  return [...buckets.values()]
    .sort((a, b) => a.ts - b.ts)
    .map((acc) => ({
      ts: acc.ts,
      net_rx_bps: acc.netRxBps,
      net_tx_bps: acc.netTxBps,
      active_users: acc.activeUsers,
      mem_used_bytes: acc.memUsedBytes,
      mem_total_bytes: acc.memTotalBytes,
      cpu_pct: acc.cpuCount > 0 ? acc.cpuSum / acc.cpuCount : 0,
      disk_used_pct: acc.diskCount > 0 ? acc.diskSum / acc.diskCount : 0,
      load1: acc.load1Count > 0 ? acc.load1Sum / acc.load1Count : 0,
      xray_up_ratio: acc.xrayUpCount > 0 ? acc.xrayUpSum / acc.xrayUpCount : 0,
    }));
}

interface OverviewMetricDescriptor {
  unit: string;
  fixedYAxisMax?: number;
  hasSecondary: boolean;
  mapPoint: (pt: Schemas['MetricPointDTO']) => OverviewChartPoint;
  formatValue: (safeValue: number, usersUnit: string, lang: 'en' | 'ru') => string;
  resolveAxisScale: (series: OverviewChartSeries, usersUnit: string, lang: 'en' | 'ru') => TelemetryAxisScale;
}

const OVERVIEW_METRIC_DESCRIPTORS: Record<TelemetryMetricKey, OverviewMetricDescriptor> = {
  throughput: {
    unit: 'bps',
    hasSecondary: true,
    mapPoint: (pt) => ({
      ts: pt.ts,
      primary: safeNonNegative(pt.net_rx_bps) * 8,
      secondary: safeNonNegative(pt.net_tx_bps) * 8,
    }),
    formatValue: (safeValue) => formatThroughputBitsPerSec(safeValue),
    resolveAxisScale: (series) => resolveTelemetryAxisScale('throughput', series.points),
  },
  cpu: {
    unit: '%',
    fixedYAxisMax: 100,
    hasSecondary: false,
    mapPoint: (pt) => ({ ts: pt.ts, primary: clampPercent(pt.cpu_pct), secondary: null }),
    formatValue: (safeValue) => `${safeValue.toFixed(1)}%`,
    resolveAxisScale: (series) =>
      resolveTelemetryAxisScale('percent', series.points, {
        fixedYAxisMax: series.yAxisMax ?? 100,
      }),
  },
  ram: {
    unit: 'bytes',
    hasSecondary: false,
    mapPoint: (pt) => {
      const totalBytes = safeNonNegative(pt.mem_total_bytes);
      return {
        ts: pt.ts,
        primary: safeNonNegative(pt.mem_used_bytes),
        secondary: null,
        total: totalBytes > 0 ? totalBytes : null,
      };
    },
    formatValue: (safeValue, _usersUnit, lang) => formatBytes(safeValue, lang),
    resolveAxisScale: (series, _usersUnit, lang) =>
      resolveTelemetryAxisScale('bytes', series.points, {
        initialMaxTotal: series.maxTotalBytes ?? 0,
        lang,
      }),
  },
  users: {
    unit: 'users',
    hasSecondary: false,
    mapPoint: (pt) => ({ ts: pt.ts, primary: safeNonNegative(pt.active_users), secondary: null }),
    formatValue: (safeValue, usersUnit) => `${Math.round(safeValue)} ${usersUnit}`,
    resolveAxisScale: (series, usersUnit) =>
      resolveTelemetryAxisScale('integer', series.points, { unitLabel: usersUnit }),
  },
};

export function extractOverviewTelemetrySeries(
  rawPoints: readonly Schemas['MetricPointDTO'][],
  metric: TelemetryMetricKey,
): OverviewChartSeries {
  const descriptor = OVERVIEW_METRIC_DESCRIPTORS[metric];
  const sorted = [...rawPoints].filter((pt) => Number.isFinite(pt.ts)).sort((a, b) => a.ts - b.ts);
  const points: OverviewChartPoint[] = [];
  let maxTotalBytes = 0;

  for (const pt of sorted) {
    const mapped = descriptor.mapPoint(pt);
    if (mapped.total && mapped.total > maxTotalBytes) {
      maxTotalBytes = mapped.total;
    }
    points.push(mapped);
  }

  return {
    metric,
    unit: descriptor.unit,
    ...(descriptor.fixedYAxisMax !== undefined ? { yAxisMax: descriptor.fixedYAxisMax } : {}),
    ...(metric === 'ram' && maxTotalBytes > 0 ? { maxTotalBytes } : {}),
    points,
    hasSecondary: descriptor.hasSecondary && points.length > 0,
  };
}

export function formatOverviewMetricValue(
  value: number,
  metric: TelemetryMetricKey,
  usersUnit = 'users',
  lang: 'en' | 'ru' = 'en',
): string {
  const safe = Number.isFinite(value) ? Math.max(0, value) : 0;
  return OVERVIEW_METRIC_DESCRIPTORS[metric].formatValue(safe, usersUnit, lang);
}

export function resolveOverviewAxisScale(
  series: OverviewChartSeries,
  metric: TelemetryMetricKey,
  usersUnit: string,
  lang: 'en' | 'ru' = 'en',
): TelemetryAxisScale {
  return OVERVIEW_METRIC_DESCRIPTORS[metric].resolveAxisScale(series, usersUnit, lang);
}
