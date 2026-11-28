import type { WaygateApiClient } from "../api/client";
import type {
  MetricsSummaryDTO,
  MetricsTimeseriesDTO,
  NodeSummaryMetric,
  TimeseriesRange
} from "../api/types";

export const RANGES: TimeseriesRange[] = ["1h", "6h", "24h", "7d"];

export type MonitoringNodeSelection = number | "all" | null;

export type ClusterLoadStatus = "healthy" | "elevated" | "high" | "offline";

export interface ClusterLoadSummary {
  totalNodes: number;
  enabledNodes: number;
  disabledNodes: number;
  onlineNodes: number;
  activeDevices: number;
  avgCpuPct: number;
  peakCpuPct: number;
  peakCpuNodeName: string;
  totalMemUsedBytes: number;
  totalMemTotalBytes: number;
  clusterMemPct: number;
  peakMemPct: number;
  peakMemNodeName: string;
  avgDiskPct: number;
  peakDiskPct: number;
  totalRxBps: number;
  totalTxBps: number;
  totalTrafficBps: number;
  overallStatus: ClusterLoadStatus;
}

export interface ClusterAggregatedPoint {
  ts: number;
  avg_cpu_pct: number;
  peak_cpu_pct: number;
  mem_used_bytes: number;
  mem_total_bytes: number;
  avg_disk_used_pct: number;
  peak_disk_used_pct: number;
  net_rx_bps: number;
  net_tx_bps: number;
}

export interface ClusterTimeseriesData {
  range: TimeseriesRange;
  points: ClusterAggregatedPoint[];
}

function emptyClusterLoadSummary(): ClusterLoadSummary {
  return {
    totalNodes: 0,
    enabledNodes: 0,
    disabledNodes: 0,
    onlineNodes: 0,
    activeDevices: 0,
    avgCpuPct: 0,
    peakCpuPct: 0,
    peakCpuNodeName: "",
    totalMemUsedBytes: 0,
    totalMemTotalBytes: 0,
    clusterMemPct: 0,
    peakMemPct: 0,
    peakMemNodeName: "",
    avgDiskPct: 0,
    peakDiskPct: 0,
    totalRxBps: 0,
    totalTxBps: 0,
    totalTrafficBps: 0,
    overallStatus: "offline"
  };
}

function classifyClusterLoadStatus(stats: {
  onlineNodes: number;
  enabledNodes: number;
  avgCpuPct: number;
  peakCpuPct: number;
  clusterMemPct: number;
  peakMemPct: number;
  peakDiskPct: number;
}): ClusterLoadStatus {
  if (stats.onlineNodes === 0) {
    return "offline";
  }
  if (
    stats.onlineNodes < stats.enabledNodes ||
    stats.peakCpuPct >= 85 ||
    stats.clusterMemPct >= 85 ||
    stats.peakMemPct >= 85 ||
    stats.peakDiskPct >= 90
  ) {
    return "high";
  }
  if (
    stats.avgCpuPct >= 65 ||
    stats.peakCpuPct >= 75 ||
    stats.clusterMemPct >= 75 ||
    stats.peakMemPct >= 75 ||
    stats.peakDiskPct >= 80
  ) {
    return "elevated";
  }
  return "healthy";
}

export function selectClusterTimeseriesNodeIds(nodes: NodeSummaryMetric[]): number[] {
  const enabled = nodes.filter((n) => n.enabled);
  const pool = enabled.length > 0 ? enabled : nodes;
  return pool.map((n) => n.node_id);
}

export function computeClusterLoadSummary(nodes: NodeSummaryMetric[]): ClusterLoadSummary {
  const totalNodes = nodes.length;
  if (totalNodes === 0) {
    return emptyClusterLoadSummary();
  }

  const enabledPool = nodes.filter((n) => n.enabled);
  const enabledNodes = enabledPool.length;
  const disabledNodes = totalNodes - enabledNodes;
  const reporting = enabledPool.filter((n) => n.xray_up);
  const onlineNodes = reporting.length;
  const samplePool =
    reporting.length > 0 ? reporting : enabledPool.length > 0 ? enabledPool : nodes;

  let cpuSum = 0;
  let peakCpuPct = -1;
  let peakCpuNodeName = samplePool[0].name;
  let peakMemPct = -1;
  let peakMemNodeName = "";
  let totalMemUsedBytes = 0;
  let totalMemTotalBytes = 0;
  let diskSum = 0;
  let peakDiskPct = 0;

  for (const node of samplePool) {
    const cpu = Number.isFinite(node.cpu_pct) ? Math.max(0, node.cpu_pct) : 0;
    const disk = Number.isFinite(node.disk_used_pct) ? Math.max(0, node.disk_used_pct) : 0;
    const memUsed = Math.max(0, node.mem_used_bytes);
    const memTotal = Math.max(0, node.mem_total_bytes);
    const memPct = memTotal > 0 ? (memUsed / memTotal) * 100 : 0;
    cpuSum += cpu;
    diskSum += disk;
    totalMemUsedBytes += memUsed;
    totalMemTotalBytes += memTotal;
    if (cpu > peakCpuPct) {
      peakCpuPct = cpu;
      peakCpuNodeName = node.name;
    }
    if (memTotal > 0 && memPct > peakMemPct) {
      peakMemPct = memPct;
      peakMemNodeName = node.name;
    }
    if (disk > peakDiskPct) {
      peakDiskPct = disk;
    }
  }

  const avgCpuPct = cpuSum / samplePool.length;
  const avgDiskPct = diskSum / samplePool.length;
  const clusterMemPct =
    totalMemTotalBytes > 0 ? (totalMemUsedBytes / totalMemTotalBytes) * 100 : 0;
  const activeDevices = reporting.reduce((acc, n) => acc + Math.max(0, n.active_users), 0);
  const totalRxBps = reporting.reduce((acc, n) => acc + Math.max(0, n.net_rx_bps), 0);
  const totalTxBps = reporting.reduce((acc, n) => acc + Math.max(0, n.net_tx_bps), 0);
  const totalTrafficBps = totalRxBps + totalTxBps;
  const clampedPeakCpu = Math.max(0, peakCpuPct);
  const clampedPeakMem = Math.max(0, peakMemPct);

  const overallStatus = classifyClusterLoadStatus({
    onlineNodes,
    enabledNodes,
    avgCpuPct,
    peakCpuPct: clampedPeakCpu,
    clusterMemPct,
    peakMemPct: clampedPeakMem,
    peakDiskPct
  });

  return {
    totalNodes,
    enabledNodes,
    disabledNodes,
    onlineNodes,
    activeDevices,
    avgCpuPct,
    peakCpuPct: clampedPeakCpu,
    peakCpuNodeName,
    totalMemUsedBytes,
    totalMemTotalBytes,
    clusterMemPct,
    peakMemPct: clampedPeakMem,
    peakMemNodeName,
    avgDiskPct,
    peakDiskPct,
    totalRxBps,
    totalTxBps,
    totalTrafficBps,
    overallStatus
  };
}

const BUCKET_SECONDS_BY_RANGE: Record<TimeseriesRange, number> = {
  "1h": 60,
  "6h": 300,
  "24h": 900,
  "7d": 3600
};

interface NodeBucketSample {
  cpuSum: number;
  diskSum: number;
  memUsedSum: number;
  memTotalSum: number;
  rxSum: number;
  txSum: number;
  count: number;
}

export function aggregateClusterTimeseries(
  seriesList: MetricsTimeseriesDTO[],
  range: TimeseriesRange
): ClusterTimeseriesData {
  const bucketSec = BUCKET_SECONDS_BY_RANGE[range] ?? 60;
  const buckets = new Map<number, Map<number, NodeBucketSample>>();

  for (const series of seriesList) {
    for (const pt of series.points) {
      if (!Number.isFinite(pt.ts)) {
        continue;
      }
      const bucketTs = Math.floor(pt.ts / bucketSec) * bucketSec;
      let byNode = buckets.get(bucketTs);
      if (!byNode) {
        byNode = new Map<number, NodeBucketSample>();
        buckets.set(bucketTs, byNode);
      }
      const existing = byNode.get(series.node_id) ?? {
        cpuSum: 0,
        diskSum: 0,
        memUsedSum: 0,
        memTotalSum: 0,
        rxSum: 0,
        txSum: 0,
        count: 0
      };
      existing.cpuSum += Math.max(0, pt.cpu_pct || 0);
      existing.diskSum += Math.max(0, pt.disk_used_pct || 0);
      existing.memUsedSum += Math.max(0, pt.mem_used_bytes || 0);
      existing.memTotalSum += Math.max(0, pt.mem_total_bytes || 0);
      existing.rxSum += Math.max(0, pt.net_rx_bps || 0);
      existing.txSum += Math.max(0, pt.net_tx_bps || 0);
      existing.count += 1;
      byNode.set(series.node_id, existing);
    }
  }

  const sortedTs = Array.from(buckets.keys()).sort((a, b) => a - b);
  const points: ClusterAggregatedPoint[] = sortedTs.map((ts) => {
    const byNode = buckets.get(ts)!;
    const nodeCount = byNode.size;
    let cpuSum = 0;
    let peakCpu = 0;
    let diskSum = 0;
    let peakDisk = 0;
    let memUsed = 0;
    let memTotal = 0;
    let rx = 0;
    let tx = 0;

    for (const sample of byNode.values()) {
      const cpu = sample.cpuSum / sample.count;
      const disk = sample.diskSum / sample.count;
      cpuSum += cpu;
      diskSum += disk;
      if (cpu > peakCpu) {
        peakCpu = cpu;
      }
      if (disk > peakDisk) {
        peakDisk = disk;
      }
      memUsed += sample.memUsedSum / sample.count;
      memTotal += sample.memTotalSum / sample.count;
      rx += sample.rxSum / sample.count;
      tx += sample.txSum / sample.count;
    }

    return {
      ts,
      avg_cpu_pct: nodeCount > 0 ? cpuSum / nodeCount : 0,
      peak_cpu_pct: peakCpu,
      mem_used_bytes: memUsed,
      mem_total_bytes: memTotal,
      avg_disk_used_pct: nodeCount > 0 ? diskSum / nodeCount : 0,
      peak_disk_used_pct: peakDisk,
      net_rx_bps: rx,
      net_tx_bps: tx
    };
  });

  return { range, points };
}

export interface ClusterTimeseriesFetchResult {
  data: ClusterTimeseriesData;
  error: string | null;
  failedCount: number;
  totalCount: number;
}

export async function fetchClusterTimeseries(
  api: WaygateApiClient,
  nodeIds: number[],
  range: TimeseriesRange,
  formatPartialError?: (failed: number, total: number) => string
): Promise<ClusterTimeseriesFetchResult> {
  if (nodeIds.length === 0) {
    return { data: { range, points: [] }, error: null, failedCount: 0, totalCount: 0 };
  }
  const results = await Promise.allSettled(
    nodeIds.map((id) => api.getMetricsTimeseries(id, range))
  );
  const fulfilled: MetricsTimeseriesDTO[] = [];
  let failedCount = 0;
  let firstErr: string | null = null;
  for (const res of results) {
    if (res.status === "fulfilled") {
      fulfilled.push(res.value);
    } else {
      failedCount += 1;
      if (firstErr === null) {
        firstErr =
          res.reason instanceof Error
            ? res.reason.message
            : "Failed to load time-series metrics.";
      }
    }
  }
  let error: string | null = null;
  if (fulfilled.length === 0) {
    error = firstErr;
  } else if (failedCount > 0) {
    error = formatPartialError
      ? formatPartialError(failedCount, nodeIds.length)
      : `Partial cluster telemetry: failed to load ${failedCount} of ${nodeIds.length} nodes.`;
  }
  return {
    data: aggregateClusterTimeseries(fulfilled, range),
    error,
    failedCount,
    totalCount: nodeIds.length
  };
}

export interface MonitoringRefreshResult {
  summary: MetricsSummaryDTO;
  nextNodeId: MonitoringNodeSelection;
  timeseries: MetricsTimeseriesDTO | null;
  clusterTimeseries: ClusterTimeseriesData | null;
  timeseriesError: string | null;
}

export function resolveNextMonitoringSelection(
  current: MonitoringNodeSelection,
  nodes: NodeSummaryMetric[]
): MonitoringNodeSelection {
  if (nodes.length === 0) {
    return null;
  }
  if (current === "all") {
    return nodes.length > 1 ? "all" : nodes[0].node_id;
  }
  if (typeof current === "number" && nodes.some((n) => n.node_id === current)) {
    return current;
  }
  return nodes.length > 1 ? "all" : nodes[0].node_id;
}

export function resolveRefreshedTimeseries(
  currentTimeseries: MetricsTimeseriesDTO | null,
  previousNodeId: MonitoringNodeSelection,
  result: Pick<MonitoringRefreshResult, "nextNodeId" | "timeseries">
): MetricsTimeseriesDTO | null {
  if (
    result.nextNodeId === null ||
    result.nextNodeId === "all" ||
    (result.nextNodeId !== previousNodeId && !result.timeseries)
  ) {
    return null;
  }
  return result.timeseries ?? currentTimeseries;
}

export async function refreshMonitoringWithSeries(
  api: WaygateApiClient,
  options: {
    selectedNodeId: MonitoringNodeSelection;
    range: TimeseriesRange;
    formatPartialError?: (failed: number, total: number) => string;
  }
): Promise<MonitoringRefreshResult> {
  const summary = await api.getMetricsSummary();
  const nextNodeId = resolveNextMonitoringSelection(options.selectedNodeId, summary.nodes);

  let timeseries: MetricsTimeseriesDTO | null = null;
  let clusterTimeseries: ClusterTimeseriesData | null = null;
  let timeseriesError: string | null = null;

  if (nextNodeId === "all") {
    const clusterRes = await fetchClusterTimeseries(
      api,
      selectClusterTimeseriesNodeIds(summary.nodes),
      options.range,
      options.formatPartialError
    );
    clusterTimeseries = clusterRes.data;
    timeseriesError = clusterRes.error;
  } else if (nextNodeId !== null) {
    try {
      timeseries = await api.getMetricsTimeseries(nextNodeId, options.range);
    } catch (err) {
      timeseriesError =
        err instanceof Error ? err.message : "Failed to load time-series metrics.";
    }
  }

  return {
    summary,
    nextNodeId,
    timeseries,
    clusterTimeseries,
    timeseriesError
  };
}
