import { queryOptions } from '@tanstack/react-query';
import { openapiClient, unwrapOpenApi } from '@/api/client';
import type { RequestOptions } from '@/api/client';
import { providersKeys } from '@/api/queryKeys';
import type {
  CreateProviderRequest,
  ListProviderZonesRequest,
  PatchProviderRequest,
  ProviderCategory,
  TestProviderRequest,
} from '@/api/types';

export { providersKeys };

export const providersApi = {
  catalog: (category?: ProviderCategory, options?: RequestOptions) =>
    unwrapOpenApi(
      openapiClient.GET('/api/v1/providers/catalog', {
        ...options,
        params: category ? { query: { category } } : undefined,
      }),
    ),
  list: (category?: ProviderCategory, options?: RequestOptions) =>
    unwrapOpenApi(
      openapiClient.GET('/api/v1/providers', {
        ...options,
        params: category ? { query: { category } } : undefined,
      }),
    ),
  create: (body: CreateProviderRequest) => unwrapOpenApi(openapiClient.POST('/api/v1/providers', { body })),
  patch: (id: number, body: PatchProviderRequest) =>
    unwrapOpenApi(openapiClient.PATCH('/api/v1/providers/{id}', { params: { path: { id } }, body })),
  testConfig: (body: TestProviderRequest) =>
    unwrapOpenApi(openapiClient.POST('/api/v1/providers/test', { body })),
  listZones: (body: ListProviderZonesRequest, options?: RequestOptions) =>
    unwrapOpenApi(openapiClient.POST('/api/v1/providers/zones', { ...options, body })),
  testById: (id: number) =>
    unwrapOpenApi(openapiClient.POST('/api/v1/providers/{id}/test', { params: { path: { id } } })),
  remove: (id: number) =>
    unwrapOpenApi(openapiClient.DELETE('/api/v1/providers/{id}', { params: { path: { id } } })),
};

export const providersQueries = {
  all: providersKeys.all(),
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
