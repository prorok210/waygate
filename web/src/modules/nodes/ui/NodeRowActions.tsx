import type { Schemas } from '@/api/types';
import {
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
  RowActionButton,
  RowActionsGroup,
  Trash,
} from '@/common/ui';
import { useI18n } from '@/i18n';
import { isNodeCoreConfigured, isReverseTunnelNode } from '../model/nodeValidation';

export interface NodeRowActionsProps {
  node: Schemas['NodeDTO'];
  isBusy: boolean;
  onSync: (nodeId: number) => void;
  onEdit?: (node: Schemas['NodeDTO']) => void;
  onRestart: (node: Schemas['NodeDTO']) => void;
  onToggleEnabled: (node: Schemas['NodeDTO'], nextEnabled: boolean) => void;
  onMakeMirror?: (node: Schemas['NodeDTO']) => void;
  onDelete: (node: Schemas['NodeDTO']) => void;
}

export function NodeRowActions({
  node,
  isBusy,
  onSync,
  onEdit,
  onRestart,
  onToggleEnabled,
  onMakeMirror,
  onDelete,
}: NodeRowActionsProps) {
  const { t } = useI18n();
  const coreConfigured = isNodeCoreConfigured(node);
  const reverse = isReverseTunnelNode(node);
  const coreActionTitle = !coreConfigured
    ? t('nodes.coreNotConfiguredActionHint')
    : !node.enabled
      ? t('nodes.decommissionedHint')
      : undefined;
  const mirrorDisabled = !reverse || !node.enabled || isBusy || !onMakeMirror;
  const mirrorTitle = !reverse
    ? t('nodes.mirrorRequiresReverseHint')
    : !node.enabled
      ? t('nodes.mirrorRequiresEnabledHint')
      : t('nodes.makeSubscriptionMirror');
  const toggleLabel = node.enabled ? t('nodes.disable') : t('nodes.enable');
  const moreActionsLabel = `${t('common.moreActions')} ${node.name}`;

  return (
    <RowActionsGroup testId={`node-actions-${node.id}`} className="w-full">
      {onEdit ? (
        <RowActionButton
          icon={<EditIcon size={14} />}
          label={t('nodes.editNode')}
          testId={`node-action-edit-${node.id}`}
          onClick={() => onEdit(node)}
        />
      ) : null}
      <span title={coreActionTitle ?? t('nodes.sync')} className="inline-flex">
        <RowActionButton
          icon={<Refresh size={14} />}
          label={t('nodes.sync')}
          title={coreActionTitle ?? t('nodes.sync')}
          disabled={!node.enabled || !coreConfigured || isBusy}
          onClick={() => onSync(node.id)}
        />
      </span>
      <DropdownMenu
        align="end"
        trigger={
          <RowActionButton
            icon={<MoreHorizontal size={14} />}
            label={moreActionsLabel}
            title={t('common.moreActions')}
            testId={`node-actions-menu-${node.id}`}
          />
        }
      >
        <DropdownMenuItem
          value="restart"
          icon={<Rollback size={14} />}
          disabled={!node.enabled || !coreConfigured || isBusy}
          title={coreActionTitle ?? t('nodes.restart')}
          data-testid={`node-action-restart-${node.id}`}
          onSelect={() => onRestart(node)}
        >
          {t('nodes.restart')}
        </DropdownMenuItem>
        <DropdownMenuItem
          value="toggle"
          icon={node.enabled ? <PauseIcon size={14} /> : <PlayIcon size={14} />}
          disabled={isBusy}
          data-testid={`node-action-toggle-${node.id}`}
          onSelect={() => onToggleEnabled(node, !node.enabled)}
        >
          {toggleLabel}
        </DropdownMenuItem>
        <DropdownMenuItem
          value="mirror"
          icon={<Mirror size={14} />}
          disabled={mirrorDisabled}
          title={mirrorTitle}
          data-testid={`node-action-mirror-${node.id}`}
          onSelect={() => onMakeMirror?.(node)}
        >
          {t('nodes.makeSubscriptionMirror')}
        </DropdownMenuItem>
        <DropdownMenuSeparator />
        <DropdownMenuItem
          value="delete"
          tone="danger"
          icon={<Trash size={14} />}
          disabled={isBusy}
          data-testid={`node-action-delete-${node.id}`}
          onSelect={() => onDelete(node)}
        >
          {t('nodes.delete')}
        </DropdownMenuItem>
      </DropdownMenu>
    </RowActionsGroup>
  );
}
