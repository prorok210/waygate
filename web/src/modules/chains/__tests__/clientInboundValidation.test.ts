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

  it('supports sing-box named client inbounds, rejects UDP behind HAProxy with network reason, and checks entryPort collisions by network', () => {
    const singboxMulti: NodeDTO = {
      ...MOCK_NODES[0]!,
      id: 30,
      name: 'sb-edge-01',
      core_type: 'singbox',
      public_domain: 'sb.example.com',
      public_ipv4: '198.51.100.30',
      public_ipv6: '2001:db8::30',
      wg_ip: '10.250.0.30',
      behind_sni_mux: false,
      exit_sni_mux: false,
      client_inbounds: [
        {
          tag: 'anytls',
          is_default: true,
          enabled: true,
          protocol: 'anytls',
          network: 'tcp',
          transport: 'anytls',
          security_mode: 'tls',
          listen_port: 443,
          listen_scope: 'public',
          published_port: 443,
          sni: 'sb.example.com',
          behind_sni_mux: false,
          accept_proxy_protocol: false,
          supports_l4_passthrough: true,
          sni_routable: true,
          wire_tag_prefix: 'client-in-anytls',
        },
        {
          tag: 'hy2-443',
          is_default: false,
          enabled: true,
          protocol: 'hysteria2',
          network: 'udp',
          transport: 'hysteria2',
          security_mode: 'tls',
          listen_port: 443,
          listen_scope: 'public',
          published_port: 443,
          sni: 'sb.example.com',
          behind_sni_mux: false,
          supports_l4_passthrough: false,
          sni_routable: false,
          wire_tag_prefix: 'client-in-hy2-443',
        },
        {
          tag: 'vless-2443',
          is_default: false,
          enabled: true,
          protocol: 'vless',
          network: 'tcp',
          transport: 'vision',
          security_mode: 'reality',
          listen_port: 2443,
          listen_scope: 'public',
          published_port: 2443,
          sni: 'vision-sb.example.com',
          behind_sni_mux: false,
          supports_l4_passthrough: true,
          sni_routable: true,
          wire_tag_prefix: 'client-in-vless-2443',
        },
        {
          tag: 'disabled-tcp-3443',
          is_default: false,
          enabled: false,
          protocol: 'vless',
          network: 'tcp',
          transport: 'vision',
          security_mode: 'reality',
          listen_port: 3443,
          listen_scope: 'public',
          published_port: 3443,
          sni: 'off-sb.example.com',
          behind_sni_mux: false,
          supports_l4_passthrough: true,
          sni_routable: true,
          wire_tag_prefix: 'client-in-disabled-tcp-3443',
        },
      ],
    };

    const sbNodes = [singboxMulti, haNode];

    // Direct named TCP & UDP client inbounds on sing-box are accepted when entryPort === 0.
    for (const tag of ['anytls', 'hy2-443']) {
      const ok = analyzeChainDraft(
        makeDirectDraft({
          name: `sb-${tag}`,
          entryPort: 0,
          clientInboundTag: tag,
          hops: [
            {
              clientKey: 'h0',
              kind: 'node',
              nodeId: singboxMulti.id,
              gatewayId: null,
              transitFamily: 'ipv4',
              transitInboundTag: '',
              transitUuid: '',
            },
          ],
        }),
        { nodes: sbNodes, gateways: MOCK_GATEWAYS },
      );
      expect(ok.valid, `expected ${tag} to be valid`).toBe(true);
    }

    // Non-zero entryPort is rejected on direct named sing-box inbound.
    const nonZero = analyzeChainDraft(
      makeDirectDraft({
        name: 'sb-hy2-port',
        entryPort: 443,
        clientInboundTag: 'hy2-443',
        hops: [
          {
            clientKey: 'h0',
            kind: 'node',
            nodeId: singboxMulti.id,
            gatewayId: null,
            transitFamily: 'ipv4',
            transitInboundTag: '',
            transitUuid: '',
          },
        ],
      }),
      { nodes: sbNodes, gateways: MOCK_GATEWAYS },
    );
    expect(nonZero.valid).toBe(false);
    expect(nonZero.issues.some((i) => i.field === 'entryPort')).toBe(true);

    // UDP :443 named inbound does NOT collide with primary TCP :443 entryPort.
    const noUdpTcpCollision = analyzeChainDraft(
      makeDirectDraft({
        name: 'sb-tcp-443',
        entryPort: 443,
        clientInboundTag: '',
        hops: [
          {
            clientKey: 'h0',
            kind: 'node',
            nodeId: singboxMulti.id,
            gatewayId: null,
            transitFamily: 'ipv4',
            transitInboundTag: '',
            transitUuid: '',
          },
        ],
      }),
      { nodes: sbNodes, gateways: MOCK_GATEWAYS },
    );
    expect(noUdpTcpCollision.valid).toBe(true);

    // Enabled TCP :2443 named inbound DOES collide with primary TCP entryPort 2443.
    const tcpCollision = analyzeChainDraft(
      makeDirectDraft({
        name: 'sb-tcp-2443-clash',
        entryPort: 2443,
        clientInboundTag: '',
        hops: [
          {
            clientKey: 'h0',
            kind: 'node',
            nodeId: singboxMulti.id,
            gatewayId: null,
            transitFamily: 'ipv4',
            transitInboundTag: '',
            transitUuid: '',
          },
        ],
      }),
      { nodes: sbNodes, gateways: MOCK_GATEWAYS },
    );
    expect(tcpCollision.valid).toBe(false);
    expect(tcpCollision.issues.some((i) => i.field === 'entryPort' && i.message.includes('vless-2443'))).toBe(
      true,
    );

    // Disabled TCP :3443 named inbound does NOT collide (matches backend graph.go).
    const disabledNoCollision = analyzeChainDraft(
      makeDirectDraft({
        name: 'sb-tcp-3443-ok',
        entryPort: 3443,
        clientInboundTag: '',
        hops: [
          {
            clientKey: 'h0',
            kind: 'node',
            nodeId: singboxMulti.id,
            gatewayId: null,
            transitFamily: 'ipv4',
            transitInboundTag: '',
            transitUuid: '',
          },
        ],
      }),
      { nodes: sbNodes, gateways: MOCK_GATEWAYS },
    );
    expect(disabledNoCollision.valid).toBe(true);

    // Named UDP inbound behind HAProxy explains network/protocol rather than security_mode.
    const udpBehindHa = analyzeChainDraft(
      makeDirectDraft({
        name: 'ha-sb-hy2',
        entryPort: 443,
        clientInboundTag: 'hy2-443',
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
            nodeId: singboxMulti.id,
            gatewayId: null,
            transitFamily: 'ipv4',
            transitInboundTag: '',
            transitUuid: '',
          },
        ],
      }),
      { nodes: sbNodes, gateways: MOCK_GATEWAYS },
    );
    expect(udpBehindHa.valid).toBe(false);
    const udpErr = udpBehindHa.issues.find((i) => i.field === 'clientInboundTag');
    expect(udpErr?.message).toContain('network "udp"');
    expect(udpErr?.message).toContain('hysteria2');
    expect(udpErr?.message).not.toContain('security_mode');

    // Primary UDP inbound behind HAProxy also explains network/protocol.
    const sbPrimaryUdp: NodeDTO = {
      ...singboxMulti,
      id: 31,
      name: 'sb-udp-primary',
      client_inbounds: [
        {
          ...singboxMulti.client_inbounds![1]!,
          is_default: true,
        },
      ],
    };
    const primaryUdpBehindHa = analyzeChainDraft(
      makeDirectDraft({
        name: 'ha-sb-udp-primary',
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
            nodeId: sbPrimaryUdp.id,
            gatewayId: null,
            transitFamily: 'ipv4',
            transitInboundTag: '',
            transitUuid: '',
          },
        ],
      }),
      { nodes: [sbPrimaryUdp, haNode], gateways: MOCK_GATEWAYS },
    );
    expect(primaryUdpBehindHa.valid).toBe(false);
    expect(
      primaryUdpBehindHa.issues.some((i) => i.message.includes('network "udp", protocol "hysteria2"')),
    ).toBe(true);

    // HAProxy send_proxy_v2=true conflicts with sing-box TCP inbound accept_proxy_protocol=false.
    const haProxyV2: NodeDTO = {
      ...haNode,
      id: 32,
      name: 'edge-proxy-v2',
      core_config: { default_listen_port: 443, sni_routing_mode: 'auto', send_proxy_v2: true },
    };
    const proxyMismatch = analyzeChainDraft(
      makeDirectDraft({
        name: 'ha-v2-sb-mismatch',
        entryPort: 443,
        clientInboundTag: 'anytls',
        hops: [
          {
            clientKey: 'h0',
            kind: 'node',
            nodeId: haProxyV2.id,
            gatewayId: null,
            transitFamily: 'ipv4',
            transitInboundTag: '',
            transitUuid: '',
          },
          {
            clientKey: 'h1',
            kind: 'node',
            nodeId: singboxMulti.id,
            gatewayId: null,
            transitFamily: 'ipv4',
            transitInboundTag: '',
            transitUuid: '',
          },
        ],
      }),
      { nodes: [singboxMulti, haProxyV2], gateways: MOCK_GATEWAYS },
    );
    expect(proxyMismatch.valid).toBe(false);
    expect(proxyMismatch.issues.some((i) => i.message.includes('send_proxy_v2=true'))).toBe(true);

    // Named inbound on HAProxy-only chain reports Xray or sing-box.
    const haOnly = analyzeChainDraft(
      makeDirectDraft({
        name: 'ha-only-named',
        entryPort: 0,
        clientInboundTag: 'anytls',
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
        ],
      }),
      { nodes: [haNode], gateways: MOCK_GATEWAYS },
    );
    expect(haOnly.valid).toBe(false);
    expect(haOnly.issues.some((i) => i.message.includes('Xray or sing-box'))).toBe(true);
  });
});
