import { expect, fn, screen, within } from 'storybook/test';
import { MOCK_NODES, MOCK_PROVIDERS, MOCK_PROVIDER_CATALOG } from '@/app/mocks/fixtures';
import { handlers, resetMockState } from '@/app/mocks/handlers';
import preview from '../../../../.storybook/preview';
import { ProviderConfigDialog } from './ProviderConfigDialog';

const HETZNER_DESC = MOCK_PROVIDER_CATALOG.find((d) => d.kind === 'hetzner')!;
const SPRINTBOX_DESC = MOCK_PROVIDER_CATALOG.find((d) => d.kind === 'sprintbox')!;
const WEBDOCK_DESC = MOCK_PROVIDER_CATALOG.find((d) => d.kind === 'webdock')!;
const CF_DESC = MOCK_PROVIDER_CATALOG.find((d) => d.kind === 'cloudflare')!;
const CF_PROVIDER = MOCK_PROVIDERS[1]!;

const meta = preview.meta({
  title: 'Providers/ProviderConfigDialog',
  component: ProviderConfigDialog,
  parameters: { useMsw: true },
  args: {
    mode: 'create',
    open: true,
    descriptor: HETZNER_DESC,
    onOpenChange: fn(),
  },
  beforeEach({ msw }) {
    resetMockState();
    msw.use(...handlers);
  },
});

export const CreateHetzner = meta.story({
  play: async () => {
    const dialog = await screen.findByRole('dialog');
    await expect(within(dialog).getByTestId('provider-logo-hetzner')).toBeVisible();
    await expect(within(dialog).getByText('Optional')).toBeVisible();
    const tokenInput = await within(dialog).findByLabelText(/API Token/i);
    await expect(tokenInput).toHaveAttribute('autocomplete', 'new-password');
    await expect(within(dialog).queryByLabelText(/API Base URL/i)).not.toBeInTheDocument();
  },
});

export const CreateSprintboxExpandedAdvanced = meta.story({
  args: {
    mode: 'create',
    open: true,
    descriptor: SPRINTBOX_DESC,
    onOpenChange: fn(),
  },
  play: async ({ userEvent }) => {
    const dialog = await screen.findByRole('dialog');
    await expect(within(dialog).getByTestId('provider-logo-sprintbox')).toBeVisible();
    await expect(within(dialog).getByLabelText(/Account Login \(AUTH-LOGIN\)/i)).toBeVisible();
    await expect(within(dialog).getByLabelText(/API Key \(AUTH-KEY\)/i)).toBeVisible();
    await expect(within(dialog).getByTestId('sprintbox-credentials-note')).toBeVisible();
    const toggle = await within(dialog).findByRole('button', { name: /Advanced options \(1\)/i });
    await expect(toggle).toHaveAttribute('aria-expanded', 'false');
    await userEvent.click(toggle);
    await expect(within(dialog).getByLabelText(/API Base URL/i)).toBeVisible();
    await expect(within(dialog).queryByLabelText(/Auth Scheme/i)).not.toBeInTheDocument();
  },
});

export const CreateWebdockWithTest = meta.story({
  args: {
    mode: 'create',
    open: true,
    descriptor: WEBDOCK_DESC,
    onOpenChange: fn(),
  },
  play: async ({ userEvent }) => {
    const dialog = await screen.findByRole('dialog');
    await expect(within(dialog).getByTestId('provider-logo-webdock')).toBeVisible();
    await expect(within(dialog).getByTestId('webdock-credentials-note')).toBeVisible();
    const tokenInput = await within(dialog).findByLabelText(/API Token/i);
    await expect(tokenInput).toHaveAttribute('autocomplete', 'new-password');
    await userEvent.type(tokenInput, 'example-webdock-token');
    await userEvent.click(within(dialog).getByRole('button', { name: /Test Connection/i }));
    const banner = await within(dialog).findByTestId('provider-test-result');
    await expect(within(banner).getByText('Connection verified')).toBeVisible();
    await expect(within(banner).getByText(/Webdock API reachable/i)).toBeVisible();
  },
});

export const EditWebdockSavedSecret = meta.story({
  args: {
    mode: 'edit',
    open: true,
    provider: {
      id: 12,
      name: 'webdock-dk',
      kind: 'webdock',
      category: 'vm',
      configured_keys: ['api_token', 'base_url'],
      public_config: { base_url: 'https://proxy.example.com/webdock/v1' },
      created_at: '2026-11-10T08:00:00Z',
      updated_at: '2026-12-01T12:00:00Z',
    },
    descriptor: WEBDOCK_DESC,
    onOpenChange: fn(),
    onUpdated: fn(),
  },
  play: async () => {
    const dialog = await screen.findByRole('dialog');
    await expect(within(dialog).getByTestId('provider-logo-webdock')).toBeVisible();
    await expect(within(dialog).getByTestId('saved-secret-api_token')).toBeVisible();
    await expect(within(dialog).getByTestId('webdock-credentials-note')).toBeVisible();
    await expect(within(dialog).getByRole('button', { name: 'Save Changes' })).toBeDisabled();
    const advToggle = await within(dialog).findByRole('button', { name: /Advanced options \(1\)/i });
    await expect(advToggle).toHaveAttribute('aria-expanded', 'true');
    await expect(within(dialog).getByLabelText(/API Base URL/i)).toHaveValue(
      'https://proxy.example.com/webdock/v1',
    );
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

export const EditLegacyDescriptorMissing = meta.story({
  args: {
    mode: 'edit',
    open: true,
    provider: {
      id: 99,
      name: 'legacy-manual-vm',
      kind: 'manual',
      category: 'vm',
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
