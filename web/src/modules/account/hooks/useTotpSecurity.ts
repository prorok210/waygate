import { useEffect, useState } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '@/api/client';
import type { Schemas } from '@/api/types';
import { useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import { authKeys, useAuth } from '@/modules/auth';
import { accountMutations } from '../api/account.mutations';
import { accountKeys } from '../api/account.queries';
import { isValidSixDigitCode, toSafeSvgDataUrl } from '../model/accountUtils';
import type { AccountApiErrorState } from './useChangePassword';

export function useTotpSecurity() {
  const { admin, csrfToken, recoveryCodesRemaining, setRecoveryCodesRemaining, setSession } = useAuth();
  const { toast } = useToast();
  const { t } = useI18n();
  const queryClient = useQueryClient();

  const [setupData, setSetupData] = useState<Schemas['TOTPSetupResponse'] | null>(null);
  const [verificationCode, setVerificationCode] = useState('');
  const [setupError, setSetupError] = useState<{ code?: string; message: string } | null>(null);
  const [enableError, setEnableError] = useState<AccountApiErrorState | null>(null);
  const [regenerateError, setRegenerateError] = useState<AccountApiErrorState | null>(null);
  const [copiedField, setCopiedField] = useState<'secret' | 'uri' | null>(null);
  const [recoveryCodes, setRecoveryCodes] = useState<string[] | null>(null);
  const [regenerateConfirmOpen, setRegenerateConfirmOpen] = useState(false);
  const [disableDialogOpen, setDisableDialogOpen] = useState(false);

  useEffect(() => {
    if (!copiedField) return;
    const timer = window.setTimeout(() => setCopiedField(null), 1800);
    return () => window.clearTimeout(timer);
  }, [copiedField]);

  const setupMutation = useMutation({
    ...accountMutations.setupTotp(),
    onSuccess: (data) => {
      setSetupData(data);
      setSetupError(null);
      setEnableError(null);
      setVerificationCode('');
    },
    onError: (err) => {
      if (err instanceof ApiError) {
        setSetupError({ code: err.code, message: err.error });
      } else {
        setSetupError({
          message: err instanceof Error ? err.message : t('account.totp.setupFallbackError'),
        });
      }
    },
  });

  const enableMutation = useMutation({
    ...accountMutations.enableTotp(),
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
      void queryClient.invalidateQueries({ queryKey: authKeys.me() });
      void queryClient.invalidateQueries({ queryKey: accountKeys.sessions() });
      setSetupData(null);
      setVerificationCode('');
      setEnableError(null);
      setRegenerateError(null);
      setRecoveryCodesRemaining(res.recovery_codes.length);
      setRecoveryCodes(res.recovery_codes);
      toast({
        severity: 'success',
        title: t('account.totp.enabledToastTitle'),
        description: t('account.totp.enabledToastDescription'),
      });
    },
    onError: (err) => {
      if (err instanceof ApiError) {
        setEnableError({
          code: err.code,
          message: err.error,
          retryAfterSec: err.retryAfterSec,
        });
      } else {
        setEnableError({
          message: err instanceof Error ? err.message : t('account.totp.enableFallbackError'),
        });
      }
    },
  });

  const regenerateMutation = useMutation({
    ...accountMutations.regenerateRecoveryCodes(),
    onSuccess: (res) => {
      setRegenerateConfirmOpen(false);
      setRegenerateError(null);
      setRecoveryCodesRemaining(res.recovery_codes_remaining);
      setRecoveryCodes(res.recovery_codes);
      void queryClient.invalidateQueries({ queryKey: authKeys.me() });
      toast({
        severity: 'success',
        title: t('account.totp.regeneratedToastTitle'),
        description: t('account.totp.regeneratedToastDescription', { count: res.recovery_codes.length }),
      });
    },
    onError: (err) => {
      setRegenerateConfirmOpen(false);
      if (err instanceof ApiError) {
        setRegenerateError({
          code: err.code,
          message: err.error,
          retryAfterSec: err.retryAfterSec,
        });
      } else {
        setRegenerateError({
          message: err instanceof Error ? err.message : t('account.totp.regenerateFallbackError'),
        });
      }
    },
  });

  const handleCopy = async (field: 'secret' | 'uri', value: string) => {
    try {
      await navigator.clipboard.writeText(value);
      setCopiedField(field);
    } catch {
      // Clipboard unavailable
    }
  };

  const submitEnable = () => {
    if (!isValidSixDigitCode(verificationCode)) {
      setEnableError({ message: t('account.totp.invalidCodeError') });
      return;
    }
    setEnableError(null);
    enableMutation.mutate({ code: verificationCode.trim() });
  };

  const cancelSetup = () => {
    setSetupData(null);
    setVerificationCode('');
    setEnableError(null);
  };

  return {
    isTotpEnabled: Boolean(admin?.totp_enabled),
    recoveryCodesRemaining,
    setupData,
    qrDataUrl: setupData?.qr_svg ? toSafeSvgDataUrl(setupData.qr_svg) : null,
    verificationCode,
    setVerificationCode,
    setupError,
    enableError,
    regenerateError,
    copiedField,
    recoveryCodes,
    clearRecoveryCodes: () => setRecoveryCodes(null),
    regenerateConfirmOpen,
    setRegenerateConfirmOpen,
    disableDialogOpen,
    setDisableDialogOpen,
    isSettingUp: setupMutation.isPending,
    isEnabling: enableMutation.isPending,
    isRegenerating: regenerateMutation.isPending,
    startSetup: () => setupMutation.mutate(),
    regenerateRecoveryCodes: () => regenerateMutation.mutate(),
    cancelSetup,
    handleCopy,
    submitEnable,
  };
}
