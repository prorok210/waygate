import { mutationOptions, queryOptions } from '@tanstack/react-query';
import { createQueryKeys } from '@/common/queryKeys';
import { clusterApi } from './cluster.api';

const keys = createQueryKeys('cluster');

export const clusterKeys = {
  all: () => keys.all,
  pending: () => [...keys.all, 'pending'] as const,
};

export const clusterQueries = {
  all: keys.all,
  pending: () =>
    queryOptions({
      queryKey: clusterKeys.pending(),
      queryFn: ({ signal }) => clusterApi.pending({ signal }),
    }),
};

export const clusterMutations = {
  apply: () =>
    mutationOptions({
      mutationFn: () => clusterApi.apply(),
    }),
};
