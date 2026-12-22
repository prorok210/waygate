import { queryOptions } from '@tanstack/react-query';
import { openapiClient, unwrapOpenApi } from '@/api/client';
import type { RequestOptions } from '@/api/client';
import { adminsKeys } from '@/api/queryKeys';
import type { CreateAdminRequest, ResetAdminPasswordRequest, UpdateAdminRoleRequest } from '@/api/types';

export { adminsKeys };

export const adminsApi = {
  list: (options?: RequestOptions) => unwrapOpenApi(openapiClient.GET('/api/v1/admins', options)),
  create: (body: CreateAdminRequest) => unwrapOpenApi(openapiClient.POST('/api/v1/admins', { body })),
  updateRole: (id: number, body: UpdateAdminRoleRequest) =>
    unwrapOpenApi(openapiClient.PATCH('/api/v1/admins/{id}', { params: { path: { id } }, body })),
  remove: (id: number) =>
    unwrapOpenApi(openapiClient.DELETE('/api/v1/admins/{id}', { params: { path: { id } } })),
  resetPassword: (id: number, body: ResetAdminPasswordRequest) =>
    unwrapOpenApi(
      openapiClient.POST('/api/v1/admins/{id}/reset-password', { params: { path: { id } }, body }),
    ),
};

export const adminsQueries = {
  all: adminsKeys.all(),
  list: () =>
    queryOptions({
      queryKey: adminsKeys.all(),
      queryFn: ({ signal }) => adminsApi.list({ signal }),
    }),
};
