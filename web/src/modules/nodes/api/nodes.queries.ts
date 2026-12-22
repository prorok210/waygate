import { queryOptions } from '@tanstack/react-query';
import {
  MAX_JSON_BODY_BYTES,
  MAX_TEMPLATE_BYTES,
  assertByteBudget,
  openapiClient,
  triStatePatch,
  unwrapOpenApi,
} from '@/api/client';
import type { RequestOptions } from '@/api/client';
import { coresKeys, nodesKeys } from '@/api/queryKeys';
import type { Schemas } from '@/api/types';
import { coresApi } from '@/modules/cores';
import type { CoreReleaseCatalog, InstallableCoreType } from '../model/coreInstall';

export { nodesKeys };

export const nodesApi = {
  listCores: (options?: RequestOptions): Promise<Schemas['CoreSpecListResponse']> => coresApi.list(options),
  listJoinTokens: (options?: RequestOptions) =>
    unwrapOpenApi(openapiClient.GET('/api/v1/node-join-tokens', options)),
  createJoinToken: (body?: Schemas['CreateNodeJoinTokenRequest']) =>
    unwrapOpenApi(openapiClient.POST('/api/v1/node-join-tokens', body ? { body } : undefined)),
  revokeJoinToken: (id: number) =>
    unwrapOpenApi(openapiClient.DELETE('/api/v1/node-join-tokens/{id}', { params: { path: { id } } })),
  realityKeygen: () => unwrapOpenApi(openapiClient.POST('/api/v1/nodes/reality-keygen')),
  probeAgent: (agentAddr: string) =>
    unwrapOpenApi(openapiClient.POST('/api/v1/nodes/probe-agent', { body: { agent_addr: agentAddr } })),
  switchCore: (id: number, coreType: string) =>
    unwrapOpenApi(
      openapiClient.POST('/api/v1/nodes/{id}/core/switch', {
        params: { path: { id } },
        body: { core_type: coreType },
      }),
    ),
  installCore: (id: number, body: Schemas['InstallNodeCoreRequest']) =>
    unwrapOpenApi(openapiClient.POST('/api/v1/nodes/{id}/core/install', { params: { path: { id } }, body })),
  getCoreInstallStatus: (id: number, options?: RequestOptions) =>
    unwrapOpenApi(
      openapiClient.GET('/api/v1/nodes/{id}/core/install/status', { ...options, params: { path: { id } } }),
    ),
  listCoreReleases: (
    id: number,
    coreType: InstallableCoreType,
    includePrerelease = false,
    forceRefresh = false,
    options?: RequestOptions,
  ): Promise<CoreReleaseCatalog> =>
    unwrapOpenApi(
      openapiClient.GET('/api/v1/nodes/{id}/core/releases', {
        ...options,
        params: {
          path: { id },
          query: {
            core_type: coreType,
            include_prerelease: includePrerelease ? true : undefined,
            refresh: forceRefresh ? true : undefined,
          },
        },
      }),
    ) as Promise<CoreReleaseCatalog>,
  list: (enabled?: boolean, options?: RequestOptions) =>
    unwrapOpenApi(
      openapiClient.GET('/api/v1/nodes', {
        ...options,
        params: enabled !== undefined ? { query: { enabled } } : undefined,
      }),
    ),
  create: (body: Schemas['CreateNodeRequest']) =>
    unwrapOpenApi(openapiClient.POST('/api/v1/nodes', { body })),
  patch: (id: number, patch: Schemas['PatchNodeRequest']) =>
    unwrapOpenApi(
      openapiClient.PATCH('/api/v1/nodes/{id}', { params: { path: { id } }, body: triStatePatch(patch) }),
    ),
  remove: (id: number) =>
    unwrapOpenApi(openapiClient.DELETE('/api/v1/nodes/{id}', { params: { path: { id } } })),
  detail: (id: number, options?: RequestOptions) =>
    unwrapOpenApi(openapiClient.GET('/api/v1/nodes/{id}/detail', { ...options, params: { path: { id } } })),
  hostinfo: (id: number, options?: RequestOptions) =>
    unwrapOpenApi(openapiClient.GET('/api/v1/nodes/{id}/hostinfo', { ...options, params: { path: { id } } })),
  sync: (id: number) =>
    unwrapOpenApi(openapiClient.POST('/api/v1/nodes/{id}/sync', { params: { path: { id } } })),
  syncDns: (id: number) =>
    unwrapOpenApi(openapiClient.POST('/api/v1/nodes/{id}/dns/sync', { params: { path: { id } } })),
  restart: (id: number) =>
    unwrapOpenApi(openapiClient.POST('/api/v1/nodes/{id}/restart', { params: { path: { id } } })),
  getConfig: (id: number, revealSecrets = false, options?: RequestOptions) =>
    revealSecrets
      ? unwrapOpenApi(
          openapiClient.POST('/api/v1/nodes/{id}/config/reveal-secrets', {
            ...options,
            params: { path: { id } },
          }),
        )
      : unwrapOpenApi(
          openapiClient.GET('/api/v1/nodes/{id}/config', { ...options, params: { path: { id } } }),
        ),
  previewConfig: (id: number, body: Schemas['NodeConfigPreviewRequest']) => {
    if (body.core_config) {
      assertByteBudget(body.core_config, MAX_JSON_BODY_BYTES, 'Core config');
    }
    if (body.config_template) {
      assertByteBudget(body.config_template, MAX_TEMPLATE_BYTES, 'Config template');
    }
    return unwrapOpenApi(
      openapiClient.POST('/api/v1/nodes/{id}/config/preview', { params: { path: { id } }, body }),
    );
  },
  validateConfig: (id: number, body: Schemas['NodeConfigValidateRequest'], dryRunAgent = false) => {
    if (body.core_config) {
      assertByteBudget(body.core_config, MAX_JSON_BODY_BYTES, 'Core config');
    }
    if (body.config_template) {
      assertByteBudget(body.config_template, MAX_TEMPLATE_BYTES, 'Config template');
    }
    return unwrapOpenApi(
      openapiClient.POST('/api/v1/nodes/{id}/config/validate', {
        params: { path: { id } },
        body: dryRunAgent ? { ...body, dry_run_agent: true } : body,
      }),
    );
  },
  updateConfig: (id: number, body: Schemas['NodeConfigUpdateRequest']) => {
    if (body.core_config) {
      assertByteBudget(body.core_config, MAX_JSON_BODY_BYTES, 'Core config');
    }
    if (body.config_template) {
      assertByteBudget(body.config_template, MAX_TEMPLATE_BYTES, 'Config template');
    }
    return unwrapOpenApi(openapiClient.PUT('/api/v1/nodes/{id}/config', { params: { path: { id } }, body }));
  },
  resetConfig: (id: number, body?: Schemas['NodeConfigResetRequest']) =>
    unwrapOpenApi(openapiClient.POST('/api/v1/nodes/{id}/config/reset', { params: { path: { id } }, body })),
  listTlsCerts: (id: number, options?: RequestOptions) =>
    unwrapOpenApi(
      openapiClient.GET('/api/v1/nodes/{id}/tls-certs', { ...options, params: { path: { id } } }),
    ),
  renewTlsCert: (id: number, certId: number) =>
    unwrapOpenApi(
      openapiClient.POST('/api/v1/nodes/{id}/tls-certs/{certId}/renew', {
        params: { path: { id, certId } },
      }),
    ),
  revokePkiCert: (id: number, body?: Schemas['RevokeNodePKIRequest']) =>
    unwrapOpenApi(
      openapiClient.POST('/api/v1/nodes/{id}/pki/revoke', {
        params: { path: { id } },
        body: body ?? {},
      }),
    ),
};

export const nodesQueries = {
  all: nodesKeys.all(),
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
