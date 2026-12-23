import { Link } from '@tanstack/react-router';
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { Schemas } from '@/api/types';
import { MOCK_NODES } from '@/app/mocks/fixtures';
import { chainsApi } from '@/modules/chains';
import { mirrorsApi } from '@/modules/mirrors';
import { nodesApi } from '@/modules/nodes';
import { providersApi } from '@/modules/providers';
import { settingsApi } from '@/modules/settings';
import { usersApi } from '@/modules/users';
import { SubscriptionsPage } from '@/pages/SubscriptionsPage';
import { renderWithRoutes } from '@/test/testUtils';
import { subscriptionsApi } from '../api/subscriptions.queries';

const sampleUsers: Schemas['UserDTO'][] = [
  {
    id: 1,
    username: 'alice.ops',
    display_name: 'Alice Vance',
    telegram_id: '@alice',
    status: 'active',
    note: '',
    subscriptions_count: 1,
    active_subscriptions_count: 1,
    total_traffic_used_bytes: 20 * 1024 ** 3,
    total_traffic_limit_bytes: 100 * 1024 ** 3,
    created_at: '2026-10-01T00:00:00Z',
    updated_at: '2026-10-01T00:00:00Z',
  },
];

const sampleSubs: Schemas['SubscriptionDTO'][] = [
  {
    id: 10,
    user_id: 1,
    username: 'alice.ops',
    user_display_name: 'Alice Vance',
    user_status: 'active',
    name: 'laptop-main',
    status: 'active',
    sub_token: 'tok_example_10',
    sub_url: 'https://sub.example.com/sub/tok_example_10',
    vless_uuid: '550e8400-e29b-41d4-a716-446655440000',
    xray_email: 'alice.ops/laptop-main',
    traffic_limit_bytes: 100 * 1024 ** 3,
    traffic_used_bytes: 20 * 1024 ** 3,
    traffic_reset_strategy: 'month',
    last_reset_at: null,
    expire_at: '2027-01-15T00:00:00Z',
    chain_ids: [],
    chains: [],
    note: '',
    created_at: '2026-10-01T00:00:00Z',
    updated_at: '2026-10-01T00:00:00Z',
  },
];

function renderPage(initialEntry = '/subscriptions') {
  return renderWithRoutes([{ path: '/subscriptions', element: <SubscriptionsPage /> }], {
    route: initialEntry,
  });
}

describe('SubscriptionsPage', () => {
  beforeEach(() => {
    vi.spyOn(usersApi, 'list').mockResolvedValue({ items: sampleUsers, total: sampleUsers.length });
    vi.spyOn(chainsApi, 'list').mockResolvedValue({ items: [] });
    vi.spyOn(nodesApi, 'list').mockResolvedValue({ items: [] });
    vi.spyOn(mirrorsApi, 'list').mockResolvedValue({ items: [] });
    vi.spyOn(providersApi, 'list').mockResolvedValue({ items: [] });
    vi.spyOn(providersApi, 'catalog').mockResolvedValue({ items: [] });
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('syncs URL filter params and opens Delivery Drawer from ?sub= param', async () => {
    const listSpy = vi
      .spyOn(subscriptionsApi, 'list')
      .mockResolvedValue({ items: sampleSubs, total: sampleSubs.length });
    vi.spyOn(subscriptionsApi, 'get').mockResolvedValue(sampleSubs[0]!);
    vi.spyOn(subscriptionsApi, 'links').mockResolvedValue({
      sub_url: 'https://sub.example.com/sub/tok_example_10',
      qr_svg: '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 4 4"><rect width="4" height="4"/></svg>',
      formats: {
        vless: 'vless://example',
        singbox: 'https://sub.example.com/sub/tok_example_10?format=singbox',
        clash: 'https://sub.example.com/sub/tok_example_10?format=clash',
        html: 'https://sub.example.com/sub/tok_example_10?format=html',
        json: 'https://sub.example.com/sub/tok_example_10?format=json',
      },
    });

    renderPage('/subscriptions?user_id=1&status=active&sub=10');

    await waitFor(() => {
      expect(listSpy).toHaveBeenCalledWith(
        { user_id: 1, status: 'active', limit: 25, offset: 0 },
        expect.anything(),
      );
    });

    expect(await screen.findByText('Delivery & QR · laptop-main')).toBeInTheDocument();
  });

  it('renders Unlimited pill without empty progressbar, always-visible inline filters with no Filters toggle, and conditional Reset', async () => {
    const user = userEvent.setup({ delay: null });
    const unlimitedSub: Schemas['SubscriptionDTO'] = {
      ...sampleSubs[0]!,
      id: 12,
      name: 'phone-unlimited',
      traffic_limit_bytes: 0,
      traffic_used_bytes: 5 * 1024 ** 3,
    };
    vi.spyOn(subscriptionsApi, 'list').mockResolvedValue({ items: [unlimitedSub], total: 1 });

    renderPage('/subscriptions');

    const table = await screen.findByRole('table');
    expect(
      screen.queryByRole('navigation', { name: 'Users and subscriptions views' }),
    ).not.toBeInTheDocument();
    expect(screen.queryByRole('navigation', { name: 'Breadcrumb' })).not.toBeInTheDocument();
    expect(within(table).getByTestId('unlimited-quota-pill')).toHaveTextContent('Unlimited');
    expect(within(table).queryByRole('progressbar')).not.toBeInTheDocument();

    expect(screen.queryByRole('button', { name: /^Filters/i })).not.toBeInTheDocument();
    expect(screen.getByRole('textbox', { name: 'Search subscriptions' })).toBeInTheDocument();
    expect(screen.getByRole('combobox', { name: 'Filter by user' })).toBeInTheDocument();
    expect(document.querySelector('select')).toBeNull();
    expect(screen.queryByRole('button', { name: 'Reset' })).not.toBeInTheDocument();

    await user.type(screen.getByRole('textbox', { name: 'Search subscriptions' }), 'phone');
    expect(screen.queryByRole('button', { name: 'Reset' })).not.toBeInTheDocument();

    await user.clear(screen.getByRole('textbox', { name: 'Search subscriptions' }));
    expect(screen.getByRole('textbox', { name: 'Search subscriptions' })).toHaveValue('');
  });

  it('renders Online IPs multi-chip list for 0, 1, and multiple simultaneous IPs with +N overflow badge', async () => {
    const subsWithIps: Schemas['SubscriptionDTO'][] = [
      { ...sampleSubs[0]!, id: 101, name: 'sub-offline', connected_ip: null },
      { ...sampleSubs[0]!, id: 102, name: 'sub-single', connected_ip: '192.0.2.84' },
      {
        ...sampleSubs[0]!,
        id: 103,
        name: 'sub-multi',
        connected_ip: '192.0.2.10, 198.51.100.20, 203.0.113.30, 2001:db8::40',
      },
    ];
    vi.spyOn(subscriptionsApi, 'list').mockResolvedValue({ items: subsWithIps, total: subsWithIps.length });

    renderPage('/subscriptions');

    const table = await screen.findByRole('table');
    expect(within(table).getByRole('columnheader', { name: 'Online IPs' })).toBeInTheDocument();

    const offlineRow = within(table).getByText('sub-offline').closest('tr')!;
    expect(within(offlineRow).getByText('Offline')).toBeInTheDocument();

    const singleRow = within(table).getByText('sub-single').closest('tr')!;
    expect(within(singleRow).getAllByTestId('online-ip-chip')).toHaveLength(1);
    expect(within(singleRow).getByText('192.0.2.84')).toBeInTheDocument();

    const multiRow = within(table).getByText('sub-multi').closest('tr')!;
    const chips = within(multiRow).getAllByTestId('online-ip-chip');
    expect(chips).toHaveLength(3);
    expect(chips.map((c) => c.textContent)).toEqual(['192.0.2.10', '198.51.100.20', '203.0.113.30']);
    const overflow = within(multiRow).getByTestId('online-ips-overflow');
    expect(overflow).toHaveTextContent('+1');
    expect(overflow).not.toHaveAttribute('title');

    const user = userEvent.setup({ delay: null });
    await user.hover(within(multiRow).getByTestId('online-ips-trigger'));
    const popover = await screen.findByTestId('online-ips-popover');
    expect(within(popover).getByText('2001:db8::40')).toBeInTheDocument();
  });

  it('resets traffic and confirms deletion via ConfirmDialog', async () => {
    const user = userEvent.setup({ delay: null });
    vi.spyOn(subscriptionsApi, 'list').mockResolvedValue({ items: sampleSubs, total: sampleSubs.length });
    const patchSpy = vi
      .spyOn(subscriptionsApi, 'patch')
      .mockResolvedValue({ ...sampleSubs[0]!, traffic_used_bytes: 0 });
    const removeSpy = vi.spyOn(subscriptionsApi, 'remove').mockResolvedValue({ ok: true });

    renderPage('/subscriptions');

    const table = await screen.findByRole('table');
    const row = within(table).getByText('laptop-main').closest('tr')!;

    await user.click(within(row).getByRole('button', { name: 'More actions for laptop-main' }));
    await user.click(await screen.findByRole('menuitem', { name: 'Reset Traffic' }));
    await waitFor(() => {
      expect(patchSpy).toHaveBeenCalledWith(10, { reset_traffic: true });
    });

    await user.click(within(row).getByRole('button', { name: 'More actions for laptop-main' }));
    await user.click(await screen.findByRole('menuitem', { name: 'Delete' }));
    expect(screen.getByRole('alertdialog')).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Delete Subscription' }));
    await waitFor(() => {
      expect(removeSpy).toHaveBeenCalledWith(10);
    });
  });

  it('syncs search input when ?search= changes externally while preserving local typing with spaces', async () => {
    const user = userEvent.setup({ delay: null });
    const multiSubs: Schemas['SubscriptionDTO'][] = [
      ...sampleSubs,
      {
        ...sampleSubs[0]!,
        id: 11,
        name: 'mobile-edge',
        xray_email: 'alice.ops/mobile-edge',
      },
    ];
    const listSpy = vi.spyOn(subscriptionsApi, 'list').mockImplementation(async (params) => {
      const q = (params?.q ?? '').trim().toLowerCase();
      const filtered = q
        ? multiSubs.filter((s) => s.name.toLowerCase().includes(q) || s.xray_email.toLowerCase().includes(q))
        : multiSubs;
      const offset = params?.offset ?? 0;
      const limit = params?.limit ?? filtered.length;
      return { items: filtered.slice(offset, offset + limit), total: filtered.length };
    });

    renderWithRoutes([{ path: '/subscriptions', element: <SubscriptionsPage /> }], {
      route: '/subscriptions',
      extra: (
        <>
          <Link to="/subscriptions" search={{ search: 'mobile' }}>
            External Search Mobile
          </Link>
          <Link to="/subscriptions">External Clear Search</Link>
        </>
      ),
    });

    const searchInput = await screen.findByLabelText('Search subscriptions');
    const table = await screen.findByRole('table');
    expect(within(table).getByText('laptop-main')).toBeInTheDocument();
    expect(within(table).getByText('mobile-edge')).toBeInTheDocument();

    await user.type(searchInput, 'laptop ');
    expect(searchInput).toHaveValue('laptop ');
    await waitFor(() => {
      expect(listSpy).toHaveBeenLastCalledWith({ q: 'laptop', limit: 25, offset: 0 }, expect.anything());
      expect(within(table).getByText('laptop-main')).toBeInTheDocument();
      expect(within(table).queryByText('mobile-edge')).not.toBeInTheDocument();
    });

    await user.click(screen.getByRole('link', { name: 'External Search Mobile' }));
    await waitFor(() => {
      expect(searchInput).toHaveValue('mobile');
      expect(within(table).getByText('mobile-edge')).toBeInTheDocument();
      expect(within(table).queryByText('laptop-main')).not.toBeInTheDocument();
    });

    await user.click(screen.getByRole('link', { name: 'External Clear Search' }));
    await waitFor(() => {
      expect(searchInput).toHaveValue('');
      expect(within(table).getByText('laptop-main')).toBeInTheDocument();
      expect(within(table).getByText('mobile-edge')).toBeInTheDocument();
    });
  });

  it('paginates subscriptions via SQL limit/offset and resets offset on filter change', async () => {
    const user = userEvent.setup({ delay: null });
    const manySubs: Schemas['SubscriptionDTO'][] = Array.from({ length: 30 }, (_, idx) => ({
      ...sampleSubs[0]!,
      id: idx + 1,
      name: `device-${String(idx + 1).padStart(2, '0')}`,
      xray_email: `alice.ops/device-${String(idx + 1).padStart(2, '0')}`,
    }));
    const listSpy = vi.spyOn(subscriptionsApi, 'list').mockImplementation(async (params) => {
      const q = (params?.q ?? '').trim().toLowerCase();
      const filtered = q ? manySubs.filter((s) => s.name.includes(q)) : manySubs;
      const offset = params?.offset ?? 0;
      const limit = params?.limit ?? filtered.length;
      return { items: filtered.slice(offset, offset + limit), total: filtered.length };
    });

    renderPage('/subscriptions');

    const table = await screen.findByRole('table');
    expect(within(table).getByText('device-01')).toBeInTheDocument();
    expect(within(table).queryByText('device-26')).not.toBeInTheDocument();
    expect(screen.getByText('Showing 1–25 of 30')).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Next' }));
    await waitFor(() => {
      expect(within(table).getByText('device-26')).toBeInTheDocument();
      expect(screen.getByText('Showing 26–30 of 30')).toBeInTheDocument();
    });
    expect(listSpy).toHaveBeenLastCalledWith({ limit: 25, offset: 25 }, expect.anything());

    await user.click(screen.getByRole('button', { name: 'Active' }));
    await waitFor(() => {
      expect(listSpy).toHaveBeenLastCalledWith({ status: 'active', limit: 25, offset: 0 }, expect.anything());
    });
  });

  it('renders SubscriptionChainsBadge with 0-chain pill, direct chain links, and +more overflow popover', async () => {
    const user = userEvent.setup({ delay: null });
    const subsWithChains: Schemas['SubscriptionDTO'][] = [
      { ...sampleSubs[0]!, id: 201, name: 'sub-unbound', chain_ids: [], chains: [] },
      {
        ...sampleSubs[0]!,
        id: 202,
        name: 'sub-bound',
        chain_ids: [4, 9, 15],
        chains: [
          {
            chain_id: 4,
            chain_name: 'eu-direct-01',
            chain_label: 'EU',
            client_uuid: '12345678-aaaa-4bbb-8ccc-dddddddddddd',
          },
          {
            chain_id: 9,
            chain_name: 'us-relay-02',
            chain_label: 'US',
            client_uuid: '87654321-bbbb-4ccc-8ddd-eeeeeeeeeeee',
          },
          {
            chain_id: 15,
            chain_name: 'sg-backup-03',
            chain_label: 'SG',
            client_uuid: '11223344-cccc-4ddd-8eee-ffffffffffff',
          },
        ],
      },
    ];
    vi.spyOn(subscriptionsApi, 'list').mockResolvedValue({
      items: subsWithChains,
      total: subsWithChains.length,
    });

    renderPage('/subscriptions');

    const table = await screen.findByRole('table');
    const unboundRow = within(table).getByText('sub-unbound').closest('tr')!;
    expect(within(unboundRow).getByTestId('subscription-chains-empty')).toHaveTextContent('0 chains');

    const boundRow = within(table).getByText('sub-bound').closest('tr')!;
    expect(within(boundRow).getByRole('link', { name: 'eu-direct-01' })).toHaveAttribute('href', '/chains/4');
    expect(within(boundRow).getByRole('link', { name: 'us-relay-02' })).toHaveAttribute('href', '/chains/9');
    expect(within(boundRow).queryByText(/12345678/i)).not.toBeInTheDocument();

    const trigger = within(boundRow).getByTestId('subscription-chains-trigger');
    expect(trigger).toHaveTextContent('+1 more');
    await user.hover(trigger);

    const popover = await screen.findByTestId('subscription-chains-popover');
    expect(within(popover).getByText('More Chains')).toBeInTheDocument();
    expect(within(popover).getByRole('link', { name: 'sg-backup-03' })).toHaveAttribute('href', '/chains/15');
    expect(popover.textContent).not.toContain('11223344');
  });

  it('opens Delivery Drawer on row click while preserving username link and row action buttons', async () => {
    const user = userEvent.setup({ delay: null });
    vi.spyOn(subscriptionsApi, 'list').mockResolvedValue({ items: sampleSubs, total: sampleSubs.length });
    vi.spyOn(subscriptionsApi, 'get').mockResolvedValue(sampleSubs[0]!);
    vi.spyOn(subscriptionsApi, 'links').mockResolvedValue({
      sub_url: 'https://sub.example.com/sub/tok_example_10',
      qr_svg: '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 4 4"><rect width="4" height="4"/></svg>',
      formats: {
        vless: 'vless://example',
        singbox: 'https://sub.example.com/sub/tok_example_10?format=singbox',
        clash: 'https://sub.example.com/sub/tok_example_10?format=clash',
        html: 'https://sub.example.com/sub/tok_example_10?format=html',
        json: 'https://sub.example.com/sub/tok_example_10?format=json',
      },
    });
    const patchSpy = vi
      .spyOn(subscriptionsApi, 'patch')
      .mockResolvedValue({ ...sampleSubs[0]!, traffic_used_bytes: 0 });

    renderWithRoutes(
      [
        { path: '/subscriptions', element: <SubscriptionsPage /> },
        { path: '/users/$id', element: <div>User Detail Target</div> },
      ],
      { route: '/subscriptions' },
    );

    const table = await screen.findByRole('table');
    const row = within(table).getByText('laptop-main').closest('tr')!;

    await user.click(within(row).getByRole('button', { name: 'More actions for laptop-main' }));
    await user.click(await screen.findByRole('menuitem', { name: 'Reset Traffic' }));
    await waitFor(() => expect(patchSpy).toHaveBeenCalledWith(10, { reset_traffic: true }));
    expect(screen.queryByText('Delivery & QR · laptop-main')).not.toBeInTheDocument();

    await user.click(within(row).getByText('laptop-main'));
    expect(await screen.findByText('Delivery & QR · laptop-main')).toBeInTheDocument();
    expect(row).toHaveAttribute('data-selected', 'true');

    await user.click(within(screen.getByRole('dialog')).getAllByRole('button', { name: 'Close' })[0]!);
    await waitFor(() => {
      expect(screen.queryByText('Delivery & QR · laptop-main')).not.toBeInTheDocument();
    });

    await user.click(within(row).getByRole('link', { name: 'alice.ops' }));
    expect(await screen.findByText('User Detail Target')).toBeInTheDocument();
  });

  it('opens ?tab=mirrors, renders managed mirrors and saves manual mirror URLs', async () => {
    const user = userEvent.setup({ delay: null });
    vi.spyOn(subscriptionsApi, 'list').mockResolvedValue({ items: sampleSubs, total: sampleSubs.length });
    vi.spyOn(mirrorsApi, 'list').mockResolvedValue({
      items: [
        {
          id: 7,
          node_id: 4,
          node_name: 'standby-fi-04',
          node_connection_mode: 'reverse',
          domain: 'fi-sub.example.com',
          url: 'https://fi-sub.example.com:2096',
          listen_mode: 'dedicated_port',
          listen_port: 2096,
          tls_mode: 'custom_pem',
          auto_dns: false,
          dns_proxied: false,
          cert_not_after: '2027-06-01T00:00:00Z',
          cert_issuer: 'Origin CA',
          cert_fingerprint: 'aabbcc',
          has_cert: true,
          enabled: true,
          status: 'active',
          last_check_at: '2026-12-01T00:00:00Z',
          last_latency_ms: 19,
          consecutive_failures: 0,
          last_error: '',
          created_at: '2026-12-01T00:00:00Z',
          updated_at: '2026-12-01T00:00:00Z',
        },
      ],
    });
    vi.spyOn(mirrorsApi, 'getSettings').mockResolvedValue({
      zones: [
        {
          dns_provider_id: 2,
          zone_id: 'zone-example-001',
          zone_name: 'example.com',
          is_default: true,
          provider_name: 'cf-dns',
          provider_kind: 'cloudflare',
          can_manage_txt: true,
        },
      ],
      subdomain_strategy: 'word_pair',
      subdomain_prefix: '',
      default_tls_mode: 'auto',
      default_acme_provider: 'letsencrypt',
      default_acme_email: 'ops@example.com',
      default_auto_dns: true,
      default_dns_proxied: false,
    });
    vi.spyOn(settingsApi, 'getGeneral').mockResolvedValue({
      profile_title: 'Waygate VPN',
      profile_update_hours: 12,
      sub_base_url: 'https://main.example.com',
      sub_base_url_placeholder: false,
      sub_mirror_urls: ['https://static.example.com'],
      sub_prefix: '/sub',
    });
    const updateGeneralSpy = vi.spyOn(settingsApi, 'updateGeneral').mockImplementation(async (body) => ({
      profile_title: body.profile_title,
      profile_update_hours: body.profile_update_hours,
      sub_base_url: body.sub_base_url,
      sub_base_url_placeholder: false,
      sub_mirror_urls: body.sub_mirror_urls ?? [],
      sub_prefix: body.sub_prefix,
    }));

    renderPage('/subscriptions?tab=mirrors');

    const mirrorsTab = await screen.findByRole('tab', { name: 'Mirrors' });
    expect(mirrorsTab).toHaveAttribute('aria-selected', 'true');
    const table = await screen.findByRole('table');
    expect(within(table).getByText('https://fi-sub.example.com:2096')).toBeInTheDocument();
    // Strictly one Add Mirror primary button on the mirrors tab
    expect(screen.getAllByTestId('add-mirror-button')).toHaveLength(1);

    // Inline configure link switches directly to Defaults & Zones inside Subscriptions -> Mirrors
    await user.click(screen.getByTestId('mirrors-open-settings-link'));
    expect(await screen.findByTestId('settings-mirror-defaults-tab')).toBeInTheDocument();
    expect(await screen.findByTestId('bound-zone-row-example.com')).toBeInTheDocument();

    // Switch to Manual URLs segment at the top -> instant add & remove without duplicate Save button
    await user.click(screen.getByRole('radio', { name: /Manual URLs \(1\)/i }));
    const extCard = await screen.findByTestId('external-mirror-urls-card');
    expect(within(extCard).getByText('https://static.example.com')).toBeInTheDocument();
    expect(within(extCard).queryByRole('button', { name: /Save Manual Mirrors/i })).not.toBeInTheDocument();

    const urlInput = within(extCard).getByLabelText(/Add Mirror URL/i);
    await user.type(urlInput, 'https://manual-cdn.example.com');
    await user.click(within(extCard).getByTestId('add-external-mirror-url-button'));

    await waitFor(() => {
      expect(updateGeneralSpy).toHaveBeenCalledWith(
        expect.objectContaining({
          sub_mirror_urls: ['https://static.example.com', 'https://manual-cdn.example.com'],
        }),
      );
    });
    expect(await within(extCard).findByText('https://manual-cdn.example.com')).toBeInTheDocument();

    // Remove the original URL -> saves immediately
    await user.click(
      within(extCard).getByRole('button', { name: 'Remove mirror URL https://static.example.com' }),
    );
    await waitFor(() => {
      expect(updateGeneralSpy).toHaveBeenLastCalledWith(
        expect.objectContaining({
          sub_mirror_urls: ['https://manual-cdn.example.com'],
        }),
      );
    });

    await user.click(screen.getByRole('tab', { name: 'Subscriptions' }));
    const subsTable = await screen.findByRole('table');
    expect(within(subsTable).getByText('laptop-main')).toBeInTheDocument();
  });

  it('closes MirrorFormDrawer and opens Defaults & Zones when clicking Bind DNS zone link', async () => {
    const user = userEvent.setup({ delay: null });
    vi.spyOn(subscriptionsApi, 'list').mockResolvedValue({ items: sampleSubs, total: sampleSubs.length });
    vi.spyOn(nodesApi, 'list').mockResolvedValue({
      items: [
        {
          ...MOCK_NODES[3]!,
          id: 4,
          name: 'standby-fi-04',
          connection_mode: 'reverse',
          core_type: 'none',
          enabled: true,
          tunnel: {
            connected: true,
            transport: 'mtls',
            remote_addr: '198.51.100.84:51234',
            uptime_sec: 3600,
          },
        },
      ],
    });
    vi.spyOn(mirrorsApi, 'list').mockResolvedValue({ items: [] });
    vi.spyOn(mirrorsApi, 'getSettings').mockResolvedValue({
      zones: [],
      subdomain_strategy: 'word_pair',
      subdomain_prefix: '',
      default_tls_mode: 'auto',
      default_acme_provider: 'letsencrypt',
      default_acme_email: '',
      default_auto_dns: true,
      default_dns_proxied: false,
    });
    vi.spyOn(settingsApi, 'getGeneral').mockResolvedValue({
      profile_title: 'Waygate VPN',
      profile_update_hours: 12,
      sub_base_url: 'https://main.example.com',
      sub_base_url_placeholder: false,
      sub_mirror_urls: [],
      sub_prefix: '/sub',
    });

    renderPage('/subscriptions?tab=mirrors');

    await user.click(await screen.findByTestId('add-mirror-button'));
    const drawer = await screen.findByRole('dialog');
    const bindZonesLink = await within(drawer).findByTestId('mirror-bind-zones-link');
    await user.click(bindZonesLink);

    await waitFor(() => {
      expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    });
    expect(await screen.findByTestId('settings-mirror-defaults-tab')).toBeInTheDocument();
  });

  it('enforces unsaved-changes ConfirmDialog when leaving dirty Defaults & Zones via section or tab switch', async () => {
    const user = userEvent.setup({ delay: null });
    vi.spyOn(subscriptionsApi, 'list').mockResolvedValue({ items: sampleSubs, total: sampleSubs.length });
    vi.spyOn(mirrorsApi, 'list').mockResolvedValue({ items: [] });
    vi.spyOn(mirrorsApi, 'getSettings').mockResolvedValue({
      zones: [],
      subdomain_strategy: 'word_pair',
      subdomain_prefix: '',
      default_tls_mode: 'auto',
      default_acme_provider: 'letsencrypt',
      default_acme_email: 'ops@example.com',
      default_auto_dns: true,
      default_dns_proxied: false,
    });
    vi.spyOn(settingsApi, 'getGeneral').mockResolvedValue({
      profile_title: 'Waygate VPN',
      profile_update_hours: 12,
      sub_base_url: 'https://main.example.com',
      sub_base_url_placeholder: false,
      sub_mirror_urls: [],
      sub_prefix: '/sub',
    });

    renderPage('/subscriptions?tab=mirrors&section=defaults');

    expect(await screen.findByTestId('settings-mirror-defaults-tab')).toBeInTheDocument();
    const emailInput = screen.getByLabelText(/ACME Contact Email/i);
    await user.clear(emailInput);
    await user.type(emailInput, 'certs@example.com');

    // Switching section while dirty prompts Unsaved Settings dialog; Keep Editing retains view & edit
    await user.click(screen.getByRole('radio', { name: /Managed \(0\)/i }));
    const confirmDialog = await screen.findByRole('alertdialog');
    expect(within(confirmDialog).getByText('Unsaved Settings')).toBeInTheDocument();
    await user.click(within(confirmDialog).getByRole('button', { name: 'Keep Editing' }));
    await waitFor(() => {
      expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument();
    });
    expect(screen.getByTestId('settings-mirror-defaults-tab')).toBeInTheDocument();
    expect(screen.getByLabelText(/ACME Contact Email/i)).toHaveValue('certs@example.com');

    // Switching parent tab while dirty prompts again; Discard & Switch navigates & clears dirty state
    await user.click(screen.getByRole('tab', { name: 'Subscriptions' }));
    const tabDialog = await screen.findByRole('alertdialog');
    expect(within(tabDialog).getByText('Unsaved Settings')).toBeInTheDocument();
    await user.click(within(tabDialog).getByRole('button', { name: 'Discard & Switch' }));

    await waitFor(() => {
      expect(screen.queryByTestId('settings-mirror-defaults-tab')).not.toBeInTheDocument();
    });
    const subsTable = await screen.findByRole('table');
    expect(within(subsTable).getByText('laptop-main')).toBeInTheDocument();

    // Returning to Mirrors -> Defaults & Zones and leaving immediately does not trigger stale dirty guard
    await user.click(screen.getByRole('tab', { name: 'Mirrors' }));
    await user.click(await screen.findByRole('radio', { name: /Defaults & Zones/i }));
    expect(await screen.findByTestId('settings-mirror-defaults-tab')).toBeInTheDocument();
    await user.click(screen.getByRole('radio', { name: /Managed \(0\)/i }));
    expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument();
  });

  it('shows mirror count in SubHeaderStrip freshness text when Mirrors tab is active', async () => {
    vi.spyOn(subscriptionsApi, 'list').mockResolvedValue({ items: sampleSubs, total: sampleSubs.length });
    vi.spyOn(mirrorsApi, 'list').mockResolvedValue({
      items: [
        {
          id: 1,
          node_id: 1,
          node_name: 'edge-eu-01',
          domain: 'mirror-1.example.com',
          listen_port: 8443,
          listen_mode: 'dedicated_port',
          url: 'https://mirror-1.example.com:8443',
          tls_mode: 'acme_dns01',
          acme_provider: 'letsencrypt',
          acme_email: 'ops@example.com',
          auto_dns: false,
          dns_proxied: false,
          enabled: true,
          status: 'active',
          consecutive_failures: 0,
          has_cert: true,
          node_connection_mode: 'reverse',
          last_latency_ms: 21,
          last_error: '',
          created_at: '2026-12-01T00:00:00Z',
          updated_at: '2026-12-01T00:00:00Z',
        },
        {
          id: 2,
          node_id: 2,
          node_name: 'edge-de-02',
          domain: 'mirror-2.example.com',
          listen_port: 8443,
          listen_mode: 'dedicated_port',
          url: 'https://mirror-2.example.com:8443',
          tls_mode: 'acme_dns01',
          acme_provider: 'letsencrypt',
          acme_email: 'ops@example.com',
          auto_dns: false,
          dns_proxied: false,
          enabled: true,
          status: 'active',
          consecutive_failures: 0,
          has_cert: true,
          node_connection_mode: 'reverse',
          last_latency_ms: 34,
          last_error: '',
          created_at: '2026-12-01T00:00:00Z',
          updated_at: '2026-12-01T00:00:00Z',
        },
      ],
    });
    vi.spyOn(settingsApi, 'getGeneral').mockResolvedValue({
      profile_title: 'Waygate VPN',
      profile_update_hours: 12,
      sub_base_url: 'https://main.example.com',
      sub_base_url_placeholder: false,
      sub_mirror_urls: [],
      sub_prefix: '/sub',
    });

    renderPage('/subscriptions?tab=mirrors');

    expect(await screen.findByText('Showing 2 mirrors')).toBeInTheDocument();
  });
});
