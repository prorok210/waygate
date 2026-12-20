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

  it('renders breadcrumbs, logos, and clean cards showing only capabilities and Create button', async () => {
    const user = userEvent.setup({ delay: null });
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
    expect(within(hetznerCard).getByText('Allocate IP')).toBeInTheDocument();
    expect(within(hetznerCard).getByText('Server Discovery')).toBeInTheDocument();
    expect(within(hetznerCard).getByRole('button', { name: 'Create' })).toBeInTheDocument();
    expect(within(hetznerCard).queryByText('VM / IP')).not.toBeInTheDocument();
    expect(within(hetznerCard).queryByText(/Configured/i)).not.toBeInTheDocument();
    expect(within(hetznerCard).queryByRole('button', { name: /Update/i })).not.toBeInTheDocument();
    expect(within(hetznerCard).queryByRole('button', { name: /Create Another/i })).not.toBeInTheDocument();

    const sprintboxCard = screen.getByTestId('provider-catalog-card-sprintbox');
    expect(within(sprintboxCard).getByTestId('provider-logo-sprintbox')).toBeInTheDocument();
    expect(within(sprintboxCard).getByText('Server Discovery')).toBeInTheDocument();
    expect(within(sprintboxCard).getByText('Reboot VM')).toBeInTheDocument();
    expect(within(sprintboxCard).getByText('Manual IP Input')).toBeInTheDocument();
    expect(within(sprintboxCard).queryByText('Allocate IP')).not.toBeInTheDocument();
    expect(within(sprintboxCard).getByRole('button', { name: 'Create' })).toBeInTheDocument();
    expect(within(sprintboxCard).queryByText('VM / IP')).not.toBeInTheDocument();

    const webdockCard = screen.getByTestId('provider-catalog-card-webdock');
    expect(within(webdockCard).getByTestId('provider-logo-webdock')).toBeInTheDocument();
    expect(within(webdockCard).getByText('Webdock')).toBeInTheDocument();
    expect(within(webdockCard).getByText('Server Discovery')).toBeInTheDocument();
    expect(within(webdockCard).getByText('Reboot VM')).toBeInTheDocument();
    expect(within(webdockCard).getByText('Manual IP Input')).toBeInTheDocument();
    expect(within(webdockCard).queryByText('Allocate IP')).not.toBeInTheDocument();
    expect(within(webdockCard).getByRole('button', { name: 'Create' })).toBeInTheDocument();

    const cfCard = screen.getByTestId('provider-catalog-card-cloudflare');
    expect(within(cfCard).getByTestId('provider-logo-cloudflare')).toBeInTheDocument();
    expect(within(cfCard).getByText('Manage DNS')).toBeInTheDocument();
    expect(within(cfCard).queryByText('DNS')).not.toBeInTheDocument();
    expect(within(cfCard).queryByText(/zone_id=/i)).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /VM \/ IP/i })).not.toBeInTheDocument();

    // Capability badge opens help popover on interaction
    await user.click(within(hetznerCard).getByTestId('capability-badge-allocate_ip'));
    expect(await screen.findByTestId('capability-help-allocate_ip')).toHaveTextContent(
      /allocates new public IPv4\/IPv6/i,
    );
    await user.keyboard('{Escape}');

    // Search by capability
    const searchInput = screen.getByRole('textbox', { name: 'Search provider catalog' });
    await user.type(searchInput, 'Server Discovery');
    expect(screen.getByTestId('provider-catalog-card-hetzner')).toBeInTheDocument();
    expect(screen.getByTestId('provider-catalog-card-sprintbox')).toBeInTheDocument();
    expect(screen.getByTestId('provider-catalog-card-webdock')).toBeInTheDocument();
    expect(screen.queryByTestId('provider-catalog-card-cloudflare')).not.toBeInTheDocument();

    // Search with zero matches shows filtered empty state with Show All
    await user.clear(searchInput);
    await user.type(searchInput, 'no-such-provider');
    expect(screen.getByText('No matching providers')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Show All' }));
    expect(screen.getByTestId('provider-catalog-card-sprintbox')).toBeInTheDocument();
  });

  it('creates Sprintbox provider with AUTH-LOGIN and AUTH-KEY (optional auto-sequence name), shows cp.sprintbox.ru hint, and navigates back to /providers', async () => {
    const user = userEvent.setup({ delay: null });
    const testConfigSpy = vi.spyOn(providersApi, 'testConfig').mockResolvedValue({
      ok: true,
      latency_ms: 41,
      detail: 'Sprintbox API reachable',
      account_hint: '2 servers',
    });
    const createSpy = vi.spyOn(providersApi, 'create').mockResolvedValue({
      id: 3,
      name: 'sprintbox-1',
      kind: 'sprintbox',
      category: 'vm',
      configured_keys: ['auth_key', 'auth_login'],
      public_config: { auth_login: 'a123456' },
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

    const sbCard = await screen.findByTestId('provider-catalog-card-sprintbox');
    await user.click(within(sbCard).getByRole('button', { name: 'Create' }));

    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByText('Configure Sprintbox')).toBeInTheDocument();
    expect(within(dialog).getByText('Optional')).toBeInTheDocument();
    expect(within(dialog).getByTestId('sprintbox-credentials-note')).toHaveTextContent(/cp\.sprintbox\.ru/i);

    const loginInput = within(dialog).getByLabelText(/Account Login \(AUTH-LOGIN\)/i);
    const keyInput = within(dialog).getByLabelText(/API Key \(AUTH-KEY\)/i);
    expect(keyInput).toHaveAttribute('autocomplete', 'new-password');

    await user.click(within(dialog).getByRole('button', { name: /Advanced options \(1\)/i }));
    expect(within(dialog).getByLabelText(/API Base URL/i)).toBeInTheDocument();
    expect(within(dialog).queryByLabelText(/Auth Scheme/i)).not.toBeInTheDocument();
    expect(within(dialog).queryByLabelText(/List IPs Path/i)).not.toBeInTheDocument();

    await user.type(loginInput, 'a123456');
    await user.type(keyInput, 'example-sb-key');

    await user.click(within(dialog).getByRole('button', { name: 'Test Connection' }));
    await waitFor(() =>
      expect(testConfigSpy).toHaveBeenCalledWith({
        kind: 'sprintbox',
        config: { auth_login: 'a123456', auth_key: 'example-sb-key' },
      }),
    );
    const testResult = await within(dialog).findByTestId('provider-test-result');
    expect(testResult).toHaveTextContent('Sprintbox API reachable');
    expect(testResult).not.toHaveTextContent('2 servers');
    expect(testResult).not.toHaveTextContent('41 ms');

    // Submit with blank name -> omits name so backend generates sprintbox-1
    await user.click(within(dialog).getByRole('button', { name: 'Create Provider' }));
    await waitFor(() =>
      expect(createSpy).toHaveBeenCalledWith({
        kind: 'sprintbox',
        config: { auth_login: 'a123456', auth_key: 'example-sb-key' },
      }),
    );

    expect(await screen.findByTestId('providers-list-route')).toBeInTheDocument();
  });

  it('creates Webdock provider with API Token, shows app.webdock.io hint, tests connection, and navigates back to /providers', async () => {
    const user = userEvent.setup({ delay: null });
    const testConfigSpy = vi.spyOn(providersApi, 'testConfig').mockResolvedValue({
      ok: true,
      latency_ms: 35,
      detail: 'Webdock API reachable',
      account_hint: '2 servers',
    });
    const createSpy = vi.spyOn(providersApi, 'create').mockResolvedValue({
      id: 5,
      name: 'webdock-1',
      kind: 'webdock',
      category: 'vm',
      configured_keys: ['api_token'],
      public_config: {},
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

    const wdCard = await screen.findByTestId('provider-catalog-card-webdock');
    await user.click(within(wdCard).getByRole('button', { name: 'Create' }));

    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByText('Configure Webdock')).toBeInTheDocument();
    expect(within(dialog).getByTestId('webdock-credentials-note')).toHaveTextContent(/app\.webdock\.io/i);

    const tokenInput = within(dialog).getByLabelText(/API Token/i);
    expect(tokenInput).toHaveAttribute('autocomplete', 'new-password');

    await user.click(within(dialog).getByRole('button', { name: /Advanced options \(1\)/i }));
    expect(within(dialog).getByLabelText(/API Base URL/i)).toHaveAttribute(
      'placeholder',
      'https://api.webdock.io/v1',
    );

    await user.type(tokenInput, 'example-wd-token');

    await user.click(within(dialog).getByRole('button', { name: 'Test Connection' }));
    await waitFor(() =>
      expect(testConfigSpy).toHaveBeenCalledWith({
        kind: 'webdock',
        config: { api_token: 'example-wd-token' },
      }),
    );
    expect(await within(dialog).findByTestId('provider-test-result')).toHaveTextContent(
      'Webdock API reachable',
    );

    await user.click(within(dialog).getByRole('button', { name: 'Create Provider' }));
    await waitFor(() =>
      expect(createSpy).toHaveBeenCalledWith({
        kind: 'webdock',
        config: { api_token: 'example-wd-token' },
      }),
    );

    expect(await screen.findByTestId('providers-list-route')).toBeInTheDocument();
  });

  it('shows Cloudflare token scopes note and loads selectable zones only after token is entered (no manual zone input)', async () => {
    const user = userEvent.setup({ delay: null });
    const listZonesSpy = vi.spyOn(providersApi, 'listZones').mockResolvedValue({
      items: [
        { id: 'zone-example-001', name: 'example.com', status: 'active' },
        { id: 'zone-example-002', name: 'edge.example.com', status: 'active' },
      ],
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

    renderWithProviders(<AddProviderPage />, { initialEntries: ['/providers/new'] });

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

    await user.type(within(dialog).getByLabelText(/API Token/i), 'cf-create-tok');
    expect(loadZonesBtn).toBeEnabled();
    await user.click(loadZonesBtn);

    await waitFor(() =>
      expect(listZonesSpy).toHaveBeenCalledWith({
        kind: 'cloudflare',
        config: { api_token: 'cf-create-tok' },
      }),
    );

    await selectRadixOption(user, within(dialog).getByLabelText(/Default Zone/i), /edge\.example\.com/);
    await user.click(within(dialog).getByRole('button', { name: 'Create Provider' }));

    await waitFor(() =>
      expect(createSpy).toHaveBeenCalledWith({
        kind: 'cloudflare',
        config: { api_token: 'cf-create-tok', zone_id: 'zone-example-002' },
      }),
    );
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
