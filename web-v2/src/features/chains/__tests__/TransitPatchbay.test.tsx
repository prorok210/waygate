import { render, screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import type { ChainDTO, ChainProbeResultDTO, GatewayDTO, NodeDTO } from '../../../api/types';
import { ChainProbeTable } from '../ChainProbeTable';
import { TransitPatchbay } from '../TransitPatchbay';

const nodes: NodeDTO[] = [
  {
    id: 1,
    name: 'edge-eu-01',
    agent_addr: '10.250.0.1:9223',
    behind_sni_mux: false,
    client_transport: 'xhttp',
    config_mode: 'managed',
    core_config: { default_listen_port: 443, sni_routing_mode: 'auto' },
    core_type: 'haproxy',
    cover_tls_port: 9443,
    created_at: '2026-01-01T00:00:00Z',
    direct_port: 8443,
    dns_provider_id: null,
    dns_provider_meta: {},
    enabled: true,
    exit_sni_mux: false,
    host_label_base: 'edge-eu-01',
    ip_provider_id: null,
    ip_provider_meta: {},
    last_config_hash: 'h1',
    last_error: '',
    last_seen_at: '2026-01-01T00:00:00Z',
    last_xray_version: '25.1.1',
    public_domain: 'edge.example.com',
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
    updated_at: '2026-01-01T00:00:00Z',
    wg_ip: '10.250.0.1',
  },
  {
    id: 2,
    name: 'core-de-02',
    agent_addr: '10.250.0.2:9223',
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
    host_label_base: 'core-de-02',
    ip_provider_id: null,
    ip_provider_meta: {},
    last_config_hash: 'h2',
    last_error: '',
    last_seen_at: '2026-01-01T00:00:00Z',
    last_xray_version: '25.1.1',
    public_domain: 'core.example.com',
    public_ipv4: '198.51.100.20',
    public_ipv6: '2001:db8::2',
    publish_ipv6: false,
    reality_dest: 'example.com:443',
    reality_mode: 'self_steal',
    reality_public_key: 'pub',
    reality_short_id: '0123456789abcdef',
    reality_sni: 'core.example.com',
    transit_port: 8444,
    transit_transport: 'xhttp',
    updated_at: '2026-01-01T00:00:00Z',
    wg_ip: '10.250.0.2',
  },
];

const gateways: GatewayDTO[] = [
  {
    id: 10,
    name: 'gw-egress-01',
    protocol: 'vless',
    created_at: '2026-01-01T00:00:00Z',
    updated_at: '2026-01-01T00:00:00Z',
    last_probe_at: null,
    last_probe_egress_ip: '',
    last_probe_error: '',
    last_probe_ok: null,
    last_probe_rtt_ms: 0,
    summary: { host: '203.0.113.77', port: 443, protocol: 'vless' },
  },
];

const chain: ChainDTO = {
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
      transit_uuid: 'uuid-hop-1',
    },
    {
      id: 3,
      hop_order: 2,
      kind: 'gateway',
      node_id: null,
      node_name: '',
      gateway_id: 10,
      gateway_name: 'gw-egress-01',
      transit_family: 'auto',
      transit_uuid: '',
    },
  ],
};

const probeResult: ChainProbeResultDTO = {
  chain_id: 1,
  ok: true,
  hops: [
    {
      hop_order: 0,
      from_kind: 'node',
      from_node_id: 1,
      from_node_name: 'edge-eu-01',
      from_gateway_id: null,
      from_gateway_name: null,
      to_kind: 'node',
      to_node_id: 2,
      to_node_name: 'core-de-02',
      to_gateway_id: null,
      to_gateway_name: null,
      transit_family: 'wg0',
      target: '10.250.0.2:8444',
      ok: true,
      rtt_ms: 4,
      skipped: true,
    },
    {
      hop_order: 1,
      from_kind: 'node',
      from_node_id: 2,
      from_node_name: 'core-de-02',
      from_gateway_id: null,
      from_gateway_name: null,
      to_kind: 'gateway',
      to_node_id: null,
      to_node_name: null,
      to_gateway_id: 10,
      to_gateway_name: 'gw-egress-01',
      transit_family: 'auto',
      target: '203.0.113.77:443',
      ok: true,
      rtt_ms: 19,
    },
  ],
  gateway_probe: {
    ok: true,
    rtt_ms: 42,
    egress_ip: '203.0.113.77',
  },
};

describe('TransitPatchbay & ChainProbeTable', () => {
  it('renders flat #0D0D14 bay, uniform #13131D capsules, 2px #4FD1C5 terminating strip, and ZERO L4 text', () => {
    const { container } = render(
      <TransitPatchbay
        chain={chain}
        nodes={nodes}
        gateways={gateways}
        probeResult={probeResult}
        modeOverride="desktop"
      />,
    );

    const bay = screen.getByTestId('transit-patchbay');
    expect(bay.className).toContain('bg-[#0D0D14]');
    expect(bay.textContent).not.toMatch(/\bL4\b/);

    const hop0 = screen.getByTestId('hop-capsule-0');
    const hop1 = screen.getByTestId('hop-capsule-1');
    expect(hop0.className).toContain('bg-[#13131D]');
    expect(hop0.className).toContain('border-white/8');
    expect(hop1.className).toContain('bg-[#13131D]');
    expect(hop1.className).toContain('border-white/8');
    expect(hop1).toHaveAttribute('data-terminating', 'true');

    const topBar = screen.getByTestId('terminating-top-accent');
    expect(topBar.className).toContain('h-[2px]');
    expect(topBar.className).toContain('bg-[#4FD1C5]');

    // Opaque #13131D ping pills layered above SVG connectors
    const pill1 = screen.getByTestId('patchbay-ping-pill-1');
    expect(pill1.className).toContain('bg-[#13131D]');
    expect(pill1.textContent).toContain('wg0 · 4 ms ✓');

    const pill2 = screen.getByTestId('patchbay-ping-pill-2');
    expect(pill2.textContent).toContain('auto · 19 ms ✓');

    expect(container.querySelectorAll('svg path').length).toBeGreaterThan(0);
  });

  it('renders WrappingPatchbay G2 cubic Bezier wrap paths on tablet mode and vertical pipeline on mobile', () => {
    const { container: tabletContainer } = render(
      <TransitPatchbay
        chain={chain}
        nodes={nodes}
        gateways={gateways}
        probeResult={probeResult}
        modeOverride="tablet"
      />,
    );
    expect(screen.getByTestId('wrapping-patchbay')).toHaveAttribute('data-patchbay-mode', 'tablet');
    const paths = Array.from(tabletContainer.querySelectorAll('svg path')).map((p) => p.getAttribute('d'));
    expect(paths.some((d) => d?.includes(' C '))).toBe(true);

    render(<TransitPatchbay chain={chain} nodes={nodes} gateways={gateways} modeOverride="mobile" />);
    const patchbays = screen.getAllByTestId('wrapping-patchbay');
    expect(patchbays[1]).toHaveAttribute('data-patchbay-mode', 'mobile');
  });

  it('respects prefers-reduced-motion by omitting animate-transit-pulse', () => {
    const originalMatchMedia = window.matchMedia;
    window.matchMedia = vi.fn().mockImplementation(
      (query: string) =>
        ({
          matches: query === '(prefers-reduced-motion: reduce)',
          media: query,
          onchange: null,
          addListener: vi.fn(),
          removeListener: vi.fn(),
          addEventListener: vi.fn(),
          removeEventListener: vi.fn(),
          dispatchEvent: vi.fn(),
        }) as MediaQueryList,
    );

    try {
      const { container } = render(
        <TransitPatchbay
          chain={chain}
          nodes={nodes}
          gateways={gateways}
          animatePulse
          modeOverride="desktop"
        />,
      );

      expect(container.querySelectorAll('.animate-transit-pulse')).toHaveLength(0);
      expect(container.querySelectorAll('animateMotion')).toHaveLength(0);
    } finally {
      window.matchMedia = originalMatchMedia;
    }
  });

  it('renders ChainProbeTable ProbeRows in monospace with zero inline latency bars', () => {
    const { container } = render(
      <ChainProbeTable
        chain={chain}
        nodes={nodes}
        gateways={gateways}
        probeResult={probeResult}
        onProbe={vi.fn()}
      />,
    );

    expect(screen.getAllByText('4 ms').length).toBeGreaterThan(0);
    expect(screen.getAllByText('19 ms').length).toBeGreaterThan(0);
    expect(screen.getAllByText('42 ms').length).toBeGreaterThan(0);
    expect(container.querySelectorAll('progress')).toHaveLength(0);
    expect(container.querySelectorAll('[role="progressbar"]')).toHaveLength(0);
  });
});
