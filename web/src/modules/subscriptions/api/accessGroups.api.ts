import { queryOptions } from '@tanstack/react-query';
import { openapiClient, unwrapOpenApi } from '@/api/client';
import type { RequestOptions } from '@/api/client';
import { accessGroupsKeys, subscriptionsKeys } from '@/api/queryKeys';
import type { Schemas } from '@/api/types';

export const accessGroupsApi = {
  list: (options?: RequestOptions) => unwrapOpenApi(openapiClient.GET('/api/v1/access-groups', options)),
  get: (id: number, options?: RequestOptions) =>
    unwrapOpenApi(openapiClient.GET('/api/v1/access-groups/{id}', { ...options, params: { path: { id } } })),
  create: (body: Schemas['CreateAccessGroupRequest']) =>
    unwrapOpenApi(openapiClient.POST('/api/v1/access-groups', { body })),
  patch: (id: number, body: Schemas['PatchAccessGroupRequest']) =>
    unwrapOpenApi(
      openapiClient.PATCH('/api/v1/access-groups/{id}', {
        params: { path: { id } },
        body,
      }),
    ),
  remove: (id: number) =>
    unwrapOpenApi(openapiClient.DELETE('/api/v1/access-groups/{id}', { params: { path: { id } } })),
};

export const accessGroupsQueries = {
  all: accessGroupsKeys.all(),
  list: () =>
    queryOptions({
      queryKey: accessGroupsKeys.all(),
      queryFn: ({ signal }) => accessGroupsApi.list({ signal }),
    }),
};

export const subscriptionDevicesApi = {
  list: (subscriptionId: number, options?: RequestOptions) =>
    unwrapOpenApi(
      openapiClient.GET('/api/v1/subscriptions/{id}/devices', {
        ...options,
        params: { path: { id: subscriptionId } },
      }),
    ),
  remove: (subscriptionId: number, deviceId: number) =>
    unwrapOpenApi(
      openapiClient.DELETE('/api/v1/subscriptions/{id}/devices/{deviceId}', {
        params: { path: { id: subscriptionId, deviceId } },
      }),
    ),
};

export const subscriptionDevicesQueries = {
  list: (subscriptionId: number) =>
    queryOptions({
      queryKey: subscriptionsKeys.devices(subscriptionId),
      queryFn: ({ signal }) => subscriptionDevicesApi.list(subscriptionId, { signal }),
    }),
};

export const subscriptionsBulkApi = {
  apply: (body: Schemas['BulkSubscriptionsRequest']) =>
    unwrapOpenApi(openapiClient.POST('/api/v1/subscriptions/bulk', { body })),
};
