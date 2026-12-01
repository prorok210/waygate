import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { chainsApi, nodesApi, queryKeys, subscriptionsApi, usersApi } from '../../../api/queries';
import type { SubscriptionDTO, UserDetailDTO } from '../../../api/types';
import { ToastProvider } from '../../../components/ui';
import { UserDetailPage } from '../UserDetailPage';

const sampleSub: SubscriptionDTO = {
  id: 21,
  user_id: 1,
  username: 'alice.ops',
  user_display_name: 'Alice Vance',
  user_status: 'active',
  name: 'laptop-main',
  status: 'active',
  sub_token: 'tok_example_21',
  sub_url: 'https://sub.example.com/sub/tok_example_21',
  vless_uuid: '550e8400-e29b-41d4-a716-446655440000',
  xray_email: 'alice.ops/laptop-main',
  traffic_limit_bytes: 100 * 1024 ** 3,
  traffic_used_bytes: 31.4 * 1024 ** 3,
  traffic_reset_strategy: 'month',
  last_reset_at: null,
  expire_at: '2027-01-15T00:00:00Z',
  connected_ip: '192.0.2.84',
  chain_ids: [1],
  chains: [
    {
      chain_id: 1,
      chain_name: 'eu-relay-exit',
      chain_label: 'EU Relay',
      client_uuid: '11111111-2222-4333-8444-555555555555',
    },
  ],
  note: '',
  created_at: '2026-10-01T00:00:00Z',
  updated_at: '2026-11-10T00:00:00Z',
};

function makeUserDetail(overrides: Partial<UserDetailDTO> = {}): UserDetailDTO {
  return {
    id: 1,
    username: 'alice.ops',
    display_name: 'Alice Vance',
    telegram_id: '@100020003',
    status: 'active',
    note: 'Primary SRE account',
    subscriptions_count: 1,
    active_subscriptions_count: 1,
    total_traffic_used_bytes: 31.4 * 1024 ** 3,
    total_traffic_limit_bytes: 100 * 1024 ** 3,
    connected_ip: '192.0.2.84',
    created_at: '2026-10-01T00:00:00Z',
    updated_at: '2026-11-10T00:00:00Z',
    subscriptions: [sampleSub],
    ...overrides,
  };
}

function renderDetail(initialEntry = '/users/1', queryClient?: QueryClient) {
  const activeQueryClient =
    queryClient ??
    new QueryClient({
      defaultOptions: { queries: { retry: false } },
    });
  return {
    queryClient: activeQueryClient,
    ...render(
      <QueryClientProvider client={activeQueryClient}>
        <ToastProvider>
          <MemoryRouter initialEntries={[initialEntry]}>
            <Routes>
              <Route path="/users/:id" element={<UserDetailPage />} />
              <Route path="/users" element={<div>Users Directory Target</div>} />
            </Routes>
          </MemoryRouter>
        </ToastProvider>
      </QueryClientProvider>,
    ),
  };
}

describe('UserDetailPage', () => {
  beforeEach(() => {
    vi.spyOn(chainsApi, 'list').mockResolvedValue({ items: [] });
    vi.spyOn(nodesApi, 'list').mockResolvedValue({ items: [] });
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('shows disabled-user warning banner and allows re-enabling user', async () => {
    const user = userEvent.setup();
    const disabledDetail = makeUserDetail({ status: 'disabled' });
    const activeDetail = makeUserDetail({ status: 'active' });
    vi.spyOn(usersApi, 'get').mockResolvedValue(disabledDetail);
    const patchSpy = vi.spyOn(usersApi, 'patch').mockResolvedValue(activeDetail);

    renderDetail('/users/1');

    expect(
      await screen.findByText(
        'User account is disabled — all owned subscriptions are suspended in Xray and unavailable on the public subscription listener.',
      ),
    ).toBeInTheDocument();

    const enableBtns = screen.getAllByRole('button', { name: 'Enable User' });
    await user.click(enableBtns[0]!);

    await waitFor(() => {
      expect(patchSpy).toHaveBeenCalledWith(1, { status: 'active' });
    });
  });

  it('supports disabling user, cascade-deleting user, and owned subscription actions', async () => {
    const user = userEvent.setup();
    const detail = makeUserDetail();
    vi.spyOn(usersApi, 'get').mockResolvedValue(detail);
    const patchUserSpy = vi
      .spyOn(usersApi, 'patch')
      .mockResolvedValue(makeUserDetail({ status: 'disabled' }));
    const removeUserSpy = vi.spyOn(usersApi, 'remove').mockResolvedValue({ ok: true });
    const rotateSpy = vi.spyOn(subscriptionsApi, 'rotateToken').mockResolvedValue(sampleSub);
    const resetSubSpy = vi.spyOn(subscriptionsApi, 'patch').mockResolvedValue(sampleSub);

    renderDetail('/users/1');

    const table = await screen.findByRole('table');
    const row = within(table).getByText('laptop-main').closest('tr')!;

    await user.click(within(row).getByRole('button', { name: 'Reset Traffic' }));
    await waitFor(() => {
      expect(resetSubSpy).toHaveBeenCalledWith(21, { reset_traffic: true });
    });

    await user.click(within(row).getByRole('button', { name: 'Rotate Token' }));
    expect(screen.getByRole('alertdialog')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Rotate Token' }));
    await waitFor(() => {
      expect(rotateSpy).toHaveBeenCalledWith(21);
    });

    await user.click(screen.getByRole('button', { name: 'Disable User' }));
    expect(screen.getByRole('alertdialog')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Disable User' }));
    await waitFor(() => {
      expect(patchUserSpy).toHaveBeenCalledWith(1, { status: 'disabled' });
    });

    await user.click(screen.getByRole('button', { name: 'Delete User' }));
    expect(screen.getByText(/cascades deletion to all 1 owned subscription/i)).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Delete User' }));

    await waitFor(() => {
      expect(removeUserSpy).toHaveBeenCalledWith(1);
    });
    expect(await screen.findByText('Users Directory Target')).toBeInTheDocument();
  });

  it('renders 404 empty state with Back to Users CTA when user does not exist', async () => {
    const { ApiError } = await import('../../../api/client');
    vi.spyOn(usersApi, 'get').mockRejectedValue(
      new ApiError({ status: 404, code: 'not_found', error: 'user not found' }),
    );

    renderDetail('/users/999');

    expect(await screen.findByText('User #999 not found')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Back to Users' })).toBeInTheDocument();
  });

  it('removes detail query from cache and does not refetch deleted user on Delete User', async () => {
    const user = userEvent.setup();
    const detail = makeUserDetail();
    const getUserSpy = vi.spyOn(usersApi, 'get').mockResolvedValue(detail);
    const removeUserSpy = vi.spyOn(usersApi, 'remove').mockResolvedValue({ ok: true });

    const queryClient = new QueryClient({
      defaultOptions: { queries: { retry: 1 } },
    });
    // Seed an active/inactive list query to verify list invalidation still works without touching detail(1).
    queryClient.setQueryData(queryKeys.users.all(), { items: [detail] });

    renderDetail('/users/1', queryClient);

    expect(await screen.findByRole('heading', { name: 'alice.ops' })).toBeInTheDocument();
    expect(getUserSpy).toHaveBeenCalledTimes(1);

    await user.click(screen.getByRole('button', { name: 'Delete User' }));
    await user.click(within(screen.getByRole('alertdialog')).getByRole('button', { name: 'Delete User' }));

    await waitFor(() => {
      expect(removeUserSpy).toHaveBeenCalledWith(1);
    });
    expect(await screen.findByText('Users Directory Target')).toBeInTheDocument();

    // Detail query must be removed from cache and never refetched (no 404 console error).
    expect(
      queryClient.getQueryCache().find({ queryKey: queryKeys.users.detail(1), exact: true }),
    ).toBeUndefined();
    expect(getUserSpy).toHaveBeenCalledTimes(1);
    expect(queryClient.getQueryState(queryKeys.users.all())?.isInvalidated).toBe(true);
  });
});
