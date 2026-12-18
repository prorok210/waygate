import { apiClient, type RequestOptions } from '@/api/client';
import type { ClusterApplyResponse, ClusterPendingChangesResponse } from '@/api/types';

export const clusterApi = {
  pending: (options?: RequestOptions) =>
    apiClient.get<ClusterPendingChangesResponse>('/api/v1/cluster/pending', options),
  apply: () => apiClient.post<ClusterApplyResponse>('/api/v1/cluster/apply', {}),
};
