import { queryOptions } from '@tanstack/react-query';
import { openapiClient, unwrapOpenApi } from '@/api/client';
import type { RequestOptions } from '@/api/client';
import { metricsKeys } from '@/api/queryKeys';
import type { Schemas } from '@/api/types';

export { metricsKeys };

export const metricsApi = {
  summary: (options?: RequestOptions) => unwrapOpenApi(openapiClient.GET('/api/v1/metrics/summary', options)),
  timeseries: (nodeId: number, range: Schemas['TimeseriesRange'] = '24h', options?: RequestOptions) =>
    unwrapOpenApi(
      openapiClient.GET('/api/v1/metrics/timeseries', {
        ...options,
        params: { query: { node_id: nodeId, range } },
      }),
    ),
};

export const metricsQueries = {
  all: metricsKeys.all,
  summary: () =>
    queryOptions({
      queryKey: metricsKeys.summary(),
      queryFn: ({ signal }) => metricsApi.summary({ signal }),
    }),
  timeseries: (nodeId: number, range: Schemas['TimeseriesRange'] = '24h') =>
    queryOptions({
      queryKey: metricsKeys.timeseries(nodeId, range),
      queryFn: ({ signal }) => metricsApi.timeseries(nodeId, range, { signal }),
    }),
};
