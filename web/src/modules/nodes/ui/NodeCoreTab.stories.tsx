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
      ...handlers,
      http.get('/api/v1/nodes/1/config', () =>
        HttpResponse.json({ ...snap, core_config: tlsSplitCoreConfig }),
      ),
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
      ...handlers,
      http.get('/api/v1/nodes/1/config', () =>
        HttpResponse.json({ ...snap, core_config: noneLoopbackCoreConfig }),
      ),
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
