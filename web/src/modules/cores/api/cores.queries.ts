import { queryOptions } from '@tanstack/react-query';
import { apiClient } from '@/api/client';
import type { RequestOptions } from '@/api/client';
import type { CoreSpecListResponse } from '@/api/types';
import { createQueryKeys } from '@/common/queryKeys';

const keys = createQueryKeys('cores');

export const coresKeys = {
  all: () => keys.all,
};

export const coresApi = {
  list: (options?: RequestOptions) => apiClient.get<CoreSpecListResponse>('/api/v1/cores', options),
};

export const coresQueries = {
  all: keys.all,
  list: () =>
    queryOptions({
      queryKey: coresKeys.all(),
      queryFn: ({ signal }) => coresApi.list({ signal }),
    }),
};
