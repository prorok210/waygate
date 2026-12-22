import { expect, fn, screen, within } from 'storybook/test';
import { MOCK_NODES, MOCK_PROVIDERS, MOCK_PROVIDER_CATALOG } from '@/app/mocks/fixtures';
import { handlers, resetMockState } from '@/app/mocks/handlers';
import preview from '../../../../.storybook/preview';
import { ProviderConfigDialog } from './ProviderConfigDialog';

const CF_DESC = MOCK_PROVIDER_CATALOG.find((d) => d.kind === 'cloudflare')!;
const CF_PROVIDER = MOCK_PROVIDERS.find((p) => p.kind === 'cloudflare')!;

const meta = preview.meta({
  title: 'Providers/ProviderConfigDialog',
  component: ProviderConfigDialog,
  parameters: { useMsw: true },
  args: {
    mode: 'create',
    open: true,
    descriptor: CF_DESC,
    onOpenChange: fn(),
  },
  beforeEach({ msw }) {
    resetMockState();
    msw.use(...handlers);
  },
});

export const CreateCloudflareWithZoneSelectionAndTest = meta.story({
  args: {
    mode: 'create',
    open: true,
    descriptor: CF_DESC,
    onOpenChange: fn(),
  },
  play: async ({ userEvent }) => {
    const dialog = await screen.findByRole('dialog');
    await expect(within(dialog).getByTestId('cloudflare-token-scopes-note')).toBeVisible();
    await expect(within(dialog).queryByLabelText(/API Base URL/i)).not.toBeInTheDocument();
    await expect(within(dialog).getByRole('button', { name: 'Load zones' })).toBeDisabled();

    await userEvent.type(within(dialog).getByLabelText(/API Token/i), 'example-cf-token');
    await userEvent.click(within(dialog).getByRole('button', { name: 'Load zones' }));
    await expect(await within(dialog).findByText(/3 available/i)).toBeVisible();

    await userEvent.click(within(dialog).getByLabelText(/Default Zone/i));
    await userEvent.click(await screen.findByRole('option', { name: /edge\.example\.com/i }));

    await userEvent.click(within(dialog).getByRole('button', { name: /Test Connection/i }));
    const banner = await within(dialog).findByTestId('provider-test-result');
    await expect(within(banner).getByText('Connection verified')).toBeVisible();
    await expect(within(banner).getByText(/Cloudflare zone zone-example-002 accessible/i)).toBeVisible();
    await expect(within(banner).queryByText(/\d+\s*ms/i)).not.toBeInTheDocument();
  },
});

export const EditCloudflareUpdateZoneOnly = meta.story({
  args: {
    mode: 'edit',
    open: true,
    provider: CF_PROVIDER,
    descriptor: CF_DESC,
    boundNodes: MOCK_NODES.slice(0, 1),
    onOpenChange: fn(),
    onUpdated: fn(),
  },
  play: async ({ userEvent }) => {
    const dialog = await screen.findByRole('dialog');
    await expect(within(dialog).getByTestId('saved-secret-api_token')).toBeVisible();
    await expect(within(dialog).getByTestId('cloudflare-token-scopes-note')).toBeVisible();
    await expect(within(dialog).getByRole('button', { name: 'Save Changes' })).toBeDisabled();
    await expect(await within(dialog).findByText(/3 available/i)).toBeVisible();

    await userEvent.click(within(dialog).getByLabelText(/Default Zone/i));
    await userEvent.click(await screen.findByRole('option', { name: /edge\.example\.com/i }));
    await expect(within(dialog).getByRole('button', { name: 'Save Changes' })).toBeEnabled();

    await userEvent.click(within(dialog).getByRole('button', { name: /Test Connection/i }));
    const banner = await within(dialog).findByTestId('provider-test-result');
    await expect(within(banner).getByText('Connection verified')).toBeVisible();
  },
});

export const EditDescriptorMissing = meta.story({
  args: {
    mode: 'edit',
    open: true,
    provider: {
      id: 99,
      name: 'unknown-dns',
      kind: 'unknown-dns',
      category: 'dns',
      configured_keys: [],
      public_config: {},
      created_at: '2026-11-01T00:00:00Z',
      updated_at: '2026-11-01T00:00:00Z',
    },
    descriptor: undefined,
    catalogLoading: false,
    onOpenChange: fn(),
  },
  play: async () => {
    const dialog = await screen.findByRole('dialog');
    await expect(within(dialog).getByTestId('provider-bound-nodes-zero')).toHaveTextContent('0');
    await expect(within(dialog).getByTestId('provider-bound-nodes-zero').className).toContain('waygate-pill');
    await expect(within(dialog).getByText('Provider schema unavailable')).toBeVisible();
    await expect(within(dialog).getByRole('button', { name: /Test Connection/i })).toBeDisabled();
  },
});

export const EditCatalogLoadError = meta.story({
  args: {
    mode: 'edit',
    open: true,
    provider: CF_PROVIDER,
    descriptor: undefined,
    catalogLoading: false,
    catalogError: '500: failed to load provider catalog',
    onRetryCatalog: fn(),
    onOpenChange: fn(),
  },
  play: async () => {
    const dialog = await screen.findByRole('dialog');
    await expect(within(dialog).getByText('Failed to load provider schema')).toBeVisible();
    await expect(within(dialog).getByRole('button', { name: 'Retry' })).toBeVisible();
  },
});

export const EditCloudflareAllowedCustomOrigins = meta.story({
  args: {
    mode: 'edit',
    open: true,
    provider: CF_PROVIDER,
    descriptor: {
      ...CF_DESC,
      fields: CF_DESC.fields.map((field) =>
        field.key === 'base_url'
          ? {
              ...field,
              type: 'select' as const,
              placeholder: 'https://api.cloudflare.com',
              options: ['https://api.cloudflare.com', 'https://cf-proxy.example.com'],
            }
          : field,
      ),
    },
    boundNodes: MOCK_NODES.slice(0, 1),
    onOpenChange: fn(),
    onUpdated: fn(),
  },
  play: async ({ userEvent }) => {
    const dialog = await screen.findByRole('dialog');
    await userEvent.click(within(dialog).getByRole('button', { name: /Advanced/i }));
    const baseUrlSelect = await within(dialog).findByLabelText(/API Base URL/i);
    await userEvent.click(baseUrlSelect);
    await userEvent.click(await screen.findByRole('option', { name: /https:\/\/cf-proxy\.example\.com/i }));
    await expect(
      await within(dialog).findByText(/Changing the API base URL requires re-entering this credential/i),
    ).toBeVisible();
  },
});
