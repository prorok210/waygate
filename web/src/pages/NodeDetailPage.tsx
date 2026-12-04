import { useState } from 'react';
import { useParams } from '@tanstack/react-router';
import { useQuery } from '@tanstack/react-query';
import type { InstallNodeCoreRequest } from '@/api/types';
import { formatUtcTimestamp } from '@/common/format';
import { ConfirmDialog, EmptyState, NavNodes, Skeleton, SubHeaderStrip, Tabs } from '@/common/ui';
import type { TabItem } from '@/common/ui';
import { useI18n } from '@/i18n';
import { chainsQueries } from '@/modules/chains';
import {
  NodeChainsAndTopologyTab,
  NodeConfigWorkbench,
  NodeCoreSetupView,
  NodeDetailActions,
  NodeDetailHeader,
  NodeHostDiagnosticsTab,
  NodeIPAndProvidersTab,
  NodeOverviewTab,
  XrayInstallDialog,
  isInstalledCoreUnavailable,
  isNodeCoreConfigured,
  nodesQueries,
  resolveInstalledXrayInfo,
  useNodeCoreInstall,
  useNodeDetail,
} from '@/modules/nodes';
import type { NodeDetailTab } from '@/modules/nodes';
import { metricsQueries } from '@/modules/overview';

export function NodeDetailPage() {
  const { id } = useParams({ strict: false });
  const { t } = useI18n();
  const state = useNodeDetail(id);
  const [xrayInstallOpen, setXrayInstallOpen] = useState(false);

  const coreInstall = useNodeCoreInstall(state.validNodeId, Boolean(state.detailQuery.data));

  const timeseriesQuery = useQuery({
    ...metricsQueries.timeseries(state.validNodeId ?? 0, state.chartRange),
    enabled: state.validNodeId !== null && state.activeTab === 'overview',
  });

  const allChainsQuery = useQuery({
    ...chainsQueries.list(),
    enabled: state.validNodeId !== null && state.activeTab === 'config',
  });

  const allNodesQuery = useQuery({
    ...nodesQueries.list(undefined),
    enabled: state.validNodeId !== null && state.activeTab === 'config',
  });

  if (state.validNodeId === null) {
    return (
      <EmptyState
        icon={<NavNodes size={20} />}
        title={t('nodes.detail.invalidIdTitle')}
        description={t('nodes.detail.invalidIdDescription')}
        primaryAction={{ label: t('nodes.detail.backToNodes'), onClick: state.navigateToNodes }}
      />
    );
  }

  if (state.detailQuery.isLoading) {
    return (
      <div className="flex flex-col gap-4">
        <Skeleton variant="card" />
        <Skeleton variant="chart" />
      </div>
    );
  }

  if (state.detailQuery.isError) {
    if (state.isNotFoundError) {
      return (
        <div className="flex flex-col gap-4">
          <SubHeaderStrip
            breadcrumbs={[
              { label: t('nodes.title'), to: '/nodes' },
              { label: t('nodes.breadcrumbNotFound') },
            ]}
            title={t('nodes.detail.notFoundTitle')}
          />
          <EmptyState
            icon={<NavNodes size={20} />}
            title={t('nodes.detail.notFoundHeading')}
            description={t('nodes.detail.notFoundDescription', { id: state.validNodeId })}
            primaryAction={{ label: t('nodes.detail.backToNodes'), onClick: state.navigateToNodes }}
          />
        </div>
      );
    }

    return (
      <EmptyState
        icon={<NavNodes size={20} />}
        title={t('nodes.detail.loadFailedTitle')}
        description={
          state.detailQuery.error instanceof Error
            ? state.detailQuery.error.message
            : t('nodes.detail.loadFailedFallback')
        }
        primaryAction={{ label: t('nodes.detail.retry'), onClick: () => void state.detailQuery.refetch() }}
        secondaryAction={{ label: t('nodes.detail.backToNodes'), onClick: state.navigateToNodes }}
      />
    );
  }

  const detail = state.detailQuery.data;
  if (!detail) return null;

  const { node, chains, ip_provider } = detail;
  const canRebootVm = Boolean(ip_provider?.capabilities.can_reboot_server);
  const coreConfigured = isNodeCoreConfigured(node);
  const xrayInfo = resolveInstalledXrayInfo(node);

  const openXrayInstallDialog = () => {
    coreInstall.installMutation.reset();
    setXrayInstallOpen(true);
  };

  const handleSubmitXrayInstall = async (request: InstallNodeCoreRequest) => {
    try {
      await coreInstall.startInstall(request);
      setXrayInstallOpen(false);
    } catch {
      // Inline error state is rendered inside XrayInstallDialog from installMutation.error.
    }
  };

  const pendingTargetCore = state.pendingCoreType ?? node.core_type ?? 'none';
  const pendingTargetLabel = state.formatCoreDriverLabel(pendingTargetCore);
  const targetCoreMissingOnAgent =
    state.pendingCoreType !== null && isInstalledCoreUnavailable(node, state.pendingCoreType);

  const baseSwitchDescription =
    pendingTargetCore === 'none'
      ? t('nodes.coreDriver.confirmDisableDescription')
      : t('nodes.coreDriver.confirmDescription', { target: pendingTargetLabel });
  const switchConfirmDescription = targetCoreMissingOnAgent
    ? `${baseSwitchDescription} ${t('nodes.coreDriver.confirmNotInstalledWarning', { target: pendingTargetLabel })}`
    : baseSwitchDescription;

  const tabItems: TabItem<NodeDetailTab>[] = [
    {
      id: 'node-tab-overview',
      panelId: 'node-tabpanel-overview',
      value: 'overview',
      label: t('nodes.tabs.overview'),
      content: (
        <NodeOverviewTab
          key={node.id}
          detail={detail}
          points={timeseriesQuery.data?.points ?? []}
          range={state.chartRange}
          onRangeChange={state.setChartRange}
          loading={timeseriesQuery.isLoading}
          error={timeseriesQuery.error instanceof Error ? timeseriesQuery.error.message : null}
          onRetry={() => void timeseriesQuery.refetch()}
          onOpenConfigTab={() => state.handleTabSelect('config')}
        />
      ),
    },
    {
      id: 'node-tab-host',
      panelId: 'node-tabpanel-host',
      value: 'host',
      label: t('nodes.tabs.diagnostics'),
      content: <NodeHostDiagnosticsTab key={node.id} nodeId={node.id} />,
    },
    {
      id: 'node-tab-config',
      panelId: 'node-tabpanel-config',
      value: 'config',
      label: t('nodes.tabs.config'),
      content:
        !coreConfigured || state.activatingCoreType !== null ? (
          <NodeCoreSetupView
            key={`${node.id}-setup`}
            node={node}
            activatingCore={state.activatingCoreType}
            onActivateCore={state.activateCoreAndConfigure}
            installActive={coreInstall.isActive}
            onOpenXrayInstall={openXrayInstallDialog}
          />
        ) : state.switchCoreMutation.isPending ? (
          <div className="flex flex-col gap-4">
            <Skeleton variant="card" />
            <Skeleton variant="card" />
          </div>
        ) : (
          <NodeConfigWorkbench
            key={`${node.id}-${node.core_type}`}
            nodeId={node.id}
            agentAddr={node.agent_addr}
            node={node}
            chains={allChainsQuery.data?.items ?? chains}
            nodes={allNodesQuery.data?.items ?? [node]}
            hideCoreSwitcher
            onDirtyChange={state.setConfigDirty}
          />
        ),
    },
    {
      id: 'node-tab-chains',
      panelId: 'node-tabpanel-chains',
      value: 'chains',
      label: t('nodes.tabs.chainsWithCount', { count: chains.length }),
      content: <NodeChainsAndTopologyTab key={node.id} node={node} chains={chains} />,
    },
    {
      id: 'node-tab-ip',
      panelId: 'node-tabpanel-ip',
      value: 'ip',
      label: t('nodes.tabs.ipProviders'),
      content: <NodeIPAndProvidersTab key={node.id} detail={detail} />,
    },
  ];

  const activeTabLabel =
    tabItems.find((item) => item.value === state.activeTab)?.label ?? t('nodes.tabs.overview');

  return (
    <div className="flex flex-col gap-5">
      <SubHeaderStrip
        breadcrumbs={[
          { label: t('nodes.title'), to: '/nodes' },
          { label: node.name },
          { label: activeTabLabel },
        ]}
        title={node.name}
        freshness={t('nodes.detail.freshness', {
          updated: formatUtcTimestamp(node.updated_at),
          addr: node.agent_addr,
        })}
        actions={
          <NodeDetailActions
            enabled={node.enabled}
            coreConfigured={coreConfigured}
            canRebootVm={canRebootVm}
            syncPending={state.syncMutation.isPending}
            restartPending={state.restartMutation.isPending}
            onSync={() => state.syncMutation.mutate()}
            onRestart={() => state.setRestartOpen(true)}
            onReboot={() => state.setRebootOpen(true)}
            onDelete={() => state.setDeleteOpen(true)}
          />
        }
      />

      <NodeDetailHeader
        detail={detail}
        coreSwitchPending={state.switchCoreMutation.isPending}
        onRequestCoreSwitch={state.setPendingCoreType}
        coreInstallStatus={coreInstall.visibleStatus}
        coreInstallActive={coreInstall.isActive}
        onOpenXrayInstall={openXrayInstallDialog}
        onDismissCoreInstall={coreInstall.dismissBanner}
      />

      <Tabs<NodeDetailTab>
        aria-label={t('nodes.tabs.ariaLabel')}
        value={state.activeTab}
        onValueChange={state.handleTabSelect}
        items={tabItems}
      />

      <ConfirmDialog
        open={state.pendingTabSwitch !== null}
        onOpenChange={(next) => {
          if (!next) state.setPendingTabSwitch(null);
        }}
        variant="destructive"
        title={t('nodes.dialogs.discardTabTitle')}
        description={t('nodes.dialogs.discardTabDescription')}
        confirmLabel={t('nodes.dialogs.discardAndSwitch')}
        onConfirm={() => {
          if (state.pendingTabSwitch) state.commitTabChange(state.pendingTabSwitch);
        }}
      />

      <ConfirmDialog
        open={state.restartOpen}
        onOpenChange={state.setRestartOpen}
        variant="destructive"
        title={t('nodes.dialogs.restartTitle', { name: node.name })}
        description={t('nodes.dialogs.restartDescription')}
        confirmLabel={t('nodes.restartCore')}
        loading={state.restartMutation.isPending}
        onConfirm={() => state.restartMutation.mutate()}
      />

      <ConfirmDialog
        open={state.rebootOpen}
        onOpenChange={state.setRebootOpen}
        variant="destructive"
        title={t('nodes.dialogs.rebootTitle', { name: node.name })}
        description={t('nodes.dialogs.rebootDescription')}
        confirmLabel={t('nodes.rebootVm')}
        loading={state.rebootMutation.isPending}
        onConfirm={() => state.rebootMutation.mutate()}
      />

      <ConfirmDialog
        open={state.deleteOpen}
        onOpenChange={state.setDeleteOpen}
        variant="destructive"
        title={t('nodes.dialogs.deleteTitle', { name: node.name })}
        description={t('nodes.dialogs.deleteDetailDescription')}
        confirmLabel={t('nodes.deleteNode')}
        loading={state.deleteMutation.isPending}
        onConfirm={() => state.deleteMutation.mutate()}
      />

      <ConfirmDialog
        open={state.pendingCoreType !== null}
        onOpenChange={(next) => {
          if (!next && !state.switchCoreMutation.isPending) state.setPendingCoreType(null);
        }}
        variant="destructive"
        title={t('nodes.coreDriver.confirmTitle', {
          name: node.name,
          target: pendingTargetLabel,
        })}
        description={switchConfirmDescription}
        confirmLabel={t('nodes.coreDriver.confirmAction')}
        cancelLabel={t('nodes.dialogs.cancel')}
        loading={state.switchCoreMutation.isPending}
        onConfirm={state.confirmCoreSwitch}
      />

      <XrayInstallDialog
        open={xrayInstallOpen}
        onOpenChange={(next) => {
          if (!next) coreInstall.installMutation.reset();
          setXrayInstallOpen(next);
        }}
        nodeName={node.name}
        installedVersion={xrayInfo.state === 'installed' ? xrayInfo.version : undefined}
        managed={xrayInfo.managed}
        submitting={coreInstall.installMutation.isPending}
        submitError={coreInstall.installMutation.error}
        onSubmit={handleSubmitXrayInstall}
        onClearError={() => coreInstall.installMutation.reset()}
      />

      <ConfirmDialog
        open={Boolean(state.conflictDialog)}
        onOpenChange={(next) => {
          if (!next) state.setConflictDialog(null);
        }}
        variant="conflict-409"
        title={state.conflictDialog?.title ?? t('nodes.dialogs.conflictFallbackTitle')}
        description={state.conflictDialog?.description ?? ''}
        blockingItemsHeading={
          state.conflictDialog?.blockingItemsHeading ?? t('common.dialog.blockingDeletion')
        }
        blockingItems={state.conflictDialog?.blockingItems}
        confirmLabel={t('nodes.dialogs.close')}
        closeLabel={t('common.dialog.closeAria')}
      />
    </div>
  );
}
