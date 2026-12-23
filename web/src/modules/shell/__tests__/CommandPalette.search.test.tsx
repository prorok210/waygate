import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { HttpResponse, http } from 'msw';
import { afterAll, afterEach, beforeAll, describe, expect, it, vi } from 'vitest';
import { server } from '@/app/mocks/node';
import { renderWithProviders } from '@/test/testUtils';
import { CommandPalette } from '../ui/CommandPalette';

beforeAll(() => server.listen({ onUnhandledFrame: 'error' }));
afterEach(() => server.resetHandlers());
afterAll(() => server.close());

describe('CommandPalette server-side search', () => {
  it('queries /api/v1/search on input without eagerly fetching full entity tables', async () => {
    const requestedUrls: string[] = [];
    server.use(
      http.get('/api/v1/nodes', () => {
        requestedUrls.push('/api/v1/nodes');
        return HttpResponse.json({ items: [] });
      }),
      http.get('/api/v1/users', () => {
        requestedUrls.push('/api/v1/users');
        return HttpResponse.json({ items: [], total: 0 });
      }),
      http.get('/api/v1/search', ({ request }) => {
        const u = new URL(request.url);
        requestedUrls.push(`${u.pathname}${u.search}`);
        return HttpResponse.json({
          query: u.searchParams.get('q') ?? '',
          nodes: [
            {
              id: 7,
              name: 'edge-eu-search',
              endpoint: '198.51.100.77',
              core_type: 'xray',
              enabled: true,
            },
          ],
          chains: [],
          gateways: [],
          users: [],
          subscriptions: [],
        });
      }),
    );

    const user = userEvent.setup({ delay: null });
    renderWithProviders(<CommandPalette open onOpenChange={vi.fn()} adminRole="viewer" />);

    expect(requestedUrls).toEqual([]);

    await user.type(screen.getByRole('combobox'), 'edge-eu');

    await waitFor(() => {
      expect(screen.getByRole('option', { name: /edge-eu-search/i })).toBeInTheDocument();
    });
    expect(requestedUrls).not.toContain('/api/v1/nodes');
    expect(requestedUrls).not.toContain('/api/v1/users');
    expect(requestedUrls.some((u) => u.startsWith('/api/v1/search?q=edge-eu'))).toBe(true);
  });
});
