import type { CoreInstallStatusDTO, InstalledCoreInfoDTO, NodeDetailDTO } from '@/api/types';
import { cn } from '@/common/cn';
import {
  Button,
  CoreHaproxy,
  CoreXray,
  Download,
  InlineAlertBanner,
  LiveDot,
  Refresh,
  SegmentedControl,
  StatusBadge,
  StatusMuted,
} from '@/common/ui';
import type { LiveDotTone } from '@/common/ui';
import { useI18n } from '@/i18n';
import { resolveInstalledXrayInfo } from '../model/coreInstall';
import {
  type NodeAgentStatus,
  getMTLSCertBadgeSpec,
  getNodeAgentStatus,
  getNodeCoreStatus,
  isNodeCoreConfigured,
  nodeNeedsAttention,
} from '../model/nodeValidation';
import { CoreInstallProgressBanner } from './CoreInstallProgressBanner';
import { NodeTransportBadges } from './NodeTransportBadges';

export interface NodeDetailActionsProps {
  enabled: boolean;
  coreConfigured?: boolean;
  canRebootVm: boolean;
  syncPending: boolean;
  restartPending: boolean;
  onSync: () => void;
  onRestart: () => void;
  onReboot: () => void;
  onDelete: () => void;
}

export function NodeDetailActions({
  enabled,
  coreConfigured = true,
  canRebootVm,
  syncPending,
  restartPending,
  onSync,
  onRestart,
  onReboot,
  onDelete,
}: NodeDetailActionsProps) {
  const { t } = useI18n();
  const coreActionDisabled = !enabled || !coreConfigured;
  const coreActionTooltip = !coreConfigured ? t('nodes.coreNotConfiguredActionHint') : undefined;

  return (
    <div className="flex flex-wrap items-center gap-2">
      <Button
        variant="secondary"
        size="md"
        leftIcon={<Refresh size={15} />}
        loading={syncPending}
        disabled={coreActionDisabled}
        title={coreActionTooltip}
        onClick={onSync}
      >
        {t('nodes.sync')}
      </Button>
      <Button
        variant="secondary"
        size="md"
        loading={restartPending}
        disabled={coreActionDisabled}
        title={coreActionTooltip}
        onClick={onRestart}
      >
        {t('nodes.restartCore')}
      </Button>
      {canRebootVm ? (
        <Button variant="secondary" size="md" onClick={onReboot}>
          {t('nodes.rebootVm')}
        </Button>
      ) : null}
      <Button variant="danger-outline" size="md" onClick={onDelete}>
        {t('nodes.delete')}
      </Button>
      {!coreConfigured ? (
        <span data-testid="core-actions-disabled-hint" className="type-meta w-full text-right text-fg-muted">
          {t('nodes.coreNotConfiguredActionHint')}
        </span>
      ) : null}
    </div>
  );
}

function InstalledCoreBadge({ core }: { core: InstalledCoreInfoDTO }) {
  const { t } = useI18n();
  const displayName = core.type === 'xray' ? 'Xray' : core.type === 'haproxy' ? 'HAProxy' : core.type;
  const label = core.available
    ? core.version
      ? t('nodes.installedCores.installedWithVersion', { core: displayName, version: core.version })
      : t('nodes.installedCores.installed', { core: displayName })
    : t('nodes.installedCores.notInstalled', { core: displayName });

  return (
    <span
      data-testid={`header-installed-core-${core.type}`}
      className={cn(
        'type-mono-sm inline-flex items-center gap-1.5 rounded-full border px-2 py-0.5 text-[0.75rem]',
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
      <span>{label}</span>
      {core.managed ? (
        <span
          data-testid={core.type === 'xray' ? 'header-xray-managed-badge' : undefined}
          title={t('nodes.coreInstall.managedByAgent')}
          className="rounded-sm bg-elevated px-1 text-[0.6875rem] text-fg-secondary"
        >
          {t('nodes.coreInstall.agentOwnedBadge')}
        </span>
      ) : null}
    </span>
  );
}

export interface NodeDetailHeaderProps {
  detail: NodeDetailDTO;
  coreSwitchPending?: boolean;
  onRequestCoreSwitch?: (nextCoreType: string) => void;
  coreInstallStatus?: CoreInstallStatusDTO | null;
  coreInstallActive?: boolean;
  onOpenXrayInstall?: () => void;
  onDismissCoreInstall?: () => void;
}

export function NodeDetailHeader({
  detail,
  coreSwitchPending = false,
  onRequestCoreSwitch,
  coreInstallStatus = null,
  coreInstallActive = false,
  onOpenXrayInstall,
  onDismissCoreInstall,
}: NodeDetailHeaderProps) {
  const { t } = useI18n();
  const { node, mtls_cert, xray_status } = detail;
  const agent = getNodeAgentStatus(node);
  const coreStatus = getNodeCoreStatus(node, xray_status.xray_up);
  const mtlsSpec = getMTLSCertBadgeSpec(mtls_cert.status, mtls_cert.days_left);

  const agentLabelMap: Record<NodeAgentStatus, string> = {
    disabled: t('nodes.agentStatus.disabled'),
    pending: t('nodes.agentStatus.pending'),
    offline: t('nodes.agentStatus.offline'),
    online: t('nodes.agentStatus.online'),
  };

  const coreLabel =
    coreStatus.kind === 'none'
      ? t('nodes.coreStatus.notConfigured')
      : coreStatus.kind === 'xray_running'
        ? t('nodes.coreStatus.xrayRunning')
        : coreStatus.kind === 'xray_down'
          ? t('nodes.coreStatus.xrayDown')
          : coreStatus.kind === 'haproxy_running'
            ? t('nodes.coreStatus.haproxyRunning')
            : coreStatus.kind === 'haproxy_down'
              ? t('nodes.coreStatus.haproxyDown')
              : coreStatus.running
                ? t('nodes.coreStatus.otherRunning', { core: coreStatus.coreType })
                : t('nodes.coreStatus.otherDown', { core: coreStatus.coreType });

  const coreIcon =
    coreStatus.kind === 'none' ? (
      <StatusMuted size={14} />
    ) : coreStatus.coreType === 'haproxy' ? (
      <CoreHaproxy size={14} />
    ) : (
      <CoreXray size={14} />
    );

  const mtlsLabel =
    mtlsSpec.status === 'valid'
      ? mtlsSpec.daysLeft !== undefined
        ? t('nodes.mtls.validDays', { days: mtlsSpec.daysLeft })
        : t('nodes.mtls.valid')
      : mtlsSpec.status === 'expiring_soon'
        ? mtlsSpec.daysLeft !== undefined
          ? t('nodes.mtls.expiringDays', { days: mtlsSpec.daysLeft })
          : t('nodes.mtls.expiringSoon')
        : mtlsSpec.status === 'expired'
          ? t('nodes.mtls.expired')
          : t('nodes.mtls.unavailable');

  const currentCoreType = isNodeCoreConfigured(node) ? node.core_type || 'xray' : 'none';
  const coreOptions = [
    { value: 'none', label: t('nodes.coreDriver.noneOption') },
    { value: 'xray', label: t('nodes.coreDriver.xrayOption') },
    { value: 'haproxy', label: t('nodes.coreDriver.haproxyOption') },
    ...(currentCoreType !== 'none' && currentCoreType !== 'xray' && currentCoreType !== 'haproxy'
      ? [{ value: currentCoreType, label: currentCoreType }]
      : []),
  ];

  const agentDotTone: LiveDotTone =
    agent.status === 'online'
      ? 'ok'
      : agent.status === 'pending'
        ? 'info'
        : agent.status === 'offline'
          ? 'crit'
          : 'muted';
  const agentDotLive = agent.status === 'online' || agent.status === 'pending';
  const installedCores = node.installed_cores ?? [];
  const xrayInfo = resolveInstalledXrayInfo(node);
  const showXrayInstallAction = currentCoreType === 'xray' && Boolean(onOpenXrayInstall);
  const showHaproxySystemBadge = currentCoreType === 'haproxy';
  const showBinaryStrip = installedCores.length > 0 || showXrayInstallAction || showHaproxySystemBadge;

  return (
    <div className="flex flex-col gap-3">
      <div className="waygate-card flex flex-col gap-3 rounded-lg border border-line-hairline bg-surface px-4 py-3">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="flex flex-wrap items-center gap-3">
            <div data-testid="node-agent-status" className="inline-flex items-center gap-2">
              <LiveDot tone={agentDotTone} live={agentDotLive} size="sm" />
              <span className="type-meta text-fg-secondary">{t('nodes.agentStatus.label')}:</span>
              <StatusBadge tone={agent.tone} label={agentLabelMap[agent.status]} />
              {node.agent_version ? (
                <span translate="no" className="type-mono-sm text-fg-muted">
                  v{node.agent_version}
                </span>
              ) : null}
            </div>

            <div data-testid="node-core-status" className="inline-flex items-center gap-2">
              <span className="type-meta text-fg-secondary">{t('nodes.coreStatus.label')}:</span>
              <StatusBadge tone={coreStatus.tone} icon={coreIcon} label={coreLabel} />
            </div>

            {node.public_ipv4 ? (
              <span translate="no" className="type-mono-sm text-fg">
                {node.public_ipv4}
              </span>
            ) : null}
            {node.wg_ip ? (
              <span translate="no" className="type-mono-sm text-fg-secondary">
                wg0 {node.wg_ip}
              </span>
            ) : null}
            <StatusBadge tone={mtlsSpec.tone} label={mtlsLabel} />
            <NodeTransportBadges node={node} />
          </div>

          {onRequestCoreSwitch ? (
            <div className="flex flex-wrap items-center gap-2">
              <span className="type-meta text-fg-secondary">{t('nodes.coreDriver.label')}</span>
              <SegmentedControl
                aria-label={t('nodes.coreDriver.ariaLabel')}
                size="sm"
                value={currentCoreType}
                disabled={coreSwitchPending || coreInstallActive}
                onValueChange={(next) => {
                  if (next !== currentCoreType) {
                    onRequestCoreSwitch(next);
                  }
                }}
                options={coreOptions}
              />
            </div>
          ) : null}
        </div>

        {showBinaryStrip ? (
          <div
            data-testid="node-installed-cores"
            className="flex flex-wrap items-center justify-between gap-2 border-t border-line-divider pt-2.5"
          >
            <div className="flex flex-wrap items-center gap-2">
              {installedCores.length > 0 ? (
                <>
                  <span className="type-meta text-fg-secondary">{t('nodes.installedCores.label')}</span>
                  {installedCores.map((core) => (
                    <InstalledCoreBadge key={core.type} core={core} />
                  ))}
                </>
              ) : currentCoreType === 'xray' && xrayInfo.version ? (
                <span
                  data-testid="header-xray-version"
                  className="type-mono-sm inline-flex items-center gap-1.5 rounded-full border border-series-teal/35 bg-teal-tint px-2 py-0.5 text-[0.75rem] text-series-teal"
                >
                  <CoreXray size={12} aria-hidden="true" />
                  <span>
                    {t('nodes.installedCores.installedWithVersion', {
                      core: 'Xray',
                      version: xrayInfo.version,
                    })}
                  </span>
                </span>
              ) : null}

              {showHaproxySystemBadge ? (
                <span data-testid="header-haproxy-system-package-badge">
                  <StatusBadge
                    tone="muted"
                    size="sm"
                    label={t('nodes.coreInstall.haproxySystemPackageShort')}
                  />
                </span>
              ) : null}
            </div>

            {showXrayInstallAction && onOpenXrayInstall ? (
              <Button
                variant="secondary"
                size="sm"
                leftIcon={<Download size={14} />}
                data-testid="header-xray-install-btn"
                disabled={coreInstallActive || coreSwitchPending || !node.enabled}
                onClick={onOpenXrayInstall}
              >
                {xrayInfo.state === 'not_installed'
                  ? t('nodes.coreInstall.installXray')
                  : t('nodes.coreInstall.upgradeReinstallXray')}
              </Button>
            ) : null}
          </div>
        ) : null}
      </div>

      {coreInstallStatus && coreInstallStatus.state !== 'idle' ? (
        <CoreInstallProgressBanner status={coreInstallStatus} onDismiss={onDismissCoreInstall} />
      ) : null}

      {nodeNeedsAttention(node) ? (
        <InlineAlertBanner
          severity="error"
          code={t('nodes.overview.nodeErrorTitle')}
          message={node.last_error}
        />
      ) : null}
    </div>
  );
}
