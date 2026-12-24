import { queryOptions } from '@tanstack/react-query';
import { openapiClient, triStatePatch, unwrapOpenApi } from '@/api/client';
import type { RequestOptions } from '@/api/client';
import { usersKeys, type IPHistoryListParams, type UsersListParams } from '@/api/queryKeys';
import type { Schemas } from '@/api/types';

export { usersKeys, type IPHistoryListParams, type UsersListParams };

export const usersApi = {
  list: (params?: UsersListParams, options?: RequestOptions) =>
    unwrapOpenApi(
      openapiClient.GET('/api/v1/users', {
        ...options,
        params: params
          ? {
              query: params as {
                status?: 'active' | 'disabled';
                q?: string;
                search?: string;
                limit?: number;
                offset?: number;
              },
            }
          : undefined,
      }),
    ),
  get: (id: number, options?: RequestOptions) =>
    unwrapOpenApi(openapiClient.GET('/api/v1/users/{id}', { ...options, params: { path: { id } } })),
  create: (body: Schemas['CreateUserRequest']) =>
    unwrapOpenApi(openapiClient.POST('/api/v1/users', { body })),
  patch: (id: number, patch: Schemas['PatchUserRequest']) =>
    unwrapOpenApi(
      openapiClient.PATCH('/api/v1/users/{id}', { params: { path: { id } }, body: triStatePatch(patch) }),
    ),
  remove: (id: number) =>
    unwrapOpenApi(openapiClient.DELETE('/api/v1/users/{id}', { params: { path: { id } } })),
  ipHistory: (id: number, params?: IPHistoryListParams, options?: RequestOptions) =>
    unwrapOpenApi(
      openapiClient.GET('/api/v1/users/{id}/ip-history', {
        ...options,
        params: {
          path: { id },
          query: params,
        },
      }),
    ),
};

export const usersQueries = {
  all: usersKeys.root(),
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
  ipHistory: (id: number, params?: IPHistoryListParams) =>
    queryOptions({
      queryKey: usersKeys.ipHistory(id, params),
      queryFn: ({ signal }) => usersApi.ipHistory(id, params, { signal }),
    }),
};
