import { mutationOptions } from '@tanstack/react-query';
import type { Schemas } from '@/api/types';
import { providersApi } from './providers.queries';

export const providersMutations = {
  create: () =>
    mutationOptions({
      mutationFn: (body: Schemas['CreateProviderRequest']) => providersApi.create(body),
    }),
  patch: () =>
    mutationOptions({
      mutationFn: ({ id, body }: { id: number; body: Schemas['PatchProviderRequest'] }) =>
        providersApi.patch(id, body),
    }),
  testConfig: () =>
    mutationOptions({
      mutationFn: (body: Schemas['TestProviderRequest']) => providersApi.testConfig(body),
    }),
  testById: () =>
    mutationOptions({
      mutationFn: (id: number) => providersApi.testById(id),
    }),
  remove: () =>
    mutationOptions({
      mutationFn: (id: number) => providersApi.remove(id),
    }),
};
