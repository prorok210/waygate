import { queryOptions } from '@tanstack/react-query';
import { apiClient, triStatePatch } from '@/api/client';
import type { RequestOptions } from '@/api/client';
import type {
  CreateMirrorRequest,
  MirrorDTO,
  MirrorListResponse,
  MirrorPreflightRequest,
  MirrorPreflightResult,
  OKResponse,
  UpdateMirrorRequest,
} from '@/api/types';
import { createQueryKeys } from '@/common/queryKeys';

const keys = createQueryKeys('mirrors');

export const mirrorsKeys = {
  all: () => keys.all,
  list: (nodeId?: number) => (nodeId !== undefined ? ([...keys.all, 'node', nodeId] as const) : keys.all),
  detail: (id: number) => keys.of(id),
};

export const mirrorsApi = {
  list: (nodeId?: number, options?: RequestOptions) =>
    apiClient.get<MirrorListResponse>(
      nodeId !== undefined
        ? `/api/v1/mirrors?node_id=${encodeURIComponent(String(nodeId))}`
        : '/api/v1/mirrors',
      options,
    ),
  get: (id: number, options?: RequestOptions) => apiClient.get<MirrorDTO>(`/api/v1/mirrors/${id}`, options),
  preflight: (body: MirrorPreflightRequest) =>
    apiClient.post<MirrorPreflightResult>('/api/v1/mirrors/preflight', body),
  create: (body: CreateMirrorRequest) => apiClient.post<MirrorDTO>('/api/v1/mirrors', body),
  patch: (id: number, patch: UpdateMirrorRequest) =>
    apiClient.patch<MirrorDTO>(`/api/v1/mirrors/${id}`, triStatePatch(patch)),
  remove: (id: number, cleanupDns = false) =>
    apiClient.delete<OKResponse>(`/api/v1/mirrors/${id}${cleanupDns ? '?cleanup_dns=true' : ''}`),
  check: (id: number) => apiClient.post<MirrorDTO>(`/api/v1/mirrors/${id}/check`, {}),
  renew: (id: number) => apiClient.post<MirrorDTO>(`/api/v1/mirrors/${id}/renew`, {}),
};

export const mirrorsQueries = {
  all: keys.all,
  list: (nodeId?: number) =>
    queryOptions({
      queryKey: mirrorsKeys.list(nodeId),
      queryFn: ({ signal }) => mirrorsApi.list(nodeId, { signal }),
    }),
};
