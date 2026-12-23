import { ConfirmDialog, FormField, InlineAlertBanner, SecretInput, TextInput } from '@/common/ui';
import { useI18n } from '@/i18n';
import { useDisableTotp } from '../hooks/useDisableTotp';

export interface DisableTotpDialogProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
}

export function DisableTotpDialog({ open, onOpenChange }: DisableTotpDialogProps) {
  const { t } = useI18n();
  const dialog = useDisableTotp(onOpenChange);

  return (
    <ConfirmDialog
      open={open}
      onOpenChange={dialog.handleOpenChange}
      variant="destructive"
      title={t('account.disableTotp.title')}
      description={t('account.disableTotp.description')}
      confirmLabel={t('account.disableTotp.confirmLabel')}
      cancelLabel={t('account.cancel')}
      loading={dialog.isPending}
      onConfirm={dialog.handleConfirm}
    >
      <div className="flex flex-col gap-3">
        {dialog.errorState ? (
          <InlineAlertBanner
            severity="error"
            code={dialog.errorState.code}
            message={dialog.errorState.message}
            retryAfterSec={dialog.errorState.retryAfterSec}
          />
        ) : null}

        <FormField id="disable-totp-password" label={t('account.disableTotp.passwordLabel')} required>
          <SecretInput
            id="disable-totp-password"
            name="password"
            revealLabel={t('common.revealSecret')}
            hideLabel={t('common.hideSecret')}
            value={dialog.password}
            onChange={(event) => dialog.setPassword(event.target.value)}
            autoComplete="current-password"
            placeholder={t('account.disableTotp.passwordPlaceholder')}
            hasError={Boolean(dialog.errorState && !dialog.password)}
          />
        </FormField>

        <FormField
          id="disable-totp-code"
          label={t('account.disableTotp.codeLabel')}
          required
          helperText={t('account.disableTotp.codeHelper')}
        >
          <TextInput
            id="disable-totp-code"
            name="code"
            value={dialog.code}
            onChange={(event) => dialog.setCode(event.target.value)}
            autoComplete="one-time-code"
            spellCheck={false}
            monospace
            placeholder={t('account.disableTotp.codePlaceholder')}
            hasError={Boolean(dialog.errorState && !dialog.code.trim())}
          />
        </FormField>
      </div>
    </ConfirmDialog>
  );
}
