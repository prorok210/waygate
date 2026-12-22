import type { Schemas } from '@/api/types';

export function makeNode(
  overrides: Partial<Schemas['NodeDTO']> & { id: number; name: string },
): Schemas['NodeDTO'] {
  return {
    agent_addr: `10.250.0.${overrides.id}:9223`,
    behind_sni_mux: false,
    client_transport: 'xhttp',
    config_mode: 'managed',
    core_config: {},
    core_type: 'xray',
    cover_tls_port: 9443,
    created_at: '2026-01-01T00:00:00Z',
    direct_port: 8443,
    dns_provider_id: null,
    dns_provider_meta: {},
    enabled: true,
    exit_sni_mux: false,
    host_label_base: overrides.name,
    ipv4_drift: false,
    ipv6_drift: false,
    last_config_hash: 'abc123',
    last_error: '',
    last_seen_at: '2026-01-01T00:00:00Z',
    last_xray_version: '25.1.1',
    public_domain: `${overrides.name}.example.com`,
    public_ipv4: `192.0.2.${10 + overrides.id}`,
    public_ipv6: `2001:db8::${overrides.id}`,
    publish_ipv6: false,
    reality_dest: 'example.com:443',
    reality_mode: 'self_steal',
    reality_public_key: 'example-public-key',
    reality_short_id: '0123456789abcdef',
    reality_sni: `${overrides.name}.example.com`,
    transit_port: 8444,
    transit_transport: 'xhttp',
    updated_at: '2026-01-01T00:00:00Z',
    wg_ip: `10.250.0.${overrides.id}`,
    ...overrides,
  };
}

export function makeGateway(
  overrides: Partial<Schemas['GatewayDTO']> & { id: number; name: string },
): Schemas['GatewayDTO'] {
  return {
    created_at: '2026-01-01T00:00:00Z',
    last_probe_at: null,
    last_probe_egress_ip: '',
    last_probe_error: '',
    last_probe_ok: null,
    last_probe_rtt_ms: 0,
    protocol: 'vless',
    summary: {
      host: `203.0.113.${50 + overrides.id}`,
      port: 443,
      protocol: 'vless',
      security: 'reality',
      sni: 'gw.example.com',
      transport: 'tcp',
    },
    updated_at: '2026-01-01T00:00:00Z',
    ...overrides,
  };
}

export const SAMPLE_NODES: Schemas['NodeDTO'][] = [
  makeNode({
    id: 1,
    name: 'edge-eu-01',
    core_type: 'haproxy',
    core_config: { default_listen_port: 443, sni_routing_mode: 'auto' },
    public_domain: 'edge.example.com',
    public_ipv4: '192.0.2.10',
    public_ipv6: '',
    reality_dest: '',
    reality_public_key: '',
    reality_short_id: '',
    reality_sni: '',
  }),
  makeNode({
    id: 2,
    name: 'core-de-02',
    core_type: 'xray',
    public_domain: 'core.example.com',
    public_ipv4: '198.51.100.20',
    public_ipv6: '2001:db8::2',
    reality_sni: 'core.example.com',
  }),
];

export const SAMPLE_GATEWAYS: Schemas['GatewayDTO'][] = [
  makeGateway({
    id: 10,
    name: 'gw-egress-01',
    protocol: 'vless',
    summary: { host: '203.0.113.77', port: 443, protocol: 'vless' },
  }),
];

export const SAMPLE_CHAINS: Schemas['ChainDTO'][] = [
  {
    id: 1,
    name: 'eu-xhttp-relay',
    label: 'EU Relay',
    entry_port: 443,
    egress_mode: 'gateway',
    gateway_id: 10,
    enabled: true,
    created_at: '2026-01-01T00:00:00Z',
    updated_at: '2026-01-01T00:00:00Z',
    hops: [
      {
        id: 1,
        hop_order: 0,
        kind: 'node',
        node_id: 1,
        node_name: 'edge-eu-01',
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
        node_id: 2,
        node_name: 'core-de-02',
        gateway_id: null,
        gateway_name: '',
        transit_family: 'wg0',
        transit_inbound_tag: '',
        fallback_transit_inbound_tag: '',
        transit_uuid: 'uuid-hop-1',
      },
    ],
  },
  {
    id: 2,
    name: 'apac-backup',
    label: 'APAC Standby',
    entry_port: 8444,
    egress_mode: 'direct',
    gateway_id: null,
    enabled: false,
    created_at: '2026-01-01T00:00:00Z',
    updated_at: '2026-01-01T00:00:00Z',
    hops: [
      {
        id: 3,
        hop_order: 0,
        kind: 'node',
        node_id: 2,
        node_name: 'core-de-02',
        gateway_id: null,
        gateway_name: '',
        transit_family: 'ipv4',
        transit_inbound_tag: '',
        fallback_transit_inbound_tag: '',
        transit_uuid: '',
      },
    ],
  },
];
