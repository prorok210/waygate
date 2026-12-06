import { queryOptions } from '@tanstack/react-query';
import { apiClient } from '@/api/client';
import type { RequestOptions } from '@/api/client';
import { toQueryString } from '@/api/queryString';
import type {
  CreateProviderRequest,
  OKResponse,
  PatchProviderRequest,
  ProviderCatalogResponse,
  ProviderCategory,
  ProviderDTO,
  ProviderListResponse,
  ProviderTestResponse,
  TestProviderRequest,
} from '@/api/types';
import { createQueryKeys } from '@/common/queryKeys';

const keys = createQueryKeys('providers');

export const providersKeys = {
  all: () => keys.all,
  catalog: (category?: ProviderCategory) => keys.of('catalog', category ?? 'all'),
  list: (category?: ProviderCategory) => keys.of('list', category ?? 'all'),
};

export const providersApi = {
  catalog: (category?: ProviderCategory, options?: RequestOptions) =>
    apiClient.get<ProviderCatalogResponse>(
      `/api/v1/providers/catalog${toQueryString({ category })}`,
      options,
    ),
  list: (category?: ProviderCategory, options?: RequestOptions) =>
    apiClient.get<ProviderListResponse>(`/api/v1/providers${toQueryString({ category })}`, options),
  create: (body: CreateProviderRequest) => apiClient.post<ProviderDTO>('/api/v1/providers', body),
  patch: (id: number, body: PatchProviderRequest) =>
    apiClient.patch<ProviderDTO>(`/api/v1/providers/${id}`, body),
  testConfig: (body: TestProviderRequest) =>
    apiClient.post<ProviderTestResponse>('/api/v1/providers/test', body),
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
};
