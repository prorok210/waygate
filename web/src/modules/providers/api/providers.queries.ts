import { queryOptions } from '@tanstack/react-query';
import { apiClient } from '@/api/client';
import type { RequestOptions } from '@/api/client';
import { toQueryString } from '@/api/queryString';
import type {
  CreateProviderRequest,
  ListProviderZonesRequest,
  OKResponse,
  PatchProviderRequest,
  ProviderCatalogResponse,
  ProviderCategory,
  ProviderDTO,
  ProviderListResponse,
  ProviderServersResponse,
  ProviderTestResponse,
  ProviderZonesResponse,
  TestProviderRequest,
} from '@/api/types';
import { createQueryKeys } from '@/common/queryKeys';

const keys = createQueryKeys('providers');

export const providersKeys = {
  all: () => keys.all,
  catalog: (category?: ProviderCategory) => keys.of('catalog', category ?? 'all'),
  lists: () => keys.of('list'),
  list: (category?: ProviderCategory) => keys.of('list', category ?? 'all'),
  serversAll: () => keys.of('servers'),
  servers: (id: number) => keys.of('servers', id),
};

export const providersApi = {
  catalog: (category?: ProviderCategory, options?: RequestOptions) =>
    apiClient.get<ProviderCatalogResponse>(
      `/api/v1/providers/catalog${toQueryString({ category })}`,
      options,
    ),
  list: (category?: ProviderCategory, options?: RequestOptions) =>
    apiClient.get<ProviderListResponse>(`/api/v1/providers${toQueryString({ category })}`, options),
  servers: (id: number, refresh = false, options?: RequestOptions) =>
    apiClient.get<ProviderServersResponse>(
      `/api/v1/providers/${id}/servers${toQueryString({ refresh: refresh ? true : undefined })}`,
      options,
    ),
  create: (body: CreateProviderRequest) => apiClient.post<ProviderDTO>('/api/v1/providers', body),
  patch: (id: number, body: PatchProviderRequest) =>
    apiClient.patch<ProviderDTO>(`/api/v1/providers/${id}`, body),
  testConfig: (body: TestProviderRequest) =>
    apiClient.post<ProviderTestResponse>('/api/v1/providers/test', body),
  listZones: (body: ListProviderZonesRequest, options?: RequestOptions) =>
    apiClient.post<ProviderZonesResponse>('/api/v1/providers/zones', body, options),
  testById: (id: number) => apiClient.post<ProviderTestResponse>(`/api/v1/providers/${id}/test`, {}),
  remove: (id: number) => apiClient.delete<OKResponse>(`/api/v1/providers/${id}`),
};

export const providersQueries = {
  all: keys.all,
  catalog: (category?: ProviderCategory) =>
    queryOptions({
      queryKey: providersKeys.catalog(category),
      queryFn: ({ signal }) => providersApi.catalog(category, { signal }),
    }),
  list: (category?: ProviderCategory) =>
    queryOptions({
      queryKey: providersKeys.list(category),
      queryFn: ({ signal }) => providersApi.list(category, { signal }),
    }),
  servers: (id: number) =>
    queryOptions({
      queryKey: providersKeys.servers(id),
      queryFn: ({ signal }) => providersApi.servers(id, false, { signal }),
      staleTime: 25_000,
    }),
};
