import { queryOptions } from '@tanstack/react-query';
import { apiClient } from '@/api/client';
import type { RequestOptions } from '@/api/client';
import type {
  ChangePasswordRequest,
  ChangePasswordResponse,
  OKResponse,
  RevokeOtherSessionsResponse,
  SessionListResponse,
  TOTPDisableRequest,
  TOTPDisableResponse,
  TOTPEnableRequest,
  TOTPEnableResponse,
  TOTPSetupResponse,
} from '@/api/types';
import { createQueryKeys } from '@/common/queryKeys';

const keys = createQueryKeys('auth');

export const accountKeys = {
  sessions: () => keys.of('sessions'),
};

export const accountApi = {
  setupTotp: () => apiClient.post<TOTPSetupResponse>('/api/v1/auth/totp/setup'),
  enableTotp: (body: TOTPEnableRequest) =>
    apiClient.post<TOTPEnableResponse>('/api/v1/auth/totp/enable', body),
  disableTotp: (body: TOTPDisableRequest) =>
    apiClient.post<TOTPDisableResponse>('/api/v1/auth/totp/disable', body),
  changePassword: (body: ChangePasswordRequest) =>
    apiClient.post<ChangePasswordResponse>('/api/v1/auth/change-password', body),
  listSessions: (options?: RequestOptions) =>
    apiClient.get<SessionListResponse>('/api/v1/auth/sessions', options),
  revokeSession: (id: string) =>
    apiClient.delete<OKResponse>(`/api/v1/auth/sessions/${encodeURIComponent(id)}`),
  revokeOtherSessions: () =>
    apiClient.post<RevokeOtherSessionsResponse>('/api/v1/auth/sessions/revoke-others'),
};

export const accountQueries = {
  sessions: () =>
    queryOptions({
      queryKey: accountKeys.sessions(),
      queryFn: ({ signal }) => accountApi.listSessions({ signal }),
    }),
};
