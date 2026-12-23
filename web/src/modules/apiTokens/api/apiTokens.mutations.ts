import { mutationOptions } from '@tanstack/react-query';
import type { Schemas } from '@/api/types';
import { apiTokensApi } from './apiTokens.queries';

export const apiTokensMutations = {
  create: () =>
    mutationOptions({
      mutationFn: (body: Schemas['CreateAPITokenRequest']) => apiTokensApi.create(body),
    }),
  revoke: () =>
    mutationOptions({
      mutationFn: (id: number) => apiTokensApi.revoke(id),
    }),
};
