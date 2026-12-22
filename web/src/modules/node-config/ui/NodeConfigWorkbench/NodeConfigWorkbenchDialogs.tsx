import type { NodeSubscriptionPreviewsDTO } from '@/api/types';
import { ConfirmDialog, Dialog, Skeleton } from '@/common/ui';
import { useI18n } from '@/i18n';
import type { DiffLine, SideBySideRow } from '../../model/configSyntax';
import { NodeConfigDiffView } from './NodeConfigDiffView';
import { NodeConfigPreviewView } from './NodeConfigPreviewView';

export interface NodeConfigWorkbenchDialogsProps {
  nodeId: number;
  nodeName?: string;
  agentAddr: string;
  savedCoreType: string;
  draftCoreType: string;
  configFormat: string;
  renderedFilename: string;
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
  previewOpen: boolean;
  previewPending: boolean;
  subscriptionPreviews: NodeSubscriptionPreviewsDTO | null;
  pendingCoreSwitchApply: boolean | null;
  resetConfirmOpen: boolean;
  savePending: boolean;
  resetPending: boolean;
  onDiffOpenChange: (open: boolean) => void;
  onPreviewOpenChange: (open: boolean) => void;
  onCopyPreview: (text: string, isConfig: boolean) => void;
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
  renderedFilename,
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
  previewOpen,
  previewPending,
  subscriptionPreviews,
  pendingCoreSwitchApply,
  resetConfirmOpen,
  savePending,
  resetPending,
  onDiffOpenChange,
  onPreviewOpenChange,
  onCopyPreview,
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
      : coreType === 'singbox'
        ? t('nodes.coreDriver.singboxOption')
        : coreType === 'xray'
          ? t('nodes.coreDriver.xrayOption')
          : coreType;

  return (
    <>
      <Dialog
        open={previewOpen}
        onOpenChange={onPreviewOpenChange}
        size="xl"
        hideHeader
        title={t('nodes.workbench.previewDialogTitle')}
        closeLabel={t('common.dialog.closeAria')}
        bodyClassName="p-0"
      >
        <NodeConfigPreviewView
          configFormat={configFormat}
          renderedFilename={renderedFilename}
          candidateText={candidateText}
          candidateHash={candidateHash}
          secretsMasked={secretsMasked}
          revealSecrets={revealSecrets}
          previewPending={previewPending}
          subscriptionPreviews={subscriptionPreviews}
          onToggleRevealSecrets={onToggleRevealSecrets}
          onCopy={onCopyPreview}
          onClose={() => onPreviewOpenChange(false)}
          closeLabel={t('common.dialog.closeAria')}
        />
      </Dialog>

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
