import { ConfirmDialog, Dialog, Skeleton } from '@/common/ui';
import { useI18n } from '@/i18n';
import type { DiffLine, SideBySideRow } from '../../model/configSyntax';
import { NodeConfigDiffView } from './NodeConfigDiffView';

export interface NodeConfigWorkbenchDialogsProps {
  nodeId: number;
  nodeName?: string;
  agentAddr: string;
  savedCoreType: string;
  draftCoreType: string;
  configFormat: string;
  candidateText: string;
  deployedText: string;
  candidateHash: string;
  deployedHash: string;
  deployedFetchError?: string;
  diffLines: readonly DiffLine[];
  sideBySideRows: readonly SideBySideRow[];
  secretsMasked: boolean;
  revealSecrets: boolean;
  diffOpen: boolean;
  previewPending: boolean;
  pendingCoreSwitchApply: boolean | null;
  resetConfirmOpen: boolean;
  savePending: boolean;
  resetPending: boolean;
  onDiffOpenChange: (open: boolean) => void;
  onToggleRevealSecrets: () => void;
  onCloseCoreSwitch: () => void;
  onConfirmCoreSwitch: () => void;
  onResetConfirmOpenChange: (open: boolean) => void;
  onConfirmReset: () => void;
}

export function NodeConfigWorkbenchDialogs({
  nodeId,
  nodeName,
  agentAddr,
  savedCoreType,
  draftCoreType,
  configFormat,
  candidateText,
  deployedText,
  candidateHash,
  deployedHash,
  deployedFetchError,
  diffLines,
  sideBySideRows,
  secretsMasked,
  revealSecrets,
  diffOpen,
  previewPending,
  pendingCoreSwitchApply,
  resetConfirmOpen,
  savePending,
  resetPending,
  onDiffOpenChange,
  onToggleRevealSecrets,
  onCloseCoreSwitch,
  onConfirmCoreSwitch,
  onResetConfirmOpenChange,
  onConfirmReset,
}: NodeConfigWorkbenchDialogsProps) {
  const { t } = useI18n();

  const formatCoreName = (coreType: string) =>
    coreType === 'haproxy'
      ? t('nodes.coreDriver.haproxyOption')
      : coreType === 'xray'
        ? t('nodes.coreDriver.xrayOption')
        : coreType;

  return (
    <>
      <Dialog
        open={diffOpen}
        onOpenChange={onDiffOpenChange}
        size="xl"
        hideHeader
        title={t('nodes.workbench.diffDialogTitle')}
        closeLabel={t('common.dialog.closeAria')}
        bodyClassName="p-0"
      >
        {previewPending && !candidateText ? (
          <div className="p-5">
            <Skeleton variant="card" className="h-72" />
          </div>
        ) : (
          <NodeConfigDiffView
            agentAddr={agentAddr}
            configFormat={configFormat}
            candidateText={candidateText}
            deployedText={deployedText}
            candidateHash={candidateHash}
            deployedHash={deployedHash}
            secretsMasked={secretsMasked}
            revealSecrets={revealSecrets}
            onToggleRevealSecrets={onToggleRevealSecrets}
            onClose={() => onDiffOpenChange(false)}
            closeLabel={t('common.dialog.closeAria')}
            deployedFetchError={deployedFetchError}
            diffLines={diffLines}
            sideBySideRows={sideBySideRows}
          />
        )}
      </Dialog>

      <ConfirmDialog
        open={pendingCoreSwitchApply !== null}
        onOpenChange={(next) => {
          if (!next && !savePending) onCloseCoreSwitch();
        }}
        variant="destructive"
        title={t('nodes.coreDriver.switchConfirmTitle', {
          target: formatCoreName(draftCoreType),
        })}
        description={t('nodes.coreDriver.switchConfirmDescription', {
          name: nodeName ?? `#${nodeId}`,
          current: formatCoreName(savedCoreType),
          target: formatCoreName(draftCoreType),
        })}
        confirmLabel={
          pendingCoreSwitchApply
            ? t('nodes.coreDriver.switchAndApplyAction')
            : t('nodes.coreDriver.switchAndSaveAction')
        }
        cancelLabel={t('nodes.dialogs.cancel')}
        loading={savePending}
        onConfirm={onConfirmCoreSwitch}
      />

      <ConfirmDialog
        open={resetConfirmOpen}
        onOpenChange={onResetConfirmOpenChange}
        variant="destructive"
        title={t('nodes.workbench.resetDialogTitle')}
        description={t('nodes.workbench.resetDialogDescription')}
        confirmLabel={t('nodes.workbench.resetConfirm')}
        loading={resetPending}
        onConfirm={onConfirmReset}
      />
    </>
  );
}
