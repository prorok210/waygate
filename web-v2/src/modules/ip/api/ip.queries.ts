import { queryOptions } from '@tanstack/react-query';
import { apiClient } from '@/api/client';
import type { RequestOptions } from '@/api/client';
import { toQueryString } from '@/api/queryString';
import type {
  IPCheckListResponse,
  IPRotationDTO,
  IPRotationListResponse,
  PlanRotationRequest,
  RunIPChecksRequest,
} from '@/api/types';
import { createQueryKeys } from '@/common/queryKeys';

const keys = createQueryKeys('ip');

export interface IPListParams {
  node_id?: number;
  limit?: number;
}

export const ipKeys = {
  all: () => keys.all,
  checks: (params?: IPListParams) => keys.of('checks', params ?? {}),
  rotations: (params?: IPListParams) => keys.of('rotations', params ?? {}),
};

export const ipApi = {
  listChecks: (params?: IPListParams, options?: RequestOptions) =>
    apiClient.get<IPCheckListResponse>(`/api/v1/ip/checks${toQueryString({ ...params })}`, options),
  runChecks: (body?: RunIPChecksRequest) =>
    apiClient.post<IPCheckListResponse>('/api/v1/ip/checks/run', body ?? {}),
  listRotations: (params?: IPListParams, options?: RequestOptions) =>
    apiClient.get<IPRotationListResponse>(`/api/v1/ip/rotations${toQueryString({ ...params })}`, options),
  planRotation: (body: PlanRotationRequest) =>
    apiClient.post<IPRotationDTO>('/api/v1/ip/rotations/plan', body),
  gateRotation: (id: number) => apiClient.post<IPRotationDTO>(`/api/v1/ip/rotations/${id}/gate`),
  cutoverRotation: (id: number) => apiClient.post<IPRotationDTO>(`/api/v1/ip/rotations/${id}/cutover`),
  verifyRotation: (id: number) => apiClient.post<IPRotationDTO>(`/api/v1/ip/rotations/${id}/verify`),
  rollbackRotation: (id: number) => apiClient.post<IPRotationDTO>(`/api/v1/ip/rotations/${id}/rollback`),
};

export const ipQueries = {
  all: keys.all,
  checks: (params?: IPListParams) =>
    queryOptions({
      queryKey: ipKeys.checks(params),
      queryFn: ({ signal }) => ipApi.listChecks(params, { signal }),
    }),
  rotations: (params?: IPListParams) =>
    queryOptions({
      queryKey: ipKeys.rotations(params),
      queryFn: ({ signal }) => ipApi.listRotations(params, { signal }),
    }),
};
