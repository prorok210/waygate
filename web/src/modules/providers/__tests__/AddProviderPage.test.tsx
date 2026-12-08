import { beforeEach, describe, expect, it, vi } from 'vitest';
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { nodesApi } from '@/modules/nodes';
import { providersApi } from '@/modules/providers';
import { AddProviderPage } from '@/pages/AddProviderPage';
import { renderWithProviders, selectRadixOption } from '@/test/testUtils';
import { SAMPLE_CATALOG, SAMPLE_PROVIDERS, makeNode } from './fixtures';

describe('AddProviderPage (/providers/new)', () => {
  beforeEach(() => {
    vi.restoreAllMocks();
    vi.spyOn(providersApi, 'catalog').mockResolvedValue({ items: SAMPLE_CATALOG });
    vi.spyOn(providersApi, 'list').mockResolvedValue({ items: SAMPLE_PROVIDERS });
    vi.spyOn(nodesApi, 'list').mockResolvedValue({
      items: [makeNode({ id: 10, name: 'edge-eu-01', ip_provider_id: 1, dns_provider_id: 2 })],
    });
  });

  it('renders breadcrumbs, provider logos, capability lists, category/search filters, and configured statuses', async () => {
    const user = userEvent.setup();
    renderWithProviders(<AddProviderPage />, { initialEntries: ['/providers/new'] });

    expect(
      await screen.findByRole('heading', { level: 1, name: 'Add Cloud / DNS Provider' }),
    ).toBeInTheDocument();
    const breadcrumb = screen.getByRole('navigation', { name: 'Breadcrumb' });
    expect(within(breadcrumb).getByRole('link', { name: 'Providers' })).toHaveAttribute('href', '/providers');
    expect(within(breadcrumb).getByText('Add Provider')).toBeInTheDocument();

    const hetznerCard = await screen.findByTestId('provider-catalog-card-hetzner');
    expect(within(hetznerCard).getByTestId('provider-logo-hetzner')).toBeInTheDocument();
    expect(within(hetznerCard).getByText('Hetzner Cloud')).toBeInTheDocument();
    expect(within(hetznerCard).getByText('Configured')).toBeInTheDocument();
    expect(within(hetznerCard).getByText('Allocate IP')).toBeInTheDocument();
    expect(within(hetznerCard).getByText('Server Discovery')).toBeInTheDocument();
    expect(within(hetznerCard).getByRole('button', { name: 'Update' })).toBeInTheDocument();
    expect(within(hetznerCard).getByRole('button', { name: 'Create Another' })).toBeInTheDocument();

    const sprintboxCard = screen.getByTestId('provider-catalog-card-sprintbox');
    expect(within(sprintboxCard).getByTestId('provider-logo-sprintbox')).toBeInTheDocument();
    expect(within(sprintboxCard).getByRole('button', { name: 'Create' })).toBeInTheDocument();

    const cfCard = screen.getByTestId('provider-catalog-card-cloudflare');
    expect(within(cfCard).getByTestId('provider-logo-cloudflare')).toBeInTheDocument();
    expect(within(cfCard).getByText('Manage DNS')).toBeInTheDocument();

    // Filter by category DNS
    await user.click(screen.getByRole('button', { name: /DNS \(1\)/i }));
    expect(screen.queryByTestId('provider-catalog-card-hetzner')).not.toBeInTheDocument();
    expect(screen.getByTestId('provider-catalog-card-cloudflare')).toBeInTheDocument();

    // Reset to All and search by capability
    await user.click(screen.getByRole('button', { name: /All \(3\)/i }));
    const searchInput = screen.getByRole('textbox', { name: 'Search provider catalog' });
    await user.type(searchInput, 'Server Discovery');
    expect(screen.getByTestId('provider-catalog-card-hetzner')).toBeInTheDocument();
    expect(screen.queryByTestId('provider-catalog-card-sprintbox')).not.toBeInTheDocument();

    // Search with zero matches shows filtered empty state with Show All
    await user.clear(searchInput);
    await user.type(searchInput, 'no-such-provider');
    expect(screen.getByText('No matching providers')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Show All' }));
    expect(screen.getByTestId('provider-catalog-card-sprintbox')).toBeInTheDocument();
  });

  it('opens locked ProviderConfigDialog from Sprintbox card with Test Connection, Advanced options, and creates provider', async () => {
    const user = userEvent.setup();
    const testConfigSpy = vi.spyOn(providersApi, 'testConfig').mockResolvedValue({
      ok: true,
      latency_ms: 41,
      detail: 'Sprintbox API reachable',
      account_hint: '2 servers',
    });
    const createdProvider = {
      id: 3,
      name: 'sprintbox-backup',
      kind: 'sprintbox',
      category: 'vm' as const,
      configured_keys: ['api_token', 'auth_scheme'],
      public_config: { auth_scheme: 'Token' },
      created_at: '2026-12-01T00:00:00Z',
      updated_at: '2026-12-01T00:00:00Z',
    };
    const createSpy = vi.spyOn(providersApi, 'create').mockResolvedValue(createdProvider);
    vi.spyOn(providersApi, 'list')
      .mockResolvedValueOnce({ items: SAMPLE_PROVIDERS })
      .mockResolvedValueOnce({ items: [...SAMPLE_PROVIDERS, createdProvider] });

    renderWithProviders(<AddProviderPage />, { initialEntries: ['/providers/new'] });

    const sbCard = await screen.findByTestId('provider-catalog-card-sprintbox');
    await user.click(within(sbCard).getByRole('button', { name: 'Create' }));

    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByText('Configure Sprintbox')).toBeInTheDocument();
    expect(within(dialog).queryByLabelText(/Provider Type/i)).not.toBeInTheDocument();
    expect(within(dialog).queryByLabelText(/Auth Scheme/i)).not.toBeInTheDocument();

    const tokenInput = within(dialog).getByLabelText(/API Token/i);
    expect(tokenInput).toHaveAttribute('autocomplete', 'new-password');

    await user.click(within(dialog).getByRole('button', { name: /Advanced options \(2\)/i }));
    await user.type(within(dialog).getByLabelText(/Provider Instance Name/i), 'sprintbox-backup');
    await user.type(tokenInput, 'example-sb-token');
    await selectRadixOption(user, within(dialog).getByLabelText(/Auth Scheme/i), 'Token');

    await user.click(within(dialog).getByRole('button', { name: 'Test Connection' }));
    await waitFor(() =>
      expect(testConfigSpy).toHaveBeenCalledWith({
        kind: 'sprintbox',
        config: {
          api_token: 'example-sb-token',
          auth_scheme: 'Token',
        },
      }),
    );
    expect(await within(dialog).findByTestId('provider-test-result')).toHaveTextContent('2 servers');

    await user.click(within(dialog).getByRole('button', { name: 'Create Provider' }));
    await waitFor(() =>
      expect(createSpy).toHaveBeenCalledWith({
        name: 'sprintbox-backup',
        kind: 'sprintbox',
        config: {
          api_token: 'example-sb-token',
          auth_scheme: 'Token',
        },
      }),
    );

    // Card transitions immediately to Configured with Update button
    await waitFor(() => {
      const updatedCard = screen.getByTestId('provider-catalog-card-sprintbox');
      expect(within(updatedCard).getByText('Configured')).toBeInTheDocument();
      expect(within(updatedCard).getByRole('button', { name: 'Update' })).toBeInTheDocument();
    });
  });

  it('updates configured Cloudflare zone_id directly from card without re-entering api_token and supports multi-instance cards', async () => {
    const user = userEvent.setup();
    const secondCF = {
      id: 4,
      name: 'cf-dns-secondary',
      kind: 'cloudflare',
      category: 'dns' as const,
      configured_keys: ['api_token', 'zone_id'],
      public_config: { zone_id: 'zone-example-009' },
      created_at: '2026-12-01T00:00:00Z',
      updated_at: '2026-12-01T00:00:00Z',
    };
    vi.spyOn(providersApi, 'list').mockResolvedValue({
      items: [...SAMPLE_PROVIDERS, secondCF],
    });
    const patchSpy = vi.spyOn(providersApi, 'patch').mockResolvedValue({
      ...SAMPLE_PROVIDERS[1]!,
      public_config: { zone_id: 'zone-updated-999' },
    });

    renderWithProviders(<AddProviderPage />, { initialEntries: ['/providers/new'] });

    const cfCard = await screen.findByTestId('provider-catalog-card-cloudflare');
    expect(within(cfCard).getByText('Configured: 2')).toBeInTheDocument();
    await user.click(within(cfCard).getByRole('button', { name: 'Update cf-dns' }));

    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByTestId('saved-secret-api_token')).toBeInTheDocument();
    expect(dialog.querySelector('input[type="password"]')).toBeNull();
    expect(within(dialog).getByRole('button', { name: 'Save Changes' })).toBeDisabled();

    const zoneInput = within(dialog).getByLabelText(/Default Zone ID/i);
    await user.clear(zoneInput);
    await user.type(zoneInput, 'zone-updated-999');

    const saveBtn = within(dialog).getByRole('button', { name: 'Save Changes' });
    expect(saveBtn).toBeEnabled();
    await user.click(saveBtn);

    await waitFor(() =>
      expect(patchSpy).toHaveBeenCalledWith(2, {
        name: 'cf-dns',
        config: { zone_id: 'zone-updated-999' },
      }),
    );
  });

  it('surfaces catalog and providers query failures with working Retry actions and prioritizes non-advanced public hints', async () => {
    const user = userEvent.setup();
    const catalogSpy = vi
      .spyOn(providersApi, 'catalog')
      .mockRejectedValueOnce(new Error('catalog service unavailable'))
      .mockResolvedValue({ items: SAMPLE_CATALOG });
    const listSpy = vi
      .spyOn(providersApi, 'list')
      .mockRejectedValueOnce(new Error('providers list failed'))
      .mockRejectedValueOnce(new Error('providers list failed'))
      .mockResolvedValue({
        items: [
          {
            ...SAMPLE_PROVIDERS[1]!,
            public_config: {
              base_url: 'https://cf.example.com/client/v4',
              zone_id: 'zone-priority-007',
            },
          },
        ],
      });

    renderWithProviders(<AddProviderPage />, { initialEntries: ['/providers/new'] });

    // Catalog error surfaces with Retry; clicking Retry loads catalog while persistent providers list error still surfaces cleanly
    expect(await screen.findByText('catalog service unavailable')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Retry' }));
    await waitFor(() => expect(catalogSpy).toHaveBeenCalledTimes(2));

    expect(await screen.findByText('Failed to load configured providers')).toBeInTheDocument();
    expect(screen.getByText('providers list failed')).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Retry' }));
    await waitFor(() => expect(listSpy).toHaveBeenCalledTimes(3));

    const cfCard = await screen.findByTestId('provider-catalog-card-cloudflare');
    expect(within(cfCard).getByText('zone_id=zone-priority-007')).toBeInTheDocument();
    expect(within(cfCard).queryByText(/base_url=/)).not.toBeInTheDocument();
  });
});
