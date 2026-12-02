import { fireEvent, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { Route, Routes, useLocation, useParams } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { ApiError } from '@/api/client';
import type { SubscriptionDTO, UserDTO } from '@/api/types';
import { chainsApi } from '@/modules/chains';
import { nodesApi } from '@/modules/nodes';
import { subscriptionsApi } from '@/modules/subscriptions';
import { UsersPage } from '@/pages/UsersPage';
import { renderWithProviders } from '@/test/testUtils';
import { usersApi } from '../api/users.queries';

const sampleUsers: UserDTO[] = [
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

const aliceSubs: SubscriptionDTO[] = [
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

const aliceMultiSubs: SubscriptionDTO[] = [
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
  const { id } = useParams<{ id: string }>();
  const location = useLocation();
  return (
    <div data-testid="user-detail-route">
      User Detail {id} ({location.pathname}
      {location.search})
    </div>
  );
}

function renderUsersPage(initialEntry = '/users') {
  return renderWithProviders(
    <Routes>
      <Route path="/users" element={<UsersPage />} />
      <Route path="/users/:id" element={<UserDetailRouteProbe />} />
    </Routes>,
    { route: initialEntry },
  );
}

describe('UsersPage', () => {
  beforeEach(() => {
    vi.spyOn(usersApi, 'list').mockResolvedValue({ items: sampleUsers });
    vi.spyOn(subscriptionsApi, 'list').mockImplementation(async (params) => {
      if (params?.user_id !== undefined) {
        return { items: aliceSubs.filter((s) => s.user_id === params.user_id) };
      }
      return { items: aliceSubs };
    });
    vi.spyOn(chainsApi, 'list').mockResolvedValue({ items: [] });
    vi.spyOn(nodesApi, 'list').mockResolvedValue({ items: [] });
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('omits placeholder dashes for empty display_name, shows Unlimited pill, keeps single New User CTA, and renders Add Subscription without leading plus', async () => {
    const sparseUsers: UserDTO[] = [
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
    const unlimitedSub: SubscriptionDTO = {
      ...aliceSubs[0]!,
      id: 201,
      user_id: 10,
      username: 'carol.bare',
      name: 'carol-phone',
      traffic_limit_bytes: 0,
      traffic_used_bytes: 1.5 * 1024 ** 3,
    };
    vi.spyOn(usersApi, 'list').mockResolvedValue({ items: sparseUsers });
    vi.spyOn(subscriptionsApi, 'list').mockResolvedValue({ items: [unlimitedSub] });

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

    // No inline accordion expand controls; freshness hints row click to open details
    expect(screen.queryByRole('button', { name: 'Expand details' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Show Details' })).not.toBeInTheDocument();
    expect(screen.getByText(/Click a row to open user details/i)).toBeInTheDocument();

    expect(screen.queryByRole('button', { name: /^Filters/i })).not.toBeInTheDocument();
    expect(screen.getByRole('textbox', { name: 'Search users' })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Reset' })).not.toBeInTheDocument();
  });

  it('displays IP Activity (IP — subscription) column with +N more pill and Offline state', async () => {
    vi.spyOn(subscriptionsApi, 'list').mockResolvedValue({ items: aliceMultiSubs });

    renderUsersPage('/users');

    const table = await screen.findByRole('table');
    expect(within(table).getByRole('columnheader', { name: 'IP Activity' })).toBeInTheDocument();
    expect(within(table).queryByRole('columnheader', { name: 'Online IP' })).not.toBeInTheDocument();

    const aliceRow = within(table).getByRole('link', { name: 'alice.ops' }).closest('tr')!;
    expect(within(aliceRow).getByTestId('user-ip-activity-primary')).toHaveTextContent(
      '192.0.2.84—alice-laptop',
    );
    expect(within(aliceRow).getByTestId('user-ip-activity-more')).toHaveTextContent('+1 more');

    const daveRow = within(table).getByRole('link', { name: 'dave.qa' }).closest('tr')!;
    expect(within(daveRow).getByText('Offline')).toBeInTheDocument();
  });

  it('filters users by status pills, search query, and conditional ghost Reset button', async () => {
    const user = userEvent.setup();
    renderUsersPage('/users');

    const table = await screen.findByRole('table');
    expect(within(table).getByText('alice.ops')).toBeInTheDocument();
    expect(within(table).getByText('dave.qa')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Reset' })).not.toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Disabled (1)' }));
    expect(within(table).queryByText('alice.ops')).not.toBeInTheDocument();
    expect(within(table).getByText('dave.qa')).toBeInTheDocument();

    const resetBtn = screen.getByRole('button', { name: 'Reset' });
    expect(resetBtn).toHaveAttribute('data-variant', 'ghost');
    await user.click(resetBtn);
    expect(screen.queryByRole('button', { name: 'Reset' })).not.toBeInTheDocument();
    expect(within(table).getByText('alice.ops')).toBeInTheDocument();

    await user.type(screen.getByRole('textbox', { name: 'Search users' }), 'alice');
    expect(within(table).getByText('alice.ops')).toBeInTheDocument();
    expect(within(table).queryByText('dave.qa')).not.toBeInTheDocument();
  });

  it('does not resurrect status=disabled when All pill click and search input change fire back-to-back (S08.2)', async () => {
    function LocationSearchProbe() {
      const location = useLocation();
      return <div data-testid="users-location-search">{location.search}</div>;
    }

    renderWithProviders(
      <Routes>
        <Route
          path="/users"
          element={
            <>
              <UsersPage />
              <LocationSearchProbe />
            </>
          }
        />
      </Routes>,
      { route: '/users?status=disabled' },
    );

    const table = await screen.findByRole('table');
    expect(within(table).queryByText('alice.ops')).not.toBeInTheDocument();
    expect(within(table).getByText('dave.qa')).toBeInTheDocument();

    const allBtn = screen.getByRole('button', { name: 'All (2)' });
    const disabledBtn = screen.getByRole('button', { name: 'Disabled (1)' });
    const searchInput = screen.getByRole('textbox', { name: 'Search users' });

    expect(disabledBtn).toHaveAttribute('aria-pressed', 'true');

    fireEvent.click(allBtn);
    fireEvent.change(searchInput, { target: { value: 'alice' } });

    await waitFor(() => {
      expect(screen.getByTestId('users-location-search')).toHaveTextContent('?search=alice');
    });
    expect(allBtn).toHaveAttribute('aria-pressed', 'true');
    expect(disabledBtn).toHaveAttribute('aria-pressed', 'false');
    expect(within(table).getByText('alice.ops')).toBeInTheDocument();
    expect(within(table).queryByText('dave.qa')).not.toBeInTheDocument();
  });

  it('opens Add Subscription drawer from row action button without navigating away', async () => {
    const user = userEvent.setup();
    vi.spyOn(subscriptionsApi, 'list').mockResolvedValue({ items: aliceSubs });

    renderUsersPage('/users');

    const table = await screen.findByRole('table');
    const aliceRow = within(table).getByRole('link', { name: 'alice.ops' }).closest('tr')!;
    await user.click(within(aliceRow).getByRole('button', { name: 'Add Subscription' }));

    expect(await screen.findByRole('dialog')).toBeInTheDocument();
    expect(screen.getByText('New Subscription')).toBeInTheDocument();
    expect(screen.queryByTestId('user-detail-route')).not.toBeInTheDocument();
  });

  it('validates reserved VPN username in UserFormDrawer', async () => {
    const user = userEvent.setup();
    renderUsersPage('/users');

    await screen.findByRole('table');
    await user.click(screen.getByRole('button', { name: 'New User' }));

    const usernameInput = screen.getByLabelText(/Username/);
    await user.type(usernameInput, 'transit-eu');
    await user.click(screen.getByRole('button', { name: 'Create User' }));

    expect(await screen.findByText('Username is reserved for transit accounts')).toBeInTheDocument();
  });

  it('submits create user with optional initial_subscription and handles 409 duplicate username inline', async () => {
    const user = userEvent.setup();
    const createSpy = vi
      .spyOn(usersApi, 'create')
      .mockRejectedValueOnce(
        new ApiError({ status: 409, code: 'conflict', error: 'username already exists' }),
      )
      .mockResolvedValueOnce(sampleUsers[0]!);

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
    const user = userEvent.setup();
    const subsSpy = vi.spyOn(subscriptionsApi, 'list').mockResolvedValue({ items: aliceSubs });

    renderUsersPage('/users');

    const table = await screen.findByRole('table');
    const desktopLink = within(table).getByRole('link', { name: 'alice.ops' });
    await user.click(desktopLink);

    expect(await screen.findByTestId('user-detail-route')).toHaveTextContent('User Detail 1 (/users/1)');
    expect(subsSpy).not.toHaveBeenCalledWith({ user_id: 1 });
  });

  it('navigates to /users/:id when clicking user row while Edit and Add Subscription action buttons stop propagation', async () => {
    const user = userEvent.setup();

    const { unmount } = renderUsersPage('/users');
    const table = await screen.findByRole('table');

    // Edit button opens drawer without navigating away
    const aliceRow = within(table).getByRole('link', { name: 'alice.ops' }).closest('tr')!;
    await user.click(within(aliceRow).getByRole('button', { name: 'Edit' }));
    expect(await screen.findByRole('dialog')).toBeInTheDocument();
    expect(screen.queryByTestId('user-detail-route')).not.toBeInTheDocument();
    unmount();

    // Clicking non-interactive row cell navigates directly to /users/:id
    renderUsersPage('/users');
    const freshTable = await screen.findByRole('table');
    await user.click(within(freshTable).getByText('192.0.2.84'));
    expect(await screen.findByTestId('user-detail-route')).toHaveTextContent('User Detail 1 (/users/1)');
  });

  it('shows inline validation error and blocks submit when initial subscription Limit (GiB) is negative', async () => {
    const user = userEvent.setup();
    const createSpy = vi.spyOn(usersApi, 'create').mockResolvedValue(sampleUsers[0]!);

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
    const user = userEvent.setup();
    const createSpy = vi.spyOn(usersApi, 'create').mockResolvedValue(sampleUsers[0]!);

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
