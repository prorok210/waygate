import { beforeEach, describe, expect, it, vi } from 'vitest';
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { nodesApi } from '@/modules/nodes';
import { providersApi } from '@/modules/providers';
import { ProvidersPage } from '@/pages/ProvidersPage';
import { renderWithProviders, renderWithRoutes } from '@/test/testUtils';
import { SAMPLE_CATALOG, SAMPLE_PROVIDERS, makeNode } from './fixtures';

describe('ProvidersPage (S13)', () => {
  beforeEach(() => {
    vi.restoreAllMocks();
    vi.spyOn(providersApi, 'catalog').mockResolvedValue({ items: SAMPLE_CATALOG });
    vi.spyOn(providersApi, 'list').mockResolvedValue({ items: SAMPLE_PROVIDERS });
    vi.spyOn(nodesApi, 'list').mockResolvedValue({
      items: [makeNode({ id: 10, name: 'edge-eu-01', ip_provider_id: 1 })],
    });
  });

  it('renders provider logos, category filter, configured_keys pills without secret values, mobile summary cards, and delete warning', async () => {
    const user = userEvent.setup();
    const removeSpy = vi.spyOn(providersApi, 'remove').mockResolvedValue({ ok: true });

    renderWithProviders(<ProvidersPage />, { initialEntries: ['/providers'] });

    expect(await screen.findByRole('heading', { name: 'Cloud & DNS Providers' })).toBeInTheDocument();
    expect(screen.queryByRole('navigation', { name: 'Infrastructure views' })).not.toBeInTheDocument();
    expect(screen.queryByRole('navigation', { name: 'Breadcrumb' })).not.toBeInTheDocument();

    expect((await screen.findAllByTestId('provider-logo-hetzner')).length).toBeGreaterThan(0);
    expect(screen.getAllByTestId('provider-logo-cloudflare').length).toBeGreaterThan(0);
    expect(screen.getAllByText('api_token').length).toBeGreaterThan(0);
    expect(screen.getAllByText('zone-example-001').length).toBeGreaterThan(0);
    expect(screen.getAllByText('1 node(s)').length).toBeGreaterThan(0);
    expect(screen.getByTestId('provider-mobile-card-1')).toBeInTheDocument();

    // Filter to DNS Providers
    await user.click(screen.getByRole('button', { name: /DNS \(1\)/i }));
    expect(screen.queryByText('hetzner-main')).not.toBeInTheDocument();
    expect(screen.getAllByText('cf-dns').length).toBeGreaterThan(0);

    // Reset to All and open Delete confirmation for hetzner-main (1 bound node)
    await user.click(screen.getByRole('button', { name: /All \(2\)/i }));
    const deleteBtns = screen.getAllByRole('button', { name: 'Delete' });
    await user.click(deleteBtns[0]!);

    const dialog = await screen.findByRole('alertdialog');
    expect(within(dialog).getByText(/unbind 1 node\(s\).*edge-eu-01/i)).toBeInTheDocument();

    await user.click(within(dialog).getByRole('button', { name: 'Delete Provider' }));
    await waitFor(() => expect(removeSpy).toHaveBeenCalledWith(1));
  });

  it('navigates to /providers/new when clicking Add Provider', async () => {
    const user = userEvent.setup();
    renderWithRoutes(
      [
        { path: '/providers', element: <ProvidersPage /> },
        { path: '/providers/new', element: <div data-testid="add-provider-route">Add Route</div> },
      ],
      { initialEntries: ['/providers'] },
    );

    await user.click(await screen.findByRole('button', { name: /Add Provider/i }));
    expect(await screen.findByTestId('add-provider-route')).toBeInTheDocument();
  });

  it('tests saved provider connection from ProvidersTable row, disables test for legacy manual rows, and opens EditProviderDrawer', async () => {
    const user = userEvent.setup();
    vi.spyOn(providersApi, 'list').mockResolvedValue({
      items: [
        ...SAMPLE_PROVIDERS,
        {
          id: 9,
          name: 'legacy-manual-prov',
          kind: 'manual',
          category: 'vm',
          configured_keys: [],
          public_config: {},
          created_at: '2026-11-01T00:00:00Z',
          updated_at: '2026-11-01T00:00:00Z',
        },
      ],
    });

    const testByIdSpy = vi
      .spyOn(providersApi, 'testById')
      .mockResolvedValueOnce({
        ok: true,
        latency_ms: 35,
        detail: 'Hetzner Cloud API reachable',
        account_hint: '3 servers',
      })
      .mockResolvedValueOnce({
        ok: false,
        latency_ms: 60,
        detail: 'Cloudflare token invalid',
      });
    const patchSpy = vi.spyOn(providersApi, 'patch').mockResolvedValue({
      ...SAMPLE_PROVIDERS[1]!,
      name: 'cf-dns-updated',
    });

    renderWithProviders(<ProvidersPage />, { initialEntries: ['/providers'] });
    const table = await screen.findByRole('table');

    const rows = within(table).getAllByRole('row');
    await user.click(within(rows[1]!).getByRole('button', { name: 'Test Connection' }));
    await waitFor(() => expect(testByIdSpy).toHaveBeenCalledWith(1));
    expect(await within(rows[1]!).findByText('Connected')).toBeInTheDocument();
    expect(within(rows[1]!).getByText('35 ms · 3 servers')).toBeInTheDocument();

    await user.click(within(rows[2]!).getByRole('button', { name: 'Test Connection' }));
    await waitFor(() => expect(testByIdSpy).toHaveBeenCalledWith(2));
    expect(await within(rows[2]!).findByText('Failed')).toBeInTheDocument();
    expect(within(rows[2]!).getByText('Cloudflare token invalid')).toBeInTheDocument();

    // Legacy manual row disables Test Connection
    expect(within(rows[3]!).getByRole('button', { name: 'Test Connection' })).toBeDisabled();

    // Edit row 2 opens EditProviderDrawer
    await user.click(within(rows[2]!).getByRole('button', { name: 'Edit' }));
    const editDialog = await screen.findByRole('dialog');
    const nameInput = within(editDialog).getByLabelText(/Provider Instance Name/i);
    await user.clear(nameInput);
    await user.type(nameInput, 'cf-dns-updated');
    await user.click(within(editDialog).getByRole('button', { name: 'Save Changes' }));

    await waitFor(() =>
      expect(patchSpy).toHaveBeenCalledWith(2, {
        name: 'cf-dns-updated',
      }),
    );
  });

  it('filters providers via always-visible inline search including public_config values', async () => {
    const user = userEvent.setup();
    renderWithProviders(<ProvidersPage />, { initialEntries: ['/providers'] });

    await screen.findByRole('table');
    expect(screen.queryByRole('button', { name: /^Filters/i })).not.toBeInTheDocument();
    expect(document.querySelector('select')).toBeNull();
    expect(screen.queryByRole('button', { name: 'Reset' })).not.toBeInTheDocument();

    const searchInput = screen.getByRole('textbox', { name: 'Search providers' });
    await user.type(searchInput, 'zone-example-001');
    expect(screen.queryByText('hetzner-main')).not.toBeInTheDocument();
    expect(screen.getAllByText('cf-dns').length).toBeGreaterThan(0);
    expect(screen.queryByRole('button', { name: 'Reset' })).not.toBeInTheDocument();

    await user.clear(searchInput);
    expect(screen.getAllByText('hetzner-main').length).toBeGreaterThan(0);
  });

  it('keeps Test Connection enabled on built-in rows and offers Retry in Edit dialog when catalog fails transiently', async () => {
    const user = userEvent.setup();
    const catalogSpy = vi
      .spyOn(providersApi, 'catalog')
      .mockRejectedValueOnce(new Error('catalog timeout'))
      .mockResolvedValue({ items: SAMPLE_CATALOG });

    renderWithProviders(<ProvidersPage />, { initialEntries: ['/providers'] });
    const table = await screen.findByRole('table');
    const rows = within(table).getAllByRole('row');

    // Built-in providers stay testable despite transient catalog failure
    expect(within(rows[1]!).getByRole('button', { name: 'Test Connection' })).toBeEnabled();
    expect(within(rows[2]!).getByRole('button', { name: 'Test Connection' })).toBeEnabled();

    await user.click(within(rows[2]!).getByRole('button', { name: 'Edit' }));
    const editDialog = await screen.findByRole('dialog');
    expect(await within(editDialog).findByText('Failed to load provider schema')).toBeInTheDocument();
    expect(within(editDialog).queryByText('Provider schema unavailable')).not.toBeInTheDocument();

    await user.click(within(editDialog).getByRole('button', { name: 'Retry' }));
    await waitFor(() => expect(catalogSpy).toHaveBeenCalledTimes(2));
    const refreshedDialog = await screen.findByRole('dialog');
    expect(await within(refreshedDialog).findByLabelText(/Default Zone ID/i)).toHaveValue('zone-example-001');
  });
});
