import { fn } from 'storybook/test';
import preview from '../../../../.storybook/preview';
import type { Schemas } from '@/api/types';
import { MOCK_CHAINS, MOCK_GATEWAYS, MOCK_NODES } from '@/app/mocks/fixtures';
import { ChainProbeSection } from './ChainProbeSection';
import { ChainProbeTable } from './ChainProbeTable';

const SAMPLE_CHAIN: Schemas['ChainDTO'] = MOCK_CHAINS[0]!;
const NODE_A = MOCK_NODES[0]!;
const NODE_B = MOCK_NODES[1] ?? MOCK_NODES[0]!;

const PAYLOAD_PASS: Schemas['ChainProbeResultDTO'] = {
  chain_id: SAMPLE_CHAIN.id,
  ok: true,
  status: 'ok',
  payload_probe: true,
  payload_bytes: 65536,
  hops: [
    {
      hop_order: 1,
      from_kind: 'node',
      to_kind: 'node',
      from_node_id: NODE_A.id,
      from_gateway_id: null,
      from_node_name: NODE_A.name,
      from_gateway_name: null,
      to_node_id: NODE_B.id,
      to_gateway_id: null,
      to_node_name: NODE_B.name,
      to_gateway_name: null,
      transit_family: 'ipv4',
      active_family: 'ipv4',
      target: '198.51.100.20:8444',
      ok: true,
      status: 'ok',
      rtt_ms: 48,
      bytes_read: 65536,
    },
  ],
};

const PAYLOAD_STALL_AND_HANDSHAKE: Schemas['ChainProbeResultDTO'] = {
  chain_id: SAMPLE_CHAIN.id,
  ok: false,
  status: 'failed',
  payload_probe: true,
  payload_bytes: 65536,
  error: 'payload transfer stalled after 16384/65536 bytes: context deadline exceeded',
  hops: [
    {
      hop_order: 1,
      from_kind: 'node',
      to_kind: 'node',
      from_node_id: NODE_A.id,
      from_gateway_id: null,
      from_node_name: NODE_A.name,
      from_gateway_name: null,
      to_node_id: NODE_B.id,
      to_gateway_id: null,
      to_node_name: NODE_B.name,
      to_gateway_name: null,
      transit_family: 'ipv4',
      target: '198.51.100.20:8444',
      ok: false,
      status: 'failed',
      rtt_ms: 1004,
      failure_stage: 'payload',
      bytes_read: 16384,
      payload_stall: true,
      error: 'payload transfer stalled after 16384/65536 bytes: context deadline exceeded',
    },
    {
      hop_order: 2,
      from_kind: 'node',
      to_kind: 'node',
      from_node_id: NODE_B.id,
      from_gateway_id: null,
      from_node_name: NODE_B.name,
      from_gateway_name: null,
      to_node_id: NODE_A.id,
      to_gateway_id: null,
      to_node_name: NODE_A.name,
      to_gateway_name: null,
      transit_family: 'ipv6',
      target: '[2001:db8::10]:8444',
      ok: false,
      status: 'failed',
      rtt_ms: 18,
      failure_stage: 'handshake',
      error: 'tls: protocol version not supported',
    },
  ],
};

const PREFER_DEGRADED_ON_STALL: Schemas['ChainProbeResultDTO'] = {
  chain_id: SAMPLE_CHAIN.id,
  ok: true,
  status: 'degraded',
  degraded: true,
  payload_probe: true,
  payload_bytes: 65536,
  error:
    'primary ipv6 failed (payload transfer stalled after 16384/65536 bytes: context deadline exceeded); using fallback ipv4',
  hops: [
    {
      hop_order: 1,
      from_kind: 'node',
      to_kind: 'node',
      from_node_id: NODE_A.id,
      from_gateway_id: null,
      from_node_name: NODE_A.name,
      from_gateway_name: null,
      to_node_id: NODE_B.id,
      to_gateway_id: null,
      to_node_name: NODE_B.name,
      to_gateway_name: null,
      transit_family: 'ipv6_prefer',
      active_family: 'ipv4',
      target: '198.51.100.20:8444',
      ok: true,
      status: 'degraded',
      degraded: true,
      rtt_ms: 52,
      bytes_read: 65536,
      primary_target: '[2001:db8::20]:8444',
      primary_ok: false,
      primary_failure_stage: 'payload',
      primary_bytes_read: 16384,
      primary_payload_stall: true,
      primary_error: 'payload transfer stalled after 16384/65536 bytes: context deadline exceeded',
      fallback_target: '198.51.100.20:8444',
      fallback_ok: true,
      fallback_rtt_ms: 52,
      fallback_bytes_read: 65536,
      error:
        'primary ipv6 failed (payload transfer stalled after 16384/65536 bytes: context deadline exceeded); using fallback ipv4',
    },
  ],
};

const BACKUP_TRANSIT_DEGRADED_ON_STALL: Schemas['ChainProbeResultDTO'] = {
  chain_id: SAMPLE_CHAIN.id,
  ok: true,
  status: 'degraded',
  degraded: true,
  payload_probe: true,
  payload_bytes: 65536,
  error:
    'primary transit failed (payload transfer stalled after 16384/65536 bytes: context deadline exceeded); using backup transit ws-cdn',
  hops: [
    {
      hop_order: 1,
      from_kind: 'node',
      to_kind: 'node',
      from_node_id: NODE_A.id,
      from_gateway_id: null,
      from_node_name: NODE_A.name,
      from_gateway_name: null,
      to_node_id: NODE_B.id,
      to_gateway_id: null,
      to_node_name: NODE_B.name,
      to_gateway_name: null,
      transit_family: 'ipv4',
      active_family: 'ipv4',
      transit_inbound_tag: '',
      fallback_transit_inbound_tag: 'ws-cdn',
      active_transit_inbound_tag: 'ws-cdn',
      target: 'cdn.example.com:443',
      ok: true,
      status: 'degraded',
      degraded: true,
      rtt_ms: 41,
      bytes_read: 65536,
      primary_target: '198.51.100.20:8444',
      primary_ok: false,
      primary_failure_stage: 'payload',
      primary_bytes_read: 16384,
      primary_payload_stall: true,
      primary_error: 'payload transfer stalled after 16384/65536 bytes: context deadline exceeded',
      fallback_target: 'cdn.example.com:443',
      fallback_ok: true,
      fallback_rtt_ms: 41,
      fallback_bytes_read: 65536,
      error:
        'primary transit failed (payload transfer stalled after 16384/65536 bytes: context deadline exceeded); using backup transit ws-cdn',
    },
  ],
};

const meta = preview.meta({
  title: 'Modules/Chains/ChainProbeTable',
  component: ChainProbeTable,
  parameters: { layout: 'padded' },
  args: {
    chain: SAMPLE_CHAIN,
    nodes: MOCK_NODES,
    gateways: MOCK_GATEWAYS,
    probeUrl: '',
    onProbeUrlChange: fn(),
    payloadProbe: true,
    onPayloadProbeChange: fn(),
  },
});

export const PayloadProbePass = meta.story({
  args: {
    probeResult: PAYLOAD_PASS,
  },
});

export const PayloadStallAndHandshakeFailure = meta.story({
  args: {
    probeResult: PAYLOAD_STALL_AND_HANDSHAKE,
  },
});

export const PreferFailoverOnPayloadStall = meta.story({
  args: {
    probeResult: PREFER_DEGRADED_ON_STALL,
  },
});

export const BackupTransitFailoverOnPayloadStall = meta.story({
  args: {
    probeResult: BACKUP_TRANSIT_DEGRADED_ON_STALL,
  },
});

export const PayloadProbeMobileRu = meta.story({
  args: {
    probeResult: PAYLOAD_STALL_AND_HANDSHAKE,
  },
  globals: {
    locale: 'ru',
    viewport: { value: 'mobile', isRotated: false },
  },
});

export const CollapsedWithPayloadToggle = meta.story({
  args: {
    probeResult: null,
  },
  render: (args) => (
    <ChainProbeSection
      chain={args.chain}
      nodes={args.nodes}
      gateways={args.gateways}
      probeResult={null}
      probeError={null}
      probeUrl=""
      onProbeUrlChange={fn()}
      payloadProbe={args.payloadProbe}
      onPayloadProbeChange={fn()}
    />
  ),
});
