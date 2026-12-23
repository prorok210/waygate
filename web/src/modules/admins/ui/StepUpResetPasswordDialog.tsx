import { useRef } from 'react';
import type { FormEvent } from 'react';
import type { Schemas } from '@/api/types';
import { Button, Dialog, FormField, InlineAlertBanner, Lock, SecretInput, TextInput } from '@/common/ui';
import { useI18n } from '@/i18n';
import { useStepUpResetPassword } from '../hooks/useStepUpResetPassword';

export interface StepUpResetPasswordDialogProps {
  target: Schemas['AdminDTO'] | null;
  onOpenChange: (open: boolean) => void;
}

const FORM_ID = 'step-up-reset-password-form';

function firstErrorString(errors: readonly unknown[]): string | undefined {
  const first = errors[0];
  return typeof first === 'string' && first.length > 0 ? first : undefined;
}

export function StepUpResetPasswordDialog({ target, onOpenChange }: StepUpResetPasswordDialogProps) {
  const { t } = useI18n();

  const newPwBoxRef = useRef<HTMLDivElement | null>(null);
  const confirmPwBoxRef = useRef<HTMLDivElement | null>(null);
  const currentPwBoxRef = useRef<HTMLDivElement | null>(null);
  const totpInputRef = useRef<HTMLInputElement | null>(null);

  const {
    form,
    isOpen,
    isSelfTarget,
    requiresTotp,
    newPasswordLength,
    newPasswordChars,
    newPasswordBytes,
    apiError,
    isServiceBusy,
    isPending,
    handleOpenChange,
    submitReset,
  } = useStepUpResetPassword(target, onOpenChange, (firstInvalid) => {
    if (firstInvalid === 'newPassword') {
      newPwBoxRef.current?.querySelector('input')?.focus();
    } else if (firstInvalid === 'confirmPassword') {
      confirmPwBoxRef.current?.querySelector('input')?.focus();
    } else if (firstInvalid === 'currentPassword') {
      currentPwBoxRef.current?.querySelector('input')?.focus();
    } else if (firstInvalid === 'totpCode') {
      totpInputRef.current?.focus();
    }
  });

  const handleSubmit = (event: FormEvent) => {
    event.preventDefault();
    submitReset();
  };

  const targetName = target?.username ?? t('admins.resetDialog.newPasswordFallbackTarget');

  return (
    <Dialog
      open={isOpen}
      onOpenChange={handleOpenChange}
      size="sm"
      dirty={false}
      title={t('admins.resetDialog.title')}
      description={t('admins.resetDialog.description', { username: targetName })}
      closeLabel={t('admins.resetDialog.closeAria')}
      footer={
        <>
          <Button variant="secondary" size="md" disabled={isPending} onClick={() => handleOpenChange(false)}>
            {t('admins.cancel')}
          </Button>
          <Button type="submit" form={FORM_ID} variant="primary" size="md" loading={isPending}>
            {t('admins.resetDialog.submitLabel')}
          </Button>
        </>
      }
    >
      <div className="mb-4 flex flex-col gap-3">
        <div className="flex items-start gap-3 rounded-lg border border-accent-signal/25 bg-accent-tint p-3">
          <span
            aria-hidden="true"
            className="mt-0.5 grid size-7 shrink-0 place-items-center rounded-md bg-elevated text-accent-signal"
          >
            <Lock size={14} />
          </span>
          <p className="type-body text-fg-secondary">
            {isSelfTarget
              ? t('admins.resetDialog.selfWarning')
              : t('admins.resetDialog.peerNotice', { username: targetName })}
          </p>
        </div>

        {apiError ? (
          <InlineAlertBanner
            severity={isServiceBusy ? 'warning' : 'error'}
            code={apiError.code}
            message={apiError.message}
            retryAfterSec={apiError.retryAfterSec}
            action={
              isServiceBusy
                ? {
                    label: t('admins.retry'),
                    loading: isPending,
                    onClick: submitReset,
                  }
                : undefined
            }
          />
        ) : null}
      </div>

      <form id={FORM_ID} onSubmit={handleSubmit} className="flex flex-col gap-3.5" noValidate>
        <form.Field name="newPassword">
          {(field) => {
            const error = firstErrorString(field.state.meta.errors);
            return (
              <div ref={newPwBoxRef}>
                <FormField
                  id="reset-new-password"
                  label={t('admins.resetDialog.newPasswordLabel', { username: targetName })}
                  required
                  error={error}
                  helperText={
                    newPasswordLength > 0
                      ? t('admins.createDialog.passwordHelperBytes', {
                          chars: newPasswordChars,
                          bytes: newPasswordBytes,
                        })
                      : t('admins.createDialog.passwordHelperEmpty')
                  }
                >
                  <SecretInput
                    id="reset-new-password"
                    name="new_password"
                    revealLabel={t('common.revealSecret')}
                    hideLabel={t('common.hideSecret')}
                    value={field.state.value}
                    onChange={(event) => {
                      field.handleChange(event.target.value);
                      if (field.state.meta.errorMap.onSubmit) {
                        field.setMeta((prev) => ({
                          ...prev,
                          errorMap: { ...prev.errorMap, onSubmit: undefined },
                        }));
                      }
                    }}
                    autoComplete="new-password"
                    placeholder={t('admins.resetDialog.newPasswordPlaceholder')}
                    hasError={Boolean(error)}
                  />
                </FormField>
              </div>
            );
          }}
        </form.Field>

        <form.Field name="confirmPassword">
          {(field) => {
            const error = firstErrorString(field.state.meta.errors);
            return (
              <div ref={confirmPwBoxRef}>
                <FormField
                  id="reset-confirm-password"
                  label={t('admins.resetDialog.confirmPasswordLabel')}
                  required
                  error={error}
                >
                  <SecretInput
                    id="reset-confirm-password"
                    name="confirm_password"
                    revealLabel={t('common.revealSecret')}
                    hideLabel={t('common.hideSecret')}
                    value={field.state.value}
                    onChange={(event) => {
                      field.handleChange(event.target.value);
                      if (field.state.meta.errorMap.onSubmit) {
                        field.setMeta((prev) => ({
                          ...prev,
                          errorMap: { ...prev.errorMap, onSubmit: undefined },
                        }));
                      }
                    }}
                    autoComplete="new-password"
                    placeholder={t('admins.resetDialog.confirmPasswordPlaceholder')}
                    hasError={Boolean(error)}
                  />
                </FormField>
              </div>
            );
          }}
        </form.Field>

        <form.Field name="currentPassword">
          {(field) => {
            const error = firstErrorString(field.state.meta.errors);
            return (
              <div ref={currentPwBoxRef}>
                <FormField
                  id="reset-current-password"
                  label={t('admins.resetDialog.currentPasswordLabel')}
                  required
                  error={error}
                >
                  <SecretInput
                    id="reset-current-password"
                    name="current_password"
                    revealLabel={t('common.revealSecret')}
                    hideLabel={t('common.hideSecret')}
                    value={field.state.value}
                    onChange={(event) => {
                      field.handleChange(event.target.value);
                      if (field.state.meta.errorMap.onSubmit) {
                        field.setMeta((prev) => ({
                          ...prev,
                          errorMap: { ...prev.errorMap, onSubmit: undefined },
                        }));
                      }
                    }}
                    autoComplete="current-password"
                    placeholder={t('admins.resetDialog.currentPasswordPlaceholder')}
                    hasError={Boolean(error)}
                  />
                </FormField>
              </div>
            );
          }}
        </form.Field>

        {requiresTotp ? (
          <form.Field name="totpCode">
            {(field) => {
              const error = firstErrorString(field.state.meta.errors);
              return (
                <FormField
                  id="reset-totp-code"
                  label={t('admins.resetDialog.totpLabel')}
                  required
                  error={error}
                  helperText={t('admins.resetDialog.totpHelper')}
                >
                  <TextInput
                    ref={totpInputRef}
                    id="reset-totp-code"
                    name="totp_code"
                    value={field.state.value}
                    onChange={(event) => {
                      field.handleChange(event.target.value);
                      if (field.state.meta.errorMap.onSubmit) {
                        field.setMeta((prev) => ({
                          ...prev,
                          errorMap: { ...prev.errorMap, onSubmit: undefined },
                        }));
                      }
                    }}
                    inputMode="numeric"
                    autoComplete="one-time-code"
                    maxLength={6}
                    spellCheck={false}
                    monospace
                    placeholder={t('admins.resetDialog.totpPlaceholder')}
                    hasError={Boolean(error)}
                  />
                </FormField>
              );
            }}
          </form.Field>
        ) : null}
      </form>
    </Dialog>
  );
}
