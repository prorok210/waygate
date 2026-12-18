import { useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { nodesApi, nodesKeys, nodesQueries } from '../api/nodes.queries';
import type { CoreReleaseCatalogState, InstallableCoreType } from '../model/coreInstall';

export function useNodeCoreReleases(
  nodeId: number | null,
  coreType: InstallableCoreType | null,
  fallbackArch?: string,
): CoreReleaseCatalogState {
  const queryClient = useQueryClient();
  const [includePrerelease, setIncludePrerelease] = useState(false);

  const query = useQuery({
    ...nodesQueries.coreReleases(nodeId ?? 0, coreType ?? 'xray', includePrerelease),
    enabled: nodeId !== null && coreType !== null,
  });

  const refreshMutation = useMutation({
    mutationFn: () => nodesApi.listCoreReleases(nodeId!, coreType!, includePrerelease, true),
    onSuccess: (catalog) => {
      if (nodeId === null || coreType === null) return;
      queryClient.setQueryData(nodesKeys.coreReleases(nodeId, coreType, includePrerelease), catalog);
    },
  });

  return {
    items: query.data?.items ?? [],
    loading: (query.isPending && query.fetchStatus !== 'idle') || refreshMutation.isPending,
    error: query.isError || refreshMutation.isError,
    arch: query.data?.arch || fallbackArch,
    repo: query.data?.repo,
    includePrerelease,
    onIncludePrereleaseChange: (next) => {
      refreshMutation.reset();
      setIncludePrerelease(next);
    },
    onRefresh: () => {
      if (nodeId === null || coreType === null) return;
      if (query.isError) {
        refreshMutation.reset();
        void query.refetch();
        return;
      }
      refreshMutation.mutate();
    },
  };
}
