import type { FormEvent } from 'react';
import type { Schemas } from '@/api/types';
import { Button } from '@/common/ui/Button';
import { Dialog } from '@/common/ui/Dialog';
import { FormField, TextInput } from '@/common/ui/FormField';
import { InlineAlertBanner } from '@/common/ui/InlineAlertBanner';
import { SecretInput } from '@/common/ui/SecretInput';
import { Key, Lock } from '@/common/ui/icons/ActionIcons';
import { useI18n } from '@/i18n';
import { useStepUpDialog } from '../hooks/useStepUpDialog';

export interface StepUpDialogProps {
  open: boolean;
  requiresTotp: boolean;
  passkeysAvailable?: boolean;
  username?: string | null;
  onVerify?: (payload: Schemas['StepUpRequest']) => Promise<Schemas['StepUpResponse'] | void>;
  onPasskeyVerify?: () => Promise<Schemas['StepUpResponse'] | void>;
  onSuccess: (expiresAt?: string) => void;
  onCancel: () => void;
}

const FORM_ID = 'auth-step-up-form';

export function StepUpDialog({
  open,
  requiresTotp,
  passkeysAvailable = false,
  username,
  onVerify,
  onPasskeyVerify,
  onSuccess,
  onCancel,
}: StepUpDialogProps) {
  const { t } = useI18n();
  const {
    password,
    totpCode,
    passwordError,
    totpError,
    apiError,
    isPending,
    passkeyPending,
    canUsePasskey,
    busy,
    handlePasswordChange,
    handleTotpChange,
    handleOpenChange,
    submitStepUp,
    submitPasskeyStepUp,
  } = useStepUpDialog({
    requiresTotp,
    passkeysAvailable,
    onVerify,
    onPasskeyVerify,
    onSuccess,
    onCancel,
  });

  const handleSubmit = (event: FormEvent) => {
    event.preventDefault();
    void submitStepUp();
  };

  const isServiceBusy = apiError?.code === t('auth.authBusyCode');

  return (
    <Dialog
      open={open}
      onOpenChange={handleOpenChange}
      size="sm"
      dirty={false}
      title={t('auth.stepUpTitle')}
      description={t('auth.stepUpDescription')}
      closeLabel={t('auth.stepUpCloseAria')}
      footer={
        <>
          <Button variant="secondary" size="md" disabled={busy} onClick={() => handleOpenChange(false)}>
            {t('auth.stepUpCancel')}
          </Button>
          <Button
            type="submit"
            form={FORM_ID}
            variant="primary"
            size="md"
            loading={isPending}
            disabled={passkeyPending}
          >
            {t('auth.stepUpSubmit')}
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
          <p className="type-body text-fg-secondary">{t('auth.stepUpGraceNotice')}</p>
        </div>

        {apiError ? (
          <InlineAlertBanner
            severity={apiError.severity ?? (isServiceBusy ? 'warning' : 'error')}
            code={apiError.code || undefined}
            message={apiError.message}
            retryAfterSec={apiError.retryAfterSec}
          />
        ) : null}
      </div>

      {canUsePasskey ? (
        <div className="mb-4 flex flex-col gap-3">
          <Button
            type="button"
            variant="secondary"
            size="md"
            loading={passkeyPending}
            disabled={busy}
            className="min-h-11 w-full"
            leftIcon={<Key size={16} />}
            onClick={() => void submitPasskeyStepUp()}
          >
            {passkeyPending ? t('auth.passkeyVerifying') : t('auth.passkeyVerifyButton')}
          </Button>
          <div className="flex items-center gap-3 text-fg-muted">
            <span className="h-px flex-1 bg-line-hairline" />
            <span className="type-meta">{t('auth.passkeyDivider')}</span>
            <span className="h-px flex-1 bg-line-hairline" />
          </div>
        </div>
      ) : null}

      <form id={FORM_ID} onSubmit={handleSubmit} className="flex flex-col gap-3.5" noValidate>
        {username ? (
          <input
            type="text"
            name="username"
            value={username}
            autoComplete="username"
            readOnly
            tabIndex={-1}
            aria-hidden="true"
            className="sr-only"
          />
        ) : null}

        <FormField id="step-up-password" label={t('auth.stepUpPasswordLabel')} required error={passwordError}>
          <SecretInput
            id="step-up-password"
            name="password"
            revealLabel={t('common.revealSecret')}
            hideLabel={t('common.hideSecret')}
            value={password}
            onChange={(event) => handlePasswordChange(event.target.value)}
            autoComplete="current-password"
            placeholder={t('auth.stepUpPasswordPlaceholder')}
            hasError={Boolean(passwordError)}
          />
        </FormField>

        {requiresTotp ? (
          <FormField
            id="step-up-totp-code"
            label={t('auth.stepUpTotpLabel')}
            required
            error={totpError}
            helperText={t('auth.stepUpTotpHelper')}
          >
            <TextInput
              id="step-up-totp-code"
              name="totp_code"
              value={totpCode}
              onChange={(event) => handleTotpChange(event.target.value)}
              autoComplete="one-time-code"
              maxLength={32}
              spellCheck={false}
              monospace
              placeholder={t('auth.stepUpTotpPlaceholder')}
              hasError={Boolean(totpError)}
              disabled={isPending}
            />
          </FormField>
        ) : null}
      </form>
    </Dialog>
  );
}
