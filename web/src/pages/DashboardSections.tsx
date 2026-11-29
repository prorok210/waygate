import type {
  AlertEventDTO,
  AuditLogDTO,
  MetricsSummaryDTO,
  MetricsTimeseriesDTO,
  NodeSummaryMetric,
  SSEStreamStatus,
  TimeseriesRange
} from "../api/types";
import { AlertIcon, ChevronRightIcon, RefreshIcon, SettingsIcon } from "../components/Icons";
import { LiveStatusPill } from "../components/LiveStatusPill";
import { Select, type SelectOption } from "../components/Select";
import { TimeSeriesChart } from "../components/TimeSeriesChart";
import { useI18n } from "../i18n";
import { formatBps, formatBytes, formatDateTime, formatPercent } from "../utils/format";
import { formatAlertSeverity, formatAlertState } from "./alertsHelpers";
import {
  classifyAuditActionTone,
  classifyNodeHealthTone,
  formatCompactRelativeTime,
  RANGES,
  type AuditActionTone,
  type ClusterTimeseriesData,
  type MonitoringNodeSelection
} from "./dashboardHelpers";

function meterTone(pct: number): string {
  if (pct >= 90) {
    return "is-danger";
  }
  if (pct >= 75) {
    return "is-warn";
  }
  return "is-healthy";
}

function auditPillClass(tone: AuditActionTone): string {
  switch (tone) {
    case "healthy":
      return "wg-ops-pill wg-ops-pill-healthy";
    case "danger":
      return "wg-ops-pill wg-ops-pill-danger";
    case "warn":
      return "wg-ops-pill wg-ops-pill-warn";
    case "info":
      return "wg-ops-pill wg-ops-pill-info";
    case "purple":
      return "wg-ops-pill wg-ops-pill-purple";
    default:
      return "wg-ops-pill";
  }
}

export function PlaceholderUrlBanner({
  onOpenGeneralSettings
}: {
  onOpenGeneralSettings: () => void;
}) {
  const { t } = useI18n();
  return (
    <div className="wg-banner wg-banner-warn" role="status">
      <div className="wg-banner-content">
        <AlertIcon size={16} />
        <div>
          <strong>{t("dashboard.placeholderBannerTitle")}</strong>{" "}
          <span className="wg-small">{t("dashboard.placeholderBannerBody")}</span>
        </div>
      </div>
      <button
        type="button"
        className="wg-btn wg-btn-sm wg-btn-primary"
        onClick={onOpenGeneralSettings}
      >
        <SettingsIcon size={14} />
        {t("dashboard.placeholderBannerCta")}
      </button>
    </div>
  );
}

function nodesStatusDotClass(onlineNodes: number, totalNodes: number): string {
  if (totalNodes === 0) {
    return "wg-ops-dot";
  }
  if (onlineNodes === totalNodes) {
    return "wg-ops-dot wg-ops-dot-healthy";
  }
  return onlineNodes > 0 ? "wg-ops-dot wg-ops-dot-warn" : "wg-ops-dot wg-ops-dot-danger";
}

function ExecutiveKpiCard({
  dotClass,
  label,
  value,
  valueClassName = "wg-ops-kpi-value wg-tabular",
  sub,
  subClassName = "wg-ops-kpi-sub",
  onClick
}: {
  dotClass: string;
  label: string;
  value: string;
  valueClassName?: string;
  sub: string;
  subClassName?: string;
  onClick?: () => void;
}) {
  return (
    <button
      type="button"
      className="wg-kpi wg-kpi-interactive wg-ops-kpi"
      onClick={() => onClick?.()}
    >
      <span className="wg-kpi-head">
        <span className="wg-ops-kpi-label-wrap">
          <span className={dotClass} aria-hidden="true" />
          <span className="wg-kpi-label">{label}</span>
        </span>
        <span className="wg-kpi-chevron" aria-hidden="true">
          <ChevronRightIcon size={14} />
        </span>
      </span>
      <span className={valueClassName}>{value}</span>
      <span className={subClassName}>{sub}</span>
    </button>
  );
}

export function ExecutiveKpiGrid({
  summary,
  onOpenNodes,
  onOpenUsers,
  onOpenMonitoring,
  onOpenAlerts
}: {
  summary: MetricsSummaryDTO | null;
  onOpenNodes?: () => void;
  onOpenUsers?: () => void;
  onOpenMonitoring?: () => void;
  onOpenAlerts?: () => void;
}) {
  const { t } = useI18n();
  const nodes = summary?.nodes ?? [];
  const onlineNodes = nodes.filter((n) => n.enabled && n.xray_up).length;
  const totalRx = nodes.reduce((acc, n) => acc + n.net_rx_bps, 0);
  const totalTx = nodes.reduce((acc, n) => acc + n.net_tx_bps, 0);
  const activeAlerts = summary?.active_alerts_count ?? 0;

  return (
    <section className="wg-ops-kpi-grid" aria-label={t("dashboard.kpiNodesOnline")}>
      <ExecutiveKpiCard
        dotClass={nodesStatusDotClass(onlineNodes, nodes.length)}
        label={t("dashboard.kpiNodesOnline")}
        value={`${onlineNodes} / ${nodes.length}`}
        sub={t("dashboard.kpiNodesOnlineSub", { active: onlineNodes, total: nodes.length })}
        onClick={onOpenNodes}
      />
      <ExecutiveKpiCard
        dotClass="wg-ops-dot wg-ops-dot-accent"
        label={t("dashboard.kpiUsersSubs")}
        value={`${summary?.active_subscriptions ?? 0} / ${summary?.total_subscriptions ?? 0}`}
        sub={t("dashboard.kpiUsersSubsSub", {
          activeUsers: summary?.active_users ?? 0,
          totalUsers: summary?.total_users ?? 0,
          activeSubs: summary?.active_subscriptions ?? 0,
          totalSubs: summary?.total_subscriptions ?? 0
        })}
        onClick={onOpenUsers}
      />
      <ExecutiveKpiCard
        dotClass="wg-ops-dot wg-ops-dot-info"
        label={t("dashboard.kpiBandwidth")}
        value={`↓ ${formatBps(totalRx)}`}
        valueClassName="wg-ops-kpi-value wg-ops-kpi-value-mono wg-mono wg-tabular"
        sub={t("dashboard.kpiBandwidthSub", { tx: formatBps(totalTx) })}
        subClassName="wg-ops-kpi-sub wg-mono wg-tabular"
        onClick={onOpenMonitoring}
      />
      <ExecutiveKpiCard
        dotClass={`wg-ops-dot ${activeAlerts > 0 ? "wg-ops-dot-danger" : "wg-ops-dot-healthy"}`}
        label={t("dashboard.kpiActiveAlerts")}
        value={String(activeAlerts)}
        valueClassName={`wg-ops-kpi-value wg-tabular ${
          activeAlerts > 0 ? "wg-ops-kpi-value-danger" : "wg-ops-kpi-value-healthy"
        }`}
        sub={
          activeAlerts > 0
            ? t("dashboard.kpiActiveAlertsSubWarn")
            : t("dashboard.kpiActiveAlertsSub")
        }
        onClick={onOpenAlerts}
      />
    </section>
  );
}

function CompactNodeCard({
  node,
  onOpenNodes
}: {
  node: NodeSummaryMetric;
  onOpenNodes?: () => void;
}) {
  const { t } = useI18n();
  const ramPct =
    node.mem_total_bytes > 0 ? (node.mem_used_bytes / node.mem_total_bytes) * 100 : 0;
  const tone = classifyNodeHealthTone(node);
  const rowToneClass = tone === "degraded" ? "is-degraded" : tone === "down" ? "is-down" : "";
  const dotClass =
    tone === "healthy"
      ? "wg-ops-dot wg-ops-dot-healthy"
      : tone === "degraded"
        ? "wg-ops-dot wg-ops-dot-warn"
        : "wg-ops-dot wg-ops-dot-danger";

  return (
    <button
      type="button"
      className={`wg-card wg-card-compact wg-card-interactive wg-ops-node-row ${rowToneClass}`.trim()}
      onClick={() => onOpenNodes?.()}
    >
      <span className="wg-ops-node-top">
        <span className="wg-ops-node-name-wrap">
          <span className={dotClass} aria-hidden="true" />
          <strong className="wg-ops-node-name wg-mono">{node.name}</strong>
        </span>
        <span
          className={`wg-ops-pill ${
            !node.enabled
              ? "wg-ops-pill-warn"
              : node.xray_up
                ? "wg-ops-pill-healthy"
                : "wg-ops-pill-danger"
          }`}
        >
          {!node.enabled
            ? t("common.disabled")
            : node.xray_up
              ? t("dashboard.xrayUp")
              : t("dashboard.xrayDown")}
        </span>
      </span>

      <span className="wg-ops-node-meta">
        <span>
          {t("dashboard.activeDevices")}:{" "}
          <strong className="wg-mono wg-tabular">{node.active_users}</strong>
        </span>
        <span className="wg-mono wg-tabular">
          ↓ {formatBps(node.net_rx_bps)} · ↑ {formatBps(node.net_tx_bps)}
        </span>
      </span>

      <span className="wg-ops-node-meters">
        <span className="wg-ops-mini-meter">
          <span className="wg-ops-mini-meter-head">
            <span>{t("dashboard.cpu")}</span>
            <strong className="wg-mono wg-tabular">{formatPercent(node.cpu_pct)}</strong>
          </span>
          <span className="wg-ops-kpi-meter">
            <span
              className={`wg-ops-kpi-meter-fill ${meterTone(node.cpu_pct)}`}
              style={{ width: `${Math.min(100, node.cpu_pct)}%` }}
            />
          </span>
        </span>

        <span className="wg-ops-mini-meter">
          <span className="wg-ops-mini-meter-head">
            <span>{t("dashboard.ram")}</span>
            <strong className="wg-mono wg-tabular">
              {formatBytes(node.mem_used_bytes)} / {formatBytes(node.mem_total_bytes)}
            </strong>
          </span>
          <span className="wg-ops-kpi-meter">
            <span
              className={`wg-ops-kpi-meter-fill ${meterTone(ramPct)}`}
              style={{ width: `${Math.min(100, ramPct)}%` }}
            />
          </span>
        </span>
      </span>

      {node.last_error ? (
        <span
          className="wg-banner wg-banner-error wg-small"
          style={{ marginTop: 2, padding: "5px 8px", width: "100%" }}
        >
          {node.last_error}
        </span>
      ) : null}
    </button>
  );
}

export function CompactNodesGrid({
  nodes,
  loading,
  liveEnabled = true,
  streamStatus,
  lastUpdatedAt = null,
  onToggleLive,
  onRefresh,
  onOpenNodes
}: {
  nodes: NodeSummaryMetric[];
  loading: boolean;
  liveEnabled?: boolean;
  streamStatus?: SSEStreamStatus;
  lastUpdatedAt?: number | null;
  onToggleLive?: () => void;
  onRefresh: () => void;
  onOpenNodes?: () => void;
}) {
  const { t } = useI18n();
  return (
    <section
      className="wg-card wg-ops-card wg-ops-fleet-card"
      aria-label={t("dashboard.clusterNodesTitle")}
    >
      <div className="wg-ops-card-header">
        <div className="wg-ops-card-head-main">
          <div className="wg-ops-card-title-row">
            <h2 className="wg-card-title">{t("dashboard.clusterNodesTitle")}</h2>
            <span className="wg-ops-count-pill">{nodes.length}</span>
          </div>
          <p className="wg-card-subtitle">{t("dashboard.clusterNodesSubtitle")}</p>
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
            aria-label={loading ? t("common.refreshing") : t("common.refresh")}
            onClick={onRefresh}
          >
            <RefreshIcon size={14} />
          </button>
          {onOpenNodes ? (
            <button type="button" className="wg-btn wg-btn-sm" onClick={onOpenNodes}>
              {t("dashboard.viewNodes")}
            </button>
          ) : null}
        </div>
      </div>

      {nodes.length === 0 ? (
        <div className="wg-empty">{t("dashboard.noNodes")}</div>
      ) : (
        <div className="wg-ops-fleet-list">
          {nodes.map((node) => (
            <CompactNodeCard key={node.node_id} node={node} onOpenNodes={onOpenNodes} />
          ))}
        </div>
      )}
    </section>
  );
}

export function SummaryTrafficCard({
  nodes,
  selectedNodeId,
  range = "1h",
  loading = false,
  timeseries,
  clusterTimeseries = null,
  onSelectNode,
  onSelectRange,
  onOpenMonitoring
}: {
  nodes: NodeSummaryMetric[];
  selectedNodeId: MonitoringNodeSelection;
  range?: TimeseriesRange;
  loading?: boolean;
  timeseries: MetricsTimeseriesDTO | null;
  clusterTimeseries?: ClusterTimeseriesData | null;
  onSelectNode: (nodeId: MonitoringNodeSelection) => void;
  onSelectRange?: (range: TimeseriesRange) => void;
  onOpenMonitoring?: () => void;
}) {
  const { t } = useI18n();
  const isCluster = selectedNodeId === "all";
  const activePoints = isCluster
    ? (clusterTimeseries?.points ?? [])
    : (timeseries?.points ?? []);
  const timestamps = activePoints.map((p) => p.ts);
  const rxValues = activePoints.map((p) => p.net_rx_bps);
  const txValues = activePoints.map((p) => p.net_tx_bps);
  const latestRx = rxValues.length > 0 ? rxValues[rxValues.length - 1] : 0;
  const latestTx = txValues.length > 0 ? txValues[txValues.length - 1] : 0;

  const nodeOptions: SelectOption[] = [
    ...(nodes.length > 1 ? [{ value: "all", label: t("monitoring.allNodesOption") }] : []),
    ...nodes.map((n) => ({
      value: String(n.node_id),
      label: n.name,
      badge: n.enabled ? undefined : t("common.disabled")
    }))
  ];

  return (
    <section
      className="wg-card wg-ops-card wg-ops-telemetry-card"
      aria-label={t("dashboard.trafficChartTitle")}
    >
      <div className="wg-ops-card-header">
        <div className="wg-ops-card-head-main">
          <h2 className="wg-card-title">{t("dashboard.trafficChartTitle")}</h2>
          <p className="wg-card-subtitle">{t("dashboard.trafficChartSubtitle")}</p>
        </div>
        <div className="wg-filters">
          {nodes.length > 0 ? (
            <Select
              ariaLabel={t("monitoring.selectNode")}
              autoWidth
              value={selectedNodeId !== null ? String(selectedNodeId) : ""}
              options={nodeOptions}
              onChange={(val) => {
                if (val === "all") {
                  onSelectNode("all");
                  return;
                }
                const id = Number(val);
                if (Number.isFinite(id) && id > 0) {
                  onSelectNode(id);
                }
              }}
            />
          ) : null}
          {onSelectRange ? (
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
          ) : null}
          {onOpenMonitoring ? (
            <button type="button" className="wg-btn wg-btn-sm" onClick={onOpenMonitoring}>
              {t("dashboard.viewMonitoring")}
            </button>
          ) : null}
        </div>
      </div>

      <div className="wg-ops-throughput-legend">
        <div className="wg-ops-legend-group">
          <span className="wg-ops-legend-item">
            <span className="wg-ops-dot wg-ops-dot-healthy" aria-hidden="true" />
            <span>{isCluster ? t("monitoring.seriesTotalRx") : "RX"}</span>
            <strong className="wg-mono wg-tabular">{formatBps(latestRx)}</strong>
          </span>
          <span className="wg-ops-legend-item">
            <span className="wg-ops-dot wg-ops-dot-accent" aria-hidden="true" />
            <span>{isCluster ? t("monitoring.seriesTotalTx") : "TX"}</span>
            <strong className="wg-mono wg-tabular">{formatBps(latestTx)}</strong>
          </span>
        </div>
        <span className="wg-small wg-muted wg-mono">{range}</span>
      </div>

      <TimeSeriesChart
        title={t("monitoring.chartNet")}
        timestamps={timestamps}
        range={range}
        loading={loading}
        yFormatter={formatBps}
        series={[
          {
            id: "rx",
            label: isCluster ? t("monitoring.seriesTotalRx") : "Rx",
            color: "var(--healthy, #34d399)",
            values: rxValues
          },
          {
            id: "tx",
            label: isCluster ? t("monitoring.seriesTotalTx") : "Tx",
            color: "var(--accent, #5e6ad2)",
            values: txValues
          }
        ]}
      />
    </section>
  );
}

function DashboardAlertsFeedCard({
  events,
  onOpenAlerts
}: {
  events: AlertEventDTO[];
  onOpenAlerts: () => void;
}) {
  const { t, lang } = useI18n();
  const firingEvents = events.filter((ev) => ev.state === "firing");
  const shownEvents = (firingEvents.length > 0 ? firingEvents : events).slice(0, 5);
  const inspectLabel = lang === "ru" ? "Открыть" : "Inspect";

  return (
    <div className="wg-card wg-ops-card wg-ops-feed-card">
      <div className="wg-ops-card-header">
        <div className="wg-ops-card-head-main">
          <div className="wg-ops-card-title-row">
            <h2 className="wg-card-title">{t("dashboard.activeAlertsTitle")}</h2>
            <span
              className={`wg-ops-pill ${
                firingEvents.length > 0 ? "wg-ops-pill-danger" : "wg-ops-pill-healthy"
              }`}
            >
              <span className="wg-ops-pill-dot" aria-hidden="true" />
              {firingEvents.length > 0
                ? `${firingEvents.length} ${t("alerts.stateFiring")}`
                : t("common.ok")}
            </span>
          </div>
          <p className="wg-card-subtitle">{t("dashboard.activeAlertsSubtitle")}</p>
        </div>
        <button type="button" className="wg-btn wg-btn-sm" onClick={onOpenAlerts}>
          {t("dashboard.viewAlerts")}
        </button>
      </div>

      {shownEvents.length === 0 ? (
        <div className="wg-empty">{t("dashboard.noActiveAlerts")}</div>
      ) : (
        <ul className="wg-ops-feed-list">
          {shownEvents.map((ev) => {
            const dotCls =
              ev.state !== "firing"
                ? "wg-ops-dot wg-ops-dot-healthy"
                : ev.severity === "critical"
                  ? "wg-ops-dot wg-ops-dot-danger"
                  : "wg-ops-dot wg-ops-dot-warn";
            const badgeCls =
              ev.state !== "firing"
                ? "wg-ops-pill wg-ops-pill-healthy"
                : ev.severity === "critical"
                  ? "wg-ops-pill wg-ops-pill-danger"
                  : "wg-ops-pill wg-ops-pill-warn";

            return (
              <li key={ev.id}>
                <button
                  type="button"
                  className="wg-activity-item wg-activity-btn wg-ops-feed-item"
                  onClick={onOpenAlerts}
                >
                  <span className="wg-ops-feed-lead">
                    <span className={dotCls} aria-hidden="true" />
                    <span className="wg-activity-main">
                      <strong>{ev.rule_name}</strong>
                      <span className="wg-small wg-muted">
                        <span className="wg-mono">
                          {ev.node_name || t("alerts.clusterTarget")}
                        </span>
                        {" · "}
                        {ev.message}
                      </span>
                    </span>
                  </span>
                  <span className="wg-ops-feed-right">
                    <span className={badgeCls}>
                      {formatAlertState(ev.state, t)} · {formatAlertSeverity(ev.severity, t)}
                    </span>
                    <span className="wg-ops-inspect-cue">
                      {inspectLabel}
                      <ChevronRightIcon size={13} />
                    </span>
                  </span>
                </button>
              </li>
            );
          })}
        </ul>
      )}
    </div>
  );
}

function DashboardAuditFeedCard({
  audit,
  onOpenAudit
}: {
  audit: AuditLogDTO[];
  onOpenAudit: () => void;
}) {
  const { t, lang } = useI18n();
  const recentAudit = audit.slice(0, 5);

  return (
    <div className="wg-card wg-ops-card wg-ops-feed-card">
      <div className="wg-ops-card-header">
        <div className="wg-ops-card-head-main">
          <h2 className="wg-card-title">{t("dashboard.recentAuditTitle")}</h2>
          <p className="wg-card-subtitle">{t("dashboard.recentAuditSubtitle")}</p>
        </div>
        <button type="button" className="wg-btn wg-btn-sm" onClick={onOpenAudit}>
          {t("dashboard.viewFullAudit")}
        </button>
      </div>

      {recentAudit.length === 0 ? (
        <div className="wg-empty">{t("dashboard.noAuditEntries")}</div>
      ) : (
        <ul className="wg-ops-timeline">
          {recentAudit.map((entry) => {
            const actionTone = classifyAuditActionTone(entry.action);
            return (
              <li key={entry.id} className="wg-ops-timeline-entry">
                <button
                  type="button"
                  className="wg-activity-item wg-activity-btn wg-ops-timeline-btn"
                  onClick={onOpenAudit}
                >
                  <span className="wg-activity-main">
                    <span className="wg-ops-timeline-row">
                      <span className="wg-mono wg-ops-actor-tag">{entry.actor}</span>
                      <span className={auditPillClass(actionTone)}>{entry.action}</span>
                      <span className="wg-small wg-mono wg-muted">
                        {entry.target_kind}:{entry.target_id}
                      </span>
                    </span>
                  </span>
                  <span
                    className="wg-ops-time-rel wg-mono wg-tabular"
                    title={formatDateTime(entry.created_at)}
                  >
                    {formatCompactRelativeTime(entry.created_at, lang)}
                  </span>
                </button>
              </li>
            );
          })}
        </ul>
      )}
    </div>
  );
}

export function DashboardAlertsAndAudit({
  events,
  audit,
  onOpenAlerts,
  onOpenAudit
}: {
  events: AlertEventDTO[];
  audit: AuditLogDTO[];
  onOpenAlerts: () => void;
  onOpenAudit: () => void;
}) {
  const { t } = useI18n();
  return (
    <section className="wg-ops-feeds-grid" aria-label={t("dashboard.activeAlertsTitle")}>
      <DashboardAlertsFeedCard events={events} onOpenAlerts={onOpenAlerts} />
      <DashboardAuditFeedCard audit={audit} onOpenAudit={onOpenAudit} />
    </section>
  );
}
