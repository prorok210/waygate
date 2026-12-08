import { expect, fn, within } from 'storybook/test';
import type { ProviderDTO, ProviderDescriptorDTO } from '@/api/types';
import { MOCK_PROVIDERS, MOCK_PROVIDER_CATALOG } from '@/app/mocks/fixtures';
import preview from '../../../../.storybook/preview';
import { ProviderCatalogCard } from './ProviderCatalogCard';
import { ProviderCatalogGrid } from './ProviderCatalogGrid';

const HETZNER_DESC = MOCK_PROVIDER_CATALOG.find((d) => d.kind === 'hetzner')!;
const SPRINTBOX_DESC = MOCK_PROVIDER_CATALOG.find((d) => d.kind === 'sprintbox')!;
const CLOUDFLARE_DESC = MOCK_PROVIDER_CATALOG.find((d) => d.kind === 'cloudflare')!;

const PLUGIN_DESC: ProviderDescriptorDTO = {
  kind: 'example-vm',
  display_name: 'Example Cloud Plugin',
  category: 'vm',
  source: 'plugin',
  description: 'External JSON-over-stdio cloud VM provider plugin with automated IP allocation.',
  capabilities: {
    can_allocate_ip: true,
    can_rotate_ip: true,
    can_reboot_server: true,
    can_discover_servers: true,
    can_manage_dns: false,
    requires_manual_ip: false,
  },
  fields: [{ key: 'api_token', label: 'API Token', type: 'password', required: true, secret: true }],
};

const MULTI_CF_INSTANCES: ProviderDTO[] = [
  MOCK_PROVIDERS[1]!,
  {
    id: 21,
    name: 'cf-dns-eu-very-long-production-account-name-01',
    kind: 'cloudflare',
    category: 'dns',
    configured_keys: ['api_token', 'zone_id'],
    public_config: { zone_id: 'zone-example-very-long-identifier-002' },
    created_at: '2026-11-10T08:15:00Z',
    updated_at: '2026-12-01T12:05:00Z',
  },
  {
    id: 22,
    name: 'cf-dns-staging',
    kind: 'cloudflare',
    category: 'dns',
    configured_keys: ['api_token'],
    public_config: {},
    created_at: '2026-11-12T08:15:00Z',
    updated_at: '2026-12-01T12:05:00Z',
  },
];

const meta = preview.meta({
  title: 'Providers/ProviderCatalogCard',
  component: ProviderCatalogCard,
  args: {
    descriptor: SPRINTBOX_DESC,
    configuredInstances: [],
    onCreate: fn(),
    onUpdate: fn(),
  },
});

export const UnconfiguredSprintbox = meta.story({
  decorators: [
    (Story) => (
      <div className="max-w-sm">
        <Story />
      </div>
    ),
  ],
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(canvas.getByTestId('provider-logo-sprintbox')).toBeVisible();
    await expect(canvas.getByRole('button', { name: 'Create' })).toBeVisible();
  },
});

export const SingleConfiguredCloudflare = meta.story({
  args: {
    descriptor: CLOUDFLARE_DESC,
    configuredInstances: [MOCK_PROVIDERS[1]!],
  },
  decorators: [
    (Story) => (
      <div className="max-w-sm">
        <Story />
      </div>
    ),
  ],
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(canvas.getByText('Configured')).toBeVisible();
    await expect(canvas.getByRole('button', { name: 'Update' })).toBeVisible();
    await expect(canvas.getByRole('button', { name: 'Create Another' })).toBeVisible();
  },
});

export const MultipleInstancesAndOverflow = meta.story({
  args: {
    descriptor: CLOUDFLARE_DESC,
    configuredInstances: MULTI_CF_INSTANCES,
  },
  decorators: [
    (Story) => (
      <div className="max-w-sm">
        <Story />
      </div>
    ),
  ],
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(canvas.getByText('Configured: 3')).toBeVisible();
    await expect(canvas.getByRole('button', { name: 'Update cf-dns' })).toBeVisible();
  },
});

export const FullCatalogGridDesktop = meta.story({
  render: () => (
    <ProviderCatalogGrid
      descriptors={[HETZNER_DESC, SPRINTBOX_DESC, CLOUDFLARE_DESC, PLUGIN_DESC]}
      allDescriptors={[HETZNER_DESC, SPRINTBOX_DESC, CLOUDFLARE_DESC, PLUGIN_DESC]}
      instancesByKind={
        new Map([
          ['hetzner', [MOCK_PROVIDERS[0]!]],
          ['cloudflare', MULTI_CF_INSTANCES.slice(0, 2)],
        ])
      }
      categoryFilter="all"
      onCategoryFilterChange={fn()}
      search=""
      onSearchChange={fn()}
      loading={false}
      error={null}
      onRetry={fn()}
      onCreate={fn()}
      onUpdate={fn()}
    />
  ),
});

export const FullCatalogGridRussian = meta.story({
  globals: { locale: 'ru' },
  render: () => (
    <ProviderCatalogGrid
      descriptors={[HETZNER_DESC, SPRINTBOX_DESC, CLOUDFLARE_DESC, PLUGIN_DESC]}
      allDescriptors={[HETZNER_DESC, SPRINTBOX_DESC, CLOUDFLARE_DESC, PLUGIN_DESC]}
      instancesByKind={
        new Map([
          ['hetzner', [MOCK_PROVIDERS[0]!]],
          ['cloudflare', [MOCK_PROVIDERS[1]!]],
        ])
      }
      categoryFilter="all"
      onCategoryFilterChange={fn()}
      search=""
      onSearchChange={fn()}
      loading={false}
      error={null}
      onRetry={fn()}
      onCreate={fn()}
      onUpdate={fn()}
    />
  ),
});

export const CatalogMobileViewport = meta.story({
  decorators: [
    (Story) => (
      <div className="w-[358px]">
        <Story />
      </div>
    ),
  ],
  render: () => (
    <ProviderCatalogGrid
      descriptors={[HETZNER_DESC, SPRINTBOX_DESC, CLOUDFLARE_DESC]}
      allDescriptors={[HETZNER_DESC, SPRINTBOX_DESC, CLOUDFLARE_DESC]}
      instancesByKind={new Map([['cloudflare', [MOCK_PROVIDERS[1]!]]])}
      categoryFilter="all"
      onCategoryFilterChange={fn()}
      search=""
      onSearchChange={fn()}
      loading={false}
      error={null}
      onRetry={fn()}
      onCreate={fn()}
      onUpdate={fn()}
    />
  ),
});

export const CatalogLoadingAndErrorStates = meta.story({
  render: () => (
    <div className="flex flex-col gap-6">
      <ProviderCatalogGrid
        descriptors={[]}
        allDescriptors={[]}
        instancesByKind={new Map()}
        categoryFilter="all"
        onCategoryFilterChange={fn()}
        search=""
        onSearchChange={fn()}
        loading
        error={null}
        onRetry={fn()}
        onCreate={fn()}
        onUpdate={fn()}
      />
      <ProviderCatalogGrid
        descriptors={[]}
        allDescriptors={MOCK_PROVIDER_CATALOG}
        instancesByKind={new Map()}
        categoryFilter="dns"
        onCategoryFilterChange={fn()}
        search="missing"
        onSearchChange={fn()}
        loading={false}
        error={null}
        onRetry={fn()}
        onCreate={fn()}
        onUpdate={fn()}
      />
      <ProviderCatalogGrid
        descriptors={[]}
        allDescriptors={[]}
        instancesByKind={new Map()}
        categoryFilter="all"
        onCategoryFilterChange={fn()}
        search=""
        onSearchChange={fn()}
        loading={false}
        error="500: failed to load provider catalog"
        onRetry={fn()}
        onCreate={fn()}
        onUpdate={fn()}
      />
    </div>
  ),
});
