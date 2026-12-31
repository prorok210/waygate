import type { Schemas } from '@/api/types';
import { ConfirmDialog } from '@/common/ui';
import { useI18n } from '@/i18n';
import { XrayInstallDialog } from '@/modules/node-config';
import type { useNodeCoreInstall, useNodeCoreReleases } from '@/modules/node-config';
import { resolveInstalledCoreInfo, type useNodeDetail } from '@/modules/nodes';

export interface NodeDetailActionDialogsProps {
  node: Schemas['NodeDTO'];
  state: ReturnType<typeof useNodeDetail>;
  installCoreTarget: 'xray' | 'singbox' | null;
  onCloseInstallDialog: () => void;
  coreInstall: ReturnType<typeof useNodeCoreInstall>;
  coreReleases: ReturnType<typeof useNodeCoreReleases>;
  onSubmitCoreInstall: (request: Schemas['InstallNodeCoreRequest']) => Promise<void>;
}

export function NodeDetailActionDialogs({
  node,
  state,
  installCoreTarget,
  onCloseInstallDialog,
  coreInstall,
  coreReleases,
  onSubmitCoreInstall,
}: NodeDetailActionDialogsProps) {
  const { t } = useI18n();
  const xrayInfo = resolveInstalledCoreInfo(node, 'xray');
  const singboxInfo = resolveInstalledCoreInfo(node, 'singbox');
  const activeCoreLabel = state.formatCoreDriverLabel(node.core_type || 'none');

  return (
    <>
      <ConfirmDialog
        open={state.pendingTabSwitch !== null}
        onOpenChange={(next) => {
          if (!next) state.setPendingTabSwitch(null);
        }}
        variant="destructive"
        title={t('nodes.dialogs.discardTabTitle')}
        description={t('nodes.dialogs.discardTabDescription')}
        confirmLabel={t('nodes.dialogs.discardAndSwitch')}
        onConfirm={() => {
          if (state.pendingTabSwitch) state.commitTabChange(state.pendingTabSwitch);
        }}
      />

      <ConfirmDialog
        open={state.restartOpen}
        onOpenChange={state.setRestartOpen}
        variant="destructive"
        title={t('nodes.dialogs.restartTitle', { name: node.name })}
        description={t('nodes.dialogs.restartDescription')}
        confirmLabel={t('nodes.restartCore')}
        loading={state.restartMutation.isPending}
        onConfirm={() => state.restartMutation.mutate()}
      />

      <ConfirmDialog
        open={state.deleteOpen}
        onOpenChange={state.setDeleteOpen}
        variant="destructive"
        title={t('nodes.dialogs.deleteTitle', { name: node.name })}
        description={t('nodes.dialogs.deleteDetailDescription')}
        confirmLabel={t('nodes.deleteNode')}
        loading={state.deleteMutation.isPending}
        onConfirm={() => state.deleteMutation.mutate()}
      />

      <ConfirmDialog
        open={state.deactivateCoreOpen}
        onOpenChange={(next) => {
          if (!next && !state.switchCoreMutation.isPending) state.setDeactivateCoreOpen(false);
        }}
        variant="destructive"
        title={t('nodes.coreTab.deactivateConfirmTitle', { name: node.name })}
        description={t('nodes.coreTab.deactivateConfirmDescription', { core: activeCoreLabel })}
        confirmLabel={t('nodes.coreTab.deactivateConfirmAction')}
        cancelLabel={t('nodes.dialogs.cancel')}
        loading={state.switchCoreMutation.isPending}
        onConfirm={state.confirmDeactivateCore}
      />

      <XrayInstallDialog
        open={installCoreTarget !== null}
        onOpenChange={(next) => {
          if (!next) {
            coreInstall.installMutation.reset();
            onCloseInstallDialog();
          }
        }}
        nodeName={node.name}
        coreType={installCoreTarget ?? 'xray'}
        installedVersion={
          (installCoreTarget === 'singbox' ? singboxInfo : xrayInfo).state === 'installed'
            ? (installCoreTarget === 'singbox' ? singboxInfo : xrayInfo).version
            : undefined
        }
        managed={(installCoreTarget === 'singbox' ? singboxInfo : xrayInfo).managed}
        releaseCatalog={coreReleases}
        submitting={coreInstall.installMutation.isPending}
        submitError={coreInstall.installMutation.error}
        onSubmit={onSubmitCoreInstall}
        onClearError={() => coreInstall.installMutation.reset()}
      />

      <ConfirmDialog
        open={Boolean(state.conflictDialog)}
        onOpenChange={(next) => {
          if (!next) state.setConflictDialog(null);
        }}
        variant="conflict-409"
        title={state.conflictDialog?.title ?? t('nodes.dialogs.conflictFallbackTitle')}
        description={state.conflictDialog?.description ?? ''}
        blockingItemsHeading={
          state.conflictDialog?.blockingItemsHeading ?? t('common.dialog.blockingDeletion')
        }
        blockingItems={state.conflictDialog?.blockingItems}
        confirmLabel={t('nodes.dialogs.close')}
        closeLabel={t('common.dialog.closeAria')}
      />
    </>
  );
}
