import { useMutation, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '@/api/client';
import type { Schemas } from '@/api/types';
import { useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import { clusterKeys } from '@/modules/cluster';
import { nodesApi, nodesKeys } from '@/modules/nodes';
import {
  type QuickCompatibleTransitTransport,
  buildQuickCompatibleTransitInbound,
} from '../model/quickTransitInbound';
import { MAX_TRANSIT_INBOUNDS } from '../model/transitInboundsModel';

export interface QuickCreateTransitInput {
  nodeId: number;
  transport?: QuickCompatibleTransitTransport;
}

export interface UseQuickCreateTransitInboundParams {
  nodesById: ReadonlyMap<number, Schemas['NodeDTO']>;
  onCreated?: (result: { node: Schemas['NodeDTO']; tag: string; transport: string; port: number }) => void;
}

export function useQuickCreateTransitInbound({ nodesById, onCreated }: UseQuickCreateTransitInboundParams) {
  const queryClient = useQueryClient();
  const { toast } = useToast();
  const { t } = useI18n();

  const mutation = useMutation({
    mutationFn: async ({ nodeId, transport }: QuickCreateTransitInput) => {
      const node = nodesById.get(nodeId);
      if (!node) throw new Error(`Node ${nodeId} not found.`);
      const snapshot = await nodesApi.getConfig(nodeId, false);
      const { inbound, nextCoreConfig } = buildQuickCompatibleTransitInbound({
        coreConfig: snapshot.core_config ?? node.core_config ?? {},
        node,
        transport,
      });
      const updated = await nodesApi.updateConfig(nodeId, {
        core_config: nextCoreConfig,
        apply: true,
      });
      return { updated, inbound, nodeName: node.name };
    },
    onSuccess: ({ updated, inbound, nodeName }) => {
      const savedNode = updated.node;
      queryClient.setQueriesData<Schemas['NodeListResponse']>({ queryKey: nodesKeys.all() }, (prev) => {
        if (!prev || !Array.isArray(prev.items)) return prev;
        return {
          ...prev,
          items: prev.items.map((item) => (item.id === savedNode.id ? savedNode : item)),
        };
      });
      void queryClient.invalidateQueries({ queryKey: nodesKeys.all() });
      void queryClient.invalidateQueries({ queryKey: nodesKeys.detail(savedNode.id) });
      void queryClient.invalidateQueries({ queryKey: nodesKeys.config(savedNode.id, false) });
      void queryClient.invalidateQueries({ queryKey: nodesKeys.config(savedNode.id, true) });
      void queryClient.invalidateQueries({ queryKey: clusterKeys.pending() });

      if (updated.apply_error) {
        toast({
          severity: 'warning',
          title: t('chains.createCompatibleTransitApplyWarning', {
            tag: inbound.tag,
            node: nodeName,
            error: updated.apply_error,
          }),
        });
      } else {
        toast({
          severity: 'success',
          title: t('chains.createCompatibleTransitSuccess', {
            tag: inbound.tag,
            transport: inbound.transport,
            port: inbound.port,
            node: nodeName,
          }),
        });
      }
      onCreated?.({
        node: savedNode,
        tag: inbound.tag,
        transport: inbound.transport,
        port: inbound.port,
      });
    },
    onError: (err, vars) => {
      const nodeName = nodesById.get(vars.nodeId)?.name ?? `#${vars.nodeId}`;
      if (err instanceof Error && err.message.startsWith('LIMIT_REACHED:')) {
        toast({
          severity: 'error',
          title: t('chains.createCompatibleTransitLimitError', {
            node: nodeName,
            max: MAX_TRANSIT_INBOUNDS,
          }),
        });
        return;
      }
      const message = err instanceof ApiError ? err.error : err instanceof Error ? err.message : String(err);
      toast({
        severity: 'error',
        title: t('chains.createCompatibleTransitError', {
          node: nodeName,
          error: message,
        }),
      });
    },
  });

  return {
    creatingNodeId: mutation.isPending ? (mutation.variables?.nodeId ?? null) : null,
    isCreating: mutation.isPending,
    createCompatibleTransit: (nodeId: number, transport?: QuickCompatibleTransitTransport) =>
      mutation.mutate({ nodeId, transport }),
  };
}
