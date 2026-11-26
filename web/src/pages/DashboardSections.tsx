import type { FormEvent } from "react";
import type {
  AlertEventDTO,
  AlertMetric,
  AlertOperator,
  AlertRuleDTO,
  AlertSeverity,
  MetricsSummaryDTO,
  MetricsTimeseriesDTO,
  NodeSummaryMetric,
  TimeseriesRange
} from "../api/types";
import { AlertIcon, PlusIcon, RefreshIcon } from "../components/Icons";
import { Modal } from "../components/Modal";
import { TimeSeriesChart } from "../components/TimeSeriesChart";
import { formatBps, formatBytes, formatDateTime, formatPercent } from "../utils/format";
import {
  ALERT_METRIC_LABELS,
  isRuleMuted,
  METRIC_OPTIONS,
  OPERATOR_OPTIONS,
  RANGES,
  SEVERITY_OPTIONS,
  type RuleFormState
} from "./dashboardHelpers";

interface ClusterKpiGridProps {
  summary: MetricsSummaryDTO | null;
  rulesCount: number;
}

export function ClusterKpiGrid({ summary, rulesCount }: ClusterKpiGridProps) {
  const nodes = summary?.nodes ?? [];
  const onlineNodes = nodes.filter((n) => n.enabled && n.xray_up).length;
  const totalRx = nodes.reduce((acc, n) => acc + n.net_rx_bps, 0);
  const totalTx = nodes.reduce((acc, n) => acc + n.net_tx_bps, 0);
  const activeAlerts = summary?.active_alerts_count ?? 0;

  return (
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
          style={{ color: activeAlerts > 0 ? "var(--danger)" : "var(--accent)" }}
        >
          {activeAlerts}
        </span>
        <span className="wg-kpi-sub">Правил настроено: {rulesCount}</span>
      </div>
      <div className="wg-kpi">
        <span className="wg-kpi-label">Суммарный трафик (сейчас)</span>
        <span className="wg-kpi-value" style={{ fontSize: 20 }}>
          ↓ {formatBps(totalRx)}
        </span>
        <span className="wg-kpi-sub">↑ {formatBps(totalTx)}</span>
      </div>
    </section>
  );
}

function progressTone(pct: number): string {
  if (pct >= 90) {
    return "is-danger";
  }
  if (pct >= 75) {
    return "is-warn";
  }
  return "";
}

function NodeMetricCard({ node }: { node: NodeSummaryMetric }) {
  const ramPct =
    node.mem_total_bytes > 0 ? (node.mem_used_bytes / node.mem_total_bytes) * 100 : 0;

  return (
    <article className="wg-card" style={{ padding: 14 }}>
      <div className="wg-card-header" style={{ marginBottom: 8 }}>
        <div>
          <strong>{node.name}</strong>{" "}
          <span className="wg-badge wg-badge-info">{node.role}</span>
        </div>
        <span className={`wg-badge ${node.xray_up ? "wg-badge-ok" : "wg-badge-danger"}`}>
          {node.xray_up ? "Xray UP" : "Xray DOWN"}
        </span>
      </div>
      <div className="wg-small wg-muted">
        Xray: <span className="wg-mono">{node.last_xray_version || "—"}</span> · Пользователей:{" "}
        <strong>{node.active_users}</strong>
      </div>

      <div className="wg-metric-grid">
        <div className="wg-metric-item">
          <span className="wg-metric-label">CPU</span>
          <strong>{formatPercent(node.cpu_pct)}</strong>
          <div className="wg-progress">
            <div
              className={`wg-progress-bar ${progressTone(node.cpu_pct)}`}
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
              className={`wg-progress-bar ${progressTone(ramPct)}`}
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
}

interface NodeStatusGridProps {
  nodes: NodeSummaryMetric[];
  loading: boolean;
  onRefresh: () => void;
}

export function NodeStatusGrid({ nodes, loading, onRefresh }: NodeStatusGridProps) {
  return (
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
          onClick={onRefresh}
        >
          <RefreshIcon size={14} />
          {loading ? "Обновление…" : "Обновить"}
        </button>
      </div>

      {nodes.length === 0 ? (
        <div className="wg-empty">Узлы пока не добавлены.</div>
      ) : (
        <div className="wg-grid-3">
          {nodes.map((node) => (
            <NodeMetricCard key={node.node_id} node={node} />
          ))}
        </div>
      )}
    </section>
  );
}

interface MetricsChartsSectionProps {
  nodes: NodeSummaryMetric[];
  selectedNodeId: number | null;
  range: TimeseriesRange;
  timeseries: MetricsTimeseriesDTO | null;
  onSelectNode: (nodeId: number) => void;
  onSelectRange: (range: TimeseriesRange) => void;
}

export function MetricsChartsSection({
  nodes,
  selectedNodeId,
  range,
  timeseries,
  onSelectNode,
  onSelectRange
}: MetricsChartsSectionProps) {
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
                onSelectNode(nextId);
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
                onClick={() => onSelectRange(r)}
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
          series={[{ id: "cpu", label: "CPU", color: "var(--info)", values: cpuValues }]}
        />
        <TimeSeriesChart
          title="RAM %"
          timestamps={timestamps}
          range={range}
          fixedMax={100}
          yFormatter={formatPercent}
          series={[{ id: "ram", label: "RAM", color: "var(--purple)", values: ramValues }]}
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
          series={[{ id: "disk", label: "Disk", color: "var(--danger)", values: diskValues }]}
        />
      </div>
    </section>
  );
}

interface AlertEventsCardProps {
  events: AlertEventDTO[];
  eventStateFilter: string;
  onFilterChange: (value: string) => void;
}

export function AlertEventsCard({
  events,
  eventStateFilter,
  onFilterChange
}: AlertEventsCardProps) {
  const visibleEvents =
    eventStateFilter === "all" ? events : events.filter((ev) => ev.state === eventStateFilter);

  return (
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
          onChange={(e) => onFilterChange(e.target.value)}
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
  );
}

interface AlertRulesCardProps {
  rules: AlertRuleDTO[];
  onCreate: () => void;
  onEdit: (rule: AlertRuleDTO) => void;
  onQuickMute: (rule: AlertRuleDTO, hours: number) => void;
  onToggleEnabled: (rule: AlertRuleDTO) => void;
  onDelete: (rule: AlertRuleDTO) => void;
}

export function AlertRulesCard({
  rules,
  onCreate,
  onEdit,
  onQuickMute,
  onToggleEnabled,
  onDelete
}: AlertRulesCardProps) {
  return (
    <div className="wg-card">
      <div className="wg-card-header">
        <div>
          <h2 className="wg-card-title">Правила алертов</h2>
          <p className="wg-card-subtitle">Пороги, окна удержания и приглушение (mute)</p>
        </div>
        <button type="button" className="wg-btn wg-btn-primary wg-btn-sm" onClick={onCreate}>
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
                        className={`wg-badge ${rule.enabled ? "wg-badge-ok" : "wg-badge-warn"}`}
                      >
                        {rule.enabled ? "Вкл" : "Выкл"}
                      </span>
                    </td>
                    <td>
                      <div className="wg-btn-group">
                        <button
                          type="button"
                          className="wg-btn wg-btn-sm"
                          onClick={() => onEdit(rule)}
                        >
                          Изм.
                        </button>
                        <button
                          type="button"
                          className="wg-btn wg-btn-sm"
                          onClick={() => onQuickMute(rule, muted ? 0 : 1)}
                        >
                          {muted ? "Unmute" : "Mute 1ч"}
                        </button>
                        <button
                          type="button"
                          className="wg-btn wg-btn-sm"
                          onClick={() => onToggleEnabled(rule)}
                        >
                          {rule.enabled ? "Выкл" : "Вкл"}
                        </button>
                        <button
                          type="button"
                          className="wg-btn wg-btn-danger wg-btn-sm"
                          onClick={() => onDelete(rule)}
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
  );
}

interface AlertRuleModalProps {
  open: boolean;
  ruleForm: RuleFormState;
  saving: boolean;
  onChange: (next: RuleFormState) => void;
  onClose: () => void;
  onSubmit: (event: FormEvent) => void;
}

export function AlertRuleModal({
  open,
  ruleForm,
  saving,
  onChange,
  onClose,
  onSubmit
}: AlertRuleModalProps) {
  return (
    <Modal
      open={open}
      title={ruleForm.id === null ? "Новое правило алерта" : "Редактировать правило"}
      onClose={onClose}
    >
      <form className="wg-form" onSubmit={onSubmit}>
        <div className="wg-field">
          <label htmlFor="wg-rule-name">Название</label>
          <input
            id="wg-rule-name"
            className="wg-input"
            required
            value={ruleForm.name}
            onChange={(e) => onChange({ ...ruleForm, name: e.target.value })}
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
                onChange({ ...ruleForm, metric: e.target.value as AlertMetric })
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
                onChange({ ...ruleForm, operator: e.target.value as AlertOperator })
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
              onChange={(e) => onChange({ ...ruleForm, threshold: e.target.value })}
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
              onChange={(e) => onChange({ ...ruleForm, duration_sec: e.target.value })}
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
                onChange({ ...ruleForm, severity: e.target.value as AlertSeverity })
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
          Правило активно
        </label>
        <div className="wg-modal-footer">
          <button type="button" className="wg-btn" onClick={onClose}>
            Отмена
          </button>
          <button type="submit" className="wg-btn wg-btn-primary" disabled={saving}>
            {saving ? "Сохранение…" : "Сохранить"}
          </button>
        </div>
      </form>
    </Modal>
  );
}
