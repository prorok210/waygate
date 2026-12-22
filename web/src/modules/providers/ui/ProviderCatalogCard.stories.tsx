import { expect, fn, screen, within } from 'storybook/test';
import { MOCK_PROVIDER_CATALOG } from '@/app/mocks/fixtures';
import preview from '../../../../.storybook/preview';
import { ProviderCatalogCard } from './ProviderCatalogCard';
import { ProviderCatalogGrid } from './ProviderCatalogGrid';

const CLOUDFLARE_DESC = MOCK_PROVIDER_CATALOG.find((d) => d.kind === 'cloudflare')!;

const meta = preview.meta({
  title: 'Providers/ProviderCatalogCard',
  component: ProviderCatalogCard,
  args: {
    descriptor: CLOUDFLARE_DESC,
    onCreate: fn(),
  },
});

export const CloudflareCard = meta.story({
  decorators: [
    (Story) => (
      <div className="max-w-sm">
        <Story />
      </div>
    ),
  ],
  play: async ({ canvasElement, userEvent }) => {
    const canvas = within(canvasElement);
    await expect(canvas.getByTestId('provider-logo-cloudflare')).toBeVisible();
    await expect(canvas.getByText('Manage DNS')).toBeVisible();
    await expect(canvas.getByText('DNS TXT (ACME)')).toBeVisible();
    await expect(canvas.getByRole('button', { name: 'Create' })).toBeVisible();

    await userEvent.click(canvas.getByTestId('capability-badge-manage_dns'));
    await expect(await screen.findByTestId('capability-help-manage_dns')).toBeVisible();
  },
});

export const FullCatalogGridDesktop = meta.story({
  render: () => (
    <ProviderCatalogGrid
      descriptors={[CLOUDFLARE_DESC]}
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
      descriptors={[CLOUDFLARE_DESC]}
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
      descriptors={[CLOUDFLARE_DESC]}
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
