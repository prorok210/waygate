import { useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { Link } from '@tanstack/react-router';
import type { Schemas } from '@/api/types';
import {
  Button,
  CodeIcon,
  CoreIcon,
  Download,
  Drawer,
  EditIcon,
  InlineAlertBanner,
  Pill,
  Refresh,
  Skeleton,
  StatusBadge,
  useToast,
} from '@/common/ui';
import { useI18n, useStatusLabel } from '@/i18n';
import { nodesQueries } from '@/modules/nodes';
import { formatConfigForDisplay } from '../model/configSyntax';
import { resolveInstalledCoreInfo } from '@/modules/nodes';
import { resolveRenderedFilename } from '../model/nodeCoreModel';
import { getNodeCoreStatus, isNodeCoreConfigured, resolveActiveCoreVersion } from '@/modules/nodes';
import { CoreInstallProgressBanner } from './CoreInstallProgressBanner';
import { RenderedConfigPreview } from './NodeConfigWorkbench/RenderedConfigPreview';
import { NodeRawConfigReadOnlyCard } from './NodeCoreReadOnlyParts';
import { NodeCoreSetupView } from './NodeCoreSetupView';
import { NodeHAProxySpecView, NodeXraySpecView } from './NodeCoreSpecCards';
import { NodeSingboxSpecView } from './NodeSingboxSpecView';

export interface NodeCoreTabProps {
  detail: Schemas['NodeDetailDTO'];
  chains: readonly Schemas['ChainDTO'][];
  nodes: readonly Schemas['NodeDTO'][];
  activatingCore: string | null;
  coreSwitchPending: boolean;
  syncPending: boolean;
  restartPending: boolean;
  coreInstallStatus: Schemas['CoreInstallStatusDTO'] | null;
  coreInstallActive: boolean;
  onActivateCore: (coreType: 'xray' | 'haproxy' | 'singbox') => void;
  onDeactivateCore: () => void;
  onSync: () => void;
  onRestart: () => void;
  onOpenXrayInstall: () => void;
  onOpenSingboxInstall?: () => void;
  onDismissCoreInstall: () => void;
  onRefreshNode?: () => void;
  refreshingNode?: boolean;
  onDirtyChange?: (dirty: boolean) => void;
  hideRuntimeCard?: boolean;
  previewOpen?: boolean;
  onPreviewOpenChange?: (open: boolean) => void;
  canMutate?: boolean;
}

export function NodeCoreTab({
  detail,
  chains,
  nodes,
  activatingCore,
  coreSwitchPending,
  syncPending,
  restartPending,
  coreInstallStatus,
  coreInstallActive,
  onActivateCore,
  onDeactivateCore,
  onSync,
  onRestart,
  onOpenXrayInstall,
  onOpenSingboxInstall,
  onDismissCoreInstall,
  onRefreshNode,
  refreshingNode = false,
  hideRuntimeCard = false,
  previewOpen: controlledPreviewOpen,
  onPreviewOpenChange,
  canMutate = true,
}: NodeCoreTabProps) {
  const { t } = useI18n();
  const statusLabel = useStatusLabel();
  const { toast } = useToast();
  const { node, xray_status } = detail;
  const coreConfigured = isNodeCoreConfigured(node);
  const showInstallBanner = Boolean(coreInstallStatus && coreInstallStatus.state !== 'idle');

  const [internalPreviewOpen, setInternalPreviewOpen] = useState(false);
  const [revealSecrets, setRevealSecrets] = useState(false);
  const previewOpen = controlledPreviewOpen ?? internalPreviewOpen;
  const setPreviewOpen = onPreviewOpenChange ?? setInternalPreviewOpen;

  const configQuery = useQuery({
    ...nodesQueries.config(node.id, revealSecrets),
    enabled: coreConfigured,
  });
  const coresQuery = useQuery({
    ...nodesQueries.cores(),
    enabled: coreConfigured,
  });

  if (!coreConfigured || activatingCore !== null) {
    return (
      <div className="flex flex-col gap-4">
        {showInstallBanner && coreInstallStatus ? (
          <CoreInstallProgressBanner status={coreInstallStatus} onDismiss={onDismissCoreInstall} />
        ) : null}
        <NodeCoreSetupView
          key={`${node.id}-setup`}
          node={node}
          activatingCore={activatingCore}
          onActivateCore={onActivateCore}
          installActive={coreInstallActive}
          onOpenXrayInstall={onOpenXrayInstall}
          onOpenSingboxInstall={onOpenSingboxInstall}
          onRefreshNode={onRefreshNode}
          refreshingNode={refreshingNode}
          hideHeading={hideRuntimeCard}
          canMutate={canMutate}
        />
      </div>
    );
  }

  const snapshot = configQuery.data;
  const cores = coresQuery.data?.items ?? [];
  const coreStatus = getNodeCoreStatus(node, xray_status.xray_up);
  const currentCoreType = coreStatus.coreType;
  const coreVersion = resolveActiveCoreVersion(node, xray_status.last_xray_version);
  const xrayInfo = resolveInstalledCoreInfo(node, 'xray');
  const singboxInfo = resolveInstalledCoreInfo(node, 'singbox');

  const coreName =
    currentCoreType === 'xray'
      ? t('nodes.coreStatus.xrayShort')
      : currentCoreType === 'haproxy'
        ? t('nodes.coreStatus.haproxyShort')
        : currentCoreType === 'singbox'
          ? t('nodes.coreStatus.singboxShort')
          : currentCoreType;

  const coreIcon = <CoreIcon coreType={currentCoreType} size={20} />;

  const coreStateLabel = !node.enabled
    ? t('nodes.agentStatus.disabled')
    : coreStatus.running
      ? t('nodes.coreStatus.running')
      : t('nodes.coreStatus.down');

  const coreStateTone = !node.enabled
    ? 'muted'
    : coreStatus.running
      ? 'ok'
      : coreStatus.tone === 'warn'
        ? 'warn'
        : 'crit';

  const configMode = snapshot?.config_mode ?? node.config_mode ?? 'managed';
  const showNonManagedModePill = configMode === 'raw' || configMode === 'template';
  const nonManagedModeLabel =
    configMode === 'raw' ? t('nodes.coreTab.rawModeMeta') : t('nodes.coreTab.templateModeMeta');

  const syncHash = (snapshot?.rendered_hash || node.last_config_hash || '').slice(0, 8);
  const syncVariant = snapshot ? (snapshot.in_sync ? 'in_sync' : 'drifted') : 'in_sync';

  const configFormat =
    cores.find((c) => c.type === currentCoreType)?.config_format ??
    (currentCoreType === 'haproxy' ? 'haproxy' : 'json');
  const renderedFilename = resolveRenderedFilename(currentCoreType, cores);
  const renderedText = formatConfigForDisplay(
    snapshot?.rendered_config || snapshot?.config_template || '',
    configFormat,
  );
  const rawDisplayText = formatConfigForDisplay(
    snapshot?.config_template || snapshot?.rendered_config || '',
    configFormat,
  );

  const actionsDisabled = !node.enabled || coreInstallActive || coreSwitchPending;

  const handleToggleRevealSecrets = () => {
    const next = !revealSecrets;
    setRevealSecrets(next);
    if (next) {
      toast({
        severity: 'warning',
        title: t('nodes.workbench.secretsRevealedTitle'),
        description: t('nodes.workbench.secretsRevealedMessage'),
      });
    }
  };

  const handleCopyConfig = async (text: string) => {
    if (!text) return;
    try {
      await navigator.clipboard.writeText(text);
      const masked = snapshot?.secrets_masked ?? !revealSecrets;
      toast({
        severity: masked ? 'warning' : 'success',
        title: masked ? t('nodes.workbench.copiedMaskedTitle') : t('nodes.workbench.copiedTitle'),
        description: masked ? t('nodes.workbench.copiedMaskedDescription') : undefined,
      });
    } catch {
      toast({ severity: 'error', title: t('nodes.workbench.clipboardUnavailable') });
    }
  };

  return (
    <div className="flex flex-col gap-4">
      {!hideRuntimeCard ? (
        <section
          data-testid="core-runtime-card"
          aria-label={coreName}
          className="waygate-card flex flex-wrap items-center justify-between gap-3 rounded-lg border border-line-hairline bg-surface px-5 py-3.5"
        >
          <div className="flex min-w-0 flex-wrap items-center gap-2.5">
            {coreIcon}
            <h2 className="type-heading text-fg">{coreName}</h2>
            {coreVersion ? (
              <span translate="no" className="type-mono-sm text-fg-muted">
                {coreVersion}
              </span>
            ) : null}
            <StatusBadge tone={coreStateTone} size="sm" label={coreStateLabel} />
            {snapshot || syncHash ? (
              <span
                title={syncHash ? t('nodes.coreTab.configHashTooltip', { hash: syncHash }) : undefined}
                className="inline-flex"
              >
                <StatusBadge variant={syncVariant} size="sm" label={statusLabel(syncVariant)} />
              </span>
            ) : null}
            {showNonManagedModePill ? (
              <Pill size="sm" className="border-line-hairline bg-input text-fg-secondary">
                {nonManagedModeLabel}
              </Pill>
            ) : null}
          </div>

          <div className="flex flex-wrap items-center gap-2">
            {canMutate ? (
              <>
                <Link
                  to="/nodes/$id/core/edit"
                  params={{ id: String(node.id) }}
                  data-testid="core-edit-config-btn"
                  className="waygate-touch-target inline-flex h-9 items-center gap-1.5 rounded-md bg-accent-action px-3 text-[0.75rem] font-medium text-btn-primary-text whitespace-nowrap transition-colors hover:bg-accent-action-hover focus-visible:outline-2 focus-visible:outline-focus-ring md:h-8"
                >
                  <EditIcon size={14} aria-hidden="true" />
                  <span>{t('nodes.coreTab.editConfiguration')}</span>
                </Link>

                <Button
                  variant="secondary"
                  size="sm"
                  leftIcon={<Refresh size={14} />}
                  loading={syncPending}
                  disabled={actionsDisabled}
                  onClick={onSync}
                >
                  {t('nodes.sync')}
                </Button>
                <Button
                  variant="secondary"
                  size="sm"
                  loading={restartPending}
                  disabled={actionsDisabled}
                  onClick={onRestart}
                >
                  {t('nodes.coreTab.restartShort')}
                </Button>
                {currentCoreType === 'xray' ? (
                  <Button
                    variant="secondary"
                    size="sm"
                    leftIcon={<Download size={14} />}
                    data-testid="core-xray-install-btn"
                    disabled={actionsDisabled}
                    onClick={onOpenXrayInstall}
                  >
                    {xrayInfo.state === 'not_installed'
                      ? t('nodes.coreTab.installXrayShort')
                      : t('nodes.coreTab.updateXrayShort')}
                  </Button>
                ) : currentCoreType === 'singbox' && onOpenSingboxInstall ? (
                  <Button
                    variant="secondary"
                    size="sm"
                    leftIcon={<Download size={14} />}
                    data-testid="core-singbox-install-btn"
                    disabled={actionsDisabled}
                    onClick={onOpenSingboxInstall}
                  >
                    {singboxInfo.state === 'not_installed'
                      ? t('nodes.coreTab.installSingboxShort')
                      : t('nodes.coreTab.updateSingboxShort')}
                  </Button>
                ) : null}
              </>
            ) : null}
            <Button
              variant="secondary"
              size="sm"
              leftIcon={<CodeIcon size={14} />}
              data-testid="core-preview-config-btn"
              onClick={() => setPreviewOpen(true)}
            >
              {t('nodes.workbench.inspectRendered')}
            </Button>

            {canMutate ? (
              <Button
                variant="danger-outline"
                size="sm"
                data-testid="deactivate-core-btn"
                disabled={coreInstallActive || coreSwitchPending}
                onClick={onDeactivateCore}
              >
                {t('nodes.coreTab.deactivateShort')}
              </Button>
            ) : null}
          </div>
        </section>
      ) : null}

      {showInstallBanner && coreInstallStatus ? (
        <CoreInstallProgressBanner status={coreInstallStatus} onDismiss={onDismissCoreInstall} />
      ) : null}

      {configQuery.isError ? (
        <InlineAlertBanner
          severity="error"
          message={
            configQuery.error instanceof Error
              ? configQuery.error.message
              : t('nodes.workbench.loadConfigFailed')
          }
          action={{ label: t('nodes.detail.retry'), onClick: () => void configQuery.refetch() }}
        />
      ) : configQuery.isLoading || coreSwitchPending ? (
        <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
          <Skeleton variant="card" className="h-64" />
          <Skeleton variant="card" className="h-64" />
        </div>
      ) : configMode === 'raw' || configMode === 'template' ? (
        <NodeRawConfigReadOnlyCard
          nodeId={node.id}
          filename={renderedFilename}
          configFormat={configFormat}
          content={rawDisplayText}
          revealSecrets={revealSecrets}
          onToggleRevealSecrets={handleToggleRevealSecrets}
          onCopy={() => void handleCopyConfig(rawDisplayText)}
        />
      ) : currentCoreType === 'haproxy' ? (
        <NodeHAProxySpecView node={node} snapshot={snapshot} chains={chains} nodes={nodes} />
      ) : currentCoreType === 'singbox' ? (
        <NodeSingboxSpecView node={node} snapshot={snapshot} chains={chains} nodes={nodes} />
      ) : (
        <NodeXraySpecView node={node} snapshot={snapshot} chains={chains} nodes={nodes} />
      )}

      <Drawer
        open={previewOpen}
        onOpenChange={setPreviewOpen}
        width={560}
        hideHeader
        title={t('nodes.coreTab.configPreviewTitle')}
        closeLabel={t('common.dialog.closeAria')}
        bodyClassName="overflow-hidden p-0"
      >
        <RenderedConfigPreview
          text={renderedText}
          configFormat={configFormat}
          filename={renderedFilename}
          secretsMasked={snapshot?.secrets_masked ?? !revealSecrets}
          revealSecrets={revealSecrets}
          hasSyntaxError={false}
          previewPending={configQuery.isFetching}
          fullHeight
          onRefreshPreview={() => void configQuery.refetch()}
          onToggleRevealSecrets={handleToggleRevealSecrets}
          onCopy={() => void handleCopyConfig(renderedText)}
          onClose={() => setPreviewOpen(false)}
          closeLabel={t('common.dialog.closeAria')}
        />
      </Drawer>
    </div>
  );
}
