import { queryOptions } from '@tanstack/react-query';
import { openapiClient, unwrapOpenApi } from '@/api/client';
import type { RequestOptions } from '@/api/client';
import { apiTokensKeys } from '@/api/queryKeys';
import type { Schemas } from '@/api/types';

export { apiTokensKeys };

export const apiTokensApi = {
  list: (options?: RequestOptions) => unwrapOpenApi(openapiClient.GET('/api/v1/api-tokens', options)),
  create: (body: Schemas['CreateAPITokenRequest']) =>
    unwrapOpenApi(openapiClient.POST('/api/v1/api-tokens', { body })),
  revoke: (id: number) =>
    unwrapOpenApi(openapiClient.DELETE('/api/v1/api-tokens/{id}', { params: { path: { id } } })),
};

export const apiTokensQueries = {
  all: apiTokensKeys.all(),
  list: () =>
    queryOptions({
      queryKey: apiTokensKeys.all(),
      queryFn: ({ signal }) => apiTokensApi.list({ signal }),
    }),
};
