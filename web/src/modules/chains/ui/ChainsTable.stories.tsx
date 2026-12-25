import { useState } from 'react';
import { expect, fn } from 'storybook/test';
import preview from '../../../../.storybook/preview';
import type { Schemas } from '@/api/types';
import { MOCK_CHAINS, MOCK_GATEWAYS, MOCK_NODES } from '@/app/mocks/fixtures';
import { type ChainStatusFilter, ChainsTable } from './ChainsTable';

const HAPROXY_CUSTOM_DEFAULT_NODE: Schemas['NodeDTO'] = {
  ...MOCK_NODES[1]!,
  id: 20,
  name: 'edge-ha-8443',
  core_type: 'haproxy',
  core_config: {
    ...(MOCK_NODES[1]!.core_config ?? {}),
    default_listen_port: 8443,
  },
};

const ALL_STORY_NODES: Schemas['NodeDTO'][] = [...MOCK_NODES, HAPROXY_CUSTOM_DEFAULT_NODE];

const STORY_CHAINS: Schemas['ChainDTO'][] = [
  MOCK_CHAINS[0]!,
  MOCK_CHAINS[1]!,
  {
    ...MOCK_CHAINS[2]!,
    id: 3,
    name: 'us-xray-default',
    label: 'US Xray Default Port (0 → 443)',
    entry_port: 0,
    enabled: false,
  },
  {
    ...MOCK_CHAINS[0]!,
    id: 4,
    name: 'nl-haproxy-custom-default',
    label: 'NL HAProxy Default (0 → 8443)',
    entry_port: 0,
    enabled: true,
    egress_mode: 'direct',
    gateway_id: null,
    hops: [
      {
        id: 41,
        hop_order: 0,
        kind: 'node',
        node_id: 20,
        node_name: 'edge-ha-8443',
        gateway_id: null,
        gateway_name: '',
        transit_family: 'wg0',
        transit_inbound_tag: '',
        fallback_transit_inbound_tag: '',
        transit_uuid: '',
      },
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
  4: {
    chain_id: 4,
    ok: false,
    degraded: false,
    status: 'failed',
    error: 'handshake timeout',
    hops: [
      {
        hop_order: 0,
        from_kind: 'node',
        from_node_id: 20,
        from_node_name: 'edge-ha-8443',
        from_gateway_id: null,
        from_gateway_name: null,
        to_kind: 'node',
        to_node_id: 1,
        to_node_name: 'core-de-02',
        to_gateway_id: null,
        to_gateway_name: null,
        transit_family: 'ipv4',
        target: '192.0.2.10:8444',
        ok: false,
        rtt_ms: 0,
        error: 'handshake timeout',
      },
    ],
  },
};

const nodesById = new Map(ALL_STORY_NODES.map((n) => [n.id, n]));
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
    await expect(canvasElement.textContent).not.toMatch(/:Auto\b/i);
    await expect(canvasElement.textContent).toContain('Hops');
    await expect(canvasElement.textContent).not.toContain('ENTRY PORT');
    await expect(canvasElement.textContent).toContain('1 hop');
    await expect(canvasElement.textContent).toContain('2 hops');
    const firstRow = canvasElement.querySelector('tbody tr');
    await expect(firstRow).not.toBeNull();
    await expect(firstRow?.querySelector('button[aria-label="Probe"]')).not.toBeNull();
    await expect(firstRow?.querySelector('button[aria-label="Delete"]')).not.toBeNull();
    await expect(firstRow?.querySelector('button[aria-label*="More actions"]')).toBeNull();
  },
});

export const RussianLocale = meta.story({
  globals: { locale: 'ru' },
  render: () => <InteractiveChainsTableStory />,
  play: async ({ canvasElement }) => {
    await expect(canvasElement.textContent).not.toMatch(/:Auto\b/i);
    await expect(canvasElement.textContent).toContain('Хопы');
    await expect(canvasElement.textContent).not.toContain('ПОРТ ВХОДА');
    await expect(canvasElement.textContent).toContain('1 хоп');
    await expect(canvasElement.textContent).toContain('2 хопа');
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
