import { Button, ConfirmDialog, Copy, StatusOk } from '@/common/ui';
import { useI18n } from '@/i18n';
import { useRecoveryCodes } from '../hooks/useRecoveryCodes';

export interface RecoveryCodesDialogProps {
  open: boolean;
  codes: string[];
  onClose: () => void;
}

export function RecoveryCodesDialog({ open, codes, onClose }: RecoveryCodesDialogProps) {
  const { t } = useI18n();
  const { copiedAll, downloaded, handleCopyAll, handleDownload } = useRecoveryCodes(codes);

  return (
    <ConfirmDialog
      open={open}
      onOpenChange={() => {
        // Dismissal is blocked until user checks acknowledgment and clicks Done
      }}
      variant="recovery-codes"
      title={t('account.recovery.title')}
      description={t('account.recovery.description', { count: codes.length })}
      requireAckCheckbox={t('account.recovery.ackLabel', { count: codes.length })}
      confirmLabel={t('account.recovery.done')}
      cancelLabel={t('account.cancel')}
      onConfirm={onClose}
    >
      <div className="flex flex-col gap-3">
        <div
          aria-label={t('account.recovery.listAria')}
          className="grid grid-cols-1 gap-2 rounded-md border border-line-hairline bg-input p-3 sm:grid-cols-2"
        >
          {codes.map((code, index) => (
            <div
              key={`${index}-${code}`}
              className="flex items-center justify-between gap-2 rounded-sm border border-line-hairline bg-surface px-2.5 py-1.5"
            >
              <span className="type-meta text-fg-muted">#{index + 1}</span>
              <code translate="no" className="type-mono-sm text-fg">
                {code}
              </code>
            </div>
          ))}
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <Button
            variant="secondary"
            size="sm"
            leftIcon={copiedAll ? <StatusOk size={14} className="text-ok" /> : <Copy size={14} />}
            onClick={() => void handleCopyAll()}
          >
            {copiedAll ? t('account.recovery.copiedAll') : t('account.recovery.copyAll')}
          </Button>
          <Button variant="secondary" size="sm" onClick={handleDownload}>
            {downloaded ? t('account.recovery.downloadedLabel') : t('account.recovery.downloadLabel')}
          </Button>
          <span className="sr-only" aria-live="polite">
            {copiedAll ? t('account.recovery.copiedAnnouncement', { count: codes.length }) : ''}
          </span>
        </div>
      </div>
    </ConfirmDialog>
  );
}
