import { cn } from '@/common/cn';
import {
  BrandMark,
  Button,
  FormField,
  InlineAlertBanner,
  Lock,
  SecretInput,
  TextInput,
  getPillLabelClass,
} from '@/common/ui';
import { useI18n } from '@/i18n';
import { useSignIn } from '../hooks/useSignIn';

export interface SignInCardProps {
  className?: string;
}

export function SignInCard({ className }: SignInCardProps = {}) {
  const { t } = useI18n();
  const {
    hostname,
    returnUrl,
    username,
    password,
    fieldErrors,
    formError,
    submitting,
    cooldownSec,
    usernameRef,
    handleUsernameChange,
    handlePasswordChange,
    handleSubmit,
  } = useSignIn();

  return (
    <section
      aria-labelledby="signin-title"
      className={`waygate-card flex w-full max-w-[420px] flex-col gap-5 rounded-xl border border-line-rim bg-surface p-6 sm:p-8 ${className ?? ''}`}
    >
      <header className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-3">
          <span className="grid size-10 shrink-0 place-items-center rounded-md border border-line-hairline bg-elevated">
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
        </div>

        <span className="waygate-pill mono inline-flex h-7 max-w-[185px] items-center gap-1.5 rounded-full border border-line-hairline bg-input px-3 text-[0.75rem] leading-none font-medium text-fg-secondary">
          <Lock size={13} className="shrink-0 text-series-teal" />
          <span translate="no" className={cn('truncate', getPillLabelClass(hostname))}>
            {hostname}
          </span>
        </span>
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
          disabled={submitting || cooldownSec > 0}
          className="min-h-11 w-full"
        >
          {cooldownSec > 0
            ? t('auth.tryAgainIn', { sec: cooldownSec })
            : submitting
              ? t('auth.signingIn')
              : t('auth.signIn')}
        </Button>
      </form>

      <p className="type-meta text-fg-muted">
        {t('auth.forgotPasswordPrefix')}{' '}
        <code translate="no" className="mono text-fg-secondary">
          waygated admin reset-password
        </code>{' '}
        {t('auth.forgotPasswordSuffix')}
      </p>
    </section>
  );
}
