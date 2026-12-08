import crypto from 'node:crypto';
import type {
  ChainHopInput,
  CreateAdminRequest,
  CreateAlertMuteRequest,
  CreateAlertRuleRequest,
  CreateChainRequest,
  CreateGatewayRequest,
  CreateNodeRequest,
  CreateProviderRequest,
  CreateSubscriptionRequest,
  CreateUserRequest,
  PlanRotationRequest,
  UpdateCoreSettingsRequest,
  UpdateGeneralSettingsRequest,
  UpdateSubscriptionPageSettingsRequest,
  UpdateTelegramSettingsRequest,
  UpstreamProtocol,
} from '../../src/api/types';

export const RFC_NODES = {
  alpha: {
    name: 'mock-node-1',
    public_ipv4: '192.0.2.10',
    public_ipv6: '2001:db8::10',
    wg_ip: '10.250.0.10',
    reality_sni: 'cdn.example.com',
    reality_dest: '198.51.100.250:443',
  },
  beta: {
    name: 'mock-node-2',
    public_ipv4: '192.0.2.11',
    public_ipv6: '2001:db8::11',
    wg_ip: '10.250.0.11',
    reality_sni: 'edge.example.com',
    reality_dest: '198.51.100.251:443',
  },
  gamma: {
    name: 'mock-node-3',
    public_ipv4: '192.0.2.12',
    public_ipv6: '2001:db8::12',
    wg_ip: '10.250.0.12',
    reality_sni: 'relay.example.com',
    reality_dest: '198.51.100.252:443',
  },
} as const;

export const RFC_GATEWAY_IPS = {
  primary: '203.0.113.50',
  secondary: '203.0.113.51',
  tertiary: '203.0.113.52',
  ipv6: '2001:db8:1::50',
} as const;

export const RFC_ROTATION_TARGETS = {
  newIpv4: '198.51.100.20',
  newIpv6: '2001:db8:2::20',
} as const;

export const RFC_PROBE_URL = 'https://203.0.113.250/probe';

export const SYNTHETIC_TEST_UUID = '00000000-0000-4000-8000-000000000001';

export function uniqueSuffix(prefix = 'e2e'): string {
  return `${prefix}-${Date.now().toString(36)}-${crypto.randomBytes(2).toString('hex')}`;
}

export function syntheticBase64UrlKey32(): string {
  const buf = crypto.randomBytes(32);
  buf[0] = (buf[0] ?? 1) | 1;
  return buf.toString('base64url');
}

export function syntheticBase64Key32(): string {
  const buf = crypto.randomBytes(32);
  buf[0] = (buf[0] ?? 1) | 1;
  return buf.toString('base64');
}

export function syntheticX25519PrivateKey(): string {
  const buf = crypto.randomBytes(32);
  buf[0] = (buf[0] ?? 0) & 248;
  buf[31] = ((buf[31] ?? 0) & 127) | 64;
  return buf.toString('base64url');
}

export function buildCreateNodePayload(
  agentAddr: string,
  overrides: Partial<CreateNodeRequest> = {},
): CreateNodeRequest {
  const isXray = (overrides.core_type ?? 'xray') === 'xray';
  return {
    name: overrides.name ?? RFC_NODES.alpha.name,
    agent_addr: agentAddr,
    core_type: 'xray',
    config_mode: 'managed',
    public_ipv4: RFC_NODES.alpha.public_ipv4,
    public_ipv6: RFC_NODES.alpha.public_ipv6,
    publish_ipv6: false,
    wg_ip: RFC_NODES.alpha.wg_ip,
    reality_mode: 'self_steal',
    reality_sni: RFC_NODES.alpha.reality_sni,
    ...(isXray
      ? {
          reality_private_key: overrides.reality_private_key ?? syntheticX25519PrivateKey(),
          reality_short_id: overrides.reality_short_id ?? 'a1b2c3d4',
        }
      : {}),
    cover_tls_port: 9443,
    direct_port: 8443,
    transit_port: 8444,
    behind_sni_mux: false,
    client_transport: 'xhttp',
    transit_transport: 'xhttp',
    host_label_base: 'Edge',
    enabled: true,
    ...overrides,
  };
}

export function buildHaproxyNodePayload(
  agentAddr: string,
  overrides: Partial<CreateNodeRequest> = {},
): CreateNodeRequest {
  return {
    name: overrides.name ?? RFC_NODES.beta.name,
    agent_addr: agentAddr,
    core_type: 'haproxy',
    config_mode: 'managed',
    public_ipv4: RFC_NODES.beta.public_ipv4,
    public_ipv6: RFC_NODES.beta.public_ipv6,
    wg_ip: RFC_NODES.beta.wg_ip,
    transit_port: 8444,
    host_label_base: 'Relay',
    enabled: true,
    ...overrides,
  };
}

export function buildGatewayRawConfig(
  protocol: UpstreamProtocol,
  host: string = RFC_GATEWAY_IPS.primary,
): string {
  const label = uniqueSuffix(`gw-${protocol}`);
  switch (protocol) {
    case 'vless': {
      const pbk = syntheticBase64UrlKey32();
      return `vless://${SYNTHETIC_TEST_UUID}@${host}:443?encryption=none&security=reality&sni=cdn.example.com&fp=chrome&pbk=${pbk}&sid=01ab23cd&type=xhttp&path=%2Fxhttp&host=cdn.example.com&mode=stream-one#${encodeURIComponent(label)}`;
    }
    case 'vmess': {
      const json = JSON.stringify({
        v: '2',
        ps: label,
        add: host,
        port: '443',
        id: SYNTHETIC_TEST_UUID,
        aid: '0',
        scy: 'aes-128-gcm',
        net: 'ws',
        type: 'none',
        host: 'ws.example.com',
        path: '/ws',
        tls: 'tls',
        sni: 'ws.example.com',
        fp: 'chrome',
      });
      return `vmess://${Buffer.from(json, 'utf8').toString('base64')}`;
    }
    case 'trojan':
      return `trojan://example-trojan-pass@${host}:443?security=tls&sni=tr.example.com&fp=safari&type=grpc&serviceName=trsvc#${encodeURIComponent(label)}`;
    case 'shadowsocks': {
      const userinfo = Buffer.from('aes-256-gcm:example-ss-pass', 'utf8').toString('base64url');
      return `ss://${userinfo}@${host}:8388#${encodeURIComponent(label)}`;
    }
    case 'socks':
      return `socks5://example-user:example-socks-pass@${host}:1080#${encodeURIComponent(label)}`;
    case 'http':
      return `http://example-user:example-http-pass@${host}:8080#${encodeURIComponent(label)}`;
    case 'wireguard': {
      const priv = syntheticBase64Key32();
      const pub = syntheticBase64Key32();
      return [
        '[Interface]',
        `PrivateKey = ${priv}`,
        'Address = 10.250.0.2/32, fd00:db8::2/128',
        'MTU = 1380',
        '',
        '[Peer]',
        `PublicKey = ${pub}`,
        `Endpoint = ${host}:51820`,
        'AllowedIPs = 0.0.0.0/0, ::/0',
        'PersistentKeepalive = 25',
      ].join('\n');
    }
  }
}

export function buildCreateGatewayPayload(
  protocol: UpstreamProtocol = 'socks',
  overrides: Partial<CreateGatewayRequest> & { host?: string } = {},
): CreateGatewayRequest {
  const { host, ...rest } = overrides;
  return {
    name: rest.name ?? uniqueSuffix(`gw-${protocol}`),
    raw_config: rest.raw_config ?? buildGatewayRawConfig(protocol, host ?? RFC_GATEWAY_IPS.primary),
  };
}

export function buildCreateProviderPayload(
  overrides: Partial<CreateProviderRequest> = {},
): CreateProviderRequest {
  const kind = overrides.kind ?? 'sprintbox';
  const defaultConfig: Record<string, string> | undefined =
    kind === 'manual'
      ? undefined
      : kind === 'sprintbox'
        ? { auth_login: 'a123456', auth_key: 'synthetic-sprintbox-key' }
        : { api_token: `synthetic-${kind}-token` };
  const config = overrides.config ?? defaultConfig;
  return {
    name: overrides.name ?? uniqueSuffix(`provider-${kind}`),
    kind,
    ...(config ? { config } : {}),
  };
}

export function buildCreateChainPayload(
  hops: ChainHopInput[],
  overrides: Partial<CreateChainRequest> = {},
): CreateChainRequest {
  return {
    name: overrides.name ?? uniqueSuffix('chain'),
    label: overrides.label ?? 'E2E Test Route',
    entry_port: overrides.entry_port ?? 443,
    egress_mode: overrides.egress_mode ?? 'direct',
    enabled: overrides.enabled ?? true,
    hops,
    ...(overrides.gateway_id !== undefined ? { gateway_id: overrides.gateway_id } : {}),
  };
}

export function buildCreateUserPayload(overrides: Partial<CreateUserRequest> = {}): CreateUserRequest {
  return {
    username: overrides.username ?? uniqueSuffix('user'),
    display_name: overrides.display_name ?? 'Test Operator',
    telegram_id: overrides.telegram_id ?? '@example_ops',
    status: overrides.status ?? 'active',
    note: overrides.note ?? 'Synthetic E2E test user',
    ...(overrides.initial_subscription ? { initial_subscription: overrides.initial_subscription } : {}),
  };
}

export function buildCreateSubscriptionPayload(
  userId: number,
  overrides: Partial<CreateSubscriptionRequest> = {},
): CreateSubscriptionRequest {
  return {
    user_id: userId,
    name: overrides.name ?? 'laptop',
    status: overrides.status ?? 'active',
    traffic_limit_bytes: overrides.traffic_limit_bytes ?? 107_374_182_400,
    traffic_reset_strategy: overrides.traffic_reset_strategy ?? 'month',
    ...(overrides.expire_at !== undefined ? { expire_at: overrides.expire_at } : {}),
    ...(overrides.chain_ids ? { chain_ids: overrides.chain_ids } : {}),
    ...(overrides.note !== undefined ? { note: overrides.note } : {}),
  };
}

export function buildCreateAlertRulePayload(
  overrides: Partial<CreateAlertRuleRequest> = {},
): CreateAlertRuleRequest {
  return {
    name: overrides.name ?? uniqueSuffix('alert-rule'),
    metric: overrides.metric ?? 'cpu_pct',
    operator: overrides.operator ?? '>',
    threshold: overrides.threshold ?? 92,
    duration_sec: overrides.duration_sec ?? 60,
    severity: overrides.severity ?? 'warning',
    enabled: overrides.enabled ?? true,
    ...(overrides.muted_until !== undefined ? { muted_until: overrides.muted_until } : {}),
  };
}

export type CreateAlertMuteOverrides = Partial<Omit<CreateAlertMuteRequest, 'rule_id' | 'node_id'>> &
  ({ rule_id: number; node_id?: number | null } | { node_id: number; rule_id?: number | null });

export function buildCreateAlertMutePayload(overrides: CreateAlertMuteOverrides): CreateAlertMuteRequest {
  return {
    preset: overrides.preset ?? '1h',
    reason: overrides.reason ?? 'Scheduled E2E maintenance window',
    ...(overrides.rule_id !== undefined ? { rule_id: overrides.rule_id } : {}),
    ...(overrides.node_id !== undefined ? { node_id: overrides.node_id } : {}),
    ...(overrides.duration_sec !== undefined ? { duration_sec: overrides.duration_sec } : {}),
    ...(overrides.until !== undefined ? { until: overrides.until } : {}),
  };
}

export function buildPlanRotationPayload(
  nodeId: number,
  overrides: Partial<PlanRotationRequest> = {},
): PlanRotationRequest {
  return {
    node_id: nodeId,
    new_ipv4: overrides.new_ipv4 ?? RFC_ROTATION_TARGETS.newIpv4,
    ...(overrides.new_ipv6 !== undefined ? { new_ipv6: overrides.new_ipv6 } : {}),
    ...(overrides.provider_id !== undefined ? { provider_id: overrides.provider_id } : {}),
    ...(overrides.dns_provider_id !== undefined ? { dns_provider_id: overrides.dns_provider_id } : {}),
    ...(overrides.allocate_ipv4 !== undefined ? { allocate_ipv4: overrides.allocate_ipv4 } : {}),
    ...(overrides.allocate_ipv6 !== undefined ? { allocate_ipv6: overrides.allocate_ipv6 } : {}),
    ...(overrides.domain !== undefined ? { domain: overrides.domain } : {}),
  };
}

export function buildCreateAdminPayload(overrides: Partial<CreateAdminRequest> = {}): CreateAdminRequest {
  return {
    username: overrides.username ?? uniqueSuffix('admin'),
    password: overrides.password ?? 'E2eOperatorPass!2026',
  };
}

export function buildUpdateGeneralSettingsPayload(
  overrides: Partial<UpdateGeneralSettingsRequest> = {},
): UpdateGeneralSettingsRequest {
  return {
    profile_title: overrides.profile_title ?? 'Waygate E2E',
    profile_update_hours: overrides.profile_update_hours ?? 12,
    sub_base_url: overrides.sub_base_url ?? 'https://sub.example.com',
    sub_prefix: overrides.sub_prefix ?? '/sub',
    ...overrides,
  };
}

export function buildUpdateCoreSettingsPayload(
  overrides: Partial<UpdateCoreSettingsRequest> = {},
): UpdateCoreSettingsRequest {
  return {
    default_fingerprint: overrides.default_fingerprint ?? 'chrome',
    xhttp_path: overrides.xhttp_path ?? '/xhttp',
    xhttp_mode: overrides.xhttp_mode ?? 'stream-one',
    x_padding_bytes: overrides.x_padding_bytes ?? '100-1000',
    ...overrides,
  };
}

export function buildUpdateTelegramSettingsPayload(
  overrides: Partial<UpdateTelegramSettingsRequest> = {},
): UpdateTelegramSettingsRequest {
  return {
    enabled: overrides.enabled ?? false,
    allowed_chat_ids: overrides.allowed_chat_ids ?? [],
    api_base_url: overrides.api_base_url ?? 'https://telegram.example.com',
    ...(overrides.bot_token !== undefined ? { bot_token: overrides.bot_token } : {}),
    ...(overrides.clear_token !== undefined ? { clear_token: overrides.clear_token } : {}),
  };
}

export function buildUpdateSubscriptionPageSettingsPayload(
  overrides: Partial<UpdateSubscriptionPageSettingsRequest> = {},
): UpdateSubscriptionPageSettingsRequest {
  return {
    title: overrides.title ?? 'Waygate E2E Access',
    subtitle: overrides.subtitle ?? 'Synthetic subscription landing page',
    support_url: overrides.support_url ?? 'https://support.example.com',
    announcement: overrides.announcement ?? '',
    default_lang: overrides.default_lang ?? 'en',
    default_theme: overrides.default_theme ?? 'dark',
    ...overrides,
  };
}
