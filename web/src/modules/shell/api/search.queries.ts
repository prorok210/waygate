import { queryOptions } from '@tanstack/react-query';
import { openapiClient, unwrapOpenApi } from '@/api/client';
import type { RequestOptions } from '@/api/client';
import { searchKeys } from '@/api/queryKeys';

export const searchApi = {
  query: (q: string, limit = 8, options?: RequestOptions) =>
    unwrapOpenApi(
      openapiClient.GET('/api/v1/search', {
        ...options,
        params: { query: { q, limit } },
      }),
    ),
};

export const searchQueries = {
  entities: (q: string, limit = 8) =>
    queryOptions({
      queryKey: searchKeys.query(q, limit),
      queryFn: ({ signal }) => searchApi.query(q, limit, { signal }),
      staleTime: 15_000,
    }),
};
