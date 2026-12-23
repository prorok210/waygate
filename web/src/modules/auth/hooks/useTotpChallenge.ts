import { useEffect, useRef, useState } from 'react';
import type { FormEvent } from 'react';
import { useNavigate } from '@tanstack/react-router';
import { ApiError } from '@/api/client';
import { useSyncedSearchParams } from '@/common/hooks/useSyncedSearchParams';
import { parseRouterTarget } from '@/common/router';
import { useToast } from '@/common/ui/ToastContext';
import { useI18n } from '@/i18n';
import { authApi } from '../api/auth.queries';
import { resolveOptionalReturnUrl } from '../model/returnUrl';
import { useAuth } from './AuthContext';
import type { AuthFormErrorState } from './useSignIn';

export type ChallengeMode = 'totp' | 'recovery';

const MAX_CHALLENGE_ATTEMPTS = 5;

export function useTotpChallenge() {
  const {
    totpChallenge,
    returnUrl: contextReturnUrl,
    refreshSession,
    setSession,
    setTotpChallenge,
  } = useAuth();
  const [searchParams] = useSyncedSearchParams();
  const navigate = useNavigate();
  const { toast } = useToast();
  const { t } = useI18n();

  const queryReturnUrl = searchParams.get('returnUrl');
  const returnUrl = queryReturnUrl
    ? resolveOptionalReturnUrl(queryReturnUrl)
    : resolveOptionalReturnUrl(contextReturnUrl);
  const loginHref = returnUrl ? `/login?returnUrl=${encodeURIComponent(returnUrl)}` : '/login';

  const [mode, setMode] = useState<ChallengeMode>('totp');
  const [code, setCode] = useState('');
  const [fieldError, setFieldError] = useState<string | undefined>(undefined);
  const [formError, setFormError] = useState<AuthFormErrorState | null>(null);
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

  const handleToggleMode = () => {
    setMode((prev) => (prev === 'totp' ? 'recovery' : 'totp'));
    setCode('');
    setFieldError(undefined);
    setFormError(null);
    window.setTimeout(() => {
      codeInputRef.current?.focus();
    }, 0);
  };

  const handleCodeChange = (raw: string) => {
    const nextValue = mode === 'totp' ? raw.replace(/\s+/g, '').slice(0, 6) : raw;
    setCode(nextValue);
    if (fieldError) {
      setFieldError(undefined);
    }
  };

  const handleBackToSignIn = () => {
    setTotpChallenge(null);
    void navigate({ ...parseRouterTarget(loginHref), replace: true });
  };

  const handleSubmit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    if (!totpChallenge || inFlightRef.current || submitting || challengeExhausted || cooldownSec > 0) return;

    const trimmed = code.trim();
    if (mode === 'totp') {
      if (!/^\d{6}$/.test(trimmed)) {
        setFieldError(t('auth.enterSixDigitCode'));
        codeInputRef.current?.focus();
        return;
      }
    } else if (trimmed.length < 4) {
      setFieldError(t('auth.enterRecoveryCode'));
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
        void refreshSession();
        if (mode === 'recovery') {
          toast({
            severity: 'warning',
            title: t('auth.recoverySignedInTitle'),
            description: t('auth.recoverySignedInDesc'),
            action: {
              label: t('auth.accountSecurityAction'),
              onClick: () => void navigate({ to: '/account', search: { tab: 'security' } }),
            },
          });
        }
        void navigate({ ...parseRouterTarget(returnUrl ?? '/'), replace: true });
        return;
      }

      setFormError({
        severity: 'error',
        code: t('auth.authErrorCode'),
        message: t('auth.unexpectedVerifyResponse'),
      });
    } catch (err) {
      if (err instanceof ApiError) {
        if (err.status === 401 && err.code === 'invalid_challenge') {
          setChallengeExhausted(true);
          setFormError({
            severity: 'error',
            code: t('auth.challengeExpiredCode'),
            message: t('auth.challengeExpiredMessage'),
          });
        } else if (err.status === 401 && (err.code === 'invalid_totp' || err.code === 'totp_replayed')) {
          const nextAttempts = failedAttempts + 1;
          setFailedAttempts(nextAttempts);
          if (nextAttempts >= MAX_CHALLENGE_ATTEMPTS) {
            setChallengeExhausted(true);
            setFormError({
              severity: 'error',
              code: t('auth.challengeExhaustedCode'),
              message: t('auth.challengeExhaustedMessage', { max: MAX_CHALLENGE_ATTEMPTS }),
            });
          } else {
            const remaining = MAX_CHALLENGE_ATTEMPTS - nextAttempts;
            const baseMsg =
              err.code === 'totp_replayed' ? t('auth.totpReplayedMessage') : t('auth.invalidCodeMessage');
            setFormError({
              severity: 'error',
              code: err.code.toUpperCase(),
              message:
                remaining === 1
                  ? t('auth.attemptsRemainingOne', { base: baseMsg })
                  : t('auth.attemptsRemainingMany', { base: baseMsg, count: remaining }),
            });
          }
        } else if (err.status === 429) {
          const waitSec = err.retryAfterSec ?? 60;
          setCooldownSec(waitSec);
          setFormError({
            severity: 'warning',
            code: t('auth.rateLimitedCode'),
            message: t('auth.tooManyVerifyAttempts'),
            retryAfterSec: waitSec,
          });
        } else if (err.status === 503) {
          setFormError({
            severity: 'warning',
            code: err.code === 'service_busy' ? t('auth.authBusyCode') : t('auth.unavailableCode'),
            message:
              err.code === 'service_busy'
                ? t('auth.serviceBusyMessage')
                : err.error || t('auth.totpUnavailableMessage'),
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
          code: t('auth.networkErrorCode'),
          message: err instanceof Error ? err.message : t('auth.networkErrorMessage'),
        });
      }
    } finally {
      inFlightRef.current = false;
      setSubmitting(false);
    }
  };

  return {
    totpChallenge,
    loginHref,
    mode,
    code,
    fieldError,
    formError,
    challengeExhausted,
    submitting,
    cooldownSec,
    codeInputRef,
    handleToggleMode,
    handleCodeChange,
    handleBackToSignIn,
    handleSubmit,
  };
}
