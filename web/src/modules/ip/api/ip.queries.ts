import { queryOptions } from '@tanstack/react-query';
import { apiClient } from '@/api/client';
import type { RequestOptions } from '@/api/client';
import { toQueryString } from '@/api/queryString';
import type { IPCheckListResponse, RunIPChecksRequest } from '@/api/types';
import { createQueryKeys } from '@/common/queryKeys';

const keys = createQueryKeys('ip');

export interface IPListParams {
  node_id?: number;
  limit?: number;
}

export const ipKeys = {
  all: () => keys.all,
  checks: (params?: IPListParams) => keys.of('checks', params ?? {}),
};

export const ipApi = {
  listChecks: (params?: IPListParams, options?: RequestOptions) =>
    apiClient.get<IPCheckListResponse>(`/api/v1/ip/checks${toQueryString({ ...params })}`, options),
  runChecks: (body?: RunIPChecksRequest) =>
    apiClient.post<IPCheckListResponse>('/api/v1/ip/checks/run', body ?? {}),
};

export const ipQueries = {
  all: keys.all,
  checks: (params?: IPListParams) =>
    queryOptions({
      queryKey: ipKeys.checks(params),
      queryFn: ({ signal }) => ipApi.listChecks(params, { signal }),
    }),
};
