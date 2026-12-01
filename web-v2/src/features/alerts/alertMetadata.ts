import { ApiError } from '../../api/client';
import type { AlertMetric, AlertMutePreset, AlertOperator, AlertSeverity } from '../../api/types';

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

export const MAX_MUTE_DURATION_SEC = 2_592_000; // 30 days

const METRIC_BY_KEY = new Map<AlertMetric, AlertMetricOption>(
  ALERT_METRIC_OPTIONS.map((item) => [item.value, item]),
);

export function getAlertMetricLabel(metric: AlertMetric): string {
  return METRIC_BY_KEY.get(metric)?.label ?? metric;
}

const UTC_FORMATTER = new Intl.DateTimeFormat('en-GB', {
  year: 'numeric',
  month: '2-digit',
  day: '2-digit',
  hour: '2-digit',
  minute: '2-digit',
  second: '2-digit',
  hour12: false,
  timeZone: 'UTC',
});

export function formatUtcTimestamp(iso: string | null | undefined): string {
  if (!iso) return '—';
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return iso;
  const parts = UTC_FORMATTER.formatToParts(date);
  const byType = new Map(parts.map((p) => [p.type, p.value]));
  const year = byType.get('year') ?? '0000';
  const month = byType.get('month') ?? '00';
  const day = byType.get('day') ?? '00';
  const hour = byType.get('hour') ?? '00';
  const minute = byType.get('minute') ?? '00';
  const second = byType.get('second') ?? '00';
  return `${year}-${month}-${day} ${hour}:${minute}:${second} UTC`;
}

export function extractApiError(err: unknown): {
  code?: string;
  message: string;
  retryAfterSec?: number | null;
} {
  if (err instanceof ApiError) {
    return {
      code: err.code,
      message: err.error,
      retryAfterSec: err.retryAfterSec,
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
