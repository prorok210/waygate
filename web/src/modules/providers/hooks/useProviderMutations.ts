import { useMutation, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '@/api/client';
import type {
  CreateProviderRequest,
  PatchProviderRequest,
  ProviderDTO,
  ProviderTestResponse,
  TestProviderRequest,
} from '@/api/types';
import { providersApi, providersKeys } from '../api/providers.queries';

export function formatProviderApiError(err: unknown, fallback: string): string {
  if (err instanceof ApiError) {
    return `${err.code} (${err.status}): ${err.error}`;
  }
  return err instanceof Error ? err.message : fallback;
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

export function useUpdateProviderMutation(options: {
  onSuccess: (updated: ProviderDTO) => void;
  onError: (message: string) => void;
}) {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: ({ id, body }: { id: number; body: PatchProviderRequest }) => providersApi.patch(id, body),
    onSuccess: (updated) => {
      void queryClient.invalidateQueries({ queryKey: providersKeys.list() });
      options.onSuccess(updated);
    },
    onError: (err) => {
      options.onError(formatProviderApiError(err, 'Failed to update provider.'));
    },
  });
}

export function useTestProviderConfigMutation(options?: {
  onSuccess?: (result: ProviderTestResponse) => void;
  onError?: (message: string) => void;
}) {
  return useMutation({
    mutationFn: (body: TestProviderRequest) => providersApi.testConfig(body),
    onSuccess: (result) => {
      options?.onSuccess?.(result);
    },
    onError: (err) => {
      options?.onError?.(formatProviderApiError(err, 'Connection test failed.'));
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
