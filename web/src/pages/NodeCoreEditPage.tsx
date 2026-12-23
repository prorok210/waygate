import { useRef, useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { Link, useBlocker, useNavigate, useParams } from '@tanstack/react-router';
import { useSyncedSearchParams } from '@/common/hooks/useSyncedSearchParams';
import type { Schemas } from '@/api/types';
import {
  Button,
  Chevron,
  ConfirmDialog,
  CoreHaproxy,
  CoreSingbox,
  CoreXray,
  EmptyState,
  NavNodes,
  Skeleton,
  StatusBadge,
} from '@/common/ui';
import { useI18n } from '@/i18n';
import { useOptionalAuth } from '@/modules/auth';
import { chainsQueries } from '@/modules/chains';
import {
  CoreInstallProgressBanner,
  NodeConfigWorkbench,
  NodeCoreUninstalledGuard,
  XrayInstallDialog,
  resolveCoreQuickPreset,
  useNodeCoreInstall,
  useNodeCoreReleases,
} from '@/modules/node-config';
import { isNodeCoreConfigured, nodesQueries, resolveInstalledCoreInfo } from '@/modules/nodes';
import { NodeRoutingProfilesCard } from '@/modules/routing-profiles';

export function NodeCoreEditPage() {
  const { id } = useParams({ strict: false });
  const navigate = useNavigate();
  const [searchParams] = useSyncedSearchParams();
  const { t } = useI18n();
  const { canMutate } = useOptionalAuth();

  const [isDirty, setIsDirty] = useState(false);
  const [discardOpen, setDiscardOpen] = useState(false);
  const [installDialogOpen, setInstallDialogOpen] = useState(false);
  const allowLeaveRef = useRef(false);

  const trimmedId = (id ?? '').trim();
  const parsedId = /^\d+$/.test(trimmedId) ? Number.parseInt(trimmedId, 10) : Number.NaN;
  const validNodeId = Number.isSafeInteger(parsedId) && parsedId > 0 ? parsedId : null;

  const rawDriver = searchParams.get('driver');
  const initialDriver =
    rawDriver === 'xray' || rawDriver === 'haproxy' || rawDriver === 'singbox' ? rawDriver : undefined;
  const rawMode = searchParams.get('mode');
  const initialMode = rawMode === 'raw' || rawMode === 'managed' ? rawMode : undefined;
  const initialPreset = resolveCoreQuickPreset(searchParams.get('preset'));

  const detailQuery = useQuery({
    ...nodesQueries.detail(validNodeId ?? 0),
    enabled: validNodeId !== null,
    retry: false,
  });

  const allChainsQuery = useQuery({
    ...chainsQueries.list(),
    enabled: validNodeId !== null,
  });

  const allNodesQuery = useQuery({
    ...nodesQueries.list(undefined),
    enabled: validNodeId !== null,
  });

  const guardDriver =
    detailQuery.data && !isNodeCoreConfigured(detailQuery.data.node)
      ? (initialDriver ?? 'xray')
      : (initialDriver ?? detailQuery.data?.node.core_type);
  const guardIsInstallable = guardDriver === 'xray' || guardDriver === 'singbox';
  const guardTargetMissing =
    detailQuery.data?.node &&
    (guardDriver === 'xray' || guardDriver === 'haproxy' || guardDriver === 'singbox')
      ? resolveInstalledCoreInfo(detailQuery.data.node, guardDriver).state === 'not_installed'
      : false;

  const coreInstall = useNodeCoreInstall(validNodeId, guardTargetMissing && guardIsInstallable);
  const coreReleases = useNodeCoreReleases(
    validNodeId,
    installDialogOpen && guardIsInstallable ? guardDriver : null,
  );

  const configuredForGuard = detailQuery.data ? isNodeCoreConfigured(detailQuery.data.node) : false;
  const shouldBlockNav = canMutate && isDirty && configuredForGuard;

  const blocker = useBlocker({
    shouldBlockFn: () => shouldBlockNav && !allowLeaveRef.current,
    withResolver: true,
    enableBeforeUnload: false,
  });

  const goBackToCoreTab = () => {
    allowLeaveRef.current = true;
    if (!canMutate || validNodeId === null) {
      void navigate({ to: '/nodes' });
      return;
    }
    void navigate({
      to: '/nodes/$id',
      params: { id: String(validNodeId) },
      search: { tab: 'core' },
    });
  };

  const requestBack = () => {
    if (shouldBlockNav) {
      setDiscardOpen(true);
      return;
    }
    goBackToCoreTab();
  };

  if (!canMutate) {
    return (
      <EmptyState
        icon={<NavNodes size={20} />}
        title={t('nav.viewerBannerTitle')}
        description={t('nav.viewerBannerDescription')}
        primaryAction={{
          label: t('nodes.detail.backToNodes'),
          onClick: goBackToCoreTab,
        }}
      />
    );
  }

  if (validNodeId === null) {
    return (
      <EmptyState
        icon={<NavNodes size={20} />}
        title={t('nodes.detail.invalidIdTitle')}
        description={t('nodes.detail.invalidIdDescription')}
        primaryAction={{
          label: t('nodes.detail.backToNodes'),
          onClick: () => void navigate({ to: '/nodes' }),
        }}
      />
    );
  }

  if (detailQuery.isLoading) {
    return (
      <div className="flex flex-col gap-5">
        <Skeleton variant="text" className="h-7 w-72" />
        <Skeleton variant="card" className="h-96" />
      </div>
    );
  }

  if (detailQuery.isError) {
    const errObj = detailQuery.error as { status?: number } | null;
    const isNotFound = Boolean(errObj && typeof errObj === 'object' && errObj.status === 404);
    return (
      <EmptyState
        icon={<NavNodes size={20} />}
        title={isNotFound ? t('nodes.detail.notFoundHeading') : t('nodes.detail.loadFailedTitle')}
        description={
          isNotFound
            ? t('nodes.detail.notFoundDescription', { id: validNodeId })
            : detailQuery.error instanceof Error
              ? detailQuery.error.message
              : t('nodes.detail.loadFailedFallback')
        }
        primaryAction={{
          label: isNotFound ? t('nodes.detail.backToNodes') : t('nodes.detail.retry'),
          onClick: isNotFound ? () => void navigate({ to: '/nodes' }) : () => void detailQuery.refetch(),
        }}
      />
    );
  }

  const detail = detailQuery.data;
  if (!detail) return null;

  const { node, chains } = detail;
  const isInitialSetup = !isNodeCoreConfigured(node);
  const effectiveDriver = isInitialSetup ? (initialDriver ?? 'xray') : (initialDriver ?? node.core_type);
  const isXray = effectiveDriver === 'xray';
  const isHaproxy = effectiveDriver === 'haproxy';
  const isSingbox = effectiveDriver === 'singbox';
  const targetCoreMissingOnHost =
    isXray || isHaproxy || isSingbox
      ? resolveInstalledCoreInfo(node, effectiveDriver).state === 'not_installed'
      : false;
  const pageTitle = isXray
    ? t('nodes.coreTab.configureXrayTitle')
    : isHaproxy
      ? t('nodes.coreTab.configureHaproxyTitle')
      : isSingbox
        ? t('nodes.coreTab.configureSingboxTitle')
        : isInitialSetup
          ? t('nodes.coreTab.setupPageTitle')
          : t('nodes.coreTab.editPageTitle');

  const handleSubmitGuardInstall = async (request: Schemas['InstallNodeCoreRequest']) => {
    try {
      await coreInstall.startInstall(request);
      setInstallDialogOpen(false);
    } catch {
      // Inline error state is rendered inside XrayInstallDialog from installMutation.error.
    }
  };

  return (
    <div data-testid="node-core-edit-page" className="flex flex-col gap-5">
      <header className="flex flex-col gap-2">
        <nav
          aria-label={t('common.breadcrumbAria')}
          className="type-meta flex flex-wrap items-center gap-1.5 text-fg-muted"
        >
          <Link to="/nodes" className="transition-colors hover:text-fg">
            {t('nodes.title')}
          </Link>
          <span aria-hidden="true">/</span>
          <Link
            to="/nodes/$id"
            params={{ id: String(node.id) }}
            search={{ tab: 'core' }}
            className="transition-colors hover:text-fg"
          >
            {node.name}
          </Link>
          <span aria-hidden="true">/</span>
          <Link
            to="/nodes/$id"
            params={{ id: String(node.id) }}
            search={{ tab: 'core' }}
            className="transition-colors hover:text-fg"
          >
            {t('nodes.tabs.core')}
          </Link>
          <span aria-hidden="true">/</span>
          <span className="text-fg-secondary">
            {isInitialSetup ? t('nodes.coreTab.setupPageBreadcrumb') : t('nodes.coreTab.editPageBreadcrumb')}
          </span>
        </nav>

        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="flex flex-wrap items-center gap-3">
            <Button
              variant="secondary"
              size="sm"
              leftIcon={<Chevron direction="left" size={14} />}
              data-testid="core-edit-back-btn"
              onClick={requestBack}
            >
              {node.name}
            </Button>
            <h1 className="type-display flex items-center gap-2 text-fg">
              {isXray ? (
                <CoreXray size={18} className="shrink-0 text-series-teal" aria-hidden="true" />
              ) : isSingbox ? (
                <CoreSingbox size={18} className="shrink-0 text-series-violet" aria-hidden="true" />
              ) : isHaproxy ? (
                <CoreHaproxy size={18} className="shrink-0 text-series-orchid" aria-hidden="true" />
              ) : null}
              <span>{pageTitle}</span>
            </h1>
            {targetCoreMissingOnHost ? (
              <StatusBadge tone="warn" size="sm" label={t('nodes.coreSetup.notInstalledBadge')} />
            ) : null}
          </div>

          <div className="flex flex-wrap items-center gap-2">
            <Button variant="ghost" size="sm" onClick={requestBack}>
              {t('common.cancel')}
            </Button>
          </div>
        </div>
      </header>

      {targetCoreMissingOnHost && (isXray || isSingbox || isHaproxy) ? (
        <div className="flex flex-col gap-4">
          {coreInstall.visibleStatus && coreInstall.visibleStatus.state !== 'idle' ? (
            <CoreInstallProgressBanner
              status={coreInstall.visibleStatus}
              onDismiss={coreInstall.dismissBanner}
            />
          ) : null}
          <NodeCoreUninstalledGuard
            nodeName={node.name}
            coreType={effectiveDriver}
            nodeEnabled={node.enabled}
            installActive={coreInstall.isActive}
            refreshing={detailQuery.isFetching}
            onInstall={
              isXray || isSingbox
                ? () => {
                    coreInstall.installMutation.reset();
                    setInstallDialogOpen(true);
                  }
                : undefined
            }
            onRefresh={() => void detailQuery.refetch()}
            onBack={goBackToCoreTab}
          />
          {isXray || isSingbox ? (
            <XrayInstallDialog
              open={installDialogOpen}
              onOpenChange={(next) => {
                if (!next) coreInstall.installMutation.reset();
                setInstallDialogOpen(next);
              }}
              nodeName={node.name}
              coreType={effectiveDriver}
              releaseCatalog={coreReleases}
              submitting={coreInstall.installMutation.isPending}
              submitError={coreInstall.installMutation.error}
              onSubmit={handleSubmitGuardInstall}
              onClearError={() => coreInstall.installMutation.reset()}
            />
          ) : null}
        </div>
      ) : (
        <NodeConfigWorkbench
          key={`${node.id}-${initialDriver ?? node.core_type}-${initialMode ?? 'default'}-${initialPreset ?? 'none'}`}
          nodeId={node.id}
          agentAddr={node.agent_addr || node.tunnel?.remote_addr || node.agent_id || node.name}
          node={node}
          dnsProvider={detailQuery.data?.dns_provider ?? undefined}
          chains={allChainsQuery.data?.items ?? chains}
          nodes={allNodesQuery.data?.items ?? [node]}
          initialDriver={initialDriver}
          initialMode={initialMode}
          initialPreset={initialPreset}
          onDirtyChange={setIsDirty}
          onSaveSuccess={goBackToCoreTab}
        />
      )}
      {node && (node.core_type === 'xray' || node.core_type === 'haproxy' || node.core_type === 'singbox') ? (
        <div className="mt-4">
          <NodeRoutingProfilesCard nodeId={node.id} coreType={node.core_type} />
        </div>
      ) : null}

      <ConfirmDialog
        open={discardOpen || blocker.status === 'blocked'}
        onOpenChange={(open) => {
          if (!open) {
            setDiscardOpen(false);
            blocker.reset?.();
          }
        }}
        variant="destructive"
        title={t('nodes.coreTab.discardEditTitle')}
        description={t('nodes.coreTab.discardEditDescription')}
        confirmLabel={t('nodes.coreTab.discardAndLeave')}
        cancelLabel={t('common.keepEditing')}
        onConfirm={() => {
          allowLeaveRef.current = true;
          setDiscardOpen(false);
          if (blocker.status === 'blocked') {
            blocker.proceed();
          } else {
            goBackToCoreTab();
          }
        }}
      />
    </div>
  );
}
