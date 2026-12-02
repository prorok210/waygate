import { useEffect, useRef, useState } from 'react';
import type { FormEvent } from 'react';
import { useNavigate } from '@tanstack/react-router';
import { ApiError } from '@/api/client';
import { useSyncedSearchParams } from '@/common/hooks/useSyncedSearchParams';
import { parseRouterTarget } from '@/common/router';
import type { InlineAlertSeverity } from '@/common/ui';
import { useI18n } from '@/i18n';
import { authApi } from '../api/auth.queries';
import { resolveOptionalReturnUrl } from '../model/returnUrl';
import { useAuth } from './AuthContext';

export interface AuthFormErrorState {
  severity: InlineAlertSeverity;
  code?: string;
  message: string;
  retryAfterSec?: number | null;
}

export function useSignIn() {
  const { returnUrl: contextReturnUrl, setSession, setTotpChallenge } = useAuth();
  const [searchParams] = useSyncedSearchParams();
  const navigate = useNavigate();
  const { t } = useI18n();

  const queryReturnUrl = searchParams.get('returnUrl');
  const returnUrl = queryReturnUrl
    ? resolveOptionalReturnUrl(queryReturnUrl)
    : resolveOptionalReturnUrl(contextReturnUrl);

  const [username, setUsername] = useState('');
  const [password, setPassword] = useState('');
  const [fieldErrors, setFieldErrors] = useState<{ username?: string; password?: string }>({});
  const [formError, setFormError] = useState<AuthFormErrorState | null>(null);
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

  const handleUsernameChange = (next: string) => {
    setUsername(next);
    if (fieldErrors.username) {
      setFieldErrors((prev) => ({ ...prev, username: undefined }));
    }
  };

  const handlePasswordChange = (next: string) => {
    setPassword(next);
    if (fieldErrors.password) {
      setFieldErrors((prev) => ({ ...prev, password: undefined }));
    }
  };

  const handleSubmit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    if (inFlightRef.current || submitting || cooldownSec > 0) return;

    const trimmedUsername = username.trim();
    const nextFieldErrors: { username?: string; password?: string } = {};

    if (trimmedUsername.length < 2 || trimmedUsername.length > 64) {
      nextFieldErrors.username = t('auth.usernameRangeError');
    }
    if (password.length === 0) {
      nextFieldErrors.password = t('auth.passwordRequiredError');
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
        void navigate({
          to: '/login/totp',
          ...(returnUrl ? { search: { returnUrl } } : {}),
          replace: true,
        });
        return;
      }

      if (res.authenticated && res.admin && res.csrf_token) {
        setSession(res.admin, res.csrf_token);
        void navigate({ ...parseRouterTarget(returnUrl ?? '/'), replace: true });
        return;
      }

      setFormError({
        severity: 'error',
        code: t('auth.authErrorCode'),
        message: t('auth.unexpectedAuthResponse'),
      });
    } catch (err) {
      if (err instanceof ApiError) {
        if (err.status === 401) {
          setFormError({
            severity: 'error',
            message: t('auth.invalidCredentials'),
          });
          document.getElementById('login-password')?.focus();
        } else if (err.status === 429) {
          const waitSec = err.retryAfterSec ?? 60;
          setCooldownSec(waitSec);
          setFormError({
            severity: 'warning',
            code: t('auth.rateLimitedCode'),
            message: t('auth.tooManyAttempts'),
            retryAfterSec: waitSec,
          });
        } else if (err.status === 503) {
          setFormError({
            severity: 'warning',
            code: err.code === 'service_busy' ? t('auth.authBusyCode') : t('auth.unavailableCode'),
            message:
              err.code === 'service_busy'
                ? t('auth.serviceBusyMessage')
                : err.error || t('auth.serviceUnavailableMessage'),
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
  };
}
