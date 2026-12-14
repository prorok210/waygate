import { http, HttpResponse } from 'msw';
import { fn } from 'storybook/test';
import preview from '../../../../../.storybook/preview';
import { MOCK_CHAINS, MOCK_NODES } from '@/app/mocks/fixtures';
import { buildMockNodeConfig } from '@/app/mocks/fixturesNodeDetail';
import { handlers } from '@/app/mocks/handlers';
import { NodeConfigWorkbench } from './NodeConfigWorkbench';

const primaryNode = MOCK_NODES[0]!;

function withCoreConfigHandler(coreConfig: Record<string, unknown>) {
  const base = buildMockNodeConfig(primaryNode.id)!;
  return [
    ...handlers,
    http.get(`/api/v1/nodes/${primaryNode.id}/config`, () =>
      HttpResponse.json({
        ...base,
        core_type: 'xray',
        config_mode: 'managed',
        core_config: coreConfig,
      }),
    ),
  ];
}

const tlsSplitConfig: Record<string, unknown> = {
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
    xhttp_host: 'dl-cdn.example.com',
    xhttp_path: '/dl',
  },
};

const noneLoopbackNodeSplitConfig: Record<string, unknown> = {
  client_transport: 'xhttp',
  transit_transport: 'xhttp',
  security_mode: 'none',
  none_listen_addr: '127.0.0.1',
  tls_alpn: ['h2'],
  xhttp_download: {
    enabled: true,
    target_mode: 'node',
    node_id: MOCK_NODES[1]?.id ?? 2,
    port: 443,
  },
};

const noneVisionErrorConfig: Record<string, unknown> = {
  client_transport: 'vision',
  transit_transport: 'xhttp',
  security_mode: 'none',
  none_listen_addr: '127.0.0.1',
};

const meta = preview.meta({
  title: 'Nodes/NodeConfigWorkbench',
  component: NodeConfigWorkbench,
  beforeEach({ msw }) {
    msw.use(...handlers);
  },
  args: {
    nodeId: primaryNode.id,
    agentAddr: primaryNode.agent_addr,
    node: primaryNode,
    chains: MOCK_CHAINS,
    nodes: MOCK_NODES,
    onDirtyChange: fn(),
    onSaveSuccess: fn(),
  },
});

export const DefaultReality = meta.story({});

export const TlsCdnAndExplicitSplit = meta.story({
  beforeEach({ msw }) {
    msw.use(...withCoreConfigHandler(tlsSplitConfig));
  },
  args: {
    node: { ...primaryNode, core_config: tlsSplitConfig },
  },
});

export const NoneLoopbackWithNodeSplit = meta.story({
  beforeEach({ msw }) {
    msw.use(...withCoreConfigHandler(noneLoopbackNodeSplitConfig));
  },
  args: {
    node: { ...primaryNode, public_domain: '', core_config: noneLoopbackNodeSplitConfig },
  },
});

export const NoneVisionIncompatible = meta.story({
  beforeEach({ msw }) {
    msw.use(...withCoreConfigHandler(noneVisionErrorConfig));
  },
  args: {
    node: { ...primaryNode, client_transport: 'vision', core_config: noneVisionErrorConfig },
  },
});

export const RussianLocaleTlsSplit = meta.story({
  globals: {
    locale: 'ru',
  },
  beforeEach({ msw }) {
    msw.use(...withCoreConfigHandler(tlsSplitConfig));
  },
  args: {
    node: { ...primaryNode, core_config: tlsSplitConfig },
  },
});
