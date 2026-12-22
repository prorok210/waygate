import type { ReactNode } from 'react';
import type { CoreInstallStatusDTO, NodeDetailDTO, NodeHostInfoDTO } from '@/api/types';
import { cn } from '@/common/cn';
import { formatBytes, formatUptime, formatUtcTimestamp } from '@/common/format';
import {
  Button,
  CoreHaproxy,
  CoreSingbox,
  CoreXray,
  EditIcon,
  HostOsIcon,
  InlineAlertBanner,
  LiveDot,
  Refresh,
  Skeleton,
  StatusBadge,
  StatusMuted,
  Trash,
} from '@/common/ui';
import { useI18n } from '@/i18n';
import { getInstallableCoreLabel, isCoreInstallActive } from '../model/coreInstall';
import {
  type NodeAgentStatus,
  buildNodeCoreMetaParts,
  formatInstalledCoresSummary,
  getMTLSCertBadgeSpec,
  getNodeAgentStatus,
  getNodeAttentionMessage,
  getNodeCoreStatus,
  nodeNeedsAttention,
  resolveActiveCoreVersion,
} from '../model/nodeValidation';
import { NodeAgentStatusCell } from './NodeAgentStatusCell';
import { NodeTransportBadges } from './NodeTransportBadges';

export interface NodeDetailActionsProps {
  canRebootVm: boolean;
  refreshing?: boolean;
  onRefresh?: () => void;
  onEdit: () => void;
  onReboot: () => void;
  onDelete: () => void;
}

export function NodeDetailActions({
  canRebootVm,
  refreshing = false,
  onRefresh,
  onEdit,
  onReboot,
  onDelete,
}: NodeDetailActionsProps) {
  const { t } = useI18n();

  return (
    <div className="flex flex-wrap items-center gap-2">
      {onRefresh ? (
        <Button
          variant="ghost"
          size="md"
          leftIcon={<Refresh size={14} />}
          loading={refreshing}
          data-testid="node-refresh-button"
          onClick={onRefresh}
        >
          {t('common.refresh')}
        </Button>
      ) : null}
      <Button
        variant="secondary"
        size="md"
        leftIcon={<EditIcon size={14} />}
        data-testid="node-edit-button"
        onClick={onEdit}
      >
        {t('common.edit')}
      </Button>
      {canRebootVm ? (
        <Button variant="secondary" size="md" onClick={onReboot}>
          {t('nodes.rebootVm')}
        </Button>
      ) : null}
      <Button variant="danger-outline" size="md" leftIcon={<Trash size={14} />} onClick={onDelete}>
        {t('nodes.delete')}
      </Button>
    </div>
  );
}

export interface NodeDetailNoticesProps {
  detail: NodeDetailDTO;
  coreInstallStatus?: CoreInstallStatusDTO | null;
  showInstallNotice?: boolean;
  onOpenCoreTab?: () => void;
}

export function NodeDetailNotices({
  detail,
  coreInstallStatus = null,
  showInstallNotice = false,
  onOpenCoreTab,
}: NodeDetailNoticesProps) {
  const { t } = useI18n();
  const { node } = detail;

  const activeInstallPct =
    showInstallNotice && coreInstallStatus && isCoreInstallActive(coreInstallStatus.state)
      ? Math.max(0, Math.min(100, Math.round(coreInstallStatus.progress_pct || 0)))
      : null;

  const needsAttention = nodeNeedsAttention(node);
  if (activeInstallPct === null && !needsAttention) return null;

  return (
    <div className="flex flex-col gap-2.5">
      {activeInstallPct !== null && onOpenCoreTab ? (
        <button
          type="button"
          data-testid="header-install-active-notice"
          onClick={onOpenCoreTab}
          className="flex w-full cursor-pointer flex-wrap items-center justify-between gap-2 rounded-lg border border-info/35 bg-info-tint/35 px-5 py-2.5 text-left transition-colors hover:bg-info-tint/55"
        >
          <span className="inline-flex items-center gap-2">
            <LiveDot tone="info" live size="sm" />
            <span className="type-table font-medium text-fg">
              {t('nodes.header.installRunningNotice', {
                core: getInstallableCoreLabel(coreInstallStatus?.core_type),
                pct: activeInstallPct,
              })}
            </span>
          </span>
          <span className="type-meta font-semibold text-accent-signal">{t('nodes.header.viewProgress')}</span>
        </button>
      ) : null}

      {needsAttention ? (
        <InlineAlertBanner
          severity="error"
          code={t('nodes.overview.nodeErrorTitle')}
          message={getNodeAttentionMessage(node, t('nodes.tunnel.disconnected'))}
        />
      ) : null}
    </div>
  );
}

export interface NodeDetailHeaderProps {
  detail: NodeDetailDTO;
  hostInfo?: NodeHostInfoDTO;
  hostInfoLoading?: boolean;
  hostInfoError?: boolean;
  onRetryHostInfo?: () => void;
  mirrorsSlot?: ReactNode;
  onOpenCoreTab?: () => void;
  onOpenProvidersTab?: () => void;
}

export function NodeDetailHeader({
  detail,
  hostInfo,
  hostInfoLoading = false,
  hostInfoError = false,
  onRetryHostInfo,
  onOpenCoreTab,
}: NodeDetailHeaderProps) {
  const { t, lang } = useI18n();
  const { node, mtls_cert, xray_status, latest_metrics } = detail;
  const agent = getNodeAgentStatus(node);
  const coreStatus = getNodeCoreStatus(node, xray_status.xray_up);
  const coreVersion = resolveActiveCoreVersion(node, xray_status.last_xray_version);
  const mtlsSpec = getMTLSCertBadgeSpec(mtls_cert.status, mtls_cert.days_left);

  const agentLabelMap: Record<NodeAgentStatus, string> = {
    disabled: t('nodes.agentStatus.disabled'),
    pending: t('nodes.agentStatus.pending'),
    offline: t('nodes.agentStatus.offline'),
    online: t('nodes.agentStatus.online'),
  };

  const certLabel =
    mtlsSpec.status === 'valid'
      ? mtlsSpec.daysLeft !== undefined
        ? t('nodes.header.certValidDays', { days: mtlsSpec.daysLeft })
        : t('nodes.header.certValid')
      : mtlsSpec.status === 'expiring_soon'
        ? mtlsSpec.daysLeft !== undefined
          ? t('nodes.header.certExpiringDays', { days: mtlsSpec.daysLeft })
          : t('nodes.header.certExpiringSoon')
        : mtlsSpec.status === 'expired'
          ? t('nodes.header.certExpired')
          : t('nodes.header.certUnavailable');

  const agentVersionLabel = node.agent_version ? `v${node.agent_version.replace(/^v/i, '')}` : null;

  const coreName = !coreStatus.configured
    ? t('nodes.coreStatus.noneName')
    : coreStatus.coreType === 'xray'
      ? t('nodes.coreStatus.xrayShort')
      : coreStatus.coreType === 'haproxy'
        ? t('nodes.coreStatus.haproxyShort')
        : coreStatus.coreType === 'singbox'
          ? t('nodes.coreStatus.singboxShort')
          : coreStatus.coreType;

  const coreIcon = !coreStatus.configured ? (
    <StatusMuted size={15} className="shrink-0 text-fg-muted" aria-hidden="true" />
  ) : coreStatus.coreType === 'haproxy' ? (
    <CoreHaproxy size={15} className="shrink-0 text-series-orchid" aria-hidden="true" />
  ) : coreStatus.coreType === 'singbox' ? (
    <CoreSingbox size={15} className="shrink-0 text-series-violet" aria-hidden="true" />
  ) : (
    <CoreXray size={15} className="shrink-0 text-series-teal" aria-hidden="true" />
  );

  const coreStateLabel = !coreStatus.configured
    ? t('nodes.coreStatus.notConfigured')
    : coreStatus.running
      ? t('nodes.coreStatus.running')
      : t('nodes.coreStatus.down');

  const coreStateTone = !coreStatus.configured
    ? 'muted'
    : coreStatus.running
      ? 'ok'
      : coreStatus.tone === 'warn'
        ? 'warn'
        : 'crit';

  const mtlsTextClass =
    mtlsSpec.status === 'expired'
      ? 'text-crit'
      : mtlsSpec.status === 'expiring_soon'
        ? 'text-warn'
        : 'text-fg-secondary';

  const mtlsTooltip = [
    mtls_cert.subject_cn,
    mtls_cert.not_after ? formatUtcTimestamp(mtls_cert.not_after) : null,
  ]
    .filter(Boolean)
    .join(' · ');

  const coreMetaParts = coreStatus.configured
    ? buildNodeCoreMetaParts(node, coreStatus.coreType, {
        modeRawConfig: t('nodes.header.modeRawConfig'),
        realitySelfSteal: t('nodes.header.realitySelfStealShort'),
        realityExternal: t('nodes.header.realityExternalShort'),
        sniMux: t('nodes.header.sniMuxShort'),
        formatSniMode: (mode) => t('nodes.header.sniModeShort', { mode }),
        proxyV2: t('nodes.header.proxyV2Short'),
      })
    : [];

  const detectedCoresLabel = !coreStatus.configured ? formatInstalledCoresSummary(node) : '';

  return (
    <section
      data-testid="node-detail-header"
      className="waygate-card grid min-w-0 grid-cols-1 divide-y divide-line-divider rounded-lg border border-line-hairline bg-surface lg:grid-cols-3 lg:divide-x lg:divide-y-0"
    >
      {/* 1. Host OS Section */}
      <div data-testid="node-header-host" className="flex min-w-0 flex-col gap-2.5 p-5">
        <div className="flex min-h-6 items-center justify-between gap-2">
          <span className="text-[0.6875rem] font-semibold tracking-[0.06em] text-fg-muted uppercase">
            {t('nodes.header.osColumn')}
          </span>
          {!hostInfo && !hostInfoLoading && hostInfoError && onRetryHostInfo ? (
            <button
              type="button"
              onClick={onRetryHostInfo}
              className="inline-flex shrink-0 cursor-pointer items-center gap-1 text-[0.75rem] font-medium text-accent-signal hover:underline"
            >
              <Refresh size={12} aria-hidden="true" />
              <span>{t('nodes.detail.retry')}</span>
            </button>
          ) : null}
        </div>

        {hostInfo ? (
          <div className="flex min-w-0 items-center gap-4">
            <span
              data-testid="node-os-badge"
              className="inline-flex shrink-0 items-center justify-center"
              title={hostInfo.distro || hostInfo.os}
            >
              <HostOsIcon
                distroId={hostInfo.distro_id}
                distro={hostInfo.distro}
                os={hostInfo.os}
                size={56}
                aria-hidden="true"
              />
            </span>
            <div className="flex min-w-0 flex-1 flex-col gap-1">
              <span
                translate="no"
                className="type-table truncate font-semibold text-fg"
                title={hostInfo.distro || hostInfo.os}
              >
                {hostInfo.distro || hostInfo.os}
              </span>
              <span className="type-mono-sm truncate text-fg-secondary tabular-nums">
                {[
                  hostInfo.arch,
                  t('nodes.host.vcpu', { cores: hostInfo.cpu.cores }),
                  formatBytes(hostInfo.memory.ram_total_bytes),
                ]
                  .filter(Boolean)
                  .join(' · ')}
              </span>
              <span
                translate="no"
                className="type-mono-sm truncate text-fg-muted tabular-nums"
                title={`${hostInfo.kernel} ${hostInfo.tcp_congestion || ''}`.trim()}
              >
                {hostInfo.kernel}
                {hostInfo.tcp_congestion ? ` (${hostInfo.tcp_congestion})` : ''}
              </span>
              <span className="type-mono-sm truncate text-fg-muted tabular-nums">
                {t('nodes.host.upDuration', { uptime: formatUptime(hostInfo.uptime_sec, lang) })}
              </span>
            </div>
          </div>
        ) : hostInfoLoading ? (
          <div className="flex items-center gap-4">
            <Skeleton className="size-14 shrink-0 rounded-full" />
            <div className="flex min-w-0 flex-1 flex-col gap-1.5">
              <Skeleton className="h-4 w-4/5" />
              <Skeleton className="h-3.5 w-3/5" />
              <Skeleton className="h-3.5 w-2/3" />
              <Skeleton className="h-3.5 w-1/3" />
            </div>
          </div>
        ) : (
          <div className="flex min-w-0 items-center gap-4">
            <span className="inline-flex shrink-0 items-center justify-center">
              <HostOsIcon size={44} aria-hidden="true" />
            </span>
            <div className="flex min-w-0 flex-col gap-1">
              <span className="type-meta truncate text-fg-muted">{t('nodes.header.hostUnavailable')}</span>
              {latest_metrics?.mem_total_bytes ? (
                <span className="type-mono-sm text-fg-secondary tabular-nums">
                  RAM {formatBytes(latest_metrics.mem_total_bytes)}
                </span>
              ) : null}
            </div>
          </div>
        )}
      </div>

      {/* 2. Agent Section */}
      <div data-testid="node-agent-status" className="flex min-w-0 flex-col gap-2.5 p-5">
        <div className="flex min-h-6 items-center justify-between gap-2">
          <span className="text-[0.6875rem] font-semibold tracking-[0.06em] text-fg-muted uppercase">
            {t('nodes.header.agentColumn')}
          </span>
          <StatusBadge tone={agent.tone} label={agentLabelMap[agent.status]} size="sm" />
        </div>

        <div className="flex min-w-0 flex-col gap-1">
          <span translate="no" className="type-table truncate font-semibold text-fg">
            waygate-agent{' '}
            {agentVersionLabel ? (
              <span className="type-mono-sm font-normal text-fg-secondary">{agentVersionLabel}</span>
            ) : null}
          </span>
          <NodeAgentStatusCell
            node={node}
            showStatusDot={false}
            middleSlot={
              <span className={cn('type-mono-sm truncate', mtlsTextClass)} title={mtlsTooltip || undefined}>
                {certLabel}
              </span>
            }
          />
        </div>
      </div>

      {/* 3. Core Section */}
      <div data-testid="node-core-status" className="flex min-w-0 flex-col gap-2.5 p-5">
        <div className="flex min-h-6 items-center justify-between gap-2">
          <span className="text-[0.6875rem] font-semibold tracking-[0.06em] text-fg-muted uppercase">
            {t('nodes.header.coreColumn')}
          </span>
          <StatusBadge tone={coreStateTone} label={coreStateLabel} size="sm" />
        </div>

        <div className="flex min-w-0 flex-col gap-1.5">
          <div className="flex items-center gap-1.5">
            {coreIcon}
            <span
              className={cn(
                'type-table truncate font-semibold',
                coreStatus.configured ? 'text-fg' : 'text-fg-muted',
              )}
            >
              {coreName}
            </span>
            {coreVersion ? (
              <span translate="no" className="type-mono-sm shrink-0 text-fg-secondary">
                {coreVersion}
              </span>
            ) : null}
          </div>

          {coreStatus.configured ? (
            <>
              <NodeTransportBadges node={node} showPorts />
              {coreMetaParts.length > 0 ? (
                <span
                  className="type-mono-sm truncate text-fg-muted tabular-nums"
                  title={coreMetaParts.join(' · ')}
                >
                  {coreMetaParts.join(' · ')}
                </span>
              ) : null}
            </>
          ) : (
            <>
              {detectedCoresLabel ? (
                <span className="type-mono-sm truncate text-fg-muted">
                  {t('nodes.header.installedCores', { cores: detectedCoresLabel })}
                </span>
              ) : null}
              {onOpenCoreTab ? (
                <button
                  type="button"
                  onClick={onOpenCoreTab}
                  className="type-meta w-fit cursor-pointer font-medium text-accent-signal hover:underline"
                >
                  {t('nodes.overview.configureCoreCta')} →
                </button>
              ) : null}
            </>
          )}
        </div>
      </div>
    </section>
  );
}
