import type {
  AlertEventSource,
  AlertEventState,
  AlertMetric,
  AlertMutePreset,
  AlertOperator,
  AlertSeverity,
} from '@/api/types';

export type AlertsTab = 'events' | 'rules' | 'mutes' | 'webhook';

export interface AlertMetricOption {
  value: AlertMetric;
  label: string;
  unit: string;
  helper: string;
}

export const ALERT_METRIC_OPTIONS: readonly AlertMetricOption[] = [
  { value: 'cpu_pct', label: 'CPU Usage (%)', unit: '%', helper: 'Host CPU utilization percentage (0–100)' },
  {
    value: 'mem_used_pct',
    label: 'Memory Used (%)',
    unit: '%',
    helper: 'Host RAM utilization percentage (0–100)',
  },
  { value: 'net_rx_bps', label: 'Network RX (bytes/s)', unit: 'B/s', helper: 'Inbound network throughput' },
  { value: 'net_tx_bps', label: 'Network TX (bytes/s)', unit: 'B/s', helper: 'Outbound network throughput' },
  {
    value: 'disk_used_pct',
    label: 'Disk Used (%)',
    unit: '%',
    helper: 'Root filesystem utilization percentage (0–100)',
  },
  { value: 'load1', label: 'Load Average (1m)', unit: 'load', helper: '1-minute host load average' },
  {
    value: 'node_down',
    label: 'Node Unreachable (0/1)',
    unit: 'flag',
    helper: '1 when node agent is unreachable',
  },
  { value: 'xray_down', label: 'Xray Down (0/1)', unit: 'flag', helper: '1 when Xray process is down' },
  {
    value: 'transit_down',
    label: 'Transit Down (0/1)',
    unit: 'flag',
    helper: '1 when chain transit probe fails',
  },
  {
    value: 'transit_degraded',
    label: 'Transit Degraded (0/1)',
    unit: 'flag',
    helper: '1 when primary transit family fails and fallback is active',
  },
  {
    value: 'ip_unhealthy',
    label: 'IP Unhealthy (0/1)',
    unit: 'flag',
    helper: '1 when node IP reachability check fails',
  },
  {
    value: 'cert_expiry_days',
    label: 'mTLS Cert Expiry (days)',
    unit: 'days',
    helper: 'Remaining days before mTLS cert expires',
  },
  {
    value: 'mirror_down',
    label: 'Mirror Down (0/1)',
    unit: 'flag',
    helper: '1 when an enabled subscription mirror fails reachability probes',
  },
  {
    value: 'mirror_cert_expiry_days',
    label: 'Mirror TLS Cert Expiry (days)',
    unit: 'days',
    helper: 'Remaining days before managed mirror TLS certificate expires',
  },
] as const;

export const ALERT_OPERATOR_OPTIONS: readonly { value: AlertOperator; label: string }[] = [
  { value: '>', label: '> (Greater than)' },
  { value: '>=', label: '>= (Greater or equal)' },
  { value: '<', label: '< (Less than)' },
  { value: '<=', label: '<= (Less or equal)' },
  { value: '==', label: '== (Equal to)' },
] as const;

export const ALERT_SEVERITY_OPTIONS: readonly { value: AlertSeverity; label: string }[] = [
  { value: 'info', label: 'Info' },
  { value: 'warning', label: 'Warning' },
  { value: 'critical', label: 'Critical' },
] as const;

export const ALERT_MUTE_PRESETS: readonly { value: AlertMutePreset; label: string }[] = [
  { value: '15m', label: '15m' },
  { value: '1h', label: '1h' },
  { value: '8h', label: '8h' },
  { value: '24h', label: '24h' },
  { value: 'until_resolved', label: 'Until Resolved' },
  { value: 'custom', label: 'Custom' },
] as const;

export const EVENT_LIMIT_OPTIONS = [50, 100, 250, 500] as const;
export type AlertEventLimit = (typeof EVENT_LIMIT_OPTIONS)[number];

export const MAX_MUTE_DURATION_SEC = 2_592_000; // 30 days

const VALID_TABS = new Set<AlertsTab>(['events', 'rules', 'mutes', 'webhook']);

export function parseAlertsTab(raw: string | null): AlertsTab {
  if (raw && VALID_TABS.has(raw as AlertsTab)) {
    return raw as AlertsTab;
  }
  return 'events';
}

export function parseEventStateFilter(raw: string | null): 'all' | AlertEventState {
  if (raw === 'firing' || raw === 'resolved') return raw;
  return 'all';
}

export function parseEventSourceFilter(raw: string | null): 'all' | AlertEventSource {
  if (raw === 'rule' || raw === 'webhook') return raw;
  return 'all';
}

export function parseEventLimit(raw: string | null): AlertEventLimit {
  const num = raw ? Number.parseInt(raw, 10) : 100;
  if (num === 50 || num === 100 || num === 250 || num === 500) return num;
  return 100;
}

const METRIC_BY_KEY = new Map<AlertMetric, AlertMetricOption>(
  ALERT_METRIC_OPTIONS.map((item) => [item.value, item]),
);

export function getAlertMetricLabel(metric: AlertMetric): string {
  return METRIC_BY_KEY.get(metric)?.label ?? metric;
}

export interface ParsedApiError {
  status?: number;
  code?: string;
  message: string;
  retryAfterSec?: number | null;
}

/**
 * Pure duck-typed API error parser so `model/` stays decoupled from `@/api/client`.
 */
export function extractAlertApiError(err: unknown): ParsedApiError {
  if (typeof err === 'object' && err !== null && 'error' in err && typeof err.error === 'string') {
    const rec = err as {
      status?: unknown;
      code?: unknown;
      error: string;
      retryAfterSec?: unknown;
    };
    return {
      status: typeof rec.status === 'number' ? rec.status : undefined,
      code: typeof rec.code === 'string' ? rec.code : undefined,
      message: rec.error,
      retryAfterSec: typeof rec.retryAfterSec === 'number' ? rec.retryAfterSec : null,
    };
  }
  if (err instanceof Error) {
    return { message: err.message };
  }
  return { message: 'Unexpected request error' };
}

export function hasControlChars(value: string): boolean {
  for (let i = 0; i < value.length; i += 1) {
    const code = value.charCodeAt(i);
    if (code < 32 || code === 127) {
      return true;
    }
  }
  return false;
}

export function defaultUntilInputValue(): string {
  const inTwoHours = new Date(Date.now() + 2 * 3600 * 1000);
  return `${inTwoHours.toISOString().slice(0, 16)}:00Z`;
}

export function parseUtcUntilTimestamp(rawUntil: string): number {
  const trimmed = rawUntil.trim();
  if (!trimmed) return Number.NaN;
  const isoWithoutTimezone = /^\d{4}-\d{2}-\d{2}[T ]\d{2}:\d{2}(?::\d{2}(?:\.\d+)?)?$/;
  const normalized = isoWithoutTimezone.test(trimmed) ? `${trimmed.replace(' ', 'T')}Z` : trimmed;
  return Date.parse(normalized);
}
