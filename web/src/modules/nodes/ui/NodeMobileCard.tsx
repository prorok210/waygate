import type { ReactNode } from 'react';
import { Link } from '@tanstack/react-router';
import type { Schemas } from '@/api/types';
import { cn } from '@/common/cn';
import { Chevron, StatusBadge } from '@/common/ui';
import type { StatusTone } from '@/common/ui';
import { useI18n } from '@/i18n';
import {
  getNodeAgentLinkStatus,
  getNodeAttentionMessage,
  isReverseTunnelNode,
  nodeNeedsAttention,
} from '../model/nodeValidation';
import { NodeConnectionBadge } from './NodeConnectionBadge';
import { NodeCoreStatusCell } from './NodeCoreStatusCell';
import { NodeEndpointsCell } from './NodeEndpointsCell';
import type { NodeErrorEntry } from './NodeErrorPopover';
import { NodeTransportBadges } from './NodeTransportBadges';

export interface NodeMobileCardProps {
  node: Schemas['NodeDTO'];
  pendingBadge?: ReactNode;
  mirrorBadge?: ReactNode;
  ipBadges?: ReactNode;
  extraErrors?: readonly NodeErrorEntry[];
}

export function NodeMobileCard({
  node,
  pendingBadge,
  mirrorBadge,
  ipBadges,
  extraErrors = [],
}: NodeMobileCardProps) {
  const { t } = useI18n();
  const linkStatus = getNodeAgentLinkStatus(node);
  const linkTone: StatusTone = linkStatus === 'online' ? 'ok' : linkStatus === 'pending' ? 'info' : 'crit';
  const linkLabel =
    linkStatus === 'online'
      ? t('nodes.agentStatus.online')
      : linkStatus === 'pending'
        ? t('nodes.agentStatus.pending')
        : t('nodes.agentStatus.offline');

  const hasAgentError = nodeNeedsAttention(node);
  const hasAnyError = hasAgentError || extraErrors.length > 0;

  return (
    <div
      data-testid={`mobile-node-card-${node.id}`}
      className={cn(
        'flex min-h-11 flex-col justify-center gap-2.5',
        hasAnyError ? '-m-1 rounded-md bg-crit-tint/40 p-2.5' : '',
      )}
    >
      <div className="flex min-w-0 flex-col gap-1.5">
        <div className="flex items-start justify-between gap-2">
          <div className="flex min-w-0 flex-wrap items-center gap-1.5">
            <Link
              to="/nodes/$id"
              params={{ id: String(node.id) }}
              className="type-table truncate font-semibold text-fg hover:text-accent-signal hover:underline"
            >
              {node.name}
            </Link>
            {!node.enabled ? (
              <StatusBadge variant="disabled" label={t('nodes.decommissionedBadge')} size="sm" />
            ) : null}
            <NodeCoreStatusCell node={node} layout="inline" />
            <StatusBadge tone={linkTone} label={linkLabel} size="sm" />
          </div>
          <Chevron direction="right" size={16} aria-hidden="true" className="mt-0.5 shrink-0 text-fg-muted" />
        </div>
        <NodeEndpointsCell node={node} variant="mobile" />
        {isReverseTunnelNode(node) ? (
          <NodeConnectionBadge node={node} compact />
        ) : (
          <span
            translate="no"
            className="type-mono-sm truncate text-fg-muted"
            title={`mTLS ${node.agent_addr}`}
          >
            mTLS {node.agent_addr}
          </span>
        )}
        <NodeTransportBadges node={node} />
        {pendingBadge || mirrorBadge || ipBadges ? (
          <div className="flex flex-wrap items-center gap-1.5">
            {pendingBadge}
            {mirrorBadge}
            {ipBadges}
          </div>
        ) : null}
      </div>

      {hasAnyError ? (
        <div role="status" className="flex flex-col gap-1.5">
          {hasAgentError ? (
            <div className="type-mono-sm rounded-sm bg-crit-tint px-2.5 py-1.5 break-words text-crit">
              {getNodeAttentionMessage(node, t('nodes.tunnel.disconnected'))}
            </div>
          ) : null}
          {extraErrors.map((entry) => (
            <div
              key={entry.id}
              className="flex flex-col gap-1 rounded-sm bg-crit-tint px-2.5 py-1.5 text-crit"
              onClick={(event) => event.stopPropagation()}
            >
              <div className="flex items-center justify-between gap-2">
                <span className="text-[0.75rem] font-semibold">{entry.title}</span>
                {entry.actionLink ? (
                  <Link
                    to={entry.actionLink.to}
                    search={entry.actionLink.search}
                    className="type-meta font-medium text-accent-signal hover:underline"
                  >
                    {entry.actionLink.label}
                  </Link>
                ) : null}
              </div>
              <span translate="no" className="type-mono-sm break-words">
                {entry.message}
              </span>
            </div>
          ))}
        </div>
      ) : null}
    </div>
  );
}
