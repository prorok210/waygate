import { mutationOptions } from '@tanstack/react-query';
import type { LoginRequest, TOTPVerifyRequest } from '@/api/types';
import { authApi } from './auth.queries';

export const authMutations = {
  login: () =>
    mutationOptions({
      mutationFn: (body: LoginRequest) => authApi.login(body),
    }),
  verifyTotp: () =>
    mutationOptions({
      mutationFn: (body: TOTPVerifyRequest) => authApi.verifyTotp(body),
    }),
  logout: () =>
    mutationOptions({
      mutationFn: () => authApi.logout(),
    }),
};
