import { useState } from 'react';
import { expect, fn } from 'storybook/test';
import preview from '../../../../.storybook/preview';
import type { Schemas } from '@/api/types';
import { MOCK_CHAINS, MOCK_GATEWAYS, MOCK_NODES } from '@/app/mocks/fixtures';
import { type ChainStatusFilter, ChainsTable } from './ChainsTable';

const STORY_CHAINS: Schemas['ChainDTO'][] = [
  MOCK_CHAINS[0]!,
  MOCK_CHAINS[1]!,
  {
    ...MOCK_CHAINS[2]!,
    id: 3,
    name: 'us-backup-blackhole',
    label: 'US Backup Drop',
    entry_port: 0,
    egress_mode: 'blackhole',
    gateway_id: null,
    enabled: false,
    last_probe_ok: false,
    last_probe_status: 'failed',
    last_probe_rtt_ms: 0,
    last_probe_error: 'hop 1: handshake timeout',
    last_probe_at: '2026-12-02T14:50:00Z',
  },
  {
    ...MOCK_CHAINS[3]!,
    id: 4,
    name: 'nl-hy2-relay',
    label: 'NL Hysteria2 → XHTTP → SOCKS',
    entry_port: 0,
    client_inbound_tag: 'hy2-8443',
    enabled: true,
    egress_mode: 'gateway',
    gateway_id: 2,
    last_probe_ok: true,
    last_probe_status: 'degraded',
    last_probe_rtt_ms: 94,
    last_probe_error: 'fallback transit inbound active',
    last_probe_at: '2026-12-02T14:55:00Z',
    hops: [
      MOCK_CHAINS[3]!.hops[0]!,
      {
        id: 42,
        hop_order: 1,
        kind: 'node',
        node_id: 1,
        node_name: 'core-de-02',
        gateway_id: null,
        gateway_name: '',
        transit_family: 'ipv4',
        transit_inbound_tag: '',
        fallback_transit_inbound_tag: '',
        transit_uuid: '11111111-2222-4333-8444-555555555542',
      },
    ],
  },
];

const STORY_PROBES: Record<number, Schemas['ChainProbeResultDTO']> = {
  1: {
    chain_id: 1,
    ok: true,
    degraded: false,
    status: 'ok',
    probed_at: '2026-12-02T14:58:00Z',
    hops: [
      {
        hop_order: 0,
        from_kind: 'node',
        from_node_id: 2,
        from_node_name: 'edge-eu-01',
        from_gateway_id: null,
        from_gateway_name: null,
        to_kind: 'node',
        to_node_id: 1,
        to_node_name: 'core-de-02',
        to_gateway_id: null,
        to_gateway_name: null,
        transit_family: 'wg0',
        target: '10.250.0.2:8444',
        ok: true,
        rtt_ms: 14,
        skipped: true,
      },
    ],
    gateway_probe: {
      ok: true,
      rtt_ms: 28,
      egress_ip: '203.0.113.55',
      probed_at: '2026-12-02T14:58:00Z',
    },
  },
};

const nodesById = new Map(MOCK_NODES.map((n) => [n.id, n]));
const gatewaysById = new Map(MOCK_GATEWAYS.map((g) => [g.id, g]));
const subCountByChainId = new Map<number, number>([
  [1, 14],
  [2, 6],
  [3, 0],
  [4, 3],
]);

function InteractiveChainsTableStory({
  chains = STORY_CHAINS,
  loading = false,
  error = null,
  subsError = false,
  initialFilter = 'all',
  initialSearch = '',
}: {
  chains?: Schemas['ChainDTO'][];
  loading?: boolean;
  error?: string | null;
  subsError?: boolean;
  initialFilter?: ChainStatusFilter;
  initialSearch?: string;
}) {
  const [statusFilter, setStatusFilter] = useState<ChainStatusFilter>(initialFilter);
  const [searchQuery, setSearchQuery] = useState(initialSearch);

  const filteredChains = chains.filter((c) => {
    if (statusFilter === 'enabled' && !c.enabled) return false;
    if (statusFilter === 'disabled' && c.enabled) return false;
    if (!searchQuery.trim()) return true;
    const q = searchQuery.trim().toLowerCase();
    return c.name.toLowerCase().includes(q) || (c.label ?? '').toLowerCase().includes(q);
  });

  return (
    <ChainsTable
      chains={chains}
      filteredChains={filteredChains}
      nodesById={nodesById}
      gatewaysById={gatewaysById}
      subCountByChainId={subCountByChainId}
      subsError={subsError}
      probeResultsByChainId={STORY_PROBES}
      probeErrorByChainId={{}}
      probingChainIds={new Set([2])}
      statusFilter={statusFilter}
      onStatusFilterChange={setStatusFilter}
      searchQuery={searchQuery}
      onSearchQueryChange={setSearchQuery}
      loading={loading}
      error={error}
      onRetry={fn()}
      onCreate={fn()}
      onOpenChain={fn()}
      onProbeChain={fn()}
      onDeleteChain={fn()}
    />
  );
}

const meta = preview.meta({
  title: 'Chains/ChainsTable',
  component: ChainsTable,
  render: () => <InteractiveChainsTableStory />,
});

export const Default = meta.story({
  render: () => <InteractiveChainsTableStory />,
  play: async ({ canvasElement }) => {
    await expect(canvasElement.textContent).not.toMatch(/\b\d+\s+hops?\b/i);
    await expect(canvasElement.textContent).toContain('Protocols');
    await expect(canvasElement.textContent).toContain('Hops');
    await expect(canvasElement.textContent).not.toContain('Route');
    await expect(canvasElement.textContent).not.toContain('Cores');
    await expect(canvasElement.textContent).not.toContain('Egress');
    const firstRow = canvasElement.querySelector('tbody tr');
    await expect(firstRow).not.toBeNull();
    await expect(firstRow?.querySelector('[data-testid="chain-hops-1"]')?.textContent?.trim()).toBe('2');
    await expect(firstRow?.querySelector('button[aria-label="Probe"]')).not.toBeNull();
    await expect(firstRow?.querySelector('button[aria-label="Delete"]')).not.toBeNull();
    await expect(firstRow?.querySelector('button[aria-label*="More actions"]')).toBeNull();
  },
});

export const RussianLocale = meta.story({
  globals: { locale: 'ru' },
  render: () => <InteractiveChainsTableStory />,
  play: async ({ canvasElement }) => {
    await expect(canvasElement.textContent).toContain('Протоколы');
    await expect(canvasElement.textContent).toContain('Хопы');
    await expect(canvasElement.textContent).not.toContain('Маршрут');
    await expect(canvasElement.textContent).not.toContain('Ядра');
    await expect(canvasElement.textContent).not.toMatch(/\b\d+\s+хоп/i);
  },
});

export const FilteredEmpty = meta.story({
  render: () => <InteractiveChainsTableStory initialSearch="non-existent-chain" />,
});

export const Empty = meta.story({
  render: () => <InteractiveChainsTableStory chains={[]} />,
});

export const Loading = meta.story({
  render: () => <InteractiveChainsTableStory chains={[]} loading />,
});

export const ErrorState = meta.story({
  render: () => (
    <InteractiveChainsTableStory error="control plane returned HTTP 503 while listing chains" subsError />
  ),
});

export const NarrowMobileCardLayout = meta.story({
  render: () => (
    <div className="max-w-[390px]">
      <InteractiveChainsTableStory />
    </div>
  ),
});
