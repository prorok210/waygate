import { useRef } from 'react';
import type { FormEvent } from 'react';
import { Button, FormField, InlineAlertBanner, Lock, SecretInput, TextInput } from '@/common/ui';
import { useI18n } from '@/i18n';
import { useChangePassword } from '../hooks/useChangePassword';

export interface ChangePasswordCardProps {
  onDirtyChange: (dirty: boolean) => void;
}

export function ChangePasswordCard({ onDirtyChange }: ChangePasswordCardProps) {
  const { t } = useI18n();
  const form = useChangePassword(onDirtyChange);

  const currentRef = useRef<HTMLDivElement | null>(null);
  const nextRef = useRef<HTMLDivElement | null>(null);
  const confirmRef = useRef<HTMLDivElement | null>(null);
  const totpInputRef = useRef<HTMLInputElement | null>(null);

  const handleSubmit = (event: FormEvent) => {
    event.preventDefault();
    const firstInvalid = form.submitChangePassword();
    if (firstInvalid === 'current') {
      currentRef.current?.querySelector('input')?.focus();
    } else if (firstInvalid === 'next') {
      nextRef.current?.querySelector('input')?.focus();
    } else if (firstInvalid === 'confirm') {
      confirmRef.current?.querySelector('input')?.focus();
    } else if (firstInvalid === 'totp') {
      totpInputRef.current?.focus();
    }
  };

  return (
    <section
      aria-labelledby="change-password-heading"
      className="waygate-card flex h-full flex-col gap-4 rounded-lg border border-line-hairline bg-surface p-5"
    >
      <div className="flex flex-col gap-1">
        <h2 id="change-password-heading" className="type-heading-display text-fg">
          {t('account.password.heading')}
        </h2>
        <p className="type-body text-fg-secondary">{t('account.password.description')}</p>
      </div>

      <InlineAlertBanner severity="warning" message={t('account.password.revokeWarning')} />

      {form.apiError ? (
        <InlineAlertBanner
          severity={form.apiError.code === 'service_busy' ? 'warning' : 'error'}
          code={form.apiError.code}
          message={form.apiError.message}
          retryAfterSec={form.effectiveRetryAfterSec}
          action={
            form.apiError.code === 'service_busy'
              ? {
                  label: t('account.retry'),
                  loading: form.isPending,
                  onClick: form.retrySubmit,
                }
              : undefined
          }
        />
      ) : null}

      <form onSubmit={handleSubmit} className="flex flex-col gap-3.5" noValidate>
        <div ref={currentRef}>
          <FormField
            id="account-current-password"
            label={t('account.password.currentLabel')}
            required
            error={form.fieldErrors.current}
          >
            <SecretInput
              id="account-current-password"
              name="current_password"
              revealLabel={t('common.revealSecret')}
              hideLabel={t('common.hideSecret')}
              value={form.currentPassword}
              onChange={(event) => form.handleCurrentPasswordChange(event.target.value)}
              autoComplete="current-password"
              placeholder={t('account.password.currentPlaceholder')}
              hasError={Boolean(form.fieldErrors.current)}
            />
          </FormField>
        </div>

        <div ref={nextRef}>
          <FormField
            id="account-new-password"
            label={t('account.password.newLabel')}
            required
            error={form.fieldErrors.next}
            helperText={
              form.newPassword.length > 0
                ? t('account.password.newHelperBytes', {
                    chars: form.newPasswordChars,
                    bytes: form.newPasswordBytes,
                  })
                : t('account.password.newHelperEmpty')
            }
          >
            <SecretInput
              id="account-new-password"
              name="new_password"
              revealLabel={t('common.revealSecret')}
              hideLabel={t('common.hideSecret')}
              value={form.newPassword}
              onChange={(event) => form.handleNewPasswordChange(event.target.value)}
              autoComplete="new-password"
              placeholder={t('account.password.newPlaceholder')}
              hasError={Boolean(form.fieldErrors.next)}
            />
          </FormField>
        </div>

        <div ref={confirmRef}>
          <FormField
            id="account-confirm-password"
            label={t('account.password.confirmLabel')}
            required
            error={form.fieldErrors.confirm}
          >
            <SecretInput
              id="account-confirm-password"
              name="confirm_password"
              revealLabel={t('common.revealSecret')}
              hideLabel={t('common.hideSecret')}
              value={form.confirmPassword}
              onChange={(event) => form.handleConfirmPasswordChange(event.target.value)}
              autoComplete="new-password"
              placeholder={t('account.password.confirmPlaceholder')}
              hasError={Boolean(form.fieldErrors.confirm)}
            />
          </FormField>
        </div>

        {form.requiresTotp ? (
          <FormField
            id="account-pw-totp-code"
            label={t('account.password.totpLabel')}
            required
            error={form.fieldErrors.totp}
            helperText={t('account.password.totpHelper')}
          >
            <TextInput
              ref={totpInputRef}
              id="account-pw-totp-code"
              name="totp_code"
              value={form.totpCode}
              onChange={(event) => form.handleTotpChange(event.target.value)}
              autoComplete="one-time-code"
              spellCheck={false}
              monospace
              placeholder={t('account.password.totpPlaceholder')}
              hasError={Boolean(form.fieldErrors.totp)}
            />
          </FormField>
        ) : null}

        <div className="mt-1 flex items-center justify-end gap-2">
          <Button
            type="submit"
            variant="primary"
            size="md"
            leftIcon={<Lock size={15} />}
            loading={form.isPending}
          >
            {t('account.password.submitLabel')}
          </Button>
        </div>
      </form>
    </section>
  );
}
