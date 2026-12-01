import { queryOptions } from '@tanstack/react-query';
import { apiClient, triStatePatch } from '@/api/client';
import type { RequestOptions } from '@/api/client';
import type {
  ChainDTO,
  ChainListResponse,
  ChainProbeResultDTO,
  CreateChainRequest,
  OKResponse,
  PatchChainRequest,
  ProbeChainRequest,
} from '@/api/types';
import { createQueryKeys } from '@/common/queryKeys';

const keys = createQueryKeys('chains');

export const chainsKeys = {
  all: () => keys.all,
  detail: (id: number) => keys.of(id),
};

export const chainsApi = {
  list: (options?: RequestOptions) => apiClient.get<ChainListResponse>('/api/v1/chains', options),
  get: (id: number, options?: RequestOptions) => apiClient.get<ChainDTO>(`/api/v1/chains/${id}`, options),
  create: (body: CreateChainRequest) => apiClient.post<ChainDTO>('/api/v1/chains', body),
  patch: (id: number, patch: PatchChainRequest) =>
    apiClient.patch<ChainDTO>(`/api/v1/chains/${id}`, triStatePatch(patch)),
  remove: (id: number) => apiClient.delete<OKResponse>(`/api/v1/chains/${id}`),
  probe: (id: number, body?: ProbeChainRequest) =>
    apiClient.post<ChainProbeResultDTO>(`/api/v1/chains/${id}/probe`, body ?? {}),
};

export const chainsQueries = {
  all: keys.all,
  list: () =>
    queryOptions({
      queryKey: chainsKeys.all(),
      queryFn: ({ signal }) => chainsApi.list({ signal }),
    }),
  detail: (id: number) =>
    queryOptions({
      queryKey: chainsKeys.detail(id),
      queryFn: ({ signal }) => chainsApi.get(id, { signal }),
    }),
};
