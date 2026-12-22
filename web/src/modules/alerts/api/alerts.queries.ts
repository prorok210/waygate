import { queryOptions } from '@tanstack/react-query';
import { openapiClient, triStatePatch, unwrapOpenApi } from '@/api/client';
import type { RequestOptions } from '@/api/client';
import { alertsKeys, type AlertEventsListParams } from '@/api/queryKeys';
import type { CreateAlertMuteRequest, CreateAlertRuleRequest, PatchAlertRuleRequest } from '@/api/types';

export { alertsKeys, type AlertEventsListParams };

export const alertsApi = {
  listRules: (options?: RequestOptions) => unwrapOpenApi(openapiClient.GET('/api/v1/alerts/rules', options)),
  createRule: (body: CreateAlertRuleRequest) =>
    unwrapOpenApi(openapiClient.POST('/api/v1/alerts/rules', { body })),
  patchRule: (id: number, patch: PatchAlertRuleRequest) =>
    unwrapOpenApi(
      openapiClient.PATCH('/api/v1/alerts/rules/{id}', {
        params: { path: { id } },
        body: triStatePatch(patch),
      }),
    ),
  removeRule: (id: number) =>
    unwrapOpenApi(openapiClient.DELETE('/api/v1/alerts/rules/{id}', { params: { path: { id } } })),
  listEvents: (params?: AlertEventsListParams, options?: RequestOptions) =>
    unwrapOpenApi(
      openapiClient.GET('/api/v1/alerts/events', {
        ...options,
        params: params
          ? {
              query: params as { state?: 'firing' | 'resolved'; source?: 'rule' | 'webhook'; limit?: number },
            }
          : undefined,
      }),
    ),
  listMutes: (options?: RequestOptions) => unwrapOpenApi(openapiClient.GET('/api/v1/alerts/mutes', options)),
  createMute: (body: CreateAlertMuteRequest) =>
    unwrapOpenApi(openapiClient.POST('/api/v1/alerts/mutes', { body })),
  removeMute: (id: number) =>
    unwrapOpenApi(openapiClient.DELETE('/api/v1/alerts/mutes/{id}', { params: { path: { id } } })),
  webhookStatus: (options?: RequestOptions) =>
    unwrapOpenApi(openapiClient.GET('/api/v1/alerts/webhook/security/status', options)),
};

export const alertsQueries = {
  all: alertsKeys.all(),
  rules: () =>
    queryOptions({
      queryKey: alertsKeys.rules(),
      queryFn: ({ signal }) => alertsApi.listRules({ signal }),
    }),
  events: (params?: AlertEventsListParams) =>
    queryOptions({
      queryKey: alertsKeys.events(params),
      queryFn: ({ signal }) => alertsApi.listEvents(params, { signal }),
    }),
  mutes: () =>
    queryOptions({
      queryKey: alertsKeys.mutes(),
      queryFn: ({ signal }) => alertsApi.listMutes({ signal }),
    }),
  webhookStatus: () =>
    queryOptions({
      queryKey: alertsKeys.webhookStatus(),
      queryFn: ({ signal }) => alertsApi.webhookStatus({ signal }),
    }),
};
