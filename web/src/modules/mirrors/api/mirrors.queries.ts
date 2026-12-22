import { queryOptions } from '@tanstack/react-query';
import { openapiClient, triStatePatch, unwrapOpenApi } from '@/api/client';
import type { RequestOptions } from '@/api/client';
import { mirrorsKeys } from '@/api/queryKeys';
import type { Schemas } from '@/api/types';

export type MirrorRecordDTO = Schemas['MirrorDTO'];
export type MirrorListWithZoneResponse = Schemas['MirrorListResponse'];
export type CreateMirrorPayload = Schemas['CreateMirrorRequest'];
export type UpdateMirrorPayload = Schemas['UpdateMirrorRequest'];
export type MirrorPreflightPayload = Schemas['MirrorPreflightRequest'];

export { mirrorsKeys };

export const mirrorsApi = {
  list: (nodeId?: number, options?: RequestOptions) =>
    unwrapOpenApi(
      openapiClient.GET('/api/v1/mirrors', {
        ...options,
        params: nodeId !== undefined ? { query: { node_id: nodeId } } : undefined,
      }),
    ),
  get: (id: number, options?: RequestOptions) =>
    unwrapOpenApi(openapiClient.GET('/api/v1/mirrors/{id}', { ...options, params: { path: { id } } })),
  preflight: (body: MirrorPreflightPayload) =>
    unwrapOpenApi(openapiClient.POST('/api/v1/mirrors/preflight', { body })),
  create: (body: CreateMirrorPayload) => unwrapOpenApi(openapiClient.POST('/api/v1/mirrors', { body })),
  patch: (id: number, patch: UpdateMirrorPayload) =>
    unwrapOpenApi(
      openapiClient.PATCH('/api/v1/mirrors/{id}', { params: { path: { id } }, body: triStatePatch(patch) }),
    ),
  remove: (id: number, cleanupDns = false) =>
    unwrapOpenApi(
      openapiClient.DELETE('/api/v1/mirrors/{id}', {
        params: { path: { id }, ...(cleanupDns ? { query: { cleanup_dns: true } } : {}) },
      }),
    ),
  check: (id: number) =>
    unwrapOpenApi(openapiClient.POST('/api/v1/mirrors/{id}/check', { params: { path: { id } } })),
  renew: (id: number) =>
    unwrapOpenApi(openapiClient.POST('/api/v1/mirrors/{id}/renew', { params: { path: { id } } })),
  getSettings: (options?: RequestOptions): Promise<Schemas['MirrorSettingsDTO']> =>
    unwrapOpenApi(openapiClient.GET('/api/v1/settings/mirrors', options)),
  updateSettings: (body: Schemas['UpdateMirrorSettingsRequest']): Promise<Schemas['MirrorSettingsDTO']> =>
    unwrapOpenApi(openapiClient.PUT('/api/v1/settings/mirrors', { body })),
};

export const mirrorsQueries = {
  all: mirrorsKeys.all(),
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
