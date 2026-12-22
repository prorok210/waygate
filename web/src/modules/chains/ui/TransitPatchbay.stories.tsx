import { expect, fn } from 'storybook/test';
import preview from '../../../../.storybook/preview';
import type { Schemas } from '@/api/types';
import { MOCK_CHAINS, MOCK_GATEWAYS, MOCK_NODES } from '@/app/mocks/fixtures';
import { TransitPatchbay } from './TransitPatchbay';

const HAPROXY_CUSTOM_DEFAULT_NODE: Schemas['NodeDTO'] = {
  ...MOCK_NODES[1]!,
  id: 20,
  name: 'edge-ha-8443',
  core_type: 'haproxy',
  core_config: {
    ...(MOCK_NODES[1]!.core_config ?? {}),
    default_listen_port: 8443,
  },
};

const XRAY_DEFAULT_CHAIN: Schemas['ChainDTO'] = {
  ...MOCK_CHAINS[1]!,
  id: 10,
  name: 'us-xray-default',
  entry_port: 0,
  hops: [
    {
      ...MOCK_CHAINS[1]!.hops[0]!,
      node_id: 3,
      node_name: 'exit-us-03',
    },
  ],
};

const HAPROXY_DEFAULT_CHAIN: Schemas['ChainDTO'] = {
  ...MOCK_CHAINS[0]!,
  id: 11,
  name: 'eu-ha-8443-default',
  entry_port: 0,
  hops: [
    {
      ...MOCK_CHAINS[0]!.hops[0]!,
      node_id: 20,
      node_name: 'edge-ha-8443',
    },
    MOCK_CHAINS[0]!.hops[1]!,
  ],
};

const PROBE_RESULT: Schemas['ChainProbeResultDTO'] = {
  chain_id: 1,
  ok: true,
  degraded: false,
  status: 'ok',
  hops: [
    {
      hop_order: 0,
      from_kind: 'node',
      from_node_id: 2,
      from_node_name: 'edge-eu-01',
      from_gateway_id: null,
      from_gateway_name: null,
      to_kind: 'node',
      to_node_id: 1,
      to_node_name: 'core-de-02',
      to_gateway_id: null,
      to_gateway_name: null,
      transit_family: 'wg0',
      target: '10.250.0.2:8444',
      ok: true,
      rtt_ms: 14,
      skipped: true,
    },
    {
      hop_order: 1,
      from_kind: 'node',
      from_node_id: 1,
      from_node_name: 'core-de-02',
      from_gateway_id: null,
      from_gateway_name: null,
      to_kind: 'gateway',
      to_node_id: null,
      to_node_name: null,
      to_gateway_id: 1,
      to_gateway_name: 'gw-egress-01',
      transit_family: 'auto',
      target: '203.0.113.55:443',
      ok: true,
      rtt_ms: 21,
    },
  ],
  gateway_probe: {
    ok: true,
    rtt_ms: 28,
    egress_ip: '203.0.113.55',
    probed_at: '2026-12-02T14:58:00Z',
  },
};

const XRAY_SNI_MUX_NODE: Schemas['NodeDTO'] = {
  ...MOCK_NODES[2]!,
  id: 21,
  name: 'exit-us-sni-04',
  core_type: 'xray',
  direct_port: 8443,
  exit_sni_mux: true,
  behind_sni_mux: true,
};

const XRAY_SNI_MUX_CHAIN: Schemas['ChainDTO'] = {
  ...XRAY_DEFAULT_CHAIN,
  id: 12,
  name: 'us-xray-snimux',
  entry_port: 0,
  hops: [
    {
      ...MOCK_CHAINS[1]!.hops[0]!,
      node_id: 21,
      node_name: 'exit-us-sni-04',
    },
  ],
};

const meta = preview.meta({
  title: 'Chains/TransitPatchbay',
  component: TransitPatchbay,
  args: {
    chain: MOCK_CHAINS[0]!,
    nodes: [...MOCK_NODES, HAPROXY_CUSTOM_DEFAULT_NODE, XRAY_SNI_MUX_NODE],
    gateways: MOCK_GATEWAYS,
    onInspect: fn(),
  },
});

export const XrayEntryDefaultPortZero = meta.story({
  args: {
    chain: XRAY_DEFAULT_CHAIN,
  },
  play: async ({ canvas, canvasElement }) => {
    await expect(canvasElement.textContent).not.toMatch(/:Auto\b/i);
    await expect(canvasElement.textContent).toContain(':443 (default)');
    await expect(canvas.getByTestId('hop-capsule-0').textContent).toContain(':443 (default)');
  },
});

export const XraySniMuxEntry = meta.story({
  args: {
    chain: XRAY_SNI_MUX_CHAIN,
  },
  play: async ({ canvas, canvasElement }) => {
    await expect(canvasElement.textContent).toContain(':443 (default)');
    await expect(canvas.getByTestId('hop-capsule-0').textContent).toContain(':8443');
  },
});

export const HaproxyCustomDefaultPort = meta.story({
  args: {
    chain: HAPROXY_DEFAULT_CHAIN,
  },
  play: async ({ canvasElement }) => {
    await expect(canvasElement.textContent).toContain(':8443 (default)');
  },
});

export const ExplicitPortWithProbeTelemetry = meta.story({
  args: {
    chain: MOCK_CHAINS[0]!,
    probeResult: PROBE_RESULT,
  },
});

export const MobileLayout = meta.story({
  args: {
    chain: HAPROXY_DEFAULT_CHAIN,
    modeOverride: 'mobile',
  },
});

export const RussianLocale = meta.story({
  globals: { locale: 'ru' },
  args: {
    chain: XRAY_DEFAULT_CHAIN,
  },
});
