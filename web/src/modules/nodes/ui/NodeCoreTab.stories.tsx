import { http, HttpResponse } from 'msw';
import { fn } from 'storybook/test';
import preview from '../../../../.storybook/preview';
import { MOCK_CHAINS, MOCK_NODES } from '@/app/mocks/fixtures';
import { buildMockNodeConfig, buildMockNodeDetail } from '@/app/mocks/fixturesNodeDetail';
import { handlers } from '@/app/mocks/handlers';
import { NodeCoreTab } from './NodeCoreTab';

const xrayDetail = buildMockNodeDetail(1)!;
const haproxyDetail = buildMockNodeDetail(2)!;

const meta = preview.meta({
  title: 'Nodes/NodeCoreTab',
  component: NodeCoreTab,
  parameters: { useMsw: true },
  beforeEach({ msw }) {
    msw.use(...handlers);
  },
  args: {
    detail: {
      ...xrayDetail,
      node: {
        ...xrayDetail.node,
        core_type: 'xray',
        core_configured: true,
        core_running: true,
        last_core_version: '25.5.1',
        installed_cores: [
          { type: 'xray', available: true, version: '25.5.1', service_active: true, managed: true },
          { type: 'haproxy', available: false, service_active: false, managed: false },
        ],
      },
    },
    chains: MOCK_CHAINS,
    nodes: MOCK_NODES,
    activatingCore: null,
    coreSwitchPending: false,
    syncPending: false,
    restartPending: false,
    coreInstallStatus: null,
    coreInstallActive: false,
    onActivateCore: fn(),
    onDeactivateCore: fn(),
    onSync: fn(),
    onRestart: fn(),
    onOpenXrayInstall: fn(),
    onDismissCoreInstall: fn(),
    onDirtyChange: fn(),
  },
});

export const ActiveXray = meta.story({});

export const ActiveXrayWithInstallProgress = meta.story({
  args: {
    coreInstallActive: true,
    coreInstallStatus: {
      job_id: 'inst-core-tab-1',
      core_type: 'xray',
      state: 'testing',
      version: 'v25.6.0',
      previous_version: 'v25.5.1',
      progress_pct: 72,
    },
  },
});

export const ActiveHAProxy = meta.story({
  args: {
    detail: {
      ...haproxyDetail,
      node: {
        ...haproxyDetail.node,
        core_type: 'haproxy',
        core_configured: true,
        core_running: true,
        last_core_version: '2.8.5',
        installed_cores: [
          { type: 'haproxy', available: true, version: '2.8.5', service_active: true, managed: false },
          { type: 'xray', available: false, service_active: false, managed: false },
        ],
      },
    },
  },
});

export const UnconfiguredCoreSetup = meta.story({
  args: {
    detail: {
      ...xrayDetail,
      node: {
        ...xrayDetail.node,
        core_type: 'none',
        core_configured: false,
        core_running: false,
        installed_cores: [
          { type: 'xray', available: false, service_active: false, managed: false },
          { type: 'haproxy', available: true, version: '2.8.5', service_active: false, managed: false },
        ],
      },
    },
  },
});

export const RussianLocale = meta.story({
  globals: {
    locale: 'ru',
  },
});

const tlsSplitCoreConfig: Record<string, unknown> = {
  client_transport: 'xhttp',
  transit_transport: 'xhttp',
  security_mode: 'tls',
  tls_cert_file: '/etc/ssl/certs/waygate.pem',
  tls_key_file: '/etc/ssl/private/waygate.key',
  tls_sni: 'origin.example.com',
  tls_alpn: ['h2', 'http/1.1'],
  tls_reject_unknown_sni: true,
  cdn_host: 'edge-cdn.example.com',
  cdn_port: 443,
  xhttp_host: 'cdn.example.com',
  xhttp_download: {
    enabled: true,
    target_mode: 'explicit',
    address: 'dl-cdn.example.com',
    port: 443,
    security: 'tls',
    sni: 'dl-cdn.example.com',
    alpn: ['h2'],
  },
};

export const ActiveXrayTlsCdnSplit = meta.story({
  beforeEach({ msw }) {
    const snap = buildMockNodeConfig(1)!;
    msw.use(
      http.get('/api/v1/nodes/1/config', () =>
        HttpResponse.json({ ...snap, core_config: tlsSplitCoreConfig }),
      ),
      ...handlers,
    );
  },
  args: {
    detail: {
      ...xrayDetail,
      node: {
        ...xrayDetail.node,
        core_type: 'xray',
        core_configured: true,
        core_running: true,
        last_core_version: '25.5.1',
        core_config: tlsSplitCoreConfig,
        client_inbounds: undefined,
      },
    },
  },
});

const noneLoopbackCoreConfig: Record<string, unknown> = {
  client_transport: 'xhttp',
  transit_transport: 'xhttp',
  security_mode: 'none',
  none_listen_addr: '127.0.0.1',
  tls_sni: 'tunnel.example.com',
  tls_alpn: ['h2'],
  cdn_host: 'edge-tunnel.example.com',
  cdn_port: 443,
  xhttp_download: {
    enabled: true,
    target_mode: 'node',
    node_id: 2,
  },
};

export const ActiveXrayNoneLoopback = meta.story({
  beforeEach({ msw }) {
    const snap = buildMockNodeConfig(1)!;
    msw.use(
      http.get('/api/v1/nodes/1/config', () =>
        HttpResponse.json({ ...snap, core_config: noneLoopbackCoreConfig }),
      ),
      ...handlers,
    );
  },
  args: {
    detail: {
      ...xrayDetail,
      node: {
        ...xrayDetail.node,
        core_type: 'xray',
        core_configured: true,
        core_running: true,
        last_core_version: '25.5.1',
        core_config: noneLoopbackCoreConfig,
        client_inbounds: undefined,
      },
    },
  },
});

const singboxMultiprotocolConfig: Record<string, unknown> = {
  log_level: 'warn',
  transit_port: 8444,
  transit_transport: 'vision',
  reality_mode: 'self_steal',
  reality_sni: 'cdn.example.com',
  cover_tls_port: 9443,
  domain_strategy: 'auto',
  block_private_ips: 'auto',
  sniff: true,
  client_inbounds: [
    {
      tag: 'hy2-8443',
      label: 'Hysteria2 Edge',
      protocol: 'hysteria2',
      port: 8443,
      security_mode: 'tls',
      tls_cert_file: '/etc/sing-box/cert.pem',
      tls_key_file: '/etc/sing-box/key.pem',
      tls_sni: 'hy2.example.com',
      port_hopping: '20000-20020',
      obfs: 'salamander',
      up_mbps: 100,
      down_mbps: 200,
    },
    {
      tag: 'tuic-9443',
      label: 'TUIC v5 Backup',
      protocol: 'tuic',
      port: 9443,
      security_mode: 'tls',
      tls_cert_file: '/etc/sing-box/cert.pem',
      tls_key_file: '/etc/sing-box/key.pem',
      tls_sni: 'tuic.example.com',
      congestion_control: 'bbr',
      zero_rtt_handshake: true,
    },
  ],
};

const singboxMswHandlers = [
  http.get('/api/v1/nodes/1/config', () => {
    const snap = buildMockNodeConfig(1)!;
    return HttpResponse.json({
      ...snap,
      core_type: 'singbox',
      core_config: singboxMultiprotocolConfig,
      rendered_config: JSON.stringify(
        { log: { level: 'warn' }, inbounds: [{ type: 'hysteria2', tag: 'client-in-hy2-8443' }] },
        null,
        2,
      ),
    });
  }),
  ...handlers,
];

const singboxStoryArgs = {
  onOpenSingboxInstall: fn(),
  detail: {
    ...xrayDetail,
    node: {
      ...xrayDetail.node,
      core_type: 'singbox',
      core_configured: true,
      core_running: true,
      last_core_version: '1.12.0',
      installed_cores: [
        { type: 'singbox', available: true, version: '1.12.0', service_active: true, managed: true },
      ],
      core_config: singboxMultiprotocolConfig,
    },
  },
};

export const ActiveSingbox = meta.story({
  beforeEach({ msw }) {
    msw.use(...singboxMswHandlers);
  },
  args: singboxStoryArgs,
});

const singboxExternalRealityConfig: Record<string, unknown> = {
  ...singboxMultiprotocolConfig,
  reality_mode: 'external',
  reality_sni: 'cdn.example.com',
  reality_dest: 'cdn.example.com:443',
  cover_tls_port: 0,
};

export const ActiveSingboxExternalReality = meta.story({
  beforeEach({ msw }) {
    msw.use(
      http.get('/api/v1/nodes/1/config', () => {
        const snap = buildMockNodeConfig(1)!;
        return HttpResponse.json({
          ...snap,
          core_type: 'singbox',
          core_config: singboxExternalRealityConfig,
          rendered_config: JSON.stringify(
            { log: { level: 'warn' }, inbounds: [{ type: 'hysteria2', tag: 'client-in-hy2-8443' }] },
            null,
            2,
          ),
        });
      }),
      ...handlers,
    );
  },
  args: {
    ...singboxStoryArgs,
    detail: {
      ...singboxStoryArgs.detail,
      node: {
        ...singboxStoryArgs.detail.node,
        reality_mode: 'external',
        reality_sni: 'cdn.example.com',
        reality_dest: 'cdn.example.com:443',
        cover_tls_port: 0,
        core_config: singboxExternalRealityConfig,
      },
    },
  },
});

export const ActiveSingboxRussian = meta.story({
  beforeEach({ msw }) {
    msw.use(...singboxMswHandlers);
  },
  args: singboxStoryArgs,
  globals: {
    locale: 'ru',
  },
});

const singboxManagedAcmeConfig: Record<string, unknown> = {
  ...singboxMultiprotocolConfig,
  client_inbounds: [
    {
      tag: 'hy2-443',
      label: 'Hysteria2 ACME',
      protocol: 'hysteria2',
      port: 443,
      security_mode: 'tls',
      tls_cert_source: 'managed_acme',
      tls_acme_challenge: 'dns01',
      tls_sni: 'hy2.example.com',
    },
    {
      tag: 'anytls-9443',
      label: 'AnyTLS ALPN',
      protocol: 'anytls',
      port: 9443,
      security_mode: 'tls',
      tls_cert_source: 'managed_acme',
      tls_acme_challenge: 'tls_alpn01',
      tls_sni: 'any.example.com',
    },
  ],
};

export const ActiveSingboxManagedAcme = meta.story({
  beforeEach({ msw }) {
    const snap = buildMockNodeConfig(1)!;
    msw.use(
      http.get('/api/v1/nodes/1/config', () =>
        HttpResponse.json({
          ...snap,
          core_type: 'singbox',
          core_config: singboxManagedAcmeConfig,
          rendered_config: JSON.stringify(
            { log: { level: 'warn' }, inbounds: [{ type: 'hysteria2', tag: 'client-in-hy2-443' }] },
            null,
            2,
          ),
        }),
      ),
      http.get('/api/v1/nodes/1/tls-certs', () =>
        HttpResponse.json({
          items: [
            {
              id: 501,
              node_id: 1,
              domain: 'hy2.example.com',
              challenge_type: 'dns01',
              dns_provider_id: 2,
              status: 'valid',
              not_after: '2026-09-30T00:00:00Z',
              issuer: "Let's Encrypt",
              has_cert: true,
              created_at: '2026-06-01T00:00:00Z',
              updated_at: '2026-06-01T00:00:00Z',
            },
            {
              id: 502,
              node_id: 1,
              domain: 'any.example.com',
              challenge_type: 'tls_alpn01',
              status: 'expiring',
              not_after: '2026-06-25T00:00:00Z',
              issuer: "Let's Encrypt",
              has_cert: true,
              created_at: '2026-03-25T00:00:00Z',
              updated_at: '2026-06-01T00:00:00Z',
            },
          ],
        }),
      ),
      ...handlers,
    );
  },
  args: {
    ...singboxStoryArgs,
    detail: {
      ...singboxStoryArgs.detail,
      node: {
        ...singboxStoryArgs.detail.node,
        core_config: singboxManagedAcmeConfig,
      },
    },
  },
});

const flexibleGrpcTlsConfig: Record<string, unknown> = {
  client_transport: 'xhttp',
  transit_transport: 'grpc',
  transit_port: 8444,
  transit_grpc_service_name: 'TransitEdgeSvc',
  transit_security_mode: 'tls',
  transit_tls_cert_source: 'managed_acme',
  transit_tls_acme_challenge: 'dns01',
  transit_sni: 'tr-edge.example.com',
  transit_alpn: ['h2'],
  transit_cdn_host: 'cdn-tr.example.com',
  transit_cdn_port: 443,
};

export const ActiveXrayFlexibleGrpcTls = meta.story({
  beforeEach({ msw }) {
    const snap = buildMockNodeConfig(1)!;
    msw.use(
      http.get('/api/v1/nodes/1/config', () =>
        HttpResponse.json({ ...snap, core_config: flexibleGrpcTlsConfig }),
      ),
      ...handlers,
    );
  },
  args: {
    detail: {
      ...xrayDetail,
      node: {
        ...xrayDetail.node,
        core_type: 'xray',
        core_configured: true,
        core_running: true,
        last_core_version: '25.5.1',
        core_config: flexibleGrpcTlsConfig,
        client_inbounds: undefined,
      },
    },
  },
});
