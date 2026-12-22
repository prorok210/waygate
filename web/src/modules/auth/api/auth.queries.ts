import { queryOptions } from '@tanstack/react-query';
import { apiClient } from '@/api/client';
import type { RequestOptions } from '@/api/client';
import type {
  ChangePasswordRequest,
  ChangePasswordResponse,
  HealthResponse,
  LoginRequest,
  LoginResponse,
  MeResponse,
  OKResponse,
  RevokeOtherSessionsResponse,
  SessionListResponse,
  StepUpRequest,
  StepUpResponse,
  TOTPDisableRequest,
  TOTPDisableResponse,
  TOTPEnableRequest,
  TOTPEnableResponse,
  TOTPSetupResponse,
  TOTPVerifyRequest,
} from '@/api/types';
import { createQueryKeys } from '@/common/queryKeys';

const keys = createQueryKeys('auth');
const healthKeys = createQueryKeys('health');

export const authKeys = {
  health: () => healthKeys.all,
  me: () => keys.of('me'),
  sessions: () => keys.of('sessions'),
};

export const authApi = {
  health: (options?: RequestOptions) => apiClient.get<HealthResponse>('/api/v1/health', options),
  me: (options?: RequestOptions) => apiClient.get<MeResponse>('/api/v1/auth/me', options),
  login: (body: LoginRequest) => apiClient.post<LoginResponse>('/api/v1/auth/login', body),
  verifyTotp: (body: TOTPVerifyRequest) => apiClient.post<LoginResponse>('/api/v1/auth/totp', body),
  logout: () => apiClient.post<OKResponse>('/api/v1/auth/logout'),
  stepUp: (body: StepUpRequest) => apiClient.post<StepUpResponse>('/api/v1/auth/step-up', body),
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
