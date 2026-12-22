import { mutationOptions, queryOptions } from '@tanstack/react-query';
import { clusterKeys } from '@/api/queryKeys';
import { clusterApi } from './cluster.api';

export { clusterKeys };

export const clusterQueries = {
  all: clusterKeys.all(),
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
