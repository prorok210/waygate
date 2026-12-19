import { expect, fn, screen, within } from 'storybook/test';
import { MOCK_NODES, MOCK_PROVIDERS, MOCK_PROVIDER_CATALOG } from '@/app/mocks/fixtures';
import { handlers, resetMockState } from '@/app/mocks/handlers';
import preview from '../../../../.storybook/preview';
import { EditProviderDrawer } from './EditProviderDrawer';

const CF_PROVIDER = MOCK_PROVIDERS[1]!;
const CF_DESCRIPTOR = MOCK_PROVIDER_CATALOG.find((d) => d.kind === 'cloudflare')!;
const SB_DESCRIPTOR = MOCK_PROVIDER_CATALOG.find((d) => d.kind === 'sprintbox')!;

const meta = preview.meta({
  title: 'Providers/EditProviderDrawer',
  component: EditProviderDrawer,
  parameters: { useMsw: true },
  args: {
    provider: CF_PROVIDER,
    descriptor: CF_DESCRIPTOR,
    boundNodes: MOCK_NODES.slice(0, 1),
    onUpdated: fn(),
    onClose: fn(),
  },
  beforeEach({ msw }) {
    resetMockState();
    msw.use(...handlers);
  },
});

export const CloudflareWithStoredSecret = meta.story({
  play: async () => {
    const dialog = await screen.findByRole('dialog');
    await expect(within(dialog).getByLabelText(/Provider Instance Name/i)).toHaveValue('cf-dns');
    await expect(within(dialog).getByTestId('cloudflare-token-scopes-note')).toBeVisible();
    await expect(within(dialog).getByTestId('saved-secret-api_token')).toBeVisible();
    await expect(within(dialog).getByText('Token configured')).toBeVisible();
    await expect(within(dialog).queryByText(/Locked kind/i)).not.toBeInTheDocument();
    await expect(within(dialog).queryByText('Built-in')).not.toBeInTheDocument();
    await expect(within(dialog).getByTestId('provider-bound-nodes-trigger')).toHaveTextContent('1');
    await expect(await within(dialog).findByText(/3 available/i)).toBeVisible();
  },
});

export const ConnectionVerifiedInEdit = meta.story({
  play: async ({ userEvent }) => {
    const dialog = await screen.findByRole('dialog');
    await userEvent.click(within(dialog).getByRole('button', { name: /Test Connection/i }));
    const banner = await within(dialog).findByTestId('provider-test-result');
    await expect(within(banner).getByText('Connection verified')).toBeVisible();
  },
});

export const ConnectionFailedInEdit = meta.story({
  play: async ({ userEvent }) => {
    const dialog = await screen.findByRole('dialog');
    await userEvent.click(within(dialog).getByRole('button', { name: /Replace API Token/i }));
    await expect(within(dialog).getByRole('button', { name: 'Cancel replacement' })).toBeVisible();
    const secretInput = within(dialog).getByLabelText(/API Token/i);
    await expect(secretInput).toHaveAttribute('autocomplete', 'new-password');
    await userEvent.type(secretInput, 'invalid-token');
    await userEvent.click(within(dialog).getByRole('button', { name: /Test Connection/i }));
    const banner = await within(dialog).findByTestId('provider-test-result');
    await expect(within(banner).getByText(/Authentication failed/i)).toBeVisible();
  },
});

export const SprintboxAdvancedExpanded = meta.story({
  args: {
    provider: {
      id: 7,
      name: 'sb-custom-eu',
      kind: 'sprintbox',
      category: 'vm',
      configured_keys: ['auth_key', 'auth_login', 'base_url'],
      public_config: {
        auth_login: 'a123456',
        base_url: 'https://proxy.example.com/sprintbox',
      },
      created_at: '2026-11-12T08:00:00Z',
      updated_at: '2026-12-01T12:00:00Z',
    },
    descriptor: SB_DESCRIPTOR,
  },
  play: async () => {
    const dialog = await screen.findByRole('dialog');
    await expect(within(dialog).getByLabelText(/Account Login \(AUTH-LOGIN\)/i)).toHaveValue('a123456');
    await expect(within(dialog).getByTestId('saved-secret-auth_key')).toBeVisible();
    await expect(within(dialog).getByTestId('sprintbox-credentials-note')).toBeVisible();
    await expect(within(dialog).getByLabelText(/API Base URL/i)).toHaveValue(
      'https://proxy.example.com/sprintbox',
    );
  },
});
