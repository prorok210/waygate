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
import type { MirrorSettingsDTO, UpdateMirrorSettingsRequest } from '../model/mirrorSettings';

export type MirrorRecordDTO = MirrorDTO;
export type MirrorListWithZoneResponse = MirrorListResponse;
export type CreateMirrorPayload = CreateMirrorRequest;
export type UpdateMirrorPayload = UpdateMirrorRequest;
export type MirrorPreflightPayload = MirrorPreflightRequest;

const keys = createQueryKeys('mirrors');

export const mirrorsKeys = {
  all: () => keys.all,
  list: (nodeId?: number) => (nodeId !== undefined ? ([...keys.all, 'node', nodeId] as const) : keys.all),
  detail: (id: number) => keys.of(id),
  settings: () => [...keys.all, 'settings'] as const,
};

export const mirrorsApi = {
  list: (nodeId?: number, options?: RequestOptions) =>
    apiClient.get<MirrorListWithZoneResponse>(
      nodeId !== undefined
        ? `/api/v1/mirrors?node_id=${encodeURIComponent(String(nodeId))}`
        : '/api/v1/mirrors',
      options,
    ),
  get: (id: number, options?: RequestOptions) =>
    apiClient.get<MirrorRecordDTO>(`/api/v1/mirrors/${id}`, options),
  preflight: (body: MirrorPreflightPayload) =>
    apiClient.post<MirrorPreflightResult>('/api/v1/mirrors/preflight', body),
  create: (body: CreateMirrorPayload) => apiClient.post<MirrorRecordDTO>('/api/v1/mirrors', body),
  patch: (id: number, patch: UpdateMirrorPayload) =>
    apiClient.patch<MirrorRecordDTO>(`/api/v1/mirrors/${id}`, triStatePatch(patch)),
  remove: (id: number, cleanupDns = false) =>
    apiClient.delete<OKResponse>(`/api/v1/mirrors/${id}${cleanupDns ? '?cleanup_dns=true' : ''}`),
  check: (id: number) => apiClient.post<MirrorRecordDTO>(`/api/v1/mirrors/${id}/check`, {}),
  renew: (id: number) => apiClient.post<MirrorRecordDTO>(`/api/v1/mirrors/${id}/renew`, {}),
  getSettings: (options?: RequestOptions) =>
    apiClient.get<MirrorSettingsDTO>('/api/v1/settings/mirrors', options),
  updateSettings: (body: UpdateMirrorSettingsRequest) =>
    apiClient.put<MirrorSettingsDTO>('/api/v1/settings/mirrors', body),
};

export const mirrorsQueries = {
  all: keys.all,
  list: (nodeId?: number) =>
    queryOptions({
      queryKey: mirrorsKeys.list(nodeId),
      queryFn: ({ signal }) => mirrorsApi.list(nodeId, { signal }),
    }),
  settings: () =>
    queryOptions({
      queryKey: mirrorsKeys.settings(),
      queryFn: ({ signal }) => mirrorsApi.getSettings({ signal }),
    }),
};
