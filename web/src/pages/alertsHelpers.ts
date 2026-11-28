import type {
  AlertEventDTO,
  AlertEventSource,
  AlertMetric,
  AlertMuteDTO,
  AlertMutePreset,
  AlertOperator,
  AlertRuleDTO,
  AlertRuleInput,
  AlertSeverity,
  CreateAlertMuteRequest,
  SecurityWebhookStatusDTO
} from "../api/types";
import type { TranslateFn } from "../i18n";
import type { ToastVariant } from "../components/toastHelpers";
import { formatDateTime, fromDatetimeLocalValue, toDatetimeLocalValue } from "../utils/format";

export function formatAlertState(state: AlertEventDTO["state"], t: TranslateFn): string {
  switch (state) {
    case "firing":
      return t("alerts.state_firing");
    case "resolved":
      return t("alerts.state_resolved");
    default:
      return state;
  }
}

export function formatAlertSeverity(severity: AlertSeverity, t: TranslateFn): string {
  switch (severity) {
    case "info":
      return t("alerts.severity_info");
    case "warning":
      return t("alerts.severity_warning");
    case "critical":
      return t("alerts.severity_critical");
    default:
      return severity;
  }
}

export function formatAlertSource(source: AlertEventSource, t: TranslateFn): string {
  switch (source) {
    case "rule":
      return t("alerts.source_rule");
    case "webhook":
      return t("alerts.source_webhook");
    default:
      return source;
  }
}

export const ALERT_METRIC_LABELS: Record<AlertMetric, string> = {
  cpu_pct: "CPU %",
  mem_used_pct: "Memory %",
  disk_used_pct: "Disk %",
  net_rx_bps: "Network Rx (B/s)",
  net_tx_bps: "Network Tx (B/s)",
  load1: "Load 1m",
  node_down: "Node Unreachable",
  xray_down: "Proxy Engine Down",
  transit_down: "Chain Transit Down",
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
export const MUTE_PRESETS: AlertMutePreset[] = [
  "15m",
  "1h",
  "8h",
  "24h",
  "until_resolved",
  "custom"
];

export const MAX_ALERT_RULE_NAME_LEN = 128;
export const MAX_ALERT_MUTE_DURATION_MINUTES = 43_200;
export const MAX_ALERT_MUTE_DURATION_SEC = 2_592_000;
export const MAX_ALERT_MUTE_REASON_LEN = 256;

function hasControlChars(value: string): boolean {
  for (let i = 0; i < value.length; i += 1) {
    const code = value.charCodeAt(i);
    if (code <= 0x1f || (code >= 0x7f && code <= 0x9f)) {
      return true;
    }
  }
  return false;
}

function runeCount(value: string): number {
  return Array.from(value).length;
}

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
  initialMutedUntil?: string | null;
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
    muted_until: "",
    initialMutedUntil: null
  };
}

export function ruleToFormState(
  rule: AlertRuleDTO,
  nowMs: number = Date.now()
): RuleFormState {
  const activeLegacyMute = isRuleMuted(rule, nowMs);
  return {
    id: rule.id,
    name: rule.name,
    metric: rule.metric,
    operator: rule.operator,
    threshold: String(rule.threshold),
    duration_sec: String(rule.duration_sec),
    severity: rule.severity,
    enabled: rule.enabled,
    muted_until: activeLegacyMute ? toDatetimeLocalValue(rule.muted_until) : "",
    initialMutedUntil: activeLegacyMute ? rule.muted_until : null
  };
}

function resolveRuleMutedUntilPatch(
  ruleForm: RuleFormState,
  nowMs: number
): { ok: true; field: { muted_until?: string | null } } | { ok: false } {
  const rawMutedUntil = ruleForm.muted_until.trim();
  if (rawMutedUntil === "") {
    const hadLegacyMute =
      ruleForm.id !== null &&
      ruleForm.initialMutedUntil !== undefined &&
      ruleForm.initialMutedUntil !== null &&
      ruleForm.initialMutedUntil !== "";
    return { ok: true, field: hadLegacyMute ? { muted_until: null } : {} };
  }
  const parsedIso = fromDatetimeLocalValue(rawMutedUntil);
  if (!parsedIso) {
    return { ok: false };
  }
  const targetMs = Date.parse(parsedIso);
  if (!Number.isFinite(targetMs)) {
    return { ok: false };
  }
  const unchangedExisting =
    ruleForm.id !== null &&
    Boolean(ruleForm.initialMutedUntil) &&
    toDatetimeLocalValue(ruleForm.initialMutedUntil) === rawMutedUntil;
  if (!unchangedExisting && targetMs <= nowMs) {
    return { ok: false };
  }
  return { ok: true, field: { muted_until: parsedIso } };
}

export function buildAlertRulePayload(
  ruleForm: RuleFormState,
  nowMs: number = Date.now()
): AlertRuleInput | null {
  if (hasControlChars(ruleForm.name)) {
    return null;
  }
  const name = ruleForm.name.trim();
  if (!name || runeCount(name) > MAX_ALERT_RULE_NAME_LEN) {
    return null;
  }
  const rawThreshold = ruleForm.threshold.trim();
  const threshold = rawThreshold === "" ? Number.NaN : Number(rawThreshold);
  if (!Number.isFinite(threshold)) {
    return null;
  }
  const rawDuration = ruleForm.duration_sec.trim();
  const durationSec = rawDuration === "" ? Number.NaN : Number(rawDuration);
  if (!Number.isFinite(durationSec) || !Number.isInteger(durationSec) || durationSec < 0) {
    return null;
  }
  const mutedUntilRes = resolveRuleMutedUntilPatch(ruleForm, nowMs);
  if (!mutedUntilRes.ok) {
    return null;
  }
  return {
    name,
    metric: ruleForm.metric,
    operator: ruleForm.operator,
    threshold,
    duration_sec: durationSec,
    severity: ruleForm.severity,
    enabled: ruleForm.enabled,
    ...mutedUntilRes.field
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

export type MuteCustomMode = "duration" | "until";

export interface MuteFormState {
  rule_id: number | null;
  node_id: number | null;
  targetLabel: string;
  preset: AlertMutePreset;
  customMode: MuteCustomMode;
  durationMinutes: string;
  until: string;
  reason: string;
}

export function emptyMuteForm(opts?: {
  rule_id?: number | null;
  node_id?: number | null;
  targetLabel?: string;
}): MuteFormState {
  return {
    rule_id: opts?.rule_id ?? null,
    node_id: opts?.node_id ?? null,
    targetLabel: opts?.targetLabel ?? "",
    preset: "1h",
    customMode: "duration",
    durationMinutes: "120",
    until: "",
    reason: ""
  };
}

function isPositiveTargetId(id: number | null): boolean {
  return id === null || (Number.isInteger(id) && id > 0);
}

function buildCustomMuteSchedule(
  form: MuteFormState,
  nowMs: number
): Pick<CreateAlertMuteRequest, "duration_sec" | "until"> | null {
  if (form.customMode === "duration") {
    const rawMins = form.durationMinutes.trim();
    const mins = rawMins === "" ? Number.NaN : Number(rawMins);
    if (!Number.isFinite(mins) || mins <= 0) {
      return null;
    }
    const durationSec = Math.round(mins * 60);
    if (
      !Number.isFinite(durationSec) ||
      durationSec < 1 ||
      durationSec > MAX_ALERT_MUTE_DURATION_SEC
    ) {
      return null;
    }
    return { duration_sec: durationSec };
  }
  const iso = fromDatetimeLocalValue(form.until);
  if (!iso) {
    return null;
  }
  const targetMs = Date.parse(iso);
  if (
    !Number.isFinite(targetMs) ||
    targetMs <= nowMs ||
    targetMs > nowMs + MAX_ALERT_MUTE_DURATION_SEC * 1000
  ) {
    return null;
  }
  return { until: iso };
}

export function buildCreateAlertMutePayload(
  form: MuteFormState,
  nowMs: number = Date.now()
): CreateAlertMuteRequest | null {
  if (form.rule_id === null && form.node_id === null) {
    return null;
  }
  if (!isPositiveTargetId(form.rule_id) || !isPositiveTargetId(form.node_id)) {
    return null;
  }
  if (hasControlChars(form.reason)) {
    return null;
  }
  const reason = form.reason.trim();
  if (runeCount(reason) > MAX_ALERT_MUTE_REASON_LEN) {
    return null;
  }
  const base: Pick<CreateAlertMuteRequest, "rule_id" | "node_id" | "reason"> = {
    rule_id: form.rule_id,
    node_id: form.node_id,
    ...(reason ? { reason } : {})
  };
  if (form.preset !== "custom") {
    return {
      ...base,
      preset: form.preset
    };
  }
  const customSchedule = buildCustomMuteSchedule(form, nowMs);
  if (!customSchedule) {
    return null;
  }
  return {
    ...base,
    preset: "custom",
    ...customSchedule
  };
}

export function isMuteActive(
  mute: Pick<AlertMuteDTO, "mode" | "muted_until">,
  nowMs: number = Date.now()
): boolean {
  if (mute.mode === "until_resolved") {
    return true;
  }
  if (!mute.muted_until) {
    return false;
  }
  const ts = Date.parse(mute.muted_until);
  return Number.isFinite(ts) && ts > nowMs;
}

function muteMatchesRuleAndNode(
  mute: AlertMuteDTO,
  ruleId: number | null,
  nodeId: number | null
): boolean {
  const ruleMatch = mute.rule_id === null || (ruleId !== null && mute.rule_id === ruleId);
  const nodeMatch = mute.node_id === null || (nodeId !== null && mute.node_id === nodeId);
  return ruleMatch && nodeMatch;
}

export function findMatchingMutesForEvent(
  ev: Pick<AlertEventDTO, "rule_id" | "node_id">,
  mutes: AlertMuteDTO[],
  nowMs: number = Date.now()
): AlertMuteDTO[] {
  return mutes.filter(
    (m) => isMuteActive(m, nowMs) && muteMatchesRuleAndNode(m, ev.rule_id, ev.node_id)
  );
}

export function findActiveRuleMutes(
  ruleId: number,
  mutes: AlertMuteDTO[],
  nowMs: number = Date.now()
): AlertMuteDTO[] {
  return mutes.filter(
    (m) => isMuteActive(m, nowMs) && m.rule_id === ruleId && m.node_id === null
  );
}

export function isAlertEventMuted(
  ev: Pick<AlertEventDTO, "rule_id" | "node_id">,
  rule: Pick<AlertRuleDTO, "muted_until"> | undefined,
  mutes: AlertMuteDTO[],
  nowMs: number = Date.now()
): boolean {
  if (findMatchingMutesForEvent(ev, mutes, nowMs).length > 0) {
    return true;
  }
  return rule ? isRuleMuted(rule, nowMs) : false;
}

export function formatMuteScope(mute: AlertMuteDTO, t: TranslateFn): string {
  const ruleLabel = mute.rule_name || (mute.rule_id !== null ? `#${mute.rule_id}` : "");
  const nodeLabel = mute.node_name || (mute.node_id !== null ? `#${mute.node_id}` : "");
  if (mute.rule_id !== null && mute.node_id !== null) {
    return t("alerts.muteScopeRuleNode", { rule: ruleLabel, node: nodeLabel });
  }
  if (mute.rule_id !== null) {
    return t("alerts.muteScopeRule", { rule: ruleLabel });
  }
  if (mute.node_id !== null) {
    return t("alerts.muteScopeNode", { node: nodeLabel });
  }
  return t("alerts.muteScopeAll");
}

export function formatMuteSchedule(mute: AlertMuteDTO, t: TranslateFn): string {
  if (mute.mode === "until_resolved") {
    return t("alerts.untilResolved");
  }
  return mute.muted_until ? formatDateTime(mute.muted_until) : "—";
}

export function extractEventMetaChips(
  meta: Record<string, string> | undefined
): Array<{ key: string; value: string }> {
  if (!meta) {
    return [];
  }
  const priorityOrder = ["event_type", "username", "remote_ip", "host", "service"];
  const entries = Object.entries(meta).filter(([, val]) => val !== "");
  entries.sort(([a], [b]) => {
    const idxA = priorityOrder.indexOf(a);
    const idxB = priorityOrder.indexOf(b);
    if (idxA !== -1 && idxB !== -1) {
      return idxA - idxB;
    }
    if (idxA !== -1) {
      return -1;
    }
    if (idxB !== -1) {
      return 1;
    }
    return a.localeCompare(b);
  });
  return entries.map(([key, value]) => ({ key, value }));
}

export function buildSecurityWebhookCurlSnippet(
  status: Pick<SecurityWebhookStatusDTO, "endpoint_path"> | null,
  origin?: string
): string {
  const baseOrigin = origin && origin.trim() !== "" ? origin.trim() : "<WAYGATE_ADMIN_ORIGIN>";
  const endpointPath = status?.endpoint_path || "/api/v1/alerts/webhook/security";
  return [
    "# /etc/pam.d/sshd: session optional pam_exec.so /usr/local/sbin/waygate-ssh-hook.sh",
    "TOKEN=$(cat /etc/waygate/webhook.secret)",
    `curl -fsS -X POST "${baseOrigin}${endpointPath}" \\`,
    '  -H "Authorization: Bearer ${TOKEN}" \\',
    '  -H "Content-Type: application/json" \\',
    '  -d \'{"event_type":"ssh_login","host":"edge-1.example.com","username":"ops","remote_ip":"198.51.100.42","severity":"warning"}\''
  ].join("\n");
}

export function mergeAlertTransitionIntoEvents(
  events: readonly AlertEventDTO[],
  incoming: AlertEventDTO,
  limit: number = 15
): AlertEventDTO[] {
  const filtered = events.filter((ev) => ev.id !== incoming.id);
  return [incoming, ...filtered].slice(0, Math.max(1, limit));
}

export function mergeAlertTransitionIntoActiveEvents(
  events: readonly AlertEventDTO[],
  incoming: AlertEventDTO,
  limit: number = 100
): AlertEventDTO[] {
  if (incoming.source !== "rule") {
    return [...events];
  }
  const filtered = events.filter((ev) => ev.id !== incoming.id);
  if (incoming.state === "resolved") {
    return filtered;
  }
  return [incoming, ...filtered].slice(0, Math.max(1, limit));
}

export function mergeAlertTransitionIntoHistoryEvents(
  events: readonly AlertEventDTO[],
  incoming: AlertEventDTO,
  stateFilter: string,
  sourceFilter: string,
  limit: number = 100
): AlertEventDTO[] {
  const filtered = events.filter((ev) => ev.id !== incoming.id);
  const matchesState = stateFilter === "all" || incoming.state === stateFilter;
  const matchesSource = sourceFilter === "all" || incoming.source === sourceFilter;
  if (!matchesState || !matchesSource) {
    return filtered;
  }
  return [incoming, ...filtered].slice(0, Math.max(1, limit));
}

export function buildAlertTransitionKey(event: AlertEventDTO): string {
  return `${event.id}:${event.state}:${event.resolved_at ?? ""}`;
}

export function buildAlertToastId(event: AlertEventDTO): string {
  return `sse-alert-${event.rule_id ?? event.source}-${event.node_id ?? "cluster"}`;
}

export function shouldEmitAlertToast(
  seen: Map<string, number>,
  key: string,
  nowMs: number = Date.now(),
  maxEntries: number = 200
): boolean {
  if (seen.has(key)) {
    return false;
  }
  while (seen.size >= maxEntries) {
    const oldest = seen.keys().next().value;
    if (oldest === undefined) {
      break;
    }
    seen.delete(oldest);
  }
  seen.set(key, nowMs);
  return true;
}

export function resolveAlertToastPayload(
  event: AlertEventDTO,
  t: TranslateFn
): { id: string; variant: ToastVariant; message: string; durationMs: number } {
  const id = buildAlertToastId(event);
  const target = event.node_name || t("alerts.clusterTarget");
  if (event.state === "resolved") {
    return {
      id,
      variant: "success",
      durationMs: 4000,
      message: t("alerts.toastResolved", { rule: event.rule_name, target })
    };
  }
  const variant: ToastVariant =
    event.severity === "critical"
      ? "error"
      : event.severity === "warning"
        ? "warning"
        : "info";
  const durationMs =
    event.severity === "critical" ? 8000 : event.severity === "warning" ? 6000 : 5000;
  return {
    id,
    variant,
    durationMs,
    message: t("alerts.toastFiring", { rule: event.rule_name, target })
  };
}
