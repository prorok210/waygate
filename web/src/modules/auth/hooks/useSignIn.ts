import { useEffect, useRef, useState } from 'react';
import type { FormEvent } from 'react';
import { useNavigate } from '@tanstack/react-router';
import { ApiError } from '@/api/client';
import { useSyncedSearchParams } from '@/common/hooks/useSyncedSearchParams';
import { parseRouterTarget } from '@/common/router';
import type { InlineAlertSeverity } from '@/common/ui';
import { getPasskeyAssertion, isPasskeyCancelledError, isWebAuthnSupported } from '@/common/webauthn';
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

type FieldErrorKey = 'auth.usernameRangeError' | 'auth.passwordRequiredError';
type FormErrorStateInternal =
  | {
      kind: 'i18n';
      severity: InlineAlertSeverity;
      codeKey?:
        | 'auth.authErrorCode'
        | 'auth.rateLimitedCode'
        | 'auth.authBusyCode'
        | 'auth.unavailableCode'
        | 'auth.networkErrorCode';
      messageKey:
        | 'auth.unexpectedAuthResponse'
        | 'auth.invalidCredentials'
        | 'auth.tooManyAttempts'
        | 'auth.serviceBusyMessage'
        | 'auth.serviceUnavailableMessage'
        | 'auth.networkErrorMessage'
        | 'auth.passkeyCancelled'
        | 'auth.passkeyFailed'
        | 'auth.passkeyCloneWarning'
        | 'auth.passkeyDisabled';
      rawMessage?: string;
      retryAfterSec?: number | null;
    }
  | {
      kind: 'raw';
      severity: InlineAlertSeverity;
      code?: string;
      message: string;
      retryAfterSec?: number | null;
    };

export function useSignIn() {
  const {
    returnUrl: contextReturnUrl,
    passkeysEnabled,
    refreshSession,
    setSession,
    setTotpChallenge,
  } = useAuth();
  const [searchParams] = useSyncedSearchParams();
  const navigate = useNavigate();
  const { t } = useI18n();
  const [passkeySubmitting, setPasskeySubmitting] = useState(false);
  const canSignInWithPasskey = passkeysEnabled && isWebAuthnSupported();

  const queryReturnUrl = searchParams.get('returnUrl');
  const returnUrl = queryReturnUrl
    ? resolveOptionalReturnUrl(queryReturnUrl)
    : resolveOptionalReturnUrl(contextReturnUrl);

  const [username, setUsername] = useState('');
  const [password, setPassword] = useState('');
  const [fieldErrorKeys, setFieldErrorKeys] = useState<{
    username?: FieldErrorKey;
    password?: FieldErrorKey;
  }>({});
  const [rawFormError, setRawFormError] = useState<FormErrorStateInternal | null>(null);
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

  const handleUsernameChange = (next: string) => {
    setUsername(next);
    if (fieldErrorKeys.username) {
      setFieldErrorKeys((prev) => ({ ...prev, username: undefined }));
    }
  };

  const handlePasswordChange = (next: string) => {
    setPassword(next);
    if (fieldErrorKeys.password) {
      setFieldErrorKeys((prev) => ({ ...prev, password: undefined }));
    }
  };

  const handleSubmit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    if (inFlightRef.current || submitting || cooldownSec > 0) return;

    const trimmedUsername = username.trim();
    const nextFieldErrors: { username?: FieldErrorKey; password?: FieldErrorKey } = {};

    if (trimmedUsername.length < 2 || trimmedUsername.length > 64) {
      nextFieldErrors.username = 'auth.usernameRangeError';
    }
    if (password.length === 0) {
      nextFieldErrors.password = 'auth.passwordRequiredError';
    }

    if (nextFieldErrors.username || nextFieldErrors.password) {
      setFieldErrorKeys(nextFieldErrors);
      if (nextFieldErrors.username) {
        usernameRef.current?.focus();
      } else {
        document.getElementById('login-password')?.focus();
      }
      return;
    }

    inFlightRef.current = true;
    setFieldErrorKeys({});
    setRawFormError(null);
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
        void refreshSession();
        void navigate({ ...parseRouterTarget(returnUrl ?? '/'), replace: true });
        return;
      }

      setRawFormError({
        kind: 'i18n',
        severity: 'error',
        codeKey: 'auth.authErrorCode',
        messageKey: 'auth.unexpectedAuthResponse',
      });
    } catch (err) {
      if (err instanceof ApiError) {
        if (err.status === 401) {
          setRawFormError({
            kind: 'i18n',
            severity: 'error',
            messageKey: 'auth.invalidCredentials',
          });
          document.getElementById('login-password')?.focus();
        } else if (err.status === 429) {
          const waitSec = err.retryAfterSec ?? 60;
          setCooldownSec(waitSec);
          setRawFormError({
            kind: 'i18n',
            severity: 'warning',
            codeKey: 'auth.rateLimitedCode',
            messageKey: 'auth.tooManyAttempts',
            retryAfterSec: waitSec,
          });
        } else if (err.status === 503) {
          setRawFormError({
            kind: 'i18n',
            severity: 'warning',
            codeKey: err.code === 'service_busy' ? 'auth.authBusyCode' : 'auth.unavailableCode',
            messageKey:
              err.code === 'service_busy' ? 'auth.serviceBusyMessage' : 'auth.serviceUnavailableMessage',
            rawMessage: err.code === 'service_busy' ? undefined : err.error || undefined,
            retryAfterSec: err.retryAfterSec,
          });
        } else {
          setRawFormError({
            kind: 'raw',
            severity: 'error',
            code: err.code.toUpperCase(),
            message: err.error,
          });
        }
      } else {
        setRawFormError({
          kind: 'i18n',
          severity: 'error',
          codeKey: 'auth.networkErrorCode',
          messageKey: 'auth.networkErrorMessage',
          rawMessage: err instanceof Error ? err.message : undefined,
        });
      }
    } finally {
      inFlightRef.current = false;
      setSubmitting(false);
    }
  };

  const fieldErrors: { username?: string; password?: string } = {
    ...(fieldErrorKeys.username ? { username: t(fieldErrorKeys.username) } : {}),
    ...(fieldErrorKeys.password ? { password: t(fieldErrorKeys.password) } : {}),
  };

  const formError: AuthFormErrorState | null = rawFormError
    ? rawFormError.kind === 'raw'
      ? {
          severity: rawFormError.severity,
          code: rawFormError.code,
          message: rawFormError.message,
          retryAfterSec: rawFormError.retryAfterSec,
        }
      : {
          severity: rawFormError.severity,
          ...(rawFormError.codeKey ? { code: t(rawFormError.codeKey) } : {}),
          message: rawFormError.rawMessage ?? t(rawFormError.messageKey),
          retryAfterSec: rawFormError.retryAfterSec,
        }
    : null;

  const handlePasskeySignIn = async () => {
    if (inFlightRef.current || submitting || passkeySubmitting || cooldownSec > 0 || !canSignInWithPasskey) {
      return;
    }
    inFlightRef.current = true;
    setRawFormError(null);
    setPasskeySubmitting(true);
    try {
      const begin = await authApi.beginPasskeyLogin();
      const credential = await getPasskeyAssertion(begin.options);
      const res = await authApi.finishPasskeyLogin({
        challenge_token: begin.challenge_token,
        credential,
      });
      if (res.authenticated && res.admin && res.csrf_token) {
        setSession(res.admin, res.csrf_token);
        void refreshSession();
        void navigate({ ...parseRouterTarget(returnUrl ?? '/'), replace: true });
        return;
      }
      setRawFormError({
        kind: 'i18n',
        severity: 'error',
        codeKey: 'auth.authErrorCode',
        messageKey: 'auth.unexpectedAuthResponse',
      });
    } catch (err) {
      if (isPasskeyCancelledError(err)) {
        setRawFormError({ kind: 'i18n', severity: 'info', messageKey: 'auth.passkeyCancelled' });
      } else if (err instanceof ApiError) {
        if (err.status === 429) {
          setCooldownSec(err.retryAfterSec ?? 60);
        }
        setRawFormError({
          kind: 'i18n',
          severity: err.status === 429 ? 'warning' : 'error',
          codeKey: err.status === 429 ? 'auth.rateLimitedCode' : 'auth.authErrorCode',
          messageKey:
            err.code === 'passkey_clone_detected'
              ? 'auth.passkeyCloneWarning'
              : err.code === 'passkeys_disabled'
                ? 'auth.passkeyDisabled'
                : err.status === 429
                  ? 'auth.tooManyAttempts'
                  : 'auth.passkeyFailed',
          retryAfterSec: err.retryAfterSec,
        });
      } else {
        setRawFormError({ kind: 'i18n', severity: 'error', messageKey: 'auth.passkeyFailed' });
      }
    } finally {
      inFlightRef.current = false;
      setPasskeySubmitting(false);
    }
  };

  return {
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
  };
}
