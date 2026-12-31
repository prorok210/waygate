import { beforeEach, describe, expect, it, vi } from 'vitest';
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { AuthProvider } from '@/modules/auth';
import { nodesApi } from '@/modules/nodes';
import { providersApi } from '@/modules/providers';
import { SAMPLE_CATALOG, SAMPLE_PROVIDERS, makeNode } from '@/modules/providers/__tests__/fixtures';
import { DnsSettingsTab } from '@/modules/settings';
import { mockMatchMedia, renderWithProviders, selectRadixOption } from '@/test/testUtils';

describe('DnsSettingsTab (Settings -> DNS)', () => {
  beforeEach(() => {
    vi.restoreAllMocks();
    vi.spyOn(providersApi, 'catalog').mockResolvedValue({ items: SAMPLE_CATALOG });
    vi.spyOn(providersApi, 'list').mockResolvedValue({ items: SAMPLE_PROVIDERS });
    vi.spyOn(providersApi, 'listZones').mockResolvedValue({
      items: [
        { id: 'zone-example-001', name: 'example.com', status: 'active' },
        { id: 'zone-example-002', name: 'edge.example.com', status: 'active' },
      ],
    });
    vi.spyOn(nodesApi, 'list').mockResolvedValue({
      items: [makeNode({ id: 10, name: 'edge-eu-01', dns_provider_id: 1 })],
    });
  });

  it('renders DNS provider logos, clickable rows, bound-node count popover, and delete warning', async () => {
    const user = userEvent.setup({ delay: null });
    const removeSpy = vi.spyOn(providersApi, 'remove').mockResolvedValue({ ok: true });

    renderWithProviders(<DnsSettingsTab />, { initialEntries: ['/settings?tab=dns'] });

    expect(await screen.findByRole('heading', { name: 'DNS Providers' })).toBeInTheDocument();

    const table = await screen.findByRole('table');
    expect(within(table).getByText('Provider')).toBeInTheDocument();
    expect(within(table).getByText('Connection')).toBeInTheDocument();
    expect(within(table).getByText('Bound Nodes')).toBeInTheDocument();
    expect(within(table).getByText('Updated')).toBeInTheDocument();

    expect((await screen.findAllByTestId('provider-logo-cloudflare')).length).toBeGreaterThan(0);
    expect(screen.queryByText('api_token')).not.toBeInTheDocument();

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

    expect(within(table).getAllByRole('button', { name: 'Edit' }).length).toBeGreaterThan(0);
    await user.click(within(rows[1]!).getByText('cf-dns-primary'));
    expect(await screen.findByTestId('provider-detail-drawer')).toBeInTheDocument();
    await user.click(screen.getByTestId('provider-detail-edit-button'));
    const editDialog = await screen.findByRole('dialog');
    expect(within(editDialog).getByText(/Edit Provider · cf-dns-primary/i)).toBeInTheDocument();
    await user.click(within(editDialog).getByRole('button', { name: 'Cancel' }));
    await waitFor(() => expect(screen.queryByText(/Edit Provider ·/i)).not.toBeInTheDocument());

    const deleteBtns = screen.getAllByRole('button', { name: 'Delete' });
    await user.click(deleteBtns[0]!);

    const dialog = await screen.findByRole('alertdialog');
    expect(within(dialog).getByText(/unbind 1 node\(s\).*edge-eu-01/i)).toBeInTheDocument();

    await user.click(within(dialog).getByRole('button', { name: 'Delete Provider' }));
    await waitFor(() => expect(removeSpy).toHaveBeenCalledWith(1));

    const restoreMedia = mockMatchMedia(true);
    try {
      renderWithProviders(<DnsSettingsTab />, { initialEntries: ['/settings?tab=dns'] });
      const mobileCard = await screen.findByTestId('provider-mobile-card-1');
      expect(within(mobileCard).getByText('Nodes: 1')).toBeInTheDocument();
    } finally {
      restoreMedia();
    }
  });

  it('handles very large bound node lists in hover popover with filter and cap', async () => {
    const user = userEvent.setup({ delay: null });
    const manyNodes = Array.from({ length: 65 }, (_, idx) =>
      makeNode({
        id: 100 + idx,
        name: `edge-cluster-${String(idx + 1).padStart(3, '0')}`,
        dns_provider_id: 1,
      }),
    );
    vi.spyOn(nodesApi, 'list').mockResolvedValue({ items: manyNodes });

    renderWithProviders(<DnsSettingsTab />, { initialEntries: ['/settings?tab=dns'] });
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

  it('opens Cloudflare create dialog directly from Add Provider, loads zones, tests connection, and creates provider', async () => {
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

    renderWithProviders(<DnsSettingsTab />, { initialEntries: ['/settings?tab=dns'] });

    const addBtn = screen.getByRole('button', { name: /Add Provider/i });
    await waitFor(() => expect(addBtn).toBeEnabled());
    await user.click(addBtn);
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
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
  });

  it('auto-opens create dialog when ?action=new is present and closes cleanly on Cancel', async () => {
    const user = userEvent.setup({ delay: null });
    renderWithProviders(<DnsSettingsTab />, { initialEntries: ['/settings?tab=dns&action=new'] });

    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByText(/Configure Cloudflare DNS/i)).toBeInTheDocument();
    await user.click(within(dialog).getByRole('button', { name: 'Cancel' }));
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
  });

  it('does not open create dialog on ?action=new for a viewer', async () => {
    const catalogSpy = vi.spyOn(providersApi, 'catalog').mockResolvedValue({ items: SAMPLE_CATALOG });
    renderWithProviders(
      <AuthProvider
        skipInitialBoot
        initialAdmin={{ id: 7, username: 'readonly-viewer', role: 'viewer', totp_enabled: false }}
      >
        <DnsSettingsTab />
      </AuthProvider>,
      { initialEntries: ['/settings?tab=dns&action=new'] },
    );

    await screen.findByRole('table');
    await waitFor(() => expect(catalogSpy).toHaveBeenCalled());
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
  });

  it('shows Connected and Failed to connect statuses and disables test for unknown provider kinds', async () => {
    const user = userEvent.setup({ delay: null });
    vi.spyOn(providersApi, 'list').mockResolvedValue({
      items: [
        ...SAMPLE_PROVIDERS,
        {
          id: 9,
          name: 'unknown-dns-prov',
          kind: 'unknown-dns',
          category: 'dns',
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
        detail: 'Cloudflare zone accessible',
        account_hint: 'example.com',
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

    renderWithProviders(<DnsSettingsTab />, { initialEntries: ['/settings?tab=dns'] });
    const table = await screen.findByRole('table');

    const rows = within(table).getAllByRole('row');
    await user.click(within(rows[1]!).getByRole('button', { name: 'Test Connection' }));
    await waitFor(() => expect(testByIdSpy).toHaveBeenCalledWith(1));
    expect(await within(rows[1]!).findByText('Connected')).toBeInTheDocument();
    expect(within(rows[1]!).queryByText(/35 ms/i)).not.toBeInTheDocument();

    await user.click(within(rows[2]!).getByRole('button', { name: 'Test Connection' }));
    await waitFor(() => expect(testByIdSpy).toHaveBeenCalledWith(2));
    expect(await within(rows[2]!).findByText('Failed to connect')).toBeInTheDocument();
    expect(within(rows[2]!).getByText('Cloudflare token invalid')).toBeInTheDocument();

    expect(within(rows[3]!).getByRole('button', { name: 'Test Connection' })).toBeDisabled();

    await user.click(within(rows[2]!).getByText('cf-dns-secondary'));
    expect(await screen.findByTestId('provider-detail-drawer')).toBeInTheDocument();
    await user.click(screen.getByTestId('provider-detail-edit-button'));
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
    renderWithProviders(<DnsSettingsTab />, { initialEntries: ['/settings?tab=dns'] });

    await screen.findByRole('table');
    const searchInput = screen.getByRole('textbox', { name: 'Search providers' });
    await user.type(searchInput, 'zone-example-002');
    expect(screen.queryByText('cf-dns-primary')).not.toBeInTheDocument();
    expect(screen.getAllByText('cf-dns-secondary').length).toBeGreaterThan(0);

    await user.clear(searchInput);
    expect(screen.getAllByText('cf-dns-primary').length).toBeGreaterThan(0);
  });

  it('keeps Test Connection enabled on built-in rows and offers Retry in banner and Edit dialog when catalog fails transiently', async () => {
    const user = userEvent.setup({ delay: null });
    const catalogSpy = vi
      .spyOn(providersApi, 'catalog')
      .mockRejectedValueOnce(new Error('catalog timeout'))
      .mockResolvedValue({ items: SAMPLE_CATALOG });

    renderWithProviders(<DnsSettingsTab />, { initialEntries: ['/settings?tab=dns'] });
    const table = await screen.findByRole('table');
    const rows = within(table).getAllByRole('row');

    expect(await screen.findByText('catalog timeout')).toBeInTheDocument();
    expect(within(rows[1]!).getByRole('button', { name: 'Test Connection' })).toBeEnabled();
    expect(within(rows[2]!).getByRole('button', { name: 'Test Connection' })).toBeEnabled();

    await user.click(within(rows[2]!).getByText('cf-dns-secondary'));
    expect(await screen.findByTestId('provider-detail-drawer')).toBeInTheDocument();
    await user.click(screen.getByTestId('provider-detail-edit-button'));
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
          last_test_detail: 'Cloudflare zone accessible',
        },
        {
          ...SAMPLE_PROVIDERS[1]!,
          last_test_ok: false,
          last_test_at: '2026-12-08T12:01:00Z',
          last_test_detail: 'HTTP 401 unauthorized',
        },
      ],
    });

    renderWithProviders(<DnsSettingsTab />, { initialEntries: ['/settings?tab=dns'] });
    const table = await screen.findByRole('table');
    const rows = within(table).getAllByRole('row');
    expect(within(rows[1]!).getByText('Connected')).toBeInTheDocument();
    expect(within(rows[2]!).getByText('Failed to connect')).toBeInTheDocument();
    expect(within(rows[2]!).getByText('HTTP 401 unauthorized')).toBeInTheDocument();
  });
});
