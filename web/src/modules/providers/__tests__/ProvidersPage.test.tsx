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
    vi.spyOn(providersApi, 'listZones').mockResolvedValue({
      items: [{ id: 'zone-example-001', name: 'example.com', status: 'active' }],
    });
    vi.spyOn(nodesApi, 'list').mockResolvedValue({
      items: [makeNode({ id: 10, name: 'edge-eu-01', ip_provider_id: 1 })],
    });
  });

  it('omits Category/Source and Configured Keys columns, renders logos, clickable rows, bound-node count popover, and delete warning', async () => {
    const user = userEvent.setup({ delay: null });
    const removeSpy = vi.spyOn(providersApi, 'remove').mockResolvedValue({ ok: true });

    renderWithProviders(<ProvidersPage />, { initialEntries: ['/providers'] });

    expect(await screen.findByRole('heading', { name: 'Cloud & DNS Providers' })).toBeInTheDocument();
    expect(screen.queryByRole('navigation', { name: 'Infrastructure views' })).not.toBeInTheDocument();
    expect(screen.queryByRole('navigation', { name: 'Breadcrumb' })).not.toBeInTheDocument();

    const table = await screen.findByRole('table');
    expect(within(table).queryByText('Category / Source')).not.toBeInTheDocument();
    expect(within(table).queryByText('Configured Keys')).not.toBeInTheDocument();
    expect(within(table).getByText('Provider')).toBeInTheDocument();
    expect(within(table).getByText('Connection')).toBeInTheDocument();
    expect(within(table).getByText('Bound Nodes')).toBeInTheDocument();
    expect(within(table).getByText('Updated')).toBeInTheDocument();

    expect((await screen.findAllByTestId('provider-logo-hetzner')).length).toBeGreaterThan(0);
    expect(screen.getAllByTestId('provider-logo-cloudflare').length).toBeGreaterThan(0);
    expect(screen.queryByText('api_token')).not.toBeInTheDocument();
    expect(screen.getByTestId('provider-mobile-card-1')).toBeInTheDocument();

    // Bound nodes shows numeric count and opens popover on interaction without opening Edit dialog;
    // zero-node rows render inside a non-interactive muted Pill with matching geometry
    const rows = within(table).getAllByRole('row');
    const boundTrigger = within(rows[1]!).getByTestId('provider-bound-nodes-trigger');
    expect(boundTrigger).toHaveTextContent('1');
    const boundPill = boundTrigger.querySelector('.waygate-pill');
    expect(boundPill).not.toBeNull();

    const zeroPill = within(rows[2]!).getByTestId('provider-bound-nodes-zero');
    expect(zeroPill).toHaveTextContent('0');
    expect(zeroPill).toHaveClass('waygate-pill', 'h-5', 'px-2.5', 'mono', 'text-fg-muted');
    expect(within(rows[2]!).queryByTestId('provider-bound-nodes-trigger')).not.toBeInTheDocument();

    await user.click(boundTrigger);
    const popover = await screen.findByTestId('provider-bound-nodes-popover');
    expect(within(popover).getByText('edge-eu-01')).toBeInTheDocument();
    expect(screen.queryByText(/Edit Provider ·/i)).not.toBeInTheDocument();
    await user.keyboard('{Escape}');

    // Clicking the table row itself opens EditProviderDrawer (no separate Edit button)
    expect(within(table).queryByRole('button', { name: 'Edit' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /VM \/ IP/i })).not.toBeInTheDocument();
    await user.click(within(rows[1]!).getByText('hetzner-main'));
    const editDialog = await screen.findByRole('dialog');
    expect(within(editDialog).getByText(/Edit Provider · hetzner-main/i)).toBeInTheDocument();
    expect(within(editDialog).queryByText(/Locked kind/i)).not.toBeInTheDocument();
    expect(within(editDialog).queryByText('Built-in')).not.toBeInTheDocument();
    await user.click(within(editDialog).getByRole('button', { name: 'Cancel' }));
    await waitFor(() => expect(screen.queryByText(/Edit Provider ·/i)).not.toBeInTheDocument());

    // Open Delete confirmation for hetzner-main (1 bound node)
    const deleteBtns = screen.getAllByRole('button', { name: 'Delete' });
    await user.click(deleteBtns[0]!);

    const dialog = await screen.findByRole('alertdialog');
    expect(within(dialog).getByText(/unbind 1 node\(s\).*edge-eu-01/i)).toBeInTheDocument();

    await user.click(within(dialog).getByRole('button', { name: 'Delete Provider' }));
    await waitFor(() => expect(removeSpy).toHaveBeenCalledWith(1));
  });

  it('handles very large bound node lists in hover popover with filter and cap', async () => {
    const user = userEvent.setup({ delay: null });
    const manyNodes = Array.from({ length: 65 }, (_, idx) =>
      makeNode({
        id: 100 + idx,
        name: `edge-cluster-${String(idx + 1).padStart(3, '0')}`,
        ip_provider_id: 1,
      }),
    );
    vi.spyOn(nodesApi, 'list').mockResolvedValue({ items: manyNodes });

    renderWithProviders(<ProvidersPage />, { initialEntries: ['/providers'] });
    const table = await screen.findByRole('table');
    const rows = within(table).getAllByRole('row');

    const trigger = within(rows[1]!).getByTestId('provider-bound-nodes-trigger');
    expect(trigger).toHaveTextContent('65');
    await user.click(trigger);

    const popover = await screen.findByTestId('provider-bound-nodes-popover');
    expect(within(popover).getAllByTestId('provider-bound-nodes-item')).toHaveLength(50);
    expect(within(popover).getByText('Showing 50 of 65 nodes')).toBeInTheDocument();

    const filterInput = within(popover).getByPlaceholderText('Filter bound nodes…');
    await user.type(filterInput, '064');
    expect(within(popover).getAllByTestId('provider-bound-nodes-item')).toHaveLength(1);
    expect(within(popover).getByText('edge-cluster-064')).toBeInTheDocument();
  });

  it('navigates to /providers/new when clicking Add Provider', async () => {
    const user = userEvent.setup({ delay: null });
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

  it('shows Connected and Failed to connect statuses and disables test for legacy manual rows', async () => {
    const user = userEvent.setup({ delay: null });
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
    expect(within(rows[1]!).queryByText(/35 ms/i)).not.toBeInTheDocument();
    expect(within(rows[1]!).queryByText(/3 servers/i)).not.toBeInTheDocument();

    await user.click(within(rows[2]!).getByRole('button', { name: 'Test Connection' }));
    await waitFor(() => expect(testByIdSpy).toHaveBeenCalledWith(2));
    expect(await within(rows[2]!).findByText('Failed to connect')).toBeInTheDocument();
    expect(within(rows[2]!).getByText('Cloudflare token invalid')).toBeInTheDocument();

    expect(within(rows[3]!).getByRole('button', { name: 'Test Connection' })).toBeDisabled();

    await user.click(within(rows[2]!).getByText('cf-dns'));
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
    const user = userEvent.setup({ delay: null });
    renderWithProviders(<ProvidersPage />, { initialEntries: ['/providers'] });

    await screen.findByRole('table');
    const searchInput = screen.getByRole('textbox', { name: 'Search providers' });
    await user.type(searchInput, 'zone-example-001');
    expect(screen.queryByText('hetzner-main')).not.toBeInTheDocument();
    expect(screen.getAllByText('cf-dns').length).toBeGreaterThan(0);

    await user.clear(searchInput);
    expect(screen.getAllByText('hetzner-main').length).toBeGreaterThan(0);
  });

  it('keeps Test Connection enabled on built-in rows and offers Retry in Edit dialog when catalog fails transiently', async () => {
    const user = userEvent.setup({ delay: null });
    const catalogSpy = vi
      .spyOn(providersApi, 'catalog')
      .mockRejectedValueOnce(new Error('catalog timeout'))
      .mockResolvedValue({ items: SAMPLE_CATALOG });

    renderWithProviders(<ProvidersPage />, { initialEntries: ['/providers'] });
    const table = await screen.findByRole('table');
    const rows = within(table).getAllByRole('row');

    expect(within(rows[1]!).getByRole('button', { name: 'Test Connection' })).toBeEnabled();
    expect(within(rows[2]!).getByRole('button', { name: 'Test Connection' })).toBeEnabled();

    await user.click(within(rows[2]!).getByText('cf-dns'));
    const editDialog = await screen.findByRole('dialog');
    expect(await within(editDialog).findByText('Failed to load provider schema')).toBeInTheDocument();
    expect(within(editDialog).queryByText('Provider schema unavailable')).not.toBeInTheDocument();

    await user.click(within(editDialog).getByRole('button', { name: 'Retry' }));
    await waitFor(() => expect(catalogSpy).toHaveBeenCalledTimes(2));
    const refreshedDialog = await screen.findByRole('dialog');
    expect(await within(refreshedDialog).findByLabelText(/Default Zone/i)).toBeInTheDocument();
  });

  it('hydrates persisted Connected and Failed to connect statuses from provider DTO on initial load', async () => {
    vi.spyOn(providersApi, 'list').mockResolvedValue({
      items: [
        {
          ...SAMPLE_PROVIDERS[0]!,
          last_test_ok: true,
          last_test_at: '2026-12-08T12:00:00Z',
          last_test_detail: 'Hetzner Cloud API reachable',
        },
        {
          ...SAMPLE_PROVIDERS[1]!,
          last_test_ok: false,
          last_test_at: '2026-12-08T12:01:00Z',
          last_test_detail: 'HTTP 401 unauthorized',
        },
      ],
    });

    renderWithProviders(<ProvidersPage />, { initialEntries: ['/providers'] });
    const table = await screen.findByRole('table');
    const rows = within(table).getAllByRole('row');
    expect(within(rows[1]!).getByText('Connected')).toBeInTheDocument();
    expect(within(rows[2]!).getByText('Failed to connect')).toBeInTheDocument();
    expect(within(rows[2]!).getByText('HTTP 401 unauthorized')).toBeInTheDocument();
  });
});
