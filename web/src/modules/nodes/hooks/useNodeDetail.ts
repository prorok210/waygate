import { useState } from 'react';
import { useNavigate } from '@tanstack/react-router';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '@/api/client';
import type { Schemas } from '@/api/types';
import { useSyncedSearchParams } from '@/common/hooks/useSyncedSearchParams';
import { useToast } from '@/common/ui';
import type { BlockingItemLink } from '@/common/ui';
import { useI18n } from '@/i18n';
import { clusterKeys } from '@/modules/cluster';
import { ensureNodeRealityIdentity } from '../api/ensureRealityIdentity';
import { nodesApi, nodesKeys, nodesQueries } from '../api/nodes.queries';

export type NodeDetailTab = 'overview' | 'telemetry' | 'core' | 'ip';

export function parseNodeDetailTab(raw: string | null): NodeDetailTab {
  if (raw === 'telemetry') {
    return 'telemetry';
  }
  if (raw === 'core' || raw === 'config') {
    return 'core';
  }
  if (raw === 'ip') {
    return 'ip';
  }
  return 'overview';
}

interface SwitchCoreMutationVars {
  coreType: string;
  openCoreOnSuccess?: boolean;
}

export function useNodeDetail(rawId: string | undefined) {
  const navigate = useNavigate();
  const [searchParams, updateParams] = useSyncedSearchParams();
  const queryClient = useQueryClient();
  const { toast } = useToast();
  const { t } = useI18n();

  const trimmedId = (rawId ?? '').trim();
  const parsedId = /^\d+$/.test(trimmedId) ? Number.parseInt(trimmedId, 10) : Number.NaN;
  const validNodeId = Number.isSafeInteger(parsedId) && parsedId > 0 ? parsedId : null;

  const activeTab = parseNodeDetailTab(searchParams.get('tab'));
  const [chartRange, setChartRange] = useState<Schemas['TimeseriesRange']>('24h');
  const [configDirty, setConfigDirty] = useState(false);
  const [pendingTabSwitch, setPendingTabSwitch] = useState<NodeDetailTab | null>(null);
  const [deleteOpen, setDeleteOpen] = useState(false);
  const [restartOpen, setRestartOpen] = useState(false);
  const [deactivateCoreOpen, setDeactivateCoreOpen] = useState(false);
  const [activatingCoreType, setActivatingCoreType] = useState<string | null>(null);
  const [conflictDialog, setConflictDialog] = useState<{
    title: string;
    description: string;
    blockingItemsHeading: string;
    blockingItems: BlockingItemLink[];
  } | null>(null);

  const detailQuery = useQuery({
    ...nodesQueries.detail(validNodeId ?? 0),
    enabled: validNodeId !== null,
    retry: false,
  });

  const isNotFoundError =
    detailQuery.isError && detailQuery.error instanceof ApiError && detailQuery.error.status === 404;

  const syncMutation = useMutation({
    mutationFn: () => nodesApi.sync(validNodeId!),
    onSuccess: (res) => {
      void queryClient.invalidateQueries({ queryKey: nodesKeys.detail(validNodeId!) });
      void queryClient.invalidateQueries({ queryKey: clusterKeys.pending() });
      toast({
        severity: 'success',
        title: t('nodes.toasts.syncedTitle'),
        description: t('nodes.toasts.syncedShortDescription', { hash: res.config_hash.slice(0, 8) }),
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
    mutationFn: () => nodesApi.restart(validNodeId!),
    onSuccess: (res) => {
      setRestartOpen(false);
      void queryClient.invalidateQueries({ queryKey: nodesKeys.detail(validNodeId!) });
      void queryClient.invalidateQueries({ queryKey: clusterKeys.pending() });
      toast({
        severity: 'success',
        title: t('nodes.toasts.restartedTitle'),
        description: t('nodes.toasts.restartedShortDescription', { version: res.xray_version || 'ok' }),
      });
    },
    onError: (err) => {
      setRestartOpen(false);
      toast({
        severity: 'error',
        title: t('nodes.toasts.coreRestartFailedTitle'),
        description: err instanceof Error ? err.message : t('nodes.toasts.restartFailedFallback'),
      });
    },
  });

  const deleteMutation = useMutation({
    mutationFn: () => nodesApi.remove(validNodeId!),
    onSuccess: () => {
      setDeleteOpen(false);
      void queryClient.invalidateQueries({ queryKey: nodesKeys.all() });
      void queryClient.invalidateQueries({ queryKey: clusterKeys.pending() });
      toast({ severity: 'success', title: t('nodes.toasts.nodeDeletedGeneric') });
      void navigate({ to: '/nodes' });
    },
    onError: (err) => {
      setDeleteOpen(false);
      if (err instanceof ApiError && err.status === 409) {
        const blockingItems: BlockingItemLink[] = (detailQuery.data?.chains ?? []).map((c) => ({
          label: `${c.name} (${c.enabled ? t('common.enabled') : t('common.disabled')})`,
          to: `/chains?chain=${c.id}`,
        }));
        setConflictDialog({
          title: t('nodes.dialogs.cannotDeleteTitle'),
          description: err.error,
          blockingItemsHeading: t('common.dialog.blockingDeletion'),
          blockingItems,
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

  const formatCoreDriverLabel = (coreType: string) =>
    coreType === 'none'
      ? t('nodes.coreDriver.noneOption')
      : coreType === 'haproxy'
        ? t('nodes.coreDriver.haproxyOption')
        : coreType === 'singbox'
          ? t('nodes.coreDriver.singboxOption')
          : coreType === 'xray'
            ? t('nodes.coreDriver.xrayOption')
            : coreType;

  const commitTabChange = (next: NodeDetailTab) => {
    setConfigDirty(false);
    setPendingTabSwitch(null);
    updateParams({ tab: next });
  };

  const switchCoreMutation = useMutation({
    mutationFn: async ({ coreType }: SwitchCoreMutationVars) => {
      const res = await nodesApi.switchCore(validNodeId!, coreType);
      const activeCore = res.core_type || res.node.core_type;
      const provisioned = await ensureNodeRealityIdentity(validNodeId!, activeCore, res.node);
      return provisioned ? { ...res, node: provisioned } : res;
    },
    onSuccess: (res, { coreType, openCoreOnSuccess }) => {
      setDeactivateCoreOpen(false);
      setActivatingCoreType(null);
      setConfigDirty(false);
      void queryClient.invalidateQueries({ queryKey: nodesKeys.detail(validNodeId!) });
      void queryClient.invalidateQueries({ queryKey: nodesKeys.config(validNodeId!, false) });
      void queryClient.invalidateQueries({ queryKey: nodesKeys.config(validNodeId!, true) });
      void queryClient.invalidateQueries({ queryKey: nodesKeys.all() });
      void queryClient.invalidateQueries({ queryKey: clusterKeys.pending() });

      const resolvedCore = res.core_type || res.node.core_type || coreType;
      if (resolvedCore === 'none') {
        toast({
          severity: 'success',
          title: t('nodes.coreTab.deactivatedTitle'),
          description: t('nodes.coreTab.deactivatedDescription', { name: res.node.name }),
        });
      } else {
        toast({
          severity: 'success',
          title: t('nodes.coreDriver.switchedTitle'),
          description: t('nodes.coreDriver.switchedDescription', {
            name: res.node.name,
            target: formatCoreDriverLabel(resolvedCore),
          }),
        });
      }

      if (openCoreOnSuccess && activeTab !== 'core') {
        commitTabChange('core');
      }
    },
    onError: (err, { coreType }) => {
      setDeactivateCoreOpen(false);
      setActivatingCoreType(null);
      if (err instanceof ApiError && err.status === 409) {
        if (err.code === 'core_unavailable') {
          setConflictDialog({
            title: t('nodes.coreDriver.conflictTitle'),
            description: t('nodes.coreDriver.unavailableDescription', {
              target: formatCoreDriverLabel(coreType),
              reason: err.error,
            }),
            blockingItemsHeading: t('common.dialog.blockingCoreSwitch'),
            blockingItems: [],
          });
          return;
        }
        const blockingItems: BlockingItemLink[] = (detailQuery.data?.chains ?? []).map((c) => ({
          label: `${c.name} (${c.enabled ? t('common.enabled') : t('common.disabled')})`,
          to: `/chains?chain=${c.id}`,
        }));
        if (coreType === 'none') {
          setConflictDialog({
            title: t('nodes.coreTab.cannotDeactivateTitle'),
            description: t('nodes.coreTab.cannotDeactivateDescription', { reason: err.error }),
            blockingItemsHeading: t('common.dialog.blockingCoreDeactivate'),
            blockingItems,
          });
          return;
        }
        setConflictDialog({
          title: t('nodes.coreDriver.conflictTitle'),
          description: t('nodes.coreDriver.conflictDescription', {
            target: formatCoreDriverLabel(coreType),
            reason: err.error,
          }),
          blockingItemsHeading: t('common.dialog.blockingCoreSwitch'),
          blockingItems,
        });
        return;
      }
      toast({
        severity: 'error',
        title: t('nodes.coreDriver.switchFailedTitle'),
        description: err instanceof Error ? err.message : t('nodes.coreDriver.switchFailedFallback'),
      });
    },
  });

  const handleTabSelect = (next: NodeDetailTab) => {
    if (next === activeTab) return;
    if (activeTab === 'core' && configDirty) {
      setPendingTabSwitch(next);
      return;
    }
    commitTabChange(next);
  };

  const activateCoreAndConfigure = (coreType: 'xray' | 'haproxy' | 'singbox') => {
    setActivatingCoreType(coreType);
    switchCoreMutation.mutate({ coreType, openCoreOnSuccess: true });
  };

  const confirmDeactivateCore = () => {
    switchCoreMutation.mutate({ coreType: 'none' });
  };

  return {
    validNodeId,
    activeTab,
    chartRange,
    setChartRange,
    configDirty,
    setConfigDirty,
    pendingTabSwitch,
    setPendingTabSwitch,
    commitTabChange,
    handleTabSelect,
    detailQuery,
    isNotFoundError,
    deleteOpen,
    setDeleteOpen,
    restartOpen,
    setRestartOpen,
    deactivateCoreOpen,
    setDeactivateCoreOpen,
    activatingCoreType,
    activateCoreAndConfigure,
    confirmDeactivateCore,
    formatCoreDriverLabel,
    switchCoreMutation,
    conflictDialog,
    setConflictDialog,
    syncMutation,
    restartMutation,
    deleteMutation,
    navigateToNodes: () => void navigate({ to: '/nodes' }),
  };
}
