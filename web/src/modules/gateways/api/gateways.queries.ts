import { queryOptions } from '@tanstack/react-query';
import { openapiClient, triStatePatch, unwrapOpenApi } from '@/api/client';
import type { RequestOptions } from '@/api/client';
import { gatewaysKeys } from '@/api/queryKeys';
import type {
  CreateGatewayRequest,
  PatchGatewayRequest,
  ProbeGatewayRequest,
  ProbeRawGatewayRequest,
} from '@/api/types';

export { gatewaysKeys };

export const gatewaysApi = {
  list: (options?: RequestOptions) => unwrapOpenApi(openapiClient.GET('/api/v1/gateways', options)),
  get: (id: number, options?: RequestOptions) =>
    unwrapOpenApi(openapiClient.GET('/api/v1/gateways/{id}', { ...options, params: { path: { id } } })),
  create: (body: CreateGatewayRequest) => unwrapOpenApi(openapiClient.POST('/api/v1/gateways', { body })),
  patch: (id: number, patch: PatchGatewayRequest) =>
    unwrapOpenApi(
      openapiClient.PATCH('/api/v1/gateways/{id}', { params: { path: { id } }, body: triStatePatch(patch) }),
    ),
  remove: (id: number) =>
    unwrapOpenApi(openapiClient.DELETE('/api/v1/gateways/{id}', { params: { path: { id } } })),
  probe: (id: number, body?: ProbeGatewayRequest) =>
    unwrapOpenApi(
      openapiClient.POST('/api/v1/gateways/{id}/probe', { params: { path: { id } }, body: body ?? {} }),
    ),
  probeRaw: (body: ProbeRawGatewayRequest) =>
    unwrapOpenApi(openapiClient.POST('/api/v1/gateways/probe', { body })),
};

export const gatewaysQueries = {
  all: gatewaysKeys.all(),
  list: () =>
    queryOptions({
      queryKey: gatewaysKeys.all(),
      queryFn: ({ signal }) => gatewaysApi.list({ signal }),
    }),
  detail: (id: number) =>
    queryOptions({
      queryKey: gatewaysKeys.detail(id),
      queryFn: ({ signal }) => gatewaysApi.get(id, { signal }),
    }),
};
