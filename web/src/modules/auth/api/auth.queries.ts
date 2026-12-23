import { queryOptions } from '@tanstack/react-query';
import { openapiClient, unwrapOpenApi } from '@/api/client';
import type { RequestOptions } from '@/api/client';
import { authKeys } from '@/api/queryKeys';
import type { Schemas } from '@/api/types';

export { authKeys };

export const authApi = {
  health: (options?: RequestOptions) => unwrapOpenApi(openapiClient.GET('/api/v1/health', options)),
  me: (options?: RequestOptions) => unwrapOpenApi(openapiClient.GET('/api/v1/auth/me', options)),
  login: (body: Schemas['LoginRequest']) => unwrapOpenApi(openapiClient.POST('/api/v1/auth/login', { body })),
  verifyTotp: (body: Schemas['TOTPVerifyRequest']) =>
    unwrapOpenApi(openapiClient.POST('/api/v1/auth/totp', { body })),
  logout: () => unwrapOpenApi(openapiClient.POST('/api/v1/auth/logout')),
  stepUp: (body: Schemas['StepUpRequest']) =>
    unwrapOpenApi(openapiClient.POST('/api/v1/auth/step-up', { body })),
  lockStepUp: () => unwrapOpenApi(openapiClient.POST('/api/v1/auth/step-up/lock', { body: {} })),
  setupTotp: () => unwrapOpenApi(openapiClient.POST('/api/v1/auth/totp/setup')),
  enableTotp: (body: Schemas['TOTPEnableRequest']) =>
    unwrapOpenApi(openapiClient.POST('/api/v1/auth/totp/enable', { body })),
  disableTotp: (body: Schemas['TOTPDisableRequest']) =>
    unwrapOpenApi(openapiClient.POST('/api/v1/auth/totp/disable', { body })),
  changePassword: (body: Schemas['ChangePasswordRequest']) =>
    unwrapOpenApi(openapiClient.POST('/api/v1/auth/change-password', { body })),
  listSessions: (options?: RequestOptions) =>
    unwrapOpenApi(openapiClient.GET('/api/v1/auth/sessions', options)),
  revokeSession: (id: string) =>
    unwrapOpenApi(
      openapiClient.DELETE('/api/v1/auth/sessions/{id}', { params: { path: { id: Number(id) } } }),
    ),
  revokeOtherSessions: () => unwrapOpenApi(openapiClient.POST('/api/v1/auth/sessions/revoke-others')),
  beginPasskeyLogin: () =>
    unwrapOpenApi(openapiClient.POST('/api/v1/auth/passkeys/login/begin', { body: {} })),
  finishPasskeyLogin: (body: Schemas['PasskeyAssertionFinishRequest']) =>
    unwrapOpenApi(openapiClient.POST('/api/v1/auth/passkeys/login/finish', { body })),
  beginPasskeyStepUp: () =>
    unwrapOpenApi(openapiClient.POST('/api/v1/auth/passkeys/step-up/begin', { body: {} })),
  finishPasskeyStepUp: (body: Schemas['PasskeyAssertionFinishRequest']) =>
    unwrapOpenApi(openapiClient.POST('/api/v1/auth/passkeys/step-up/finish', { body })),
};

export const authQueries = {
  health: () =>
    queryOptions({
      queryKey: authKeys.health(),
      queryFn: ({ signal }) => authApi.health({ signal }),
    }),
  me: () =>
    queryOptions({
      queryKey: authKeys.me(),
      queryFn: ({ signal }) => authApi.me({ signal }),
    }),
  sessions: () =>
    queryOptions({
      queryKey: authKeys.sessions(),
      queryFn: ({ signal }) => authApi.listSessions({ signal }),
    }),
};
