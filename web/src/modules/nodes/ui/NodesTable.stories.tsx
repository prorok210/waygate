import { expect, fn, userEvent, within } from 'storybook/test';
import preview from '../../../../.storybook/preview';
import type { Schemas } from '@/api/types';
import { MOCK_NODES } from '@/app/mocks/fixtures';
import { StatusBadge } from '@/common/ui';
import { NodeMirrorIndicator } from '@/modules/mirrors';
import { NodesTable } from './NodesTable';

const MIXED_CLUSTER_NODES: Schemas['NodeDTO'][] = [
  {
    ...MOCK_NODES[0]!,
    core_running: true,
  },
  {
    ...MOCK_NODES[1]!,
    public_domain: '',
    public_ipv6: '',
    core_running: true,
  },
  {
    ...MOCK_NODES[2]!,
    core_running: false,
  },
  {
    ...MOCK_NODES[3]!,
    public_domain: '',
    last_seen_at: null,
  },
];

const NO_DOMAIN_NODES: Schemas['NodeDTO'][] = [
  {
    ...MOCK_NODES[0]!,
    id: 11,
    name: 'edge-ip-only-01',
    public_domain: '',
    public_ipv4: '192.0.2.11',
    public_ipv6: '2001:db8::11',
    agent_addr: '10.250.0.11:9223',
    core_running: true,
  },
  {
    ...MOCK_NODES[1]!,
    id: 12,
    name: 'relay-v4-only-02',
    public_domain: '',
    public_ipv4: '198.51.100.12',
    public_ipv6: '',
    agent_addr: '10.250.0.12:9223',
    core_running: true,
  },
  {
    ...MOCK_NODES[3]!,
    id: 13,
    name: 'agent-no-public-ip-03',
    public_domain: '',
    public_ipv4: '',
    public_ipv6: '',
    agent_addr: '10.250.0.13:9223',
  },
];

const LONG_STRINGS_NODES: Schemas['NodeDTO'][] = [
  {
    ...MOCK_NODES[0]!,
    id: 31,
    name: 'eu-central-frankfurt-primary-edge-gateway-node-alpha-01',
    public_domain: 'very-long-edge-gateway-subdomain.eu-central.example.com',
    public_ipv4: '192.0.2.31',
    public_ipv6: '2001:0db8:85a3:0000:0000:8a2e:0370:7334',
    agent_addr: '10.250.0.31:9223',
    core_running: true,
  },
  {
    ...MOCK_NODES[2]!,
    id: 32,
    name: 'us-east-ashburn-egress-relay-with-extended-diagnostic-name-02',
    public_domain: 'us-east-ashburn-egress-relay.internal-cluster.example.com',
    public_ipv4: '203.0.113.32',
    public_ipv6: '2001:0db8:0001:0002:0003:0004:0005:0006',
    agent_addr: '10.250.0.32:9223',
    core_running: false,
    last_error:
      'agent heartbeat delayed: dial tcp [2001:0db8:0001:0002:0003:0004:0005:0006]:9223: context deadline exceeded',
  },
];

const PENDING_DISABLED_RAW_NODES: Schemas['NodeDTO'][] = [
  {
    ...MOCK_NODES[0]!,
    id: 41,
    name: 'pending-xray-41',
    core_running: false,
    last_seen_at: null,
    config_mode: 'raw',
    client_transport: 'ws',
    transit_transport: 'xhttp',
    public_domain: 'pending-41.example.com',
  },
  {
    ...MOCK_NODES[1]!,
    id: 42,
    name: 'disabled-haproxy-42',
    enabled: false,
    core_running: false,
    config_mode: 'raw',
    public_domain: '',
  },
];

const SINGBOX_MULTIPROTOCOL_NODES: Schemas['NodeDTO'][] = [
  {
    ...MOCK_NODES[0]!,
    id: 51,
    name: 'sb-edge-eu-01',
    core_type: 'singbox',
    core_running: true,
    public_domain: 'sb-edge-eu-01.example.com',
    public_ipv4: '198.51.100.51',
    public_ipv6: '2001:db8::51',
    agent_addr: '10.250.0.51:9223',
    core_config: { transit_transport: 'vision', transit_port: 8444 },
    client_inbounds: [
      {
        tag: 'hy2-8443',
        label: 'Hy2',
        enabled: true,
        is_default: true,
        protocol: 'hysteria2',
        transport: 'hysteria2',
        security_mode: 'tls',
        listen_port: 8443,
        published_port: 8443,
        listen_scope: 'public',
        network: 'udp',
        behind_sni_mux: false,
        sni_routable: false,
        supports_l4_passthrough: false,
        wire_tag_prefix: 'hy2-8443',
        sni: 'sb-edge-eu-01.example.com',
      },
      {
        tag: 'tuic-9443',
        label: 'TUIC',
        enabled: true,
        is_default: false,
        protocol: 'tuic',
        transport: 'tuic',
        security_mode: 'tls',
        listen_port: 9443,
        published_port: 9443,
        listen_scope: 'public',
        network: 'udp',
        behind_sni_mux: false,
        sni_routable: false,
        supports_l4_passthrough: false,
        wire_tag_prefix: 'tuic-9443',
        sni: 'sb-edge-eu-01.example.com',
      },
      {
        tag: 'anytls-10443',
        label: 'AnyTLS',
        enabled: true,
        is_default: false,
        protocol: 'anytls',
        transport: 'anytls',
        security_mode: 'tls',
        listen_port: 10443,
        published_port: 10443,
        listen_scope: 'public',
        network: 'tcp',
        behind_sni_mux: false,
        sni_routable: true,
        supports_l4_passthrough: true,
        wire_tag_prefix: 'anytls-10443',
        sni: 'sb-edge-eu-01.example.com',
      },
      {
        tag: 'vless-443',
        label: 'VLESS',
        enabled: true,
        is_default: false,
        protocol: 'vless',
        transport: 'vision',
        security_mode: 'reality',
        listen_port: 443,
        published_port: 443,
        listen_scope: 'public',
        network: 'tcp',
        behind_sni_mux: false,
        sni_routable: true,
        supports_l4_passthrough: true,
        wire_tag_prefix: 'vless-443',
        sni: 'sb-edge-eu-01.example.com',
      },
    ],
  },
  ...MIXED_CLUSTER_NODES.slice(0, 2),
];

function computeCounts(nodes: Schemas['NodeDTO'][]) {
  return {
    total: nodes.length,
    online: nodes.filter((n) => n.enabled && n.last_seen_at !== null && !n.last_error).length,
    enabled: nodes.filter((n) => n.enabled).length,
    disabled: nodes.filter((n) => !n.enabled).length,
    attention: nodes.filter((n) => n.enabled && Boolean(n.last_error)).length,
  };
}

async function assertTableAlignmentAndCleanColumns(canvasElement: HTMLElement) {
  const table = within(canvasElement).getByRole('table');
  const headers = within(table).getAllByRole('columnheader');
  const actionsHeader = headers[headers.length - 1]!;
  const rows = within(table).getAllByRole('row').slice(1);

  const actionsHeaderRect = actionsHeader.getBoundingClientRect();
  for (const row of rows) {
    const cells = within(row).getAllByRole('cell');
    const firstCell = cells[0]!;
    const lastCell = cells[cells.length - 1]!;
    const actionBtn = within(lastCell).getAllByRole('button').slice(-1)[0]!;
    const lastCellStyle = getComputedStyle(lastCell);
    const headerStyle = getComputedStyle(actionsHeader);
    const headerContentRight = actionsHeaderRect.right - Number.parseFloat(headerStyle.paddingRight || '0');
    const cellContentRight =
      lastCell.getBoundingClientRect().right - Number.parseFloat(lastCellStyle.paddingRight || '0');
    const actionBtnRect = actionBtn.getBoundingClientRect();

    expect(Math.abs(headerContentRight - cellContentRight)).toBeLessThanOrEqual(2);
    expect(Math.abs(cellContentRight - actionBtnRect.right)).toBeLessThanOrEqual(2);
    expect(within(firstCell).queryByText(/\.example\.com/)).toBeNull();
    const rowRect = row.getBoundingClientRect();
    const rowCenterY = (rowRect.top + rowRect.bottom) / 2;
    for (const cell of cells) {
      const content = cell.firstElementChild;
      if (content) {
        const contentRect = content.getBoundingClientRect();
        expect(Math.abs((contentRect.top + contentRect.bottom) / 2 - rowCenterY)).toBeLessThanOrEqual(2);
      }
    }
  }
}

const meta = preview.meta({
  title: 'Nodes/NodesTable',
  component: NodesTable,
  args: {
    nodes: MIXED_CLUSTER_NODES,
    loading: false,
    error: null,
    onRetry: fn(),
    counts: computeCounts(MIXED_CLUSTER_NODES),
    filter: 'all' as const,
    onFilterChange: fn(),
    coreFilter: 'all' as const,
    onCoreFilterChange: fn(),
    search: '',
    onSearchChange: fn(),
    isFiltered: false,
    onClearFilters: fn(),
    onAddNode: fn(),
    pendingActionNodeId: null,
    onSync: fn(),
    onRestart: fn(),
    onToggleEnabled: fn(),
    onDelete: fn(),
  },
});

export const DefaultCluster = meta.story({
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    const table = canvas.getByRole('table');
    const row1 = within(table).getByText('core-de-02').closest('tr')!;
    const firstCell1 = within(row1).getAllByRole('cell')[0]!;
    expect(within(firstCell1).queryByText('core-de-02.example.com')).toBeNull();
    expect(within(row1).getByTestId('node-endpoint-domain-1')).toHaveTextContent('core-de-02.example.com');

    const row2 = within(table).getByText('edge-eu-01').closest('tr')!;
    expect(within(row2).queryByTestId('node-endpoint-domain-2')).toBeNull();

    await assertTableAlignmentAndCleanColumns(canvasElement);
  },
});

export const WithoutPublicDomains = meta.story({
  args: {
    nodes: NO_DOMAIN_NODES,
    counts: computeCounts(NO_DOMAIN_NODES),
  },
  play: async ({ canvasElement }) => {
    const table = within(canvasElement).getByRole('table');
    const row11 = within(table).getByText('edge-ip-only-01').closest('tr')!;
    const firstCell11 = within(row11).getAllByRole('cell')[0]!;
    expect(within(firstCell11).queryByText('192.0.2.11')).toBeNull();
    expect(within(firstCell11).queryByText(/10\.250\.0\.11:9223/)).toBeNull();
    expect(within(row11).queryByTestId('node-endpoint-domain-11')).toBeNull();
    await assertTableAlignmentAndCleanColumns(canvasElement);
  },
});

export const LongNamesAndDomains = meta.story({
  args: {
    nodes: LONG_STRINGS_NODES,
    counts: computeCounts(LONG_STRINGS_NODES),
  },
});

export const PendingDisabledAndRawOverride = meta.story({
  args: {
    nodes: PENDING_DISABLED_RAW_NODES,
    counts: computeCounts(PENDING_DISABLED_RAW_NODES),
  },
});

export const NarrowDesktopScroll = meta.story({
  render: (args) => (
    <div className="mx-auto w-[840px] max-w-full">
      <NodesTable {...args} />
    </div>
  ),
  play: async ({ canvasElement }) => {
    await assertTableAlignmentAndCleanColumns(canvasElement);
  },
});

export const SingboxMultiprotocolDesktop = meta.story({
  args: {
    nodes: SINGBOX_MULTIPROTOCOL_NODES,
    counts: computeCounts(SINGBOX_MULTIPROTOCOL_NODES),
  },
  render: (args) => (
    <div className="mx-auto w-[1142px] max-w-full">
      <NodesTable {...args} />
    </div>
  ),
  play: async ({ canvasElement }) => {
    await assertTableAlignmentAndCleanColumns(canvasElement);
    const table = within(canvasElement).getByRole('table');
    const sbRow = within(table).getByText('sb-edge-eu-01').closest('tr')!;
    const overflowBadge = within(sbRow).getByTestId('node-transport-extra-overflow');
    const actionsCell = within(sbRow).getByTestId('node-actions-51').closest('td')!;
    const scrollWrap = table.parentElement!;
    expect(scrollWrap.scrollWidth).toBeLessThanOrEqual(scrollWrap.clientWidth + 1);
    expect(overflowBadge.getBoundingClientRect().right).toBeLessThanOrEqual(
      actionsCell.getBoundingClientRect().left,
    );
  },
});

export const LoadingState = meta.story({
  args: {
    nodes: [],
    loading: true,
    counts: computeCounts([]),
  },
});

export const ErrorState = meta.story({
  args: {
    nodes: [],
    error: 'Failed to reach control plane API (502 Bad Gateway)',
    counts: computeCounts([]),
  },
});

export const EmptyState = meta.story({
  args: {
    nodes: [],
    isFiltered: false,
    counts: computeCounts([]),
  },
});

export const FilteredEmptyState = meta.story({
  args: {
    nodes: [],
    isFiltered: true,
    search: 'nonexistent-node',
    counts: computeCounts(MIXED_CLUSTER_NODES),
  },
});

export const WithIpShowcaseBadges = meta.story({
  args: {
    renderIpBadges: (node) =>
      node.id === 3 ? (
        <div className="flex flex-wrap items-center gap-1">
          <StatusBadge variant="drifted" label="IP Drift" size="sm" />
        </div>
      ) : null,
    getExtraErrors: (node) =>
      node.id === 3
        ? [
            {
              id: 'ip-probe',
              title: 'IP probe failed (IPV4)',
              message: 'IPV4 203.0.113.77:8443 — tcp dial timeout',
              actionLink: {
                label: 'IP tab',
                to: '/nodes/3',
                search: { tab: 'ip' },
              },
            },
          ]
        : [],
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    const table = canvas.getByRole('table');
    await expect(within(table).getByText('IP Drift')).toBeVisible();
    await assertTableAlignmentAndCleanColumns(canvasElement);

    const errorTrigger = within(table).getByTestId('node-error-trigger-3');
    await expect(errorTrigger).toHaveTextContent('2 errors');
    await userEvent.click(errorTrigger);
    const popover = await within(document.body).findByTestId('node-error-popover-3');
    await expect(popover).toHaveTextContent('IP probe failed (IPV4)');
    await expect(popover).toHaveTextContent('IPV4 203.0.113.77:8443 — tcp dial timeout');
  },
});

export const RussianLocale = meta.story({
  globals: {
    locale: 'ru',
  },
  play: async ({ canvasElement }) => {
    await assertTableAlignmentAndCleanColumns(canvasElement);
  },
});

function parseRgb(color: string): [number, number, number] {
  const match = color.match(/rgba?\((\d+),\s*(\d+),\s*(\d+)/);
  return match ? [Number(match[1]), Number(match[2]), Number(match[3])] : [0, 0, 0];
}

function contrastRatio(fg: string, bg: string): number {
  const relLum = ([r, g, b]: [number, number, number]) => {
    const ch = [r, g, b].map((v) => {
      const s = v / 255;
      return s <= 0.03928 ? s / 12.92 : Math.pow((s + 0.055) / 1.055, 2.4);
    });
    return 0.2126 * ch[0]! + 0.7152 * ch[1]! + 0.0722 * ch[2]!;
  };
  const l1 = relLum(parseRgb(fg));
  const l2 = relLum(parseRgb(bg));
  const [hi, lo] = l1 >= l2 ? [l1, l2] : [l2, l1];
  return (hi + 0.05) / (lo + 0.05);
}

export const WithMirrorBadges = meta.story({
  globals: {
    theme: 'dark',
  },
  args: {
    renderMirrorBadge: (node) => {
      if (node.id === 2) {
        return (
          <NodeMirrorIndicator
            summary={{
              total: 1,
              active: 1,
              degraded: 0,
              error: 0,
              expiringSoon: 0,
              urls: ['https://mirror-1.example.com'],
            }}
          />
        );
      }
      if (node.id === 4) {
        return (
          <NodeMirrorIndicator
            summary={{
              total: 2,
              active: 1,
              degraded: 1,
              error: 0,
              expiringSoon: 0,
              urls: ['https://mirror-2.example.com', 'https://mirror-3.example.com'],
            }}
          />
        );
      }
      return null;
    },
  },
  play: async ({ canvasElement }) => {
    const badges = within(canvasElement).getAllByTestId('node-mirror-indicator');
    await expect(badges).toHaveLength(2);
    for (const badge of badges) {
      await expect(badge).toBeVisible();
      const styles = getComputedStyle(badge);
      await expect(Number.parseFloat(styles.opacity)).toBeGreaterThan(0.9);
      await expect(contrastRatio(styles.color, styles.backgroundColor)).toBeGreaterThanOrEqual(4.5);
    }
  },
});
