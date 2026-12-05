import type {
  ChainDTO,
  CoreInstallStatusDTO,
  InstalledCoreInfoDTO,
  NodeDTO,
  NodeDetailDTO,
} from '@/api/types';
import { cn } from '@/common/cn';
import {
  Button,
  CoreHaproxy,
  CoreXray,
  Download,
  PillLabel,
  Refresh,
  Skeleton,
  StatusBadge,
} from '@/common/ui';
import { useI18n } from '@/i18n';
import { resolveInstalledXrayInfo } from '../model/coreInstall';
import { getNodeCoreStatus, isNodeCoreConfigured, resolveActiveCoreVersion } from '../model/nodeValidation';
import { CoreInstallProgressBanner } from './CoreInstallProgressBanner';
import { NodeConfigWorkbench } from './NodeConfigWorkbench';
import { NodeCoreSetupView } from './NodeCoreSetupView';

export interface NodeCoreTabProps {
  detail: NodeDetailDTO;
  chains: readonly ChainDTO[];
  nodes: readonly NodeDTO[];
  activatingCore: string | null;
  coreSwitchPending: boolean;
  syncPending: boolean;
  restartPending: boolean;
  coreInstallStatus: CoreInstallStatusDTO | null;
  coreInstallActive: boolean;
  onActivateCore: (coreType: 'xray' | 'haproxy') => void;
  onDeactivateCore: () => void;
  onSync: () => void;
  onRestart: () => void;
  onOpenXrayInstall: () => void;
  onDismissCoreInstall: () => void;
  onDirtyChange: (dirty: boolean) => void;
}

function HostBinaryPill({ core }: { core: InstalledCoreInfoDTO }) {
  const { t } = useI18n();
  const displayName = core.type === 'xray' ? 'Xray' : core.type === 'haproxy' ? 'HAProxy' : core.type;
  const label = core.available
    ? core.version
      ? t('nodes.installedCores.installedWithVersion', { core: displayName, version: core.version })
      : t('nodes.installedCores.installed', { core: displayName })
    : t('nodes.installedCores.notInstalled', { core: displayName });

  return (
    <span
      data-testid={`core-installed-binary-${core.type}`}
      className={cn(
        'waygate-pill mono inline-flex h-6 items-center gap-1.5 rounded-full border px-2.5 text-[0.75rem] leading-none font-medium',
        core.available
          ? core.type === 'haproxy'
            ? 'border-series-orchid/35 bg-orchid-tint text-series-orchid'
            : 'border-series-teal/35 bg-teal-tint text-series-teal'
          : 'border-line-hairline bg-input text-fg-muted',
      )}
    >
      {core.type === 'haproxy' ? (
        <CoreHaproxy size={12} aria-hidden="true" />
      ) : (
        <CoreXray size={12} aria-hidden="true" />
      )}
      <PillLabel>{label}</PillLabel>
      {core.managed ? (
        <span
          data-testid={core.type === 'xray' ? 'core-xray-agent-owned-tag' : undefined}
          title={t('nodes.coreInstall.managedByAgent')}
          className="rounded-sm bg-elevated px-1 text-[0.6875rem] text-fg-secondary"
        >
          {t('nodes.coreInstall.agentOwnedBadge')}
        </span>
      ) : null}
    </span>
  );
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
  onDismissCoreInstall,
  onDirtyChange,
}: NodeCoreTabProps) {
  const { t } = useI18n();
  const { node, xray_status } = detail;
  const coreConfigured = isNodeCoreConfigured(node);
  const showInstallBanner = Boolean(coreInstallStatus && coreInstallStatus.state !== 'idle');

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
        />
      </div>
    );
  }

  const coreStatus = getNodeCoreStatus(node, xray_status.xray_up);
  const coreVersion = resolveActiveCoreVersion(node, xray_status.last_xray_version);
  const currentCoreType = coreStatus.coreType;
  const xrayInfo = resolveInstalledXrayInfo(node);
  const installedCores = node.installed_cores ?? [];
  const configHashShort = node.last_config_hash
    ? node.last_config_hash.slice(0, 8)
    : t('nodes.overview.pending');

  const coreName =
    currentCoreType === 'xray'
      ? t('nodes.coreStatus.xrayName')
      : currentCoreType === 'haproxy'
        ? t('nodes.coreStatus.haproxyName')
        : currentCoreType;

  const coreIcon =
    currentCoreType === 'haproxy' ? (
      <CoreHaproxy size={18} className="shrink-0 text-series-orchid" aria-hidden="true" />
    ) : (
      <CoreXray size={18} className="shrink-0 text-series-teal" aria-hidden="true" />
    );

  const actionsDisabled = !node.enabled || coreInstallActive || coreSwitchPending;

  return (
    <div className="flex flex-col gap-5">
      <section
        data-testid="core-runtime-card"
        aria-label={coreName}
        className="waygate-card flex flex-col gap-3.5 rounded-lg border border-line-hairline bg-surface p-5"
      >
        <div className="flex flex-wrap items-start justify-between gap-4">
          <div className="flex min-w-0 flex-col gap-2">
            <div className="flex flex-wrap items-center gap-2.5">
              {coreIcon}
              <h2 className="type-title text-fg">{coreName}</h2>
              <StatusBadge
                tone={coreStatus.running ? 'ok' : coreStatus.tone}
                label={coreStatus.running ? t('nodes.coreStatus.running') : t('nodes.coreStatus.down')}
                size="sm"
              />
              {coreVersion ? (
                <span translate="no" className="type-mono-sm text-fg-secondary">
                  {coreVersion}
                </span>
              ) : null}
            </div>

            <div className="flex flex-wrap items-center gap-2">
              {currentCoreType === 'xray' && xrayInfo.managed ? (
                <span data-testid="core-xray-managed-badge">
                  <StatusBadge tone="info" size="sm" label={t('nodes.coreInstall.managedByAgent')} />
                </span>
              ) : null}
              {currentCoreType === 'haproxy' ? (
                <span data-testid="core-haproxy-system-package-badge">
                  <StatusBadge
                    tone="muted"
                    size="sm"
                    label={t('nodes.coreInstall.haproxySystemPackageShort')}
                  />
                </span>
              ) : null}
              <span
                data-testid="core-config-hash"
                className="type-mono-sm inline-flex items-center gap-1.5 rounded-sm border border-line-hairline bg-input px-2 py-0.5 text-fg-secondary"
              >
                <span>{t('nodes.coreTab.configHashLabel')}:</span>
                <span translate="no" className="text-fg">
                  {configHashShort}
                </span>
              </span>
            </div>
          </div>

          <div className="flex flex-wrap items-center gap-2">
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
              {t('nodes.restartCore')}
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
                  ? t('nodes.coreInstall.installXray')
                  : t('nodes.coreInstall.upgradeReinstallXray')}
              </Button>
            ) : null}
            <Button
              variant="danger-outline"
              size="sm"
              data-testid="deactivate-core-btn"
              disabled={coreInstallActive || coreSwitchPending}
              onClick={onDeactivateCore}
            >
              {t('nodes.coreTab.deactivateCore')}
            </Button>
          </div>
        </div>

        {installedCores.length > 0 ? (
          <div
            data-testid="core-installed-binaries"
            className="flex flex-wrap items-center gap-2 border-t border-line-divider pt-3"
          >
            <span className="type-meta text-fg-muted">{t('nodes.coreTab.hostBinariesLabel')}:</span>
            {installedCores.map((core) => (
              <HostBinaryPill key={core.type} core={core} />
            ))}
          </div>
        ) : null}
      </section>

      {showInstallBanner && coreInstallStatus ? (
        <CoreInstallProgressBanner status={coreInstallStatus} onDismiss={onDismissCoreInstall} />
      ) : null}

      {coreSwitchPending ? (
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
          chains={chains}
          nodes={nodes}
          hideCoreSwitcher
          onDirtyChange={onDirtyChange}
        />
      )}
    </div>
  );
}
