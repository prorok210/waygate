import type {
  MetricsTimeseriesDTO,
  NodeSummaryMetric,
  SSEStreamStatus,
  TimeseriesRange
} from "../api/types";
import { RefreshIcon } from "../components/Icons";
import { LiveStatusPill } from "../components/LiveStatusPill";
import { Select, type SelectOption } from "../components/Select";
import { TimeSeriesChart } from "../components/TimeSeriesChart";
import { useI18n, type TranslateFn } from "../i18n";
import { formatBps, formatBytes, formatPercent } from "../utils/format";
import {
  classifyNodeHealthTone,
  computeClusterLoadSummary,
  RANGES,
  type ClusterLoadStatus,
  type ClusterLoadSummary,
  type ClusterTimeseriesData,
  type MonitoringNodeSelection
} from "./dashboardHelpers";

function meterTone(
  pct: number,
  normalTone: "is-info" | "is-purple" | "is-healthy" = "is-info"
): string {
  if (pct >= 90) {
    return "is-danger";
  }
  if (pct >= 75) {
    return "is-warn";
  }
  return normalTone;
}

function loadStatusBadge(
  status: ClusterLoadStatus,
  t: TranslateFn
): {
  cls: string;
  dotCls: string;
  label: string;
} {
  switch (status) {
    case "healthy":
      return {
        cls: "wg-ops-pill wg-ops-pill-healthy",
        dotCls: "wg-ops-dot wg-ops-dot-healthy",
        label: t("monitoring.loadStatusHealthy")
      };
    case "elevated":
      return {
        cls: "wg-ops-pill wg-ops-pill-warn",
        dotCls: "wg-ops-dot wg-ops-dot-warn",
        label: t("monitoring.loadStatusElevated")
      };
    case "high":
      return {
        cls: "wg-ops-pill wg-ops-pill-danger",
        dotCls: "wg-ops-dot wg-ops-dot-danger",
        label: t("monitoring.loadStatusHigh")
      };
    case "offline":
      return {
        cls: "wg-ops-pill wg-ops-pill-danger",
        dotCls: "wg-ops-dot wg-ops-dot-danger",
        label: t("monitoring.loadStatusOffline")
      };
  }
}

function ClusterLoadKpiRow({ load }: { load: ClusterLoadSummary }) {
  const { t } = useI18n();
  const statusInfo = loadStatusBadge(load.overallStatus, t);
  const cpuTonePct = Math.max(load.avgCpuPct, load.peakCpuPct);
  const memTonePct = Math.max(load.clusterMemPct, load.peakMemPct);

  return (
    <div className="wg-ops-kpi-grid" style={{ marginBottom: 16 }}>
      <div className="wg-kpi wg-ops-kpi">
        <span className="wg-ops-kpi-label-wrap">
          <span className={statusInfo.dotCls} aria-hidden="true" />
          <span className="wg-kpi-label">{t("monitoring.kpiFleetStatus")}</span>
        </span>
        <span className="wg-ops-kpi-value wg-tabular">
          {load.onlineNodes} / {load.enabledNodes}
        </span>
        <span className="wg-ops-kpi-sub">
          {t("monitoring.kpiFleetOnlineSub", {
            online: load.onlineNodes,
            total: load.enabledNodes,
            devices: load.activeDevices
          })}
          {load.disabledNodes > 0
            ? ` · ${t("monitoring.kpiFleetDisabledSub", { disabled: load.disabledNodes })}`
            : ""}
        </span>
      </div>

      <div className="wg-kpi wg-ops-kpi">
        <span className="wg-ops-kpi-label-wrap">
          <span className="wg-ops-dot wg-ops-dot-info" aria-hidden="true" />
          <span className="wg-kpi-label">{t("monitoring.kpiClusterCpu")}</span>
        </span>
        <span className="wg-ops-kpi-value wg-tabular">{formatPercent(load.avgCpuPct)}</span>
        <div className="wg-ops-kpi-meter">
          <div
            className={`wg-ops-kpi-meter-fill ${meterTone(cpuTonePct, "is-info")}`}
            style={{ width: `${Math.min(100, load.avgCpuPct)}%` }}
          />
        </div>
        <span className="wg-ops-kpi-sub">
          {load.peakCpuNodeName
            ? t("monitoring.kpiClusterCpuSub", {
                peak: formatPercent(load.peakCpuPct),
                node: load.peakCpuNodeName
              })
            : t("common.noData")}
        </span>
      </div>

      <div className="wg-kpi wg-ops-kpi">
        <span className="wg-ops-kpi-label-wrap">
          <span className="wg-ops-dot wg-ops-dot-purple" aria-hidden="true" />
          <span className="wg-kpi-label">{t("monitoring.kpiClusterRam")}</span>
        </span>
        <span className="wg-ops-kpi-value wg-tabular">
          {formatPercent(load.clusterMemPct)}
        </span>
        <div className="wg-ops-kpi-meter">
          <div
            className={`wg-ops-kpi-meter-fill ${meterTone(memTonePct, "is-purple")}`}
            style={{ width: `${Math.min(100, load.clusterMemPct)}%` }}
          />
        </div>
        <span className="wg-ops-kpi-sub wg-tabular">
          {t("monitoring.kpiClusterRamSub", {
            used: formatBytes(load.totalMemUsedBytes),
            total: formatBytes(load.totalMemTotalBytes)
          })}
          {load.peakMemNodeName
            ? ` · ${t("monitoring.kpiClusterRamPeakSub", {
                peak: formatPercent(load.peakMemPct),
                node: load.peakMemNodeName
              })}`
            : ""}
        </span>
      </div>

      <div className="wg-kpi wg-ops-kpi">
        <span className="wg-ops-kpi-label-wrap">
          <span className="wg-ops-dot wg-ops-dot-healthy" aria-hidden="true" />
          <span className="wg-kpi-label">{t("monitoring.kpiClusterTraffic")}</span>
        </span>
        <span className="wg-ops-kpi-value wg-ops-kpi-value-mono wg-mono wg-tabular">
          {formatBps(load.totalTrafficBps)}
        </span>
        <span className="wg-ops-kpi-sub wg-mono wg-tabular">
          {t("monitoring.kpiClusterTrafficSub", {
            rx: formatBps(load.totalRxBps),
            tx: formatBps(load.totalTxBps)
          })}
        </span>
      </div>
    </div>
  );
}

function NodeLoadRow({
  node,
  canSwitchNodes,
  isSelected,
  onActivate
}: {
  node: NodeSummaryMetric;
  canSwitchNodes: boolean;
  isSelected: boolean;
  onActivate: (nodeId: number) => void;
}) {
  const { t } = useI18n();
  const ramPct =
    node.mem_total_bytes > 0 ? (node.mem_used_bytes / node.mem_total_bytes) * 100 : 0;
  const tone = classifyNodeHealthTone(node);
  const dotCls =
    tone === "healthy"
      ? "wg-ops-dot wg-ops-dot-healthy"
      : tone === "degraded"
        ? "wg-ops-dot wg-ops-dot-warn"
        : "wg-ops-dot wg-ops-dot-danger";

  return (
    <tr
      tabIndex={canSwitchNodes ? 0 : undefined}
      className={canSwitchNodes ? `wg-node-load-row ${isSelected ? "is-selected" : ""}` : ""}
      data-selected={isSelected ? "true" : undefined}
      onClick={canSwitchNodes ? () => onActivate(node.node_id) : undefined}
      onKeyDown={
        canSwitchNodes
          ? (event) => {
              if (event.key === "Enter" || event.key === " ") {
                event.preventDefault();
                onActivate(node.node_id);
              }
            }
          : undefined
      }
    >
      <td>
        <div className="wg-kv">
          <span className={dotCls} aria-hidden="true" />
          <strong className="wg-mono">{node.name}</strong>
          {!node.enabled ? (
            <span className="wg-ops-pill wg-ops-pill-warn">{t("common.disabled")}</span>
          ) : (
            <span
              className={`wg-ops-pill ${node.xray_up ? "wg-ops-pill-healthy" : "wg-ops-pill-danger"}`}
            >
              {node.xray_up ? t("dashboard.xrayUp") : t("dashboard.xrayDown")}
            </span>
          )}
        </div>
      </td>
      <td>
        <div className="wg-load-meter">
          <div className="wg-load-meter-head wg-tabular">
            <strong className="wg-mono">{formatPercent(node.cpu_pct)}</strong>
            <span className="wg-small wg-muted wg-mono">L {node.load1.toFixed(2)}</span>
          </div>
          <div className="wg-ops-kpi-meter">
            <div
              className={`wg-ops-kpi-meter-fill ${meterTone(node.cpu_pct, "is-info")}`}
              style={{ width: `${Math.min(100, node.cpu_pct)}%` }}
            />
          </div>
        </div>
      </td>
      <td>
        <div className="wg-load-meter">
          <div className="wg-load-meter-head wg-tabular">
            <strong className="wg-mono">{formatPercent(ramPct)}</strong>
            <span className="wg-small wg-muted wg-mono">
              {formatBytes(node.mem_used_bytes)} / {formatBytes(node.mem_total_bytes)}
            </span>
          </div>
          <div className="wg-ops-kpi-meter">
            <div
              className={`wg-ops-kpi-meter-fill ${meterTone(ramPct, "is-purple")}`}
              style={{ width: `${Math.min(100, ramPct)}%` }}
            />
          </div>
        </div>
      </td>
      <td>
        <div className="wg-load-meter">
          <div className="wg-load-meter-head wg-tabular">
            <strong className="wg-mono">{formatPercent(node.disk_used_pct)}</strong>
          </div>
          <div className="wg-ops-kpi-meter">
            <div
              className={`wg-ops-kpi-meter-fill ${meterTone(node.disk_used_pct, "is-healthy")}`}
              style={{ width: `${Math.min(100, node.disk_used_pct)}%` }}
            />
          </div>
        </div>
      </td>
      <td className="wg-mono wg-small wg-tabular">
        <div>↓ {formatBps(node.net_rx_bps)}</div>
        <div className="wg-muted">↑ {formatBps(node.net_tx_bps)}</div>
      </td>
      <td className="wg-mono wg-tabular">
        <strong>{node.active_users}</strong>
      </td>
    </tr>
  );
}

function NodeLoadBreakdownTable({
  nodes,
  selectedNodeId,
  onSelectNode
}: {
  nodes: NodeSummaryMetric[];
  selectedNodeId: MonitoringNodeSelection;
  onSelectNode: (selection: MonitoringNodeSelection) => void;
}) {
  const { t } = useI18n();
  if (nodes.length === 0) {
    return <div className="wg-empty">{t("monitoring.noNodesSummary")}</div>;
  }

  const canSwitchNodes = nodes.length > 1;

  function handleActivateNode(nodeId: number) {
    if (!canSwitchNodes) {
      return;
    }
    if (selectedNodeId === nodeId) {
      onSelectNode("all");
      return;
    }
    onSelectNode(nodeId);
  }

  return (
    <>
      <div className="wg-table-wrap">
        <table className="wg-table wg-ops-monitor-table">
          <thead>
            <tr>
              <th>{t("monitoring.colNode")}</th>
              <th>{t("monitoring.colCpu")}</th>
              <th>{t("monitoring.colMemory")}</th>
              <th>{t("monitoring.colDisk")}</th>
              <th>{t("monitoring.colTraffic")}</th>
              <th>{t("monitoring.colDevices")}</th>
            </tr>
          </thead>
          <tbody>
            {nodes.map((node) => (
              <NodeLoadRow
                key={node.node_id}
                node={node}
                canSwitchNodes={canSwitchNodes}
                isSelected={canSwitchNodes && selectedNodeId === node.node_id}
                onActivate={handleActivateNode}
              />
            ))}
          </tbody>
        </table>
      </div>
      {canSwitchNodes ? (
        <div className="wg-field-hint wg-ops-monitor-hint">
          <span>{t("monitoring.clickNodeHint")}</span>
          {selectedNodeId !== "all" ? (
            <button
              type="button"
              className="wg-btn wg-btn-sm"
              onClick={() => onSelectNode("all")}
            >
              {t("monitoring.showAllNodesBtn")}
            </button>
          ) : null}
        </div>
      ) : null}
    </>
  );
}

export function ClusterLoadOverviewCard({
  nodes,
  selectedNodeId,
  loading,
  liveEnabled,
  streamStatus,
  lastUpdatedAt,
  onToggleLive,
  onRefresh,
  onSelectNode
}: {
  nodes: NodeSummaryMetric[];
  selectedNodeId: MonitoringNodeSelection;
  loading: boolean;
  liveEnabled: boolean;
  streamStatus?: SSEStreamStatus;
  lastUpdatedAt: number | null;
  onToggleLive?: () => void;
  onRefresh: () => void;
  onSelectNode: (selection: MonitoringNodeSelection) => void;
}) {
  const { t } = useI18n();
  const load = computeClusterLoadSummary(nodes);
  const badge = loadStatusBadge(load.overallStatus, t);

  return (
    <section className="wg-card wg-ops-card" aria-label={t("monitoring.overviewTitle")}>
      <div className="wg-ops-card-header">
        <div className="wg-ops-card-head-main">
          <div className="wg-ops-card-title-row">
            <h2 className="wg-card-title">{t("monitoring.overviewTitle")}</h2>
            <span className={badge.cls}>
              <span className="wg-ops-pill-dot" aria-hidden="true" />
              {badge.label}
            </span>
          </div>
          <p className="wg-card-subtitle">{t("monitoring.overviewSubtitle")}</p>
        </div>
        <div className="wg-btn-group">
          {onToggleLive ? (
            <LiveStatusPill
              liveEnabled={liveEnabled}
              status={streamStatus}
              lastUpdatedAt={lastUpdatedAt}
              onToggleLive={onToggleLive}
            />
          ) : null}
          <button
            type="button"
            className="wg-btn wg-btn-sm"
            disabled={loading}
            onClick={onRefresh}
          >
            <RefreshIcon size={14} />
            {loading ? t("common.refreshing") : t("common.refresh")}
          </button>
        </div>
      </div>

      <ClusterLoadKpiRow load={load} />
      <NodeLoadBreakdownTable
        nodes={nodes}
        selectedNodeId={selectedNodeId}
        onSelectNode={onSelectNode}
      />
    </section>
  );
}

interface MonitoringChartsSectionProps {
  nodes: NodeSummaryMetric[];
  selectedNodeId: MonitoringNodeSelection;
  range: TimeseriesRange;
  timeseries: MetricsTimeseriesDTO | null;
  clusterTimeseries: ClusterTimeseriesData | null;
  loading: boolean;
  seriesLoading?: boolean;
  onRefresh: () => void;
  onSelectNode: (selection: MonitoringNodeSelection) => void;
  onSelectRange: (range: TimeseriesRange) => void;
}

function buildMonitoringChartSeries(
  isClusterMode: boolean,
  timeseries: MetricsTimeseriesDTO | null,
  clusterTimeseries: ClusterTimeseriesData | null,
  t: TranslateFn
) {
  const clusterPoints = clusterTimeseries?.points ?? [];
  const nodePoints = timeseries?.points ?? [];
  const activePoints = isClusterMode ? clusterPoints : nodePoints;
  const timestamps = activePoints.map((p) => p.ts);

  const cpuSeries = isClusterMode
    ? [
        {
          id: "avg-cpu",
          label: t("monitoring.seriesAvgCpu"),
          color: "var(--info, #38bdf8)",
          values: clusterPoints.map((p) => p.avg_cpu_pct)
        },
        {
          id: "peak-cpu",
          label: t("monitoring.seriesPeakCpu"),
          color: "var(--warn, #fbbf24)",
          values: clusterPoints.map((p) => p.peak_cpu_pct)
        }
      ]
    : [
        {
          id: "cpu",
          label: t("dashboard.cpu"),
          color: "var(--info, #38bdf8)",
          values: nodePoints.map((p) => p.cpu_pct)
        }
      ];

  const ramValues = activePoints.map((p) =>
    p.mem_total_bytes > 0 ? (p.mem_used_bytes / p.mem_total_bytes) * 100 : 0
  );
  const rxValues = activePoints.map((p) => p.net_rx_bps);
  const txValues = activePoints.map((p) => p.net_tx_bps);

  const diskSeries = isClusterMode
    ? [
        {
          id: "avg-disk",
          label: t("monitoring.seriesAvgDisk"),
          color: "var(--danger, #f87171)",
          values: clusterPoints.map((p) => p.avg_disk_used_pct)
        },
        {
          id: "peak-disk",
          label: t("monitoring.seriesPeakDisk"),
          color: "var(--warn, #fbbf24)",
          values: clusterPoints.map((p) => p.peak_disk_used_pct)
        }
      ]
    : [
        {
          id: "disk",
          label: t("monitoring.chartDisk"),
          color: "var(--danger, #f87171)",
          values: nodePoints.map((p) => p.disk_used_pct)
        }
      ];

  return { timestamps, cpuSeries, ramValues, rxValues, txValues, diskSeries };
}

export function MonitoringChartsSection({
  nodes,
  selectedNodeId,
  range,
  timeseries,
  clusterTimeseries,
  loading,
  seriesLoading = false,
  onRefresh,
  onSelectNode,
  onSelectRange
}: MonitoringChartsSectionProps) {
  const { t } = useI18n();
  const isClusterMode = selectedNodeId === "all";

  const nodeOptions: SelectOption[] =
    nodes.length === 0
      ? [{ value: "", label: t("monitoring.noNodesOption"), disabled: true }]
      : [
          ...(nodes.length > 1
            ? [{ value: "all", label: t("monitoring.allNodesOption") }]
            : []),
          ...nodes.map((n) => ({
            value: String(n.node_id),
            label: n.name,
            badge: n.enabled ? undefined : t("common.disabled")
          }))
        ];

  const { timestamps, cpuSeries, ramValues, rxValues, txValues, diskSeries } =
    buildMonitoringChartSeries(isClusterMode, timeseries, clusterTimeseries, t);
  const chartsBusy = loading || seriesLoading;

  return (
    <section className="wg-card wg-ops-card" aria-label={t("monitoring.chartsTitle")}>
      <div className="wg-ops-card-header">
        <div className="wg-ops-card-head-main">
          <h2 className="wg-card-title">{t("monitoring.chartsTitle")}</h2>
          <p className="wg-card-subtitle">{t("monitoring.chartsSubtitle")}</p>
        </div>
        <div className="wg-filters">
          <Select
            ariaLabel={t("monitoring.selectNode")}
            autoWidth
            value={selectedNodeId === null ? "" : String(selectedNodeId)}
            options={nodeOptions}
            disabled={nodes.length === 0}
            onChange={(val) => {
              if (val === "all") {
                onSelectNode("all");
                return;
              }
              const nextId = Number(val);
              if (Number.isFinite(nextId) && nextId > 0) {
                onSelectNode(nextId);
              }
            }}
          />
          <div className="wg-segmented" role="group" aria-label={t("monitoring.rangeLabel")}>
            {RANGES.map((r) => (
              <button
                key={r}
                type="button"
                aria-pressed={range === r}
                className={range === r ? "is-active" : ""}
                onClick={() => onSelectRange(r)}
              >
                {r}
              </button>
            ))}
          </div>
          <button
            type="button"
            className="wg-btn wg-btn-sm"
            disabled={loading}
            onClick={onRefresh}
          >
            <RefreshIcon size={14} />
            {loading ? t("common.refreshing") : t("common.refresh")}
          </button>
        </div>
      </div>

      <div className="wg-ops-charts-grid">
        <TimeSeriesChart
          title={t("monitoring.chartCpu")}
          timestamps={timestamps}
          range={range}
          fixedMax={100}
          loading={chartsBusy}
          yFormatter={formatPercent}
          series={cpuSeries}
        />
        <TimeSeriesChart
          title={t("monitoring.chartRam")}
          timestamps={timestamps}
          range={range}
          fixedMax={100}
          loading={chartsBusy}
          yFormatter={formatPercent}
          series={[
            {
              id: "ram",
              label: t("dashboard.ram"),
              color: "var(--purple, #a78bfa)",
              values: ramValues
            }
          ]}
        />
        <TimeSeriesChart
          title={t("monitoring.chartNet")}
          timestamps={timestamps}
          range={range}
          loading={chartsBusy}
          yFormatter={formatBps}
          series={[
            {
              id: "rx",
              label: isClusterMode ? t("monitoring.seriesTotalRx") : "Rx",
              color: "var(--healthy, #34d399)",
              values: rxValues
            },
            {
              id: "tx",
              label: isClusterMode ? t("monitoring.seriesTotalTx") : "Tx",
              color: "var(--accent, #5e6ad2)",
              values: txValues
            }
          ]}
        />
        <TimeSeriesChart
          title={t("monitoring.chartDisk")}
          timestamps={timestamps}
          range={range}
          fixedMax={100}
          loading={chartsBusy}
          yFormatter={formatPercent}
          series={diskSeries}
        />
      </div>
    </section>
  );
}
