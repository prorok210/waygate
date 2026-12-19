import { describe, expect, it } from 'vitest';
import type { ChainDTO, NodeDTO } from '@/api/types';
import { MOCK_GATEWAYS, MOCK_NODES } from '@/app/mocks/fixtures';
import type { ChainDraft } from '../model/chainDraft';
import { resolveChainEntryPort, resolveHopDisplayPort } from '../model/chainEntryPort';
import { resolveNodeClientInbound } from '../model/clientInboundValidation';
import { analyzeChainDraft } from '../model/graphValidation';

const multiNode: NodeDTO = {
  ...MOCK_NODES[0]!,
  id: 1,
  name: 'core-de-02',
  behind_sni_mux: false,
  exit_sni_mux: false,
  client_inbounds: [
    {
      tag: '',
      is_default: true,
      enabled: true,
      protocol: 'vless',
      network: 'tcp',
      transport: 'xhttp',
      security_mode: 'reality',
      listen_port: 443,
      listen_scope: 'public',
      published_port: 443,
      sni: 'core-de-02.example.com',
      behind_sni_mux: false,
      supports_l4_passthrough: true,
      sni_routable: true,
      wire_tag_prefix: 'client',
    },
    {
      tag: 'vision-2443',
      label: 'Vision Backup',
      is_default: false,
      enabled: true,
      protocol: 'vless',
      network: 'tcp',
      transport: 'vision',
      security_mode: 'reality',
      listen_port: 2443,
      listen_scope: 'public',
      published_port: 2443,
      sni: 'vision.example.com',
      behind_sni_mux: false,
      supports_l4_passthrough: true,
      sni_routable: true,
      wire_tag_prefix: 'client-in-vision-2443',
    },
    {
      tag: 'mux-inb',
      is_default: false,
      enabled: true,
      protocol: 'vless',
      network: 'tcp',
      transport: 'xhttp',
      security_mode: 'reality',
      listen_port: 8445,
      listen_scope: 'loopback',
      published_port: 443,
      sni: 'mux.example.com',
      behind_sni_mux: true,
      supports_l4_passthrough: false,
      sni_routable: true,
      wire_tag_prefix: 'client-in-mux-inb',
    },
    {
      tag: 'disabled-inb',
      is_default: false,
      enabled: false,
      protocol: 'vless',
      network: 'tcp',
      transport: 'ws',
      security_mode: 'tls',
      listen_port: 2053,
      listen_scope: 'public',
      published_port: 2053,
      sni: 'off.example.com',
      behind_sni_mux: false,
      supports_l4_passthrough: true,
      sni_routable: true,
      wire_tag_prefix: 'client-in-disabled-inb',
    },
  ],
};

const haNode: NodeDTO = {
  ...MOCK_NODES[1]!,
  id: 2,
  name: 'edge-eu-01',
  core_type: 'haproxy',
  core_config: { default_listen_port: 443, sni_routing_mode: 'auto', send_proxy_v2: false },
};

const nodesById = new Map<number, NodeDTO>([
  [multiNode.id, multiNode],
  [haNode.id, haNode],
]);

function makeDirectDraft(overrides: Partial<ChainDraft> = {}): ChainDraft {
  return {
    name: 'direct-test',
    label: '',
    entryPort: 0,
    clientInboundTag: 'vision-2443',
    egressMode: 'direct',
    gatewayId: null,
    enabled: true,
    hops: [
      {
        clientKey: 'h0',
        kind: 'node',
        nodeId: multiNode.id,
        gatewayId: null,
        transitFamily: 'ipv4',
        transitInboundTag: '',
        transitUuid: '',
      },
    ],
    ...overrides,
  };
}

describe('clientInboundValidation & port resolution', () => {
  it('resolves entry & hop display ports for direct named inbound and HAProxy -> Xray(named)', () => {
    expect(resolveNodeClientInbound(multiNode, 'vision-2443')?.listen_port).toBe(2443);

    const directEntry = resolveChainEntryPort({
      entryPort: 0,
      hops: [{ hop_order: 0, kind: 'node', node_id: multiNode.id }],
      nodesById,
      clientInboundTag: 'vision-2443',
    });
    expect(directEntry).toMatchObject({ port: 2443, isDefault: false, source: 'inbound' });

    const haEntry = resolveChainEntryPort({
      entryPort: 443,
      hops: [
        { hop_order: 0, kind: 'node', node_id: haNode.id },
        { hop_order: 1, kind: 'node', node_id: multiNode.id },
      ],
      nodesById,
      clientInboundTag: 'vision-2443',
    });
    expect(haEntry).toMatchObject({ port: 443, isDefault: false, source: 'custom' });

    expect(
      resolveHopDisplayPort({
        node: multiNode,
        hopIndex: 1,
        entryPort: 443,
        role: 'client_termination',
        clientInboundTag: 'vision-2443',
      }),
    ).toEqual({ port: 2443, isDefault: false });
  });

  it('requires entryPort === 0 for direct named inbound and rejects unknown/disabled/non-L4 inbounds', () => {
    const okDirect = analyzeChainDraft(makeDirectDraft({ entryPort: 0 }), {
      nodes: [multiNode, haNode],
      gateways: MOCK_GATEWAYS,
    });
    expect(okDirect.valid).toBe(true);

    const nonZeroPort = analyzeChainDraft(makeDirectDraft({ entryPort: 2443 }), {
      nodes: [multiNode, haNode],
      gateways: MOCK_GATEWAYS,
    });
    expect(nonZeroPort.valid).toBe(false);
    expect(nonZeroPort.issues.some((i) => i.field === 'entryPort')).toBe(true);

    const disabledTag = analyzeChainDraft(makeDirectDraft({ clientInboundTag: 'disabled-inb' }), {
      nodes: [multiNode, haNode],
      gateways: MOCK_GATEWAYS,
    });
    expect(disabledTag.valid).toBe(false);
    expect(disabledTag.issues.some((i) => i.field === 'clientInboundTag')).toBe(true);

    const muxBehindHa = analyzeChainDraft(
      makeDirectDraft({
        entryPort: 443,
        clientInboundTag: 'mux-inb',
        hops: [
          {
            clientKey: 'h0',
            kind: 'node',
            nodeId: haNode.id,
            gatewayId: null,
            transitFamily: 'ipv4',
            transitInboundTag: '',
            transitUuid: '',
          },
          {
            clientKey: 'h1',
            kind: 'node',
            nodeId: multiNode.id,
            gatewayId: null,
            transitFamily: 'wg0',
            transitInboundTag: '',
            transitUuid: '',
          },
        ],
      }),
      { nodes: [multiNode, haNode], gateways: MOCK_GATEWAYS },
    );
    expect(muxBehindHa.valid).toBe(false);
    expect(muxBehindHa.issues.some((i) => i.field === 'clientInboundTag')).toBe(true);
  });

  it('allows HAProxy multi-SNI routing to two distinct inbounds on the same Xray node and blocks direct+non-wg0 coexistence', () => {
    const existingPrimaryViaHa: ChainDTO = {
      id: 50,
      name: 'ha-primary',
      label: '',
      entry_port: 443,
      client_inbound_tag: '',
      egress_mode: 'direct',
      gateway_id: null,
      enabled: true,
      hops: [
        {
          id: 1,
          hop_order: 0,
          kind: 'node',
          node_id: haNode.id,
          node_name: haNode.name,
          gateway_id: null,
          gateway_name: '',
          transit_family: 'ipv4',
          transit_inbound_tag: '',
          transit_uuid: '',
        },
        {
          id: 2,
          hop_order: 1,
          kind: 'node',
          node_id: multiNode.id,
          node_name: multiNode.name,
          gateway_id: null,
          gateway_name: '',
          transit_family: 'wg0',
          transit_inbound_tag: '',
          transit_uuid: '',
        },
      ],
      created_at: '',
      updated_at: '',
    };

    const secondNamedViaHa = analyzeChainDraft(
      makeDirectDraft({
        name: 'ha-vision',
        entryPort: 443,
        clientInboundTag: 'vision-2443',
        hops: [
          {
            clientKey: 'h0',
            kind: 'node',
            nodeId: haNode.id,
            gatewayId: null,
            transitFamily: 'ipv4',
            transitInboundTag: '',
            transitUuid: '',
          },
          {
            clientKey: 'h1',
            kind: 'node',
            nodeId: multiNode.id,
            gatewayId: null,
            transitFamily: 'wg0',
            transitInboundTag: '',
            transitUuid: '',
          },
        ],
      }),
      { nodes: [multiNode, haNode], gateways: MOCK_GATEWAYS, existingChains: [existingPrimaryViaHa] },
    );
    expect(secondNamedViaHa.valid).toBe(true);

    const existingDirectNamed: ChainDTO = {
      id: 51,
      name: 'direct-vision',
      label: '',
      entry_port: 0,
      client_inbound_tag: 'vision-2443',
      egress_mode: 'direct',
      gateway_id: null,
      enabled: true,
      hops: [
        {
          id: 3,
          hop_order: 0,
          kind: 'node',
          node_id: multiNode.id,
          node_name: multiNode.name,
          gateway_id: null,
          gateway_name: '',
          transit_family: 'ipv4',
          transit_inbound_tag: '',
          transit_uuid: '',
        },
      ],
      created_at: '',
      updated_at: '',
    };

    const nonWg0Clash = analyzeChainDraft(
      makeDirectDraft({
        name: 'ha-ipv4-clash',
        entryPort: 443,
        clientInboundTag: 'vision-2443',
        hops: [
          {
            clientKey: 'h0',
            kind: 'node',
            nodeId: haNode.id,
            gatewayId: null,
            transitFamily: 'ipv4',
            transitInboundTag: '',
            transitUuid: '',
          },
          {
            clientKey: 'h1',
            kind: 'node',
            nodeId: multiNode.id,
            gatewayId: null,
            transitFamily: 'ipv4',
            transitInboundTag: '',
            transitUuid: '',
          },
        ],
      }),
      { nodes: [multiNode, haNode], gateways: MOCK_GATEWAYS, existingChains: [existingDirectNamed] },
    );
    expect(nonWg0Clash.valid).toBe(false);
    expect(nonWg0Clash.issues.some((i) => i.message.includes('non-wg0'))).toBe(true);
  });

  it('validates named and default client inbounds on sing-box terminating nodes', () => {
    const singboxNode: NodeDTO = {
      ...MOCK_NODES[0]!,
      id: 3,
      name: 'sb-edge-01',
      core_type: 'singbox',
      client_inbounds: [
        {
          tag: 'hy2-8443',
          label: 'Hysteria2 Main',
          is_default: true,
          enabled: true,
          protocol: 'hysteria2',
          network: 'udp',
          transport: 'hysteria2',
          security_mode: 'tls',
          listen_port: 8443,
          listen_scope: 'public',
          published_port: 8443,
          sni: 'sb.example.com',
          behind_sni_mux: false,
          supports_l4_passthrough: false,
          sni_routable: false,
          wire_tag_prefix: 'client-in-hy2-8443',
        },
        {
          tag: 'tuic-9443',
          label: 'TUIC Secondary',
          is_default: false,
          enabled: true,
          protocol: 'tuic',
          network: 'udp',
          transport: 'tuic',
          security_mode: 'tls',
          listen_port: 9443,
          listen_scope: 'public',
          published_port: 9443,
          sni: 'sb.example.com',
          behind_sni_mux: false,
          supports_l4_passthrough: false,
          sni_routable: false,
          wire_tag_prefix: 'client-in-tuic-9443',
        },
        {
          tag: 'anytls-443',
          label: 'AnyTLS TCP',
          is_default: false,
          enabled: true,
          protocol: 'anytls',
          network: 'tcp',
          transport: 'anytls',
          security_mode: 'tls',
          listen_port: 443,
          listen_scope: 'public',
          published_port: 443,
          sni: 'anytls.example.com',
          behind_sni_mux: false,
          supports_l4_passthrough: true,
          sni_routable: true,
          wire_tag_prefix: 'client-in-anytls-443',
        },
      ],
    };

    const sbNodes = [singboxNode, haNode];

    // Direct sing-box chain selecting 2nd named client inbound (tuic-9443) is valid
    const directTuic = analyzeChainDraft(
      makeDirectDraft({
        name: 'sb-tuic-direct',
        entryPort: 0,
        clientInboundTag: 'tuic-9443',
        hops: [
          {
            clientKey: 'h0',
            kind: 'node',
            nodeId: singboxNode.id,
            gatewayId: null,
            transitFamily: 'ipv4',
            transitInboundTag: '',
            transitUuid: '',
          },
        ],
      }),
      { nodes: sbNodes, gateways: MOCK_GATEWAYS },
    );
    expect(directTuic.valid).toBe(true);

    // Direct sing-box chain with non-zero entryPort on named inbound is rejected
    const badPort = analyzeChainDraft(
      makeDirectDraft({
        name: 'sb-tuic-badport',
        entryPort: 9443,
        clientInboundTag: 'tuic-9443',
        hops: [
          {
            clientKey: 'h0',
            kind: 'node',
            nodeId: singboxNode.id,
            gatewayId: null,
            transitFamily: 'ipv4',
            transitInboundTag: '',
            transitUuid: '',
          },
        ],
      }),
      { nodes: sbNodes, gateways: MOCK_GATEWAYS },
    );
    expect(badPort.valid).toBe(false);
    expect(badPort.issues.some((i) => i.field === 'entryPort')).toBe(true);

    // UDP sing-box inbound behind HAProxy is rejected (both default hy2-8443 and named tuic-9443)
    const udpDefaultBehindHa = analyzeChainDraft(
      makeDirectDraft({
        name: 'ha-to-sb-hy2',
        entryPort: 443,
        clientInboundTag: '',
        hops: [
          {
            clientKey: 'h0',
            kind: 'node',
            nodeId: haNode.id,
            gatewayId: null,
            transitFamily: 'ipv4',
            transitInboundTag: '',
            transitUuid: '',
          },
          {
            clientKey: 'h1',
            kind: 'node',
            nodeId: singboxNode.id,
            gatewayId: null,
            transitFamily: 'wg0',
            transitInboundTag: '',
            transitUuid: '',
          },
        ],
      }),
      { nodes: sbNodes, gateways: MOCK_GATEWAYS },
    );
    expect(udpDefaultBehindHa.valid).toBe(false);
    expect(udpDefaultBehindHa.issues.some((i) => i.message.includes('UDP protocol'))).toBe(true);

    // TCP sing-box inbound (anytls-443) behind HAProxy is valid
    const tcpBehindHa = analyzeChainDraft(
      makeDirectDraft({
        name: 'ha-to-sb-anytls',
        entryPort: 443,
        clientInboundTag: 'anytls-443',
        hops: [
          {
            clientKey: 'h0',
            kind: 'node',
            nodeId: haNode.id,
            gatewayId: null,
            transitFamily: 'ipv4',
            transitInboundTag: '',
            transitUuid: '',
          },
          {
            clientKey: 'h1',
            kind: 'node',
            nodeId: singboxNode.id,
            gatewayId: null,
            transitFamily: 'wg0',
            transitInboundTag: '',
            transitUuid: '',
          },
        ],
      }),
      { nodes: sbNodes, gateways: MOCK_GATEWAYS },
    );
    expect(tcpBehindHa.valid).toBe(true);
  });
});
