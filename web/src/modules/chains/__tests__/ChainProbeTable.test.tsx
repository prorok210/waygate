import { fireEvent, screen, within } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import type { Schemas } from '@/api/types';
import { createUser, renderWithProviders } from '@/test/testUtils';
import { ChainProbeTable } from '../ui/ChainProbeTable';
import { makeGateway, makeNode } from './fixtures';

const NODES = [
  makeNode({
    id: 1,
    name: 'relay-eu-01',
    core_type: 'haproxy',
    public_domain: 'relay.example.com',
    public_ipv4: '192.0.2.10',
    public_ipv6: '',
    reality_sni: '',
  }),
  makeNode({
    id: 2,
    name: 'exit-de-02',
    core_type: 'xray',
    public_domain: 'exit.example.com',
    public_ipv4: '198.51.100.20',
    public_ipv6: '',
    reality_sni: 'exit.example.com',
  }),
];

const GATEWAYS = [
  makeGateway({
    id: 10,
    name: 'gw-egress-01',
    protocol: 'socks',
    summary: { host: '203.0.113.77', port: 1080, protocol: 'socks' },
  }),
];

const MULTI_CHAIN: Schemas['ChainDTO'] = {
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
      transit_inbound_tag: '',
      fallback_transit_inbound_tag: '',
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
      transit_inbound_tag: '',
      fallback_transit_inbound_tag: '',
      transit_uuid: '',
    },
  ],
};

describe('ChainProbeTable', () => {
  it('renders empty state without duplicate Probe buttons, forwards probe URL override, and displays error banner', () => {
    const onProbeUrlChange = vi.fn();
    renderWithProviders(
      <ChainProbeTable
        chain={MULTI_CHAIN}
        nodes={NODES}
        gateways={GATEWAYS}
        probeResult={null}
        probeError={{ code: 'bad_gateway', message: 'dial tcp timeout' }}
        probeUrl=""
        onProbeUrlChange={onProbeUrlChange}
      />,
    );

    expect(screen.getByText('dial tcp timeout')).toBeInTheDocument();
    expect(screen.getByText('No probe run recorded for this chain yet')).toBeInTheDocument();
    // Single Probe Chain button belongs exclusively to Selected Chain Topology header
    expect(screen.queryByRole('button', { name: /Probe/i })).not.toBeInTheDocument();

    fireEvent.change(screen.getByLabelText('Probe URL override'), {
      target: { value: 'https://203.0.113.250/probe' },
    });
    expect(onProbeUrlChange).toHaveBeenCalledWith('https://203.0.113.250/probe');
  });

  it('shows em-dash RTT for Skipped (Relay) hops even when rtt_ms > 0, omits [TERM] jargon, and renders failures', () => {
    const probeResult: Schemas['ChainProbeResultDTO'] = {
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
          rtt_ms: 4,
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

    const { container } = renderWithProviders(
      <ChainProbeTable chain={MULTI_CHAIN} nodes={NODES} gateways={GATEWAYS} probeResult={probeResult} />,
    );

    expect(screen.getByText('Probe Failed · gateway unreachable')).toBeInTheDocument();
    const table = screen.getByRole('table');
    expect(within(table).getByText('Skipped (Relay)')).toBeInTheDocument();
    expect(within(table).getByTestId('probe-row-rtt-hop-edge-0')).toHaveTextContent('—');
    expect(within(table).getByText('Upstream passthrough')).toBeInTheDocument();
    expect(within(table).getByText('socks5 handshake failed')).toBeInTheDocument();
    expect(within(table).getByText('upstream timeout')).toBeInTheDocument();
    expect(within(table).getAllByText('Timeout').length).toBeGreaterThanOrEqual(2);
    expect(container.textContent).not.toContain('[TERM]');
    expect(container.querySelectorAll('progress')).toHaveLength(0);
    expect(container.querySelectorAll('[role="progressbar"]')).toHaveLength(0);
  });

  it('renders single-hop direct and blackhole fallback rows when hops array in probeResult is empty', () => {
    const blackholeChain: Schemas['ChainDTO'] = {
      ...MULTI_CHAIN,
      egress_mode: 'blackhole',
      gateway_id: null,
      hops: [MULTI_CHAIN.hops[1]!],
    };
    renderWithProviders(
      <ChainProbeTable
        chain={blackholeChain}
        nodes={NODES}
        gateways={GATEWAYS}
        probeResult={{ chain_id: 1, ok: true, hops: [] }}
      />,
    );

    const table = screen.getByRole('table');
    expect(within(table).getByText('Blackhole Drop')).toBeInTheDocument();
    expect(within(table).getByText('Direct egress accounting boundary')).toBeInTheDocument();
    expect(screen.getByText('Total Probe RTT: 0 ms')).toBeInTheDocument();
  });

  it('renders honest DEGRADED badge and fallback detail when prefer primary fails and fallback succeeds', () => {
    const degradedResult: Schemas['ChainProbeResultDTO'] = {
      chain_id: MULTI_CHAIN.id,
      ok: true,
      status: 'degraded',
      degraded: true,
      error: 'primary ipv6 failed (connect timeout); using fallback ipv4',
      hops: [
        {
          hop_order: 1,
          from_kind: 'node',
          to_kind: 'node',
          from_node_id: 1,
          from_gateway_id: null,
          from_node_name: 'edge-ru-01',
          from_gateway_name: null,
          to_node_id: 2,
          to_gateway_id: null,
          to_node_name: 'core-nl-02',
          to_gateway_name: null,
          transit_family: 'ipv6_prefer',
          active_family: 'ipv4',
          target: '198.51.100.2:443',
          ok: true,
          status: 'degraded',
          degraded: true,
          rtt_ms: 28,
          error: 'primary ipv6 failed (connect timeout); using fallback ipv4',
          primary_target: '[2001:db8::2]:443',
          primary_ok: false,
          primary_error: 'connect timeout',
          fallback_target: '198.51.100.2:443',
          fallback_ok: true,
          fallback_rtt_ms: 28,
        },
      ],
    };

    renderWithProviders(
      <ChainProbeTable chain={MULTI_CHAIN} nodes={NODES} gateways={GATEWAYS} probeResult={degradedResult} />,
    );

    const table = screen.getByRole('table');
    expect(within(table).getByText('DEGRADED')).toBeInTheDocument();
    expect(within(table).getByText(/ipv6_prefer → ipv4/)).toBeInTheDocument();
    expect(within(table).getByText(/using fallback ipv4/)).toBeInTheDocument();
    expect(screen.getByText(/DEGRADED · 28 ms/)).toBeInTheDocument();
  });

  it('resolves single-hop probe fallback port via resolveHopDisplayPort (443 vs SNI-mux direct_port)', () => {
    const directOnlyNode = makeNode({
      id: 21,
      name: 'exit-direct-only',
      core_type: 'xray',
      direct_port: 8443,
      exit_sni_mux: false,
      behind_sni_mux: false,
    });
    const sniMuxNode = makeNode({
      id: 22,
      name: 'exit-snimux',
      core_type: 'xray',
      direct_port: 9443,
      exit_sni_mux: true,
      behind_sni_mux: true,
    });
    const directSingleChain: Schemas['ChainDTO'] = {
      ...MULTI_CHAIN,
      id: 21,
      entry_port: 0,
      egress_mode: 'direct',
      gateway_id: null,
      hops: [{ ...MULTI_CHAIN.hops[0]!, node_id: 21, node_name: 'exit-direct-only' }],
    };
    const sniMuxSingleChain: Schemas['ChainDTO'] = {
      ...directSingleChain,
      id: 22,
      hops: [{ ...MULTI_CHAIN.hops[0]!, node_id: 22, node_name: 'exit-snimux' }],
    };

    const { rerender } = renderWithProviders(
      <ChainProbeTable
        chain={directSingleChain}
        nodes={[directOnlyNode, sniMuxNode]}
        gateways={GATEWAYS}
        probeResult={{ chain_id: 21, ok: true, hops: [] }}
      />,
    );
    expect(screen.getByText('192.0.2.31:443 · xray')).toBeInTheDocument();

    rerender(
      <ChainProbeTable
        chain={sniMuxSingleChain}
        nodes={[directOnlyNode, sniMuxNode]}
        gateways={GATEWAYS}
        probeResult={{ chain_id: 22, ok: true, hops: [] }}
      />,
    );
    expect(screen.getByText('192.0.2.32:9443 · xray')).toBeInTheDocument();
  });

  it('brackets IPv6-only node and IPv6 gateway endpoints per RFC 3986', () => {
    const ipv6Node = makeNode({
      id: 31,
      name: 'edge-v6-only',
      core_type: 'xray',
      public_ipv4: '',
      public_ipv6: '2001:db8::10',
      direct_port: 8443,
      exit_sni_mux: false,
      behind_sni_mux: false,
    });
    const ipv6Gw = makeGateway({
      id: 19,
      name: 'gw-ipv6-exit',
      protocol: 'socks',
      summary: { host: '2001:db8::55', port: 1080, protocol: 'socks' },
    });
    const directIpv6Chain: Schemas['ChainDTO'] = {
      ...MULTI_CHAIN,
      id: 31,
      entry_port: 443,
      egress_mode: 'direct',
      gateway_id: null,
      hops: [{ ...MULTI_CHAIN.hops[0]!, node_id: 31, node_name: 'edge-v6-only' }],
    };
    const gwIpv6Chain: Schemas['ChainDTO'] = {
      ...directIpv6Chain,
      id: 32,
      egress_mode: 'gateway',
      gateway_id: 19,
    };

    const { rerender } = renderWithProviders(
      <ChainProbeTable
        chain={directIpv6Chain}
        nodes={[ipv6Node]}
        gateways={[]}
        probeResult={{ chain_id: 31, ok: true, hops: [] }}
      />,
    );
    expect(screen.getByText('[2001:db8::10]:443 · xray')).toBeInTheDocument();

    rerender(
      <ChainProbeTable
        chain={gwIpv6Chain}
        nodes={[ipv6Node]}
        gateways={[ipv6Gw]}
        probeResult={{
          chain_id: 32,
          ok: true,
          hops: [],
          gateway_probe: { ok: true, rtt_ms: 21, egress_ip: '2001:db8::55' },
        }}
      />,
    );
    expect(screen.getByText('[2001:db8::55]:1080 · socks')).toBeInTheDocument();
  });

  it('distinguishes payload stall (16 KiB), handshake failure, and non-stall payload error and wires toggle', async () => {
    const user = createUser();
    const onPayloadProbeChange = vi.fn();
    const probeResult: Schemas['ChainProbeResultDTO'] = {
      chain_id: MULTI_CHAIN.id,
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
          from_node_id: 1,
          from_gateway_id: null,
          from_node_name: 'edge-ru-01',
          from_gateway_name: null,
          to_node_id: 2,
          to_gateway_id: null,
          to_node_name: 'core-nl-02',
          to_gateway_name: null,
          transit_family: 'ipv4',
          target: '198.51.100.2:8444',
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
          from_node_id: 2,
          from_gateway_id: null,
          from_node_name: 'core-nl-02',
          from_gateway_name: null,
          to_node_id: 3,
          to_gateway_id: null,
          to_node_name: 'exit-de-03',
          to_gateway_name: null,
          transit_family: 'ipv4',
          target: '203.0.113.3:8444',
          ok: false,
          status: 'failed',
          rtt_ms: 25,
          failure_stage: 'handshake',
          error: 'tls: protocol version not supported',
        },
        {
          hop_order: 3,
          from_kind: 'node',
          to_kind: 'node',
          from_node_id: 3,
          from_gateway_id: null,
          from_node_name: 'exit-de-03',
          from_gateway_name: null,
          to_node_id: 4,
          to_gateway_id: null,
          to_node_name: 'exit-nl-04',
          to_gateway_name: null,
          transit_family: 'ipv4',
          target: '192.0.2.4:8444',
          ok: false,
          status: 'failed',
          rtt_ms: 40,
          failure_stage: 'payload',
          payload_stall: false,
          error: 'payload probe returned HTTP 404',
        },
      ],
    };

    renderWithProviders(
      <ChainProbeTable
        chain={MULTI_CHAIN}
        nodes={NODES}
        gateways={GATEWAYS}
        probeResult={probeResult}
        payloadProbe={false}
        onPayloadProbeChange={onPayloadProbeChange}
      />,
    );

    const table = screen.getByRole('table');
    expect(screen.getByText(/Payload 64 KiB/)).toBeInTheDocument();
    expect(within(table).getByText(/Payload stream stalled \(16384 B\)/)).toBeInTheDocument();
    expect(within(table).getByText(/Handshake failure/)).toBeInTheDocument();
    expect(within(table).getByText(/Payload transfer error/)).toBeInTheDocument();

    await user.click(screen.getByTestId('chain-payload-probe-toggle'));
    expect(onPayloadProbeChange).toHaveBeenCalledWith(true);
  });

  it('renders DEGRADED status and backup inbound path label when primary transit stalls and backup succeeds', () => {
    const degradedBackup: Schemas['ChainProbeResultDTO'] = {
      chain_id: MULTI_CHAIN.id,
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
          from_node_id: 1,
          from_gateway_id: null,
          from_node_name: 'edge-ru-01',
          from_gateway_name: null,
          to_node_id: 2,
          to_gateway_id: null,
          to_node_name: 'core-nl-02',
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
          rtt_ms: 34,
          bytes_read: 65536,
          primary_target: '198.51.100.2:8444',
          primary_ok: false,
          primary_failure_stage: 'payload',
          primary_bytes_read: 16384,
          primary_payload_stall: true,
          primary_error: 'payload transfer stalled after 16384/65536 bytes: context deadline exceeded',
          fallback_target: 'cdn.example.com:443',
          fallback_ok: true,
          fallback_rtt_ms: 34,
          fallback_bytes_read: 65536,
          error:
            'primary transit failed (payload transfer stalled after 16384/65536 bytes: context deadline exceeded); using backup transit ws-cdn',
        },
      ],
    };

    renderWithProviders(
      <ChainProbeTable
        chain={MULTI_CHAIN}
        nodes={NODES}
        gateways={GATEWAYS}
        probeResult={degradedBackup}
        payloadProbe={true}
      />,
    );

    const table = screen.getByRole('table');
    expect(within(table).getByText('DEGRADED')).toBeInTheDocument();
    expect(within(table).getByText(/primary → ws-cdn/)).toBeInTheDocument();
    expect(within(table).getByText(/using backup transit ws-cdn/)).toBeInTheDocument();
    for (const th of within(table).getAllByRole('columnheader')) {
      expect(th.className).not.toContain('text-right');
      expect(th.className).not.toContain('text-center');
    }
    for (const td of within(within(table).getAllByRole('row')[1]!).getAllByRole('cell')) {
      expect(td.className).not.toContain('text-right');
      expect(td.className).not.toContain('text-center');
    }
  });
});
