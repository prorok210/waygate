import { mutationOptions } from '@tanstack/react-query';
import type { CreateProviderRequest } from '@/api/types';
import { providersApi } from './providers.queries';

export const providersMutations = {
  create: () =>
    mutationOptions({
      mutationFn: (body: CreateProviderRequest) => providersApi.create(body),
    }),
  remove: () =>
    mutationOptions({
      mutationFn: (id: number) => providersApi.remove(id),
    }),
};
