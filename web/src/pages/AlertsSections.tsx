import type { FormEvent } from "react";
import type {
  AlertEventDTO,
  AlertMetric,
  AlertMuteDTO,
  AlertOperator,
  AlertRuleDTO,
  AlertSeverity,
  SecurityWebhookStatusDTO
} from "../api/types";
import { AlertIcon, CopyIcon, PlusIcon, RefreshIcon, ShieldIcon } from "../components/Icons";
import { Modal } from "../components/Modal";
import { Select } from "../components/Select";
import { useI18n } from "../i18n";
import { formatDateTime } from "../utils/format";
import {
  buildSecurityWebhookCurlSnippet,
  extractEventMetaChips,
  findActiveRuleMutes,
  findMatchingMutesForEvent,
  formatAlertSeverity,
  formatAlertSource,
  formatAlertState,
  formatMuteSchedule,
  formatMuteScope,
  isAlertEventMuted,
  isMuteActive,
  isRuleMuted,
  METRIC_OPTIONS,
  MUTE_PRESETS,
  OPERATOR_OPTIONS,
  SEVERITY_OPTIONS,
  type MuteFormState,
  type RuleFormState
} from "./alertsHelpers";

function eventPillClass(ev: Pick<AlertEventDTO, "state" | "severity">): string {
  if (ev.state !== "firing") {
    return "wg-ops-pill wg-ops-pill-healthy";
  }
  return ev.severity === "critical"
    ? "wg-ops-pill wg-ops-pill-danger"
    : "wg-ops-pill wg-ops-pill-warn";
}

function severityPillClass(severity: AlertSeverity): string {
  if (severity === "critical") {
    return "wg-ops-pill wg-ops-pill-danger";
  }
  if (severity === "warning") {
    return "wg-ops-pill wg-ops-pill-warn";
  }
  return "wg-ops-pill wg-ops-pill-info";
}

export function ActiveIncidentsCard({
  incidents,
  rules,
  mutes,
  onMuteRule,
  onMuteNode,
  onUnmuteEvent
}: {
  incidents: AlertEventDTO[];
  rules: AlertRuleDTO[];
  mutes: AlertMuteDTO[];
  onMuteRule: (ev: AlertEventDTO) => void;
  onMuteNode: (ev: AlertEventDTO) => void;
  onUnmuteEvent: (ev: AlertEventDTO, matchingMutes: AlertMuteDTO[]) => void;
}) {
  const { t } = useI18n();
  const ruleById = new Map<number, AlertRuleDTO>(rules.map((r) => [r.id, r]));

  return (
    <section className="wg-card wg-ops-card" aria-label={t("alerts.activeIncidentsTitle")}>
      <div className="wg-ops-card-header">
        <div className="wg-ops-card-head-main">
          <div className="wg-ops-card-title-row">
            <h2 className="wg-card-title wg-title-with-icon">
              <AlertIcon size={16} />
              {t("alerts.activeIncidentsTitle")}
            </h2>
            <span
              className={`wg-ops-pill ${
                incidents.length > 0 ? "wg-ops-pill-danger" : "wg-ops-pill-healthy"
              }`}
            >
              <span className="wg-ops-pill-dot" aria-hidden="true" />
              {incidents.length}
            </span>
          </div>
          <p className="wg-card-subtitle">{t("alerts.activeIncidentsSubtitle")}</p>
        </div>
      </div>

      {incidents.length === 0 ? (
        <div className="wg-empty">{t("alerts.noActiveIncidents")}</div>
      ) : (
        <div className="wg-table-wrap">
          <table className="wg-table">
            <thead>
              <tr>
                <th>{t("alerts.colRule")}</th>
                <th>{t("alerts.colNode")}</th>
                <th>{t("alerts.colStatus")}</th>
                <th>{t("alerts.colValue")}</th>
                <th>{t("alerts.colTime")}</th>
                <th className="wg-col-actions-head">{t("common.actions")}</th>
              </tr>
            </thead>
            <tbody>
              {incidents.map((ev) => {
                const rule = ev.rule_id !== null ? ruleById.get(ev.rule_id) : undefined;
                const matchingMutes = findMatchingMutesForEvent(ev, mutes);
                const muted = isAlertEventMuted(ev, rule, mutes);
                return (
                  <tr key={ev.id}>
                    <td>
                      <div className="wg-kv">
                        <strong>{ev.rule_name}</strong>
                        {muted ? (
                          <span className="wg-ops-pill wg-ops-pill-info">
                            {t("alerts.mutedBadge")}
                          </span>
                        ) : null}
                      </div>
                      <div className="wg-small wg-muted">{ev.message}</div>
                    </td>
                    <td className="wg-mono wg-small">
                      {ev.node_name || t("alerts.clusterTarget")}
                    </td>
                    <td>
                      <span className={eventPillClass(ev)}>
                        <span className="wg-ops-pill-dot" aria-hidden="true" />
                        {formatAlertState(ev.state, t)} · {formatAlertSeverity(ev.severity, t)}
                      </span>
                    </td>
                    <td className="wg-mono wg-tabular">{ev.value}</td>
                    <td className="wg-small wg-muted wg-mono wg-tabular">
                      {formatDateTime(ev.fired_at)}
                    </td>
                    <td className="wg-col-actions">
                      <div className="wg-row-actions">
                        {muted ? (
                          <button
                            type="button"
                            className="wg-btn wg-btn-sm"
                            onClick={() => onUnmuteEvent(ev, matchingMutes)}
                          >
                            {t("alerts.unmute")}
                          </button>
                        ) : null}
                        {ev.rule_id !== null ? (
                          <button
                            type="button"
                            className="wg-btn wg-btn-sm"
                            onClick={() => onMuteRule(ev)}
                          >
                            {t("alerts.muteRule")}
                          </button>
                        ) : null}
                        {ev.node_id !== null ? (
                          <button
                            type="button"
                            className="wg-btn wg-btn-sm"
                            onClick={() => onMuteNode(ev)}
                          >
                            {t("alerts.muteNode")}
                          </button>
                        ) : null}
                      </div>
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      )}
    </section>
  );
}

export function ActiveMutesCard({
  mutes,
  onUnmute
}: {
  mutes: AlertMuteDTO[];
  onUnmute: (mute: AlertMuteDTO) => void;
}) {
  const { t } = useI18n();
  const activeMutes = mutes.filter((m) => isMuteActive(m));

  return (
    <section className="wg-card wg-ops-card" aria-label={t("alerts.activeMutesTitle")}>
      <div className="wg-ops-card-header">
        <div className="wg-ops-card-head-main">
          <div className="wg-ops-card-title-row">
            <h2 className="wg-card-title">{t("alerts.activeMutesTitle")}</h2>
            <span className="wg-ops-count-pill">{activeMutes.length}</span>
          </div>
          <p className="wg-card-subtitle">{t("alerts.activeMutesSubtitle")}</p>
        </div>
      </div>

      {activeMutes.length === 0 ? (
        <div className="wg-empty">{t("alerts.noActiveMutes")}</div>
      ) : (
        <div className="wg-table-wrap">
          <table className="wg-table">
            <thead>
              <tr>
                <th>{t("alerts.colScope")}</th>
                <th>{t("alerts.colUntil")}</th>
                <th className="wg-col-actions-head">{t("common.actions")}</th>
              </tr>
            </thead>
            <tbody>
              {activeMutes.map((mute) => (
                <tr key={mute.id}>
                  <td>
                    <div>
                      <strong>{formatMuteScope(mute, t)}</strong>
                    </div>
                    <div className="wg-small wg-muted">
                      {mute.reason || "—"}
                      {mute.created_by ? (
                        <>
                          {" · "}
                          <span className="wg-mono">{mute.created_by}</span>
                        </>
                      ) : null}
                    </div>
                  </td>
                  <td>
                    {mute.mode === "until_resolved" ? (
                      <span className="wg-ops-pill wg-ops-pill-info">
                        {t("alerts.untilResolved")}
                      </span>
                    ) : (
                      <span className="wg-small wg-muted wg-mono wg-tabular">
                        {formatMuteSchedule(mute, t)}
                      </span>
                    )}
                  </td>
                  <td className="wg-col-actions">
                    <div className="wg-row-actions">
                      <button
                        type="button"
                        className="wg-btn wg-btn-sm"
                        onClick={() => onUnmute(mute)}
                      >
                        {t("alerts.unmute")}
                      </button>
                    </div>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </section>
  );
}

function AlertRuleRow({
  rule,
  mutes,
  toggling,
  onEdit,
  onMute,
  onUnmute,
  onToggleEnabled,
  onDelete
}: {
  rule: AlertRuleDTO;
  mutes: AlertMuteDTO[];
  toggling: boolean;
  onEdit: (rule: AlertRuleDTO) => void;
  onMute: (rule: AlertRuleDTO) => void;
  onUnmute: (rule: AlertRuleDTO, ruleMutes: AlertMuteDTO[]) => void;
  onToggleEnabled: (rule: AlertRuleDTO) => void;
  onDelete: (rule: AlertRuleDTO) => void;
}) {
  const { t } = useI18n();
  const ruleMutes = findActiveRuleMutes(rule.id, mutes);
  const muted = ruleMutes.length > 0 || isRuleMuted(rule);
  const firstTimedMute = ruleMutes.find((m) => m.muted_until);
  const muteTime = firstTimedMute?.muted_until ?? rule.muted_until;

  return (
    <tr>
      <td>
        <div className="wg-kv">
          <strong>{rule.name}</strong>
          {rule.is_builtin ? (
            <span className="wg-ops-pill wg-ops-pill-accent">{t("alerts.builtinBadge")}</span>
          ) : null}
          {muted ? (
            <span className="wg-ops-pill wg-ops-pill-warn">{t("alerts.mutedBadge")}</span>
          ) : null}
        </div>
        <div className="wg-kv" style={{ marginTop: 4 }}>
          <span className={severityPillClass(rule.severity)}>
            {formatAlertSeverity(rule.severity, t)}
          </span>
          <span className="wg-small wg-muted wg-mono">{rule.duration_sec}s</span>
          {ruleMutes.some((m) => m.mode === "until_resolved") ? (
            <span className="wg-small wg-muted">{t("alerts.untilResolved")}</span>
          ) : muted && muteTime ? (
            <span className="wg-small wg-muted wg-mono">
              {t("alerts.muteUntil", { time: formatDateTime(muteTime) })}
            </span>
          ) : null}
        </div>
      </td>
      <td className="wg-small">
        <code className="wg-ops-expr-code wg-mono">
          {t(`alerts.metrics.${rule.metric}`)} {rule.operator} {rule.threshold}
        </code>
      </td>
      <td>
        <div className="wg-switch-wrap">
          <button
            type="button"
            role="switch"
            aria-checked={rule.enabled}
            aria-label={t("alerts.toggleRuleAria", { name: rule.name })}
            className={`wg-switch ${rule.enabled ? "is-checked" : ""}`}
            disabled={toggling}
            onClick={() => onToggleEnabled(rule)}
          >
            <span className="wg-switch-thumb" aria-hidden="true" />
          </button>
          <span
            className={`wg-ops-pill ${rule.enabled ? "wg-ops-pill-healthy" : "wg-ops-pill-warn"}`}
          >
            <span className="wg-ops-pill-dot" aria-hidden="true" />
            {rule.enabled ? t("common.enabled") : t("common.disabled")}
          </span>
        </div>
      </td>
      <td className="wg-col-actions">
        <div className="wg-row-actions">
          {muted ? (
            <button
              type="button"
              className="wg-btn wg-btn-sm"
              onClick={() => onUnmute(rule, ruleMutes)}
            >
              {t("alerts.unmute")}
            </button>
          ) : (
            <button type="button" className="wg-btn wg-btn-sm" onClick={() => onMute(rule)}>
              {t("alerts.muteButton")}
            </button>
          )}
          <button type="button" className="wg-btn wg-btn-sm" onClick={() => onEdit(rule)}>
            {t("common.edit")}
          </button>
          <button
            type="button"
            className="wg-btn wg-btn-danger wg-btn-sm"
            disabled={rule.is_builtin}
            title={rule.is_builtin ? t("alerts.builtinDeleteDisabledTitle") : undefined}
            onClick={() => onDelete(rule)}
          >
            {t("common.delete")}
          </button>
        </div>
      </td>
    </tr>
  );
}

export function AlertRulesCard({
  rules,
  mutes,
  togglingRuleIds,
  onCreate,
  onEdit,
  onMute,
  onUnmute,
  onToggleEnabled,
  onDelete
}: {
  rules: AlertRuleDTO[];
  mutes: AlertMuteDTO[];
  togglingRuleIds: Set<number>;
  onCreate: () => void;
  onEdit: (rule: AlertRuleDTO) => void;
  onMute: (rule: AlertRuleDTO) => void;
  onUnmute: (rule: AlertRuleDTO, ruleMutes: AlertMuteDTO[]) => void;
  onToggleEnabled: (rule: AlertRuleDTO) => void;
  onDelete: (rule: AlertRuleDTO) => void;
}) {
  const { t } = useI18n();
  return (
    <section className="wg-card wg-ops-card" aria-label={t("alerts.alertRulesTitle")}>
      <div className="wg-ops-card-header">
        <div className="wg-ops-card-head-main">
          <div className="wg-ops-card-title-row">
            <h2 className="wg-card-title">{t("alerts.alertRulesTitle")}</h2>
            <span className="wg-ops-count-pill">{rules.length}</span>
          </div>
          <p className="wg-card-subtitle">{t("alerts.alertRulesSubtitle")}</p>
        </div>
        <button type="button" className="wg-btn wg-btn-primary wg-btn-sm" onClick={onCreate}>
          <PlusIcon size={14} />
          {t("alerts.addRule")}
        </button>
      </div>
      {rules.length === 0 ? (
        <div className="wg-empty">{t("alerts.noAlertRules")}</div>
      ) : (
        <div className="wg-table-wrap">
          <table className="wg-table">
            <thead>
              <tr>
                <th>{t("alerts.colRule")}</th>
                <th>{t("alerts.colCondition")}</th>
                <th>{t("alerts.colStatus")}</th>
                <th className="wg-col-actions-head">{t("common.actions")}</th>
              </tr>
            </thead>
            <tbody>
              {rules.map((rule) => (
                <AlertRuleRow
                  key={rule.id}
                  rule={rule}
                  mutes={mutes}
                  toggling={togglingRuleIds.has(rule.id)}
                  onEdit={onEdit}
                  onMute={onMute}
                  onUnmute={onUnmute}
                  onToggleEnabled={onToggleEnabled}
                  onDelete={onDelete}
                />
              ))}
            </tbody>
          </table>
        </div>
      )}
    </section>
  );
}

export function AlertHistoryCard({
  events,
  stateFilter,
  sourceFilter,
  loading,
  onStateFilterChange,
  onSourceFilterChange,
  onRefresh
}: {
  events: AlertEventDTO[];
  stateFilter: string;
  sourceFilter: string;
  loading: boolean;
  onStateFilterChange: (value: string) => void;
  onSourceFilterChange: (value: string) => void;
  onRefresh: () => void;
}) {
  const { t } = useI18n();
  const visibleEvents = events.filter((ev) => {
    const stateOk = stateFilter === "all" || ev.state === stateFilter;
    const sourceOk = sourceFilter === "all" || ev.source === sourceFilter;
    return stateOk && sourceOk;
  });

  return (
    <section className="wg-card wg-ops-card" aria-label={t("alerts.alertEventsTitle")}>
      <div className="wg-ops-card-header">
        <div className="wg-ops-card-head-main">
          <div className="wg-ops-card-title-row">
            <h2 className="wg-card-title">{t("alerts.alertEventsTitle")}</h2>
            <span className="wg-ops-count-pill">{visibleEvents.length}</span>
          </div>
          <p className="wg-card-subtitle">{t("alerts.alertEventsSubtitle")}</p>
        </div>
        <div className="wg-filters">
          <Select
            ariaLabel={t("alerts.alertStateFilter")}
            autoWidth
            value={stateFilter}
            options={[
              { value: "all", label: t("alerts.stateAll") },
              { value: "firing", label: t("alerts.stateFiring") },
              { value: "resolved", label: t("alerts.stateResolved") }
            ]}
            onChange={onStateFilterChange}
          />
          <Select
            ariaLabel={t("alerts.sourceFilterLabel")}
            autoWidth
            value={sourceFilter}
            options={[
              { value: "all", label: t("alerts.sourceAll") },
              { value: "rule", label: t("alerts.sourceRule") },
              { value: "webhook", label: t("alerts.sourceWebhook") }
            ]}
            onChange={onSourceFilterChange}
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

      {visibleEvents.length === 0 ? (
        <div className="wg-empty">{t("alerts.noAlertEvents")}</div>
      ) : (
        <div className="wg-table-wrap">
          <table className="wg-table">
            <thead>
              <tr>
                <th>{t("alerts.colRule")}</th>
                <th>{t("alerts.colSource")}</th>
                <th>{t("alerts.colNode")}</th>
                <th>{t("alerts.colStatus")}</th>
                <th>{t("alerts.colValue")}</th>
                <th>{t("alerts.colTime")}</th>
              </tr>
            </thead>
            <tbody>
              {visibleEvents.map((ev) => {
                const chips = extractEventMetaChips(ev.meta);
                return (
                  <tr key={ev.id}>
                    <td>
                      <strong>{ev.rule_name}</strong>
                      <div className="wg-small wg-muted">{ev.message}</div>
                      {chips.length > 0 ? (
                        <div className="wg-alert-meta-chips">
                          {chips.map((chip) => (
                            <span key={chip.key} className="wg-alert-meta-chip wg-mono">
                              {chip.key}: {chip.value}
                            </span>
                          ))}
                        </div>
                      ) : null}
                    </td>
                    <td>
                      <span
                        className={`wg-ops-pill ${
                          ev.source === "webhook" ? "wg-ops-pill-purple" : ""
                        }`}
                      >
                        {formatAlertSource(ev.source, t)}
                      </span>
                    </td>
                    <td className="wg-mono wg-small">
                      {ev.node_name || t("alerts.clusterTarget")}
                    </td>
                    <td>
                      <span className={eventPillClass(ev)}>
                        <span className="wg-ops-pill-dot" aria-hidden="true" />
                        {formatAlertState(ev.state, t)} · {formatAlertSeverity(ev.severity, t)}
                      </span>
                    </td>
                    <td className="wg-mono wg-tabular">{ev.value}</td>
                    <td className="wg-small wg-muted wg-mono wg-tabular">
                      {formatDateTime(ev.fired_at)}
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      )}
    </section>
  );
}

export function SecurityWebhookStatusCard({
  status,
  onCopySnippet
}: {
  status: SecurityWebhookStatusDTO | null;
  onCopySnippet: (snippet: string) => void;
}) {
  const { t, lang } = useI18n();
  const origin = typeof window !== "undefined" ? window.location.origin : "";
  const snippet = buildSecurityWebhookCurlSnippet(status, origin);
  const enabled = status?.enabled ?? false;
  const copyCurlLabel = lang === "ru" ? "Копировать cURL" : "Copy cURL";

  return (
    <section className="wg-card wg-ops-card" aria-label={t("alerts.webhookTitle")}>
      <div className="wg-ops-card-header">
        <div className="wg-ops-card-head-main">
          <div className="wg-ops-card-title-row">
            <h2 className="wg-card-title wg-title-with-icon">
              <ShieldIcon size={16} />
              {t("alerts.webhookTitle")}
            </h2>
          </div>
          <p className="wg-card-subtitle">{t("alerts.webhookSubtitle")}</p>
        </div>
        <span
          className={`wg-ops-pill ${enabled ? "wg-ops-pill-healthy" : "wg-ops-pill-warn"}`}
        >
          <span className="wg-ops-pill-dot" aria-hidden="true" />
          {enabled ? t("alerts.webhookEnabled") : t("alerts.webhookDisabled")}
        </span>
      </div>

      <div className="wg-ops-webhook-summary">
        <div className="wg-ops-webhook-meta-grid">
          <div className="wg-ops-webhook-meta-item">
            <span className="wg-ops-webhook-label">{t("alerts.webhookEndpoint")}</span>
            <code className="wg-mono">
              {status?.endpoint_path || "/api/v1/alerts/webhook/security"}
            </code>
          </div>
          {status ? (
            <div className="wg-ops-webhook-meta-item">
              <span className="wg-ops-webhook-label">{t("alerts.webhookRateLimit")}</span>
              <strong className="wg-small wg-mono">
                {t("alerts.webhookRateLimitValue", { count: status.rate_limit_per_min })}
              </strong>
            </div>
          ) : null}
        </div>
        <div className="wg-ops-webhook-copy-row">
          <p className="wg-ops-webhook-copy-text">{t("alerts.webhookPamHint")}</p>
          <button
            type="button"
            className="wg-btn wg-btn-sm"
            onClick={() => onCopySnippet(snippet)}
          >
            <CopyIcon size={14} />
            {copyCurlLabel}
          </button>
        </div>
      </div>

      <details className="wg-details">
        <summary className="wg-details-summary">{t("alerts.webhookSummary")}</summary>
        <div className="wg-details-body">
          {!enabled ? (
            <div className="wg-banner wg-banner-warn wg-small">
              {t("alerts.webhookDisabledHint")}
            </div>
          ) : null}
          <div className="wg-kv wg-small">
            <span>
              {t("alerts.webhookAuthHeader")}:{" "}
              <code>{status?.auth_header || "Authorization: Bearer <token>"}</code>
            </span>
            {status ? (
              <span>
                {t("alerts.webhookMaxBody")}:{" "}
                <strong className="wg-mono">
                  {t("alerts.webhookMaxBodyValue", { bytes: status.max_body_bytes })}
                </strong>
              </span>
            ) : null}
          </div>
          <pre className="wg-webhook-code">
            <code>{snippet}</code>
          </pre>
          <div>
            <button
              type="button"
              className="wg-btn wg-btn-sm"
              onClick={() => onCopySnippet(snippet)}
            >
              <CopyIcon size={14} />
              {t("alerts.webhookCopySnippet")}
            </button>
          </div>
        </div>
      </details>
    </section>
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
        <label htmlFor="wg-rule-name">{t("alerts.ruleName")}</label>
        <input
          id="wg-rule-name"
          className="wg-input"
          required
          maxLength={128}
          value={ruleForm.name}
          onChange={(e) => onChange({ ...ruleForm, name: e.target.value })}
          placeholder={t("alerts.ruleNamePlaceholder")}
        />
      </div>
      <div className="wg-form-row">
        <div className="wg-field">
          <label htmlFor="wg-rule-metric">{t("alerts.ruleMetric")}</label>
          <Select
            id="wg-rule-metric"
            value={ruleForm.metric}
            options={METRIC_OPTIONS.map((opt) => ({
              value: opt.value,
              label: t(`alerts.metrics.${opt.value}`)
            }))}
            onChange={(val) => onChange({ ...ruleForm, metric: val as AlertMetric })}
          />
        </div>
        <div className="wg-field">
          <label htmlFor="wg-rule-op">{t("alerts.ruleOperator")}</label>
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
          <label htmlFor="wg-rule-threshold">{t("alerts.ruleThreshold")}</label>
          <input
            id="wg-rule-threshold"
            className="wg-input wg-mono"
            type="number"
            step="any"
            required
            value={ruleForm.threshold}
            onChange={(e) => onChange({ ...ruleForm, threshold: e.target.value })}
          />
        </div>
        <div className="wg-field">
          <label htmlFor="wg-rule-duration">{t("alerts.ruleDuration")}</label>
          <input
            id="wg-rule-duration"
            className="wg-input wg-mono"
            type="number"
            min={0}
            step={1}
            required
            value={ruleForm.duration_sec}
            onChange={(e) => onChange({ ...ruleForm, duration_sec: e.target.value })}
          />
        </div>
      </div>
      <div className="wg-form-row">
        <div className="wg-field">
          <label htmlFor="wg-rule-severity">{t("alerts.ruleSeverity")}</label>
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
          <label htmlFor="wg-rule-muted">{t("alerts.ruleMutedUntil")}</label>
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
        {t("alerts.ruleEnabled")}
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
      title={ruleForm.id === null ? t("alerts.ruleModalCreate") : t("alerts.ruleModalEdit")}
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

export function AlertMuteModal({
  open,
  muteForm,
  saving,
  modalError = null,
  onChange,
  onClose,
  onSubmit
}: {
  open: boolean;
  muteForm: MuteFormState;
  saving: boolean;
  modalError?: string | null;
  onChange: (next: MuteFormState) => void;
  onClose: () => void;
  onSubmit: (event: FormEvent) => void;
}) {
  const { t } = useI18n();
  return (
    <Modal open={open} title={t("alerts.muteModalTitle")} onClose={onClose}>
      <form className="wg-form" onSubmit={onSubmit}>
        {modalError ? (
          <div className="wg-banner wg-banner-error" role="alert">
            <span>{modalError}</span>
          </div>
        ) : null}
        <div className="wg-small wg-muted">
          {t("alerts.muteModalTarget", {
            target: muteForm.targetLabel || t("alerts.clusterTarget")
          })}
        </div>

        <div className="wg-field">
          <span>{t("alerts.mutePresetLabel")}</span>
          <div
            className="wg-segmented wg-segmented-wrap"
            role="group"
            aria-label={t("alerts.mutePresetLabel")}
          >
            {MUTE_PRESETS.map((preset) => (
              <button
                key={preset}
                type="button"
                aria-pressed={muteForm.preset === preset}
                className={muteForm.preset === preset ? "is-active" : ""}
                onClick={() => onChange({ ...muteForm, preset })}
              >
                {t(`alerts.mutePresets.${preset}`)}
              </button>
            ))}
          </div>
        </div>

        {muteForm.preset === "custom" ? (
          <>
            <div className="wg-field">
              <span>{t("alerts.muteCustomModeLabel")}</span>
              <div
                className="wg-segmented wg-segmented-wrap"
                role="group"
                aria-label={t("alerts.muteCustomModeLabel")}
              >
                <button
                  type="button"
                  aria-pressed={muteForm.customMode === "duration"}
                  className={muteForm.customMode === "duration" ? "is-active" : ""}
                  onClick={() => onChange({ ...muteForm, customMode: "duration" })}
                >
                  {t("alerts.muteCustomModeDuration")}
                </button>
                <button
                  type="button"
                  aria-pressed={muteForm.customMode === "until"}
                  className={muteForm.customMode === "until" ? "is-active" : ""}
                  onClick={() => onChange({ ...muteForm, customMode: "until" })}
                >
                  {t("alerts.muteCustomModeUntil")}
                </button>
              </div>
            </div>

            {muteForm.customMode === "duration" ? (
              <div className="wg-field">
                <label htmlFor="wg-mute-duration">{t("alerts.muteDurationMinutes")}</label>
                <input
                  id="wg-mute-duration"
                  className="wg-input wg-mono"
                  type="number"
                  min={1}
                  max={43200}
                  step={1}
                  required
                  value={muteForm.durationMinutes}
                  onChange={(e) => onChange({ ...muteForm, durationMinutes: e.target.value })}
                />
              </div>
            ) : (
              <div className="wg-field">
                <label htmlFor="wg-mute-until">{t("alerts.muteUntilUtc")}</label>
                <input
                  id="wg-mute-until"
                  className="wg-input"
                  type="datetime-local"
                  required
                  value={muteForm.until}
                  onChange={(e) => onChange({ ...muteForm, until: e.target.value })}
                />
              </div>
            )}
          </>
        ) : null}

        <div className="wg-field">
          <label htmlFor="wg-mute-reason">{t("alerts.muteReason")}</label>
          <input
            id="wg-mute-reason"
            className="wg-input"
            maxLength={256}
            value={muteForm.reason}
            onChange={(e) => onChange({ ...muteForm, reason: e.target.value })}
            placeholder={t("alerts.muteReasonPlaceholder")}
          />
        </div>

        <div className="wg-modal-footer">
          <button type="button" className="wg-btn" onClick={onClose}>
            {t("common.cancel")}
          </button>
          <button type="submit" className="wg-btn wg-btn-primary" disabled={saving}>
            {saving ? t("common.saving") : t("alerts.muteButton")}
          </button>
        </div>
      </form>
    </Modal>
  );
}
