import type { FormEvent } from "react";
import type {
  AlertEventDTO,
  AlertMetric,
  AlertOperator,
  AlertRuleDTO,
  AlertSeverity,
  MetricsTimeseriesDTO,
  NodeSummaryMetric,
  TimeseriesRange
} from "../api/types";
import { AlertIcon, PlusIcon, RefreshIcon } from "../components/Icons";
import { Modal } from "../components/Modal";
import { Select, type SelectOption } from "../components/Select";
import { TimeSeriesChart } from "../components/TimeSeriesChart";
import { useI18n, type TranslateFn } from "../i18n";
import { formatNodeRole } from "./nodesAuditHelpers";
import {
  formatBps,
  formatBytes,
  formatDateTime,
  formatLocalClock,
  formatPercent
} from "../utils/format";
import {
  computeClusterLoadSummary,
  formatAlertSeverity,
  formatAlertState,
  isRuleMuted,
  METRIC_OPTIONS,
  OPERATOR_OPTIONS,
  RANGES,
  SEVERITY_OPTIONS,
  type ClusterLoadStatus,
  type ClusterLoadSummary,
  type ClusterTimeseriesData,
  type MonitoringNodeSelection,
  type RuleFormState
} from "./dashboardHelpers";

function meterTone(pct: number): string {
  if (pct >= 90) {
    return "is-danger";
  }
  if (pct >= 75) {
    return "is-warn";
  }
  return "";
}

function loadStatusBadge(
  status: ClusterLoadStatus,
  t: TranslateFn
): {
  cls: string;
  label: string;
} {
  switch (status) {
    case "healthy":
      return { cls: "wg-badge-ok", label: t("monitoring.loadStatusHealthy") };
    case "elevated":
      return { cls: "wg-badge-warn", label: t("monitoring.loadStatusElevated") };
    case "high":
      return { cls: "wg-badge-danger", label: t("monitoring.loadStatusHigh") };
    case "offline":
      return { cls: "wg-badge-danger", label: t("monitoring.loadStatusOffline") };
  }
}

function ClusterLoadKpiRow({ load }: { load: ClusterLoadSummary }) {
  const { t } = useI18n();
  const memTonePct = Math.max(load.clusterMemPct, load.peakMemPct);

  return (
    <div className="wg-grid-4" style={{ marginBottom: 14 }}>
      <div className="wg-kpi">
        <span className="wg-kpi-label">{t("monitoring.kpiFleetStatus")}</span>
        <span className="wg-kpi-value wg-tabular">
          {load.onlineNodes} / {load.enabledNodes}
        </span>
        <span className="wg-kpi-sub">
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

      <div className="wg-kpi">
        <span className="wg-kpi-label">{t("monitoring.kpiClusterCpu")}</span>
        <span className="wg-kpi-value wg-tabular">{formatPercent(load.avgCpuPct)}</span>
        <div className="wg-progress">
          <div
            className={`wg-progress-bar ${meterTone(Math.max(load.avgCpuPct, load.peakCpuPct))}`}
            style={{ width: `${Math.min(100, load.avgCpuPct)}%` }}
          />
        </div>
        <span className="wg-kpi-sub">
          {load.peakCpuNodeName
            ? t("monitoring.kpiClusterCpuSub", {
                peak: formatPercent(load.peakCpuPct),
                node: load.peakCpuNodeName
              })
            : t("common.noData")}
        </span>
      </div>

      <div className="wg-kpi">
        <span className="wg-kpi-label">{t("monitoring.kpiClusterRam")}</span>
        <span className="wg-kpi-value wg-tabular">{formatPercent(load.clusterMemPct)}</span>
        <div className="wg-progress">
          <div
            className={`wg-progress-bar ${meterTone(memTonePct)}`}
            style={{ width: `${Math.min(100, load.clusterMemPct)}%` }}
          />
        </div>
        <span className="wg-kpi-sub wg-tabular">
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

      <div className="wg-kpi">
        <span className="wg-kpi-label">{t("monitoring.kpiClusterTraffic")}</span>
        <span className="wg-kpi-value wg-kpi-value-compact wg-tabular">
          {formatBps(load.totalTrafficBps)}
        </span>
        <span className="wg-kpi-sub wg-mono wg-tabular">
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
          <strong>{node.name}</strong>
          <span className="wg-badge wg-badge-info">{formatNodeRole(node.role, t)}</span>
          {!node.enabled ? (
            <span className="wg-badge wg-badge-warn">{t("common.disabled")}</span>
          ) : (
            <span className={`wg-badge ${node.xray_up ? "wg-badge-ok" : "wg-badge-danger"}`}>
              {node.xray_up ? t("dashboard.xrayUp") : t("dashboard.xrayDown")}
            </span>
          )}
        </div>
      </td>
      <td>
        <div className="wg-load-meter">
          <div className="wg-load-meter-head wg-tabular">
            <strong>{formatPercent(node.cpu_pct)}</strong>
            <span className="wg-small wg-muted">L {node.load1.toFixed(2)}</span>
          </div>
          <div className="wg-progress">
            <div
              className={`wg-progress-bar ${meterTone(node.cpu_pct)}`}
              style={{ width: `${Math.min(100, node.cpu_pct)}%` }}
            />
          </div>
        </div>
      </td>
      <td>
        <div className="wg-load-meter">
          <div className="wg-load-meter-head wg-tabular">
            <strong>{formatPercent(ramPct)}</strong>
            <span className="wg-small wg-muted">
              {formatBytes(node.mem_used_bytes)} / {formatBytes(node.mem_total_bytes)}
            </span>
          </div>
          <div className="wg-progress">
            <div
              className={`wg-progress-bar ${meterTone(ramPct)}`}
              style={{ width: `${Math.min(100, ramPct)}%` }}
            />
          </div>
        </div>
      </td>
      <td>
        <div className="wg-load-meter">
          <div className="wg-load-meter-head wg-tabular">
            <strong>{formatPercent(node.disk_used_pct)}</strong>
          </div>
          <div className="wg-progress">
            <div
              className={`wg-progress-bar ${meterTone(node.disk_used_pct)}`}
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
        <table className="wg-table">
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
        <div
          className="wg-field-hint"
          style={{
            marginTop: 8,
            display: "flex",
            alignItems: "center",
            justifyContent: "space-between",
            gap: 8,
            flexWrap: "wrap"
          }}
        >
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

function LiveStatusPill({
  liveEnabled,
  lastUpdatedAt,
  onToggleLive
}: {
  liveEnabled: boolean;
  lastUpdatedAt: number | null;
  onToggleLive: () => void;
}) {
  const { t } = useI18n();
  const clock = formatLocalClock(lastUpdatedAt);
  return (
    <button
      type="button"
      className={`wg-live-pill ${liveEnabled ? "is-live" : ""}`}
      aria-pressed={liveEnabled}
      aria-label={t("monitoring.liveToggleAria")}
      onClick={onToggleLive}
    >
      <span className="wg-live-dot" aria-hidden="true" />
      <span>{liveEnabled ? t("monitoring.liveOn") : t("monitoring.livePaused")}</span>
      {clock ? <span className="wg-live-time wg-mono wg-tabular">{clock}</span> : null}
    </button>
  );
}

export function ClusterLoadOverviewCard({
  nodes,
  selectedNodeId,
  loading,
  liveEnabled,
  lastUpdatedAt,
  onToggleLive,
  onRefresh,
  onSelectNode
}: {
  nodes: NodeSummaryMetric[];
  selectedNodeId: MonitoringNodeSelection;
  loading: boolean;
  liveEnabled: boolean;
  lastUpdatedAt: number | null;
  onToggleLive: () => void;
  onRefresh: () => void;
  onSelectNode: (selection: MonitoringNodeSelection) => void;
}) {
  const { t } = useI18n();
  const load = computeClusterLoadSummary(nodes);
  const badge = loadStatusBadge(load.overallStatus, t);

  return (
    <section className="wg-card" aria-label={t("monitoring.overviewTitle")}>
      <div className="wg-card-header">
        <div>
          <div className="wg-kv">
            <h2 className="wg-card-title">{t("monitoring.overviewTitle")}</h2>
            <span className={`wg-badge ${badge.cls}`}>{badge.label}</span>
          </div>
          <p className="wg-card-subtitle">{t("monitoring.overviewSubtitle")}</p>
        </div>
        <div className="wg-btn-group">
          <LiveStatusPill
            liveEnabled={liveEnabled}
            lastUpdatedAt={lastUpdatedAt}
            onToggleLive={onToggleLive}
          />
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
          color: "var(--info)",
          values: clusterPoints.map((p) => p.avg_cpu_pct)
        },
        {
          id: "peak-cpu",
          label: t("monitoring.seriesPeakCpu"),
          color: "var(--warn)",
          values: clusterPoints.map((p) => p.peak_cpu_pct)
        }
      ]
    : [
        {
          id: "cpu",
          label: t("dashboard.cpu"),
          color: "var(--info)",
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
          color: "var(--danger)",
          values: clusterPoints.map((p) => p.avg_disk_used_pct)
        },
        {
          id: "peak-disk",
          label: t("monitoring.seriesPeakDisk"),
          color: "var(--warn)",
          values: clusterPoints.map((p) => p.peak_disk_used_pct)
        }
      ]
    : [
        {
          id: "disk",
          label: t("monitoring.chartDisk"),
          color: "var(--danger)",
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
            badge: formatNodeRole(n.role, t)
          }))
        ];

  const { timestamps, cpuSeries, ramValues, rxValues, txValues, diskSeries } =
    buildMonitoringChartSeries(isClusterMode, timeseries, clusterTimeseries, t);
  const chartsBusy = loading || seriesLoading;

  return (
    <section className="wg-card" aria-label={t("monitoring.chartsTitle")}>
      <div className="wg-card-header">
        <div>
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

      <div className="wg-grid-2">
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
            { id: "ram", label: t("dashboard.ram"), color: "var(--purple)", values: ramValues }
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
              color: "var(--accent)",
              values: rxValues
            },
            {
              id: "tx",
              label: isClusterMode ? t("monitoring.seriesTotalTx") : "Tx",
              color: "var(--warn)",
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

export function AlertEventsCard({
  events,
  eventStateFilter,
  onFilterChange
}: {
  events: AlertEventDTO[];
  eventStateFilter: string;
  onFilterChange: (value: string) => void;
}) {
  const { t } = useI18n();
  const visibleEvents =
    eventStateFilter === "all" ? events : events.filter((ev) => ev.state === eventStateFilter);

  return (
    <div className="wg-card">
      <div className="wg-card-header">
        <div>
          <h2 className="wg-card-title wg-title-with-icon">
            <AlertIcon size={16} />
            {t("monitoring.alertEventsTitle")}
          </h2>
          <p className="wg-card-subtitle">{t("monitoring.alertEventsSubtitle")}</p>
        </div>
        <Select
          ariaLabel={t("monitoring.alertStateFilter")}
          autoWidth
          value={eventStateFilter}
          options={[
            { value: "all", label: t("monitoring.stateAll") },
            { value: "firing", label: t("monitoring.stateFiring") },
            { value: "resolved", label: t("monitoring.stateResolved") }
          ]}
          onChange={onFilterChange}
        />
      </div>
      {visibleEvents.length === 0 ? (
        <div className="wg-empty">{t("monitoring.noAlertEvents")}</div>
      ) : (
        <div className="wg-table-wrap">
          <table className="wg-table">
            <thead>
              <tr>
                <th>{t("monitoring.colRule")}</th>
                <th>{t("monitoring.colNode")}</th>
                <th>{t("monitoring.colStatus")}</th>
                <th>{t("monitoring.colValue")}</th>
                <th>{t("monitoring.colTime")}</th>
              </tr>
            </thead>
            <tbody>
              {visibleEvents.map((ev) => (
                <tr key={ev.id}>
                  <td>
                    <strong>{ev.rule_name}</strong>
                    <div className="wg-small wg-muted">{ev.message}</div>
                  </td>
                  <td>{ev.node_name || t("monitoring.clusterTarget")}</td>
                  <td>
                    <span
                      className={`wg-badge ${
                        ev.state === "firing"
                          ? ev.severity === "critical"
                            ? "wg-badge-danger"
                            : "wg-badge-warn"
                          : "wg-badge-ok"
                      }`}
                    >
                      {formatAlertState(ev.state, t)} · {formatAlertSeverity(ev.severity, t)}
                    </span>
                  </td>
                  <td className="wg-mono">{ev.value}</td>
                  <td className="wg-small wg-muted">{formatDateTime(ev.fired_at)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </div>
  );
}

export function AlertRulesCard({
  rules,
  onCreate,
  onEdit,
  onQuickMute,
  onToggleEnabled,
  onDelete
}: {
  rules: AlertRuleDTO[];
  onCreate: () => void;
  onEdit: (rule: AlertRuleDTO) => void;
  onQuickMute: (rule: AlertRuleDTO, hours: number) => void;
  onToggleEnabled: (rule: AlertRuleDTO) => void;
  onDelete: (rule: AlertRuleDTO) => void;
}) {
  const { t } = useI18n();
  return (
    <div className="wg-card">
      <div className="wg-card-header">
        <div>
          <h2 className="wg-card-title">{t("monitoring.alertRulesTitle")}</h2>
          <p className="wg-card-subtitle">{t("monitoring.alertRulesSubtitle")}</p>
        </div>
        <button type="button" className="wg-btn wg-btn-primary wg-btn-sm" onClick={onCreate}>
          <PlusIcon size={14} />
          {t("monitoring.addRule")}
        </button>
      </div>
      {rules.length === 0 ? (
        <div className="wg-empty">{t("monitoring.noAlertRules")}</div>
      ) : (
        <div className="wg-table-wrap">
          <table className="wg-table">
            <thead>
              <tr>
                <th>{t("monitoring.colRule")}</th>
                <th>{t("monitoring.colCondition")}</th>
                <th>{t("monitoring.colStatus")}</th>
                <th>{t("common.actions")}</th>
              </tr>
            </thead>
            <tbody>
              {rules.map((rule) => {
                const muted = isRuleMuted(rule);
                return (
                  <tr key={rule.id}>
                    <td>
                      <strong>{rule.name}</strong>
                      <div className="wg-small wg-muted">
                        {formatAlertSeverity(rule.severity, t)} · {rule.duration_sec}s
                        {muted && rule.muted_until
                          ? ` · ${t("monitoring.muteUntil", { time: formatDateTime(rule.muted_until) })}`
                          : ""}
                      </div>
                    </td>
                    <td className="wg-small">
                      <div className="wg-mono">
                        {t(`monitoring.metrics.${rule.metric}`)} {rule.operator}{" "}
                        {rule.threshold}
                      </div>
                    </td>
                    <td>
                      <span
                        className={`wg-badge ${rule.enabled ? "wg-badge-ok" : "wg-badge-warn"}`}
                      >
                        {rule.enabled ? t("common.enabled") : t("common.disabled")}
                      </span>
                    </td>
                    <td>
                      <div className="wg-btn-group">
                        <button
                          type="button"
                          className="wg-btn wg-btn-sm"
                          onClick={() => onEdit(rule)}
                        >
                          {t("common.edit")}
                        </button>
                        <button
                          type="button"
                          className="wg-btn wg-btn-sm"
                          onClick={() => onQuickMute(rule, muted ? 0 : 1)}
                        >
                          {muted ? t("monitoring.unmute") : t("monitoring.mute1h")}
                        </button>
                        <button
                          type="button"
                          className="wg-btn wg-btn-sm"
                          onClick={() => onToggleEnabled(rule)}
                        >
                          {rule.enabled ? t("common.disable") : t("common.enable")}
                        </button>
                        <button
                          type="button"
                          className="wg-btn wg-btn-danger wg-btn-sm"
                          onClick={() => onDelete(rule)}
                        >
                          {t("common.delete")}
                        </button>
                      </div>
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      )}
    </div>
  );
}

function AlertRuleFormFields({
  ruleForm,
  onChange
}: {
  ruleForm: RuleFormState;
  onChange: (next: RuleFormState) => void;
}) {
  const { t } = useI18n();
  return (
    <>
      <div className="wg-field">
        <label htmlFor="wg-rule-name">{t("monitoring.ruleName")}</label>
        <input
          id="wg-rule-name"
          className="wg-input"
          required
          value={ruleForm.name}
          onChange={(e) => onChange({ ...ruleForm, name: e.target.value })}
          placeholder={t("monitoring.ruleNamePlaceholder")}
        />
      </div>
      <div className="wg-form-row">
        <div className="wg-field">
          <label htmlFor="wg-rule-metric">{t("monitoring.ruleMetric")}</label>
          <Select
            id="wg-rule-metric"
            value={ruleForm.metric}
            options={METRIC_OPTIONS.map((opt) => ({
              value: opt.value,
              label: t(`monitoring.metrics.${opt.value}`)
            }))}
            onChange={(val) => onChange({ ...ruleForm, metric: val as AlertMetric })}
          />
        </div>
        <div className="wg-field">
          <label htmlFor="wg-rule-op">{t("monitoring.ruleOperator")}</label>
          <Select
            id="wg-rule-op"
            value={ruleForm.operator}
            options={OPERATOR_OPTIONS.map((op) => ({ value: op, label: op }))}
            onChange={(val) => onChange({ ...ruleForm, operator: val as AlertOperator })}
          />
        </div>
      </div>
      <div className="wg-form-row">
        <div className="wg-field">
          <label htmlFor="wg-rule-threshold">{t("monitoring.ruleThreshold")}</label>
          <input
            id="wg-rule-threshold"
            className="wg-input"
            type="number"
            step="any"
            required
            value={ruleForm.threshold}
            onChange={(e) => onChange({ ...ruleForm, threshold: e.target.value })}
          />
        </div>
        <div className="wg-field">
          <label htmlFor="wg-rule-duration">{t("monitoring.ruleDuration")}</label>
          <input
            id="wg-rule-duration"
            className="wg-input"
            type="number"
            min={0}
            required
            value={ruleForm.duration_sec}
            onChange={(e) => onChange({ ...ruleForm, duration_sec: e.target.value })}
          />
        </div>
      </div>
      <div className="wg-form-row">
        <div className="wg-field">
          <label htmlFor="wg-rule-severity">{t("monitoring.ruleSeverity")}</label>
          <Select
            id="wg-rule-severity"
            value={ruleForm.severity}
            options={SEVERITY_OPTIONS.map((sev) => ({
              value: sev,
              label: formatAlertSeverity(sev, t)
            }))}
            onChange={(val) => onChange({ ...ruleForm, severity: val as AlertSeverity })}
          />
        </div>
        <div className="wg-field">
          <label htmlFor="wg-rule-muted">{t("monitoring.ruleMutedUntil")}</label>
          <input
            id="wg-rule-muted"
            className="wg-input"
            type="datetime-local"
            value={ruleForm.muted_until}
            onChange={(e) => onChange({ ...ruleForm, muted_until: e.target.value })}
          />
        </div>
      </div>
      <label className="wg-checkbox">
        <input
          type="checkbox"
          checked={ruleForm.enabled}
          onChange={(e) => onChange({ ...ruleForm, enabled: e.target.checked })}
        />
        {t("monitoring.ruleEnabled")}
      </label>
    </>
  );
}

export function AlertRuleModal({
  open,
  ruleForm,
  saving,
  modalError = null,
  onChange,
  onClose,
  onSubmit
}: {
  open: boolean;
  ruleForm: RuleFormState;
  saving: boolean;
  modalError?: string | null;
  onChange: (next: RuleFormState) => void;
  onClose: () => void;
  onSubmit: (event: FormEvent) => void;
}) {
  const { t } = useI18n();
  return (
    <Modal
      open={open}
      title={
        ruleForm.id === null ? t("monitoring.ruleModalCreate") : t("monitoring.ruleModalEdit")
      }
      onClose={onClose}
    >
      <form className="wg-form" onSubmit={onSubmit}>
        {modalError ? (
          <div className="wg-banner wg-banner-error" role="alert">
            <span>{modalError}</span>
          </div>
        ) : null}
        <AlertRuleFormFields ruleForm={ruleForm} onChange={onChange} />
        <div className="wg-modal-footer">
          <button type="button" className="wg-btn" onClick={onClose}>
            {t("common.cancel")}
          </button>
          <button type="submit" className="wg-btn wg-btn-primary" disabled={saving}>
            {saving ? t("common.saving") : t("common.save")}
          </button>
        </div>
      </form>
    </Modal>
  );
}
