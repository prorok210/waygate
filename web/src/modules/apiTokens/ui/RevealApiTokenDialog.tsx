import type { Schemas } from '@/api/types';
import { Button, ConfirmDialog, Copy, Pill, StatusOk } from '@/common/ui';
import { useI18n } from '@/i18n';
import { useCopyTokenFeedback } from '../hooks/useCopyTokenFeedback';

export interface RevealApiTokenDialogProps {
  open: boolean;
  response: Schemas['CreateAPITokenResponse'] | null;
  onClose: () => void;
}

export function RevealApiTokenDialog({ open, response, onClose }: RevealApiTokenDialogProps) {
  const { t } = useI18n();
  const token = response?.token ?? '';
  const { copied, resetCopied, handleCopy } = useCopyTokenFeedback(token);

  return (
    <ConfirmDialog
      open={open}
      onOpenChange={() => {
        // Must acknowledge saving the token before dismissal
      }}
      variant="recovery-codes"
      title={t('apiTokens.revealDialog.title')}
      description={t('apiTokens.revealDialog.description', {
        name: response?.api_token.name ?? '',
      })}
      requireAckCheckbox={t('apiTokens.revealDialog.ackLabel')}
      confirmLabel={t('apiTokens.revealDialog.done')}
      cancelLabel={t('apiTokens.cancel')}
      onConfirm={() => {
        resetCopied();
        onClose();
      }}
    >
      <div className="flex flex-col gap-3">
        <div className="flex flex-col gap-2 rounded-md border border-line-hairline bg-input p-3">
          <div className="flex items-center justify-between gap-2">
            <span className="type-header text-fg-secondary">{t('apiTokens.revealDialog.tokenLabel')}</span>
            <Button
              variant="secondary"
              size="sm"
              leftIcon={copied ? <StatusOk size={14} className="text-ok" /> : <Copy size={14} />}
              onClick={() => void handleCopy()}
            >
              {copied ? t('apiTokens.revealDialog.copied') : t('apiTokens.revealDialog.copy')}
            </Button>
          </div>
          <code translate="no" data-testid="revealed-api-token" className="type-mono break-all text-fg">
            {token}
          </code>
        </div>

        {response?.api_token ? (
          <div className="flex flex-wrap items-center gap-1.5">
            <Pill size="sm" className="bg-capsule text-fg">
              {t(`apiTokens.roles.${response.api_token.role}`)}
            </Pill>
            {response.api_token.scopes.map((scope) => (
              <Pill key={scope} size="sm" translate="no" className="mono bg-capsule text-fg-secondary">
                {scope}
              </Pill>
            ))}
          </div>
        ) : null}

        <span className="sr-only" aria-live="polite">
          {copied ? t('apiTokens.revealDialog.copiedAnnouncement') : ''}
        </span>
      </div>
    </ConfirmDialog>
  );
}
