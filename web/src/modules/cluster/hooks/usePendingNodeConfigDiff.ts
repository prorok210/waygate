import { useQuery } from '@tanstack/react-query';
import { nodesKeys } from '@/api/queryKeys';
import { clusterApi } from '../api/cluster.api';

export function usePendingNodeConfigDiff(nodeId: number) {
  return useQuery({
    queryKey: nodesKeys.config(nodeId, false),
    queryFn: ({ signal }) => clusterApi.getNodeConfig(nodeId, { signal }),
    staleTime: 10_000,
    retry: false,
  });
}
