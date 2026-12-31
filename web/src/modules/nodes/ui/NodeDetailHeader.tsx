import type { ReactNode } from 'react';
import type { Schemas } from '@/api/types';
import { cn } from '@/common/cn';
import { formatBytes, formatUptime } from '@/common/format';
import { CoreIcon, HostOsIcon, Refresh, Skeleton, StatusBadge } from '@/common/ui';
import { useI18n } from '@/i18n';
import {
  type NodeAgentStatus,
  formatInstalledCoresSummary,
  getNodeAgentStatus,
  getNodeCoreStatus,
  resolveActiveCoreVersion,
} from '../model/nodeValidation';
import { NodeAgentCertMeta } from './NodeAgentCertMeta';
import { NodeAgentStatusCell } from './NodeAgentStatusCell';
import { NodeTransportBadges } from './NodeTransportBadges';

export {
  NodeDetailActions,
  NodeDetailNotices,
  type NodeDetailActionsProps,
  type NodeDetailNoticesProps,
} from './NodeDetailHeaderActions';

export interface NodeDetailHeaderProps {
  detail: Schemas['NodeDetailDTO'];
  hostInfo?: Schemas['NodeHostInfoDTO'];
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

  const agentLabelMap: Record<NodeAgentStatus, string> = {
    disabled: t('nodes.agentStatus.disabled'),
    pending: t('nodes.agentStatus.pending'),
    offline: t('nodes.agentStatus.offline'),
    online: t('nodes.agentStatus.online'),
  };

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

  const coreIcon = <CoreIcon coreType={coreStatus.configured ? coreStatus.coreType : 'none'} size={15} />;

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

  const detectedCoresLabel = !coreStatus.configured ? formatInstalledCoresSummary(node) : '';

  return (
    <section
      data-testid="node-detail-header"
      className="flex min-w-0 flex-col gap-5 py-1 lg:flex-row lg:items-start lg:justify-between lg:gap-8"
    >
      {/* 1. Host OS Section */}
      <div data-testid="node-header-host" className="flex min-w-0 items-start">
        {hostInfo ? (
          <div className="flex min-w-0 flex-1 items-center gap-3.5">
            <span
              data-testid="node-os-badge"
              className="inline-flex shrink-0 items-center justify-center"
              title={hostInfo.distro || hostInfo.os}
            >
              <HostOsIcon
                distroId={hostInfo.distro_id}
                distro={hostInfo.distro}
                os={hostInfo.os}
                size={44}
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
              <span
                translate="no"
                className="type-mono-sm truncate text-fg-secondary tabular-nums"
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
          <div className="flex w-full items-center gap-3.5">
            <Skeleton className="size-11 shrink-0 rounded-full" />
            <div className="flex min-w-0 flex-1 flex-col gap-1.5">
              <Skeleton className="h-4 w-4/5" />
              <Skeleton className="h-3.5 w-2/3" />
              <Skeleton className="h-3.5 w-1/3" />
            </div>
          </div>
        ) : (
          <div className="flex min-w-0 items-center gap-3.5">
            <span className="inline-flex shrink-0 items-center justify-center">
              <HostOsIcon size={44} aria-hidden="true" />
            </span>
            <div className="flex min-w-0 flex-col gap-1">
              <div className="flex flex-wrap items-center gap-2">
                <span className="type-meta truncate text-fg-muted">{t('nodes.header.hostUnavailable')}</span>
                {hostInfoError && onRetryHostInfo ? (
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
              {latest_metrics?.mem_total_bytes ? (
                <span className="type-mono-sm text-fg-secondary tabular-nums">
                  RAM {formatBytes(latest_metrics.mem_total_bytes, lang)}
                </span>
              ) : null}
            </div>
          </div>
        )}
      </div>

      {/* 2. Agent Section */}
      <div data-testid="node-agent-status" className="flex min-w-0 flex-col gap-1">
        <div className="flex min-w-0 flex-wrap items-center gap-2">
          <span translate="no" className="type-table truncate font-semibold text-fg">
            waygate-agent{' '}
            {agentVersionLabel ? (
              <span className="type-mono-sm font-normal text-fg-secondary">{agentVersionLabel}</span>
            ) : null}
          </span>
          <StatusBadge tone={agent.tone} label={agentLabelMap[agent.status]} size="sm" />
        </div>
        <NodeAgentStatusCell
          node={node}
          showStatusDot={false}
          showLastSeen={false}
          middleSlot={<NodeAgentCertMeta node={node} mtlsCert={mtls_cert} />}
        />
      </div>

      {/* 3. Core Section */}
      <div data-testid="node-core-status" className="flex min-w-0 flex-col gap-1.5">
        <div className="flex min-w-0 flex-wrap items-center gap-2">
          <div className="flex min-w-0 items-center gap-1.5">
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
          <StatusBadge tone={coreStateTone} label={coreStateLabel} size="sm" />
        </div>

        {coreStatus.configured ? (
          <NodeTransportBadges node={node} showPorts />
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
    </section>
  );
}
