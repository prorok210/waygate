import { queryOptions } from '@tanstack/react-query';
import { openapiClient, unwrapOpenApi } from '@/api/client';
import type { RequestOptions } from '@/api/client';
import { coresKeys } from '@/api/queryKeys';

export { coresKeys };

export const coresApi = {
  list: (options?: RequestOptions) => unwrapOpenApi(openapiClient.GET('/api/v1/cores', options)),
};

export const coresQueries = {
  all: coresKeys.all(),
  list: () =>
    queryOptions({
      queryKey: coresKeys.all(),
      queryFn: ({ signal }) => coresApi.list({ signal }),
    }),
};
