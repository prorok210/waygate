import { useMutation, useQueryClient } from '@tanstack/react-query';
import type { QueryClient } from '@tanstack/react-query';
import { ApiError } from '@/api/client';
import type { Schemas } from '@/api/types';
import { providersApi, providersKeys } from '../api/providers.queries';

export function formatProviderApiError(err: unknown, fallback: string): string {
  if (err instanceof ApiError) {
    return `${err.code} (${err.status}): ${err.error}`;
  }
  return err instanceof Error ? err.message : fallback;
}

function updateCachedProviderLists(
  queryClient: QueryClient,
  updater: (items: readonly Schemas['ProviderDTO'][], categoryFilter: string) => Schemas['ProviderDTO'][],
): void {
  const entries = queryClient.getQueriesData<Schemas['ProviderListResponse']>({
    queryKey: providersKeys.lists(),
  });
  for (const [queryKey, data] of entries) {
    if (!data) continue;
    const categoryFilter = typeof queryKey[2] === 'string' ? queryKey[2] : 'all';
    queryClient.setQueryData<Schemas['ProviderListResponse']>(queryKey, {
      ...data,
      items: updater(data.items, categoryFilter),
    });
  }
}

export function updateCachedProviderTestStatus(
  queryClient: QueryClient,
  providerId: number,
  status: { ok: boolean; detail: string },
): void {
  const testedAt = new Date().toISOString();
  updateCachedProviderLists(queryClient, (items) =>
    items.map((p) =>
      p.id === providerId
        ? {
            ...p,
            last_test_ok: status.ok,
            last_test_at: testedAt,
            last_test_detail: status.detail,
          }
        : p,
    ),
  );
}

export function useCreateProviderMutation(options: {
  onSuccess: (created: Schemas['ProviderDTO']) => void;
  onError: (message: string) => void;
}) {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: (body: Schemas['CreateProviderRequest']) => providersApi.create(body),
    onSuccess: (created) => {
      updateCachedProviderLists(queryClient, (items, categoryFilter) => {
        if (categoryFilter !== 'all' && created.category !== categoryFilter) {
          return [...items];
        }
        return items.some((p) => p.id === created.id)
          ? items.map((p) => (p.id === created.id ? created : p))
          : [...items, created];
      });
      void queryClient.invalidateQueries({ queryKey: providersKeys.lists() });
      options.onSuccess(created);
    },
    onError: (err) => {
      options.onError(formatProviderApiError(err, 'Failed to create provider.'));
    },
  });
}

export function useUpdateProviderMutation(options: {
  onSuccess: (updated: Schemas['ProviderDTO']) => void;
  onError: (message: string) => void;
}) {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: ({ id, body }: { id: number; body: Schemas['PatchProviderRequest'] }) =>
      providersApi.patch(id, body),
    onSuccess: (updated) => {
      updateCachedProviderLists(queryClient, (items) =>
        items.map((p) => (p.id === updated.id ? updated : p)),
      );
      void queryClient.invalidateQueries({ queryKey: providersKeys.lists() });
      void queryClient.invalidateQueries({ queryKey: [...providersKeys.all(), 'zones', updated.id] });
      options.onSuccess(updated);
    },
    onError: (err) => {
      options.onError(formatProviderApiError(err, 'Failed to update provider.'));
    },
  });
}

export function useTestProviderConfigMutation(options?: {
  onSuccess?: (result: Schemas['ProviderTestResponse']) => void;
  onError?: (message: string) => void;
}) {
  return useMutation({
    mutationFn: (body: Schemas['TestProviderRequest']) => providersApi.testConfig(body),
    onSuccess: (result) => {
      options?.onSuccess?.(result);
    },
    onError: (err) => {
      options?.onError?.(formatProviderApiError(err, 'Connection test failed.'));
    },
  });
}

export function useDeleteProviderMutation(options: {
  onSuccess: (provider: Schemas['ProviderDTO']) => void;
  onConflict: (provider: Schemas['ProviderDTO'], errorMessage: string) => void;
  onError: (message: string) => void;
}) {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: (provider: Schemas['ProviderDTO']) => providersApi.remove(provider.id),
    onSuccess: (_, provider) => {
      updateCachedProviderLists(queryClient, (items) => items.filter((p) => p.id !== provider.id));
      void queryClient.invalidateQueries({ queryKey: providersKeys.lists() });
      options.onSuccess(provider);
    },
    onError: (err, provider) => {
      if (err instanceof ApiError && err.status === 409) {
        options.onConflict(provider, err.error);
        return;
      }
      options.onError(err instanceof Error ? err.message : 'Unable to delete provider.');
    },
  });
}
