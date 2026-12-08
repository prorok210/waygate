import type { CoreInstallStatusDTO, NodeDetailDTO } from '@/api/types';
import { cn } from '@/common/cn';
import {
  Button,
  CoreHaproxy,
  CoreXray,
  InlineAlertBanner,
  LiveDot,
  Mirror,
  StatusBadge,
  StatusMuted,
} from '@/common/ui';
import { useI18n } from '@/i18n';
import { isCoreInstallActive } from '../model/coreInstall';
import {
  type NodeAgentStatus,
  getMTLSCertBadgeSpec,
  getNodeAgentStatus,
  getNodeAttentionMessage,
  getNodeCoreStatus,
  isReverseTunnelNode,
  nodeNeedsAttention,
  resolveActiveCoreVersion,
} from '../model/nodeValidation';
import { NodeConnectionBadge } from './NodeConnectionBadge';
import { NodeTransportBadges } from './NodeTransportBadges';

export interface NodeDetailActionsProps {
  canRebootVm: boolean;
  canMakeMirror?: boolean;
  onMakeMirror?: () => void;
  onReboot: () => void;
  onDelete: () => void;
}

export function NodeDetailActions({
  canRebootVm,
  canMakeMirror = false,
  onMakeMirror,
  onReboot,
  onDelete,
}: NodeDetailActionsProps) {
  const { t } = useI18n();

  return (
    <div className="flex flex-wrap items-center gap-2">
      {canMakeMirror && onMakeMirror ? (
        <Button
          variant="secondary"
          size="md"
          leftIcon={<Mirror size={15} />}
          data-testid="node-make-mirror-button"
          onClick={onMakeMirror}
        >
          {t('nodes.makeSubscriptionMirror')}
        </Button>
      ) : null}
      {canRebootVm ? (
        <Button variant="secondary" size="md" onClick={onReboot}>
          {t('nodes.rebootVm')}
        </Button>
      ) : null}
      <Button variant="danger-ghost" size="md" onClick={onDelete}>
        {t('nodes.delete')}
      </Button>
    </div>
  );
}

export interface NodeDetailHeaderProps {
  detail: NodeDetailDTO;
  coreInstallStatus?: CoreInstallStatusDTO | null;
  showInstallNotice?: boolean;
  onOpenCoreTab?: () => void;
}

export function NodeDetailHeader({
  detail,
  coreInstallStatus = null,
  showInstallNotice = false,
  onOpenCoreTab,
}: NodeDetailHeaderProps) {
  const { t } = useI18n();
  const { node, mtls_cert, xray_status } = detail;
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

  const coreName = !coreStatus.configured
    ? t('nodes.coreStatus.noneName')
    : coreStatus.coreType === 'xray'
      ? t('nodes.coreStatus.xrayName')
      : coreStatus.coreType === 'haproxy'
        ? t('nodes.coreStatus.haproxyName')
        : coreStatus.coreType;

  const coreIcon = !coreStatus.configured ? (
    <StatusMuted size={15} className="shrink-0 text-fg-muted" aria-hidden="true" />
  ) : coreStatus.coreType === 'haproxy' ? (
    <CoreHaproxy size={15} className="shrink-0 text-series-orchid" aria-hidden="true" />
  ) : (
    <CoreXray size={15} className="shrink-0 text-series-teal" aria-hidden="true" />
  );

  const coreStateBadgeLabel = !coreStatus.configured
    ? t('nodes.coreStatus.notConfigured')
    : coreStatus.running
      ? t('nodes.coreStatus.running')
      : t('nodes.coreStatus.down');

  const activeInstallPct =
    showInstallNotice && coreInstallStatus && isCoreInstallActive(coreInstallStatus.state)
      ? Math.max(0, Math.min(100, Math.round(coreInstallStatus.progress_pct || 0)))
      : null;

  const agentDotTone =
    agent.tone === 'ok'
      ? 'ok'
      : agent.tone === 'warn'
        ? 'warn'
        : agent.tone === 'crit'
          ? 'crit'
          : agent.tone === 'info'
            ? 'info'
            : 'muted';
  const agentTextClass =
    agent.tone === 'ok'
      ? 'text-ok'
      : agent.tone === 'warn'
        ? 'text-warn'
        : agent.tone === 'crit'
          ? 'text-crit'
          : agent.tone === 'info'
            ? 'text-info'
            : 'text-fg-muted';

  const coreStateDotTone = !coreStatus.configured
    ? 'muted'
    : coreStatus.running
      ? 'ok'
      : coreStatus.tone === 'warn'
        ? 'warn'
        : coreStatus.tone === 'crit'
          ? 'crit'
          : 'muted';
  const coreStateTextClass = !coreStatus.configured
    ? 'text-fg-muted'
    : coreStatus.running
      ? 'text-ok'
      : coreStatus.tone === 'warn'
        ? 'text-warn'
        : 'text-crit';

  return (
    <div className="flex flex-col gap-3">
      <div
        data-testid="node-detail-header"
        className="waygate-card overflow-hidden rounded-lg border border-line-hairline bg-surface"
      >
        <div className="grid grid-cols-1 divide-y divide-line-divider sm:grid-cols-2 lg:grid-cols-4 lg:divide-x lg:divide-y-0">
          {/* 1. Agent */}
          <div
            data-testid="node-agent-status"
            className="flex min-w-0 flex-col gap-2 px-5 py-3.5 sm:border-r sm:border-line-divider lg:border-r-0"
          >
            <span className="text-[0.6875rem] font-semibold tracking-[0.06em] text-fg-muted uppercase">
              {t('nodes.header.agentColumn')}
            </span>
            <div className="flex flex-wrap items-center gap-2">
              <span className="inline-flex items-center gap-1.5">
                <LiveDot tone={agentDotTone} live={agentDotTone === 'ok'} size="sm" />
                <span className={cn('type-table font-semibold', agentTextClass)}>
                  {agentLabelMap[agent.status]}
                </span>
              </span>
              {node.agent_version ? (
                <span translate="no" className="type-mono-sm text-fg-muted">
                  v{node.agent_version.replace(/^v/i, '')}
                </span>
              ) : null}
            </div>
            <div className="flex flex-wrap items-center gap-1.5">
              <NodeConnectionBadge node={node} />
              <StatusBadge tone={mtlsSpec.tone} label={mtlsLabel} size="sm" />
            </div>
          </div>

          {/* 2. Core (read-only) */}
          <div data-testid="node-core-status" className="flex min-w-0 flex-col gap-2 px-5 py-3.5">
            <span className="text-[0.6875rem] font-semibold tracking-[0.06em] text-fg-muted uppercase">
              {t('nodes.header.coreColumn')}
            </span>
            <div className="flex flex-wrap items-center gap-1.5">
              {coreIcon}
              <span
                className={cn(
                  'type-table font-semibold',
                  coreStatus.configured ? 'text-fg' : 'text-fg-muted',
                )}
              >
                {coreName}
              </span>
              {coreVersion ? (
                <span translate="no" className="type-mono-sm text-fg-muted">
                  {coreVersion}
                </span>
              ) : null}
            </div>
            <div className="flex flex-wrap items-center gap-1.5">
              <span className="inline-flex items-center gap-1.5">
                {coreStatus.configured ? (
                  <LiveDot tone={coreStateDotTone} live={coreStateDotTone === 'ok'} size="sm" />
                ) : (
                  <StatusMuted size={13} className="shrink-0 text-fg-muted" aria-hidden="true" />
                )}
                <span className={cn('text-[0.75rem] font-medium', coreStateTextClass)}>
                  {coreStateBadgeLabel}
                </span>
              </span>
            </div>
          </div>

          {/* 3. Endpoints */}
          <div
            data-testid="node-header-endpoints"
            className="flex min-w-0 flex-col gap-1.5 px-5 py-3.5 sm:border-r sm:border-line-divider lg:border-r-0"
          >
            <span className="text-[0.6875rem] font-semibold tracking-[0.06em] text-fg-muted uppercase">
              {t('nodes.header.endpointsColumn')}
            </span>
            <dl className="m-0 grid grid-cols-[max-content_minmax(0,1fr)] items-baseline gap-x-2.5 gap-y-1">
              <dt className="type-meta text-fg-muted">{t('nodes.header.ipv4Label')}</dt>
              <dd className="m-0 min-w-0">
                <span
                  translate="no"
                  className={cn(
                    'type-mono-sm block truncate',
                    node.public_ipv4 ? 'text-fg' : 'text-fg-muted',
                  )}
                  title={node.public_ipv4 || undefined}
                >
                  {node.public_ipv4 || '—'}
                </span>
              </dd>

              <dt className="type-meta text-fg-muted">{t('nodes.header.ipv6Label')}</dt>
              <dd className="m-0 min-w-0">
                {node.public_ipv6 ? (
                  <span className="inline-flex max-w-full min-w-0 items-center gap-1.5">
                    <span
                      translate="no"
                      data-testid="header-endpoint-ipv6"
                      className="type-mono-sm truncate text-fg"
                      title={node.public_ipv6}
                    >
                      {node.public_ipv6}
                    </span>
                    <span
                      data-testid="header-endpoint-ipv6-mode"
                      className={cn(
                        'shrink-0 rounded-sm px-1.5 py-px text-[0.625rem] leading-tight font-medium whitespace-nowrap',
                        node.publish_ipv6 ? 'bg-info-tint text-info' : 'bg-muted-tint text-fg-muted',
                      )}
                    >
                      {node.publish_ipv6 ? t('nodes.header.ipv6Published') : t('nodes.header.ipv6Transit')}
                    </span>
                  </span>
                ) : (
                  <span className="type-mono-sm text-fg-muted">—</span>
                )}
              </dd>

              {node.wg_ip ? (
                <>
                  <dt className="type-meta text-fg-muted" title={t('nodes.addDrawer.wgIp')}>
                    {t('nodes.header.wg0Label')}
                  </dt>
                  <dd className="m-0 min-w-0">
                    <span
                      translate="no"
                      className="type-mono-sm block truncate text-fg-secondary"
                      title={node.wg_ip}
                    >
                      {node.wg_ip}
                    </span>
                  </dd>
                </>
              ) : null}

              <dt className="type-meta text-fg-muted">
                {isReverseTunnelNode(node) ? t('nodes.tunnel.headerLabel') : t('nodes.header.mtlsLabel')}
              </dt>
              <dd className="m-0 min-w-0">
                <span
                  translate="no"
                  data-testid="header-endpoint-mtls"
                  className="type-mono-sm block truncate text-fg-secondary"
                  title={
                    isReverseTunnelNode(node)
                      ? node.tunnel?.remote_addr || t('nodes.tunnel.peerDisconnected')
                      : node.agent_addr
                  }
                >
                  {isReverseTunnelNode(node)
                    ? node.tunnel?.connected
                      ? `${node.tunnel.transport === 'wss' ? 'WSS' : 'mTLS'} · ${node.tunnel.remote_addr || 'connected'}`
                      : t('nodes.tunnel.peerDisconnected')
                    : node.agent_addr}
                </span>
              </dd>
            </dl>
          </div>

          {/* 4. Transport / Mode */}
          <div className="flex min-w-0 flex-col gap-2 px-5 py-3.5">
            <span className="text-[0.6875rem] font-semibold tracking-[0.06em] text-fg-muted uppercase">
              {t('nodes.header.transportColumn')}
            </span>
            <NodeTransportBadges node={node} />
          </div>
        </div>
      </div>

      {activeInstallPct !== null && onOpenCoreTab ? (
        <button
          type="button"
          data-testid="header-install-active-notice"
          onClick={onOpenCoreTab}
          className="relative flex w-full cursor-pointer flex-wrap items-center justify-between gap-2 overflow-hidden rounded-lg border border-line-hairline bg-info-tint/35 px-5 py-2.5 text-left transition-colors hover:bg-info-tint/55"
        >
          <span aria-hidden="true" className="pointer-events-none absolute inset-y-0 left-0 w-0.5 bg-info" />
          <span className="inline-flex items-center gap-2">
            <LiveDot tone="info" live size="sm" />
            <span className="type-table font-medium text-fg">
              {t('nodes.header.installRunningNotice', { pct: activeInstallPct })}
            </span>
          </span>
          <span className="type-meta font-semibold text-accent-signal">{t('nodes.header.viewProgress')}</span>
        </button>
      ) : null}

      {nodeNeedsAttention(node) ? (
        <InlineAlertBanner
          severity="error"
          code={t('nodes.overview.nodeErrorTitle')}
          message={getNodeAttentionMessage(node, t('nodes.tunnel.disconnected'))}
        />
      ) : null}
    </div>
  );
}
