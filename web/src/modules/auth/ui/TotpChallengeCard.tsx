import { Button } from '@/common/ui/Button';
import { FormField, TextInput } from '@/common/ui/FormField';
import { InlineAlertBanner } from '@/common/ui/InlineAlertBanner';
import { Pill, PillLabel } from '@/common/ui/Pill';
import { BrandLockupHorizontal } from '@/common/ui/icons/BrandMark';
import { useI18n } from '@/i18n';
import type { FormEvent, RefObject } from 'react';
import type { AuthFormErrorState } from '../hooks/useSignIn';
import type { ChallengeMode } from '../hooks/useTotpChallenge';

export interface TotpChallengeCardProps {
  username: string;
  mode: ChallengeMode;
  code: string;
  fieldError?: string;
  formError: AuthFormErrorState | null;
  challengeExhausted: boolean;
  submitting: boolean;
  cooldownSec: number;
  codeInputRef: RefObject<HTMLInputElement | null>;
  onCodeChange: (raw: string) => void;
  onToggleMode: () => void;
  onBackToSignIn: () => void;
  onSubmit: (event: FormEvent<HTMLFormElement>) => void | Promise<void>;
}

export function TotpChallengeCard({
  username,
  mode,
  code,
  fieldError,
  formError,
  challengeExhausted,
  submitting,
  cooldownSec,
  codeInputRef,
  onCodeChange,
  onToggleMode,
  onBackToSignIn,
  onSubmit,
}: TotpChallengeCardProps) {
  const { t } = useI18n();

  return (
    <section
      aria-labelledby="totp-title"
      className="waygate-card flex w-full max-w-[420px] flex-col gap-5 rounded-xl border border-line-hairline bg-surface p-6 sm:p-8"
    >
      <header className="flex flex-col gap-3">
        <BrandLockupHorizontal markSize={20} />
        <div className="flex flex-col gap-1.5">
          <h1 id="totp-title" className="type-display text-fg">
            {t('auth.totpTitle')}
          </h1>
          <Pill size="md" className="h-7 self-start border-line-hairline bg-input px-3 text-fg-secondary">
            <PillLabel>{t('auth.verifyingSessionFor')}</PillLabel>
            <PillLabel translate="no" className="mono text-fg">
              {username}
            </PillLabel>
          </Pill>
        </div>
      </header>

      <form noValidate onSubmit={(e) => void onSubmit(e)} className="flex flex-col gap-4">
        <FormField
          id="totp-code"
          label={mode === 'totp' ? t('auth.totpCodeLabel') : t('auth.recoveryCodeLabel')}
          required
          error={fieldError}
          helperText={t('auth.totpHelperText')}
        >
          <TextInput
            ref={codeInputRef}
            id="totp-code"
            name="code"
            type="text"
            monospace
            autoComplete="one-time-code"
            spellCheck={false}
            inputMode={mode === 'totp' ? 'numeric' : 'text'}
            maxLength={32}
            placeholder={mode === 'totp' ? '482910' : 'ABCD-EFGH-IJKL-MNOP'}
            value={code}
            hasError={Boolean(fieldError)}
            aria-describedby={fieldError ? 'totp-code-error' : 'totp-code-helper'}
            disabled={submitting || challengeExhausted}
            autoFocus
            onChange={(e) => onCodeChange(e.target.value)}
          />
        </FormField>

        <Button
          type="button"
          variant="ghost"
          size="sm"
          disabled={submitting || challengeExhausted}
          onClick={onToggleMode}
          className="-ml-2 self-start"
        >
          {mode === 'totp' ? t('auth.useRecoveryCode') : t('auth.useAuthenticatorCode')}
        </Button>

        {formError ? (
          <InlineAlertBanner
            severity={formError.severity}
            code={formError.code}
            message={formError.message}
            retryAfterSec={cooldownSec > 0 ? cooldownSec : formError.retryAfterSec}
          />
        ) : null}

        <div className="flex flex-col gap-2">
          <Button
            type="submit"
            variant="primary"
            size="md"
            loading={submitting}
            disabled={submitting || challengeExhausted || cooldownSec > 0}
            className="min-h-11 w-full"
          >
            {cooldownSec > 0
              ? t('auth.tryAgainIn', { sec: cooldownSec })
              : submitting
                ? t('auth.verifying')
                : t('auth.verifyAndSignIn')}
          </Button>

          <Button
            type="button"
            variant={challengeExhausted ? 'secondary' : 'ghost'}
            size="md"
            onClick={onBackToSignIn}
            className="min-h-11 w-full"
          >
            {t('auth.back')}
          </Button>
        </div>
      </form>
    </section>
  );
}
