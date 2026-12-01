import { describe, expect, it, vi } from 'vitest';
import { fireEvent, render, screen, within } from '@testing-library/react';
import type { ChainDTO, ChainProbeResultDTO, GatewayDTO, NodeDTO } from '../../../api/types';
import { ChainProbeTable } from '../ChainProbeTable';

const NODES: NodeDTO[] = [
  {
    id: 1,
    name: 'relay-eu-01',
    agent_addr: '10.250.0.1:9223',
    behind_sni_mux: false,
    client_transport: 'xhttp',
    config_mode: 'managed',
    core_config: {},
    core_type: 'haproxy',
    cover_tls_port: 9443,
    created_at: '2026-12-01T00:00:00Z',
    direct_port: 8443,
    dns_provider_id: null,
    dns_provider_meta: {},
    enabled: true,
    exit_sni_mux: false,
    host_label_base: 'relay',
    ip_provider_id: null,
    ip_provider_meta: {},
    last_config_hash: 'h1',
    last_error: '',
    last_seen_at: '2026-12-01T00:00:00Z',
    last_xray_version: '25.1.1',
    public_domain: 'relay.example.com',
    public_ipv4: '192.0.2.10',
    public_ipv6: '',
    publish_ipv6: false,
    reality_dest: '',
    reality_mode: 'self_steal',
    reality_public_key: '',
    reality_short_id: '',
    reality_sni: '',
    transit_port: 8444,
    transit_transport: 'xhttp',
    updated_at: '2026-12-01T00:00:00Z',
    wg_ip: '10.250.0.1',
  },
  {
    id: 2,
    name: 'exit-de-02',
    agent_addr: '10.250.0.2:9223',
    behind_sni_mux: false,
    client_transport: 'xhttp',
    config_mode: 'managed',
    core_config: {},
    core_type: 'xray',
    cover_tls_port: 9443,
    created_at: '2026-12-01T00:00:00Z',
    direct_port: 8443,
    dns_provider_id: null,
    dns_provider_meta: {},
    enabled: true,
    exit_sni_mux: false,
    host_label_base: 'exit',
    ip_provider_id: null,
    ip_provider_meta: {},
    last_config_hash: 'h2',
    last_error: '',
    last_seen_at: '2026-12-01T00:00:00Z',
    last_xray_version: '25.1.1',
    public_domain: 'exit.example.com',
    public_ipv4: '198.51.100.20',
    public_ipv6: '',
    publish_ipv6: false,
    reality_dest: 'example.com:443',
    reality_mode: 'self_steal',
    reality_public_key: 'pub',
    reality_short_id: '0123456789abcdef',
    reality_sni: 'exit.example.com',
    transit_port: 8444,
    transit_transport: 'xhttp',
    updated_at: '2026-12-01T00:00:00Z',
    wg_ip: '10.250.0.2',
  },
];

const GATEWAYS: GatewayDTO[] = [
  {
    id: 10,
    name: 'gw-egress-01',
    protocol: 'socks',
    created_at: '2026-12-01T00:00:00Z',
    updated_at: '2026-12-01T00:00:00Z',
    last_probe_at: null,
    last_probe_egress_ip: '',
    last_probe_error: '',
    last_probe_ok: null,
    last_probe_rtt_ms: 0,
    summary: { host: '203.0.113.77', port: 1080, protocol: 'socks' },
  },
];

const MULTI_CHAIN: ChainDTO = {
  id: 1,
  name: 'eu-multi',
  label: 'EU Multi',
  entry_port: 443,
  egress_mode: 'gateway',
  gateway_id: 10,
  enabled: true,
  created_at: '2026-12-01T00:00:00Z',
  updated_at: '2026-12-01T00:00:00Z',
  hops: [
    {
      id: 1,
      hop_order: 0,
      kind: 'node',
      node_id: 1,
      node_name: 'relay-eu-01',
      gateway_id: null,
      gateway_name: '',
      transit_family: 'ipv4',
      transit_uuid: '',
    },
    {
      id: 2,
      hop_order: 1,
      kind: 'node',
      node_id: 2,
      node_name: 'exit-de-02',
      gateway_id: null,
      gateway_name: '',
      transit_family: 'wg0',
      transit_uuid: '',
    },
  ],
};

describe('ChainProbeTable', () => {
  it('renders empty state, forwards optional probe URL override, and displays probe error banner', () => {
    const onProbe = vi.fn();
    render(
      <ChainProbeTable
        chain={MULTI_CHAIN}
        nodes={NODES}
        gateways={GATEWAYS}
        probeResult={null}
        probeError={{ code: 'bad_gateway', message: 'dial tcp timeout' }}
        onProbe={onProbe}
      />,
    );

    expect(screen.getByText('dial tcp timeout')).toBeInTheDocument();
    expect(screen.getByText('No probe run recorded for this chain yet')).toBeInTheDocument();

    fireEvent.change(screen.getByLabelText('Probe URL override'), {
      target: { value: '  https://203.0.113.250/probe  ' },
    });
    fireEvent.click(screen.getAllByRole('button', { name: 'Probe Selected' })[0]!);
    expect(onProbe).toHaveBeenCalledWith('https://203.0.113.250/probe');
  });

  it('renders relay skipped, terminating pass, skipped dry check, failed hop, and failed gateway rows', () => {
    const probeResult: ChainProbeResultDTO = {
      chain_id: 1,
      ok: false,
      error: 'gateway unreachable',
      hops: [
        {
          hop_order: 0,
          from_kind: 'node',
          from_node_id: 1,
          from_node_name: 'relay-eu-01',
          from_gateway_id: null,
          from_gateway_name: null,
          to_kind: 'node',
          to_node_id: 2,
          to_node_name: 'exit-de-02',
          to_gateway_id: null,
          to_gateway_name: null,
          transit_family: 'ipv4',
          target: '198.51.100.20:8444',
          ok: true,
          rtt_ms: 0,
          skipped: true,
        },
        {
          hop_order: 1,
          from_kind: 'node',
          from_node_id: 2,
          from_node_name: 'exit-de-02',
          from_gateway_id: null,
          from_gateway_name: null,
          to_kind: 'gateway',
          to_node_id: null,
          to_node_name: null,
          to_gateway_id: 10,
          to_gateway_name: 'gw-egress-01',
          transit_family: 'wg0',
          target: '203.0.113.77:1080',
          ok: false,
          rtt_ms: 0,
          skipped: false,
          error: 'socks5 handshake failed',
        },
      ],
      gateway_probe: {
        ok: false,
        rtt_ms: 0,
        egress_ip: '',
        error: 'upstream timeout',
      },
    };

    render(
      <ChainProbeTable
        chain={MULTI_CHAIN}
        nodes={NODES}
        gateways={GATEWAYS}
        probeResult={probeResult}
        onProbe={vi.fn()}
      />,
    );

    expect(screen.getByText('Probe Failed · gateway unreachable')).toBeInTheDocument();
    const table = screen.getByRole('table');
    expect(within(table).getByText('Skipped (Relay)')).toBeInTheDocument();
    expect(within(table).getByText('Upstream passthrough')).toBeInTheDocument();
    expect(within(table).getByText('socks5 handshake failed')).toBeInTheDocument();
    expect(within(table).getByText('upstream timeout')).toBeInTheDocument();
    expect(within(table).getAllByText('Timeout').length).toBeGreaterThanOrEqual(2);
  });

  it('renders single-hop direct and blackhole fallback rows when hops array in probeResult is empty', () => {
    const blackholeChain: ChainDTO = {
      ...MULTI_CHAIN,
      egress_mode: 'blackhole',
      gateway_id: null,
      hops: [MULTI_CHAIN.hops[1]!],
    };
    render(
      <ChainProbeTable
        chain={blackholeChain}
        nodes={NODES}
        gateways={GATEWAYS}
        probeResult={{ chain_id: 1, ok: true, hops: [] }}
        onProbe={vi.fn()}
      />,
    );

    const table = screen.getByRole('table');
    expect(within(table).getByText('Blackhole Drop')).toBeInTheDocument();
    expect(within(table).getByText('Direct egress accounting boundary')).toBeInTheDocument();
    expect(screen.getByText('Total Probe RTT: 0 ms')).toBeInTheDocument();
  });
});
