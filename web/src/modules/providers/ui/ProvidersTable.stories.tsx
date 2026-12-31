import { expect, fn, within } from 'storybook/test';
import type { Schemas } from '@/api/types';
import { MOCK_NODES, MOCK_PROVIDER_CATALOG } from '@/app/mocks/fixtures';
import preview from '../../../../.storybook/preview';
import { ProvidersTable } from './ProvidersTable';

const STORY_PROVIDERS: Schemas['ProviderDTO'][] = [
  {
    id: 1,
    name: 'cf-dns-primary',
    kind: 'cloudflare',
    category: 'dns',
    configured_keys: ['api_token', 'zone_id'],
    public_config: { zone_id: 'zone-example-001' },
    last_test_ok: true,
    last_test_at: '2026-12-01T12:00:00Z',
    last_test_detail: 'Cloudflare zone accessible',
    created_at: '2026-11-10T08:00:00Z',
    updated_at: '2026-12-01T12:00:00Z',
  },
  {
    id: 2,
    name: 'cf-dns-staging',
    kind: 'cloudflare',
    category: 'dns',
    configured_keys: ['api_token', 'zone_id'],
    public_config: { zone_id: 'zone-example-002' },
    last_test_ok: false,
    last_test_at: '2026-12-01T12:00:00Z',
    last_test_detail: 'Cloudflare API error HTTP 401: Invalid access token',
    created_at: '2026-11-12T08:00:00Z',
    updated_at: '2026-12-01T12:00:00Z',
  },
  {
    id: 3,
    name: 'cf-edge-dns',
    kind: 'cloudflare',
    category: 'dns',
    configured_keys: ['api_token', 'zone_id'],
    public_config: { zone_id: 'zone-example-003' },
    last_test_ok: null,
    last_test_at: null,
    last_test_detail: '',
    created_at: '2026-11-15T08:00:00Z',
    updated_at: '2026-12-01T12:05:00Z',
  },
];

const DESCRIPTOR_MAP = new Map(MOCK_PROVIDER_CATALOG.map((d) => [d.kind, d]));
const BOUND_MAP = new Map([[1, MOCK_NODES.slice(0, 2)]]);

const meta = preview.meta({
  title: 'Providers/ProvidersTable',
  component: ProvidersTable,
  args: {
    providers: STORY_PROVIDERS,
    descriptorByKind: DESCRIPTOR_MAP,
    boundNodesByProvider: BOUND_MAP,
    search: '',
    onSearchChange: fn(),
    loading: false,
    error: null,
    onRetry: fn(),
    onAdd: fn(),
    onInspect: fn(),
    onTestConnection: fn(),
    onEdit: fn(),
    onDelete: fn(),
  },
});

export const PopulatedWithPublicConfig = meta.story({
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(canvas.getAllByText('Connected').length).toBeGreaterThan(0);
    await expect(canvas.getAllByText('Failed to connect').length).toBeGreaterThan(0);
    await expect(canvas.getAllByRole('button', { name: 'Edit' }).length).toBeGreaterThan(0);
    await expect(canvas.queryByText(/\d+\s*ms/i)).not.toBeInTheDocument();

    const table = canvas.queryByRole('table');
    if (table) {
      const nonZeroTrigger = within(table).getByTestId('provider-bound-nodes-trigger');
      const zeroPill = within(table).getAllByTestId('provider-bound-nodes-zero')[0]!;
      const nonZeroPill = nonZeroTrigger.querySelector('.waygate-pill');
      await expect(nonZeroPill).not.toBeNull();
      const zeroRect = zeroPill.getBoundingClientRect();
      const nonZeroRect = nonZeroPill!.getBoundingClientRect();
      const zeroLabel = zeroPill.querySelector('.waygate-pill-label')!;
      const nonZeroLabel = nonZeroPill!.querySelector('.waygate-pill-label')!;
      await expect(Math.abs(zeroRect.height - nonZeroRect.height)).toBeLessThanOrEqual(0.5);
      await expect(Math.abs(zeroRect.left - nonZeroRect.left)).toBeLessThanOrEqual(0.5);
      await expect(
        Math.abs(zeroLabel.getBoundingClientRect().left - nonZeroLabel.getBoundingClientRect().left),
      ).toBeLessThanOrEqual(0.5);
    }
  },
});

export const MobileViewport = meta.story({
  globals: {
    viewport: { value: 'mobile2', isRotated: false },
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    const zeroBadges = canvas.getAllByTestId('provider-bound-nodes-zero');
    await expect(zeroBadges.length).toBeGreaterThan(0);
    await expect(zeroBadges[0]!.className).toContain('waygate-pill');
  },
});

export const Empty = meta.story({
  args: {
    providers: [],
  },
});

export const FilteredEmpty = meta.story({
  args: {
    providers: [],
    search: 'nonexistent',
  },
});

export const ErrorState = meta.story({
  args: {
    providers: [],
    error: '503: encryption key not configured',
  },
});

export const ManyBoundNodesAndUnknownKind = meta.story({
  args: {
    providers: [
      STORY_PROVIDERS[0]!,
      {
        id: 9,
        name: 'unknown-dns-provider',
        kind: 'unknown-dns',
        category: 'dns',
        configured_keys: [],
        public_config: {},
        last_test_ok: null,
        last_test_at: null,
        last_test_detail: '',
        created_at: '2026-10-01T08:00:00Z',
        updated_at: '2026-10-01T08:00:00Z',
      },
    ],
    boundNodesByProvider: new Map([
      [
        1,
        Array.from({ length: 64 }, (_, i) => ({
          ...MOCK_NODES[0]!,
          id: 500 + i,
          name: `edge-eu-${String(i + 1).padStart(3, '0')}`,
        })),
      ],
    ]),
  },
});
