import { useState } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '../../api/client';
import { authApi, queryKeys } from '../../api/queries';
import { useAuth } from '../../app/AuthContext';
import {
  ConfirmDialog,
  FormField,
  InlineAlertBanner,
  SecretInput,
  TextInput,
  useToast,
} from '../../components/ui';

export interface DisableTotpDialogProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
}

export function DisableTotpDialog({ open, onOpenChange }: DisableTotpDialogProps) {
  const { admin, csrfToken, setSession } = useAuth();
  const { toast } = useToast();
  const queryClient = useQueryClient();

  const [password, setPassword] = useState('');
  const [code, setCode] = useState('');
  const [errorState, setErrorState] = useState<{
    code?: string;
    message: string;
    retryAfterSec?: number | null;
  } | null>(null);

  const resetForm = () => {
    setPassword('');
    setCode('');
    setErrorState(null);
  };

  const handleOpenChange = (nextOpen: boolean) => {
    if (!nextOpen) {
      resetForm();
    }
    onOpenChange(nextOpen);
  };

  const disableMutation = useMutation({
    mutationFn: () =>
      authApi.disableTotp({
        password,
        code: code.trim(),
      }),
    onSuccess: (res) => {
      if (admin) {
        setSession(
          {
            ...admin,
            totp_enabled: res.totp_enabled,
          },
          res.csrf_token ?? csrfToken ?? '',
        );
      }
      void queryClient.invalidateQueries({ queryKey: queryKeys.auth.me() });
      void queryClient.invalidateQueries({ queryKey: queryKeys.auth.sessions() });
      toast({
        severity: 'success',
        title: 'Two-factor authentication disabled',
        description: 'Other active sessions have been revoked.',
      });
      resetForm();
      onOpenChange(false);
    },
    onError: (err) => {
      if (err instanceof ApiError) {
        setErrorState({
          code: err.code,
          message: err.error,
          retryAfterSec: err.retryAfterSec,
        });
        return;
      }
      setErrorState({
        message: err instanceof Error ? err.message : 'Unable to disable two-factor authentication.',
      });
    },
  });

  const handleConfirm = async () => {
    if (!password) {
      setErrorState({ message: 'Enter your current password to disable 2FA.' });
      return;
    }
    if (!code.trim()) {
      setErrorState({ message: 'Enter a 6-digit authenticator code or recovery code.' });
      return;
    }
    setErrorState(null);
    try {
      await disableMutation.mutateAsync();
    } catch {
      // Handled by onError to keep dialog open
    }
  };

  return (
    <ConfirmDialog
      open={open}
      onOpenChange={handleOpenChange}
      variant="destructive"
      title="Disable Two-Factor Authentication"
      description="Confirm your current password and a valid 6-digit TOTP or recovery code. Disabling 2FA revokes all other active sessions."
      confirmLabel="Disable 2FA"
      loading={disableMutation.isPending}
      onConfirm={handleConfirm}
    >
      <div className="flex flex-col gap-3">
        {errorState ? (
          <InlineAlertBanner
            severity="error"
            code={errorState.code}
            message={errorState.message}
            retryAfterSec={errorState.retryAfterSec}
          />
        ) : null}

        <FormField id="disable-totp-password" label="Current Password" required>
          <SecretInput
            id="disable-totp-password"
            name="password"
            value={password}
            onChange={(event) => setPassword(event.target.value)}
            autoComplete="current-password"
            placeholder="Enter current password…"
            hasError={Boolean(errorState && !password)}
          />
        </FormField>

        <FormField
          id="disable-totp-code"
          label="Authenticator or Recovery Code"
          required
          helperText="Enter a 6-digit TOTP code or single-use recovery code."
        >
          <TextInput
            id="disable-totp-code"
            name="code"
            value={code}
            onChange={(event) => setCode(event.target.value)}
            autoComplete="one-time-code"
            spellCheck={false}
            monospace
            placeholder="123456 or XXXX-XXXX-XXXX-XXXX"
            hasError={Boolean(errorState && !code.trim())}
          />
        </FormField>
      </div>
    </ConfirmDialog>
  );
}
