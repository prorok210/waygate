import { queryOptions } from '@tanstack/react-query';
import { openapiClient, triStatePatch, unwrapOpenApi } from '@/api/client';
import type { RequestOptions } from '@/api/client';
import { chainsKeys } from '@/api/queryKeys';
import type { Schemas } from '@/api/types';

export { chainsKeys };

export const chainsApi = {
  list: (options?: RequestOptions) => unwrapOpenApi(openapiClient.GET('/api/v1/chains', options)),
  get: (id: number, options?: RequestOptions) =>
    unwrapOpenApi(openapiClient.GET('/api/v1/chains/{id}', { ...options, params: { path: { id } } })),
  create: (body: Schemas['CreateChainRequest']) =>
    unwrapOpenApi(openapiClient.POST('/api/v1/chains', { body })),
  patch: (id: number, patch: Schemas['PatchChainRequest']) =>
    unwrapOpenApi(
      openapiClient.PATCH('/api/v1/chains/{id}', { params: { path: { id } }, body: triStatePatch(patch) }),
    ),
  remove: (id: number) =>
    unwrapOpenApi(openapiClient.DELETE('/api/v1/chains/{id}', { params: { path: { id } } })),
  probe: (id: number, body?: Schemas['ProbeChainRequest']) =>
    unwrapOpenApi(
      openapiClient.POST('/api/v1/chains/{id}/probe', { params: { path: { id } }, body: body ?? {} }),
    ),
};

export const chainsQueries = {
  all: chainsKeys.all(),
  list: () =>
    queryOptions({
      queryKey: chainsKeys.all(),
      queryFn: ({ signal }) => chainsApi.list({ signal }),
    }),
  detail: (id: number) =>
    queryOptions({
      queryKey: chainsKeys.detail(id),
      queryFn: ({ signal }) => chainsApi.get(id, { signal }),
    }),
};
