import { queryOptions } from '@tanstack/react-query';
import { openapiClient, unwrapOpenApi } from '@/api/client';
import type { RequestOptions } from '@/api/client';
import { accountKeys } from '@/api/queryKeys';
import type { Schemas } from '@/api/types';

export { accountKeys };

export const accountApi = {
  setupTotp: () => unwrapOpenApi(openapiClient.POST('/api/v1/auth/totp/setup')),
  enableTotp: (body: Schemas['TOTPEnableRequest']) =>
    unwrapOpenApi(openapiClient.POST('/api/v1/auth/totp/enable', { body })),
  disableTotp: (body: Schemas['TOTPDisableRequest']) =>
    unwrapOpenApi(openapiClient.POST('/api/v1/auth/totp/disable', { body })),
  regenerateRecoveryCodes: () =>
    unwrapOpenApi(openapiClient.POST('/api/v1/auth/totp/recovery-codes/regenerate', { body: {} })),
  changePassword: (body: Schemas['ChangePasswordRequest']) =>
    unwrapOpenApi(openapiClient.POST('/api/v1/auth/change-password', { body })),
  listSessions: (options?: RequestOptions) =>
    unwrapOpenApi(openapiClient.GET('/api/v1/auth/sessions', options)),
  revokeSession: (id: string) =>
    unwrapOpenApi(
      openapiClient.DELETE('/api/v1/auth/sessions/{id}', { params: { path: { id: Number(id) } } }),
    ),
  revokeOtherSessions: () => unwrapOpenApi(openapiClient.POST('/api/v1/auth/sessions/revoke-others')),
  listPasskeys: (options?: RequestOptions) =>
    unwrapOpenApi(openapiClient.GET('/api/v1/auth/passkeys', options)),
  beginPasskeyRegister: () =>
    unwrapOpenApi(openapiClient.POST('/api/v1/auth/passkeys/register/begin', { body: {} })),
  finishPasskeyRegister: (body: Schemas['PasskeyRegisterFinishRequest']) =>
    unwrapOpenApi(openapiClient.POST('/api/v1/auth/passkeys/register/finish', { body })),
  deletePasskey: (id: number) =>
    unwrapOpenApi(openapiClient.DELETE('/api/v1/auth/passkeys/{id}', { params: { path: { id } } })),
};

export const accountQueries = {
  sessions: () =>
    queryOptions({
      queryKey: accountKeys.sessions(),
      queryFn: ({ signal }) => accountApi.listSessions({ signal }),
    }),
  passkeys: () =>
    queryOptions({
      queryKey: accountKeys.passkeys(),
      queryFn: ({ signal }) => accountApi.listPasskeys({ signal }),
    }),
};
