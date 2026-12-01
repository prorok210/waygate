import { useEffect, useRef, useState } from 'react';
import type { FormEvent } from 'react';
import { useNavigate, useSearchParams } from 'react-router-dom';
import { ApiError } from '../../api/client';
import { authApi } from '../../api/queries';
import { useAuth } from '../../app/AuthContext';
import { resolveOptionalReturnUrl } from '../../app/returnUrl';
import { BrandMark, Lock } from '../../components/icons';
import { Button, FormField, InlineAlertBanner, SecretInput, TextInput } from '../../components/ui';
import type { InlineAlertSeverity } from '../../components/ui';

interface FormErrorState {
  severity: InlineAlertSeverity;
  code?: string;
  message: string;
  retryAfterSec?: number | null;
}

export function SignInPage() {
  const { returnUrl: contextReturnUrl, setSession, setTotpChallenge } = useAuth();
  const [searchParams] = useSearchParams();
  const navigate = useNavigate();

  const queryReturnUrl = searchParams.get('returnUrl');
  const returnUrl = queryReturnUrl
    ? resolveOptionalReturnUrl(queryReturnUrl)
    : resolveOptionalReturnUrl(contextReturnUrl);

  const [username, setUsername] = useState('');
  const [password, setPassword] = useState('');
  const [fieldErrors, setFieldErrors] = useState<{ username?: string; password?: string }>({});
  const [formError, setFormError] = useState<FormErrorState | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const [cooldownSec, setCooldownSec] = useState(0);

  const usernameRef = useRef<HTMLInputElement | null>(null);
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

  const hostname =
    typeof window !== 'undefined' && window.location.hostname
      ? window.location.hostname
      : 'admin.example.com';

  const handleSubmit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    if (inFlightRef.current || submitting || cooldownSec > 0) return;

    const trimmedUsername = username.trim();
    const nextFieldErrors: { username?: string; password?: string } = {};

    if (trimmedUsername.length < 2 || trimmedUsername.length > 64) {
      nextFieldErrors.username = 'Enter a username (2–64 characters).';
    }
    if (password.length === 0) {
      nextFieldErrors.password = 'Enter your password.';
    }

    if (nextFieldErrors.username || nextFieldErrors.password) {
      setFieldErrors(nextFieldErrors);
      if (nextFieldErrors.username) {
        usernameRef.current?.focus();
      } else {
        document.getElementById('login-password')?.focus();
      }
      return;
    }

    inFlightRef.current = true;
    setFieldErrors({});
    setFormError(null);
    setSubmitting(true);

    try {
      const res = await authApi.login({ username: trimmedUsername, password });

      if (res.totp_required && res.challenge_token) {
        setTotpChallenge({ challengeToken: res.challenge_token, username: trimmedUsername });
        navigate(returnUrl ? `/login/totp?returnUrl=${encodeURIComponent(returnUrl)}` : '/login/totp', {
          replace: true,
        });
        return;
      }

      if (res.authenticated && res.admin && res.csrf_token) {
        setSession(res.admin, res.csrf_token);
        navigate(returnUrl ?? '/', { replace: true });
        return;
      }

      setFormError({
        severity: 'error',
        code: 'AUTH ERROR',
        message: 'Unexpected authentication response from control plane.',
      });
    } catch (err) {
      if (err instanceof ApiError) {
        if (err.status === 401) {
          setFormError({
            severity: 'error',
            code: '401',
            message: 'Invalid username or password',
          });
          document.getElementById('login-password')?.focus();
        } else if (err.status === 429) {
          const waitSec = err.retryAfterSec ?? 60;
          setCooldownSec(waitSec);
          setFormError({
            severity: 'warning',
            code: 'RATE LIMITED',
            message: 'Too many authentication attempts.',
            retryAfterSec: waitSec,
          });
        } else if (err.status === 503) {
          setFormError({
            severity: 'warning',
            code: err.code === 'service_busy' ? 'AUTH BUSY' : 'UNAVAILABLE',
            message:
              err.code === 'service_busy'
                ? 'Authentication service is busy — please retry in a moment.'
                : err.error || 'Authentication service is temporarily unavailable.',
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
        aria-labelledby="signin-title"
        className="waygate-card flex w-full max-w-[420px] flex-col gap-5 rounded-[20px] border border-white/14 bg-[#111118] p-6 sm:p-8"
      >
        <header className="flex flex-wrap items-center justify-between gap-3">
          <div className="flex items-center gap-3">
            <span className="grid size-10 shrink-0 place-items-center rounded-[12px] border border-white/10 bg-[#171721]">
              <BrandMark size={22} variant="gradient" />
            </span>
            <div className="flex flex-col gap-0.5">
              <h1
                id="signin-title"
                translate="no"
                className="font-display text-[1.5rem] font-bold leading-none tracking-[-0.03em] text-[#F8FAFC]"
              >
                waygate
              </h1>
              <span className="type-meta text-[#8B8FA3]">Control Plane Console</span>
            </div>
          </div>

          <span className="type-mono-sm inline-flex max-w-[185px] items-center gap-1.5 rounded-full border border-white/10 bg-[#0D0D14] px-3 py-1.5 text-[#A0A4B8]">
            <Lock size={13} className="shrink-0 text-[#4FD1C5]" />
            <span translate="no" className="truncate">
              {hostname}
            </span>
          </span>
        </header>

        <p className="type-body text-[#A0A4B8]">
          Sign in to manage cluster nodes, chains, and subscriptions.
        </p>

        {returnUrl && !formError ? (
          <InlineAlertBanner severity="info" message={`Sign in to continue to ${returnUrl}`} />
        ) : null}

        <form noValidate onSubmit={(e) => void handleSubmit(e)} className="flex flex-col gap-4">
          <FormField id="login-username" label="Username" required error={fieldErrors.username}>
            <TextInput
              ref={usernameRef}
              id="login-username"
              name="username"
              type="text"
              autoComplete="username"
              spellCheck={false}
              placeholder="ops-admin"
              value={username}
              hasError={Boolean(fieldErrors.username)}
              aria-describedby={fieldErrors.username ? 'login-username-error' : undefined}
              disabled={submitting}
              autoFocus
              onChange={(e) => {
                setUsername(e.target.value);
                if (fieldErrors.username) {
                  setFieldErrors((prev) => ({ ...prev, username: undefined }));
                }
              }}
            />
          </FormField>

          <FormField id="login-password" label="Password" required error={fieldErrors.password}>
            <SecretInput
              id="login-password"
              name="password"
              autoComplete="current-password"
              placeholder="Enter password"
              value={password}
              readOnly={submitting}
              hasError={Boolean(fieldErrors.password)}
              aria-describedby={fieldErrors.password ? 'login-password-error' : undefined}
              onChange={(e) => {
                setPassword(e.target.value);
                if (fieldErrors.password) {
                  setFieldErrors((prev) => ({ ...prev, password: undefined }));
                }
              }}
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
            {cooldownSec > 0 ? `Try again in ${cooldownSec}s` : submitting ? 'Signing in…' : 'Sign In'}
          </Button>
        </form>

        <p className="type-meta text-[#8B8FA3]">
          Forgot password? Reset via{' '}
          <code translate="no" className="mono text-[#A0A4B8]">
            waygated admin reset-password
          </code>{' '}
          on host.
        </p>
      </section>
    </main>
  );
}
