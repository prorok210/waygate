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
import { TimeSeriesChart } from "../components/TimeSeriesChart";
import { useI18n } from "../i18n";
import { formatBps, formatDateTime, formatPercent } from "../utils/format";
import {
  isRuleMuted,
  METRIC_OPTIONS,
  OPERATOR_OPTIONS,
  RANGES,
  SEVERITY_OPTIONS,
  type RuleFormState
} from "./dashboardHelpers";

interface MonitoringChartsSectionProps {
  nodes: NodeSummaryMetric[];
  selectedNodeId: number | null;
  range: TimeseriesRange;
  timeseries: MetricsTimeseriesDTO | null;
  loading: boolean;
  onRefresh: () => void;
  onSelectNode: (nodeId: number) => void;
  onSelectRange: (range: TimeseriesRange) => void;
}

export function MonitoringChartsSection({
  nodes,
  selectedNodeId,
  range,
  timeseries,
  loading,
  onRefresh,
  onSelectNode,
  onSelectRange
}: MonitoringChartsSectionProps) {
  const { t } = useI18n();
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
    <section className="wg-card" aria-label={t("monitoring.chartsTitle")}>
      <div className="wg-card-header">
        <div>
          <h2 className="wg-card-title">{t("monitoring.chartsTitle")}</h2>
          <p className="wg-card-subtitle">{t("monitoring.chartsSubtitle")}</p>
        </div>
        <div className="wg-filters">
          <select
            aria-label={t("monitoring.selectNode")}
            className="wg-select"
            value={selectedNodeId ?? ""}
            onChange={(e) => {
              const nextId = Number(e.target.value);
              if (Number.isFinite(nextId) && nextId > 0) {
                onSelectNode(nextId);
              }
            }}
          >
            {nodes.length === 0 ? (
              <option value="">{t("monitoring.noNodesOption")}</option>
            ) : null}
            {nodes.map((n) => (
              <option key={n.node_id} value={n.node_id}>
                {n.name} ({n.role})
              </option>
            ))}
          </select>
          <div className="wg-segmented" role="group" aria-label={t("monitoring.rangeLabel")}>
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
          yFormatter={formatPercent}
          series={[
            { id: "cpu", label: t("dashboard.cpu"), color: "var(--info)", values: cpuValues }
          ]}
        />
        <TimeSeriesChart
          title={t("monitoring.chartRam")}
          timestamps={timestamps}
          range={range}
          fixedMax={100}
          yFormatter={formatPercent}
          series={[
            { id: "ram", label: t("dashboard.ram"), color: "var(--purple)", values: ramValues }
          ]}
        />
        <TimeSeriesChart
          title={t("monitoring.chartNet")}
          timestamps={timestamps}
          range={range}
          yFormatter={formatBps}
          series={[
            { id: "rx", label: "Rx", color: "var(--accent)", values: rxValues },
            { id: "tx", label: "Tx", color: "var(--warn)", values: txValues }
          ]}
        />
        <TimeSeriesChart
          title={t("monitoring.chartDisk")}
          timestamps={timestamps}
          range={range}
          fixedMax={100}
          yFormatter={formatPercent}
          series={[
            {
              id: "disk",
              label: t("monitoring.chartDisk"),
              color: "var(--danger)",
              values: diskValues
            }
          ]}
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
        <select
          aria-label={t("monitoring.alertStateFilter")}
          className="wg-select wg-select-auto"
          value={eventStateFilter}
          onChange={(e) => onFilterChange(e.target.value)}
        >
          <option value="all">{t("monitoring.stateAll")}</option>
          <option value="firing">{t("monitoring.stateFiring")}</option>
          <option value="resolved">{t("monitoring.stateResolved")}</option>
        </select>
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
                      {ev.state === "firing"
                        ? t("monitoring.stateFiring")
                        : t("monitoring.stateResolved")}{" "}
                      · {ev.severity}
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
                        {rule.severity} · {rule.duration_sec}s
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
          <select
            id="wg-rule-metric"
            className="wg-select"
            value={ruleForm.metric}
            onChange={(e) => onChange({ ...ruleForm, metric: e.target.value as AlertMetric })}
          >
            {METRIC_OPTIONS.map((opt) => (
              <option key={opt.value} value={opt.value}>
                {t(`monitoring.metrics.${opt.value}`)}
              </option>
            ))}
          </select>
        </div>
        <div className="wg-field">
          <label htmlFor="wg-rule-op">{t("monitoring.ruleOperator")}</label>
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
                {sev === "info"
                  ? t("monitoring.severityInfo")
                  : sev === "warning"
                    ? t("monitoring.severityWarning")
                    : t("monitoring.severityCritical")}
              </option>
            ))}
          </select>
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
  onChange,
  onClose,
  onSubmit
}: {
  open: boolean;
  ruleForm: RuleFormState;
  saving: boolean;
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
