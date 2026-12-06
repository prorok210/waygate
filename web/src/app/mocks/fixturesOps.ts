import type {
  AdminDTO,
  AlertEventDTO,
  AlertMuteDTO,
  AlertRuleDTO,
  AuditDTO,
  CoreSettingsDTO,
  GeneralSettingsDTO,
  IPCheckDTO,
  IPRotationDTO,
  MetricPointDTO,
  MetricsSummaryResponse,
  MetricsTimeseriesResponse,
  SecurityWebhookStatusDTO,
  SubscriptionPageSettingsDTO,
  TelegramSettingsDTO,
  TimeseriesRange,
} from '@/api/types';
import { STORY_NOW, STORY_NOW_UNIX } from './fixtures';

export const MOCK_METRICS_SUMMARY: MetricsSummaryResponse = {
  active_alerts_count: 1,
  active_subscriptions: 2,
  total_subscriptions: 3,
  active_users: 2,
  total_users: 3,
  nodes: [
    {
      node_id: 1,
      name: 'core-de-02',
      enabled: true,
      xray_up: true,
      active_users: 14,
      cpu_pct: 28.4,
      mem_used_bytes: 2_254_857_830,
      mem_total_bytes: 4_294_967_296,
      disk_used_pct: 36.2,
      load1: 0.64,
      net_rx_bps: 18_400_000,
      net_tx_bps: 24_600_000,
      last_xray_version: '25.1.1',
      last_seen_at: '2026-12-02T14:59:50Z',
      last_error: '',
    },
    {
      node_id: 2,
      name: 'edge-eu-01',
      enabled: true,
      xray_up: true,
      active_users: 22,
      cpu_pct: 19.2,
      mem_used_bytes: 1_288_490_188,
      mem_total_bytes: 2_147_483_648,
      disk_used_pct: 24.5,
      load1: 0.41,
      net_rx_bps: 26_100_000,
      net_tx_bps: 27_900_000,
      last_xray_version: '3.0.6',
      last_seen_at: '2026-12-02T14:59:52Z',
      last_error: '',
    },
    {
      node_id: 3,
      name: 'exit-us-03',
      enabled: true,
      xray_up: false,
      active_users: 3,
      cpu_pct: 84.6,
      mem_used_bytes: 3_543_348_019,
      mem_total_bytes: 4_294_967_296,
      disk_used_pct: 61.8,
      load1: 2.85,
      net_rx_bps: 4_200_000,
      net_tx_bps: 5_100_000,
      last_xray_version: '25.1.1',
      last_seen_at: '2026-12-02T14:51:00Z',
      last_error: 'agent heartbeat delayed: dial tcp 10.250.0.3:9223: i/o timeout',
    },
    {
      node_id: 4,
      name: 'standby-fi-04',
      enabled: true,
      xray_up: false,
      active_users: 0,
      cpu_pct: 6.4,
      mem_used_bytes: 536_870_912,
      mem_total_bytes: 2_147_483_648,
      disk_used_pct: 14.2,
      load1: 0.12,
      net_rx_bps: 320_000,
      net_tx_bps: 280_000,
      last_xray_version: '',
      last_seen_at: '2026-12-02T14:59:55Z',
      last_error: '',
    },
  ],
};

const RANGE_STEP_SEC: Record<TimeseriesRange, number> = {
  '1h': 180,
  '6h': 900,
  '24h': 3600,
  '7d': 21600,
};

const RANGE_POINTS: Record<TimeseriesRange, number> = {
  '1h': 20,
  '6h': 24,
  '24h': 24,
  '7d': 28,
};

export interface MockTimeseriesOptions {
  baseNode?: MetricsSummaryResponse['nodes'][number];
  coreConfigured?: boolean;
}

export function buildMockTimeseries(
  nodeId: number,
  range: TimeseriesRange,
  options?: MockTimeseriesOptions,
): MetricsTimeseriesResponse {
  const step = RANGE_STEP_SEC[range];
  const count = RANGE_POINTS[range];
  const baseNode =
    options?.baseNode ??
    MOCK_METRICS_SUMMARY.nodes.find((n) => n.node_id === nodeId) ??
    MOCK_METRICS_SUMMARY.nodes[0]!;
  const coreConfigured = options?.coreConfigured ?? true;
  const phase = nodeId * 1.15;
  const points: MetricPointDTO[] = [];

  for (let i = 0; i < count; i += 1) {
    const offset = (count - 1 - i) * step;
    const wave = Math.sin(i * 0.45 + phase);
    const waveAlt = Math.cos(i * 0.35 + phase);
    const cpu = Math.max(4, Math.min(96, Number((baseNode.cpu_pct + wave * 8.5).toFixed(1))));
    const memRatio = Math.max(
      0.2,
      Math.min(0.92, baseNode.mem_used_bytes / baseNode.mem_total_bytes + waveAlt * 0.05),
    );
    const activeUsers =
      !coreConfigured || !baseNode.enabled
        ? 0
        : baseNode.xray_up
          ? Math.max(1, Math.round(baseNode.active_users + wave * 3))
          : Math.max(0, Math.round(baseNode.active_users + wave * 2));
    const xrayUpRatio =
      !coreConfigured || !baseNode.enabled ? 0 : baseNode.xray_up ? 1 : i < count - 3 ? 1 : 0;
    points.push({
      ts: STORY_NOW_UNIX - offset,
      cpu_pct: cpu,
      mem_used_bytes: Math.round(baseNode.mem_total_bytes * memRatio),
      mem_total_bytes: baseNode.mem_total_bytes,
      disk_used_pct: Number((baseNode.disk_used_pct + waveAlt * 0.6).toFixed(1)),
      load1: Number(Math.max(0.1, baseNode.load1 + wave * 0.25).toFixed(2)),
      net_rx_bps: Math.max(100_000, Math.round(baseNode.net_rx_bps * (1 + wave * 0.22))),
      net_tx_bps: Math.max(100_000, Math.round(baseNode.net_tx_bps * (1 + waveAlt * 0.18))),
      active_users: activeUsers,
      xray_up_ratio: xrayUpRatio,
    });
  }

  return { node_id: nodeId, range, points };
}

function makeRule(
  id: number,
  name: string,
  builtinKey: string | null,
  metric: AlertRuleDTO['metric'],
  operator: AlertRuleDTO['operator'],
  threshold: number,
  durationSec: number,
  severity: AlertRuleDTO['severity'],
): AlertRuleDTO {
  return {
    id,
    name,
    builtin_key: builtinKey,
    is_builtin: builtinKey !== null,
    metric,
    operator,
    threshold,
    duration_sec: durationSec,
    severity,
    enabled: true,
    muted_until: null,
  };
}

export const MOCK_ALERT_RULES: AlertRuleDTO[] = [
  makeRule(1, 'Node Unreachable', 'node_down', 'node_down', '==', 1, 120, 'critical'),
  makeRule(2, 'Xray Process Down', 'xray_down', 'xray_down', '==', 1, 60, 'critical'),
  makeRule(3, 'Chain Transit Failure', 'transit_down', 'transit_down', '==', 1, 180, 'critical'),
  makeRule(4, 'High CPU Utilization', 'high_cpu', 'cpu_pct', '>', 80, 300, 'warning'),
  makeRule(5, 'High Memory Usage', 'high_mem', 'mem_used_pct', '>', 85, 300, 'warning'),
  makeRule(6, 'Root Disk Space Low', 'high_disk', 'disk_used_pct', '>', 85, 600, 'warning'),
  makeRule(7, 'mTLS Certificate Expiring', 'cert_expiry', 'cert_expiry_days', '<', 14, 3600, 'warning'),
  makeRule(8, 'Public IP Health Degraded', null, 'ip_unhealthy', '==', 1, 120, 'critical'),
  makeRule(9, 'Mirror down', 'mirror_down', 'mirror_down', '==', 1, 60, 'critical'),
  makeRule(
    10,
    'Mirror TLS cert < 14d',
    'mirror_cert_expiry',
    'mirror_cert_expiry_days',
    '<',
    14,
    0,
    'warning',
  ),
];

export const MOCK_ALERT_EVENTS: AlertEventDTO[] = [
  {
    id: 501,
    rule_id: 2,
    rule_name: 'Xray Process Down',
    node_id: 3,
    node_name: 'exit-us-03',
    state: 'firing',
    source: 'rule',
    severity: 'critical',
    value: 1,
    message: 'xray_down == 1 on exit-us-03 (heartbeat timeout on 10.250.0.3:9223)',
    fired_at: '2026-12-02T14:52:00Z',
    resolved_at: null,
    meta: { agent_addr: '10.250.0.3:9223', core_type: 'xray' },
  },
  {
    id: 502,
    rule_id: 5,
    rule_name: 'High Memory Usage',
    node_id: 1,
    node_name: 'core-de-02',
    state: 'resolved',
    source: 'rule',
    severity: 'warning',
    value: 87.4,
    message: 'mem_used_pct 87.40 > 85.00 recovered after GC cycle',
    fired_at: '2026-12-02T11:20:00Z',
    resolved_at: '2026-12-02T11:34:00Z',
    meta: { host: 'core-de-02.example.com' },
  },
  {
    id: 503,
    rule_id: null,
    rule_name: 'SSH Login Accepted',
    node_id: 2,
    node_name: 'edge-eu-01',
    state: 'resolved',
    source: 'webhook',
    severity: 'info',
    value: 1,
    message: 'SSH login accepted for ops from 198.51.100.14',
    fired_at: '2026-12-02T10:05:00Z',
    resolved_at: '2026-12-02T10:05:00Z',
    meta: { event_type: 'ssh_login', remote_ip: '198.51.100.14', service: 'sshd' },
  },
];

export const MOCK_ALERT_MUTES: AlertMuteDTO[] = [
  {
    id: 301,
    rule_id: 4,
    rule_name: 'High CPU Utilization',
    node_id: 2,
    node_name: 'edge-eu-01',
    mode: 'duration',
    muted_until: '2026-12-02T17:00:00Z',
    reason: 'Planned HAProxy TLS benchmark window',
    created_by: 'admin-ops',
    created_at: '2026-12-02T14:00:00Z',
  },
];

export const MOCK_WEBHOOK_STATUS: SecurityWebhookStatusDTO = {
  enabled: true,
  endpoint_path: '/api/v1/alerts/webhook/security',
  auth_header: 'Authorization: Bearer <token> or X-Waygate-Webhook-Token',
  rate_limit_per_min: 30,
  max_body_bytes: 16384,
};

export const MOCK_IP_CHECKS: IPCheckDTO[] = [
  {
    id: 701,
    node_id: 1,
    node_name: 'core-de-02',
    family: 'ipv4',
    ip: '192.0.2.10',
    port: 443,
    ok: true,
    rtt_ms: 14,
    detail: 'TLS handshake verified',
    checked_at: '2026-12-02T14:58:00Z',
  },
  {
    id: 702,
    node_id: 2,
    node_name: 'edge-eu-01',
    family: 'ipv4',
    ip: '198.51.100.42',
    port: 443,
    ok: true,
    rtt_ms: 11,
    detail: 'L4 SNI passthrough reachable',
    checked_at: '2026-12-02T14:58:05Z',
  },
  {
    id: 703,
    node_id: 3,
    node_name: 'exit-us-03',
    family: 'ipv4',
    ip: '203.0.113.77',
    port: 443,
    ok: false,
    rtt_ms: 0,
    detail: 'TCP dial timeout after 3000ms',
    checked_at: '2026-12-02T14:58:10Z',
  },
];

export const MOCK_IP_ROTATIONS: IPRotationDTO[] = [
  {
    id: 801,
    node_id: 3,
    node_name: 'exit-us-03',
    provider_id: 1,
    state: 'verifying',
    old_ipv4: '203.0.113.77',
    new_ipv4: '203.0.113.88',
    old_ipv6: '2001:db8::77',
    new_ipv6: '2001:db8::88',
    error: '',
    plan: { allocate_ipv4: false, domain: 'exit-us-03.example.com', checkpoint: 'cutover_done' },
    rollback: { prior_ipv4: '203.0.113.77', prior_ipv6: '2001:db8::77' },
    created_at: '2026-12-02T14:35:00Z',
    updated_at: '2026-12-02T14:56:00Z',
  },
];

function makeAudit(
  id: number,
  action: string,
  targetKind: string,
  targetId: string,
  meta: Record<string, unknown>,
  createdAt: string,
): AuditDTO {
  return {
    id,
    actor: 'admin-ops',
    action,
    target_kind: targetKind,
    target_id: targetId,
    meta,
    created_at: createdAt,
  };
}

export const MOCK_AUDIT_LOGS: AuditDTO[] = [
  makeAudit(
    906,
    'ip.rotation.cutover',
    'ip_rotation',
    '801',
    { node: 'exit-us-03', new_ipv4: '203.0.113.88' },
    '2026-12-02T14:54:00Z',
  ),
  makeAudit(
    905,
    'alert.mute.create',
    'alert_mute',
    '301',
    { node: 'edge-eu-01', preset: '3h' },
    '2026-12-02T14:00:00Z',
  ),
  makeAudit(904, 'chain.update', 'chain', '1', { name: 'eu-xhttp-relay', hops: 3 }, '2026-12-02T13:30:00Z'),
  makeAudit(903, 'node.sync', 'node', '1', { name: 'core-de-02', hash: '7b4e9c10' }, '2026-12-02T12:15:00Z'),
  makeAudit(
    902,
    'subscription.create',
    'subscription',
    '2',
    { user: 'boris', name: 'iphone-16' },
    '2026-12-02T11:40:00Z',
  ),
  makeAudit(901, 'auth.login', 'admin', '1', { totp: true, ip: '198.51.100.14' }, '2026-12-02T09:00:00Z'),
];

export const MOCK_ADMINS: AdminDTO[] = [
  {
    id: 1,
    username: 'admin-ops',
    totp_enabled: true,
    created_at: '2026-11-01T08:00:00Z',
    updated_at: '2026-12-01T10:00:00Z',
  },
  {
    id: 2,
    username: 'operator-eu',
    totp_enabled: false,
    created_at: '2026-11-14T11:30:00Z',
    updated_at: '2026-11-28T09:00:00Z',
  },
];

export const MOCK_CORE_SETTINGS: CoreSettingsDTO = {
  default_fingerprint: 'firefox',
  xhttp_mode: 'stream-one',
  xhttp_path: '/xhttp',
  x_padding_bytes: '100-1000',
  clash_template: '',
  singbox_template: '',
  xray_json_template: '',
};

export const MOCK_GENERAL_SETTINGS: GeneralSettingsDTO = {
  profile_title: 'Waygate Edge',
  profile_update_hours: 12,
  sub_base_url: 'https://sub.example.com',
  sub_base_url_placeholder: false,
  sub_mirror_urls: [],
  sub_prefix: '/sub',
};

export const MOCK_TELEGRAM_SETTINGS: TelegramSettingsDTO = {
  enabled: true,
  bot_token_configured: true,
  api_base_url: 'https://telegram.example.com',
  allowed_chat_ids: [100200300],
};

export const MOCK_SUB_PAGE_SETTINGS: SubscriptionPageSettingsDTO = {
  title: 'Waygate Access',
  subtitle: 'Fast encrypted profiles for desktop and mobile',
  announcement: 'EU XHTTP relay upgraded to 25.1.1',
  support_url: 'https://support.example.com',
  default_lang: 'en',
  default_theme: 'dark',
  enabled_apps: ['happ', 'v2rayng', 'hiddify', 'streisand', 'shadowrocket', 'clash'],
  custom_template_enabled: false,
  custom_template_html: '',
  using_template_file: false,
};

export { STORY_NOW };
