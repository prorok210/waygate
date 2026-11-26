import { useCallback, useEffect, useRef, useState, type FormEvent } from "react";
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
import { AlertIcon, PlusIcon, RefreshIcon } from "../components/Icons";
import { Modal } from "../components/Modal";
import { TimeSeriesChart } from "../components/TimeSeriesChart";
import {
  formatBps,
  formatBytes,
  formatDateTime,
  formatPercent,
  fromDatetimeLocalValue,
  toDatetimeLocalValue
} from "../utils/format";

interface DashboardPageProps {
  api: WaygateApiClient;
  initialSummary?: MetricsSummaryDTO | null;
  initialTimeseries?: MetricsTimeseriesDTO | null;
  initialRules?: AlertRuleDTO[];
  initialEvents?: AlertEventDTO[];
  initialRuleModalOpen?: boolean;
  onAlertCountChange?: (count: number) => void;
}

const RANGES: TimeseriesRange[] = ["1h", "6h", "24h", "7d"];

export const ALERT_METRIC_LABELS: Record<AlertMetric, string> = {
  cpu_pct: "CPU %",
  mem_used_pct: "RAM %",
  disk_used_pct: "Disk %",
  net_rx_bps: "Net Rx (B/s)",
  net_tx_bps: "Net Tx (B/s)",
  load1: "Load 1m",
  node_down: "Node Down",
  xray_down: "Xray Down",
  transit_down: "Transit Down",
  ip_unhealthy: "IP Unhealthy",
  cert_expiry_days: "Срок mTLS-сертификата (дни)"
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

const OPERATOR_OPTIONS: AlertOperator[] = [">", ">=", "<", "<=", "=="];
const SEVERITY_OPTIONS: AlertSeverity[] = ["info", "warning", "critical"];

interface RuleFormState {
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

function emptyRuleForm(): RuleFormState {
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
        err instanceof Error ? err.message : "Не удалось загрузить временные ряды";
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

export function DashboardPage({
  api,
  initialSummary = null,
  initialTimeseries = null,
  initialRules = [],
  initialEvents = [],
  initialRuleModalOpen = false,
  onAlertCountChange
}: DashboardPageProps) {
  const [summary, setSummary] = useState<MetricsSummaryDTO | null>(initialSummary);
  const [selectedNodeId, setSelectedNodeId] = useState<number | null>(
    initialTimeseries?.node_id ?? initialSummary?.nodes[0]?.node_id ?? null
  );
  const [range, setRange] = useState<TimeseriesRange>(
    initialTimeseries?.range ?? "1h"
  );
  const [timeseries, setTimeseries] = useState<MetricsTimeseriesDTO | null>(
    initialTimeseries
  );
  const [rules, setRules] = useState<AlertRuleDTO[]>(initialRules);
  const [events, setEvents] = useState<AlertEventDTO[]>(initialEvents);
  const [eventStateFilter, setEventStateFilter] = useState<string>("all");
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

  const [ruleModalOpen, setRuleModalOpen] = useState(initialRuleModalOpen);
  const [ruleForm, setRuleForm] = useState<RuleFormState>(emptyRuleForm());
  const [savingRule, setSavingRule] = useState(false);
  const skipSeriesEffectKeyRef = useRef<string | null>(
    initialTimeseries ? `${initialTimeseries.node_id}:${initialTimeseries.range}` : null
  );

  const loadDashboard = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const [sumRes, rulesRes, eventsRes] = await Promise.all([
        api.getMetricsSummary(),
        api.listAlertRules(),
        api.listAlertEvents({
          state: eventStateFilter === "all" ? undefined : eventStateFilter,
          limit: 50
        })
      ]);
      setSummary(sumRes);
      onAlertCountChange?.(sumRes.active_alerts_count);
      setRules(rulesRes.items);
      setEvents(eventsRes.items);
      setSelectedNodeId((prev) => {
        if (prev !== null && sumRes.nodes.some((n) => n.node_id === prev)) {
          return prev;
        }
        return sumRes.nodes[0]?.node_id ?? null;
      });
    } catch (err) {
      setError(err instanceof Error ? err.message : "Не удалось загрузить мониторинг");
    } finally {
      setLoading(false);
    }
  }, [api, eventStateFilter, onAlertCountChange]);

  const loadSeries = useCallback(
    async (nodeId: number, selectedRange: TimeseriesRange) => {
      try {
        const tsRes = await api.getMetricsTimeseries(nodeId, selectedRange);
        setTimeseries(tsRes);
      } catch (err) {
        setError(
          err instanceof Error ? err.message : "Не удалось загрузить временные ряды"
        );
      }
    },
    [api]
  );

  const handleRefresh = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const result = await refreshDashboardWithSeries(api, {
        eventStateFilter,
        selectedNodeId,
        range
      });
      setSummary(result.summary);
      onAlertCountChange?.(result.summary.active_alerts_count);
      setRules(result.rules);
      setEvents(result.events);
      if (result.nextNodeId !== selectedNodeId) {
        skipSeriesEffectKeyRef.current =
          result.nextNodeId !== null ? `${result.nextNodeId}:${range}` : null;
      }
      setSelectedNodeId(result.nextNodeId);
      setTimeseries((prev) =>
        resolveRefreshedTimeseries(prev, selectedNodeId, result)
      );
      if (result.timeseriesError) {
        setError(result.timeseriesError);
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : "Не удалось загрузить мониторинг");
    } finally {
      setLoading(false);
    }
  }, [api, eventStateFilter, onAlertCountChange, range, selectedNodeId]);

  useEffect(() => {
    if (!initialSummary) {
      void loadDashboard();
    }
  }, [initialSummary, loadDashboard]);

  useEffect(() => {
    if (selectedNodeId === null) {
      setTimeseries(null);
      return;
    }
    const key = `${selectedNodeId}:${range}`;
    if (skipSeriesEffectKeyRef.current === key) {
      skipSeriesEffectKeyRef.current = null;
      return;
    }
    void loadSeries(selectedNodeId, range);
  }, [selectedNodeId, range, loadSeries]);

  function openCreateRule() {
    setRuleForm(emptyRuleForm());
    setRuleModalOpen(true);
  }

  function openEditRule(rule: AlertRuleDTO) {
    setRuleForm({
      id: rule.id,
      name: rule.name,
      metric: rule.metric,
      operator: rule.operator,
      threshold: String(rule.threshold),
      duration_sec: String(rule.duration_sec),
      severity: rule.severity,
      enabled: rule.enabled,
      muted_until: isRuleMuted(rule) ? toDatetimeLocalValue(rule.muted_until) : ""
    });
    setRuleModalOpen(true);
  }

  async function handleSaveRule(event: FormEvent) {
    event.preventDefault();
    setSavingRule(true);
    setError(null);
    const payload: AlertRuleInput = {
      name: ruleForm.name.trim(),
      metric: ruleForm.metric,
      operator: ruleForm.operator,
      threshold: Number(ruleForm.threshold),
      duration_sec: Math.max(0, Math.round(Number(ruleForm.duration_sec) || 0)),
      severity: ruleForm.severity,
      enabled: ruleForm.enabled,
      muted_until: fromDatetimeLocalValue(ruleForm.muted_until)
    };

    try {
      if (ruleForm.id === null) {
        await api.createAlertRule(payload);
        setNotice(`Правило «${payload.name}» создано.`);
      } else {
        await api.updateAlertRule(ruleForm.id, payload);
        setNotice(`Правило «${payload.name}» обновлено.`);
      }
      setRuleModalOpen(false);
      await loadDashboard();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Ошибка сохранения правила алерта");
    } finally {
      setSavingRule(false);
    }
  }

  async function handleQuickMute(rule: AlertRuleDTO, hours: number) {
    setError(null);
    const mutedUntil =
      hours > 0 ? new Date(Date.now() + hours * 3600 * 1000).toISOString() : null;
    try {
      await api.updateAlertRule(rule.id, { muted_until: mutedUntil });
      setNotice(
        hours > 0
          ? `Правило «${rule.name}» приглушено на ${hours} ч.`
          : `Приглушение «${rule.name}» снято.`
      );
      await loadDashboard();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Не удалось обновить mute");
    }
  }

  async function handleToggleRuleEnabled(rule: AlertRuleDTO) {
    setError(null);
    try {
      await api.updateAlertRule(rule.id, { enabled: !rule.enabled });
      await loadDashboard();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Не удалось переключить правило");
    }
  }

  async function handleDeleteRule(rule: AlertRuleDTO) {
    setError(null);
    try {
      await api.deleteAlertRule(rule.id);
      setNotice(`Правило «${rule.name}» удалено.`);
      await loadDashboard();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Не удалось удалить правило");
    }
  }

  const visibleEvents =
    eventStateFilter === "all"
      ? events
      : events.filter((ev) => ev.state === eventStateFilter);

  const nodes = summary?.nodes ?? [];
  const onlineNodes = nodes.filter((n) => n.enabled && n.xray_up).length;
  const points = timeseries?.points ?? [];
  const timestamps = points.map((p) => p.ts);
  const cpuValues = points.map((p) => p.cpu_pct);
  const ramValues = points.map((p) =>
    p.mem_total_bytes > 0 ? (p.mem_used_bytes / p.mem_total_bytes) * 100 : 0
  );
  const rxValues = points.map((p) => p.net_rx_bps);
  const txValues = points.map((p) => p.net_tx_bps);
  const diskValues = points.map((p) => p.disk_used_pct);

  return (
    <>
      {error ? (
        <div className="wg-banner wg-banner-error" role="alert">
          <span>{error}</span>
          <button type="button" className="wg-btn wg-btn-sm" onClick={() => setError(null)}>
            Скрыть
          </button>
        </div>
      ) : null}

      {notice ? (
        <div className="wg-banner wg-banner-ok" role="status">
          <span>{notice}</span>
          <button type="button" className="wg-btn wg-btn-sm" onClick={() => setNotice(null)}>
            OK
          </button>
        </div>
      ) : null}

      {/* Cluster overview KPIs */}
      <section className="wg-grid-4" aria-label="Сводка кластера">
        <div className="wg-kpi">
          <span className="wg-kpi-label">Онлайн узлы</span>
          <span className="wg-kpi-value">
            {onlineNodes} / {nodes.length}
          </span>
          <span className="wg-kpi-sub">Xray активен и отвечает по mTLS</span>
        </div>
        <div className="wg-kpi">
          <span className="wg-kpi-label">Активные пользователи</span>
          <span className="wg-kpi-value">{summary?.active_users ?? 0}</span>
          <span className="wg-kpi-sub">Всего записей: {summary?.total_users ?? 0}</span>
        </div>
        <div className="wg-kpi">
          <span className="wg-kpi-label">Активные алерты</span>
          <span
            className="wg-kpi-value"
            style={{
              color:
                (summary?.active_alerts_count ?? 0) > 0 ? "var(--danger)" : "var(--accent)"
            }}
          >
            {summary?.active_alerts_count ?? 0}
          </span>
          <span className="wg-kpi-sub">Правил настроено: {rules.length}</span>
        </div>
        <div className="wg-kpi">
          <span className="wg-kpi-label">Суммарный трафик (сейчас)</span>
          <span className="wg-kpi-value" style={{ fontSize: 20 }}>
            ↓ {formatBps(nodes.reduce((acc, n) => acc + n.net_rx_bps, 0))}
          </span>
          <span className="wg-kpi-sub">
            ↑ {formatBps(nodes.reduce((acc, n) => acc + n.net_tx_bps, 0))}
          </span>
        </div>
      </section>

      {/* Node status cards */}
      <section className="wg-card" aria-label="Состояние узлов">
        <div className="wg-card-header">
          <div>
            <h2 className="wg-card-title">Узлы кластера</h2>
            <p className="wg-card-subtitle">
              Снимок системных метрик из <code>/proc</code> и состояния Xray
            </p>
          </div>
          <button
            type="button"
            className="wg-btn wg-btn-sm"
            disabled={loading}
            onClick={() => void handleRefresh()}
          >
            <RefreshIcon size={14} />
            {loading ? "Обновление…" : "Обновить"}
          </button>
        </div>

        {nodes.length === 0 ? (
          <div className="wg-empty">Узлы пока не добавлены.</div>
        ) : (
          <div className="wg-grid-3">
            {nodes.map((node) => {
              const ramPct =
                node.mem_total_bytes > 0
                  ? (node.mem_used_bytes / node.mem_total_bytes) * 100
                  : 0;
              return (
                <article key={node.node_id} className="wg-card" style={{ padding: 14 }}>
                  <div className="wg-card-header" style={{ marginBottom: 8 }}>
                    <div>
                      <strong>{node.name}</strong>{" "}
                      <span className="wg-badge wg-badge-info">{node.role}</span>
                    </div>
                    <span
                      className={`wg-badge ${
                        node.xray_up ? "wg-badge-ok" : "wg-badge-danger"
                      }`}
                    >
                      {node.xray_up ? "Xray UP" : "Xray DOWN"}
                    </span>
                  </div>
                  <div className="wg-small wg-muted">
                    Xray: <span className="wg-mono">{node.last_xray_version || "—"}</span> ·
                    Пользователей: <strong>{node.active_users}</strong>
                  </div>

                  <div className="wg-metric-grid">
                    <div className="wg-metric-item">
                      <span className="wg-metric-label">CPU</span>
                      <strong>{formatPercent(node.cpu_pct)}</strong>
                      <div className="wg-progress">
                        <div
                          className={`wg-progress-bar ${
                            node.cpu_pct >= 90
                              ? "is-danger"
                              : node.cpu_pct >= 75
                                ? "is-warn"
                                : ""
                          }`}
                          style={{ width: `${Math.min(100, node.cpu_pct)}%` }}
                        />
                      </div>
                    </div>

                    <div className="wg-metric-item">
                      <span className="wg-metric-label">RAM</span>
                      <strong>
                        {formatBytes(node.mem_used_bytes)} / {formatBytes(node.mem_total_bytes)}
                      </strong>
                      <div className="wg-progress">
                        <div
                          className={`wg-progress-bar ${
                            ramPct >= 90 ? "is-danger" : ramPct >= 75 ? "is-warn" : ""
                          }`}
                          style={{ width: `${Math.min(100, ramPct)}%` }}
                        />
                      </div>
                    </div>

                    <div className="wg-metric-item">
                      <span className="wg-metric-label">Сеть Rx / Tx</span>
                      <span className="wg-mono wg-small">
                        ↓ {formatBps(node.net_rx_bps)}
                        <br />↑ {formatBps(node.net_tx_bps)}
                      </span>
                    </div>

                    <div className="wg-metric-item">
                      <span className="wg-metric-label">Диск / Load1</span>
                      <span className="wg-mono wg-small">
                        {formatPercent(node.disk_used_pct)} · {node.load1.toFixed(2)}
                      </span>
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
            })}
          </div>
        )}
      </section>

      {/* Time-series charts */}
      <section className="wg-card" aria-label="Графики нагрузки">
        <div className="wg-card-header">
          <div>
            <h2 className="wg-card-title">Графики временных рядов</h2>
            <p className="wg-card-subtitle">
              Выберите узел и окно агрегации для детального просмотра CPU, RAM, сети и диска
            </p>
          </div>
          <div className="wg-filters">
            <select
              aria-label="Выбор узла для графиков"
              className="wg-select"
              value={selectedNodeId ?? ""}
              onChange={(e) => {
                const nextId = Number(e.target.value);
                if (Number.isFinite(nextId) && nextId > 0) {
                  setSelectedNodeId(nextId);
                }
              }}
            >
              {nodes.length === 0 ? <option value="">Нет узлов</option> : null}
              {nodes.map((n) => (
                <option key={n.node_id} value={n.node_id}>
                  {n.name} ({n.role})
                </option>
              ))}
            </select>
            <div className="wg-segmented" role="group" aria-label="Период графиков">
              {RANGES.map((r) => (
                <button
                  key={r}
                  type="button"
                  className={range === r ? "is-active" : ""}
                  onClick={() => setRange(r)}
                >
                  {r}
                </button>
              ))}
            </div>
          </div>
        </div>

        <div className="wg-grid-2">
          <TimeSeriesChart
            title="CPU %"
            timestamps={timestamps}
            range={range}
            fixedMax={100}
            yFormatter={formatPercent}
            series={[
              { id: "cpu", label: "CPU", color: "var(--info)", values: cpuValues }
            ]}
          />
          <TimeSeriesChart
            title="RAM %"
            timestamps={timestamps}
            range={range}
            fixedMax={100}
            yFormatter={formatPercent}
            series={[
              { id: "ram", label: "RAM", color: "var(--purple)", values: ramValues }
            ]}
          />
          <TimeSeriesChart
            title="Сеть Rx / Tx"
            timestamps={timestamps}
            range={range}
            yFormatter={formatBps}
            series={[
              { id: "rx", label: "Rx", color: "var(--accent)", values: rxValues },
              { id: "tx", label: "Tx", color: "var(--warn)", values: txValues }
            ]}
          />
          <TimeSeriesChart
            title="Диск %"
            timestamps={timestamps}
            range={range}
            fixedMax={100}
            yFormatter={formatPercent}
            series={[
              { id: "disk", label: "Disk", color: "var(--danger)", values: diskValues }
            ]}
          />
        </div>
      </section>

      {/* Alert events & rules */}
      <section className="wg-grid-2" aria-label="Алерты и правила">
        <div className="wg-card">
          <div className="wg-card-header">
            <div>
              <h2 className="wg-card-title">
                <AlertIcon size={16} /> События алертов
              </h2>
              <p className="wg-card-subtitle">Активные и недавние срабатывания</p>
            </div>
            <select
              aria-label="Фильтр статуса алертов"
              className="wg-select"
              style={{ width: "auto" }}
              value={eventStateFilter}
              onChange={(e) => setEventStateFilter(e.target.value)}
            >
              <option value="all">Все</option>
              <option value="firing">Firing</option>
              <option value="resolved">Resolved</option>
            </select>
          </div>
          {visibleEvents.length === 0 ? (
            <div className="wg-empty">Событий алертов нет.</div>
          ) : (
            <div className="wg-table-wrap">
              <table className="wg-table">
                <thead>
                  <tr>
                    <th>Правило</th>
                    <th>Узел</th>
                    <th>Статус</th>
                    <th>Значение</th>
                    <th>Время</th>
                  </tr>
                </thead>
                <tbody>
                  {visibleEvents.map((ev) => (
                    <tr key={ev.id}>
                      <td>
                        <strong>{ev.rule_name}</strong>
                        <div className="wg-small wg-muted">{ev.message}</div>
                      </td>
                      <td>{ev.node_name || "cluster"}</td>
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
                          {ev.state} · {ev.severity}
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

        <div className="wg-card">
          <div className="wg-card-header">
            <div>
              <h2 className="wg-card-title">Правила алертов</h2>
              <p className="wg-card-subtitle">Пороги, окна удержания и приглушение (mute)</p>
            </div>
            <button
              type="button"
              className="wg-btn wg-btn-primary wg-btn-sm"
              onClick={openCreateRule}
            >
              <PlusIcon size={14} />
              Добавить правило
            </button>
          </div>
          {rules.length === 0 ? (
            <div className="wg-empty">Правила алертов не настроены.</div>
          ) : (
            <div className="wg-table-wrap">
              <table className="wg-table">
                <thead>
                  <tr>
                    <th>Правило</th>
                    <th>Условие</th>
                    <th>Статус</th>
                    <th>Действия</th>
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
                            {rule.severity} · {rule.duration_sec}s
                            {muted && rule.muted_until
                              ? ` · mute до ${formatDateTime(rule.muted_until)}`
                              : ""}
                          </div>
                        </td>
                        <td className="wg-small">
                          <div className="wg-mono">
                            {rule.metric} {rule.operator} {rule.threshold}
                          </div>
                          <div className="wg-muted">
                            {ALERT_METRIC_LABELS[rule.metric] ?? rule.metric}
                          </div>
                        </td>
                        <td>
                          <span
                            className={`wg-badge ${
                              rule.enabled ? "wg-badge-ok" : "wg-badge-warn"
                            }`}
                          >
                            {rule.enabled ? "Вкл" : "Выкл"}
                          </span>
                        </td>
                        <td>
                          <div className="wg-btn-group">
                            <button
                              type="button"
                              className="wg-btn wg-btn-sm"
                              onClick={() => openEditRule(rule)}
                            >
                              Изм.
                            </button>
                            <button
                              type="button"
                              className="wg-btn wg-btn-sm"
                              onClick={() => void handleQuickMute(rule, muted ? 0 : 1)}
                            >
                              {muted ? "Unmute" : "Mute 1ч"}
                            </button>
                            <button
                              type="button"
                              className="wg-btn wg-btn-sm"
                              onClick={() => void handleToggleRuleEnabled(rule)}
                            >
                              {rule.enabled ? "Выкл" : "Вкл"}
                            </button>
                            <button
                              type="button"
                              className="wg-btn wg-btn-danger wg-btn-sm"
                              onClick={() => void handleDeleteRule(rule)}
                            >
                              Удалить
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
      </section>

      <Modal
        open={ruleModalOpen}
        title={ruleForm.id === null ? "Новое правило алерта" : "Редактировать правило"}
        onClose={() => setRuleModalOpen(false)}
      >
        <form className="wg-form" onSubmit={handleSaveRule}>
          <div className="wg-field">
            <label htmlFor="wg-rule-name">Название</label>
            <input
              id="wg-rule-name"
              className="wg-input"
              required
              value={ruleForm.name}
              onChange={(e) => setRuleForm({ ...ruleForm, name: e.target.value })}
              placeholder="High CPU on Relay"
            />
          </div>
          <div className="wg-form-row">
            <div className="wg-field">
              <label htmlFor="wg-rule-metric">Метрика</label>
              <select
                id="wg-rule-metric"
                className="wg-select"
                value={ruleForm.metric}
                onChange={(e) =>
                  setRuleForm({ ...ruleForm, metric: e.target.value as AlertMetric })
                }
              >
                {METRIC_OPTIONS.map((opt) => (
                  <option key={opt.value} value={opt.value}>
                    {opt.label}
                  </option>
                ))}
              </select>
            </div>
            <div className="wg-field">
              <label htmlFor="wg-rule-op">Оператор</label>
              <select
                id="wg-rule-op"
                className="wg-select"
                value={ruleForm.operator}
                onChange={(e) =>
                  setRuleForm({ ...ruleForm, operator: e.target.value as AlertOperator })
                }
              >
                {OPERATOR_OPTIONS.map((op) => (
                  <option key={op} value={op}>
                    {op}
                  </option>
                ))}
              </select>
            </div>
          </div>
          <div className="wg-form-row">
            <div className="wg-field">
              <label htmlFor="wg-rule-threshold">Порог</label>
              <input
                id="wg-rule-threshold"
                className="wg-input"
                type="number"
                step="any"
                required
                value={ruleForm.threshold}
                onChange={(e) => setRuleForm({ ...ruleForm, threshold: e.target.value })}
              />
            </div>
            <div className="wg-field">
              <label htmlFor="wg-rule-duration">Удержание (сек)</label>
              <input
                id="wg-rule-duration"
                className="wg-input"
                type="number"
                min={0}
                required
                value={ruleForm.duration_sec}
                onChange={(e) => setRuleForm({ ...ruleForm, duration_sec: e.target.value })}
              />
            </div>
          </div>
          <div className="wg-form-row">
            <div className="wg-field">
              <label htmlFor="wg-rule-severity">Критичность</label>
              <select
                id="wg-rule-severity"
                className="wg-select"
                value={ruleForm.severity}
                onChange={(e) =>
                  setRuleForm({ ...ruleForm, severity: e.target.value as AlertSeverity })
                }
              >
                {SEVERITY_OPTIONS.map((sev) => (
                  <option key={sev} value={sev}>
                    {sev}
                  </option>
                ))}
              </select>
            </div>
            <div className="wg-field">
              <label htmlFor="wg-rule-muted">Приглушить до (UTC)</label>
              <input
                id="wg-rule-muted"
                className="wg-input"
                type="datetime-local"
                value={ruleForm.muted_until}
                onChange={(e) => setRuleForm({ ...ruleForm, muted_until: e.target.value })}
              />
            </div>
          </div>
          <label className="wg-checkbox">
            <input
              type="checkbox"
              checked={ruleForm.enabled}
              onChange={(e) => setRuleForm({ ...ruleForm, enabled: e.target.checked })}
            />
            Правило активно
          </label>
          <div className="wg-modal-footer">
            <button
              type="button"
              className="wg-btn"
              onClick={() => setRuleModalOpen(false)}
            >
              Отмена
            </button>
            <button
              type="submit"
              className="wg-btn wg-btn-primary"
              disabled={savingRule}
            >
              {savingRule ? "Сохранение…" : "Сохранить"}
            </button>
          </div>
        </form>
      </Modal>
    </>
  );
}
