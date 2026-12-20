import { expect, fn, screen, within } from 'storybook/test';
import type { ProviderDescriptorDTO } from '@/api/types';
import { MOCK_PROVIDER_CATALOG } from '@/app/mocks/fixtures';
import preview from '../../../../.storybook/preview';
import { ProviderCatalogCard } from './ProviderCatalogCard';
import { ProviderCatalogGrid } from './ProviderCatalogGrid';

const HETZNER_DESC = MOCK_PROVIDER_CATALOG.find((d) => d.kind === 'hetzner')!;
const SPRINTBOX_DESC = MOCK_PROVIDER_CATALOG.find((d) => d.kind === 'sprintbox')!;
const WEBDOCK_DESC = MOCK_PROVIDER_CATALOG.find((d) => d.kind === 'webdock')!;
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

const meta = preview.meta({
  title: 'Providers/ProviderCatalogCard',
  component: ProviderCatalogCard,
  args: {
    descriptor: SPRINTBOX_DESC,
    onCreate: fn(),
  },
});

export const SprintboxCard = meta.story({
  decorators: [
    (Story) => (
      <div className="max-w-sm">
        <Story />
      </div>
    ),
  ],
  play: async ({ canvasElement, userEvent }) => {
    const canvas = within(canvasElement);
    await expect(canvas.getByTestId('provider-logo-sprintbox')).toBeVisible();
    await expect(canvas.getByRole('button', { name: 'Create' })).toBeVisible();
    await expect(canvas.getByText('Server Discovery')).toBeVisible();
    await expect(canvas.getByText('Reboot VM')).toBeVisible();
    await expect(canvas.getByText('Manual IP Input')).toBeVisible();
    await expect(canvas.queryByText('Allocate IP')).not.toBeInTheDocument();
    await expect(canvas.queryByText('VM / IP')).not.toBeInTheDocument();
    await expect(canvas.queryByText('Built-in')).not.toBeInTheDocument();
    await expect(canvas.queryByText(/Configured/i)).not.toBeInTheDocument();

    await userEvent.click(canvas.getByTestId('capability-badge-discover_servers'));
    await expect(await screen.findByTestId('capability-help-discover_servers')).toBeVisible();
  },
});

export const WebdockCard = meta.story({
  args: {
    descriptor: WEBDOCK_DESC,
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
    await expect(canvas.getByTestId('provider-logo-webdock')).toBeVisible();
    await expect(canvas.getByRole('button', { name: 'Create' })).toBeVisible();
    await expect(canvas.getByText('Server Discovery')).toBeVisible();
    await expect(canvas.getByText('Reboot VM')).toBeVisible();
    await expect(canvas.getByText('Manual IP Input')).toBeVisible();
    await expect(canvas.queryByText('Allocate IP')).not.toBeInTheDocument();
  },
});

export const CloudflareCard = meta.story({
  args: {
    descriptor: CLOUDFLARE_DESC,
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
    await expect(canvas.getByTestId('provider-logo-cloudflare')).toBeVisible();
    await expect(canvas.getByText('Manage DNS')).toBeVisible();
    await expect(canvas.getByRole('button', { name: 'Create' })).toBeVisible();
    await expect(canvas.queryByRole('button', { name: /^Update$/i })).not.toBeInTheDocument();
  },
});

export const FullCatalogGridDesktop = meta.story({
  render: () => (
    <ProviderCatalogGrid
      descriptors={[HETZNER_DESC, SPRINTBOX_DESC, WEBDOCK_DESC, CLOUDFLARE_DESC, PLUGIN_DESC]}
      search=""
      onSearchChange={fn()}
      loading={false}
      error={null}
      onRetry={fn()}
      onCreate={fn()}
    />
  ),
});

export const FullCatalogGridRussian = meta.story({
  globals: { locale: 'ru' },
  render: () => (
    <ProviderCatalogGrid
      descriptors={[HETZNER_DESC, SPRINTBOX_DESC, WEBDOCK_DESC, CLOUDFLARE_DESC, PLUGIN_DESC]}
      search=""
      onSearchChange={fn()}
      loading={false}
      error={null}
      onRetry={fn()}
      onCreate={fn()}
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
      descriptors={[HETZNER_DESC, SPRINTBOX_DESC, WEBDOCK_DESC, CLOUDFLARE_DESC]}
      search=""
      onSearchChange={fn()}
      loading={false}
      error={null}
      onRetry={fn()}
      onCreate={fn()}
    />
  ),
});

export const CatalogLoadingAndErrorStates = meta.story({
  render: () => (
    <div className="flex flex-col gap-6">
      <ProviderCatalogGrid
        descriptors={[]}
        search=""
        onSearchChange={fn()}
        loading
        error={null}
        onRetry={fn()}
        onCreate={fn()}
      />
      <ProviderCatalogGrid
        descriptors={[]}
        search="missing"
        onSearchChange={fn()}
        loading={false}
        error={null}
        onRetry={fn()}
        onCreate={fn()}
      />
      <ProviderCatalogGrid
        descriptors={[]}
        search=""
        onSearchChange={fn()}
        loading={false}
        error="500: failed to load provider catalog"
        onRetry={fn()}
        onCreate={fn()}
      />
    </div>
  ),
});
