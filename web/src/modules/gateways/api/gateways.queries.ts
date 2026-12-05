import { queryOptions } from '@tanstack/react-query';
import { apiClient, triStatePatch } from '@/api/client';
import type { RequestOptions } from '@/api/client';
import type {
  CreateGatewayRequest,
  GatewayDTO,
  GatewayListResponse,
  OKResponse,
  PatchGatewayRequest,
  ProbeGatewayRequest,
  ProbeRawGatewayRequest,
  ProbeResultDTO,
} from '@/api/types';
import { createQueryKeys } from '@/common/queryKeys';

const keys = createQueryKeys('gateways');

export const gatewaysKeys = {
  all: () => keys.all,
  detail: (id: number) => keys.of(id),
};

export const gatewaysApi = {
  list: (options?: RequestOptions) => apiClient.get<GatewayListResponse>('/api/v1/gateways', options),
  get: (id: number, options?: RequestOptions) => apiClient.get<GatewayDTO>(`/api/v1/gateways/${id}`, options),
  create: (body: CreateGatewayRequest) => apiClient.post<GatewayDTO>('/api/v1/gateways', body),
  patch: (id: number, patch: PatchGatewayRequest) =>
    apiClient.patch<GatewayDTO>(`/api/v1/gateways/${id}`, triStatePatch(patch)),
  remove: (id: number) => apiClient.delete<OKResponse>(`/api/v1/gateways/${id}`),
  probe: (id: number, body?: ProbeGatewayRequest) =>
    apiClient.post<ProbeResultDTO>(`/api/v1/gateways/${id}/probe`, body ?? {}),
  probeRaw: (body: ProbeRawGatewayRequest) => apiClient.post<ProbeResultDTO>('/api/v1/gateways/probe', body),
};

export const gatewaysQueries = {
  all: keys.all,
  list: () =>
    queryOptions({
      queryKey: gatewaysKeys.all(),
      queryFn: ({ signal }) => gatewaysApi.list({ signal }),
    }),
  detail: (id: number) =>
    queryOptions({
      queryKey: gatewaysKeys.detail(id),
      queryFn: ({ signal }) => gatewaysApi.get(id, { signal }),
    }),
};
