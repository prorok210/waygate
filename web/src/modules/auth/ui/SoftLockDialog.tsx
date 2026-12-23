import type { FormEvent } from 'react';
import type { Schemas } from '@/api/types';
import { Button } from '@/common/ui/Button';
import { Dialog } from '@/common/ui/Dialog';
import { FormField, TextInput } from '@/common/ui/FormField';
import { InlineAlertBanner } from '@/common/ui/InlineAlertBanner';
import { SecretInput } from '@/common/ui/SecretInput';
import { Key, Lock } from '@/common/ui/icons/ActionIcons';
import { useI18n } from '@/i18n';
import { useSoftLockDialog } from '../hooks/useSoftLockDialog';

export interface SoftLockDialogProps {
  open: boolean;
  username: string;
  passkeysEnabled: boolean;
  onUnlock: (admin: Schemas['AdminIdentity'], csrfToken: string) => void;
  onSignOut: () => void;
}

const FORM_ID = 'auth-soft-lock-form';

export function SoftLockDialog({
  open,
  username: initialUsername,
  passkeysEnabled,
  onUnlock,
  onSignOut,
}: SoftLockDialogProps) {
  const { t } = useI18n();
  const state = useSoftLockDialog({
    initialUsername,
    passkeysEnabled,
    onUnlock,
  });

  const handleSubmit = (event: FormEvent) => {
    event.preventDefault();
    if (state.challengeToken) {
      void state.submitTotp();
    } else {
      void state.submitCredentials();
    }
  };

  const busy = state.isPending || state.passkeyPending;
  const coolingDown = state.cooldownSec > 0;

  return (
    <Dialog
      open={open}
      onOpenChange={() => undefined}
      dismissible={false}
      backdropClassName="backdrop-blur-md"
      size="sm"
      dirty={false}
      title={t('auth.softLockTitle')}
      description={t('auth.softLockDescription')}
      footer={
        <>
          <Button variant="ghost" size="md" disabled={busy} onClick={onSignOut}>
            {t('auth.softLockSignOut')}
          </Button>
          <Button
            type="submit"
            form={FORM_ID}
            variant="primary"
            size="md"
            loading={state.isPending}
            disabled={state.passkeyPending || coolingDown}
          >
            {coolingDown
              ? t('auth.tryAgainIn', { sec: state.cooldownSec })
              : state.challengeToken
                ? t('auth.verifyTotp')
                : t('auth.softLockSubmit')}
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
            {t('auth.softLockDraftNotice', { username: initialUsername })}
          </p>
        </div>

        {state.error ? (
          <InlineAlertBanner
            severity={state.error.severity ?? 'error'}
            code={state.error.code}
            message={state.error.message}
            retryAfterSec={coolingDown ? state.cooldownSec : state.error.retryAfterSec}
          />
        ) : null}
      </div>

      {state.canUsePasskey ? (
        <div className="mb-4 flex flex-col gap-3">
          <Button
            type="button"
            variant="secondary"
            size="md"
            loading={state.passkeyPending}
            disabled={busy || coolingDown}
            className="min-h-11 w-full"
            leftIcon={<Key size={16} />}
            onClick={() => void state.submitPasskey()}
          >
            {state.passkeyPending ? t('auth.passkeyVerifying') : t('auth.passkeyVerifyButton')}
          </Button>
          <div className="flex items-center gap-3 text-fg-muted">
            <span className="h-px flex-1 bg-line-hairline" />
            <span className="type-meta">{t('auth.passkeyDivider')}</span>
            <span className="h-px flex-1 bg-line-hairline" />
          </div>
        </div>
      ) : null}

      <form id={FORM_ID} onSubmit={handleSubmit} className="flex flex-col gap-3.5" noValidate>
        {state.challengeToken ? (
          <>
            <FormField
              id="soft-lock-totp-code"
              label={t('auth.stepUpTotpLabel')}
              required
              helperText={t('auth.stepUpTotpHelper')}
            >
              <TextInput
                id="soft-lock-totp-code"
                name="totp_code"
                value={state.totpCode}
                onChange={(event) => state.setTotpCode(event.target.value)}
                autoComplete="one-time-code"
                maxLength={32}
                spellCheck={false}
                monospace
                placeholder={t('auth.stepUpTotpPlaceholder')}
                disabled={busy}
              />
            </FormField>
            <Button
              type="button"
              variant="ghost"
              size="sm"
              className="self-start"
              onClick={state.resetToCredentials}
              disabled={busy}
            >
              {t('auth.softLockTotpBack')}
            </Button>
          </>
        ) : (
          <>
            <FormField id="soft-lock-username" label={t('auth.usernameLabel')} required>
              <TextInput
                id="soft-lock-username"
                name="username"
                value={state.username}
                onChange={(event) => state.setUsername(event.target.value)}
                autoComplete="username"
                spellCheck={false}
                disabled={busy}
              />
            </FormField>
            <FormField id="soft-lock-password" label={t('auth.passwordLabel')} required>
              <SecretInput
                id="soft-lock-password"
                name="password"
                revealLabel={t('common.revealSecret')}
                hideLabel={t('common.hideSecret')}
                value={state.password}
                onChange={(event) => state.setPassword(event.target.value)}
                autoComplete="current-password"
                placeholder={t('auth.passwordPlaceholder')}
                disabled={busy}
              />
            </FormField>
          </>
        )}
      </form>
    </Dialog>
  );
}
