import type { ReactNode } from 'react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import type { ChainDTO, CoreSpecDTO, NodeDTO, NodeDetailDTO } from '@/api/types';
import { ToastProvider } from '@/common/ui';
import { I18nProvider, type Lang } from '@/i18n';
import { SSEProvider } from '@/modules/live';
import { TestMemoryRouter } from '@/test/TestMemoryRouter';

export function createTestQueryClient() {
  return new QueryClient({
    defaultOptions: {
      queries: {
        retry: false,
        gcTime: 0,
      },
      mutations: {
        retry: false,
      },
    },
  });
}

export function renderWithProviders(
  ui: ReactNode,
  options: {
    initialEntries?: string[];
    routePath?: string;
    sseEnabled?: boolean;
    lang?: Lang;
  } = {},
) {
  const queryClient = createTestQueryClient();
  const { initialEntries = ['/nodes'], routePath = '*', sseEnabled = false, lang = 'en' } = options;

  const routes =
    routePath === '*' || routePath === '/$'
      ? [{ path: '*', element: ui }]
      : [
          { path: routePath, element: ui },
          { path: '*', element: ui },
        ];

  return {
    queryClient,
    wrapper: (
      <QueryClientProvider client={queryClient}>
        <I18nProvider initialLang={lang}>
          <SSEProvider enabled={sseEnabled}>
            <ToastProvider>
              <TestMemoryRouter initialEntries={initialEntries} routes={routes} />
            </ToastProvider>
          </SSEProvider>
        </I18nProvider>
      </QueryClientProvider>
    ),
  };
}

export function makeNode(overrides: Partial<NodeDTO> = {}): NodeDTO {
  return {
    id: 1,
    name: 'edge-eu-01',
    host_label_base: 'DE Edge',
    core_type: 'xray',
    config_mode: 'managed',
    core_config: { client_transport: 'xhttp' },
    agent_addr: '10.250.0.11:9223',
    wg_ip: '10.250.0.11',
    public_ipv4: '198.51.100.11',
    public_ipv6: '2001:db8::11',
    publish_ipv6: false,
    public_domain: 'edge-eu-01.example.com',
    direct_port: 8443,
    transit_port: 8444,
    cover_tls_port: 9443,
    behind_sni_mux: false,
    exit_sni_mux: false,
    client_transport: 'xhttp',
    transit_transport: 'xhttp',
    reality_mode: 'self_steal',
    reality_dest: '',
    reality_sni: 'edge-eu-01.example.com',
    reality_public_key: 'example-reality-public-key-placeholder',
    reality_short_id: 'a1b2c3d4',
    enabled: true,
    last_seen_at: '2026-12-01T00:10:00Z',
    last_error: '',
    last_config_hash: 'e4b2c109abcdef12',
    last_core_version: '25.1.1',
    last_xray_version: '25.1.1',
    ip_provider_id: null,
    dns_provider_id: null,
    ip_provider_meta: {},
    dns_provider_meta: {},
    created_at: '2026-12-01T00:00:00Z',
    updated_at: '2026-12-01T00:10:00Z',
    ...overrides,
  };
}

export function makeChain(overrides: Partial<ChainDTO> = {}): ChainDTO {
  return {
    id: 10,
    name: 'eu-transit-01',
    label: 'Frankfurt',
    enabled: true,
    egress_mode: 'direct',
    entry_port: 443,
    gateway_id: null,
    hops: [
      {
        id: 1,
        hop_order: 0,
        kind: 'node',
        node_id: 1,
        node_name: 'edge-eu-01',
        gateway_id: null,
        gateway_name: '',
        transit_family: 'wg0',
        transit_inbound_tag: '',
        transit_uuid: '',
      },
    ],
    created_at: '2026-12-01T00:00:00Z',
    updated_at: '2026-12-01T00:10:00Z',
    ...overrides,
  };
}

export function makeNodeDetail(overrides: Partial<NodeDetailDTO> = {}): NodeDetailDTO {
  return {
    node: makeNode(),
    ip_provider: null,
    dns_provider: null,
    chains: [makeChain()],
    mtls_cert: {
      status: 'valid',
      days_left: 74,
      subject_cn: 'edge-eu-01',
    },
    xray_status: {
      xray_up: true,
      active_users: 12,
      last_config_hash: 'e4b2c109abcdef12',
      last_error: '',
      last_seen_at: '2026-12-01T00:10:00Z',
      last_xray_version: '25.1.1',
    },
    latest_metrics: {
      ts: 1700000000,
      cpu_pct: 24.5,
      mem_used_bytes: 536870912,
      mem_total_bytes: 2147483648,
      disk_used_pct: 32.0,
      load1: 0.42,
      net_rx_bps: 1250000,
      net_tx_bps: 2500000,
      active_users: 12,
      xray_up: true,
    },
    latest_ip_checks: [],
    ...overrides,
  };
}

export const SAMPLE_CORES: CoreSpecDTO[] = [
  {
    type: 'xray',
    display_name: 'Xray (VLESS)',
    config_format: 'json',
    template_format: 'json',
    default_config: { client_transport: 'xhttp' },
    capabilities: {
      supports_client_termination: true,
      supports_graceful_reload: true,
      supports_l4_passthrough: false,
      supports_live_user_sync: true,
      supports_raw_template: true,
      supports_traffic_stats: true,
    },
    fields: [
      {
        name: 'client_transport',
        label: 'Client Transport',
        type: 'string',
        default: 'xhttp',
        options: [
          { label: 'xhttp', value: 'xhttp' },
          { label: 'vision', value: 'vision' },
          { label: 'ws', value: 'ws' },
        ],
      },
    ],
  },
  {
    type: 'haproxy',
    display_name: 'HAProxy',
    config_format: 'haproxy',
    template_format: 'haproxy',
    default_config: {},
    capabilities: {
      supports_client_termination: false,
      supports_graceful_reload: true,
      supports_l4_passthrough: true,
      supports_live_user_sync: false,
      supports_raw_template: true,
      supports_traffic_stats: false,
    },
    fields: [],
  },
];
