import { queryOptions } from '@tanstack/react-query';
import { openapiClient, unwrapOpenApi } from '@/api/client';
import type { RequestOptions } from '@/api/client';
import { adminsKeys } from '@/api/queryKeys';
import type { Schemas } from '@/api/types';

export { adminsKeys };

export const adminsApi = {
  list: (options?: RequestOptions) => unwrapOpenApi(openapiClient.GET('/api/v1/admins', options)),
  create: (body: Schemas['CreateAdminRequest']) =>
    unwrapOpenApi(openapiClient.POST('/api/v1/admins', { body })),
  updateRole: (id: number, body: Schemas['UpdateAdminRoleRequest']) =>
    unwrapOpenApi(openapiClient.PATCH('/api/v1/admins/{id}', { params: { path: { id } }, body })),
  remove: (id: number) =>
    unwrapOpenApi(openapiClient.DELETE('/api/v1/admins/{id}', { params: { path: { id } } })),
  resetPassword: (id: number, body: Schemas['ResetAdminPasswordRequest']) =>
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
