import { queryOptions } from '@tanstack/react-query';
import { apiClient, triStatePatch } from '@/api/client';
import type { RequestOptions } from '@/api/client';
import { toQueryString } from '@/api/queryString';
import type {
  CreateSubscriptionRequest,
  OKResponse,
  PatchSubscriptionRequest,
  SubscriptionDTO,
  SubscriptionListResponse,
  SubscriptionPreviewDTO,
} from '@/api/types';
import { createQueryKeys } from '@/common/queryKeys';

const keys = createQueryKeys('subscriptions');

export interface SubscriptionsListParams {
  user_id?: number;
  status?: string;
}

export const subscriptionsKeys = {
  all: () => keys.all,
  list: (params?: SubscriptionsListParams) => keys.of(params ?? {}),
  detail: (id: number) => keys.of(id),
  links: (id: number) => keys.of(id, 'links'),
};

export const subscriptionsApi = {
  list: (params?: SubscriptionsListParams, options?: RequestOptions) =>
    apiClient.get<SubscriptionListResponse>(`/api/v1/subscriptions${toQueryString({ ...params })}`, options),
  get: (id: number, options?: RequestOptions) =>
    apiClient.get<SubscriptionDTO>(`/api/v1/subscriptions/${id}`, options),
  create: (body: CreateSubscriptionRequest) => apiClient.post<SubscriptionDTO>('/api/v1/subscriptions', body),
  patch: (id: number, patch: PatchSubscriptionRequest) =>
    apiClient.patch<SubscriptionDTO>(`/api/v1/subscriptions/${id}`, triStatePatch(patch)),
  remove: (id: number) => apiClient.delete<OKResponse>(`/api/v1/subscriptions/${id}`),
  rotateToken: (id: number) => apiClient.post<SubscriptionDTO>(`/api/v1/subscriptions/${id}/rotate-token`),
  links: (id: number, options?: RequestOptions) =>
    apiClient.get<SubscriptionPreviewDTO>(`/api/v1/subscriptions/${id}/subscription`, options),
};

export const subscriptionsQueries = {
  all: keys.all,
  list: (params?: SubscriptionsListParams) =>
    queryOptions({
      queryKey: subscriptionsKeys.list(params),
      queryFn: ({ signal }) => subscriptionsApi.list(params, { signal }),
    }),
  detail: (id: number) =>
    queryOptions({
      queryKey: subscriptionsKeys.detail(id),
      queryFn: ({ signal }) => subscriptionsApi.get(id, { signal }),
    }),
  links: (id: number) =>
    queryOptions({
      queryKey: subscriptionsKeys.links(id),
      queryFn: ({ signal }) => subscriptionsApi.links(id, { signal }),
    }),
};
