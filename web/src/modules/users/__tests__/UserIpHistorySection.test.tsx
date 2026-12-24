import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { I18nProvider } from '@/i18n';
import { createUser } from '@/test/testUtils';
import { usersApi } from '../api/users.queries';
import { UserIpHistorySection } from '../ui/UserIpHistorySection';

function renderSection(userId: number) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false, gcTime: 0 } } });
  return render(
    <QueryClientProvider client={qc}>
      <I18nProvider>
        <UserIpHistorySection userId={userId} />
      </I18nProvider>
    </QueryClientProvider>,
  );
}

describe('UserIpHistorySection', () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('renders user IP history entries across subscriptions', async () => {
    vi.spyOn(usersApi, 'ipHistory').mockResolvedValue({
      total: 2,
      items: [
        {
          id: 1,
          subscription_id: 11,
          subscription_name: 'phone',
          ip: '198.51.100.42',
          last_node_id: 2,
          last_node_name: 'edge-sb-1',
          first_seen_at: '2026-12-20T10:00:00Z',
          last_seen_at: '2026-12-24T12:00:00Z',
          seen_count: 9,
          online: true,
        },
        {
          id: 2,
          subscription_id: 12,
          subscription_name: 'laptop',
          ip: '203.0.113.19',
          last_node_id: 3,
          last_node_name: 'edge-xr-1',
          first_seen_at: '2026-12-18T08:00:00Z',
          last_seen_at: '2026-12-22T09:00:00Z',
          seen_count: 2,
          online: false,
        },
      ],
    });

    renderSection(1);

    expect(await screen.findByText('198.51.100.42')).toBeInTheDocument();
    expect(screen.getByText('203.0.113.19')).toBeInTheDocument();
    expect(screen.getByText('phone')).toBeInTheDocument();
    expect(screen.getByText('laptop')).toBeInTheDocument();
    expect(screen.getByText('2 recorded')).toBeInTheDocument();
  });

  it('renders empty state when user has no recorded IPs', async () => {
    vi.spyOn(usersApi, 'ipHistory').mockResolvedValue({ total: 0, items: [] });

    renderSection(3);

    expect(
      await screen.findByText('No historical client IP addresses recorded for this user yet.'),
    ).toBeInTheDocument();
  });

  it('loads additional pages when total exceeds loaded items', async () => {
    const spy = vi
      .spyOn(usersApi, 'ipHistory')
      .mockResolvedValueOnce({
        total: 2,
        items: [
          {
            id: 1,
            subscription_id: 11,
            subscription_name: 'phone',
            ip: '198.51.100.42',
            last_node_id: 2,
            last_node_name: 'edge-sb-1',
            first_seen_at: '2026-12-20T10:00:00Z',
            last_seen_at: '2026-12-24T12:00:00Z',
            seen_count: 1,
            online: true,
          },
        ],
      })
      .mockResolvedValueOnce({
        total: 2,
        items: [
          {
            id: 2,
            subscription_id: 12,
            subscription_name: 'laptop',
            ip: '203.0.113.19',
            last_node_id: 3,
            last_node_name: 'edge-xr-1',
            first_seen_at: '2026-12-18T08:00:00Z',
            last_seen_at: '2026-12-22T09:00:00Z',
            seen_count: 1,
            online: false,
          },
        ],
      });

    const user = createUser();
    renderSection(1);
    expect(await screen.findByText('198.51.100.42')).toBeInTheDocument();
    const loadMoreBtn = screen.getByRole('button', { name: 'Load more' });
    await user.click(loadMoreBtn);
    expect(await screen.findByText('203.0.113.19')).toBeInTheDocument();
    expect(spy).toHaveBeenCalledTimes(2);
  });
});
