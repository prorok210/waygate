import { useState } from 'react';
import { useNavigate } from '@tanstack/react-router';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '@/api/client';
import type { TimeseriesRange } from '@/api/types';
import { useSyncedSearchParams } from '@/common/hooks/useSyncedSearchParams';
import { useToast } from '@/common/ui';
import type { BlockingItemLink } from '@/common/ui';
import { useI18n } from '@/i18n';
import { nodesApi, nodesKeys, nodesQueries } from '../api/nodes.queries';

export type NodeDetailTab = 'overview' | 'host' | 'config' | 'chains' | 'ip';

export function parseNodeDetailTab(raw: string | null): NodeDetailTab {
  if (raw === 'host' || raw === 'config' || raw === 'chains' || raw === 'ip') {
    return raw;
  }
  return 'overview';
}

interface SwitchCoreMutationVars {
  coreType: string;
  openConfigOnSuccess?: boolean;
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
  const [chartRange, setChartRange] = useState<TimeseriesRange>('24h');
  const [configDirty, setConfigDirty] = useState(false);
  const [pendingTabSwitch, setPendingTabSwitch] = useState<NodeDetailTab | null>(null);
  const [deleteOpen, setDeleteOpen] = useState(false);
  const [restartOpen, setRestartOpen] = useState(false);
  const [rebootOpen, setRebootOpen] = useState(false);
  const [pendingCoreType, setPendingCoreType] = useState<string | null>(null);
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

  const rebootMutation = useMutation({
    mutationFn: () => nodesApi.reboot(validNodeId!),
    onSuccess: (res) => {
      setRebootOpen(false);
      toast({
        severity: 'success',
        title: t('nodes.toasts.rebootTriggeredTitle'),
        description: t('nodes.toasts.rebootTriggeredDescription', {
          serverId: res.server_id,
          status: res.status ?? 'accepted',
        }),
      });
    },
    onError: (err) => {
      setRebootOpen(false);
      toast({
        severity: 'error',
        title: t('nodes.toasts.rebootFailedTitle'),
        description: err instanceof Error ? err.message : t('nodes.toasts.rebootFailedFallback'),
      });
    },
  });

  const deleteMutation = useMutation({
    mutationFn: () => nodesApi.remove(validNodeId!),
    onSuccess: () => {
      setDeleteOpen(false);
      void queryClient.invalidateQueries({ queryKey: nodesKeys.all() });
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
      const currentNode = detailQuery.data?.node;
      if (
        coreType === 'xray' &&
        currentNode &&
        (!currentNode.reality_public_key || !currentNode.reality_sni)
      ) {
        try {
          const patch: Record<string, unknown> = {};
          if (!currentNode.reality_public_key) {
            const pair = await nodesApi.realityKeygen();
            patch.reality_private_key = pair.private_key;
            patch.reality_public_key = pair.public_key;
            if (!currentNode.reality_short_id && pair.short_id) {
              patch.reality_short_id = pair.short_id;
            }
          }
          if (!currentNode.reality_sni) {
            const safeLabel =
              currentNode.name
                .toLowerCase()
                .replace(/[^a-z0-9-]+/g, '-')
                .replace(/^-+|-+$/g, '') || 'node';
            patch.reality_sni = currentNode.public_domain || `${safeLabel}.example.com`;
          }
          await nodesApi.patch(validNodeId!, patch);
        } catch {
          // Proceed with switchCore so backend validation/conflict errors surface normally.
        }
      }
      return nodesApi.switchCore(validNodeId!, coreType);
    },
    onSuccess: (res, { coreType, openConfigOnSuccess }) => {
      setPendingCoreType(null);
      setActivatingCoreType(null);
      setConfigDirty(false);
      void queryClient.invalidateQueries({ queryKey: nodesKeys.detail(validNodeId!) });
      void queryClient.invalidateQueries({ queryKey: nodesKeys.config(validNodeId!, false) });
      void queryClient.invalidateQueries({ queryKey: nodesKeys.config(validNodeId!, true) });
      void queryClient.invalidateQueries({ queryKey: nodesKeys.all() });
      toast({
        severity: 'success',
        title: t('nodes.coreDriver.switchedTitle'),
        description: t('nodes.coreDriver.switchedDescription', {
          name: res.node.name,
          target: formatCoreDriverLabel(res.core_type || res.node.core_type || coreType),
        }),
      });
      if (openConfigOnSuccess && activeTab !== 'config') {
        commitTabChange('config');
      }
    },
    onError: (err, { coreType }) => {
      setPendingCoreType(null);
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
    if (activeTab === 'config' && configDirty) {
      setPendingTabSwitch(next);
      return;
    }
    commitTabChange(next);
  };

  const activateCoreAndConfigure = (coreType: 'xray' | 'haproxy') => {
    setActivatingCoreType(coreType);
    switchCoreMutation.mutate({ coreType, openConfigOnSuccess: true });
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
    rebootOpen,
    setRebootOpen,
    pendingCoreType,
    setPendingCoreType,
    activatingCoreType,
    activateCoreAndConfigure,
    formatCoreDriverLabel,
    confirmCoreSwitch: () => {
      if (pendingCoreType) switchCoreMutation.mutate({ coreType: pendingCoreType });
    },
    switchCoreMutation,
    conflictDialog,
    setConflictDialog,
    syncMutation,
    restartMutation,
    rebootMutation,
    deleteMutation,
    navigateToNodes: () => void navigate({ to: '/nodes' }),
  };
}
