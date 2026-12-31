import { describe, expect, it } from 'vitest';
import type { Schemas } from '@/api/types';
import {
  formatChainRouteParts,
  formatChainSearchableTokens,
  getChainProtocolBadges,
} from '../model/chainProtocols';
import { makeGateway, makeNode } from './fixtures';

const xrayExit = makeNode({
  id: 1,
  name: 'exit',
  core_type: 'xray',
  client_transport: 'xhttp',
  transit_transport: 'xhttp',
});

const singboxRelay = makeNode({
  id: 2,
  name: 'relay-singbox',
  core_type: 'singbox',
  client_inbounds: [
    {
      tag: 'anytls-443',
      is_default: true,
      enabled: true,
      protocol: 'anytls',
      network: 'tcp',
      transport: 'anytls',
      security_mode: 'tls',
      listen_port: 443,
      listen_scope: 'public',
      published_port: 443,
      behind_sni_mux: false,
      supports_l4_passthrough: true,
      sni_routable: true,
      wire_tag_prefix: 'client-anytls-443',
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
      behind_sni_mux: false,
      supports_l4_passthrough: false,
      sni_routable: false,
      wire_tag_prefix: 'client-hy2-443',
    },
  ],
});

const haproxyEntry = makeNode({
  id: 3,
  name: 'edge-haproxy',
  core_type: 'haproxy',
});

const xrayRelay = makeNode({
  id: 4,
  name: 'relay-xray',
  core_type: 'xray',
  client_transport: 'vision',
  transit_transport: 'xhttp',
});

const socksGateway = makeGateway({
  id: 10,
  name: 'gw-socks-01',
  protocol: 'socks',
  summary: { host: '203.0.113.77', port: 1080, protocol: 'socks', transport: 'tcp', security: 'none' },
});

const wgGateway = makeGateway({
  id: 11,
  name: 'gw-wg-02',
  protocol: 'wireguard',
  summary: { host: '203.0.113.88', port: 51820, protocol: 'wireguard', transport: 'udp', security: 'none' },
});

const nodesById = new Map<number, Schemas['NodeDTO']>([
  [xrayExit.id, xrayExit],
  [singboxRelay.id, singboxRelay],
  [haproxyEntry.id, haproxyEntry],
  [xrayRelay.id, xrayRelay],
]);
const gatewaysById = new Map<number, Schemas['GatewayDTO']>([
  [socksGateway.id, socksGateway],
  [wgGateway.id, wgGateway],
]);

function baseChain(overrides: Partial<Schemas['ChainDTO']>): Schemas['ChainDTO'] {
  return {
    id: 1,
    name: 'test-chain',
    label: '',
    entry_port: 0,
    client_inbound_tag: '',
    egress_mode: 'direct',
    gateway_id: null,
    enabled: true,
    hops: [],
    created_at: '2026-01-01T00:00:00Z',
    updated_at: '2026-01-01T00:00:00Z',
    ...overrides,
  };
}

describe('chainProtocols model helpers', () => {
  it('extracts distinct canonical protocol tokens matching /nodes for sing-box -> xray relay chains', () => {
    const anytlsChain = baseChain({
      name: 'relay-anytls-exit',
      hops: [
        {
          id: 1,
          hop_order: 0,
          kind: 'node',
          node_id: singboxRelay.id,
          node_name: singboxRelay.name,
          gateway_id: null,
          gateway_name: '',
          transit_family: 'ipv4',
          transit_inbound_tag: '',
          fallback_transit_inbound_tag: '',
          transit_uuid: '',
        },
        {
          id: 2,
          hop_order: 1,
          kind: 'node',
          node_id: xrayExit.id,
          node_name: xrayExit.name,
          gateway_id: null,
          gateway_name: '',
          transit_family: 'ipv4',
          transit_inbound_tag: '',
          fallback_transit_inbound_tag: '',
          transit_uuid: 'uuid-1',
        },
      ],
    });

    expect(getChainProtocolBadges(anytlsChain, nodesById, gatewaysById)).toEqual([
      { key: 'anytls', protocol: 'anytls' },
      { key: 'xhttp', protocol: 'xhttp', baseProtocol: 'vless' },
    ]);

    const hy2Chain = baseChain({
      name: 'relay-hy2-exit',
      client_inbound_tag: 'hy2-443',
      hops: anytlsChain.hops,
    });
    expect(getChainProtocolBadges(hy2Chain, nodesById, gatewaysById)).toEqual([
      { key: 'hysteria2', protocol: 'hysteria2' },
      { key: 'xhttp', protocol: 'xhttp', baseProtocol: 'vless' },
    ]);
  });

  it('distinguishes vision entry from xhttp transit and keeps all 3+ protocols in hop order', () => {
    const multiProtoChain = baseChain({
      name: 'relay-vision-xhttp-socks-wg',
      egress_mode: 'gateway',
      gateway_id: wgGateway.id,
      hops: [
        {
          id: 1,
          hop_order: 0,
          kind: 'node',
          node_id: xrayRelay.id,
          node_name: xrayRelay.name,
          gateway_id: null,
          gateway_name: '',
          transit_family: 'ipv4',
          transit_inbound_tag: '',
          fallback_transit_inbound_tag: '',
          transit_uuid: '',
        },
        {
          id: 2,
          hop_order: 1,
          kind: 'node',
          node_id: xrayExit.id,
          node_name: xrayExit.name,
          gateway_id: null,
          gateway_name: '',
          transit_family: 'ipv4',
          transit_inbound_tag: '',
          fallback_transit_inbound_tag: '',
          transit_uuid: 'uuid-2',
        },
        {
          id: 3,
          hop_order: 2,
          kind: 'gateway',
          node_id: null,
          node_name: '',
          gateway_id: socksGateway.id,
          gateway_name: socksGateway.name,
          transit_family: 'auto',
          transit_inbound_tag: '',
          fallback_transit_inbound_tag: '',
          transit_uuid: '',
        },
      ],
    });

    expect(getChainProtocolBadges(multiProtoChain, nodesById, gatewaysById)).toEqual([
      { key: 'vision', protocol: 'vision', baseProtocol: 'vless' },
      { key: 'xhttp', protocol: 'xhttp', baseProtocol: 'vless' },
      { key: 'socks', protocol: 'socks' },
      { key: 'wireguard', protocol: 'wireguard' },
    ]);
  });

  it('resolves terminating protocol behind HAProxy L4 relay and appends egress gateway protocol', () => {
    const haproxyGwChain = baseChain({
      name: 'ha-exit-socks',
      egress_mode: 'gateway',
      gateway_id: socksGateway.id,
      hops: [
        {
          id: 1,
          hop_order: 0,
          kind: 'node',
          node_id: haproxyEntry.id,
          node_name: haproxyEntry.name,
          gateway_id: null,
          gateway_name: '',
          transit_family: 'ipv4',
          transit_inbound_tag: '',
          fallback_transit_inbound_tag: '',
          transit_uuid: '',
        },
        {
          id: 2,
          hop_order: 1,
          kind: 'node',
          node_id: xrayExit.id,
          node_name: xrayExit.name,
          gateway_id: null,
          gateway_name: '',
          transit_family: 'wg0',
          transit_inbound_tag: '',
          fallback_transit_inbound_tag: '',
          transit_uuid: 'uuid-3',
        },
      ],
    });

    expect(getChainProtocolBadges(haproxyGwChain, nodesById, gatewaysById)).toEqual([
      { key: 'xhttp', protocol: 'xhttp', baseProtocol: 'vless' },
      { key: 'socks', protocol: 'socks' },
    ]);

    const route = formatChainRouteParts(haproxyGwChain, nodesById, gatewaysById);
    expect(route).toEqual({
      hopNames: ['edge-haproxy', 'exit'],
      hopEntries: [
        { id: 1, kind: 'node', name: 'edge-haproxy' },
        { id: 2, kind: 'node', name: 'exit' },
      ],
      egressGatewayName: 'gw-socks-01',
      isBlackhole: false,
      fullText: 'edge-haproxy → exit → gw-socks-01',
    });

    const tokens = formatChainSearchableTokens(haproxyGwChain, nodesById, gatewaysById);
    expect(tokens).toEqual(
      expect.arrayContaining(['edge-haproxy', 'exit', 'gw-socks-01', 'vless', 'xhttp', 'socks']),
    );
  });

  it('marks blackhole chains cleanly in route parts without pretending an egress gateway exists', () => {
    const blackholeChain = baseChain({
      name: 'drop-chain',
      egress_mode: 'blackhole',
      hops: [
        {
          id: 1,
          hop_order: 0,
          kind: 'node',
          node_id: xrayExit.id,
          node_name: xrayExit.name,
          gateway_id: null,
          gateway_name: '',
          transit_family: 'ipv4',
          transit_inbound_tag: '',
          fallback_transit_inbound_tag: '',
          transit_uuid: '',
        },
      ],
    });

    expect(formatChainRouteParts(blackholeChain, nodesById, gatewaysById)).toEqual({
      hopNames: ['exit'],
      hopEntries: [{ id: 1, kind: 'node', name: 'exit' }],
      egressGatewayName: null,
      isBlackhole: true,
      fullText: 'exit',
    });
  });

  it('picks compatible sing-box -> Xray Auto transit inbound, includes backup transit protocol, and avoids stale named client fallback', () => {
    const xrayWithCompatibleTransit: Schemas['NodeDTO'] = {
      ...xrayExit,
      id: 4,
      name: 'exit-compatible',
      transit_transport: 'xhttp',
      transit_inbounds: [
        {
          tag: '',
          label: 'Primary XHTTP',
          is_default: true,
          enabled: true,
          protocol: 'vless',
          network: 'tcp',
          transport: 'xhttp',
          security_mode: 'reality',
          listen_port: 8444,
          listen_scope: 'public',
          published_port: 8444,
          wire_tag_prefix: 'transit',
        },
        {
          tag: 'tr-grpc',
          label: 'gRPC Transit',
          is_default: false,
          enabled: true,
          protocol: 'vless',
          network: 'tcp',
          transport: 'grpc',
          security_mode: 'reality',
          listen_port: 8445,
          listen_scope: 'public',
          published_port: 8445,
          wire_tag_prefix: 'transit-tr-grpc',
        },
        {
          tag: 'tr-ws-backup',
          label: 'WS Backup',
          is_default: false,
          enabled: true,
          protocol: 'vless',
          network: 'tcp',
          transport: 'ws',
          security_mode: 'tls',
          listen_port: 8446,
          listen_scope: 'public',
          published_port: 8446,
          wire_tag_prefix: 'transit-tr-ws-backup',
        },
      ],
    };
    const extendedNodes = new Map(nodesById);
    extendedNodes.set(xrayWithCompatibleTransit.id, xrayWithCompatibleTransit);

    // sing-box -> Xray Auto transit selects compatible `grpc` instead of incompatible `xhttp`,
    // and also surfaces the `ws` backup transit inbound.
    const crossCoreChain = baseChain({
      name: 'sb-to-xray-auto',
      client_inbound_tag: 'hy2-443',
      hops: [
        {
          id: 1,
          hop_order: 0,
          kind: 'node',
          node_id: singboxRelay.id,
          node_name: singboxRelay.name,
          gateway_id: null,
          gateway_name: '',
          transit_family: 'ipv4',
          transit_inbound_tag: '',
          fallback_transit_inbound_tag: '',
          transit_uuid: '',
        },
        {
          id: 2,
          hop_order: 1,
          kind: 'node',
          node_id: xrayWithCompatibleTransit.id,
          node_name: xrayWithCompatibleTransit.name,
          gateway_id: null,
          gateway_name: '',
          transit_family: 'ipv4',
          transit_inbound_tag: '',
          fallback_transit_inbound_tag: 'tr-ws-backup',
          transit_uuid: 'uuid-cross',
        },
      ],
    });
    expect(getChainProtocolBadges(crossCoreChain, extendedNodes, gatewaysById)).toEqual([
      { key: 'hysteria2', protocol: 'hysteria2' },
      { key: 'grpc', protocol: 'grpc', baseProtocol: 'vless' },
      { key: 'ws', protocol: 'ws', baseProtocol: 'vless' },
    ]);

    // Missing named client inbound must NOT erroneously fall back to primary `client_transport`.
    const staleTagChain = baseChain({
      name: 'stale-client-tag',
      client_inbound_tag: 'deleted-inbound-tag',
      hops: [
        {
          id: 1,
          hop_order: 0,
          kind: 'node',
          node_id: xrayExit.id,
          node_name: xrayExit.name,
          gateway_id: null,
          gateway_name: '',
          transit_family: 'ipv4',
          transit_inbound_tag: '',
          fallback_transit_inbound_tag: '',
          transit_uuid: '',
        },
      ],
    });
    expect(getChainProtocolBadges(staleTagChain, extendedNodes, gatewaysById)).toEqual([]);
  });
});
