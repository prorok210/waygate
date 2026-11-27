import type { WaygateApiClient } from "../api/client";
import type {
  AlertEventDTO,
  AlertMetric,
  AlertOperator,
  AlertRuleDTO,
  AlertRuleInput,
  AlertSeverity,
  MetricsSummaryDTO,
  MetricsTimeseriesDTO,
  TimeseriesRange
} from "../api/types";
import { fromDatetimeLocalValue, toDatetimeLocalValue } from "../utils/format";
import type { TranslateFn } from "../i18n";

export function formatAlertState(state: AlertEventDTO["state"], t: TranslateFn): string {
  switch (state) {
    case "firing":
      return t("monitoring.state_firing");
    case "resolved":
      return t("monitoring.state_resolved");
    default:
      return state;
  }
}

export function formatAlertSeverity(severity: AlertSeverity, t: TranslateFn): string {
  switch (severity) {
    case "info":
      return t("monitoring.severity_info");
    case "warning":
      return t("monitoring.severity_warning");
    case "critical":
      return t("monitoring.severity_critical");
    default:
      return severity;
  }
}

export const RANGES: TimeseriesRange[] = ["1h", "6h", "24h", "7d"];

export const ALERT_METRIC_LABELS: Record<AlertMetric, string> = {
  cpu_pct: "CPU %",
  mem_used_pct: "Memory %",
  disk_used_pct: "Disk %",
  net_rx_bps: "Network Rx (B/s)",
  net_tx_bps: "Network Tx (B/s)",
  load1: "Load 1m",
  node_down: "Node Unreachable",
  xray_down: "Proxy Engine Down",
  transit_down: "Relay Transit Down",
  ip_unhealthy: "IP Unhealthy",
  cert_expiry_days: "Certificate Expiry (days)"
};

export const METRIC_OPTIONS: Array<{ value: AlertMetric; label: string }> = [
  { value: "cpu_pct", label: ALERT_METRIC_LABELS.cpu_pct },
  { value: "mem_used_pct", label: ALERT_METRIC_LABELS.mem_used_pct },
  { value: "disk_used_pct", label: ALERT_METRIC_LABELS.disk_used_pct },
  { value: "net_rx_bps", label: ALERT_METRIC_LABELS.net_rx_bps },
  { value: "net_tx_bps", label: ALERT_METRIC_LABELS.net_tx_bps },
  { value: "load1", label: ALERT_METRIC_LABELS.load1 },
  { value: "node_down", label: ALERT_METRIC_LABELS.node_down },
  { value: "xray_down", label: ALERT_METRIC_LABELS.xray_down },
  { value: "transit_down", label: ALERT_METRIC_LABELS.transit_down },
  { value: "ip_unhealthy", label: ALERT_METRIC_LABELS.ip_unhealthy },
  { value: "cert_expiry_days", label: ALERT_METRIC_LABELS.cert_expiry_days }
];

export const OPERATOR_OPTIONS: AlertOperator[] = [">", ">=", "<", "<=", "=="];
export const SEVERITY_OPTIONS: AlertSeverity[] = ["info", "warning", "critical"];

export interface RuleFormState {
  id: number | null;
  name: string;
  metric: AlertMetric;
  operator: AlertOperator;
  threshold: string;
  duration_sec: string;
  severity: AlertSeverity;
  enabled: boolean;
  muted_until: string;
}

export function emptyRuleForm(): RuleFormState {
  return {
    id: null,
    name: "",
    metric: "cpu_pct",
    operator: ">=",
    threshold: "85",
    duration_sec: "120",
    severity: "warning",
    enabled: true,
    muted_until: ""
  };
}

export function ruleToFormState(rule: AlertRuleDTO): RuleFormState {
  return {
    id: rule.id,
    name: rule.name,
    metric: rule.metric,
    operator: rule.operator,
    threshold: String(rule.threshold),
    duration_sec: String(rule.duration_sec),
    severity: rule.severity,
    enabled: rule.enabled,
    muted_until: isRuleMuted(rule) ? toDatetimeLocalValue(rule.muted_until) : ""
  };
}

export function buildAlertRulePayload(ruleForm: RuleFormState): AlertRuleInput {
  return {
    name: ruleForm.name.trim(),
    metric: ruleForm.metric,
    operator: ruleForm.operator,
    threshold: Number(ruleForm.threshold),
    duration_sec: Math.max(0, Math.round(Number(ruleForm.duration_sec) || 0)),
    severity: ruleForm.severity,
    enabled: ruleForm.enabled,
    muted_until: fromDatetimeLocalValue(ruleForm.muted_until)
  };
}

export function isRuleMuted(
  rule: Pick<AlertRuleDTO, "muted_until">,
  nowMs: number = Date.now()
): boolean {
  if (!rule.muted_until) {
    return false;
  }
  const mutedUntilMs = Date.parse(rule.muted_until);
  return Number.isFinite(mutedUntilMs) && mutedUntilMs > nowMs;
}

export interface DashboardRefreshResult {
  summary: MetricsSummaryDTO;
  rules: AlertRuleDTO[];
  events: AlertEventDTO[];
  nextNodeId: number | null;
  timeseries: MetricsTimeseriesDTO | null;
  timeseriesError: string | null;
}

export function resolveRefreshedTimeseries(
  currentTimeseries: MetricsTimeseriesDTO | null,
  previousNodeId: number | null,
  result: Pick<DashboardRefreshResult, "nextNodeId" | "timeseries">
): MetricsTimeseriesDTO | null {
  if (
    result.nextNodeId === null ||
    (result.nextNodeId !== previousNodeId && !result.timeseries)
  ) {
    return null;
  }
  return result.timeseries ?? currentTimeseries;
}

export async function refreshDashboardWithSeries(
  api: WaygateApiClient,
  options: {
    eventStateFilter: string;
    selectedNodeId: number | null;
    range: TimeseriesRange;
  }
): Promise<DashboardRefreshResult> {
  const [summary, rulesRes, eventsRes] = await Promise.all([
    api.getMetricsSummary(),
    api.listAlertRules(),
    api.listAlertEvents({
      state: options.eventStateFilter === "all" ? undefined : options.eventStateFilter,
      limit: 50
    })
  ]);

  const nextNodeId =
    options.selectedNodeId !== null &&
    summary.nodes.some((n) => n.node_id === options.selectedNodeId)
      ? options.selectedNodeId
      : (summary.nodes[0]?.node_id ?? null);

  let timeseries: MetricsTimeseriesDTO | null = null;
  let timeseriesError: string | null = null;

  if (nextNodeId !== null) {
    try {
      timeseries = await api.getMetricsTimeseries(nextNodeId, options.range);
    } catch (err) {
      timeseriesError =
        err instanceof Error ? err.message : "Failed to load time-series metrics.";
    }
  }

  return {
    summary,
    rules: rulesRes.items,
    events: eventsRes.items,
    nextNodeId,
    timeseries,
    timeseriesError
  };
}
