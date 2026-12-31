import type { ReactNode } from 'react';
import { Link } from '@tanstack/react-router';
import type { Schemas } from '@/api/types';
import { cn } from '@/common/cn';
import {
  Button,
  Chevron,
  DropdownMenu,
  DropdownMenuItem,
  DropdownMenuSeparator,
  EditIcon,
  Mirror,
  MoreHorizontal,
  PauseIcon,
  PlayIcon,
  Refresh,
  Rollback,
  StatusBadge,
  Trash,
} from '@/common/ui';
import type { StatusTone } from '@/common/ui';
import { useI18n } from '@/i18n';
import {
  getNodeAgentLinkStatus,
  getNodeAttentionMessage,
  isNodeCoreConfigured,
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
  canMutate?: boolean;
  isBusy?: boolean;
  onSync?: (nodeId: number) => void;
  onEdit?: (node: Schemas['NodeDTO']) => void;
  onRestart?: (node: Schemas['NodeDTO']) => void;
  onToggleEnabled?: (node: Schemas['NodeDTO'], nextEnabled: boolean) => void;
  onMakeMirror?: (node: Schemas['NodeDTO']) => void;
  onDelete?: (node: Schemas['NodeDTO']) => void;
}

export function NodeMobileCard({
  node,
  pendingBadge,
  mirrorBadge,
  ipBadges,
  extraErrors = [],
  canMutate = false,
  isBusy = false,
  onSync,
  onEdit,
  onRestart,
  onToggleEnabled,
  onMakeMirror,
  onDelete,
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
  const coreConfigured = isNodeCoreConfigured(node);
  const reverse = isReverseTunnelNode(node);
  const hasMenuActions = Boolean(onRestart || onToggleEnabled || onMakeMirror || onDelete);
  const hasQuickActions = canMutate && (Boolean(onEdit) || Boolean(onSync) || hasMenuActions);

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
        {reverse ? (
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
                    className="type-meta inline-flex min-h-9 items-center font-medium text-accent-signal hover:underline md:min-h-0"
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

      {hasQuickActions ? (
        <div
          className="flex items-center justify-end gap-2 border-t border-line-divider pt-2"
          onClick={(event) => event.stopPropagation()}
        >
          {onEdit ? (
            <Button
              variant="secondary"
              size="sm"
              className="min-h-9 flex-1"
              leftIcon={<EditIcon size={14} />}
              data-testid={`mobile-node-action-edit-${node.id}`}
              onClick={() => onEdit(node)}
            >
              {t('common.edit')}
            </Button>
          ) : null}
          {onSync ? (
            <Button
              variant="secondary"
              size="sm"
              className="min-h-9 flex-1"
              leftIcon={<Refresh size={14} />}
              disabled={!node.enabled || !coreConfigured || isBusy}
              onClick={() => onSync(node.id)}
            >
              {t('nodes.sync')}
            </Button>
          ) : null}
          {hasMenuActions ? (
            <DropdownMenu
              align="end"
              trigger={
                <Button
                  variant="icon-only"
                  size="md"
                  aria-label={`${t('common.moreActions')} ${node.name}`}
                  data-testid={`mobile-node-actions-menu-${node.id}`}
                >
                  <MoreHorizontal size={15} />
                </Button>
              }
            >
              {onRestart ? (
                <DropdownMenuItem
                  value="restart"
                  icon={<Rollback size={14} />}
                  disabled={!node.enabled || !coreConfigured || isBusy}
                  onSelect={() => onRestart(node)}
                >
                  {t('nodes.restart')}
                </DropdownMenuItem>
              ) : null}
              {onToggleEnabled ? (
                <DropdownMenuItem
                  value="toggle"
                  icon={node.enabled ? <PauseIcon size={14} /> : <PlayIcon size={14} />}
                  disabled={isBusy}
                  onSelect={() => onToggleEnabled(node, !node.enabled)}
                >
                  {node.enabled ? t('nodes.disable') : t('nodes.enable')}
                </DropdownMenuItem>
              ) : null}
              {onMakeMirror ? (
                <DropdownMenuItem
                  value="mirror"
                  icon={<Mirror size={14} />}
                  disabled={!reverse || !node.enabled || isBusy}
                  onSelect={() => onMakeMirror(node)}
                >
                  {t('nodes.makeSubscriptionMirror')}
                </DropdownMenuItem>
              ) : null}
              {onDelete ? (
                <>
                  <DropdownMenuSeparator />
                  <DropdownMenuItem
                    value="delete"
                    tone="danger"
                    icon={<Trash size={14} />}
                    disabled={isBusy}
                    onSelect={() => onDelete(node)}
                  >
                    {t('nodes.delete')}
                  </DropdownMenuItem>
                </>
              ) : null}
            </DropdownMenu>
          ) : null}
        </div>
      ) : null}
    </div>
  );
}
