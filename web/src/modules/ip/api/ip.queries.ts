import { queryOptions } from '@tanstack/react-query';
import { openapiClient, unwrapOpenApi } from '@/api/client';
import type { RequestOptions } from '@/api/client';
import { ipKeys, type IPListParams } from '@/api/queryKeys';
import type { RunIPChecksRequest } from '@/api/types';

export { ipKeys, type IPListParams };

export const ipApi = {
  listChecks: (params?: IPListParams, options?: RequestOptions) =>
    unwrapOpenApi(
      openapiClient.GET('/api/v1/ip/checks', {
        ...options,
        params: params ? { query: params } : undefined,
      }),
    ),
  runChecks: (body?: RunIPChecksRequest) =>
    unwrapOpenApi(openapiClient.POST('/api/v1/ip/checks/run', { body: body ?? {} })),
};

export const ipQueries = {
  all: ipKeys.all(),
  checks: (params?: IPListParams) =>
    queryOptions({
      queryKey: ipKeys.checks(params),
      queryFn: ({ signal }) => ipApi.listChecks(params, { signal }),
    }),
};
