import { useEffect, useRef, useState } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { ApiError, getUtf8ByteLength } from '../../api/client';
import { authApi, queryKeys } from '../../api/queries';
import { useAuth } from '../../app/AuthContext';
import { Button, FormField, InlineAlertBanner, SecretInput, TextInput, useToast } from '../../components/ui';
import { Lock } from '../../components/icons';
import { validateNewPassword } from './accountUtils';

export interface ChangePasswordCardProps {
  onDirtyChange: (dirty: boolean) => void;
}

export function ChangePasswordCard({ onDirtyChange }: ChangePasswordCardProps) {
  const { admin, syncCsrf } = useAuth();
  const { toast } = useToast();
  const queryClient = useQueryClient();

  const [currentPassword, setCurrentPassword] = useState('');
  const [newPassword, setNewPassword] = useState('');
  const [confirmPassword, setConfirmPassword] = useState('');
  const [totpCode, setTotpCode] = useState('');

  const [fieldErrors, setFieldErrors] = useState<{
    current?: string;
    next?: string;
    confirm?: string;
    totp?: string;
  }>({});
  const [apiError, setApiError] = useState<{
    code?: string;
    message: string;
    retryAfterSec?: number | null;
  } | null>(null);
  const [retryCountdown, setRetryCountdown] = useState<number | null>(null);

  const currentRef = useRef<HTMLDivElement | null>(null);
  const nextRef = useRef<HTMLDivElement | null>(null);
  const confirmRef = useRef<HTMLDivElement | null>(null);
  const totpInputRef = useRef<HTMLInputElement | null>(null);

  const isDirty = Boolean(currentPassword || newPassword || confirmPassword || totpCode);

  useEffect(() => {
    onDirtyChange(isDirty);
  }, [isDirty, onDirtyChange]);

  useEffect(() => {
    if (retryCountdown === null || retryCountdown <= 0) return;
    const timer = window.setInterval(() => {
      setRetryCountdown((prev) => (prev !== null && prev > 1 ? prev - 1 : 0));
    }, 1000);
    return () => window.clearInterval(timer);
  }, [retryCountdown]);

  const mutation = useMutation({
    mutationFn: () =>
      authApi.changePassword({
        current_password: currentPassword,
        new_password: newPassword,
        ...(admin?.totp_enabled ? { totp_code: totpCode.trim() } : {}),
      }),
    onSuccess: (res) => {
      if (res.csrf_token) {
        syncCsrf(res.csrf_token);
      }
      void queryClient.invalidateQueries({ queryKey: queryKeys.auth.sessions() });
      void queryClient.invalidateQueries({ queryKey: queryKeys.auth.me() });
      setCurrentPassword('');
      setNewPassword('');
      setConfirmPassword('');
      setTotpCode('');
      setFieldErrors({});
      setApiError(null);
      setRetryCountdown(null);
      toast({
        severity: 'success',
        title: 'Password updated',
        description: 'All other active sessions have been revoked.',
      });
    },
    onError: (err) => {
      if (err instanceof ApiError) {
        setApiError({
          code: err.code,
          message: err.error,
          retryAfterSec: err.retryAfterSec,
        });
        setRetryCountdown(err.retryAfterSec && err.retryAfterSec > 0 ? err.retryAfterSec : null);
        return;
      }
      setRetryCountdown(null);
      setApiError({
        message: err instanceof Error ? err.message : 'Unable to change password.',
      });
    },
  });

  const handleSubmit = (event: React.FormEvent) => {
    event.preventDefault();
    const nextErrors: typeof fieldErrors = {};

    if (!currentPassword) {
      nextErrors.current = 'Enter your current password.';
    }

    const pwError = validateNewPassword(newPassword);
    if (pwError) {
      nextErrors.next = pwError;
    }

    if (confirmPassword !== newPassword) {
      nextErrors.confirm = 'Passwords do not match.';
    }

    if (admin?.totp_enabled && totpCode.trim().length === 0) {
      nextErrors.totp = 'Enter your 6-digit TOTP or recovery code.';
    }

    setFieldErrors(nextErrors);

    if (Object.keys(nextErrors).length > 0) {
      if (nextErrors.current) {
        currentRef.current?.querySelector('input')?.focus();
      } else if (nextErrors.next) {
        nextRef.current?.querySelector('input')?.focus();
      } else if (nextErrors.confirm) {
        confirmRef.current?.querySelector('input')?.focus();
      } else if (nextErrors.totp) {
        totpInputRef.current?.focus();
      }
      return;
    }

    setApiError(null);
    setRetryCountdown(null);
    mutation.mutate();
  };

  const newPasswordBytes = getUtf8ByteLength(newPassword);

  return (
    <section
      aria-labelledby="change-password-heading"
      className="waygate-card flex flex-col gap-4 rounded-[16px] border border-white/8 bg-[#111118] p-5"
    >
      <div className="flex flex-col gap-1">
        <h2 id="change-password-heading" className="type-heading-display text-[#F8FAFC]">
          Change Password
        </h2>
        <p className="type-body text-[#A0A4B8]">
          Update your administrator password. Passwords require at least 12 UTF-8 bytes.
        </p>
      </div>

      <InlineAlertBanner
        severity="warning"
        message="Changing your password revokes all your other active sessions."
      />

      {apiError ? (
        <InlineAlertBanner
          severity={apiError.code === 'service_busy' ? 'warning' : 'error'}
          code={apiError.code}
          message={apiError.message}
          retryAfterSec={retryCountdown !== null ? retryCountdown : apiError.retryAfterSec}
          action={
            apiError.code === 'service_busy'
              ? {
                  label: 'Retry',
                  loading: mutation.isPending,
                  onClick: () => {
                    setRetryCountdown(null);
                    mutation.mutate();
                  },
                }
              : undefined
          }
        />
      ) : null}

      <form onSubmit={handleSubmit} className="flex flex-col gap-3.5" noValidate>
        <div ref={currentRef}>
          <FormField
            id="account-current-password"
            label="Current Password"
            required
            error={fieldErrors.current}
          >
            <SecretInput
              id="account-current-password"
              name="current_password"
              value={currentPassword}
              onChange={(event) => {
                setCurrentPassword(event.target.value);
                if (fieldErrors.current) setFieldErrors((prev) => ({ ...prev, current: undefined }));
              }}
              autoComplete="current-password"
              placeholder="Enter current password…"
              hasError={Boolean(fieldErrors.current)}
            />
          </FormField>
        </div>

        <div ref={nextRef}>
          <FormField
            id="account-new-password"
            label="New Password"
            required
            error={fieldErrors.next}
            helperText={
              newPassword.length > 0
                ? `${newPasswordBytes} / 1,024 UTF-8 bytes (minimum 12 bytes)`
                : '12–1,024 UTF-8 bytes; avoid common passwords'
            }
          >
            <SecretInput
              id="account-new-password"
              name="new_password"
              value={newPassword}
              onChange={(event) => {
                setNewPassword(event.target.value);
                if (fieldErrors.next) setFieldErrors((prev) => ({ ...prev, next: undefined }));
              }}
              autoComplete="new-password"
              placeholder="Minimum 12 characters…"
              hasError={Boolean(fieldErrors.next)}
            />
          </FormField>
        </div>

        <div ref={confirmRef}>
          <FormField
            id="account-confirm-password"
            label="Confirm New Password"
            required
            error={fieldErrors.confirm}
          >
            <SecretInput
              id="account-confirm-password"
              name="confirm_password"
              value={confirmPassword}
              onChange={(event) => {
                setConfirmPassword(event.target.value);
                if (fieldErrors.confirm) setFieldErrors((prev) => ({ ...prev, confirm: undefined }));
              }}
              autoComplete="new-password"
              placeholder="Re-enter new password…"
              hasError={Boolean(fieldErrors.confirm)}
            />
          </FormField>
        </div>

        {admin?.totp_enabled ? (
          <FormField
            id="account-pw-totp-code"
            label="Current TOTP or Recovery Code"
            required
            error={fieldErrors.totp}
            helperText="Enter a 6-digit authenticator code or single-use recovery code."
          >
            <TextInput
              ref={totpInputRef}
              id="account-pw-totp-code"
              name="totp_code"
              value={totpCode}
              onChange={(event) => {
                setTotpCode(event.target.value);
                if (fieldErrors.totp) setFieldErrors((prev) => ({ ...prev, totp: undefined }));
              }}
              autoComplete="one-time-code"
              spellCheck={false}
              monospace
              placeholder="123456 or XXXX-XXXX-XXXX-XXXX"
              hasError={Boolean(fieldErrors.totp)}
            />
          </FormField>
        ) : null}

        <div className="mt-1 flex items-center justify-end gap-2">
          <Button
            type="submit"
            variant="primary"
            size="md"
            leftIcon={<Lock size={15} />}
            loading={mutation.isPending}
          >
            Update Password
          </Button>
        </div>
      </form>
    </section>
  );
}
