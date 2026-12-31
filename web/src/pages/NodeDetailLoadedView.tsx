import { useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { Link } from '@tanstack/react-router';
import type { Schemas } from '@/api/types';
import { useOverlayLabels } from '@/common/overlayLabels';
import { Button, Refresh, SegmentedControl, StatusBadge, Tabs } from '@/common/ui';
import type { TabItem } from '@/common/ui';
import { useI18n, useTelemetryChartLabels } from '@/i18n';
import { chainsQueries } from '@/modules/chains';
import { clusterQueries } from '@/modules/cluster';
import { NodeMirrorsCompactList, type MirrorRecordDTO } from '@/modules/mirrors';
import {
  NodeCoreStatusMeta,
  NodeCoreTab,
  NodeCoreTabActions,
  NodeTlsCertsCompactRow,
  useNodeCoreInstall,
  useNodeCoreReleases,
} from '@/modules/node-config';
import {
  EditNodeDrawer,
  NodeDetailActions,
  NodeDetailNotices,
  NodeIpDriftBanner,
  NodeOverviewTab,
  NodeTelemetryTab,
  isNodeCoreConfigured,
  nodesQueries,
  useNodeHostDiagnostics,
  useNodeIPAndProviders,
  useNodePkiRevoke,
} from '@/modules/nodes';
import type { NodeDetailTab, useNodeDetail } from '@/modules/nodes';
import { metricsQueries } from '@/modules/overview';
import { NodeDetailActionDialogs } from './NodeDetailActionDialogs';
import { NodeDetailNetworkDrawers } from './NodeDetailNetworkDrawers';
import { NodeDetailPkiDialogs } from './NodeDetailPkiDialogs';

const TELEMETRY_RANGES: readonly Schemas['TimeseriesRange'][] = ['1h', '6h', '24h', '7d'];

export interface NodeDetailLoadedViewProps {
  detail: Schemas['NodeDetailDTO'];
  state: ReturnType<typeof useNodeDetail>;
  isOwner: boolean;
  canMutate: boolean;
}

export function NodeDetailLoadedView({ detail, state, isOwner, canMutate }: NodeDetailLoadedViewProps) {
  const { t } = useI18n();
  const overlayLabels = useOverlayLabels();
  const chartLabels = useTelemetryChartLabels();
  const { node, chains, xray_status } = detail;

  const [editOpen, setEditOpen] = useState(false);
  const [installCoreTarget, setInstallCoreTarget] = useState<'xray' | 'singbox' | null>(null);
  const [mirrorDrawerOpen, setMirrorDrawerOpen] = useState(false);
  const [inspectedMirror, setInspectedMirror] = useState<MirrorRecordDTO | null>(null);
  const [editingMirror, setEditingMirror] = useState<MirrorRecordDTO | null>(null);
  const [checksDrawerOpen, setChecksDrawerOpen] = useState(false);
  const [dnsDrawerOpen, setDnsDrawerOpen] = useState(false);
  const [tlsCertsDrawerOpen, setTlsCertsDrawerOpen] = useState(false);
  const [corePreviewOpen, setCorePreviewOpen] = useState(false);

  const pkiRevoke = useNodePkiRevoke(node.id, node.name);
  const coreInstall = useNodeCoreInstall(node.id, true);
  const hostInfo = useNodeHostDiagnostics(node.id, true);
  const coreReleases = useNodeCoreReleases(node.id, installCoreTarget, hostInfo.info?.arch);
  const pendingQuery = useQuery(clusterQueries.pending());
  const net = useNodeIPAndProviders(detail, { fetchHistory: checksDrawerOpen });

  const timeseriesQuery = useQuery({
    ...metricsQueries.timeseries(node.id, state.chartRange),
    enabled: state.activeTab === 'telemetry',
  });

  const coreConfigured = isNodeCoreConfigured(node) && state.activatingCoreType === null;

  const coreConfigQuery = useQuery({
    ...nodesQueries.config(node.id, false),
    enabled: state.activeTab === 'core' && coreConfigured,
  });

  const allChainsQuery = useQuery({
    ...chainsQueries.list(),
    enabled: state.activeTab === 'core',
  });

  const allNodesQuery = useQuery({
    ...nodesQueries.list(undefined),
    enabled: state.activeTab === 'core',
  });

  const isNodePendingApply =
    Array.isArray(pendingQuery.data?.nodes) &&
    pendingQuery.data.nodes.some((entry) => entry.node_id === node.id);

  const openCoreTab = () => state.handleTabSelect('core');
  const openDnsDrawer = (edit = false) => {
    if (edit) {
      net.startEditingProviders();
    } else if (net.editingProviders) {
      net.cancelEditingProviders();
    }
    setDnsDrawerOpen(true);
  };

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
        setInspectedMirror(null);
        setEditingMirror(null);
        setMirrorDrawerOpen(true);
      }}
      onSelectMirror={(mirror) => setInspectedMirror(mirror)}
      canMutate={canMutate}
    />
  );

  const tlsCertsSlot = (
    <NodeTlsCertsCompactRow node={node} onOpenDrawer={() => setTlsCertsDrawerOpen(true)} />
  );

  const hasIpDrift = Boolean(
    (node.ipv4_drift && node.detected_ipv4) || (node.ipv6_drift && node.detected_ipv6),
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
          tlsCertsSlot={tlsCertsSlot}
          onOpenCoreTab={openCoreTab}
          latestIpv4Check={net.latestIpv4Check}
          latestIpv6Check={net.latestIpv6Check}
          runCheckPending={net.runCheckMutation.isPending}
          onRunIpCheck={() => net.runCheckMutation.mutate()}
          onOpenChecksDrawer={() => setChecksDrawerOpen(true)}
          onOpenDnsDrawer={openDnsDrawer}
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
          loading={timeseriesQuery.isLoading}
          error={timeseriesQuery.error instanceof Error ? timeseriesQuery.error.message : null}
          onRetry={() => void timeseriesQuery.refetch()}
          hideHeader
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
          hideRuntimeCard
          previewOpen={corePreviewOpen}
          onPreviewOpenChange={setCorePreviewOpen}
          canMutate={canMutate}
        />
      ),
    },
  ];

  const handleRefresh = () => {
    void state.detailQuery.refetch();
    hostInfo.refetch();
    if (state.activeTab === 'telemetry') {
      void timeseriesQuery.refetch();
    }
  };
  const isRefreshing = state.detailQuery.isFetching || hostInfo.isFetching || timeseriesQuery.isFetching;

  const headerActions =
    state.activeTab === 'overview' ? (
      <NodeDetailActions
        refreshing={isRefreshing}
        onRefresh={handleRefresh}
        onEdit={() => setEditOpen(true)}
        onDelete={() => state.setDeleteOpen(true)}
        canRevokeCert={isOwner}
        onRevokeCert={pkiRevoke.openDialog}
        showPrimaryEdit
        canMutate={canMutate}
      />
    ) : state.activeTab === 'telemetry' ? (
      <>
        <SegmentedControl<Schemas['TimeseriesRange']>
          aria-label={`${t('nodes.overview.telemetrySectionTitle')} ${chartLabels.timeRange}`}
          value={state.chartRange}
          onValueChange={state.setChartRange}
          options={TELEMETRY_RANGES.map((opt) => ({ value: opt, label: opt }))}
          size="sm"
        />
        <Button
          variant="secondary"
          size="sm"
          className="size-9 p-0 md:size-8"
          leftIcon={<Refresh size={14} />}
          loading={isRefreshing}
          aria-label={t('common.refresh')}
          title={t('common.refresh')}
          data-testid="node-refresh-button"
          onClick={handleRefresh}
        />
      </>
    ) : coreConfigured ? (
      <NodeCoreTabActions
        node={node}
        xrayUp={xray_status.xray_up}
        coreInstallActive={coreInstall.isActive}
        coreSwitchPending={state.switchCoreMutation.isPending}
        syncPending={state.syncMutation.isPending}
        restartPending={state.restartMutation.isPending}
        onSync={() => state.syncMutation.mutate()}
        onRestart={() => state.setRestartOpen(true)}
        onOpenXrayInstall={() => openCoreInstallDialog('xray')}
        onOpenSingboxInstall={() => openCoreInstallDialog('singbox')}
        onPreviewConfig={() => setCorePreviewOpen(true)}
        onDeactivateCore={() => state.setDeactivateCoreOpen(true)}
        canMutate={canMutate}
      />
    ) : (
      <Button
        variant="secondary"
        size="sm"
        className="size-9 p-0 md:size-8"
        leftIcon={<Refresh size={14} />}
        loading={isRefreshing}
        aria-label={t('common.refresh')}
        title={t('common.refresh')}
        data-testid="node-refresh-button"
        onClick={handleRefresh}
      />
    );

  const tabHeading =
    state.activeTab === 'overview' ? (
      <h1 className="type-display text-fg">{node.name}</h1>
    ) : state.activeTab === 'telemetry' ? (
      <h1 className="type-display text-fg">{t('nodes.tabs.telemetry')}</h1>
    ) : coreConfigured ? (
      <NodeCoreStatusMeta node={node} xrayStatus={xray_status} snapshot={coreConfigQuery.data} asHeading />
    ) : (
      <div className="flex min-w-0 flex-col gap-1">
        <h1 className="type-display text-fg">{t('nodes.coreSetup.title')}</h1>
        <p className="type-meta max-w-2xl text-fg-secondary">{t('nodes.coreSetup.subtitle')}</p>
      </div>
    );

  return (
    <div className="flex flex-col gap-1.5">
      <nav
        aria-label={overlayLabels.breadcrumbAria}
        className="mt-1 flex flex-wrap items-center gap-1.5 text-[0.75rem]"
      >
        <Link
          to="/nodes"
          className="type-meta inline-flex min-h-9 min-w-9 items-center text-fg-secondary hover:text-fg md:min-h-0 md:min-w-0"
        >
          {t('nodes.title')}
        </Link>
        <span aria-hidden="true" className="text-fg-muted/60">
          /
        </span>
        <span translate="no" className="type-meta font-medium text-fg">
          {node.name}
        </span>
        {isNodePendingApply ? (
          <span data-testid="node-pending-apply-badge" className="ml-1 inline-flex">
            <StatusBadge variant="drifted" label={t('nodes.pendingApplyBadge')} size="sm" />
          </span>
        ) : null}
        {!node.enabled ? (
          <StatusBadge variant="disabled" label={t('nodes.decommissionedBadge')} size="sm" />
        ) : null}
      </nav>

      <Tabs<NodeDetailTab>
        variant="underline"
        aria-label={t('nodes.tabs.ariaLabel')}
        value={state.activeTab}
        onValueChange={state.handleTabSelect}
        items={tabItems}
        beforeContent={
          <div className="flex flex-col gap-3 pt-1">
            <div className="flex flex-wrap items-center justify-between gap-3">
              {tabHeading}
              <div className="flex flex-wrap items-center gap-2">{headerActions}</div>
            </div>

            <NodeDetailNotices
              detail={detail}
              coreInstallStatus={coreInstall.visibleStatus}
              showInstallNotice={coreInstall.isActive && state.activeTab !== 'core'}
              onOpenCoreTab={openCoreTab}
              driftNotice={
                hasIpDrift ? (
                  <NodeIpDriftBanner
                    node={node}
                    applyPending={net.applyDetectedIpMutation.isPending}
                    canSyncDnsAfterApply={net.canSyncDnsAfterApply}
                    syncDnsReadyAfterApply={net.postApplyDnsReady}
                    syncDnsDisabledReason={net.postApplyDnsDisabledReason}
                    onApplyDetectedIp={
                      canMutate
                        ? (syncDnsAfter) => net.applyDetectedIpMutation.mutate(syncDnsAfter)
                        : undefined
                    }
                    canMutate={canMutate}
                  />
                ) : undefined
              }
            />
          </div>
        }
      />

      <EditNodeDrawer open={editOpen} onOpenChange={setEditOpen} node={node} />

      <NodeDetailNetworkDrawers
        detail={detail}
        net={net}
        checksDrawerOpen={checksDrawerOpen}
        onChecksDrawerOpenChange={setChecksDrawerOpen}
        dnsDrawerOpen={dnsDrawerOpen}
        onDnsDrawerOpenChange={setDnsDrawerOpen}
        tlsCertsDrawerOpen={tlsCertsDrawerOpen}
        onTlsCertsDrawerOpenChange={setTlsCertsDrawerOpen}
        inspectedMirror={inspectedMirror}
        onCloseInspectedMirror={() => setInspectedMirror(null)}
        mirrorFormOpen={mirrorDrawerOpen}
        editingMirror={editingMirror}
        onMirrorFormOpenChange={setMirrorDrawerOpen}
        onEditMirror={(mirror) => {
          setEditingMirror(mirror);
          setMirrorDrawerOpen(true);
        }}
        canMutate={canMutate}
      />

      <NodeDetailActionDialogs
        node={node}
        state={state}
        installCoreTarget={installCoreTarget}
        onCloseInstallDialog={() => setInstallCoreTarget(null)}
        coreInstall={coreInstall}
        coreReleases={coreReleases}
        onSubmitCoreInstall={handleSubmitCoreInstall}
      />

      {isOwner ? (
        <NodeDetailPkiDialogs node={node} mtlsCert={detail.mtls_cert} pkiRevoke={pkiRevoke} />
      ) : null}
    </div>
  );
}
