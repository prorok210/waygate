import { useState } from 'react';
import { useParams } from '@tanstack/react-router';
import { useQuery } from '@tanstack/react-query';
import type { Schemas } from '@/api/types';
import { formatUtcTimestamp } from '@/common/format';
import {
  ConfirmDialog,
  EmptyState,
  NavNodes,
  Skeleton,
  StatusBadge,
  SubHeaderStrip,
  Tabs,
} from '@/common/ui';
import type { TabItem } from '@/common/ui';
import { useI18n } from '@/i18n';
import { isOwnerRole, useOptionalAuth } from '@/modules/auth';
import { chainsQueries } from '@/modules/chains';
import { clusterQueries } from '@/modules/cluster';
import { MirrorFormDrawer, NodeMirrorsCompactList } from '@/modules/mirrors';
import {
  NodeCoreTab,
  XrayInstallDialog,
  useNodeCoreInstall,
  useNodeCoreReleases,
} from '@/modules/node-config';
import {
  EditNodeDrawer,
  NodeDetailActions,
  NodeDetailNotices,
  NodeIPAndProvidersTab,
  NodeOverviewTab,
  NodeTelemetryTab,
  nodesQueries,
  resolveInstalledCoreInfo,
  useNodeDetail,
  useNodeHostDiagnostics,
  useNodePkiRevoke,
} from '@/modules/nodes';
import type { NodeDetailTab } from '@/modules/nodes';
import { metricsQueries } from '@/modules/overview';
import { NodeDetailPkiDialogs } from './NodeDetailPkiDialogs';

export function NodeDetailPage() {
  const { id } = useParams({ strict: false });
  const { t } = useI18n();
  const auth = useOptionalAuth();
  const isOwner = isOwnerRole(auth?.admin?.role);
  const canMutate = auth.canMutate;
  const state = useNodeDetail(id);
  const [editOpen, setEditOpen] = useState(false);
  const [installCoreTarget, setInstallCoreTarget] = useState<'xray' | 'singbox' | null>(null);
  const [mirrorDrawerOpen, setMirrorDrawerOpen] = useState(false);
  const [editingMirror, setEditingMirror] = useState<Schemas['MirrorDTO'] | null>(null);

  const pkiRevoke = useNodePkiRevoke(state.validNodeId, state.detailQuery.data?.node.name ?? '');
  const coreInstall = useNodeCoreInstall(state.validNodeId, Boolean(state.detailQuery.data));
  const hostInfo = useNodeHostDiagnostics(state.validNodeId ?? 0, Boolean(state.detailQuery.data));
  const coreReleases = useNodeCoreReleases(state.validNodeId, installCoreTarget, hostInfo.info?.arch);
  const pendingQuery = useQuery(clusterQueries.pending());

  const timeseriesQuery = useQuery({
    ...metricsQueries.timeseries(state.validNodeId ?? 0, state.chartRange),
    enabled: state.validNodeId !== null && state.activeTab === 'telemetry',
  });

  const allChainsQuery = useQuery({
    ...chainsQueries.list(),
    enabled: state.validNodeId !== null && state.activeTab === 'core',
  });

  const allNodesQuery = useQuery({
    ...nodesQueries.list(undefined),
    enabled: state.validNodeId !== null && state.activeTab === 'core',
  });

  const isReverseNode =
    (state.detailQuery.data?.node.connection_mode ?? 'direct').trim().toLowerCase() === 'reverse';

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
        <Skeleton variant="card" className="h-24" />
        <Skeleton variant="card" className="h-52" />
        <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
          <Skeleton variant="chart" />
          <Skeleton variant="chart" />
        </div>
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

  const { node, chains } = detail;
  const isNodePendingApply =
    Array.isArray(pendingQuery.data?.nodes) &&
    pendingQuery.data.nodes.some((entry) => entry.node_id === node.id);
  const xrayInfo = resolveInstalledCoreInfo(node, 'xray');
  const singboxInfo = resolveInstalledCoreInfo(node, 'singbox');
  const activeCoreLabel = state.formatCoreDriverLabel(node.core_type || 'none');

  const openCoreTab = () => state.handleTabSelect('core');
  const openProvidersTab = () => state.handleTabSelect('ip');

  const openCoreInstallDialog = (target: 'xray' | 'singbox') => {
    coreInstall.installMutation.reset();
    setInstallCoreTarget(target);
  };

  const handleSubmitCoreInstall = async (request: Schemas['InstallNodeCoreRequest']) => {
    try {
      await coreInstall.startInstall(request);
      setInstallCoreTarget(null);
    } catch {
      // Inline error state is rendered inside XrayInstallDialog from installMutation.error.
    }
  };

  const mirrorsSlot = (
    <NodeMirrorsCompactList
      node={node}
      onAddMirror={() => {
        setEditingMirror(null);
        setMirrorDrawerOpen(true);
      }}
      onEditMirror={(mirror) => {
        setEditingMirror(mirror);
        setMirrorDrawerOpen(true);
      }}
      canMutate={canMutate}
    />
  );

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
          mirrorsSlot={mirrorsSlot}
          onOpenCoreTab={openCoreTab}
          onOpenProvidersTab={openProvidersTab}
          hostInfo={hostInfo.info}
          hostInfoLoading={hostInfo.isLoading}
          hostInfoFetching={hostInfo.isFetching}
          hostInfoError={hostInfo.errorInfo}
          onRefreshHostInfo={hostInfo.refetch}
          canMutate={canMutate}
        />
      ),
    },
    {
      id: 'node-tab-telemetry',
      panelId: 'node-tabpanel-telemetry',
      value: 'telemetry',
      label: t('nodes.tabs.telemetry'),
      content: (
        <NodeTelemetryTab
          key={node.id}
          detail={detail}
          hostInfo={hostInfo.info}
          points={timeseriesQuery.data?.points ?? []}
          range={state.chartRange}
          onRangeChange={state.setChartRange}
          loading={timeseriesQuery.isLoading}
          error={timeseriesQuery.error instanceof Error ? timeseriesQuery.error.message : null}
          onRetry={() => void timeseriesQuery.refetch()}
        />
      ),
    },
    {
      id: 'node-tab-core',
      panelId: 'node-tabpanel-core',
      value: 'core',
      label: t('nodes.tabs.core'),
      content: (
        <NodeCoreTab
          key={`${node.id}-${node.core_type}`}
          detail={detail}
          chains={allChainsQuery.data?.items ?? chains}
          nodes={allNodesQuery.data?.items ?? [node]}
          activatingCore={state.activatingCoreType}
          coreSwitchPending={state.switchCoreMutation.isPending}
          syncPending={state.syncMutation.isPending}
          restartPending={state.restartMutation.isPending}
          coreInstallStatus={coreInstall.visibleStatus}
          coreInstallActive={coreInstall.isActive}
          onActivateCore={state.activateCoreAndConfigure}
          onDeactivateCore={() => state.setDeactivateCoreOpen(true)}
          onSync={() => state.syncMutation.mutate()}
          onRestart={() => state.setRestartOpen(true)}
          onOpenXrayInstall={() => openCoreInstallDialog('xray')}
          onOpenSingboxInstall={() => openCoreInstallDialog('singbox')}
          onDismissCoreInstall={coreInstall.dismissBanner}
          onRefreshNode={() => void state.detailQuery.refetch()}
          refreshingNode={state.detailQuery.isFetching}
          onDirtyChange={state.setConfigDirty}
          canMutate={canMutate}
        />
      ),
    },
    {
      id: 'node-tab-ip',
      panelId: 'node-tabpanel-ip',
      value: 'ip',
      label: t('nodes.tabs.ipProviders'),
      content: (
        <NodeIPAndProvidersTab
          key={node.id}
          detail={detail}
          onEditNode={() => setEditOpen(true)}
          canMutate={canMutate}
        />
      ),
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
        titleExtra={
          isNodePendingApply || !node.enabled ? (
            <div className="flex flex-wrap items-center gap-1.5">
              {isNodePendingApply ? (
                <span data-testid="node-pending-apply-badge" className="inline-flex">
                  <StatusBadge variant="drifted" label={t('nodes.pendingApplyBadge')} size="sm" />
                </span>
              ) : null}
              {!node.enabled ? (
                <StatusBadge variant="disabled" label={t('nodes.decommissionedBadge')} size="sm" />
              ) : null}
            </div>
          ) : null
        }
        freshness={t('nodes.detail.freshness', {
          updated: formatUtcTimestamp(node.updated_at),
        })}
        actions={
          <NodeDetailActions
            refreshing={state.detailQuery.isFetching || hostInfo.isFetching || timeseriesQuery.isFetching}
            onRefresh={() => {
              void state.detailQuery.refetch();
              hostInfo.refetch();
              if (state.activeTab === 'telemetry') {
                void timeseriesQuery.refetch();
              }
            }}
            onEdit={() => setEditOpen(true)}
            onDelete={() => state.setDeleteOpen(true)}
            canRevokeCert={isOwner}
            onRevokeCert={pkiRevoke.openDialog}
            canMutate={canMutate}
          />
        }
      />

      <NodeDetailNotices
        detail={detail}
        coreInstallStatus={coreInstall.visibleStatus}
        showInstallNotice={coreInstall.isActive && state.activeTab !== 'core'}
        onOpenCoreTab={openCoreTab}
      />

      <Tabs<NodeDetailTab>
        variant="underline"
        aria-label={t('nodes.tabs.ariaLabel')}
        value={state.activeTab}
        onValueChange={state.handleTabSelect}
        items={tabItems}
      />

      <EditNodeDrawer open={editOpen} onOpenChange={setEditOpen} node={node} />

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
        open={state.deactivateCoreOpen}
        onOpenChange={(next) => {
          if (!next && !state.switchCoreMutation.isPending) state.setDeactivateCoreOpen(false);
        }}
        variant="destructive"
        title={t('nodes.coreTab.deactivateConfirmTitle', { name: node.name })}
        description={t('nodes.coreTab.deactivateConfirmDescription', { core: activeCoreLabel })}
        confirmLabel={t('nodes.coreTab.deactivateConfirmAction')}
        cancelLabel={t('nodes.dialogs.cancel')}
        loading={state.switchCoreMutation.isPending}
        onConfirm={state.confirmDeactivateCore}
      />

      <XrayInstallDialog
        open={installCoreTarget !== null}
        onOpenChange={(next) => {
          if (!next) {
            coreInstall.installMutation.reset();
            setInstallCoreTarget(null);
          }
        }}
        nodeName={node.name}
        coreType={installCoreTarget ?? 'xray'}
        installedVersion={
          (installCoreTarget === 'singbox' ? singboxInfo : xrayInfo).state === 'installed'
            ? (installCoreTarget === 'singbox' ? singboxInfo : xrayInfo).version
            : undefined
        }
        managed={(installCoreTarget === 'singbox' ? singboxInfo : xrayInfo).managed}
        releaseCatalog={coreReleases}
        submitting={coreInstall.installMutation.isPending}
        submitError={coreInstall.installMutation.error}
        onSubmit={handleSubmitCoreInstall}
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

      {isReverseNode ? (
        <MirrorFormDrawer
          open={mirrorDrawerOpen}
          onOpenChange={setMirrorDrawerOpen}
          editingMirror={editingMirror}
          defaultNodeId={node.id}
          nodes={[node]}
        />
      ) : null}

      {isOwner ? (
        <NodeDetailPkiDialogs node={node} mtlsCert={detail.mtls_cert} pkiRevoke={pkiRevoke} />
      ) : null}
    </div>
  );
}
