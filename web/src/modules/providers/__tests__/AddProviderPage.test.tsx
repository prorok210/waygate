import { beforeEach, describe, expect, it, vi } from 'vitest';
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { providersApi } from '@/modules/providers';
import { AddProviderPage } from '@/pages/AddProviderPage';
import { renderWithProviders, renderWithRoutes, selectRadixOption } from '@/test/testUtils';
import { SAMPLE_CATALOG } from './fixtures';

describe('AddProviderPage (/providers/new)', () => {
  beforeEach(() => {
    vi.restoreAllMocks();
    vi.spyOn(providersApi, 'catalog').mockResolvedValue({ items: SAMPLE_CATALOG });
  });

  it('renders breadcrumbs, Cloudflare DNS catalog card, capabilities popover, and search', async () => {
    const user = userEvent.setup({ delay: null });
    renderWithProviders(<AddProviderPage />, { initialEntries: ['/providers/new'] });

    expect(await screen.findByRole('heading', { level: 1, name: 'Add DNS Provider' })).toBeInTheDocument();
    const breadcrumb = screen.getByRole('navigation', { name: 'Breadcrumb' });
    expect(within(breadcrumb).getByRole('link', { name: 'Providers' })).toHaveAttribute('href', '/providers');
    expect(within(breadcrumb).getByText('Add Provider')).toBeInTheDocument();

    const cfCard = await screen.findByTestId('provider-catalog-card-cloudflare');
    expect(within(cfCard).getByTestId('provider-logo-cloudflare')).toBeInTheDocument();
    expect(within(cfCard).getByText('Cloudflare DNS')).toBeInTheDocument();
    expect(within(cfCard).getByText('Manage DNS')).toBeInTheDocument();
    expect(within(cfCard).getByText('DNS TXT (ACME)')).toBeInTheDocument();
    expect(within(cfCard).getByRole('button', { name: 'Create' })).toBeInTheDocument();

    await user.click(within(cfCard).getByTestId('capability-badge-manage_dns'));
    expect(await screen.findByTestId('capability-help-manage_dns')).toHaveTextContent(
      /updates A\/AAAA DNS records/i,
    );
    await user.keyboard('{Escape}');

    const searchInput = screen.getByRole('textbox', { name: 'Search provider catalog' });
    await user.type(searchInput, 'ACME');
    expect(screen.getByTestId('provider-catalog-card-cloudflare')).toBeInTheDocument();

    await user.clear(searchInput);
    await user.type(searchInput, 'no-such-provider');
    expect(screen.getByText('No matching providers')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Show All' }));
    expect(screen.getByTestId('provider-catalog-card-cloudflare')).toBeInTheDocument();
  });

  it('shows Cloudflare token scopes note, loads zones, tests connection, creates provider, and navigates back', async () => {
    const user = userEvent.setup({ delay: null });
    const listZonesSpy = vi.spyOn(providersApi, 'listZones').mockResolvedValue({
      items: [
        { id: 'zone-example-001', name: 'example.com', status: 'active' },
        { id: 'zone-example-002', name: 'edge.example.com', status: 'active' },
      ],
    });
    const testConfigSpy = vi.spyOn(providersApi, 'testConfig').mockResolvedValue({
      ok: true,
      latency_ms: 41,
      detail: 'Cloudflare zone accessible',
      account_hint: 'edge.example.com',
    });
    const createSpy = vi.spyOn(providersApi, 'create').mockResolvedValue({
      id: 4,
      name: 'cloudflare-1',
      kind: 'cloudflare',
      category: 'dns',
      configured_keys: ['api_token', 'zone_id'],
      public_config: { zone_id: 'zone-example-002' },
      created_at: '2026-12-01T00:00:00Z',
      updated_at: '2026-12-01T00:00:00Z',
    });

    renderWithRoutes(
      [
        { path: '/providers/new', element: <AddProviderPage /> },
        { path: '/providers', element: <div data-testid="providers-list-route">Providers List</div> },
      ],
      { initialEntries: ['/providers/new'] },
    );

    const cfCard = await screen.findByTestId('provider-catalog-card-cloudflare');
    await user.click(within(cfCard).getByRole('button', { name: 'Create' }));

    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByTestId('cloudflare-token-scopes-note')).toHaveTextContent(
      /Zone → Zone → Read.*Zone → DNS → Edit/i,
    );

    const loadZonesBtn = within(dialog).getByRole('button', { name: 'Load zones' });
    expect(loadZonesBtn).toBeDisabled();
    expect(within(dialog).getByLabelText(/Default Zone/i)).toBeDisabled();
    expect(dialog.querySelector('input[id$="zone_id"]')).toBeNull();

    const tokenInput = within(dialog).getByLabelText(/API Token/i);
    expect(tokenInput).toHaveAttribute('autocomplete', 'new-password');
    await user.type(tokenInput, 'cf-create-tok');
    expect(loadZonesBtn).toBeEnabled();
    await user.click(loadZonesBtn);

    await waitFor(() =>
      expect(listZonesSpy).toHaveBeenCalledWith({
        kind: 'cloudflare',
        config: { api_token: 'cf-create-tok' },
      }),
    );

    await selectRadixOption(user, within(dialog).getByLabelText(/Default Zone/i), /edge\.example\.com/);
    await user.click(within(dialog).getByRole('button', { name: 'Test Connection' }));
    await waitFor(() =>
      expect(testConfigSpy).toHaveBeenCalledWith({
        kind: 'cloudflare',
        config: { api_token: 'cf-create-tok', zone_id: 'zone-example-002' },
      }),
    );
    expect(await within(dialog).findByTestId('provider-test-result')).toHaveTextContent(
      'Cloudflare zone accessible',
    );

    await user.click(within(dialog).getByRole('button', { name: 'Create Provider' }));
    await waitFor(() =>
      expect(createSpy).toHaveBeenCalledWith({
        kind: 'cloudflare',
        config: { api_token: 'cf-create-tok', zone_id: 'zone-example-002' },
      }),
    );
    expect(await screen.findByTestId('providers-list-route')).toBeInTheDocument();
  });

  it('surfaces catalog query failure with working Retry action', async () => {
    const user = userEvent.setup({ delay: null });
    const catalogSpy = vi
      .spyOn(providersApi, 'catalog')
      .mockRejectedValueOnce(new Error('catalog service unavailable'))
      .mockResolvedValue({ items: SAMPLE_CATALOG });

    renderWithProviders(<AddProviderPage />, { initialEntries: ['/providers/new'] });

    expect(await screen.findByText('catalog service unavailable')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Retry' }));
    await waitFor(() => expect(catalogSpy).toHaveBeenCalledTimes(2));

    expect(await screen.findByTestId('provider-catalog-card-cloudflare')).toBeInTheDocument();
  });
});
