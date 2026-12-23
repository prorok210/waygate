import { mutationOptions } from '@tanstack/react-query';
import type { Schemas } from '@/api/types';
import { accountApi } from './account.queries';

export const accountMutations = {
  setupTotp: () =>
    mutationOptions({
      mutationFn: () => accountApi.setupTotp(),
    }),
  enableTotp: () =>
    mutationOptions({
      mutationFn: (body: Schemas['TOTPEnableRequest']) => accountApi.enableTotp(body),
    }),
  disableTotp: () =>
    mutationOptions({
      mutationFn: (body: Schemas['TOTPDisableRequest']) => accountApi.disableTotp(body),
    }),
  regenerateRecoveryCodes: () =>
    mutationOptions({
      mutationFn: () => accountApi.regenerateRecoveryCodes(),
    }),
  changePassword: () =>
    mutationOptions({
      mutationFn: (body: Schemas['ChangePasswordRequest']) => accountApi.changePassword(body),
    }),
  revokeSession: () =>
    mutationOptions({
      mutationFn: (id: string) => accountApi.revokeSession(id),
    }),
  revokeOtherSessions: () =>
    mutationOptions({
      mutationFn: () => accountApi.revokeOtherSessions(),
    }),
  deletePasskey: () =>
    mutationOptions({
      mutationFn: (id: number) => accountApi.deletePasskey(id),
    }),
};
