import { queryOptions } from '@tanstack/react-query';
import { openapiClient, unwrapOpenApi } from '@/api/client';
import type { RequestOptions } from '@/api/client';
import { auditKeys, type AuditListParams } from '@/api/queryKeys';

export { auditKeys, type AuditListParams };

export const auditApi = {
  list: (params?: AuditListParams, options?: RequestOptions) =>
    unwrapOpenApi(
      openapiClient.GET('/api/v1/audit', {
        ...options,
        params: params ? { query: params } : undefined,
      }),
    ),
};

export const auditQueries = {
  all: auditKeys.all(),
  list: (params?: AuditListParams) =>
    queryOptions({
      queryKey: auditKeys.list(params),
      queryFn: ({ signal }) => auditApi.list(params, { signal }),
    }),
};
