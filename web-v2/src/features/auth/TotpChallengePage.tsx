import { useEffect, useRef, useState } from 'react';
import type { FormEvent } from 'react';
import { Navigate, useNavigate, useSearchParams } from 'react-router-dom';
import { ApiError } from '../../api/client';
import { authApi } from '../../api/queries';
import { useAuth } from '../../app/AuthContext';
import { resolveOptionalReturnUrl } from '../../app/returnUrl';
import { BrandLockupHorizontal } from '../../components/icons';
import { Button, FormField, InlineAlertBanner, TextInput, useToast } from '../../components/ui';
import type { InlineAlertSeverity } from '../../components/ui';

type ChallengeMode = 'totp' | 'recovery';

interface FormErrorState {
  severity: InlineAlertSeverity;
  code?: string;
  message: string;
  retryAfterSec?: number | null;
}

const MAX_CHALLENGE_ATTEMPTS = 5;

export function TotpChallengePage() {
  const { totpChallenge, returnUrl: contextReturnUrl, setSession, setTotpChallenge } = useAuth();
  const [searchParams] = useSearchParams();
  const navigate = useNavigate();
  const { toast } = useToast();

  const queryReturnUrl = searchParams.get('returnUrl');
  const returnUrl = queryReturnUrl
    ? resolveOptionalReturnUrl(queryReturnUrl)
    : resolveOptionalReturnUrl(contextReturnUrl);
  const loginHref = returnUrl ? `/login?returnUrl=${encodeURIComponent(returnUrl)}` : '/login';

  const [mode, setMode] = useState<ChallengeMode>('totp');
  const [code, setCode] = useState('');
  const [fieldError, setFieldError] = useState<string | undefined>(undefined);
  const [formError, setFormError] = useState<FormErrorState | null>(null);
  const [failedAttempts, setFailedAttempts] = useState(0);
  const [challengeExhausted, setChallengeExhausted] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [cooldownSec, setCooldownSec] = useState(0);

  const codeInputRef = useRef<HTMLInputElement | null>(null);
  const inFlightRef = useRef(false);

  useEffect(() => {
    if (cooldownSec <= 0) return;
    const timer = window.setInterval(() => {
      setCooldownSec((prev) => (prev <= 1 ? 0 : prev - 1));
    }, 1000);
    return () => {
      window.clearInterval(timer);
    };
  }, [cooldownSec]);

  if (!totpChallenge) {
    return <Navigate to={loginHref} replace />;
  }

  const handleToggleMode = () => {
    setMode((prev) => (prev === 'totp' ? 'recovery' : 'totp'));
    setCode('');
    setFieldError(undefined);
    setFormError(null);
    window.setTimeout(() => {
      codeInputRef.current?.focus();
    }, 0);
  };

  const handleBackToSignIn = () => {
    setTotpChallenge(null);
    navigate(loginHref, { replace: true });
  };

  const handleSubmit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    if (inFlightRef.current || submitting || challengeExhausted || cooldownSec > 0) return;

    const trimmed = code.trim();
    if (mode === 'totp') {
      if (!/^\d{6}$/.test(trimmed)) {
        setFieldError('Enter a 6-digit verification code.');
        codeInputRef.current?.focus();
        return;
      }
    } else if (trimmed.length < 4) {
      setFieldError('Enter a valid recovery code.');
      codeInputRef.current?.focus();
      return;
    }

    inFlightRef.current = true;
    setFieldError(undefined);
    setFormError(null);
    setSubmitting(true);

    try {
      const res = await authApi.verifyTotp({
        challenge_token: totpChallenge.challengeToken,
        code: trimmed,
      });

      if (res.authenticated && res.admin && res.csrf_token) {
        setSession(res.admin, res.csrf_token);
        if (mode === 'recovery') {
          toast({
            severity: 'warning',
            title: 'Signed in with recovery code',
            description: 'Check remaining recovery codes or re-enroll 2FA in Account Security.',
            action: {
              label: 'Account Security',
              onClick: () => navigate('/account?tab=security'),
            },
          });
        }
        navigate(returnUrl ?? '/', { replace: true });
        return;
      }

      setFormError({
        severity: 'error',
        code: 'AUTH ERROR',
        message: 'Unexpected verification response from control plane.',
      });
    } catch (err) {
      if (err instanceof ApiError) {
        if (err.status === 401 && err.code === 'invalid_challenge') {
          setChallengeExhausted(true);
          setFormError({
            severity: 'error',
            code: 'CHALLENGE EXPIRED',
            message: 'Login challenge is invalid or expired. Return to Sign In to start over.',
          });
        } else if (err.status === 401 && (err.code === 'invalid_totp' || err.code === 'totp_replayed')) {
          const nextAttempts = failedAttempts + 1;
          setFailedAttempts(nextAttempts);
          if (nextAttempts >= MAX_CHALLENGE_ATTEMPTS) {
            setChallengeExhausted(true);
            setFormError({
              severity: 'error',
              code: 'CHALLENGE EXHAUSTED',
              message: `Maximum verification attempts (${MAX_CHALLENGE_ATTEMPTS}) reached. Return to Sign In.`,
            });
          } else {
            const remaining = MAX_CHALLENGE_ATTEMPTS - nextAttempts;
            const baseMsg =
              err.code === 'totp_replayed'
                ? 'Verification code has already been used'
                : 'Invalid verification code';
            setFormError({
              severity: 'error',
              code: err.code.toUpperCase(),
              message: `${baseMsg} (${remaining} ${remaining === 1 ? 'attempt' : 'attempts'} remaining).`,
            });
          }
        } else if (err.status === 429) {
          const waitSec = err.retryAfterSec ?? 60;
          setCooldownSec(waitSec);
          setFormError({
            severity: 'warning',
            code: 'RATE LIMITED',
            message: 'Too many verification attempts.',
            retryAfterSec: waitSec,
          });
        } else if (err.status === 503) {
          setFormError({
            severity: 'warning',
            code: err.code === 'service_busy' ? 'AUTH BUSY' : 'UNAVAILABLE',
            message:
              err.code === 'service_busy'
                ? 'Authentication service is busy — please retry in a moment.'
                : err.error || 'Two-factor verification service is unavailable.',
            retryAfterSec: err.retryAfterSec,
          });
        } else {
          setFormError({
            severity: 'error',
            code: err.code.toUpperCase(),
            message: err.error,
          });
        }
      } else {
        setFormError({
          severity: 'error',
          code: 'NETWORK ERROR',
          message: err instanceof Error ? err.message : 'Unable to reach control plane.',
        });
      }
    } finally {
      inFlightRef.current = false;
      setSubmitting(false);
    }
  };

  return (
    <main
      id="main-content"
      tabIndex={-1}
      className="flex min-h-screen items-center justify-center px-3 py-8 sm:px-4"
    >
      <section
        aria-labelledby="totp-title"
        className="waygate-card flex w-full max-w-[400px] flex-col gap-5 rounded-[20px] border border-white/14 bg-[#111118] p-6 sm:p-8"
      >
        <header className="flex flex-col gap-3">
          <BrandLockupHorizontal markSize={20} />
          <div className="flex flex-col gap-1.5">
            <h1 id="totp-title" className="type-display text-[#F8FAFC]">
              Two-Factor Verification
            </h1>
            <p className="type-meta inline-flex items-center gap-1.5 self-start rounded-full border border-white/10 bg-[#0D0D14] px-3 py-1 text-[#A0A4B8]">
              <span>Verifying session for</span>
              <span translate="no" className="mono text-[#F8FAFC]">
                {totpChallenge.username}
              </span>
            </p>
          </div>
        </header>

        <form noValidate onSubmit={(e) => void handleSubmit(e)} className="flex flex-col gap-4">
          <FormField
            id="totp-code"
            label={mode === 'totp' ? '6-Digit Verification Code' : 'Recovery Code'}
            required
            error={fieldError}
            helperText="Code expires in 5 minutes · Max 5 attempts"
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
              onChange={(e) => {
                const raw = e.target.value;
                const nextValue = mode === 'totp' ? raw.replace(/\s+/g, '').slice(0, 6) : raw;
                setCode(nextValue);
                if (fieldError) {
                  setFieldError(undefined);
                }
              }}
            />
          </FormField>

          <Button
            type="button"
            variant="ghost"
            size="sm"
            disabled={submitting || challengeExhausted}
            onClick={handleToggleMode}
            className="self-start"
          >
            {mode === 'totp' ? 'Use a recovery code instead' : 'Use authenticator code'}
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
                ? `Try again in ${cooldownSec}s`
                : submitting
                  ? 'Verifying…'
                  : 'Verify & Sign In'}
            </Button>

            <Button
              type="button"
              variant={challengeExhausted ? 'secondary' : 'ghost'}
              size="md"
              onClick={handleBackToSignIn}
              className="min-h-11 w-full"
            >
              Back to Sign In
            </Button>
          </div>
        </form>
      </section>
    </main>
  );
}
