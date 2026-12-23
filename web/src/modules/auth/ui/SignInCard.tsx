import { Button } from '@/common/ui/Button';
import { FormField, TextInput } from '@/common/ui/FormField';
import { InlineAlertBanner } from '@/common/ui/InlineAlertBanner';
import { SecretInput } from '@/common/ui/SecretInput';
import { Key } from '@/common/ui/icons/ActionIcons';
import { BrandMark } from '@/common/ui/icons/BrandMark';
import { useI18n } from '@/i18n';
import { useSignIn } from '../hooks/useSignIn';

export interface SignInCardProps {
  className?: string;
}

export function SignInCard({ className }: SignInCardProps = {}) {
  const { t } = useI18n();
  const {
    returnUrl,
    username,
    password,
    fieldErrors,
    formError,
    submitting,
    passkeySubmitting,
    canSignInWithPasskey,
    cooldownSec,
    usernameRef,
    handleUsernameChange,
    handlePasswordChange,
    handleSubmit,
    handlePasskeySignIn,
  } = useSignIn();

  return (
    <section
      aria-labelledby="signin-title"
      className={`waygate-card flex w-full max-w-[420px] flex-col gap-5 rounded-xl border border-line-hairline bg-surface p-6 sm:p-8 ${className ?? ''}`}
    >
      <header className="flex items-center gap-3">
        <span className="grid size-10 shrink-0 place-items-center rounded-md bg-capsule">
          <BrandMark size={22} variant="gradient" />
        </span>
        <div className="flex flex-col gap-0.5">
          <h1
            id="signin-title"
            translate="no"
            className="font-display text-[1.5rem] font-bold leading-none tracking-[-0.03em] text-fg"
          >
            {t('auth.title')}
          </h1>
          <span className="type-meta text-fg-muted">{t('auth.subtitle')}</span>
        </div>
      </header>

      <p className="type-body text-fg-secondary">{t('auth.signInSubtitle')}</p>

      {returnUrl && !formError ? (
        <InlineAlertBanner severity="info" message={t('auth.signInToContinue', { path: returnUrl })} />
      ) : null}

      <form noValidate onSubmit={(e) => void handleSubmit(e)} className="flex flex-col gap-4">
        <FormField id="login-username" label={t('auth.usernameLabel')} required error={fieldErrors.username}>
          <TextInput
            ref={usernameRef}
            id="login-username"
            name="username"
            type="text"
            autoComplete="username"
            spellCheck={false}
            placeholder={t('auth.usernamePlaceholder')}
            value={username}
            hasError={Boolean(fieldErrors.username)}
            aria-describedby={fieldErrors.username ? 'login-username-error' : undefined}
            disabled={submitting}
            autoFocus
            onChange={(e) => handleUsernameChange(e.target.value)}
          />
        </FormField>

        <FormField id="login-password" label={t('auth.passwordLabel')} required error={fieldErrors.password}>
          <SecretInput
            id="login-password"
            name="password"
            autoComplete="current-password"
            placeholder={t('auth.passwordPlaceholder')}
            revealLabel={t('common.revealSecret')}
            hideLabel={t('common.hideSecret')}
            value={password}
            readOnly={submitting}
            hasError={Boolean(fieldErrors.password)}
            aria-describedby={fieldErrors.password ? 'login-password-error' : undefined}
            onChange={(e) => handlePasswordChange(e.target.value)}
          />
        </FormField>

        {formError ? (
          <InlineAlertBanner
            severity={formError.severity}
            code={formError.code}
            message={formError.message}
            retryAfterSec={cooldownSec > 0 ? cooldownSec : formError.retryAfterSec}
          />
        ) : null}

        <Button
          type="submit"
          variant="primary"
          size="md"
          loading={submitting}
          disabled={submitting || passkeySubmitting || cooldownSec > 0}
          className="min-h-11 w-full"
        >
          {cooldownSec > 0
            ? t('auth.tryAgainIn', { sec: cooldownSec })
            : submitting
              ? t('auth.signingIn')
              : t('auth.signIn')}
        </Button>
      </form>

      {canSignInWithPasskey ? (
        <div className="flex flex-col gap-3">
          <div className="flex items-center gap-3 text-fg-muted">
            <span className="h-px flex-1 bg-line-hairline" />
            <span className="type-meta">{t('auth.passkeyDividerBelow')}</span>
            <span className="h-px flex-1 bg-line-hairline" />
          </div>
          <Button
            type="button"
            variant="secondary"
            size="md"
            loading={passkeySubmitting}
            disabled={submitting || passkeySubmitting || cooldownSec > 0}
            className="min-h-11 w-full"
            leftIcon={<Key size={16} />}
            onClick={() => void handlePasskeySignIn()}
          >
            {passkeySubmitting ? t('auth.passkeySigningIn') : t('auth.passkeySignIn')}
          </Button>
        </div>
      ) : null}

      <p className="type-meta text-fg-muted">
        {t('auth.forgotPasswordPrefix')}{' '}
        <code translate="no" className="mono whitespace-nowrap text-fg-secondary">
          waygated admin reset-password
        </code>{' '}
        {t('auth.forgotPasswordSuffix')}
      </p>
    </section>
  );
}
