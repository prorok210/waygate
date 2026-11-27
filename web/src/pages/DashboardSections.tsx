import type {
  AlertEventDTO,
  AuditLogDTO,
  MetricsSummaryDTO,
  MetricsTimeseriesDTO,
  NodeSummaryMetric,
  TimeseriesRange
} from "../api/types";
import { AlertIcon, RefreshIcon, SettingsIcon } from "../components/Icons";
import { Select, type SelectOption } from "../components/Select";
import { TimeSeriesChart } from "../components/TimeSeriesChart";
import { useI18n } from "../i18n";
import {
  formatBps,
  formatBytes,
  formatDateTime,
  formatLocalClock,
  formatPercent
} from "../utils/format";
import {
  formatAlertSeverity,
  formatAlertState,
  RANGES,
  type ClusterTimeseriesData,
  type MonitoringNodeSelection
} from "./dashboardHelpers";
import { formatNodeRole } from "./nodesAuditHelpers";

function progressTone(pct: number): string {
  if (pct >= 90) {
    return "is-danger";
  }
  if (pct >= 75) {
    return "is-warn";
  }
  return "";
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

export function ExecutiveKpiGrid({ summary }: { summary: MetricsSummaryDTO | null }) {
  const { t } = useI18n();
  const nodes = summary?.nodes ?? [];
  const onlineNodes = nodes.filter((n) => n.enabled && n.xray_up).length;
  const totalRx = nodes.reduce((acc, n) => acc + n.net_rx_bps, 0);
  const totalTx = nodes.reduce((acc, n) => acc + n.net_tx_bps, 0);
  const activeAlerts = summary?.active_alerts_count ?? 0;

  return (
    <section className="wg-grid-4" aria-label={t("dashboard.kpiNodesOnline")}>
      <div className="wg-kpi">
        <span className="wg-kpi-label">{t("dashboard.kpiNodesOnline")}</span>
        <span className="wg-kpi-value">
          {onlineNodes} / {nodes.length}
        </span>
        <span className="wg-kpi-sub">
          {t("dashboard.kpiNodesOnlineSub", { active: onlineNodes, total: nodes.length })}
        </span>
      </div>
      <div className="wg-kpi">
        <span className="wg-kpi-label">{t("dashboard.kpiUsersSubs")}</span>
        <span className="wg-kpi-value">
          {summary?.active_subscriptions ?? 0} / {summary?.total_subscriptions ?? 0}
        </span>
        <span className="wg-kpi-sub">
          {t("dashboard.kpiUsersSubsSub", {
            activeUsers: summary?.active_users ?? 0,
            totalUsers: summary?.total_users ?? 0,
            activeSubs: summary?.active_subscriptions ?? 0,
            totalSubs: summary?.total_subscriptions ?? 0
          })}
        </span>
      </div>
      <div className="wg-kpi">
        <span className="wg-kpi-label">{t("dashboard.kpiBandwidth")}</span>
        <span className="wg-kpi-value wg-kpi-value-compact">↓ {formatBps(totalRx)}</span>
        <span className="wg-kpi-sub">
          {t("dashboard.kpiBandwidthSub", { tx: formatBps(totalTx) })}
        </span>
      </div>
      <div className="wg-kpi">
        <span className="wg-kpi-label">{t("dashboard.kpiActiveAlerts")}</span>
        <span
          className="wg-kpi-value"
          style={{ color: activeAlerts > 0 ? "var(--danger)" : "var(--accent)" }}
        >
          {activeAlerts}
        </span>
        <span className="wg-kpi-sub">
          {activeAlerts > 0
            ? t("dashboard.kpiActiveAlertsSubWarn")
            : t("dashboard.kpiActiveAlertsSub")}
        </span>
      </div>
    </section>
  );
}

function CompactNodeCard({ node }: { node: NodeSummaryMetric }) {
  const { t } = useI18n();
  const ramPct =
    node.mem_total_bytes > 0 ? (node.mem_used_bytes / node.mem_total_bytes) * 100 : 0;

  return (
    <article className="wg-card wg-card-compact">
      <div className="wg-card-header" style={{ marginBottom: 8 }}>
        <div className="wg-kv">
          <strong>{node.name}</strong>
          <span className="wg-badge wg-badge-info">{formatNodeRole(node.role, t)}</span>
        </div>
        <span className={`wg-badge ${node.xray_up ? "wg-badge-ok" : "wg-badge-danger"}`}>
          {node.xray_up ? t("dashboard.xrayUp") : t("dashboard.xrayDown")}
        </span>
      </div>
      <div className="wg-small wg-muted">
        {t("dashboard.activeDevices")}: <strong>{node.active_users}</strong> ·{" "}
        <span className="wg-mono">↓ {formatBps(node.net_rx_bps)}</span> ·{" "}
        <span className="wg-mono">↑ {formatBps(node.net_tx_bps)}</span>
      </div>

      <div className="wg-metric-grid">
        <div className="wg-metric-item">
          <div className="wg-metric-head">
            <span className="wg-metric-label">{t("dashboard.cpu")}</span>
            <strong>{formatPercent(node.cpu_pct)}</strong>
          </div>
          <div className="wg-progress">
            <div
              className={`wg-progress-bar ${progressTone(node.cpu_pct)}`}
              style={{ width: `${Math.min(100, node.cpu_pct)}%` }}
            />
          </div>
        </div>

        <div className="wg-metric-item">
          <div className="wg-metric-head">
            <span className="wg-metric-label">{t("dashboard.ram")}</span>
            <strong>
              {formatBytes(node.mem_used_bytes)} / {formatBytes(node.mem_total_bytes)}
            </strong>
          </div>
          <div className="wg-progress">
            <div
              className={`wg-progress-bar ${progressTone(ramPct)}`}
              style={{ width: `${Math.min(100, ramPct)}%` }}
            />
          </div>
        </div>
      </div>

      {node.last_error ? (
        <div
          className="wg-banner wg-banner-error wg-small"
          style={{ marginTop: 10, padding: "6px 9px" }}
        >
          {node.last_error}
        </div>
      ) : null}
    </article>
  );
}

export function CompactNodesGrid({
  nodes,
  loading,
  liveEnabled = true,
  lastUpdatedAt = null,
  onToggleLive,
  onRefresh
}: {
  nodes: NodeSummaryMetric[];
  loading: boolean;
  liveEnabled?: boolean;
  lastUpdatedAt?: number | null;
  onToggleLive?: () => void;
  onRefresh: () => void;
}) {
  const { t } = useI18n();
  const clock = formatLocalClock(lastUpdatedAt);
  return (
    <section className="wg-card" aria-label={t("dashboard.clusterNodesTitle")}>
      <div className="wg-card-header">
        <div>
          <h2 className="wg-card-title">{t("dashboard.clusterNodesTitle")}</h2>
          <p className="wg-card-subtitle">{t("dashboard.clusterNodesSubtitle")}</p>
        </div>
        <div className="wg-btn-group">
          {onToggleLive ? (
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
      {nodes.length === 0 ? (
        <div className="wg-empty">{t("dashboard.noNodes")}</div>
      ) : (
        <div className="wg-grid-3">
          {nodes.map((node) => (
            <CompactNodeCard key={node.node_id} node={node} />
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
  onSelectRange
}: {
  nodes: NodeSummaryMetric[];
  selectedNodeId: MonitoringNodeSelection;
  range?: TimeseriesRange;
  loading?: boolean;
  timeseries: MetricsTimeseriesDTO | null;
  clusterTimeseries?: ClusterTimeseriesData | null;
  onSelectNode: (nodeId: MonitoringNodeSelection) => void;
  onSelectRange?: (range: TimeseriesRange) => void;
}) {
  const { t } = useI18n();
  const isCluster = selectedNodeId === "all";
  const activePoints = isCluster
    ? (clusterTimeseries?.points ?? [])
    : (timeseries?.points ?? []);
  const timestamps = activePoints.map((p) => p.ts);
  const rxValues = activePoints.map((p) => p.net_rx_bps);
  const txValues = activePoints.map((p) => p.net_tx_bps);

  const nodeOptions: SelectOption[] = [
    ...(nodes.length > 1 ? [{ value: "all", label: t("monitoring.allNodesOption") }] : []),
    ...nodes.map((n) => ({
      value: String(n.node_id),
      label: n.name,
      badge: formatNodeRole(n.role, t)
    }))
  ];

  return (
    <section className="wg-card" aria-label={t("dashboard.trafficChartTitle")}>
      <div className="wg-card-header">
        <div>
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
        </div>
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
            color: "var(--accent)",
            values: rxValues
          },
          {
            id: "tx",
            label: isCluster ? t("monitoring.seriesTotalTx") : "Tx",
            color: "var(--warn)",
            values: txValues
          }
        ]}
      />
    </section>
  );
}

export function DashboardAlertsAndAudit({
  events,
  audit,
  onOpenMonitoring,
  onOpenAudit
}: {
  events: AlertEventDTO[];
  audit: AuditLogDTO[];
  onOpenMonitoring: () => void;
  onOpenAudit: () => void;
}) {
  const { t } = useI18n();
  const firingEvents = events.filter((ev) => ev.state === "firing");
  const shownEvents = (firingEvents.length > 0 ? firingEvents : events).slice(0, 5);
  const recentAudit = audit.slice(0, 5);

  return (
    <section className="wg-grid-2" aria-label={t("dashboard.activeAlertsTitle")}>
      <div className="wg-card">
        <div className="wg-card-header">
          <div>
            <h2 className="wg-card-title">{t("dashboard.activeAlertsTitle")}</h2>
            <p className="wg-card-subtitle">{t("dashboard.activeAlertsSubtitle")}</p>
          </div>
          <button type="button" className="wg-btn wg-btn-sm" onClick={onOpenMonitoring}>
            {t("dashboard.viewMonitoring")}
          </button>
        </div>
        {shownEvents.length === 0 ? (
          <div className="wg-empty">{t("dashboard.noActiveAlerts")}</div>
        ) : (
          <ul className="wg-activity-list">
            {shownEvents.map((ev) => (
              <li key={ev.id} className="wg-activity-item">
                <div>
                  <strong>{ev.rule_name}</strong>
                  <div className="wg-small wg-muted">
                    {ev.node_name || t("monitoring.clusterTarget")} · {ev.message}
                  </div>
                </div>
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
              </li>
            ))}
          </ul>
        )}
      </div>

      <div className="wg-card">
        <div className="wg-card-header">
          <div>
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
          <ul className="wg-activity-list">
            {recentAudit.map((entry) => (
              <li key={entry.id} className="wg-activity-item">
                <div>
                  <div className="wg-kv">
                    <span className="wg-badge">{entry.action}</span>
                    <span className="wg-small wg-mono">
                      {entry.target_kind}:{entry.target_id}
                    </span>
                  </div>
                  <div className="wg-small wg-muted" style={{ marginTop: 3 }}>
                    {entry.actor} · {formatDateTime(entry.created_at)}
                  </div>
                </div>
              </li>
            ))}
          </ul>
        )}
      </div>
    </section>
  );
}

export function QuickActionsRow({
  onOpenUsers,
  onOpenNodes,
  onOpenUpstreams,
  onOpenIp,
  onOpenSettings
}: {
  onOpenUsers: () => void;
  onOpenNodes: () => void;
  onOpenUpstreams: () => void;
  onOpenIp: () => void;
  onOpenSettings: () => void;
}) {
  const { t } = useI18n();
  return (
    <section className="wg-card" aria-label={t("dashboard.quickActionsTitle")}>
      <div className="wg-card-header" style={{ marginBottom: 10 }}>
        <div>
          <h2 className="wg-card-title">{t("dashboard.quickActionsTitle")}</h2>
          <p className="wg-card-subtitle">{t("dashboard.quickActionsSubtitle")}</p>
        </div>
      </div>
      <div className="wg-btn-group">
        <button
          type="button"
          className="wg-btn wg-btn-primary wg-btn-sm"
          onClick={onOpenUsers}
        >
          {t("dashboard.qaManageUsers")}
        </button>
        <button type="button" className="wg-btn wg-btn-sm" onClick={onOpenNodes}>
          {t("dashboard.qaManageNodes")}
        </button>
        <button type="button" className="wg-btn wg-btn-sm" onClick={onOpenUpstreams}>
          {t("dashboard.qaManageEgress")}
        </button>
        <button type="button" className="wg-btn wg-btn-sm" onClick={onOpenIp}>
          {t("dashboard.qaManageIp")}
        </button>
        <button type="button" className="wg-btn wg-btn-sm" onClick={onOpenSettings}>
          {t("dashboard.qaOpenSettings")}
        </button>
      </div>
    </section>
  );
}
