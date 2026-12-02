import { useMutation, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '@/api/client';
import type { CreateProviderRequest, ProviderDTO } from '@/api/types';
import { providersApi, providersKeys } from '../api/providers.queries';

export function formatProviderApiError(err: unknown, fallback: string): string {
  if (err instanceof ApiError) {
    return `${err.code} (${err.status}): ${err.error}`;
  }
  return err instanceof Error ? err.message : fallback;
}

export function formatProviderRebindError(err: unknown): string {
  if (err instanceof ApiError) {
    return `${err.code}: ${err.error}`;
  }
  return err instanceof Error ? err.message : 'Rebind failed';
}

export function useCreateProviderMutation(options: {
  onSuccess: (created: ProviderDTO) => void;
  onError: (message: string) => void;
}) {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: (body: CreateProviderRequest) => providersApi.create(body),
    onSuccess: (created) => {
      void queryClient.invalidateQueries({ queryKey: providersKeys.list() });
      options.onSuccess(created);
    },
    onError: (err) => {
      options.onError(formatProviderApiError(err, 'Failed to create provider.'));
    },
  });
}

export function useDeleteProviderMutation(options: {
  onSuccess: (provider: ProviderDTO) => void;
  onConflict: (provider: ProviderDTO, errorMessage: string) => void;
  onError: (message: string) => void;
}) {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: (provider: ProviderDTO) => providersApi.remove(provider.id),
    onSuccess: (_, provider) => {
      void queryClient.invalidateQueries({ queryKey: providersKeys.list() });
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
