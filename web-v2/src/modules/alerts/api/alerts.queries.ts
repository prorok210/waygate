import { queryOptions } from '@tanstack/react-query';
import { apiClient, triStatePatch } from '@/api/client';
import type { RequestOptions } from '@/api/client';
import { toQueryString } from '@/api/queryString';
import type {
  AlertEventListResponse,
  AlertMuteDTO,
  AlertMuteListResponse,
  AlertRuleDTO,
  AlertRuleListResponse,
  CreateAlertMuteRequest,
  CreateAlertRuleRequest,
  OKResponse,
  PatchAlertRuleRequest,
  SecurityWebhookStatusDTO,
} from '@/api/types';
import { createQueryKeys } from '@/common/queryKeys';

const keys = createQueryKeys('alerts');

export interface AlertEventsListParams {
  state?: string;
  source?: string;
  limit?: number;
}

export const alertsKeys = {
  all: () => keys.all,
  rules: () => keys.of('rules'),
  events: (params?: AlertEventsListParams) => keys.of('events', params ?? {}),
  mutes: () => keys.of('mutes'),
  webhookStatus: () => keys.of('webhook-status'),
};

export const alertsApi = {
  listRules: (options?: RequestOptions) =>
    apiClient.get<AlertRuleListResponse>('/api/v1/alerts/rules', options),
  createRule: (body: CreateAlertRuleRequest) => apiClient.post<AlertRuleDTO>('/api/v1/alerts/rules', body),
  patchRule: (id: number, patch: PatchAlertRuleRequest) =>
    apiClient.patch<AlertRuleDTO>(`/api/v1/alerts/rules/${id}`, triStatePatch(patch)),
  removeRule: (id: number) => apiClient.delete<OKResponse>(`/api/v1/alerts/rules/${id}`),
  listEvents: (params?: AlertEventsListParams, options?: RequestOptions) =>
    apiClient.get<AlertEventListResponse>(`/api/v1/alerts/events${toQueryString({ ...params })}`, options),
  listMutes: (options?: RequestOptions) =>
    apiClient.get<AlertMuteListResponse>('/api/v1/alerts/mutes', options),
  createMute: (body: CreateAlertMuteRequest) => apiClient.post<AlertMuteDTO>('/api/v1/alerts/mutes', body),
  removeMute: (id: number) => apiClient.delete<OKResponse>(`/api/v1/alerts/mutes/${id}`),
  webhookStatus: (options?: RequestOptions) =>
    apiClient.get<SecurityWebhookStatusDTO>('/api/v1/alerts/webhook/security/status', options),
};

export const alertsQueries = {
  all: keys.all,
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
