import type { FormEvent } from 'react';
import {
  Button,
  ConfirmDialog,
  Copy,
  FormField,
  InlineAlertBanner,
  Key,
  StatusBadge,
  StatusOk,
  TextInput,
} from '@/common/ui';
import { useI18n } from '@/i18n';
import { useTotpSecurity } from '../hooks/useTotpSecurity';
import { DisableTotpDialog } from './DisableTotpDialog';
import { RecoveryCodesDialog } from './RecoveryCodesDialog';

export function TotpSecurityCard() {
  const { t } = useI18n();
  const totp = useTotpSecurity();

  const handleEnableSubmit = (event: FormEvent) => {
    event.preventDefault();
    totp.submitEnable();
  };

  return (
    <section
      aria-labelledby="totp-security-heading"
      className="waygate-card flex h-full flex-col gap-4 rounded-lg border border-line-hairline bg-surface p-5"
    >
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-col gap-1">
          <h2 id="totp-security-heading" className="type-heading-display text-fg">
            {t('account.totp.heading')}
          </h2>
          <p className="type-body text-fg-secondary">{t('account.totp.description')}</p>
        </div>
        <StatusBadge
          variant={totp.isTotpEnabled ? 'active' : 'muted'}
          label={totp.isTotpEnabled ? t('account.twoFaEnabled') : t('account.twoFaDisabled')}
        />
      </div>

      {totp.setupError ? (
        <InlineAlertBanner severity="error" code={totp.setupError.code} message={totp.setupError.message} />
      ) : null}

      {totp.isTotpEnabled ? (
        <div className="flex flex-col gap-4 rounded-md border border-line-hairline bg-input p-4">
          <div className="flex items-start gap-2.5">
            <StatusOk size={16} className="mt-0.5 shrink-0 text-ok" />
            <div className="flex flex-col gap-1">
              <p className="type-table text-fg">{t('account.totp.activeTitle')}</p>
              <p className="type-meta text-fg-secondary">{t('account.totp.activeDescription')}</p>
            </div>
          </div>

          <div className="flex flex-col gap-2.5 border-t border-line-divider pt-3">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="flex flex-col gap-0.5">
                <p className="type-table text-fg">{t('account.totp.recoveryCodesHeading')}</p>
                <p className="type-meta text-fg-secondary">{t('account.totp.recoveryCodesDescription')}</p>
              </div>
              <StatusBadge
                variant={
                  totp.recoveryCodesRemaining === 0
                    ? 'muted'
                    : totp.recoveryCodesRemaining <= 2
                      ? 'degraded'
                      : 'active'
                }
                tone={totp.recoveryCodesRemaining === 0 ? 'crit' : undefined}
                size="sm"
                label={t('account.totp.recoveryCodesRemaining', {
                  count: totp.recoveryCodesRemaining,
                })}
              />
            </div>

            {totp.recoveryCodesRemaining <= 2 ? (
              <InlineAlertBanner
                severity={totp.recoveryCodesRemaining === 0 ? 'error' : 'warning'}
                message={
                  totp.recoveryCodesRemaining === 0
                    ? t('account.totp.recoveryCodesEmptyWarning')
                    : t('account.totp.recoveryCodesLowWarning', {
                        count: totp.recoveryCodesRemaining,
                      })
                }
              />
            ) : null}

            {totp.regenerateError ? (
              <InlineAlertBanner
                severity="error"
                code={totp.regenerateError.code}
                message={totp.regenerateError.message}
                retryAfterSec={totp.regenerateError.retryAfterSec}
              />
            ) : null}
          </div>

          <div className="flex flex-wrap items-center justify-end gap-2">
            <Button
              variant="secondary"
              size="md"
              loading={totp.isRegenerating}
              onClick={() => totp.setRegenerateConfirmOpen(true)}
            >
              {t('account.totp.regenerateCodesButton')}
            </Button>
            <Button variant="danger-outline" size="md" onClick={() => totp.setDisableDialogOpen(true)}>
              {t('account.totp.disableButton')}
            </Button>
          </div>
        </div>
      ) : totp.setupData ? (
        <form onSubmit={handleEnableSubmit} className="flex flex-col gap-4" noValidate>
          <div className="flex flex-col items-start gap-4 sm:flex-row">
            {totp.qrDataUrl ? (
              <div className="inline-flex shrink-0 rounded-md bg-white p-2">
                <img
                  src={totp.qrDataUrl}
                  alt={t('account.totp.qrAlt')}
                  width={168}
                  height={168}
                  className="block size-[168px]"
                />
              </div>
            ) : (
              <div className="flex size-[184px] shrink-0 items-center justify-center rounded-md border border-line-hairline bg-input p-3 text-center">
                <span className="type-meta text-fg-secondary">{t('account.totp.qrUnavailable')}</span>
              </div>
            )}

            <div className="flex min-w-0 flex-1 flex-col gap-3">
              <div className="flex flex-col gap-1.5 rounded-md border border-line-hairline bg-input p-3">
                <div className="flex items-center justify-between gap-2">
                  <span className="type-header text-fg-secondary">{t('account.totp.manualSecretLabel')}</span>
                  <button
                    type="button"
                    aria-label={t('account.totp.copySecretAria')}
                    onClick={() => void totp.handleCopy('secret', totp.setupData!.secret)}
                    className="waygate-touch-target inline-flex items-center gap-1 rounded-sm px-2 py-1 text-[0.75rem] font-medium text-fg-secondary hover:bg-elevated-hover hover:text-fg"
                  >
                    {totp.copiedField === 'secret' ? (
                      <>
                        <StatusOk size={14} className="text-ok" />
                        <span className="text-ok">{t('account.copied')}</span>
                      </>
                    ) : (
                      <>
                        <Copy size={14} />
                        <span>{t('account.copy')}</span>
                      </>
                    )}
                  </button>
                </div>
                <code translate="no" className="type-mono break-all text-fg">
                  {totp.setupData.secret}
                </code>
              </div>

              <div className="flex flex-col gap-1.5 rounded-md border border-line-hairline bg-input p-3">
                <div className="flex items-center justify-between gap-2">
                  <span className="type-header text-fg-secondary">
                    {t('account.totp.provisioningUriLabel')}
                  </span>
                  <button
                    type="button"
                    aria-label={t('account.totp.copyUriAria')}
                    onClick={() => void totp.handleCopy('uri', totp.setupData!.otpauth_uri)}
                    className="waygate-touch-target inline-flex items-center gap-1 rounded-sm px-2 py-1 text-[0.75rem] font-medium text-fg-secondary hover:bg-elevated-hover hover:text-fg"
                  >
                    {totp.copiedField === 'uri' ? (
                      <>
                        <StatusOk size={14} className="text-ok" />
                        <span className="text-ok">{t('account.copied')}</span>
                      </>
                    ) : (
                      <>
                        <Copy size={14} />
                        <span>{t('account.copy')}</span>
                      </>
                    )}
                  </button>
                </div>
                <code translate="no" className="type-mono-sm break-all text-fg-secondary">
                  {totp.setupData.otpauth_uri}
                </code>
              </div>

              <span className="sr-only" aria-live="polite">
                {totp.copiedField === 'secret'
                  ? t('account.totp.copySecretAnnouncement')
                  : totp.copiedField === 'uri'
                    ? t('account.totp.copyUriAnnouncement')
                    : ''}
              </span>
            </div>
          </div>

          {totp.enableError ? (
            <InlineAlertBanner
              severity="error"
              code={totp.enableError.code}
              message={totp.enableError.message}
              retryAfterSec={totp.enableError.retryAfterSec}
            />
          ) : null}

          <FormField
            id="totp-enable-code"
            label={t('account.totp.verificationCodeLabel')}
            required
            helperText={t('account.totp.verificationCodeHelper')}
          >
            <TextInput
              id="totp-enable-code"
              name="code"
              value={totp.verificationCode}
              onChange={(event) => totp.setVerificationCode(event.target.value)}
              inputMode="numeric"
              autoComplete="one-time-code"
              maxLength={6}
              spellCheck={false}
              monospace
              placeholder={t('account.totp.verificationCodePlaceholder')}
              hasError={Boolean(totp.enableError)}
            />
          </FormField>

          <div className="flex flex-wrap items-center justify-end gap-2">
            <Button variant="secondary" size="md" disabled={totp.isEnabling} onClick={totp.cancelSetup}>
              {t('account.cancel')}
            </Button>
            <Button type="submit" variant="primary" size="md" loading={totp.isEnabling}>
              {t('account.totp.enableButton')}
            </Button>
          </div>
        </form>
      ) : (
        <div className="flex flex-col gap-3 rounded-md border border-line-hairline bg-input p-4">
          <p className="type-body text-fg-secondary">{t('account.totp.disabledNotice')}</p>
          <div className="flex items-center justify-end">
            <Button
              variant="primary"
              size="md"
              leftIcon={<Key size={15} />}
              loading={totp.isSettingUp}
              onClick={totp.startSetup}
            >
              {t('account.totp.setupButton')}
            </Button>
          </div>
        </div>
      )}

      <ConfirmDialog
        open={totp.regenerateConfirmOpen}
        onOpenChange={totp.setRegenerateConfirmOpen}
        variant="destructive"
        title={t('account.totp.regenerateConfirmDialog.title')}
        description={t('account.totp.regenerateConfirmDialog.description')}
        confirmLabel={t('account.totp.regenerateConfirmDialog.confirmLabel')}
        cancelLabel={t('account.cancel')}
        loading={totp.isRegenerating}
        onConfirm={totp.regenerateRecoveryCodes}
      />

      <RecoveryCodesDialog
        open={Boolean(totp.recoveryCodes && totp.recoveryCodes.length > 0)}
        codes={totp.recoveryCodes ?? []}
        onClose={totp.clearRecoveryCodes}
      />

      <DisableTotpDialog open={totp.disableDialogOpen} onOpenChange={totp.setDisableDialogOpen} />
    </section>
  );
}
