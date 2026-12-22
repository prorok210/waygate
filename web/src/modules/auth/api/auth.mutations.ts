import { mutationOptions } from '@tanstack/react-query';
import type { Schemas } from '@/api/types';
import { authApi } from './auth.queries';

export const authMutations = {
  login: () =>
    mutationOptions({
      mutationFn: (body: Schemas['LoginRequest']) => authApi.login(body),
    }),
  verifyTotp: () =>
    mutationOptions({
      mutationFn: (body: Schemas['TOTPVerifyRequest']) => authApi.verifyTotp(body),
    }),
  logout: () =>
    mutationOptions({
      mutationFn: () => authApi.logout(),
    }),
};
