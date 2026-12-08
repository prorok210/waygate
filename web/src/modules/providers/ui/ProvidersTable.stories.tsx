import { fn } from 'storybook/test';
import type { ProviderDTO } from '@/api/types';
import { MOCK_NODES, MOCK_PROVIDER_CATALOG } from '@/app/mocks/fixtures';
import preview from '../../../../.storybook/preview';
import type { ProviderConnectionTestState } from '../model/providerHelpers';
import { ProvidersTable } from './ProvidersTable';

const STORY_PROVIDERS: ProviderDTO[] = [
  {
    id: 1,
    name: 'hetzner-eu-primary',
    kind: 'hetzner',
    category: 'vm',
    configured_keys: ['api_token'],
    public_config: {},
    created_at: '2026-11-10T08:00:00Z',
    updated_at: '2026-12-01T12:00:00Z',
  },
  {
    id: 2,
    name: 'sprintbox-msk',
    kind: 'sprintbox',
    category: 'vm',
    configured_keys: ['api_token', 'auth_scheme', 'base_url'],
    public_config: {
      auth_scheme: 'Token',
      base_url: 'https://cp.sprintbox.ru/api/v1',
    },
    created_at: '2026-11-12T08:00:00Z',
    updated_at: '2026-12-01T12:00:00Z',
  },
  {
    id: 3,
    name: 'cf-edge-dns',
    kind: 'cloudflare',
    category: 'dns',
    configured_keys: ['api_token', 'zone_id'],
    public_config: { zone_id: 'zone-example-001' },
    created_at: '2026-11-15T08:00:00Z',
    updated_at: '2026-12-01T12:05:00Z',
  },
];

const STORY_TEST_STATES: Readonly<Record<number, ProviderConnectionTestState>> = {
  1: { ok: true, latencyMs: 42, detail: 'Hetzner Cloud API reachable', accountHint: '3 servers' },
  2: { ok: false, latencyMs: 61, detail: 'HTTP 401 unauthorized: token revoked' },
};

const DESCRIPTOR_MAP = new Map(MOCK_PROVIDER_CATALOG.map((d) => [d.kind, d]));
const BOUND_MAP = new Map([[1, MOCK_NODES.slice(0, 2)]]);

const meta = preview.meta({
  title: 'Providers/ProvidersTable',
  component: ProvidersTable,
  args: {
    providers: STORY_PROVIDERS,
    allProviders: STORY_PROVIDERS,
    descriptorByKind: DESCRIPTOR_MAP,
    boundNodesByProvider: BOUND_MAP,
    testStatesById: STORY_TEST_STATES,
    categoryFilter: 'all',
    onCategoryFilterChange: fn(),
    search: '',
    onSearchChange: fn(),
    loading: false,
    error: null,
    onRetry: fn(),
    onAdd: fn(),
    onTestConnection: fn(),
    onEdit: fn(),
    onDelete: fn(),
  },
});

export const PopulatedWithPublicConfig = meta.story({});

export const Empty = meta.story({
  args: {
    providers: [],
    allProviders: [],
  },
});

export const FilteredEmpty = meta.story({
  args: {
    providers: [],
    categoryFilter: 'dns',
    search: 'nonexistent',
  },
});

export const ErrorState = meta.story({
  args: {
    providers: [],
    allProviders: [],
    error: '503: encryption key not configured',
  },
});

export const ManyBoundNodesAndLegacy = meta.story({
  args: {
    providers: [
      STORY_PROVIDERS[0]!,
      {
        id: 9,
        name: 'legacy-manual-provider',
        kind: 'manual',
        category: 'vm',
        configured_keys: [],
        public_config: {},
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
