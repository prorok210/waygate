import { Link } from '@tanstack/react-router';
import type { Schemas } from '@/api/types';
import {
  Button,
  CodeIcon,
  Download,
  DropdownMenu,
  type DropdownMenuItemConfig,
  EditIcon,
  MoreHorizontal,
  PauseIcon,
  Refresh,
  getButtonClassName,
} from '@/common/ui';
import { useI18n } from '@/i18n';
import { getNodeCoreStatus, resolveInstalledCoreInfo } from '@/modules/nodes';

export interface NodeCoreTabActionsProps {
  node: Schemas['NodeDTO'];
  xrayUp?: boolean;
  coreInstallActive: boolean;
  coreSwitchPending: boolean;
  syncPending: boolean;
  restartPending: boolean;
  onSync: () => void;
  onRestart: () => void;
  onOpenXrayInstall: () => void;
  onOpenSingboxInstall?: () => void;
  onPreviewConfig: () => void;
  onDeactivateCore: () => void;
  canMutate?: boolean;
}

export function NodeCoreTabActions({
  node,
  xrayUp,
  coreInstallActive,
  coreSwitchPending,
  syncPending,
  restartPending,
  onSync,
  onRestart,
  onOpenXrayInstall,
  onOpenSingboxInstall,
  onPreviewConfig,
  onDeactivateCore,
  canMutate = true,
}: NodeCoreTabActionsProps) {
  const { t } = useI18n();
  const coreStatus = getNodeCoreStatus(node, xrayUp);
  const currentCoreType = coreStatus.coreType;
  const xrayInfo = resolveInstalledCoreInfo(node, 'xray');
  const singboxInfo = resolveInstalledCoreInfo(node, 'singbox');
  const actionsDisabled = !node.enabled || coreInstallActive || coreSwitchPending;

  if (!canMutate) {
    return (
      <div data-testid="core-tab-actions" className="flex flex-wrap items-center gap-2">
        <Button
          variant="secondary"
          size="sm"
          leftIcon={<CodeIcon size={14} />}
          data-testid="core-preview-config-btn"
          onClick={onPreviewConfig}
        >
          {t('nodes.workbench.inspectRendered')}
        </Button>
      </div>
    );
  }

  const menuItems: DropdownMenuItemConfig[] = [
    {
      id: 'preview-config',
      label: t('nodes.workbench.inspectRendered'),
      icon: <CodeIcon size={14} />,
      onSelect: onPreviewConfig,
    },
    {
      id: 'restart-core',
      label: t('nodes.coreTab.restartCore'),
      icon: <Refresh size={14} />,
      disabled: actionsDisabled || restartPending,
      onSelect: onRestart,
    },
  ];

  if (currentCoreType === 'xray') {
    menuItems.push({
      id: 'install-update-xray',
      label:
        xrayInfo.state === 'not_installed'
          ? t('nodes.coreTab.installXrayMenu')
          : t('nodes.coreTab.updateXrayMenu'),
      icon: <Download size={14} />,
      disabled: actionsDisabled,
      onSelect: onOpenXrayInstall,
    });
  } else if (currentCoreType === 'singbox' && onOpenSingboxInstall) {
    menuItems.push({
      id: 'install-update-singbox',
      label:
        singboxInfo.state === 'not_installed'
          ? t('nodes.coreTab.installSingboxMenu')
          : t('nodes.coreTab.updateSingboxMenu'),
      icon: <Download size={14} />,
      disabled: actionsDisabled,
      onSelect: onOpenSingboxInstall,
    });
  }

  menuItems.push({
    id: 'deactivate-core',
    label: t('nodes.coreTab.deactivateCore'),
    icon: <PauseIcon size={14} />,
    tone: 'danger',
    separatorBefore: true,
    disabled: coreInstallActive || coreSwitchPending,
    onSelect: onDeactivateCore,
  });

  return (
    <div data-testid="core-tab-actions" className="flex flex-wrap items-center gap-2">
      <Button
        variant="secondary"
        size="sm"
        leftIcon={<Refresh size={14} />}
        loading={syncPending}
        disabled={actionsDisabled}
        data-testid="core-sync-btn"
        onClick={onSync}
      >
        {t('nodes.sync')}
      </Button>

      <Link
        to="/nodes/$id/core/edit"
        params={{ id: String(node.id) }}
        data-testid="core-edit-config-btn"
        className={getButtonClassName('secondary', 'sm')}
      >
        <EditIcon size={14} aria-hidden="true" />
        <span>{t('nodes.coreTab.editConfiguration')}</span>
      </Link>

      <DropdownMenu
        align="end"
        items={menuItems}
        trigger={
          <Button
            variant="secondary"
            size="sm"
            className="size-9 p-0 md:size-8"
            aria-label={t('nodes.coreTab.moreActions')}
            title={t('nodes.coreTab.moreActions')}
            data-testid="core-more-actions-btn"
            disabled={coreInstallActive || coreSwitchPending}
          >
            <MoreHorizontal size={15} aria-hidden="true" />
          </Button>
        }
      />
    </div>
  );
}
