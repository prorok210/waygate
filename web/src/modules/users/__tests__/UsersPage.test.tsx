import { useLocation, useParams } from '@tanstack/react-router';
import { fireEvent, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { ApiError } from '@/api/client';
import type { Schemas } from '@/api/types';
import { chainsApi } from '@/modules/chains';
import { nodesApi } from '@/modules/nodes';
import { subscriptionsApi } from '@/modules/subscriptions';
import { UsersPage } from '@/pages/UsersPage';
import { mockMatchMedia, renderWithRoutes } from '@/test/testUtils';
import { usersApi } from '../api/users.queries';

const sampleUsers: Schemas['UserDTO'][] = [
  {
    id: 1,
    username: 'alice.ops',
    display_name: 'Alice Vance',
    telegram_id: '@100020003',
    status: 'active',
    note: '',
    subscriptions_count: 2,
    active_subscriptions_count: 2,
    total_traffic_used_bytes: 54.9 * 1024 ** 3,
    total_traffic_limit_bytes: 150 * 1024 ** 3,
    connected_ip: '192.0.2.84',
    created_at: '2026-10-01T00:00:00Z',
    updated_at: '2026-11-10T00:00:00Z',
  },
  {
    id: 2,
    username: 'dave.qa',
    display_name: 'Dave Miller',
    telegram_id: '',
    status: 'disabled',
    note: '',
    subscriptions_count: 1,
    active_subscriptions_count: 0,
    total_traffic_used_bytes: 4.2 * 1024 ** 3,
    total_traffic_limit_bytes: 20 * 1024 ** 3,
    connected_ip: null,
    created_at: '2026-10-02T00:00:00Z',
    updated_at: '2026-11-01T00:00:00Z',
  },
];

const aliceSubs: Schemas['SubscriptionDTO'][] = [
  {
    id: 101,
    user_id: 1,
    username: 'alice.ops',
    user_display_name: 'Alice Vance',
    user_status: 'active',
    name: 'alice-laptop',
    status: 'active',
    sub_token: 'tok_example_101',
    sub_url: 'https://sub.example.com/sub/tok_example_101',
    vless_uuid: '550e8400-e29b-41d4-a716-446655440000',
    xray_email: 'alice.ops/alice-laptop',
    traffic_limit_bytes: 100 * 1024 ** 3,
    traffic_used_bytes: 42.8 * 1024 ** 3,
    traffic_reset_strategy: 'month',
    last_reset_at: null,
    expire_at: '2027-01-15T00:00:00Z',
    connected_ip: '192.0.2.84',
    chain_ids: [],
    chains: [],
    note: '',
    created_at: '2026-10-01T00:00:00Z',
    updated_at: '2026-11-10T00:00:00Z',
  },
];

const aliceMultiSubs: Schemas['SubscriptionDTO'][] = [
  ...aliceSubs,
  {
    ...aliceSubs[0]!,
    id: 102,
    name: 'alice-phone',
    xray_email: 'alice.ops/alice-phone',
    connected_ip: '198.51.100.12',
  },
];

function UserDetailRouteProbe() {
  const { id } = useParams({ strict: false }) as { id?: string };
  const location = useLocation();
  return (
    <div data-testid="user-detail-route">
      User Detail {id} ({location.pathname}
      {location.searchStr})
    </div>
  );
}

function renderUsersPage(initialEntry = '/users') {
  return renderWithRoutes(
    [
      { path: '/users', element: <UsersPage /> },
      { path: '/users/$id', element: <UserDetailRouteProbe /> },
    ],
    { route: initialEntry },
  );
}

describe('UsersPage', () => {
  beforeEach(() => {
    vi.spyOn(usersApi, 'list').mockImplementation(async (params) => {
      const status = params?.status;
      const q = (params?.q ?? params?.search ?? '').trim().toLowerCase();
      let filtered = status ? sampleUsers.filter((u) => u.status === status) : sampleUsers;
      if (q) {
        filtered = filtered.filter(
          (u) =>
            u.username.toLowerCase().includes(q) ||
            u.display_name.toLowerCase().includes(q) ||
            u.telegram_id.toLowerCase().includes(q),
        );
      }
      const total = filtered.length;
      const offset = params?.offset ?? 0;
      const items = params?.limit ? filtered.slice(offset, offset + params.limit) : filtered.slice(offset);
      return { items, total };
    });
    vi.spyOn(subscriptionsApi, 'list').mockImplementation(async (params) => {
      if (params?.user_id !== undefined) {
        const items = aliceSubs.filter((s) => s.user_id === params.user_id);
        return { items, total: items.length };
      }
      return { items: aliceSubs, total: aliceSubs.length };
    });
    vi.spyOn(chainsApi, 'list').mockResolvedValue({ items: [] });
    vi.spyOn(nodesApi, 'list').mockResolvedValue({ items: [] });
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('omits placeholder dashes for empty display_name, shows Unlimited pill, keeps single New User CTA, and renders Add Subscription without leading plus', async () => {
    const sparseUsers: Schemas['UserDTO'][] = [
      {
        ...sampleUsers[0]!,
        id: 10,
        username: 'carol.bare',
        display_name: '',
        telegram_id: '',
        total_traffic_limit_bytes: 0,
        total_traffic_used_bytes: 1.5 * 1024 ** 3,
      },
    ];
    const unlimitedSub: Schemas['SubscriptionDTO'] = {
      ...aliceSubs[0]!,
      id: 201,
      user_id: 10,
      username: 'carol.bare',
      name: 'carol-phone',
      traffic_limit_bytes: 0,
      traffic_used_bytes: 1.5 * 1024 ** 3,
    };
    vi.spyOn(usersApi, 'list').mockResolvedValue({ items: sparseUsers, total: sparseUsers.length });
    vi.spyOn(subscriptionsApi, 'list').mockResolvedValue({ items: [unlimitedSub], total: 1 });

    renderUsersPage('/users');

    const table = await screen.findByRole('table');
    expect(
      screen.queryByRole('navigation', { name: 'Users and subscriptions views' }),
    ).not.toBeInTheDocument();
    expect(screen.queryByRole('navigation', { name: 'Breadcrumb' })).not.toBeInTheDocument();
    expect(within(table).getByRole('link', { name: 'carol.bare' })).toBeInTheDocument();
    expect(within(table).queryByText(/— · —/)).not.toBeInTheDocument();
    expect(within(table).getByTestId('unlimited-quota-pill')).toHaveTextContent('Unlimited');
    expect(within(table).queryByRole('progressbar')).not.toBeInTheDocument();

    // Only ONE create user CTA exists when users are present (no low-count guidance card)
    expect(screen.queryByTestId('users-low-count-guidance')).not.toBeInTheDocument();
    expect(screen.getAllByRole('button', { name: 'New User' })).toHaveLength(1);
    expect(screen.queryByRole('button', { name: 'Add User' })).not.toBeInTheDocument();

    // Clean Add Subscription label without "+ " text prefix
    expect(within(table).queryByRole('button', { name: /^\+ / })).not.toBeInTheDocument();
    expect(within(table).getByRole('button', { name: 'Add Subscription' })).toBeInTheDocument();

    // Expand chevron is present and freshness hints row click to expand subscriptions
    expect(within(table).getByRole('button', { name: 'Expand details' })).toBeInTheDocument();
    expect(screen.getByText(/Click a row to expand subscriptions/i)).toBeInTheDocument();

    expect(screen.queryByRole('button', { name: /^Filters/i })).not.toBeInTheDocument();
    expect(screen.getByRole('textbox', { name: 'Search users' })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Reset' })).not.toBeInTheDocument();
  });

  it('displays compact IP Activity (1 IP + +N more) and opens HoverPopover listing all active IPs', async () => {
    const user = userEvent.setup({ delay: null });
    vi.spyOn(subscriptionsApi, 'list').mockResolvedValue({
      items: aliceMultiSubs,
      total: aliceMultiSubs.length,
    });

    renderUsersPage('/users');

    const table = await screen.findByRole('table');
    expect(within(table).getByRole('columnheader', { name: 'IP Activity' })).toBeInTheDocument();
    expect(within(table).queryByRole('columnheader', { name: 'Online IP' })).not.toBeInTheDocument();

    const aliceRow = within(table).getByRole('link', { name: 'alice.ops' }).closest('tr')!;
    const primaryChip = within(aliceRow).getByTestId('user-ip-activity-primary');
    expect(primaryChip).toHaveTextContent('192.0.2.84');
    expect(primaryChip).not.toHaveTextContent('alice-laptop');
    expect(within(aliceRow).getByTestId('user-ip-activity-more')).toHaveTextContent('+1 more');

    await user.hover(within(aliceRow).getByTestId('user-ip-activity-trigger'));
    const popover = await screen.findByTestId('user-ip-activity-popover');
    expect(within(popover).getByText('192.0.2.84')).toBeInTheDocument();
    expect(within(popover).getByText('alice-laptop')).toBeInTheDocument();
    expect(within(popover).getByText('198.51.100.12')).toBeInTheDocument();
    expect(within(popover).getByText('alice-phone')).toBeInTheDocument();

    const daveRow = within(table).getByRole('link', { name: 'dave.qa' }).closest('tr')!;
    expect(within(daveRow).getByText('Offline')).toBeInTheDocument();
  });

  it('filters users by status pills and search query via server params without toolbar Reset button', async () => {
    const user = userEvent.setup({ delay: null });
    renderUsersPage('/users');

    const table = await screen.findByRole('table');
    expect(within(table).getByText('alice.ops')).toBeInTheDocument();
    expect(within(table).getByText('dave.qa')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Reset' })).not.toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Disabled' }));
    await waitFor(() => {
      expect(within(table).queryByText('alice.ops')).not.toBeInTheDocument();
      expect(within(table).getByText('dave.qa')).toBeInTheDocument();
    });
    expect(screen.queryByRole('button', { name: 'Reset' })).not.toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'All' }));
    await waitFor(() => {
      expect(within(table).getByText('alice.ops')).toBeInTheDocument();
    });

    await user.type(screen.getByRole('textbox', { name: 'Search users' }), 'alice');
    await waitFor(() => {
      expect(within(table).getByText('alice.ops')).toBeInTheDocument();
      expect(within(table).queryByText('dave.qa')).not.toBeInTheDocument();
    });
  });

  it('does not resurrect status=disabled when All pill click and search input change fire back-to-back (S08.2)', async () => {
    function LocationSearchProbe() {
      const location = useLocation();
      return <div data-testid="users-location-search">{location.searchStr}</div>;
    }

    renderWithRoutes(
      [
        {
          path: '/users',
          element: (
            <>
              <UsersPage />
              <LocationSearchProbe />
            </>
          ),
        },
      ],
      { route: '/users?status=disabled' },
    );

    const table = await screen.findByRole('table');
    expect(within(table).queryByText('alice.ops')).not.toBeInTheDocument();
    expect(within(table).getByText('dave.qa')).toBeInTheDocument();

    const allBtn = screen.getByRole('button', { name: 'All' });
    const disabledBtn = screen.getByRole('button', { name: 'Disabled' });
    const searchInput = screen.getByRole('textbox', { name: 'Search users' });

    expect(disabledBtn).toHaveAttribute('aria-pressed', 'true');

    fireEvent.click(allBtn);
    fireEvent.change(searchInput, { target: { value: 'alice' } });

    await waitFor(() => {
      expect(screen.getByTestId('users-location-search')).toHaveTextContent('?q=alice');
    });
    expect(allBtn).toHaveAttribute('aria-pressed', 'true');
    expect(disabledBtn).toHaveAttribute('aria-pressed', 'false');
    await waitFor(() => {
      expect(within(table).getByText('alice.ops')).toBeInTheDocument();
      expect(within(table).queryByText('dave.qa')).not.toBeInTheDocument();
    });
  });

  it('paginates users via SQL limit/offset/q and resets offset on page size or search change', async () => {
    const user = userEvent.setup({ delay: null });
    const manyUsers: Schemas['UserDTO'][] = Array.from({ length: 30 }, (_, idx) => ({
      ...sampleUsers[0]!,
      id: idx + 1,
      username: `user-${String(idx + 1).padStart(2, '0')}`,
      display_name: `User ${idx + 1}`,
      telegram_id: '',
      connected_ip: null,
    }));
    const listSpy = vi.spyOn(usersApi, 'list').mockImplementation(async (params) => {
      const q = (params?.q ?? '').trim().toLowerCase();
      const filtered = q ? manyUsers.filter((u) => u.username.includes(q)) : manyUsers;
      const offset = params?.offset ?? 0;
      const limit = params?.limit ?? filtered.length;
      return { items: filtered.slice(offset, offset + limit), total: filtered.length };
    });

    renderUsersPage('/users');

    const table = await screen.findByRole('table');
    expect(within(table).getByRole('link', { name: 'user-01' })).toBeInTheDocument();
    expect(within(table).queryByRole('link', { name: 'user-26' })).not.toBeInTheDocument();
    expect(screen.getByText('Showing 1–25 of 30')).toBeInTheDocument();
    expect(listSpy).toHaveBeenCalledWith({ limit: 25, offset: 0 }, expect.anything());

    await user.click(screen.getByRole('button', { name: 'Next' }));
    await waitFor(() => {
      expect(within(table).getByRole('link', { name: 'user-26' })).toBeInTheDocument();
      expect(screen.getByText('Showing 26–30 of 30')).toBeInTheDocument();
    });
    expect(listSpy).toHaveBeenLastCalledWith({ limit: 25, offset: 25 }, expect.anything());

    await user.type(screen.getByRole('textbox', { name: 'Search users' }), 'user-01');
    await waitFor(() => {
      expect(listSpy).toHaveBeenLastCalledWith({ q: 'user-01', limit: 25, offset: 0 }, expect.anything());
      expect(screen.getByText('Showing 1–1 of 1')).toBeInTheDocument();
    });
  });

  it('opens Add Subscription drawer from row action button without navigating away', async () => {
    const user = userEvent.setup({ delay: null });
    vi.spyOn(subscriptionsApi, 'list').mockResolvedValue({ items: aliceSubs, total: aliceSubs.length });

    renderUsersPage('/users');

    const table = await screen.findByRole('table');
    const aliceRow = within(table).getByRole('link', { name: 'alice.ops' }).closest('tr')!;
    await user.click(within(aliceRow).getByRole('button', { name: 'Add Subscription' }));

    expect(await screen.findByRole('dialog')).toBeInTheDocument();
    expect(screen.getByText('New Subscription')).toBeInTheDocument();
    expect(screen.queryByTestId('user-detail-route')).not.toBeInTheDocument();
  });

  it('validates reserved VPN username in UserFormDrawer', async () => {
    const user = userEvent.setup({ delay: null });
    renderUsersPage('/users');

    await screen.findByRole('table');
    await user.click(screen.getByRole('button', { name: 'New User' }));

    const usernameInput = screen.getByLabelText(/Username/);
    await user.type(usernameInput, 'transit-eu');
    await user.click(screen.getByRole('button', { name: 'Create User' }));

    expect(await screen.findByText('Username is reserved for transit accounts')).toBeInTheDocument();
  });

  it('submits create user with optional initial_subscription and handles 409 duplicate username inline', async () => {
    const user = userEvent.setup({ delay: null });
    const createSpy = vi
      .spyOn(usersApi, 'create')
      .mockRejectedValueOnce(
        new ApiError({ status: 409, code: 'conflict', error: 'username already exists' }),
      )
      .mockResolvedValueOnce({ ...sampleUsers[0]!, subscriptions: [] });

    renderUsersPage('/users');

    await screen.findByRole('table');
    await user.click(screen.getByRole('button', { name: 'New User' }));

    await user.type(screen.getByLabelText(/Username/), 'alice.ops');
    await user.click(screen.getByRole('button', { name: /Create initial subscription/i }));
    await user.clear(screen.getByLabelText(/Subscription Name/));
    await user.type(screen.getByLabelText(/Subscription Name/), 'phone');

    await user.click(screen.getByRole('button', { name: 'Create User' }));
    const conflictMsgs = await screen.findAllByText('username already exists');
    expect(conflictMsgs.length).toBeGreaterThanOrEqual(1);

    await user.clear(screen.getByLabelText(/Username/));
    await user.type(screen.getByLabelText(/Username/), 'alice.new');
    await user.click(screen.getByRole('button', { name: 'Create User' }));

    await waitFor(() => {
      expect(createSpy).toHaveBeenLastCalledWith(
        expect.objectContaining({
          username: 'alice.new',
          initial_subscription: expect.objectContaining({
            name: 'phone',
          }),
        }),
      );
    });
  });

  it('navigates to /users/:id when clicking username Link without triggering per-user accordion expand', async () => {
    const user = userEvent.setup({ delay: null });
    const subsSpy = vi
      .spyOn(subscriptionsApi, 'list')
      .mockResolvedValue({ items: aliceSubs, total: aliceSubs.length });

    renderUsersPage('/users');

    const table = await screen.findByRole('table');
    const desktopLink = within(table).getByRole('link', { name: 'alice.ops' });
    await user.click(desktopLink);

    expect(await screen.findByTestId('user-detail-route')).toHaveTextContent('User Detail 1 (/users/1)');
    expect(subsSpy).not.toHaveBeenCalledWith({ user_id: 1 });
  });

  it('expands and collapses subscriptions on row click / chevron while username link opens /users/:id and inline Delivery/Edit open drawers', async () => {
    const user = userEvent.setup({ delay: null });
    vi.spyOn(subscriptionsApi, 'list').mockResolvedValue({
      items: aliceMultiSubs,
      total: aliceMultiSubs.length,
    });
    vi.spyOn(subscriptionsApi, 'get').mockResolvedValue(aliceMultiSubs[0]!);
    vi.spyOn(subscriptionsApi, 'links').mockResolvedValue({
      sub_url: 'https://sub.example.com/sub/tok_example_101',
      qr_svg: '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 4 4"><rect width="4" height="4"/></svg>',
      formats: {
        vless: 'vless://example',
        singbox: 'https://sub.example.com/sub/tok_example_101?format=singbox',
        clash: 'https://sub.example.com/sub/tok_example_101?format=clash',
        html: 'https://sub.example.com/sub/tok_example_101?format=html',
        json: 'https://sub.example.com/sub/tok_example_101?format=json',
      },
    });

    renderUsersPage('/users');
    const table = await screen.findByRole('table');

    // Edit button opens user edit drawer without navigating or expanding
    const aliceRow = within(table).getByRole('link', { name: 'alice.ops' }).closest('tr')!;
    await user.click(within(aliceRow).getByRole('button', { name: 'Edit' }));
    expect(await screen.findByRole('dialog')).toBeInTheDocument();
    expect(screen.queryByTestId('user-detail-route')).not.toBeInTheDocument();
    expect(screen.queryByTestId('user-expanded-subscriptions')).not.toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Cancel' }));
    await waitFor(() => {
      expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    });

    // Clicking non-interactive cell in user row expands inline subscriptions instead of navigating
    await user.click(within(aliceRow).getByText('2 / 2 active'));
    expect(screen.queryByTestId('user-detail-route')).not.toBeInTheDocument();
    const expanded = within(table).getByTestId('user-expanded-subscriptions');
    expect(within(expanded).getByText('alice-laptop')).toBeInTheDocument();
    expect(within(expanded).getByText('alice-phone')).toBeInTheDocument();

    // Quick Edit button inside expanded row opens SubscriptionFormDrawer
    const laptopRow = within(expanded).getByTestId('user-expanded-sub-101');
    await user.click(within(laptopRow).getByRole('button', { name: 'Edit' }));
    expect(await screen.findByText('Edit Subscription · alice-laptop')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Cancel' }));

    // Quick Delivery & QR button inside expanded row opens SubscriptionDeliveryDrawer
    await user.click(within(laptopRow).getByRole('button', { name: 'Delivery & QR' }));
    expect(await screen.findByText('Delivery & QR · alice-laptop')).toBeInTheDocument();
    await user.keyboard('{Escape}');

    // Clicking expand/collapse chevron collapses the expanded panel
    await user.click(within(aliceRow).getByRole('button', { name: 'Collapse details' }));
    expect(within(table).queryByTestId('user-expanded-subscriptions')).not.toBeInTheDocument();

    // Expanding user without subscriptions shows compact empty prompt
    const daveRow = within(table).getByRole('link', { name: 'dave.qa' }).closest('tr')!;
    await user.click(within(daveRow).getByRole('button', { name: 'Expand details' }));
    expect(within(table).getByTestId('user-expanded-subs-empty')).toHaveTextContent(
      'No subscriptions configured for dave.qa yet.',
    );
  });

  it('deletes user from desktop and mobile row actions via ConfirmDialog and surfaces API errors inline', async () => {
    const user = userEvent.setup({ delay: null });
    const removeSpy = vi
      .spyOn(usersApi, 'remove')
      .mockRejectedValueOnce(
        new ApiError({ status: 500, code: 'internal_error', error: 'delete failed on backend' }),
      )
      .mockResolvedValue({ ok: true });

    const desktopView = renderUsersPage('/users');
    const table = await screen.findByRole('table');

    // Desktop row Delete -> Cancel closes without calling API
    const aliceRow = within(table).getByRole('link', { name: 'alice.ops' }).closest('tr')!;
    await user.click(within(aliceRow).getByRole('button', { name: 'Delete' }));
    const cancelDialog = await screen.findByRole('alertdialog');
    expect(within(cancelDialog).getByText('Delete user alice.ops?')).toBeInTheDocument();
    await user.click(within(cancelDialog).getByRole('button', { name: 'Cancel' }));
    expect(removeSpy).not.toHaveBeenCalled();

    // Confirm Delete when API fails keeps dialog open with inline alert, then retry succeeds
    await user.click(within(aliceRow).getByRole('button', { name: 'Delete' }));
    const failDialog = await screen.findByRole('alertdialog');
    await user.click(within(failDialog).getByRole('button', { name: 'Delete User' }));
    expect(await within(failDialog).findByRole('alert')).toHaveTextContent('delete failed on backend');

    await user.click(within(failDialog).getByRole('button', { name: 'Delete User' }));
    await waitFor(() => {
      expect(removeSpy).toHaveBeenCalledWith(1);
    });
    await waitFor(() => {
      expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument();
    });
    desktopView.unmount();

    // Mobile card Delete button also opens ConfirmDialog without expanding/navigating
    const restoreMedia = mockMatchMedia(true);
    try {
      renderUsersPage('/users');
      const mobileCards = await screen.findByTestId('datatable-mobile-cards');
      const daveCard = within(mobileCards).getByRole('link', { name: 'dave.qa' }).closest('[tabindex]')!;
      await user.click(within(daveCard as HTMLElement).getByRole('button', { name: 'Delete' }));
      const mobileDialog = await screen.findByRole('alertdialog');
      expect(within(mobileDialog).getByText('Delete user dave.qa?')).toBeInTheDocument();
      await user.click(within(mobileDialog).getByRole('button', { name: 'Delete User' }));
      await waitFor(() => {
        expect(removeSpy).toHaveBeenCalledWith(2);
      });
    } finally {
      restoreMedia();
    }
  });

  it('shows inline validation error and blocks submit when initial subscription Limit (GiB) is negative', async () => {
    const user = userEvent.setup({ delay: null });
    const createSpy = vi
      .spyOn(usersApi, 'create')
      .mockResolvedValue({ ...sampleUsers[0]!, subscriptions: [] });

    renderUsersPage('/users');

    await screen.findByRole('table');
    await user.click(screen.getByRole('button', { name: 'New User' }));

    await user.type(screen.getByLabelText(/Username/), 'alice.negative');
    await user.click(screen.getByRole('button', { name: /Create initial subscription/i }));

    const limitInput = screen.getByLabelText(/Limit \(GiB\)/);
    await user.clear(limitInput);
    await user.type(limitInput, '-5');
    await user.click(screen.getByRole('button', { name: 'Create User' }));

    expect(
      await screen.findByText('Traffic limit must be 0 (Unlimited) or a positive number.'),
    ).toBeInTheDocument();
    expect(createSpy).not.toHaveBeenCalled();
  });

  it('blocks submit when cleared initial subscription Limit (GiB) is empty and allows Unlimited quick-fill for 0 bytes', async () => {
    const user = userEvent.setup({ delay: null });
    const createSpy = vi
      .spyOn(usersApi, 'create')
      .mockResolvedValue({ ...sampleUsers[0]!, subscriptions: [] });

    renderUsersPage('/users');

    await screen.findByRole('table');
    await user.click(screen.getByRole('button', { name: 'New User' }));

    await user.type(screen.getByLabelText(/Username/), 'alice.emptylimit');
    await user.click(screen.getByRole('button', { name: /Create initial subscription/i }));

    const limitInput = screen.getByLabelText(/Limit \(GiB\)/);
    await user.clear(limitInput);
    await user.click(screen.getByRole('button', { name: 'Create User' }));

    expect(await screen.findByText('Enter 0 for unlimited or a positive GiB limit.')).toBeInTheDocument();
    expect(createSpy).not.toHaveBeenCalled();

    await user.click(screen.getByRole('button', { name: 'Unlimited' }));
    expect(limitInput).toHaveValue(0);
    await user.click(screen.getByRole('button', { name: 'Create User' }));

    await waitFor(() => {
      expect(createSpy).toHaveBeenCalledWith(
        expect.objectContaining({
          username: 'alice.emptylimit',
          initial_subscription: expect.objectContaining({
            traffic_limit_bytes: 0,
          }),
        }),
      );
    });
  });
});
