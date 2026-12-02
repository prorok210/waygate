import { queryOptions } from '@tanstack/react-query';
import { apiClient } from '@/api/client';
import type { RequestOptions } from '@/api/client';
import { toQueryString } from '@/api/queryString';
import type { MetricsSummaryResponse, MetricsTimeseriesResponse, TimeseriesRange } from '@/api/types';
import { createQueryKeys } from '@/common/queryKeys';

const keys = createQueryKeys('metrics');

export const metricsKeys = {
  all: keys.all,
  summary: () => keys.of('summary'),
  timeseries: (nodeId: number, range: TimeseriesRange) => keys.of('timeseries', nodeId, range),
};

export const metricsApi = {
  summary: (options?: RequestOptions) =>
    apiClient.get<MetricsSummaryResponse>('/api/v1/metrics/summary', options),
  timeseries: (nodeId: number, range: TimeseriesRange = '24h', options?: RequestOptions) =>
    apiClient.get<MetricsTimeseriesResponse>(
      `/api/v1/metrics/timeseries${toQueryString({ node_id: nodeId, range })}`,
      options,
    ),
};

export const metricsQueries = {
  all: keys.all,
  summary: () =>
    queryOptions({
      queryKey: metricsKeys.summary(),
      queryFn: ({ signal }) => metricsApi.summary({ signal }),
    }),
  timeseries: (nodeId: number, range: TimeseriesRange = '24h') =>
    queryOptions({
      queryKey: metricsKeys.timeseries(nodeId, range),
      queryFn: ({ signal }) => metricsApi.timeseries(nodeId, range, { signal }),
    }),
};
