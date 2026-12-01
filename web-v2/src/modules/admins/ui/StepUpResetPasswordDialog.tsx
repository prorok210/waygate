import { useRef } from 'react';
import type { FormEvent } from 'react';
import type { AdminDTO } from '@/api/types';
import { Button, Dialog, FormField, InlineAlertBanner, Lock, SecretInput, TextInput } from '@/common/ui';
import { useI18n } from '@/i18n';
import { useStepUpResetPassword } from '../hooks/useStepUpResetPassword';

export interface StepUpResetPasswordDialogProps {
  target: AdminDTO | null;
  onOpenChange: (open: boolean) => void;
}

const FORM_ID = 'step-up-reset-password-form';

export function StepUpResetPasswordDialog({ target, onOpenChange }: StepUpResetPasswordDialogProps) {
  const { t } = useI18n();
  const form = useStepUpResetPassword(target, onOpenChange);

  const newPwBoxRef = useRef<HTMLDivElement | null>(null);
  const confirmPwBoxRef = useRef<HTMLDivElement | null>(null);
  const currentPwBoxRef = useRef<HTMLDivElement | null>(null);
  const totpInputRef = useRef<HTMLInputElement | null>(null);

  const triggerSubmit = () => {
    const firstInvalid = form.submitReset();
    if (firstInvalid === 'newPassword') {
      newPwBoxRef.current?.querySelector('input')?.focus();
    } else if (firstInvalid === 'confirmPassword') {
      confirmPwBoxRef.current?.querySelector('input')?.focus();
    } else if (firstInvalid === 'currentPassword') {
      currentPwBoxRef.current?.querySelector('input')?.focus();
    } else if (firstInvalid === 'totpCode') {
      totpInputRef.current?.focus();
    }
  };

  const handleSubmit = (event: FormEvent) => {
    event.preventDefault();
    triggerSubmit();
  };

  const targetName = target?.username ?? t('admins.resetDialog.newPasswordFallbackTarget');

  return (
    <Dialog
      open={form.isOpen}
      onOpenChange={form.handleOpenChange}
      size="sm"
      dirty={false}
      title={t('admins.resetDialog.title')}
      description={t('admins.resetDialog.description', { username: targetName })}
      closeLabel={t('admins.resetDialog.closeAria')}
      footer={
        <>
          <Button
            variant="secondary"
            size="md"
            disabled={form.isPending}
            onClick={() => form.handleOpenChange(false)}
          >
            {t('admins.cancel')}
          </Button>
          <Button type="submit" form={FORM_ID} variant="primary" size="md" loading={form.isPending}>
            {t('admins.resetDialog.submitLabel')}
          </Button>
        </>
      }
    >
      <div className="mb-4 flex flex-col gap-3">
        <div className="flex items-start gap-3 rounded-lg border border-accent-signal/35 bg-violet-tint p-3">
          <span
            aria-hidden="true"
            className="mt-0.5 grid size-7 shrink-0 place-items-center rounded-full border border-accent-signal/40 bg-elevated text-accent-signal"
          >
            <Lock size={14} />
          </span>
          <p className="type-body text-fg-secondary">
            {form.isSelfTarget
              ? t('admins.resetDialog.selfWarning')
              : t('admins.resetDialog.peerNotice', { username: targetName })}
          </p>
        </div>

        {form.apiError ? (
          <InlineAlertBanner
            severity={form.isServiceBusy ? 'warning' : 'error'}
            code={form.apiError.code}
            message={form.apiError.message}
            retryAfterSec={form.apiError.retryAfterSec}
            action={
              form.isServiceBusy
                ? {
                    label: t('admins.retry'),
                    loading: form.isPending,
                    onClick: triggerSubmit,
                  }
                : undefined
            }
          />
        ) : null}
      </div>

      <form id={FORM_ID} onSubmit={handleSubmit} className="flex flex-col gap-3.5" noValidate>
        <div ref={newPwBoxRef}>
          <FormField
            id="reset-new-password"
            label={t('admins.resetDialog.newPasswordLabel', { username: targetName })}
            required
            error={form.fieldErrors.newPassword}
            helperText={
              form.newPassword.length > 0
                ? t('admins.createDialog.passwordHelperBytes', { bytes: form.newPasswordBytes })
                : t('admins.createDialog.passwordHelperEmpty')
            }
          >
            <SecretInput
              id="reset-new-password"
              name="new_password"
              value={form.newPassword}
              onChange={(event) => form.handleNewPasswordChange(event.target.value)}
              autoComplete="new-password"
              placeholder={t('admins.resetDialog.newPasswordPlaceholder')}
              hasError={Boolean(form.fieldErrors.newPassword)}
            />
          </FormField>
        </div>

        <div ref={confirmPwBoxRef}>
          <FormField
            id="reset-confirm-password"
            label={t('admins.resetDialog.confirmPasswordLabel')}
            required
            error={form.fieldErrors.confirmPassword}
          >
            <SecretInput
              id="reset-confirm-password"
              name="confirm_password"
              value={form.confirmPassword}
              onChange={(event) => form.handleConfirmPasswordChange(event.target.value)}
              autoComplete="new-password"
              placeholder={t('admins.resetDialog.confirmPasswordPlaceholder')}
              hasError={Boolean(form.fieldErrors.confirmPassword)}
            />
          </FormField>
        </div>

        <div ref={currentPwBoxRef}>
          <FormField
            id="reset-current-password"
            label={t('admins.resetDialog.currentPasswordLabel')}
            required
            error={form.fieldErrors.currentPassword}
          >
            <SecretInput
              id="reset-current-password"
              name="current_password"
              value={form.currentPassword}
              onChange={(event) => form.handleCurrentPasswordChange(event.target.value)}
              autoComplete="current-password"
              placeholder={t('admins.resetDialog.currentPasswordPlaceholder')}
              hasError={Boolean(form.fieldErrors.currentPassword)}
            />
          </FormField>
        </div>

        {form.requiresTotp ? (
          <FormField
            id="reset-totp-code"
            label={t('admins.resetDialog.totpLabel')}
            required
            error={form.fieldErrors.totpCode}
            helperText={t('admins.resetDialog.totpHelper')}
          >
            <TextInput
              ref={totpInputRef}
              id="reset-totp-code"
              name="totp_code"
              value={form.totpCode}
              onChange={(event) => form.handleTotpChange(event.target.value)}
              inputMode="numeric"
              autoComplete="one-time-code"
              maxLength={6}
              spellCheck={false}
              monospace
              placeholder={t('admins.resetDialog.totpPlaceholder')}
              hasError={Boolean(form.fieldErrors.totpCode)}
            />
          </FormField>
        ) : null}
      </form>
    </Dialog>
  );
}
