import { mutationOptions } from '@tanstack/react-query';
import type {
  CreateNodeJoinTokenRequest,
  CreateNodeRequest,
  InstallNodeCoreRequest,
  NodeConfigPreviewRequest,
  NodeConfigResetRequest,
  NodeConfigUpdateRequest,
  NodeConfigValidateRequest,
  NodeRotateIPRequest,
  PatchNodeRequest,
} from '@/api/types';
import { nodesApi } from './nodes.queries';

export const nodesMutations = {
  create: () =>
    mutationOptions({
      mutationFn: (body: CreateNodeRequest) => nodesApi.create(body),
    }),
  patch: () =>
    mutationOptions({
      mutationFn: ({ id, patch }: { id: number; patch: PatchNodeRequest }) => nodesApi.patch(id, patch),
    }),
  remove: () =>
    mutationOptions({
      mutationFn: (id: number) => nodesApi.remove(id),
    }),
  sync: () =>
    mutationOptions({
      mutationFn: (id: number) => nodesApi.sync(id),
    }),
  syncDns: () =>
    mutationOptions({
      mutationFn: (id: number) => nodesApi.syncDns(id),
    }),
  restart: () =>
    mutationOptions({
      mutationFn: (id: number) => nodesApi.restart(id),
    }),
  reboot: () =>
    mutationOptions({
      mutationFn: (id: number) => nodesApi.reboot(id),
    }),
  rotateIp: () =>
    mutationOptions({
      mutationFn: ({ id, body }: { id: number; body: NodeRotateIPRequest }) => nodesApi.rotateIp(id, body),
    }),
  realityKeygen: () =>
    mutationOptions({
      mutationFn: () => nodesApi.realityKeygen(),
    }),
  probeAgent: () =>
    mutationOptions({
      mutationFn: (agentAddr: string) => nodesApi.probeAgent(agentAddr),
    }),
  switchCore: () =>
    mutationOptions({
      mutationFn: ({ id, coreType }: { id: number; coreType: string }) => nodesApi.switchCore(id, coreType),
    }),
  installCore: () =>
    mutationOptions({
      mutationFn: ({ id, body }: { id: number; body: InstallNodeCoreRequest }) =>
        nodesApi.installCore(id, body),
    }),
  previewConfig: () =>
    mutationOptions({
      mutationFn: ({ id, body }: { id: number; body: NodeConfigPreviewRequest }) =>
        nodesApi.previewConfig(id, body),
    }),
  validateConfig: () =>
    mutationOptions({
      mutationFn: ({
        id,
        body,
        dryRunAgent = false,
      }: {
        id: number;
        body: NodeConfigValidateRequest;
        dryRunAgent?: boolean;
      }) => nodesApi.validateConfig(id, body, dryRunAgent),
    }),
  updateConfig: () =>
    mutationOptions({
      mutationFn: ({ id, body }: { id: number; body: NodeConfigUpdateRequest }) =>
        nodesApi.updateConfig(id, body),
    }),
  resetConfig: () =>
    mutationOptions({
      mutationFn: ({ id, body }: { id: number; body?: NodeConfigResetRequest }) =>
        nodesApi.resetConfig(id, body),
    }),
  createJoinToken: () =>
    mutationOptions({
      mutationFn: (body?: CreateNodeJoinTokenRequest) => nodesApi.createJoinToken(body),
    }),
  revokeJoinToken: () =>
    mutationOptions({
      mutationFn: (id: number) => nodesApi.revokeJoinToken(id),
    }),
  renewTlsCert: () =>
    mutationOptions({
      mutationFn: ({ id, certId }: { id: number; certId: number }) => nodesApi.renewTlsCert(id, certId),
    }),
};
