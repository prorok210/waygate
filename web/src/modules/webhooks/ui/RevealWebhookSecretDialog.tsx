import { Button, ConfirmDialog, Copy, StatusOk } from '@/common/ui';
import { useI18n } from '@/i18n';
import { useCopySecret } from '../hooks/useCopySecret';
import type { RevealedWebhookSecret } from '../hooks/useWebhooksTab';

export interface RevealWebhookSecretDialogProps {
  open: boolean;
  revealed: RevealedWebhookSecret | null;
  onClose: () => void;
}

export function RevealWebhookSecretDialog({ open, revealed, onClose }: RevealWebhookSecretDialogProps) {
  const { t } = useI18n();
  const secret = revealed?.secret ?? '';
  const { copied, copyFailed, resetCopied, handleCopy } = useCopySecret(secret);

  return (
    <ConfirmDialog
      open={open}
      onOpenChange={(next) => {
        if (!next) {
          resetCopied();
          onClose();
        }
      }}
      closeLabel={t('common.dialog.closeAria')}
      variant="recovery-codes"
      title={t('webhooks.revealDialog.title')}
      description={t('webhooks.revealDialog.description', { name: revealed?.name ?? '' })}
      requireAckCheckbox={t('webhooks.revealDialog.ackLabel')}
      confirmLabel={t('webhooks.revealDialog.done')}
      cancelLabel={t('webhooks.revealDialog.cancel')}
      onConfirm={() => {
        resetCopied();
        onClose();
      }}
    >
      <div className="flex flex-col gap-3">
        <div className="flex flex-col gap-2 rounded-md border border-line-hairline bg-input p-3">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <span className="type-header text-fg-secondary">{t('webhooks.revealDialog.secretLabel')}</span>
            <Button
              variant="secondary"
              size="sm"
              leftIcon={copied ? <StatusOk size={14} className="text-ok" /> : <Copy size={14} />}
              onClick={() => void handleCopy()}
            >
              {copied ? t('webhooks.revealDialog.copied') : t('webhooks.revealDialog.copy')}
            </Button>
          </div>
          <code translate="no" data-testid="revealed-webhook-secret" className="type-mono break-all text-fg">
            {secret}
          </code>
        </div>
        {copyFailed ? (
          <p role="alert" className="type-meta text-crit">
            {t('webhooks.revealDialog.copyFailed')}
          </p>
        ) : null}
        <span className="sr-only" aria-live="polite">
          {copied ? t('webhooks.revealDialog.copiedAnnouncement') : ''}
        </span>
      </div>
    </ConfirmDialog>
  );
}
