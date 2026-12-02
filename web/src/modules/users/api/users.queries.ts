import { queryOptions } from '@tanstack/react-query';
import { apiClient, triStatePatch } from '@/api/client';
import type { RequestOptions } from '@/api/client';
import { toQueryString } from '@/api/queryString';
import type {
  CreateUserRequest,
  OKResponse,
  PatchUserRequest,
  UserDTO,
  UserDetailDTO,
  UserListResponse,
} from '@/api/types';
import { createQueryKeys } from '@/common/queryKeys';

const keys = createQueryKeys('users');

export interface UsersListParams {
  status?: string;
  search?: string;
}

export const usersKeys = {
  all: (params?: UsersListParams) => keys.of(params ?? {}),
  detail: (id: number) => keys.of(id),
};

export const usersApi = {
  list: (params?: UsersListParams, options?: RequestOptions) =>
    apiClient.get<UserListResponse>(`/api/v1/users${toQueryString({ ...params })}`, options),
  get: (id: number, options?: RequestOptions) => apiClient.get<UserDetailDTO>(`/api/v1/users/${id}`, options),
  create: (body: CreateUserRequest) => apiClient.post<UserDTO>('/api/v1/users', body),
  patch: (id: number, patch: PatchUserRequest) =>
    apiClient.patch<UserDTO>(`/api/v1/users/${id}`, triStatePatch(patch)),
  remove: (id: number) => apiClient.delete<OKResponse>(`/api/v1/users/${id}`),
};

export const usersQueries = {
  all: keys.all,
  list: (params?: UsersListParams) =>
    queryOptions({
      queryKey: usersKeys.all(params),
      queryFn: ({ signal }) => usersApi.list(params, { signal }),
    }),
  detail: (id: number) =>
    queryOptions({
      queryKey: usersKeys.detail(id),
      queryFn: ({ signal }) => usersApi.get(id, { signal }),
    }),
};
