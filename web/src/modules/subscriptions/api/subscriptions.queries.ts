import { queryOptions } from '@tanstack/react-query';
import { openapiClient, triStatePatch, unwrapOpenApi } from '@/api/client';
import type { RequestOptions } from '@/api/client';
import { subscriptionsKeys, type IPHistoryListParams, type SubscriptionsListParams } from '@/api/queryKeys';
import type { Schemas } from '@/api/types';

export { subscriptionsKeys, type IPHistoryListParams, type SubscriptionsListParams };

export const subscriptionsApi = {
  list: (params?: SubscriptionsListParams, options?: RequestOptions) =>
    unwrapOpenApi(
      openapiClient.GET('/api/v1/subscriptions', {
        ...options,
        params: params
          ? {
              query: params as {
                user_id?: number;
                status?: 'active' | 'disabled' | 'limited' | 'expired';
                q?: string;
                limit?: number;
                offset?: number;
              },
            }
          : undefined,
      }),
    ),
  get: (id: number, options?: RequestOptions) =>
    unwrapOpenApi(openapiClient.GET('/api/v1/subscriptions/{id}', { ...options, params: { path: { id } } })),
  create: (body: Schemas['CreateSubscriptionRequest']) =>
    unwrapOpenApi(openapiClient.POST('/api/v1/subscriptions', { body })),
  patch: (id: number, patch: Schemas['PatchSubscriptionRequest']) =>
    unwrapOpenApi(
      openapiClient.PATCH('/api/v1/subscriptions/{id}', {
        params: { path: { id } },
        body: triStatePatch(patch),
      }),
    ),
  remove: (id: number) =>
    unwrapOpenApi(openapiClient.DELETE('/api/v1/subscriptions/{id}', { params: { path: { id } } })),
  rotateToken: (id: number, body?: Schemas['RotateSubscriptionTokenRequest']) =>
    unwrapOpenApi(
      openapiClient.POST('/api/v1/subscriptions/{id}/rotate-token', {
        params: { path: { id } },
        body,
      }),
    ),
  links: (id: number, options?: RequestOptions) =>
    unwrapOpenApi(
      openapiClient.GET('/api/v1/subscriptions/{id}/subscription', {
        ...options,
        params: { path: { id } },
      }),
    ),
  ipHistory: (id: number, params?: IPHistoryListParams, options?: RequestOptions) =>
    unwrapOpenApi(
      openapiClient.GET('/api/v1/subscriptions/{id}/ip-history', {
        ...options,
        params: {
          path: { id },
          query: params,
        },
      }),
    ),
};

export const subscriptionsQueries = {
  all: subscriptionsKeys.all(),
  list: (params?: SubscriptionsListParams) =>
    queryOptions({
      queryKey: subscriptionsKeys.list(params),
      queryFn: ({ signal }) => subscriptionsApi.list(params, { signal }),
    }),
  detail: (id: number) =>
    queryOptions({
      queryKey: subscriptionsKeys.detail(id),
      queryFn: ({ signal }) => subscriptionsApi.get(id, { signal }),
    }),
  links: (id: number) =>
    queryOptions({
      queryKey: subscriptionsKeys.links(id),
      queryFn: ({ signal }) => subscriptionsApi.links(id, { signal }),
    }),
  ipHistory: (id: number, params?: IPHistoryListParams) =>
    queryOptions({
      queryKey: subscriptionsKeys.ipHistory(id, params),
      queryFn: ({ signal }) => subscriptionsApi.ipHistory(id, params, { signal }),
    }),
};
