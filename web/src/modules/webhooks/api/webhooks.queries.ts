import { queryOptions } from '@tanstack/react-query';
import { openapiClient, unwrapOpenApi } from '@/api/client';
import type { RequestOptions } from '@/api/client';
import { webhooksKeys } from '@/api/queryKeys';
import type { WebhookDeliveriesListParams } from '@/api/queryKeys';
import type { Schemas } from '@/api/types';

export { webhooksKeys };

export const webhooksApi = {
  list: (options?: RequestOptions) => unwrapOpenApi(openapiClient.GET('/api/v1/webhooks', options)),
  get: (id: number, options?: RequestOptions) =>
    unwrapOpenApi(openapiClient.GET('/api/v1/webhooks/{id}', { ...options, params: { path: { id } } })),
  create: (body: Schemas['CreateEventWebhookRequest']) =>
    unwrapOpenApi(openapiClient.POST('/api/v1/webhooks', { body })),
  update: (id: number, body: Schemas['PatchEventWebhookRequest']) =>
    unwrapOpenApi(openapiClient.PATCH('/api/v1/webhooks/{id}', { params: { path: { id } }, body })),
  remove: (id: number) =>
    unwrapOpenApi(openapiClient.DELETE('/api/v1/webhooks/{id}', { params: { path: { id } } })),
  rotateSecret: (id: number) =>
    unwrapOpenApi(openapiClient.POST('/api/v1/webhooks/{id}/rotate-secret', { params: { path: { id } } })),
  sendTest: (id: number) =>
    unwrapOpenApi(openapiClient.POST('/api/v1/webhooks/{id}/test', { params: { path: { id } } })),
  listDeliveries: (id: number, params?: WebhookDeliveriesListParams, options?: RequestOptions) =>
    unwrapOpenApi(
      openapiClient.GET('/api/v1/webhooks/{id}/deliveries', {
        ...options,
        params: {
          path: { id },
          query: {
            status: params?.status,
            limit: params?.limit ?? 20,
            offset: params?.offset ?? 0,
          },
        },
      }),
    ),
};

export const webhooksQueries = {
  list: () =>
    queryOptions({
      queryKey: webhooksKeys.all(),
      queryFn: ({ signal }) => webhooksApi.list({ signal }),
    }),
  deliveries: (id: number, params?: WebhookDeliveriesListParams) =>
    queryOptions({
      queryKey: webhooksKeys.deliveries(id, params),
      queryFn: ({ signal }) => webhooksApi.listDeliveries(id, params, { signal }),
    }),
};
