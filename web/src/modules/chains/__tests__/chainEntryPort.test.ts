import { describe, expect, it } from 'vitest';
import type { Schemas } from '@/api/types';
import {
  formatChainEntryPortSummary,
  formatHopMetadataLine,
  resolveChainEntryPort,
  resolveHopDisplayPort,
} from '../model/chainEntryPort';
import { makeGateway, makeNode } from './fixtures';

describe('chainEntryPort', () => {
  it('resolves entry_port=0 to 443 default for Xray entry node', () => {
    const xrayEntry = makeNode({ id: 1, name: 'edge-xray-01', core_type: 'xray' });
    const nodesById = new Map<number, Schemas['NodeDTO']>([[1, xrayEntry]]);

    const info = resolveChainEntryPort({
      entryPort: 0,
      hops: [{ hop_order: 0, kind: 'node', node_id: 1 }],
      nodesById,
    });

    expect(info).toEqual({
      port: 443,
      isDefault: true,
      source: 'xray_default',
      entryNodeName: 'edge-xray-01',
    });
  });

  it('resolves entry_port=0 to HAProxy default_listen_port when configured on hop 0', () => {
    const haproxyEntry = makeNode({
      id: 2,
      name: 'relay-ha-01',
      core_type: 'haproxy',
      core_config: { default_listen_port: 8443, sni_routing_mode: 'auto' },
    });
    const nodesById = new Map<number, Schemas['NodeDTO']>([[2, haproxyEntry]]);

    const info = resolveChainEntryPort({
      entryPort: 0,
      hops: [
        { hop_order: 1, kind: 'node', node_id: 99 },
        { hop_order: 0, kind: 'node', node_id: 2 },
      ],
      nodesById,
    });

    expect(info).toEqual({
      port: 8443,
      isDefault: true,
      source: 'haproxy_default',
      entryNodeName: 'relay-ha-01',
    });
  });

  it('falls back to 443 default when hop 0 node is absent or HAProxy omits default_listen_port', () => {
    const haproxyNoPort = makeNode({
      id: 3,
      name: 'relay-ha-default',
      core_type: 'haproxy',
      core_config: {},
    });
    const nodesById = new Map<number, Schemas['NodeDTO']>([[3, haproxyNoPort]]);

    expect(
      resolveChainEntryPort({
        entryPort: 0,
        hops: [{ hop_order: 0, kind: 'node', node_id: 3 }],
        nodesById,
      }),
    ).toEqual({
      port: 443,
      isDefault: true,
      source: 'haproxy_default',
      entryNodeName: 'relay-ha-default',
    });

    expect(
      resolveChainEntryPort({
        entryPort: 0,
        hops: [{ hop_order: 0, kind: 'node', node_id: 999 }],
        nodesById,
      }),
    ).toEqual({
      port: 443,
      isDefault: true,
      source: 'xray_default',
      entryNodeName: null,
    });
  });

  it('marks positive entry_port (including explicit 443 and custom 10443) as custom', () => {
    const xrayEntry = makeNode({ id: 1, name: 'edge-xray-01', core_type: 'xray' });
    const nodesById = new Map<number, Schemas['NodeDTO']>([[1, xrayEntry]]);

    expect(
      resolveChainEntryPort({
        entryPort: 443,
        hops: [{ hop_order: 0, kind: 'node', node_id: 1 }],
        nodesById,
      }),
    ).toEqual({
      port: 443,
      isDefault: false,
      source: 'custom',
      entryNodeName: 'edge-xray-01',
    });

    expect(
      resolveChainEntryPort({
        entryPort: 10443,
        hops: [{ hop_order: 0, kind: 'node', node_id: 1 }],
        nodesById,
      }),
    ).toEqual({
      port: 10443,
      isDefault: false,
      source: 'custom',
      entryNodeName: 'edge-xray-01',
    });
  });

  it('formats unambiguous summary strings without :Auto', () => {
    expect(formatChainEntryPortSummary({ port: 443, isDefault: true }, 'default')).toBe(':443 (default)');
    expect(formatChainEntryPortSummary({ port: 8443, isDefault: true }, 'по умолч.')).toBe(
      ':8443 (по умолч.)',
    );
    expect(formatChainEntryPortSummary({ port: 8443, isDefault: false }, 'default')).toBe(':8443');
  });

  it('resolves per-hop display port for HAProxy, SNI-mux/direct Xray entry hops, and transit hops', () => {
    const haproxyCustom = makeNode({
      id: 10,
      name: 'ha-custom-8443',
      core_type: 'haproxy',
      core_config: { default_listen_port: 8443 },
    });
    const xrayDirectNode = makeNode({
      id: 11,
      name: 'xray-direct-node',
      core_type: 'xray',
      direct_port: 9443,
      transit_port: 8445,
      exit_sni_mux: false,
      behind_sni_mux: false,
    });
    const xraySniMuxNode = makeNode({
      id: 12,
      name: 'xray-snimux-node',
      core_type: 'xray',
      direct_port: 9443,
      transit_port: 8445,
      exit_sni_mux: true,
      behind_sni_mux: true,
    });
    const xraySniMuxDefaultDirect = makeNode({
      id: 13,
      name: 'xray-snimux-default-direct',
      core_type: 'xray',
      direct_port: 0,
      transit_port: 8445,
      exit_sni_mux: true,
      behind_sni_mux: true,
    });

    // HAProxy at hop 0 or valid entry_relay follows entryPort or its own default_listen_port; misplaced egress never hijacks entryPort
    expect(resolveHopDisplayPort({ node: haproxyCustom, hopIndex: 0, entryPort: 0 })).toEqual({
      port: 8443,
      isDefault: true,
    });
    expect(resolveHopDisplayPort({ node: haproxyCustom, hopIndex: 0, entryPort: 10443 })).toEqual({
      port: 10443,
      isDefault: false,
    });
    expect(
      resolveHopDisplayPort({ node: haproxyCustom, hopIndex: 1, entryPort: 10443, role: 'entry_relay' }),
    ).toEqual({
      port: 10443,
      isDefault: false,
    });
    expect(
      resolveHopDisplayPort({ node: haproxyCustom, hopIndex: 1, entryPort: 10443, role: 'egress' }),
    ).toEqual({
      port: 8443,
      isDefault: true,
    });

    // Non-SNI-mux Xray hop 0 ignores direct_port and listens directly on entryPort (or 443 default)
    expect(resolveHopDisplayPort({ node: xrayDirectNode, hopIndex: 0, entryPort: 0 })).toEqual({
      port: 443,
      isDefault: true,
    });
    expect(resolveHopDisplayPort({ node: xrayDirectNode, hopIndex: 0, entryPort: 10443 })).toEqual({
      port: 10443,
      isDefault: false,
    });

    // SNI-mux Xray hop 0 routes entryPort 0 or 443 to direct_port (8443 default), while custom entryPort bypasses SNI mux
    expect(resolveHopDisplayPort({ node: xraySniMuxNode, hopIndex: 0, entryPort: 0 })).toEqual({
      port: 9443,
      isDefault: false,
    });
    expect(resolveHopDisplayPort({ node: xraySniMuxDefaultDirect, hopIndex: 0, entryPort: 0 })).toEqual({
      port: 8443,
      isDefault: false,
    });
    expect(resolveHopDisplayPort({ node: xraySniMuxNode, hopIndex: 0, entryPort: 443 })).toEqual({
      port: 9443,
      isDefault: false,
    });
    expect(resolveHopDisplayPort({ node: xraySniMuxNode, hopIndex: 0, entryPort: 10443 })).toEqual({
      port: 10443,
      isDefault: false,
    });

    // Xray client termination behind HAProxy: entryPort=0 uses direct_port when SNI-mux, whereas explicit entryPort=443 uses 443 directly
    expect(
      resolveHopDisplayPort({
        node: xrayDirectNode,
        hopIndex: 1,
        entryPort: 0,
        role: 'client_termination',
      }),
    ).toEqual({
      port: 443,
      isDefault: false,
    });
    expect(
      resolveHopDisplayPort({
        node: xraySniMuxNode,
        hopIndex: 1,
        entryPort: 0,
        role: 'client_termination',
      }),
    ).toEqual({
      port: 9443,
      isDefault: false,
    });
    expect(
      resolveHopDisplayPort({
        node: xraySniMuxNode,
        hopIndex: 1,
        entryPort: 443,
        role: 'client_termination',
      }),
    ).toEqual({
      port: 443,
      isDefault: false,
    });
    expect(resolveHopDisplayPort({ node: xrayDirectNode, hopIndex: 1, entryPort: 0 })).toEqual({
      port: 8445,
      isDefault: false,
    });
  });

  it('formats shared hop metadata line for node, gateway with fallback port, and empty target', () => {
    const node = makeNode({ id: 1, name: 'edge-xray', core_type: 'xray', exit_sni_mux: false });
    const gwDefaultPort = makeGateway({
      id: 2,
      name: 'gw-fallback',
      protocol: 'vless',
      summary: { host: '203.0.113.60', port: undefined as unknown as number, protocol: 'vless' },
    });

    expect(
      formatHopMetadataLine({
        selectedNode: node,
        hopIndex: 0,
        entryPort: 0,
        role: 'client_termination',
      }),
    ).toBe('xray · :443 · 192.0.2.11');
    expect(
      formatHopMetadataLine({
        selectedGateway: gwDefaultPort,
        hopIndex: 1,
        entryPort: 0,
      }),
    ).toBe('vless · :443 · 203.0.113.60');
    expect(formatHopMetadataLine({ hopIndex: 0, entryPort: 0 })).toBe('—');
  });

  it('resolves sing-box primary client inbound port and named transit inbound port', () => {
    const sbNode = makeNode({
      id: 40,
      name: 'sb-hy2-8443',
      core_type: 'singbox',
      client_inbounds: [
        {
          tag: 'hy2-8443',
          is_default: true,
          enabled: true,
          protocol: 'hysteria2',
          network: 'udp',
          transport: 'hysteria2',
          security_mode: 'tls',
          listen_port: 8443,
          listen_scope: 'public',
          published_port: 8443,
          behind_sni_mux: false,
          supports_l4_passthrough: false,
          sni_routable: false,
          wire_tag_prefix: 'client-in-hy2-8443',
        },
      ],
      transit_inbounds: [
        {
          tag: '',
          is_default: true,
          enabled: true,
          protocol: 'vless',
          network: 'tcp',
          transport: 'vision',
          security_mode: 'reality',
          listen_port: 8444,
          listen_scope: 'public',
          published_port: 8444,
          wire_tag_prefix: 'transit',
        },
        {
          tag: 'sb-grpc',
          is_default: false,
          enabled: true,
          protocol: 'vless',
          network: 'tcp',
          transport: 'grpc',
          security_mode: 'tls',
          listen_port: 9446,
          listen_scope: 'public',
          published_port: 9446,
          wire_tag_prefix: 'transit-sb-grpc',
        },
      ],
    });
    const nodesById = new Map<number, Schemas['NodeDTO']>([[sbNode.id, sbNode]]);

    expect(
      resolveChainEntryPort({
        entryPort: 0,
        hops: [{ hop_order: 0, kind: 'node', node_id: sbNode.id }],
        nodesById,
      }),
    ).toEqual({ port: 8443, isDefault: true, source: 'inbound', entryNodeName: 'sb-hy2-8443' });

    expect(resolveHopDisplayPort({ node: sbNode, hopIndex: 0, entryPort: 0 })).toEqual({
      port: 8443,
      isDefault: true,
    });
    expect(
      resolveHopDisplayPort({
        node: sbNode,
        hopIndex: 1,
        entryPort: 443,
        role: 'client_termination',
      }),
    ).toEqual({ port: 8443, isDefault: false });
    expect(
      resolveHopDisplayPort({
        node: sbNode,
        hopIndex: 1,
        entryPort: 0,
        transitInboundTag: 'sb-grpc',
      }),
    ).toEqual({ port: 9446, isDefault: false });
  });
});
