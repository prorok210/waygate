import { useMemo, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '@/api/client';
import type { Schemas } from '@/api/types';
import { useSyncedSearchParams } from '@/common/hooks/useSyncedSearchParams';
import { useToast } from '@/common/ui';
import type { BlockingItemLink } from '@/common/ui';
import { useI18n } from '@/i18n';
import { useOptionalAuth } from '@/modules/auth';
import { clusterKeys } from '@/modules/cluster';
import { nodesMutations } from '../api/nodes.mutations';
import { nodesApi, nodesKeys, nodesQueries } from '../api/nodes.queries';
import { findBlockingChainsForNode, getNodeHealthDisplay, nodeNeedsAttention } from '../model/nodeValidation';

export type NodeEnabledFilter = 'all' | 'up' | 'attention' | 'disabled';
export type NodeCoreFilter = 'all' | 'none' | 'xray' | 'haproxy' | 'singbox';

export interface NodeConflictDialogState {
  title: string;
  description: string;
  blockingItemsHeading: string;
  blockingItems: BlockingItemLink[];
}

export function useNodesInventory(chains: readonly Schemas['ChainDTO'][]) {
  const queryClient = useQueryClient();
  const { toast } = useToast();
  const { t } = useI18n();
  const { canMutate } = useOptionalAuth();
  const [searchParams, updateParams] = useSyncedSearchParams();
  const actionNew = searchParams.get('action') === 'new';

  const [filter, setFilter] = useState<NodeEnabledFilter>('all');
  const [coreFilter, setCoreFilter] = useState<NodeCoreFilter>('all');
  const [search, setSearch] = useState('');
  const [localAddOpen, setLocalAddOpen] = useState(false);
  const addOpen = canMutate && (localAddOpen || actionNew);
  const setAddOpen = (open: boolean) => {
    setLocalAddOpen(open);
    if (!open && actionNew) {
      updateParams({ action: null }, { replace: true });
    }
  };

  const [deleteTarget, setDeleteTarget] = useState<Schemas['NodeDTO'] | null>(null);
  const [restartTarget, setRestartTarget] = useState<Schemas['NodeDTO'] | null>(null);
  const [conflictDialog, setConflictDialog] = useState<NodeConflictDialogState | null>(null);
  const [pendingActionNodeId, setPendingActionNodeId] = useState<number | null>(null);

  const nodesQuery = useQuery(nodesQueries.list(undefined));

  const syncMutation = useMutation({
    ...nodesMutations.sync(),
    onMutate: (id) => setPendingActionNodeId(id),
    onSettled: () => setPendingActionNodeId(null),
    onSuccess: (res) => {
      void queryClient.invalidateQueries({ queryKey: nodesKeys.all() });
      void queryClient.invalidateQueries({ queryKey: clusterKeys.pending() });
      toast({
        severity: 'success',
        title: t('nodes.toasts.syncedTitle'),
        description: t('nodes.toasts.syncedDescription', {
          hash: res.config_hash.slice(0, 8),
          id: res.node_id,
        }),
      });
    },
    onError: (err) => {
      toast({
        severity: 'error',
        title: t('nodes.toasts.syncFailedTitle'),
        description: err instanceof Error ? err.message : t('nodes.toasts.syncFailedFallback'),
      });
    },
  });

  const restartMutation = useMutation({
    ...nodesMutations.restart(),
    onMutate: (id) => setPendingActionNodeId(id),
    onSettled: () => setPendingActionNodeId(null),
    onSuccess: (res) => {
      setRestartTarget(null);
      void queryClient.invalidateQueries({ queryKey: nodesKeys.all() });
      void queryClient.invalidateQueries({ queryKey: clusterKeys.pending() });
      toast({
        severity: 'success',
        title: t('nodes.toasts.restartedTitle'),
        description: t('nodes.toasts.restartedDescription', {
          id: res.node_id,
          version: res.xray_version || 'ok',
        }),
      });
    },
    onError: (err) => {
      setRestartTarget(null);
      toast({
        severity: 'error',
        title: t('nodes.toasts.restartFailedTitle'),
        description: err instanceof Error ? err.message : t('nodes.toasts.restartFailedFallback'),
      });
    },
  });

  const toggleEnabledMutation = useMutation({
    mutationFn: ({ node, nextEnabled }: { node: Schemas['NodeDTO']; nextEnabled: boolean }) =>
      nodesApi.patch(node.id, { enabled: nextEnabled }),
    onMutate: ({ node }) => setPendingActionNodeId(node.id),
    onSettled: () => setPendingActionNodeId(null),
    onSuccess: (updated) => {
      void queryClient.invalidateQueries({ queryKey: nodesKeys.all() });
      void queryClient.invalidateQueries({ queryKey: clusterKeys.pending() });
      toast({
        severity: 'success',
        title: updated.enabled
          ? t('nodes.toasts.nodeEnabled', { name: updated.name })
          : t('nodes.toasts.nodeDisabled', { name: updated.name }),
      });
    },
    onError: (err, { node }) => {
      if (err instanceof ApiError && err.status === 409) {
        setConflictDialog({
          title: t('nodes.dialogs.cannotDisableTitle', { name: node.name }),
          description: err.error,
          blockingItemsHeading: t('common.dialog.blockingDisable'),
          blockingItems: findBlockingChainsForNode(chains, node.id, {
            enabled: t('common.enabled'),
            disabled: t('common.disabled'),
          }),
        });
        return;
      }
      toast({
        severity: 'error',
        title: t('nodes.toasts.stateUpdateFailed'),
        description: err instanceof Error ? err.message : t('nodes.detail.loadFailedFallback'),
      });
    },
  });

  const deleteMutation = useMutation({
    mutationFn: (node: Schemas['NodeDTO']) => nodesApi.remove(node.id),
    onSuccess: (_, node) => {
      void queryClient.invalidateQueries({ queryKey: nodesKeys.all() });
      void queryClient.invalidateQueries({ queryKey: clusterKeys.pending() });
      setDeleteTarget(null);
      toast({
        severity: 'success',
        title: t('nodes.toasts.nodeDeleted', { name: node.name }),
      });
    },
    onError: (err, node) => {
      setDeleteTarget(null);
      if (err instanceof ApiError && err.status === 409) {
        setConflictDialog({
          title: t('nodes.dialogs.cannotDeleteTitle'),
          description: err.error,
          blockingItemsHeading: t('common.dialog.blockingDeletion'),
          blockingItems: findBlockingChainsForNode(chains, node.id, {
            enabled: t('common.enabled'),
            disabled: t('common.disabled'),
          }),
        });
        return;
      }
      toast({
        severity: 'error',
        title: t('nodes.toasts.deleteFailedTitle'),
        description: err instanceof Error ? err.message : t('nodes.toasts.deleteFailedFallback'),
      });
    },
  });

  const allNodes = useMemo(() => nodesQuery.data?.items ?? [], [nodesQuery.data]);
  const counts = useMemo(() => {
    let online = 0;
    let enabled = 0;
    let disabled = 0;
    let attention = 0;
    for (const n of allNodes) {
      if (n.enabled) {
        enabled += 1;
        if (n.last_error) {
          attention += 1;
        } else if (n.last_seen_at !== null) {
          online += 1;
        }
      } else {
        disabled += 1;
      }
    }
    return { total: allNodes.length, online, enabled, disabled, attention };
  }, [allNodes]);

  const filteredNodes = useMemo(() => {
    const q = search.trim().toLowerCase();
    return allNodes.filter((node) => {
      if (filter === 'up' && getNodeHealthDisplay(node).status !== 'up') return false;
      if (filter === 'disabled' && node.enabled) return false;
      if (filter === 'attention' && !nodeNeedsAttention(node)) return false;
      if (coreFilter !== 'all' && (node.core_type || 'xray') !== coreFilter) return false;
      if (!q) return true;
      return (
        node.name.toLowerCase().includes(q) ||
        node.public_ipv4.toLowerCase().includes(q) ||
        node.public_domain.toLowerCase().includes(q) ||
        node.agent_addr.toLowerCase().includes(q) ||
        node.wg_ip.toLowerCase().includes(q) ||
        (node.core_type || '').toLowerCase().includes(q)
      );
    });
  }, [allNodes, coreFilter, filter, search]);

  const isFiltered = filter !== 'all' || coreFilter !== 'all' || search.trim().length > 0;

  const clearFilters = () => {
    setFilter('all');
    setCoreFilter('all');
    setSearch('');
  };

  return {
    canMutate,
    nodesQuery,
    allNodes,
    counts,
    filteredNodes,
    filter,
    setFilter,
    coreFilter,
    setCoreFilter,
    search,
    setSearch,
    isFiltered,
    clearFilters,
    addOpen,
    setAddOpen,
    deleteTarget,
    setDeleteTarget,
    restartTarget,
    setRestartTarget,
    conflictDialog,
    setConflictDialog,
    pendingActionNodeId,
    syncNode: (id: number) => syncMutation.mutate(id),
    confirmRestart: () => {
      if (restartTarget) restartMutation.mutate(restartTarget.id);
    },
    restartPending: restartMutation.isPending,
    toggleEnabled: (node: Schemas['NodeDTO'], nextEnabled: boolean) =>
      toggleEnabledMutation.mutate({ node, nextEnabled }),
    confirmDelete: () => {
      if (deleteTarget) deleteMutation.mutate(deleteTarget);
    },
    deletePending: deleteMutation.isPending,
  };
}
