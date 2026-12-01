import { queryOptions } from '@tanstack/react-query';
import { apiClient } from '@/api/client';
import type { RequestOptions } from '@/api/client';
import { toQueryString } from '@/api/queryString';
import type { AuditListResponse } from '@/api/types';
import { createQueryKeys } from '@/common/queryKeys';

const keys = createQueryKeys('audit');

export interface AuditListParams {
  actor?: string;
  action?: string;
  target_kind?: string;
  target_id?: string;
  limit?: number;
  offset?: number;
}

export const auditKeys = {
  all: () => keys.all,
  list: (params?: AuditListParams) => keys.of(params ?? {}),
};

export const auditApi = {
  list: (params?: AuditListParams, options?: RequestOptions) =>
    apiClient.get<AuditListResponse>(`/api/v1/audit${toQueryString({ ...params })}`, options),
};

export const auditQueries = {
  all: keys.all,
  list: (params?: AuditListParams) =>
    queryOptions({
      queryKey: auditKeys.list(params),
      queryFn: ({ signal }) => auditApi.list(params, { signal }),
    }),
};
