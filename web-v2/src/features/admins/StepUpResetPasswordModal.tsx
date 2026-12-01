import { useRef, useState } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { Dialog } from 'radix-ui';
import { ApiError, getUtf8ByteLength } from '../../api/client';
import { adminsApi, queryKeys } from '../../api/queries';
import type { AdminDTO } from '../../api/types';
import { useAuth } from '../../app/AuthContext';
import {
  Button,
  CloseButton,
  FormField,
  InlineAlertBanner,
  SecretInput,
  TextInput,
  useToast,
} from '../../components/ui';
import { Lock } from '../../components/icons';
import { cn } from '../../lib/cn';
import { validateAdminPassword } from './adminUtils';

export interface StepUpResetPasswordModalProps {
  target: AdminDTO | null;
  onOpenChange: (open: boolean) => void;
}

export function StepUpResetPasswordModal({ target, onOpenChange }: StepUpResetPasswordModalProps) {
  const { admin: currentAdmin, clearSession } = useAuth();
  const { toast } = useToast();
  const queryClient = useQueryClient();

  const [newPassword, setNewPassword] = useState('');
  const [confirmPassword, setConfirmPassword] = useState('');
  const [currentPassword, setCurrentPassword] = useState('');
  const [totpCode, setTotpCode] = useState('');

  const [fieldErrors, setFieldErrors] = useState<{
    newPassword?: string;
    confirmPassword?: string;
    currentPassword?: string;
    totpCode?: string;
  }>({});
  const [apiError, setApiError] = useState<{
    code?: string;
    message: string;
    retryAfterSec?: number | null;
  } | null>(null);

  const newPwBoxRef = useRef<HTMLDivElement | null>(null);
  const confirmPwBoxRef = useRef<HTMLDivElement | null>(null);
  const currentPwBoxRef = useRef<HTMLDivElement | null>(null);
  const totpInputRef = useRef<HTMLInputElement | null>(null);

  const isOpen = Boolean(target);
  const isSelfTarget = Boolean(target && currentAdmin && target.id === currentAdmin.id);
  const requiresTotp = Boolean(currentAdmin?.totp_enabled);

  const resetForm = () => {
    setNewPassword('');
    setConfirmPassword('');
    setCurrentPassword('');
    setTotpCode('');
    setFieldErrors({});
    setApiError(null);
  };

  const handleOpenChange = (nextOpen: boolean) => {
    if (!nextOpen && resetMutation.isPending) {
      return;
    }
    if (!nextOpen) {
      resetForm();
    }
    onOpenChange(nextOpen);
  };

  const resetMutation = useMutation({
    mutationFn: () => {
      if (!target) {
        throw new Error('No administrator selected.');
      }
      return adminsApi.resetPassword(target.id, {
        new_password: newPassword,
        current_password: currentPassword,
        ...(requiresTotp ? { totp_code: totpCode.trim() } : {}),
      });
    },
    onSuccess: () => {
      const targetName = target?.username ?? 'administrator';
      const resetSelf = isSelfTarget;
      void queryClient.invalidateQueries({ queryKey: queryKeys.admins() });
      resetForm();
      onOpenChange(false);

      if (resetSelf) {
        toast({
          severity: 'info',
          title: 'Password reset',
          description: 'Your active sessions were revoked. Sign in with your new password.',
        });
        clearSession();
        return;
      }

      toast({
        severity: 'success',
        title: `Password reset for ${targetName}`,
        description: 'All active sessions for this administrator have been revoked.',
      });
    },
    onError: (err) => {
      if (err instanceof ApiError) {
        setApiError({
          code: err.code,
          message: err.error,
          retryAfterSec: err.retryAfterSec,
        });
        return;
      }
      setApiError({
        message: err instanceof Error ? err.message : 'Unable to reset administrator password.',
      });
    },
  });

  const submitReset = () => {
    const nextErrors: typeof fieldErrors = {};

    const pwErr = validateAdminPassword(newPassword);
    if (pwErr) {
      nextErrors.newPassword = pwErr;
    }

    if (confirmPassword !== newPassword) {
      nextErrors.confirmPassword = 'Passwords do not match.';
    }

    if (!currentPassword) {
      nextErrors.currentPassword = 'Enter your current password to verify identity.';
    }

    if (requiresTotp && !/^\d{6}$/.test(totpCode.trim())) {
      nextErrors.totpCode = 'Enter your 6-digit authenticator code.';
    }

    setFieldErrors(nextErrors);

    if (Object.keys(nextErrors).length > 0) {
      if (nextErrors.newPassword) {
        newPwBoxRef.current?.querySelector('input')?.focus();
      } else if (nextErrors.confirmPassword) {
        confirmPwBoxRef.current?.querySelector('input')?.focus();
      } else if (nextErrors.currentPassword) {
        currentPwBoxRef.current?.querySelector('input')?.focus();
      } else if (nextErrors.totpCode) {
        totpInputRef.current?.focus();
      }
      return;
    }

    setApiError(null);
    resetMutation.mutate();
  };

  const handleSubmit = (event: React.FormEvent) => {
    event.preventDefault();
    submitReset();
  };

  const isServiceBusy = apiError?.code === 'service_busy' || apiError?.code === 'service_unavailable';

  return (
    <Dialog.Root open={isOpen} onOpenChange={handleOpenChange}>
      <Dialog.Portal>
        <Dialog.Overlay className="fixed inset-0 z-50 bg-[rgba(4,4,8,0.72)] backdrop-blur-[2px]" />
        <Dialog.Content
          onEscapeKeyDown={(event) => {
            if (resetMutation.isPending) {
              event.preventDefault();
            }
          }}
          onInteractOutside={(event) => {
            if (resetMutation.isPending) {
              event.preventDefault();
            }
          }}
          className={cn(
            'fixed top-1/2 left-1/2 z-50 w-[calc(100vw-24px)] max-w-[460px] -translate-x-1/2 -translate-y-1/2',
            'max-h-[calc(100vh-32px)] overflow-y-auto overscroll-contain',
            'rounded-[20px] border border-white/14 bg-[#171721] p-6 shadow-[0_16px_40px_rgba(0,0,0,0.68)]',
            'focus-visible:outline-none',
          )}
        >
          <div className="flex items-start justify-between gap-3">
            <div className="flex items-start gap-3">
              <span
                aria-hidden="true"
                className="mt-0.5 grid size-8 shrink-0 place-items-center rounded-full border border-[#9D86FF]/40 bg-[#211C38] text-[#9D86FF]"
              >
                <Lock size={16} />
              </span>
              <div className="flex flex-col gap-1">
                <Dialog.Title className="type-heading-display text-[#F8FAFC]">
                  Step-Up Password Reset
                </Dialog.Title>
                <Dialog.Description className="type-body text-[#A0A4B8]">
                  Verify your identity before resetting{' '}
                  <span translate="no" className="text-[#F8FAFC]">
                    {target?.username}
                  </span>
                  &rsquo;s password.
                </Dialog.Description>
              </div>
            </div>
            <CloseButton
              aria-label="Close step-up password reset dialog"
              disabled={resetMutation.isPending}
              onClick={() => handleOpenChange(false)}
            />
          </div>

          <div className="mt-4 flex flex-col gap-3">
            <InlineAlertBanner
              severity={isSelfTarget ? 'warning' : 'info'}
              message={
                isSelfTarget
                  ? `Resetting your own password revokes all your active sessions and signs you out immediately.`
                  : `All active sessions for ${target?.username ?? 'this administrator'} will be revoked immediately.`
              }
            />

            {apiError ? (
              <InlineAlertBanner
                severity={isServiceBusy ? 'warning' : 'error'}
                code={apiError.code}
                message={apiError.message}
                retryAfterSec={apiError.retryAfterSec}
                action={
                  isServiceBusy
                    ? {
                        label: 'Retry',
                        loading: resetMutation.isPending,
                        onClick: submitReset,
                      }
                    : undefined
                }
              />
            ) : null}
          </div>

          <form onSubmit={handleSubmit} className="mt-4 flex flex-col gap-3.5" noValidate>
            <div ref={newPwBoxRef}>
              <FormField
                id="reset-new-password"
                label={`New Password for ${target?.username ?? 'Admin'}`}
                required
                error={fieldErrors.newPassword}
                helperText={
                  newPassword.length > 0
                    ? `${getUtf8ByteLength(newPassword)} / 1,024 UTF-8 bytes (minimum 12 bytes)`
                    : '12–1,024 UTF-8 bytes'
                }
              >
                <SecretInput
                  id="reset-new-password"
                  name="new_password"
                  value={newPassword}
                  onChange={(event) => {
                    setNewPassword(event.target.value);
                    if (fieldErrors.newPassword) {
                      setFieldErrors((prev) => ({ ...prev, newPassword: undefined }));
                    }
                  }}
                  autoComplete="new-password"
                  placeholder="Minimum 12 characters…"
                  hasError={Boolean(fieldErrors.newPassword)}
                />
              </FormField>
            </div>

            <div ref={confirmPwBoxRef}>
              <FormField
                id="reset-confirm-password"
                label="Confirm New Password"
                required
                error={fieldErrors.confirmPassword}
              >
                <SecretInput
                  id="reset-confirm-password"
                  name="confirm_password"
                  value={confirmPassword}
                  onChange={(event) => {
                    setConfirmPassword(event.target.value);
                    if (fieldErrors.confirmPassword) {
                      setFieldErrors((prev) => ({ ...prev, confirmPassword: undefined }));
                    }
                  }}
                  autoComplete="new-password"
                  placeholder="Re-enter new password…"
                  hasError={Boolean(fieldErrors.confirmPassword)}
                />
              </FormField>
            </div>

            <div ref={currentPwBoxRef}>
              <FormField
                id="reset-current-password"
                label="Your Current Password"
                required
                error={fieldErrors.currentPassword}
              >
                <SecretInput
                  id="reset-current-password"
                  name="current_password"
                  value={currentPassword}
                  onChange={(event) => {
                    setCurrentPassword(event.target.value);
                    if (fieldErrors.currentPassword) {
                      setFieldErrors((prev) => ({ ...prev, currentPassword: undefined }));
                    }
                  }}
                  autoComplete="current-password"
                  placeholder="Enter your password…"
                  hasError={Boolean(fieldErrors.currentPassword)}
                />
              </FormField>
            </div>

            {requiresTotp ? (
              <FormField
                id="reset-totp-code"
                label="Your TOTP Code"
                required
                error={fieldErrors.totpCode}
                helperText="Enter your current 6-digit authenticator code."
              >
                <TextInput
                  ref={totpInputRef}
                  id="reset-totp-code"
                  name="totp_code"
                  value={totpCode}
                  onChange={(event) => {
                    setTotpCode(event.target.value);
                    if (fieldErrors.totpCode) setFieldErrors((prev) => ({ ...prev, totpCode: undefined }));
                  }}
                  inputMode="numeric"
                  autoComplete="one-time-code"
                  maxLength={6}
                  spellCheck={false}
                  monospace
                  placeholder="123456…"
                  hasError={Boolean(fieldErrors.totpCode)}
                />
              </FormField>
            ) : null}

            <div className="mt-2 flex flex-wrap items-center justify-end gap-2">
              <Button
                variant="secondary"
                size="md"
                disabled={resetMutation.isPending}
                onClick={() => handleOpenChange(false)}
              >
                Cancel
              </Button>
              <Button type="submit" variant="primary" size="md" loading={resetMutation.isPending}>
                Reset Password
              </Button>
            </div>
          </form>
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  );
}
