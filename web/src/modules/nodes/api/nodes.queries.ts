import { queryOptions } from '@tanstack/react-query';
import {
  MAX_JSON_BODY_BYTES,
  MAX_TEMPLATE_BYTES,
  apiClient,
  assertByteBudget,
  triStatePatch,
} from '@/api/client';
import type { RequestOptions } from '@/api/client';
import { toQueryString } from '@/api/queryString';
import type {
  AgentProbeResponse,
  CoreInstallStatusDTO,
  CoreSpecListResponse,
  CreateNodeJoinTokenRequest,
  CreateNodeJoinTokenResponse,
  CreateNodeRequest,
  InstallNodeCoreRequest,
  InstallNodeCoreResponseDTO,
  ListNodeJoinTokensResponse,
  NodeConfigPreviewDTO,
  NodeConfigPreviewRequest,
  NodeConfigResetRequest,
  NodeConfigSnapshotDTO,
  NodeConfigUpdateRequest,
  NodeConfigUpdateResponse,
  NodeConfigValidateRequest,
  NodeConfigValidationDTO,
  NodeCoreSwitchResponse,
  NodeDNSSyncResponse,
  NodeDTO,
  NodeDetailDTO,
  NodeHostInfoDTO,
  NodeListResponse,
  NodeProviderInfoDTO,
  NodeRebootResponse,
  NodeRestartResponse,
  NodeRotateIPRequest,
  NodeRotateIPResponse,
  NodeSyncResponse,
  NodeTLSCertDTO,
  ListNodeTLSCertsResponse,
  OKResponse,
  PatchNodeRequest,
  ProbeAgentRequest,
  RealityKeypairDTO,
  SwitchNodeCoreRequest,
} from '@/api/types';
import { createQueryKeys } from '@/common/queryKeys';
import { coresApi, coresKeys } from '@/modules/cores';
import type { CoreReleaseCatalog, InstallableCoreType } from '../model/coreInstall';

const keys = createQueryKeys('nodes');

export const nodesKeys = {
  all: () => keys.all,
  list: (enabled?: boolean) => keys.of('list', { enabled }),
  detail: (id: number) => keys.of('detail', id),
  hostinfo: (id: number) => keys.of('hostinfo', id),
  providerInfo: (id: number) => keys.of('providerInfo', id),
  configAll: (id: number) => keys.of('config', id),
  config: (id: number, revealSecrets: boolean) => keys.of('config', id, { revealSecrets }),
  tlsCerts: (id: number) => keys.of('tlsCerts', id),
  coreInstallStatus: (id: number) => keys.of('coreInstallStatus', id),
  coreReleases: (id: number, coreType: InstallableCoreType, includePrerelease: boolean) =>
    keys.of('coreReleases', id, coreType, { includePrerelease }),
  joinTokens: () => keys.of('joinTokens'),
};

export const nodesApi = {
  listCores: (options?: RequestOptions): Promise<CoreSpecListResponse> => coresApi.list(options),
  listJoinTokens: (options?: RequestOptions) =>
    apiClient.get<ListNodeJoinTokensResponse>('/api/v1/node-join-tokens', options),
  createJoinToken: (body?: CreateNodeJoinTokenRequest) =>
    apiClient.post<CreateNodeJoinTokenResponse>('/api/v1/node-join-tokens', body ?? {}),
  revokeJoinToken: (id: number) => apiClient.delete<OKResponse>(`/api/v1/node-join-tokens/${id}`),
  realityKeygen: () => apiClient.post<RealityKeypairDTO>('/api/v1/nodes/reality-keygen'),
  probeAgent: (agentAddr: string) =>
    apiClient.post<AgentProbeResponse>('/api/v1/nodes/probe-agent', {
      agent_addr: agentAddr,
    } satisfies ProbeAgentRequest),
  switchCore: (id: number, coreType: string) =>
    apiClient.post<NodeCoreSwitchResponse>(`/api/v1/nodes/${id}/core/switch`, {
      core_type: coreType,
    } satisfies SwitchNodeCoreRequest),
  installCore: (id: number, body: InstallNodeCoreRequest) =>
    apiClient.post<InstallNodeCoreResponseDTO>(`/api/v1/nodes/${id}/core/install`, body),
  getCoreInstallStatus: (id: number, options?: RequestOptions) =>
    apiClient.get<CoreInstallStatusDTO>(`/api/v1/nodes/${id}/core/install/status`, options),
  listCoreReleases: (
    id: number,
    coreType: InstallableCoreType,
    includePrerelease = false,
    forceRefresh = false,
    options?: RequestOptions,
  ) =>
    apiClient.get<CoreReleaseCatalog>(
      `/api/v1/nodes/${id}/core/releases${toQueryString({
        core_type: coreType,
        include_prerelease: includePrerelease ? true : undefined,
        refresh: forceRefresh ? true : undefined,
      })}`,
      options,
    ),
  list: (enabled?: boolean, options?: RequestOptions) =>
    apiClient.get<NodeListResponse>(`/api/v1/nodes${toQueryString({ enabled })}`, options),
  create: (body: CreateNodeRequest) => apiClient.post<NodeDTO>('/api/v1/nodes', body),
  patch: (id: number, patch: PatchNodeRequest) =>
    apiClient.patch<NodeDTO>(`/api/v1/nodes/${id}`, triStatePatch(patch)),
  remove: (id: number) => apiClient.delete<OKResponse>(`/api/v1/nodes/${id}`),
  detail: (id: number, options?: RequestOptions) =>
    apiClient.get<NodeDetailDTO>(`/api/v1/nodes/${id}/detail`, options),
  hostinfo: (id: number, options?: RequestOptions) =>
    apiClient.get<NodeHostInfoDTO>(`/api/v1/nodes/${id}/hostinfo`, options),
  providerInfo: (id: number, options?: RequestOptions) =>
    apiClient.get<NodeProviderInfoDTO>(`/api/v1/nodes/${id}/provider-info`, options),
  sync: (id: number) => apiClient.post<NodeSyncResponse>(`/api/v1/nodes/${id}/sync`),
  syncDns: (id: number) => apiClient.post<NodeDNSSyncResponse>(`/api/v1/nodes/${id}/dns/sync`),
  restart: (id: number) => apiClient.post<NodeRestartResponse>(`/api/v1/nodes/${id}/restart`),
  reboot: (id: number) => apiClient.post<NodeRebootResponse>(`/api/v1/nodes/${id}/reboot`),
  rotateIp: (id: number, body: NodeRotateIPRequest) =>
    apiClient.post<NodeRotateIPResponse>(`/api/v1/nodes/${id}/rotate-ip`, body),
  getConfig: (id: number, revealSecrets = false, options?: RequestOptions) =>
    revealSecrets
      ? apiClient.post<NodeConfigSnapshotDTO>(`/api/v1/nodes/${id}/config/reveal-secrets`, {}, options)
      : apiClient.get<NodeConfigSnapshotDTO>(`/api/v1/nodes/${id}/config`, options),
  previewConfig: (id: number, body: NodeConfigPreviewRequest) => {
    if (body.core_config) {
      assertByteBudget(body.core_config, MAX_JSON_BODY_BYTES, 'Core config');
    }
    if (body.config_template) {
      assertByteBudget(body.config_template, MAX_TEMPLATE_BYTES, 'Config template');
    }
    return apiClient.post<NodeConfigPreviewDTO>(`/api/v1/nodes/${id}/config/preview`, body);
  },
  validateConfig: (id: number, body: NodeConfigValidateRequest, dryRunAgent = false) => {
    if (body.core_config) {
      assertByteBudget(body.core_config, MAX_JSON_BODY_BYTES, 'Core config');
    }
    if (body.config_template) {
      assertByteBudget(body.config_template, MAX_TEMPLATE_BYTES, 'Config template');
    }
    return apiClient.post<NodeConfigValidationDTO>(
      `/api/v1/nodes/${id}/config/validate${toQueryString({ dry_run_agent: dryRunAgent ? true : undefined })}`,
      body,
    );
  },
  updateConfig: (id: number, body: NodeConfigUpdateRequest) => {
    if (body.core_config) {
      assertByteBudget(body.core_config, MAX_JSON_BODY_BYTES, 'Core config');
    }
    if (body.config_template) {
      assertByteBudget(body.config_template, MAX_TEMPLATE_BYTES, 'Config template');
    }
    return apiClient.put<NodeConfigUpdateResponse>(`/api/v1/nodes/${id}/config`, body);
  },
  resetConfig: (id: number, body?: NodeConfigResetRequest) =>
    apiClient.post<NodeConfigUpdateResponse>(`/api/v1/nodes/${id}/config/reset`, body),
  listTlsCerts: (id: number, options?: RequestOptions) =>
    apiClient.get<ListNodeTLSCertsResponse>(`/api/v1/nodes/${id}/tls-certs`, options),
  renewTlsCert: (id: number, certId: number) =>
    apiClient.post<NodeTLSCertDTO>(`/api/v1/nodes/${id}/tls-certs/${certId}/renew`),
};

export const nodesQueries = {
  all: keys.all,
  cores: () =>
    queryOptions({
      queryKey: coresKeys.all(),
      queryFn: ({ signal }) => nodesApi.listCores({ signal }),
    }),
  list: (enabled?: boolean) =>
    queryOptions({
      queryKey: nodesKeys.list(enabled),
      queryFn: ({ signal }) => nodesApi.list(enabled, { signal }),
    }),
  detail: (id: number) =>
    queryOptions({
      queryKey: nodesKeys.detail(id),
      queryFn: ({ signal }) => nodesApi.detail(id, { signal }),
    }),
  hostinfo: (id: number) =>
    queryOptions({
      queryKey: nodesKeys.hostinfo(id),
      queryFn: ({ signal }) => nodesApi.hostinfo(id, { signal }),
    }),
  providerInfo: (id: number) =>
    queryOptions({
      queryKey: nodesKeys.providerInfo(id),
      queryFn: ({ signal }) => nodesApi.providerInfo(id, { signal }),
    }),
  config: (id: number, revealSecrets = false) =>
    queryOptions({
      queryKey: nodesKeys.config(id, revealSecrets),
      queryFn: ({ signal }) => nodesApi.getConfig(id, revealSecrets, { signal }),
      ...(revealSecrets ? { retry: false, staleTime: 5_000 } : {}),
    }),
  tlsCerts: (id: number) =>
    queryOptions({
      queryKey: nodesKeys.tlsCerts(id),
      queryFn: ({ signal }) => nodesApi.listTlsCerts(id, { signal }),
    }),
  coreInstallStatus: (id: number) =>
    queryOptions({
      queryKey: nodesKeys.coreInstallStatus(id),
      queryFn: ({ signal }) => nodesApi.getCoreInstallStatus(id, { signal }),
    }),
  coreReleases: (id: number, coreType: InstallableCoreType, includePrerelease = false) =>
    queryOptions({
      queryKey: nodesKeys.coreReleases(id, coreType, includePrerelease),
      queryFn: ({ signal }) => nodesApi.listCoreReleases(id, coreType, includePrerelease, false, { signal }),
      staleTime: 5 * 60_000,
      retry: false,
    }),
  joinTokens: () =>
    queryOptions({
      queryKey: nodesKeys.joinTokens(),
      queryFn: ({ signal }) => nodesApi.listJoinTokens({ signal }),
    }),
};
