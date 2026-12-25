import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { I18nProvider } from '@/i18n';
import { subscriptionsApi } from '../api/subscriptions.queries';
import { SubscriptionIpHistorySection } from '../ui/SubscriptionIpHistorySection';

function renderSection(props: { subscriptionId: number | null; open: boolean }) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false, gcTime: 0 } } });
  return render(
    <QueryClientProvider client={qc}>
      <I18nProvider>
        <SubscriptionIpHistorySection {...props} />
      </I18nProvider>
    </QueryClientProvider>,
  );
}

describe('SubscriptionIpHistorySection', () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('renders persisted IP history entries with online indicator, node name, and seen count', async () => {
    vi.spyOn(subscriptionsApi, 'ipHistory').mockResolvedValue({
      total: 2,
      items: [
        {
          id: 1,
          subscription_id: 10,
          subscription_name: 'phone',
          ip: '198.51.100.72',
          last_node_id: 2,
          last_node_name: 'edge-sb-1',
          first_seen_at: '2026-12-20T10:00:00Z',
          last_seen_at: '2026-12-24T12:00:00Z',
          seen_count: 14,
          online: true,
        },
        {
          id: 2,
          subscription_id: 10,
          subscription_name: 'phone',
          ip: '2001:db8::42',
          last_node_id: null,
          last_node_name: '',
          first_seen_at: '2026-12-19T08:00:00Z',
          last_seen_at: '2026-12-21T09:30:00Z',
          seen_count: 3,
          online: false,
        },
      ],
    });

    renderSection({ subscriptionId: 10, open: true });

    expect(await screen.findByText('198.51.100.72')).toBeInTheDocument();
    expect(screen.getByText('2001:db8::42')).toBeInTheDocument();
    expect(screen.getByText('Online')).toBeInTheDocument();
    expect(screen.getByText(/edge-sb-1/)).toBeInTheDocument();
    expect(screen.getByText('Seen 14×')).toBeInTheDocument();
  });

  it('renders empty state when no IP history exists', async () => {
    vi.spyOn(subscriptionsApi, 'ipHistory').mockResolvedValue({ total: 0, items: [] });

    renderSection({ subscriptionId: 10, open: true });

    expect(await screen.findByText('No client IP addresses recorded yet.')).toBeInTheDocument();
  });
});
