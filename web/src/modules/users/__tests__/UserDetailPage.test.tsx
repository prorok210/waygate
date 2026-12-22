import { QueryClient } from '@tanstack/react-query';
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { ApiError } from '@/api/client';
import type { Schemas } from '@/api/types';
import { chainsApi } from '@/modules/chains';
import { nodesApi } from '@/modules/nodes';
import { subscriptionsApi } from '@/modules/subscriptions';
import { UserDetailPage } from '@/pages/UserDetailPage';
import { renderWithRoutes } from '@/test/testUtils';
import { usersApi, usersKeys } from '../api/users.queries';

const sampleSub: Schemas['SubscriptionDTO'] = {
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

function makeUserDetail(overrides: Partial<Schemas['UserDetailDTO']> = {}): Schemas['UserDetailDTO'] {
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
  return renderWithRoutes(
    [
      { path: '/users/$id', element: <UserDetailPage /> },
      { path: '/users', element: <div>Users Directory Target</div> },
    ],
    { route: initialEntry, queryClient },
  );
}

describe('UserDetailPage', () => {
  beforeEach(() => {
    vi.spyOn(chainsApi, 'list').mockResolvedValue({ items: [] });
    vi.spyOn(nodesApi, 'list').mockResolvedValue({ items: [] });
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('omits empty optional metadata (display_name, telegram_id, note) cleanly and renders Unlimited pill for zero-limit traffic', async () => {
    const unlimitedDetail = makeUserDetail({
      display_name: '',
      telegram_id: '',
      note: '',
      total_traffic_limit_bytes: 0,
      subscriptions: [{ ...sampleSub, traffic_limit_bytes: 0 }],
    });
    vi.spyOn(usersApi, 'get').mockResolvedValue(unlimitedDetail);

    renderDetail('/users/1');

    expect(await screen.findByRole('heading', { name: 'alice.ops' })).toBeInTheDocument();
    const summary = screen.getByTestId('user-detail-summary');
    expect(within(summary).queryByText('Display Name')).not.toBeInTheDocument();
    expect(within(summary).queryByText('Telegram ID')).not.toBeInTheDocument();
    expect(within(summary).queryByText('Note')).not.toBeInTheDocument();
    expect(within(summary).queryByText('—')).not.toBeInTheDocument();
    expect(screen.queryByText(/No display name/i)).not.toBeInTheDocument();
    expect(screen.getAllByTestId('unlimited-quota-pill').length).toBeGreaterThanOrEqual(2);
    expect(screen.queryByRole('progressbar')).not.toBeInTheDocument();

    const table = screen.getByRole('table');
    expect(within(table).getByRole('columnheader', { name: 'Chains' })).toBeInTheDocument();
    const chainLink = within(table).getByRole('link', { name: 'eu-relay-exit' });
    expect(chainLink).toHaveAttribute('href', '/chains/1');
    expect(within(table).queryByText(/11111111/i)).not.toBeInTheDocument();
  });

  it('shows disabled-user warning banner and allows re-enabling user', async () => {
    const user = userEvent.setup({ delay: null });
    const disabledDetail = makeUserDetail({ status: 'disabled' });
    const activeDetail = makeUserDetail({ status: 'active' });
    vi.spyOn(usersApi, 'get').mockResolvedValue(disabledDetail);
    const patchSpy = vi.spyOn(usersApi, 'patch').mockResolvedValue(activeDetail);

    renderDetail('/users/1');

    expect(
      await screen.findByText(
        'User account is disabled — all owned subscriptions are suspended in Xray / sing-box and unavailable on the public subscription listener.',
      ),
    ).toBeInTheDocument();

    const enableBtns = screen.getAllByRole('button', { name: 'Enable User' });
    await user.click(enableBtns[0]!);

    await waitFor(() => {
      expect(patchSpy).toHaveBeenCalledWith(1, { status: 'active' });
    });
  });

  it('supports disabling user, cascade-deleting user, and owned subscription actions', async () => {
    const user = userEvent.setup({ delay: null });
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

    await user.click(within(row).getByRole('button', { name: 'More actions for laptop-main' }));
    await user.click(await screen.findByRole('menuitem', { name: 'Reset Traffic' }));
    await waitFor(() => {
      expect(resetSubSpy).toHaveBeenCalledWith(21, { reset_traffic: true });
    });

    await user.click(within(row).getByRole('button', { name: 'More actions for laptop-main' }));
    await user.click(await screen.findByRole('menuitem', { name: 'Rotate Token' }));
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
    vi.spyOn(usersApi, 'get').mockRejectedValue(
      new ApiError({ status: 404, code: 'not_found', error: 'user not found' }),
    );

    renderDetail('/users/999');

    expect(await screen.findByText('User #999 not found')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Back to Users' })).toBeInTheDocument();
  });

  it('removes detail query from cache and does not refetch deleted user on Delete User', async () => {
    const user = userEvent.setup({ delay: null });
    const detail = makeUserDetail();
    const getUserSpy = vi.spyOn(usersApi, 'get').mockResolvedValue(detail);
    const removeUserSpy = vi.spyOn(usersApi, 'remove').mockResolvedValue({ ok: true });

    const queryClient = new QueryClient({
      defaultOptions: { queries: { retry: 1 } },
    });
    queryClient.setQueryData(usersKeys.all(), { items: [detail] });

    try {
      renderDetail('/users/1', queryClient);

      expect(await screen.findByRole('heading', { name: 'alice.ops' })).toBeInTheDocument();
      expect(getUserSpy).toHaveBeenCalledTimes(1);

      await user.click(screen.getByRole('button', { name: 'Delete User' }));
      await user.click(within(screen.getByRole('alertdialog')).getByRole('button', { name: 'Delete User' }));

      await waitFor(() => {
        expect(removeUserSpy).toHaveBeenCalledWith(1);
      });
      expect(await screen.findByText('Users Directory Target')).toBeInTheDocument();

      expect(
        queryClient.getQueryCache().find({ queryKey: usersKeys.detail(1), exact: true }),
      ).toBeUndefined();
      expect(getUserSpy).toHaveBeenCalledTimes(1);
      expect(queryClient.getQueryState(usersKeys.all())?.isInvalidated).toBe(true);
    } finally {
      queryClient.clear();
    }
  });

  it('renders unified compact summary with profile metadata, traffic KPI, paired IP activity entries, and Online IPs multi-chips without duplicate cards', async () => {
    const secondSub: Schemas['SubscriptionDTO'] = {
      ...sampleSub,
      id: 22,
      name: 'phone-travel',
      xray_email: 'alice.ops/phone-travel',
      connected_ip: '198.51.100.12, 203.0.113.5, 2001:db8::7, 2001:db8::8',
    };
    const detail = makeUserDetail({
      subscriptions_count: 2,
      active_subscriptions_count: 2,
      subscriptions: [sampleSub, secondSub],
    });
    vi.spyOn(usersApi, 'get').mockResolvedValue(detail);

    renderDetail('/users/1');

    const summary = await screen.findByTestId('user-detail-summary');
    expect(within(summary).getByText('Alice Vance')).toBeInTheDocument();
    expect(within(summary).getByText('@100020003')).toBeInTheDocument();
    expect(within(summary).getByText('Primary SRE account')).toBeInTheDocument();
    expect(within(summary).getByText('2 / 2 active')).toBeInTheDocument();
    expect(within(summary).queryByTestId('user-ip-activity-trigger')).not.toBeInTheDocument();

    const ipLog = within(summary).getByTestId('user-ip-activity-log');
    expect(within(ipLog).getByText('5 active')).toBeInTheDocument();

    const entries = within(ipLog).getAllByTestId('user-ip-activity-entry');
    expect(entries).toHaveLength(5);
    expect(entries[0]).toHaveTextContent('192.0.2.84');
    expect(entries[0]).toHaveTextContent('laptop-main');
    expect(entries[1]).toHaveTextContent('198.51.100.12');
    expect(entries[1]).toHaveTextContent('phone-travel');

    const table = screen.getByRole('table');
    expect(within(table).getByRole('columnheader', { name: 'Online IPs' })).toBeInTheDocument();
    const phoneRow = within(table).getByText('phone-travel').closest('tr')!;
    expect(within(phoneRow).getAllByTestId('online-ip-chip')).toHaveLength(3);
    expect(within(phoneRow).getByTestId('online-ips-overflow')).toHaveTextContent('+1');
  });

  it('renders clean Offline empty state in summary IP Activity when user has no active IPs', async () => {
    const offlineDetail = makeUserDetail({
      connected_ip: null,
      subscriptions: [{ ...sampleSub, connected_ip: null }],
    });
    vi.spyOn(usersApi, 'get').mockResolvedValue(offlineDetail);

    renderDetail('/users/1');

    const ipLog = await screen.findByTestId('user-ip-activity-log');
    expect(within(ipLog).getByText('Offline')).toBeInTheDocument();
    expect(within(ipLog).getByText('No active IP connections observed.')).toBeInTheDocument();
  });

  it('opens Delivery Drawer when clicking an owned subscription row', async () => {
    const user = userEvent.setup({ delay: null });
    vi.spyOn(usersApi, 'get').mockResolvedValue(makeUserDetail());
    vi.spyOn(subscriptionsApi, 'get').mockResolvedValue(sampleSub);
    vi.spyOn(subscriptionsApi, 'links').mockResolvedValue({
      sub_url: 'https://sub.example.com/sub/tok_21',
      qr_svg: '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 4 4"><rect width="4" height="4"/></svg>',
      formats: {
        vless: 'vless://example',
        singbox: 'https://sub.example.com/sub/tok_21?format=singbox',
        clash: 'https://sub.example.com/sub/tok_21?format=clash',
        html: 'https://sub.example.com/sub/tok_21?format=html',
        json: 'https://sub.example.com/sub/tok_21?format=json',
      },
    });

    renderDetail('/users/1');

    const table = await screen.findByRole('table');
    const row = within(table).getByText('laptop-main').closest('tr')!;
    await user.click(within(row).getByText('laptop-main'));

    expect(await screen.findByText('Delivery & QR · laptop-main')).toBeInTheDocument();
  });
});
