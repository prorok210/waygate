import { mutationOptions } from '@tanstack/react-query';
import type { ChangePasswordRequest, TOTPDisableRequest, TOTPEnableRequest } from '@/api/types';
import { accountApi } from './account.queries';

export const accountMutations = {
  setupTotp: () =>
    mutationOptions({
      mutationFn: () => accountApi.setupTotp(),
    }),
  enableTotp: () =>
    mutationOptions({
      mutationFn: (body: TOTPEnableRequest) => accountApi.enableTotp(body),
    }),
  disableTotp: () =>
    mutationOptions({
      mutationFn: (body: TOTPDisableRequest) => accountApi.disableTotp(body),
    }),
  changePassword: () =>
    mutationOptions({
      mutationFn: (body: ChangePasswordRequest) => accountApi.changePassword(body),
    }),
  revokeSession: () =>
    mutationOptions({
      mutationFn: (id: string) => accountApi.revokeSession(id),
    }),
  revokeOtherSessions: () =>
    mutationOptions({
      mutationFn: () => accountApi.revokeOtherSessions(),
    }),
};
