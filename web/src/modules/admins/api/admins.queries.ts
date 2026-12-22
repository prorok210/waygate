import { queryOptions } from '@tanstack/react-query';
import { apiClient } from '@/api/client';
import type { RequestOptions } from '@/api/client';
import type {
  AdminDTO,
  AdminListResponse,
  CreateAdminRequest,
  OKResponse,
  ResetAdminPasswordRequest,
  UpdateAdminRoleRequest,
} from '@/api/types';
import { createQueryKeys } from '@/common/queryKeys';

const keys = createQueryKeys('admins');

export const adminsKeys = {
  all: () => keys.all,
};

export const adminsApi = {
  list: (options?: RequestOptions) => apiClient.get<AdminListResponse>('/api/v1/admins', options),
  create: (body: CreateAdminRequest) => apiClient.post<AdminDTO>('/api/v1/admins', body),
  updateRole: (id: number, body: UpdateAdminRoleRequest) =>
    apiClient.patch<AdminDTO>(`/api/v1/admins/${id}`, body),
  remove: (id: number) => apiClient.delete<OKResponse>(`/api/v1/admins/${id}`),
  resetPassword: (id: number, body: ResetAdminPasswordRequest) =>
    apiClient.post<OKResponse>(`/api/v1/admins/${id}/reset-password`, body),
};

export const adminsQueries = {
  all: keys.all,
  list: () =>
    queryOptions({
      queryKey: adminsKeys.all(),
      queryFn: ({ signal }) => adminsApi.list({ signal }),
    }),
};
