import type { ReactNode } from 'react';
import type { Schemas } from '@/api/types';
import {
  Button,
  DropdownMenu,
  type DropdownMenuItemConfig,
  EditIcon,
  InlineAlertBanner,
  Key,
  LiveDot,
  MoreHorizontal,
  Refresh,
  Trash,
} from '@/common/ui';
import { useI18n } from '@/i18n';
import { getInstallableCoreLabel, isCoreInstallActive } from '../model/coreInstall';
import { getNodeAttentionMessage, nodeNeedsAttention } from '../model/nodeValidation';

export interface NodeDetailActionsProps {
  refreshing?: boolean;
  onRefresh?: () => void;
  onEdit: () => void;
  onDelete: () => void;
  canRevokeCert?: boolean;
  onRevokeCert?: () => void;
  /** Show Edit Node inline next to Refresh (true on Overview; tucked into the Node menu on Core/Telemetry). */
  showPrimaryEdit?: boolean;
  canMutate?: boolean;
}

export function NodeDetailActions({
  refreshing = false,
  onRefresh,
  onEdit,
  onDelete,
  canRevokeCert = false,
  onRevokeCert,
  showPrimaryEdit = true,
  canMutate = true,
}: NodeDetailActionsProps) {
  const { t } = useI18n();

  const menuItems: DropdownMenuItemConfig[] = [];
  if (canMutate) {
    if (!showPrimaryEdit) {
      menuItems.push({
        id: 'edit-node',
        label: t('nodes.editNode'),
        icon: <EditIcon size={14} />,
        onSelect: onEdit,
      });
    }
    if (canRevokeCert && onRevokeCert) {
      menuItems.push({
        id: 'revoke-mtls',
        label: t('nodes.revokeAgentMtlsMenu'),
        icon: <Key size={14} />,
        tone: 'danger',
        separatorBefore: menuItems.length > 0,
        onSelect: onRevokeCert,
      });
    }
    menuItems.push({
      id: 'delete-node',
      label: t('nodes.deleteNode'),
      icon: <Trash size={14} />,
      tone: 'danger',
      separatorBefore: menuItems.length > 0 && !(canRevokeCert && onRevokeCert),
      onSelect: onDelete,
    });
  }

  return (
    <div className="flex flex-wrap items-center gap-2">
      {onRefresh ? (
        <Button
          variant="secondary"
          size="sm"
          className="size-9 p-0 md:size-8"
          leftIcon={<Refresh size={14} />}
          loading={refreshing}
          aria-label={t('common.refresh')}
          title={t('common.refresh')}
          data-testid="node-refresh-button"
          onClick={onRefresh}
        />
      ) : null}
      {canMutate && showPrimaryEdit ? (
        <Button
          variant="secondary"
          size="sm"
          leftIcon={<EditIcon size={14} />}
          data-testid="node-edit-button"
          onClick={onEdit}
        >
          {t('nodes.editNode')}
        </Button>
      ) : null}
      {menuItems.length > 0 ? (
        <DropdownMenu
          align="end"
          items={menuItems}
          trigger={
            <Button
              variant="secondary"
              size="sm"
              className="size-9 p-0 md:size-8"
              aria-label={t('nodes.nodeActionsAria')}
              title={t('nodes.nodeActionsAria')}
              data-testid="node-more-actions-btn"
            >
              <MoreHorizontal size={15} aria-hidden="true" />
            </Button>
          }
        />
      ) : null}
    </div>
  );
}

export interface NodeDetailNoticesProps {
  detail: Schemas['NodeDetailDTO'];
  coreInstallStatus?: Schemas['CoreInstallStatusDTO'] | null;
  showInstallNotice?: boolean;
  onOpenCoreTab?: () => void;
  driftNotice?: ReactNode;
}

export function NodeDetailNotices({
  detail,
  coreInstallStatus = null,
  showInstallNotice = false,
  onOpenCoreTab,
  driftNotice,
}: NodeDetailNoticesProps) {
  const { t } = useI18n();
  const { node } = detail;

  const activeInstallPct =
    showInstallNotice && coreInstallStatus && isCoreInstallActive(coreInstallStatus.state)
      ? Math.max(0, Math.min(100, Math.round(coreInstallStatus.progress_pct || 0)))
      : null;

  const needsAttention = nodeNeedsAttention(node);
  if (activeInstallPct === null && !needsAttention && !driftNotice) return null;

  return (
    <div className="flex flex-col gap-2.5">
      {driftNotice}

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
