import type { CreateNodeJoinTokenResponse } from '@/api/types';
import { Button, Dialog } from '@/common/ui';
import { useI18n } from '@/i18n';
import { JoinCommandBox } from './JoinCommandBox';

export interface NodeJoinCommandDialogProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  generated: CreateNodeJoinTokenResponse | null;
  appliedPresetTags?: readonly string[];
  remainingSec: number;
  isExpired: boolean;
  copied: boolean;
  error: string | null;
  isRevoking: boolean;
  onCopy: () => void;
  onRevoke: () => void;
}

export function NodeJoinCommandDialog({
  open,
  onOpenChange,
  generated,
  appliedPresetTags = [],
  remainingSec,
  isExpired,
  copied,
  error,
  isRevoking,
  onCopy,
  onRevoke,
}: NodeJoinCommandDialogProps) {
  const { t } = useI18n();
  const targetName = generated?.node_name?.trim() ?? '';

  return (
    <Dialog
      open={open && Boolean(generated)}
      onOpenChange={onOpenChange}
      size="md"
      title={t('nodes.addDrawer.joinCommandDialogTitle')}
      description={
        targetName
          ? t('nodes.addDrawer.joinCommandDialogSubtitleNamed', { name: targetName })
          : t('nodes.addDrawer.joinCommandDialogSubtitle')
      }
      closeLabel={t('common.dialog.closeAria')}
      footer={({ requestClose }) => (
        <>
          <Button
            type="button"
            variant="danger-outline"
            size="md"
            data-testid="revoke-join-token-btn"
            loading={isRevoking}
            onClick={onRevoke}
          >
            {t('nodes.addDrawer.reverseRevokeBtn')}
          </Button>
          <Button type="button" variant="primary" size="md" onClick={requestClose}>
            {t('nodes.addDrawer.done')}
          </Button>
        </>
      )}
    >
      {generated ? (
        <JoinCommandBox
          generated={generated}
          appliedPresetTags={appliedPresetTags}
          remainingSec={remainingSec}
          isExpired={isExpired}
          copied={copied}
          error={error}
          variant="dialog"
          onCopy={onCopy}
        />
      ) : null}
    </Dialog>
  );
}
