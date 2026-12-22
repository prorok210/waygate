import { fireEvent, screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import type { Schemas } from '@/api/types';
import { renderWithProviders } from '@/test/testUtils';
import { ChainInlineEdge, ChainInlineProbeBar } from '../ui/ChainInlineProbe';
import { HopCapsule } from '../ui/HopCapsule';
import { TransitPatchbay } from '../ui/TransitPatchbay';
import { SAMPLE_GATEWAYS, SAMPLE_NODES } from './fixtures';

const THREE_HOP_CHAIN: Schemas['ChainDTO'] = {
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
    {
      id: 3,
      hop_order: 2,
      kind: 'gateway',
      node_id: null,
      node_name: '',
      gateway_id: 10,
      gateway_name: 'gw-egress-01',
      transit_family: 'auto',
      transit_inbound_tag: '',
      fallback_transit_inbound_tag: '',
      transit_uuid: '',
    },
  ],
};

const PASSING_PROBE: Schemas['ChainProbeResultDTO'] = {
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

describe('TransitPatchbay & ChainInlineProbe', () => {
  it('renders tokenized bay, uniform capsules, 2px teal terminating strip, opaque ping pills, and zero L4 or dev jargon', () => {
    const { container } = renderWithProviders(
      <TransitPatchbay
        chain={THREE_HOP_CHAIN}
        nodes={SAMPLE_NODES}
        gateways={SAMPLE_GATEWAYS}
        probeResult={PASSING_PROBE}
        modeOverride="desktop"
      />,
    );

    const bay = screen.getByTestId('transit-patchbay');
    expect(bay.className).toContain('bg-input');
    expect(bay.textContent).not.toMatch(/\bL4\b|TerminatingHopIdx|\[TERM\]|FAIL-CLOSED/i);

    const hop0 = screen.getByTestId('hop-capsule-0');
    const hop1 = screen.getByTestId('hop-capsule-1');
    expect(hop0.className).toContain('bg-capsule');
    expect(hop0.className).toContain('border-line-hairline');
    expect(hop1.className).toContain('bg-capsule');
    expect(hop1.className).toContain('border-line-hairline');
    expect(hop1).toHaveAttribute('data-terminating', 'true');

    const topBar = screen.getByTestId('terminating-top-accent');
    expect(topBar.className).toContain('h-[2px]');
    expect(topBar.className).toContain('bg-series-teal');

    const pill1 = screen.getByTestId('patchbay-ping-pill-1');
    expect(pill1.className).toContain('bg-capsule');
    expect(pill1.textContent).toContain('Private · 4 ms ✓');
    expect(pill1).toHaveAttribute('data-probe-state', 'skipped');

    const pill2 = screen.getByTestId('patchbay-ping-pill-2');
    expect(pill2.textContent).toContain('auto · 19 ms ✓');
    expect(pill2).toHaveAttribute('data-probe-state', 'ok');

    const egressPill = screen.getByTestId('patchbay-ping-pill-3');
    expect(egressPill.textContent).toContain('42 ms ✓');
    expect(egressPill).toHaveAttribute('data-probe-state', 'ok');

    expect(container.querySelectorAll('svg path').length).toBeGreaterThan(0);
  });

  it('renders WrappingPatchbay G2 cubic Bezier wrap paths on tablet mode and vertical pipeline on mobile', () => {
    const { container: tabletContainer } = renderWithProviders(
      <TransitPatchbay
        chain={THREE_HOP_CHAIN}
        nodes={SAMPLE_NODES}
        gateways={SAMPLE_GATEWAYS}
        probeResult={PASSING_PROBE}
        modeOverride="tablet"
      />,
    );
    expect(screen.getByTestId('wrapping-patchbay')).toHaveAttribute('data-patchbay-mode', 'tablet');
    const paths = Array.from(tabletContainer.querySelectorAll('svg path')).map((p) => p.getAttribute('d'));
    expect(paths.some((d) => d?.includes(' C '))).toBe(true);

    renderWithProviders(
      <TransitPatchbay
        chain={THREE_HOP_CHAIN}
        nodes={SAMPLE_NODES}
        gateways={SAMPLE_GATEWAYS}
        modeOverride="mobile"
      />,
    );
    const patchbays = screen.getAllByTestId('wrapping-patchbay');
    expect(patchbays[1]).toHaveAttribute('data-patchbay-mode', 'mobile');
  });

  it('renders probing, degraded, fail, and skipped-fail edge states on Patchbay connectors and ChainInlineEdge', () => {
    const { container, rerender } = renderWithProviders(
      <TransitPatchbay
        chain={THREE_HOP_CHAIN}
        nodes={SAMPLE_NODES}
        gateways={SAMPLE_GATEWAYS}
        animatePulse
        modeOverride="desktop"
      />,
    );
    expect(screen.getByTestId('patchbay-ping-pill-1')).toHaveAttribute('data-probe-state', 'probing');
    expect(screen.getByTestId('patchbay-ping-pill-3')).toHaveAttribute('data-probe-state', 'probing');
    expect(container.querySelectorAll('.animate-transit-pulse').length).toBeGreaterThan(0);

    const mixedProbe: Schemas['ChainProbeResultDTO'] = {
      chain_id: 1,
      ok: false,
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
          rtt_ms: 310,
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
          ok: false,
          rtt_ms: 0,
          error: 'connection refused',
        },
      ],
      gateway_probe: {
        ok: false,
        rtt_ms: 0,
        egress_ip: '',
        error: 'skipped: upstream failed',
      },
    };

    rerender(
      <TransitPatchbay
        chain={THREE_HOP_CHAIN}
        nodes={SAMPLE_NODES}
        gateways={SAMPLE_GATEWAYS}
        probeResult={mixedProbe}
        modeOverride="desktop"
      />,
    );

    expect(screen.getByTestId('patchbay-ping-pill-1')).toHaveAttribute('data-probe-state', 'degraded');
    expect(screen.getByTestId('patchbay-ping-pill-1')).toHaveTextContent('Private · 310 ms ⚠');
    expect(screen.getByTestId('patchbay-ping-pill-2')).toHaveAttribute('data-probe-state', 'fail');
    expect(screen.getByTestId('patchbay-ping-pill-3')).toHaveAttribute('data-probe-state', 'skipped');

    // Direct ChainInlineEdge state assertions
    const { container: edgeContainer } = renderWithProviders(
      <div>
        <ChainInlineEdge hopOrder={0} transitFamily="wg0" probing />
        <ChainInlineEdge hopOrder={1} transitFamily="ipv4" probing={false} hopProbe={mixedProbe.hops[0]} />
        <ChainInlineEdge hopOrder={2} transitFamily="auto" probing={false} hopProbe={mixedProbe.hops[1]} />
        <ChainInlineEdge
          hopOrder={3}
          transitFamily="wg0"
          probing={false}
          hopProbe={{ ...PASSING_PROBE.hops[0]!, ok: true, skipped: true }}
        />
        <ChainInlineEdge
          hopOrder={4}
          transitFamily="ipv6"
          probing={false}
          hopProbe={{ ...PASSING_PROBE.hops[0]!, ok: false, skipped: true }}
        />
      </div>,
    );
    expect(screen.getByTestId('chain-inline-edge-0')).toHaveAttribute('data-probe-state', 'probing');
    expect(screen.getByTestId('chain-inline-edge-1')).toHaveAttribute('data-probe-state', 'degraded');
    expect(screen.getByTestId('chain-inline-edge-2')).toHaveAttribute('data-probe-state', 'fail');
    expect(screen.getByTestId('chain-inline-edge-3')).toHaveAttribute('data-probe-detail', 'skipped-wg0');
    expect(screen.getByTestId('chain-inline-edge-4')).toHaveAttribute('data-probe-detail', 'skipped-fail');
    expect(edgeContainer.querySelectorAll('.animate-transit-pulse').length).toBe(1);

    // ChainInlineProbeBar summary, error notes, and clear action
    const onClear = vi.fn();
    renderWithProviders(
      <ChainInlineProbeBar
        chain={THREE_HOP_CHAIN}
        probing={false}
        probeResult={mixedProbe}
        onClearProbe={onClear}
      />,
    );
    expect(screen.getByText('Probe detected issues')).toBeInTheDocument();
    expect(screen.getByText(/connection refused/i)).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: 'Clear probe results for eu-xhttp-relay' }));
    expect(onClear).toHaveBeenCalledWith(1);
  });

  it('respects prefers-reduced-motion by omitting animate-transit-pulse and animateMotion', () => {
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
      const { container } = renderWithProviders(
        <TransitPatchbay
          chain={THREE_HOP_CHAIN}
          nodes={SAMPLE_NODES}
          gateways={SAMPLE_GATEWAYS}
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

  it('displays resolved default entry port instead of :Auto / :auto in TransitPatchbay and HopCapsule', () => {
    const haNodes = [
      {
        ...SAMPLE_NODES[0]!,
        core_config: { default_listen_port: 8443, sni_routing_mode: 'auto' },
      },
      SAMPLE_NODES[1]!,
    ];
    const autoChain: Schemas['ChainDTO'] = {
      ...THREE_HOP_CHAIN,
      entry_port: 0,
    };

    const { container } = renderWithProviders(
      <TransitPatchbay chain={autoChain} nodes={haNodes} gateways={SAMPLE_GATEWAYS} modeOverride="desktop" />,
    );

    expect(container.textContent).not.toMatch(/:auto/i);
    expect(screen.getByTestId('transit-patchbay')).toHaveTextContent('Clients :8443');
    expect(screen.getByTestId('transit-patchbay')).toHaveTextContent('default');
    expect(screen.getByTestId('transit-patchbay')).toHaveTextContent('Entry :8443 (default)');
    expect(screen.getByTestId('hop-capsule-0')).toHaveTextContent('haproxy · :8443 (default)');

    renderWithProviders(
      <div>
        <HopCapsule
          hopIndex={0}
          kind="node"
          role="entry_relay"
          name="ha-01"
          coreOrProtocol="haproxy"
          port={0}
          address="192.0.2.10"
        />
        <HopCapsule
          hopIndex={1}
          kind="gateway"
          role="egress"
          name="gw-01"
          coreOrProtocol="gateway"
          port={null}
          address="203.0.113.1"
        />
      </div>,
    );

    expect(screen.getByText('haproxy · :443 (default)')).toBeInTheDocument();
    expect(screen.getByText('gateway')).toBeInTheDocument();
    expect(document.body.textContent).not.toMatch(/:auto/i);
  });

  it('omits port on unresolved downstream node hops instead of inheriting Hop 0 entry port', () => {
    const chainWithMissingMiddleHop: Schemas['ChainDTO'] = {
      ...THREE_HOP_CHAIN,
      entry_port: 9443,
    };
    const partialNodes = [SAMPLE_NODES[0]!];

    renderWithProviders(
      <TransitPatchbay
        chain={chainWithMissingMiddleHop}
        nodes={partialNodes}
        gateways={SAMPLE_GATEWAYS}
        modeOverride="desktop"
      />,
    );

    expect(screen.getByTestId('hop-capsule-0')).toHaveTextContent(':9443');
    expect(screen.getByTestId('hop-capsule-1')).toHaveTextContent('xray');
    expect(screen.getByTestId('hop-capsule-1')).not.toHaveTextContent(':9443');
  });
});
