import type { ReactNode } from 'react';
import type { Schemas } from '@/api/types';
import { cn } from '@/common/cn';
import { formatUptime, formatUtcTimestamp } from '@/common/format';
import { CopyableValue, LiveDot } from '@/common/ui';
import type { LiveDotTone } from '@/common/ui';
import { useI18n } from '@/i18n';
import {
  type NodeAgentLinkStatus,
  getNodeAgentLinkStatus,
  isReverseTunnelNode,
} from '../model/nodeValidation';

export interface NodeAgentStatusCellProps {
  node: Schemas['NodeDTO'];
  showStatusDot?: boolean;
  showLastSeen?: boolean;
  middleSlot?: ReactNode;
}

function resolveLinkDot(status: NodeAgentLinkStatus): { tone: LiveDotTone; live: boolean } {
  switch (status) {
    case 'online':
      return { tone: 'ok', live: true };
    case 'pending':
      return { tone: 'info', live: true };
    case 'offline':
      return { tone: 'crit', live: false };
  }
}

function resolveLinkLabelClass(status: NodeAgentLinkStatus): string {
  switch (status) {
    case 'online':
      return 'text-series-teal';
    case 'pending':
      return 'text-info';
    case 'offline':
      return 'text-crit';
  }
}

export function NodeAgentStatusCell({
  node,
  showStatusDot = true,
  showLastSeen = true,
  middleSlot,
}: NodeAgentStatusCellProps) {
  const { t, lang } = useI18n();
  const linkStatus = getNodeAgentLinkStatus(node);
  const dotSpec = resolveLinkDot(linkStatus);
  const reverse = isReverseTunnelNode(node);
  const tunnelConnected = Boolean(node.tunnel?.connected);
  const tunnelTransportLabel =
    node.tunnel?.transport === 'wss' ? t('nodes.tunnel.transportWss') : t('nodes.tunnel.transportMtls');

  const modeLabel = reverse
    ? tunnelConnected
      ? t('nodes.tunnel.peerLabel', { transport: tunnelTransportLabel })
      : t('nodes.tunnel.modeReverse')
    : t('nodes.tunnel.transportMtls');

  const statusLabel =
    linkStatus === 'online'
      ? t('nodes.agentStatus.online')
      : linkStatus === 'offline'
        ? t('nodes.agentStatus.offline')
        : t('nodes.agentStatus.pending');

  const uptimeLabel =
    reverse && tunnelConnected && typeof node.tunnel?.uptime_sec === 'number'
      ? t('nodes.tunnel.uptime', { duration: formatUptime(node.tunnel.uptime_sec, lang) })
      : null;

  return (
    <div className="flex flex-col items-start gap-1">
      <div
        data-testid={`node-conn-mode-${node.id}`}
        className="flex min-h-5 flex-wrap items-center gap-x-1.5 gap-y-0.5 text-[0.75rem] leading-tight"
      >
        <span
          className={cn(
            'inline-flex items-center gap-1.5 font-medium whitespace-nowrap',
            showStatusDot ? resolveLinkLabelClass(linkStatus) : 'text-fg-secondary',
          )}
        >
          {showStatusDot ? <LiveDot tone={dotSpec.tone} live={dotSpec.live} size="sm" /> : null}
          <span className="sr-only">{statusLabel} · </span>
          <span translate="no">{modeLabel}</span>
        </span>
        {reverse ? (
          uptimeLabel ? (
            <span
              data-testid={`node-tunnel-uptime-${node.id}`}
              translate="no"
              className="type-mono-sm whitespace-nowrap text-fg-muted"
            >
              · {uptimeLabel}
            </span>
          ) : null
        ) : node.agent_addr ? (
          <span className="inline-flex min-w-0 items-center gap-1.5 text-fg-muted">
            <span aria-hidden="true">·</span>
            <CopyableValue value={node.agent_addr} className="text-fg-muted" />
          </span>
        ) : null}
      </div>

      {middleSlot}

      {showLastSeen ? (
        node.last_seen_at ? (
          <span className="inline-flex min-h-4 items-center gap-1 text-[0.6875rem] leading-tight text-fg-muted tabular-nums xl:whitespace-nowrap">
            <span>
              {t('nodes.agentStatus.lastSeen', {
                time: formatUtcTimestamp(node.last_seen_at),
              })}
            </span>
          </span>
        ) : linkStatus === 'pending' ? (
          <span className="type-meta inline-flex min-h-4 items-center whitespace-nowrap text-fg-muted">
            {t('nodes.health.pendingFirstPoll')}
          </span>
        ) : null
      ) : null}
    </div>
  );
}
