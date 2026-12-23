import { type ReactNode } from 'react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { renderHook, waitFor } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { alertsKeys } from '@/modules/alerts';
import { useShellAlertsSummarySync } from '../hooks/useShellAlertsSummarySync';

function createWrapper(client: QueryClient) {
  return ({ children }: { children: ReactNode }) => (
    <QueryClientProvider client={client}>{children}</QueryClientProvider>
  );
}

describe('useShellAlertsSummarySync', () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('does not invalidate firing alerts while firingCount is null (still loading)', async () => {
    vi.spyOn(globalThis, 'fetch').mockResolvedValue(
      new Response(JSON.stringify({ active_alerts_count: 3 }), {
        status: 200,
        headers: { 'Content-Type': 'application/json' },
      }),
    );
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    const invalidateSpy = vi.spyOn(client, 'invalidateQueries');

    renderHook(() => useShellAlertsSummarySync(true, null), { wrapper: createWrapper(client) });

    await waitFor(() => {
      expect(client.getQueryState(['metrics', 'summary'])?.status).toBe('success');
    });
    expect(invalidateSpy).not.toHaveBeenCalled();
  });

  it('invalidates firing alerts and mutes when loaded firingCount differs from summary count', async () => {
    vi.spyOn(globalThis, 'fetch').mockResolvedValue(
      new Response(JSON.stringify({ active_alerts_count: 2 }), {
        status: 200,
        headers: { 'Content-Type': 'application/json' },
      }),
    );
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    const invalidateSpy = vi.spyOn(client, 'invalidateQueries');

    renderHook(() => useShellAlertsSummarySync(true, 0), { wrapper: createWrapper(client) });

    await waitFor(() => {
      expect(invalidateSpy).toHaveBeenCalledWith({
        queryKey: alertsKeys.events({ state: 'firing', limit: 50 }),
      });
      expect(invalidateSpy).toHaveBeenCalledWith({
        queryKey: alertsKeys.mutes(),
      });
    });
  });

  it('does not invalidate when loaded firingCount matches summary count', async () => {
    vi.spyOn(globalThis, 'fetch').mockResolvedValue(
      new Response(JSON.stringify({ active_alerts_count: 2 }), {
        status: 200,
        headers: { 'Content-Type': 'application/json' },
      }),
    );
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    const invalidateSpy = vi.spyOn(client, 'invalidateQueries');

    renderHook(() => useShellAlertsSummarySync(true, 2), { wrapper: createWrapper(client) });

    await waitFor(() => {
      expect(client.getQueryState(['metrics', 'summary'])?.status).toBe('success');
    });
    expect(invalidateSpy).not.toHaveBeenCalled();
  });
});
